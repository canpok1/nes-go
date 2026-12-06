package instruction

import (
	"fmt"
	"nes-go/pkg/domain"
	"nes-go/pkg/log"
)

// RLA ...
type RLA struct {
	BaseInstruction
}

// Execute ...
func (c *RLA) Execute(op []byte) (cycle int, err error) {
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

	var b, ans byte
	if mode == domain.Accumulator {
		b = c.registers.A
		c.recorder.Data = &b

		ans = b << 1
		if c.registers.P.Carry {
			ans = ans + 1
		}
		c.registers.A = ans
	} else {
		var addr domain.Address
		if addr, _, err = c.makeAddress(op); err != nil {
			err = fmt.Errorf(": %w", err)
			return
		}

		b, err = c.bus.ReadByCPU(addr)
		if err != nil {
			err = fmt.Errorf(": %w", err)
			return
		}
		c.recorder.Data = &b

		ans = b << 1
		if c.registers.P.Carry {
			ans = ans + 1
		}

		err = c.bus.WriteByCPU(addr, ans)
		if err != nil {
			err = fmt.Errorf(": %w", err)
			return
		}
	}

	c.registers.A = c.registers.A & ans
	c.registers.P.UpdateN(c.registers.A)
	c.registers.P.UpdateZ(c.registers.A)
	c.registers.P.Carry = (b & 0x80) == 0x80
	return
}
