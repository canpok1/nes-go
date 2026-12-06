package instruction

import (
	"nes-go/pkg/log"
)

// SED ...
type SED struct {
	BaseInstruction
}

// Execute ...
func (c *SED) Execute(op []byte) (cycle int, err error) {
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

	c.registers.P.DecimalMode = true
	return
}
