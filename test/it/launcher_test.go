package it

import (
	"nes-go/pkg/domain"
	"nes-go/pkg/headless"
	"nes-go/pkg/impl"
	"nes-go/pkg/launcher"
	"nes-go/pkg/log"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestLauncherRunsNES は、Launcher が本物の NES を ROM を開いて動かし、メニューを開くと一時停止することを確かめる
func TestLauncherRunsNES(t *testing.T) {
	log.SetLogLevel(log.LevelWarn)

	var frames atomic.Int64
	renderer := headless.NewRenderer(func(frame int, _ *domain.Screen) error {
		frames.Store(int64(frame))
		return nil
	})
	newMachine := func(pad1 domain.Pad, r domain.Renderer) launcher.Machine {
		return &domain.NES{
			Bus:      impl.NewBus(),
			CPU:      impl.NewCPU(nil),
			PPU:      impl.NewPPU2(),
			APU:      impl.NewAPU(),
			Pad1:     pad1,
			Pad2:     headless.NewScriptPad(nil),
			Renderer: r,
			Recorder: &domain.Recorder{},
		}
	}
	l := launcher.New(launcher.Options{
		NewMachine: newMachine,
		Renderer:   renderer,
		Pad:        headless.NewScriptPad(nil),
	})
	defer l.Close()

	waitFrame := func(n int64) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for frames.Load() < n {
			if time.Now().After(deadline) {
				t.Fatalf("nes did not run\nframes: %v\nwant  : %v", frames.Load(), n)
			}
			time.Sleep(time.Millisecond)
		}
	}

	if err := l.Open(INPUT_ROM_PATH); err != nil {
		t.Fatalf("failed to open\nerr: %v", err)
	}
	waitFrame(10)

	// メニューを開くと、描いている途中のフレームを渡したところで止まる（-race では1フレームに時間がかかるので長めに待つ）
	opened := frames.Load()
	l.Press(launcher.KeyBack)
	time.Sleep(time.Second)
	paused := frames.Load()
	time.Sleep(300 * time.Millisecond)
	if got := frames.Load(); got != paused || got > opened+1 {
		t.Errorf("wrong frames while menu is open\ngot : %v (opened at %v, paused at %v)\nwant: at most %v and unchanged", got, opened, paused, opened+1)
	}

	l.Press(launcher.KeyBack)
	waitFrame(paused + 10)
}

// TestLauncherPlayScript は、Launcher で入力スクリプトを電源投入から再生すると、スクリプトのボタンが ROM から読め、
// 再生が終わると手で操作するパッドの入力に戻ることを、入力テスト ROM で確かめる
func TestLauncherPlayScript(t *testing.T) {
	tests := []struct {
		name        string
		manual      string // 手で操作するパッドの代わりの入力スクリプト
		script      string
		wantHistory byte // 一度でも押されたボタン
		wantLast    byte // 再生が終わったあとに押しているボタン
	}{
		{
			name:        "when script ends, buttons of manual pad are read",
			manual:      "1000000 B\n",
			script:      "20 -\n10 A\n10 RIGHT\n",
			wantHistory: 0x80 | 0x01 | 0x40,
			wantLast:    0x40,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log.SetLogLevel(log.LevelWarn)
			parse := func(s string) *headless.Script {
				script, err := headless.ParseScript(strings.NewReader(s))
				if err != nil {
					t.Fatal(err)
				}
				return script
			}

			var frames atomic.Int64
			renderer := headless.NewRenderer(func(frame int, _ *domain.Screen) error {
				frames.Store(int64(frame))
				return nil
			})
			var bus domain.Bus
			newMachine := func(pad1 domain.Pad, r domain.Renderer) launcher.Machine {
				bus = impl.NewBus()
				return &domain.NES{
					Bus:      bus,
					CPU:      impl.NewCPU(nil),
					PPU:      impl.NewPPU2(),
					APU:      impl.NewAPU(),
					Pad1:     pad1,
					Pad2:     headless.NewScriptPad(nil),
					Renderer: r,
					Recorder: &domain.Recorder{},
				}
			}
			l := launcher.New(launcher.Options{
				NewMachine: newMachine,
				Renderer:   renderer,
				Pad:        headless.NewScriptPad(parse(tt.manual)),
			})
			defer l.Close()

			if err := l.Open(INPUT_ROM_PATH); err != nil {
				t.Fatalf("failed to open\nerr: %v", err)
			}
			if err := l.PlayScript(parse(tt.script), true); err != nil {
				t.Fatalf("failed to play\nerr: %v", err)
			}

			deadline := time.Now().Add(10 * time.Second)
			for {
				playing, _, _ := l.Playback()
				if !playing {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("script did not end")
				}
				time.Sleep(time.Millisecond)
			}
			// 手の入力が ROM の RAM に届くまで数フレーム進めてから、一時停止して RAM を読む
			end := frames.Load()
			for frames.Load() < end+5 {
				if time.Now().After(deadline) {
					t.Fatalf("nes did not run")
				}
				time.Sleep(time.Millisecond)
			}
			// 一時停止したこと（フレームが増えなくなったこと）を確かめてから RAM を読む
			l.Press(launcher.KeyBack)
			for {
				before := frames.Load()
				time.Sleep(200 * time.Millisecond)
				if frames.Load() == before {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("nes did not pause")
				}
			}

			read := func(addr domain.Address) byte {
				v, err := bus.ReadByRecorder(addr)
				if err != nil {
					t.Fatalf("failed to read\naddr: %#v\nerr: %v", addr, err)
				}
				return v
			}
			if got := read(INPUT_HISTORY_ADDR); got != tt.wantHistory {
				t.Errorf("wrong history\ngot : %#02x\nwant: %#02x", got, tt.wantHistory)
			}
			if got := read(INPUT_BUTTONS_ADDR); got != tt.wantLast {
				t.Errorf("wrong buttons after script\ngot : %#02x\nwant: %#02x", got, tt.wantLast)
			}
		})
	}
}
