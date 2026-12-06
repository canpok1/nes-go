package impl

import (
	"reflect"
	"testing"
	"unsafe"

	"nes-go/pkg/domain"
	"nes-go/pkg/impl/component"
)

// writable ... 非公開のフィールドにも書けるようにした v
func writable(v reflect.Value) reflect.Value {
	return reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem()
}

// fillValue は v をゼロ値でない値（1〜3。状態の範囲の検査に引っかからないよう小さくする）で埋める。
// スライスは長さを変えずに中身を埋め、空なら3つ足す。interface は埋めない
func fillValue(v reflect.Value, n *int) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			fillValue(v.Elem(), n)
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			fillValue(writable(v.Field(i)), n)
		}
	case reflect.Array:
		for i := 0; i < v.Len(); i++ {
			fillValue(v.Index(i), n)
		}
	case reflect.Slice:
		if v.Len() == 0 {
			v.Set(reflect.MakeSlice(v.Type(), 3, 3))
		}
		for i := 0; i < v.Len(); i++ {
			fillValue(v.Index(i), n)
		}
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		*n++
		v.SetUint(uint64(*n%3 + 1))
	case reflect.Int, reflect.Int64:
		*n++
		v.SetInt(int64(*n%3 + 1))
	}
}

// fillExcept は構造体を指す p のフィールドのうち、skip に無いものを埋める
func fillExcept(p any, skip map[string]bool) {
	v := reflect.ValueOf(p).Elem()
	n := 0
	for i := 0; i < v.NumField(); i++ {
		if !skip[v.Type().Field(i).Name] {
			fillValue(writable(v.Field(i)), &n)
		}
	}
}

// diffFields は構造体を指す a と b のフィールドのうち、skip に無くて中身が違うものの名前を返す
func diffFields(a, b any, skip map[string]bool) []string {
	va, vb := reflect.ValueOf(a).Elem(), reflect.ValueOf(b).Elem()
	var diff []string
	for i := 0; i < va.NumField(); i++ {
		name := va.Type().Field(i).Name
		if skip[name] {
			continue
		}
		if !reflect.DeepEqual(writable(va.Field(i)).Interface(), writable(vb.Field(i)).Interface()) {
			diff = append(diff, name)
		}
	}
	return diff
}

func newStateTestBus(chrRAM bool) *Bus {
	prg := make(domain.PRGROM, 0x8000)
	chr := make(domain.CHRROM, 0x2000)
	if chrRAM {
		chr = domain.CHRROM{}
	}
	b := NewBus().(*Bus)
	b.Setup(&domain.ROM{Header: &domain.INESHeader{}, Prgrom: &prg, Chrrom: &chr}, NewPPU2(), NewCPU(nil), NewAPU(), domain.NewVRAM(), nil, nil)
	return b
}

// TestStateFields は、部品の状態を持つフィールドをすべて埋めて MarshalState から UnmarshalState で別の部品に移すと、
// 同じ中身になることを確かめる（部品にフィールドを足したのに、状態の保存に足し忘れると失敗する）。
// skip は状態に入れないフィールド（つなぐ先・画面のバッファ・音の出力・ROM など）
func TestStateFields(t *testing.T) {
	tests := []struct {
		name   string
		fresh  func() domain.StateSaver
		skip   map[string]bool
		adjust func(s domain.StateSaver) // 埋めたあとに、ありえない値を直す
	}{
		{
			name:  "when cpu state is copied, keep all fields",
			fresh: func() domain.StateSaver { return NewCPU(nil).(*CPU) },
			// つなぐ先・電源投入時の PC の指定（nestest 用）・実行ログ・命令の工場は状態ではない
			skip: map[string]bool{"bus": true, "firstPC": true, "executeLog": true, "iFactory": true},
		},
		{
			name:  "when ppu state is copied, keep all fields",
			fresh: func() domain.StateSaver { return NewPPU2().(*PPU2) },
			// 画面のバッファは次のフレームで描き直す
			skip: map[string]bool{"bus": true, "images": true, "recorder": true},
			adjust: func(s domain.StateSaver) {
				p := s.(*PPU2)
				p.dot, p.scanline = 100, 200
				p.internalRegisters.SetState(component.PPUInternalRegistersState{V: 0x1234, T: 0x2345, X: 5, W: 1})
				p.registers.PPUCtrl.UpdateAll(0xA5)
				p.registers.PPUMask.UpdateAll(0x5B)
			},
		},
		{
			name:  "when apu state is copied, keep all fields",
			fresh: func() domain.StateSaver { return NewAPU().(*APU) },
			// 音の出力先と間引きの途中経過は、エミュレーションの結果に影響しない
			skip: map[string]bool{"bus": true, "sink": true, "sampler": true},
			// 矩形波の負方向のスイープの足し方は作ったときに決まる（状態ではない）ので、矩形波 2 は元の false に戻す
			adjust: func(s domain.StateSaver) {
				writable(reflect.ValueOf(s.(*APU).pulse2).Elem().FieldByName("onesComplement")).SetBool(false)
			},
		},
		{
			name:  "when bus state with chr-rom is copied, keep all fields",
			fresh: func() domain.StateSaver { return newStateTestBus(false) },
			// ROM から決まるもの（PRG-ROM・CHR-ROM・ミラーリング）、つなぐ先、何もつながっていない拡張 ROM の領域は状態ではない
			skip: map[string]bool{"exrom": true, "programROM": true, "ppu": true, "cpu": true, "apu": true, "pad1": true, "pad2": true, "charactorROM": true, "chrWritable": true, "mirroring": true, "setupped": true},
		},
		{
			name:  "when bus state with chr-ram is copied, keep all fields",
			fresh: func() domain.StateSaver { return newStateTestBus(true) },
			skip:  map[string]bool{"exrom": true, "programROM": true, "ppu": true, "cpu": true, "apu": true, "pad1": true, "pad2": true, "chrWritable": true, "mirroring": true, "setupped": true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src, dst := tt.fresh(), tt.fresh()
			fillExcept(src, tt.skip)
			if tt.adjust != nil {
				tt.adjust(src)
			}
			data, err := src.MarshalState()
			if err != nil {
				t.Fatalf("failed to marshal state\nerr: %v", err)
			}
			if err := dst.UnmarshalState(data); err != nil {
				t.Fatalf("failed to unmarshal state\nerr: %v", err)
			}
			if diff := diffFields(src, dst, tt.skip); len(diff) > 0 {
				t.Errorf("wrong fields after copy\nwant: none\ngot : %v", diff)
			}
		})
	}
}
