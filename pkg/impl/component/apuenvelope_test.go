package component_test

import (
	"reflect"
	"testing"

	"nes-go/pkg/impl/component"
)

func TestAPUEnvelope(t *testing.T) {
	tests := []struct {
		name    string
		control byte // $4000 などへ書く値
		restart bool // 進める前にスタートフラグを立てるか
		clocks  int  // 四分フレームの回数
		want    []byte
	}{
		{
			// 音量固定なら V をそのまま出す
			name:    "when constant volume, output V",
			control: 0x17,
			restart: true,
			clocks:  3,
			want:    []byte{7, 7, 7},
		},
		{
			// V = 0 なら毎回減衰レベルが 1 減る。15 から始まり 0 で止まる
			name:    "when V is 0 and not loop, decay from 15 to 0 and stay",
			control: 0x00,
			restart: true,
			clocks:  18,
			want:    []byte{15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1, 0, 0, 0},
		},
		{
			// ループなら 0 の次は 15 に戻る
			name:    "when V is 0 and loop, decay level returns to 15 after 0",
			control: 0x20,
			restart: true,
			clocks:  18,
			want:    []byte{15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1, 0, 15, 14},
		},
		{
			// V = 1 なら分周器の周期は 2 四分フレーム
			name:    "when V is 1, decay level decreases every 2 clocks",
			control: 0x01,
			restart: true,
			clocks:  6,
			want:    []byte{15, 15, 14, 14, 13, 13},
		},
		{
			// スタートフラグが立つまでは減衰レベルは 0 のまま
			name:    "when not restarted, output 0",
			control: 0x00,
			clocks:  2,
			want:    []byte{0, 0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := component.NewAPUEnvelope()
			e.WriteControl(tt.control)
			if tt.restart {
				e.Restart()
			}
			var got []byte
			for i := 0; i < tt.clocks; i++ {
				e.Clock()
				got = append(got, e.Output())
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong output\ngot : %v\nwant: %v", got, tt.want)
			}
		})
	}
}
