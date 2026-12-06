package component

import "math"

// フィルタの遮断周波数。実機（NES）の DAC のあとの回路に合わせる（docs/spec/apu.md の「ミキサー」）
const (
	highPassCutoff = 90.0    // Hz
	lowPassCutoff  = 14000.0 // Hz
)

// APUSampler ... CPU サイクルごとのミキサーの出力を、指定したサンプルレートに間引く。
// 1 サンプルぶんの CPU サイクルの出力を平均し（平均がそのまま粗いアンチエイリアシングになる）、
// 1 次のハイパス（90 Hz）とローパス（14 kHz）を通す
type APUSampler struct {
	cyclesPerSample float64 // 1 サンプルあたりの CPU サイクル数（端数あり）

	sum      float64
	count    int
	position float64 // いまのサンプルの区切りまでの残りサイクル

	highPassAlpha float64
	highPassPrevX float64
	highPassPrevY float64
	lowPassAlpha  float64
	lowPassPrevY  float64

	samples []float32
}

// NewAPUSampler ... cpuClock は CPU のクロック（Hz）、sampleRate は出力のサンプルレート（Hz）
func NewAPUSampler(cpuClock float64, sampleRate int) *APUSampler {
	dt := 1.0 / float64(sampleRate)
	hpRC := 1.0 / (2 * math.Pi * highPassCutoff)
	lpRC := 1.0 / (2 * math.Pi * lowPassCutoff)
	s := &APUSampler{
		cyclesPerSample: cpuClock / float64(sampleRate),
		highPassAlpha:   hpRC / (hpRC + dt),
		lowPassAlpha:    dt / (lpRC + dt),
	}
	s.position = s.cyclesPerSample
	return s
}

// Add ... 1 CPU サイクルぶんのミキサーの出力を足す
func (s *APUSampler) Add(v float32) {
	s.sum += float64(v)
	s.count++
	s.position--
	if s.position > 0 {
		return
	}
	s.position += s.cyclesPerSample

	x := s.sum / float64(s.count)
	s.sum = 0
	s.count = 0

	// 1 次のハイパス：y[n] = a × (y[n-1] + x[n] - x[n-1])
	hp := s.highPassAlpha * (s.highPassPrevY + x - s.highPassPrevX)
	s.highPassPrevX = x
	s.highPassPrevY = hp
	// 1 次のローパス：y[n] = y[n-1] + a × (x[n] - y[n-1])
	s.lowPassPrevY += s.lowPassAlpha * (hp - s.lowPassPrevY)

	s.samples = append(s.samples, float32(s.lowPassPrevY))
}

// Len ... 溜まっているサンプル数
func (s *APUSampler) Len() int {
	return len(s.samples)
}

// Take ... 溜まったサンプルを返して空にする
func (s *APUSampler) Take() []float32 {
	out := s.samples
	s.samples = make([]float32, 0, cap(out))
	return out
}
