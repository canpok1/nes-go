package instruction

import (
	"fmt"
	"nes-go/pkg/log"
)

// TAS ... （SHS）S に A AND X を入れ、A AND X AND (アドレスの上位バイト + 1) を書く
type TAS struct {
	BaseInstruction
}

// Execute ...
func (c *TAS) Execute(op []byte) (cycle int, err error) {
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

	ax := c.registers.A & c.registers.X
	c.registers.UpdateS(ax)
	if err = c.storeANDedWithHigh(op, ax, c.registers.Y); err != nil {
		err = fmt.Errorf(": %w", err)
	}
	return
}
