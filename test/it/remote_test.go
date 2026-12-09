package it

import (
	"context"
	"nes-go/pkg/domain"
	"nes-go/pkg/headless"
	"nes-go/pkg/impl"
	"nes-go/pkg/launcher"
	"nes-go/pkg/log"
	"sync"
	"testing"
	"time"
)

// TestRemotePressReachesROM は、外から（MCP から）押したボタンが本物の NES の $4016 を通して ROM に読まれ、
// 押したあとの画面を取り出せることを、入力テスト ROM で確かめる
func TestRemotePressReachesROM(t *testing.T) {
	tests := []struct {
		name        string
		buttons     launcher.Buttons
		wantHistory byte
	}{
		{name: "when A is pressed, rom reads A", buttons: launcher.ButtonA, wantHistory: inputBits[domain.ButtonTypeA]},
		{name: "when START and RIGHT are pressed, rom reads both", buttons: launcher.ButtonStart | launcher.ButtonRight, wantHistory: inputBits[domain.ButtonTypeStart] | inputBits[domain.ButtonTypeRight]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log.SetLogLevel(log.LevelWarn)

			var mu sync.Mutex
			var bus domain.Bus
			newMachine := func(pad1 domain.Pad, r domain.Renderer) launcher.Machine {
				mu.Lock()
				defer mu.Unlock()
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
				Renderer:   headless.NewRenderer(nil),
				Pad:        headless.NewScriptPad(nil),
			})
			defer l.Close()

			// ウィンドウのゲームループの代わりに Update を回す
			stop := make(chan struct{})
			done := make(chan struct{})
			go func() {
				defer close(done)
				for {
					select {
					case <-stop:
						return
					default:
						l.Update()
						time.Sleep(time.Millisecond)
					}
				}
			}()
			defer func() {
				close(stop)
				<-done
			}()

			r := l.Remote()
			ctx := context.Background()
			if err := r.OpenROM(ctx, INPUT_ROM_PATH); err != nil {
				t.Fatalf("failed to open\nerr: %v", err)
			}
			// ROM の初期化が終わるまで何も押さずに待つ（-race では遅いので長めに）
			deadline := time.Now().Add(20 * time.Second)
			for {
				if img := r.Screenshot(); img != nil {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("no frame is drawn")
				}
				time.Sleep(time.Millisecond)
			}
			// 何も押さないで 18 フレーム（約 0.3 秒）進めて待つ
			if err := r.Press(ctx, 0, 18); err != nil {
				t.Fatal(err)
			}

			if err := r.Press(ctx, tt.buttons, 5); err != nil {
				t.Fatalf("failed to press\nerr: %v", err)
			}
			// 離したあと、ROM が次の NMI で読むまで待ってから止めて RAM を見る
			if err := r.Press(ctx, 0, 6); err != nil {
				t.Fatal(err)
			}
			if err := r.Pause(ctx); err != nil {
				t.Fatal(err)
			}
			// 一時停止は次のフレームの区切りで効くので、NES が止まるまで少し待ってから RAM を読む
			time.Sleep(200 * time.Millisecond)
			mu.Lock()
			got, err := bus.ReadByRecorder(INPUT_HISTORY_ADDR)
			mu.Unlock()
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.wantHistory {
				t.Errorf("wrong history\ngot : %#02x\nwant: %#02x", got, tt.wantHistory)
			}
			img := r.Screenshot()
			if img == nil || img.Bounds().Dx() != domain.ResolutionWidth || img.Bounds().Dy() != domain.ResolutionHeight {
				t.Errorf("wrong screenshot\ngot: %v", img)
			}
		})
	}
}
