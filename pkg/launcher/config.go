package launcher

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
)

// MaxRecentROMs ... 最近使った ROM として覚えておく数
const MaxRecentROMs = 10

// Config ... 起動をまたいで覚えておく設定
type Config struct {
	RecentROMs []string `json:"recent_roms"` // 最近使った ROM の絶対パス。新しい順
	ROMDir     string   `json:"rom_dir"`     // ROM を置いているフォルダ。メニューに .nes の一覧を出す

	// 画面の設定（メニューの「設定」で変える）。書いていなければ既定値を使う（Display）
	WindowScale float64 `json:"window_scale,omitempty"` // ウィンドウの大きさ（NES の解像度の何倍か）。0 なら DefaultWindowScale
	ShowFPS     *bool   `json:"show_fps,omitempty"`     // FPS を左上に出すか。nil なら DefaultShowFPS
	Fullscreen  bool    `json:"fullscreen,omitempty"`   // フルスクリーンにするか
}

// DefaultWindowScale ... 設定が無いときのウィンドウの大きさ（NES の解像度の何倍か）
const DefaultWindowScale = 2.5

// DefaultShowFPS ... 設定が無いときに FPS を出すか
const DefaultShowFPS = true

// WindowScales ... 設定で選べるウィンドウの大きさ（NES の解像度の何倍か）
var WindowScales = []float64{1, 1.5, 2, 2.5, 3, 3.5, 4}

// Display ... 画面の設定。Config の書いていない値・範囲外の値を既定値で埋めたもの
type Display struct {
	WindowScale float64 // ウィンドウの大きさ（NES の解像度の何倍か）
	ShowFPS     bool    // FPS を左上に出すか
	Fullscreen  bool    // フルスクリーンにするか
}

// Display ... 画面の設定を、書いていない値・範囲外の値を既定値で埋めて返す（手で書き換えた設定ファイルでも、画面が消えるほど小さくしない）。
// 一覧に無い倍率は、一覧のいちばん近いものにする（設定の画面でいまの大きさが分かるように）
func (c *Config) Display() Display {
	d := Display{WindowScale: DefaultWindowScale, ShowFPS: DefaultShowFPS, Fullscreen: c.Fullscreen}
	if c.WindowScale >= WindowScales[0] && c.WindowScale <= WindowScales[len(WindowScales)-1] {
		d.WindowScale = nearestScale(c.WindowScale)
	}
	if c.ShowFPS != nil {
		d.ShowFPS = *c.ShowFPS
	}
	return d
}

// LoadConfig ... path の設定を読む。ファイルが無ければ空の設定を返す
func LoadConfig(path string) (*Config, error) {
	c := &Config{}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, fmt.Errorf("failed to read config; path: %v: %w", path, err)
	}
	c, err = parseConfig(b)
	if err != nil {
		return c, fmt.Errorf("failed to parse config; path: %v: %w", path, err)
	}
	return c, nil
}

// parseConfig ... 設定の JSON を読む。読めなければ空の設定とエラーを返す
func parseConfig(b []byte) (*Config, error) {
	c := &Config{}
	if err := json.Unmarshal(b, c); err != nil {
		return &Config{}, fmt.Errorf("failed to decode config: %w", err)
	}
	return c, nil
}

// Save ... path に設定を書く。フォルダが無ければ作る
func (c *Config) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("failed to make config dir; path: %v: %w", path, err)
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to encode config: %w", err)
	}
	// 書いている途中で落ちても壊れないよう、別のファイルに書いてから置き換える
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return fmt.Errorf("failed to write config; path: %v: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("failed to replace config; path: %v: %w", path, err)
	}
	return nil
}

// AddRecent ... romPath を最近使った ROM の先頭に入れる。同じパスは先頭へ移し、MaxRecentROMs を超えた古いものは捨てる
func (c *Config) AddRecent(romPath string) {
	list := []string{romPath}
	for _, p := range c.RecentROMs {
		if p != romPath {
			list = append(list, p)
		}
	}
	if len(list) > MaxRecentROMs {
		list = list[:MaxRecentROMs]
	}
	c.RecentROMs = list
}

// RemoveRecent ... romPath を最近使った ROM から外す
func (c *Config) RemoveRecent(romPath string) {
	list := []string{}
	for _, p := range c.RecentROMs {
		if p != romPath {
			list = append(list, p)
		}
	}
	c.RecentROMs = list
}

// nearestScale ... WindowScales のうち scale にいちばん近いもの（同じだけ離れていれば小さいほう）
func nearestScale(scale float64) float64 {
	best := WindowScales[0]
	for _, s := range WindowScales {
		if math.Abs(s-scale) < math.Abs(best-scale) {
			best = s
		}
	}
	return best
}
