package headless

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"nes-go/pkg/domain"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
)

// videoFrameRate ... NTSC のフレームレートを ffmpeg の分数で表したもの。
// ドットクロック 5369318 Hz ÷ 1フレーム 89341.5 ドット（描画が有効なとき奇数フレームは 1 ドット短いので、2フレームの平均）≒ 60.0988 fps
const videoFrameRate = "10738636/178683"

// VideoWriter ... 画面と音を ffmpeg で MP4（H.264・AAC）に書き出す。
// 画面はフレームごとに ffmpeg へ流して映像だけの一時ファイルにし、音は WAVSink に溜めて、Close で両方を1つの MP4 にまとめる。
// domain.AudioSink を実装するので NES.AudioSink に渡せる
type VideoWriter struct {
	path    string
	command []string
	scale   int
	tmpDir  string
	audio   *WAVSink
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stderr  lockedBuffer
	buf     []byte
	frames  int
	waited  bool
	waitErr error
	closed  bool
}

// lockedBuffer ... exec が別の goroutine で ffmpeg の標準エラーを書き込むので、読み書きを排他する
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// NewVideoWriter ... path に書き出す VideoWriter を作り、映像の ffmpeg を起動する。
// ffmpeg は PATH から探す。scale は画面を何倍に拡大するか（1 以上。最近傍で拡大する）
func NewVideoWriter(path string, scale int, sampleRate int) (*VideoWriter, error) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, fmt.Errorf("failed to start video, ffmpeg is not found in PATH; install ffmpeg (macOS: brew install ffmpeg, Ubuntu: sudo apt install ffmpeg): %w", err)
	}
	return NewVideoWriterWithCommand([]string{ffmpeg}, path, scale, sampleRate)
}

// NewVideoWriterWithCommand ... ffmpeg の代わりに command（先頭が実行ファイル、残りは ffmpeg の引数の前に付ける引数）を使う。テスト用
func NewVideoWriterWithCommand(command []string, path string, scale int, sampleRate int) (*VideoWriter, error) {
	if len(command) == 0 {
		return nil, errors.New("failed to start video, command is empty")
	}
	if scale < 1 {
		return nil, fmt.Errorf("failed to start video, scale must be 1 or more; scale: %v", scale)
	}
	tmpDir, err := os.MkdirTemp("", "nes-go-video-")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp dir for video: %w", err)
	}
	v := &VideoWriter{
		path:    path,
		command: command,
		scale:   scale,
		tmpDir:  tmpDir,
		audio:   NewWAVSink(sampleRate),
		buf:     make([]byte, domain.ResolutionWidth*domain.ResolutionHeight*4),
	}

	v.cmd = v.ffmpeg(v.encodeArgs()...)
	v.cmd.Stderr = &v.stderr
	v.stdin, err = v.cmd.StdinPipe()
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, fmt.Errorf("failed to open stdin of ffmpeg: %w", err)
	}
	if err := v.cmd.Start(); err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, fmt.Errorf("failed to start ffmpeg; command: %v: %w", command[0], err)
	}
	return v, nil
}

func (v *VideoWriter) ffmpeg(args ...string) *exec.Cmd {
	all := append(append([]string{}, v.command[1:]...), args...)
	return exec.Command(v.command[0], all...)
}

func (v *VideoWriter) videoPath() string {
	return filepath.Join(v.tmpDir, "video.mp4")
}

func (v *VideoWriter) audioPath() string {
	return filepath.Join(v.tmpDir, "audio.wav")
}

// encodeArgs ... 標準入力の RGBA の生データを H.264 の映像だけの MP4 にする ffmpeg の引数
func (v *VideoWriter) encodeArgs() []string {
	w, h := domain.ResolutionWidth, domain.ResolutionHeight
	return []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "rawvideo", "-pix_fmt", "rgba",
		"-s", fmt.Sprintf("%dx%d", w, h),
		"-framerate", videoFrameRate,
		"-i", "-",
		"-vf", "scale=" + strconv.Itoa(w*v.scale) + ":" + strconv.Itoa(h*v.scale) + ":flags=neighbor",
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "18", "-pix_fmt", "yuv420p",
		v.videoPath(),
	}
}

// muxArgs ... 映像と音を1つの MP4 にまとめる ffmpeg の引数
func (v *VideoWriter) muxArgs() []string {
	return []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", v.videoPath(),
		"-i", v.audioPath(),
		"-c:v", "copy", "-c:a", "aac", "-b:a", "192k",
		"-movflags", "+faststart",
		v.path,
	}
}

// SampleRate ... 音のサンプルレート（domain.AudioSink）
func (v *VideoWriter) SampleRate() int {
	return v.audio.SampleRate()
}

// Write ... 音のサンプルを溜める（domain.AudioSink）
func (v *VideoWriter) Write(samples []float32) {
	v.audio.Write(samples)
}

// WriteFrame ... 1フレームの画面を ffmpeg へ流す
func (v *VideoWriter) WriteFrame(s *domain.Screen) error {
	if v.closed || v.waited {
		return errors.New("failed to write frame, video writer is already finished")
	}
	if len(s.Images) != domain.ResolutionHeight {
		return fmt.Errorf("failed to write frame, screen height is wrong; height: %v", len(s.Images))
	}
	i := 0
	for y, line := range s.Images {
		if len(line) != domain.ResolutionWidth {
			return fmt.Errorf("failed to write frame, screen width is wrong; y: %v, width: %v", y, len(line))
		}
		for _, c := range line {
			v.buf[i], v.buf[i+1], v.buf[i+2], v.buf[i+3] = c.R, c.G, c.B, 0xFF
			i += 4
		}
	}
	if _, err := v.stdin.Write(v.buf); err != nil {
		// ffmpeg が先に終わっている。終わるのを待ってから、ffmpeg が出したメッセージを添える
		werr := v.wait()
		return fmt.Errorf("failed to write frame to ffmpeg; frame: %v, ffmpeg: %v: %w", v.frames+1, v.stderr.String(), errors.Join(err, werr))
	}
	v.frames++
	return nil
}

// Frames ... これまでに流したフレーム数
func (v *VideoWriter) Frames() int {
	return v.frames
}

// wait ... 映像の ffmpeg の標準入力を閉じ、終わるのを待つ。2回目以降は1回目の結果を返す
func (v *VideoWriter) wait() error {
	if v.waited {
		return v.waitErr
	}
	v.waited = true
	cerr := v.stdin.Close()
	if errors.Is(cerr, os.ErrClosed) {
		cerr = nil
	}
	v.waitErr = errors.Join(cerr, v.cmd.Wait())
	return v.waitErr
}

// Close ... 映像の ffmpeg を終わらせ、溜めた音とまとめて path に書き出す。一時ファイルは消す。2回目以降は何もしない
func (v *VideoWriter) Close() (err error) {
	if v.closed {
		return nil
	}
	v.closed = true
	defer func() {
		if rerr := os.RemoveAll(v.tmpDir); rerr != nil && err == nil {
			err = fmt.Errorf("failed to remove temp dir for video; path: %v: %w", v.tmpDir, rerr)
		}
	}()

	if err := v.wait(); err != nil {
		return fmt.Errorf("failed to encode video; ffmpeg: %v: %w", v.stderr.String(), err)
	}
	if err := v.audio.SaveWAV(v.audioPath()); err != nil {
		return fmt.Errorf("failed to save audio for video: %w", err)
	}

	var stderr bytes.Buffer
	mux := v.ffmpeg(v.muxArgs()...)
	mux.Stderr = &stderr
	if err := mux.Run(); err != nil {
		return fmt.Errorf("failed to mux video and audio; ffmpeg: %v: %w", stderr.String(), err)
	}
	return nil
}

// Abort ... path に書き出さずに終わる。ffmpeg を止めて一時ファイルを消す。途中で失敗したときの片付けに使う。Close の後は何もしない
func (v *VideoWriter) Abort() error {
	if v.closed {
		return nil
	}
	v.closed = true
	if !v.waited && v.cmd.Process != nil {
		_ = v.cmd.Process.Kill()
	}
	_ = v.wait() // 止めたので失敗が返るが、片付けが目的なので無視する
	if err := os.RemoveAll(v.tmpDir); err != nil {
		return fmt.Errorf("failed to remove temp dir for video; path: %v: %w", v.tmpDir, err)
	}
	return nil
}
