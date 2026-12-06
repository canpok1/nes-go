// nes-headless は画面を出さずに ROM を動かし、入力スクリプトどおりにパッドを押して、指定したフレームの画面を PNG で、音を WAV で、画面と音を MP4 で、状態を JSON で保存する。
// 保存した状態から始めることもできる。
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
	video := flag.String("video", "", "画面と音を MP4（H.264・AAC）で保存するパス。ffmpeg が要る")
	videoScale := flag.Int("video-scale", 3, "-video の画面を何倍に拡大するか")
	loadState := flag.String("load-state", "", "電源を入れる代わりに、この状態のファイル（JSON）から始める。入力スクリプトは読み込んだ直後のフレームから効く")
	saveState := flag.String("save-state", "", "状態のファイル（JSON）の保存先。-save-frame のフレームを描き終えたところで保存する")
	saveFrame := flag.Int("save-frame", 0, "-save-state で保存するフレーム番号（0 なら最後のフレーム）")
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
			// 最後の入力が画面に出るまで1フレーム多く動かす（電源を入れたときは、スクリプトは2フレーム目から効く）
			*frames = script.TotalFrames() + 1
		}
	}
	if *frames <= 0 {
		return fmt.Errorf("failed to run, frames is not specified; frames: %v", *frames)
	}
	if *saveFrame != 0 && *saveState == "" {
		return errors.New("failed to run, save-frame is given without save-state")
	}
	if *saveFrame == 0 {
		*saveFrame = *frames
	}
	if *saveState != "" && (*saveFrame < 1 || *saveFrame > *frames) {
		return fmt.Errorf("failed to run, save-frame is out of range; save-frame: %v, frames: %v", *saveFrame, *frames)
	}

	shotSet, err := parseIntSet(*shots, 10)
	if err != nil {
		return fmt.Errorf("failed to parse shots: %w", err)
	}
	watchAddrs, err := parseIntList(*watch, 16)
	if err != nil {
		return fmt.Errorf("failed to parse watch: %w", err)
	}

	// 動画は ffmpeg が無いと作れないので、ROM を動かす前に起動して確かめる
	var videoWriter *headless.VideoWriter
	if *video != "" {
		videoWriter, err = headless.NewVideoWriter(*video, *videoScale, WAV_SAMPLE_RATE)
		if err != nil {
			return fmt.Errorf("failed to create video writer: %w", err)
		}
		defer func() {
			// 途中で失敗したときは、書きかけの動画で -video のパスを上書きせずに ffmpeg と一時ファイルを片付ける（正常に終わったときは下で Close 済みなので何もしない）
			_ = videoWriter.Abort()
		}()
	}

	bus := impl.NewBus()
	renderer := headless.NewRenderer(func(frame int, s *domain.Screen) error {
		if videoWriter != nil {
			if err := videoWriter.WriteFrame(s); err != nil {
				return fmt.Errorf("failed to write video frame: %w", err)
			}
		}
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
	var sinks audioSinks
	if wavSink != nil {
		sinks = append(sinks, wavSink)
	}
	if videoWriter != nil {
		sinks = append(sinks, videoWriter)
	}
	switch len(sinks) {
	case 0:
	case 1:
		nes.AudioSink = sinks[0]
	default:
		nes.AudioSink = sinks
	}
	if err := nes.Setup(romPath); err != nil {
		return fmt.Errorf("failed to setup: %w", err)
	}
	if *loadState != "" {
		data, err := os.ReadFile(*loadState)
		if err != nil {
			return fmt.Errorf("failed to read state: %w", err)
		}
		if err := nes.LoadState(data); err != nil {
			return fmt.Errorf("failed to load state; path: %v: %w", *loadState, err)
		}
		log.Info("state loaded: %v", *loadState)
	}

	start := time.Now()
	for renderer.Frame() < *frames {
		if err := nes.Run1Cycle(); err != nil {
			return fmt.Errorf("failed to run; frame: %v, last instruction: %v: %w", renderer.Frame(), nes.Recorder.String(), err)
		}
		if *saveState != "" && nes.AtFrameEnd() && renderer.Frame() == *saveFrame {
			if err := saveStateFile(&nes, *saveState); err != nil {
				return err
			}
			log.Info("frame %v: state saved: %v", *saveFrame, *saveState)
		}
	}
	elapsed := time.Since(start)
	log.Info("%v frames in %v (%.1f fps)", *frames, elapsed, float64(*frames)/elapsed.Seconds())

	if len(sinks) > 0 {
		nes.APU.FlushAudio()
	}
	if wavSink != nil {
		if err := wavSink.SaveWAV(*wav); err != nil {
			return fmt.Errorf("failed to save wav: %w", err)
		}
		log.Info("wav: %v (%v samples)", *wav, len(wavSink.Samples()))
	}
	if videoWriter != nil {
		if err := videoWriter.Close(); err != nil {
			return fmt.Errorf("failed to save video: %w", err)
		}
		log.Info("video: %v (%v frames)", *video, videoWriter.Frames())
	}
	return nil
}

// saveStateFile ... いまの状態を path に保存する
func saveStateFile(nes *domain.NES, path string) error {
	data, err := nes.SaveState()
	if err != nil {
		return fmt.Errorf("failed to save state: %w", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("failed to write state; path: %v: %w", path, err)
	}
	return nil
}

// audioSinks ... 音のサンプルを複数の AudioSink に配る（-wav と -video を同時に指定したとき）。サンプルレートは先頭のものを使う
type audioSinks []domain.AudioSink

func (a audioSinks) SampleRate() int {
	return a[0].SampleRate()
}

func (a audioSinks) Write(samples []float32) {
	for _, s := range a {
		s.Write(samples)
	}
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
