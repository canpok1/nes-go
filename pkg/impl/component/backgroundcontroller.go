package component

// BackgroundController ... BG のタイルの取得結果とシフトレジスタ
//
// パターン（下位・上位プレーン）と属性（パレット番号の2ビット）を 16 ビットのシフトレジスタで持つ。
// 上位8ビットが今描いているタイル、下位8ビットが次のタイル。毎ドット左へ1ビットずつシフトし、
// fine X で選んだビット（bit 15 - fine X）を出力する
type BackgroundController struct {
	patternRegisterL   uint16
	patternRegisterH   uint16
	attributeRegisterL uint16
	attributeRegisterH uint16

	NextTileIndex    byte
	NextAttribute    byte // 次のタイルのパレット番号（属性バイトから取り出した2ビット）
	NextTilePatternL byte
	NextTilePatternH byte
}

// NewBackgroundController ...
func NewBackgroundController() *BackgroundController {
	return &BackgroundController{}
}

// Shift ... 各シフトレジスタを1ビットシフトする
func (b *BackgroundController) Shift() {
	b.patternRegisterL <<= 1
	b.patternRegisterH <<= 1
	b.attributeRegisterL <<= 1
	b.attributeRegisterH <<= 1
}

// SetupNextData ... 取得した次のタイルをシフトレジスタの下位8ビットに入れる
func (b *BackgroundController) SetupNextData() {
	b.patternRegisterL = (b.patternRegisterL & 0xFF00) | uint16(b.NextTilePatternL)
	b.patternRegisterH = (b.patternRegisterH & 0xFF00) | uint16(b.NextTilePatternH)

	// 1タイルにおける属性（適用するパレット番号）は同じなので全ビットを揃える
	b.attributeRegisterL &= 0xFF00
	if (b.NextAttribute & 0x01) == 0x01 {
		b.attributeRegisterL |= 0x00FF
	}
	b.attributeRegisterH &= 0xFF00
	if (b.NextAttribute & 0x02) == 0x02 {
		b.attributeRegisterH |= 0x00FF
	}
}

// MakePixel ... 今のドットのパレット番号（0〜3）とドットの値（0〜3、0 は透明）を返す
func (b *BackgroundController) MakePixel(fineX uint8) (paletteNo byte, pixel byte) {
	bit := 15 - uint16(fineX&0x07)

	pixel = byte((b.patternRegisterH>>bit)&0x01)<<1 | byte((b.patternRegisterL>>bit)&0x01)
	paletteNo = byte((b.attributeRegisterH>>bit)&0x01)<<1 | byte((b.attributeRegisterL>>bit)&0x01)
	return paletteNo, pixel
}
