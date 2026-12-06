package component

// APUEnvelope ... 矩形波・ノイズの音量を決めるエンベロープ（docs/spec/apu.md の「エンベロープ」）
type APUEnvelope struct {
	start    bool // スタートフラグ
	loop     bool // ループ（長さカウンタの停止と兼用）
	constant bool // 音量固定
	volume   byte // V：固定の音量、または分周器の周期
	divider  byte
	decay    byte // 減衰レベル（15〜0）
}

// NewAPUEnvelope ...
func NewAPUEnvelope() *APUEnvelope {
	return &APUEnvelope{}
}

// WriteControl ... $4000 / $4004 / $400C の書き込み（bit 5：ループ、bit 4：音量固定、bit 0〜3：V）
func (e *APUEnvelope) WriteControl(data byte) {
	e.loop = (data & 0x20) == 0x20
	e.constant = (data & 0x10) == 0x10
	e.volume = data & 0x0F
}

// Restart ... スタートフラグを立てる（$4003 / $4007 / $400F の書き込み）
func (e *APUEnvelope) Restart() {
	e.start = true
}

// Clock ... 四分フレームで呼ぶ
func (e *APUEnvelope) Clock() {
	if e.start {
		e.start = false
		e.decay = 15
		e.divider = e.volume
		return
	}

	if e.divider > 0 {
		e.divider--
		return
	}
	e.divider = e.volume
	if e.decay > 0 {
		e.decay--
	} else if e.loop {
		e.decay = 15
	}
}

// Output ... 音量（0〜15）
func (e *APUEnvelope) Output() byte {
	if e.constant {
		return e.volume
	}
	return e.decay
}
