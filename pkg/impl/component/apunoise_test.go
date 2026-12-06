package component_test

import (
	"testing"

	"nes-go/pkg/impl/component"
)

// newTestNoise は、長さカウンタを有効にし、音量固定 15・長さカウンタを読み込んだノイズを返す
func newTestNoise(period byte) *component.APUNoise {
	l := component.NewAPULengthCounter()
	l.SetEnabled(true)
	n := component.NewAPUNoise(l)
	n.WriteControl(0x3F)
	n.WritePeriod(period)
	n.WriteLength(0x08)
	return n
}

// noiseSequenceLength は、シフトレジスタを1つずつ進めて、出力（鳴る/鳴らない）の並びが何ステップで繰り返すかを返す。
// 周期 0（4 CPU サイクル）なので、ClockTimer 4 回で1ステップ進む
func noiseSequenceLength(n *component.APUNoise, warmup int, max int) int {
	step := func() bool {
		for i := 0; i < 4; i++ {
			n.ClockTimer()
		}
		return n.Output() > 0
	}
	for i := 0; i < warmup; i++ {
		step()
	}
	var seq []bool
	for i := 0; i < max*2; i++ {
		seq = append(seq, step())
	}
	for p := 1; p <= max; p++ {
		ok := true
		for i := 0; i+p < len(seq); i++ {
			if seq[i] != seq[i+p] {
				ok = false
				break
			}
		}
		if ok {
			return p
		}
	}
	return 0
}

func TestAPUNoiseSequence(t *testing.T) {
	tests := []struct {
		name   string
		period byte // $400E
		want   int  // 繰り返しの長さ
	}{
		{
			// 帰還が bit 0 XOR bit 1 なら 32767 ステップで繰り返す
			name:   "when mode is clear, sequence repeats every 32767 steps",
			period: 0x00,
			want:   32767,
		},
		{
			// 帰還が bit 0 XOR bit 6 なら 93 ステップ（シフトレジスタが 1 から始まるとき）
			name:   "when mode is set, sequence repeats every 93 steps",
			period: 0x80,
			want:   93,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := newTestNoise(tt.period)
			if got := noiseSequenceLength(n, 100, 32767); got != tt.want {
				t.Errorf("wrong sequence length\ngot : %v\nwant: %v", got, tt.want)
			}
		})
	}
}

func TestAPUNoisePeriod(t *testing.T) {
	tests := []struct {
		name   string
		period byte // $400E の P
		want   int  // シフトレジスタが進む間隔（CPU サイクル）
	}{
		{name: "when P is 0, shift every 4 CPU cycles", period: 0x00, want: 4},
		{name: "when P is 8, shift every 202 CPU cycles", period: 0x08, want: 202},
		{name: "when P is 15, shift every 4068 CPU cycles", period: 0x0F, want: 4068},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := newTestNoise(tt.period)
			// シフトレジスタは 1 から始まり、bit 0 が 1 のあいだは無音。最初の ClockTimer ですぐ進み 0x4000 になる（鳴る）。
			// そこから 14 回進むまで bit 0 は 0 のまま（鳴る）、15 回目で 1 になる（無音）
			n.ClockTimer()
			if n.Output() == 0 {
				t.Fatalf("wrong output after first shift\ngot : 0\nwant: 15")
			}
			cycles := 0
			for n.Output() > 0 {
				n.ClockTimer()
				cycles++
				if cycles > 14*tt.want+1 {
					t.Fatalf("output did not become 0")
				}
			}
			if cycles != 14*tt.want {
				t.Errorf("wrong cycles until bit 0 becomes 1\ngot : %v\nwant: %v (14 shifts x %v)", cycles, 14*tt.want, tt.want)
			}
		})
	}
}

func TestAPUNoiseOutput(t *testing.T) {
	tests := []struct {
		name          string
		disableLength bool // $4015 で無効にして長さカウンタを 0 にするか
		want          byte
	}{
		{
			// シフトレジスタの bit 0 が 0 なら、エンベロープの音量を出す
			name:          "when bit 0 is 0 and length counter is nonzero, output volume",
			disableLength: false,
			want:          15,
		},
		{
			// 長さカウンタが 0 なら、シフトレジスタの bit 0 が 0 でも無音
			name:          "when length counter is 0, output 0",
			disableLength: true,
			want:          0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := component.NewAPULengthCounter()
			l.SetEnabled(true)
			n := component.NewAPUNoise(l)
			n.WriteControl(0x3F)
			n.WriteLength(0x08)
			n.ClockTimer() // 1 → 0x4000：bit 0 が 0
			if tt.disableLength {
				l.SetEnabled(false)
			}
			if got := n.Output(); got != tt.want {
				t.Errorf("wrong output\ngot : %v\nwant: %v", got, tt.want)
			}
		})
	}
}
