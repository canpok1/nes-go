package it

import (
	"nes-go/pkg/domain"
	"nes-go/pkg/headless"
	"nes-go/pkg/impl"
	"nes-go/pkg/launcher"
	"nes-go/pkg/log"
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

	l.Press(launcher.KeyBack)
	time.Sleep(50 * time.Millisecond)
	paused := frames.Load()
	time.Sleep(50 * time.Millisecond)
	if got := frames.Load(); got != paused {
		t.Errorf("wrong frames while menu is open\ngot : %v\nwant: %v", got, paused)
	}

	l.Press(launcher.KeyBack)
	waitFrame(paused + 10)
}
