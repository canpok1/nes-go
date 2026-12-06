package component

// triangleSequence ... 三角波の 32 ステップの出力（docs/spec/apu.md の「三角波」）
var triangleSequence = [32]byte{
	15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1, 0,
	0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15,
}

// APUTriangle ... 三角波のチャンネル（線形カウンタを含む）
type APUTriangle struct {
	step        byte   // シーケンサの位置（0〜31）
	timerPeriod uint16 // タイマーの周期 t（11 ビット）
	timerValue  uint16

	length *APULengthCounter

	control      bool // 線形カウンタの制御フラグ（長さカウンタの停止と兼用）
	linearReload byte // 線形カウンタのリロード値
	linearValue  byte
	reloadFlag   bool // 線形カウンタのリロードフラグ
}

// NewAPUTriangle ... length はこのチャンネルの長さカウンタ
func NewAPUTriangle(length *APULengthCounter) *APUTriangle {
	return &APUTriangle{length: length}
}

// WriteLinearCounter ... $4008（CRRR RRRR）
func (t *APUTriangle) WriteLinearCounter(data byte) {
	t.control = (data & 0x80) == 0x80
	t.length.SetHalt(t.control)
	t.linearReload = data & 0x7F
}

// WriteTimerLow ... $400A（タイマーの下位 8 ビット）
func (t *APUTriangle) WriteTimerLow(data byte) {
	t.timerPeriod = (t.timerPeriod & 0x0700) | uint16(data)
}

// WriteTimerHigh ... $400B（LLLL LTTT）。長さカウンタをロードし、線形カウンタのリロードフラグを立てる
func (t *APUTriangle) WriteTimerHigh(data byte) {
	t.timerPeriod = (t.timerPeriod & 0x00FF) | (uint16(data&0x07) << 8)
	t.length.Load(data >> 3)
	t.reloadFlag = true
}

// ClockTimer ... CPU サイクルごとに呼ぶ（矩形波と違い APU サイクルではない）。
// タイマーが 0 から t に戻るときに、長さカウンタと線形カウンタがどちらも 0 でなければシーケンサを進める
func (t *APUTriangle) ClockTimer() {
	if t.timerValue > 0 {
		t.timerValue--
		return
	}
	t.timerValue = t.timerPeriod
	if t.linearValue > 0 && t.length.IsActive() {
		t.step = (t.step + 1) & 0x1F
	}
}

// ClockQuarterFrame ... 四分フレームで呼ぶ（線形カウンタ）
func (t *APUTriangle) ClockQuarterFrame() {
	if t.reloadFlag {
		t.linearValue = t.linearReload
	} else if t.linearValue > 0 {
		t.linearValue--
	}
	if !t.control {
		t.reloadFlag = false
	}
}

// triangleUltrasonicOutput ... 周期が可聴域を超えるときに出す値。実機ではフィルタで平均され、振幅の半分ほどの一定値になる
const triangleUltrasonicOutput = 7

// Output ... ミキサーへ出す値（0〜15）。
//   - シーケンサが止まっているあいだは、止まった位置の値を出し続ける（0 にすると止めるたびにプツッと鳴る）
//   - 周期 t が 0・1（約 55.9 kHz・28 kHz）のときは一定の値を出す。48 kHz への間引きは平均をとるだけなので、
//     そのまま出すと折り返して可聴域の高い音になるため（周期 0 を書いて三角波を止めるゲームがある）
func (t *APUTriangle) Output() byte {
	if t.timerPeriod < 2 {
		return triangleUltrasonicOutput
	}
	return triangleSequence[t.step]
}
