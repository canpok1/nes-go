package launcher_test

import (
	"nes-go/pkg/launcher"
	"reflect"
	"testing"
)

// newBrowserLauncher は st に設定と ROM の中身を置く、ブラウザ向けの Launcher を作る。picked に PickFile で頼まれた拡張子を溜める
func newBrowserLauncher(t *testing.T, st launcher.Storage, f *fakeFactory, picked *[]string) *launcher.Launcher {
	t.Helper()
	l := launcher.New(launcher.Options{
		NewMachine: f.newMachine,
		Renderer:   nopRenderer{},
		Pad:        nopPad{},
		Browser: &launcher.BrowserOptions{
			Storage:  st,
			PickFile: func(ext string) { *picked = append(*picked, ext) },
		},
	})
	t.Cleanup(l.Close)
	return l
}

func storedNames(t *testing.T, st launcher.Storage) []string {
	t.Helper()
	names, err := st.List("")
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func TestBrowserLauncherMainMenu(t *testing.T) {
	tests := []struct {
		name       string
		drop       []launcher.File
		wantItems  []string
		wantPicked []string // 最後の項目を選んだときに PickFile に渡る拡張子
	}{
		{
			name:       "when nothing is opened, show only open rom file",
			wantItems:  []string{"Open ROM file..."},
			wantPicked: []string{".nes"},
		},
		{
			name:      "when rom is running, show script file and recent roms instead of folders and quit",
			drop:      []launcher.File{{Name: "a.nes", Data: []byte("rom")}},
			wantItems: []string{"Resume", "Power cycle (restart this ROM)", "Play input script file...", "Recent ROMs", "Open ROM file..."},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var picked []string
			l := newBrowserLauncher(t, launcher.NewMemoryStorage(), &fakeFactory{}, &picked)
			l.DropFiles(tt.drop)
			if l.Running() {
				l.Press(launcher.KeyBack)
			}
			v := l.View(20)
			if !reflect.DeepEqual(v.Items, tt.wantItems) {
				t.Fatalf("wrong items\ngot : %#v\nwant: %#v", v.Items, tt.wantItems)
			}
			if tt.wantPicked == nil {
				return
			}
			for range len(v.Items) - 1 {
				l.Press(launcher.KeyDown)
			}
			l.Press(launcher.KeyEnter)
			if !reflect.DeepEqual(picked, tt.wantPicked) {
				t.Errorf("wrong picked\ngot : %#v\nwant: %#v", picked, tt.wantPicked)
			}
		})
	}
}

func TestBrowserLauncherDropFiles(t *testing.T) {
	tests := []struct {
		name        string
		running     bool // 先に ROM を動かしておく
		drop        []launcher.File
		wantRunning bool
		wantTitle   string // 空なら見ない
		wantMessage bool
		wantRecent  []string
		wantStored  []string
	}{
		{
			name:        "when rom is dropped, run it and store it as recent",
			drop:        []launcher.File{{Name: "a.nes", Data: []byte("rom")}},
			wantRunning: true,
			wantRecent:  []string{"roms/a.nes"},
			wantStored:  []string{"config.json", "roms/a.nes"},
		},
		{
			name:        "when broken rom is dropped, show message and do not store it",
			drop:        []launcher.File{{Name: "broken.nes", Data: []byte("broken")}},
			wantMessage: true,
			wantStored:  []string{},
		},
		{
			name:        "when script is dropped without rom, show message",
			drop:        []launcher.File{{Name: "s.txt", Data: []byte("3 A\n")}},
			wantMessage: true,
			wantStored:  []string{},
		},
		{
			name:        "when script is dropped while rom is running, show how to play it",
			running:     true,
			drop:        []launcher.File{{Name: "s.txt", Data: []byte("3 A\n")}},
			wantRunning: true,
			wantTitle:   "Play s.txt (3 frames)",
			wantRecent:  []string{"roms/a.nes"},
			wantStored:  []string{"config.json", "roms/a.nes"},
		},
		{
			name:        "when unsupported file is dropped, show message",
			drop:        []launcher.File{{Name: "readme.md", Data: []byte("x")}},
			wantMessage: true,
			wantStored:  []string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := launcher.NewMemoryStorage()
			var picked []string
			l := newBrowserLauncher(t, st, &fakeFactory{}, &picked)
			if tt.running {
				l.DropFiles([]launcher.File{{Name: "a.nes", Data: []byte("rom")}})
			}
			l.DropFiles(tt.drop)

			if l.Running() != tt.wantRunning {
				t.Errorf("wrong running\ngot : %v\nwant: %v", l.Running(), tt.wantRunning)
			}
			v := l.View(20)
			if tt.wantTitle != "" && v.Title != tt.wantTitle {
				t.Errorf("wrong title\ngot : %#v\nwant: %#v", v.Title, tt.wantTitle)
			}
			if got := v.Message != ""; got != tt.wantMessage {
				t.Errorf("wrong message\ngot : %#v\nwant message: %v", v.Message, tt.wantMessage)
			}
			if got := l.Config().RecentROMs; !reflect.DeepEqual(got, tt.wantRecent) && (len(got) != 0 || len(tt.wantRecent) != 0) {
				t.Errorf("wrong recent\ngot : %#v\nwant: %#v", got, tt.wantRecent)
			}
			if got := storedNames(t, st); !reflect.DeepEqual(got, tt.wantStored) {
				t.Errorf("wrong stored\ngot : %#v\nwant: %#v", got, tt.wantStored)
			}
		})
	}
}

// TestBrowserLauncherRecent は、覚えておいた ROM をページを開き直したあとに最近使った ROM から開けるかを確かめる
func TestBrowserLauncherRecent(t *testing.T) {
	st := launcher.NewMemoryStorage()
	var picked []string
	first := newBrowserLauncher(t, st, &fakeFactory{}, &picked)
	first.DropFiles([]launcher.File{{Name: "a.nes", Data: []byte("rom")}})
	first.Close()

	f := &fakeFactory{}
	l := newBrowserLauncher(t, st, f, &picked)
	if got, want := l.View(20).Items, []string{"Recent ROMs", "Open ROM file..."}; !reflect.DeepEqual(got, want) {
		t.Fatalf("wrong items\ngot : %#v\nwant: %#v", got, want)
	}
	l.Press(launcher.KeyEnter)
	if got, want := l.View(20).Items, []string{"a.nes"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("wrong recent items\ngot : %#v\nwant: %#v", got, want)
	}
	l.Press(launcher.KeyEnter)
	if !l.Running() || l.ROMPath() != "roms/a.nes" {
		t.Fatalf("wrong running\ngot : %v %#v\nwant: true \"roms/a.nes\"", l.Running(), l.ROMPath())
	}

	// 覚えておいた中身が消えていても、電源の入れ直しは開いたときの中身で動かす
	if err := st.Remove("roms/a.nes"); err != nil {
		t.Fatal(err)
	}
	m := f.last()
	l.Press(launcher.KeyBack)
	l.Press(launcher.KeyDown) // Power cycle
	l.Press(launcher.KeyEnter)
	if f.last() == m || !l.Running() || l.MenuVisible() {
		t.Errorf("wrong power cycle\nnew machine: %v, running: %v, menu: %v\nwant: true, true, false", f.last() != m, l.Running(), l.MenuVisible())
	}
}

// TestBrowserLauncherStorageFull は、Storage に入りきらないとき、最近使った ROM の古いものから忘れるかを確かめる
func TestBrowserLauncherStorageFull(t *testing.T) {
	tests := []struct {
		name       string
		limit      int
		drops      []string // 順に落とす ROM の名前（中身は 100 バイト）
		wantRecent []string
		wantStored []string
	}{
		{
			name:       "when storage has room, keep all roms",
			limit:      1000,
			drops:      []string{"a.nes", "b.nes"},
			wantRecent: []string{"roms/b.nes", "roms/a.nes"},
			wantStored: []string{"config.json", "roms/a.nes", "roms/b.nes"},
		},
		{
			name:       "when storage is full, forget oldest rom",
			limit:      250,
			drops:      []string{"a.nes", "b.nes"},
			wantRecent: []string{"roms/b.nes"},
			wantStored: []string{"config.json", "roms/b.nes"},
		},
		{
			name:       "when rom does not fit at all, run it but do not add it to recent",
			limit:      50,
			drops:      []string{"a.nes"},
			wantRecent: []string{},
			wantStored: []string{"config.json"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := launcher.NewLimitedMemoryStorage(tt.limit)
			var picked []string
			l := newBrowserLauncher(t, st, &fakeFactory{}, &picked)
			for _, name := range tt.drops {
				l.DropFiles([]launcher.File{{Name: name, Data: make([]byte, 100)}})
				if !l.Running() {
					t.Fatalf("wrong running\ngot : false\nwant: true")
				}
			}
			if got := l.Config().RecentROMs; !reflect.DeepEqual(got, tt.wantRecent) {
				t.Errorf("wrong recent\ngot : %#v\nwant: %#v", got, tt.wantRecent)
			}
			if got := storedNames(t, st); !reflect.DeepEqual(got, tt.wantStored) {
				t.Errorf("wrong stored\ngot : %#v\nwant: %#v", got, tt.wantStored)
			}
		})
	}
}
