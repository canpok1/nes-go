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
	IsFullscreen() bool
}

// ebitenWindow ... ebiten のウィンドウ
type ebitenWindow struct{}

// SetSize ... ウィンドウの大きさを変える
func (ebitenWindow) SetSize(width, height int) {
	ebiten.SetWindowSize(width, height)
}

// SetFullscreen ... フルスクリーンにするか
func (ebitenWindow) SetFullscreen(on bool) {
	ebiten.SetFullscreen(on)
}

// IsFullscreen ... いまフルスクリーンか
func (ebitenWindow) IsFullscreen() bool {
	return ebiten.IsFullscreen()
}

// fullscreenSettleFrames ... フルスクリーンを切り替えてから、実際の状態を見るまで待つゲームループの回数（OS が切り替え終わるまで待つ）
const fullscreenSettleFrames = 60

// displayApplier ... 画面の設定のうち、ウィンドウの大きさとフルスクリーンを、変わったときだけウィンドウに反映する
// （毎フレーム同じ値を設定し直さないため）。ブラウザではページがキャンバスの大きさを決めるので、何もしない
type displayApplier struct {
	window  window
	browser bool // ブラウザで動かしている

	applied    launcher.Display // 前に反映した設定
	hasApplied bool             // applied に値がある
	settle     int              // フルスクリーンを切り替えてから、実際の状態を見るまでの残りの回数
}

// apply ... d が前に反映したものと違えば、ウィンドウに反映する。
// 設定を変えずに OS の操作（macOS の緑のボタンなど）でフルスクリーンが変わっていたら、実際の状態を返す（changed が true）。
// 呼び出し側はそれを設定に保存する（設定の画面の表示と、次に起動したときの状態を合わせるため）
func (a *displayApplier) apply(d launcher.Display) (fullscreen bool, changed bool) {
	if a.browser || a.window == nil {
		return false, false
	}
	if !a.hasApplied || a.applied.WindowScale != d.WindowScale {
		a.window.SetSize(windowSize(d.WindowScale))
	}
	if !a.hasApplied || a.applied.Fullscreen != d.Fullscreen {
		a.window.SetFullscreen(d.Fullscreen)
		a.settle = fullscreenSettleFrames
	}
	a.applied, a.hasApplied = d, true

	if a.settle > 0 {
		a.settle--
		return false, false
	}
	if actual := a.window.IsFullscreen(); actual != d.Fullscreen {
		// 呼び出し側が設定を actual に変えるので、次の apply では切り替え直さない
		a.applied.Fullscreen = actual
		return actual, true
	}
	return false, false
}

// windowSize ... NES の解像度の scale 倍のウィンドウの大きさ
func windowSize(scale float64) (int, int) {
	return int(float64(domain.ResolutionWidth) * scale), int(float64(domain.ResolutionHeight) * scale)
}

// isBrowser ... ブラウザ（WebAssembly）で動かしているか
func isBrowser() bool {
	return runtime.GOOS == "js"
}
