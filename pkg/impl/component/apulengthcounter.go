package component

// lengthTable ... 長さカウンタのロード値の表（docs/spec/apu.md の「長さカウンタ」）
var lengthTable = [32]byte{
	10, 254, 20, 2, 40, 4, 80, 6, 160, 8, 60, 10, 14, 12, 26, 14,
	12, 16, 24, 18, 48, 20, 96, 22, 192, 24, 72, 26, 16, 28, 32, 30,
}

// APULengthCounter ... チャンネルの長さカウンタ。0 になるとチャンネルは無音になる
type APULengthCounter struct {
	enabled bool // $4015 で有効にされているか
	halt    bool // 長さカウンタの停止フラグ（1 なら減らない）
	value   byte
}

// NewAPULengthCounter ...
func NewAPULengthCounter() *APULengthCounter {
	return &APULengthCounter{}
}

// SetEnabled ... $4015 の書き込み。無効にすると値が 0 になる
func (l *APULengthCounter) SetEnabled(enabled bool) {
	l.enabled = enabled
	if !enabled {
		l.value = 0
	}
}

// SetHalt ... 停止フラグを設定する
func (l *APULengthCounter) SetHalt(halt bool) {
	l.halt = halt
}

// Load ... 表の番号（$4003 などの bit 3〜7）から値をロードする。チャンネルが無効ならロードしない
func (l *APULengthCounter) Load(index byte) {
	if !l.enabled {
		return
	}
	l.value = lengthTable[index&0x1F]
}

// Clock ... フレームカウンタの半フレームで呼ぶ。停止フラグが 0 で値が 0 より大きければ 1 減らす
func (l *APULengthCounter) Clock() {
	if l.halt || l.value == 0 {
		return
	}
	l.value--
}

// Value ... いまの値
func (l *APULengthCounter) Value() byte {
	return l.value
}

// IsActive ... 値が 0 より大きいか（$4015 の読み出しのビット）
func (l *APULengthCounter) IsActive() bool {
	return l.value > 0
}
