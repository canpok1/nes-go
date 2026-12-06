package launcher_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"nes-go/pkg/launcher"
)

// fixedNow は状態のファイルの名前に使う時刻
func fixedNow() time.Time {
	return time.Date(2026, 12, 6, 15, 4, 5, 0, time.Local)
}

// selectItem はメニューの label の項目を選ぶ
func selectItem(t *testing.T, l *launcher.Launcher, label string) {
	t.Helper()
	v := l.View(100)
	for i, it := range v.Items {
		if it == label {
			l.Click(i)
			return
		}
	}
	t.Fatalf("item is not found\nwant: %#v\ngot : %#v", label, v.Items)
}

// openPaused は dir の a.nes を開いて数フレーム動かし、メニューを開いて一時停止する
func openPaused(t *testing.T, l *launcher.Launcher, f *fakeFactory, dir string) *fakeMachine {
	t.Helper()
	if err := l.Open(filepath.Join(dir, "a.nes")); err != nil {
		t.Fatal(err)
	}
	m := f.last()
	waitFrames(t, m, 3)
	l.Press(launcher.KeyBack)
	if !isStopped(m) {
		t.Fatalf("machine did not pause")
	}
	return m
}

func newStateLauncher(t *testing.T, dir string, f *fakeFactory) *launcher.Launcher {
	t.Helper()
	l := launcher.New(launcher.Options{
		NewMachine: f.newMachine,
		Renderer:   nopRenderer{},
		Pad:        nopPad{},
		HomeDir:    dir,
		Now:        fixedNow,
	})
	t.Cleanup(l.Close)
	return l
}

func TestLauncherSaveState(t *testing.T) {
	dir := t.TempDir()
	makeTree(t, dir, "a.nes")
	f := &fakeFactory{}
	l := newStateLauncher(t, dir, f)
	m := openPaused(t, l, f, dir)

	selectItem(t, l, "状態を保存する")

	// ROM と同じフォルダに「ROM の名前-日時.json」で、一時停止しているフレームの状態を書き、メニューは開いたまま
	path := filepath.Join(dir, "a-20261206-150405.json")
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read saved state\nerr: %v", err)
	}
	if want := fmt.Sprintf("state:%d", m.frames.Load()); string(got) != want {
		t.Errorf("wrong state\ngot : %v\nwant: %v", string(got), want)
	}
	if v := l.View(20); v.Message != "状態を保存しました: a-20261206-150405.json" {
		t.Errorf("wrong message\ngot : %#v", v.Message)
	}
	if !l.MenuVisible() || !isStopped(m) {
		t.Errorf("wrong visibility\ngot : visible %v\nwant: visible and paused", l.MenuVisible())
	}
}

// TestLauncherSaveStateTwice は、同じ秒に2回保存しても前のファイルを上書きしないことを確かめる
func TestLauncherSaveStateTwice(t *testing.T) {
	dir := t.TempDir()
	makeTree(t, dir, "a.nes")
	f := &fakeFactory{}
	l := newStateLauncher(t, dir, f)
	openPaused(t, l, f, dir)

	for range 2 {
		if err := l.SaveState(); err != nil {
			t.Fatalf("failed to save state\nerr: %v", err)
		}
	}
	files, err := launcher.ListFiles(dir, launcher.StateExt)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, f.Name)
	}
	if want := []string{"a-20261206-150405-2.json", "a-20261206-150405.json"}; !reflect.DeepEqual(names, want) {
		t.Errorf("wrong files\ngot : %#v\nwant: %#v", names, want)
	}
	if v := l.View(20); v.Message != "状態を保存しました: a-20261206-150405-2.json" {
		t.Errorf("wrong message\ngot : %#v", v.Message)
	}
}

// TestLauncherSaveStateNotPaused は、メニューを開いていない（一時停止していない）ときは保存しないことを確かめる
func TestLauncherSaveStateNotPaused(t *testing.T) {
	dir := t.TempDir()
	makeTree(t, dir, "a.nes")
	f := &fakeFactory{}
	l := newStateLauncher(t, dir, f)
	if err := l.Open(filepath.Join(dir, "a.nes")); err != nil {
		t.Fatal(err)
	}
	if err := l.SaveState(); err == nil {
		t.Errorf("wrong error\ngot : nil\nwant: error")
	}
}

func TestLauncherLoadState(t *testing.T) {
	tests := []struct {
		name        string
		content     string
		withScript  bool
		wantLoaded  []string
		wantVisible bool
		wantMessage string
		wantPressed []bool // 読み込んだあとのフレームで A が押されていたか（先頭から）
	}{
		{
			name:        "when state is loaded, close menu and continue with manual pad",
			content:     "state:42",
			wantLoaded:  []string{"state:42"},
			wantPressed: []bool{false, false},
		},
		{
			name:        "when state is loaded with script, play script from the next frame",
			content:     "state:42",
			withScript:  true,
			wantLoaded:  []string{"state:42"},
			wantPressed: []bool{true, true, false},
		},
		{
			name:        "when state is for another rom, show message and keep menu",
			content:     "other-rom",
			wantVisible: true,
			wantMessage: "s.json を読み込めませんでした: 別の ROM の状態です",
		},
		{
			name:        "when state is from newer version, show message and keep menu",
			content:     "new-version",
			wantVisible: true,
			wantMessage: "s.json を読み込めませんでした: 新しい版の nes-go で保存した状態です",
		},
		{
			name:        "when state is broken, show message and keep menu",
			content:     "broken",
			wantVisible: true,
			wantMessage: "s.json を読み込めませんでした: 状態のファイルではないか、壊れています",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			makeTree(t, dir, "a.nes")
			writeFile(t, filepath.Join(dir, "s.json"), tt.content)
			writeFile(t, filepath.Join(dir, "two-a.txt"), "2 A\n")
			f := &fakeFactory{}
			l := newStateLauncher(t, dir, f)
			m := openPaused(t, l, f, dir)
			before := len(m.pressedAHistory())

			selectItem(t, l, "保存した状態を読み込む...")
			selectItem(t, l, "s.json")
			if v := l.View(20); v.Title != "s.json を読み込む" {
				t.Fatalf("wrong title\ngot : %#v", v.Title)
			}
			if tt.withScript {
				selectItem(t, l, "読み込んで入力スクリプトを再生する...")
				selectItem(t, l, "two-a.txt")
			} else {
				selectItem(t, l, "読み込んでゲームを続ける")
			}

			if l.MenuVisible() != tt.wantVisible {
				t.Fatalf("wrong visibility\ngot : %v\nwant: %v", l.MenuVisible(), tt.wantVisible)
			}
			if got := m.loadedStates(); !reflect.DeepEqual(got, tt.wantLoaded) {
				t.Errorf("wrong loaded states\ngot : %#v\nwant: %#v", got, tt.wantLoaded)
			}
			if tt.wantVisible {
				if v := l.View(20); v.Message != tt.wantMessage {
					t.Errorf("wrong message\ngot : %#v\nwant: %#v", v.Message, tt.wantMessage)
				}
				return
			}
			waitFrames(t, m, m.frames.Load()+int64(len(tt.wantPressed))+1)
			history := m.pressedAHistory()[before:]
			if len(history) < len(tt.wantPressed) || !reflect.DeepEqual(history[:len(tt.wantPressed)], tt.wantPressed) {
				t.Errorf("wrong pressed A\ngot : %v\nwant: starts with %v", history, tt.wantPressed)
			}
		})
	}
}

func TestLauncherDropState(t *testing.T) {
	tests := []struct {
		name        string
		open        bool
		wantTitle   string
		wantMessage string
	}{
		{name: "when state is dropped in game, show how to load it", open: true, wantTitle: "s.json を読み込む"},
		{name: "when state is dropped without rom, show message", wantTitle: "nes-go", wantMessage: "状態のファイル（s.json）を読み込む前に ROM を開いてください"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			makeTree(t, dir, "a.nes")
			writeFile(t, filepath.Join(dir, "s.json"), "state:1")
			f := &fakeFactory{}
			l := newStateLauncher(t, dir, f)
			if tt.open {
				if err := l.Open(filepath.Join(dir, "a.nes")); err != nil {
					t.Fatal(err)
				}
			}
			l.Drop([]string{filepath.Join(dir, "s.json")})
			v := l.View(20)
			if v.Title != tt.wantTitle || v.Message != tt.wantMessage {
				t.Errorf("wrong view\ngot : %#v / %#v\nwant: %#v / %#v", v.Title, v.Message, tt.wantTitle, tt.wantMessage)
			}
		})
	}
}

func TestBrowserLauncherState(t *testing.T) {
	f := &fakeFactory{}
	var picked []string
	var savedName, savedData string
	l := launcher.New(launcher.Options{
		NewMachine: f.newMachine,
		Renderer:   nopRenderer{},
		Pad:        nopPad{},
		Now:        fixedNow,
		Browser: &launcher.BrowserOptions{
			Storage:  launcher.NewMemoryStorage(),
			PickFile: func(ext string) { picked = append(picked, ext) },
			SaveFile: func(name string, data []byte) error { savedName, savedData = name, string(data); return nil },
		},
	})
	t.Cleanup(l.Close)
	l.DropFiles([]launcher.File{{Name: "a.nes", Data: []byte("rom")}})
	m := f.last()
	waitFrames(t, m, 3)
	l.Press(launcher.KeyBack)
	if !isStopped(m) {
		t.Fatalf("machine did not pause")
	}

	// 保存すると、状態をダウンロードさせる
	selectItem(t, l, "状態を保存する")
	if savedName != "a-20261206-150405.json" || !strings.HasPrefix(savedData, "state:") {
		t.Errorf("wrong saved file\ngot : %#v %#v", savedName, savedData)
	}

	// 状態のファイルを選ぶと読み込み方を選ぶ画面になり、スクリプトを選ぶと、状態を読み込んでから再生する
	selectItem(t, l, "状態のファイルを選んで読み込む...")
	if !reflect.DeepEqual(picked, []string{".json"}) {
		t.Fatalf("wrong picked\ngot : %#v", picked)
	}
	l.DropFiles([]launcher.File{{Name: "s.json", Data: []byte("state:7")}})
	selectItem(t, l, "読み込んで入力スクリプトを再生する（ファイルを選ぶ）...")
	if !reflect.DeepEqual(picked, []string{".json", ".txt"}) {
		t.Fatalf("wrong picked\ngot : %#v", picked)
	}
	before := len(m.pressedAHistory())
	l.DropFiles([]launcher.File{{Name: "two-a.txt", Data: []byte("2 A\n")}})
	if l.MenuVisible() {
		t.Fatalf("wrong visibility\ngot : true\nwant: false")
	}
	if got := m.loadedStates(); !reflect.DeepEqual(got, []string{"state:7"}) {
		t.Errorf("wrong loaded states\ngot : %#v", got)
	}
	waitFrames(t, m, m.frames.Load()+4)
	want := []bool{true, true, false}
	if history := m.pressedAHistory()[before:]; len(history) < len(want) || !reflect.DeepEqual(history[:len(want)], want) {
		t.Errorf("wrong pressed A\ngot : %v\nwant: starts with %v", history, want)
	}
}

// TestLauncherDropStateAndScript は、状態のファイルと入力スクリプトを一緒に落とすと、状態を読み込んでから再生することを確かめる
func TestLauncherDropStateAndScript(t *testing.T) {
	dir := t.TempDir()
	makeTree(t, dir, "a.nes")
	writeFile(t, filepath.Join(dir, "s.json"), "state:9")
	writeFile(t, filepath.Join(dir, "two-a.txt"), "2 A\n")
	f := &fakeFactory{}
	l := newStateLauncher(t, dir, f)
	m := openPaused(t, l, f, dir)
	before := len(m.pressedAHistory())

	l.Drop([]string{filepath.Join(dir, "two-a.txt"), filepath.Join(dir, "s.json")})
	if l.MenuVisible() {
		t.Fatalf("wrong visibility\ngot : true\nwant: false")
	}
	if got := m.loadedStates(); !reflect.DeepEqual(got, []string{"state:9"}) {
		t.Errorf("wrong loaded states\ngot : %#v", got)
	}
	waitFrames(t, m, m.frames.Load()+4)
	want := []bool{true, true, false}
	if history := m.pressedAHistory()[before:]; len(history) < len(want) || !reflect.DeepEqual(history[:len(want)], want) {
		t.Errorf("wrong pressed A\ngot : %v\nwant: starts with %v", history, want)
	}
}

// TestBrowserLauncherPendingState は、ブラウザで「読み込んで入力スクリプトを再生する」を選んだあと、スクリプトを選ばずに戻ると、
// あとで選んだスクリプトに状態を付けない（再生のしかたを聞く）ことを確かめる
func TestBrowserLauncherPendingState(t *testing.T) {
	tests := []struct {
		name     string
		leave    func(l *launcher.Launcher)
		wantLoad bool
	}{
		{name: "when back is pressed before picking script, forget state", leave: func(l *launcher.Launcher) { l.Press(launcher.KeyBack) }},
		{name: "when script is picked right away, load state and play", leave: func(*launcher.Launcher) {}, wantLoad: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeFactory{}
			var picked []string
			l := newBrowserLauncher(t, launcher.NewMemoryStorage(), f, &picked)
			l.DropFiles([]launcher.File{{Name: "a.nes", Data: []byte("rom")}})
			m := f.last()
			waitFrames(t, m, 3)
			l.Press(launcher.KeyBack)
			if !isStopped(m) {
				t.Fatalf("machine did not pause")
			}
			l.DropFiles([]launcher.File{{Name: "s.json", Data: []byte("state:7")}})
			selectItem(t, l, "読み込んで入力スクリプトを再生する（ファイルを選ぶ）...")
			tt.leave(l)
			l.DropFiles([]launcher.File{{Name: "two-a.txt", Data: []byte("2 A\n")}})

			gotLoad := len(m.loadedStates()) > 0
			if gotLoad != tt.wantLoad {
				t.Fatalf("wrong load\ngot : %v\nwant: %v", gotLoad, tt.wantLoad)
			}
			if !tt.wantLoad {
				if v := l.View(20); v.Title != "two-a.txt を再生する（2 フレーム）" {
					t.Errorf("wrong title\ngot : %#v", v.Title)
				}
			}
		})
	}
}

// TestBrowserLauncherSaveStateError は、ブラウザでダウンロードできないとき、保存できなかったとメッセージを出すことを確かめる
func TestBrowserLauncherSaveStateError(t *testing.T) {
	tests := []struct {
		name        string
		saveFile    func(string, []byte) error
		wantMessage string
	}{
		{name: "when save file is not available, show message", wantMessage: "このブラウザでは状態を保存できません"},
		{
			name:        "when download fails, show message",
			saveFile:    func(string, []byte) error { return errors.New("no download") },
			wantMessage: "状態を保存できませんでした: no download",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeFactory{}
			l := launcher.New(launcher.Options{
				NewMachine: f.newMachine,
				Renderer:   nopRenderer{},
				Pad:        nopPad{},
				Browser:    &launcher.BrowserOptions{Storage: launcher.NewMemoryStorage(), PickFile: func(string) {}, SaveFile: tt.saveFile},
			})
			t.Cleanup(l.Close)
			l.DropFiles([]launcher.File{{Name: "a.nes", Data: []byte("rom")}})
			m := f.last()
			waitFrames(t, m, 3)
			l.Press(launcher.KeyBack)
			if err := l.SaveState(); err == nil {
				t.Fatalf("wrong error\ngot : nil\nwant: error")
			}
			if v := l.View(20); v.Message != tt.wantMessage {
				t.Errorf("wrong message\ngot : %#v\nwant: %#v", v.Message, tt.wantMessage)
			}
		})
	}
}
