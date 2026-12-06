package component

// pulseDutyTable ... デューティ比ごとの波形（ステップ 0〜7）。docs/spec/apu.md の「矩形波」
var pulseDutyTable = [4][8]byte{
	{0, 1, 0, 0, 0, 0, 0, 0},
	{0, 1, 1, 0, 0, 0, 0, 0},
	{0, 1, 1, 1, 1, 0, 0, 0},
	{1, 0, 0, 1, 1, 1, 1, 1},
}

// APUPulse ... 矩形波のチャンネル（エンベロープ・スイープを含む）
type APUPulse struct {
	onesComplement bool // スイープの負方向を 1 の補数で足すか（矩形波 1 は true、矩形波 2 は false）

	duty        byte
	step        byte   // シーケンサの位置（0〜7）
	timerPeriod uint16 // タイマーの周期 t（11 ビット）
	timerValue  uint16

	envelope *APUEnvelope
	length   *APULengthCounter

	sweepEnabled bool
	sweepPeriod  byte
	sweepNegate  bool
	sweepShift   byte
	sweepDivider byte
	sweepReload  bool
}

// NewAPUPulse ... onesComplement は矩形波 1 なら true。length はこのチャンネルの長さカウンタ
func NewAPUPulse(onesComplement bool, length *APULengthCounter) *APUPulse {
	return &APUPulse{
		onesComplement: onesComplement,
		envelope:       NewAPUEnvelope(),
		length:         length,
	}
}

// WriteControl ... $4000 / $4004（DDLC VVVV）
func (p *APUPulse) WriteControl(data byte) {
	p.duty = data >> 6
	p.length.SetHalt((data & 0x20) == 0x20)
	p.envelope.WriteControl(data)
}

// WriteSweep ... $4001 / $4005（EPPP NSSS）。リロードフラグが立つ
func (p *APUPulse) WriteSweep(data byte) {
	p.sweepEnabled = (data & 0x80) == 0x80
	p.sweepPeriod = (data >> 4) & 0x07
	p.sweepNegate = (data & 0x08) == 0x08
	p.sweepShift = data & 0x07
	p.sweepReload = true
}

// WriteTimerLow ... $4002 / $4006（タイマーの下位 8 ビット）
func (p *APUPulse) WriteTimerLow(data byte) {
	p.timerPeriod = (p.timerPeriod & 0x0700) | uint16(data)
}

// WriteTimerHigh ... $4003 / $4007（LLLL LTTT）。長さカウンタをロードし、シーケンサとエンベロープをリスタートする
func (p *APUPulse) WriteTimerHigh(data byte) {
	p.timerPeriod = (p.timerPeriod & 0x00FF) | (uint16(data&0x07) << 8)
	p.length.Load(data >> 3)
	p.step = 0
	p.envelope.Restart()
}

// ClockTimer ... APU サイクル（CPU 2 サイクル）ごとに呼ぶ。タイマーが 0 から t に戻るときにシーケンサを進める
func (p *APUPulse) ClockTimer() {
	if p.timerValue == 0 {
		p.timerValue = p.timerPeriod
		p.step = (p.step + 1) & 0x07
		return
	}
	p.timerValue--
}

// ClockQuarterFrame ... 四分フレームで呼ぶ（エンベロープ）
func (p *APUPulse) ClockQuarterFrame() {
	p.envelope.Clock()
}

// ClockHalfFrame ... 半フレームで呼ぶ（スイープ）。長さカウンタは APU が駆動する
func (p *APUPulse) ClockHalfFrame() {
	if p.sweepDivider == 0 && p.sweepEnabled && p.sweepShift != 0 && !p.isMuted() {
		p.timerPeriod = p.targetPeriod()
	}
	if p.sweepDivider == 0 || p.sweepReload {
		p.sweepDivider = p.sweepPeriod
		p.sweepReload = false
	} else {
		p.sweepDivider--
	}
}

// targetPeriod ... スイープの目標の周期
func (p *APUPulse) targetPeriod() uint16 {
	change := int(p.timerPeriod >> p.sweepShift)
	if p.sweepNegate {
		change = -change
		if p.onesComplement {
			change--
		}
	}
	target := int(p.timerPeriod) + change
	if target < 0 {
		return 0
	}
	return uint16(target)
}

// isMuted ... 周期が 8 未満か、スイープの目標の周期が $7FF を超えると無音（スイープが無効でも効く）
func (p *APUPulse) isMuted() bool {
	return p.timerPeriod < 8 || p.targetPeriod() > 0x07FF
}

// TimerPeriod ... いまのタイマーの周期 t（スイープで変わる）
func (p *APUPulse) TimerPeriod() uint16 {
	return p.timerPeriod
}

// Output ... ミキサーへ出す値（0〜15）
func (p *APUPulse) Output() byte {
	if pulseDutyTable[p.duty][p.step] == 0 || p.isMuted() || !p.length.IsActive() {
		return 0
	}
	return p.envelope.Output()
}
