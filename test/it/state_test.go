package it

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"nes-go/pkg/domain"
	"nes-go/pkg/headless"
	"nes-go/pkg/impl"
	"nes-go/pkg/log"
	"strings"
	"testing"
)

// stateMachine は状態の保存・読み込みのテストに使う NES。1P のパッドは入力スクリプトを途中から差し替えられる PlaybackPad
type stateMachine struct {
	nes      *domain.NES
	bus      domain.Bus
	pad      *headless.PlaybackPad
	renderer *headless.Renderer
	trace    []string              // フレームごとの画面と RAM のハッシュ
	onFrame  func(frame int) error // nil でなければ、フレームを描くたびに Render の中で呼ぶ
}

func newStateMachine(t *testing.T, romPath string) *stateMachine {
	t.Helper()
	m := &stateMachine{bus: impl.NewBus(), pad: headless.NewPlaybackPad(headless.NewScriptPad(nil))}
	m.renderer = headless.NewRenderer(func(frame int, s *domain.Screen) error {
		if m.onFrame != nil {
			if err := m.onFrame(frame); err != nil {
				return err
			}
		}
		h := sha256.New()
		for _, line := range s.Images {
			for _, c := range line {
				h.Write([]byte{c.R, c.G, c.B})
			}
		}
		for a := domain.Address(0); a < 0x0800; a++ {
			v, err := m.bus.ReadByRecorder(a)
			if err != nil {
				return fmt.Errorf("failed to read ram: %w", err)
			}
			h.Write([]byte{v})
		}
		m.trace = append(m.trace, fmt.Sprintf("%x", h.Sum(nil)))
		return nil
	})
	m.nes = &domain.NES{
		Bus:      m.bus,
		CPU:      impl.NewCPU(nil),
		PPU:      impl.NewPPU2(),
		APU:      impl.NewAPU(),
		Pad1:     m.pad,
		Pad2:     headless.NewScriptPad(nil),
		Renderer: m.renderer,
		Recorder: &domain.Recorder{},
	}
	if err := m.nes.Setup(romPath); err != nil {
		t.Fatalf("failed to setup\nerr: %v", err)
	}
	return m
}

// play は次のフレームから script を再生して frames フレーム進め、そのあいだのフレームごとのハッシュを返す
func (m *stateMachine) play(t *testing.T, script string, frames int) []string {
	t.Helper()
	s, err := headless.ParseScript(strings.NewReader(script))
	if err != nil {
		t.Fatalf("failed to parse script\nerr: %v", err)
	}
	m.pad.Play(s)
	m.trace = nil
	end := m.renderer.Frame() + frames
	for m.renderer.Frame() < end {
		if err := m.nes.Run1Cycle(); err != nil {
			t.Fatalf("failed to run\nerr: %v", err)
		}
	}
	if !m.nes.AtFrameEnd() {
		t.Fatalf("wrong position\nwant: frame end\ngot : not frame end")
	}
	return m.trace
}

func firstDiff(a, b []string) int {
	for i := range a {
		if i >= len(b) || a[i] != b[i] {
			return i
		}
	}
	if len(a) != len(b) {
		return len(a)
	}
	return -1
}

// TestStateResume は、フレームの区切りで保存した状態を読み込んで同じ入力を与えると、
// 保存したあとそのまま続けたときと画面・RAM がフレームごとに一致する（決定的に再現する）ことを確かめる
func TestStateResume(t *testing.T) {
	tests := []struct {
		name         string
		romPath      string
		beforeScript string // 保存するまでの入力
		beforeFrames int
		afterScript  string // 保存したあとの入力
		afterFrames  int
	}{
		{
			name:         "when accuracycoin state is loaded while tests are running, replay the same frames",
			romPath:      ACCURACYCOIN_ROM_PATH,
			beforeScript: "120 -\n5 START\n",
			beforeFrames: 400,
			afterScript:  "1 -\n",
			afterFrames:  400,
		},
		{
			name:         "when input test state is loaded and a script is played, replay the same frames",
			romPath:      INPUT_ROM_PATH,
			beforeScript: "20 -\n5 A\n",
			beforeFrames: 40,
			afterScript:  "3 RIGHT\n4 B\n2 -\n5 START SELECT\n1 UP\n",
			afterFrames:  30,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log.SetLogLevel(log.LevelWarn)

			// 保存して、そのまま続ける
			orig := newStateMachine(t, tt.romPath)
			orig.play(t, tt.beforeScript, tt.beforeFrames)
			state, err := orig.nes.SaveState()
			if err != nil {
				t.Fatalf("failed to save state\nerr: %v", err)
			}
			want := orig.play(t, tt.afterScript, tt.afterFrames)

			// 別の NES で読み込んで続ける
			other := newStateMachine(t, tt.romPath)
			if err := other.nes.LoadState(state); err != nil {
				t.Fatalf("failed to load state\nerr: %v", err)
			}
			if got := other.play(t, tt.afterScript, tt.afterFrames); firstDiff(want, got) >= 0 {
				t.Errorf("wrong frames after loading into another machine\nfirst different frame: %v", firstDiff(want, got))
			}

			// 同じ NES で読み込み直して（巻き戻して）続ける
			if err := orig.nes.LoadState(state); err != nil {
				t.Fatalf("failed to load state\nerr: %v", err)
			}
			if got := orig.play(t, tt.afterScript, tt.afterFrames); firstDiff(want, got) >= 0 {
				t.Errorf("wrong frames after loading into the same machine\nfirst different frame: %v", firstDiff(want, got))
			}

			// 読み込んだ直後に保存すると、元の状態と同じバイト列になる
			if err := other.nes.LoadState(state); err != nil {
				t.Fatalf("failed to load state\nerr: %v", err)
			}
			again, err := other.nes.SaveState()
			if err != nil {
				t.Fatalf("failed to save state\nerr: %v", err)
			}
			if !bytes.Equal(state, again) {
				t.Errorf("wrong state after load and save\nwant: %v bytes\ngot : %v bytes", len(state), len(again))
			}
		})
	}
}

// TestLoadStateError は、読み込めない状態のファイルを断り、そのときエミュレータの状態を変えないことを確かめる
func TestLoadStateError(t *testing.T) {
	log.SetLogLevel(log.LevelWarn)
	src := newStateMachine(t, INPUT_ROM_PATH)
	src.play(t, "20 -\n", 30)
	state, err := src.nes.SaveState()
	if err != nil {
		t.Fatalf("failed to save state\nerr: %v", err)
	}

	tests := []struct {
		name    string
		romPath string
		data    func() []byte
		wantErr error
	}{
		{
			name:    "when data is too short, return format error",
			romPath: INPUT_ROM_PATH,
			data:    func() []byte { return state[:10] },
			wantErr: domain.ErrStateFormat,
		},
		{
			name:    "when format name is wrong, return format error",
			romPath: INPUT_ROM_PATH,
			data: func() []byte {
				d := bytes.Clone(state)
				d = bytes.Replace(d, []byte(`"nes-go-state"`), []byte(`"other"`), 1)
				return d
			},
			wantErr: domain.ErrStateFormat,
		},
		{
			name:    "when version is newer than supported, return version error",
			romPath: INPUT_ROM_PATH,
			data: func() []byte {
				d := bytes.Clone(state)
				d = bytes.Replace(d, []byte(`"version": 1`), []byte(`"version": 2`), 1)
				return d
			},
			wantErr: domain.ErrStateVersion,
		},
		{
			name:    "when state is for another rom, return rom mismatch error",
			romPath: ACCURACYCOIN_ROM_PATH,
			data:    func() []byte { return state },
			wantErr: domain.ErrStateROMMismatch,
		},
		{
			name:    "when json is broken, return format error",
			romPath: INPUT_ROM_PATH,
			data:    func() []byte { return state[:len(state)-20] },
			wantErr: domain.ErrStateFormat,
		},
		{
			name:    "when ram size is wrong, return format error",
			romPath: INPUT_ROM_PATH,
			data: func() []byte {
				return editState(t, state, func(f map[string]any) { f["bus"].(map[string]any)["wram"] = "00ff" })
			},
			wantErr: domain.ErrStateFormat,
		},
		{
			name:    "when version is missing, return format error",
			romPath: INPUT_ROM_PATH,
			data:    func() []byte { return editState(t, state, func(f map[string]any) { delete(f, "version") }) },
			wantErr: domain.ErrStateFormat,
		},
		{
			name:    "when ram is not hex, return format error",
			romPath: INPUT_ROM_PATH,
			data: func() []byte {
				return editState(t, state, func(f map[string]any) { f["bus"].(map[string]any)["io"] = strings.Repeat("zz", 32) })
			},
			wantErr: domain.ErrStateFormat,
		},
		{
			name:    "when part is not an object, return format error",
			romPath: INPUT_ROM_PATH,
			data:    func() []byte { return editState(t, state, func(f map[string]any) { f["cpu"] = 5 }) },
			wantErr: domain.ErrStateFormat,
		},
		{
			// cpu・ppu は読み込めたあとで apu が失敗する。読み込めた部品も元に戻す
			name:    "when only apu has out of range value, return format error",
			romPath: INPUT_ROM_PATH,
			data: func() []byte {
				return editState(t, state, func(f map[string]any) {
					f["apu"].(map[string]any)["pulse1"].(map[string]any)["duty"] = 4
				})
			},
			wantErr: domain.ErrStateFormat,
		},
		{
			name:    "when pad read count is negative, return format error",
			romPath: INPUT_ROM_PATH,
			data: func() []byte {
				return editState(t, state, func(f map[string]any) { f["bus"].(map[string]any)["pad_read_counts"] = []int{-1, 0} })
			},
			wantErr: domain.ErrStateFormat,
		},
		{
			name:    "when cpu before cycle is too large, return format error",
			romPath: INPUT_ROM_PATH,
			data: func() []byte {
				return editState(t, state, func(f map[string]any) { f["nes"].(map[string]any)["cpu_before_cycle"] = 2000000000 })
			},
			wantErr: domain.ErrStateFormat,
		},
		{
			name:    "when ppu position is out of range, return format error",
			romPath: INPUT_ROM_PATH,
			data: func() []byte {
				return editState(t, state, func(f map[string]any) { f["ppu"].(map[string]any)["scanline"] = 300 })
			},
			wantErr: domain.ErrStateFormat,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newStateMachine(t, tt.romPath)
			m.play(t, "10 -\n", 10)
			before, err := m.nes.SaveState()
			if err != nil {
				t.Fatalf("failed to save state\nerr: %v", err)
			}

			err = m.nes.LoadState(tt.data())
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("wrong error\nwant: %v\ngot : %v", tt.wantErr, err)
			}

			after, err := m.nes.SaveState()
			if err != nil {
				t.Fatalf("failed to save state\nerr: %v", err)
			}
			if !bytes.Equal(before, after) {
				t.Errorf("wrong state after failed load\nwant: unchanged\ngot : changed")
			}
		})
	}
}

// editState は状態のファイルの JSON を書き換える
func editState(t *testing.T, state []byte, edit func(f map[string]any)) []byte {
	t.Helper()
	var f map[string]any
	if err := json.Unmarshal(state, &f); err != nil {
		t.Fatalf("failed to parse state\nerr: %v", err)
	}
	edit(f)
	d, err := json.Marshal(f)
	if err != nil {
		t.Fatalf("failed to encode state\nerr: %v", err)
	}
	return d
}

// TestLoadStatePartial は、状態のファイルに無いキーを電源を入れた直後の値にし、知らないキーを無視して読み込むことを確かめる
// （項目を足しても、プログラムの版に関係なく読めるようにするため）
func TestLoadStatePartial(t *testing.T) {
	log.SetLogLevel(log.LevelWarn)
	src := newStateMachine(t, INPUT_ROM_PATH)
	src.play(t, "20 -\n5 A\n", 40)
	state, err := src.nes.SaveState()
	if err != nil {
		t.Fatalf("failed to save state\nerr: %v", err)
	}
	powerOn, err := newStateMachine(t, INPUT_ROM_PATH).nes.SaveState()
	if err != nil {
		t.Fatalf("failed to save state\nerr: %v", err)
	}

	tests := []struct {
		name string
		data []byte
		want []byte
	}{
		{
			name: "when only header is given, become power-on state",
			data: editState(t, state, func(f map[string]any) {
				for _, k := range []string{"nes", "cpu", "ppu", "apu", "bus"} {
					delete(f, k)
				}
			}),
			want: powerOn,
		},
		{
			name: "when unknown keys are given, ignore them",
			data: editState(t, state, func(f map[string]any) {
				f["mapper"] = map[string]any{"bank": 3}
				f["cpu"].(map[string]any)["cycles_in_instruction"] = 2
			}),
			want: state,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newStateMachine(t, INPUT_ROM_PATH)
			m.play(t, "10 -\n", 10)
			if err := m.nes.LoadState(tt.data); err != nil {
				t.Fatalf("failed to load state\nerr: %v", err)
			}
			got, err := m.nes.SaveState()
			if err != nil {
				t.Fatalf("failed to save state\nerr: %v", err)
			}
			if !bytes.Equal(tt.want, got) {
				t.Errorf("wrong state after load\nwant:\n%s\ngot :\n%s", tt.want, got)
			}
		})
	}
}

// TestStateInRender は、Renderer.Render の中（フロントエンドがメニューで一時停止しているところ）で保存・読み込みしても、
// Run1Cycle の合間でしたときと同じになることを確かめる
func TestStateInRender(t *testing.T) {
	log.SetLogLevel(log.LevelWarn)
	const frames = 40
	const script = "20 -\n5 A\n"

	// Run1Cycle の合間で保存する
	outside := newStateMachine(t, INPUT_ROM_PATH)
	outside.play(t, script, frames)
	want, err := outside.nes.SaveState()
	if err != nil {
		t.Fatalf("failed to save state\nerr: %v", err)
	}
	wantTrace := outside.play(t, "3 RIGHT\n4 B\n", 10)

	// Render の中で保存する
	inside := newStateMachine(t, INPUT_ROM_PATH)
	var got []byte
	inside.onFrame = func(frame int) error {
		if frame != frames {
			return nil
		}
		var err error
		got, err = inside.nes.SaveState()
		return err
	}
	inside.play(t, script, frames)
	if !bytes.Equal(want, got) {
		t.Errorf("wrong state saved in render\nwant:\n%s\ngot :\n%s", want, got)
	}

	// Render の中で読み込むと、続きは読み込んだ状態から始まる
	loader := newStateMachine(t, INPUT_ROM_PATH)
	loader.onFrame = func(frame int) error {
		if frame != 5 {
			return nil
		}
		return loader.nes.LoadState(want)
	}
	loader.play(t, "1 -\n", 5)
	loader.onFrame = nil
	if gotTrace := loader.play(t, "3 RIGHT\n4 B\n", 10); firstDiff(wantTrace, gotTrace) >= 0 {
		t.Errorf("wrong frames after loading in render\nfirst different frame: %v", firstDiff(wantTrace, gotTrace))
	}
}
