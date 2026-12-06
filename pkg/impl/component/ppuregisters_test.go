package component_test

// PPU レジスタの部品のテスト

import (
	"nes-go/pkg/domain"
	"nes-go/pkg/impl/component"
	"reflect"
	"testing"
)

func TestPPUInternalRegistersPPUAddr(t *testing.T) {
	tests := []struct {
		name      string
		writes    []byte
		increment bool // 書き込みのあとに +1 する
		incBy32   bool // +1 の代わりに +32
		want      domain.Address
	}{
		{
			name:   "when write once, v is not updated",
			writes: []byte{0x21},
			want:   0x0000,
		},
		{
			name:   "when write twice, v is high<<8|low",
			writes: []byte{0x21, 0x08},
			want:   0x2108,
		},
		{
			name:   "when write 4 times, v is made from the 3rd and 4th writes",
			writes: []byte{0x21, 0x08, 0x3F, 0x10},
			want:   0x3F10,
		},
		{
			name:   "when write 0xA6,0x54, high byte is masked to 6 bits and v is 0x2654",
			writes: []byte{0xA6, 0x54},
			want:   0x2654,
		},
		{
			name:      "when increment by 32 after 0x2108, v is 0x2128",
			writes:    []byte{0x21, 0x08},
			increment: true,
			incBy32:   true,
			want:      0x2128,
		},
		{
			name:      "when increment by 1 after 0x3FFF, VRAM address wraps to 0x0000",
			writes:    []byte{0x3F, 0xFF},
			increment: true,
			want:      0x0000,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := component.NewPPUInnerRegisters()
			for _, d := range tt.writes {
				r.UpdateByPPUAddr(d)
			}
			if tt.increment {
				ctrl := &component.PPUCtrl{}
				if tt.incBy32 {
					ctrl.VRAMAddressIncrementMode = 1
				}
				r.IncrementV(ctrl)
			}

			if got := r.GetVRAMAddress(); got != tt.want {
				t.Errorf("wrong VRAM address\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}

func TestPPUInternalRegistersPPUScroll(t *testing.T) {
	tests := []struct {
		name      string
		ctrl      byte // 先に PPUCTRL に書く値
		scrolls   []byte
		wantTile  domain.Address // 水平・垂直コピーのあとのタイル番号のアドレス
		wantFineX byte
	}{
		{
			name:      "when scroll x=0x0D and y=0x00, coarse X is 1 and fine X is 5",
			scrolls:   []byte{0x0D, 0x00},
			wantTile:  0x2001,
			wantFineX: 5,
		},
		{
			name:      "when scroll y=0x10 and name table 1, coarse Y is 2 and name table is 0x2400",
			ctrl:      0x01,
			scrolls:   []byte{0x00, 0x10},
			wantTile:  0x2440,
			wantFineX: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := component.NewPPUInnerRegisters()
			r.UpdateByPPUCtrl(tt.ctrl)
			for _, d := range tt.scrolls {
				r.UpdateByPPUScroll(d)
			}
			r.UpdateHorizontalToLeftEdge()
			r.UpdateVerticalToTopEdge()

			if got := r.GetTileIndexAddress(); got != tt.wantTile {
				t.Errorf("wrong tile index address\ngot : %#v\nwant: %#v", got, tt.wantTile)
			}
			if got := r.GetFineX(); got != tt.wantFineX {
				t.Errorf("wrong fine X\ngot : %#v\nwant: %#v", got, tt.wantFineX)
			}
		})
	}
}

func TestPPUInternalRegistersBackgroundAddress(t *testing.T) {
	tests := []struct {
		name          string
		addr          []byte // PPUADDR に書いて v を決める
		patternTblIdx uint8
		tileIndex     byte
		wantAttr      domain.Address
		wantShift     byte
		wantPatternL  domain.Address
	}{
		{
			// v の bit 12〜14（fine Y）は PPUADDR の 0x20 の bit 5 から 2 になる
			name:         "when v is 0x2000, attribute is 0x23C0 top left and pattern is table 0 with fine Y 2",
			addr:         []byte{0x20, 0x00},
			tileIndex:    0x24,
			wantAttr:     0x23C0,
			wantShift:    0,
			wantPatternL: 0x0242,
		},
		{
			// coarse X = 6（右の区画）、coarse Y = 3（下の区画）、ネームテーブル 1
			name:          "when v is 0x2466, attribute is 0x27C1 bottom right and pattern is table 1",
			addr:          []byte{0x24, 0x66},
			patternTblIdx: 1,
			tileIndex:     0x24,
			wantAttr:      0x27C1,
			wantShift:     6,
			wantPatternL:  0x1242,
		},
		{
			// fine Y は v の bit 12〜14（PPUADDR の1回目の bit 4〜5 が fine Y の bit 0〜1）
			name:         "when fine Y is 3, pattern address has fine Y",
			addr:         []byte{0x30, 0x00},
			tileIndex:    0x01,
			wantAttr:     0x23C0,
			wantShift:    0,
			wantPatternL: 0x0013,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := component.NewPPUInnerRegisters()
			for _, d := range tt.addr {
				r.UpdateByPPUAddr(d)
			}

			if got := r.GetAttributeAddress(); got != tt.wantAttr {
				t.Errorf("wrong attribute address\ngot : %#v\nwant: %#v", got, tt.wantAttr)
			}
			if got := r.GetAttributeShift(); got != tt.wantShift {
				t.Errorf("wrong attribute shift\ngot : %#v\nwant: %#v", got, tt.wantShift)
			}
			if got := r.GetTilePatternLowAddress(tt.patternTblIdx, tt.tileIndex); got != tt.wantPatternL {
				t.Errorf("wrong pattern low address\ngot : %#v\nwant: %#v", got, tt.wantPatternL)
			}
			if got := r.GetTilePatternHighAddress(tt.patternTblIdx, tt.tileIndex); got != tt.wantPatternL|0x0008 {
				t.Errorf("wrong pattern high address\ngot : %#v\nwant: %#v", got, tt.wantPatternL|0x0008)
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
			name:     "when data is 0x04, VRAMAddressIncrementMode is 1",
			data:     0x04,
			want:     component.PPUCtrl{VRAMAddressIncrementMode: 1},
			wantByte: 0x04,
		},
		{
			name:     "when data is 0x03, NameTableIndex is 3",
			data:     0x03,
			want:     component.PPUCtrl{NameTableIndex: 3},
			wantByte: 0x03,
		},
		{
			name:     "when data is 0x60, SpriteSize and MasterSlave are 1",
			data:     0x60,
			want:     component.PPUCtrl{SpriteSize: 1, MasterSlave: 1},
			wantByte: 0x60,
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
			name:   "when VBlank has started, return 0x80",
			status: component.PPUStatus{VBlankHasStarted: true},
			want:   0x80,
		},
		{
			name:   "when sprite 0 hit, return 0x40",
			status: component.PPUStatus{SpriteZeroHit: true},
			want:   0x40,
		},
		{
			name:   "when sprite overflow, return 0x20",
			status: component.PPUStatus{SpriteOverflow: true},
			want:   0x20,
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
