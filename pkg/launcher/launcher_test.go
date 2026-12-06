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
	dir := t.TempDir()
	makeTree(t, dir, "a.nes", "b.nes")
	f := &fakeFactory{}
	l := newLauncher(t, dir, f, &launcher.Config{RecentROMs: []string{filepath.Join(dir, "b.nes")}})

	if err := l.Open(filepath.Join(dir, "a.nes")); err != nil {
		t.Fatalf("failed to open\nerr: %v", err)
	}
	m := f.last()
	waitFrames(t, m, 3)

	if l.MenuVisible() {
		t.Errorf("wrong visibility\ngot : true\nwant: false")
	}
	if got, want := l.ROMPath(), filepath.Join(dir, "a.nes"); got != want {
		t.Errorf("wrong rom path\ngot : %#v\nwant: %#v", got, want)
	}
	if _, ok := m.pad.(nopPad); !ok {
		t.Errorf("wrong pad\ngot : %#v\nwant: the pad given to New", m.pad)
	}

	// 開いた ROM が最近使った ROM の先頭に入り、ファイルに保存される
	saved, err := launcher.LoadConfig(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	wantRecent := []string{filepath.Join(dir, "a.nes"), filepath.Join(dir, "b.nes")}
	if !reflect.DeepEqual(saved.RecentROMs, wantRecent) {
		t.Errorf("wrong saved recent\ngot : %#v\nwant: %#v", saved.RecentROMs, wantRecent)
	}

	// 別の ROM を開くと、前の Machine は止まる
	if err := l.Open(filepath.Join(dir, "b.nes")); err != nil {
		t.Fatalf("failed to open\nerr: %v", err)
	}
	if !isStopped(m) {
		t.Errorf("wrong state of previous machine\ngot : running\nwant: stopped")
	}
	waitFrames(t, f.last(), 3)
}

func TestLauncherOpenMissing(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "gone.nes")
	l := newLauncher(t, dir, &fakeFactory{}, &launcher.Config{RecentROMs: []string{missing}})

	if err := l.Open(missing); err == nil {
		t.Fatalf("wrong error\ngot : nil\nwant: error")
	}
	if l.Running() || !l.MenuVisible() {
		t.Errorf("wrong state\nrunning: %v, visible: %v\nwant   : not running, visible", l.Running(), l.MenuVisible())
	}
	if l.View(20).Message == "" {
		t.Errorf("wrong message\ngot : empty\nwant: error message")
	}
	// 無くなったファイルは最近使った ROM から外す
	if got := l.Config().RecentROMs; len(got) != 0 {
		t.Errorf("wrong recent\ngot : %#v\nwant: empty", got)
	}
}

func TestLauncherPause(t *testing.T) {
	dir := t.TempDir()
	makeTree(t, dir, "a.nes")
	f := &fakeFactory{}
	l := newLauncher(t, dir, f, nil)
	if err := l.Open(filepath.Join(dir, "a.nes")); err != nil {
		t.Fatal(err)
	}
	m := f.last()
	waitFrames(t, m, 3)

	// ゲーム中に Esc でメニューを開くと一時停止する
	l.Press(launcher.KeyBack)
	if !l.MenuVisible() {
		t.Fatalf("wrong visibility\ngot : false\nwant: true")
	}
	if !isStopped(m) {
		t.Errorf("wrong state\ngot : running\nwant: paused")
	}
	wantItems := []string{"Resume", "Reset (restart this ROM)", "Recent ROMs", "Browse files...", "Quit"}
	if got := l.View(20).Items; !reflect.DeepEqual(got, wantItems) {
		t.Errorf("wrong items\ngot : %#v\nwant: %#v", got, wantItems)
	}

	// もう一度 Esc で閉じると再開する
	l.Press(launcher.KeyBack)
	if l.MenuVisible() {
		t.Fatalf("wrong visibility\ngot : true\nwant: false")
	}
	waitFrames(t, m, m.frames.Load()+3)

	// Resume でも再開する
	l.Press(launcher.KeyBack)
	l.Press(launcher.KeyEnter) // カーソルは先頭の Resume
	if l.MenuVisible() {
		t.Fatalf("wrong visibility after resume\ngot : true\nwant: false")
	}
	waitFrames(t, m, m.frames.Load()+3)

	// Reset は同じ ROM を新しい Machine で開き直す
	l.Press(launcher.KeyBack)
	l.Press(launcher.KeyDown)
	l.Press(launcher.KeyEnter)
	if f.last() == m {
		t.Fatalf("wrong machine\ngot : same machine\nwant: new machine")
	}
	if !isStopped(m) {
		t.Errorf("wrong state of previous machine\ngot : running\nwant: stopped")
	}
	waitFrames(t, f.last(), 3)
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

func TestLauncherBrowse(t *testing.T) {
	dir := t.TempDir()
	makeTree(t, dir, "games/x.nes", "games/deep/", "other.txt", "top.nes")
	f := &fakeFactory{}
	l := newLauncher(t, dir, f, nil)

	// Browse files... は HomeDir から始まる
	l.Press(launcher.KeyEnter)
	v := l.View(20)
	if v.Title != dir {
		t.Fatalf("wrong title\ngot : %#v\nwant: %#v", v.Title, dir)
	}
	want := []string{"[Use this folder as the ROM folder]", "../", "games/", "top.nes"}
	if !reflect.DeepEqual(v.Items, want) {
		t.Fatalf("wrong items\ngot : %#v\nwant: %#v", v.Items, want)
	}

	// フォルダに入る
	l.Press(launcher.KeyDown)
	l.Press(launcher.KeyDown)
	l.Press(launcher.KeyEnter)
	v = l.View(20)
	want = []string{"[Use this folder as the ROM folder]", "../", "deep/", "x.nes"}
	if v.Title != filepath.Join(dir, "games") || !reflect.DeepEqual(v.Items, want) {
		t.Fatalf("wrong page\ngot : %#v %#v\nwant: %#v %#v", v.Title, v.Items, filepath.Join(dir, "games"), want)
	}

	// このフォルダを ROM のフォルダにすると、ROM の一覧に移る
	l.Press(launcher.KeyEnter)
	if got := l.Config().ROMDir; got != filepath.Join(dir, "games") {
		t.Errorf("wrong rom dir\ngot : %#v\nwant: %#v", got, filepath.Join(dir, "games"))
	}
	v = l.View(20)
	want = []string{"[Change folder...]", "x.nes"}
	if !reflect.DeepEqual(v.Items, want) {
		t.Fatalf("wrong items\ngot : %#v\nwant: %#v", v.Items, want)
	}

	// 戻るとメインの画面に ROM のフォルダが出ている
	l.Press(launcher.KeyBack)
	want = []string{"ROM folder: " + filepath.Join(dir, "games"), "Browse files...", "Quit"}
	if got := l.View(20).Items; !reflect.DeepEqual(got, want) {
		t.Fatalf("wrong items\ngot : %#v\nwant: %#v", got, want)
	}

	// ROM の一覧から開く
	l.Press(launcher.KeyEnter)
	l.Press(launcher.KeyDown)
	l.Press(launcher.KeyEnter)
	if got := l.ROMPath(); got != filepath.Join(dir, "games", "x.nes") {
		t.Errorf("wrong rom path\ngot : %#v\nwant: %#v", got, filepath.Join(dir, "games", "x.nes"))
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

func TestLauncherMouse(t *testing.T) {
	dir := t.TempDir()
	makeTree(t, dir, "a.nes")
	l := newLauncher(t, dir, &fakeFactory{}, &launcher.Config{ROMDir: dir})
	l.View(20)

	// 項目の無い行は無視する
	l.Point(10)
	if got := l.View(20).Cursor; got != 0 {
		t.Errorf("wrong cursor\ngot : %v\nwant: 0", got)
	}
	l.Point(1)
	if got := l.View(20).Cursor; got != 1 {
		t.Errorf("wrong cursor\ngot : %v\nwant: 1", got)
	}
	// クリックで選ぶ（ROM folder → a.nes）
	l.Click(0)
	l.View(20)
	l.Click(1)
	if got := l.ROMPath(); got != filepath.Join(dir, "a.nes") {
		t.Errorf("wrong rom path\ngot : %#v\nwant: %#v", got, filepath.Join(dir, "a.nes"))
	}
}

func TestLauncherQuit(t *testing.T) {
	l := newLauncher(t, t.TempDir(), &fakeFactory{}, nil)
	l.Press(launcher.KeyDown) // Browse files... → Quit
	l.Press(launcher.KeyEnter)
	if !l.QuitRequested() {
		t.Errorf("wrong quit\ngot : false\nwant: true")
	}
}

func keyPtr(k launcher.Key) *launcher.Key {
	return &k
}
