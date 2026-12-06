package main

import (
	"fmt"
	"nes-go/pkg/domain"
	"nes-go/pkg/frontend"
	"nes-go/pkg/impl"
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

	if len(os.Args) < 2 {
		panic(fmt.Errorf("failed to start, rom is nil"))
	}

	romPath := os.Args[1]

	log.Info("rom: %v", romPath)

	bus := impl.NewBus()

	var cpu domain.CPU
	if FIRST_PC == 0 {
		cpu = impl.NewCPU(nil)
	} else {
		firstPC := uint16(FIRST_PC)
		cpu = impl.NewCPU(&firstPC)
	}

	ppu := impl.NewPPU2()

	// 音を鳴らすときは、音声の再生に合わせて AudioPlayer がエミュレータの速さを合わせる。鳴らせないときはフレームの時刻で合わせる
	var audioPlayer domain.AudioSink
	if ENABLE_AUDIO {
		p, err := frontend.NewAudioPlayer(AUDIO_SAMPLE_RATE)
		if err != nil {
			log.Warn("audio is disabled: %v", err)
		} else {
			audioPlayer = p
		}
	}

	renderer, err := frontend.NewRenderer(
		SCALE,
		"nes-go",
		ENABLE_DEBUG_PRINT,
		audioPlayer == nil,
	)
	if err != nil {
		return
	}

	nes := domain.NES{
		Bus:      bus,
		CPU:      cpu,
		PPU:      ppu,
		APU:      impl.NewAPU(),
		Pad1:     makePad1(),
		Pad2:     makePad2(),
		Renderer: renderer,
		Recorder: &domain.Recorder{},
	}
	if audioPlayer != nil {
		nes.AudioSink = audioPlayer
	}

	if err := nes.Setup(romPath); err != nil {
		panic(err)
	}

	if err := nes.Run(); err != nil {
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
