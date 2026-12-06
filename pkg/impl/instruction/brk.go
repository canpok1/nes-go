package instruction

import (
	"fmt"
	"nes-go/pkg/log"
)

// BRK ...
type BRK struct {
	BaseInstruction
}

// Execute ...
func (c *BRK) Execute(op []byte) (cycle int, err error) {
	mne := c.ocp.Mnemonic
	mode := c.ocp.AddressingMode
	cycle = c.ocp.Cycle

	if log.IsEnabled(log.LevelTrace) {
		log.Trace("begin[%#x][%v][%v][%#v] ...", c.registers.PC, mne, mode, op)
	}

	c.recorder.Mnemonic = mne
	c.recorder.Documented = c.ocp.Documented
	c.recorder.AddressingMode = mode

	defer func() {
		if err != nil {
			log.Warn("end[%v][%v][%#v] => %v", mne, mode, op, err)
		} else if log.IsEnabled(log.LevelTrace) {
			log.Trace("end[%v][%v][%#v] => completed", mne, mode, op)
		}
	}()

	// BRK の次の1バイトは読み飛ばす（戻り先は BRK の2バイト後）
	c.registers.IncrementPC()

	pc := c.registers.PC
	if err = c.pushStack(byte(pc >> 8)); err != nil {
		return 0, fmt.Errorf(": %w", err)
	}
	if err = c.pushStack(byte(pc & 0x00FF)); err != nil {
		return 0, fmt.Errorf(": %w", err)
	}
	// スタックに積む P は B フラグ（bit 4）と bit 5 を 1 にする
	if err = c.pushStack(c.registers.P.ToByte() | 0x30); err != nil {
		return 0, fmt.Errorf(": %w", err)
	}
	c.registers.P.UpdateI(true)

	l, err := c.bus.ReadByCPU(0xFFFE)
	if err != nil {
		return 0, fmt.Errorf(": %w", err)
	}
	h, err := c.bus.ReadByCPU(0xFFFF)
	if err != nil {
		return 0, fmt.Errorf(": %w", err)
	}
	c.registers.UpdatePC((uint16(h) << 8) | uint16(l))
	return
}
