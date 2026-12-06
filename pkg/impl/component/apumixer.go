package component

// pulseTable・tndTable ... ミキサーの近似の表（docs/spec/apu.md の「ミキサー」）
var (
	pulseTable [31]float32
	tndTable   [203]float32
)

func init() {
	for n := 1; n < len(pulseTable); n++ {
		pulseTable[n] = float32(95.52 / (8128.0/float64(n) + 100))
	}
	for n := 1; n < len(tndTable); n++ {
		tndTable[n] = float32(163.67 / (24329.0/float64(n) + 100))
	}
}

// MixAPU ... 各チャンネルの出力（矩形波・三角波・ノイズは 0〜15、DMC は 0〜127）を混ぜ、およそ 0.0〜1.0 の値にする
func MixAPU(pulse1, pulse2, triangle, noise, dmc byte) float32 {
	return pulseTable[pulse1+pulse2] + tndTable[3*int(triangle)+2*int(noise)+int(dmc)]
}
