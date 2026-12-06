package frontend

import (
	"nes-go/pkg/domain"
	"nes-go/pkg/launcher"
	"reflect"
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
		name   string
		frames []touchFrame
		want   []string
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
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newTouchMenu()
			r := &menuRecorder{}
			for _, f := range tt.frames {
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
		name    string
		touched buttonSet
		button  domain.ButtonType
		want    bool
	}{
		{name: "when key is pressed, report it", touched: 0, button: domain.ButtonTypeStart, want: true},
		{name: "when screen button is touched, report it", touched: buttons(domain.ButtonTypeA), button: domain.ButtonTypeA, want: true},
		{name: "when neither is pressed, report not pressed", touched: buttons(domain.ButtonTypeA), button: domain.ButtonTypeB, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			keys := &fixedPad{pressed: domain.ButtonTypeStart}
			p := &touchPad{keys: keys}
			p.set(tt.touched)
			if err := p.Load(); err != nil {
				t.Fatalf("failed to load: %v", err)
			}
			if got := p.IsPressed(tt.button); got != tt.want {
				t.Errorf("wrong pressed\ngot : %#v\nwant: %#v", got, tt.want)
			}
			if keys.loads != 1 {
				t.Errorf("wrong key loads\ngot : %#v\nwant: %#v", keys.loads, 1)
			}
		})
	}
}
