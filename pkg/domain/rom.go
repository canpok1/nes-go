package domain

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"nes-go/pkg/log"
	"os"
)

// INESHeader ...
// 仕様: https://wiki.nesdev.com/w/index.php/INES
type INESHeader struct {
	PRGROMSize uint8     // 4: Size of PRG ROM in 16 KB units
	CHRROMSize uint8     // 5: Size of CHR ROM in 8 KB units (Value 0 means the board uses CHR RAM)
	Mirroring  Mirroring // 6: bit 0（bit 3 が 1 なら4画面）
	MapperNo   uint8     // 6 の上位4ビット（下位）と 7 の上位4ビット（上位）
	HasTrainer bool      // 6: bit 2（ヘッダと PRG-ROM の間に 512 バイトのトレーナーがある）
}

// Mirroring ... ネームテーブルのミラーリング
type Mirroring uint8

const (
	// MirroringHorizontal ... 水平ミラーリング（$2000=$2400、$2800=$2C00）
	MirroringHorizontal Mirroring = iota
	// MirroringVertical ... 垂直ミラーリング（$2000=$2800、$2400=$2C00）
	MirroringVertical
	// MirroringFourScreen ... 4画面（カートリッジが VRAM を足して4面を独立に持つ）
	MirroringFourScreen
)

// PRGROM ...
type PRGROM []byte

// CHRROM ...
type CHRROM []byte

// GetTilePattern ...
func (c *CHRROM) GetTilePattern(patternTblIdx, no uint8) *TilePattern {
	begin := uint16(no) * 0x0010
	if patternTblIdx == 1 {
		begin = 0x1000 + begin
	}
	end := begin + 0x000F + 1
	s := TilePattern((*c)[begin:end])
	return &s
}

// ROM ...
type ROM struct {
	Header *INESHeader
	Prgrom *PRGROM
	Chrrom *CHRROM
}

func readFile(p string) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, fmt.Errorf("failed to open rom\nromPath: %#v\nerr: %w", p, err)
	}
	// 読み取りだけなので、Close のエラーは結果に影響しない
	defer func() { _ = f.Close() }()

	b, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("failed to open rom\nromPath: %#v\nerr: %w", p, err)
	}
	return b, nil
}

func parseINESHeader(rom []byte) (*INESHeader, error) {
	if rom == nil {
		return nil, errors.New("failed to parse, rom is nil")
	}
	if len(rom) < 6 {
		return nil, errors.New("failed to parse, rom is too short")
	}

	prg := uint8(rom[4])
	chr := uint8(rom[5])

	var flags6, flags7 byte
	if len(rom) >= 8 {
		flags6 = rom[6]
		flags7 = rom[7]
	} else if len(rom) == 7 {
		flags6 = rom[6]
	}

	mirroring := MirroringHorizontal
	if flags6&0x01 == 0x01 {
		mirroring = MirroringVertical
	}
	if flags6&0x08 == 0x08 {
		mirroring = MirroringFourScreen
	}

	return &INESHeader{
		PRGROMSize: prg,
		CHRROMSize: chr,
		Mirroring:  mirroring,
		MapperNo:   (flags7 & 0xF0) | (flags6 >> 4),
		HasTrainer: flags6&0x04 == 0x04,
	}, nil
}

func parseROM(rom []byte) (*ROM, error) {
	h, err := parseINESHeader(rom)
	if err != nil {
		return nil, err
	}

	log.Trace("rom header: %#v", h)

	// トレーナーがあれば PRG-ROM はその後ろ（マッパー0 ではトレーナーの中身は使わない）
	begin := 0x0010
	if h.HasTrainer {
		begin += 0x0200
	}
	prgromEnd := begin + int(h.PRGROMSize)*0x4000
	chrromEnd := prgromEnd + int(h.CHRROMSize)*0x2000
	if len(rom) < chrromEnd {
		return nil, fmt.Errorf("failed to parse, rom is shorter than header says; size: %#v, want: %#v", len(rom), chrromEnd)
	}

	log.Trace("prg-rom byte index: %#v-%#v", begin, (prgromEnd - 1))
	log.Trace("chr-rom byte index: %#v-%#v", prgromEnd, (chrromEnd - 1))

	p := PRGROM(rom[begin:prgromEnd])
	c := CHRROM(rom[prgromEnd:chrromEnd])
	return &ROM{
		Header: h,
		Prgrom: &p,
		Chrrom: &c,
	}, nil
}

// FetchROM ...
func FetchROM(romPath string) (*ROM, error) {
	log.Trace("fetch[rom]: %v", romPath)
	f, err := readFile(romPath)
	if err != nil {
		return nil, fmt.Errorf("failed fetch rom: %w", err)
	}

	r, err := parseROM(f)
	if err != nil {
		return nil, fmt.Errorf("failed fetch rom: %w", err)
	}

	return r, nil
}

// ParseROM ... ファイルから読んだ ROM の中身（iNES 形式）を解析する。ファイルを開けない環境（ブラウザ）で使う
func ParseROM(data []byte) (*ROM, error) {
	r, err := parseROM(data)
	if err != nil {
		return nil, fmt.Errorf("failed to parse rom: %w", err)
	}
	return r, nil
}

// Hash ... ROM の中身（PRG-ROM と CHR-ROM。iNES のヘッダとトレーナーは含めない）の SHA-256。状態のファイルがどの ROM のものかを確かめるのに使う
func (r *ROM) Hash() [32]byte {
	h := sha256.New()
	if r.Prgrom != nil {
		h.Write(*r.Prgrom)
	}
	if r.Chrrom != nil {
		h.Write(*r.Chrrom)
	}
	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	return sum
}
