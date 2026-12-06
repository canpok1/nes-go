//go:build !js

package main

import (
	"nes-go/pkg/frontend"
	"nes-go/pkg/launcher"
	"nes-go/pkg/log"
	"os"
	"path/filepath"
)

// setupPlatform ... デスクトップでは ROM をパスで開き、設定をユーザーの設定フォルダに保存する
func setupPlatform(_ *frontend.App, opts *launcher.Options) {
	opts.ConfigPath = configPath()
	opts.HomeDir = homeDir()
}

// configPath ... 設定（最近使った ROM・ROM のフォルダ）を保存するファイル。決められなければ空（保存しない）
func configPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		log.Warn("config is not saved: %v", err)
		return ""
	}
	return filepath.Join(dir, "nes-go", "config.json")
}

func homeDir() string {
	dir, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return dir
}
