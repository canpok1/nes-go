package headless_test

import (
	"nes-go/pkg/domain"
	"nes-go/pkg/headless"
	"reflect"
	"strings"
	"testing"
)

func TestParseScript(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		want    *headless.Script
		wantErr string
	}{
		{
			name: "when script has steps, comments and blank lines, return steps",
			src:  "# title\n\n120 -   # wait\n2 START\n60 right b\n",
			want: &headless.Script{Steps: []headless.Step{
				{Frames: 120},
				{Frames: 2, Buttons: []domain.ButtonType{domain.ButtonTypeStart}},
				{Frames: 60, Buttons: []domain.ButtonType{domain.ButtonTypeRight, domain.ButtonTypeB}},
			}},
		},
		{
			name: "when script is empty, return no steps",
			src:  "",
			want: &headless.Script{},
		},
		{
			name:    "when frames is not a number, return error",
			src:     "x START\n",
			wantErr: `failed to parse script, frames is invalid; line: 1, value: "x"`,
		},
		{
			name:    "when frames is negative, return error",
			src:     "-1 START\n",
			wantErr: `failed to parse script, frames is invalid; line: 1, value: "-1"`,
		},
		{
			name:    "when button is unknown, return error",
			src:     "1 -\n1 JUMP\n",
			wantErr: `failed to parse script, button is unknown; line: 2, value: "JUMP"`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := headless.ParseScript(strings.NewReader(test.src))
			if test.wantErr != "" {
				if err == nil || err.Error() != test.wantErr {
					t.Errorf("wrong error\nwant:%v\ngot :%v", test.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error; %v", err)
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Errorf("wrong script\nwant:%#v\ngot :%#v", test.want, got)
			}
		})
	}
}

func TestScriptTotalFrames(t *testing.T) {
	s := &headless.Script{Steps: []headless.Step{{Frames: 3}, {Frames: 0}, {Frames: 5}}}
	if got := s.TotalFrames(); got != 8 {
		t.Errorf("wrong total frames\nwant:%v\ngot :%v", 8, got)
	}
}

func TestScriptPad(t *testing.T) {
	script := &headless.Script{Steps: []headless.Step{
		{Frames: 2},
		{Frames: 1, Buttons: []domain.ButtonType{domain.ButtonTypeA, domain.ButtonTypeRight}},
		{Frames: 0, Buttons: []domain.ButtonType{domain.ButtonTypeB}},
		{Frames: 1, Buttons: []domain.ButtonType{domain.ButtonTypeStart}},
	}}

	tests := []struct {
		name  string
		loads int
		want  []domain.ButtonType
	}{
		{name: "when frame is 0, nothing is pressed", loads: 1, want: nil},
		{name: "when frame is 1, nothing is pressed", loads: 2, want: nil},
		{name: "when frame is 2, A and RIGHT are pressed", loads: 3, want: []domain.ButtonType{domain.ButtonTypeA, domain.ButtonTypeRight}},
		{name: "when frame is 3, step with 0 frames is skipped and START is pressed", loads: 4, want: []domain.ButtonType{domain.ButtonTypeStart}},
		{name: "when frame is after script, nothing is pressed", loads: 5, want: nil},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pad := headless.NewScriptPad(script)
			for i := 0; i < test.loads; i++ {
				if err := pad.Load(); err != nil {
					t.Fatalf("unexpected error; %v", err)
				}
			}
			var got []domain.ButtonType
			for _, b := range domain.ButtonList {
				if pad.IsPressed(b) {
					got = append(got, b)
				}
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Errorf("wrong pressed buttons\nwant:%#v\ngot :%#v", test.want, got)
			}
		})
	}
}

func TestScriptPadWithNilScript(t *testing.T) {
	pad := headless.NewScriptPad(nil)
	if err := pad.Load(); err != nil {
		t.Fatalf("unexpected error; %v", err)
	}
	for _, b := range domain.ButtonList {
		if pad.IsPressed(b) {
			t.Errorf("wrong pressed\nwant:%v\ngot :%v (button: %v)", false, true, b)
		}
	}
}

func TestRenderer(t *testing.T) {
	var frames []int
	r := headless.NewRenderer(func(frame int, s *domain.Screen) error {
		frames = append(frames, frame)
		return nil
	})
	for i := 0; i < 3; i++ {
		if err := r.Render(&domain.Screen{}); err != nil {
			t.Fatalf("unexpected error; %v", err)
		}
	}
	if !reflect.DeepEqual(frames, []int{1, 2, 3}) || r.Frame() != 3 {
		t.Errorf("wrong frames\nwant:%v\ngot :%v (Frame(): %v)", []int{1, 2, 3}, frames, r.Frame())
	}
}
