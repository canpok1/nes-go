package component

// noisePeriodTable ... ノイズのタイマーの周期（NTSC、CPU サイクル）。docs/spec/apu.md の「ノイズ」
var noisePeriodTable = [16]uint16{
	4, 8, 16, 32, 64, 96, 128, 160, 202, 254, 380, 508, 762, 1016, 2034, 4068,
}

// APUNoise ... ノイズのチャンネル（エンベロープを含む）
type APUNoise struct {
	mode        bool   // 短周期モード（$400E の bit 7）
	timerPeriod uint16 // シフトレジスタを進める間隔（CPU サイクル）
	timerValue  uint16
	shift       uint16 // 15 ビットの LFSR

	envelope *APUEnvelope
	length   *APULengthCounter
}

// NewAPUNoise ... length はこのチャンネルの長さカウンタ。シフトレジスタは電源投入時に 1
func NewAPUNoise(length *APULengthCounter) *APUNoise {
	return &APUNoise{
		timerPeriod: noisePeriodTable[0],
		shift:       1,
		envelope:    NewAPUEnvelope(),
		length:      length,
	}
}

// WriteControl ... $400C（--LC VVVV）
func (n *APUNoise) WriteControl(data byte) {
	n.length.SetHalt((data & 0x20) == 0x20)
	n.envelope.WriteControl(data)
}

// WritePeriod ... $400E（M--- PPPP）
func (n *APUNoise) WritePeriod(data byte) {
	n.mode = (data & 0x80) == 0x80
	n.timerPeriod = noisePeriodTable[data&0x0F]
}

// WriteLength ... $400F（LLLL L---）。長さカウンタをロードし、エンベロープをリスタートする
func (n *APUNoise) WriteLength(data byte) {
	n.length.Load(data >> 3)
	n.envelope.Restart()
}

// ClockTimer ... CPU サイクルごとに呼ぶ。timerPeriod サイクルごとにシフトレジスタを 1 ビット右へ進める
func (n *APUNoise) ClockTimer() {
	if n.timerValue > 0 {
		n.timerValue--
		return
	}
	n.timerValue = n.timerPeriod - 1

	// 帰還は bit 0 と、短周期モードなら bit 6、そうでなければ bit 1 の XOR。bit 14 に入れる
	other := n.shift >> 1
	if n.mode {
		other = n.shift >> 6
	}
	feedback := (n.shift ^ other) & 0x01
	n.shift = (n.shift >> 1) | (feedback << 14)
}

// ClockQuarterFrame ... 四分フレームで呼ぶ（エンベロープ）
func (n *APUNoise) ClockQuarterFrame() {
	n.envelope.Clock()
}

// Output ... ミキサーへ出す値（0〜15）。シフトレジスタの bit 0 が 1 か、長さカウンタが 0 なら無音
func (n *APUNoise) Output() byte {
	if (n.shift&0x01) == 0x01 || !n.length.IsActive() {
		return 0
	}
	return n.envelope.Output()
}
