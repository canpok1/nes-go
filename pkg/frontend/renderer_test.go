package frontend

import (
	"image/color"
	"nes-go/pkg/domain"
	"testing"
)

func TestRendererRenderWaitFrame(t *testing.T) {
	tests := []struct {
		name      string
		waitFrame bool
		wantWait  bool // 次のフレームの時刻が決まる（= フレームの時刻まで待つ）か
	}{
		{
			name:      "when waitFrame is true, Render paces by frame time",
			waitFrame: true,
			wantWait:  true,
		},
		{
			// 音を鳴らすときは AudioPlayer が速さを合わせるので、Render は待たない
			name:      "when waitFrame is false, Render does not wait",
			waitFrame: false,
			wantWait:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// NewRenderer は ebiten の画像を作るので使わず、待つかどうかに関わるフィールドだけで作る
			r := &Renderer{waitFrame: tt.waitFrame}
			images := make([][]color.RGBA, domain.ResolutionHeight)
			for y := range images {
				images[y] = make([]color.RGBA, domain.ResolutionWidth)
			}
			if err := r.Render(&domain.Screen{Images: images}); err != nil {
				t.Fatalf("failed to render\nerr: %v", err)
			}
			if got := !r.nextFrameTime.IsZero(); got != tt.wantWait {
				t.Errorf("wrong wait\ngot : %v\nwant: %v", got, tt.wantWait)
			}
		})
	}
}
