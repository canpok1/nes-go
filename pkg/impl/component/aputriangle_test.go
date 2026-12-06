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

func TestAPUTriangleLengthCounterStops(t *testing.T) {
	// 長さカウンタが 0 なら、線形カウンタが 0 でなくてもシーケンサは止まり、止まった位置の値を出し続ける
	tr, l := newTestTriangle()
	tr.WriteLinearCounter(0xFF)
	tr.WriteTimerLow(0x00)
	tr.WriteTimerHigh(0x08)
	tr.ClockQuarterFrame()
	for i := 0; i < 5; i++ {
		tr.ClockTimer() // 周期 0 なので毎回進む：15→14→13→12→11
	}
	before := tr.Output()
	l.SetEnabled(false)
	for i := 0; i < 5; i++ {
		tr.ClockTimer()
	}
	if got := tr.Output(); got != before || got != 10 {
		t.Errorf("wrong output\ngot : %v\nwant: %v (stays)", got, 10)
	}
}

func TestAPUTriangleLinearCounter(t *testing.T) {
	tests := []struct {
		name    string
		linear  byte // $4008
		quarter int  // $400B の書き込みのあとに四分フレームを進める回数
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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr, _ := newTestTriangle()
			tr.WriteLinearCounter(tt.linear)
			tr.WriteTimerLow(0x00)
			tr.WriteTimerHigh(0x08)
			for i := 0; i < tt.quarter; i++ {
				tr.ClockQuarterFrame()
			}
			before := tr.Output()
			tr.ClockTimer()
			if got := tr.Output() != before; got != tt.want {
				t.Errorf("wrong advance\ngot : %v\nwant: %v", got, tt.want)
			}
		})
	}
}
