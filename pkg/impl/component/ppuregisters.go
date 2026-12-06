package component

import (
	"fmt"
	"nes-go/pkg/domain"
)

// PPURegisters ...
//
// PPUSCROLL（0x2005）・PPUADDR（0x2006）・PPUDATA（0x2007）のアドレスは内部レジスタ v / t / x / w（PPUInternalRegisters）で持つ
type PPURegisters struct {
	PPUCtrl   *PPUCtrl   // 0x2000	PPUCTRL	W	コントロールレジスタ1	割り込みなどPPUの設定
	PPUMask   *PPUMask   // 0x2001	PPUMASK	W	コントロールレジスタ2	背景イネーブルなどのPPU設定
	PPUStatus *PPUStatus // 0x2002	PPUSTATUS	R	PPUステータス	PPUのステータス
	OAMAddr   byte       // 0x2003	OAMADDR	W	スプライトメモリデータ	書き込むスプライト領域のアドレス
	OAMDMA    byte       // 0x4014  OAMDMA W
}

// NewPPURegisters ...
func NewPPURegisters() *PPURegisters {
	return &PPURegisters{
		PPUCtrl:   &PPUCtrl{},
		PPUMask:   &PPUMask{},
		PPUStatus: &PPUStatus{},
		OAMAddr:   0,
		OAMDMA:    0,
	}
}

// String ...
func (r PPURegisters) String() string {
	return fmt.Sprintf(
		"{PPUCTRL:%#v, PPUMASK:%#v, PPUSTATUS:%#v, OAMADDR:%#v, OAMDMA:%#v}",
		r.PPUCtrl,
		r.PPUMask,
		r.PPUStatus,
		r.OAMAddr,
		r.OAMDMA,
	)
}

// PPUCtrl ... 0x2000 VPHB SINN
type PPUCtrl struct {
	NMIEnable                   bool  // V
	MasterSlave                 uint8 // P
	SpriteSize                  uint8 // H（0: 8x8、1: 8x16）
	BackgroundPatternTableIndex uint8 // B
	SpritePatternTableIndex     uint8 // S（8x8 のときだけ使う）
	VRAMAddressIncrementMode    uint8 // I（0: +1、1: +32）
	NameTableIndex              uint8 // NN
}

// UpdateAll ...
func (p *PPUCtrl) UpdateAll(b byte) {
	p.NMIEnable = (b & 0x80) == 0x80
	p.MasterSlave = (b & 0x40) >> 6
	p.SpriteSize = (b & 0x20) >> 5
	p.BackgroundPatternTableIndex = (b & 0x10) >> 4
	p.SpritePatternTableIndex = (b & 0x08) >> 3
	p.VRAMAddressIncrementMode = (b & 0x04) >> 2
	p.NameTableIndex = b & 0x03
}

// ToByte ...
func (p *PPUCtrl) ToByte() byte {
	var b byte = 0
	if p.NMIEnable {
		b = b | 0x80
	}
	b = b | (p.MasterSlave << 6)
	b = b | (p.SpriteSize << 5)
	b = b | (p.BackgroundPatternTableIndex << 4)
	b = b | (p.SpritePatternTableIndex << 3)
	b = b | (p.VRAMAddressIncrementMode << 2)
	b = b | p.NameTableIndex
	return b
}

// SpriteHeight ... スプライトの高さ（8 か 16）
func (p *PPUCtrl) SpriteHeight() int {
	if p.SpriteSize == 1 {
		return 16
	}
	return 8
}

// PPUMask ...
type PPUMask struct {
	EmphasizeB            bool
	EmphasizeG            bool
	EmphasizeR            bool
	EnableSprite          bool
	EnableBackground      bool
	DisableSpriteMask     bool
	DisableBackgroundMask bool
	DisplayType           uint8
}

// UpdateAll ...
func (p *PPUMask) UpdateAll(b byte) {
	p.EmphasizeB = (b & 0x80) == 0x80
	p.EmphasizeG = (b & 0x40) == 0x40
	p.EmphasizeR = (b & 0x20) == 0x20
	p.EnableSprite = (b & 0x10) == 0x10
	p.EnableBackground = (b & 0x08) == 0x08
	p.DisableSpriteMask = (b & 0x04) == 0x04
	p.DisableBackgroundMask = (b & 0x02) == 0x02
	p.DisplayType = b & 0x01
}

// ToByte ...
func (p *PPUMask) ToByte() byte {
	var b byte = 0
	if p.EmphasizeB {
		b = b | 0x80
	}
	if p.EmphasizeG {
		b = b | 0x40
	}
	if p.EmphasizeR {
		b = b | 0x20
	}
	if p.EnableSprite {
		b = b | 0x10
	}
	if p.EnableBackground {
		b = b | 0x08
	}
	if p.DisableSpriteMask {
		b = b | 0x04
	}
	if p.DisableBackgroundMask {
		b = b | 0x02
	}
	b = b | p.DisplayType
	return b
}

// IsRenderingEnabled ... BG かスプライトの描画が有効か
func (p *PPUMask) IsRenderingEnabled() bool {
	return p.EnableBackground || p.EnableSprite
}

// PPUStatus ... 0x2002 VSO- ----
type PPUStatus struct {
	VBlankHasStarted bool // V
	SpriteZeroHit    bool // S
	SpriteOverflow   bool // O
}

// ToByte ... 下位5ビット（オープンバス）は呼び出し側で足す
func (p *PPUStatus) ToByte() byte {
	var b byte
	if p.VBlankHasStarted {
		b = b | 0x80
	}
	if p.SpriteZeroHit {
		b = b | 0x40
	}
	if p.SpriteOverflow {
		b = b | 0x20
	}
	return b
}

// PPUInternalRegisters ... PPUの内部状態レジスタ
// http://wiki.nesdev.com/w/index.php/PPU_scrolling
type PPUInternalRegisters struct {
	v uint16 // Current VRAM address
	t uint16 // Temporary VRAM address (15 bits); can also be thought of as the address of the top left onscreen tile.
	x byte   // Fine X scroll (3 bits)
	w byte   // First or second write toggle (1 bit)

	// vとtの仕様
	// bit 0-5   ネームテーブルのX座標(0-31)
	// bit 6-9   ネームテーブルのY座標(0-31)
	// bit 10-11 ネームテーブルの番号(0-3)
	// bit 12-14 タイル内におけるscanlineのオフセット
}

// NewPPUInnerRegisters ...
func NewPPUInnerRegisters() *PPUInternalRegisters {
	return &PPUInternalRegisters{
		v: 0,
		t: 0,
		x: 0,
		w: 0,
	}
}

// UpdateByPPUCtrl ...
func (p *PPUInternalRegisters) UpdateByPPUCtrl(data byte) {
	// t: ...BA.. ........ = d: ......BA
	ba := uint16(data) & 0x03
	p.t = (p.t & 0xF3FF) | (ba << 10)
}

// ClearW ...
func (p *PPUInternalRegisters) ClearW() {
	p.w = 0
}

// UpdateByPPUScroll ...
func (p *PPUInternalRegisters) UpdateByPPUScroll(data byte) {
	if p.w == 0 {
		// t: ....... ...HGFED = d: HGFED...
		hgfed := (uint16(data) & 0xF8) >> 3
		p.t = (p.t & 0xFFE0) | hgfed

		p.x = data & 0x07
		p.w = 1
		return
	}

	// t: CBA..HG FED..... = d: HGFEDCBA
	cba := uint16(data) & 0x07
	hgfed := (uint16(data) & 0xF8)
	p.t = (p.t & 0x0C1F) | (cba << 12) | (hgfed << 2)

	p.w = 0
}

// UpdateByPPUAddr ...
func (p *PPUInternalRegisters) UpdateByPPUAddr(data byte) {
	if p.w == 0 {
		// t: .FEDCBA ........ = d: ..FEDCBA
		// t: X...... ........ = 0
		fedcba := uint16(data) & 0x3F
		p.t = (p.t & 0x00FF) | (fedcba << 8)
		p.w = 1
		return
	}

	// t: ....... HGFEDCBA = d: HGFEDCBA
	p.t = (p.t & 0xFF00) | uint16(data)

	p.v = p.t
	p.w = 0
}

// UpdateHorizontalToLeftEdge ... 水平方向の初期化
func (p *PPUInternalRegisters) UpdateHorizontalToLeftEdge() {
	// v: ....F.. ...EDCBA = t: ....F.. ...EDCBA
	f := p.t & 0x0400
	edcba := p.t & 0x001F
	p.v = (p.v & 0xFBE0) | f | edcba
}

// UpdateVerticalToTopEdge ... 垂直方向の初期化
func (p *PPUInternalRegisters) UpdateVerticalToTopEdge() {
	// v: IHGF.ED CBA..... = t: IHGF.ED CBA.....
	ihgfedcba := p.t & 0x7BE0
	p.v = (p.v & 0x041F) | ihgfedcba
}

// IncrementHorizontal ... 水平方向のインクリメント(8px単位)
func (p *PPUInternalRegisters) IncrementHorizontal() {
	if (p.v & 0x001F) != 0x001F {
		p.v++
		return
	}

	// ネームテーブルをまたぐ
	p.v = p.v & (^uint16(0x001F)) // x = 0
	p.v = p.v ^ uint16(0x0400)    // ネームテーブル切り替え
}

// IncrementVertical ... 垂直方向のインクリメント(1px単位)
func (p *PPUInternalRegisters) IncrementVertical() {
	if (p.v & 0x7000) != 0x7000 {
		// ネームテーブルのY座標は変わらない
		p.v += 0x1000
		return
	}
	p.v = p.v & (^uint16(0x7000))

	// 以下、ネームテーブルのY座標のインクリメントが必要

	y := (p.v & 0x03E0) >> 5
	switch y {
	case domain.NameTableHeight - 1:
		// ネームテーブルをまたぐ
		y = 0
		p.v = p.v ^ uint16(0x0800) // ネームテーブル切り替え
	case 31:
		// ネームテーブルが範囲外
		y = 0
		// ネームテーブルは切り替えられない
	default:
		y++
	}
	p.v = (p.v & (^uint16(0x03E0))) | (y << 5)
}

// IncrementV ...
func (p *PPUInternalRegisters) IncrementV(ctrl *PPUCtrl) {
	if ctrl.VRAMAddressIncrementMode == 0 {
		p.v = (p.v + 1) & 0x7FFF
	} else {
		p.v = (p.v + 32) & 0x7FFF
	}
}

// GetTileIndexAddress ...
func (p *PPUInternalRegisters) GetTileIndexAddress() domain.Address {
	return domain.Address(domain.NameTableBaseAddress | (p.v & 0x0FFF))
}

// GetAttributeAddress ... 属性のアドレス = $23C0 | (v & $0C00) | ((v >> 4) & $38) | ((v >> 2) & $07)
func (p *PPUInternalRegisters) GetAttributeAddress() domain.Address {
	offsetX := (p.v >> 2) & 0x0007 // coarse X の上位3ビット
	offsetY := (p.v >> 4) & 0x0038 // coarse Y の上位3ビット
	offsetNameTtbl := p.v & 0x0C00
	return domain.Address(0x23C0 | offsetNameTtbl | offsetY | offsetX)
}

// GetAttributeShift ... 属性バイトのうち、今のタイルのパレット番号が入っているビットの位置（0, 2, 4, 6）
func (p *PPUInternalRegisters) GetAttributeShift() byte {
	// coarse Y の bit 1 で上下、coarse X の bit 1 で左右を選ぶ
	return byte(((p.v >> 4) & 0x04) | (p.v & 0x02))
}

// GetTilePatternLowAddress ...
func (p *PPUInternalRegisters) GetTilePatternLowAddress(patternTblIdx uint8, tileIndex byte) domain.Address {
	offsetY := (p.v & 0x7000) >> 12
	return domain.Address((uint16(patternTblIdx) << 12) | (uint16(tileIndex) << 4) | offsetY)
}

// GetTilePatternHighAddress ...
func (p *PPUInternalRegisters) GetTilePatternHighAddress(patternTblIdx uint8, tileIndex byte) domain.Address {
	return p.GetTilePatternLowAddress(patternTblIdx, tileIndex) | 0x0008
}

// GetVRAMAddress ... PPUDATA でアクセスするアドレス（v の下位14ビット）
func (p *PPUInternalRegisters) GetVRAMAddress() domain.Address {
	return domain.Address(p.v & 0x3FFF)
}

// GetFineX ...
func (p *PPUInternalRegisters) GetFineX() byte {
	return p.x
}
