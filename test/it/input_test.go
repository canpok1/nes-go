package it

import (
	"nes-go/pkg/domain"
	"nes-go/pkg/headless"
	"nes-go/pkg/impl"
	"nes-go/pkg/log"
	"strings"
	"testing"
)

const (
	INPUT_ROM_PATH      = "../roms/input-test/input.nes"
	INPUT_BUTTONS_ADDR  = 0x0010 // 入力テスト ROM が直近の NMI で読んだボタンを書く RAM
	INPUT_HISTORY_ADDR  = 0x0011 // 一度でも押されたボタン
	INPUT_FIRST_CHECKED = 10     // ROM の初期化が終わり、NMI でボタンを読み始めてから確かめる
)

// inputBits は入力テスト ROM が RAM に書くボタンの並び（bit 7 から A B SELECT START UP DOWN LEFT RIGHT）
var inputBits = map[domain.ButtonType]byte{
	domain.ButtonTypeA:      0x80,
	domain.ButtonTypeB:      0x40,
	domain.ButtonTypeSelect: 0x20,
	domain.ButtonTypeStart:  0x10,
	domain.ButtonTypeUp:     0x08,
	domain.ButtonTypeDown:   0x04,
	domain.ButtonTypeLeft:   0x02,
	domain.ButtonTypeRight:  0x01,
}

// TestInput は、入力スクリプトで押したボタンが、コントローラの $4016 を通して CPU から読めることを確かめる
func TestInput(t *testing.T) {
	tests := []struct {
		name        string
		script      string
		wantHistory byte
	}{
		{
			name:        "when no button is pressed, read nothing",
			script:      "60 -\n",
			wantHistory: 0x00,
		},
		{
			name:        "when each button is pressed in turn, read it",
			script:      "20 -\n10 A\n10 B\n10 SELECT\n10 START\n10 UP\n10 DOWN\n10 LEFT\n10 RIGHT\n10 -\n",
			wantHistory: 0xFF,
		},
		{
			name:        "when buttons are pressed together, read all of them",
			script:      "20 -\n10 A B\n10 RIGHT B\n10 START SELECT UP DOWN\n10 -\n",
			wantHistory: 0xFD,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log.SetLogLevel(log.LevelWarn)

			script, err := headless.ParseScript(strings.NewReader(tt.script))
			if err != nil {
				t.Fatalf("failed to parse script\nerr: %v", err)
			}

			bus := impl.NewBus()
			read := func(addr domain.Address) byte {
				v, err := bus.ReadByRecorder(addr)
				if err != nil {
					t.Fatalf("failed to read\naddr: %#v\nerr: %v", addr, err)
				}
				return v
			}

			renderer := headless.NewRenderer(func(frame int, _ *domain.Screen) error {
				if frame < INPUT_FIRST_CHECKED {
					return nil
				}
				// f フレーム目を描いた直後に、パッドがスクリプトの f-1 フレーム目（0 始まり）に進む（headless.ScriptPad）。
				// そのフレームの VBlank の NMI で ROM がボタンを読んで RAM に書くので、f+1 フレーム目を描くときに見える
				var want byte
				for _, b := range script.ButtonsAt(frame - 2) {
					want |= inputBits[b]
				}
				if got := read(INPUT_BUTTONS_ADDR); got != want {
					t.Errorf("wrong buttons\nframe: %v\ngot : %#02x\nwant: %#02x", frame, got, want)
				}
				return nil
			})

			nes := domain.NES{
				Bus:      bus,
				CPU:      impl.NewCPU(nil),
				PPU:      impl.NewPPU2(),
				APU:      impl.NewAPU(),
				Pad1:     headless.NewScriptPad(script),
				Pad2:     headless.NewScriptPad(nil),
				Renderer: renderer,
				Recorder: &domain.Recorder{},
			}
			if err := nes.Setup(INPUT_ROM_PATH); err != nil {
				t.Fatalf("failed to setup\nerr: %v", err)
			}

			frames := script.TotalFrames() + 1
			for renderer.Frame() < frames {
				if err := nes.Run1Cycle(); err != nil {
					t.Fatalf("failed to run\nframe: %v\nerr: %v", renderer.Frame(), err)
				}
			}

			if got := read(INPUT_HISTORY_ADDR); got != tt.wantHistory {
				t.Errorf("wrong history\ngot : %#02x\nwant: %#02x", got, tt.wantHistory)
			}
		})
	}
}
