package component

import (
	"bytes"
	"errors"
	"fmt"

	"nes-go/pkg/domain"
)

// このファイルは、ステートセーブ（エミュレータの状態の保存と読み込み）のために、部品の内部状態を
// 取り出す State と、戻す SetState をまとめたもの。XxxState は値だけを持つ（ポインタやバスを含まない）。
// XxxState の JSON のキーは状態のファイルの形式そのもの（docs/development/state-format.md）なので、Go のフィールド名を変えてもキーは変えない。
// 部品に状態を足したら、ここの XxxState と State・SetState と形式のドキュメントにも足す（足し忘れると、読み込んだあとの振る舞いがずれる）

// CPURegistersState ... CPURegisters の状態
type CPURegistersState struct {
	A  byte   `json:"a"`
	X  byte   `json:"x"`
	Y  byte   `json:"y"`
	S  byte   `json:"s"`
	P  byte   `json:"p"` // ステータスレジスタ（bit 7 から N V R B D I Z C）
	PC uint16 `json:"pc"`
}

// State ...
func (r *CPURegisters) State() CPURegistersState {
	return CPURegistersState{A: r.A, X: r.X, Y: r.Y, S: r.S, P: r.P.ToByte(), PC: r.PC}
}

// SetState ... 命令が P をポインタで持つことがあるので、作り直さずに中身を書き換える
func (r *CPURegisters) SetState(s CPURegistersState) {
	r.A, r.X, r.Y, r.S, r.PC = s.A, s.X, s.Y, s.S, s.PC
	r.P.setByte(s.P)
}

// setByte ... ToByte の逆
func (s *CPUStatusRegister) setByte(b byte) {
	s.Negative = b&0x80 != 0
	s.Overflow = b&0x40 != 0
	s.Reserved = b&0x20 != 0
	s.BreakMode = b&0x10 != 0
	s.DecimalMode = b&0x08 != 0
	s.InterruptDisable = b&0x04 != 0
	s.Zero = b&0x02 != 0
	s.Carry = b&0x01 != 0
}

// PPURegistersState ... PPURegisters の状態
type PPURegistersState struct {
	PPUCtrl        byte `json:"ppuctrl"` // $2000 に書いた値
	PPUMask        byte `json:"ppumask"` // $2001 に書いた値
	VBlank         bool `json:"vblank"`  // PPUSTATUS の bit 7
	SpriteZeroHit  bool `json:"sprite_zero_hit"`
	SpriteOverflow bool `json:"sprite_overflow"`
	OAMAddr        byte `json:"oamaddr"`
	OAMDMA         byte `json:"oamdma"`
}

// State ...
func (r *PPURegisters) State() PPURegistersState {
	return PPURegistersState{
		PPUCtrl: r.PPUCtrl.ToByte(), PPUMask: r.PPUMask.ToByte(),
		VBlank: r.PPUStatus.VBlankHasStarted, SpriteZeroHit: r.PPUStatus.SpriteZeroHit, SpriteOverflow: r.PPUStatus.SpriteOverflow,
		OAMAddr: r.OAMAddr, OAMDMA: r.OAMDMA,
	}
}

// SetState ... 中身を書き換える（PPU はレジスタをポインタで持つ）
func (r *PPURegisters) SetState(s PPURegistersState) {
	r.PPUCtrl.UpdateAll(s.PPUCtrl)
	r.PPUMask.UpdateAll(s.PPUMask)
	r.PPUStatus.VBlankHasStarted = s.VBlank
	r.PPUStatus.SpriteZeroHit = s.SpriteZeroHit
	r.PPUStatus.SpriteOverflow = s.SpriteOverflow
	r.OAMAddr = s.OAMAddr
	r.OAMDMA = s.OAMDMA
}

// PPUInternalRegistersState ... PPU の内部レジスタ v・t・x・w
type PPUInternalRegistersState struct {
	V uint16 `json:"v"`
	T uint16 `json:"t"`
	X byte   `json:"x"`
	W byte   `json:"w"`
}

// State ...
func (p *PPUInternalRegisters) State() PPUInternalRegistersState {
	return PPUInternalRegistersState{V: p.v, T: p.t, X: p.x, W: p.w}
}

// SetState ...
func (p *PPUInternalRegisters) SetState(s PPUInternalRegistersState) {
	p.v, p.t, p.x, p.w = s.V, s.T, s.X, s.W
}

// BackgroundControllerState ... BG のシフトレジスタと次のタイルのデータ
type BackgroundControllerState struct {
	PatternRegisterL   uint16 `json:"pattern_shift_low"`
	PatternRegisterH   uint16 `json:"pattern_shift_high"`
	AttributeRegisterL uint16 `json:"attribute_shift_low"`
	AttributeRegisterH uint16 `json:"attribute_shift_high"`
	NextTileIndex      byte   `json:"next_tile_index"`
	NextAttribute      byte   `json:"next_attribute"`
	NextTilePatternL   byte   `json:"next_pattern_low"`
	NextTilePatternH   byte   `json:"next_pattern_high"`
}

// State ...
func (b *BackgroundController) State() BackgroundControllerState {
	return BackgroundControllerState{
		PatternRegisterL:   b.patternRegisterL,
		PatternRegisterH:   b.patternRegisterH,
		AttributeRegisterL: b.attributeRegisterL,
		AttributeRegisterH: b.attributeRegisterH,
		NextTileIndex:      b.NextTileIndex,
		NextAttribute:      b.NextAttribute,
		NextTilePatternL:   b.NextTilePatternL,
		NextTilePatternH:   b.NextTilePatternH,
	}
}

// SetState ...
func (b *BackgroundController) SetState(s BackgroundControllerState) {
	b.patternRegisterL = s.PatternRegisterL
	b.patternRegisterH = s.PatternRegisterH
	b.attributeRegisterL = s.AttributeRegisterL
	b.attributeRegisterH = s.AttributeRegisterH
	b.NextTileIndex = s.NextTileIndex
	b.NextAttribute = s.NextAttribute
	b.NextTilePatternL = s.NextTilePatternL
	b.NextTilePatternH = s.NextTilePatternH
}

// LineSpriteState ... 次のラインに描くスプライト1個ぶん
type LineSpriteState struct {
	X         byte `json:"x"`
	Attribute byte `json:"attribute"`
	PatternL  byte `json:"pattern_low"`
	PatternH  byte `json:"pattern_high"`
	IsZero    bool `json:"sprite_zero"`
}

// SpriteControllerState ... OAM と、次のラインに描くスプライト
type SpriteControllerState struct {
	OAM     domain.HexBytes   `json:"oam"`
	Sprites []LineSpriteState `json:"line_sprites"`
}

// State ...
func (s *SpriteController) State() SpriteControllerState {
	st := SpriteControllerState{OAM: domain.HexBytes(bytes.Clone(s.oam)), Sprites: make([]LineSpriteState, 0, len(s.sprites))}
	for _, sp := range s.sprites {
		st.Sprites = append(st.Sprites, LineSpriteState{X: sp.x, Attribute: sp.attribute, PatternL: sp.patternL, PatternH: sp.patternH, IsZero: sp.isZero})
	}
	return st
}

// SetState ... OAM の大きさが違うか、1ラインに描けるスプライトの数（MaxSpriteCount）より多ければ、何も変えずにエラーを返す
func (s *SpriteController) SetState(st SpriteControllerState) error {
	if len(st.OAM) != len(s.oam) {
		return fmt.Errorf("failed to set sprite state, oam size mismatch; want: %v, got: %v", len(s.oam), len(st.OAM))
	}
	if len(st.Sprites) > MaxSpriteCount {
		return fmt.Errorf("failed to set sprite state, too many line sprites; max: %v, got: %v", MaxSpriteCount, len(st.Sprites))
	}
	copy(s.oam, st.OAM)
	s.sprites = s.sprites[:0]
	for _, sp := range st.Sprites {
		s.sprites = append(s.sprites, lineSprite{x: sp.X, attribute: sp.Attribute, patternL: sp.PatternL, patternH: sp.PatternH, isZero: sp.IsZero})
	}
	return nil
}

// APUFrameCounterState ... フレームカウンタの状態
type APUFrameCounterState struct {
	FiveStep   bool `json:"five_step"`
	IRQInhibit bool `json:"irq_inhibit"`
	IRQFlag    bool `json:"irq_flag"`
	Cycle      int  `json:"cycle"`
	WriteDelay int  `json:"write_delay"`
	WriteValue byte `json:"write_value"`
}

// State ...
func (f *APUFrameCounter) State() APUFrameCounterState {
	return APUFrameCounterState{FiveStep: f.fiveStep, IRQInhibit: f.irqInhibit, IRQFlag: f.irqFlag, Cycle: f.cycle, WriteDelay: f.writeDelay, WriteValue: f.writeValue}
}

// SetState ...
func (f *APUFrameCounter) SetState(s APUFrameCounterState) {
	f.fiveStep, f.irqInhibit, f.irqFlag = s.FiveStep, s.IRQInhibit, s.IRQFlag
	f.cycle, f.writeDelay, f.writeValue = s.Cycle, s.WriteDelay, s.WriteValue
}

// APULengthCounterState ... 長さカウンタの状態
type APULengthCounterState struct {
	Enabled bool `json:"enabled"`
	Halt    bool `json:"halt"`
	Value   byte `json:"value"`
}

// State ...
func (l *APULengthCounter) State() APULengthCounterState {
	return APULengthCounterState{Enabled: l.enabled, Halt: l.halt, Value: l.value}
}

// SetState ...
func (l *APULengthCounter) SetState(s APULengthCounterState) {
	l.enabled, l.halt, l.value = s.Enabled, s.Halt, s.Value
}

// APUEnvelopeState ... エンベロープの状態
type APUEnvelopeState struct {
	Start    bool `json:"start"`
	Loop     bool `json:"loop"`
	Constant bool `json:"constant"`
	Volume   byte `json:"volume"`
	Divider  byte `json:"divider"`
	Decay    byte `json:"decay"`
}

// State ...
func (e *APUEnvelope) State() APUEnvelopeState {
	return APUEnvelopeState{Start: e.start, Loop: e.loop, Constant: e.constant, Volume: e.volume, Divider: e.divider, Decay: e.decay}
}

// SetState ...
func (e *APUEnvelope) SetState(s APUEnvelopeState) {
	e.start, e.loop, e.constant = s.Start, s.Loop, s.Constant
	e.volume, e.divider, e.decay = s.Volume, s.Divider, s.Decay
}

// APUPulseState ... 矩形波の状態（長さカウンタは APU が別に持つ）
type APUPulseState struct {
	Duty         byte             `json:"duty"`
	Step         byte             `json:"step"`
	TimerPeriod  uint16           `json:"timer_period"`
	TimerValue   uint16           `json:"timer_value"`
	Envelope     APUEnvelopeState `json:"envelope"`
	SweepEnabled bool             `json:"sweep_enabled"`
	SweepPeriod  byte             `json:"sweep_period"`
	SweepNegate  bool             `json:"sweep_negate"`
	SweepShift   byte             `json:"sweep_shift"`
	SweepDivider byte             `json:"sweep_divider"`
	SweepReload  bool             `json:"sweep_reload"`
}

// State ...
func (p *APUPulse) State() APUPulseState {
	return APUPulseState{
		Duty: p.duty, Step: p.step, TimerPeriod: p.timerPeriod, TimerValue: p.timerValue,
		Envelope:     p.envelope.State(),
		SweepEnabled: p.sweepEnabled, SweepPeriod: p.sweepPeriod, SweepNegate: p.sweepNegate,
		SweepShift: p.sweepShift, SweepDivider: p.sweepDivider, SweepReload: p.sweepReload,
	}
}

// SetState ...
func (p *APUPulse) SetState(s APUPulseState) {
	p.duty, p.step, p.timerPeriod, p.timerValue = s.Duty, s.Step, s.TimerPeriod, s.TimerValue
	p.envelope.SetState(s.Envelope)
	p.sweepEnabled, p.sweepPeriod, p.sweepNegate = s.SweepEnabled, s.SweepPeriod, s.SweepNegate
	p.sweepShift, p.sweepDivider, p.sweepReload = s.SweepShift, s.SweepDivider, s.SweepReload
}

// APUTriangleState ... 三角波の状態（長さカウンタは APU が別に持つ）
type APUTriangleState struct {
	Step         byte   `json:"step"`
	TimerPeriod  uint16 `json:"timer_period"`
	TimerValue   uint16 `json:"timer_value"`
	Control      bool   `json:"control"`
	LinearReload byte   `json:"linear_reload"`
	LinearValue  byte   `json:"linear_value"`
	ReloadFlag   bool   `json:"reload_flag"`
}

// State ...
func (t *APUTriangle) State() APUTriangleState {
	return APUTriangleState{Step: t.step, TimerPeriod: t.timerPeriod, TimerValue: t.timerValue, Control: t.control, LinearReload: t.linearReload, LinearValue: t.linearValue, ReloadFlag: t.reloadFlag}
}

// SetState ...
func (t *APUTriangle) SetState(s APUTriangleState) {
	t.step, t.timerPeriod, t.timerValue = s.Step, s.TimerPeriod, s.TimerValue
	t.control, t.linearReload, t.linearValue, t.reloadFlag = s.Control, s.LinearReload, s.LinearValue, s.ReloadFlag
}

// APUNoiseState ... ノイズの状態（長さカウンタは APU が別に持つ）
type APUNoiseState struct {
	Mode        bool             `json:"mode"`
	TimerPeriod uint16           `json:"timer_period"`
	TimerValue  uint16           `json:"timer_value"`
	Shift       uint16           `json:"shift"`
	Envelope    APUEnvelopeState `json:"envelope"`
}

// State ...
func (n *APUNoise) State() APUNoiseState {
	return APUNoiseState{Mode: n.mode, TimerPeriod: n.timerPeriod, TimerValue: n.timerValue, Shift: n.shift, Envelope: n.envelope.State()}
}

// SetState ...
func (n *APUNoise) SetState(s APUNoiseState) {
	n.mode, n.timerPeriod, n.timerValue, n.shift = s.Mode, s.TimerPeriod, s.TimerValue, s.Shift
	n.envelope.SetState(s.Envelope)
}

// APUDMCState ... DMC の状態
type APUDMCState struct {
	IRQEnabled     bool   `json:"irq_enabled"`
	Loop           bool   `json:"loop"`
	IRQFlag        bool   `json:"irq_flag"`
	TimerPeriod    uint16 `json:"timer_period"`
	TimerValue     uint16 `json:"timer_value"`
	SampleAddress  uint16 `json:"sample_address"`
	SampleLength   uint16 `json:"sample_length"`
	CurrentAddress uint16 `json:"current_address"`
	BytesRemaining uint16 `json:"bytes_remaining"`
	SampleBuffer   byte   `json:"sample_buffer"`
	BufferFilled   bool   `json:"buffer_filled"`
	Shift          byte   `json:"shift"`
	BitsRemaining  byte   `json:"bits_remaining"`
	Silence        bool   `json:"silence"`
	OutputLevel    byte   `json:"output_level"`
}

// State ...
func (d *APUDMC) State() APUDMCState {
	return APUDMCState{
		IRQEnabled: d.irqEnabled, Loop: d.loop, IRQFlag: d.irqFlag,
		TimerPeriod: d.timerPeriod, TimerValue: d.timerValue,
		SampleAddress: uint16(d.sampleAddress), SampleLength: d.sampleLength,
		CurrentAddress: uint16(d.currentAddress), BytesRemaining: d.bytesRemaining,
		SampleBuffer: d.sampleBuffer, BufferFilled: d.bufferFilled,
		Shift: d.shift, BitsRemaining: d.bitsRemaining, Silence: d.silence, OutputLevel: d.outputLevel,
	}
}

// SetState ...
func (d *APUDMC) SetState(s APUDMCState) {
	d.irqEnabled, d.loop, d.irqFlag = s.IRQEnabled, s.Loop, s.IRQFlag
	d.timerPeriod, d.timerValue = s.TimerPeriod, s.TimerValue
	d.sampleAddress, d.sampleLength = domain.Address(s.SampleAddress), s.SampleLength
	d.currentAddress, d.bytesRemaining = domain.Address(s.CurrentAddress), s.BytesRemaining
	d.sampleBuffer, d.bufferFilled = s.SampleBuffer, s.BufferFilled
	d.shift, d.bitsRemaining, d.silence, d.outputLevel = s.Shift, s.BitsRemaining, s.Silence, s.OutputLevel
}

// stateRange ... 状態の値が範囲に入っているかを確かめる。範囲外の値をそのまま使うと、表を引くところで範囲外になる
func stateRange(name string, v, maxValue int) error {
	if v < 0 || v > maxValue {
		return fmt.Errorf("failed to validate state, value is out of range; key: %v, value: %v, max: %v", name, v, maxValue)
	}
	return nil
}

// Validate ... 値が範囲に入っていなければエラーを返す
func (s APUEnvelopeState) Validate() error {
	return errors.Join(stateRange("volume", int(s.Volume), 15), stateRange("divider", int(s.Divider), 15), stateRange("decay", int(s.Decay), 15))
}

// Validate ... 値が範囲に入っていなければエラーを返す
func (s APUPulseState) Validate() error {
	return errors.Join(stateRange("duty", int(s.Duty), 3), stateRange("step", int(s.Step), 7), stateRange("timer_period", int(s.TimerPeriod), 0x07FF),
		stateRange("sweep_period", int(s.SweepPeriod), 7), stateRange("sweep_shift", int(s.SweepShift), 7), stateRange("sweep_divider", int(s.SweepDivider), 7), s.Envelope.Validate())
}

// Validate ... 値が範囲に入っていなければエラーを返す
func (s APUTriangleState) Validate() error {
	return errors.Join(stateRange("step", int(s.Step), 31), stateRange("timer_period", int(s.TimerPeriod), 0x07FF), stateRange("linear_reload", int(s.LinearReload), 0x7F), stateRange("linear_value", int(s.LinearValue), 0x7F))
}

// Validate ... 値が範囲に入っていなければエラーを返す
func (s APUNoiseState) Validate() error {
	return errors.Join(stateRange("shift", int(s.Shift), 0x7FFF), s.Envelope.Validate())
}

// Validate ... 値が範囲に入っていなければエラーを返す
func (s APUDMCState) Validate() error {
	return errors.Join(stateRange("output_level", int(s.OutputLevel), 0x7F), stateRange("bits_remaining", int(s.BitsRemaining), 8))
}

// Validate ... 値が範囲に入っていなければエラーを返す
func (s APUFrameCounterState) Validate() error {
	return errors.Join(stateRange("cycle", s.Cycle, 37282), stateRange("write_delay", s.WriteDelay, 4))
}

// Validate ... 値が範囲に入っていなければエラーを返す
func (s PPUInternalRegistersState) Validate() error {
	return errors.Join(stateRange("v", int(s.V), 0x7FFF), stateRange("t", int(s.T), 0x7FFF), stateRange("x", int(s.X), 7), stateRange("w", int(s.W), 1))
}
