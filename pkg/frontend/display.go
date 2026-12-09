package frontend

import (
	"nes-go/pkg/domain"
	"nes-go/pkg/launcher"
	"runtime"

	"github.com/hajimehoshi/ebiten/v2"
)

// window ... ウィンドウの大きさとフルスクリーンを変える先（テストで差し替えるため）
type window interface {
	SetSize(width, height int)
	SetFullscreen(on bool)
}

// ebitenWindow ... ebiten のウィンドウ
type ebitenWindow struct{}

func (ebitenWindow) SetSize(width, height int) {
	ebiten.SetWindowSize(width, height)
}

func (ebitenWindow) SetFullscreen(on bool) {
	ebiten.SetFullscreen(on)
}

// displayApplier ... 画面の設定のうち、ウィンドウの大きさとフルスクリーンを、変わったときだけウィンドウに反映する
// （毎フレーム同じ値を設定し直さないため）。ブラウザではページがキャンバスの大きさを決めるので、何もしない
type displayApplier struct {
	window  window
	browser bool // ブラウザで動かしている
	applied *launcher.Display
}

// apply ... d が前に反映したものと違えば、ウィンドウに反映する
func (a *displayApplier) apply(d launcher.Display) {
	if a.browser || a.window == nil {
		return
	}
	prev := a.applied
	if prev == nil || prev.WindowScale != d.WindowScale {
		a.window.SetSize(windowSize(d.WindowScale))
	}
	if prev == nil || prev.Fullscreen != d.Fullscreen {
		a.window.SetFullscreen(d.Fullscreen)
	}
	a.applied = &d
}

// windowSize ... NES の解像度の scale 倍のウィンドウの大きさ
func windowSize(scale float64) (int, int) {
	return int(float64(domain.ResolutionWidth) * scale), int(float64(domain.ResolutionHeight) * scale)
}

// isBrowser ... ブラウザ（WebAssembly）で動かしているか
func isBrowser() bool {
	return runtime.GOOS == "js"
}
