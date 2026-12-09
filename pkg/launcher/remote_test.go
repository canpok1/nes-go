package launcher_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"nes-go/pkg/domain"
	"nes-go/pkg/launcher"
)

// startPump は、ウィンドウのゲームループの代わりに Launcher.Update を回し続ける。
// テストは Launcher を Remote からだけ操作する（Launcher のメソッドはゲームループの goroutine からしか呼べないため）
func startPump(t *testing.T, l *launcher.Launcher) {
	t.Helper()
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
				l.Update()
				time.Sleep(time.Millisecond)
			}
		}
	}()
	t.Cleanup(func() {
		close(stop)
		<-done
	})
}

// newRemote は dir に a.nes を置き、ゲームループを回した Launcher の Remote を返す
func newRemote(t *testing.T, dir string, f *fakeFactory) *launcher.Remote {
	t.Helper()
	writeFile(t, filepath.Join(dir, "a.nes"), "rom")
	l := newStateLauncher(t, dir, f)
	startPump(t, l)
	return l.Remote()
}

// countTrue は v の中の true の数
func countTrue(v []bool) int {
	n := 0
	for _, b := range v {
		if b {
			n++
		}
	}
	return n
}

func TestParseButton(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    launcher.Buttons
		wantErr bool
	}{
		{name: "when name is A, return ButtonA", in: "A", want: launcher.ButtonA},
		{name: "when name is RIGHT, return ButtonRight", in: "RIGHT", want: launcher.ButtonRight},
		{name: "when name is START, return ButtonStart", in: "START", want: launcher.ButtonStart},
		{name: "when name is unknown, return error", in: "X", wantErr: true},
		{name: "when name is lower case, return error", in: "a", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := launcher.ParseButton(test.in)
			if (err != nil) != test.wantErr {
				t.Fatalf("wrong error\nwant error: %v\ngot       : %v", test.wantErr, err)
			}
			if got != test.want {
				t.Errorf("wrong buttons\nwant: %#v\ngot : %#v", test.want, got)
			}
		})
	}
}

func TestButtonsNames(t *testing.T) {
	tests := []struct {
		name string
		in   launcher.Buttons
		want []string
	}{
		{name: "when no buttons, return empty", in: 0, want: []string{}},
		{name: "when A and RIGHT, return them in display order", in: launcher.ButtonA | launcher.ButtonRight, want: []string{"RIGHT", "A"}},
		{name: "when all buttons, return all names", in: 0xff, want: []string{"UP", "DOWN", "LEFT", "RIGHT", "SELECT", "START", "B", "A"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := test.in.Names()
			if !reflect.DeepEqual(got, test.want) {
				t.Errorf("wrong names\nwant: %#v\ngot : %#v", test.want, got)
			}
		})
	}
}

func TestRemoteStatus(t *testing.T) {
	tests := []struct {
		name        string
		open        bool
		pause       bool
		wantRunning bool
		wantPaused  bool
		wantMenu    bool
	}{
		{name: "when no rom is running, menu is visible", wantMenu: true},
		{name: "when rom is running, game is not paused", open: true, wantRunning: true},
		{name: "when paused, menu is visible and game is paused", open: true, pause: true, wantRunning: true, wantPaused: true, wantMenu: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			f := &fakeFactory{}
			r := newRemote(t, dir, f)
			ctx := context.Background()
			if test.open {
				if err := r.OpenROM(ctx, filepath.Join(dir, "a.nes")); err != nil {
					t.Fatal(err)
				}
			}
			if test.pause {
				if err := r.Pause(ctx); err != nil {
					t.Fatal(err)
				}
			}
			st, err := r.Status(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if st.Running != test.wantRunning || st.Paused != test.wantPaused || st.MenuVisible != test.wantMenu {
				t.Errorf("wrong status\nwant: running=%v paused=%v menu=%v\ngot : %#v", test.wantRunning, test.wantPaused, test.wantMenu, st)
			}
			if test.wantMenu && len(st.MenuItems) == 0 {
				t.Errorf("wrong menu items\ngot: %#v", st.MenuItems)
			}
			if test.open && st.ROM != filepath.Join(dir, "a.nes") {
				t.Errorf("wrong rom\nwant: %v\ngot : %v", filepath.Join(dir, "a.nes"), st.ROM)
			}
		})
	}
}

func TestRemotePress(t *testing.T) {
	tests := []struct {
		name      string
		pause     bool
		open      bool
		wantErr   bool
		wantPress bool
	}{
		{name: "when game is running, press A for the given frames and release", open: true, wantPress: true},
		{name: "when game is paused, return error and do not press", open: true, pause: true, wantErr: true},
		{name: "when no rom is running, return error", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			f := &fakeFactory{}
			r := newRemote(t, dir, f)
			ctx := context.Background()
			if test.open {
				if err := r.OpenROM(ctx, filepath.Join(dir, "a.nes")); err != nil {
					t.Fatal(err)
				}
				waitFrames(t, f.last(), 3)
			}
			if test.pause {
				if err := r.Pause(ctx); err != nil {
					t.Fatal(err)
				}
			}
			err := r.Press(ctx, launcher.ButtonA, 5)
			if (err != nil) != test.wantErr {
				t.Fatalf("wrong error\nwant error: %v\ngot       : %v", test.wantErr, err)
			}
			if r.Buttons() != 0 {
				t.Errorf("buttons are not released\ngot: %#v", r.Buttons())
			}
			if !test.open {
				return
			}
			pressed := countTrue(f.last().pressedAHistory())
			// 押し始めがフレームを描いてからパッドを読むまでのあいだに入ると、1フレーム多くなる
			if test.wantPress && (pressed < 5 || pressed > 6) {
				t.Errorf("wrong pressed frames\nwant: about 5\ngot : %v", pressed)
			}
			if !test.wantPress && pressed != 0 {
				t.Errorf("wrong pressed frames\nwant: 0\ngot : %v", pressed)
			}
		})
	}
}

func TestRemoteHold(t *testing.T) {
	dir := t.TempDir()
	f := &fakeFactory{}
	r := newRemote(t, dir, f)
	ctx := context.Background()
	if err := r.OpenROM(ctx, filepath.Join(dir, "a.nes")); err != nil {
		t.Fatal(err)
	}
	m := f.last()
	waitFrames(t, m, 3)

	if err := r.Hold(ctx, launcher.ButtonA); err != nil {
		t.Fatal(err)
	}
	if !r.Active() {
		t.Errorf("remote is not active while holding buttons")
	}
	start := len(m.pressedAHistory())
	waitFrames(t, m, m.frames.Load()+5)
	if err := r.Hold(ctx, 0); err != nil {
		t.Fatal(err)
	}
	history := m.pressedAHistory()[start:]
	if countTrue(history) < 3 {
		t.Errorf("A is not pressed while holding\ngot: %v", history)
	}

	waitFrames(t, m, m.frames.Load()+3)
	after := m.pressedAHistory()
	if after[len(after)-1] {
		t.Errorf("A is still pressed after releasing")
	}
}

func TestRemotePauseResume(t *testing.T) {
	dir := t.TempDir()
	f := &fakeFactory{}
	r := newRemote(t, dir, f)
	ctx := context.Background()
	if err := r.Resume(ctx); err == nil {
		t.Errorf("resume without rom should fail")
	}
	if err := r.OpenROM(ctx, filepath.Join(dir, "a.nes")); err != nil {
		t.Fatal(err)
	}
	m := f.last()
	waitFrames(t, m, 3)
	if err := r.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	if !isStopped(m) {
		t.Errorf("machine did not pause")
	}
	if err := r.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	waitFrames(t, m, m.frames.Load()+3)
}

func TestRemoteOpenROM(t *testing.T) {
	tests := []struct {
		name        string
		file        string
		wantErr     bool
		wantMessage string
	}{
		{name: "when rom exists, open it", file: "a.nes"},
		{name: "when rom does not exist, return error with menu message", file: "none.nes", wantErr: true, wantMessage: "none.nes を開けませんでした"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			f := &fakeFactory{}
			r := newRemote(t, dir, f)
			err := r.OpenROM(context.Background(), filepath.Join(dir, test.file))
			if (err != nil) != test.wantErr {
				t.Fatalf("wrong error\nwant error: %v\ngot       : %v", test.wantErr, err)
			}
			if test.wantErr && !strings.Contains(err.Error(), test.wantMessage) {
				t.Errorf("wrong error message\nwant: %v\ngot : %v", test.wantMessage, err)
			}
		})
	}
}

func TestRemoteListROMs(t *testing.T) {
	dir := t.TempDir()
	romDir := filepath.Join(dir, "roms")
	if err := os.Mkdir(romDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(romDir, "b.nes"), "rom")
	writeFile(t, filepath.Join(romDir, "c.txt"), "1 A")
	f := &fakeFactory{}
	writeFile(t, filepath.Join(dir, "a.nes"), "rom")
	l := newLauncher(t, dir, f, &launcher.Config{ROMDir: romDir})
	startPump(t, l)
	r := l.Remote()
	ctx := context.Background()
	if err := r.OpenROM(ctx, filepath.Join(dir, "a.nes")); err != nil {
		t.Fatal(err)
	}
	got, err := r.ListROMs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := launcher.ROMList{
		Recent:    []string{filepath.Join(dir, "a.nes")},
		Folder:    romDir,
		FolderROM: []string{filepath.Join(romDir, "b.nes")},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("wrong roms\nwant: %#v\ngot : %#v", want, got)
	}
}

func TestRemoteSaveAndLoadState(t *testing.T) {
	tests := []struct {
		name       string
		pause      bool
		withScript bool
		wantPaused bool
	}{
		{name: "when game is running, save and load keep the game running", wantPaused: false},
		{name: "when game is paused, save keeps the menu open", pause: true, wantPaused: true},
		{name: "when script is given, load plays it", withScript: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			f := &fakeFactory{}
			r := newRemote(t, dir, f)
			ctx := context.Background()
			if err := r.OpenROM(ctx, filepath.Join(dir, "a.nes")); err != nil {
				t.Fatal(err)
			}
			m := f.last()
			waitFrames(t, m, 3)
			if test.pause {
				if err := r.Pause(ctx); err != nil {
					t.Fatal(err)
				}
			}

			path, err := r.SaveState(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if want := filepath.Join(dir, "a-20261206-150405.json"); path != want {
				t.Errorf("wrong path\nwant: %v\ngot : %v", want, path)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			st, err := r.Status(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if st.Paused != test.wantPaused {
				t.Errorf("wrong paused after save\nwant: %v\ngot : %v", test.wantPaused, st.Paused)
			}

			states, err := r.ListStates(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(states, []string{path}) {
				t.Errorf("wrong states\nwant: %#v\ngot : %#v", []string{path}, states)
			}

			script := ""
			if test.withScript {
				script = filepath.Join(dir, "s.txt")
				writeFile(t, script, "3 A\n")
			}
			if err := r.LoadState(ctx, path, script); err != nil {
				t.Fatal(err)
			}
			if got := m.loadedStates(); !reflect.DeepEqual(got, []string{string(data)}) {
				t.Errorf("wrong loaded states\nwant: %#v\ngot : %#v", []string{string(data)}, got)
			}
			st, err = r.Status(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if st.Paused {
				t.Errorf("game is paused after load")
			}
			if test.withScript && !st.ScriptActive {
				t.Errorf("script is not playing after load")
			}
		})
	}
}

func TestRemoteLoadBrokenState(t *testing.T) {
	dir := t.TempDir()
	f := &fakeFactory{}
	r := newRemote(t, dir, f)
	ctx := context.Background()
	if err := r.OpenROM(ctx, filepath.Join(dir, "a.nes")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "broken.json")
	writeFile(t, path, "broken")
	err := r.LoadState(ctx, path, "")
	if err == nil || !strings.Contains(err.Error(), "壊れています") {
		t.Errorf("wrong error\nwant: contains 壊れています\ngot : %v", err)
	}
	st, err := r.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.Paused {
		t.Errorf("game should keep running after failed load")
	}
}

func TestRemoteWithoutGameLoop(t *testing.T) {
	f := &fakeFactory{}
	l := newStateLauncher(t, t.TempDir(), f)
	r := l.Remote()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := r.Status(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("wrong error\nwant: %v\ngot : %v", context.DeadlineExceeded, err)
	}
}

func TestRemoteActive(t *testing.T) {
	tests := []struct {
		name    string
		call    bool
		elapsed time.Duration
		want    bool
	}{
		{name: "when no call, not active", want: false},
		{name: "when called just now, active", call: true, want: true},
		{name: "when called a little before the limit, active", call: true, elapsed: launcher.RemoteActiveDuration - time.Second, want: true},
		{name: "when the limit has passed, not active", call: true, elapsed: launcher.RemoteActiveDuration, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			f := &fakeFactory{}
			l := newStateLauncher(t, t.TempDir(), f)
			startPump(t, l)
			r := l.Remote()
			now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
			launcher.SetRemoteNow(r, func() time.Time { return now })
			if test.call {
				if _, err := r.Status(context.Background()); err != nil {
					t.Fatal(err)
				}
			}
			now = now.Add(test.elapsed)
			if got := r.Active(); got != test.want {
				t.Errorf("wrong active\nwant: %v\ngot : %v", test.want, got)
			}
		})
	}
}

// switchPad は、A を押しているかを外から切り替えられる手のパッド
type switchPad struct{ a atomic.Bool }

func (p *switchPad) Load() error { return nil }
func (p *switchPad) IsPressed(b domain.ButtonType) bool {
	return b == domain.ButtonTypeA && p.a.Load()
}

func TestRemotePadMergesManualPad(t *testing.T) {
	tests := []struct {
		name   string
		manual bool
		remote launcher.Buttons
		want   bool
	}{
		{name: "when neither presses A, A is not pressed", want: false},
		{name: "when only manual pad presses A, A is pressed", manual: true, want: true},
		{name: "when only remote holds A, A is pressed", remote: launcher.ButtonA, want: true},
		{name: "when both press A, A is pressed", manual: true, remote: launcher.ButtonA, want: true},
		{name: "when remote holds other button, A follows manual pad", remote: launcher.ButtonB, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "a.nes"), "rom")
			f := &fakeFactory{}
			pad := &switchPad{}
			pad.a.Store(test.manual)
			l := launcher.New(launcher.Options{
				NewMachine: f.newMachine,
				Renderer:   nopRenderer{},
				Pad:        pad,
				HomeDir:    dir,
				Now:        fixedNow,
			})
			t.Cleanup(l.Close)
			startPump(t, l)
			r := l.Remote()
			ctx := context.Background()
			if err := r.OpenROM(ctx, filepath.Join(dir, "a.nes")); err != nil {
				t.Fatal(err)
			}
			if err := r.Hold(ctx, test.remote); err != nil {
				t.Fatal(err)
			}
			m := f.last()
			start := m.frames.Load()
			waitFrames(t, m, start+5)
			history := m.pressedAHistory()
			if got := history[len(history)-1]; got != test.want {
				t.Errorf("wrong A\nwant: %v\ngot : %v", test.want, got)
			}
		})
	}
}

func TestRemoteRefusesButtonsWhileScriptPlays(t *testing.T) {
	tests := []struct {
		name    string
		call    func(ctx context.Context, r *launcher.Remote) error
		wantErr bool
	}{
		{name: "when press, refuse", call: func(ctx context.Context, r *launcher.Remote) error { return r.Press(ctx, launcher.ButtonA, 3) }, wantErr: true},
		{name: "when hold, refuse", call: func(ctx context.Context, r *launcher.Remote) error { return r.Hold(ctx, launcher.ButtonA) }, wantErr: true},
		{name: "when release all, allow", call: func(ctx context.Context, r *launcher.Remote) error { return r.Hold(ctx, 0) }, wantErr: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			f := &fakeFactory{}
			r := newRemote(t, dir, f)
			ctx := context.Background()
			if err := r.OpenROM(ctx, filepath.Join(dir, "a.nes")); err != nil {
				t.Fatal(err)
			}
			script := filepath.Join(dir, "s.txt")
			writeFile(t, script, "6000 A\n")
			if err := r.PlayScript(ctx, script, false); err != nil {
				t.Fatal(err)
			}
			err := test.call(ctx, r)
			if (err != nil) != test.wantErr {
				t.Fatalf("wrong error\nwant error: %v\ngot       : %v", test.wantErr, err)
			}
			if test.wantErr && !strings.Contains(err.Error(), "script") {
				t.Errorf("error does not tell the script is playing\ngot: %v", err)
			}
		})
	}
}
