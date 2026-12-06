package domain

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

// ステートセーブ（エミュレータの状態のファイル保存・読み込み）。形式は JSON で、キーと値の意味は
// docs/development/state-format.md に書く。Go にもプログラムの版にも依存しない形にするため、次のように扱う。
//
//   - 部品の種類（nes・cpu・ppu・apu・bus）をキーにして、部品ごとの状態を値に置く
//   - 読み込むときは、電源を入れた直後の値を初期値にして、ファイルにあるキーだけ上書きする。知らないキーは無視する
//   - 形式の版（StateFormatVersion）は、キーの意味が変わって古いファイルを正しく読めなくなるときだけ上げる。
//     キーを足すだけなら上げない（古いファイルは足したキーが初期値のまま読める）

// StateFormatName ... 状態のファイルの format の値
const StateFormatName = "nes-go-state"

// StateFormatVersion ... 状態のファイルの形式の版。これより新しい版のファイルは読み込みを断る
const StateFormatVersion = 1

var (
	// ErrStateFormat ... 状態のファイルではない、または壊れている
	ErrStateFormat = errors.New("not a nes-go state file or broken")
	// ErrStateVersion ... 状態のファイルの形式の版が、このプログラムの知らない版
	ErrStateVersion = errors.New("unsupported state format version")
	// ErrStateROMMismatch ... 状態のファイルが、いま開いている ROM のものではない
	ErrStateROMMismatch = errors.New("state file is for another rom")
)

// StateSaver ... 状態を保存・読み込みできる部品。MarshalState は部品の状態を JSON の値（オブジェクト）で返す。
// UnmarshalState は電源を入れた直後の値を初期値にして、data にあるキーだけ上書きした状態にする（data が空なら初期値にする）
type StateSaver interface {
	MarshalState() (json.RawMessage, error)
	UnmarshalState(data json.RawMessage) error
}

// HexBytes ... JSON では16進の文字列（"00ff..."）で表すバイト列
type HexBytes []byte

// MarshalJSON ...
func (h HexBytes) MarshalJSON() ([]byte, error) {
	return json.Marshal(hex.EncodeToString(h))
}

// UnmarshalJSON ...
func (h *HexBytes) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("failed to parse hex bytes: %w", err)
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return fmt.Errorf("failed to parse hex bytes: %w", err)
	}
	*h = b
	return nil
}

// stateFile ... 状態のファイル全体
type stateFile struct {
	Format    string          `json:"format"`
	Version   int             `json:"version"`
	ROMSHA256 string          `json:"rom_sha256"`
	NES       json.RawMessage `json:"nes,omitempty"`
	CPU       json.RawMessage `json:"cpu,omitempty"`
	PPU       json.RawMessage `json:"ppu,omitempty"`
	APU       json.RawMessage `json:"apu,omitempty"`
	Bus       json.RawMessage `json:"bus,omitempty"`
}

// nesState ... NES 全体の進み具合（命令とフレームの区切りのどこにいるか）
type nesState struct {
	PPUDelayCycle  int  `json:"ppu_delay_cycle"`
	CPUBeforeCycle int  `json:"cpu_before_cycle"`
	FrameEnded     bool `json:"frame_ended"`
	RecorderCycle  int  `json:"cpu_cycle"`
}

// powerOnNESState ... 電源を入れた直後（setup の直後）の nesState
func powerOnNESState() nesState {
	return nesState{PPUDelayCycle: 7}
}

type statePart struct {
	name  string
	saver any
	data  *json.RawMessage
}

func (n *NES) stateParts(f *stateFile) []statePart {
	return []statePart{{"cpu", n.CPU, &f.CPU}, {"ppu", n.PPU, &f.PPU}, {"apu", n.APU, &f.APU}, {"bus", n.Bus, &f.Bus}}
}

// SaveState ... いまの状態を状態のファイルの中身（JSON）にする。
// Run1Cycle の呼び出しの合間か、Renderer.Render の中（どちらも Run1Cycle と同じ goroutine）で呼ぶ。
// フレームの区切り（AtFrameEnd が true）で保存すると、読み込んだあと次のフレームの入力（Pad.Load）から再生できる
func (n *NES) SaveState() ([]byte, error) {
	f, err := n.collectState()
	if err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to encode state: %w", err)
	}
	return append(data, '\n'), nil
}

func (n *NES) collectState() (*stateFile, error) {
	s := nesState{
		PPUDelayCycle:  n.ppuDelayCycle,
		CPUBeforeCycle: n.cpuBeforeCycle,
		FrameEnded:     n.frameEnded,
	}
	if n.Recorder != nil {
		s.RecorderCycle = n.Recorder.Cycle
	}
	nesData, err := json.Marshal(s)
	if err != nil {
		return nil, fmt.Errorf("failed to encode nes state: %w", err)
	}
	f := &stateFile{
		Format:    StateFormatName,
		Version:   StateFormatVersion,
		ROMSHA256: hex.EncodeToString(n.romHash[:]),
		NES:       nesData,
	}
	for _, p := range n.stateParts(f) {
		saver, ok := p.saver.(StateSaver)
		if !ok {
			return nil, fmt.Errorf("failed to save state, state saver is not implemented; part: %v", p.name)
		}
		data, err := saver.MarshalState()
		if err != nil {
			return nil, fmt.Errorf("failed to save %v state: %w", p.name, err)
		}
		*p.data = data
	}
	return f, nil
}

// LoadState ... 状態のファイルの中身から状態を戻す。いま開いている ROM と同じ ROM の状態だけを受け付ける。
// SaveState と同じく、Run1Cycle の呼び出しの合間か Renderer.Render の中で呼ぶ。失敗したときは状態を変えない
func (n *NES) LoadState(data []byte) error {
	var f stateFile
	if err := json.Unmarshal(data, &f); err != nil {
		return fmt.Errorf("failed to load state: %w: %w", ErrStateFormat, err)
	}
	if f.Format != StateFormatName {
		return fmt.Errorf("failed to load state; format: %#v: %w", f.Format, ErrStateFormat)
	}
	if f.Version < 1 {
		return fmt.Errorf("failed to load state, version is missing or invalid; version: %v: %w", f.Version, ErrStateFormat)
	}
	if f.Version > StateFormatVersion {
		return fmt.Errorf("failed to load state; version: %v, supported: 1-%v: %w", f.Version, StateFormatVersion, ErrStateVersion)
	}
	if f.ROMSHA256 != hex.EncodeToString(n.romHash[:]) {
		return fmt.Errorf("failed to load state: %w", ErrStateROMMismatch)
	}

	// 途中の部品で失敗しても元に戻せるよう、いまの状態を取っておく
	backup, err := n.collectState()
	if err != nil {
		return err
	}
	if err := n.applyState(&f); err != nil {
		if rerr := n.applyState(backup); rerr != nil {
			return fmt.Errorf("failed to load state, and failed to restore: %w", errors.Join(err, rerr))
		}
		return fmt.Errorf("failed to load state: %w: %w", ErrStateFormat, err)
	}
	return nil
}

func (n *NES) applyState(f *stateFile) error {
	s := powerOnNESState()
	if len(f.NES) > 0 {
		if err := json.Unmarshal(f.NES, &s); err != nil {
			return fmt.Errorf("failed to load nes state: %w", err)
		}
	}
	if s.PPUDelayCycle < 0 || s.PPUDelayCycle > powerOnNESState().PPUDelayCycle {
		return fmt.Errorf("failed to load nes state, ppu_delay_cycle is out of range; value: %v", s.PPUDelayCycle)
	}
	// 直前の命令のサイクル数は、OAMDMA（514）や DMC の DMA で止まったぶんを足しても 1024 に届かない
	if s.CPUBeforeCycle < 0 || s.CPUBeforeCycle > 1024 {
		return fmt.Errorf("failed to load nes state, cpu_before_cycle is out of range; value: %v", s.CPUBeforeCycle)
	}
	for _, p := range n.stateParts(f) {
		saver, ok := p.saver.(StateSaver)
		if !ok {
			return fmt.Errorf("failed to load state, state saver is not implemented; part: %v", p.name)
		}
		if err := saver.UnmarshalState(*p.data); err != nil {
			return fmt.Errorf("failed to load %v state: %w", p.name, err)
		}
	}
	n.ppuDelayCycle = s.PPUDelayCycle
	n.cpuBeforeCycle = s.CPUBeforeCycle
	n.frameEnded = s.FrameEnded
	if n.Recorder != nil {
		n.Recorder.Cycle = s.RecorderCycle
	}
	return nil
}
