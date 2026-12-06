package component

import (
	"fmt"
	"nes-go/pkg/domain"
)

const (
	// MaxSpriteCount ... 1ラインに描けるスプライトの数
	MaxSpriteCount = 8
	// SpriteByteSize ... OAM の1スプライトのバイト数
	SpriteByteSize = 4
	// SpriteCount ... OAM のスプライトの数
	SpriteCount = 64
)

// lineSprite ... 次のラインに描くスプライト1個ぶんの取得結果
type lineSprite struct {
	x         byte
	attribute byte
	patternL  byte // 左端のドットが bit 7（左右反転は取得時に済ませる）
	patternH  byte
	isZero    bool // OAM の 0 番のスプライトか
}

// SpriteController ... OAM と、次のラインに描くスプライト
type SpriteController struct {
	oam []byte

	sprites []lineSprite // 次のラインに描くスプライト（OAM の番号の小さい順、最大8個）

	bus domain.Bus
}

// NewSpriteController ...
func NewSpriteController() *SpriteController {
	return &SpriteController{
		oam:     make([]byte, SpriteCount*SpriteByteSize),
		sprites: make([]lineSprite, 0, MaxSpriteCount),
	}
}

// SetBus ...
func (s *SpriteController) SetBus(bus domain.Bus) {
	s.bus = bus
}

// WriteOAM ...
func (s *SpriteController) WriteOAM(oamaddr uint8, b byte) {
	// 属性の bit 2〜4 は存在しない（読むと 0）
	if oamaddr%SpriteByteSize == 2 {
		b = b & 0xE3
	}
	s.oam[oamaddr] = b
}

// ReadOAM ...
func (s *SpriteController) ReadOAM(oamaddr uint8) byte {
	return s.oam[oamaddr]
}

// ClearLineSprites ... 次のラインに描くスプライトを無くす（プリレンダーラインではスプライト評価をしないため）
func (s *SpriteController) ClearLineSprites() {
	s.sprites = s.sprites[:0]
}

// EvaluateSprite ... scanline の次のラインに掛かるスプライトを OAM から最大8個選び、パターンを取得する
//
// OAM の Y は「Y + 1 のラインから描く」ので、scanline の次のライン（scanline + 1）に掛かるのは
// Y <= scanline < Y + 高さ のスプライト。9個目が見つかったら overflow を true で返す
func (s *SpriteController) EvaluateSprite(scanline uint16, spriteHeight int, patternTblIdx uint8) (overflow bool, err error) {
	s.sprites = s.sprites[:0]

	for n := 0; n < SpriteCount; n++ {
		idx := n * SpriteByteSize
		y := int(s.oam[idx])
		row := int(scanline) - y
		if row < 0 || row >= spriteHeight {
			continue
		}

		if len(s.sprites) >= MaxSpriteCount {
			overflow = true
			break
		}

		tileIndex := s.oam[idx+1]
		attribute := s.oam[idx+2]

		if (attribute & 0x80) == 0x80 {
			// 上下反転
			row = spriteHeight - 1 - row
		}

		var addr domain.Address
		if spriteHeight == 16 {
			// 8x16: タイル番号の bit 0 がパターンテーブル、bit 1〜7 が上半分のタイル（下半分は次のタイル）
			table := uint16(tileIndex&0x01) << 12
			tile := uint16(tileIndex & 0xFE)
			if row >= 8 {
				tile++
				row -= 8
			}
			addr = domain.Address(table | (tile << 4) | uint16(row))
		} else {
			addr = domain.Address((uint16(patternTblIdx) << 12) | (uint16(tileIndex) << 4) | uint16(row))
		}

		patternL, err := s.bus.ReadByPPU(addr)
		if err != nil {
			return false, fmt.Errorf("failed to fetch sprite pattern; sprite: %v: %w", n, err)
		}
		patternH, err := s.bus.ReadByPPU(addr | 0x0008)
		if err != nil {
			return false, fmt.Errorf("failed to fetch sprite pattern; sprite: %v: %w", n, err)
		}

		if (attribute & 0x40) == 0x40 {
			// 左右反転
			patternL = reverseBits(patternL)
			patternH = reverseBits(patternH)
		}

		s.sprites = append(s.sprites, lineSprite{
			x:         s.oam[idx+3],
			attribute: attribute,
			patternL:  patternL,
			patternH:  patternH,
			isZero:    n == 0,
		})
	}

	return overflow, nil
}

// MakePixel ... x のドットのスプライトのドットを返す
//
// 不透明なドットを持つスプライトのうち、OAM の番号が最も小さいものを返す。
// pixel はドットの値（0〜3、0 は透明）、paletteNo はスプライトパレットの番号（0〜3）、
// behindBackground は優先度（OAM 属性の bit 5）、isZero は OAM の 0 番のスプライトか
func (s *SpriteController) MakePixel(x int) (paletteNo byte, pixel byte, behindBackground bool, isZero bool) {
	for _, sp := range s.sprites {
		offset := x - int(sp.x)
		if offset < 0 || offset > 7 {
			continue
		}

		shift := 7 - uint(offset)
		pixel = ((sp.patternH>>shift)&0x01)<<1 | (sp.patternL>>shift)&0x01
		if pixel == 0 {
			continue
		}

		return sp.attribute & 0x03, pixel, (sp.attribute & 0x20) == 0x20, sp.isZero
	}

	return 0, 0, false, false
}

func reverseBits(b byte) byte {
	reversed := byte(0)

	for i := 0; i < 8; i++ {
		reversed = reversed << 1
		if (b & 0x01) == 0x01 {
			reversed = reversed | 0x01
		}
		b = b >> 1
	}

	return reversed
}
