package component_test

import (
	"nes-go/pkg/domain"
	"nes-go/pkg/impl/component"
	"testing"
)

// fakePatternBus はパターンテーブルの読み出しだけを返すフェイク。
// 書いていないアドレスは 0 を返す。使わないメソッドは nil の domain.Bus に委ねる（呼ばれると panic する）
type fakePatternBus struct {
	domain.Bus
	memory map[domain.Address]byte
}

func (f *fakePatternBus) ReadByPPU(addr domain.Address) (byte, error) {
	return f.memory[addr], nil
}

// writeSprite は OAM の n 番にスプライトを書く
func writeSprite(c *component.SpriteController, n int, y, tile, attr, x byte) {
	base := uint8(n * component.SpriteByteSize)
	c.WriteOAM(base, y)
	c.WriteOAM(base+1, tile)
	c.WriteOAM(base+2, attr)
	c.WriteOAM(base+3, x)
}

type spritePixel struct {
	paletteNo byte
	pixel     byte
	behind    bool
	isZero    bool
}

func TestSpriteControllerEvaluateAndMakePixel(t *testing.T) {
	// タイル 0x01（テーブル 0）の行 0: 下位 0x80、上位 0x00 → 左端だけ値 1
	// タイル 0x01（テーブル 1）の行 2: 下位 0x01、上位 0x01 → 右端だけ値 3
	// タイル 0x03（テーブル 0）の行 1: 下位 0x00、上位 0x80 → 左端だけ値 2（8x16 の下半分に使う）
	memory := map[domain.Address]byte{
		0x0010: 0x80,
		0x1012: 0x01, 0x101A: 0x01,
		0x0039: 0x80,
	}

	tests := []struct {
		name          string
		setup         func(c *component.SpriteController)
		scanline      uint16
		height        int
		patternTblIdx uint8
		x             int
		want          spritePixel
		wantOverflow  bool
	}{
		{
			// OAM の Y=10 のスプライトは 11 ライン目から描く（scanline 10 の評価で次のライン 11 を選ぶ）
			name:     "when sprite Y is 10 and evaluate at scanline 10, draw row 0 at next line",
			setup:    func(c *component.SpriteController) { writeSprite(c, 0, 10, 0x01, 0x01, 20) },
			scanline: 10,
			height:   8,
			x:        20,
			want:     spritePixel{paletteNo: 1, pixel: 1, isZero: true},
		},
		{
			name:     "when evaluate at scanline 9, sprite Y 10 is not on next line",
			setup:    func(c *component.SpriteController) { writeSprite(c, 0, 10, 0x01, 0x01, 20) },
			scanline: 9,
			height:   8,
			x:        20,
			want:     spritePixel{},
		},
		{
			name:          "when pattern table is 1 and row is 2, use table 1",
			setup:         func(c *component.SpriteController) { writeSprite(c, 1, 8, 0x01, 0x22, 100) },
			scanline:      10,
			height:        8,
			patternTblIdx: 1,
			x:             107,
			want:          spritePixel{paletteNo: 2, pixel: 3, behind: true},
		},
		{
			// 左右反転で右端のドットが左端に来る
			name:          "when flipped horizontally, right edge pixel is drawn at left edge",
			setup:         func(c *component.SpriteController) { writeSprite(c, 1, 8, 0x01, 0x40, 100) },
			scanline:      10,
			height:        8,
			patternTblIdx: 1,
			x:             100,
			want:          spritePixel{paletteNo: 0, pixel: 3},
		},
		{
			// 上下反転で行 7 が行 0 になる（行 7 は 0 なので透明）
			name:     "when flipped vertically, row 0 is taken from row 7",
			setup:    func(c *component.SpriteController) { writeSprite(c, 0, 10, 0x01, 0x80, 20) },
			scanline: 10,
			height:   8,
			x:        20,
			want:     spritePixel{},
		},
		{
			// 8x16: タイル番号の bit 0 がテーブル（0x02 → テーブル 0）。上半分はタイル 0x02、下半分は 0x03。
			// 行 9 は下半分の行 1 なので、上位プレーンは 0x0039 を読む
			name:     "when 8x16 and row 9, use lower tile (tile+1) of the table in bit 0",
			setup:    func(c *component.SpriteController) { writeSprite(c, 0, 0, 0x02, 0x00, 50) },
			scanline: 9,
			height:   16,
			x:        50,
			want:     spritePixel{pixel: 2, isZero: true},
		},
		{
			// 番号の小さいスプライトが前に出る
			name: "when two sprites overlap, lower OAM index wins",
			setup: func(c *component.SpriteController) {
				writeSprite(c, 3, 10, 0x01, 0x03, 20)
				writeSprite(c, 5, 10, 0x01, 0x02, 20)
			},
			scanline: 10,
			height:   8,
			x:        20,
			want:     spritePixel{paletteNo: 3, pixel: 1},
		},
		{
			// 透明なドットは後ろのスプライトに譲る
			name: "when front sprite pixel is transparent, back sprite is drawn",
			setup: func(c *component.SpriteController) {
				writeSprite(c, 3, 10, 0x00, 0x03, 20)
				writeSprite(c, 5, 10, 0x01, 0x02, 20)
			},
			scanline: 10,
			height:   8,
			x:        20,
			want:     spritePixel{paletteNo: 2, pixel: 1},
		},
		{
			name: "when 9 sprites are on next line, only 8 are drawn and overflow is true",
			setup: func(c *component.SpriteController) {
				for n := 0; n < 9; n++ {
					writeSprite(c, n, 10, 0x01, 0x00, byte(n*10))
				}
			},
			scanline:     10,
			height:       8,
			x:            80,
			want:         spritePixel{},
			wantOverflow: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := component.NewSpriteController()
			c.SetBus(&fakePatternBus{memory: memory})
			// OAM を画面外（Y=0xFF）で埋めてから置く
			for n := 0; n < component.SpriteCount; n++ {
				writeSprite(c, n, 0xFF, 0, 0, 0)
			}
			tt.setup(c)

			overflow, err := c.EvaluateSprite(tt.scanline, tt.height, tt.patternTblIdx)
			if err != nil {
				t.Fatalf("unexpected error; %v", err)
			}
			paletteNo, pixel, behind, isZero := c.MakePixel(tt.x)
			got := spritePixel{paletteNo: paletteNo, pixel: pixel, behind: behind, isZero: isZero}
			if got != tt.want {
				t.Errorf("wrong pixel\ngot : %#v\nwant: %#v", got, tt.want)
			}
			if overflow != tt.wantOverflow {
				t.Errorf("wrong overflow\ngot : %v\nwant: %v", overflow, tt.wantOverflow)
			}
		})
	}
}

func TestSpriteControllerClearLineSprites(t *testing.T) {
	tests := []struct {
		name  string
		clear bool
		want  byte
	}{
		{name: "when not cleared, sprite is drawn", clear: false, want: 1},
		{name: "when cleared, nothing is drawn", clear: true, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := component.NewSpriteController()
			c.SetBus(&fakePatternBus{memory: map[domain.Address]byte{0x0010: 0x80}})
			writeSprite(c, 0, 10, 0x01, 0x00, 20)
			for n := 1; n < component.SpriteCount; n++ {
				writeSprite(c, n, 0xFF, 0, 0, 0)
			}
			if _, err := c.EvaluateSprite(10, 8, 0); err != nil {
				t.Fatalf("unexpected error; %v", err)
			}
			if tt.clear {
				c.ClearLineSprites()
			}
			if _, pixel, _, _ := c.MakePixel(20); pixel != tt.want {
				t.Errorf("wrong pixel\ngot : %v\nwant: %v", pixel, tt.want)
			}
		})
	}
}
