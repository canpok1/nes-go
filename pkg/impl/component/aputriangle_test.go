package component_test

import (
	"reflect"
	"testing"

	"nes-go/pkg/impl/component"
)

// newTestTriangle は、長さカウンタを有効にした三角波を返す
func newTestTriangle() (*component.APUTriangle, *component.APULengthCounter) {
	l := component.NewAPULengthCounter()
	l.SetEnabled(true)
	return component.NewAPUTriangle(l), l
}

// triangleOutputs は、ClockTimer を period+1 回呼ぶごとの出力を n 個集める。
// タイマーは 0 から始まるので、最初の ClockTimer で t に戻ってステップが進み、そのあとは t + 1 回ごとに1つ進む
func triangleOutputs(tr *component.APUTriangle, period int, n int) []byte {
	got := []byte{}
	for i := 0; i < n; i++ {
		got = append(got, tr.Output())
		for j := 0; j <= period; j++ {
			tr.ClockTimer()
		}
	}
	return got
}

func TestAPUTriangleWaveform(t *testing.T) {
	tests := []struct {
		name    string
		linear  byte // $4008
		quarter int  // 線形カウンタを動かす四分フレームの回数
		want    []byte
	}{
		{
			// 長さカウンタと線形カウンタが 0 でなければ、15→0→15 の 32 ステップを繰り返す
			name:    "when both counters are nonzero, output 32-step triangle",
			linear:  0xFF,
			quarter: 1,
			want: []byte{
				15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1, 0,
				0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15,
				15, 14,
			},
		},
		{
			// 四分フレームでまだリロードしていない（線形カウンタが 0）なら、シーケンサは止まったまま
			name:    "when linear counter is not reloaded yet, sequencer does not advance",
			linear:  0xFF,
			quarter: 0,
			want:    []byte{15, 15, 15, 15},
		},
		{
			// リロード値 0 を読み込むと止まる（$4008 に $80 を書いて止める方法）
			name:    "when linear counter is reloaded with 0, sequencer does not advance",
			linear:  0x80,
			quarter: 1,
			want:    []byte{15, 15, 15, 15},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr, _ := newTestTriangle()
			tr.WriteLinearCounter(tt.linear)
			tr.WriteTimerLow(0x10)
			tr.WriteTimerHigh(0x08) // 長さカウンタのロード値の番号 1（254）、周期の上位 0
			for i := 0; i < tt.quarter; i++ {
				tr.ClockQuarterFrame()
			}
			got := triangleOutputs(tr, 0x10, len(tt.want))
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong output\ngot : %v\nwant: %v", got, tt.want)
			}
		})
	}
}

func TestAPUTriangleLengthCounter(t *testing.T) {
	tests := []struct {
		name          string
		disableLength bool // 5 ステップ進めたあとに $4015 で無効にして長さカウンタを 0 にするか
		want          byte // さらに ClockTimer を 5 回呼んだあとの出力
	}{
		{
			// 周期 2 なら ClockTimer 3 回で 1 ステップ進む。10 ステップ進んで 15 から 5 になる
			name:          "when length counter is nonzero, sequencer keeps advancing",
			disableLength: false,
			want:          5,
		},
		{
			// 長さカウンタが 0 なら、線形カウンタが 0 でなくてもシーケンサは止まり、止まった位置の値（10）を出し続ける
			name:          "when length counter is 0, sequencer stops and keeps its output",
			disableLength: true,
			want:          10,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr, l := newTestTriangle()
			tr.WriteLinearCounter(0xFF)
			tr.WriteTimerLow(0x02)
			tr.WriteTimerHigh(0x08)
			tr.ClockQuarterFrame()
			triangleOutputs(tr, 2, 5) // 15 から 5 ステップ進めて 10 にする
			if tt.disableLength {
				l.SetEnabled(false)
			}
			triangleOutputs(tr, 2, 5)
			if got := tr.Output(); got != tt.want {
				t.Errorf("wrong output\ngot : %v\nwant: %v", got, tt.want)
			}
		})
	}
}

func TestAPUTriangleUltrasonic(t *testing.T) {
	tests := []struct {
		name   string
		period byte // $400A（上位は 0）
		want   []byte
	}{
		{
			// 周期 0・1 は可聴域を超える（実機ではフィルタで平均され、振幅の半分ほどの一定値になる）ので、7 を出す
			name:   "when timer period is 0, output constant 7",
			period: 0x00,
			want:   []byte{7, 7, 7, 7},
		},
		{
			name:   "when timer period is 1, output constant 7",
			period: 0x01,
			want:   []byte{7, 7, 7, 7},
		},
		{
			name:   "when timer period is 2, output triangle",
			period: 0x02,
			want:   []byte{15, 14, 13, 12},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr, _ := newTestTriangle()
			tr.WriteLinearCounter(0xFF)
			tr.WriteTimerLow(tt.period)
			tr.WriteTimerHigh(0x08)
			tr.ClockQuarterFrame()
			got := triangleOutputs(tr, int(tt.period), len(tt.want))
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong output\ngot : %v\nwant: %v", got, tt.want)
			}
		})
	}
}

func TestAPUTriangleLinearCounter(t *testing.T) {
	tests := []struct {
		name    string
		linear  byte // $4008
		quarter int  // $400B の書き込みのあとに四分フレームを進める回数
		rewrite bool // そのあと、もう一度 $400B を書いて四分フレームを 1 回進めるか
		want    bool // そのあと、シーケンサが進むか（線形カウンタ > 0）
	}{
		{
			// 制御フラグ 0：リロード値 3 を読み込み、そのあと 1 ずつ減る。4 回目で 3-3=0
			name:    "when control is clear, counter reloads once then counts down to 0",
			linear:  0x03,
			quarter: 4,
			want:    false,
		},
		{
			name:    "when control is clear and counter has not reached 0, sequencer advances",
			linear:  0x03,
			quarter: 3,
			want:    true,
		},
		{
			// 制御フラグ 1：リロードフラグが下りないので、毎回リロードされ続けて 0 にならない
			name:    "when control is set, counter keeps reloading",
			linear:  0x83,
			quarter: 10,
			want:    true,
		},
		{
			// 0 まで減ったあとでも、$400B を書くとリロードフラグが立ち、次の四分フレームで R を読み込み直す
			name:    "when $400B is written again after counter reaches 0, counter reloads",
			linear:  0x03,
			quarter: 4,
			rewrite: true,
			want:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr, _ := newTestTriangle()
			tr.WriteLinearCounter(tt.linear)
			tr.WriteTimerLow(0x02)
			tr.WriteTimerHigh(0x08)
			for i := 0; i < tt.quarter; i++ {
				tr.ClockQuarterFrame()
			}
			if tt.rewrite {
				tr.WriteTimerHigh(0x08)
				tr.ClockQuarterFrame()
			}
			before := tr.Output()
			triangleOutputs(tr, 2, 1)
			if got := tr.Output() != before; got != tt.want {
				t.Errorf("wrong advance\ngot : %v\nwant: %v", got, tt.want)
			}
		})
	}
}
