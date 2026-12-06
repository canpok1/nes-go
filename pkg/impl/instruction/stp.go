package instruction

import (
	"nes-go/pkg/log"
)

// STP ... （JAM / KIL）CPU を止める。実機はリセットまで止まるので、同じ命令を実行し続けることで止まった状態にする
type STP struct {
	BaseInstruction
}

// Execute ...
func (c *STP) Execute(op []byte) (cycle int, err error) {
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

	// PC をこの命令の先頭に戻し、次もこの命令を実行させる（オペランドは無い）
	c.registers.UpdatePC(c.registers.PC - 1)
	return
}
