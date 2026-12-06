package headless

import (
	"fmt"
	"nes-go/pkg/domain"
	"sync"
)

// PlaybackPad ... ふだんは手で操作するパッドの入力を返し、Play で渡した入力スクリプトを再生しているあいだはスクリプトの入力を返すパッド
// （domain.Pad の実装）。スクリプトを最後まで再生すると、手で操作するパッドに戻る。
//
// Load と IsPressed はエミュレータの goroutine から、Play・Stop・Progress はほかの goroutine（ウィンドウのゲームループ）から呼んでよい
type PlaybackPad struct {
	manual domain.Pad

	mu     sync.Mutex
	script *ScriptPad // 再生しているスクリプト。nil なら手で操作する
	total  int        // 再生しているスクリプトのフレーム数
	frame  int        // 再生しているスクリプトのフレーム（0 始まり。最初の Load の前は -1）
}

// NewPlaybackPad ... manual は手で操作するパッド
func NewPlaybackPad(manual domain.Pad) *PlaybackPad {
	return &PlaybackPad{manual: manual}
}

// Play ... 次の Load から script を再生する。再生中のスクリプトがあれば、最初から script に置き換える
func (p *PlaybackPad) Play(script *Script) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.script = NewScriptPad(script)
	p.total = script.TotalFrames()
	p.frame = -1
}

// Stop ... 再生をやめて、手で操作するパッドに戻る
func (p *PlaybackPad) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.script = nil
}

// Progress ... 再生しているか、再生中ならスクリプトの何フレーム目（1 始まり。まだ始まっていなければ 0）か、全体のフレーム数
func (p *PlaybackPad) Progress() (playing bool, frame int, total int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.script == nil {
		return false, 0, 0
	}
	return true, p.frame + 1, p.total
}

// Load ... 次のフレームの入力に進む。スクリプトの最後のフレームを過ぎたら、手で操作するパッドに戻る
func (p *PlaybackPad) Load() error {
	// 手で操作するパッドは再生中も読んでおく（再生が終わったフレームから、すぐに手の入力を返せるように）
	if err := p.manual.Load(); err != nil {
		return fmt.Errorf("failed to load manual pad: %w", err)
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.script == nil {
		return nil
	}
	p.frame++
	if p.frame >= p.total {
		p.script = nil
		return nil
	}
	if err := p.script.Load(); err != nil {
		return fmt.Errorf("failed to load script pad: %w", err)
	}
	return nil
}

// IsPressed ...
func (p *PlaybackPad) IsPressed(b domain.ButtonType) bool {
	p.mu.Lock()
	script := p.script
	p.mu.Unlock()
	if script != nil {
		return script.IsPressed(b)
	}
	return p.manual.IsPressed(b)
}
