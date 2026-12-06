package impl

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"nes-go/pkg/domain"
	"nes-go/pkg/impl/component"
)

// このファイルは、ステートセーブのために CPU・PPU・APU・Bus の状態を JSON にする（MarshalState）・戻す（UnmarshalState）もの。
// JSON のキーは状態のファイルの形式そのもの（docs/development/state-format.md）なので、Go のフィールド名を変えてもキーは変えない。
// 戻すときは、電源を入れた直後の部品の状態を初期値にして、JSON にあるキーだけ上書きする。
// 保存するのはエミュレーションの続きに要る値だけで、画面のバッファ（PPU の images）と音の間引きの途中経過（APUSampler）は保存しない
// （画面は次のフレームで描き直され、音は読み込んだあとも鳴らしている続きのまま使う）

// maxStateCycles ... 状態に入る CPU サイクル数（止まるサイクル数など）の上限。1命令（7）＋ OAMDMA（514）＋ DMC の DMA に余裕を見た値。
// これより大きい値を読み込むと、次の命令の前に PPU をその3倍進めることになり、止まったように見える
const maxStateCycles = 1024

func encodeState(v any) (json.RawMessage, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("failed to encode state: %w", err)
	}
	return data, nil
}

// decodeState ... data が空なら v（初期値）をそのままにする
func decodeState(data json.RawMessage, v any) error {
	if len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("failed to decode state: %w", err)
	}
	return nil
}

// cpuState ... CPU の状態
type cpuState struct {
	Registers       component.CPURegistersState `json:"registers"`
	ShouldReset     bool                        `json:"reset_pending"`
	ShouldNMI       bool                        `json:"nmi_pending"`
	IRQActive       bool                        `json:"irq_line"`
	BeforeNMIActive bool                        `json:"nmi_line"`
}

func (c *CPU) state() cpuState {
	return cpuState{
		Registers:       c.registers.State(),
		ShouldReset:     c.shouldReset,
		ShouldNMI:       c.shouldNMI,
		IRQActive:       c.irqActive,
		BeforeNMIActive: c.beforeNMIActive,
	}
}

// MarshalState ...
func (c *CPU) MarshalState() (json.RawMessage, error) {
	return encodeState(c.state())
}

// UnmarshalState ...
func (c *CPU) UnmarshalState(data json.RawMessage) error {
	s := NewCPU(nil).(*CPU).state()
	if err := decodeState(data, &s); err != nil {
		return fmt.Errorf("failed to load cpu state: %w", err)
	}
	c.registers.SetState(s.Registers)
	c.shouldReset = s.ShouldReset
	c.shouldNMI = s.ShouldNMI
	c.irqActive = s.IRQActive
	c.beforeNMIActive = s.BeforeNMIActive
	return nil
}

// ppuState ... PPU の状態
type ppuState struct {
	Registers         component.PPURegistersState         `json:"registers"`
	InternalRegisters component.PPUInternalRegistersState `json:"internal_registers"`
	Background        component.BackgroundControllerState `json:"background"`
	Sprite            component.SpriteControllerState     `json:"sprite"`
	Dot               uint16                              `json:"dot"`
	Scanline          uint16                              `json:"scanline"`
	OddFrame          bool                                `json:"odd_frame"`
	ReadBuffer        byte                                `json:"read_buffer"`
	IOLatch           byte                                `json:"io_latch"`
	Rendered          bool                                `json:"frame_returned"`
}

func (p *PPU2) state() ppuState {
	return ppuState{
		Registers:         p.registers.State(),
		InternalRegisters: p.internalRegisters.State(),
		Background:        p.bgController.State(),
		Sprite:            p.spController.State(),
		Dot:               p.dot,
		Scanline:          p.scanline,
		OddFrame:          p.oddFrame,
		ReadBuffer:        p.readBuffer,
		IOLatch:           p.ioLatch,
		Rendered:          p.rendered,
	}
}

// MarshalState ...
func (p *PPU2) MarshalState() (json.RawMessage, error) {
	return encodeState(p.state())
}

// UnmarshalState ...
func (p *PPU2) UnmarshalState(data json.RawMessage) error {
	s := NewPPU2().(*PPU2).state()
	if err := decodeState(data, &s); err != nil {
		return fmt.Errorf("failed to load ppu state: %w", err)
	}
	if s.Dot >= ppuDotsPerLine || s.Scanline > ppuPreRenderLine {
		return fmt.Errorf("failed to load ppu state, position is out of range; dot: %v, scanline: %v", s.Dot, s.Scanline)
	}
	if err := s.InternalRegisters.Validate(); err != nil {
		return fmt.Errorf("failed to load ppu state: %w", err)
	}
	if err := p.spController.SetState(s.Sprite); err != nil {
		return fmt.Errorf("failed to load ppu state: %w", err)
	}
	p.registers.SetState(s.Registers)
	p.internalRegisters.SetState(s.InternalRegisters)
	p.bgController.SetState(s.Background)
	p.dot = s.Dot
	p.scanline = s.Scanline
	p.oddFrame = s.OddFrame
	p.readBuffer = s.ReadBuffer
	p.ioLatch = s.IOLatch
	p.rendered = s.Rendered
	p.recorder.Dot = p.dot
	p.recorder.Scanline = p.scanline
	return nil
}

// apuState ... APU の状態
type apuState struct {
	FrameCounter   component.APUFrameCounterState    `json:"frame_counter"`
	LengthCounters []component.APULengthCounterState `json:"length_counters"` // 矩形波 1・矩形波 2・三角波・ノイズの順
	Pulse1         component.APUPulseState           `json:"pulse1"`
	Pulse2         component.APUPulseState           `json:"pulse2"`
	Triangle       component.APUTriangleState        `json:"triangle"`
	Noise          component.APUNoiseState           `json:"noise"`
	DMC            component.APUDMCState             `json:"dmc"`
	DMCLoadPending bool                              `json:"dmc_load_pending"`
	Cycles         uint64                            `json:"cpu_cycles"`
	IRQActive      bool                              `json:"irq_line"`
}

func (a *APU) state() apuState {
	s := apuState{
		FrameCounter:   a.frameCounter.State(),
		LengthCounters: make([]component.APULengthCounterState, len(a.lengthCounters)),
		Pulse1:         a.pulse1.State(),
		Pulse2:         a.pulse2.State(),
		Triangle:       a.triangle.State(),
		Noise:          a.noise.State(),
		DMC:            a.dmc.State(),
		DMCLoadPending: a.dmcLoadPending,
		Cycles:         a.cycles,
		IRQActive:      a.irqActive,
	}
	for i, l := range a.lengthCounters {
		s.LengthCounters[i] = l.State()
	}
	return s
}

// MarshalState ...
func (a *APU) MarshalState() (json.RawMessage, error) {
	return encodeState(a.state())
}

// UnmarshalState ... IRQ 線の状態は CPU の状態にも入っているので、CPU へは伝え直さない
func (a *APU) UnmarshalState(data json.RawMessage) error {
	s := NewAPU().(*APU).state()
	if err := decodeState(data, &s); err != nil {
		return fmt.Errorf("failed to load apu state: %w", err)
	}
	if len(s.LengthCounters) != len(a.lengthCounters) {
		return fmt.Errorf("failed to load apu state, length counter count mismatch; want: %v, got: %v", len(a.lengthCounters), len(s.LengthCounters))
	}
	if err := errors.Join(s.FrameCounter.Validate(), s.Pulse1.Validate(), s.Pulse2.Validate(), s.Triangle.Validate(), s.Noise.Validate(), s.DMC.Validate()); err != nil {
		return fmt.Errorf("failed to load apu state: %w", err)
	}
	a.frameCounter.SetState(s.FrameCounter)
	for i, l := range a.lengthCounters {
		l.SetState(s.LengthCounters[i])
	}
	a.pulse1.SetState(s.Pulse1)
	a.pulse2.SetState(s.Pulse2)
	a.triangle.SetState(s.Triangle)
	a.noise.SetState(s.Noise)
	a.dmc.SetState(s.DMC)
	a.dmcLoadPending = s.DMCLoadPending
	a.cycles = s.Cycles
	a.irqActive = s.IRQActive
	return nil
}

// busState ... Bus の状態（CPU の RAM・I/O・拡張 RAM、CHR-RAM、VRAM、コントローラの読み出し位置）
type busState struct {
	WRAM          domain.HexBytes   `json:"wram"`
	IO            domain.HexBytes   `json:"io"`
	ExRAM         domain.HexBytes   `json:"exram"`
	CHRRAM        domain.HexBytes   `json:"chr_ram,omitempty"` // CHR-RAM の ROM のときだけ
	NameTables    []domain.HexBytes `json:"name_tables"`       // $2000・$2400・$2800・$2C00 の4面（属性テーブルを含む 1KB ずつ）
	Palettes      domain.HexBytes   `json:"palettes"`          // $3F00〜$3F1F
	StallCycles   int               `json:"stall_cycles"`
	PadStrobe     bool              `json:"pad_strobe"`
	PadReadCounts []int             `json:"pad_read_counts"` // 1P・2P
}

// stateOfBus ... Bus の部品から busState を作る。chr は CHR-RAM のときだけ渡す（CHR-ROM なら nil）
func stateOfBus(wram, io, exram, chr []byte, vram *domain.VRAM) busState {
	s := busState{
		WRAM:  bytes.Clone(wram),
		IO:    bytes.Clone(io),
		ExRAM: bytes.Clone(exram),
	}
	if chr != nil {
		s.CHRRAM = bytes.Clone(chr)
	}
	nameTables, attributes := vramTables(vram)
	for i := range nameTables {
		s.NameTables = append(s.NameTables, domain.HexBytes(append(bytes.Clone(nameTables[i]), attributes[i]...)))
	}
	for _, p := range vram.BackgroundPalette {
		s.Palettes = append(s.Palettes, p...)
	}
	for _, p := range vram.SpritePalette {
		s.Palettes = append(s.Palettes, p...)
	}
	return s
}

func vramTables(v *domain.VRAM) (nameTables, attributes [4][]byte) {
	return [4][]byte{v.NameTable0, v.NameTable1, v.NameTable2, v.NameTable3},
		[4][]byte{v.AttributeTable0, v.AttributeTable1, v.AttributeTable2, v.AttributeTable3}
}

func (b *Bus) chrRAM() []byte {
	if !b.chrWritable {
		return nil
	}
	return *b.charactorROM
}

// MarshalState ...
func (b *Bus) MarshalState() (json.RawMessage, error) {
	if err := b.validate(); err != nil {
		return nil, err
	}
	s := stateOfBus(b.wram, b.io, b.exram, b.chrRAM(), b.vram)
	s.StallCycles = b.stallCycles
	s.PadStrobe = b.padStrobe
	s.PadReadCounts = []int{b.pad1ReadCount, b.pad2ReadCount}
	return encodeState(s)
}

// UnmarshalState ... 大きさが合わない領域があれば、何も書き換えずにエラーを返す
func (b *Bus) UnmarshalState(data json.RawMessage) error {
	if err := b.validate(); err != nil {
		return err
	}
	// 電源を入れた直後の Bus（I/O の初期値は NewBus が決める）と VRAM を初期値にする
	fresh := NewBus().(*Bus)
	var chr []byte
	if b.chrWritable {
		chr = make([]byte, len(*b.charactorROM))
	}
	s := stateOfBus(fresh.wram, fresh.io, fresh.exram, chr, domain.NewVRAM())
	s.PadReadCounts = []int{0, 0}
	if err := decodeState(data, &s); err != nil {
		return fmt.Errorf("failed to load bus state: %w", err)
	}

	type area struct {
		name string
		dst  []byte
		src  []byte
	}
	areas := []area{{"wram", b.wram, s.WRAM}, {"io", b.io, s.IO}, {"exram", b.exram, s.ExRAM}}
	if b.chrWritable {
		areas = append(areas, area{"chr_ram", *b.charactorROM, s.CHRRAM})
	} else if len(s.CHRRAM) != 0 {
		return fmt.Errorf("failed to load bus state, state has chr_ram but rom has chr-rom; size: %v", len(s.CHRRAM))
	}
	if len(s.NameTables) != 4 {
		return fmt.Errorf("failed to load bus state, name table count mismatch; want: 4, got: %v", len(s.NameTables))
	}
	nameTables, attributes := vramTables(b.vram)
	for i := range nameTables {
		nt := s.NameTables[i]
		if len(nt) != len(nameTables[i])+len(attributes[i]) {
			return fmt.Errorf("failed to load bus state, size mismatch; area: name_tables[%v], want: %v, got: %v", i, len(nameTables[i])+len(attributes[i]), len(nt))
		}
		areas = append(areas,
			area{fmt.Sprintf("name_tables[%v]", i), nameTables[i], nt[:len(nameTables[i])]},
			area{fmt.Sprintf("name_tables[%v]", i), attributes[i], nt[len(nameTables[i]):]},
		)
	}
	palettes := append(append([]domain.Palette{}, b.vram.BackgroundPalette...), b.vram.SpritePalette...)
	if len(s.Palettes) != len(palettes)*4 {
		return fmt.Errorf("failed to load bus state, size mismatch; area: palettes, want: %v, got: %v", len(palettes)*4, len(s.Palettes))
	}
	for i, p := range palettes {
		areas = append(areas, area{"palettes", p, s.Palettes[i*4 : i*4+4]})
	}
	if len(s.PadReadCounts) != 2 {
		return fmt.Errorf("failed to load bus state, pad count mismatch; want: 2, got: %v", len(s.PadReadCounts))
	}
	for _, c := range s.PadReadCounts {
		if c < 0 || c > len(domain.ButtonList) {
			return fmt.Errorf("failed to load bus state, pad read count is out of range; value: %v, max: %v", c, len(domain.ButtonList))
		}
	}
	if s.StallCycles < 0 || s.StallCycles > maxStateCycles {
		return fmt.Errorf("failed to load bus state, stall cycles is out of range; value: %v, max: %v", s.StallCycles, maxStateCycles)
	}
	for _, a := range areas {
		if len(a.dst) != len(a.src) {
			return fmt.Errorf("failed to load bus state, size mismatch; area: %v, want: %v, got: %v", a.name, len(a.dst), len(a.src))
		}
	}
	for _, a := range areas {
		copy(a.dst, a.src)
	}

	b.stallCycles = s.StallCycles
	b.padStrobe = s.PadStrobe
	b.pad1ReadCount = s.PadReadCounts[0]
	b.pad2ReadCount = s.PadReadCounts[1]
	return nil
}

// コンストラクタが domain の interface を返すので、状態を保存できることをここで確かめる
var (
	_ domain.StateSaver = (*CPU)(nil)
	_ domain.StateSaver = (*PPU2)(nil)
	_ domain.StateSaver = (*APU)(nil)
	_ domain.StateSaver = (*Bus)(nil)
)
