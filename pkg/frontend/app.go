package frontend

import (
	"fmt"
	"image/color"
	"io/fs"
	"nes-go/pkg/domain"
	"nes-go/pkg/launcher"
	"nes-go/pkg/log"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	// appScale ... ウィンドウの中の論理的な画面を NES の解像度の何倍にするか。メニューの文字（6x16 ドット）を読める大きさにするため 2 倍にする
	appScale = 2
	// appWidth・appHeight ... 論理的な画面の大きさ
	appWidth  = domain.ResolutionWidth * appScale
	appHeight = domain.ResolutionHeight * appScale

	// メニューの文字の大きさ（ebitenutil.DebugPrint のフォント）と配置
	charWidth   = 6
	lineHeight  = 16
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
)

// App ... ROM を選ぶメニューとゲームの画面を出すウィンドウ（ebiten.Game の実装）。
// ゲームの画面は Renderer が受け取ったフレームを描き、メニューは launcher.Launcher の中身を重ねて描く
type App struct {
	renderer *Renderer
	launcher *launcher.Launcher
	title    string
	scale    float64

	cursorX, cursorY int              // 前のゲームループでのマウスの位置
	wheel            wheelAccumulator // ホイールの回転

	files FileSource // ゲームループの外から届くファイル（ブラウザでファイルを選ぶ画面から選んだもの）。nil なら無い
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

// NewApp ... scale はウィンドウの大きさ（NES の解像度の何倍か）。waitFrame は NewRenderer と同じ。
// App は domain の interface の実装ではなく、cmd が Renderer() と Run() を呼ぶので、具象型のポインタを返す
func NewApp(scale float64, title string, enableDebugPrint bool, waitFrame bool) *App {
	return &App{renderer: newRenderer(scale, title, enableDebugPrint, waitFrame), title: title, scale: scale}
}

// Renderer ... ゲームの画面の描き先。launcher.Options の Renderer に渡す
func (a *App) Renderer() domain.Renderer {
	return a.renderer
}

// Run ... l のメニューを出して、ウィンドウを閉じるまでゲームループを回す
func (a *App) Run(l *launcher.Launcher) error {
	a.launcher = l
	defer l.Close()
	ebiten.SetWindowSize(int(float64(domain.ResolutionWidth)*a.scale), int(float64(domain.ResolutionHeight)*a.scale))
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

	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) || (l.MenuVisible() && inpututil.IsKeyJustPressed(ebiten.KeyBackspace)) {
		l.Press(launcher.KeyBack)
	}
	if l.MenuVisible() {
		a.updateMenu(l)
	} else {
		// メニューを開いた瞬間に、動かしていないマウスがカーソルを奪わないよう、閉じているあいだも位置を覚えておく
		a.moved(ebiten.CursorPosition())
	}

	if l.QuitRequested() {
		return ebiten.Termination
	}
	return nil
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

// Draw ... ebiten.Game の実装。ゲームの画面を描き、メニューを開いていれば重ねて描く
func (a *App) Draw(screen *ebiten.Image) {
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(appScale, appScale)
	fps := a.renderer.drawFrame(screen, op)

	l := a.launcher
	if !l.MenuVisible() {
		if a.renderer.enableDebugPrint {
			ebitenutil.DebugPrint(screen, fmt.Sprintf("FPS: %.2f", fps))
		}
		if playing, frame, total := l.Playback(); playing {
			// 入力スクリプトを再生しているあいだは、右上に進み具合を出す（キーの操作は効かない）
			label := playbackLabel(frame, total)
			ebitenutil.DebugPrintAt(screen, label, appWidth-len(label)*charWidth-4, 0)
		}
		return
	}
	drawMenu(screen, l)
}

// playbackLabel ... 入力スクリプトを再生しているあいだ、画面の右上に出す文字
func playbackLabel(frame, total int) string {
	return fmt.Sprintf("SCRIPT %d/%d (Esc: menu)", frame, total)
}

// menuRows ... メニューの項目を並べられる行数
const menuRows = (appHeight-menuItemTop-menuMargin)/lineHeight - menuFooter

// menuCols ... 1行に書ける文字数
const menuCols = (appWidth - menuMargin*2) / charWidth

func drawMenu(screen *ebiten.Image, l *launcher.Launcher) {
	vector.FillRect(screen, 0, 0, appWidth, appHeight, menuBackground, false)

	v := l.View(menuRows)
	ebitenutil.DebugPrintAt(screen, truncateLeft(printable(v.Title), menuCols), menuMargin, menuMargin)
	ebitenutil.DebugPrintAt(screen, truncateRight(printable(v.Hint), menuCols), menuMargin, menuMargin+lineHeight)

	for i, label := range v.Items {
		y := menuItemTop + i*lineHeight
		prefix := "  "
		if i == v.Cursor {
			vector.FillRect(screen, menuMargin-4, float32(y), appWidth-(menuMargin-4)*2, lineHeight, menuCursor, false)
			prefix = "> "
		}
		ebitenutil.DebugPrintAt(screen, truncateRight(prefix+printable(label), menuCols), menuMargin, y)
	}
	if v.HasAbove {
		ebitenutil.DebugPrintAt(screen, "^", appWidth-menuMargin, menuItemTop)
	}
	if v.HasBelow {
		ebitenutil.DebugPrintAt(screen, "v", appWidth-menuMargin, menuItemTop+(menuRows-1)*lineHeight)
	}

	footerY := appHeight - menuMargin - lineHeight*menuFooter
	if v.Message != "" {
		ebitenutil.DebugPrintAt(screen, truncateRight("! "+printable(v.Message), menuCols), menuMargin, footerY)
	}
	help := "Up/Down: move  Enter/Click: select  Esc: back"
	if l.Running() {
		help = "Up/Down: move  Enter/Click: select  Esc: back / resume"
	}
	ebitenutil.DebugPrintAt(screen, help, menuMargin, footerY+lineHeight)
}

// printable ... DebugPrint のフォントに無い文字（ASCII 以外）を「?」にする
func printable(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 0x20 || r > 0x7e {
			b.WriteByte('?')
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// truncateRight ... n 文字を超えたら末尾を「...」にする
func truncateRight(s string, n int) string {
	if len(s) <= n {
		return s
	}
	if n <= 3 {
		return s[:n]
	}
	return s[:n-3] + "..."
}

// truncateLeft ... n 文字を超えたら先頭を「...」にする（パスの末尾を残すため）
func truncateLeft(s string, n int) string {
	if len(s) <= n {
		return s
	}
	if n <= 3 {
		return s[len(s)-n:]
	}
	return "..." + s[len(s)-(n-3):]
}

// Layout ... ebiten.Game の実装。論理的な画面の大きさは NES の解像度の appScale 倍で固定し、ウィンドウに合わせて拡大する
func (a *App) Layout(outsideWidth, outsideHeight int) (int, int) {
	return appWidth, appHeight
}
