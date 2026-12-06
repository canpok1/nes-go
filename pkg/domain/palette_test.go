package domain

import "testing"

func TestGetSystemColor(t *testing.T) {
	tests := []struct {
		name  string
		index byte
		want  [3]uint8
	}{
		{
			name:  "when index is 0x01, return color 0x01",
			index: 0x01,
			want:  [3]uint8{0x00, 0x3D, 0xA6},
		},
		{
			// パレットの値は 6 ビットなので、上位2ビットは無視する
			name:  "when index is 0xC1, return color 0x01",
			index: 0xC1,
			want:  [3]uint8{0x00, 0x3D, 0xA6},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, g, b := GetSystemColor(tt.index)
			if got := [3]uint8{r, g, b}; got != tt.want {
				t.Errorf("wrong color\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}
