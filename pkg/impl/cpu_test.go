package impl

import (
	"nes-go/pkg/domain"
	"testing"
)

// newTestCPU は newTestBus（PRG-ROM の各バイトはオフセットの下位8ビット）につないだ CPU を返す。
// ベクタは NMI = 0xFBFA、RESET = 0xFDFC、IRQ/BRK = 0xFFFE になる。
// RESET を済ませて PC = 0x8000（BRK 命令 0x00 がある）にしておく
func newTestCPU(t *testing.T) (*CPU, *Bus) {
	t.Helper()
	firstPC := uint16(0x8000)
	c := NewCPU(&firstPC).(*CPU)
	c.SetRecorder(&domain.Recorder{})
	b, _ := newTestBus(0x4000, nil, c, nil, nil)
	c.SetBus(b)
	if _, err := c.Run(); err != nil {
		t.Fatalf("failed to reset\nerr: %v", err)
	}
	return c, b
}

func TestCPUInterrupts(t *testing.T) {
	tests := []struct {
		name        string
		setup       func(c *CPU, b *Bus)
		wantCycle   int
		wantPC      uint16
		wantPushedP byte // スタックに積まれた P
		wantI       bool
	}{
		{
			// NMI は 7 サイクル。P は B = 0、bit 5 = 1 で積む
			name: "when NMI is received, jump to NMI vector in 7 cycles",
			setup: func(c *CPU, b *Bus) {
				c.registers.P.UpdateAll(0x00)
				c.ReceiveNMI(true)
			},
			wantCycle:   7,
			wantPC:      0xFBFA,
			wantPushedP: 0x20,
			wantI:       true,
		},
		{
			// IRQ 線が立っていなければ、I = 0 でも割り込まずに命令（BRK）を実行する。
			// BRK は2バイト後を積み、P は B = 1 で積む
			name: "when I flag is 0 and IRQ is not active, not interrupt and execute BRK",
			setup: func(c *CPU, b *Bus) {
				c.registers.P.UpdateAll(0x00)
			},
			wantCycle:   7,
			wantPC:      0xFFFE,
			wantPushedP: 0x30,
			wantI:       true,
		},
		{
			// IRQ は 7 サイクルで、IRQ のベクタ（BRK と共有）へ飛ぶ。P は B = 0、bit 5 = 1 で積む
			name: "when IRQ is active and I flag is 0, jump to IRQ vector in 7 cycles",
			setup: func(c *CPU, b *Bus) {
				c.registers.P.UpdateAll(0x00)
				c.ReceiveIRQ(true)
			},
			wantCycle:   7,
			wantPC:      0xFFFE,
			wantPushedP: 0x20,
			wantI:       true,
		},
		{
			// I = 1 なら IRQ を受けず、命令（BRK）を実行する。BRK なので P は B = 1 で積まれる
			name: "when IRQ is active and I flag is 1, not interrupt and execute BRK",
			setup: func(c *CPU, b *Bus) {
				c.registers.P.UpdateAll(0x04)
				c.ReceiveIRQ(true)
			},
			wantCycle:   7,
			wantPC:      0xFFFE,
			wantPushedP: 0x34,
			wantI:       true,
		},
		{
			// IRQ 線が下りていれば割り込まない
			name: "when IRQ becomes inactive, not interrupt and execute BRK",
			setup: func(c *CPU, b *Bus) {
				c.registers.P.UpdateAll(0x00)
				c.ReceiveIRQ(true)
				c.ReceiveIRQ(false)
			},
			wantCycle:   7,
			wantPC:      0xFFFE,
			wantPushedP: 0x30,
			wantI:       true,
		},
		{
			// NMI と IRQ が同時なら NMI が先
			name: "when NMI and IRQ are received at the same time, NMI is handled first",
			setup: func(c *CPU, b *Bus) {
				c.registers.P.UpdateAll(0x00)
				c.ReceiveIRQ(true)
				c.ReceiveNMI(true)
			},
			wantCycle:   7,
			wantPC:      0xFBFA,
			wantPushedP: 0x20,
			wantI:       true,
		},
		{
			// OAMDMA などで止まったサイクルを命令のサイクル数に足す
			name: "when bus has stall cycles, add them to cycles",
			setup: func(c *CPU, b *Bus) {
				c.registers.P.UpdateAll(0x04)
				b.stallCycles = 513
			},
			wantCycle:   7 + 513,
			wantPC:      0xFFFE,
			wantPushedP: 0x34,
			wantI:       true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, b := newTestCPU(t)
			tt.setup(c, b)
			sp := c.registers.S

			cycle, err := c.Run()
			if err != nil {
				t.Fatalf("failed to run\nerr: %v", err)
			}
			if cycle != tt.wantCycle {
				t.Errorf("wrong cycle\ngot : %v\nwant: %v", cycle, tt.wantCycle)
			}
			if c.registers.PC != tt.wantPC {
				t.Errorf("wrong PC\ngot : %#v\nwant: %#v", c.registers.PC, tt.wantPC)
			}
			if got := b.wram[0x0100|uint16(sp-2)]; got != tt.wantPushedP {
				t.Errorf("wrong pushed P\ngot : %#v\nwant: %#v", got, tt.wantPushedP)
			}
			if c.registers.P.InterruptDisable != tt.wantI {
				t.Errorf("wrong I flag\ngot : %v\nwant: %v", c.registers.P.InterruptDisable, tt.wantI)
			}
		})
	}
}

func TestCPUIRQIsLevelTriggered(t *testing.T) {
	tests := []struct {
		name   string
		active bool // 1回目の割り込みのあと IRQ 線を立てたままにするか
		wantPC uint16
	}{
		{
			// IRQ はレベルで受けるので、線が立ったままなら I を 0 に戻したあと再び割り込む
			name:   "when IRQ stays active, interrupt again after I flag is cleared",
			active: true,
			wantPC: 0xFFFE,
		},
		{
			// 線が下りていれば、I を 0 に戻しても割り込まずに 0xFFFE の命令（0xFE = INC abs,X、3バイト）を実行する。
			// PC は 0xFFFF を越えて 0x0001 になる
			name:   "when IRQ becomes inactive, not interrupt again",
			active: false,
			wantPC: 0x0001,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := newTestCPU(t)
			c.registers.P.UpdateAll(0x00)
			c.ReceiveIRQ(true)
			if _, err := c.Run(); err != nil {
				t.Fatalf("failed to run\nerr: %v", err)
			}

			// 割り込みハンドラが RTI などで I を 0 に戻した状態を作る
			c.registers.P.UpdateI(false)
			c.ReceiveIRQ(tt.active)
			sp := c.registers.S
			if _, err := c.Run(); err != nil {
				t.Fatalf("failed to run\nerr: %v", err)
			}

			if c.registers.PC != tt.wantPC {
				t.Errorf("wrong PC\ngot : %#v\nwant: %#v", c.registers.PC, tt.wantPC)
			}
			wantPushed := tt.active
			if gotPushed := c.registers.S != sp; gotPushed != wantPushed {
				t.Errorf("wrong pushed\ngot : %v\nwant: %v", gotPushed, wantPushed)
			}
		})
	}
}

func TestCPUBRKReturnAddress(t *testing.T) {
	tests := []struct {
		name     string
		wantHigh byte
		wantLow  byte
	}{
		// BRK（0x8000）の戻り先は2バイト後の 0x8002
		{name: "when BRK at 0x8000, push return address 0x8002", wantHigh: 0x80, wantLow: 0x02},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, b := newTestCPU(t)
			sp := c.registers.S
			if _, err := c.Run(); err != nil {
				t.Fatalf("failed to run\nerr: %v", err)
			}
			if got := b.wram[0x0100|uint16(sp)]; got != tt.wantHigh {
				t.Errorf("wrong high byte\ngot : %#v\nwant: %#v", got, tt.wantHigh)
			}
			if got := b.wram[0x0100|uint16(sp-1)]; got != tt.wantLow {
				t.Errorf("wrong low byte\ngot : %#v\nwant: %#v", got, tt.wantLow)
			}
		})
	}
}
