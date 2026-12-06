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

	// frameEnded ... フレームを描いたところで Run1Cycle を返したか。次の Run1Cycle は続き（パッドの読み込み・APU・CPU）から始める
	frameEnded bool
	// romHash ... 開いた ROM の SHA-256。状態のファイルが同じ ROM のものかを確かめる
	romHash [32]byte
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
	n.romHash = rom.Hash()

	n.Bus.Setup(rom, n.PPU, n.CPU, n.APU, vram, n.Pad1, n.Pad2)
	n.CPU.SetBus(n.Bus)
	n.PPU.SetBus(n.Bus)
	n.APU.SetBus(n.Bus)
	if n.AudioSink != nil {
		n.APU.SetAudioSink(n.AudioSink)
	}

	n.CPU.SetRecorder(n.Recorder)
	n.PPU.SetRecorder(n.Recorder)

	n.ppuDelayCycle = powerOnNESState().PPUDelayCycle
}

// Run1Cycle ... CPU を1命令ぶん進める（その前に、前の命令のサイクル数だけ PPU・APU を進める）。
// PPU が1フレームを描き終えたら、Renderer.Render を呼んだところで返す（AtFrameEnd が true になる）。
// 次の呼び出しはその続き（パッドの読み込み・APU・CPU）から始める。
// フレームの区切りで返すのは、そこで状態の保存・読み込み（SaveState・LoadState）や入力の出どころの切り替えをすると、
// 次のフレームの入力（Pad.Load）からそれが効くようにするため
func (n *NES) Run1Cycle() error {
	// 毎命令呼ぶので defer を使わない（ブラウザの WebAssembly では defer の負担が大きいため）
	ran, err := n.run1Cycle()
	// Recorder.String() は重いので、Debug のログを出すときだけ作る。フレームの区切りで返したときは命令を実行していないので出さない
	if ran && log.IsEnabled(log.LevelDebug) {
		log.Debug("%s", n.Recorder.String())
	}
	return err
}

// AtFrameEnd ... フレームを描き終えたところ（Renderer.Render の中か、Render を呼んだ Run1Cycle から返ったところ）か
func (n *NES) AtFrameEnd() bool {
	return n.frameEnded
}

// run1Cycle ... CPU の命令を実行したら true を返す（フレームの区切りで返したときは false）
func (n *NES) run1Cycle() (bool, error) {
	if n.frameEnded {
		n.frameEnded = false
		if err := n.loadPads(); err != nil {
			return false, err
		}
	} else if n.ppuDelayCycle <= 0 {
		screen, err := n.PPU.Run(n.cpuBeforeCycle * 3)
		if err != nil {
			return false, fmt.Errorf(": %w", err)
		}

		if screen != nil {
			// Render の中（フロントエンドがメニューで一時停止しているあいだなど）でも状態を保存・読み込みできるよう、先にフレームの区切りにする。
			// Render のあとは何もせずに返すので、Render の中で LoadState しても、続きは読み込んだ状態から始まる
			n.frameEnded = true
			if err := n.Renderer.Render(screen); err != nil {
				return false, fmt.Errorf(": %w", err)
			}
			return false, nil
		}
	} else {
		n.ppuDelayCycle = n.ppuDelayCycle - n.cpuBeforeCycle
	}

	// APU は CPU のクロックで進む。PPU と同じく、前の命令のサイクル数だけ進める
	n.APU.Run(n.cpuBeforeCycle)

	n.Recorder.Cycle = n.Recorder.Cycle + n.cpuBeforeCycle

	cycle, err := n.CPU.Run()
	if err != nil {
		return true, fmt.Errorf(": %w", err)
	}
	n.cpuBeforeCycle = cycle

	return true, nil
}

// loadPads ... パッドの状態を読み込む（1フレームに1回、フレームを描いた直後）
func (n *NES) loadPads() error {
	if err := n.Pad1.Load(); err != nil {
		return fmt.Errorf("failed to load pad1: %w", err)
	}
	if err := n.Pad2.Load(); err != nil {
		return fmt.Errorf("failed to load pad2: %w", err)
	}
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
