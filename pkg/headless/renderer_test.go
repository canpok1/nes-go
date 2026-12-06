package headless_test

import (
	"image/color"
	"image/png"
	"nes-go/pkg/domain"
	"nes-go/pkg/headless"
	"os"
	"path/filepath"
	"testing"
)

func makeScreen() *domain.Screen {
	images := make([][]color.RGBA, domain.ResolutionHeight)
	for y := range images {
		images[y] = make([]color.RGBA, domain.ResolutionWidth)
	}
	images[0][1] = color.RGBA{R: 0x10, G: 0x20, B: 0x30, A: 0xFF}
	images[239][255] = color.RGBA{R: 0xFF, G: 0x00, B: 0x80, A: 0xFF}
	return &domain.Screen{Images: images}
}

func TestToImage(t *testing.T) {
	img := headless.ToImage(makeScreen())

	tests := []struct {
		name string
		x, y int
		want color.RGBA
	}{
		{name: "when pixel is Images[0][1], it is at (1, 0)", x: 1, y: 0, want: color.RGBA{R: 0x10, G: 0x20, B: 0x30, A: 0xFF}},
		{name: "when pixel is bottom right, it is at (255, 239)", x: 255, y: 239, want: color.RGBA{R: 0xFF, G: 0x00, B: 0x80, A: 0xFF}},
		{name: "when pixel is not set, it is zero", x: 0, y: 0, want: color.RGBA{}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := img.RGBAAt(test.x, test.y); got != test.want {
				t.Errorf("wrong color\nwant:%#v\ngot :%#v", test.want, got)
			}
		})
	}
}

func TestSavePNG(t *testing.T) {
	dir := t.TempDir()

	tests := []struct {
		name    string
		path    string
		wantErr bool
	}{
		{name: "when directory exists, save png that can be decoded", path: filepath.Join(dir, "a.png")},
		{name: "when directory does not exist, return error", path: filepath.Join(dir, "no-such-dir", "a.png"), wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := headless.SavePNG(test.path, makeScreen())
			if test.wantErr {
				if err == nil {
					t.Errorf("wrong error\nwant:error\ngot :nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error; %v", err)
			}
			f, err := os.Open(test.path)
			if err != nil {
				t.Fatalf("unexpected error; %v", err)
			}
			defer f.Close()
			img, err := png.Decode(f)
			if err != nil {
				t.Fatalf("unexpected error; %v", err)
			}
			r, g, b, _ := img.At(1, 0).RGBA()
			if got := [3]uint32{r >> 8, g >> 8, b >> 8}; got != [3]uint32{0x10, 0x20, 0x30} {
				t.Errorf("wrong color\nwant:%#v\ngot :%#v", [3]uint32{0x10, 0x20, 0x30}, got)
			}
		})
	}
}
