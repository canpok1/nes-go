package main

import (
	"flag"
	"nes-go/pkg/domain"
	"nes-go/pkg/frontend"
	"nes-go/pkg/impl"
	"nes-go/pkg/launcher"
	"nes-go/pkg/log"
	"os"

	"github.com/hajimehoshi/ebiten/v2"
)

const (
	LOGLEVEL           = log.LevelInfo
	SCALE              = 2.5
	ENABLE_DEBUG_PRINT = true
	ENABLE_FUNC_NAME   = false
	FIRST_PC           = 0x0000
	ENABLE_AUDIO       = true  // false なら音を鳴らさず、フレームの時刻で速さを合わせる（オーディオデバイスが無い環境では false にする）
	AUDIO_SAMPLE_RATE  = 48000 // 音のサンプルレート（Hz）
)

func main() {
	mcpAddr := flag.String("mcp", "", "AI（Claude など）が MCP で操作できるようにする。待ち受けるアドレス（localhost だけ。例: localhost:8765）")
	flag.Parse()

	log.SetOutput(os.Stdout)
	log.SetLogLevel(LOGLEVEL)
	log.SetEnableFuncName(ENABLE_FUNC_NAME)

	log.Debug("========================================")
	log.Debug("program start")
	log.Debug("========================================")

	defer func() {
		log.Debug("========================================")
		log.Debug("program end")
		log.Debug("========================================")
	}()

	// 音を鳴らすときは、音声の再生に合わせて AudioPlayer がエミュレータの速さを合わせる。鳴らせないときはフレームの時刻で合わせる。
	// audio.Context はプロセスに1つしか作れないので、ROM を開き直しても同じ AudioPlayer を使う
	var audioPlayer domain.AudioSink
	if ENABLE_AUDIO {
		p, err := frontend.NewAudioPlayer(AUDIO_SAMPLE_RATE)
		if err != nil {
			log.Warn("audio is disabled: %v", err)
		} else {
			audioPlayer = p
		}
	}

	app := frontend.NewApp(
		SCALE,
		"nes-go",
		ENABLE_DEBUG_PRINT,
		audioPlayer == nil,
	)

	pad2 := makePad2()
	newMachine := func(pad1 domain.Pad, renderer domain.Renderer) launcher.Machine {
		var cpu domain.CPU
		if FIRST_PC == 0 {
			cpu = impl.NewCPU(nil)
		} else {
			firstPC := uint16(FIRST_PC)
			cpu = impl.NewCPU(&firstPC)
		}
		nes := &domain.NES{
			Bus:      impl.NewBus(),
			CPU:      cpu,
			PPU:      impl.NewPPU2(),
			APU:      impl.NewAPU(),
			Pad1:     pad1,
			Pad2:     pad2,
			Renderer: renderer,
			Recorder: &domain.Recorder{},
		}
		if audioPlayer != nil {
			nes.AudioSink = audioPlayer
		}
		return nes
	}

	opts := launcher.Options{
		NewMachine: newMachine,
		Renderer:   app.Renderer(),
		Pad:        app.TouchPad(makePad1()),
	}
	// 設定の置き場所と ROM の開き方は、デスクトップとブラウザで違う（platform_*.go）
	setupPlatform(app, &opts)
	l := launcher.New(opts)

	// ROM を指定して起動したときは、すぐに動かす。指定が無ければ（または開けなければ）メニューから選ぶ
	if flag.NArg() > 1 {
		// flag はROM のパスより後ろのフラグを読まないので、気づけるように知らせる
		log.Warn("ignored arguments after the rom path, flags must come before it; args: %v", flag.Args()[1:])
	}
	if flag.NArg() >= 1 {
		if err := l.Open(flag.Arg(0)); err != nil {
			log.Warn("%v", err)
		}
	}

	if *mcpAddr != "" {
		if err := startMCP(*mcpAddr, l.Remote()); err != nil {
			panic(err)
		}
	}

	if err := app.Run(l); err != nil {
		panic(err)
	}
}

func makePad1() domain.Pad {
	return frontend.NewPad(map[domain.ButtonType]ebiten.Key{
		domain.ButtonTypeA:      ebiten.KeyA,
		domain.ButtonTypeB:      ebiten.KeyB,
		domain.ButtonTypeSelect: ebiten.KeyShift,
		domain.ButtonTypeStart:  ebiten.KeySpace,
		domain.ButtonTypeUp:     ebiten.KeyArrowUp,
		domain.ButtonTypeDown:   ebiten.KeyArrowDown,
		domain.ButtonTypeLeft:   ebiten.KeyArrowLeft,
		domain.ButtonTypeRight:  ebiten.KeyArrowRight,
	})
}

func makePad2() domain.Pad {
	return frontend.NewPad(map[domain.ButtonType]ebiten.Key{})
}
