package impl

import (
	"fmt"
	"nes-go/pkg/domain"
)

// Bus ...
type Bus struct {
	wram       []byte
	io         []byte
	exrom      []byte
	exram      []byte
	programROM *domain.PRGROM

	ppu  domain.PPU
	cpu  domain.CPU
	apu  domain.APU
	pad1 domain.Pad
	pad2 domain.Pad

	charactorROM *domain.CHRROM
	chrWritable  bool // CHR-RAM（iNES の CHR-ROM のサイズが 0）なら書き込める

	vram      *domain.VRAM
	mirroring domain.Mirroring

	stallCycles int // OAMDMA などで CPU が止まるサイクル数（CPU が TakeStallCycles で受け取る）

	padStrobe     bool // $4016 の bit 0。1 のあいだは A ボタンの状態を返し続ける
	pad1ReadCount int
	pad2ReadCount int

	setupped bool
}

// NewBus ...
func NewBus() domain.Bus {
	io := make([]byte, 0x0020)
	io[0x04] = 0xFF
	io[0x05] = 0xFF
	io[0x06] = 0xFF
	io[0x07] = 0xFF
	io[0x15] = 0xFF

	return &Bus{
		wram:  make([]byte, 0x0800),
		io:    io,
		exrom: make([]byte, 0x1FE0),
		exram: make([]byte, 0x2000),

		setupped: false,
	}
}

// Setup ...
func (b *Bus) Setup(rom *domain.ROM, ppu domain.PPU, cpu domain.CPU, apu domain.APU, vram *domain.VRAM, pad1 domain.Pad, pad2 domain.Pad) {
	b.programROM = rom.Prgrom
	b.charactorROM = rom.Chrrom
	if len(*b.charactorROM) == 0 {
		// CHR-RAM: 8KB を用意して書き込めるようにする
		chrRAM := domain.CHRROM(make([]byte, 0x2000))
		b.charactorROM = &chrRAM
		b.chrWritable = true
	}
	if rom.Header != nil {
		b.mirroring = rom.Header.Mirroring
	}
	b.ppu = ppu
	b.cpu = cpu
	b.apu = apu
	b.vram = vram
	b.pad1 = pad1
	b.pad2 = pad2

	b.setupped = true
}

func (b *Bus) validate() error {
	if b == nil {
		return fmt.Errorf("bus is nil")
	}
	if !b.setupped {
		return fmt.Errorf("bus setup is not completed")
	}
	return nil
}

// ReadByCPU ...
func (b *Bus) ReadByCPU(addr domain.Address) (byte, error) {
	if err := b.validate(); err != nil {
		return 0, err
	}

	// 0x2000～0x3FFF	PPU レジスタ（8バイトごとのミラー）
	if addr >= 0x2000 && addr <= 0x3FFF {
		data, err := b.ppu.ReadRegisters(addr)
		if err != nil {
			return data, fmt.Errorf(": %w", err)
		}
		return data, nil
	}

	// 0x4015 APU のステータス（読むとフレーム割り込みフラグが下りる）
	if addr == 0x4015 {
		return b.apu.ReadStatus(), nil
	}

	// 0x4016 PAD1
	if addr == 0x4016 {
		return b.readPad(b.pad1, &b.pad1ReadCount, true), nil
	}
	// 0x4017 PAD2
	if addr == 0x4017 {
		return b.readPad(b.pad2, &b.pad2ReadCount, true), nil
	}

	return b.readMemory(addr)
}

// readMemory ... PPU レジスタ・APU のステータス・パッド以外の CPU のアドレス空間を読む（読んでも状態が変わらない領域）
func (b *Bus) readMemory(addr domain.Address) (byte, error) {
	// 0x0000～0x1FFF	WRAM（0x0800 バイトのミラー）
	if addr <= 0x1FFF {
		return b.wram[addr&0x07FF], nil
	}

	// 0x4000～0x401F	0x0020	APU I/O、PAD
	if addr >= 0x4000 && addr <= 0x401F {
		return b.io[addr-0x4000], nil
	}

	// 0x4020～0x5FFF	0x1FE0	拡張ROM
	if addr >= 0x4020 && addr <= 0x5FFF {
		return b.exrom[addr-0x4020], nil
	}

	// 0x6000～0x7FFF	0x2000	拡張RAM
	if addr >= 0x6000 && addr <= 0x7FFF {
		return b.exram[addr-0x6000], nil
	}

	// 0x8000～0xFFFF	PRG-ROM（16KB なら 0xC000〜 は 0x8000〜 のミラー）
	if addr >= 0x8000 {
		r := *b.programROM
		if len(r) <= 0x4000 {
			return r[(addr-0x8000)&0x3FFF], nil
		}
		return r[addr-0x8000], nil
	}

	return 0, fmt.Errorf("addr out of range; addr: %#v", addr)
}

// readPad ... 標準コントローラの読み出し。A, B, Select, Start, 上, 下, 左, 右 の順に1ビットずつ返し、8回のあとは 1 を返す
func (b *Bus) readPad(pad domain.Pad, count *int, advance bool) byte {
	if b.padStrobe {
		// ストローブ中は A ボタンの状態を返し続ける
		if pad.IsPressed(domain.ButtonTypeA) {
			return 1
		}
		return 0
	}

	if *count >= len(domain.ButtonList) {
		return 1
	}

	var data byte
	if pad.IsPressed(domain.ButtonList[*count]) {
		data = 1
	}
	if advance {
		*count++
	}
	return data
}

// WriteByCPU ...
func (b *Bus) WriteByCPU(addr domain.Address, data byte) error {
	if err := b.validate(); err != nil {
		return err
	}

	// 0x0000～0x1FFF	WRAM（0x0800 バイトのミラー）
	if addr <= 0x1FFF {
		b.wram[addr&0x07FF] = data
		return nil
	}

	// 0x2000～0x3FFF	PPU レジスタ（8バイトごとのミラー）
	if addr >= 0x2000 && addr <= 0x3FFF {
		if err := b.ppu.WriteRegisters(addr, data); err != nil {
			return fmt.Errorf(": %w", err)
		}
		return nil
	}

	// 0x4014 OAMDMA。転送の間 CPU は止まる（停止 1 +（そろえる 1）+ 読み書き 256 回ずつで 513 / 514。oamDMACycles）
	if addr == 0x4014 {
		if err := b.ppu.WriteRegisters(addr, data); err != nil {
			return fmt.Errorf(": %w", err)
		}
		b.stallCycles += b.oamDMACycles()
		return nil
	}

	// 0x4016 コントローラのストローブ（両方のコントローラに効く）
	if addr == 0x4016 {
		b.padStrobe = (data & 0x01) == 0x01
		if b.padStrobe {
			b.pad1ReadCount = 0
			b.pad2ReadCount = 0
		}
		b.io[addr-0x4000] = data
		return nil
	}

	// 0x4000～0x401F	0x0020	APU I/O（0x4017 は APU のフレームカウンタ）
	if addr >= 0x4000 && addr <= 0x401F {
		b.io[addr-0x4000] = data
		// 0x4000～0x4013・0x4015・0x4017 は APU のレジスタ。0x4018～0x401F は APU のテスト用で、ふだんは使われない
		if addr <= 0x4013 || addr == 0x4015 || addr == 0x4017 {
			b.apu.WriteRegister(addr, data)
		}
		return nil
	}

	// 0x4020～0x5FFF	拡張ROM。マッパー0 には何もつながっていないので無視する
	if addr >= 0x4020 && addr <= 0x5FFF {
		return nil
	}

	// 0x6000～0x7FFF	0x2000	拡張RAM
	if addr >= 0x6000 && addr <= 0x7FFF {
		b.exram[addr-0x6000] = data
		return nil
	}

	// 0x8000～0xFFFF	PRG-ROM
	// マッパー0 では書き込んでも何も起きないので無視する
	if addr >= 0x8000 {
		return nil
	}

	return fmt.Errorf("addr out of range; addr: %#v", addr)
}

// nameTable ... ネームテーブルのアドレス（0x2000〜0x2FFF）から、ミラーリングを考えた実体のネームテーブル・属性テーブルと index を返す
func (b *Bus) nameTable(addr domain.Address) ([]byte, int) {
	offset := uint16(addr) & 0x0FFF
	table := offset >> 10 // 0〜3
	switch b.mirroring {
	case domain.MirroringHorizontal:
		table = table >> 1 // $2000=$2400、$2800=$2C00
	case domain.MirroringVertical:
		table = table & 0x01 // $2000=$2800、$2400=$2C00
	}

	index := int(offset & 0x03FF)
	attr := index >= 0x03C0
	if attr {
		index -= 0x03C0
	}

	switch {
	case table == 0 && !attr:
		return b.vram.NameTable0, index
	case table == 0:
		return b.vram.AttributeTable0, index
	case table == 1 && !attr:
		return b.vram.NameTable1, index
	case table == 1:
		return b.vram.AttributeTable1, index
	case table == 2 && !attr:
		return b.vram.NameTable2, index
	case table == 2:
		return b.vram.AttributeTable2, index
	case !attr:
		return b.vram.NameTable3, index
	default:
		return b.vram.AttributeTable3, index
	}
}

// palette ... パレットのアドレス（0x3F00〜0x3FFF）から、パレットと index を返す。
// 0x3F10・0x3F14・0x3F18・0x3F1C は 0x3F00・0x3F04・0x3F08・0x3F0C のミラー
func (b *Bus) palette(addr domain.Address) (domain.Palette, int) {
	offset := uint16(addr) & 0x001F
	if offset&0x13 == 0x10 {
		offset &= 0x000F
	}
	pIdx := (offset & 0x000F) / 4
	bitIdx := int(offset % 4)
	if offset < 0x10 {
		return b.vram.BackgroundPalette[pIdx], bitIdx
	}
	return b.vram.SpritePalette[pIdx], bitIdx
}

// ReadByPPU ... PPU のアドレス空間（14 ビット）を読む
func (b *Bus) ReadByPPU(addr domain.Address) (byte, error) {
	if err := b.validate(); err != nil {
		return 0, err
	}

	addr = addr & 0x3FFF

	// 0x0000～0x1FFF	パターンテーブル
	if addr <= 0x1FFF {
		return (*b.charactorROM)[addr], nil
	}

	// 0x2000～0x3EFF	ネームテーブル・属性テーブル（0x3000〜0x3EFF は 0x2000〜0x2EFF のミラー）
	if addr <= 0x3EFF {
		tbl, idx := b.nameTable(addr)
		return tbl[idx], nil
	}

	// 0x3F00～0x3FFF	パレット（0x3F20〜は 0x3F00〜0x3F1F のミラー）
	p, idx := b.palette(addr)
	return p[idx], nil
}

// WriteByPPU ... PPU のアドレス空間（14 ビット）に書く
func (b *Bus) WriteByPPU(addr domain.Address, data byte) error {
	if err := b.validate(); err != nil {
		return err
	}

	addr = addr & 0x3FFF

	// 0x0000～0x1FFF	パターンテーブル
	if addr <= 0x1FFF {
		// CHR-ROM への書き込みは何も起きないので無視する
		if !b.chrWritable {
			return nil
		}
		(*b.charactorROM)[addr] = data
		return nil
	}

	// 0x2000～0x3EFF	ネームテーブル・属性テーブル
	if addr <= 0x3EFF {
		tbl, idx := b.nameTable(addr)
		tbl[idx] = data
		return nil
	}

	// 0x3F00～0x3FFF	パレット
	p, idx := b.palette(addr)
	p[idx] = data & 0x3F
	return nil
}

// TakeStallCycles ... OAMDMA などで CPU が止まるサイクル数を返し、0 に戻す
func (b *Bus) TakeStallCycles() int {
	c := b.stallCycles
	b.stallCycles = 0
	return c
}

// oamDMACycles ... OAMDMA で CPU が止まるサイクル数。止まるのは書き込みの次のサイクルで、そこが get サイクルなら
// 読み出しを get サイクルにそろえる 1 サイクルが入って 514、put サイクルなら 513（DMA のページ）。
// get と put の区別は APU と同じ isGetCycle で決める。
// 書き込みは STA $4014（abs、4 サイクル目に書く）を想定し、命令の頭から 3 サイクル後とする
func (b *Bus) oamDMACycles() int {
	if b.apu == nil {
		return 513
	}
	if isGetCycle(b.apu.CPUCycles() + 4) {
		return 514
	}
	return 513
}

// AddStallCycles ... CPU を止めるサイクル数を足す（DMC がサンプルを読むときの DMA）
func (b *Bus) AddStallCycles(cycles int) {
	b.stallCycles += cycles
}

// SendNMI ...
func (b *Bus) SendNMI(active bool) {
	b.cpu.ReceiveNMI(active)
}

// SendIRQ ... IRQ 線の状態を CPU へ伝える。いまは APU だけが IRQ を出す
func (b *Bus) SendIRQ(active bool) {
	b.cpu.ReceiveIRQ(active)
}

// ReadByRecorder ... 実行ログ用の読み出し。読んでも状態が変わらない（PPU レジスタは 0、パッドは次に返す値）。
// APU のレジスタ（0x4015 を含む）は、nestest.log に合わせて最後に書いた値（初期値は 0x4004〜0x4007・0x4015 が 0xFF）を返す
func (b *Bus) ReadByRecorder(addr domain.Address) (byte, error) {
	if err := b.validate(); err != nil {
		return 0, err
	}

	// 0x2000～0x3FFF	PPU レジスタ（読むと状態が変わるので読まない）
	if addr >= 0x2000 && addr <= 0x3FFF {
		return 0, nil
	}

	// 0x4016 PAD1
	if addr == 0x4016 {
		return b.readPad(b.pad1, &b.pad1ReadCount, false), nil
	}
	// 0x4017 PAD2
	if addr == 0x4017 {
		return b.readPad(b.pad2, &b.pad2ReadCount, false), nil
	}

	return b.readMemory(addr)
}
