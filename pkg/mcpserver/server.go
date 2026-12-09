// Package mcpserver ... AI（Claude など）が、人間がウィンドウを見てコントローラーやメニューでするのと同じ操作を
// MCP（Model Context Protocol）で行うためのサーバー。人間にできない操作（RAM を読む・1フレームずつ進める・速さを変える）は出さない。
// それらは cmd/nes-headless で行う
package mcpserver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"nes-go/pkg/launcher"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// MaxPressMillis ... press_buttons で一度に押せる長さ（ミリ秒）
const MaxPressMillis = 10000

// framesPerSecond ... NES（NTSC）の1秒あたりのフレーム数（押す長さのミリ秒をフレーム数に直すのに使う）
const framesPerSecond = 60.0988

// Controller ... MCP のツールから行う操作。launcher.Remote が満たす
type Controller interface {
	Status(ctx context.Context) (launcher.Status, error)
	Screenshot() *image.RGBA
	Hold(ctx context.Context, b launcher.Buttons) error
	Press(ctx context.Context, b launcher.Buttons, frames int) error
	Pause(ctx context.Context) error
	Resume(ctx context.Context) error
	OpenROM(ctx context.Context, path string) error
	ListROMs(ctx context.Context) (launcher.ROMList, error)
	PowerCycle(ctx context.Context) error
	PlayScript(ctx context.Context, path string, fromPowerOn bool) error
	StopScript(ctx context.Context) error
	SaveState(ctx context.Context) (string, error)
	ListStates(ctx context.Context) ([]string, error)
	LoadState(ctx context.Context, path, scriptPath string) error
}

// noInput ... 引数の無いツールの引数
type noInput struct{}

// pressInput ... press_buttons の引数
type pressInput struct {
	Buttons  []string `json:"buttons" jsonschema:"buttons to press together: A, B, SELECT, START, UP, DOWN, LEFT, RIGHT"`
	Duration int      `json:"duration_ms" jsonschema:"how long to hold the buttons in milliseconds (1 to 10000)"`
}

// holdInput ... hold_buttons の引数
type holdInput struct {
	Buttons []string `json:"buttons" jsonschema:"buttons to keep pressed: A, B, SELECT, START, UP, DOWN, LEFT, RIGHT. empty releases all"`
}

// pathInput ... open_rom の引数
type pathInput struct {
	Path string `json:"path" jsonschema:"path of the .nes file on this computer"`
}

// scriptInput ... play_script の引数
type scriptInput struct {
	Path        string `json:"path" jsonschema:"path of the input script (.txt) on this computer"`
	FromPowerOn bool   `json:"from_power_on,omitempty" jsonschema:"true to restart the ROM and play from power-on, false to play from the current game"`
}

// loadStateInput ... load_state の引数
type loadStateInput struct {
	Path       string `json:"path" jsonschema:"path of the state file (.json) on this computer"`
	ScriptPath string `json:"script_path,omitempty" jsonschema:"optional input script (.txt) to play right after loading"`
}

// New ... c を操作する MCP サーバーを作る。version はアプリの版
func New(c Controller, version string) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "nes-go", Version: version}, &mcp.ServerOptions{
		Instructions: "nes-go is a NES emulator window that a person is watching. " +
			"These tools do only what a person can do with the window: look at the screen, press controller buttons, and use the menu. " +
			"The game keeps running in real time while you think; use pause to stop it.",
	})
	h := &handlers{c: c}
	mcp.AddTool(s, &mcp.Tool{Name: "screenshot", Description: "Look at the window: the current game screen (PNG) and what the window shows (ROM, paused or not, menu items, message, input script progress)."}, h.screenshot)
	mcp.AddTool(s, &mcp.Tool{Name: "press_buttons", Description: "Press controller buttons together for a while, then release them. Returns the screen after releasing. Fails while the game is paused."}, h.press)
	mcp.AddTool(s, &mcp.Tool{Name: "hold_buttons", Description: "Keep controller buttons pressed until the next hold_buttons or press_buttons. An empty list releases all buttons."}, h.hold)
	mcp.AddTool(s, &mcp.Tool{Name: "pause", Description: "Open the menu and pause the game (same as pressing Esc)."}, h.pause)
	mcp.AddTool(s, &mcp.Tool{Name: "resume", Description: "Close the menu and resume the game."}, h.resume)
	mcp.AddTool(s, &mcp.Tool{Name: "open_rom", Description: "Open a ROM file and run it from power-on (same as dropping it on the window)."}, h.openROM)
	mcp.AddTool(s, &mcp.Tool{Name: "list_roms", Description: "List the recently used ROMs and the ROMs in the ROM folder, as the menu shows them."}, h.listROMs)
	mcp.AddTool(s, &mcp.Tool{Name: "power_cycle", Description: "Turn the running ROM off and on again."}, h.powerCycle)
	mcp.AddTool(s, &mcp.Tool{Name: "play_script", Description: "Play an input script file. After it ends, the controller goes back to manual input."}, h.playScript)
	mcp.AddTool(s, &mcp.Tool{Name: "stop_script", Description: "Stop playing the input script."}, h.stopScript)
	mcp.AddTool(s, &mcp.Tool{Name: "save_state", Description: "Save the game state to a file next to the ROM. Returns the path."}, h.saveState)
	mcp.AddTool(s, &mcp.Tool{Name: "list_states", Description: "List the state files in the folder of the running ROM."}, h.listStates)
	mcp.AddTool(s, &mcp.Tool{Name: "load_state", Description: "Load a state file and continue the game, optionally playing an input script right after loading."}, h.loadState)
	return s
}

// Handler ... s を HTTP（Streamable HTTP）で受け付ける http.Handler
func Handler(s *mcp.Server) http.Handler {
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, nil)
}

type handlers struct {
	c Controller
}

// screenResult ... いまの画面と状態を返す
func (h *handlers) screenResult(ctx context.Context) (*mcp.CallToolResult, error) {
	st, err := h.c.Status(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get status: %w", err)
	}
	res := &mcp.CallToolResult{}
	if st.Running {
		if img := h.c.Screenshot(); img != nil {
			var buf bytes.Buffer
			if err := png.Encode(&buf, img); err != nil {
				return nil, fmt.Errorf("failed to encode screenshot: %w", err)
			}
			res.Content = append(res.Content, &mcp.ImageContent{Data: buf.Bytes(), MIMEType: "image/png"})
		}
	}
	res.Content = append(res.Content, &mcp.TextContent{Text: FormatStatus(st)})
	return res, nil
}

// FormatStatus ... ウィンドウを見て分かることを文章にする
func FormatStatus(st launcher.Status) string {
	var sb strings.Builder
	if st.Running {
		fmt.Fprintf(&sb, "ROM: %v\n", st.ROM)
		if st.Paused {
			sb.WriteString("game: paused (menu is open)\n")
		} else {
			sb.WriteString("game: running\n")
		}
	} else {
		sb.WriteString("ROM: none (no ROM is running)\n")
	}
	if st.ScriptActive {
		fmt.Fprintf(&sb, "input script: playing (%v/%v frames)\n", st.ScriptFrame, st.ScriptTotal)
	}
	if st.MenuVisible {
		fmt.Fprintf(&sb, "menu: %v\n", st.MenuTitle)
		for _, it := range st.MenuItems {
			fmt.Fprintf(&sb, "  - %v\n", it)
		}
	}
	if st.MenuMessage != "" {
		fmt.Fprintf(&sb, "message: %v\n", st.MenuMessage)
	}
	return strings.TrimRight(sb.String(), "\n")
}

// parseButtons ... ボタンの名前を Buttons にする（大文字小文字は問わない）
func parseButtons(names []string) (launcher.Buttons, error) {
	var b launcher.Buttons
	for _, n := range names {
		v, err := launcher.ParseButton(strings.ToUpper(strings.TrimSpace(n)))
		if err != nil {
			return 0, fmt.Errorf("failed to parse buttons: %w", err)
		}
		b |= v
	}
	return b, nil
}

// MillisToFrames ... 押す長さ（ミリ秒）をフレーム数にする。1 フレームより短くはしない
func MillisToFrames(ms int) int {
	f := int(math.Round(float64(ms) * framesPerSecond / 1000))
	if f < 1 {
		return 1
	}
	return f
}

func textResult(format string, args ...any) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf(format, args...)}}}
}

func (h *handlers) screenshot(ctx context.Context, _ *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, any, error) {
	res, err := h.screenResult(ctx)
	return res, nil, err
}

func (h *handlers) press(ctx context.Context, _ *mcp.CallToolRequest, in pressInput) (*mcp.CallToolResult, any, error) {
	b, err := parseButtons(in.Buttons)
	if err != nil {
		return nil, nil, err
	}
	if b == 0 {
		return nil, nil, errors.New("failed to press buttons, no buttons are given")
	}
	if in.Duration < 1 || in.Duration > MaxPressMillis {
		return nil, nil, fmt.Errorf("failed to press buttons, duration_ms must be 1 to %v; duration_ms: %v", MaxPressMillis, in.Duration)
	}
	if err := h.c.Press(ctx, b, MillisToFrames(in.Duration)); err != nil {
		return nil, nil, fmt.Errorf("failed to press buttons: %w", err)
	}
	res, err := h.screenResult(ctx)
	return res, nil, err
}

func (h *handlers) hold(ctx context.Context, _ *mcp.CallToolRequest, in holdInput) (*mcp.CallToolResult, any, error) {
	b, err := parseButtons(in.Buttons)
	if err != nil {
		return nil, nil, err
	}
	if err := h.c.Hold(ctx, b); err != nil {
		return nil, nil, fmt.Errorf("failed to hold buttons: %w", err)
	}
	if b == 0 {
		return textResult("released all buttons"), nil, nil
	}
	return textResult("holding: %v", strings.Join(b.Names(), " ")), nil, nil
}

func (h *handlers) pause(ctx context.Context, _ *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, any, error) {
	if err := h.c.Pause(ctx); err != nil {
		return nil, nil, fmt.Errorf("failed to pause: %w", err)
	}
	return textResult("paused"), nil, nil
}

func (h *handlers) resume(ctx context.Context, _ *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, any, error) {
	if err := h.c.Resume(ctx); err != nil {
		return nil, nil, fmt.Errorf("failed to resume: %w", err)
	}
	return textResult("resumed"), nil, nil
}

func (h *handlers) openROM(ctx context.Context, _ *mcp.CallToolRequest, in pathInput) (*mcp.CallToolResult, any, error) {
	if err := h.c.OpenROM(ctx, in.Path); err != nil {
		return nil, nil, fmt.Errorf("failed to open rom: %w", err)
	}
	return textResult("opened: %v", in.Path), nil, nil
}

func (h *handlers) listROMs(ctx context.Context, _ *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, any, error) {
	list, err := h.c.ListROMs(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to list roms: %w", err)
	}
	var sb strings.Builder
	sb.WriteString("recent ROMs:\n")
	writeList(&sb, list.Recent)
	if list.Folder == "" {
		sb.WriteString("ROM folder: not set")
	} else {
		fmt.Fprintf(&sb, "ROM folder: %v\n", list.Folder)
		writeList(&sb, list.FolderROM)
	}
	return textResult("%v", strings.TrimRight(sb.String(), "\n")), nil, nil
}

func writeList(sb *strings.Builder, items []string) {
	if len(items) == 0 {
		sb.WriteString("  (none)\n")
		return
	}
	for _, it := range items {
		fmt.Fprintf(sb, "  - %v\n", it)
	}
}

func (h *handlers) powerCycle(ctx context.Context, _ *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, any, error) {
	if err := h.c.PowerCycle(ctx); err != nil {
		return nil, nil, fmt.Errorf("failed to power cycle: %w", err)
	}
	return textResult("power cycled"), nil, nil
}

func (h *handlers) playScript(ctx context.Context, _ *mcp.CallToolRequest, in scriptInput) (*mcp.CallToolResult, any, error) {
	if err := h.c.PlayScript(ctx, in.Path, in.FromPowerOn); err != nil {
		return nil, nil, fmt.Errorf("failed to play script: %w", err)
	}
	return textResult("playing: %v", in.Path), nil, nil
}

func (h *handlers) stopScript(ctx context.Context, _ *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, any, error) {
	if err := h.c.StopScript(ctx); err != nil {
		return nil, nil, fmt.Errorf("failed to stop script: %w", err)
	}
	return textResult("stopped the input script"), nil, nil
}

func (h *handlers) saveState(ctx context.Context, _ *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, any, error) {
	path, err := h.c.SaveState(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to save state: %w", err)
	}
	return textResult("saved: %v", path), nil, nil
}

func (h *handlers) listStates(ctx context.Context, _ *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, any, error) {
	paths, err := h.c.ListStates(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to list states: %w", err)
	}
	var sb strings.Builder
	sb.WriteString("state files:\n")
	writeList(&sb, paths)
	return textResult("%v", strings.TrimRight(sb.String(), "\n")), nil, nil
}

func (h *handlers) loadState(ctx context.Context, _ *mcp.CallToolRequest, in loadStateInput) (*mcp.CallToolResult, any, error) {
	if err := h.c.LoadState(ctx, in.Path, in.ScriptPath); err != nil {
		return nil, nil, fmt.Errorf("failed to load state: %w", err)
	}
	if in.ScriptPath != "" {
		return textResult("loaded: %v, playing: %v", in.Path, in.ScriptPath), nil, nil
	}
	return textResult("loaded: %v", in.Path), nil, nil
}
