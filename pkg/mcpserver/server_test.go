package mcpserver_test

import (
	"context"
	"errors"
	"image"
	"reflect"
	"sort"
	"strings"
	"testing"

	"nes-go/pkg/launcher"
	"nes-go/pkg/mcpserver"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// fakeController は呼ばれた操作を覚える Controller
type fakeController struct {
	status  launcher.Status
	screen  *image.RGBA
	err     error // nil でなければ操作がこのエラーを返す
	calls   []string
	held    launcher.Buttons
	pressed launcher.Buttons
	frames  int
}

func (c *fakeController) record(call string) error {
	c.calls = append(c.calls, call)
	return c.err
}

func (c *fakeController) Status(context.Context) (launcher.Status, error) {
	return c.status, nil
}
func (c *fakeController) Screenshot() *image.RGBA { return c.screen }
func (c *fakeController) Hold(_ context.Context, b launcher.Buttons) error {
	c.held = b
	return c.record("hold")
}
func (c *fakeController) Press(_ context.Context, b launcher.Buttons, frames int) error {
	c.pressed, c.frames = b, frames
	return c.record("press")
}
func (c *fakeController) Pause(context.Context) error  { return c.record("pause") }
func (c *fakeController) Resume(context.Context) error { return c.record("resume") }
func (c *fakeController) OpenROM(_ context.Context, path string) error {
	return c.record("open " + path)
}
func (c *fakeController) ListROMs(context.Context) (launcher.ROMList, error) {
	return launcher.ROMList{Recent: []string{"/r/a.nes"}, Folder: "/roms", FolderROM: []string{"/roms/b.nes"}}, c.record("list_roms")
}
func (c *fakeController) PowerCycle(context.Context) error { return c.record("power_cycle") }
func (c *fakeController) PlayScript(_ context.Context, path string, fromPowerOn bool) error {
	if fromPowerOn {
		return c.record("play " + path + " from power-on")
	}
	return c.record("play " + path)
}
func (c *fakeController) StopScript(context.Context) error { return c.record("stop_script") }
func (c *fakeController) SaveState(context.Context) (string, error) {
	return "/r/a-1.json", c.record("save_state")
}
func (c *fakeController) ListStates(context.Context) ([]string, error) {
	return []string{"/r/a-1.json"}, c.record("list_states")
}
func (c *fakeController) LoadState(_ context.Context, path, script string) error {
	return c.record("load " + path + " " + script)
}

// connect は c を操作するサーバーにメモリの中でつないだクライアントのセッションを返す
func connect(t *testing.T, c mcpserver.Controller) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := mcpserver.New(c, "test").Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// texts は結果の文字の内容をつなげる
func texts(res *mcp.CallToolResult) string {
	var s []string
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			s = append(s, tc.Text)
		}
	}
	return strings.Join(s, "\n")
}

func hasImage(res *mcp.CallToolResult) bool {
	for _, c := range res.Content {
		if ic, ok := c.(*mcp.ImageContent); ok && ic.MIMEType == "image/png" && len(ic.Data) > 0 {
			return true
		}
	}
	return false
}

func TestServerTools(t *testing.T) {
	cs := connect(t, &fakeController{})
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, tool := range res.Tools {
		got = append(got, tool.Name)
	}
	sort.Strings(got)
	want := []string{"hold_buttons", "list_roms", "list_states", "load_state", "open_rom", "pause", "play_script", "power_cycle", "press_buttons", "resume", "save_state", "screenshot", "stop_script"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("wrong tools\nwant: %#v\ngot : %#v", want, got)
	}
}

func TestServerCallTool(t *testing.T) {
	running := launcher.Status{Running: true, ROM: "/r/a.nes"}
	screen := image.NewRGBA(image.Rect(0, 0, 256, 240))
	tests := []struct {
		name        string
		tool        string
		args        map[string]any
		status      launcher.Status
		err         error
		wantError   bool
		wantImage   bool
		wantText    string
		wantCalls   []string
		wantPressed launcher.Buttons
		wantFrames  int
		wantHeld    launcher.Buttons
	}{
		{name: "when screenshot while running, return image and status", tool: "screenshot", status: running, wantImage: true, wantText: "game: running"},
		{name: "when screenshot without rom, return status only", tool: "screenshot", wantText: "ROM: none"},
		{name: "when press_buttons, press for frames converted from milliseconds", tool: "press_buttons", args: map[string]any{"buttons": []string{"a", "RIGHT"}, "duration_ms": 500}, status: running, wantImage: true, wantCalls: []string{"press"}, wantPressed: launcher.ButtonA | launcher.ButtonRight, wantFrames: 30},
		{name: "when press_buttons with unknown button, return error", tool: "press_buttons", args: map[string]any{"buttons": []string{"X"}, "duration_ms": 100}, wantError: true, wantText: "unknown button"},
		{name: "when press_buttons with no buttons, return error", tool: "press_buttons", args: map[string]any{"buttons": []string{}, "duration_ms": 100}, wantError: true},
		{name: "when press_buttons with too long duration, return error", tool: "press_buttons", args: map[string]any{"buttons": []string{"A"}, "duration_ms": 10001}, wantError: true, wantText: "duration_ms"},
		{name: "when press fails, return error", tool: "press_buttons", args: map[string]any{"buttons": []string{"A"}, "duration_ms": 100}, err: errors.New("game is paused"), wantError: true, wantText: "game is paused", wantCalls: []string{"press"}, wantPressed: launcher.ButtonA, wantFrames: 6},
		{name: "when hold_buttons, hold them", tool: "hold_buttons", args: map[string]any{"buttons": []string{"B"}}, wantText: "holding: B", wantCalls: []string{"hold"}, wantHeld: launcher.ButtonB},
		{name: "when hold_buttons with empty list, release all", tool: "hold_buttons", args: map[string]any{"buttons": []string{}}, wantText: "released", wantCalls: []string{"hold"}},
		{name: "when hold fails, return error", tool: "hold_buttons", args: map[string]any{"buttons": []string{"A"}}, err: errors.New("script is playing"), wantError: true, wantText: "script is playing", wantCalls: []string{"hold"}, wantHeld: launcher.ButtonA},
		{name: "when pause, pause the game", tool: "pause", wantText: "paused", wantCalls: []string{"pause"}},
		{name: "when resume fails, return error", tool: "resume", err: errors.New("rom is not running"), wantError: true, wantText: "rom is not running", wantCalls: []string{"resume"}},
		{name: "when open_rom, open the path", tool: "open_rom", args: map[string]any{"path": "/r/a.nes"}, wantCalls: []string{"open /r/a.nes"}},
		{name: "when list_roms, list recent and folder", tool: "list_roms", wantText: "  - /roms/b.nes", wantCalls: []string{"list_roms"}},
		{name: "when power_cycle, power cycle", tool: "power_cycle", wantCalls: []string{"power_cycle"}},
		{name: "when play_script from power-on, play from power-on", tool: "play_script", args: map[string]any{"path": "/r/s.txt", "from_power_on": true}, wantCalls: []string{"play /r/s.txt from power-on"}},
		{name: "when play_script without from_power_on, play from now", tool: "play_script", args: map[string]any{"path": "/r/s.txt"}, wantCalls: []string{"play /r/s.txt"}},
		{name: "when stop_script, stop it", tool: "stop_script", wantCalls: []string{"stop_script"}},
		{name: "when save_state, return the path", tool: "save_state", wantText: "saved: /r/a-1.json", wantCalls: []string{"save_state"}},
		{name: "when list_states, list them", tool: "list_states", wantText: "  - /r/a-1.json", wantCalls: []string{"list_states"}},
		{name: "when load_state with script, load and play", tool: "load_state", args: map[string]any{"path": "/r/a-1.json", "script_path": "/r/s.txt"}, wantText: "playing: /r/s.txt", wantCalls: []string{"load /r/a-1.json /r/s.txt"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c := &fakeController{status: test.status, screen: screen, err: test.err}
			cs := connect(t, c)
			args := test.args
			if args == nil {
				args = map[string]any{}
			}
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: test.tool, Arguments: args})
			if err != nil {
				t.Fatal(err)
			}
			if res.IsError != test.wantError {
				t.Errorf("wrong error\nwant error: %v\ngot       : %v (%v)", test.wantError, res.IsError, texts(res))
			}
			if hasImage(res) != test.wantImage {
				t.Errorf("wrong image\nwant: %v\ngot : %v", test.wantImage, hasImage(res))
			}
			if !strings.Contains(texts(res), test.wantText) {
				t.Errorf("wrong text\nwant: contains %#v\ngot : %#v", test.wantText, texts(res))
			}
			if !reflect.DeepEqual(c.calls, test.wantCalls) {
				t.Errorf("wrong calls\nwant: %#v\ngot : %#v", test.wantCalls, c.calls)
			}
			if c.pressed != test.wantPressed || c.frames != test.wantFrames {
				t.Errorf("wrong press\nwant: %v for %v frames\ngot : %v for %v frames", test.wantPressed, test.wantFrames, c.pressed, c.frames)
			}
			if c.held != test.wantHeld {
				t.Errorf("wrong held\nwant: %v\ngot : %v", test.wantHeld, c.held)
			}
		})
	}
}

func TestMillisToFrames(t *testing.T) {
	tests := []struct {
		name string
		ms   int
		want int
	}{
		{name: "when 1 ms, return 1 frame at least", ms: 1, want: 1},
		{name: "when 17 ms, return 1 frame", ms: 17, want: 1},
		{name: "when 100 ms, return 6 frames", ms: 100, want: 6},
		{name: "when 1000 ms, return 60 frames", ms: 1000, want: 60},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := mcpserver.MillisToFrames(test.ms); got != test.want {
				t.Errorf("wrong frames\nwant: %v\ngot : %v", test.want, got)
			}
		})
	}
}

func TestFormatStatus(t *testing.T) {
	tests := []struct {
		name string
		st   launcher.Status
		want string
	}{
		{
			name: "when no rom, show the menu",
			st:   launcher.Status{MenuVisible: true, MenuTitle: "nes-go", MenuItems: []string{"終了"}},
			want: "ROM: none (no ROM is running)\nmenu: nes-go\n  - 終了",
		},
		{
			name: "when paused with message, show paused and message",
			st:   launcher.Status{Running: true, ROM: "/r/a.nes", Paused: true, MenuVisible: true, MenuTitle: "nes-go - a.nes", MenuItems: []string{"ゲームに戻る"}, MenuMessage: "状態を保存しました: a.json"},
			want: "ROM: /r/a.nes\ngame: paused (menu is open)\nmenu: nes-go - a.nes\n  - ゲームに戻る\nmessage: 状態を保存しました: a.json",
		},
		{
			name: "when playing script, show progress",
			st:   launcher.Status{Running: true, ROM: "/r/a.nes", ScriptActive: true, ScriptFrame: 10, ScriptTotal: 100},
			want: "ROM: /r/a.nes\ngame: running\ninput script: playing (10/100 frames)",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := mcpserver.FormatStatus(test.st); got != test.want {
				t.Errorf("wrong status\nwant: %#v\ngot : %#v", test.want, got)
			}
		})
	}
}
