package component_test

import (
	"reflect"
	"testing"

	"nes-go/pkg/impl/component"
)

// newTestPulse は、長さカウンタを有効にした矩形波を返す
func newTestPulse(onesComplement bool) *component.APUPulse {
	l := component.NewAPULengthCounter()
	l.SetEnabled(true)
	return component.NewAPUPulse(onesComplement, l)
}

// pulseWaveform は、タイマーの周期 period（t）で、ステップ 0〜7 の出力を集める。
// 最初の ClockTimer でタイマーが 0 から t に戻ってステップ 1 へ進み、そのあとは t + 1 回ごとに1つ進む
func pulseWaveform(p *component.APUPulse, period int) []byte {
	got := []byte{p.Output()}
	p.ClockTimer()
	for step := 1; step < 8; step++ {
		got = append(got, p.Output())
		for i := 0; i <= period; i++ {
			p.ClockTimer()
		}
	}
	return got
}

func TestAPUPulseWaveform(t *testing.T) {
	tests := []struct {
		name    string
		control byte // $4000：DDLC VVVV（音量固定 15、長さカウンタ停止）
		timer   int  // 11 ビットの周期
		want    []byte
	}{
		{
			name:    "when duty 0 (12.5%), output 0 1 0 0 0 0 0 0 pattern",
			control: 0x3F,
			timer:   8,
			want:    []byte{0, 15, 0, 0, 0, 0, 0, 0},
		},
		{
			name:    "when duty 1 (25%), output 0 1 1 0 0 0 0 0 pattern",
			control: 0x7F,
			timer:   8,
			want:    []byte{0, 15, 15, 0, 0, 0, 0, 0},
		},
		{
			name:    "when duty 2 (50%), output 0 1 1 1 1 0 0 0 pattern",
			control: 0xBF,
			timer:   8,
			want:    []byte{0, 15, 15, 15, 15, 0, 0, 0},
		},
		{
			name:    "when duty 3 (25% negated), output 1 0 0 1 1 1 1 1 pattern",
			control: 0xFF,
			timer:   8,
			want:    []byte{15, 0, 0, 15, 15, 15, 15, 15},
		},
		{
			// タイマーの周期が 8 未満なら無音
			name:    "when timer is less than 8, output 0",
			control: 0xBF,
			timer:   7,
			want:    []byte{0, 0, 0, 0, 0, 0, 0, 0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newTestPulse(true)
			p.WriteControl(tt.control)
			p.WriteTimerLow(byte(tt.timer))
			p.WriteTimerHigh(byte(tt.timer>>8) | 0x08)
			got := pulseWaveform(p, tt.timer)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong waveform\ngot : %v\nwant: %v", got, tt.want)
			}
		})
	}
}

func TestAPUPulseOutputGate(t *testing.T) {
	tests := []struct {
		name    string
		operate func(p *component.APUPulse)
		want    byte
	}{
		{
			// デューティ 3 のステップ 0 は 1 なので、書いた直後に音量が出る
			name: "when duty 3 at step 0 with constant volume 9, output 9",
			operate: func(p *component.APUPulse) {
				p.WriteControl(0xF9)
				p.WriteTimerLow(0x00)
				p.WriteTimerHigh(0x09)
			},
			want: 9,
		},
		{
			// スイープが無効でも、目標の周期が $7FF を超えれば無音（周期 $400 をシフト 0 で足すと $800）
			name: "when sweep target exceeds 0x7FF, output 0 even if sweep is disabled",
			operate: func(p *component.APUPulse) {
				p.WriteControl(0xF9)
				p.WriteSweep(0x00)
				p.WriteTimerLow(0x00)
				p.WriteTimerHigh(0x0C)
			},
			want: 0,
		},
		{
			// 負方向なら目標は $7FF を超えないので鳴る
			name: "when sweep is negate, not muted by target",
			operate: func(p *component.APUPulse) {
				p.WriteControl(0xF9)
				p.WriteSweep(0x08)
				p.WriteTimerLow(0x00)
				p.WriteTimerHigh(0x0C)
			},
			want: 9,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newTestPulse(true)
			tt.operate(p)
			if got := p.Output(); got != tt.want {
				t.Errorf("wrong output\ngot : %v\nwant: %v", got, tt.want)
			}
		})
	}
}

// 長さカウンタは APU が持ち、矩形波には参照を渡す。長さカウンタが 0 になれば矩形波は無音になる
func TestAPUPulseLengthCounterGate(t *testing.T) {
	l := component.NewAPULengthCounter()
	l.SetEnabled(true)
	p := component.NewAPUPulse(true, l)
	p.WriteControl(0xF9)
	p.WriteTimerLow(0x00)
	p.WriteTimerHigh(0x09)

	l.SetEnabled(false)

	if got := p.Output(); got != 0 {
		t.Errorf("wrong output when length counter is 0\ngot : %v\nwant: %v", got, 0)
	}
}

func TestAPUPulseSweep(t *testing.T) {
	tests := []struct {
		name           string
		onesComplement bool
		sweep          byte // $4001：EPPP NSSS
		timer          uint16
		halfFrames     int
		wantTimers     []uint16 // 半フレームごとの、駆動した直後のタイマーの周期
	}{
		{
			// 周期 P = 0 なら毎半フレーム更新する。0x100 + (0x100 >> 1) = 0x180
			name:           "when sweep up with shift 1, period increases by period >> 1",
			onesComplement: true,
			sweep:          0x81,
			timer:          0x100,
			halfFrames:     2,
			wantTimers:     []uint16{0x180, 0x240},
		},
		{
			// 矩形波 1 は 1 の補数：0x100 - 0x80 - 1 = 0x7F
			name:           "when pulse 1 sweeps down, use ones' complement",
			onesComplement: true,
			sweep:          0x89,
			timer:          0x100,
			halfFrames:     1,
			wantTimers:     []uint16{0x7F},
		},
		{
			// 矩形波 2 は 2 の補数：0x100 - 0x80 = 0x80
			name:           "when pulse 2 sweeps down, use two's complement",
			onesComplement: false,
			sweep:          0x89,
			timer:          0x100,
			halfFrames:     1,
			wantTimers:     []uint16{0x80},
		},
		{
			// シフト量が 0 なら周期は変わらない
			name:           "when shift is 0, period does not change",
			onesComplement: true,
			sweep:          0x88,
			timer:          0x100,
			halfFrames:     2,
			wantTimers:     []uint16{0x100, 0x100},
		},
		{
			// 分周器の周期 P = 1 なら、リロードの次は 1 回待ってから更新する（2 半フレームに 1 回）
			name:           "when divider period is 1, period changes every 2 half frames",
			onesComplement: false,
			sweep:          0x99,
			timer:          0x100,
			halfFrames:     4,
			wantTimers:     []uint16{0x80, 0x80, 0x40, 0x40},
		},
		{
			// 無効なら周期は変わらない
			name:           "when sweep is disabled, period does not change",
			onesComplement: true,
			sweep:          0x01,
			timer:          0x100,
			halfFrames:     1,
			wantTimers:     []uint16{0x100},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newTestPulse(tt.onesComplement)
			p.WriteControl(0xBF)
			p.WriteTimerLow(byte(tt.timer))
			p.WriteTimerHigh(byte(tt.timer >> 8))
			p.WriteSweep(tt.sweep)
			var got []uint16
			for i := 0; i < tt.halfFrames; i++ {
				p.ClockHalfFrame()
				got = append(got, p.TimerPeriod())
			}
			if !reflect.DeepEqual(got, tt.wantTimers) {
				t.Errorf("wrong timer periods\ngot : %#v\nwant: %#v", got, tt.wantTimers)
			}
		})
	}
}
