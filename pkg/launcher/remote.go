package launcher

import (
	"context"
	"errors"
	"fmt"
	"image"
	"nes-go/pkg/domain"
	"nes-go/pkg/headless"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// Buttons ... コントローラーのボタンの組み合わせ（ビットごとに1つのボタン）
type Buttons uint8

const (
	ButtonA Buttons = 1 << iota
	ButtonB
	ButtonSelect
	ButtonStart
	ButtonUp
	ButtonDown
	ButtonLeft
	ButtonRight
)

// buttonBits ... domain のボタンと Buttons のビットの対応
var buttonBits = map[domain.ButtonType]Buttons{
	domain.ButtonTypeA:      ButtonA,
	domain.ButtonTypeB:      ButtonB,
	domain.ButtonTypeSelect: ButtonSelect,
	domain.ButtonTypeStart:  ButtonStart,
	domain.ButtonTypeUp:     ButtonUp,
	domain.ButtonTypeDown:   ButtonDown,
	domain.ButtonTypeLeft:   ButtonLeft,
	domain.ButtonTypeRight:  ButtonRight,
}

// buttonNames ... Buttons の名前（表示と MCP の引数に使う）。並びは表示の順
var buttonNames = []struct {
	b    Buttons
	name string
}{
	{ButtonUp, "UP"}, {ButtonDown, "DOWN"}, {ButtonLeft, "LEFT"}, {ButtonRight, "RIGHT"},
	{ButtonSelect, "SELECT"}, {ButtonStart, "START"}, {ButtonB, "B"}, {ButtonA, "A"},
}

// ParseButton ... ボタンの名前（A・B・SELECT・START・UP・DOWN・LEFT・RIGHT）を Buttons にする
func ParseButton(name string) (Buttons, error) {
	for _, n := range buttonNames {
		if n.name == name {
			return n.b, nil
		}
	}
	return 0, fmt.Errorf("unknown button; name: %v", name)
}

// Names ... 押しているボタンの名前を表示の順に並べる
func (b Buttons) Names() []string {
	names := []string{}
	for _, n := range buttonNames {
		if b&n.b != 0 {
			names = append(names, n.name)
		}
	}
	return names
}

// RemoteActiveDuration ... 最後に頼まれてからこの時間は、外から操作されている（Active）とみなす
const RemoteActiveDuration = 30 * time.Second

// remoteTimeout ... ゲームループに頼んだことが終わるのを待つ長さ。ゲームループが止まっているときに待ち続けないため
const remoteTimeout = 10 * time.Second

// ErrRemoteTimeout ... ゲームループが remoteTimeout のあいだに頼んだことを行わなかった
var ErrRemoteTimeout = errors.New("game loop did not respond")

// Remote ... ゲームループの外（MCP サーバーなど）から、人間がウィンドウを見てコントローラーやメニューでするのと同じ操作を頼む窓口。
// メソッドはどの goroutine から呼んでもよい。メニューにかかわる操作は Launcher.Update（ゲームループ）の中で順に行う
type Remote struct {
	l    *Launcher
	reqs chan func()

	buttons  atomic.Uint32 // 外から押しているボタン（Buttons）
	lastCall atomic.Int64  // 最後に頼まれた時刻（UnixNano）。0 なら一度も頼まれていない
	now      func() time.Time

	mu        sync.Mutex
	frames    uint64      // 描いたフレームの数（mu で守る）
	releaseAt uint64      // Press で押したボタンを、描いたフレームの数がこれになったら離す。0 なら離す予定は無い（mu で守る）
	screen    *image.RGBA // 最後に描いたフレーム。まだ無ければ nil（mu で守る）
}

func newRemote(l *Launcher) *Remote {
	return &Remote{l: l, reqs: make(chan func(), 16), now: time.Now}
}

// Remote ... 外から操作する窓口
func (l *Launcher) Remote() *Remote {
	return l.remote
}

// runRemote ... 頼まれていることを行う（Launcher.Update から呼ぶ）
func (r *Remote) runRemote() {
	for {
		select {
		case fn := <-r.reqs:
			fn()
		default:
			return
		}
	}
}

// do ... fn をゲームループで行い、終わるまで待つ
func (r *Remote) do(ctx context.Context, fn func(l *Launcher) error) error {
	r.touch()
	done := make(chan error, 1)
	timer := time.NewTimer(remoteTimeout)
	defer timer.Stop()
	select {
	case r.reqs <- func() { done <- fn(r.l) }:
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return ErrRemoteTimeout
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return ErrRemoteTimeout
	}
}

func (r *Remote) touch() {
	r.lastCall.Store(r.now().UnixNano())
}

// Active ... 最後に頼まれてから RemoteActiveDuration が経っていないか、外からボタンを押しているか
func (r *Remote) Active() bool {
	if r.Buttons() != 0 {
		return true
	}
	last := r.lastCall.Load()
	return last != 0 && r.now().Sub(time.Unix(0, last)) < RemoteActiveDuration
}

// Buttons ... 外から押しているボタン
func (r *Remote) Buttons() Buttons {
	return Buttons(r.buttons.Load())
}

// Hold ... b を押したままにする（0 なら全部離す）。キーボードで押しているボタンとは別に数え、どちらかが押していれば押していることになる
func (r *Remote) Hold(b Buttons) {
	r.touch()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.releaseAt = 0
	r.buttons.Store(uint32(b))
}

// Press ... b を frames フレームのあいだ押してから離す。ゲームが動いていない・一時停止しているときは押さずにエラーを返す
// （人間もメニューを開いたままゲームは操作できない）。押しているあいだにメニューが開かれても、離すのは同じ
func (r *Remote) Press(ctx context.Context, b Buttons, frames int) error {
	if frames < 1 {
		frames = 1
	}
	var releaseAt uint64
	if err := r.do(ctx, func(l *Launcher) error {
		if err := l.checkPlaying(); err != nil {
			return err
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		// 次に描くフレームのあとから frames フレームのあいだパッドが押されているよう、frames+1 フレーム描いたところで離す。
		// 離すのはフレームを描いたとき（frame）に行い、ゲームループの遅れでフレーム数がずれないようにする
		releaseAt = r.frames + uint64(frames) + 1
		r.releaseAt = releaseAt
		r.buttons.Store(uint32(b))
		return nil
	}); err != nil {
		return err
	}
	err := r.waitFrames(ctx, releaseAt)
	r.mu.Lock()
	if r.releaseAt == releaseAt {
		// 待つのをやめたとき（一時停止・キャンセル）も離す
		r.releaseAt = 0
		r.buttons.Store(0)
	}
	r.mu.Unlock()
	return err
}

// waitFrames ... 描いたフレームの数が n になるまで待つ。ゲームが一時停止しているあいだはフレームが進まないので、待つのをやめる
func (r *Remote) waitFrames(ctx context.Context, n uint64) error {
	ticker := time.NewTicker(2 * time.Millisecond)
	defer ticker.Stop()
	for {
		r.mu.Lock()
		frames := r.frames
		r.mu.Unlock()
		if frames >= n {
			return nil
		}
		if r.l.pausedFromRemote() {
			return errors.New("game is paused while pressing buttons")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// frame ... フレームを描いたときに呼ぶ（Machine の goroutine）
func (r *Remote) frame(s *domain.Screen) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.screen == nil {
		r.screen = image.NewRGBA(image.Rect(0, 0, domain.ResolutionWidth, domain.ResolutionHeight))
	}
	for y, line := range s.Images {
		for x, c := range line {
			r.screen.SetRGBA(x, y, c)
		}
	}
	r.frames++
	if r.releaseAt != 0 && r.frames >= r.releaseAt {
		r.releaseAt = 0
		r.buttons.Store(0)
	}
}

// Screenshot ... 最後に描いたゲームの画面の写し。まだ描いていなければ nil
func (r *Remote) Screenshot() *image.RGBA {
	r.touch()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.screen == nil {
		return nil
	}
	img := image.NewRGBA(r.screen.Rect)
	copy(img.Pix, r.screen.Pix)
	return img
}

// Status ... ウィンドウを見て分かること
type Status struct {
	Running      bool     // ROM を動かしている
	ROM          string   // 動かしている ROM のパス
	Paused       bool     // ゲームを一時停止している（メニューを開いている）
	MenuVisible  bool     // メニューを開いている
	MenuTitle    string   // メニューの見出し
	MenuItems    []string // メニューの項目
	MenuMessage  string   // メニューに出ているメッセージ
	ScriptActive bool     // 入力スクリプトを再生している
	ScriptFrame  int      // 再生しているスクリプトの何フレーム目か
	ScriptTotal  int      // 再生しているスクリプトのフレーム数
}

// Status ... いまの状態
func (r *Remote) Status(ctx context.Context) (Status, error) {
	var st Status
	err := r.do(ctx, func(l *Launcher) error {
		st = l.status()
		return nil
	})
	return st, err
}

func (l *Launcher) status() Status {
	st := Status{Running: l.session != nil, ROM: l.ROMPath(), MenuVisible: l.visible, MenuMessage: l.message}
	st.Paused = st.Running && l.visible
	if l.visible {
		p := l.top()
		st.MenuTitle = p.title
		for _, it := range p.items {
			st.MenuItems = append(st.MenuItems, it.label)
		}
	}
	st.ScriptActive, st.ScriptFrame, st.ScriptTotal = l.Playback()
	return st
}

// pausedFromRemote ... 一時停止しているか（どの goroutine から呼んでもよい）
func (l *Launcher) pausedFromRemote() bool {
	s := l.sessionRef.Load()
	if s == nil {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paused || s.stopped.Load()
}

// checkPlaying ... ゲームを動かしていて、一時停止していなければ nil
func (l *Launcher) checkPlaying() error {
	if l.session == nil {
		return errors.New("rom is not running")
	}
	if l.visible {
		return errors.New("game is paused (menu is open), resume first")
	}
	return nil
}

// errorWithMessage ... メニューにメッセージが出ていれば、それをエラーに付ける（人間が画面で見るのと同じ理由を返すため）
func (l *Launcher) errorWithMessage(err error) error {
	if err == nil || l.message == "" {
		return err
	}
	return fmt.Errorf("%v: %w", l.message, err)
}

// Pause ... メニューを開いてゲームを一時停止する（Esc を押したのと同じ）
func (r *Remote) Pause(ctx context.Context) error {
	return r.do(ctx, func(l *Launcher) error {
		if l.session == nil {
			return errors.New("rom is not running")
		}
		if !l.visible {
			l.showMenu()
		}
		return nil
	})
}

// Resume ... メニューを閉じてゲームに戻る（「ゲームに戻る」を選んだのと同じ）
func (r *Remote) Resume(ctx context.Context) error {
	return r.do(ctx, func(l *Launcher) error {
		if l.session == nil {
			return errors.New("rom is not running")
		}
		l.message = ""
		l.hideMenu()
		return nil
	})
}

// OpenROM ... path の ROM を最初から動かす（ROM を落としたり、メニューで選んだりしたのと同じ）
func (r *Remote) OpenROM(ctx context.Context, path string) error {
	return r.do(ctx, func(l *Launcher) error {
		return l.errorWithMessage(l.Open(path))
	})
}

// PowerCycle ... 動かしている ROM の電源を入れ直す
func (r *Remote) PowerCycle(ctx context.Context) error {
	return r.do(ctx, func(l *Launcher) error {
		if l.session == nil {
			return errors.New("rom is not running")
		}
		return l.errorWithMessage(l.reopen(nil))
	})
}

// ROMList ... メニューの「最近使った ROM」と「ROM のフォルダ」に出るもの
type ROMList struct {
	Recent    []string // 最近使った ROM のパス
	Folder    string   // ROM のフォルダ（設定していなければ空）
	FolderROM []string // ROM のフォルダの中の ROM のパス
}

// ListROMs ... 最近使った ROM と、ROM のフォルダの中の ROM
func (r *Remote) ListROMs(ctx context.Context) (ROMList, error) {
	var list ROMList
	if err := r.do(ctx, func(l *Launcher) error {
		list.Recent = append([]string{}, l.config.RecentROMs...)
		list.Folder = l.config.ROMDir
		return nil
	}); err != nil {
		return list, err
	}
	if list.Folder != "" {
		files, err := ListFiles(list.Folder, ROMExt)
		if err != nil {
			return list, err
		}
		for _, f := range files {
			list.FolderROM = append(list.FolderROM, f.Path)
		}
	}
	return list, nil
}

// PlayScript ... path の入力スクリプトを再生する。fromPowerOn なら電源を入れたところから、そうでなければゲームの続きで再生する
func (r *Remote) PlayScript(ctx context.Context, path string, fromPowerOn bool) error {
	script, err := LoadScript(path)
	if err != nil {
		return err
	}
	return r.do(ctx, func(l *Launcher) error {
		return l.errorWithMessage(l.PlayScript(script, fromPowerOn))
	})
}

// StopScript ... 入力スクリプトの再生をやめる
func (r *Remote) StopScript(ctx context.Context) error {
	return r.do(ctx, func(l *Launcher) error {
		if l.session == nil {
			return errors.New("rom is not running")
		}
		l.StopScript()
		return nil
	})
}

// SaveState ... 状態を保存し、書いたファイルのパスを返す（メニューの「状態を保存する」と同じ）。
// メニューを閉じていたときは、開いて保存してから閉じる
func (r *Remote) SaveState(ctx context.Context) (string, error) {
	var path string
	err := r.do(ctx, func(l *Launcher) error {
		if l.session == nil {
			return errors.New("rom is not running")
		}
		if l.opts.Browser != nil {
			return errors.New("save state by path is not available in browser")
		}
		wasVisible := l.visible
		if !wasVisible {
			l.showMenu()
			defer l.hideMenu()
		}
		var err error
		path, err = l.saveState()
		return l.errorWithMessage(err)
	})
	return path, err
}

// ListStates ... 動かしている ROM と同じフォルダの状態のファイル（メニューの「保存した状態を読み込む...」に出るもの）
func (r *Remote) ListStates(ctx context.Context) ([]string, error) {
	var dir string
	if err := r.do(ctx, func(l *Launcher) error {
		if l.session == nil {
			return errors.New("rom is not running")
		}
		dir = filepath.Dir(l.ROMPath())
		return nil
	}); err != nil {
		return nil, err
	}
	files, err := ListFiles(dir, StateExt)
	if err != nil {
		return nil, err
	}
	paths := []string{}
	for _, f := range files {
		paths = append(paths, f.Path)
	}
	return paths, nil
}

// LoadState ... path の状態を読み込んでゲームを続ける。scriptPath が空でなければ、読み込んだ直後から入力スクリプトを再生する
func (r *Remote) LoadState(ctx context.Context, path, scriptPath string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("failed to read state; path: %v: %w", path, err)
	}
	var script *headless.Script
	if scriptPath != "" {
		script, err = LoadScript(scriptPath)
		if err != nil {
			return err
		}
	}
	return r.do(ctx, func(l *Launcher) error {
		if l.session == nil {
			return errors.New("rom is not running")
		}
		wasVisible := l.visible
		if !wasVisible {
			// 状態はゲームを止めたところで読み込む（人間もメニューを開いて読み込む）
			l.showMenu()
		}
		if err := l.LoadState(filepath.Base(path), data, script); err != nil {
			if !wasVisible {
				l.hideMenu()
			}
			return l.errorWithMessage(err)
		}
		return nil
	})
}

// remotePad ... 手で操作するパッドに、外から押しているボタンを足したパッド（domain.Pad の実装）。どちらかが押していれば押している
type remotePad struct {
	manual domain.Pad
	remote *Remote
}

// Load ...
func (p *remotePad) Load() error {
	if err := p.manual.Load(); err != nil {
		return fmt.Errorf("failed to load manual pad: %w", err)
	}
	return nil
}

// IsPressed ...
func (p *remotePad) IsPressed(b domain.ButtonType) bool {
	return p.manual.IsPressed(b) || p.remote.Buttons()&buttonBits[b] != 0
}
