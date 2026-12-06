package component_test

import (
	"nes-go/pkg/impl/component"
	"testing"
)

func TestBackgroundControllerMakePixel(t *testing.T) {
	tests := []struct {
		name          string
		shifts        int
		fineX         uint8
		wantPaletteNo byte
		wantPixel     byte
	}{
		// 1枚目: 下位 0x80・上位 0x80（左端だけ値 3）、パレット 1。2枚目: 下位 0x01（右端だけ値 1）、パレット 2
		{name: "when no shift and fine X 0, return left edge of 1st tile", shifts: 0, fineX: 0, wantPaletteNo: 1, wantPixel: 3},
		{name: "when shifted once, return 2nd pixel of 1st tile (transparent)", shifts: 1, fineX: 0, wantPaletteNo: 1, wantPixel: 0},
		{name: "when fine X is 7 and no shift, return right edge of 1st tile (transparent)", shifts: 0, fineX: 7, wantPaletteNo: 1, wantPixel: 0},
		{name: "when fine X is 7 and shifted 8 times, return right edge of 2nd tile", shifts: 8, fineX: 7, wantPaletteNo: 2, wantPixel: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := component.NewBackgroundController()
			b.NextTilePatternL, b.NextTilePatternH, b.NextAttribute = 0x80, 0x80, 1
			b.SetupNextData()
			for i := 0; i < 8; i++ {
				b.Shift()
			}
			b.NextTilePatternL, b.NextTilePatternH, b.NextAttribute = 0x01, 0x00, 2
			b.SetupNextData()
			for i := 0; i < tt.shifts; i++ {
				b.Shift()
			}

			paletteNo, pixel := b.MakePixel(tt.fineX)
			if paletteNo != tt.wantPaletteNo || pixel != tt.wantPixel {
				t.Errorf("wrong pixel\ngot : palette=%v pixel=%v\nwant: palette=%v pixel=%v", paletteNo, pixel, tt.wantPaletteNo, tt.wantPixel)
			}
		})
	}
}
