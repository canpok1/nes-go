package launcher

import (
	"errors"
	"fmt"
	"io/fs"
	"nes-go/pkg/domain"
	"nes-go/pkg/headless"
	"nes-go/pkg/log"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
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
	ConfigPath string          // 設定を保存するファイル。空なら保存しない（Browser を使うときは見ない）
	HomeDir    string          // ファイルを探し始めるフォルダ（ほかに手がかりが無いとき）

	// Browser ... ブラウザ（ファイルをパスで開けない環境）で動かすときの設定。nil ならファイルをパスで開く
	Browser *BrowserOptions

	// Now ... いまの時刻（状態のファイルの名前に使う）。nil なら time.Now
	Now func() time.Time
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
	pad          *headless.PlaybackPad // 1P。手の操作（Options.Pad）と入力スクリプトの再生を切り替える
	config       *Config
	configBroken bool // 設定ファイルを読めなかった。直せるよう、上書きしない

	session    *session
	sessionRef atomic.Pointer[session] // session の写し。Remote がゲームループの外から一時停止しているかを見るため
	remote     *Remote
	visible    bool
	pages      []*page
	message    string
	quit       bool
	rows       int // 直近の View で見えていた行数（ページ送りの幅）

	screenWidth, screenHeight int // 画面（モニタ）の大きさ（SetScreenSize）。0 なら分からない

	pendingState *stateFile // ブラウザで、入力スクリプトのファイルを選んだら先に読み込む状態（stateChoicePage で選ぶ）
}

// New ... 設定を読み、最初のメニューを開いた状態の Launcher を作る
func New(opts Options) *Launcher {
	l := &Launcher{opts: opts, config: &Config{}, visible: true, rows: 1}
	if opts.Browser != nil {
		c, err := loadBrowserConfig(opts.Browser.Storage)
		if err != nil {
			// localStorage はユーザーが手で直せないので、壊れていたら空の設定で上書きする
			log.Warn("failed to load config, use empty config and overwrite it: %v", err)
		}
		l.config = c
	} else if opts.ConfigPath != "" {
		c, err := LoadConfig(opts.ConfigPath)
		if err != nil {
			log.Warn("failed to load config, use empty config and do not save it: %v", err)
			l.configBroken = true
		}
		l.config = c
	}
	l.remote = newRemote(l)
	l.pad = headless.NewPlaybackPad(&remotePad{manual: opts.Pad, remote: l.remote})
	l.resetMenu()
	return l
}

// Config ... いまの設定
func (l *Launcher) Config() Config {
	return *l.config
}

// Display ... いまの画面の設定（ウィンドウの大きさ・FPS の表示・フルスクリーン）。フロントエンドが毎フレーム見て画面に反映する
func (l *Launcher) Display() Display {
	return l.config.Display()
}

// ToggleFullscreen ... フルスクリーンを切り替えて保存する（ショートカットキー）。ブラウザでは何もしない
func (l *Launcher) ToggleFullscreen() {
	l.SetFullscreen(!l.config.Fullscreen)
}

// SetFullscreen ... フルスクリーンにするかを保存する（ショートカットキーや、OS の操作でフルスクリーンを抜けたとき）。ブラウザでは何もしない
func (l *Launcher) SetFullscreen(on bool) {
	if l.opts.Browser != nil || l.config.Fullscreen == on {
		return
	}
	l.config.Fullscreen = on
	l.saveConfig()
	if l.visible {
		// 設定の画面を開いていたら、オン・オフの表示を変える
		l.top().rebuild()
	}
}

// SetScreenSize ... 画面（モニタ）の大きさ。ウィンドウの大きさの一覧に、画面に収まるものだけを出すために使う。0 なら分からない（すべて出す）
func (l *Launcher) SetScreenSize(width, height int) {
	l.screenWidth, l.screenHeight = width, height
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

// QuitRequested ... メニューで「終了」を選んだか
func (l *Launcher) QuitRequested() bool {
	return l.quit
}

// Open ... romPath の ROM を最初から動かす。動かしている ROM があれば止めてから開く。
// 開けたらメニューを閉じ、最近使った ROM に入れる。再生していた入力スクリプトはやめる
func (l *Launcher) Open(romPath string) error {
	return l.open(romPath, nil)
}

// PlayScript ... 入力スクリプトを再生する。fromPowerOn なら ROM を最初から動かし直して、電源を入れた直後から再生する
// （cmd/nes-headless で再生したときと同じ入力になる）。そうでなければ、ゲームの続きの次のフレームから再生する。
// ROM を開き直せなかったときは、メニューに open のメッセージを出したままエラーを返す。
// 再生が終わると手の操作に戻る。メニューは閉じる
func (l *Launcher) PlayScript(script *headless.Script, fromPowerOn bool) error {
	if l.session == nil {
		return errors.New("failed to play script, rom is not running")
	}
	if fromPowerOn {
		return l.reopen(script)
	}
	l.pad.Play(script)
	l.message = ""
	l.hideMenu()
	return nil
}

// StopScript ... 入力スクリプトの再生をやめ、次のフレームから手の操作に戻る
func (l *Launcher) StopScript() {
	l.pad.Stop()
}

// Playback ... 入力スクリプトを再生しているか、再生中ならスクリプトの何フレーム目か（まだ始まっていなければ 0）と全体のフレーム数
func (l *Launcher) Playback() (playing bool, frame int, total int) {
	if l.session == nil {
		return false, 0, 0
	}
	return l.pad.Progress()
}

// reopen ... 動かしている ROM を最初から動かし直す。script が nil でなければ、電源を入れた直後から再生する
func (l *Launcher) reopen(script *headless.Script) error {
	if l.opts.Browser != nil {
		// ブラウザでは ROM の中身を覚えていない（保存できなかった）ことがあるので、読んだときの中身を使う
		// 中身を保存できず最近使った ROM から外した ROM を、一覧に戻さない
		return l.openData(l.session.romPath, l.session.romData, script, false)
	}
	return l.open(l.session.romPath, script)
}

// open ... romPath の ROM を最初から動かす。script が nil でなければ、電源を入れた直後から再生する
func (l *Launcher) open(romPath string, script *headless.Script) error {
	if l.opts.Browser != nil {
		data, err := l.opts.Browser.Storage.ReadFile(romPath)
		if err != nil {
			l.message = fmt.Sprintf("%v を開けませんでした: %v", filepath.Base(romPath), err)
			if errors.Is(err, fs.ErrNotExist) {
				l.config.RemoveRecent(romPath)
				l.saveConfig()
			}
			l.showMenu()
			return fmt.Errorf("failed to open rom; name: %v: %w", romPath, err)
		}
		return l.openData(romPath, data, script, true)
	}

	if abs, err := filepath.Abs(romPath); err == nil {
		romPath = abs
	}

	// 開けなかったときに動いている ROM へ戻れるよう、先に新しい ROM を読んでから前の ROM を止める
	s := newSession(romPath)
	m := l.opts.NewMachine(l.pad, &gatedRenderer{inner: l.opts.Renderer, s: s, remote: l.remote})
	if err := m.Setup(romPath); err != nil {
		l.message = fmt.Sprintf("%v を開けませんでした: %v", filepath.Base(romPath), err)
		if _, statErr := os.Stat(romPath); os.IsNotExist(statErr) {
			l.config.RemoveRecent(romPath)
			l.saveConfig()
		}
		l.showMenu()
		return fmt.Errorf("failed to open rom; path: %v: %w", romPath, err)
	}
	l.run(s, m, script, true)
	return nil
}

// openData ... ROM の中身 data を最初から動かす（ブラウザ）。addRecent なら name を最近使った ROM に入れる
func (l *Launcher) openData(name string, data []byte, script *headless.Script, addRecent bool) error {
	s := newSession(name)
	s.romData = data
	m := l.opts.NewMachine(l.pad, &gatedRenderer{inner: l.opts.Renderer, s: s, remote: l.remote})
	if err := m.SetupROM(data); err != nil {
		l.message = fmt.Sprintf("%v を開けませんでした: %v", filepath.Base(name), err)
		l.showMenu()
		return fmt.Errorf("failed to open rom; name: %v: %w", name, err)
	}
	l.run(s, m, script, addRecent)
	return nil
}

// run ... 前の ROM を止め、Setup の済んだ m を動かし始めて、メニューを閉じる。addRecent なら最近使った ROM に入れる
func (l *Launcher) run(s *session, m Machine, script *headless.Script, addRecent bool) {
	romPath := s.romPath
	l.stopSession()
	// パッドは前の ROM と共用なので、前の ROM を止めてから再生を切り替える
	l.pad.Reset(script)
	log.Info("rom: %v", romPath)
	s.start(m)
	l.session = s
	l.sessionRef.Store(s)

	if addRecent {
		l.config.AddRecent(romPath)
		l.saveConfig()
	}
	l.message = ""
	l.hideMenu()
}

// Close ... 動かしている ROM を止める（アプリを終えるときに呼ぶ）
func (l *Launcher) Close() {
	l.stopSession()
}

// Update ... ゲームループで毎フレーム呼ぶ。ROM がエラーで止まっていたら、メニューを開いてエラーを出す
func (l *Launcher) Update() {
	l.remote.runRemote()
	if l.session == nil {
		return
	}
	done, err := l.session.finished()
	if !done {
		return
	}
	name := filepath.Base(l.session.romPath)
	l.session = nil
	l.sessionRef.Store(nil)
	if err != nil {
		l.message = fmt.Sprintf("%v が止まりました: %v", name, err)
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
// フォルダなら ROM のフォルダにして中身を出し、.nes なら開く。どちらも無く、ゲーム中に .txt を落としたときは、
// 入力スクリプトの再生のしかたを選ぶ画面を、.json（状態のファイル）を落としたときは読み込み方を選ぶ画面を出す。
// .txt と .json を一緒に落としたときは、状態を読み込んでから入力スクリプトを再生する
func (l *Launcher) Drop(paths []string) {
	script, state := "", ""
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			l.message = fmt.Sprintf("%v を開けませんでした: %v", filepath.Base(p), err)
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
		if script == "" && hasExt(p, ScriptExt) {
			script = p
		}
		if state == "" && hasExt(p, StateExt) {
			state = p
		}
	}
	if script != "" && state != "" && l.session != nil {
		// 状態のファイルと入力スクリプトを一緒に落としたら、状態を読み込んでからスクリプトを再生する
		l.showMenu()
		data, err := os.ReadFile(state)
		if err != nil {
			l.message = fmt.Sprintf("%v を開けませんでした: %v", filepath.Base(state), err)
			return
		}
		l.loadStateAndPlay(filepath.Base(state), data, script)
		return
	}
	if script == "" && state != "" {
		if l.session == nil {
			l.message = fmt.Sprintf("状態のファイル（%v）を読み込む前に ROM を開いてください", filepath.Base(state))
			l.showMenu()
			return
		}
		l.showMenu()
		l.pickStateFile(state)
		return
	}
	if script != "" {
		if l.session == nil {
			l.message = fmt.Sprintf("入力スクリプト（%v）を再生する前に ROM を開いてください", filepath.Base(script))
			l.showMenu()
			return
		}
		l.showMenu()
		l.push(l.scriptFileChoicePage(script))
		return
	}
	if len(paths) > 0 {
		l.message = fmt.Sprintf("%v は開けません（%v ファイル・フォルダ・%v の入力スクリプト・%v の状態のファイルを落としてください）", filepath.Base(paths[0]), ROMExt, ScriptExt, StateExt)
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
		v.Hint = fmt.Sprintf("%v ファイルかフォルダを落とすか、下から選んでください", ROMExt)
		if l.opts.Browser != nil {
			v.Hint = fmt.Sprintf("%v ファイルをこのページに落とすか、下から選んでください", ROMExt)
		}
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
	// スクリプトのファイルを選ばずに戻ったら、先に読み込むはずだった状態は忘れる（あとで選んだスクリプトに付けない）
	l.pendingState = nil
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
	l.pendingState = nil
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
	l.pendingState = nil
	if l.session != nil {
		l.session.setPaused(false)
	}
}

func (l *Launcher) stopSession() {
	if l.session != nil {
		l.session.stop()
		l.session = nil
		l.sessionRef.Store(nil)
	}
}

func (l *Launcher) saveConfig() {
	if l.configBroken {
		return
	}
	if l.opts.Browser != nil {
		l.saveBrowserConfig()
		return
	}
	if l.opts.ConfigPath == "" {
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
			p.add("ゲームに戻る", l.hideMenu)
			p.add("電源を入れ直す（この ROM を最初から動かす）", func() { _ = l.reopen(nil) })
			if playing, frame, total := l.pad.Progress(); playing {
				p.add(fmt.Sprintf("入力スクリプトを止める（%v/%v）", frame, total), func() {
					l.StopScript()
					l.hideMenu()
				})
			}
			if l.opts.Browser != nil {
				p.add("入力スクリプトのファイルを選んで再生する...", func() { l.opts.Browser.PickFile(ScriptExt) })
			} else {
				p.add("入力スクリプトを再生する...", func() { l.push(l.scriptsPage(l.pickScriptFile)) })
			}
			p.add("状態を保存する", func() { _ = l.SaveState() })
			if l.opts.Browser != nil {
				p.add("状態のファイルを選んで読み込む...", func() { l.opts.Browser.PickFile(StateExt) })
			} else {
				p.add("保存した状態を読み込む...", func() { l.push(l.statesPage()) })
			}
		}
		if len(l.config.RecentROMs) > 0 {
			p.add("最近使った ROM", func() { l.push(l.recentPage()) })
		}
		if l.opts.Browser != nil {
			// ブラウザではフォルダをたどれず、アプリを終えることもない
			p.add("ROM ファイルを選んで開く...", func() { l.opts.Browser.PickFile(ROMExt) })
			p.add("設定...", func() { l.push(l.settingsPage()) })
			return
		}
		if l.config.ROMDir != "" {
			p.add("ROM のフォルダ: "+l.config.ROMDir, func() { l.push(l.folderPage()) })
		}
		p.add("フォルダをたどって選ぶ...", func() { l.push(l.browsePage(l.browseStart(), browseROM, nil)) })
		p.add("設定...", func() { l.push(l.settingsPage()) })
		p.add("終了", func() { l.quit = true })
	}}
}

// onOff ... 設定の画面に出すオン・オフ
func onOff(b bool) string {
	if b {
		return "オン"
	}
	return "オフ"
}

// scaleLabel ... ウィンドウの大きさの項目に出す文字（倍率と、そのときのウィンドウの大きさ）
func scaleLabel(scale float64) string {
	return fmt.Sprintf("%g 倍（%dx%d）", scale, int(float64(domain.ResolutionWidth)*scale), int(float64(domain.ResolutionHeight)*scale))
}

// settingsPage ... 画面の設定を変える画面。変えたらすぐに保存し、フロントエンドが次のフレームで反映する。
// ブラウザではウィンドウの大きさはページが決めるので、FPS の表示だけを出す
func (l *Launcher) settingsPage() *page {
	return &page{build: func(p *page) {
		p.title = "設定"
		d := l.Display()
		if l.opts.Browser == nil {
			p.add("ウィンドウの大きさ: "+scaleLabel(d.WindowScale), func() { l.push(l.windowScalePage()) })
			p.add("フルスクリーン: "+onOff(d.Fullscreen)+"（F11 でも切り替えられます）", func() {
				l.ToggleFullscreen()
			})
		}
		p.add("FPS の表示: "+onOff(d.ShowFPS), func() {
			show := !d.ShowFPS
			l.config.ShowFPS = &show
			l.saveConfig()
			l.top().rebuild()
		})
		p.add("戻る", l.back)
	}}
}

// screenMargin ... ウィンドウの大きさの一覧に出すとき、画面の高さから引いておく大きさ（タイトルバー・メニューバー・Dock・タスクバーのぶん）
const screenMargin = 120

// fitsScreen ... scale 倍のウィンドウが画面に収まるか。画面の大きさが分からなければ収まるとみなす
func (l *Launcher) fitsScreen(scale float64) bool {
	if l.screenWidth <= 0 || l.screenHeight <= 0 {
		return true
	}
	return float64(domain.ResolutionWidth)*scale <= float64(l.screenWidth) &&
		float64(domain.ResolutionHeight)*scale <= float64(l.screenHeight-screenMargin)
}

// windowScales ... ウィンドウの大きさの一覧に出す倍率。画面に収まらないものは出さない（いちばん小さいものと、いまの大きさは出す）
func (l *Launcher) windowScales() []float64 {
	current := l.Display().WindowScale
	var scales []float64
	for i, scale := range WindowScales {
		if i == 0 || scale == current || l.fitsScreen(scale) {
			scales = append(scales, scale)
		}
	}
	return scales
}

// windowScalePage ... ウィンドウの大きさを選ぶ画面
func (l *Launcher) windowScalePage() *page {
	p := &page{build: func(p *page) {
		p.title = "ウィンドウの大きさ"
		current := l.Display().WindowScale
		for _, scale := range l.windowScales() {
			label := scaleLabel(scale)
			if scale == current {
				label += "  ← いまの大きさ"
			}
			p.add(label, func() {
				l.config.WindowScale = scale
				l.saveConfig()
				l.back()
			})
		}
	}}
	// 最初はいまの大きさにカーソルを合わせる
	for i, scale := range l.windowScales() {
		if scale == l.Display().WindowScale {
			p.cursor = i
		}
	}
	return p
}

func (l *Launcher) recentPage() *page {
	return &page{build: func(p *page) {
		p.title = "最近使った ROM"
		for _, path := range l.config.RecentROMs {
			label := filepath.Base(path) + "  (" + filepath.Dir(path) + ")"
			if l.opts.Browser != nil {
				label = filepath.Base(path)
			}
			p.add(label, l.openAction(path))
		}
		if len(l.config.RecentROMs) == 0 {
			p.add("（なし）", nil)
		}
	}}
}

func (l *Launcher) folderPage() *page {
	return &page{build: func(p *page) {
		dir := l.config.ROMDir
		p.title = "ROM のフォルダ: " + dir
		p.add("[フォルダを変える...]", func() { l.push(l.browsePage(dir, browseROM, nil)) })
		files, err := ListFiles(dir, ROMExt)
		if err != nil {
			p.add(fmt.Sprintf("（読めません: %v）", err), nil)
			return
		}
		for _, f := range files {
			p.add(f.Name, l.openAction(f.Path))
		}
		if len(files) == 0 {
			p.add(fmt.Sprintf("（%v ファイルがありません）", ROMExt), nil)
		}
	}}
}

// browseKind ... フォルダをたどる画面で何を選ぶか
type browseKind int

const (
	browseROM    browseKind = iota // ROM を選んで開く。いま見ているフォルダを ROM のフォルダにもできる
	browseScript                   // 入力スクリプトを選ぶ
	browseState                    // 状態のファイルを選ぶ
)

// browsePage ... dir をたどる画面。入力スクリプトと状態のファイルは、選んだら pick に渡す（ROM は開く）
func (l *Launcher) browsePage(dir string, kind browseKind, pick func(path string)) *page {
	return &page{build: func(p *page) {
		p.title = dir
		ext := ROMExt
		switch kind {
		case browseScript:
			ext = ScriptExt
		case browseState:
			ext = StateExt
		default:
			p.add("[このフォルダを ROM のフォルダにする]", func() {
				l.setROMDir(dir)
				l.back()
				// 「ROM のフォルダ」の画面から来たときはその画面に、メインの画面から来たときは新しく出す ROM の一覧に移る
				if len(l.pages) > 1 {
					return
				}
				l.push(l.folderPage())
			})
		}
		if parent := filepath.Dir(dir); parent != dir {
			p.add("../", func() { l.replace(l.browsePage(parent, kind, pick)) })
		}
		ents, err := ListDir(dir, ext)
		if err != nil {
			p.add(fmt.Sprintf("（読めません: %v）", err), nil)
			return
		}
		for _, e := range ents {
			path := e.Path
			if e.IsDir {
				p.add(e.Name+"/", func() { l.replace(l.browsePage(path, kind, pick)) })
				continue
			}
			if kind != browseROM {
				p.add(e.Name, func() { pick(path) })
				continue
			}
			p.add(e.Name, l.openAction(path))
		}
	}}
}

// pickScriptFile ... 入力スクリプトを選んだら、再生のしかたを選ぶ画面を出す
func (l *Launcher) pickScriptFile(path string) {
	l.push(l.scriptFileChoicePage(path))
}

// scriptsPage ... 動かしている ROM と同じフォルダの入力スクリプトの一覧。選んだら pick に渡す
func (l *Launcher) scriptsPage(pick func(path string)) *page {
	return &page{build: func(p *page) {
		dir := filepath.Dir(l.ROMPath())
		p.title = "入力スクリプト: " + dir
		p.add("[フォルダをたどって選ぶ...]", func() { l.push(l.browsePage(dir, browseScript, pick)) })
		files, err := ListFiles(dir, ScriptExt)
		if err != nil {
			p.add(fmt.Sprintf("（読めません: %v）", err), nil)
			return
		}
		for _, f := range files {
			path := f.Path
			p.add(f.Name, func() { pick(path) })
		}
		if len(files) == 0 {
			p.add(fmt.Sprintf("（%v ファイルがありません）", ScriptExt), nil)
		}
	}}
}

// scriptFileChoicePage ... path の入力スクリプトの再生のしかたを選ぶ画面
func (l *Launcher) scriptFileChoicePage(path string) *page {
	return l.scriptChoicePage(filepath.Base(path), func() (*headless.Script, error) { return LoadScript(path) })
}

// scriptChoicePage ... 入力スクリプトを電源を入れた直後から再生するか、ゲームの続きから再生するかを選ぶ画面。
// load は画面を作り直すたびに呼ぶ（ファイルを直したら読み直す）
func (l *Launcher) scriptChoicePage(name string, load func() (*headless.Script, error)) *page {
	return &page{build: func(p *page) {
		script, err := load()
		if err != nil {
			p.title = name + " を読めません"
			p.add(fmt.Sprintf("（%v）", err), nil)
			p.add("キャンセル", l.back)
			return
		}
		p.title = fmt.Sprintf("%v を再生する（%v フレーム）", name, script.TotalFrames())
		play := func(fromPowerOn bool) func() {
			return func() {
				l.message = ""
				if err := l.PlayScript(script, fromPowerOn); err != nil {
					// ROM を開き直せなかったときは open が出したメッセージを残す
					if l.message == "" {
						l.message = fmt.Sprintf("%v を再生できませんでした: %v", name, err)
					}
					log.Warn("%v", err)
				}
			}
		}
		p.add("電源を入れたところから（ROM を最初から動かして再生）", play(true))
		p.add("いまから（ゲームの続きで再生）", play(false))
		p.add("キャンセル", l.back)
	}}
}
