package launcher_test

import (
	"errors"
	"nes-go/pkg/domain"
	"nes-go/pkg/launcher"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeMachine は1回の Run1Cycle で1フレームを描く Machine
type fakeMachine struct {
	pad      domain.Pad
	renderer domain.Renderer
	romPath  string
	frames   atomic.Int64

	failAt  int64 // このフレームで Run1Cycle がエラーを返す（0 なら返さない）
	panicAt int64 // このフレームで panic する（0 ならしない）
}

func (m *fakeMachine) Setup(romPath string) error {
	if _, err := os.Stat(romPath); err != nil {
		return err
	}
	if filepath.Base(romPath) == "broken.nes" {
		return errors.New("broken rom")
	}
	m.romPath = romPath
	return nil
}

func (m *fakeMachine) Run1Cycle() error {
	f := m.frames.Add(1)
	if f == m.failAt {
		return errors.New("broken")
	}
	if f == m.panicAt {
		panic("boom")
	}
	time.Sleep(100 * time.Microsecond)
	return m.renderer.Render(&domain.Screen{})
}

// fakeFactory は作った Machine を覚えておく
type fakeFactory struct {
	mu       sync.Mutex
	machines []*fakeMachine
	failAt   int64
	panicAt  int64
}

func (f *fakeFactory) newMachine(pad domain.Pad, r domain.Renderer) launcher.Machine {
	f.mu.Lock()
	defer f.mu.Unlock()
	m := &fakeMachine{pad: pad, renderer: r, failAt: f.failAt, panicAt: f.panicAt}
	f.machines = append(f.machines, m)
	return m
}

func (f *fakeFactory) last() *fakeMachine {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.machines[len(f.machines)-1]
}

type nopRenderer struct{}

func (nopRenderer) Run() error                  { return nil }
func (nopRenderer) Render(*domain.Screen) error { return nil }

type nopPad struct{}

func (nopPad) Load() error                      { return nil }
func (nopPad) IsPressed(domain.ButtonType) bool { return false }

// newLauncher は dir/config.json に設定を保存する Launcher を作る
func newLauncher(t *testing.T, dir string, f *fakeFactory, config *launcher.Config) *launcher.Launcher {
	t.Helper()
	path := filepath.Join(dir, "config.json")
	if config != nil {
		if err := config.Save(path); err != nil {
			t.Fatal(err)
		}
	}
	l := launcher.New(launcher.Options{
		NewMachine: f.newMachine,
		Renderer:   nopRenderer{},
		Pad:        nopPad{},
		ConfigPath: path,
		HomeDir:    dir,
	})
	t.Cleanup(l.Close)
	return l
}

func waitFrames(t *testing.T, m *fakeMachine, n int64) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for m.frames.Load() < n {
		if time.Now().After(deadline) {
			t.Fatalf("machine did not run\nframes: %v\nwant  : %v", m.frames.Load(), n)
		}
		time.Sleep(time.Millisecond)
	}
}

// isStopped は、しばらく待ってもフレームが進まないか（一時停止・停止しているか）
func isStopped(m *fakeMachine) bool {
	time.Sleep(30 * time.Millisecond)
	before := m.frames.Load()
	time.Sleep(30 * time.Millisecond)
	return m.frames.Load() == before
}

func TestLauncherMainMenu(t *testing.T) {
	tests := []struct {
		name      string
		config    *launcher.Config
		wantItems []string
	}{
		{
			name:      "when nothing is saved, show browse and quit",
			config:    nil,
			wantItems: []string{"Browse files...", "Quit"},
		},
		{
			name:      "when recent roms and rom folder are saved, show them",
			config:    &launcher.Config{RecentROMs: []string{"/a/b.nes"}, ROMDir: "/roms"},
			wantItems: []string{"Recent ROMs", "ROM folder: /roms", "Browse files...", "Quit"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLauncher(t, t.TempDir(), &fakeFactory{}, tt.config)
			if !l.MenuVisible() {
				t.Fatalf("wrong visibility\ngot : false\nwant: true")
			}
			v := l.View(20)
			if !reflect.DeepEqual(v.Items, tt.wantItems) {
				t.Errorf("wrong items\ngot : %#v\nwant: %#v", v.Items, tt.wantItems)
			}
			if v.Hint == "" {
				t.Errorf("wrong hint\ngot : empty\nwant: how to open a rom")
			}
		})
	}
}

func TestLauncherOpen(t *testing.T) {
	tests := []struct {
		name         string
		recent       []string // 設定に保存しておく最近使った ROM（dir からの相対パス）
		first        string   // 先に開いておく ROM（空なら開かない）
		open         string   // 開く ROM
		wantErr      bool
		wantROM      string // 開いたあとに動いている ROM（空なら動いていない）
		wantVisible  bool
		wantMessage  bool
		wantRecent   []string
		wantFirstRun bool // 先に開いた ROM が止まらずに残っているか
	}{
		{
			name:       "when rom exists, run it, hide menu and save it as recent",
			recent:     []string{"b.nes"},
			open:       "a.nes",
			wantROM:    "a.nes",
			wantRecent: []string{"a.nes", "b.nes"},
		},
		{
			name:        "when rom does not exist, show message and remove it from recent",
			recent:      []string{"gone.nes"},
			open:        "gone.nes",
			wantErr:     true,
			wantVisible: true,
			wantMessage: true,
			wantRecent:  []string{},
		},
		{
			name:       "when another rom is opened, stop the previous one and run the new one",
			first:      "a.nes",
			open:       "b.nes",
			wantROM:    "b.nes",
			wantRecent: []string{"b.nes", "a.nes"},
		},
		{
			name:         "when rom cannot be opened while another rom is running, keep the running one",
			first:        "a.nes",
			open:         "broken.nes",
			wantErr:      true,
			wantROM:      "a.nes",
			wantVisible:  true,
			wantMessage:  true,
			wantRecent:   []string{"a.nes"},
			wantFirstRun: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			makeTree(t, dir, "a.nes", "b.nes", "broken.nes")
			abs := func(names []string) []string {
				out := []string{}
				for _, n := range names {
					out = append(out, filepath.Join(dir, n))
				}
				return out
			}
			f := &fakeFactory{}
			l := newLauncher(t, dir, f, &launcher.Config{RecentROMs: abs(tt.recent)})

			var first *fakeMachine
			if tt.first != "" {
				if err := l.Open(filepath.Join(dir, tt.first)); err != nil {
					t.Fatal(err)
				}
				first = f.last()
				waitFrames(t, first, 3)
			}

			err := l.Open(filepath.Join(dir, tt.open))
			if (err != nil) != tt.wantErr {
				t.Fatalf("wrong error\nwantErr: %v\ngot    : %v", tt.wantErr, err)
			}
			if tt.wantROM == "" {
				if l.Running() {
					t.Errorf("wrong running\ngot : true\nwant: false")
				}
			} else if got, want := l.ROMPath(), filepath.Join(dir, tt.wantROM); got != want {
				t.Errorf("wrong rom path\ngot : %#v\nwant: %#v", got, want)
			}
			if l.MenuVisible() != tt.wantVisible {
				t.Errorf("wrong visibility\ngot : %v\nwant: %v", l.MenuVisible(), tt.wantVisible)
			}
			if got := l.View(20).Message != ""; got != tt.wantMessage {
				t.Errorf("wrong message\ngot : %#v\nwant message: %v", l.View(20).Message, tt.wantMessage)
			}
			saved, err := launcher.LoadConfig(filepath.Join(dir, "config.json"))
			if err != nil {
				t.Fatal(err)
			}
			if got := append([]string{}, saved.RecentROMs...); !reflect.DeepEqual(got, abs(tt.wantRecent)) {
				t.Errorf("wrong saved recent\ngot : %#v\nwant: %#v", got, abs(tt.wantRecent))
			}
			if first != nil {
				if tt.wantFirstRun {
					// メニューを閉じると、先に開いた ROM の続きが動く
					l.Press(launcher.KeyBack)
					waitFrames(t, first, first.frames.Load()+3)
				} else if !isStopped(first) {
					t.Errorf("wrong state of first machine\ngot : running\nwant: stopped")
				}
			}
			if tt.wantROM != "" && !tt.wantVisible {
				m := f.last()
				waitFrames(t, m, 3)
				if _, ok := m.pad.(nopPad); !ok {
					t.Errorf("wrong pad\ngot : %#v\nwant: the pad given to New", m.pad)
				}
			}
		})
	}
}

func TestLauncherBrokenConfig(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string // 開いたあとのファイルの中身
	}{
		{
			name:    "when config file is broken, do not overwrite it",
			content: "{",
			want:    "{",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			makeTree(t, dir, "a.nes")
			path := filepath.Join(dir, "config.json")
			if err := os.WriteFile(path, []byte(tt.content), 0o644); err != nil {
				t.Fatal(err)
			}
			l := newLauncher(t, dir, &fakeFactory{}, nil)
			if err := l.Open(filepath.Join(dir, "a.nes")); err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(b) != tt.want {
				t.Errorf("wrong config file\ngot : %#v\nwant: %#v", string(b), tt.want)
			}
		})
	}
}

// TestLauncherPause は、ゲーム中にメニューを開いて閉じる操作を順に確かめる。
// ケースは前のケースの状態を引き継ぐ（メニューの開け閉めの続きを確かめるため）
func TestLauncherPause(t *testing.T) {
	dir := t.TempDir()
	makeTree(t, dir, "a.nes")
	f := &fakeFactory{}
	l := newLauncher(t, dir, f, nil)
	if err := l.Open(filepath.Join(dir, "a.nes")); err != nil {
		t.Fatal(err)
	}
	first := f.last()
	waitFrames(t, first, 3)

	tests := []struct {
		name           string
		keys           []launcher.Key
		wantVisible    bool
		wantItems      []string // メニューを開いているときの項目
		wantNewMachine bool     // 新しい Machine で開き直したか
	}{
		{
			name:        "when esc is pressed in game, open menu and pause",
			keys:        []launcher.Key{launcher.KeyBack},
			wantVisible: true,
			wantItems:   []string{"Resume", "Power cycle (restart this ROM)", "Recent ROMs", "Browse files...", "Quit"},
		},
		{
			name:        "when esc is pressed in menu, close it and resume",
			keys:        []launcher.Key{launcher.KeyBack},
			wantVisible: false,
		},
		{
			name:        "when resume is chosen, close menu and resume",
			keys:        []launcher.Key{launcher.KeyBack, launcher.KeyEnter},
			wantVisible: false,
		},
		{
			name:           "when power cycle is chosen, open the rom again with a new machine",
			keys:           []launcher.Key{launcher.KeyBack, launcher.KeyDown, launcher.KeyEnter},
			wantVisible:    false,
			wantNewMachine: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := f.last()
			for _, k := range tt.keys {
				l.Press(k)
			}
			if l.MenuVisible() != tt.wantVisible {
				t.Fatalf("wrong visibility\ngot : %v\nwant: %v", l.MenuVisible(), tt.wantVisible)
			}
			m := f.last()
			if (m != before) != tt.wantNewMachine {
				t.Fatalf("wrong machine\nnew : %v\nwant: %v", m != before, tt.wantNewMachine)
			}
			if tt.wantNewMachine && !isStopped(before) {
				t.Errorf("wrong state of previous machine\ngot : running\nwant: stopped")
			}
			if tt.wantVisible {
				if !isStopped(m) {
					t.Errorf("wrong state\ngot : running\nwant: paused")
				}
				if got := l.View(20).Items; !reflect.DeepEqual(got, tt.wantItems) {
					t.Errorf("wrong items\ngot : %#v\nwant: %#v", got, tt.wantItems)
				}
				return
			}
			waitFrames(t, m, m.frames.Load()+3)
		})
	}
}

func TestLauncherMachineStops(t *testing.T) {
	tests := []struct {
		name    string
		factory *fakeFactory
	}{
		{
			name:    "when machine returns error, show menu with message",
			factory: &fakeFactory{failAt: 5},
		},
		{
			name:    "when machine panics, show menu with message",
			factory: &fakeFactory{panicAt: 5},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			makeTree(t, dir, "a.nes")
			l := newLauncher(t, dir, tt.factory, nil)
			if err := l.Open(filepath.Join(dir, "a.nes")); err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(5 * time.Second)
			for l.Running() {
				if time.Now().After(deadline) {
					t.Fatalf("machine did not stop")
				}
				time.Sleep(time.Millisecond)
				l.Update()
			}
			if !l.MenuVisible() {
				t.Errorf("wrong visibility\ngot : false\nwant: true")
			}
			if l.View(20).Message == "" {
				t.Errorf("wrong message\ngot : empty\nwant: error message")
			}
		})
	}
}

func TestLauncherDrop(t *testing.T) {
	tests := []struct {
		name        string
		drop        string
		wantRunning bool
		wantROMDir  string
		wantTitle   string
		wantMessage bool
	}{
		{
			name:        "when rom is dropped, open it",
			drop:        "roms/a.nes",
			wantRunning: true,
		},
		{
			name:       "when folder is dropped, use it as rom folder and list roms",
			drop:       "roms",
			wantROMDir: "roms",
			wantTitle:  "ROM folder: ",
		},
		{
			name:        "when unsupported file is dropped, show message",
			drop:        "roms/readme.txt",
			wantMessage: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			makeTree(t, dir, "roms/a.nes", "roms/b.nes", "roms/readme.txt")
			l := newLauncher(t, dir, &fakeFactory{}, nil)
			l.Drop([]string{filepath.Join(dir, filepath.FromSlash(tt.drop))})

			if l.Running() != tt.wantRunning {
				t.Errorf("wrong running\ngot : %v\nwant: %v", l.Running(), tt.wantRunning)
			}
			if tt.wantROMDir != "" {
				want := filepath.Join(dir, tt.wantROMDir)
				if got := l.Config().ROMDir; got != want {
					t.Errorf("wrong rom dir\ngot : %#v\nwant: %#v", got, want)
				}
				v := l.View(20)
				if v.Title != tt.wantTitle+want {
					t.Errorf("wrong title\ngot : %#v\nwant: %#v", v.Title, tt.wantTitle+want)
				}
				wantItems := []string{"[Change folder...]", "a.nes", "b.nes"}
				if !reflect.DeepEqual(v.Items, wantItems) {
					t.Errorf("wrong items\ngot : %#v\nwant: %#v", v.Items, wantItems)
				}
			}
			if got := l.View(20).Message != ""; got != tt.wantMessage {
				t.Errorf("wrong message\ngot : %#v\nwant message: %v", l.View(20).Message, tt.wantMessage)
			}
		})
	}
}

// TestLauncherBrowse は、フォルダをたどって ROM のフォルダを決め、ROM を開くまでの操作を順に確かめる。
// ケースは前のケースの状態を引き継ぐ（画面の移り変わりを確かめるため）
func TestLauncherBrowse(t *testing.T) {
	dir := t.TempDir()
	makeTree(t, dir, "games/x.nes", "games/deep/", "other.txt", "top.nes")
	l := newLauncher(t, dir, &fakeFactory{}, nil)
	games := filepath.Join(dir, "games")

	tests := []struct {
		name       string
		keys       []launcher.Key
		wantTitle  string // 空なら確かめない
		wantItems  []string
		wantROMDir string
		wantROM    string // 空なら ROM は動いていない
	}{
		{
			name:      "when browse is chosen, list home dir",
			keys:      []launcher.Key{launcher.KeyEnter},
			wantTitle: dir,
			wantItems: []string{"[Use this folder as the ROM folder]", "../", "games/", "top.nes"},
		},
		{
			name:      "when folder is chosen, list it",
			keys:      []launcher.Key{launcher.KeyDown, launcher.KeyDown, launcher.KeyEnter},
			wantTitle: games,
			wantItems: []string{"[Use this folder as the ROM folder]", "../", "deep/", "x.nes"},
		},
		{
			name:      "when parent is chosen, list parent",
			keys:      []launcher.Key{launcher.KeyDown, launcher.KeyEnter},
			wantTitle: dir,
			wantItems: []string{"[Use this folder as the ROM folder]", "../", "games/", "top.nes"},
		},
		{
			name:       "when folder is used as rom folder, list roms in it",
			keys:       []launcher.Key{launcher.KeyDown, launcher.KeyDown, launcher.KeyEnter, launcher.KeyUp, launcher.KeyUp, launcher.KeyEnter},
			wantTitle:  "ROM folder: " + games,
			wantItems:  []string{"[Change folder...]", "x.nes"},
			wantROMDir: games,
		},
		{
			name:       "when back is pressed, show rom folder in main menu",
			keys:       []launcher.Key{launcher.KeyBack},
			wantItems:  []string{"ROM folder: " + games, "Browse files...", "Quit"},
			wantROMDir: games,
		},
		{
			name:       "when rom in rom folder is chosen, open it",
			keys:       []launcher.Key{launcher.KeyEnter, launcher.KeyDown, launcher.KeyEnter},
			wantROMDir: games,
			wantROM:    filepath.Join(games, "x.nes"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, k := range tt.keys {
				l.Press(k)
			}
			if got := l.Config().ROMDir; got != tt.wantROMDir {
				t.Errorf("wrong rom dir\ngot : %#v\nwant: %#v", got, tt.wantROMDir)
			}
			if got := l.ROMPath(); got != tt.wantROM {
				t.Errorf("wrong rom path\ngot : %#v\nwant: %#v", got, tt.wantROM)
			}
			if tt.wantROM != "" {
				return
			}
			v := l.View(20)
			if tt.wantTitle != "" && v.Title != tt.wantTitle {
				t.Errorf("wrong title\ngot : %#v\nwant: %#v", v.Title, tt.wantTitle)
			}
			if !reflect.DeepEqual(v.Items, tt.wantItems) {
				t.Errorf("wrong items\ngot : %#v\nwant: %#v", v.Items, tt.wantItems)
			}
		})
	}
}

func TestLauncherView(t *testing.T) {
	dir := t.TempDir()
	makeTree(t, dir, "1.nes", "2.nes", "3.nes", "4.nes", "5.nes", "6.nes")
	l := newLauncher(t, dir, &fakeFactory{}, &launcher.Config{ROMDir: dir})
	l.Press(launcher.KeyEnter) // ROM folder（項目は Change folder と 6 つの ROM）

	tests := []struct {
		name       string
		key        *launcher.Key
		wantItems  []string
		wantCursor int
		wantAbove  bool
		wantBelow  bool
	}{
		{
			name:       "when page is opened, show from the top",
			wantItems:  []string{"[Change folder...]", "1.nes", "2.nes"},
			wantCursor: 0,
			wantBelow:  true,
		},
		{
			name:       "when cursor goes below the view, scroll down",
			key:        keyPtr(launcher.KeyPageDown),
			wantItems:  []string{"1.nes", "2.nes", "3.nes"},
			wantCursor: 2,
			wantAbove:  true,
			wantBelow:  true,
		},
		{
			name:       "when cursor goes past the end, stop at the last item",
			key:        keyPtr(launcher.KeyPageDown),
			wantItems:  []string{"4.nes", "5.nes", "6.nes"},
			wantCursor: 2,
			wantAbove:  true,
		},
		{
			name:       "when cursor is at the last item, stay there",
			key:        keyPtr(launcher.KeyPageDown),
			wantItems:  []string{"4.nes", "5.nes", "6.nes"},
			wantCursor: 2,
			wantAbove:  true,
		},
		{
			name:       "when cursor goes above the view, scroll up",
			key:        keyPtr(launcher.KeyPageUp),
			wantItems:  []string{"3.nes", "4.nes", "5.nes"},
			wantCursor: 0,
			wantAbove:  true,
			wantBelow:  true,
		},
	}

	// テーブルのケースは順に続けて操作する
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.key != nil {
				l.Press(*tt.key)
			}
			v := l.View(3)
			if !reflect.DeepEqual(v.Items, tt.wantItems) || v.Cursor != tt.wantCursor || v.HasAbove != tt.wantAbove || v.HasBelow != tt.wantBelow {
				t.Errorf("wrong view\ngot : %#v cursor:%v above:%v below:%v\nwant: %#v cursor:%v above:%v below:%v",
					v.Items, v.Cursor, v.HasAbove, v.HasBelow, tt.wantItems, tt.wantCursor, tt.wantAbove, tt.wantBelow)
			}
		})
	}
}

// TestLauncherMouse は、マウスでカーソルを合わせて選ぶ操作を順に確かめる。ケースは前のケースの状態を引き継ぐ
func TestLauncherMouse(t *testing.T) {
	dir := t.TempDir()
	makeTree(t, dir, "a.nes")
	l := newLauncher(t, dir, &fakeFactory{}, &launcher.Config{ROMDir: dir})
	l.View(20) // 見えている行数を決める

	tests := []struct {
		name       string
		point      int // Point に渡す行（-1 なら呼ばない）
		click      int // Click に渡す行（-1 なら呼ばない）
		wantCursor int
		wantROM    string
	}{
		{name: "when pointed row has no item, keep cursor", point: 10, click: -1, wantCursor: 0},
		{name: "when pointed row is above items, keep cursor", point: -1, click: -1, wantCursor: 0},
		{name: "when row with item is pointed, move cursor there", point: 1, click: -1, wantCursor: 1},
		{name: "when row is clicked, choose it", point: -1, click: 0, wantCursor: 0},
		{name: "when rom is clicked, open it", point: -1, click: 1, wantROM: filepath.Join(dir, "a.nes")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.point != -1 {
				l.Point(tt.point)
			}
			if tt.click != -1 {
				l.Click(tt.click)
			}
			if got := l.ROMPath(); got != tt.wantROM {
				t.Errorf("wrong rom path\ngot : %#v\nwant: %#v", got, tt.wantROM)
			}
			if tt.wantROM != "" {
				return
			}
			if got := l.View(20).Cursor; got != tt.wantCursor {
				t.Errorf("wrong cursor\ngot : %v\nwant: %v", got, tt.wantCursor)
			}
		})
	}
}

func TestLauncherQuit(t *testing.T) {
	tests := []struct {
		name string
		keys []launcher.Key
		want bool
	}{
		{name: "when quit is chosen, request quit", keys: []launcher.Key{launcher.KeyDown, launcher.KeyEnter}, want: true},
		{name: "when only cursor is moved, do not request quit", keys: []launcher.Key{launcher.KeyDown}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLauncher(t, t.TempDir(), &fakeFactory{}, nil)
			for _, k := range tt.keys {
				l.Press(k)
			}
			if got := l.QuitRequested(); got != tt.want {
				t.Errorf("wrong quit\ngot : %v\nwant: %v", got, tt.want)
			}
		})
	}
}

func keyPtr(k launcher.Key) *launcher.Key {
	return &k
}
