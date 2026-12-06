package frontend

import (
	"nes-go/pkg/domain"
	"nes-go/pkg/launcher"
	"reflect"
	"slices"
	"testing"
)

// phoneLayout ... 横向きのスマートフォン（縦横比 2.16）の配置
func phoneLayout() touchLayout {
	return newTouchLayout(1037, appHeight)
}

func buttons(bs ...domain.ButtonType) buttonSet {
	var s buttonSet
	for _, b := range bs {
		s |= buttonBit(b)
	}
	return s
}

func TestNewTouchLayout(t *testing.T) {
	tests := []struct {
		name         string
		width        float64
		wantGame     rect
		wantPortrait bool
	}{
		{name: "when screen is wide enough, put game at full size in center", width: 1037, wantGame: rect{262.5, 0, 512, 480}},
		{name: "when screen is narrow, shrink game to keep room for controller", width: 640, wantGame: rect{160, 90, 320, 300}},
		{name: "when screen is portrait, mark it portrait", width: 270, wantGame: rect{67.5, 176.71875, 135, 126.5625}, wantPortrait: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newTouchLayout(tt.width, appHeight)
			if l.game != tt.wantGame {
				t.Errorf("wrong game rect\ngot : %#v\nwant: %#v", l.game, tt.wantGame)
			}
			if l.portrait != tt.wantPortrait {
				t.Errorf("wrong portrait\ngot : %#v\nwant: %#v", l.portrait, tt.wantPortrait)
			}
			if l.dpad.x+l.dpad.r > l.game.x || l.b.x-l.b.r < l.game.x+l.game.w || l.sel.x < l.game.x+l.game.w {
				t.Errorf("controller overlaps game\nlayout: %#v", l)
			}
			if l.b.x >= l.a.x || l.sel.x >= l.start.x {
				t.Errorf("wrong order, want B left of A and SELECT left of START\nlayout: %#v", l)
			}
		})
	}
}

func TestTouchLayoutButtons(t *testing.T) {
	l := phoneLayout()
	d, r := l.dpad, l.dpad.r
	tests := []struct {
		name string
		x, y float64
		want buttonSet
	}{
		{name: "when dpad center is touched, press nothing", x: d.x, y: d.y, want: 0},
		{name: "when dpad top is touched, press up", x: d.x, y: d.y - r*0.8, want: buttons(domain.ButtonTypeUp)},
		{name: "when dpad slightly off top is touched, press only up", x: d.x + r*0.2, y: d.y - r*0.8, want: buttons(domain.ButtonTypeUp)},
		{name: "when dpad bottom is touched, press down", x: d.x, y: d.y + r*0.8, want: buttons(domain.ButtonTypeDown)},
		{name: "when dpad left is touched, press left", x: d.x - r*0.8, y: d.y, want: buttons(domain.ButtonTypeLeft)},
		{name: "when dpad upper right is touched, press up and right", x: d.x + r*0.6, y: d.y - r*0.6, want: buttons(domain.ButtonTypeUp, domain.ButtonTypeRight)},
		{name: "when dpad lower left is touched, press down and left", x: d.x - r*0.6, y: d.y + r*0.6, want: buttons(domain.ButtonTypeDown, domain.ButtonTypeLeft)},
		{name: "when B is touched, press B", x: l.b.x, y: l.b.y, want: buttons(domain.ButtonTypeB)},
		{name: "when A is touched, press A", x: l.a.x, y: l.a.y, want: buttons(domain.ButtonTypeA)},
		{name: "when middle of B and A is touched, press both", x: (l.a.x + l.b.x) / 2, y: l.a.y, want: buttons(domain.ButtonTypeA, domain.ButtonTypeB)},
		{name: "when SELECT is touched, press SELECT", x: l.sel.x + l.sel.w/2, y: l.sel.y + l.sel.h/2, want: buttons(domain.ButtonTypeSelect)},
		{name: "when START is touched, press START", x: l.start.x + l.start.w/2, y: l.start.y + l.start.h/2, want: buttons(domain.ButtonTypeStart)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got buttonSet
			switch l.target(tt.x, tt.y) {
			case targetDpad:
				got = l.dpadButtons(tt.x, tt.y)
			case targetButtons:
				got = l.otherButtons(tt.x, tt.y)
			}
			if got != tt.want {
				t.Errorf("wrong buttons\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}

func TestTouchControllerUpdate(t *testing.T) {
	l := phoneLayout()
	d := l.dpad
	gameX, gameY := l.game.x+l.game.w/2, l.game.y+l.game.h/2
	appX, appY := l.toApp(gameX, gameY)
	tests := []struct {
		name   string
		frames [][]touchPoint
		want   touchFrame
	}{
		{
			name:   "when dpad and A are touched together, press both",
			frames: [][]touchPoint{{{1, d.x, d.y - d.r*0.8}, {2, l.a.x, l.a.y}}},
			want:   touchFrame{buttons: buttons(domain.ButtonTypeUp, domain.ButtonTypeA)},
		},
		{
			name:   "when finger slides out of dpad, keep controlling dpad",
			frames: [][]touchPoint{{{1, d.x, d.y}}, {{1, d.x + d.r*3, d.y}}},
			want:   touchFrame{buttons: buttons(domain.ButtonTypeRight)},
		},
		{
			name:   "when finger slides from B to A, press A",
			frames: [][]touchPoint{{{1, l.b.x, l.b.y}}, {{1, l.a.x, l.a.y}}},
			want:   touchFrame{buttons: buttons(domain.ButtonTypeA)},
		},
		{
			name:   "when finger starting outside dpad slides onto dpad, press nothing",
			frames: [][]touchPoint{{{1, gameX, gameY}}, {{1, d.x, d.y - d.r*0.8}}},
			want:   touchFrame{gameMoved: []touchPoint{{1, (d.x - l.game.x) * appWidth / l.game.w, (d.y - d.r*0.8 - l.game.y) * appHeight / l.game.h}}},
		},
		{
			name:   "when menu button is touched, report it once",
			frames: [][]touchPoint{{{1, l.menu.x + 10, l.menu.y + 10}}},
			want:   touchFrame{menuPressed: true},
		},
		{
			name:   "when menu button is kept touched, do not report it again",
			frames: [][]touchPoint{{{1, l.menu.x + 10, l.menu.y + 10}}, {{1, l.menu.x + 10, l.menu.y + 10}}},
			want:   touchFrame{},
		},
		{
			name:   "when game is touched, report position in game",
			frames: [][]touchPoint{{{1, gameX, gameY}}},
			want:   touchFrame{gamePressed: []touchPoint{{1, appX, appY}}},
		},
		{
			name:   "when two fingers on game are released, report both",
			frames: [][]touchPoint{{{1, gameX, gameY}, {2, gameX, gameY}}, {}},
			want:   touchFrame{gameReleased: []touchPoint{{1, appX, appY}, {2, appX, appY}}},
		},
		{
			name:   "when finger on game is released, report last position",
			frames: [][]touchPoint{{{1, gameX, gameY}}, {}},
			want:   touchFrame{gameReleased: []touchPoint{{1, appX, appY}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newTouchController()
			c.layout = l
			var got touchFrame
			for _, f := range tt.frames {
				got = c.update(f)
			}
			slices.SortFunc(got.gameReleased, func(x, y touchPoint) int { return x.id - y.id })
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong frame\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}

// menuRecorder ... touchMenu が呼んだメニューの操作を記録する
type menuRecorder struct {
	calls []string
}

func (m *menuRecorder) Press(k launcher.Key) {
	m.calls = append(m.calls, map[launcher.Key]string{
		launcher.KeyUp: "up", launcher.KeyDown: "down", launcher.KeyPageUp: "pageup",
		launcher.KeyPageDown: "pagedown", launcher.KeyEnter: "enter", launcher.KeyBack: "back",
	}[k])
}

func (m *menuRecorder) Point(row int) {
	m.calls = append(m.calls, "point"+string(rune('0'+row)))
}

func (m *menuRecorder) Click(row int) {
	m.calls = append(m.calls, "click"+string(rune('0'+row)))
}

func TestTouchMenuUpdate(t *testing.T) {
	up := buttons(domain.ButtonTypeUp)
	a := buttons(domain.ButtonTypeA)
	b := buttons(domain.ButtonTypeB)
	row1 := float64(menuItemTop + lineHeight + 2)
	held := make([]touchFrame, keyRepeatDelay+keyRepeatInterval)
	for i := range held {
		held[i] = touchFrame{buttons: up}
	}
	tests := []struct {
		name    string
		frames  []touchFrame
		resetAt int       // 0 でなければ、この番号のフレームの代わりに reset する
		before  buttonSet // メニューを開く前（reset したとき）に押していたボタン
		want    []string
	}{
		{name: "when dpad down is pressed, move cursor down once", frames: []touchFrame{{buttons: buttons(domain.ButtonTypeDown)}, {buttons: buttons(domain.ButtonTypeDown)}}, want: []string{"down"}},
		{name: "when dpad right is pressed, go to next page", frames: []touchFrame{{buttons: buttons(domain.ButtonTypeRight)}}, want: []string{"pagedown"}},
		{name: "when dpad up is held, repeat", frames: held, want: []string{"up", "up"}},
		{name: "when A is pressed, wait for release", frames: []touchFrame{{buttons: a}}, want: nil},
		{name: "when A is released, choose item", frames: []touchFrame{{buttons: a}, {}}, want: []string{"enter"}},
		{name: "when B is pressed, go back", frames: []touchFrame{{buttons: b}, {buttons: b}}, want: []string{"back"}},
		{
			name:   "when item is tapped, point it and choose it on release",
			frames: []touchFrame{{gamePressed: []touchPoint{{1, 100, row1}}}, {gameMoved: []touchPoint{{1, 100, row1 + 3}}}, {gameReleased: []touchPoint{{1, 100, row1 + 3}}}},
			want:   []string{"point1", "click1"},
		},
		{
			name:   "when finger is dragged up, move cursor down and do not choose",
			frames: []touchFrame{{gamePressed: []touchPoint{{1, 100, row1}}}, {gameMoved: []touchPoint{{1, 100, row1 - lineHeight*2}}}, {gameReleased: []touchPoint{{1, 100, row1 - lineHeight*2}}}},
			want:   []string{"point1", "down", "down"},
		},
		{
			name:   "when finger is dragged down, move cursor up",
			frames: []touchFrame{{gamePressed: []touchPoint{{1, 100, row1}}}, {gameMoved: []touchPoint{{1, 100, row1 + lineHeight}}}},
			want:   []string{"point1", "up"},
		},
		{
			name:    "when menu is reset while finger is on item, do not choose it on release",
			frames:  []touchFrame{{gamePressed: []touchPoint{{1, 100, row1}}}, {}, {gameReleased: []touchPoint{{1, 100, row1}}}},
			resetAt: 1,
			want:    []string{"point1"},
		},
		{name: "when B was held before menu opened, do not go back", frames: []touchFrame{{buttons: b}, {buttons: b}}, before: b, want: nil},
		{name: "when A was held before menu opened, do not choose on release", frames: []touchFrame{{buttons: a}, {}}, before: a, want: nil},
		{name: "when B held before menu opened is pressed again, go back", frames: []touchFrame{{buttons: b}, {}, {buttons: b}}, before: b, want: []string{"back"}},
		{name: "when dpad right was held before menu opened, do not page", frames: []touchFrame{{buttons: buttons(domain.ButtonTypeRight)}}, before: buttons(domain.ButtonTypeRight), want: nil},
		{
			name:   "when finger drifts into next row before release, choose row first touched",
			frames: []touchFrame{{gamePressed: []touchPoint{{1, 100, row1 + lineHeight - 6}}}, {gameReleased: []touchPoint{{1, 100, row1 + lineHeight + 4}}}},
			want:   []string{"point1", "click1"},
		},
		{
			name:    "when menu is reset while A is held, do not choose on release",
			frames:  []touchFrame{{buttons: a}, {buttons: a}, {}},
			resetAt: 1,
			want:    nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newTouchMenu()
			m.reset(tt.before)
			r := &menuRecorder{}
			for i, f := range tt.frames {
				if tt.resetAt > 0 && i == tt.resetAt {
					m.reset(0)
					continue
				}
				m.update(f, r)
			}
			if !reflect.DeepEqual(r.calls, tt.want) {
				t.Errorf("wrong calls\ngot : %#v\nwant: %#v", r.calls, tt.want)
			}
		})
	}
}

// fixedPad ... いつも同じボタンを押しているキーボードのパッド
type fixedPad struct {
	pressed domain.ButtonType
	loads   int
}

func (p *fixedPad) Load() error {
	p.loads++
	return nil
}

func (p *fixedPad) IsPressed(b domain.ButtonType) bool {
	return b == p.pressed
}

func TestTouchPad(t *testing.T) {
	tests := []struct {
		name      string
		touched   buttonSet
		skipLoad  bool
		button    domain.ButtonType
		want      bool
		wantLoads int
	}{
		{name: "when key is pressed, report it", touched: 0, button: domain.ButtonTypeStart, want: true, wantLoads: 1},
		{name: "when screen button is touched, report it", touched: buttons(domain.ButtonTypeA), button: domain.ButtonTypeA, want: true, wantLoads: 1},
		{name: "when neither is pressed, report not pressed", touched: buttons(domain.ButtonTypeA), button: domain.ButtonTypeB, want: false, wantLoads: 1},
		{name: "when screen button is touched but not loaded yet, report not pressed", touched: buttons(domain.ButtonTypeA), skipLoad: true, button: domain.ButtonTypeA, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			keys := &fixedPad{pressed: domain.ButtonTypeStart}
			p := &touchPad{keys: keys}
			p.set(tt.touched)
			if !tt.skipLoad {
				if err := p.Load(); err != nil {
					t.Fatalf("failed to load: %v", err)
				}
			}
			if got := p.IsPressed(tt.button); got != tt.want {
				t.Errorf("wrong pressed\ngot : %#v\nwant: %#v", got, tt.want)
			}
			if keys.loads != tt.wantLoads {
				t.Errorf("wrong key loads\ngot : %#v\nwant: %#v", keys.loads, tt.wantLoads)
			}
		})
	}
}

func TestTouchGatePass(t *testing.T) {
	a := buttons(domain.ButtonTypeA)
	type step struct {
		menuVisible bool
		active      bool
	}
	tests := []struct {
		name  string
		steps []step // 最後のステップで a を押している
		want  buttonSet
	}{
		{name: "when menu was never opened, pass buttons", steps: []step{{false, true}}, want: a},
		{name: "when menu is visible, pass nothing", steps: []step{{true, true}}, want: 0},
		{name: "when menu was closed and finger is still on screen, pass nothing", steps: []step{{true, true}, {false, true}}, want: 0},
		{name: "when menu was closed and all fingers were released once, pass buttons", steps: []step{{true, true}, {false, false}, {false, true}}, want: a},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var g touchGate
			var got buttonSet
			for _, s := range tt.steps {
				got = g.pass(a, s.menuVisible, s.active)
			}
			if got != tt.want {
				t.Errorf("wrong buttons\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}

func TestAppLayout(t *testing.T) {
	tests := []struct {
		name            string
		touchMode       bool
		outsideW        int
		outsideH        int
		wantW, wantH    int
		wantLayoutWidth float64
	}{
		{name: "when touch mode is off, keep app size", touchMode: false, outsideW: 844, outsideH: 390, wantW: appWidth, wantH: appHeight, wantLayoutWidth: appWidth},
		{name: "when touch mode is on, widen to screen aspect", touchMode: true, outsideW: 844, outsideH: 390, wantW: 1039, wantH: appHeight, wantLayoutWidth: 1039},
		{name: "when outside size is zero, keep app size", touchMode: true, outsideW: 0, outsideH: 0, wantW: appWidth, wantH: appHeight, wantLayoutWidth: appWidth},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := &App{touchMode: tt.touchMode, touch: newTouchController()}
			w, h := a.Layout(tt.outsideW, tt.outsideH)
			if w != tt.wantW || h != tt.wantH {
				t.Errorf("wrong size\ngot : %#v, %#v\nwant: %#v, %#v", w, h, tt.wantW, tt.wantH)
			}
			if a.touch.layout.width != tt.wantLayoutWidth {
				t.Errorf("wrong layout width\ngot : %#v\nwant: %#v", a.touch.layout.width, tt.wantLayoutWidth)
			}
		})
	}
}

func TestMenuHelp(t *testing.T) {
	tests := []struct {
		name    string
		running bool
		touch   bool
		want    string
	}{
		{name: "when touch mode, explain touch controls", running: true, touch: true, want: "十字キー: 選ぶ  A/タップ: 決める  B: 戻る"},
		{name: "when keyboard and game is running, explain returning to game", running: true, touch: false, want: "↑↓: 選ぶ  Enter/クリック: 決める  Esc: 戻る・ゲームに戻る"},
		{name: "when keyboard and no game, explain keys", running: false, touch: false, want: "↑↓: 選ぶ  Enter/クリック: 決める  Esc: 戻る"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := menuHelp(tt.running, tt.touch); got != tt.want {
				t.Errorf("wrong help\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}
