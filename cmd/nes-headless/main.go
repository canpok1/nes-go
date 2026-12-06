// nes-headless は画面を出さずに ROM を動かし、入力スクリプトどおりにパッドを押して、指定したフレームの画面を PNG で、音を WAV で保存する。
// 実 ROM での動作確認（CI や Xvfb の無い環境を含む）に使う
package main

import (
	"errors"
	"flag"
	"fmt"
	"nes-go/pkg/domain"
	"nes-go/pkg/headless"
	"nes-go/pkg/impl"
	"nes-go/pkg/log"
	"os"
	"path/filepath"
	"runtime/pprof"
	"strconv"
	"strings"
	"time"
)

// WAV_SAMPLE_RATE ... -wav で保存する WAV のサンプルレート
const WAV_SAMPLE_RATE = 48000

func main() {
	if err := run(); err != nil {
		log.Warn("%v", err)
		os.Exit(1)
	}
}

func run() error {
	frames := flag.Int("frames", 0, "実行するフレーム数（0 なら入力スクリプトの長さ + 1）")
	input := flag.String("input", "", "入力スクリプトのパス（書式は pkg/headless/script.go）")
	shots := flag.String("shots", "", "PNG を保存するフレーム番号（カンマ区切り）")
	shotEvery := flag.Int("shot-every", 0, "このフレーム数ごとに PNG を保存する（0 なら保存しない）")
	out := flag.String("out", ".", "PNG の保存先ディレクトリ")
	watch := flag.String("watch", "", "PNG を保存するときに値を表示する CPU のアドレス（16進、カンマ区切り。例: 0x0770,0x075F）")
	cpuprofile := flag.String("cpuprofile", "", "CPU プロファイルの出力先（性能の調査用）")
	wav := flag.String("wav", "", "音を WAV（48 kHz・16 ビット・モノラル）で保存するパス（省略すると音のサンプルを作らない）")
	flag.Parse()

	if *cpuprofile != "" {
		f, err := os.Create(*cpuprofile)
		if err != nil {
			return fmt.Errorf("failed to create cpu profile: %w", err)
		}
		defer func() { _ = f.Close() }()
		if err := pprof.StartCPUProfile(f); err != nil {
			return fmt.Errorf("failed to start cpu profile: %w", err)
		}
		defer pprof.StopCPUProfile()
	}

	log.SetOutput(os.Stdout)
	log.SetLogLevel(log.LevelInfo)

	if flag.NArg() < 1 {
		return errors.New("failed to run, rom path is not specified; usage: nes-headless [flags] <ROMファイルのパス>")
	}
	romPath := flag.Arg(0)

	var script *headless.Script
	if *input != "" {
		f, err := os.Open(*input)
		if err != nil {
			return fmt.Errorf("failed to open input script: %w", err)
		}
		script, err = headless.ParseScript(f)
		_ = f.Close()
		if err != nil {
			return fmt.Errorf("failed to parse input script; path: %v: %w", *input, err)
		}
		if *frames == 0 {
			// スクリプトは2フレーム目から効くので、最後の入力が画面に出るまで1フレーム多く動かす
			*frames = script.TotalFrames() + 1
		}
	}
	if *frames <= 0 {
		return fmt.Errorf("failed to run, frames is not specified; frames: %v", *frames)
	}

	shotSet, err := parseIntSet(*shots, 10)
	if err != nil {
		return fmt.Errorf("failed to parse shots: %w", err)
	}
	watchAddrs, err := parseIntList(*watch, 16)
	if err != nil {
		return fmt.Errorf("failed to parse watch: %w", err)
	}

	bus := impl.NewBus()
	renderer := headless.NewRenderer(func(frame int, s *domain.Screen) error {
		if !shotSet[frame] && (*shotEvery <= 0 || frame%*shotEvery != 0) {
			return nil
		}
		path := filepath.Join(*out, fmt.Sprintf("frame%06d.png", frame))
		if err := headless.SavePNG(path, s); err != nil {
			return fmt.Errorf("failed to save screenshot: %w", err)
		}
		values := make([]string, 0, len(watchAddrs))
		for _, a := range watchAddrs {
			v, err := bus.ReadByRecorder(domain.Address(a))
			if err != nil {
				return fmt.Errorf("failed to read watch address: %w", err)
			}
			values = append(values, fmt.Sprintf("%04X=%02X", a, v))
		}
		log.Info("frame %v: %v %v", frame, path, strings.Join(values, " "))
		return nil
	})

	var wavSink *headless.WAVSink
	if *wav != "" {
		wavSink = headless.NewWAVSink(WAV_SAMPLE_RATE)
	}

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
	if wavSink != nil {
		nes.AudioSink = wavSink
	}
	if err := nes.Setup(romPath); err != nil {
		return fmt.Errorf("failed to setup: %w", err)
	}

	start := time.Now()
	for renderer.Frame() < *frames {
		if err := nes.Run1Cycle(); err != nil {
			return fmt.Errorf("failed to run; frame: %v, last instruction: %v: %w", renderer.Frame(), nes.Recorder.String(), err)
		}
	}
	elapsed := time.Since(start)
	log.Info("%v frames in %v (%.1f fps)", *frames, elapsed, float64(*frames)/elapsed.Seconds())

	if wavSink != nil {
		nes.APU.FlushAudio()
		if err := wavSink.SaveWAV(*wav); err != nil {
			return fmt.Errorf("failed to save wav: %w", err)
		}
		log.Info("wav: %v (%v samples)", *wav, len(wavSink.Samples()))
	}
	return nil
}

func parseIntList(s string, base int) ([]int, error) {
	var list []int
	for _, f := range strings.Split(s, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if base == 16 {
			f = strings.TrimPrefix(strings.TrimPrefix(f, "0x"), "$")
		}
		v, err := strconv.ParseInt(f, base, 32)
		if err != nil {
			return nil, fmt.Errorf("failed to parse number; value: %#v: %w", f, err)
		}
		list = append(list, int(v))
	}
	return list, nil
}

func parseIntSet(s string, base int) (map[int]bool, error) {
	list, err := parseIntList(s, base)
	if err != nil {
		return nil, err
	}
	set := map[int]bool{}
	for _, v := range list {
		set[v] = true
	}
	return set, nil
}
