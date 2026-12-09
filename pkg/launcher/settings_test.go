package launcher_test

import (
	"nes-go/pkg/launcher"
	"path/filepath"
	"reflect"
	"testing"
)

// openSettings は、メインメニューの「設定...」を選ぶ
func openSettings(t *testing.T, l *launcher.Launcher) {
	t.Helper()
	v := l.View(20)
	for i, item := range v.Items {
		if item == "設定..." {
			l.Click(i)
			return
		}
	}
	t.Fatalf("settings is not in main menu\nitems: %#v", v.Items)
}

// TestLauncherSettings は、設定の画面で値を変え、保存されて Display に出るまでを順に確かめる。
// ケースは前のケースの状態を引き継ぐ（画面の移り変わりを確かめるため）
func TestLauncherSettings(t *testing.T) {
	dir := t.TempDir()
	l := newLauncher(t, dir, &fakeFactory{}, nil)
	openSettings(t, l)

	tests := []struct {
		name        string
		keys        []launcher.Key
		toggle      bool // keys のあとに F11（ToggleFullscreen）を押す
		wantTitle   string
		wantItems   []string
		wantCursor  int
		wantDisplay launcher.Display
	}{
		{
			name:      "when settings is opened, show current values",
			wantTitle: "設定",
			wantItems: []string{
				"ウィンドウの大きさ: 2.5 倍（640x600）",
				"フルスクリーン: オフ（F11 でも切り替えられます）",
				"FPS の表示: オン",
				"戻る",
			},
			wantDisplay: launcher.Display{WindowScale: 2.5, ShowFPS: true},
		},
		{
			name:       "when window size is chosen, show sizes with cursor on current one",
			keys:       []launcher.Key{launcher.KeyEnter},
			wantTitle:  "ウィンドウの大きさ",
			wantCursor: 3,
			wantItems: []string{
				"1 倍（256x240）",
				"1.5 倍（384x360）",
				"2 倍（512x480）",
				"2.5 倍（640x600）  ← いまの大きさ",
				"3 倍（768x720）",
				"3.5 倍（896x840）",
				"4 倍（1024x960）",
			},
			wantDisplay: launcher.Display{WindowScale: 2.5, ShowFPS: true},
		},
		{
			name:      "when size is chosen, change it and go back to settings",
			keys:      []launcher.Key{launcher.KeyDown, launcher.KeyDown, launcher.KeyDown, launcher.KeyEnter},
			wantTitle: "設定",
			wantItems: []string{
				"ウィンドウの大きさ: 4 倍（1024x960）",
				"フルスクリーン: オフ（F11 でも切り替えられます）",
				"FPS の表示: オン",
				"戻る",
			},
			wantDisplay: launcher.Display{WindowScale: 4, ShowFPS: true},
		},
		{
			name:      "when fullscreen is chosen, turn it on",
			keys:      []launcher.Key{launcher.KeyDown, launcher.KeyEnter},
			wantTitle: "設定",
			wantItems: []string{
				"ウィンドウの大きさ: 4 倍（1024x960）",
				"フルスクリーン: オン（F11 でも切り替えられます）",
				"FPS の表示: オン",
				"戻る",
			},
			wantCursor:  1,
			wantDisplay: launcher.Display{WindowScale: 4, ShowFPS: true, Fullscreen: true},
		},
		{
			name:      "when fps is chosen, hide it",
			keys:      []launcher.Key{launcher.KeyDown, launcher.KeyEnter},
			wantTitle: "設定",
			wantItems: []string{
				"ウィンドウの大きさ: 4 倍（1024x960）",
				"フルスクリーン: オン（F11 でも切り替えられます）",
				"FPS の表示: オフ",
				"戻る",
			},
			wantCursor:  2,
			wantDisplay: launcher.Display{WindowScale: 4, ShowFPS: false, Fullscreen: true},
		},
		{
			name:      "when F11 is pressed, turn fullscreen off and update the item",
			toggle:    true,
			wantTitle: "設定",
			wantItems: []string{
				"ウィンドウの大きさ: 4 倍（1024x960）",
				"フルスクリーン: オフ（F11 でも切り替えられます）",
				"FPS の表示: オフ",
				"戻る",
			},
			wantCursor:  2,
			wantDisplay: launcher.Display{WindowScale: 4, ShowFPS: false},
		},
		{
			name:        "when back is chosen, go back to main menu",
			keys:        []launcher.Key{launcher.KeyDown, launcher.KeyEnter},
			wantTitle:   "nes-go",
			wantItems:   []string{"フォルダをたどって選ぶ...", "設定...", "終了"},
			wantCursor:  1,
			wantDisplay: launcher.Display{WindowScale: 4, ShowFPS: false},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, k := range tt.keys {
				l.Press(k)
			}
			if tt.toggle {
				l.ToggleFullscreen()
			}
			v := l.View(20)
			if v.Title != tt.wantTitle {
				t.Errorf("wrong title\ngot : %v\nwant: %v", v.Title, tt.wantTitle)
			}
			if !reflect.DeepEqual(v.Items, tt.wantItems) {
				t.Errorf("wrong items\ngot : %#v\nwant: %#v", v.Items, tt.wantItems)
			}
			if v.Cursor != tt.wantCursor {
				t.Errorf("wrong cursor\ngot : %v\nwant: %v", v.Cursor, tt.wantCursor)
			}
			if got := l.Display(); got != tt.wantDisplay {
				t.Errorf("wrong display\ngot : %#v\nwant: %#v", got, tt.wantDisplay)
			}
			// 変えた設定はすぐにファイルへ保存されている
			saved, err := launcher.LoadConfig(filepath.Join(dir, "config.json"))
			if err != nil {
				t.Fatal(err)
			}
			if got := saved.Display(); got != tt.wantDisplay {
				t.Errorf("wrong saved display\ngot : %#v\nwant: %#v", got, tt.wantDisplay)
			}
		})
	}
}

func TestBrowserLauncherSettings(t *testing.T) {
	tests := []struct {
		name        string
		keys        []launcher.Key
		wantItems   []string
		wantDisplay launcher.Display
		wantStored  bool // 設定が Storage に書かれているか
	}{
		{
			name:        "when settings is opened, show only fps because page decides size",
			wantItems:   []string{"FPS の表示: オン", "戻る"},
			wantDisplay: launcher.Display{WindowScale: launcher.DefaultWindowScale, ShowFPS: true},
		},
		{
			name:        "when fps is chosen, hide it and store it",
			keys:        []launcher.Key{launcher.KeyEnter},
			wantItems:   []string{"FPS の表示: オフ", "戻る"},
			wantDisplay: launcher.Display{WindowScale: launcher.DefaultWindowScale, ShowFPS: false},
			wantStored:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := launcher.NewMemoryStorage()
			var picked []string
			l := newBrowserLauncher(t, st, &fakeFactory{}, &picked)
			openSettings(t, l)
			for _, k := range tt.keys {
				l.Press(k)
			}
			// ブラウザではフルスクリーンを切り替えない
			l.ToggleFullscreen()
			v := l.View(20)
			if !reflect.DeepEqual(v.Items, tt.wantItems) {
				t.Errorf("wrong items\ngot : %#v\nwant: %#v", v.Items, tt.wantItems)
			}
			if got := l.Display(); got != tt.wantDisplay {
				t.Errorf("wrong display\ngot : %#v\nwant: %#v", got, tt.wantDisplay)
			}
			_, err := st.ReadFile("config.json")
			if gotStored := err == nil; gotStored != tt.wantStored {
				t.Errorf("wrong stored\ngot : %v\nwant: %v", gotStored, tt.wantStored)
			}
		})
	}
}

func TestLauncherWindowScalesFitScreen(t *testing.T) {
	tests := []struct {
		name      string
		config    *launcher.Config
		width     int // SetScreenSize に渡す画面の大きさ（0 なら呼ばない）
		height    int
		wantItems []string
	}{
		{
			name:   "when screen is small, show only sizes that fit",
			width:  1366,
			height: 768,
			wantItems: []string{
				"1 倍（256x240）",
				"1.5 倍（384x360）",
				"2 倍（512x480）",
				"2.5 倍（640x600）  ← いまの大きさ",
			},
		},
		{
			name:   "when current size does not fit, still show it",
			config: &launcher.Config{WindowScale: 4},
			width:  1366,
			height: 768,
			wantItems: []string{
				"1 倍（256x240）",
				"1.5 倍（384x360）",
				"2 倍（512x480）",
				"2.5 倍（640x600）",
				"4 倍（1024x960）  ← いまの大きさ",
			},
		},
		{
			name:   "when screen is too small for any size, show smallest one",
			config: &launcher.Config{WindowScale: 1},
			width:  200,
			height: 200,
			wantItems: []string{
				"1 倍（256x240）  ← いまの大きさ",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLauncher(t, t.TempDir(), &fakeFactory{}, tt.config)
			if tt.width > 0 {
				l.SetScreenSize(tt.width, tt.height)
			}
			openSettings(t, l)
			l.Press(launcher.KeyEnter)
			v := l.View(20)
			if !reflect.DeepEqual(v.Items, tt.wantItems) {
				t.Errorf("wrong items\ngot : %#v\nwant: %#v", v.Items, tt.wantItems)
			}
		})
	}
}

func TestLauncherSetFullscreen(t *testing.T) {
	tests := []struct {
		name   string
		config *launcher.Config
		set    bool
		want   bool
	}{
		{name: "when os leaves fullscreen, save it", config: &launcher.Config{Fullscreen: true}, set: false, want: false},
		{name: "when os enters fullscreen, save it", config: nil, set: true, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			l := newLauncher(t, dir, &fakeFactory{}, tt.config)
			l.SetFullscreen(tt.set)
			saved, err := launcher.LoadConfig(filepath.Join(dir, "config.json"))
			if err != nil {
				t.Fatal(err)
			}
			if got := saved.Display().Fullscreen; got != tt.want {
				t.Errorf("wrong saved fullscreen\ngot : %v\nwant: %v", got, tt.want)
			}
		})
	}
}
