package instruction

import (
	"fmt"
	"nes-go/pkg/log"
)

// ALR ... AND #i のあと LSR A
type ALR struct {
	BaseInstruction
}

// Execute ...
func (c *ALR) Execute(op []byte) (cycle int, err error) {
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

	if len(op) < 1 {
		err = fmt.Errorf("failed to execute, operand is missing; mnemonic: %v, op: %#v", mne, op)
		return
	}
	b := op[0]
	c.recorder.Data = &b

	and := c.registers.A & b
	ans := and >> 1
	c.registers.UpdateA(ans)
	c.registers.P.UpdateN(ans)
	c.registers.P.UpdateZ(ans)
	c.registers.P.Carry = (and & 0x01) == 0x01
	return
}
