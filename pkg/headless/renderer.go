package headless

import (
	"fmt"
	"image"
	"image/png"
	"nes-go/pkg/domain"
	"os"
)

// Renderer ... 画面を出さずにフレームを数え、指定したフレームを画像として渡す（domain.Renderer の実装）
type Renderer struct {
	frame   int
	OnFrame func(frame int, s *domain.Screen) error
}

// NewRenderer ... onFrame はフレームごとに呼ばれる（nil なら数えるだけ）
func NewRenderer(onFrame func(frame int, s *domain.Screen) error) *Renderer {
	return &Renderer{OnFrame: onFrame}
}

// Run ... ゲームループを持たないので何もしない
func (r *Renderer) Run() error {
	return nil
}

// Render ...
func (r *Renderer) Render(s *domain.Screen) error {
	r.frame++
	if r.OnFrame != nil {
		if err := r.OnFrame(r.frame, s); err != nil {
			return fmt.Errorf("failed to handle frame; frame: %v: %w", r.frame, err)
		}
	}
	return nil
}

// Frame ... これまでに描画したフレーム数
func (r *Renderer) Frame() int {
	return r.frame
}

// ToImage ... Screen を画像にする
func ToImage(s *domain.Screen) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, domain.ResolutionWidth, domain.ResolutionHeight))
	for y, line := range s.Images {
		for x, c := range line {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// SavePNG ... Screen を PNG で保存する
func SavePNG(path string, s *domain.Screen) (err error) {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("failed to create png; path: %v: %w", path, err)
	}
	defer func() {
		if cerr := f.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("failed to close png; path: %v: %w", path, cerr)
		}
	}()
	if err = png.Encode(f, ToImage(s)); err != nil {
		return fmt.Errorf("failed to encode png; path: %v: %w", path, err)
	}
	return nil
}
