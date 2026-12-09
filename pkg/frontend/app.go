package frontend

import (
	"fmt"
	"image/color"
	"io/fs"
	"math"
	"nes-go/pkg/domain"
	"nes-go/pkg/launcher"
	"nes-go/pkg/log"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	// appScale ... ウィンドウの中の論理的な画面を NES の解像度の何倍にするか。メニューの文字（16 ドット）を読める大きさにするため 2 倍にする
	appScale = 2
	// appWidth・appHeight ... 論理的な画面の大きさ
	appWidth  = domain.ResolutionWidth * appScale
	appHeight = domain.ResolutionHeight * appScale

	// メニューの行の高さ（文字の大きさは font.go の menuFontSize）と配置
	lineHeight  = 24
	menuMargin  = 16
	menuItemTop = menuMargin + lineHeight*3 // 見出し・説明・空行の下から項目を並べる
	menuFooter  = 2                         // 下に残す行（メッセージ・操作の説明）

	// keyRepeatDelay・keyRepeatInterval ... 上下キーを押し続けたときに繰り返し始めるまでと、繰り返す間隔（ゲームループの回数）
	keyRepeatDelay    = 20
	keyRepeatInterval = 4
)

var (
	menuBackground = color.RGBA{0x00, 0x00, 0x00, 0xd0}
	menuCursor     = color.RGBA{0x30, 0x50, 0xa0, 0xff}
	menuWarning    = color.RGBA{0xff, 0xd0, 0x60, 0xff}
)

// App ... ROM を選ぶメニューとゲームの画面を出すウィンドウ（ebiten.Game の実装）。
// ゲームの画面は Renderer が受け取ったフレームを描き、メニューは launcher.Launcher の中身を重ねて描く
type App struct {
	renderer *Renderer
	launcher *launcher.Launcher
	title    string
	face     text.Face // メニューの文字のフォント。Run で読み込む

	cursorX, cursorY int              // 前のゲームループでのマウスの位置
	wheel            wheelAccumulator // ホイールの回転

	files FileSource // ゲームループの外から届くファイル（ブラウザでファイルを選ぶ画面から選んだもの）。nil なら無い

	// タッチ操作（touch.go）。一度でも画面を触るか、SetTouchMode で有効にすると、横長の画面にコントローラーを描く
	touchMode    bool
	touch        *touchController
	touchMenu    *touchMenu
	touchPad     *touchPad
	touchIDs     []ebiten.TouchID
	touchButtons buttonSet     // 画面のコントローラーで押しているボタン（押した見た目を描くため）
	touchGate    touchGate     // 画面のコントローラーのボタンをゲームに渡すか
	center       *ebiten.Image // タッチ操作のときに、ゲーム画面とメニューを描いてから拡大縮小して置く画面

	display displayApplier // 画面の設定（ウィンドウの大きさ・フルスクリーン）を ebiten に反映する
}

// SetTouchMode ... タッチ操作の画面にする（ブラウザで指で操作する端末のとき、最初の操作より前にコントローラーを出すため）
func (a *App) SetTouchMode(on bool) {
	a.touchMode = on
}

// TouchPad ... keys（キーボードのパッド）に、画面のコントローラーで押しているボタンを足したパッド。launcher.Options の Pad に渡す
func (a *App) TouchPad(keys domain.Pad) domain.Pad {
	a.touchPad = &touchPad{keys: keys}
	return a.touchPad
}

// FileSource ... ゲームループの外から届くファイル。App が毎フレーム受け取って Launcher に渡す
type FileSource interface {
	// TakeFiles ... 前に呼んでから届いたファイル
	TakeFiles() []launcher.File
}

// SetFileSource ... ゲームループの外から届くファイルの受け取り先を設定する（ブラウザ）
func (a *App) SetFileSource(s FileSource) {
	a.files = s
}

// NewApp ... waitFrame は NewRenderer と同じ。ウィンドウの大きさと FPS の表示は、Launcher の設定（Launcher.Display）に従う。
// App は domain の interface の実装ではなく、cmd が Renderer() と Run() を呼ぶので、具象型のポインタを返す
func NewApp(title string, waitFrame bool) *App {
	return &App{
		renderer:  newRenderer(launcher.DefaultWindowScale, title, false, waitFrame), // FPS は App が設定に従って出す
		title:     title,
		display:   displayApplier{window: ebitenWindow{}, browser: isBrowser()},
		touch:     newTouchController(),
		touchMenu: newTouchMenu(),
	}
}

// Renderer ... ゲームの画面の描き先。launcher.Options の Renderer に渡す
func (a *App) Renderer() domain.Renderer {
	return a.renderer
}

// Run ... l のメニューを出して、ウィンドウを閉じるまでゲームループを回す
func (a *App) Run(l *launcher.Launcher) error {
	a.launcher = l
	defer l.Close()
	face, err := newMenuFace()
	if err != nil {
		return err
	}
	a.face = face
	a.applyDisplay(l)
	ebiten.SetWindowTitle(a.title)
	if err := ebiten.RunGame(a); err != nil {
		return fmt.Errorf("failed to run game: %w", err)
	}
	return nil
}

// Update ... ebiten.Game の実装。落としたファイルとメニューの操作を Launcher に渡す
func (a *App) Update() error {
	l := a.launcher
	l.Update()

	paths, files := droppedFiles(ebiten.DroppedFiles())
	if len(paths) > 0 {
		l.Drop(paths)
	}
	if a.files != nil {
		files = append(files, a.files.TakeFiles()...)
	}
	if len(files) > 0 {
		l.DropFiles(files)
	}

	if inpututil.IsKeyJustPressed(ebiten.KeyF11) {
		l.ToggleFullscreen()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) || (l.MenuVisible() && inpututil.IsKeyJustPressed(ebiten.KeyBackspace)) {
		l.Press(launcher.KeyBack)
	}
	a.updateTouch(l)
	if l.MenuVisible() {
		a.updateMenu(l)
	} else {
		// メニューを開いた瞬間に、動かしていないマウスがカーソルを奪わないよう、閉じているあいだも位置を覚えておく
		a.moved(ebiten.CursorPosition())
	}

	// メニューの設定で変えたウィンドウの大きさ・フルスクリーンを反映する
	a.applyDisplay(l)

	if l.QuitRequested() {
		return ebiten.Termination
	}
	return nil
}

// applyDisplay ... 画面の設定をウィンドウに反映する。OS の操作でフルスクリーンが変わっていたら、設定をそれに合わせる
func (a *App) applyDisplay(l *launcher.Launcher) {
	if a.display.browser {
		return
	}
	// 設定の画面で、画面に収まるウィンドウの大きさだけを出すため
	if m := ebiten.Monitor(); m != nil {
		l.SetScreenSize(m.Size())
	}
	if fullscreen, changed := a.display.apply(l.Display()); changed {
		l.SetFullscreen(fullscreen)
	}
}

// updateTouch ... 指の位置を画面のコントローラーとメニューの操作に直す
func (a *App) updateTouch(l *launcher.Launcher) {
	a.touchIDs = ebiten.AppendTouchIDs(a.touchIDs[:0])
	if !a.touchMode {
		if len(a.touchIDs) > 0 {
			// このフレームの位置はタッチ操作の配置になる前のものなので、次のフレーム（Layout を配置に合わせたあと）から受け取る
			a.touchMode = true
		}
		return
	}
	if a.touch.layout.portrait {
		// 縦向きでは横にするよう案内を重ねているので、隠れたボタンを押せないようにする
		a.touchIDs = a.touchIDs[:0]
	}
	points := make([]touchPoint, 0, len(a.touchIDs))
	for _, id := range a.touchIDs {
		x, y := ebiten.TouchPositionF(id)
		points = append(points, touchPoint{id: int(id), x: x, y: y})
	}
	f := a.touch.update(points)
	a.touchButtons = f.buttons

	if f.menuPressed {
		l.Press(launcher.KeyBack)
	}
	if l.MenuVisible() {
		a.touchMenu.update(f, l)
	} else {
		a.touchMenu.reset(f.buttons)
	}
	pad := a.touchGate.pass(f.buttons, l.MenuVisible(), a.touch.active())
	if a.touchPad != nil {
		a.touchPad.set(pad)
	}
}

func (a *App) updateMenu(l *launcher.Launcher) {
	switch {
	case repeated(ebiten.KeyArrowUp):
		l.Press(launcher.KeyUp)
	case repeated(ebiten.KeyArrowDown):
		l.Press(launcher.KeyDown)
	case repeated(ebiten.KeyPageUp), repeated(ebiten.KeyArrowLeft):
		l.Press(launcher.KeyPageUp)
	case repeated(ebiten.KeyPageDown), repeated(ebiten.KeyArrowRight):
		l.Press(launcher.KeyPageDown)
	case inpututil.IsKeyJustPressed(ebiten.KeyEnter), inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter):
		l.Press(launcher.KeyEnter)
	}

	if a.touchMode {
		// タッチ操作のときはメニューを縮めて中央に置いているので、マウスの位置は行と合わない。指（updateTouch）で操作する
		return
	}

	// マウス：重ねた行にカーソルを合わせ、クリックで選ぶ。ホイールで上下に動かす
	switch a.wheel.add(ebiten.Wheel()) {
	case 1:
		l.Press(launcher.KeyUp)
	case -1:
		l.Press(launcher.KeyDown)
	}
	x, y := ebiten.CursorPosition()
	row := menuRow(y)
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		l.Click(row)
	} else if a.moved(x, y) {
		l.Point(row)
	}
}

// menuRow ... 論理的な画面の y 座標が、メニューの見えている範囲の何行目か（項目より上なら -1）
func menuRow(y int) int {
	if y < menuItemTop {
		return -1
	}
	return (y - menuItemTop) / lineHeight
}

// wheelAccumulator ... ホイールの回転を足し合わせ、1 段ぶん回るたびに 1 行動かす。
// トラックパッドは小さな値を何フレームも続けて送るので、値が来るたびに動かすと速すぎるため
type wheelAccumulator struct {
	sum float64
}

// add ... 回転を足し、1 段ぶん上へ回ったら 1、下へ回ったら -1、どちらでもなければ 0 を返す
func (w *wheelAccumulator) add(_, dy float64) int {
	w.sum += dy
	switch {
	case w.sum >= 1:
		w.sum = 0
		return 1
	case w.sum <= -1:
		w.sum = 0
		return -1
	}
	return 0
}

// moved ... マウスが前のゲームループから動いたか（動いていないのにキーで動かしたカーソルを奪わないため）
func (a *App) moved(x, y int) bool {
	m := x != a.cursorX || y != a.cursorY
	a.cursorX, a.cursorY = x, y
	return m
}

// repeated ... キーを押した瞬間か、押し続けて繰り返すタイミングか
func repeated(k ebiten.Key) bool {
	d := inpututil.KeyPressDuration(k)
	return d == 1 || (d > keyRepeatDelay && d%keyRepeatInterval == 0)
}

// droppedFiles ... ウィンドウに落としたファイルとフォルダ。実際のパスが分かるもの（デスクトップ）はパスで、
// 分からないもの（ブラウザ）は中身を読んで返す。ブラウザではフォルダを受け取らない
func droppedFiles(fsys fs.FS) (paths []string, files []launcher.File) {
	if fsys == nil {
		return nil, nil
	}
	ents, err := fs.ReadDir(fsys, ".")
	if err != nil {
		log.Warn("failed to read dropped files: %v", err)
		return nil, nil
	}
	for _, e := range ents {
		if p, ok := e.(ebiten.AbsPather); ok {
			paths = append(paths, p.AbsPath())
			continue
		}
		if e.IsDir() {
			continue
		}
		data, err := fs.ReadFile(fsys, e.Name())
		if err != nil {
			log.Warn("failed to read dropped file; name: %v: %v", e.Name(), err)
			continue
		}
		files = append(files, launcher.File{Name: e.Name(), Data: data})
	}
	return paths, files
}

// Draw ... ebiten.Game の実装。ゲームの画面を描き、メニューを開いていれば重ねて描く。
// タッチ操作のときは、それを中央に置いて左右にコントローラーを描く
func (a *App) Draw(screen *ebiten.Image) {
	if !a.touchMode {
		a.drawApp(screen)
		return
	}
	if a.center == nil {
		a.center = ebiten.NewImage(appWidth, appHeight)
	}
	a.center.Clear()
	a.drawApp(a.center)
	a.drawTouch(screen)
}

// drawApp ... appWidth×appHeight の画面に、ゲームの画面とメニューを描く
func (a *App) drawApp(screen *ebiten.Image) {
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(appScale, appScale)
	fps := a.renderer.drawFrame(screen, op)

	l := a.launcher
	if !l.MenuVisible() {
		// メニューを開いているときは、見出しの行の右に出す（drawMenu）
		defer a.drawRemote(screen, l.Remote(), appHeight-lineHeight)
		if l.Display().ShowFPS {
			ebitenutil.DebugPrint(screen, fmt.Sprintf("FPS: %.2f", fps))
		}
		if playing, frame, total := l.Playback(); playing {
			// 入力スクリプトを再生しているあいだは、右上に進み具合を出す（キーの操作は効かない）
			label := playbackLabel(frame, total)
			w := textWidth(label, a.face)
			vector.FillRect(screen, float32(appWidth-w-8), 0, float32(w+8), lineHeight, menuBackground, false)
			a.drawText(screen, label, appWidth-w-4, 0, color.White)
		}
		return
	}
	a.drawMenu(screen, l)
}

// drawRemote ... AI（MCP）が操作しているあいだ、右端の y の行に「AI 操作中」と押しているボタンを出す（見ている人が分かるように）。
// 描いた幅を返す（描かなければ 0）
func (a *App) drawRemote(screen *ebiten.Image, r *launcher.Remote, y float64) float64 {
	label := remoteLabel(r.Active(), r.Buttons())
	if label == "" {
		return 0
	}
	w := textWidth(label, a.face)
	vector.FillRect(screen, float32(appWidth-w-8), float32(y), float32(w+8), lineHeight, menuBackground, false)
	a.drawText(screen, label, appWidth-w-4, y, color.White)
	return w + 8
}

// remoteLabel ... AI が操作しているあいだに右下へ出す文字。操作していなければ空
func remoteLabel(active bool, b launcher.Buttons) string {
	if !active {
		return ""
	}
	symbols := map[string]string{"UP": "↑", "DOWN": "↓", "LEFT": "←", "RIGHT": "→"}
	label := "AI 操作中"
	for _, n := range b.Names() {
		if s, ok := symbols[n]; ok {
			n = s
		}
		label += " " + n
	}
	return label
}

// playbackLabel ... 入力スクリプトを再生しているあいだ、画面の右上に出す文字
func playbackLabel(frame, total int) string {
	return fmt.Sprintf("スクリプト再生中 %d/%d（Esc: メニュー）", frame, total)
}

// menuRows ... メニューの項目を並べられる行数
const menuRows = (appHeight-menuItemTop-menuMargin)/lineHeight - menuFooter

// menuTextWidth ... 1行に書ける文字の幅（右端にスクロールの印を置く場所を残す）
const menuTextWidth = appWidth - menuMargin*3

// menuHelp ... メニューの下に出す操作の説明
func menuHelp(running, touch bool) string {
	if touch {
		return "十字キー: 選ぶ  A/タップ: 決める  B: 戻る"
	}
	if running {
		return "↑↓: 選ぶ  Enter/クリック: 決める  Esc: 戻る・ゲームに戻る"
	}
	return "↑↓: 選ぶ  Enter/クリック: 決める  Esc: 戻る"
}

func (a *App) drawMenu(screen *ebiten.Image, l *launcher.Launcher) {
	vector.FillRect(screen, 0, 0, appWidth, appHeight, menuBackground, false)

	v := l.View(menuRows)
	// AI が操作しているあいだは、見出しの行の右に「AI 操作中」を出し、見出しはその手前で切る
	remoteWidth := a.drawRemote(screen, l.Remote(), menuMargin)
	a.drawText(screen, truncateLeft(printable(v.Title), menuTextWidth-remoteWidth, a.face), menuMargin, menuMargin, color.White)
	a.drawText(screen, truncateRight(printable(v.Hint), menuTextWidth, a.face), menuMargin, menuMargin+lineHeight, color.White)

	for i, label := range v.Items {
		y := menuItemTop + i*lineHeight
		if i == v.Cursor {
			vector.FillRect(screen, menuMargin-4, float32(y), appWidth-(menuMargin-4)*2, lineHeight, menuCursor, false)
		}
		a.drawText(screen, truncateRight(printable(label), menuTextWidth, a.face), menuMargin, float64(y), color.White)
	}
	if v.HasAbove {
		a.drawText(screen, "▲", appWidth-menuMargin*2, menuItemTop, color.White)
	}
	if v.HasBelow {
		a.drawText(screen, "▼", appWidth-menuMargin*2, float64(menuItemTop+(menuRows-1)*lineHeight), color.White)
	}

	footerY := appHeight - menuMargin - lineHeight*menuFooter
	if v.Message != "" {
		a.drawText(screen, truncateRight("! "+printable(v.Message), menuTextWidth, a.face), menuMargin, float64(footerY), menuWarning)
	}
	a.drawText(screen, menuHelp(l.Running(), a.touchMode), menuMargin, float64(footerY+lineHeight), color.White)
}

// drawText ... 1行ぶんの文字を、左上が (x, y) の行の高さの中で上下中央に描く
func (a *App) drawText(screen *ebiten.Image, s string, x, y float64, c color.Color) {
	m := a.face.Metrics()
	op := &text.DrawOptions{}
	op.GeoM.Translate(x, y+(lineHeight-(m.HAscent+m.HDescent))/2)
	op.ColorScale.ScaleWithColor(c)
	text.Draw(screen, s, a.face, op)
}

// Layout ... ebiten.Game の実装。論理的な画面の大きさは NES の解像度の appScale 倍で固定し、ウィンドウに合わせて拡大する。
// タッチ操作のときは、高さを appHeight にしたまま幅を画面の縦横比に合わせ、左右にコントローラーを置く場所を空ける
func (a *App) Layout(outsideWidth, outsideHeight int) (int, int) {
	if !a.touchMode || outsideWidth <= 0 || outsideHeight <= 0 {
		return appWidth, appHeight
	}
	w := int(math.Round(float64(appHeight) * float64(outsideWidth) / float64(outsideHeight)))
	if float64(w) != a.touch.layout.width {
		a.touch.layout = newTouchLayout(float64(w), appHeight)
	}
	return w, appHeight
}
