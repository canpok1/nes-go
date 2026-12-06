package domain

import (
	"fmt"
	"nes-go/pkg/log"
)

// NES ...
type NES struct {
	Bus      Bus
	CPU      CPU
	PPU      PPU
	APU      APU
	Pad1     Pad
	Pad2     Pad
	Renderer Renderer
	Recorder *Recorder

	// AudioSink ... 音の出力先。nil なら APU は音のサンプルを作らない
	AudioSink AudioSink

	ppuDelayCycle  int
	cpuBeforeCycle int
}

// Setup ... パス p の ROM を読んで部品をつなぐ
func (n *NES) Setup(p string) error {
	rom, err := FetchROM(p)
	if err != nil {
		return fmt.Errorf(": %w", err)
	}
	n.setup(rom)
	return nil
}

// SetupROM ... ROM の中身（iNES 形式のバイト列）から部品をつなぐ。ファイルを開けない環境（ブラウザ）で使う
func (n *NES) SetupROM(data []byte) error {
	rom, err := ParseROM(data)
	if err != nil {
		return fmt.Errorf(": %w", err)
	}
	n.setup(rom)
	return nil
}

func (n *NES) setup(rom *ROM) {
	vram := NewVRAM()

	n.Bus.Setup(rom, n.PPU, n.CPU, n.APU, vram, n.Pad1, n.Pad2)
	n.CPU.SetBus(n.Bus)
	n.PPU.SetBus(n.Bus)
	n.APU.SetBus(n.Bus)
	if n.AudioSink != nil {
		n.APU.SetAudioSink(n.AudioSink)
	}

	n.CPU.SetRecorder(n.Recorder)
	n.PPU.SetRecorder(n.Recorder)

	n.ppuDelayCycle = 7
}

// Run1Cycle ...
func (n *NES) Run1Cycle() error {
	// 毎命令呼ぶので defer を使わない（ブラウザの WebAssembly では defer の負担が大きいため）
	err := n.run1Cycle()
	// Recorder.String() は重いので、Debug のログを出すときだけ作る
	if log.IsEnabled(log.LevelDebug) {
		log.Debug("%s", n.Recorder.String())
	}
	return err
}

func (n *NES) run1Cycle() error {

	if n.ppuDelayCycle <= 0 {
		screen, err := n.PPU.Run(n.cpuBeforeCycle * 3)
		if err != nil {
			return fmt.Errorf(": %w", err)
		}

		if screen != nil {
			err = n.Renderer.Render(screen)
			if err != nil {
				return fmt.Errorf(": %w", err)
			}

			err = n.Pad1.Load()
			if err != nil {
				return fmt.Errorf(": %w", err)
			}

			err = n.Pad2.Load()
			if err != nil {
				return fmt.Errorf(": %w", err)
			}
		}
	} else {
		n.ppuDelayCycle = n.ppuDelayCycle - n.cpuBeforeCycle
	}

	// APU は CPU のクロックで進む。PPU と同じく、前の命令のサイクル数だけ進める
	n.APU.Run(n.cpuBeforeCycle)

	n.Recorder.Cycle = n.Recorder.Cycle + n.cpuBeforeCycle

	cycle, err := n.CPU.Run()
	if err != nil {
		return fmt.Errorf(": %w", err)
	}
	n.cpuBeforeCycle = cycle

	return nil
}

// Run ...
func (n *NES) Run() error {
	go func() {
		defer func() {
			log.Info("process end")
		}()
		for {
			if err := n.Run1Cycle(); err != nil {
				log.Warn("error occurred")
				log.Warn("%s", n.Recorder.String())
				log.Warn("%+v", err)
				panic(err)
			}
		}
	}()

	if err := n.Renderer.Run(); err != nil {
		return fmt.Errorf(": %w", err)
	}

	return nil
}
