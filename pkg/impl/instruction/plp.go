package instruction

import (
	"fmt"
	"nes-go/pkg/log"
)

// PLP ...
type PLP struct {
	BaseInstruction
}

// Execute ...
func (c *PLP) Execute(op []byte) (cycle int, err error) {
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

	var b byte
	if b, err = c.popStack(); err != nil {
		err = fmt.Errorf(": %w", err)
		return
	}
	c.registers.P.UpdateAll(b)
	return
}
