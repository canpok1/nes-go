//go:build js

package main

import (
	"nes-go/pkg/frontend"
	"nes-go/pkg/launcher"
	"nes-go/pkg/log"
)

// setupPlatform ... ブラウザでは ROM と入力スクリプトをドラッグ&ドロップかファイルを選ぶ画面で受け取り、
// 設定と最近使った ROM の中身を localStorage に置く（web/game.html）
func setupPlatform(app *frontend.App, opts *launcher.Options) {
	storage, err := frontend.NewLocalStorage()
	if err != nil {
		log.Warn("config is not saved: %v", err)
		storage = launcher.NewMemoryStorage()
	}
	picker := frontend.NewFilePicker()
	app.SetFileSource(picker)
	opts.Browser = &launcher.BrowserOptions{Storage: storage, PickFile: picker.Pick}
}
