package launcher_test

import (
	"errors"
	"nes-go/pkg/launcher"
	"reflect"
	"slices"
	"testing"
)

// limitedStorage は中身の合計が limit バイトを超える書き込みを断る Storage（localStorage の容量切れの代わり）
type limitedStorage struct {
	*launcher.MemoryStorage
	limit int
}

func (s *limitedStorage) WriteFile(name string, data []byte) error {
	total := len(data)
	names, err := s.List("")
	if err != nil {
		return err
	}
	for _, n := range names {
		if n == name {
			continue
		}
		b, err := s.ReadFile(n)
		if err != nil {
			return err
		}
		total += len(b)
	}
	if total > s.limit {
		return errors.New("storage is full")
	}
	return s.MemoryStorage.WriteFile(name, data)
}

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
		wantPicked []string // 「ROM ファイルを選んで開く...」を選んだときに PickFile に渡る拡張子
	}{
		{
			name:       "when nothing is opened, show only open rom file",
			wantItems:  []string{"ROM ファイルを選んで開く...", "設定..."},
			wantPicked: []string{".nes"},
		},
		{
			name:      "when rom is running, show script file and recent roms instead of folders and quit",
			drop:      []launcher.File{{Name: "a.nes", Data: []byte("rom")}},
			wantItems: []string{"ゲームに戻る", "電源を入れ直す（この ROM を最初から動かす）", "入力スクリプトのファイルを選んで再生する...", "状態を保存する", "状態のファイルを選んで読み込む...", "最近使った ROM", "ROM ファイルを選んで開く...", "設定..."},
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
			l.Click(slices.Index(v.Items, "ROM ファイルを選んで開く..."))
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
			wantTitle:   "s.txt を再生する（3 フレーム）",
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
	if got, want := l.View(20).Items, []string{"最近使った ROM", "ROM ファイルを選んで開く...", "設定..."}; !reflect.DeepEqual(got, want) {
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
		drops      []string // 順に落とす ROM の名前（中身は size バイト。0 なら 100 バイト）
		size       int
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
		{
			name:       "when rom is larger than max stored size, keep other roms and do not add it to recent",
			limit:      launcher.MaxStoredROMSize * 4,
			drops:      []string{"a.nes", "big.nes"},
			size:       launcher.MaxStoredROMSize + 1,
			wantRecent: []string{"roms/a.nes"},
			wantStored: []string{"config.json", "roms/a.nes"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := &limitedStorage{MemoryStorage: launcher.NewMemoryStorage(), limit: tt.limit}
			var picked []string
			l := newBrowserLauncher(t, st, &fakeFactory{}, &picked)
			for i, name := range tt.drops {
				size := 100
				if tt.size > 0 && i == len(tt.drops)-1 {
					size = tt.size
				}
				l.DropFiles([]launcher.File{{Name: name, Data: make([]byte, size)}})
				if !l.Running() {
					t.Fatalf("wrong running\ngot : false\nwant: true")
				}
			}
			// 電源を入れ直しても、覚えられなかった ROM を最近使った ROM に戻さない
			l.Press(launcher.KeyBack)
			l.Press(launcher.KeyDown)
			l.Press(launcher.KeyEnter)
			if got := l.Config().RecentROMs; !reflect.DeepEqual(got, tt.wantRecent) {
				t.Errorf("wrong recent\ngot : %#v\nwant: %#v", got, tt.wantRecent)
			}
			if got := storedNames(t, st); !reflect.DeepEqual(got, tt.wantStored) {
				t.Errorf("wrong stored\ngot : %#v\nwant: %#v", got, tt.wantStored)
			}
		})
	}
}

func TestBrowserLauncherSavedState(t *testing.T) {
	tests := []struct {
		name        string
		files       map[string]string // 起動する前に Storage に置いておくもの
		wantItems   []string          // 起動したときのメニュー
		open        bool              // 最近使った ROM の先頭を開く。false なら ROM を落として、保存した設定を確かめる
		wantRunning bool
		wantMessage bool
		wantRecent  []string
	}{
		{
			name:      "when config is broken, start with empty config and overwrite it",
			files:     map[string]string{"config.json": "{", "roms/a.nes": "rom"},
			wantItems: []string{"ROM ファイルを選んで開く...", "設定..."},
		},
		{
			name:        "when stored rom is gone, show message and remove it from recent",
			files:       map[string]string{"config.json": `{"recent_roms":["roms/gone.nes"]}`},
			wantItems:   []string{"最近使った ROM", "ROM ファイルを選んで開く...", "設定..."},
			open:        true,
			wantMessage: true,
			wantRecent:  []string{},
		},
		{
			name:        "when stored rom exists, run it",
			files:       map[string]string{"config.json": `{"recent_roms":["roms/a.nes"]}`, "roms/a.nes": "rom"},
			wantItems:   []string{"最近使った ROM", "ROM ファイルを選んで開く...", "設定..."},
			open:        true,
			wantRunning: true,
			wantRecent:  []string{"roms/a.nes"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := launcher.NewMemoryStorage()
			for n, c := range tt.files {
				if err := st.WriteFile(n, []byte(c)); err != nil {
					t.Fatal(err)
				}
			}
			var picked []string
			l := newBrowserLauncher(t, st, &fakeFactory{}, &picked)
			if got := l.View(20).Items; !reflect.DeepEqual(got, tt.wantItems) {
				t.Fatalf("wrong items\ngot : %#v\nwant: %#v", got, tt.wantItems)
			}
			if tt.open {
				l.Press(launcher.KeyEnter) // Recent ROMs
				l.Press(launcher.KeyEnter) // 先頭の ROM
			} else {
				// 設定を書くきっかけを作る
				l.DropFiles([]launcher.File{{Name: "broken.nes", Data: []byte("broken")}})
				l.DropFiles([]launcher.File{{Name: "b.nes", Data: []byte("rom")}})
				b, err := st.ReadFile("config.json")
				if err != nil {
					t.Fatal(err)
				}
				if got, want := string(b), `{"recent_roms":["roms/b.nes"],"rom_dir":""}`; got != want {
					t.Errorf("wrong saved config\ngot : %#v\nwant: %#v", got, want)
				}
				// 壊れた設定に載っていた ROM の中身は消える
				if got, want := storedNames(t, st), []string{"config.json", "roms/b.nes"}; !reflect.DeepEqual(got, want) {
					t.Errorf("wrong stored\ngot : %#v\nwant: %#v", got, want)
				}
				return
			}
			if l.Running() != tt.wantRunning {
				t.Errorf("wrong running\ngot : %v\nwant: %v", l.Running(), tt.wantRunning)
			}
			if got := l.View(20).Message != ""; got != tt.wantMessage {
				t.Errorf("wrong message\ngot : %#v\nwant message: %v", l.View(20).Message, tt.wantMessage)
			}
			if got := l.Config().RecentROMs; !reflect.DeepEqual(got, tt.wantRecent) {
				t.Errorf("wrong recent\ngot : %#v\nwant: %#v", got, tt.wantRecent)
			}
		})
	}
}
