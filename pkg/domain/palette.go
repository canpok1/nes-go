package domain

// Palette ...
type Palette []byte

// NewPalette ...
func NewPalette() *Palette {
	p := Palette(make([]byte, 4))
	return &p
}

// GetColor ...
func (p *Palette) GetColor(no uint8) (uint8, uint8, uint8) {
	index := (*p)[no]
	c := colors[index]
	return c[0], c[1], c[2]
}

// GetSystemColor ... パレットに書く値（0x00〜0x3F）が表す色
func GetSystemColor(index byte) (uint8, uint8, uint8) {
	c := colors[index&0x3F]
	return c[0], c[1], c[2]
}
