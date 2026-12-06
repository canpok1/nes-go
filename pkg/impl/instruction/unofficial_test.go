package instruction

import (
	"nes-go/pkg/domain"
	"nes-go/pkg/impl/component"
	"nes-go/pkg/mock_domain"
	"testing"

	"go.uber.org/mock/gomock"
)

// cpuState は命令の前後で確かめるレジスタ
type cpuState struct {
	A, X, Y, S byte
	P          byte
}

// newUnofficialTestInstruction は opcode の命令を、memory を読み書きする Bus につないで作る
func newUnofficialTestInstruction(t *testing.T, opcode domain.Opcode, before cpuState, memory map[domain.Address]byte) (Instruction, *component.CPURegisters, *domain.Recorder) {
	t.Helper()
	ctrl := gomock.NewController(t)
	bus := mock_domain.NewMockBus(ctrl)
	bus.EXPECT().ReadByCPU(gomock.Any()).DoAndReturn(func(addr domain.Address) (byte, error) {
		return memory[addr], nil
	}).AnyTimes()
	bus.EXPECT().WriteByCPU(gomock.Any(), gomock.Any()).DoAndReturn(func(addr domain.Address, data byte) error {
		memory[addr] = data
		return nil
	}).AnyTimes()

	r := component.NewCPURegisters()
	r.A, r.X, r.Y, r.S = before.A, before.X, before.Y, before.S
	r.P.UpdateAll(before.P)
	r.PC = 0x8001 // オペコードを読んだ直後

	ocp := domain.OpcodeProps[opcode]
	rec := &domain.Recorder{}
	f := Factory{Registers: r, Bus: bus, Recorder: rec}
	return f.Make(&ocp), r, rec
}

func TestUnofficialInstructions(t *testing.T) {
	tests := []struct {
		name       string
		opcode     domain.Opcode
		op         []byte
		before     cpuState
		memory     map[domain.Address]byte
		want       cpuState
		wantCycle  int
		wantMemory map[domain.Address]byte
	}{
		{
			name:   "when ANC sets bit 7, copy N to C",
			opcode: 0x0B, op: []byte{0xF0},
			before:    cpuState{A: 0x8F, S: 0xFD, P: 0x24},
			want:      cpuState{A: 0x80, S: 0xFD, P: 0xA5},
			wantCycle: 2,
		},
		{
			name:   "when ALR, do AND then LSR and set C from bit 0",
			opcode: 0x4B, op: []byte{0x0F},
			before:    cpuState{A: 0x0B, S: 0xFD, P: 0x24},
			want:      cpuState{A: 0x05, S: 0xFD, P: 0x25},
			wantCycle: 2,
		},
		{
			// AND で $C0、C=1 を入れて ROR すると $E0。bit 6 = 1 なので C=1、bit 6 XOR bit 5 = 0 なので V=0
			name:   "when ARR, do AND then ROR and set C from bit 6 and V from bit 6 xor bit 5",
			opcode: 0x6B, op: []byte{0xC0},
			before:    cpuState{A: 0xFF, S: 0xFD, P: 0x25},
			want:      cpuState{A: 0xE0, S: 0xFD, P: 0xA5},
			wantCycle: 2,
		},
		{
			// AND で $40 を ROR すると $20。bit 6 = 0、bit 5 = 1 なので C=0、V=1
			name:   "when ARR result has bit 5 only, clear C and set V",
			opcode: 0x6B, op: []byte{0x40},
			before:    cpuState{A: 0x40, S: 0xFD, P: 0x24},
			want:      cpuState{A: 0x20, S: 0xFD, P: 0x64},
			wantCycle: 2,
		},
		{
			name:   "when XAA, store A OR magic AND X AND imm to A",
			opcode: 0x8B, op: []byte{0x3C},
			before:    cpuState{A: 0x00, X: 0x0F, S: 0xFD, P: 0x24},
			want:      cpuState{A: 0x0C, X: 0x0F, S: 0xFD, P: 0x24},
			wantCycle: 2,
		},
		{
			name:   "when LXA, store imm to A and X",
			opcode: 0xAB, op: []byte{0x81},
			before:    cpuState{A: 0x00, S: 0xFD, P: 0x26},
			want:      cpuState{A: 0x81, X: 0x81, S: 0xFD, P: 0xA4},
			wantCycle: 2,
		},
		{
			name:   "when AXS without borrow, store A AND X minus imm to X and set C",
			opcode: 0xCB, op: []byte{0x02},
			before:    cpuState{A: 0x0F, X: 0x07, S: 0xFD, P: 0x24},
			want:      cpuState{A: 0x0F, X: 0x05, S: 0xFD, P: 0x25},
			wantCycle: 2,
		},
		{
			name:   "when AXS with borrow, clear C",
			opcode: 0xCB, op: []byte{0x08},
			before:    cpuState{A: 0x0F, X: 0x07, S: 0xFD, P: 0x25},
			want:      cpuState{A: 0x0F, X: 0xFF, S: 0xFD, P: 0xA4},
			wantCycle: 2,
		},
		{
			name:   "when LAS, store M AND S to A, X and S",
			opcode: 0xBB, op: []byte{0x00, 0x03},
			before:    cpuState{Y: 0x10, S: 0xF3, P: 0x24},
			memory:    map[domain.Address]byte{0x0310: 0x3C},
			want:      cpuState{A: 0x30, X: 0x30, Y: 0x10, S: 0x30, P: 0x24},
			wantCycle: 4,
		},
		{
			name:   "when LAS crosses page, add 1 cycle",
			opcode: 0xBB, op: []byte{0xF8, 0x03},
			before:    cpuState{Y: 0x10, S: 0xFF, P: 0x24},
			memory:    map[domain.Address]byte{0x0408: 0x80},
			want:      cpuState{A: 0x80, X: 0x80, Y: 0x10, S: 0x80, P: 0xA4},
			wantCycle: 5,
		},
		{
			// $0300 + Y: 書く値は X AND ($03 + 1)
			name:   "when SHX, store X AND high byte plus 1",
			opcode: 0x9E, op: []byte{0x00, 0x03},
			before:     cpuState{X: 0xFF, Y: 0x10, S: 0xFD, P: 0x24},
			want:       cpuState{X: 0xFF, Y: 0x10, S: 0xFD, P: 0x24},
			wantCycle:  5,
			wantMemory: map[domain.Address]byte{0x0310: 0x04},
		},
		{
			// $02F8 + $10 = $0308 でページをまたぐと、上位バイトが書く値（X AND $03 = $03）に置き換わる
			name:   "when SHX crosses page, high byte of address becomes the stored value",
			opcode: 0x9E, op: []byte{0xF8, 0x02},
			before:     cpuState{X: 0x07, Y: 0x10, S: 0xFD, P: 0x24},
			want:       cpuState{X: 0x07, Y: 0x10, S: 0xFD, P: 0x24},
			wantCycle:  5,
			wantMemory: map[domain.Address]byte{0x0308: 0x03},
		},
		{
			name:   "when SHY, store Y AND high byte plus 1",
			opcode: 0x9C, op: []byte{0x00, 0x05},
			before:     cpuState{X: 0x01, Y: 0xFF, S: 0xFD, P: 0x24},
			want:       cpuState{X: 0x01, Y: 0xFF, S: 0xFD, P: 0x24},
			wantCycle:  5,
			wantMemory: map[domain.Address]byte{0x0501: 0x06},
		},
		{
			name:   "when AHX absolute Y, store A AND X AND high byte plus 1",
			opcode: 0x9F, op: []byte{0x00, 0x06},
			before:     cpuState{A: 0xFF, X: 0x0F, Y: 0x02, S: 0xFD, P: 0x24},
			want:       cpuState{A: 0xFF, X: 0x0F, Y: 0x02, S: 0xFD, P: 0x24},
			wantCycle:  5,
			wantMemory: map[domain.Address]byte{0x0602: 0x07},
		},
		{
			// ($10) = $0600、+ Y = $0602
			name:   "when AHX indirect indexed, store A AND X AND high byte plus 1",
			opcode: 0x93, op: []byte{0x10},
			before:     cpuState{A: 0xFF, X: 0xFF, Y: 0x02, S: 0xFD, P: 0x24},
			memory:     map[domain.Address]byte{0x0010: 0x00, 0x0011: 0x06},
			want:       cpuState{A: 0xFF, X: 0xFF, Y: 0x02, S: 0xFD, P: 0x24},
			wantCycle:  6,
			wantMemory: map[domain.Address]byte{0x0602: 0x07},
		},
		{
			name:   "when TAS, store A AND X to S and write A AND X AND high byte plus 1",
			opcode: 0x9B, op: []byte{0x00, 0x07},
			before:     cpuState{A: 0xF3, X: 0x3F, Y: 0x01, S: 0xFD, P: 0x24},
			want:       cpuState{A: 0xF3, X: 0x3F, Y: 0x01, S: 0x33, P: 0x24},
			wantCycle:  5,
			wantMemory: map[domain.Address]byte{0x0701: 0x00},
		},
		{
			name:   "when ANC 0x2B results zero, set Z and clear C",
			opcode: 0x2B, op: []byte{0x0F},
			before:    cpuState{A: 0xF0, S: 0xFD, P: 0x25},
			want:      cpuState{A: 0x00, S: 0xFD, P: 0x26},
			wantCycle: 2,
		},
		{
			name:   "when ALR results zero, set Z",
			opcode: 0x4B, op: []byte{0x01},
			before:    cpuState{A: 0x01, S: 0xFD, P: 0x24},
			want:      cpuState{A: 0x00, S: 0xFD, P: 0x27},
			wantCycle: 2,
		},
		{
			name:   "when ARR results zero, set Z",
			opcode: 0x6B, op: []byte{0x00},
			before:    cpuState{A: 0xFF, S: 0xFD, P: 0x24},
			want:      cpuState{A: 0x00, S: 0xFD, P: 0x26},
			wantCycle: 2,
		},
		{
			name:   "when XAA results negative, set N",
			opcode: 0x8B, op: []byte{0xF0},
			before:    cpuState{A: 0x00, X: 0x80, S: 0xFD, P: 0x24},
			want:      cpuState{A: 0x80, X: 0x80, S: 0xFD, P: 0xA4},
			wantCycle: 2,
		},
		{
			name:   "when AXS results zero, set Z and C",
			opcode: 0xCB, op: []byte{0x07},
			before:    cpuState{A: 0x0F, X: 0x07, S: 0xFD, P: 0x24},
			want:      cpuState{A: 0x0F, X: 0x00, S: 0xFD, P: 0x27},
			wantCycle: 2,
		},
		{
			name:   "when LAS results zero, set Z",
			opcode: 0xBB, op: []byte{0x00, 0x03},
			before:    cpuState{Y: 0x00, S: 0x0F, P: 0x24},
			memory:    map[domain.Address]byte{0x0300: 0xF0},
			want:      cpuState{A: 0x00, X: 0x00, S: 0x00, P: 0x26},
			wantCycle: 4,
		},
		{
			// $04F0 + $20 = $0510 でページをまたぐ。書く値は Y AND ($04 + 1) = $05 で、上位バイトも $05 になる
			name:   "when SHY crosses page, high byte of address becomes the stored value",
			opcode: 0x9C, op: []byte{0xF0, 0x04},
			before:     cpuState{X: 0x20, Y: 0x0F, S: 0xFD, P: 0x24},
			want:       cpuState{X: 0x20, Y: 0x0F, S: 0xFD, P: 0x24},
			wantCycle:  5,
			wantMemory: map[domain.Address]byte{0x0510: 0x05},
		},
		{
			// ($10) = $06F0、+ Y = $0710 でページをまたぐ。書く値は A AND X AND ($06 + 1) = $03
			name:   "when AHX indirect indexed crosses page, high byte of address becomes the stored value",
			opcode: 0x93, op: []byte{0x10},
			before:     cpuState{A: 0x0F, X: 0x33, Y: 0x20, S: 0xFD, P: 0x24},
			memory:     map[domain.Address]byte{0x0010: 0xF0, 0x0011: 0x06},
			want:       cpuState{A: 0x0F, X: 0x33, Y: 0x20, S: 0xFD, P: 0x24},
			wantCycle:  6,
			wantMemory: map[domain.Address]byte{0x0310: 0x03},
		},
		{
			// $02F0 + $20 = $0310 でページをまたぐ。書く値は A AND X AND ($02 + 1) = $03
			name:   "when TAS crosses page, high byte of address becomes the stored value",
			opcode: 0x9B, op: []byte{0xF0, 0x02},
			before:     cpuState{A: 0xFF, X: 0x07, Y: 0x20, S: 0xFD, P: 0x24},
			want:       cpuState{A: 0xFF, X: 0x07, Y: 0x20, S: 0x07, P: 0x24},
			wantCycle:  5,
			wantMemory: map[domain.Address]byte{0x0310: 0x03},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			memory := map[domain.Address]byte{}
			for k, v := range tt.memory {
				memory[k] = v
			}
			ins, r, rec := newUnofficialTestInstruction(t, tt.opcode, tt.before, memory)

			cycle, err := ins.Execute(tt.op)
			if err != nil {
				t.Fatalf("failed to execute\nerr: %v", err)
			}

			// 実行ログ（nestest 形式）に出るニーモニック
			if got, want := rec.Mnemonic, domain.OpcodeProps[tt.opcode].Mnemonic; got != want {
				t.Errorf("wrong recorder mnemonic\ngot : %v\nwant: %v", got, want)
			}

			got := cpuState{A: r.A, X: r.X, Y: r.Y, S: r.S, P: r.P.ToByte()}
			if got != tt.want {
				t.Errorf("wrong registers\ngot : %+v\nwant: %+v", got, tt.want)
			}
			if cycle != tt.wantCycle {
				t.Errorf("wrong cycle\ngot : %v\nwant: %v", cycle, tt.wantCycle)
			}
			for addr, want := range tt.wantMemory {
				if got, ok := memory[addr]; !ok || got != want {
					t.Errorf("wrong memory\naddr: %#04x\ngot : %#02x (written: %v)\nwant: %#02x", addr, got, ok, want)
				}
			}
		})
	}
}

func TestSTPKeepsPC(t *testing.T) {
	// STP は止まった状態を表すため、PC をこの命令の先頭に戻す
	tests := []struct {
		name   string
		opcode domain.Opcode
	}{
		{name: "when STP 0x02 is executed, PC returns to the opcode", opcode: 0x02},
		{name: "when STP 0x12 is executed, PC returns to the opcode", opcode: 0x12},
		{name: "when STP 0x22 is executed, PC returns to the opcode", opcode: 0x22},
		{name: "when STP 0x32 is executed, PC returns to the opcode", opcode: 0x32},
		{name: "when STP 0x42 is executed, PC returns to the opcode", opcode: 0x42},
		{name: "when STP 0x52 is executed, PC returns to the opcode", opcode: 0x52},
		{name: "when STP 0x62 is executed, PC returns to the opcode", opcode: 0x62},
		{name: "when STP 0x72 is executed, PC returns to the opcode", opcode: 0x72},
		{name: "when STP 0x92 is executed, PC returns to the opcode", opcode: 0x92},
		{name: "when STP 0xB2 is executed, PC returns to the opcode", opcode: 0xB2},
		{name: "when STP 0xD2 is executed, PC returns to the opcode", opcode: 0xD2},
		{name: "when STP 0xF2 is executed, PC returns to the opcode", opcode: 0xF2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := domain.OpcodeProps[tt.opcode].Mnemonic; got != domain.STP {
				t.Fatalf("wrong mnemonic\ngot : %v\nwant: %v", got, domain.STP)
			}
			ins, r, _ := newUnofficialTestInstruction(t, tt.opcode, cpuState{S: 0xFD, P: 0x24}, map[domain.Address]byte{})
			if _, err := ins.Execute(nil); err != nil {
				t.Fatalf("failed to execute\nerr: %v", err)
			}
			if r.PC != 0x8000 {
				t.Errorf("wrong PC\ngot : %#04x\nwant: %#04x", r.PC, 0x8000)
			}
		})
	}
}
