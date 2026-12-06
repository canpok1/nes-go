package instruction

import (
	"fmt"
	"nes-go/pkg/domain"
	"nes-go/pkg/log"
)

// LDA ...
type LDA struct {
	BaseInstruction
}

// Execute ...
func (c *LDA) Execute(op []byte) (cycle int, err error) {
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
	if mode == domain.Immediate {
		if len(op) < 1 {
			err = fmt.Errorf("data is nil; mnemonic: %#v, op: %#v", mne, op)
			return
		}
		b = op[0]
	} else {
		var (
			addr        domain.Address
			pageCrossed bool
		)
		if addr, pageCrossed, err = c.makeAddress(op); err != nil {
			err = fmt.Errorf(": %w", err)
			return
		}

		b, err = c.bus.ReadByCPU(addr)
		if err != nil {
			err = fmt.Errorf(": %w", err)
			return
		}

		switch c.ocp.AddressingMode {
		case domain.IndexedAbsoluteX:
			fallthrough
		case domain.IndexedAbsoluteY:
			fallthrough
		case domain.IndirectIndexed:
			if pageCrossed {
				cycle++
			}
		}
	}
	c.recorder.Data = &b

	c.registers.UpdateA(b)
	c.registers.P.UpdateN(c.registers.A)
	c.registers.P.UpdateZ(c.registers.A)
	return
}
