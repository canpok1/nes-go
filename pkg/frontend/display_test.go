package frontend

import (
	"fmt"
	"nes-go/pkg/launcher"
	"reflect"
	"testing"
)

// recordWindow は、ウィンドウへの設定を順に覚える
type recordWindow struct {
	calls []string
}

func (w *recordWindow) SetSize(width, height int) {
	w.calls = append(w.calls, fmt.Sprintf("size %dx%d", width, height))
}

func (w *recordWindow) SetFullscreen(on bool) {
	w.calls = append(w.calls, fmt.Sprintf("fullscreen %v", on))
}

func TestDisplayApplier(t *testing.T) {
	tests := []struct {
		name     string
		browser  bool
		displays []launcher.Display // 順に apply する
		want     []string
	}{
		{
			name:     "when applied first, set size and fullscreen",
			displays: []launcher.Display{{WindowScale: 2.5}},
			want:     []string{"size 640x600", "fullscreen false"},
		},
		{
			name:     "when nothing changes, do not set again",
			displays: []launcher.Display{{WindowScale: 2.5}, {WindowScale: 2.5, ShowFPS: true}},
			want:     []string{"size 640x600", "fullscreen false"},
		},
		{
			name:     "when size changes, set only size",
			displays: []launcher.Display{{WindowScale: 2.5}, {WindowScale: 1.5}},
			want:     []string{"size 640x600", "fullscreen false", "size 384x360"},
		},
		{
			name:     "when fullscreen changes, set only fullscreen",
			displays: []launcher.Display{{WindowScale: 2.5}, {WindowScale: 2.5, Fullscreen: true}, {WindowScale: 2.5}},
			want:     []string{"size 640x600", "fullscreen false", "fullscreen true", "fullscreen false"},
		},
		{
			name:     "when running in browser, do nothing",
			browser:  true,
			displays: []launcher.Display{{WindowScale: 2.5}, {WindowScale: 4, Fullscreen: true}},
			want:     nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &recordWindow{}
			a := displayApplier{window: w, browser: tt.browser}
			for _, d := range tt.displays {
				a.apply(d)
			}
			if !reflect.DeepEqual(w.calls, tt.want) {
				t.Errorf("wrong calls\ngot : %#v\nwant: %#v", w.calls, tt.want)
			}
		})
	}
}
