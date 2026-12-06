package component_test

// PPU レジスタの部品の、現状の振る舞いを固定するテスト。
// 実機と違う振る舞い（既知のバグ）もそのまま期待値にしており、該当するケースには
// 「現状の振る舞い（実機と異なる）」とコメントで書いている。

import (
	"nes-go/pkg/domain"
	"nes-go/pkg/impl/component"
	"reflect"
	"testing"
)

func TestPPUAddrSet(t *testing.T) {
	tests := []struct {
		name      string
		writes    []byte
		wantFull  domain.Address
		wantByte  byte
		increment uint16 // 書き込みのあとに Increment する量（0 ならしない）
	}{
		{
			name:     "when write once, full address is not updated and ToByte returns the high byte",
			writes:   []byte{0x21},
			wantFull: 0x0000,
			wantByte: 0x21,
		},
		{
			name:     "when write twice, full address is high<<8|low and ToByte returns the low byte",
			writes:   []byte{0x21, 0x08},
			wantFull: 0x2108,
			wantByte: 0x08,
		},
		{
			name:     "when write 3 times, full address keeps the previous value",
			writes:   []byte{0x21, 0x08, 0x3F},
			wantFull: 0x2108,
			wantByte: 0x3F,
		},
		{
			name:     "when write 4 times, full address is made from the 3rd and 4th writes",
			writes:   []byte{0x21, 0x08, 0x3F, 0x10},
			wantFull: 0x3F10,
			wantByte: 0x10,
		},
		{
			// 現状の振る舞い（実機と異なる）: 上位バイトを 6 ビット（0x3F）でマスクしない
			name:     "when write 0xA6,0x54, full address is 0xA654 without 14-bit mask (known bug)",
			writes:   []byte{0xA6, 0x54},
			wantFull: 0xA654,
			wantByte: 0x54,
		},
		{
			name:      "when increment by 32 after 0x2108, full address is 0x2128",
			writes:    []byte{0x21, 0x08},
			increment: 32,
			wantFull:  0x2128,
			wantByte:  0x08,
		},
		{
			// 現状の振る舞い（実機と異なる）: インクリメントで 0x3FFF を超えても折り返さない
			name:      "when increment by 1 after 0x3FFF, full address is 0x4000 (known bug)",
			writes:    []byte{0x3F, 0xFF},
			increment: 1,
			wantFull:  0x4000,
			wantByte:  0xFF,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := &component.PPUAddr{}
			for _, d := range tt.writes {
				a.Set(d)
			}
			if tt.increment != 0 {
				a.Increment(tt.increment)
			}

			if got := a.ToFullAddress(); got != tt.wantFull {
				t.Errorf("wrong full address\ngot : %#v\nwant: %#v", got, tt.wantFull)
			}
			if got := a.ToByte(); got != tt.wantByte {
				t.Errorf("wrong byte\ngot : %#v\nwant: %#v", got, tt.wantByte)
			}
		})
	}
}

func TestPPUCtrlUpdateAll(t *testing.T) {
	tests := []struct {
		name     string
		data     byte
		want     component.PPUCtrl
		wantByte byte
	}{
		{
			name:     "when data is 0x00, all fields are zero",
			data:     0x00,
			want:     component.PPUCtrl{},
			wantByte: 0x00,
		},
		{
			name:     "when data is 0x80, NMIEnable is true",
			data:     0x80,
			want:     component.PPUCtrl{NMIEnable: true},
			wantByte: 0x80,
		},
		{
			name:     "when data is 0x10, BackgroundPatternTableIndex is 1",
			data:     0x10,
			want:     component.PPUCtrl{BackgroundPatternTableIndex: 1},
			wantByte: 0x10,
		},
		{
			name:     "when data is 0x08, SpritePatternTableIndex is 1",
			data:     0x08,
			want:     component.PPUCtrl{SpritePatternTableIndex: 1},
			wantByte: 0x08,
		},
		{
			// 現状の振る舞い（実機と異なる）: ビット 2 を VRAM のインクリメント量と SpriteTileSelect の両方に使う。
			// 実機のビット 2 はインクリメント量だけで、スプライトサイズ（8x16）はビット 5
			name:     "when data is 0x04, VRAMAddressIncrementMode is 1 and SpriteTileSelect is true (known bug)",
			data:     0x04,
			want:     component.PPUCtrl{VRAMAddressIncrementMode: 1, SpriteTileSelect: true},
			wantByte: 0x04,
		},
		{
			// 現状の振る舞い（実機と異なる）: ネームテーブル（ビット 0〜1）は NameTableIndex に入らない
			// （ネームテーブルの選択は PPUInternalRegisters の t に入る）
			name:     "when data is 0x03, NameTableIndex is not updated",
			data:     0x03,
			want:     component.PPUCtrl{},
			wantByte: 0x00,
		},
		{
			// 現状の振る舞い（実機と異なる）: ビット 5（スプライトサイズ）とビット 6 は保持しない
			name:     "when data is 0x60, no fields are updated (known bug)",
			data:     0x60,
			want:     component.PPUCtrl{},
			wantByte: 0x00,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := &component.PPUCtrl{}
			got.UpdateAll(tt.data)

			if !reflect.DeepEqual(*got, tt.want) {
				t.Errorf("wrong fields\ngot : %#v\nwant: %#v", *got, tt.want)
			}
			if b := got.ToByte(); b != tt.wantByte {
				t.Errorf("wrong byte\ngot : %#v\nwant: %#v", b, tt.wantByte)
			}
		})
	}
}

func TestPPUMaskUpdateAll(t *testing.T) {
	tests := []struct {
		name string
		data byte
		want component.PPUMask
	}{
		{
			name: "when data is 0x00, all fields are zero",
			data: 0x00,
			want: component.PPUMask{},
		},
		{
			name: "when data is 0x18, EnableSprite and EnableBackground are true",
			data: 0x18,
			want: component.PPUMask{EnableSprite: true, EnableBackground: true},
		},
		{
			name: "when data is 0xFF, all flags are set",
			data: 0xFF,
			want: component.PPUMask{
				EmphasizeB:            true,
				EmphasizeG:            true,
				EmphasizeR:            true,
				EnableSprite:          true,
				EnableBackground:      true,
				DisableSpriteMask:     true,
				DisableBackgroundMask: true,
				DisplayType:           1,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := &component.PPUMask{}
			got.UpdateAll(tt.data)

			if !reflect.DeepEqual(*got, tt.want) {
				t.Errorf("wrong fields\ngot : %#v\nwant: %#v", *got, tt.want)
			}
			if b := got.ToByte(); b != tt.data {
				t.Errorf("wrong byte\ngot : %#v\nwant: %#v", b, tt.data)
			}
		})
	}
}

func TestPPUScrollSet(t *testing.T) {
	tests := []struct {
		name        string
		writes      []byte
		wantVOffset byte
		wantHOffset byte
		wantByte    byte
	}{
		{
			name:        "when write once, offsets are not updated and ToByte returns the 1st value",
			writes:      []byte{0x12},
			wantVOffset: 0x00,
			wantHOffset: 0x00,
			wantByte:    0x12,
		},
		{
			// 1回目の値（実機では X スクロール）が vOffset、2回目の値（実機では Y スクロール）が hOffset に入る
			name:        "when write twice, vOffset is the 1st value and hOffset is the 2nd value",
			writes:      []byte{0x12, 0x34},
			wantVOffset: 0x12,
			wantHOffset: 0x34,
			wantByte:    0x34,
		},
		{
			name:        "when write 3 times, offsets keep the previous values",
			writes:      []byte{0x12, 0x34, 0x56},
			wantVOffset: 0x12,
			wantHOffset: 0x34,
			wantByte:    0x56,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &component.PPUScroll{}
			for _, d := range tt.writes {
				s.Set(d)
			}

			if got := s.GetVOffset(); got != tt.wantVOffset {
				t.Errorf("wrong vOffset\ngot : %#v\nwant: %#v", got, tt.wantVOffset)
			}
			if got := s.GetHOffset(); got != tt.wantHOffset {
				t.Errorf("wrong hOffset\ngot : %#v\nwant: %#v", got, tt.wantHOffset)
			}
			if got := s.ToByte(); got != tt.wantByte {
				t.Errorf("wrong byte\ngot : %#v\nwant: %#v", got, tt.wantByte)
			}
		})
	}
}

func TestPPUStatusToByte(t *testing.T) {
	tests := []struct {
		name   string
		status component.PPUStatus
		want   byte
	}{
		{
			name:   "when VBlank has not started, return 0x00",
			status: component.PPUStatus{VBlankHasStarted: false},
			want:   0x00,
		},
		{
			// 現状の振る舞い: スプライト0ヒット（ビット 6）とスプライトオーバーフロー（ビット 5）は未実装
			name:   "when VBlank has started, return 0x80",
			status: component.PPUStatus{VBlankHasStarted: true},
			want:   0x80,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.status.ToByte(); got != tt.want {
				t.Errorf("wrong byte\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}
