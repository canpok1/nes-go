package instruction

import (
	"fmt"
	"nes-go/pkg/log"
)

// ARR ... AND #i のあと ROR A。C は結果の bit 6、V は bit 6 と bit 5 の XOR になる
type ARR struct {
	BaseInstruction
}

// Execute ...
func (c *ARR) Execute(op []byte) (cycle int, err error) {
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

	ans := (c.registers.A & b) >> 1
	if c.registers.P.Carry {
		ans |= 0x80
	}
	c.registers.UpdateA(ans)
	c.registers.P.UpdateN(ans)
	c.registers.P.UpdateZ(ans)
	bit6 := (ans >> 6) & 0x01
	bit5 := (ans >> 5) & 0x01
	c.registers.P.Carry = bit6 == 0x01
	c.registers.P.Overflow = (bit6 ^ bit5) == 0x01
	return
}
