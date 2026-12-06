package component_test

import (
	"testing"

	"nes-go/pkg/impl/component"
)

func TestAPULengthCounter(t *testing.T) {
	tests := []struct {
		name    string
		operate func(l *component.APULengthCounter)
		want    byte
	}{
		{
			name: "when enabled and load index 0x01, value is 254",
			operate: func(l *component.APULengthCounter) {
				l.SetEnabled(true)
				l.Load(0x01)
			},
			want: 254,
		},
		{
			name: "when enabled and load index 0x1F, value is 30",
			operate: func(l *component.APULengthCounter) {
				l.SetEnabled(true)
				l.Load(0x1F)
			},
			want: 30,
		},
		{
			name: "when disabled and load, value stays 0",
			operate: func(l *component.APULengthCounter) {
				l.Load(0x01)
			},
			want: 0,
		},
		{
			name: "when disabled after load, value becomes 0",
			operate: func(l *component.APULengthCounter) {
				l.SetEnabled(true)
				l.Load(0x01)
				l.SetEnabled(false)
			},
			want: 0,
		},
		{
			name: "when clocked twice, value decreases by 2",
			operate: func(l *component.APULengthCounter) {
				l.SetEnabled(true)
				l.Load(0x00)
				l.Clock()
				l.Clock()
			},
			want: 8,
		},
		{
			name: "when halted and clocked, value does not change",
			operate: func(l *component.APULengthCounter) {
				l.SetEnabled(true)
				l.Load(0x00)
				l.SetHalt(true)
				l.Clock()
			},
			want: 10,
		},
		{
			name: "when value is 0 and clocked, value stays 0",
			operate: func(l *component.APULengthCounter) {
				l.SetEnabled(true)
				l.Load(0x03)
				l.Clock()
				l.Clock()
				l.Clock()
			},
			want: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := component.NewAPULengthCounter()
			tt.operate(l)
			if got := l.Value(); got != tt.want {
				t.Errorf("wrong value\ngot : %v\nwant: %v", got, tt.want)
			}
			if got := l.IsActive(); got != (tt.want > 0) {
				t.Errorf("wrong active\ngot : %v\nwant: %v", got, tt.want > 0)
			}
		})
	}
}
