package impl

import (
	"fmt"
	"image/color"
	"nes-go/pkg/domain"
	"nes-go/pkg/impl/component"
	"nes-go/pkg/log"
)

const (
	// ppuDotsPerLine ... 1スキャンラインのドット数
	ppuDotsPerLine = 341
	// ppuPreRenderLine ... プリレンダーライン
	ppuPreRenderLine = 261
	// ppuVBlankLine ... VBlank が始まるライン
	ppuVBlankLine = 241
)

// PPU2 ...
type PPU2 struct {
	registers         *component.PPURegisters
	internalRegisters *component.PPUInternalRegisters
	bus               domain.Bus

	bgController *component.BackgroundController
	spController *component.SpriteController

	images [][]color.RGBA

	dot      uint16
	scanline uint16
	oddFrame bool

	readBuffer byte // PPUDATA の読み出しバッファ
	ioLatch    byte // PPU の I/O ラッチ（書き込み専用のレジスタを読んだときに返る値）

	rendered bool

	recorder *domain.Recorder
}

// NewPPU2 ...
func NewPPU2() domain.PPU {
	images := make([][]color.RGBA, domain.ResolutionHeight)
	for i := range images {
		images[i] = make([]color.RGBA, domain.ResolutionWidth)
	}

	return &PPU2{
		registers:         component.NewPPURegisters(),
		internalRegisters: component.NewPPUInnerRegisters(),
		bgController:      component.NewBackgroundController(),
		spController:      component.NewSpriteController(),
		images:            images,
		dot:               0,
		scanline:          0,
		rendered:          false,
		recorder:          &domain.Recorder{},
	}
}

// String ...
func (p *PPU2) String() string {
	return fmt.Sprintf(
		"PPU Info\nregisters: %v",
		p.registers.String(),
	)
}

// SetBus ...
func (p *PPU2) SetBus(b domain.Bus) {
	p.bus = b
	p.spController.SetBus(b)
}

// SetRecorder ...
func (p *PPU2) SetRecorder(r *domain.Recorder) {
	p.recorder = r
}

// ReadRegisters ...
func (p *PPU2) ReadRegisters(addr domain.Address) (byte, error) {
	if addr < 0x2000 || addr > 0x3FFF {
		return 0, fmt.Errorf("failed to read ppu register, address is out of range; addr: %#v", addr)
	}

	var data byte
	switch addr % 8 {
	case 2:
		// PPUSTATUS: 下位5ビットはオープンバス
		data = p.registers.PPUStatus.ToByte() | (p.ioLatch & 0x1F)
		p.internalRegisters.ClearW()
		p.registers.PPUStatus.VBlankHasStarted = false
	case 4:
		// OAMDATA: 読んでも OAMADDR は増えない
		data = p.spController.ReadOAM(p.registers.OAMAddr)
	case 7:
		// PPUDATA: パレット以外は1回遅れて読める
		vramAddr := p.internalRegisters.GetVRAMAddress()
		v, err := p.bus.ReadByPPU(vramAddr)
		if err != nil {
			return 0, fmt.Errorf("failed to read PPUDATA; addr: %#v: %w", vramAddr, err)
		}
		if vramAddr >= 0x3F00 {
			// パレットはすぐに返す（上位2ビットはオープンバス）。バッファにはパレットの「下」のネームテーブルの値が入る
			data = (v & 0x3F) | (p.ioLatch & 0xC0)
			if p.readBuffer, err = p.bus.ReadByPPU(vramAddr - 0x1000); err != nil {
				return 0, fmt.Errorf("failed to read PPUDATA; addr: %#v: %w", vramAddr-0x1000, err)
			}
		} else {
			data = p.readBuffer
			p.readBuffer = v
		}
		p.internalRegisters.IncrementV(p.registers.PPUCtrl)
	default:
		// 書き込み専用のレジスタはオープンバス
		return p.ioLatch, nil
	}

	p.ioLatch = data
	return data, nil
}

// WriteRegisters ...
func (p *PPU2) WriteRegisters(addr domain.Address, data byte) error {
	if addr == 0x4014 {
		p.registers.OAMDMA = data
		if err := p.execOAMDMA(); err != nil {
			return fmt.Errorf("failed to write OAMDMA: %w", err)
		}
		return nil
	}

	if addr < 0x2000 || addr > 0x3FFF {
		return fmt.Errorf("failed to write ppu register, address is out of range; addr: %#v", addr)
	}

	p.ioLatch = data

	switch addr % 8 {
	case 0:
		p.registers.PPUCtrl.UpdateAll(data)
		p.internalRegisters.UpdateByPPUCtrl(data)
		// VBlank 中に NMI を有効にすると、すぐに NMI が出る
		p.sendNMI()
	case 1:
		p.registers.PPUMask.UpdateAll(data)
	case 2:
		// PPUSTATUS は読み出し専用。書いても I/O ラッチが変わるだけ
	case 3:
		p.registers.OAMAddr = data
	case 4:
		p.spController.WriteOAM(p.registers.OAMAddr, data)
		p.registers.OAMAddr++
	case 5:
		p.internalRegisters.UpdateByPPUScroll(data)
	case 6:
		p.internalRegisters.UpdateByPPUAddr(data)
	case 7:
		vramAddr := p.internalRegisters.GetVRAMAddress()
		if err := p.bus.WriteByPPU(vramAddr, data); err != nil {
			return fmt.Errorf("failed to write PPUDATA; addr: %#v: %w", vramAddr, err)
		}
		p.internalRegisters.IncrementV(p.registers.PPUCtrl)
	}

	return nil
}

// execOAMDMA ... CPU のアドレス空間の $XX00〜$XXFF を OAM へ転送する（OAMADDR から書き始める）
func (p *PPU2) execOAMDMA() error {
	readAddrH := uint16(p.registers.OAMDMA) << 8
	for readAddrL := uint16(0); readAddrL <= 0xFF; readAddrL++ {
		readAddr := domain.Address(readAddrH | readAddrL)

		// CPUのメモリマップにおけるアドレスからデータを読み込む
		readData, err := p.bus.ReadByCPU(readAddr)
		if err != nil {
			return fmt.Errorf("failed to read for OAMDMA; addr: %#v: %w", readAddr, err)
		}

		p.spController.WriteOAM(p.registers.OAMAddr, readData)
		p.registers.OAMAddr++
	}
	return nil
}

// sendNMI ... NMI の線の状態（VBlank かつ NMI 有効）を CPU へ伝える
func (p *PPU2) sendNMI() {
	p.bus.SendNMI(p.registers.PPUCtrl.NMIEnable && p.registers.PPUStatus.VBlankHasStarted)
}

// fetchBackground ... 8ドット周期の BG のタイル取得
func (p *PPU2) fetchBackground() error {
	var err error
	switch p.dot % 8 {
	case 1:
		addr := p.internalRegisters.GetTileIndexAddress()
		if p.bgController.NextTileIndex, err = p.bus.ReadByPPU(addr); err != nil {
			return fmt.Errorf("failed to fetch NT byte; addr: %#v: %w", addr, err)
		}
	case 3:
		addr := p.internalRegisters.GetAttributeAddress()
		attr, err := p.bus.ReadByPPU(addr)
		if err != nil {
			return fmt.Errorf("failed to fetch AT byte; addr: %#v: %w", addr, err)
		}
		p.bgController.NextAttribute = (attr >> p.internalRegisters.GetAttributeShift()) & 0x03
	case 5:
		addr := p.internalRegisters.GetTilePatternLowAddress(p.registers.PPUCtrl.BackgroundPatternTableIndex, p.bgController.NextTileIndex)
		if p.bgController.NextTilePatternL, err = p.bus.ReadByPPU(addr); err != nil {
			return fmt.Errorf("failed to fetch low BG tile byte; addr: %#v: %w", addr, err)
		}
	case 7:
		addr := p.internalRegisters.GetTilePatternHighAddress(p.registers.PPUCtrl.BackgroundPatternTableIndex, p.bgController.NextTileIndex)
		if p.bgController.NextTilePatternH, err = p.bus.ReadByPPU(addr); err != nil {
			return fmt.Errorf("failed to fetch high BG tile byte; addr: %#v: %w", addr, err)
		}
	case 0:
		p.bgController.SetupNextData()
		p.internalRegisters.IncrementHorizontal()
	}
	return nil
}

// renderPixel ... 今のドット（x = dot - 1）の色を決める
func (p *PPU2) renderPixel() error {
	x := int(p.dot) - 1
	y := int(p.scanline)
	mask := p.registers.PPUMask

	var bgPalette, bgPixel byte
	if mask.EnableBackground && (x >= 8 || mask.DisableBackgroundMask) {
		bgPalette, bgPixel = p.bgController.MakePixel(p.internalRegisters.GetFineX())
	}

	var spPalette, spPixel byte
	var behind, isZero bool
	if mask.EnableSprite && (x >= 8 || mask.DisableSpriteMask) {
		spPalette, spPixel, behind, isZero = p.spController.MakePixel(x)
	}

	// スプライト0ヒット: 0 番のスプライトと BG の不透明なドットが重なった（X = 255 は除く）
	if isZero && bgPixel != 0 && spPixel != 0 && x != 255 {
		p.registers.PPUStatus.SpriteZeroHit = true
	}

	// パレットのアドレス（$3F00 からのオフセット）
	var paletteAddr byte
	switch {
	case bgPixel == 0 && spPixel == 0:
		paletteAddr = 0
	case bgPixel == 0 || (spPixel != 0 && !behind):
		paletteAddr = 0x10 | spPalette<<2 | spPixel
	default:
		paletteAddr = bgPalette<<2 | bgPixel
	}

	c, err := p.bus.ReadByPPU(domain.Address(0x3F00) | domain.Address(paletteAddr))
	if err != nil {
		return fmt.Errorf("failed to read palette; offset: %#v: %w", paletteAddr, err)
	}
	r, g, b := domain.GetSystemColor(c)
	p.images[y][x] = color.RGBA{R: r, G: g, B: b, A: 0xFF}
	return nil
}

// run1Cycle ... 1ドット進める
//
// 次の仕様にしたがって更新する（docs/spec/ppu.md）
// http://wiki.nesdev.com/w/index.php/PPU_rendering
func (p *PPU2) run1Cycle() error {
	renderingEnabled := p.registers.PPUMask.IsRenderingEnabled()
	visibleLine := p.scanline < domain.ResolutionHeight
	preRenderLine := p.scanline == ppuPreRenderLine
	renderLine := visibleLine || preRenderLine
	visibleDot := p.dot >= 1 && p.dot <= 256
	prefetchDot := p.dot >= 321 && p.dot <= 336

	if visibleLine && visibleDot {
		if renderingEnabled {
			if err := p.renderPixel(); err != nil {
				return fmt.Errorf(": %w", err)
			}
		} else {
			// 描画が無効なときは背景色を出す
			if err := p.renderBackdrop(); err != nil {
				return fmt.Errorf(": %w", err)
			}
		}
	}

	if renderingEnabled && renderLine {
		if visibleDot || prefetchDot {
			p.bgController.Shift()
			if err := p.fetchBackground(); err != nil {
				return fmt.Errorf(": %w", err)
			}
		}

		if p.dot == 256 {
			p.internalRegisters.IncrementVertical()
		}
		if p.dot == 257 {
			p.internalRegisters.UpdateHorizontalToLeftEdge()

			// 次のラインのスプライトを選ぶ。プリレンダーラインではスプライト評価をしない
			if visibleLine {
				overflow, err := p.spController.EvaluateSprite(p.scanline, p.registers.PPUCtrl.SpriteHeight(), p.registers.PPUCtrl.SpritePatternTableIndex)
				if err != nil {
					return fmt.Errorf(": %w", err)
				}
				if overflow {
					p.registers.PPUStatus.SpriteOverflow = true
				}
			} else {
				p.spController.ClearLineSprites()
			}
		}
		if preRenderLine && p.dot >= 280 && p.dot <= 304 {
			p.internalRegisters.UpdateVerticalToTopEdge()
		}
	}

	if p.scanline == ppuVBlankLine && p.dot == 1 {
		p.registers.PPUStatus.VBlankHasStarted = true
		p.sendNMI()
	}

	if preRenderLine && p.dot == 1 {
		p.registers.PPUStatus.VBlankHasStarted = false
		p.registers.PPUStatus.SpriteZeroHit = false
		p.registers.PPUStatus.SpriteOverflow = false
		p.rendered = false
		p.sendNMI()
	}

	return nil
}

// renderBackdrop ... 描画が無効なときのドット（背景色 $3F00）
func (p *PPU2) renderBackdrop() error {
	c, err := p.bus.ReadByPPU(0x3F00)
	if err != nil {
		return fmt.Errorf("failed to read backdrop color: %w", err)
	}
	r, g, b := domain.GetSystemColor(c)
	p.images[p.scanline][p.dot-1] = color.RGBA{R: r, G: g, B: b, A: 0xFF}
	return nil
}

// nextDot ... dot・scanline を1つ進める
func (p *PPU2) nextDot() {
	// 描画が有効なとき、奇数フレームはプリレンダーラインの dot 339 の次が (0, 0) になる
	if p.scanline == ppuPreRenderLine && p.dot == 339 && p.oddFrame && p.registers.PPUMask.IsRenderingEnabled() {
		p.dot = ppuDotsPerLine - 1
	}

	p.dot++
	if p.dot < ppuDotsPerLine {
		return
	}
	p.dot = 0

	p.scanline++
	if p.scanline <= ppuPreRenderLine {
		return
	}
	p.scanline = 0
	p.oddFrame = !p.oddFrame
}

// Run ... 指定サイクル数だけ実行
func (p *PPU2) Run(cycle int) (*domain.Screen, error) {
	// 毎命令呼ぶので defer を使わない（ブラウザの WebAssembly では defer の負担が大きいため）
	screen, err := p.run(cycle)
	p.recorder.Dot = p.dot
	p.recorder.Scanline = p.scanline
	return screen, err
}

func (p *PPU2) run(cycle int) (*domain.Screen, error) {

	// post-render line に入ったフレームだけ1回返す。
	// OAMDMA の停止などで cycle が大きいと、1回の呼び出しの中で
	// post-render line を通り過ぎることがあるので、ループの中で見る
	var screen *domain.Screen
	for i := 0; i < cycle; i++ {
		if err := p.run1Cycle(); err != nil {
			return nil, fmt.Errorf(": %w", err)
		}
		p.nextDot()

		if p.scanline == domain.ResolutionHeight && !p.rendered {
			log.Trace("PPU[%v,%v] return images", p.dot, p.scanline)
			p.rendered = true
			screen = &domain.Screen{
				Images: p.images,
			}
		}
	}
	return screen, nil
}
