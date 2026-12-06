package headless_test

import (
	"errors"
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
		replayAfter int // この回数 Load したあとで、もう一度 Play する（0 ならしない）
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
			name:        "when script is played again while playing, restart it from the first frame",
			playAfter:   0,
			replayAfter: 2,
			stopAfter:   -1,
			loads:       5,
			want:        [][]domain.ButtonType{{domain.ButtonTypeA}, nil, {domain.ButtonTypeA}, nil, {domain.ButtonTypeStart}},
			wantPlaying: []bool{true, true, true, true, true},
			wantFrame:   []int{1, 2, 1, 2, 3},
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
				if i == tt.playAfter || (tt.replayAfter > 0 && i == tt.replayAfter) {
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

// errPad は Load がいつもエラーを返すパッド
type errPad struct{}

func (errPad) Load() error                      { return errors.New("broken pad") }
func (errPad) IsPressed(domain.ButtonType) bool { return false }

func TestPlaybackPadProgressBeforeLoad(t *testing.T) {
	script := &headless.Script{Steps: []headless.Step{{Frames: 5}}}
	tests := []struct {
		name        string
		change      func(p *headless.PlaybackPad)
		wantPlaying bool
		wantTotal   int
	}{
		{name: "when nothing is played, not playing", change: func(p *headless.PlaybackPad) {}, wantPlaying: false},
		{name: "when script is played but not loaded yet, playing from frame 0", change: func(p *headless.PlaybackPad) { p.Play(script) }, wantPlaying: true, wantTotal: 5},
		{name: "when script is reset, playing from frame 0", change: func(p *headless.PlaybackPad) { p.Reset(script) }, wantPlaying: true, wantTotal: 5},
		{name: "when stop is requested, not playing", change: func(p *headless.PlaybackPad) { p.Reset(script); p.Stop() }, wantPlaying: false},
		{name: "when reset with nil, not playing", change: func(p *headless.PlaybackPad) { p.Play(script); p.Reset(nil) }, wantPlaying: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := headless.NewPlaybackPad(headless.NewScriptPad(nil))
			tt.change(p)
			playing, frame, total := p.Progress()
			if playing != tt.wantPlaying || frame != 0 || total != tt.wantTotal {
				t.Errorf("wrong progress\nwant:%v %v %v\ngot :%v %v %v", tt.wantPlaying, 0, tt.wantTotal, playing, frame, total)
			}
		})
	}
}

func TestPlaybackPadSwitchTiming(t *testing.T) {
	// Play・Stop は次の Load まで入力を変えない（フレームの途中で入力の出どころを変えない）。Reset はすぐに変える
	a := &headless.Script{Steps: []headless.Step{{Frames: 10, Buttons: []domain.ButtonType{domain.ButtonTypeA}}}}
	b := []domain.ButtonType{domain.ButtonTypeB}
	tests := []struct {
		name       string
		change     func(p *headless.PlaybackPad)
		wantBefore []domain.ButtonType // 切り替えたあと、Load する前
		wantAfter  []domain.ButtonType // Load したあと
	}{
		{
			name:       "when stop is requested while playing, keep script input until next load",
			change:     func(p *headless.PlaybackPad) { p.Stop() },
			wantBefore: []domain.ButtonType{domain.ButtonTypeA},
			wantAfter:  b,
		},
		{
			name:       "when reset with nil while playing, return manual input at once",
			change:     func(p *headless.PlaybackPad) { p.Reset(nil) },
			wantBefore: b,
			wantAfter:  b,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			manual, err := headless.ParseScript(strings.NewReader("1000 B\n"))
			if err != nil {
				t.Fatal(err)
			}
			p := headless.NewPlaybackPad(headless.NewScriptPad(manual))
			p.Reset(a)
			if err := p.Load(); err != nil {
				t.Fatal(err)
			}
			tt.change(p)
			if got := pressed(p); !reflect.DeepEqual(got, tt.wantBefore) {
				t.Errorf("wrong buttons before load\nwant:%#v\ngot :%#v", tt.wantBefore, got)
			}
			if err := p.Load(); err != nil {
				t.Fatal(err)
			}
			if got := pressed(p); !reflect.DeepEqual(got, tt.wantAfter) {
				t.Errorf("wrong buttons after load\nwant:%#v\ngot :%#v", tt.wantAfter, got)
			}
		})
	}
}

func TestPlaybackPadLoadError(t *testing.T) {
	tests := []struct {
		name    string
		wantErr string
	}{
		{name: "when manual pad fails to load, return wrapped error", wantErr: "failed to load manual pad: broken pad"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := headless.NewPlaybackPad(errPad{})
			if err := p.Load(); err == nil || err.Error() != tt.wantErr {
				t.Errorf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
		})
	}
}
