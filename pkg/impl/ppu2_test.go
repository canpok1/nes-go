package impl

// PPU2 のレジスタ（0x2000〜0x2007, 0x4014）の読み書きのテスト（docs/spec/ppu.md）

import (
	"nes-go/pkg/domain"
	"reflect"
	"testing"
)

// ppuBusAccess は fakePPUBus が受けた PPU メモリへのアクセス1回分。
type ppuBusAccess struct {
	write bool
	addr  domain.Address
	data  byte
}

// fakePPUBus は PPU2 のテスト用の手書きのフェイク。
// PPU メモリへのアクセスを記録し、読み出しには readData を返す。
// テストで使わないメソッドは埋め込んだ nil の domain.Bus に委ねる（呼ばれると panic する）。
type fakePPUBus struct {
	domain.Bus
	accesses []ppuBusAccess
	readData byte
}

func (f *fakePPUBus) ReadByPPU(addr domain.Address) (byte, error) {
	f.accesses = append(f.accesses, ppuBusAccess{write: false, addr: addr, data: f.readData})
	return f.readData, nil
}

func (f *fakePPUBus) ReadByCPU(addr domain.Address) (byte, error) {
	// OAMDMA の転送元。アドレスの下位バイトを返す
	return byte(addr & 0x00FF), nil
}

func (f *fakePPUBus) SendNMI(active bool) {}

func (f *fakePPUBus) WriteByPPU(addr domain.Address, data byte) error {
	f.accesses = append(f.accesses, ppuBusAccess{write: true, addr: addr, data: data})
	return nil
}

// ppuRegisterOp は PPU レジスタへの読み書き1回分。
type ppuRegisterOp struct {
	write bool
	addr  domain.Address
	data  byte // write のときに書く値
}

func writeOp(addr domain.Address, data byte) ppuRegisterOp {
	return ppuRegisterOp{write: true, addr: addr, data: data}
}

func readOp(addr domain.Address) ppuRegisterOp {
	return ppuRegisterOp{write: false, addr: addr}
}

// runPPURegisterOps は ops を順に実行し、読み出した値を返す。
func runPPURegisterOps(t *testing.T, p *PPU2, ops []ppuRegisterOp) []byte {
	t.Helper()
	reads := []byte{}
	for _, op := range ops {
		if op.write {
			if err := p.WriteRegisters(op.addr, op.data); err != nil {
				t.Fatalf("failed to write\naddr: %#v\nerr: %v", op.addr, err)
			}
			continue
		}
		data, err := p.ReadRegisters(op.addr)
		if err != nil {
			t.Fatalf("failed to read\naddr: %#v\nerr: %v", op.addr, err)
		}
		reads = append(reads, data)
	}
	return reads
}

func TestPPU2PPUDATAAccess(t *testing.T) {
	tests := []struct {
		name         string
		ops          []ppuRegisterOp
		wantAccesses []ppuBusAccess
	}{
		{
			name: "when write PPUADDR 0x21,0x08 and PPUDATA twice, write 0x2108 and 0x2109",
			ops:  []ppuRegisterOp{writeOp(0x2006, 0x21), writeOp(0x2006, 0x08), writeOp(0x2007, 0xA1), writeOp(0x2007, 0xA2)},
			wantAccesses: []ppuBusAccess{
				{write: true, addr: 0x2108, data: 0xA1},
				{write: true, addr: 0x2109, data: 0xA2},
			},
		},
		{
			name: "when PPUCTRL increment mode is 1, increment PPUADDR by 32",
			ops:  []ppuRegisterOp{writeOp(0x2000, 0x04), writeOp(0x2006, 0x21), writeOp(0x2006, 0x08), writeOp(0x2007, 0xA1), writeOp(0x2007, 0xA2)},
			wantAccesses: []ppuBusAccess{
				{write: true, addr: 0x2108, data: 0xA1},
				{write: true, addr: 0x2128, data: 0xA2},
			},
		},
		{
			name: "when write PPUADDR via mirror 0x200E, same as 0x2006",
			ops:  []ppuRegisterOp{writeOp(0x200E, 0x3F), writeOp(0x200E, 0x00), writeOp(0x200F, 0x0F)},
			wantAccesses: []ppuBusAccess{
				{write: true, addr: 0x3F00, data: 0x0F},
			},
		},
		{
			// PPUADDR の1回目は下位6ビットだけを使う（0xA6 & 0x3F = 0x26）
			name: "when write PPUADDR 0xA6,0x54, pass 0x2654 to bus with 14-bit mask",
			ops:  []ppuRegisterOp{writeOp(0x2006, 0xA6), writeOp(0x2006, 0x54), writeOp(0x2007, 0x01)},
			wantAccesses: []ppuBusAccess{
				{write: true, addr: 0x2654, data: 0x01},
			},
		},
		{
			name: "when PPUADDR is 0x3FFF, increment wraps to 0x0000",
			ops:  []ppuRegisterOp{writeOp(0x2006, 0x3F), writeOp(0x2006, 0xFF), writeOp(0x2007, 0x01), writeOp(0x2007, 0x02)},
			wantAccesses: []ppuBusAccess{
				{write: true, addr: 0x3FFF, data: 0x01},
				{write: true, addr: 0x0000, data: 0x02},
			},
		},
		{
			// PPUSTATUS を読むと w が 0 に戻るので、0x3F を書いたあと読み、0x21,0x08 を書くと 0x2108 になる
			name: "when read PPUSTATUS between PPUADDR writes, write toggle is reset",
			ops:  []ppuRegisterOp{writeOp(0x2006, 0x3F), readOp(0x2002), writeOp(0x2006, 0x21), writeOp(0x2006, 0x08), writeOp(0x2007, 0x01)},
			wantAccesses: []ppuBusAccess{
				{write: true, addr: 0x2108, data: 0x01},
			},
		},
		{
			// PPUSCROLL と PPUADDR は w を共有する
			name: "when write PPUSCROLL once and PPUADDR twice, 1st PPUADDR write is treated as 2nd write",
			ops:  []ppuRegisterOp{writeOp(0x2005, 0x00), writeOp(0x2006, 0x21), writeOp(0x2006, 0x23), writeOp(0x2006, 0x45), writeOp(0x2007, 0x01)},
			wantAccesses: []ppuBusAccess{
				{write: true, addr: 0x2345, data: 0x01},
			},
		},
		{
			name: "when read PPUDATA twice, read 0x2108 and 0x2109",
			ops:  []ppuRegisterOp{writeOp(0x2006, 0x21), writeOp(0x2006, 0x08), readOp(0x2007), readOp(0x2007)},
			wantAccesses: []ppuBusAccess{
				{write: false, addr: 0x2108, data: 0x5A},
				{write: false, addr: 0x2109, data: 0x5A},
			},
		},
		{
			// パレットを読むと、バッファにはパレットの「下」のネームテーブル（アドレス - 0x1000）の値が入る
			name: "when read PPUDATA from palette, also read name table under the palette",
			ops:  []ppuRegisterOp{writeOp(0x2006, 0x3F), writeOp(0x2006, 0x01), readOp(0x2007)},
			wantAccesses: []ppuBusAccess{
				{write: false, addr: 0x3F01, data: 0x5A},
				{write: false, addr: 0x2F01, data: 0x5A},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bus := &fakePPUBus{readData: 0x5A}
			p := NewPPU2().(*PPU2)
			p.SetBus(bus)

			runPPURegisterOps(t, p, tt.ops)

			if !reflect.DeepEqual(bus.accesses, tt.wantAccesses) {
				t.Errorf("wrong bus accesses\ngot : %#v\nwant: %#v", bus.accesses, tt.wantAccesses)
			}
		})
	}
}

func TestPPU2ReadRegisters(t *testing.T) {
	tests := []struct {
		name      string
		readData  byte // Bus の ReadByPPU が返す値（省略時は 0x5A）
		setup     func(p *PPU2)
		ops       []ppuRegisterOp
		wantReads []byte
	}{
		{
			// 0x3F00 未満の読み出しは1回遅れて返る（最初の1回はバッファの初期値 0）
			name:      "when read PPUDATA, return previous value from read buffer",
			ops:       []ppuRegisterOp{writeOp(0x2006, 0x21), writeOp(0x2006, 0x08), readOp(0x2007), readOp(0x2007)},
			wantReads: []byte{0x00, 0x5A},
		},
		{
			// パレットはすぐに返す。上位2ビットはオープンバス（I/O ラッチ）
			name:      "when read PPUDATA from palette, return value immediately with open bus in upper 2 bits",
			readData:  0x2A,
			ops:       []ppuRegisterOp{writeOp(0x2006, 0x3F), writeOp(0x2006, 0xC0), readOp(0x2007)},
			wantReads: []byte{0xEA},
		},
		{
			name:      "when VBlank has started, PPUSTATUS returns 0x80 and then 0x00",
			setup:     func(p *PPU2) { p.registers.PPUStatus.VBlankHasStarted = true },
			ops:       []ppuRegisterOp{readOp(0x2002), readOp(0x2002)},
			wantReads: []byte{0x80, 0x00},
		},
		{
			name:      "when VBlank has started, PPUSTATUS via mirror 0x3FFA returns 0x80",
			setup:     func(p *PPU2) { p.registers.PPUStatus.VBlankHasStarted = true },
			ops:       []ppuRegisterOp{readOp(0x3FFA)},
			wantReads: []byte{0x80},
		},
		{
			// スプライト0ヒットは PPUSTATUS を読んでも下りない
			name:      "when sprite 0 hit, PPUSTATUS returns 0x40 and keeps it",
			setup:     func(p *PPU2) { p.registers.PPUStatus.SpriteZeroHit = true },
			ops:       []ppuRegisterOp{readOp(0x2002), readOp(0x2002)},
			wantReads: []byte{0x40, 0x40},
		},
		{
			// 下位5ビットはオープンバス（最後に書いた値）
			name:      "when read PPUSTATUS after write 0x1F, lower 5 bits are open bus",
			ops:       []ppuRegisterOp{writeOp(0x2001, 0x1F), readOp(0x2002)},
			wantReads: []byte{0x1F},
		},
		{
			// 書き込み専用のレジスタを読むとオープンバス（最後に書いた値）が返る
			name:      "when write 0xFF to PPUCTRL and read it, return open bus 0xFF",
			ops:       []ppuRegisterOp{writeOp(0x2000, 0xFF), readOp(0x2000)},
			wantReads: []byte{0xFF},
		},
		{
			name:      "when write OAMADDR 0x10 and OAMDATA and read OAMADDR, return open bus",
			ops:       []ppuRegisterOp{writeOp(0x2003, 0x10), writeOp(0x2004, 0xAB), readOp(0x2003)},
			wantReads: []byte{0xAB},
		},
		{
			name:      "when read OAMDATA after writing it, return the written value",
			ops:       []ppuRegisterOp{writeOp(0x2003, 0x10), writeOp(0x2004, 0xAB), writeOp(0x2003, 0x10), readOp(0x2004), readOp(0x2004)},
			wantReads: []byte{0xAB, 0xAB},
		},
		{
			// 属性（各スプライトの 2 バイト目）の bit 2〜4 は存在しない
			name:      "when write 0xFF to sprite attribute and read it, return 0xE3",
			ops:       []ppuRegisterOp{writeOp(0x2003, 0x02), writeOp(0x2004, 0xFF), writeOp(0x2003, 0x02), readOp(0x2004)},
			wantReads: []byte{0xE3},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			readData := tt.readData
			if readData == 0 {
				readData = 0x5A
			}
			bus := &fakePPUBus{readData: readData}
			p := NewPPU2().(*PPU2)
			p.SetBus(bus)
			if tt.setup != nil {
				tt.setup(p)
			}

			got := runPPURegisterOps(t, p, tt.ops)

			if !reflect.DeepEqual(got, tt.wantReads) {
				t.Errorf("wrong reads\ngot : %#v\nwant: %#v", got, tt.wantReads)
			}
		})
	}
}

func TestPPU2RegistersAddressError(t *testing.T) {
	tests := []struct {
		name       string
		write      bool
		addr       domain.Address
		wantErrMsg string
	}{
		{
			name:       "when read 0x0002 (out of range), return error",
			addr:       0x0002,
			wantErrMsg: "failed to read ppu register, address is out of range; addr: 0x2",
		},
		{
			name:       "when write 0x4000 (out of range), return error",
			write:      true,
			addr:       0x4000,
			wantErrMsg: "failed to write ppu register, address is out of range; addr: 0x4000",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewPPU2().(*PPU2)
			p.SetBus(&fakePPUBus{})

			var err error
			if tt.write {
				err = p.WriteRegisters(tt.addr, 0x00)
			} else {
				_, err = p.ReadRegisters(tt.addr)
			}
			if err == nil || err.Error() != tt.wantErrMsg {
				t.Errorf("wrong error\ngot : %v\nwant: %v", err, tt.wantErrMsg)
			}
		})
	}
}

func TestPPU2WriteOAMDMA(t *testing.T) {
	tests := []struct {
		name    string
		oamAddr byte
		want    map[byte]byte // OAM のアドレス → 値
	}{
		{
			name:    "when OAMADDR is 0, copy 0xXX00-0xXXFF to OAM 0x00-0xFF",
			oamAddr: 0x00,
			want:    map[byte]byte{0x00: 0x00, 0x01: 0x01, 0x1E: 0x02, 0xFF: 0xFF}, // 0x1E は属性なので bit 2〜4 が落ちる
		},
		{
			// OAMADDR から書き始め、0xFF の次は 0x00 に戻る
			name:    "when OAMADDR is 0x10, copy starts at OAM 0x10",
			oamAddr: 0x10,
			want:    map[byte]byte{0x10: 0x00, 0x11: 0x01, 0x0F: 0xFF},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewPPU2().(*PPU2)
			p.SetBus(&fakePPUBus{})
			p.registers.OAMAddr = tt.oamAddr

			if err := p.WriteRegisters(0x4014, 0x02); err != nil {
				t.Fatalf("failed to write\nerr: %v", err)
			}
			if p.registers.OAMDMA != 0x02 {
				t.Errorf("wrong OAMDMA\ngot : %#v\nwant: %#v", p.registers.OAMDMA, 0x02)
			}
			for addr, want := range tt.want {
				if got := p.spController.ReadOAM(addr); got != want {
					t.Errorf("wrong OAM\naddr: %#v\ngot : %#v\nwant: %#v", addr, got, want)
				}
			}
		})
	}
}

func TestPPU2RenderPixel(t *testing.T) {
	type sprite struct {
		index int  // OAM の番号
		attr  byte // 属性（パレット・優先度）
	}
	tests := []struct {
		name        string
		mask        byte    // PPUMASK
		bgPattern   byte    // BG の左端のドットの値（0〜3）
		bgPalette   byte    // BG のパレット番号
		sprite      *sprite // nil ならスプライトなし。スプライトのドットはすべて値 3
		x           int
		wantPalette domain.Address // 読んだパレットのアドレス
		wantHit     bool
	}{
		{
			name:        "when BG and sprite are transparent, use backdrop 0x3F00",
			mask:        0x1E,
			x:           100,
			wantPalette: 0x3F00,
		},
		{
			name:        "when only BG is opaque, use BG palette",
			mask:        0x1E,
			bgPattern:   2,
			bgPalette:   1,
			x:           100,
			wantPalette: 0x3F06,
		},
		{
			name:        "when sprite is in front of BG, use sprite palette",
			mask:        0x1E,
			bgPattern:   2,
			bgPalette:   1,
			sprite:      &sprite{index: 1, attr: 0x02},
			x:           100,
			wantPalette: 0x3F1B,
		},
		{
			// 優先度が後ろのスプライトは BG に隠れるが、0 番ならスプライト0ヒットは立つ
			name:        "when sprite 0 is behind opaque BG, use BG palette and set sprite 0 hit",
			mask:        0x1E,
			bgPattern:   1,
			bgPalette:   3,
			sprite:      &sprite{index: 0, attr: 0x20},
			x:           100,
			wantPalette: 0x3F0D,
			wantHit:     true,
		},
		{
			name:        "when sprite is behind transparent BG, use sprite palette",
			mask:        0x1E,
			sprite:      &sprite{index: 1, attr: 0x21},
			x:           100,
			wantPalette: 0x3F17,
		},
		{
			name:        "when sprite 0 overlaps transparent BG, sprite 0 hit is not set",
			mask:        0x1E,
			sprite:      &sprite{index: 0, attr: 0x00},
			x:           100,
			wantPalette: 0x3F13,
		},
		{
			// PPUMASK の bit 1・2 が 0 なら左端 8 ドットの BG とスプライトを隠す
			name:        "when left 8 pixels are masked and x is 3, use backdrop and sprite 0 hit is not set",
			mask:        0x18,
			bgPattern:   1,
			sprite:      &sprite{index: 0, attr: 0x00},
			x:           3,
			wantPalette: 0x3F00,
		},
		{
			name:        "when x is 255, sprite 0 hit is not set",
			mask:        0x1E,
			bgPattern:   1,
			sprite:      &sprite{index: 0, attr: 0x00},
			x:           255,
			wantPalette: 0x3F13,
		},
		{
			name:        "when sprite rendering is disabled, sprite is not drawn",
			mask:        0x0A,
			bgPattern:   1,
			sprite:      &sprite{index: 0, attr: 0x00},
			x:           100,
			wantPalette: 0x3F01,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// パターンテーブルを読むと 0xFF（スプライトのドットはすべて値 3）
			bus := &fakePPUBus{readData: 0xFF}
			p := NewPPU2().(*PPU2)
			p.SetBus(bus)
			p.registers.PPUMask.UpdateAll(tt.mask)

			// BG: シフトレジスタの上位8ビットに、左端のドットが bgPattern のタイルを入れる
			p.bgController.NextTilePatternL = (tt.bgPattern & 0x01) << 7
			p.bgController.NextTilePatternH = (tt.bgPattern & 0x02) << 6
			p.bgController.NextAttribute = tt.bgPalette
			p.bgController.SetupNextData()
			for i := 0; i < 8; i++ {
				p.bgController.Shift()
			}

			// スプライト: OAM を画面外で埋め、Y=9（ライン 10 に描く）・X=x に置く
			for i := 0; i < 256; i += 4 {
				p.spController.WriteOAM(uint8(i), 0xFF)
			}
			if tt.sprite != nil {
				base := uint8(tt.sprite.index * 4)
				p.spController.WriteOAM(base, 9)
				p.spController.WriteOAM(base+1, 0x00)
				p.spController.WriteOAM(base+2, tt.sprite.attr)
				p.spController.WriteOAM(base+3, byte(tt.x))
			}
			if _, err := p.spController.EvaluateSprite(9, 8, 0); err != nil {
				t.Fatalf("failed to evaluate sprite\nerr: %v", err)
			}

			p.scanline = 10
			p.dot = uint16(tt.x + 1)
			bus.accesses = nil
			if err := p.renderPixel(); err != nil {
				t.Fatalf("failed to render\nerr: %v", err)
			}

			if len(bus.accesses) != 1 || bus.accesses[0].addr != tt.wantPalette {
				t.Errorf("wrong palette access\ngot : %#v\nwant: %#v", bus.accesses, tt.wantPalette)
			}
			if p.registers.PPUStatus.SpriteZeroHit != tt.wantHit {
				t.Errorf("wrong sprite 0 hit\ngot : %v\nwant: %v", p.registers.PPUStatus.SpriteZeroHit, tt.wantHit)
			}
		})
	}
}

func TestPPU2FrameTiming(t *testing.T) {
	tests := []struct {
		name     string
		mask     byte
		frames   int // 進めるフレーム数（奇数フレームの短縮を含めて数える）
		wantDots int
	}{
		{
			// 描画が無効なら 1 フレームは 341 × 262 ドット
			name:     "when rendering is disabled, 2 frames are 341*262*2 dots",
			mask:     0x00,
			frames:   2,
			wantDots: 341 * 262 * 2,
		},
		{
			// 描画が有効なら奇数フレームは 1 ドット短い
			name:     "when rendering is enabled, 2 frames are 341*262*2-1 dots",
			mask:     0x18,
			frames:   2,
			wantDots: 341*262*2 - 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewPPU2().(*PPU2)
			p.SetBus(&fakePPUBus{})
			p.registers.PPUMask.UpdateAll(tt.mask)

			dots := 0
			frames := 0
			for frames < tt.frames {
				if err := p.run1Cycle(); err != nil {
					t.Fatalf("failed to run\nerr: %v", err)
				}
				p.nextDot()
				dots++
				if p.dot == 0 && p.scanline == 0 {
					frames++
				}
			}
			if dots != tt.wantDots {
				t.Errorf("wrong dots\ngot : %v\nwant: %v", dots, tt.wantDots)
			}
		})
	}
}

func TestPPU2RunReturnsScreen(t *testing.T) {
	tests := []struct {
		name       string
		scanline   uint16
		dot        uint16
		cycle      int
		wantScreen bool
	}{
		{
			name:       "when run stops at post-render line, it returns screen",
			scanline:   239,
			dot:        340,
			cycle:      1,
			wantScreen: true,
		},
		{
			// OAMDMA の停止などで1回に進めるドット数が多いとき
			name:       "when run passes over post-render line, it returns screen",
			scanline:   239,
			dot:        340,
			cycle:      341 * 3,
			wantScreen: true,
		},
		{
			name:       "when run does not reach post-render line, it returns nil",
			scanline:   238,
			dot:        0,
			cycle:      341,
			wantScreen: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewPPU2().(*PPU2)
			p.SetBus(&fakePPUBus{})
			p.SetRecorder(&domain.Recorder{})
			p.scanline = tt.scanline
			p.dot = tt.dot

			screen, err := p.Run(tt.cycle)
			if err != nil {
				t.Fatalf("failed to run\nerr: %v", err)
			}
			if got := screen != nil; got != tt.wantScreen {
				t.Errorf("wrong screen\ngot : %v\nwant: %v", got, tt.wantScreen)
			}
		})
	}
}

func TestPPU2VBlankAndNMI(t *testing.T) {
	tests := []struct {
		name       string
		scanline   uint16
		dot        uint16
		nmiEnable  bool
		wantVBlank bool
		wantNMI    []bool
	}{
		{
			name:       "when scanline 241 dot 1 and NMI enabled, set VBlank and send NMI",
			scanline:   241,
			dot:        1,
			nmiEnable:  true,
			wantVBlank: true,
			wantNMI:    []bool{true},
		},
		{
			name:       "when scanline 241 dot 1 and NMI disabled, set VBlank and send no NMI",
			scanline:   241,
			dot:        1,
			wantVBlank: true,
			wantNMI:    []bool{false},
		},
		{
			name:       "when pre-render line dot 1, clear VBlank",
			scanline:   261,
			dot:        1,
			nmiEnable:  true,
			wantVBlank: false,
			wantNMI:    []bool{false},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bus := &nmiRecordingBus{}
			p := NewPPU2().(*PPU2)
			p.SetBus(bus)
			p.registers.PPUCtrl.NMIEnable = tt.nmiEnable
			p.registers.PPUStatus.VBlankHasStarted = tt.scanline == 261
			p.registers.PPUStatus.SpriteZeroHit = true
			p.scanline = tt.scanline
			p.dot = tt.dot

			if err := p.run1Cycle(); err != nil {
				t.Fatalf("failed to run\nerr: %v", err)
			}
			if p.registers.PPUStatus.VBlankHasStarted != tt.wantVBlank {
				t.Errorf("wrong VBlank\ngot : %v\nwant: %v", p.registers.PPUStatus.VBlankHasStarted, tt.wantVBlank)
			}
			if !reflect.DeepEqual(bus.nmi, tt.wantNMI) {
				t.Errorf("wrong NMI\ngot : %v\nwant: %v", bus.nmi, tt.wantNMI)
			}
			if tt.scanline == 261 && p.registers.PPUStatus.SpriteZeroHit {
				t.Errorf("wrong sprite 0 hit\ngot : %v\nwant: %v", true, false)
			}
		})
	}
}

// nmiRecordingBus は SendNMI に渡された値を記録するフェイク
type nmiRecordingBus struct {
	fakePPUBus
	nmi []bool
}

func (b *nmiRecordingBus) SendNMI(active bool) {
	b.nmi = append(b.nmi, active)
}
