package impl

import (
	"nes-go/pkg/domain"
	"nes-go/pkg/impl/component"
	"nes-go/pkg/log"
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

// APU ... 2A03 の音源。矩形波 2 つ・三角波・ノイズ・DMC・フレームカウンタ・長さカウンタ・$4015 / $4017 を持つ
type APU struct {
	bus domain.Bus

	frameCounter   *component.APUFrameCounter
	lengthCounters [apuLengthChannels]*component.APULengthCounter
	pulse1         *component.APUPulse
	pulse2         *component.APUPulse
	triangle       *component.APUTriangle
	noise          *component.APUNoise
	dmc            *component.APUDMC
	dmcLoadPending bool // $4015 で DMC を始めた直後の読み出し（ロード DMA）か

	sink    domain.AudioSink
	sampler *component.APUSampler // sink が無いときは nil（サンプルを作らない）

	cycles    uint64 // 電源投入から進めた CPU サイクル数（$4017 の書き込みの遅れの判定、APU サイクルの区切り、CPUCycles を通じて Bus の OAMDMA の get / put の判定に使う）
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
	a.dmc = component.NewAPUDMC()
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
	case 0x4010:
		a.dmc.WriteControl(data)
		a.updateIRQ()
	case 0x4011:
		a.dmc.WriteOutputLevel(data)
	case 0x4012:
		a.dmc.WriteSampleAddress(data)
	case 0x4013:
		a.dmc.WriteSampleLength(data)
	case 0x4015:
		for i, l := range a.lengthCounters {
			l.SetEnabled((data>>i)&0x01 == 0x01)
		}
		a.dmc.SetEnabled((data & 0x10) == 0x10)
		// ロード DMA は、$4015 で有効にした時点でサンプルバッファが空で読むものがあるときだけ起きる
		// （バッファが埋まっていれば、次の読み出しは空になってからのリロード DMA）
		_, a.dmcLoadPending = a.dmc.NeedsFetch()
		a.updateIRQ()
	case 0x4017:
		// APU は命令単位で進むので、いまの a.cycles は書き込んだ命令の頭のサイクル。
		// 書き込みのサイクルは、いちばん使われる STA $4017（abs、4 サイクル目に書く）を想定して、頭から 3 サイクル後とする
		a.frameCounter.Write(data, isGetCycle(a.cycles+3))
		a.updateIRQ()
	}
}

// ReadStatus ... $4015 の読み出し。フレーム割り込みフラグが下りる（DMC の割り込みフラグは下りない）。
// オープンバスの bit 5 は 0 を返す
func (a *APU) ReadStatus() byte {
	var data byte
	for i, l := range a.lengthCounters {
		if l.IsActive() {
			data |= 1 << i
		}
	}
	if a.dmc.IsActive() {
		data |= 0x10
	}
	if a.frameCounter.IRQFlag() {
		data |= 0x40
	}
	if a.dmc.IRQFlag() {
		data |= 0x80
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
		a.dmc.ClockTimer()
		a.fetchDMCSample()
		if a.cycles%2 == 1 {
			a.pulse1.ClockTimer()
			a.pulse2.ClockTimer()
		}
		if a.sampler != nil {
			a.sampler.Add(component.MixAPU(a.pulse1.Output(), a.pulse2.Output(), a.triangle.Output(), a.noise.Output(), a.dmc.Output()))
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

// DMC の DMA で CPU が止まるサイクル数（DMA のページ。OAM DMA と重なったときなどの細かい違いは扱わない）。
// 実機のロード DMA は $4015 の書き込みから 2 APU サイクルほど後に起きるが、ここでは書き込んだ命令のあと最初に APU を進めたときに読む
const (
	dmcLoadDMACycles   = 3 // $4015 で始めた直後の読み出し
	dmcReloadDMACycles = 4 // 再生中の読み出し
)

// fetchDMCSample ... DMC のサンプルバッファが空で残りバイトがあれば、メモリから読んで渡し、CPU を止めるサイクル数を Bus に伝える
func (a *APU) fetchDMCSample() {
	addr, ok := a.dmc.NeedsFetch()
	if !ok || a.bus == nil {
		return
	}
	data, err := a.bus.ReadByCPU(addr)
	if err != nil {
		// $8000〜$FFFF は ROM なので失敗しないはず。失敗しても音が乱れるだけなので、0 を渡して進める
		log.Warn("failed to read DMC sample, use 0 instead; addr: %#04x, err: %v", addr, err)
		data = 0
	}
	a.dmc.Fill(data)

	cycles := dmcReloadDMACycles
	if a.dmcLoadPending {
		cycles = dmcLoadDMACycles
	}
	a.dmcLoadPending = false
	a.bus.AddStallCycles(cycles)
}

// updateIRQ ... フレーム割り込みフラグか DMC の割り込みフラグが変わったら CPU へ伝える（IRQ はレベルで受ける）
func (a *APU) updateIRQ() {
	active := a.frameCounter.IRQFlag() || a.dmc.IRQFlag()
	if active == a.irqActive {
		return
	}
	a.irqActive = active
	if a.bus != nil {
		a.bus.SendIRQ(active)
	}
}

// isGetCycle ... 電源投入から数えた CPU サイクル c が get サイクル（APU サイクルの前半）か。
// 実機は電源投入ごとに 2 通りのどちらかにそろうが、ここでは偶数を get とする（Bus の OAMDMA も同じ前提）
func isGetCycle(c uint64) bool {
	return c%2 == 0
}

// CPUCycles ... 電源投入から進めた CPU サイクル数。APU は命令単位で進むので、いま実行している命令の頭のサイクルにあたる
func (a *APU) CPUCycles() uint64 {
	return a.cycles
}
