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
		{name: "when string has non ascii, replace each rune with ?", in: "ゲーム.nes", want: "???.nes"},
		{name: "when string has control code, replace it with ?", in: "a\tb", want: "a?b"},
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
	tests := []struct {
		name      string
		in        string
		n         int
		wantRight string
		wantLeft  string
	}{
		{name: "when string fits, keep it", in: "abcdef", n: 6, wantRight: "abcdef", wantLeft: "abcdef"},
		{name: "when string is too long, cut it with ...", in: "abcdefgh", n: 6, wantRight: "abc...", wantLeft: "...fgh"},
		{name: "when n is 3 or less, cut it without ...", in: "abcdefgh", n: 2, wantRight: "ab", wantLeft: "gh"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := truncateRight(tt.in, tt.n); got != tt.wantRight {
				t.Errorf("wrong truncateRight\ngot : %#v\nwant: %#v", got, tt.wantRight)
			}
			if got := truncateLeft(tt.in, tt.n); got != tt.wantLeft {
				t.Errorf("wrong truncateLeft\ngot : %#v\nwant: %#v", got, tt.wantLeft)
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
		{name: "when script is playing, show frame and total", frame: 12, total: 300, want: "SCRIPT 12/300 (Esc: menu)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := playbackLabel(tt.frame, tt.total); got != tt.want {
				t.Errorf("wrong label\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}
