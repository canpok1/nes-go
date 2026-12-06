package component_test

import (
	"math"
	"testing"

	"nes-go/pkg/impl/component"
)

func TestMixAPU(t *testing.T) {
	tests := []struct {
		name                                 string
		pulse1, pulse2, triangle, noise, dmc byte
		want                                 float64
	}{
		{name: "when all channels are 0, return 0", want: 0},
		// pulse_table[30] = 95.52 / (8128 / 30 + 100)
		{name: "when both pulses are 15, return pulse_table[30]", pulse1: 15, pulse2: 15, want: 95.52 / (8128.0/30 + 100)},
		// tnd_table[3*15 + 2*15 + 127] = tnd_table[202]
		{name: "when triangle, noise and dmc are max, return tnd_table[202]", triangle: 15, noise: 15, dmc: 127, want: 163.67 / (24329.0/202 + 100)},
		{name: "when pulse 1 is 8 and triangle is 4, return pulse_table[8] + tnd_table[12]", pulse1: 8, triangle: 4, want: 95.52/(8128.0/8+100) + 163.67/(24329.0/12+100)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := component.MixAPU(tt.pulse1, tt.pulse2, tt.triangle, tt.noise, tt.dmc)
			if math.Abs(float64(got)-tt.want) > 1e-6 {
				t.Errorf("wrong output\ngot : %v\nwant: %v", got, tt.want)
			}
		})
	}
}
