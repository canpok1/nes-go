package frontend

import (
	"image/color"
	"math"
	"nes-go/pkg/domain"
	"testing"
	"time"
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

func TestRendererCountFrame(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		intervals []time.Duration // 最初のフレームからの各フレームの間隔
		want      float64
	}{
		{
			// 間隔がそろっていなくても、1 秒のあいだのフレーム数で求める（音声で速さを合わせると間隔がそろわない）
			name:      "when frames come unevenly, FPS is average over interval",
			intervals: append(repeatDuration(20, time.Millisecond), repeatDuration(40, 24500*time.Microsecond)...),
			want:      60,
		},
		{
			// 1 秒たつまでは更新しない
			name:      "when less than interval passes, FPS is not updated",
			intervals: repeatDuration(10, 10*time.Millisecond),
			want:      0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &Renderer{}
			now := start
			r.countFrame(now)
			for _, d := range tt.intervals {
				now = now.Add(d)
				r.countFrame(now)
			}
			if math.Abs(r.fps-tt.want) > 0.01 {
				t.Errorf("wrong fps\ngot : %v\nwant: %v", r.fps, tt.want)
			}
		})
	}
}

// repeatDuration は d を n 個並べて返す
func repeatDuration(n int, d time.Duration) []time.Duration {
	ds := make([]time.Duration, n)
	for i := range ds {
		ds[i] = d
	}
	return ds
}
