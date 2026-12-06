package launcher

import (
	"errors"
	"fmt"
	"nes-go/pkg/domain"
	"nes-go/pkg/log"
	"runtime/debug"
	"sync"
	"sync/atomic"
)

// Machine ... ROM を読んで1命令ずつ進めるもの。*domain.NES が満たす
type Machine interface {
	Setup(romPath string) error
	SetupROM(data []byte) error // ROM の中身から部品をつなぐ（ブラウザ）
	Run1Cycle() error
}

// MachineFactory ... pad1 と renderer をつないだ新しい Machine を作る。ROM を開くたびに呼ぶ
type MachineFactory func(pad1 domain.Pad, renderer domain.Renderer) Machine

// errStopped ... session を止めたときに Render が返す
var errStopped = errors.New("session is stopped")

// session ... 1つの ROM を動かしているあいだの状態。Machine を別の goroutine で回し、
// フレームの区切りで一時停止・停止できるようにする
type session struct {
	romPath string
	romData []byte // ブラウザで開いた ROM の中身（電源を入れ直すときに使う）。パスで開いたときは nil

	mu      sync.Mutex
	cond    *sync.Cond
	paused  bool
	stopped atomic.Bool

	done chan struct{}
	err  error // done が閉じたあとに読む。止めたのではなくエラーで終わったときのエラー
}

// gatedRenderer ... フレームを渡したあと、session が一時停止しているあいだ待つ Renderer
type gatedRenderer struct {
	inner domain.Renderer
	s     *session
}

// Run ... ゲームループはフロントエンドが持つので何もしない
func (r *gatedRenderer) Run() error {
	return nil
}

// Render ...
func (r *gatedRenderer) Render(screen *domain.Screen) error {
	if err := r.inner.Render(screen); err != nil {
		return fmt.Errorf("failed to render: %w", err)
	}
	return r.s.waitWhilePaused()
}

func newSession(romPath string) *session {
	s := &session{romPath: romPath, done: make(chan struct{})}
	s.cond = sync.NewCond(&s.mu)
	return s
}

// start ... Machine を別の goroutine で回し始める。止めるか、エラーで終わるまで回す
func (s *session) start(m Machine) {
	go func() {
		defer close(s.done)
		defer func() {
			// ROM によっては実装の足りないところで panic しうる。アプリごと落とさず、メニューにエラーを出す
			if r := recover(); r != nil {
				log.Warn("panic occurred: %v\n%s", r, debug.Stack())
				s.err = fmt.Errorf("panic occurred: %v", r)
			}
		}()
		for !s.stopped.Load() {
			if err := m.Run1Cycle(); err != nil {
				if !errors.Is(err, errStopped) {
					log.Warn("%+v", err)
					s.err = err
				}
				return
			}
		}
	}()
}

// waitWhilePaused ... 一時停止しているあいだ待つ。止められたら errStopped を返す
func (s *session) waitWhilePaused() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for s.paused && !s.stopped.Load() {
		s.cond.Wait()
	}
	if s.stopped.Load() {
		return errStopped
	}
	return nil
}

// setPaused ... 次のフレームの区切りから一時停止する（false なら再開する）
func (s *session) setPaused(paused bool) {
	s.mu.Lock()
	s.paused = paused
	s.cond.Broadcast()
	s.mu.Unlock()
}

// stop ... 回している goroutine を止め、終わるまで待つ
func (s *session) stop() {
	s.mu.Lock()
	s.stopped.Store(true)
	s.cond.Broadcast()
	s.mu.Unlock()
	<-s.done
}

// finished ... goroutine が終わっていれば true と、エラーで終わったときのエラーを返す
func (s *session) finished() (bool, error) {
	select {
	case <-s.done:
		return true, s.err
	default:
		return false, nil
	}
}
