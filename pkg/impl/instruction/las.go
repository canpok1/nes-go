package instruction

import (
	"fmt"
	"nes-go/pkg/domain"
	"nes-go/pkg/log"
)

// LAS ... M AND S を A・X・S に入れる
type LAS struct {
	BaseInstruction
}

// Execute ...
func (c *LAS) Execute(op []byte) (cycle int, err error) {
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
	var pageCrossed bool
	if addr, pageCrossed, err = c.makeAddress(op); err != nil {
		err = fmt.Errorf(": %w", err)
		return
	}

	var b byte
	if b, err = c.bus.ReadByCPU(addr); err != nil {
		err = fmt.Errorf(": %w", err)
		return
	}
	c.recorder.Data = &b
	if pageCrossed {
		cycle++
	}

	ans := b & c.registers.S
	c.registers.UpdateA(ans)
	c.registers.UpdateX(ans)
	c.registers.UpdateS(ans)
	c.registers.P.UpdateN(ans)
	c.registers.P.UpdateZ(ans)
	return
}
