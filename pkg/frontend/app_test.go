package frontend

import (
	"io/fs"
	"nes-go/pkg/launcher"
	"reflect"
	"testing"
	"testing/fstest"
)

func TestPrintable(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "when string is ascii, keep it", in: "game-1.nes", want: "game-1.nes"},
		{name: "when string is japanese, keep it", in: "ゲーム.nes", want: "ゲーム.nes"},
		{name: "when string has control code, replace it with ?", in: "a\tb\n", want: "a?b?"},
		{name: "when string has delete code, replace it with ?", in: "a\x7fb", want: "a?b"},
		{name: "when string has line or paragraph separator, replace it with ?", in: "a\u0085b\u2028c\u2029d", want: "a?b?c?d"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := printable(tt.in); got != tt.want {
				t.Errorf("wrong string\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}

func TestTruncate(t *testing.T) {
	face, err := newMenuFace()
	if err != nil {
		t.Fatalf("failed to load font: %v", err)
	}
	width := func(s string) float64 { return textWidth(s, face) }
	tests := []struct {
		name      string
		in        string
		width     float64
		wantRight string
		wantLeft  string
	}{
		{name: "when string fits, keep it", in: "abcdef", width: width("abcdef"), wantRight: "abcdef", wantLeft: "abcdef"},
		{name: "when string is too long, cut it with ellipsis", in: "abcdefgh", width: width("abc…"), wantRight: "abc…", wantLeft: "…fgh"},
		{name: "when japanese string is too long, cut it by rune", in: "日本語のファイル名.nes", width: width("日本語…"), wantRight: "日本語…", wantLeft: "…名.nes"},
		{name: "when cut point is before combining mark, keep it with its base", in: "ケ\u3099ームケ\u3099ーム", width: width("ケ\u3099ーム…"), wantRight: "ケ\u3099ーム…", wantLeft: "…ケ\u3099ーム"},
		{name: "when width is narrower than ellipsis, return empty", in: "abcdefgh", width: 1, wantRight: "", wantLeft: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := truncateRight(tt.in, tt.width, face); got != tt.wantRight {
				t.Errorf("wrong truncateRight\ngot : %#v\nwant: %#v", got, tt.wantRight)
			}
			if got := truncateLeft(tt.in, tt.width, face); got != tt.wantLeft {
				t.Errorf("wrong truncateLeft\ngot : %#v\nwant: %#v", got, tt.wantLeft)
			}
		})
	}
}

func TestKeepMarks(t *testing.T) {
	rs := []rune("aケ\u3099b")
	tests := []struct {
		name string
		n    int
		d    int
		want int
	}{
		{name: "when cut point is not before combining mark, keep it", n: 1, d: -1, want: 1},
		{name: "when cut point is before combining mark and d is -1, move it before base", n: 2, d: -1, want: 1},
		{name: "when cut point is before combining mark and d is 1, move it after mark", n: 2, d: 1, want: 3},
		{name: "when cut point is at the end, keep it", n: 4, d: 1, want: 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := keepMarks(rs, tt.n, tt.d); got != tt.want {
				t.Errorf("wrong position\ngot : %v\nwant: %v", got, tt.want)
			}
		})
	}
}

func TestMenuRow(t *testing.T) {
	tests := []struct {
		name string
		y    int
		want int
	}{
		{name: "when y is above items, return -1", y: menuItemTop - 1, want: -1},
		{name: "when y is on the first item, return 0", y: menuItemTop, want: 0},
		{name: "when y is on the bottom of the first item, return 0", y: menuItemTop + lineHeight - 1, want: 0},
		{name: "when y is on the second item, return 1", y: menuItemTop + lineHeight, want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := menuRow(tt.y); got != tt.want {
				t.Errorf("wrong row\ngot : %v\nwant: %v", got, tt.want)
			}
		})
	}
}

func TestWheelAccumulator(t *testing.T) {
	tests := []struct {
		name string
		dys  []float64
		want []int
	}{
		{name: "when wheel turns one step, move once", dys: []float64{1}, want: []int{1}},
		{name: "when small values come in a row, move once they add up to one step", dys: []float64{0.4, 0.4, 0.4, 0.4}, want: []int{0, 0, 1, 0}},
		{name: "when wheel turns down, move down", dys: []float64{-0.5, -0.5}, want: []int{0, -1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &wheelAccumulator{}
			got := []int{}
			for _, dy := range tt.dys {
				got = append(got, w.add(0, dy))
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong moves\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}

func TestDroppedFiles(t *testing.T) {
	tests := []struct {
		name      string
		fsys      fs.FS
		wantPaths []string
		wantFiles []launcher.File
	}{
		{name: "when nothing is dropped, return nil", fsys: nil},
		{
			name:      "when entries do not have real path, read their contents",
			fsys:      fstest.MapFS{"a.nes": {Data: []byte("rom")}, "b.txt": {Data: []byte("1 A\n")}},
			wantFiles: []launcher.File{{Name: "a.nes", Data: []byte("rom")}, {Name: "b.txt", Data: []byte("1 A\n")}},
		},
		{
			name: "when folder without real path is dropped, skip it",
			fsys: fstest.MapFS{"roms/a.nes": {Data: []byte("rom")}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			paths, files := droppedFiles(tt.fsys)
			if !reflect.DeepEqual(paths, tt.wantPaths) {
				t.Errorf("wrong paths\ngot : %#v\nwant: %#v", paths, tt.wantPaths)
			}
			if !reflect.DeepEqual(files, tt.wantFiles) {
				t.Errorf("wrong files\ngot : %#v\nwant: %#v", files, tt.wantFiles)
			}
		})
	}
}

func TestPlaybackLabel(t *testing.T) {
	tests := []struct {
		name  string
		frame int
		total int
		want  string
	}{
		{name: "when script is playing, show frame and total", frame: 12, total: 300, want: "スクリプト再生中 12/300（Esc: メニュー）"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := playbackLabel(tt.frame, tt.total); got != tt.want {
				t.Errorf("wrong label\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}

func TestRemoteLabel(t *testing.T) {
	tests := []struct {
		name    string
		active  bool
		buttons launcher.Buttons
		want    string
	}{
		{name: "when remote is not active, show nothing", active: false, want: ""},
		{name: "when remote is active without buttons, show AI label", active: true, want: "AI 操作中"},
		{name: "when remote holds B and RIGHT, show arrow and B", active: true, buttons: launcher.ButtonB | launcher.ButtonRight, want: "AI 操作中 → B"},
		{name: "when remote holds all directions, show arrows in order", active: true, buttons: launcher.ButtonRight | launcher.ButtonLeft | launcher.ButtonDown | launcher.ButtonUp, want: "AI 操作中 ↑ ↓ ← →"},
		{name: "when remote holds START, SELECT and A, show names in order", active: true, buttons: launcher.ButtonA | launcher.ButtonStart | launcher.ButtonSelect, want: "AI 操作中 SELECT START A"},
		{name: "when remote holds buttons but is not active, show nothing", active: false, buttons: launcher.ButtonA, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := remoteLabel(tt.active, tt.buttons); got != tt.want {
				t.Errorf("wrong label\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}
