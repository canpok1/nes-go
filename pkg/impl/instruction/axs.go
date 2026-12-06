package instruction

import (
	"fmt"
	"nes-go/pkg/log"
)

// AXS ... （SBX）X に (A AND X) - #i を入れる（ボローを使わない）。C は CMP と同じく引けたら立つ
type AXS struct {
	BaseInstruction
}

// Execute ...
func (c *AXS) Execute(op []byte) (cycle int, err error) {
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

	ax := c.registers.A & c.registers.X
	ans := ax - b
	c.registers.UpdateX(ans)
	c.registers.P.UpdateN(ans)
	c.registers.P.UpdateZ(ans)
	c.registers.P.Carry = ax >= b
	return
}
