package instruction

import (
	"nes-go/pkg/domain"
	"nes-go/pkg/impl/component"
	"nes-go/pkg/mock_domain"
	"testing"

	"go.uber.org/mock/gomock"
)

func TestFactoryGet(t *testing.T) {
	lda := domain.OpcodeProps[0xA9]
	ldx := domain.OpcodeProps[0xA2]
	tests := []struct {
		name     string
		change   func(f *Factory, ocp *domain.OpcodeProp) *domain.OpcodeProp // 1回目の Get のあとに変えるもの。2回目の Get に渡す OpcodeProp を返す
		wantSame bool
	}{
		{
			name:     "when nothing changes, reuse instruction",
			change:   func(_ *Factory, ocp *domain.OpcodeProp) *domain.OpcodeProp { return ocp },
			wantSame: true,
		},
		{
			name: "when bus changes, make new instruction",
			change: func(f *Factory, ocp *domain.OpcodeProp) *domain.OpcodeProp {
				f.Bus = mock_domain.NewMockBus(gomock.NewController(t))
				return ocp
			},
		},
		{
			name: "when recorder changes, make new instruction",
			change: func(f *Factory, ocp *domain.OpcodeProp) *domain.OpcodeProp {
				f.Recorder = &domain.Recorder{}
				return ocp
			},
		},
		{
			name:   "when opcode prop changes, make new instruction",
			change: func(_ *Factory, _ *domain.OpcodeProp) *domain.OpcodeProp { return &ldx },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &Factory{Registers: component.NewCPURegisters(), Bus: mock_domain.NewMockBus(gomock.NewController(t)), Recorder: &domain.Recorder{}}
			first := f.Get(0xA9, &lda)
			second := f.Get(0xA9, tt.change(f, &lda))
			if (first == second) != tt.wantSame {
				t.Errorf("wrong reuse\ngot : %v\nwant: %v", first == second, tt.wantSame)
			}
		})
	}
}

func TestFetchAsOperand(t *testing.T) {
	tests := []struct {
		name   string
		opcode domain.Opcode
		want   []byte
	}{
		{name: "when implied, return no operand", opcode: 0xEA, want: []byte{}},
		{name: "when immediate, return 1 byte", opcode: 0xA9, want: []byte{0x11}},
		{name: "when absolute, return 2 bytes", opcode: 0xAD, want: []byte{0x11, 0x22}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			next := byte(0x11)
			f := &Factory{Registers: component.NewCPURegisters(), Recorder: &domain.Recorder{}, Fetch: func() (byte, error) {
				b := next
				next += 0x11
				return b, nil
			}}
			ocp := domain.OpcodeProps[tt.opcode]
			op, err := f.Get(tt.opcode, &ocp).FetchAsOperand()
			if err != nil {
				t.Fatal(err)
			}
			if string(op) != string(tt.want) {
				t.Errorf("wrong operand\ngot : %#v\nwant: %#v", op, tt.want)
			}
		})
	}
}
