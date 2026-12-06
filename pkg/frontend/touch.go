package frontend

import (
	"math"
	"nes-go/pkg/domain"
	"nes-go/pkg/launcher"
	"sync"
)

// スマートフォンなどのタッチ操作。横長の画面の中央にゲーム画面を置き、左に十字キー、右に B・A（ファミコンと同じく B が左）と
// SELECT・START を描いて、触っている位置をパッドのボタンに直す。座標はすべて論理的な画面（高さ appHeight）のもの

const (
	// touchSideMin ... 左右のコントローラーにとりたい幅。画面が狭いときはゲーム画面を小さくして空ける
	touchSideMin = 220.0
	// touchMinGameRatio ... ゲーム画面の幅を、画面の幅の何割より小さくしないか
	touchMinGameRatio = 0.5

	// dpadHitRatio ... 十字キーの半径の何倍まで、触り始めたときに十字キーとみなすか
	dpadHitRatio = 1.5
	// dpadDeadRatio ... 十字キーの中心から半径の何倍までを、どの向きも押していないとみなすか
	dpadDeadRatio = 0.2
	// dpadDiagonal ... 斜めを押したとみなす角度の境目（tan 22.5°）。8 方向を 45° ずつに分ける
	dpadDiagonal = 0.41421356
	// buttonHitRatio ... A・B の半径の何倍までを押したとみなすか。B と A の間を触ると両方押せるよう、少し重ねる
	buttonHitRatio = 1.4
	// pillHitMargin ... SELECT・START・メニューのボタンの周りに足す、押したとみなす幅
	pillHitMargin = 10.0
)

type rect struct {
	x, y, w, h float64
}

func (r rect) contains(x, y float64) bool {
	return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h
}

// grow ... 上下左右に m ずつ広げた矩形
func (r rect) grow(m float64) rect {
	return rect{r.x - m, r.y - m, r.w + m*2, r.h + m*2}
}

type circle struct {
	x, y, r float64
}

func (c circle) distance(x, y float64) float64 {
	return math.Hypot(x-c.x, y-c.y)
}

// touchLayout ... タッチ操作の画面の配置
type touchLayout struct {
	width, height float64
	portrait      bool // 縦長（横にするよう案内する）
	game          rect // ゲーム画面（appWidth×appHeight の画面を拡大縮小して置く）
	menu          rect // メニューを開くボタン（左上）
	dpad          circle
	b, a          circle
	sel, start    rect
}

// newTouchLayout ... 論理的な画面の大きさに合わせて、ゲーム画面とコントローラーを並べる
func newTouchLayout(width, height float64) touchLayout {
	t := touchLayout{width: width, height: height, portrait: width < height}

	gw := math.Min(appWidth, math.Max(width-touchSideMin*2, width*touchMinGameRatio))
	gh := gw * appHeight / appWidth
	if gh > height {
		gh = height
		gw = gh * appWidth / appHeight
	}
	t.game = rect{(width - gw) / 2, (height - gh) / 2, gw, gh}
	side := (width - gw) / 2

	// 左：上にメニューのボタン、下寄りに十字キー
	lx := side / 2
	mw := math.Min(120, side-16)
	t.menu = rect{lx - mw/2, 16, mw, 40}
	t.dpad = circle{lx, height * 0.62, math.Min(side*0.4, 96)}

	// 右：上に SELECT・START、下寄りに B・A。ファミコンのコントローラーと同じく、左から SELECT・START、B・A の順
	rx := width - side/2
	br := math.Min(side*0.19, 44)
	t.b = circle{rx - br*1.2, height * 0.66, br}
	t.a = circle{rx + br*1.2, height * 0.66, br}
	pw := math.Min(side*0.36, 84)
	t.sel = rect{rx - pw - 8, height * 0.36, pw, 28}
	t.start = rect{rx + 8, height * 0.36, pw, 28}
	return t
}

// toApp ... 論理的な画面の座標を、ゲーム画面（appWidth×appHeight）の中の座標に直す
func (t touchLayout) toApp(x, y float64) (float64, float64) {
	return (x - t.game.x) * appWidth / t.game.w, (y - t.game.y) * appHeight / t.game.h
}

// dpadButtons ... 十字キーを (x, y) で押したときの向き。斜めなら 2 つ押す
func (t touchLayout) dpadButtons(x, y float64) buttonSet {
	dx, dy := x-t.dpad.x, y-t.dpad.y
	if math.Hypot(dx, dy) < t.dpad.r*dpadDeadRatio {
		return 0
	}
	var s buttonSet
	if -dy > math.Abs(dx)*dpadDiagonal {
		s |= buttonBit(domain.ButtonTypeUp)
	}
	if dy > math.Abs(dx)*dpadDiagonal {
		s |= buttonBit(domain.ButtonTypeDown)
	}
	if -dx > math.Abs(dy)*dpadDiagonal {
		s |= buttonBit(domain.ButtonTypeLeft)
	}
	if dx > math.Abs(dy)*dpadDiagonal {
		s |= buttonBit(domain.ButtonTypeRight)
	}
	return s
}

// otherButtons ... (x, y) で押している A・B・SELECT・START
func (t touchLayout) otherButtons(x, y float64) buttonSet {
	var s buttonSet
	if t.b.distance(x, y) < t.b.r*buttonHitRatio {
		s |= buttonBit(domain.ButtonTypeB)
	}
	if t.a.distance(x, y) < t.a.r*buttonHitRatio {
		s |= buttonBit(domain.ButtonTypeA)
	}
	if t.sel.grow(pillHitMargin).contains(x, y) {
		s |= buttonBit(domain.ButtonTypeSelect)
	}
	if t.start.grow(pillHitMargin).contains(x, y) {
		s |= buttonBit(domain.ButtonTypeStart)
	}
	return s
}

// touchTarget ... 指が触り始めたところにあったもの。指を動かしても、離すまで同じものを操作する
type touchTarget int

const (
	targetNone    touchTarget = iota
	targetDpad                // 十字キー。指を十字キーの外へずらしても向きを変えられる
	targetButtons             // A・B・SELECT・START。指をずらすと、そのとき重なっているボタンを押す
	targetMenu                // メニューを開くボタン
	targetGame                // ゲーム画面（メニューの項目を選ぶ）
)

// target ... (x, y) を触り始めたときに操作するもの
func (t touchLayout) target(x, y float64) touchTarget {
	switch {
	case t.dpad.distance(x, y) < t.dpad.r*dpadHitRatio:
		return targetDpad
	case t.otherButtons(x, y) != 0:
		return targetButtons
	case t.menu.grow(pillHitMargin).contains(x, y):
		return targetMenu
	case t.game.contains(x, y):
		return targetGame
	}
	return targetNone
}

// buttonSet ... 押しているパッドのボタンの集まり（domain.ButtonList の順のビット）
type buttonSet uint8

func buttonBit(b domain.ButtonType) buttonSet {
	for i, x := range domain.ButtonList {
		if x == b {
			return 1 << i
		}
	}
	return 0
}

func (s buttonSet) has(b domain.ButtonType) bool {
	return s&buttonBit(b) != 0
}

// touchPoint ... 1 本の指の位置
type touchPoint struct {
	id   int
	x, y float64
}

// touchFrame ... 1 フレームぶんの指の操作をまとめたもの
type touchFrame struct {
	buttons      buttonSet    // 押しているパッドのボタン
	menuPressed  bool         // メニューを開くボタンを押した瞬間
	gamePressed  []touchPoint // ゲーム画面を触り始めた指（ゲーム画面の中の座標）
	gameMoved    []touchPoint // ゲーム画面を触り始めて、まだ離していない指
	gameReleased []touchPoint // ゲーム画面を触り始めて、離した指（離す直前の位置）
}

// touchState ... 指ごとの、触り始めたところと最後の位置
type touchState struct {
	target touchTarget
	x, y   float64
}

// touchController ... 指の位置をフレームごとに受け取り、パッドのボタンとメニューの操作に直す
type touchController struct {
	layout  touchLayout
	touches map[int]touchState
}

func newTouchController() *touchController {
	return &touchController{layout: newTouchLayout(appWidth, appHeight), touches: map[int]touchState{}}
}

// update ... いま触っている指の位置を受け取る。前のフレームにあって今回無い指は、離したとみなす
func (c *touchController) update(points []touchPoint) touchFrame {
	var f touchFrame
	seen := make(map[int]bool, len(points))
	for _, p := range points {
		seen[p.id] = true
		st, ok := c.touches[p.id]
		if !ok {
			st.target = c.layout.target(p.x, p.y)
		}
		st.x, st.y = p.x, p.y
		c.touches[p.id] = st

		switch st.target {
		case targetDpad:
			f.buttons |= c.layout.dpadButtons(p.x, p.y)
		case targetButtons:
			f.buttons |= c.layout.otherButtons(p.x, p.y)
		case targetMenu:
			if !ok {
				f.menuPressed = true
			}
		case targetGame:
			ax, ay := c.layout.toApp(p.x, p.y)
			if !ok {
				f.gamePressed = append(f.gamePressed, touchPoint{p.id, ax, ay})
			} else {
				f.gameMoved = append(f.gameMoved, touchPoint{p.id, ax, ay})
			}
		}
	}
	for id, st := range c.touches {
		if seen[id] {
			continue
		}
		delete(c.touches, id)
		if st.target == targetGame {
			ax, ay := c.layout.toApp(st.x, st.y)
			f.gameReleased = append(f.gameReleased, touchPoint{id, ax, ay})
		}
	}
	return f
}

// active ... 触っている指があるか
func (c *touchController) active() bool {
	return len(c.touches) > 0
}

// menuTarget ... タッチ操作で動かすメニュー（launcher.Launcher）
type menuTarget interface {
	Press(k launcher.Key)
	Point(row int)
	Click(row int)
}

// touchMenu ... メニューを開いているあいだのタッチ操作。十字キーの上下で選び、左右でページを送り、
// A で決め、B で戻る。ゲーム画面の項目を指で触って離すと選び、上下にずらすとカーソルを動かす。
// 決めるのを指を離したときにするのは、ブラウザがファイルを選ぶ画面を出せるのが、指を離したあと（touchend）だけだから
type touchMenu struct {
	prev   buttonSet
	ignore buttonSet                 // メニューを開く前から押していたボタン。離すまで押していないとみなす
	held   map[domain.ButtonType]int // 十字キーを押し続けているフレーム数（繰り返すため）
	drag   map[int]*menuDrag
}

// menuDrag ... ゲーム画面を触っている指
type menuDrag struct {
	startY float64
	steps  int  // カーソルを動かした行数（上へずらすと正）
	moved  bool // 1 行以上ずらした（離しても項目を選ばない）
}

func newTouchMenu() *touchMenu {
	return &touchMenu{held: map[domain.ButtonType]int{}, drag: map[int]*menuDrag{}}
}

// reset ... メニューを閉じているあいだ、毎フレーム呼ぶ。pressed はいま押しているボタン。
// メニューを開いたとき、ゲームで押し続けていたボタン（B でダッシュしながらメニューを開くなど）を
// 押した・離したとみなさないよう、離すまで無視する。前の指の操作も続きとみなさない
func (m *touchMenu) reset(pressed buttonSet) {
	m.prev = 0
	m.ignore = pressed
	clear(m.held)
	clear(m.drag)
}

// menuKeys ... 十字キーとメニューの操作の対応
var menuKeys = []struct {
	button domain.ButtonType
	key    launcher.Key
}{
	{domain.ButtonTypeUp, launcher.KeyUp},
	{domain.ButtonTypeDown, launcher.KeyDown},
	{domain.ButtonTypeLeft, launcher.KeyPageUp},
	{domain.ButtonTypeRight, launcher.KeyPageDown},
}

func (m *touchMenu) update(f touchFrame, t menuTarget) {
	m.ignore &= f.buttons
	pressed := f.buttons &^ m.ignore
	for _, k := range menuKeys {
		if !pressed.has(k.button) {
			m.held[k.button] = 0
			continue
		}
		m.held[k.button]++
		if d := m.held[k.button]; d == 1 || (d > keyRepeatDelay && d%keyRepeatInterval == 0) {
			t.Press(k.key)
		}
	}
	if m.prev.has(domain.ButtonTypeA) && !pressed.has(domain.ButtonTypeA) {
		t.Press(launcher.KeyEnter)
	}
	if !m.prev.has(domain.ButtonTypeB) && pressed.has(domain.ButtonTypeB) {
		t.Press(launcher.KeyBack)
	}
	m.prev = pressed

	for _, p := range f.gamePressed {
		m.drag[p.id] = &menuDrag{startY: p.y}
		t.Point(menuRow(int(p.y)))
	}
	for _, p := range f.gameMoved {
		d, ok := m.drag[p.id]
		if !ok {
			continue
		}
		// 指を上へずらすと、リストを上へ送る（下の項目へ進む）
		steps := int((d.startY - p.y) / lineHeight)
		for ; d.steps < steps; d.steps++ {
			t.Press(launcher.KeyDown)
			d.moved = true
		}
		for ; d.steps > steps; d.steps-- {
			t.Press(launcher.KeyUp)
			d.moved = true
		}
	}
	for _, p := range f.gameReleased {
		d, ok := m.drag[p.id]
		delete(m.drag, p.id)
		if ok && !d.moved {
			// 触り始めたときに合わせた行を選ぶ（離すまでに指が少しずれて隣の行に入っても、見えていた行を選ぶ）
			t.Click(menuRow(int(d.startY)))
		}
	}
}

// touchGate ... 画面のコントローラーのボタンをゲームに渡すかを決める。メニューを開いているあいだは渡さず、
// 閉じたあとも指をすべて離すまで渡さない（B でメニューを閉じたときに、B を押したままゲームに戻らないよう）
type touchGate struct {
	blocked bool
}

// pass ... ゲームに渡すボタン。active は触っている指があるか
func (g *touchGate) pass(s buttonSet, menuVisible, active bool) buttonSet {
	if menuVisible {
		g.blocked = true
		return 0
	}
	if g.blocked && !active {
		g.blocked = false
	}
	if g.blocked {
		return 0
	}
	return s
}

// touchPad ... キーボードのパッドに、画面のコントローラーで押しているボタンを足す（domain.Pad の実装）。
// ボタンはゲームループ（App.Update）が set で書き、エミュレータの goroutine が Load で読む
type touchPad struct {
	keys domain.Pad

	mu      sync.Mutex
	touched buttonSet // 画面のコントローラーで押しているボタン
	loaded  buttonSet // 直近の Load で読んだ touched
}

func (p *touchPad) set(s buttonSet) {
	p.mu.Lock()
	p.touched = s
	p.mu.Unlock()
}

// Load ...
func (p *touchPad) Load() error {
	p.mu.Lock()
	p.loaded = p.touched
	p.mu.Unlock()
	return p.keys.Load()
}

// IsPressed ...
func (p *touchPad) IsPressed(b domain.ButtonType) bool {
	return p.loaded.has(b) || p.keys.IsPressed(b)
}
