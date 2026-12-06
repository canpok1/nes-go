package headless_test

import (
	"fmt"
	"image/color"
	"io"
	"nes-go/pkg/domain"
	"nes-go/pkg/headless"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeFFmpegEnv ... この環境変数があるとき、テストのバイナリは TestFakeFFmpeg で ffmpeg の代わりに動く。値は失敗させ方（early-exit / encode / mux）か ok
const fakeFFmpegEnv = "NES_GO_FAKE_FFMPEG"

// TestFakeFFmpeg ... ffmpeg の代わり。映像の段階では標準入力のバイト数を、まとめる段階では入力ファイルの中身と大きさを、最後の引数のファイルに書く
func TestFakeFFmpeg(t *testing.T) {
	mode := os.Getenv(fakeFFmpegEnv)
	if mode == "" {
		return
	}
	args := os.Args
	for i, a := range args {
		if a == "--" {
			args = args[i+1:]
			break
		}
	}
	out := args[len(args)-1]
	joined := strings.Join(args, " ")

	var content string
	switch {
	case strings.Contains(joined, "-f rawvideo"):
		if mode == "early-exit" {
			// 入力を読まずに終わる（WriteFrame が書き込めなくなる）
			fmt.Fprint(os.Stderr, "fake early exit")
			os.Exit(1)
		}
		if mode == "encode" {
			fmt.Fprint(os.Stderr, "fake encode error")
			os.Exit(1)
		}
		n, _ := io.Copy(io.Discard, os.Stdin)
		content = fmt.Sprintf("args=%v\nbytes=%v\n", joined, n)
	default:
		if mode == "mux" {
			fmt.Fprint(os.Stderr, "fake mux error")
			os.Exit(1)
		}
		var inputs []string
		for i, a := range args {
			if a == "-i" {
				inputs = append(inputs, args[i+1])
			}
		}
		video, _ := os.ReadFile(inputs[0])
		audio, _ := os.Stat(inputs[1])
		content = fmt.Sprintf("args=%v\n%saudio=%v\n", joined, video, audio.Size())
	}
	if err := os.WriteFile(out, []byte(content), 0o644); err != nil {
		os.Exit(2)
	}
	os.Exit(0)
}

func fakeCommand(t *testing.T, mode string) []string {
	t.Helper()
	t.Setenv(fakeFFmpegEnv, mode)
	return []string{os.Args[0], "-test.run=^TestFakeFFmpeg$", "--"}
}

func newScreen() *domain.Screen {
	s := &domain.Screen{Images: make([][]color.RGBA, domain.ResolutionHeight)}
	for y := range s.Images {
		s.Images[y] = make([]color.RGBA, domain.ResolutionWidth)
	}
	return s
}

func TestVideoWriter(t *testing.T) {
	frameBytes := domain.ResolutionWidth * domain.ResolutionHeight * 4

	tests := []struct {
		name         string
		mode         string
		scale        int
		frames       int
		samples      int
		wantContains []string
		wantErr      string
	}{
		{
			name:   "when frames and samples are written, output has all frame bytes and audio",
			mode:   "ok",
			scale:  3,
			frames: 3, samples: 100,
			wantContains: []string{
				fmt.Sprintf("bytes=%v\n", 3*frameBytes),
				"scale=768:720:flags=neighbor",
				"-framerate 10738636/178683",
				fmt.Sprintf("audio=%v\n", 44+100*2),
				"-c:v copy -c:a aac",
			},
		},
		{
			name:   "when scale is 1, output keeps original size",
			mode:   "ok",
			scale:  1,
			frames: 1, samples: 0,
			wantContains: []string{"scale=256:240:flags=neighbor", fmt.Sprintf("bytes=%v\n", frameBytes)},
		},
		{name: "when encode fails, return error with ffmpeg message", mode: "encode", scale: 1, frames: 0, wantErr: "fake encode error"},
		{name: "when mux fails, return error with ffmpeg message", mode: "mux", scale: 1, frames: 1, wantErr: "fake mux error"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tmp := t.TempDir()
			t.Setenv("TMPDIR", tmp)
			out := filepath.Join(t.TempDir(), "out.mp4")

			v, err := headless.NewVideoWriterWithCommand(fakeCommand(t, test.mode), out, test.scale, 48000)
			if err != nil {
				t.Fatalf("failed to create video writer\nerr: %v", err)
			}
			for i := 0; i < test.frames; i++ {
				if err := v.WriteFrame(newScreen()); err != nil {
					t.Fatalf("failed to write frame\nerr: %v", err)
				}
			}
			v.Write(make([]float32, test.samples))
			err = v.Close()
			if cerr := v.Close(); cerr != nil {
				t.Errorf("second close must do nothing\nerr: %v", cerr)
			}

			if entries, _ := os.ReadDir(tmp); len(entries) != 0 {
				t.Errorf("temp files are left; entries: %v", entries)
			}
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Errorf("wrong error\nwant contains: %v\ngot: %v", test.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("failed to close\nerr: %v", err)
			}
			if v.Frames() != test.frames {
				t.Errorf("wrong frames\nwant: %v\ngot : %v", test.frames, v.Frames())
			}
			b, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("failed to read output\nerr: %v", err)
			}
			for _, want := range test.wantContains {
				if !strings.Contains(string(b), want) {
					t.Errorf("output does not contain %#v\noutput: %v", want, string(b))
				}
			}
		})
	}
}

func TestVideoWriterWriteFrameError(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	v, err := headless.NewVideoWriterWithCommand(fakeCommand(t, "early-exit"), filepath.Join(t.TempDir(), "out.mp4"), 1, 48000)
	if err != nil {
		t.Fatalf("failed to create video writer\nerr: %v", err)
	}
	defer func() { _ = v.Abort() }()

	// ffmpeg が終わってパイプが閉じるまで書き続ける（パイプのバッファに入るぶんは成功する）
	for i := 0; i < 100; i++ {
		if err = v.WriteFrame(newScreen()); err != nil {
			break
		}
	}
	want := "fake early exit"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("wrong error\nwant contains: %v\ngot: %v", want, err)
	}
}

func TestVideoWriterAbort(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	out := filepath.Join(t.TempDir(), "out.mp4")
	if err := os.WriteFile(out, []byte("old"), 0o644); err != nil {
		t.Fatalf("failed to write old output\nerr: %v", err)
	}
	v, err := headless.NewVideoWriterWithCommand(fakeCommand(t, "ok"), out, 1, 48000)
	if err != nil {
		t.Fatalf("failed to create video writer\nerr: %v", err)
	}
	if err := v.WriteFrame(newScreen()); err != nil {
		t.Fatalf("failed to write frame\nerr: %v", err)
	}

	tests := []struct {
		name string
		got  any
		want any
	}{
		{name: "when aborted, return nil", got: v.Abort(), want: nil},
		{name: "when closed after abort, return nil", got: v.Close(), want: nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.got != test.want {
				t.Errorf("wrong value\nwant: %v\ngot : %v", test.want, test.got)
			}
		})
	}
	if b, _ := os.ReadFile(out); string(b) != "old" {
		t.Errorf("output must not be overwritten; got: %v", string(b))
	}
	if entries, _ := os.ReadDir(tmp); len(entries) != 0 {
		t.Errorf("temp files are left; entries: %v", entries)
	}
}

func TestVideoWriterWriteFrameSizeError(t *testing.T) {
	tests := []struct {
		name    string
		screen  func() *domain.Screen
		wantErr string
	}{
		{
			name:    "when screen height is wrong, return error",
			screen:  func() *domain.Screen { s := newScreen(); s.Images = s.Images[:10]; return s },
			wantErr: "failed to write frame, screen height is wrong; height: 10",
		},
		{
			name:    "when screen width is wrong, return error",
			screen:  func() *domain.Screen { s := newScreen(); s.Images[5] = s.Images[5][:3]; return s },
			wantErr: "failed to write frame, screen width is wrong; y: 5, width: 3",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("TMPDIR", t.TempDir())
			v, err := headless.NewVideoWriterWithCommand(fakeCommand(t, "ok"), filepath.Join(t.TempDir(), "out.mp4"), 1, 48000)
			if err != nil {
				t.Fatalf("failed to create video writer\nerr: %v", err)
			}
			defer func() { _ = v.Abort() }()
			err = v.WriteFrame(test.screen())
			if err == nil || err.Error() != test.wantErr {
				t.Errorf("wrong error\nwant: %v\ngot : %v", test.wantErr, err)
			}
		})
	}
}

func TestNewVideoWriterError(t *testing.T) {
	tests := []struct {
		name    string
		create  func(t *testing.T) error
		wantErr string
	}{
		{
			name: "when ffmpeg is not in PATH, return error with install hint",
			create: func(t *testing.T) error {
				t.Setenv("PATH", t.TempDir())
				_, err := headless.NewVideoWriter(filepath.Join(t.TempDir(), "out.mp4"), 1, 48000)
				return err
			},
			wantErr: "failed to start video, ffmpeg is not found in PATH; install ffmpeg (macOS: brew install ffmpeg, Ubuntu: sudo apt install ffmpeg)",
		},
		{
			name: "when scale is 0, return error",
			create: func(t *testing.T) error {
				_, err := headless.NewVideoWriterWithCommand([]string{"ffmpeg"}, "out.mp4", 0, 48000)
				return err
			},
			wantErr: "failed to start video, scale must be 1 or more; scale: 0",
		},
		{
			name: "when command is empty, return error",
			create: func(t *testing.T) error {
				_, err := headless.NewVideoWriterWithCommand(nil, "out.mp4", 1, 48000)
				return err
			},
			wantErr: "failed to start video, command is empty",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.create(t)
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Errorf("wrong error\nwant contains: %v\ngot: %v", test.wantErr, err)
			}
		})
	}
}
