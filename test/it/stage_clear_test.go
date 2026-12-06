package it

import (
	"nes-go/pkg/domain"
	"nes-go/pkg/headless"
	"nes-go/pkg/impl"
	"nes-go/pkg/log"
	"os"
	"testing"
)

const (
	// STAGE_CLEAR_ROM_ENV は最初のステージのクリアを確かめる ROM のパスを渡す環境変数。
	// 市販ROMはリポジトリに入れないので、未設定ならテストを飛ばす（docs/ROMS.md）
	STAGE_CLEAR_ROM_ENV    = "NES_GO_STAGE_CLEAR_ROM"
	STAGE_CLEAR_SCRIPT     = "../scripts/mapper0-stage1-clear.txt"
	STAGE_CLEAR_STAGE_ADDR = 0x075C // 対象の ROM がステージ番号（0 始まり）を置く RAM のアドレス
)

func TestStageClear(t *testing.T) {
	romPath := os.Getenv(STAGE_CLEAR_ROM_ENV)
	if romPath == "" {
		t.Skipf("%v is not set", STAGE_CLEAR_ROM_ENV)
	}

	log.SetLogLevel(log.LevelWarn)

	f, err := os.Open(STAGE_CLEAR_SCRIPT)
	if err != nil {
		t.Fatalf("failed to open script\nerr: %v", err)
	}
	script, err := headless.ParseScript(f)
	_ = f.Close()
	if err != nil {
		t.Fatalf("failed to parse script\nerr: %v", err)
	}

	bus := impl.NewBus()
	renderer := headless.NewRenderer(nil)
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
	if err := nes.Setup(romPath); err != nil {
		t.Fatalf("failed to setup\nerr: %v", err)
	}

	frames := script.TotalFrames() + 1
	for renderer.Frame() < frames {
		if err := nes.Run1Cycle(); err != nil {
			t.Fatalf("failed to run\nframe: %v\nerr: %v", renderer.Frame(), err)
		}
	}

	// スクリプトの最後まで進めると、2つ目のステージ（ステージ番号 1）が始まっている
	got, err := bus.ReadByRecorder(STAGE_CLEAR_STAGE_ADDR)
	if err != nil {
		t.Fatalf("failed to read stage\nerr: %v", err)
	}
	if got != 1 {
		t.Errorf("wrong stage\ngot : %v\nwant: %v", got, 1)
	}
}
