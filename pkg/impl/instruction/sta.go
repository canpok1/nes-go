package instruction

import (
	"fmt"
	"nes-go/pkg/domain"
	"nes-go/pkg/log"
)

// STA ...
type STA struct {
	BaseInstruction
}

// Execute ...
func (c *STA) Execute(op []byte) (cycle int, err error) {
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

	var addr domain.Address
	if addr, _, err = c.makeAddress(op); err != nil {
		err = fmt.Errorf("failed to exec, address is nil; mnemonic: %#v, op: %#v", mne, op)
		return
	}

	var b byte
	b, err = c.bus.ReadByRecorder(addr)
	if err != nil {
		err = fmt.Errorf(": %w", err)
		return
	}
	c.recorder.Data = &b

	err = c.bus.WriteByCPU(addr, c.registers.A)
	if err != nil {
		err = fmt.Errorf(": %w", err)
		return
	}
	return
}
