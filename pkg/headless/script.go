package headless

import (
	"bufio"
	"fmt"
	"io"
	"nes-go/pkg/domain"
	"strconv"
	"strings"
)

// Step ... 入力スクリプトの1行。Frames フレームのあいだ Buttons を押し続ける
type Step struct {
	Frames  int
	Buttons []domain.ButtonType
}

// Script ... フレームごとのパッドの入力
type Script struct {
	Steps []Step
}

// ParseScript ... 入力スクリプトを読む
//
// 1行に「フレーム数 ボタン...」を書く。ボタンは A B SELECT START UP DOWN LEFT RIGHT（大文字小文字は問わない）。
// 何も押さないときはボタンの代わりに「-」を書く。「#」以降はコメント
//
//	120 -          # 120フレーム何もしない
//	2   START      # 2フレーム START を押す
//	60  RIGHT B    # 60フレーム右と B を押す
func ParseScript(r io.Reader) (*Script, error) {
	s := &Script{}
	sc := bufio.NewScanner(r)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := sc.Text()
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}

		frames, err := strconv.Atoi(fields[0])
		if err != nil || frames < 0 {
			return nil, fmt.Errorf("failed to parse script, frames is invalid; line: %v, value: %#v", lineNo, fields[0])
		}

		step := Step{Frames: frames}
		for _, f := range fields[1:] {
			if f == "-" {
				continue
			}
			b, ok := parseButton(f)
			if !ok {
				return nil, fmt.Errorf("failed to parse script, button is unknown; line: %v, value: %#v", lineNo, f)
			}
			step.Buttons = append(step.Buttons, b)
		}
		s.Steps = append(s.Steps, step)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("failed to read script: %w", err)
	}
	return s, nil
}

// TotalFrames ... スクリプト全体のフレーム数
func (s *Script) TotalFrames() int {
	total := 0
	for _, step := range s.Steps {
		total += step.Frames
	}
	return total
}

// ButtonsAt ... スクリプトの frame（0始まり）で押しているボタン。スクリプトの後ろは何も押さない
func (s *Script) ButtonsAt(frame int) []domain.ButtonType {
	for _, step := range s.Steps {
		if frame < step.Frames {
			return step.Buttons
		}
		frame -= step.Frames
	}
	return nil
}

func parseButton(s string) (domain.ButtonType, bool) {
	for _, b := range domain.ButtonList {
		if strings.EqualFold(string(b), s) {
			return b, true
		}
	}
	return "", false
}

// ScriptPad ... 入力スクリプトどおりにボタンを押すパッド（domain.Pad の実装）
//
// NES は各フレームを描いた直後に Load を呼び、次のフレームのぶんの入力を読む。
// そのため最初のフレームは何も押しておらず、スクリプトの0フレーム目は2フレーム目（Renderer.Frame() が 1 から 2 になる間）に効く
type ScriptPad struct {
	script  *Script
	frame   int
	pressed map[domain.ButtonType]bool
}

// NewScriptPad ... script が nil なら何も押さないパッドになる
func NewScriptPad(script *Script) *ScriptPad {
	if script == nil {
		script = &Script{}
	}
	return &ScriptPad{
		script:  script,
		frame:   -1,
		pressed: map[domain.ButtonType]bool{},
	}
}

// Load ... 次のフレームの入力に進む
func (p *ScriptPad) Load() error {
	p.frame++
	p.pressed = map[domain.ButtonType]bool{}
	for _, b := range p.script.ButtonsAt(p.frame) {
		p.pressed[b] = true
	}
	return nil
}

// IsPressed ...
func (p *ScriptPad) IsPressed(b domain.ButtonType) bool {
	return p.pressed[b]
}
