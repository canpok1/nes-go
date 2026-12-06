package launcher

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// MaxRecentROMs ... 最近使った ROM として覚えておく数
const MaxRecentROMs = 10

// Config ... 起動をまたいで覚えておく設定
type Config struct {
	RecentROMs []string `json:"recent_roms"` // 最近使った ROM の絶対パス。新しい順
	ROMDir     string   `json:"rom_dir"`     // ROM を置いているフォルダ。メニューに .nes の一覧を出す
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
