package launcher

import (
	"fmt"
	"nes-go/pkg/domain"
	"nes-go/pkg/log"
	"os"
	"path/filepath"
)

// Key ... メニューの操作。フロントエンドがキーボードやマウスの入力をこれに直して渡す
type Key int

const (
	// KeyUp ... カーソルを1つ上へ
	KeyUp Key = iota
	// KeyDown ... カーソルを1つ下へ
	KeyDown
	// KeyPageUp ... カーソルを1画面ぶん上へ
	KeyPageUp
	// KeyPageDown ... カーソルを1画面ぶん下へ
	KeyPageDown
	// KeyEnter ... カーソルの項目を選ぶ
	KeyEnter
	// KeyBack ... ゲーム中ならメニューを開く。メニューでは1つ前の画面へ戻り、最初の画面ならゲームに戻る
	KeyBack
)

// Options ... Launcher の設定
type Options struct {
	NewMachine MachineFactory  // ROM を開くたびに Machine を作る
	Renderer   domain.Renderer // フレームの渡し先（フロントエンドの描画）
	Pad        domain.Pad      // 手で操作するパッド（1P）
	ConfigPath string          // 設定を保存するファイル。空なら保存しない
	HomeDir    string          // ファイルを探し始めるフォルダ（ほかに手がかりが無いとき）
}

// item ... メニューの1行
type item struct {
	label  string
	action func()
}

// page ... メニューの1画面。build で項目を作り直せるようにしておき、戻ってきたときに最新の状態にする
type page struct {
	title  string
	items  []item
	cursor int
	offset int
	build  func(p *page)
}

func (p *page) rebuild() {
	p.items = nil
	p.build(p)
	if p.cursor >= len(p.items) {
		p.cursor = len(p.items) - 1
	}
	if p.cursor < 0 {
		p.cursor = 0
	}
}

func (p *page) add(label string, action func()) {
	p.items = append(p.items, item{label: label, action: action})
}

// View ... フロントエンドが描くメニューの中身
type View struct {
	Title    string   // 画面の見出し
	Hint     string   // 見出しの下に出す説明
	Items    []string // 見えている範囲の項目
	Cursor   int      // Items の中のカーソルの位置
	HasAbove bool     // 上にまだ項目がある
	HasBelow bool     // 下にまだ項目がある
	Message  string   // 直前の操作の結果（エラーなど）
}

// Launcher ... ROM を選ぶメニューと、選んだ ROM を動かす Machine を受け持つ。
// メソッドはすべてフロントエンドのゲームループ（1つの goroutine）から呼ぶ
type Launcher struct {
	opts         Options
	config       *Config
	configBroken bool // 設定ファイルを読めなかった。直せるよう、上書きしない

	session *session
	visible bool
	pages   []*page
	message string
	quit    bool
	rows    int // 直近の View で見えていた行数（ページ送りの幅）
}

// New ... 設定を読み、最初のメニューを開いた状態の Launcher を作る
func New(opts Options) *Launcher {
	l := &Launcher{opts: opts, config: &Config{}, visible: true, rows: 1}
	if opts.ConfigPath != "" {
		c, err := LoadConfig(opts.ConfigPath)
		if err != nil {
			log.Warn("failed to load config, use empty config and do not save it: %v", err)
			l.configBroken = true
		}
		l.config = c
	}
	l.resetMenu()
	return l
}

// Config ... いまの設定
func (l *Launcher) Config() Config {
	return *l.config
}

// Running ... ROM を動かしているか
func (l *Launcher) Running() bool {
	return l.session != nil
}

// ROMPath ... 動かしている ROM のパス（動かしていなければ空）
func (l *Launcher) ROMPath() string {
	if l.session == nil {
		return ""
	}
	return l.session.romPath
}

// MenuVisible ... メニューを開いているか。ゲーム中にメニューを開いているあいだは、ゲームを一時停止している
func (l *Launcher) MenuVisible() bool {
	return l.visible
}

// QuitRequested ... メニューで「Quit」を選んだか
func (l *Launcher) QuitRequested() bool {
	return l.quit
}

// Open ... romPath の ROM を最初から動かす。動かしている ROM があれば止めてから開く。
// 開けたらメニューを閉じ、最近使った ROM に入れる
func (l *Launcher) Open(romPath string) error {
	if abs, err := filepath.Abs(romPath); err == nil {
		romPath = abs
	}

	// 開けなかったときに動いている ROM へ戻れるよう、先に新しい ROM を読んでから前の ROM を止める
	s := newSession(romPath)
	m := l.opts.NewMachine(l.opts.Pad, &gatedRenderer{inner: l.opts.Renderer, s: s})
	if err := m.Setup(romPath); err != nil {
		l.message = fmt.Sprintf("Failed to open %v: %v", filepath.Base(romPath), err)
		if _, statErr := os.Stat(romPath); os.IsNotExist(statErr) {
			l.config.RemoveRecent(romPath)
			l.saveConfig()
		}
		l.showMenu()
		return fmt.Errorf("failed to open rom; path: %v: %w", romPath, err)
	}
	l.stopSession()
	log.Info("rom: %v", romPath)
	s.start(m)
	l.session = s

	l.config.AddRecent(romPath)
	l.saveConfig()
	l.message = ""
	l.hideMenu()
	return nil
}

// Close ... 動かしている ROM を止める（アプリを終えるときに呼ぶ）
func (l *Launcher) Close() {
	l.stopSession()
}

// Update ... ゲームループで毎フレーム呼ぶ。ROM がエラーで止まっていたら、メニューを開いてエラーを出す
func (l *Launcher) Update() {
	if l.session == nil {
		return
	}
	done, err := l.session.finished()
	if !done {
		return
	}
	name := filepath.Base(l.session.romPath)
	l.session = nil
	if err != nil {
		l.message = fmt.Sprintf("%v stopped: %v", name, err)
	}
	l.showMenu()
}

// Press ... メニューの操作を1つ受け取る
func (l *Launcher) Press(k Key) {
	if !l.visible {
		if k == KeyBack && l.session != nil {
			l.showMenu()
		}
		return
	}

	p := l.top()
	switch k {
	case KeyUp:
		l.moveCursor(p, -1)
	case KeyDown:
		l.moveCursor(p, 1)
	case KeyPageUp:
		l.moveCursor(p, -l.rows)
	case KeyPageDown:
		l.moveCursor(p, l.rows)
	case KeyEnter:
		if p.cursor < len(p.items) && p.items[p.cursor].action != nil {
			l.message = ""
			p.items[p.cursor].action()
		}
	case KeyBack:
		l.back()
	}
}

// Point ... 見えている範囲の row 行目にカーソルを合わせる（マウスを重ねたとき）。範囲外なら何もしない
func (l *Launcher) Point(row int) {
	if !l.visible {
		return
	}
	p := l.top()
	i := p.offset + row
	if row < 0 || row >= l.rows || i >= len(p.items) {
		return
	}
	p.cursor = i
}

// Click ... 見えている範囲の row 行目を選ぶ（マウスでクリックしたとき）
func (l *Launcher) Click(row int) {
	if !l.visible {
		return
	}
	p := l.top()
	i := p.offset + row
	if row < 0 || row >= l.rows || i >= len(p.items) {
		return
	}
	p.cursor = i
	l.Press(KeyEnter)
}

// Drop ... ウィンドウにファイルやフォルダを落としたときに呼ぶ。
// フォルダなら ROM のフォルダにして中身を出し、.nes なら開く
func (l *Launcher) Drop(paths []string) {
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			l.message = fmt.Sprintf("Failed to open %v: %v", filepath.Base(p), err)
			l.showMenu()
			return
		}
		if st.IsDir() {
			l.setROMDir(p)
			l.showMenu()
			l.push(l.folderPage())
			return
		}
		if hasExt(p, ROMExt) {
			_ = l.Open(p)
			return
		}
	}
	if len(paths) > 0 {
		l.message = fmt.Sprintf("Unsupported file: %v (drop a %v file or a folder)", filepath.Base(paths[0]), ROMExt)
		l.showMenu()
	}
}

// View ... 見える行数を rows として、メニューの中身を返す
func (l *Launcher) View(rows int) View {
	if rows < 1 {
		rows = 1
	}
	l.rows = rows
	p := l.top()
	// カーソルが見える範囲に入るよう、表示を始める位置をずらす
	if p.cursor < p.offset {
		p.offset = p.cursor
	}
	if p.cursor >= p.offset+rows {
		p.offset = p.cursor - rows + 1
	}
	if maxOffset := len(p.items) - rows; p.offset > maxOffset {
		p.offset = maxOffset
	}
	if p.offset < 0 {
		p.offset = 0
	}
	end := p.offset + rows
	if end > len(p.items) {
		end = len(p.items)
	}

	v := View{
		Title:    p.title,
		Cursor:   p.cursor - p.offset,
		HasAbove: p.offset > 0,
		HasBelow: end < len(p.items),
		Message:  l.message,
	}
	for _, it := range p.items[p.offset:end] {
		v.Items = append(v.Items, it.label)
	}
	if len(l.pages) == 1 && l.session == nil {
		v.Hint = fmt.Sprintf("Drop a %v file (or a folder of ROMs) onto this window, or choose below.", ROMExt)
	}
	return v
}

func (l *Launcher) top() *page {
	return l.pages[len(l.pages)-1]
}

func (l *Launcher) moveCursor(p *page, d int) {
	if len(p.items) == 0 {
		return
	}
	p.cursor += d
	if p.cursor < 0 {
		p.cursor = 0
	}
	if p.cursor >= len(p.items) {
		p.cursor = len(p.items) - 1
	}
}

func (l *Launcher) push(p *page) {
	p.rebuild()
	l.pages = append(l.pages, p)
}

// replace ... いまの画面を p に置き換える（フォルダを移動したとき。戻るとフォルダを探す前の画面へ戻る）
func (l *Launcher) replace(p *page) {
	p.rebuild()
	l.pages[len(l.pages)-1] = p
}

func (l *Launcher) back() {
	if len(l.pages) > 1 {
		l.pages = l.pages[:len(l.pages)-1]
		l.top().rebuild()
		return
	}
	if l.session != nil {
		l.hideMenu()
	}
}

func (l *Launcher) resetMenu() {
	l.pages = nil
	l.push(l.mainPage())
}

func (l *Launcher) showMenu() {
	if !l.visible {
		l.resetMenu()
	} else {
		l.top().rebuild()
	}
	l.visible = true
	if l.session != nil {
		l.session.setPaused(true)
	}
}

func (l *Launcher) hideMenu() {
	l.visible = false
	if l.session != nil {
		l.session.setPaused(false)
	}
}

func (l *Launcher) stopSession() {
	if l.session != nil {
		l.session.stop()
		l.session = nil
	}
}

func (l *Launcher) saveConfig() {
	if l.opts.ConfigPath == "" || l.configBroken {
		return
	}
	if err := l.config.Save(l.opts.ConfigPath); err != nil {
		log.Warn("failed to save config: %v", err)
	}
}

func (l *Launcher) setROMDir(dir string) {
	l.config.ROMDir = dir
	l.saveConfig()
}

// browseStart ... ファイルを探し始めるフォルダ
func (l *Launcher) browseStart() string {
	if l.session != nil {
		return filepath.Dir(l.session.romPath)
	}
	if l.config.ROMDir != "" {
		return l.config.ROMDir
	}
	if len(l.config.RecentROMs) > 0 {
		return filepath.Dir(l.config.RecentROMs[0])
	}
	if l.opts.HomeDir != "" {
		return l.opts.HomeDir
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return string(filepath.Separator)
}

// openAction ... ROM を開く項目の動作
func (l *Launcher) openAction(path string) func() {
	return func() {
		_ = l.Open(path)
	}
}

func (l *Launcher) mainPage() *page {
	return &page{build: func(p *page) {
		p.title = "nes-go"
		if l.session != nil {
			p.title = "nes-go - " + filepath.Base(l.session.romPath)
			p.add("Resume", l.hideMenu)
			p.add("Power cycle (restart this ROM)", l.openAction(l.session.romPath))
		}
		if len(l.config.RecentROMs) > 0 {
			p.add("Recent ROMs", func() { l.push(l.recentPage()) })
		}
		if l.config.ROMDir != "" {
			p.add("ROM folder: "+l.config.ROMDir, func() { l.push(l.folderPage()) })
		}
		p.add("Browse files...", func() { l.push(l.browsePage(l.browseStart())) })
		p.add("Quit", func() { l.quit = true })
	}}
}

func (l *Launcher) recentPage() *page {
	return &page{build: func(p *page) {
		p.title = "Recent ROMs"
		for _, path := range l.config.RecentROMs {
			p.add(filepath.Base(path)+"  ("+filepath.Dir(path)+")", l.openAction(path))
		}
		if len(l.config.RecentROMs) == 0 {
			p.add("(none)", nil)
		}
	}}
}

func (l *Launcher) folderPage() *page {
	return &page{build: func(p *page) {
		dir := l.config.ROMDir
		p.title = "ROM folder: " + dir
		p.add("[Change folder...]", func() { l.push(l.browsePage(dir)) })
		files, err := ListFiles(dir, ROMExt)
		if err != nil {
			p.add(fmt.Sprintf("(cannot read: %v)", err), nil)
			return
		}
		for _, f := range files {
			p.add(f.Name, l.openAction(f.Path))
		}
		if len(files) == 0 {
			p.add(fmt.Sprintf("(no %v files)", ROMExt), nil)
		}
	}}
}

func (l *Launcher) browsePage(dir string) *page {
	return &page{build: func(p *page) {
		p.title = dir
		p.add("[Use this folder as the ROM folder]", func() {
			l.setROMDir(dir)
			l.back()
			// 「ROM folder」の画面から来たときはその画面に、メインの画面から来たときは新しく出す ROM の一覧に移る
			if len(l.pages) > 1 {
				return
			}
			l.push(l.folderPage())
		})
		if parent := filepath.Dir(dir); parent != dir {
			p.add("../", func() { l.replace(l.browsePage(parent)) })
		}
		ents, err := ListDir(dir, ROMExt)
		if err != nil {
			p.add(fmt.Sprintf("(cannot read: %v)", err), nil)
			return
		}
		for _, e := range ents {
			if e.IsDir {
				path := e.Path
				p.add(e.Name+"/", func() { l.replace(l.browsePage(path)) })
				continue
			}
			p.add(e.Name, l.openAction(e.Path))
		}
	}}
}
