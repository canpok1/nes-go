package impl

import (
	"nes-go/pkg/domain"
	"nes-go/pkg/impl/component"
)

// 長さカウンタを持つチャンネルの番号
const (
	apuChannelPulse1 = iota
	apuChannelPulse2
	apuChannelTriangle
	apuChannelNoise
	apuLengthChannels
)

// APU ... 2A03 の音源。いまはフレームカウンタ・長さカウンタ・$4015 / $4017 だけを持ち、音は出さない
type APU struct {
	bus domain.Bus

	frameCounter   *component.APUFrameCounter
	lengthCounters [apuLengthChannels]*component.APULengthCounter

	cycles    uint64 // 電源投入から進めた CPU サイクル数（$4017 の書き込みの遅れの判定に使う）
	irqActive bool   // CPU へ出している IRQ の状態
}

// NewAPU ...
func NewAPU() domain.APU {
	a := &APU{
		frameCounter: component.NewAPUFrameCounter(),
	}
	for i := range a.lengthCounters {
		a.lengthCounters[i] = component.NewAPULengthCounter()
	}
	return a
}

// SetBus ... つないだ時点で IRQ が立っていれば、その状態を CPU へ伝える
func (a *APU) SetBus(b domain.Bus) {
	a.bus = b
	if a.irqActive && a.bus != nil {
		a.bus.SendIRQ(true)
	}
}

// WriteRegister ... $4000〜$4013・$4015・$4017 の書き込み
func (a *APU) WriteRegister(addr domain.Address, data byte) {
	switch addr {
	case 0x4000:
		a.lengthCounters[apuChannelPulse1].SetHalt((data & 0x20) == 0x20)
	case 0x4003:
		a.lengthCounters[apuChannelPulse1].Load(data >> 3)
	case 0x4004:
		a.lengthCounters[apuChannelPulse2].SetHalt((data & 0x20) == 0x20)
	case 0x4007:
		a.lengthCounters[apuChannelPulse2].Load(data >> 3)
	case 0x4008:
		a.lengthCounters[apuChannelTriangle].SetHalt((data & 0x80) == 0x80)
	case 0x400B:
		a.lengthCounters[apuChannelTriangle].Load(data >> 3)
	case 0x400C:
		a.lengthCounters[apuChannelNoise].SetHalt((data & 0x20) == 0x20)
	case 0x400F:
		a.lengthCounters[apuChannelNoise].Load(data >> 3)
	case 0x4015:
		for i, l := range a.lengthCounters {
			l.SetEnabled((data>>i)&0x01 == 0x01)
		}
		// DMC は未実装なので、DMC の割り込みフラグを下ろす処理も無い
	case 0x4017:
		// APU は命令単位で進むので、いまの a.cycles は書き込んだ命令の頭のサイクル。
		// 遅れの奇偶は、いちばん使われる STA $4017（abs、4 サイクル目に書く）を想定して、頭から 3 サイクル後で決める
		a.frameCounter.Write(data, (a.cycles+3)%2 == 1)
		a.updateIRQ()
	}
}

// ReadStatus ... $4015 の読み出し。フレーム割り込みフラグが下りる。
// DMC は未実装なので bit 4（D）と bit 7（I）は 0、オープンバスの bit 5 も 0 を返す
func (a *APU) ReadStatus() byte {
	var data byte
	for i, l := range a.lengthCounters {
		if l.IsActive() {
			data |= 1 << i
		}
	}
	if a.frameCounter.IRQFlag() {
		data |= 0x40
	}

	a.frameCounter.ClearIRQFlag()
	a.updateIRQ()
	return data
}

// Run ... 指定した CPU サイクル数だけ進める
func (a *APU) Run(cpuCycles int) {
	for i := 0; i < cpuCycles; i++ {
		clock := a.frameCounter.Step()
		if clock.Half {
			for _, l := range a.lengthCounters {
				l.Clock()
			}
		}
		a.cycles++
	}
	a.updateIRQ()
}

// updateIRQ ... フレーム割り込みフラグが変わったら CPU へ伝える（IRQ はレベルで受ける）
func (a *APU) updateIRQ() {
	active := a.frameCounter.IRQFlag()
	if active == a.irqActive {
		return
	}
	a.irqActive = active
	if a.bus != nil {
		a.bus.SendIRQ(active)
	}
}
