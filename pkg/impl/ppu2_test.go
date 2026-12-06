package impl

// PPU2 のレジスタ（0x2000〜0x2007, 0x4014）の読み書きの、現状の振る舞いを固定するテスト。
// 実機と違う振る舞い（既知のバグ・未実装）もそのまま期待値にしており、該当するケースには
// 「現状の振る舞い（実機と異なる）」とコメントで書いている。直すときはテストも一緒に直す
// （docs/development/roadmap.md の「既知の課題」）。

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
// pkg/mock_domain の MockBus は古く（ReadByRecorder が無い）domain.Bus を満たさないため使わない。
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
			// 現状の振る舞い（実機と異なる）: PPUADDR を 14 ビットでマスクせずに Bus へ渡す
			// （スーパーマリオが $8EBB の STA $2007 で落ちる原因）。実機では 0xA654 & 0x3FFF = 0x2654
			name: "when write PPUADDR 0xA6,0x54, pass 0xA654 to bus without 14-bit mask (known bug)",
			ops:  []ppuRegisterOp{writeOp(0x2006, 0xA6), writeOp(0x2006, 0x54), writeOp(0x2007, 0x01)},
			wantAccesses: []ppuBusAccess{
				{write: true, addr: 0xA654, data: 0x01},
			},
		},
		{
			// 現状の振る舞い（実機と異なる）: PPUADDR のインクリメントも 0x3FFF で折り返さない
			name: "when PPUADDR is 0x3FFF, increment to 0x4000 (known bug)",
			ops:  []ppuRegisterOp{writeOp(0x2006, 0x3F), writeOp(0x2006, 0xFF), writeOp(0x2007, 0x01), writeOp(0x2007, 0x02)},
			wantAccesses: []ppuBusAccess{
				{write: true, addr: 0x3FFF, data: 0x01},
				{write: true, addr: 0x4000, data: 0x02},
			},
		},
		{
			// 現状の振る舞い（実機と異なる）: PPUSTATUS を読むと内部レジスタ w はクリアされるが、
			// PPUDATA が使う PPUAddr の書き込み回数はクリアされない。
			// そのため 0x3F を書いたあと PPUSTATUS を読み、0x21,0x08 を書くと 0x3F21 になる（実機では 0x2108）
			name: "when read PPUSTATUS between PPUADDR writes, PPUAddr write count is not reset (known bug)",
			ops:  []ppuRegisterOp{writeOp(0x2006, 0x3F), readOp(0x2002), writeOp(0x2006, 0x21), writeOp(0x2006, 0x08), writeOp(0x2007, 0x01)},
			wantAccesses: []ppuBusAccess{
				{write: true, addr: 0x3F21, data: 0x01},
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
		setup     func(p *PPU2)
		ops       []ppuRegisterOp
		wantReads []byte
	}{
		{
			// 現状の振る舞い（実機と異なる）: PPUDATA の読み出しにバッファが無く、Bus の値をすぐ返す。
			// 実機では 0x3F00 未満の読み出しは1回遅れて返る
			name:      "when read PPUDATA, return bus data immediately without read buffer (known bug)",
			ops:       []ppuRegisterOp{writeOp(0x2006, 0x21), writeOp(0x2006, 0x08), readOp(0x2007)},
			wantReads: []byte{0x5A},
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
			// 現状の振る舞い（実機と異なる）: アドレスの範囲チェックの条件が && で常に偽のため、
			// 0x2000〜0x3FFF の外のアドレスもエラーにせず addr % 8 で畳む
			name:      "when read 0x0002 (out of range), treat it as PPUSTATUS (known bug)",
			setup:     func(p *PPU2) { p.registers.PPUStatus.VBlankHasStarted = true },
			ops:       []ppuRegisterOp{readOp(0x0002)},
			wantReads: []byte{0x80},
		},
		{
			// 現状の振る舞い（実機と異なる）: PPUCTRL は書き込み専用だが、読むと保持している値を返す。
			// UpdateAll はビット 0〜1（ネームテーブル）・5（スプライトサイズ）・6 を保持せず、
			// SpriteTileSelect をビット 2 として扱うため、0xFF を書くと 0x9C が返る
			name:      "when write 0xFF to PPUCTRL and read it, return 0x9C",
			ops:       []ppuRegisterOp{writeOp(0x2000, 0xFF), readOp(0x2000)},
			wantReads: []byte{0x9C},
		},
		{
			name:      "when write 0xFF to PPUMASK and read it, return 0xFF",
			ops:       []ppuRegisterOp{writeOp(0x2001, 0xFF), readOp(0x2001)},
			wantReads: []byte{0xFF},
		},
		{
			name:      "when write OAMADDR 0x10 and OAMDATA, OAMADDR becomes 0x11",
			ops:       []ppuRegisterOp{writeOp(0x2003, 0x10), writeOp(0x2004, 0xAB), readOp(0x2003)},
			wantReads: []byte{0x11},
		},
		{
			// 現状の振る舞い（実機と異なる）: OAMDATA の読み出しは OAM を読まず、常に 0 を返す
			name:      "when read OAMDATA after writing it, return 0x00 (known bug)",
			ops:       []ppuRegisterOp{writeOp(0x2003, 0x10), writeOp(0x2004, 0xAB), writeOp(0x2003, 0x10), readOp(0x2004)},
			wantReads: []byte{0x00},
		},
		{
			name:      "when write PPUSCROLL once and read it, return the 1st value",
			ops:       []ppuRegisterOp{writeOp(0x2005, 0x12), readOp(0x2005)},
			wantReads: []byte{0x12},
		},
		{
			name:      "when write PPUSCROLL twice and read it, return the 2nd value",
			ops:       []ppuRegisterOp{writeOp(0x2005, 0x12), writeOp(0x2005, 0x34), readOp(0x2005)},
			wantReads: []byte{0x34},
		},
		{
			name:      "when write PPUADDR once and read it, return the high byte",
			ops:       []ppuRegisterOp{writeOp(0x2006, 0x21), readOp(0x2006)},
			wantReads: []byte{0x21},
		},
		{
			name:      "when write PPUADDR twice and read it, return the low byte",
			ops:       []ppuRegisterOp{writeOp(0x2006, 0x21), writeOp(0x2006, 0x08), readOp(0x2006)},
			wantReads: []byte{0x08},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bus := &fakePPUBus{readData: 0x5A}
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

func TestPPU2WriteRegistersError(t *testing.T) {
	tests := []struct {
		name       string
		addr       domain.Address
		wantErrMsg string
	}{
		{
			name:       "when write PPUSTATUS, return read only error",
			addr:       0x2002,
			wantErrMsg: "PPURegister[PPUSTATUS] is read only; addr: 0x2002",
		},
		{
			name:       "when write PPUSTATUS via mirror 0x200A, return read only error",
			addr:       0x200A,
			wantErrMsg: "PPURegister[PPUSTATUS] is read only; addr: 0x200a",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewPPU2().(*PPU2)
			p.SetBus(&fakePPUBus{})

			err := p.WriteRegisters(tt.addr, 0x00)
			if err == nil {
				t.Fatalf("wrong error\ngot : %v\nwant: %v", err, tt.wantErrMsg)
			}
			if err.Error() != tt.wantErrMsg {
				t.Errorf("wrong error msg\ngot : %v\nwant: %v", err.Error(), tt.wantErrMsg)
			}
		})
	}
}

func TestPPU2WriteOAMDMA(t *testing.T) {
	tests := []struct {
		name string
		data byte
	}{
		{
			name: "when write 0x4014, store page and enable OAMDMA",
			data: 0x02,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewPPU2().(*PPU2)
			p.SetBus(&fakePPUBus{})

			if err := p.WriteRegisters(0x4014, tt.data); err != nil {
				t.Fatalf("failed to write\nerr: %v", err)
			}
			if p.registers.OAMDMA != tt.data {
				t.Errorf("wrong OAMDMA\ngot : %#v\nwant: %#v", p.registers.OAMDMA, tt.data)
			}
			if !p.enableOAMDMA {
				t.Errorf("wrong enableOAMDMA\ngot : %v\nwant: %v", p.enableOAMDMA, true)
			}
		})
	}
}
