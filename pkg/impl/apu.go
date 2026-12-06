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

// cpuClockHz ... NTSC の CPU のクロック（21.477272 MHz ÷ 12）
const cpuClockHz = 236250000.0 / 11 / 12

// apuSamplesPerWrite ... AudioSink へまとめて渡すサンプル数（48 kHz で約 10 ms）
const apuSamplesPerWrite = 512

// APU ... 2A03 の音源。いまは矩形波 2 つ・三角波・ノイズ・フレームカウンタ・長さカウンタ・$4015 / $4017 を持つ（DMC は無い）
type APU struct {
	bus domain.Bus

	frameCounter   *component.APUFrameCounter
	lengthCounters [apuLengthChannels]*component.APULengthCounter
	pulse1         *component.APUPulse
	pulse2         *component.APUPulse
	triangle       *component.APUTriangle
	noise          *component.APUNoise

	sink    domain.AudioSink
	sampler *component.APUSampler // sink が無いときは nil（サンプルを作らない）

	cycles    uint64 // 電源投入から進めた CPU サイクル数（$4017 の書き込みの遅れの判定と、APU サイクルの区切りに使う）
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
	a.pulse1 = component.NewAPUPulse(true, a.lengthCounters[apuChannelPulse1])
	a.pulse2 = component.NewAPUPulse(false, a.lengthCounters[apuChannelPulse2])
	a.triangle = component.NewAPUTriangle(a.lengthCounters[apuChannelTriangle])
	a.noise = component.NewAPUNoise(a.lengthCounters[apuChannelNoise])
	return a
}

// SetBus ... つないだ時点で IRQ が立っていれば、その状態を CPU へ伝える
func (a *APU) SetBus(b domain.Bus) {
	a.bus = b
	if a.irqActive && a.bus != nil {
		a.bus.SendIRQ(true)
	}
}

// SetAudioSink ... 音のサンプルの渡し先を設定する。nil ならサンプルを作らない
func (a *APU) SetAudioSink(s domain.AudioSink) {
	a.sink = s
	a.sampler = nil
	if s != nil {
		a.sampler = component.NewAPUSampler(cpuClockHz, s.SampleRate())
	}
}

// WriteRegister ... $4000〜$4013・$4015・$4017 の書き込み
func (a *APU) WriteRegister(addr domain.Address, data byte) {
	switch addr {
	case 0x4000:
		a.pulse1.WriteControl(data)
	case 0x4001:
		a.pulse1.WriteSweep(data)
	case 0x4002:
		a.pulse1.WriteTimerLow(data)
	case 0x4003:
		a.pulse1.WriteTimerHigh(data)
	case 0x4004:
		a.pulse2.WriteControl(data)
	case 0x4005:
		a.pulse2.WriteSweep(data)
	case 0x4006:
		a.pulse2.WriteTimerLow(data)
	case 0x4007:
		a.pulse2.WriteTimerHigh(data)
	case 0x4008:
		a.triangle.WriteLinearCounter(data)
	case 0x400A:
		a.triangle.WriteTimerLow(data)
	case 0x400B:
		a.triangle.WriteTimerHigh(data)
	case 0x400C:
		a.noise.WriteControl(data)
	case 0x400E:
		a.noise.WritePeriod(data)
	case 0x400F:
		a.noise.WriteLength(data)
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
		if clock.Quarter {
			a.pulse1.ClockQuarterFrame()
			a.pulse2.ClockQuarterFrame()
			a.triangle.ClockQuarterFrame()
			a.noise.ClockQuarterFrame()
		}
		if clock.Half {
			for _, l := range a.lengthCounters {
				l.Clock()
			}
			a.pulse1.ClockHalfFrame()
			a.pulse2.ClockHalfFrame()
		}
		// 三角波とノイズのタイマーは CPU サイクルごと、矩形波のタイマーは APU サイクル（CPU 2 サイクル）ごとに進む
		a.triangle.ClockTimer()
		a.noise.ClockTimer()
		if a.cycles%2 == 1 {
			a.pulse1.ClockTimer()
			a.pulse2.ClockTimer()
		}
		if a.sampler != nil {
			a.sampler.Add(component.MixAPU(a.pulse1.Output(), a.pulse2.Output(), a.triangle.Output(), a.noise.Output(), 0))
		}
		a.cycles++
	}
	a.updateIRQ()

	if a.sampler != nil && a.sampler.Len() >= apuSamplesPerWrite {
		a.sink.Write(a.sampler.Take())
	}
}

// FlushAudio ... 溜まっているサンプル（apuSamplesPerWrite に満たない端数）を AudioSink へ渡す。エミュレーションを止めるときに呼ぶ
func (a *APU) FlushAudio() {
	if a.sampler != nil && a.sampler.Len() > 0 {
		a.sink.Write(a.sampler.Take())
	}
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
