package component

import (
	"fmt"

	"nes-go/pkg/log"
)

// CPURegisters ...
type CPURegisters struct {
	A  byte
	X  byte
	Y  byte
	S  byte
	P  *CPUStatusRegister
	PC uint16
}

// NewCPURegisters ...
func NewCPURegisters() *CPURegisters {
	// initialize as CPU power up state
	// https://wiki.nesdev.com/w/index.php/CPU_power_up_state
	return &CPURegisters{
		A:  0,
		X:  0,
		Y:  0,
		S:  0xFD,
		P:  NewCPUStatusRegister(),
		PC: 0,
	}
}

// String ...
func (r *CPURegisters) String() string {
	return fmt.Sprintf(
		"{A:%#v, X:%#v, Y:%#v, S:%#v, P:%v, PC:%#v}",
		r.A,
		r.X,
		r.Y,
		r.S,
		r.P.String(),
		r.PC,
	)
}

// UpdateA ...
func (r *CPURegisters) UpdateA(a byte) {
	old := r.A
	r.A = a
	log.Trace("CPU.update[A] %#v => %#v", old, r.A)
}

// UpdateX ...
func (r *CPURegisters) UpdateX(x byte) {
	old := r.X
	r.X = x
	log.Trace("CPU.update[X] %#v => %#v", old, r.X)
}

// UpdateY ...
func (r *CPURegisters) UpdateY(y byte) {
	old := r.Y
	r.Y = y
	log.Trace("CPU.update[Y] %#v => %#v", old, r.Y)
}

// UpdateS ...
func (r *CPURegisters) UpdateS(s byte) {
	old := r.S
	r.S = s
	log.Trace("CPU.update[S] %#v => %#v", old, r.S)
}

// IncrementPC ...
func (r *CPURegisters) IncrementPC() {
	r.UpdatePC(r.PC + 1)
}

// UpdatePC ...
func (r *CPURegisters) UpdatePC(pc uint16) {
	// 毎命令呼ばれるので、Trace のログを出さないときは引数を作らない
	if log.IsEnabled(log.LevelTrace) {
		log.Trace("CPU.update[PC] %#v => %#v", r.PC, pc)
	}
	r.PC = pc
}

// CPUStatusRegister ...
// https://qiita.com/bokuweb/items/1575337bef44ae82f4d3#%E3%82%B9%E3%83%86%E3%83%BC%E3%82%BF%E3%82%B9%E3%83%AC%E3%82%B8%E3%82%B9%E3%82%BF
type CPUStatusRegister struct {
	Negative         bool // bit7	N	ネガティブ	演算結果のbit7が1の時にセット
	Overflow         bool // bit6	V	オーバーフロー	P演算結果がオーバーフローを起こした時にセット
	Reserved         bool // bit5	R	予約済み	常にセットされている
	BreakMode        bool // bit4	B	ブレークモード	BRK発生時にセット、IRQ発生時にクリア
	DecimalMode      bool // bit3	D	デシマルモード	0:デフォルト、1:BCDモード (未実装)
	InterruptDisable bool // bit2	I	IRQ禁止	0:IRQ許可、1:IRQ禁止
	Zero             bool // bit1	Z	ゼロ	演算結果が0の時にセット
	Carry            bool // bit0	C	キャリー	キャリー発生時にセット
}

// NewCPUStatusRegister ...
func NewCPUStatusRegister() *CPUStatusRegister {
	return &CPUStatusRegister{
		Negative:         false,
		Overflow:         false,
		Reserved:         true,
		BreakMode:        false,
		DecimalMode:      false,
		InterruptDisable: true,
		Zero:             false,
		Carry:            false,
	}
}

// String ...
func (s *CPUStatusRegister) String() string {
	return fmt.Sprintf(
		"{N:%#v, V:%#v, R:%#v, B:%#v, D:%#v, I:%#v, Z:%#v, C:%#v}",
		s.Negative,
		s.Overflow,
		s.Reserved,
		s.BreakMode,
		s.DecimalMode,
		s.InterruptDisable,
		s.Zero,
		s.Carry,
	)
}

// ToByte ...
func (s *CPUStatusRegister) ToByte() byte {
	var b byte = 0
	if s.Negative {
		b = b + 0x80
	}
	if s.Overflow {
		b = b + 0x40
	}
	if s.Reserved {
		b = b + 0x20
	}
	if s.BreakMode {
		b = b + 0x10
	}
	if s.DecimalMode {
		b = b + 0x08
	}
	if s.InterruptDisable {
		b = b + 0x04
	}
	if s.Zero {
		b = b + 0x02
	}
	if s.Carry {
		b = b + 0x01
	}
	return b
}

// UpdateAll ...
func (s *CPUStatusRegister) UpdateAll(b byte) {
	s.Negative = (b & 0x80) == 0x80
	s.Overflow = (b & 0x40) == 0x40
	s.Reserved = (b & 0x20) == 0x20
	s.BreakMode = (b & 0x10) == 0x10
	s.DecimalMode = (b & 0x08) == 0x08
	s.InterruptDisable = (b & 0x04) == 0x04
	s.Zero = (b & 0x02) == 0x02
	s.Carry = (b & 0x01) == 0x01
}

// UpdateN ...
func (s *CPUStatusRegister) UpdateN(ans byte) {
	old := s.Negative
	s.Negative = ((ans & 0x80) == 0x80)
	log.Trace("CPU.update[N](ans:%#2X) %#v => %#v", ans, old, s.Negative)
}

// UpdateV ...
func (s *CPUStatusRegister) UpdateV(before byte, after byte) {
	old := s.Overflow
	b := int8(before)
	a := int8(after)
	s.Overflow = ((b >= 0) && (a < 0)) || ((b < 0) && (a >= 0))
	log.Trace("CPU.update[V](%#2X=>%#2X) %#v => %#v", before, after, old, s.Overflow)
}

// ClearV ...
func (s *CPUStatusRegister) ClearV() {
	old := s.Overflow
	s.Overflow = false
	log.Trace("CPU.update[V] %#v => %#v", old, s.Overflow)
}

// UpdateI ...
func (s *CPUStatusRegister) UpdateI(i bool) {
	old := s.InterruptDisable
	s.InterruptDisable = i
	log.Trace("CPU.update[I] %#v => %#v", old, s.InterruptDisable)
}

// UpdateZ ...
func (s *CPUStatusRegister) UpdateZ(ans byte) {
	old := s.Zero
	s.Zero = (ans == 0x00)
	log.Trace("CPU.update[Z](ans:%#4X) %#v => %#v", ans, old, s.Zero)
}

// UpdateC ...
func (s *CPUStatusRegister) UpdateC(ans uint16) {
	old := s.Carry
	s.Carry = (ans & 0xFF00) != 0x00
	log.Trace("CPU.update[C](ans:%#4X) %#v => %#v", ans, old, s.Carry)
}
