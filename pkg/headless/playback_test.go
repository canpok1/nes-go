package headless_test

import (
	"nes-go/pkg/domain"
	"nes-go/pkg/headless"
	"reflect"
	"strings"
	"testing"
)

func pressed(p domain.Pad) []domain.ButtonType {
	var got []domain.ButtonType
	for _, b := range domain.ButtonList {
		if p.IsPressed(b) {
			got = append(got, b)
		}
	}
	return got
}

func TestPlaybackPad(t *testing.T) {
	parse := func(s string) *headless.Script {
		script, err := headless.ParseScript(strings.NewReader(s))
		if err != nil {
			t.Fatal(err)
		}
		return script
	}
	// 手で操作するパッドの代わり。いつも B を押している
	manual := func() domain.Pad { return headless.NewScriptPad(parse("1000 B\n")) }
	script := parse("1 A\n1 -\n1 START\n") // 3 フレーム

	b := []domain.ButtonType{domain.ButtonTypeB}
	tests := []struct {
		name        string
		playAfter   int // この回数 Load したあとで Play する（-1 なら Play しない）
		stopAfter   int // この回数 Load したあとで Stop する（-1 なら Stop しない）
		loads       int
		want        [][]domain.ButtonType // Load するたびに押しているボタン
		wantPlaying []bool
		wantFrame   []int
	}{
		{
			name:        "when script is not played, return manual input",
			playAfter:   -1,
			stopAfter:   -1,
			loads:       2,
			want:        [][]domain.ButtonType{b, b},
			wantPlaying: []bool{false, false},
			wantFrame:   []int{0, 0},
		},
		{
			name:        "when script is played, return script input and go back to manual input after the end",
			playAfter:   1,
			stopAfter:   -1,
			loads:       6,
			want:        [][]domain.ButtonType{b, {domain.ButtonTypeA}, nil, {domain.ButtonTypeStart}, b, b},
			wantPlaying: []bool{false, true, true, true, false, false},
			wantFrame:   []int{0, 1, 2, 3, 0, 0},
		},
		{
			name:        "when script is stopped, return manual input",
			playAfter:   0,
			stopAfter:   1,
			loads:       3,
			want:        [][]domain.ButtonType{{domain.ButtonTypeA}, b, b},
			wantPlaying: []bool{true, false, false},
			wantFrame:   []int{1, 0, 0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := headless.NewPlaybackPad(manual())
			var got [][]domain.ButtonType
			var gotPlaying []bool
			var gotFrame []int
			for i := 0; i < tt.loads; i++ {
				if i == tt.playAfter {
					p.Play(script)
				}
				if i == tt.stopAfter {
					p.Stop()
				}
				if err := p.Load(); err != nil {
					t.Fatalf("unexpected error; %v", err)
				}
				got = append(got, pressed(p))
				playing, frame, total := p.Progress()
				gotPlaying = append(gotPlaying, playing)
				gotFrame = append(gotFrame, frame)
				if playing && total != 3 {
					t.Errorf("wrong total\nwant:%v\ngot :%v", 3, total)
				}
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong pressed buttons\nwant:%#v\ngot :%#v", tt.want, got)
			}
			if !reflect.DeepEqual(gotPlaying, tt.wantPlaying) || !reflect.DeepEqual(gotFrame, tt.wantFrame) {
				t.Errorf("wrong progress\nwant:%v %v\ngot :%v %v", tt.wantPlaying, tt.wantFrame, gotPlaying, gotFrame)
			}
		})
	}
}

func TestPlaybackPadProgressBeforeLoad(t *testing.T) {
	tests := []struct {
		name        string
		wantPlaying bool
		wantFrame   int
	}{
		{name: "when script is played but not loaded yet, frame is 0", wantPlaying: true, wantFrame: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := headless.NewPlaybackPad(headless.NewScriptPad(nil))
			p.Play(&headless.Script{Steps: []headless.Step{{Frames: 5}}})
			playing, frame, total := p.Progress()
			if playing != tt.wantPlaying || frame != tt.wantFrame || total != 5 {
				t.Errorf("wrong progress\nwant:%v %v %v\ngot :%v %v %v", tt.wantPlaying, tt.wantFrame, 5, playing, frame, total)
			}
		})
	}
}
