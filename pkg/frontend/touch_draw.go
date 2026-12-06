package frontend

import (
	"image/color"
	"nes-go/pkg/domain"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// 画面のコントローラーの色。ファミコンのコントローラーのように、黒い十字キー・赤い丸ボタン・クリーム色の文字にする
var (
	padCream      = color.RGBA{0xe6, 0xd8, 0xb0, 0xff}
	padPlate      = color.RGBA{0x3a, 0x34, 0x2c, 0xff}
	padBlack      = color.RGBA{0x14, 0x14, 0x14, 0xff}
	padBlackPress = color.RGBA{0x60, 0x60, 0x60, 0xff}
	padRed        = color.RGBA{0xb4, 0x1e, 0x24, 0xff}
	padRedPress   = color.RGBA{0xff, 0x55, 0x55, 0xff}
	padRotate     = color.RGBA{0x00, 0x00, 0x00, 0xf0}
)

// drawTouch ... a.center（ゲーム画面とメニュー）を中央に置き、左右にコントローラーを描く
func (a *App) drawTouch(screen *ebiten.Image) {
	t := a.touch.layout
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(t.game.w/appWidth, t.game.h/appHeight)
	op.GeoM.Translate(t.game.x, t.game.y)
	screen.DrawImage(a.center, op)

	s := a.touchButtons
	a.drawPill(screen, t.menu, "メニュー", false, padPlate)
	a.drawDpad(screen, t.dpad, s)
	a.drawRoundButton(screen, t.b, "B", s.has(domain.ButtonTypeB))
	a.drawRoundButton(screen, t.a, "A", s.has(domain.ButtonTypeA))
	a.drawLabel(screen, "SELECT", t.sel.x+t.sel.w/2, t.sel.y-lineHeight)
	a.drawLabel(screen, "START", t.start.x+t.start.w/2, t.start.y-lineHeight)
	a.drawPill(screen, t.sel, "", s.has(domain.ButtonTypeSelect), padBlack)
	a.drawPill(screen, t.start, "", s.has(domain.ButtonTypeStart), padBlack)

	if t.portrait {
		vector.FillRect(screen, 0, 0, float32(t.width), float32(t.height), padRotate, false)
		a.drawLabel(screen, "横向きにしてください", t.width/2, t.height/2-lineHeight)
		a.drawLabel(screen, "（画面を横にすると遊べます）", t.width/2, t.height/2)
	}
}

// drawDpad ... 十字キー。押している向きの腕を明るくする
func (a *App) drawDpad(screen *ebiten.Image, c circle, s buttonSet) {
	vector.FillCircle(screen, float32(c.x), float32(c.y), float32(c.r*1.15), padPlate, true)
	arm := c.r * 0.36 // 腕の太さの半分
	cx, cy, r := float32(c.x), float32(c.y), float32(c.r)
	w := float32(arm)
	vector.FillRect(screen, cx-r, cy-w, r*2, w*2, padBlack, false)
	vector.FillRect(screen, cx-w, cy-r, w*2, r*2, padBlack, false)
	arms := []struct {
		button     domain.ButtonType
		x, y, w, h float32
	}{
		{domain.ButtonTypeUp, cx - w, cy - r, w * 2, r - w},
		{domain.ButtonTypeDown, cx - w, cy + w, w * 2, r - w},
		{domain.ButtonTypeLeft, cx - r, cy - w, r - w, w * 2},
		{domain.ButtonTypeRight, cx + w, cy - w, r - w, w * 2},
	}
	for _, m := range arms {
		if s.has(m.button) {
			vector.FillRect(screen, m.x, m.y, m.w, m.h, padBlackPress, false)
		}
	}
	vector.StrokeCircle(screen, cx, cy, w*0.6, 2, padPlate, true)
}

// drawRoundButton ... A・B の丸いボタン。文字はボタンの右下に置く（ファミコンのコントローラーと同じ）
func (a *App) drawRoundButton(screen *ebiten.Image, c circle, label string, pressed bool) {
	vector.FillCircle(screen, float32(c.x), float32(c.y), float32(c.r*1.12), padCream, true)
	clr := padRed
	if pressed {
		clr = padRedPress
	}
	vector.FillCircle(screen, float32(c.x), float32(c.y), float32(c.r), clr, true)
	a.drawLabel(screen, label, c.x+c.r*0.7, c.y+c.r*1.1)
}

// drawPill ... 角の丸い横長のボタン（SELECT・START・メニュー）
func (a *App) drawPill(screen *ebiten.Image, r rect, label string, pressed bool, clr color.RGBA) {
	if pressed {
		clr = padBlackPress
	}
	h := float32(r.h) / 2
	x, y, w := float32(r.x), float32(r.y), float32(r.w)
	vector.FillCircle(screen, x+h, y+h, h, clr, true)
	vector.FillCircle(screen, x+w-h, y+h, h, clr, true)
	vector.FillRect(screen, x+h, y, w-h*2, h*2, clr, false)
	if label != "" {
		a.drawLabel(screen, label, r.x+r.w/2, r.y+(r.h-lineHeight)/2)
	}
}

// drawLabel ... 1行ぶんの文字を、上端が y の行の中で、x を中心にして描く
func (a *App) drawLabel(screen *ebiten.Image, s string, x, y float64) {
	a.drawText(screen, s, x-textWidth(s, a.face)/2, y, padCream)
}
