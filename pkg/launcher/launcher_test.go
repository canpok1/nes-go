package launcher_test

import (
	"errors"
	"fmt"
	"nes-go/pkg/domain"
	"nes-go/pkg/headless"
	"nes-go/pkg/launcher"
	"os"
	"path/filepath"
	"reflect"
	"strings"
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

	mu       sync.Mutex
	pressedA []bool // フレームごとに、パッドの A が押されていたか

	failAt  int64 // このフレームで Run1Cycle がエラーを返す（0 なら返さない）
	panicAt int64 // このフレームで panic する（0 ならしない）

	inRender atomic.Bool // Render の中（フレームの区切り）にいるか
	loaded   []string    // LoadState で読み込んだ中身（mu で守る）
}

// SaveState は、いまのフレーム数を中身にする。Render の中でなければ失敗する（Launcher はフレームの区切りでだけ呼ぶ）
func (m *fakeMachine) SaveState() ([]byte, error) {
	if !m.inRender.Load() {
		return nil, errors.New("not at frame end")
	}
	return []byte(fmt.Sprintf("state:%d", m.frames.Load())), nil
}

// LoadState は「state:」で始まる中身だけを受け付けて覚える
func (m *fakeMachine) LoadState(data []byte) error {
	if !m.inRender.Load() {
		return errors.New("not at frame end")
	}
	switch {
	case string(data) == "other-rom":
		return fmt.Errorf("mismatch: %w", domain.ErrStateROMMismatch)
	case string(data) == "new-version":
		return fmt.Errorf("version: %w", domain.ErrStateVersion)
	case !strings.HasPrefix(string(data), "state:"):
		return fmt.Errorf("broken: %w", domain.ErrStateFormat)
	}
	m.mu.Lock()
	m.loaded = append(m.loaded, string(data))
	m.mu.Unlock()
	return nil
}

func (m *fakeMachine) loadedStates() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.loaded...)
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

func (m *fakeMachine) SetupROM(data []byte) error {
	if string(data) == "broken" {
		return errors.New("broken rom")
	}
	m.romPath = ""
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
	m.inRender.Store(true)
	err := m.renderer.Render(&domain.Screen{})
	m.inRender.Store(false)
	if err != nil {
		return err
	}
	// NES と同じく、フレームを描いたあとでパッドを読む
	if err := m.pad.Load(); err != nil {
		return err
	}
	m.mu.Lock()
	m.pressedA = append(m.pressedA, m.pad.IsPressed(domain.ButtonTypeA))
	m.mu.Unlock()
	return nil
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
			wantItems: []string{"フォルダをたどって選ぶ...", "設定...", "終了"},
		},
		{
			name:      "when recent roms and rom folder are saved, show them",
			config:    &launcher.Config{RecentROMs: []string{"/a/b.nes"}, ROMDir: "/roms"},
			wantItems: []string{"最近使った ROM", "ROM のフォルダ: /roms", "フォルダをたどって選ぶ...", "設定...", "終了"},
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
		wantMessage  string // メッセージの先頭（空ならメッセージは出ない）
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
			wantMessage: "gone.nes を開けませんでした: ",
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
			wantMessage:  "broken.nes を開けませんでした: ",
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
			if got := l.View(20).Message; !hasMessage(got, tt.wantMessage) {
				t.Errorf("wrong message\ngot : %#v\nwant: %#v...", got, tt.wantMessage)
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
				if _, ok := m.pad.(*headless.PlaybackPad); !ok {
					t.Errorf("wrong pad\ngot : %#v\nwant: *headless.PlaybackPad", m.pad)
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
			wantItems:   []string{"ゲームに戻る", "電源を入れ直す（この ROM を最初から動かす）", "入力スクリプトを再生する...", "状態を保存する", "保存した状態を読み込む...", "最近使った ROM", "フォルダをたどって選ぶ...", "設定...", "終了"},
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
		wantMessage string // メッセージの先頭（空ならメッセージは出ない）
		also        string // 一緒に落とすもの（drop のあとに並ぶ）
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
			wantTitle:  "ROM のフォルダ: ",
		},
		{
			name:        "when script and rom are dropped together, open the rom",
			drop:        "roms/readme.txt",
			also:        "roms/a.nes",
			wantRunning: true,
		},
		{
			name:        "when unsupported file is dropped, show message",
			drop:        "roms/readme.md",
			wantMessage: "readme.md は開けません（.nes ファイル・フォルダ・.txt の入力スクリプト・.json の状態のファイルを落としてください）",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			makeTree(t, dir, "roms/a.nes", "roms/b.nes", "roms/readme.txt", "roms/readme.md")
			l := newLauncher(t, dir, &fakeFactory{}, nil)
			paths := []string{filepath.Join(dir, filepath.FromSlash(tt.drop))}
			if tt.also != "" {
				paths = append(paths, filepath.Join(dir, filepath.FromSlash(tt.also)))
			}
			l.Drop(paths)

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
				wantItems := []string{"[フォルダを変える...]", "a.nes", "b.nes"}
				if !reflect.DeepEqual(v.Items, wantItems) {
					t.Errorf("wrong items\ngot : %#v\nwant: %#v", v.Items, wantItems)
				}
			}
			if got := l.View(20).Message; !hasMessage(got, tt.wantMessage) {
				t.Errorf("wrong message\ngot : %#v\nwant: %#v...", got, tt.wantMessage)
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
			wantItems: []string{"[このフォルダを ROM のフォルダにする]", "../", "games/", "top.nes"},
		},
		{
			name:      "when folder is chosen, list it",
			keys:      []launcher.Key{launcher.KeyDown, launcher.KeyDown, launcher.KeyEnter},
			wantTitle: games,
			wantItems: []string{"[このフォルダを ROM のフォルダにする]", "../", "deep/", "x.nes"},
		},
		{
			name:      "when parent is chosen, list parent",
			keys:      []launcher.Key{launcher.KeyDown, launcher.KeyEnter},
			wantTitle: dir,
			wantItems: []string{"[このフォルダを ROM のフォルダにする]", "../", "games/", "top.nes"},
		},
		{
			name:       "when folder is used as rom folder, list roms in it",
			keys:       []launcher.Key{launcher.KeyDown, launcher.KeyDown, launcher.KeyEnter, launcher.KeyUp, launcher.KeyUp, launcher.KeyEnter},
			wantTitle:  "ROM のフォルダ: " + games,
			wantItems:  []string{"[フォルダを変える...]", "x.nes"},
			wantROMDir: games,
		},
		{
			name:       "when back is pressed, show rom folder in main menu",
			keys:       []launcher.Key{launcher.KeyBack},
			wantItems:  []string{"ROM のフォルダ: " + games, "フォルダをたどって選ぶ...", "設定...", "終了"},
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
	l.Press(launcher.KeyEnter) // ROM のフォルダ（項目はフォルダを変えると 6 つの ROM）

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
			wantItems:  []string{"[フォルダを変える...]", "1.nes", "2.nes"},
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
		{name: "when quit is chosen, request quit", keys: []launcher.Key{launcher.KeyDown, launcher.KeyDown, launcher.KeyEnter}, want: true},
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

func (m *fakeMachine) pressedAHistory() []bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]bool{}, m.pressedA...)
}

// waitScriptEnd は入力スクリプトの再生が終わるまで待つ
func waitScriptEnd(t *testing.T, l *launcher.Launcher) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if playing, _, _ := l.Playback(); !playing {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("script did not end")
		}
		time.Sleep(time.Millisecond)
	}
}

// TestLauncherScriptMenu は、ゲーム中のメニューから入力スクリプトを選んで再生するまでの画面を順に確かめる。
// ケースは前のケースの状態を引き継ぐ（画面の移り変わりを確かめるため）
func TestLauncherScriptMenu(t *testing.T) {
	dir := t.TempDir()
	makeTree(t, dir, "a.nes", "scripts/")
	writeFile(t, filepath.Join(dir, "bad.txt"), "x\n")
	writeFile(t, filepath.Join(dir, "s1.txt"), "3 A\n")
	writeFile(t, filepath.Join(dir, "scripts", "s2.txt"), "1 -\n")
	f := &fakeFactory{}
	l := newLauncher(t, dir, f, nil)
	if err := l.Open(filepath.Join(dir, "a.nes")); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name        string
		keys        []launcher.Key
		wantVisible bool
		wantTitle   string
		wantItems   []string
		wantPlaying bool
	}{
		{
			name:        "when play input script is chosen, list scripts in rom folder",
			keys:        []launcher.Key{launcher.KeyBack, launcher.KeyDown, launcher.KeyDown, launcher.KeyEnter},
			wantVisible: true,
			wantTitle:   "入力スクリプト: " + dir,
			wantItems:   []string{"[フォルダをたどって選ぶ...]", "bad.txt", "s1.txt"},
		},
		{
			name:        "when broken script is chosen, show error",
			keys:        []launcher.Key{launcher.KeyDown, launcher.KeyEnter},
			wantVisible: true,
			wantTitle:   "bad.txt を読めません",
			wantItems:   []string{"（failed to parse script; path: " + filepath.Join(dir, "bad.txt") + ": failed to parse script, frames is invalid; line: 1, value: \"x\"）", "キャンセル"},
		},
		{
			name:        "when cancel is chosen, go back to the list",
			keys:        []launcher.Key{launcher.KeyDown, launcher.KeyEnter},
			wantVisible: true,
			wantTitle:   "入力スクリプト: " + dir,
			wantItems:   []string{"[フォルダをたどって選ぶ...]", "bad.txt", "s1.txt"},
		},
		{
			name:        "when browse is chosen, list folders and scripts",
			keys:        []launcher.Key{launcher.KeyUp, launcher.KeyEnter},
			wantVisible: true,
			wantTitle:   dir,
			wantItems:   []string{"../", "scripts/", "bad.txt", "s1.txt"},
		},
		{
			name:        "when script is chosen, ask how to play it",
			keys:        []launcher.Key{launcher.KeyDown, launcher.KeyDown, launcher.KeyDown, launcher.KeyEnter},
			wantVisible: true,
			wantTitle:   "s1.txt を再生する（3 フレーム）",
			wantItems:   []string{"電源を入れたところから（ROM を最初から動かして再生）", "いまから（ゲームの続きで再生）", "キャンセル"},
		},
		{
			name:        "when from now is chosen, close menu and play",
			keys:        []launcher.Key{launcher.KeyDown, launcher.KeyEnter},
			wantVisible: false,
			wantPlaying: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, k := range tt.keys {
				l.Press(k)
			}
			if l.MenuVisible() != tt.wantVisible {
				t.Fatalf("wrong visibility\ngot : %v\nwant: %v", l.MenuVisible(), tt.wantVisible)
			}
			if !tt.wantVisible {
				if playing, _, total := l.Playback(); playing != tt.wantPlaying || total != 3 {
					t.Errorf("wrong playback\ngot : %v (total %v)\nwant: %v (total 3)", playing, total, tt.wantPlaying)
				}
				return
			}
			v := l.View(20)
			if v.Title != tt.wantTitle {
				t.Errorf("wrong title\ngot : %#v\nwant: %#v", v.Title, tt.wantTitle)
			}
			if !reflect.DeepEqual(v.Items, tt.wantItems) {
				t.Errorf("wrong items\ngot : %#v\nwant: %#v", v.Items, tt.wantItems)
			}
		})
	}
}

func TestLauncherPlayScript(t *testing.T) {
	script := &headless.Script{Steps: []headless.Step{{Frames: 3, Buttons: []domain.ButtonType{domain.ButtonTypeA}}}}
	tests := []struct {
		name           string
		fromPowerOn    bool
		wantNewMachine bool
	}{
		{name: "when played from power-on, restart rom and press buttons from its first frame", fromPowerOn: true, wantNewMachine: true},
		{name: "when played from now, keep machine and press buttons from the next frame", fromPowerOn: false, wantNewMachine: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			makeTree(t, dir, "a.nes")
			f := &fakeFactory{}
			l := newLauncher(t, dir, f, nil)
			if err := l.Open(filepath.Join(dir, "a.nes")); err != nil {
				t.Fatal(err)
			}
			first := f.last()
			waitFrames(t, first, 3)

			l.Press(launcher.KeyBack) // 一時停止してから再生する（メニューから選ぶときと同じ）
			if isStopped(first) == false {
				t.Fatalf("machine did not pause")
			}
			before := len(first.pressedAHistory())
			if err := l.PlayScript(script, tt.fromPowerOn); err != nil {
				t.Fatalf("failed to play\nerr: %v", err)
			}
			if l.MenuVisible() {
				t.Errorf("wrong visibility\ngot : true\nwant: false")
			}
			m := f.last()
			if (m != first) != tt.wantNewMachine {
				t.Fatalf("wrong machine\nnew : %v\nwant: %v", m != first, tt.wantNewMachine)
			}
			waitScriptEnd(t, l)
			waitFrames(t, m, m.frames.Load()+3)

			// 再生した 3 フレームだけ A が押され、そのあとは手の操作（何も押さない）に戻る
			history := m.pressedAHistory()
			if !tt.wantNewMachine {
				history = history[before:]
			}
			want := []bool{true, true, true, false}
			if len(history) < len(want) || !reflect.DeepEqual(history[:len(want)], want) {
				t.Errorf("wrong pressed A\ngot : %v\nwant: starts with %v", history, want)
			}
		})
	}
}

func TestLauncherPlayScriptWithoutROM(t *testing.T) {
	tests := []struct {
		name string
	}{
		{name: "when rom is not running, return error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLauncher(t, t.TempDir(), &fakeFactory{}, nil)
			if err := l.PlayScript(&headless.Script{}, false); err == nil {
				t.Errorf("wrong error\ngot : nil\nwant: error")
			}
		})
	}
}

func TestLauncherDropScript(t *testing.T) {
	tests := []struct {
		name        string
		running     bool
		wantTitle   string
		wantMessage string // メッセージの先頭（空ならメッセージは出ない）
	}{
		{name: "when script is dropped in game, ask how to play it", running: true, wantTitle: "s.txt を再生する（2 フレーム）"},
		{name: "when script is dropped without rom, show message", running: false, wantTitle: "nes-go", wantMessage: "入力スクリプト（s.txt）を再生する前に ROM を開いてください"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			makeTree(t, dir, "a.nes")
			writeFile(t, filepath.Join(dir, "s.txt"), "2 -\n")
			l := newLauncher(t, dir, &fakeFactory{}, nil)
			if tt.running {
				if err := l.Open(filepath.Join(dir, "a.nes")); err != nil {
					t.Fatal(err)
				}
			}
			l.Drop([]string{filepath.Join(dir, "s.txt")})
			if !l.MenuVisible() {
				t.Fatalf("wrong visibility\ngot : false\nwant: true")
			}
			v := l.View(20)
			if v.Title != tt.wantTitle {
				t.Errorf("wrong title\ngot : %#v\nwant: %#v", v.Title, tt.wantTitle)
			}
			if !hasMessage(v.Message, tt.wantMessage) {
				t.Errorf("wrong message\ngot : %#v\nwant: %#v...", v.Message, tt.wantMessage)
			}
		})
	}
}

// hasMessage ... メッセージが want で始まるか。want が空ならメッセージが出ていないか（エラーの文言は OS で変わるので先頭だけ比べる）
func hasMessage(got, want string) bool {
	if want == "" {
		return got == ""
	}
	return strings.HasPrefix(got, want)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLauncherStopScript(t *testing.T) {
	tests := []struct {
		name        string
		stop        func(t *testing.T, l *launcher.Launcher, dir string)
		wantVisible bool
	}{
		{
			name: "when stop input script is chosen, stop playing and close menu",
			stop: func(t *testing.T, l *launcher.Launcher, dir string) {
				l.Press(launcher.KeyBack)
				items := l.View(20).Items
				if len(items) < 3 || !strings.HasPrefix(items[2], "入力スクリプトを止める（") || !strings.HasSuffix(items[2], "/1000000）") {
					t.Fatalf("wrong items\ngot : %#v\nwant: 入力スクリプトを止める（n/1000000） at 3rd", items)
				}
				l.Press(launcher.KeyDown)
				l.Press(launcher.KeyDown)
				l.Press(launcher.KeyEnter)
			},
		},
		{
			name: "when another rom is opened, stop playing",
			stop: func(t *testing.T, l *launcher.Launcher, dir string) {
				if err := l.Open(filepath.Join(dir, "b.nes")); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "when rom cannot be opened, keep playing",
			stop: func(t *testing.T, l *launcher.Launcher, dir string) {
				_ = l.Open(filepath.Join(dir, "broken.nes"))
				if playing, _, _ := l.Playback(); !playing {
					t.Errorf("wrong playing\ngot : false\nwant: true")
				}
				l.StopScript()
				l.Press(launcher.KeyBack)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			makeTree(t, dir, "a.nes", "b.nes", "broken.nes")
			f := &fakeFactory{}
			l := newLauncher(t, dir, f, nil)
			if err := l.Open(filepath.Join(dir, "a.nes")); err != nil {
				t.Fatal(err)
			}
			if err := l.PlayScript(&headless.Script{Steps: []headless.Step{{Frames: 1000000}}}, false); err != nil {
				t.Fatal(err)
			}
			waitFrames(t, f.last(), 3)

			tt.stop(t, l, dir)
			if playing, _, _ := l.Playback(); playing || l.MenuVisible() != tt.wantVisible {
				t.Errorf("wrong state\ngot : playing %v, visible %v\nwant: not playing, visible %v", playing, l.MenuVisible(), tt.wantVisible)
			}
		})
	}
}

func TestLauncherScriptChoice(t *testing.T) {
	tests := []struct {
		name           string
		keys           []launcher.Key
		wantNewMachine bool
		wantPlaying    bool
		wantVisible    bool
	}{
		{name: "when from power-on is chosen, restart rom and play", keys: []launcher.Key{launcher.KeyEnter}, wantNewMachine: true, wantPlaying: true},
		{name: "when from now is chosen, keep machine and play", keys: []launcher.Key{launcher.KeyDown, launcher.KeyEnter}, wantPlaying: true},
		{name: "when cancel is chosen, do not play", keys: []launcher.Key{launcher.KeyDown, launcher.KeyDown, launcher.KeyEnter}, wantVisible: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			makeTree(t, dir, "a.nes")
			writeFile(t, filepath.Join(dir, "s.txt"), "100000 A\n")
			f := &fakeFactory{}
			l := newLauncher(t, dir, f, nil)
			if err := l.Open(filepath.Join(dir, "a.nes")); err != nil {
				t.Fatal(err)
			}
			first := f.last()
			l.Drop([]string{filepath.Join(dir, "s.txt")})
			for _, k := range tt.keys {
				l.Press(k)
			}
			if (f.last() != first) != tt.wantNewMachine {
				t.Errorf("wrong machine\nnew : %v\nwant: %v", f.last() != first, tt.wantNewMachine)
			}
			if playing, _, _ := l.Playback(); playing != tt.wantPlaying {
				t.Errorf("wrong playing\ngot : %v\nwant: %v", playing, tt.wantPlaying)
			}
			if l.MenuVisible() != tt.wantVisible {
				t.Errorf("wrong visibility\ngot : %v\nwant: %v", l.MenuVisible(), tt.wantVisible)
			}
		})
	}
}
