package frontend

import (
	"fmt"
	"nes-go/pkg/launcher"
	"reflect"
	"testing"
)

// recordWindow は、ウィンドウへの設定を順に覚える。fullscreen は IsFullscreen が返す実際の状態
type recordWindow struct {
	calls      []string
	fullscreen bool
}

func (w *recordWindow) IsFullscreen() bool {
	return w.fullscreen
}

func (w *recordWindow) SetSize(width, height int) {
	w.calls = append(w.calls, fmt.Sprintf("size %dx%d", width, height))
}

func (w *recordWindow) SetFullscreen(on bool) {
	w.fullscreen = on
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
				if _, changed := a.apply(d); changed {
					t.Errorf("wrong changed\ngot : true\nwant: false")
				}
			}
			if !reflect.DeepEqual(w.calls, tt.want) {
				t.Errorf("wrong calls\ngot : %#v\nwant: %#v", w.calls, tt.want)
			}
		})
	}
}

func TestDisplayApplierFollowsOS(t *testing.T) {
	tests := []struct {
		name         string
		waitFrames   int // OS がフルスクリーンを抜けたあと、apply を呼ぶ回数
		wantChanged  bool
		wantNoResend bool // 変わったと返したあと、同じ設定でフルスクリーンにし直さない
	}{
		{
			name:       "when os leaves fullscreen right after switching, wait for it to settle",
			waitFrames: 1,
		},
		{
			name:         "when os leaves fullscreen after settling, report it and do not switch back",
			waitFrames:   fullscreenSettleFrames + 1,
			wantChanged:  true,
			wantNoResend: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &recordWindow{}
			a := displayApplier{window: w}
			d := launcher.Display{WindowScale: 2.5, Fullscreen: true}
			a.apply(d)
			// OS の操作でフルスクリーンを抜けた
			w.fullscreen = false
			var gotFullscreen, gotChanged bool
			for range tt.waitFrames {
				if f, c := a.apply(d); c {
					gotFullscreen, gotChanged = f, c
					break
				}
			}
			if gotChanged != tt.wantChanged || gotFullscreen {
				t.Errorf("wrong result\ngot : fullscreen=%v changed=%v\nwant: fullscreen=false changed=%v", gotFullscreen, gotChanged, tt.wantChanged)
			}
			if !tt.wantNoResend {
				return
			}
			before := len(w.calls)
			a.apply(launcher.Display{WindowScale: 2.5, Fullscreen: false})
			if len(w.calls) != before {
				t.Errorf("wrong calls after change\ngot : %#v\nwant: no new calls", w.calls[before:])
			}
		})
	}
}
