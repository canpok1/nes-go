package component_test

import (
	"reflect"
	"testing"
	"unsafe"

	"nes-go/pkg/impl/component"
)

// fillFields は v（構造体を指すポインタ）のフィールドを、ゼロ値でない値で埋める（非公開のフィールドも含める）。
// interface（バスなど）と、部品の外で持つ長さカウンタ（*APULengthCounter）は状態に入らないので埋めない
func fillFields(v reflect.Value, n *int) {
	lengthType := reflect.TypeOf(&component.APULengthCounter{})
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() || v.Type() == lengthType {
			return
		}
		fillFields(v.Elem(), n)
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			f := v.Field(i)
			f = reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem()
			fillFields(f, n)
		}
	case reflect.Slice:
		if v.Len() == 0 {
			v.Set(reflect.MakeSlice(v.Type(), 3, 3))
		}
		for i := 0; i < v.Len(); i++ {
			fillFields(v.Index(i), n)
		}
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		*n++
		v.SetUint(uint64(*n))
	case reflect.Int, reflect.Int64:
		*n++
		v.SetInt(int64(*n))
	}
}

// TestStateRoundTrip は、部品のフィールドをすべて埋めて State から SetState で別の部品に移すと、同じ中身になることを確かめる
// （部品に状態を足したのに State・SetState に足し忘れると失敗する）
func TestStateRoundTrip(t *testing.T) {
	newLength := component.NewAPULengthCounter
	tests := []struct {
		name string
		// fresh は新しい部品を2つ作る（埋める元と、移す先）
		fresh func() (src, dst any)
		copy  func(src, dst any) error
		// adjust は埋めたあとに、ありえない値（ビット幅を超える値）を直す
		adjust func(src any)
	}{
		{
			name:  "when cpu registers are copied, keep all fields",
			fresh: func() (any, any) { return component.NewCPURegisters(), component.NewCPURegisters() },
			copy: func(s, d any) error {
				d.(*component.CPURegisters).SetState(s.(*component.CPURegisters).State())
				return nil
			},
		},
		{
			name:  "when ppu registers are copied, keep all fields",
			fresh: func() (any, any) { return component.NewPPURegisters(), component.NewPPURegisters() },
			copy: func(s, d any) error {
				d.(*component.PPURegisters).SetState(s.(*component.PPURegisters).State())
				return nil
			},
			// PPUCTRL・PPUMASK は書いた1バイトで表すので、フィールドを1バイトに収まる値にする
			adjust: func(s any) {
				s.(*component.PPURegisters).PPUCtrl.UpdateAll(0xA5)
				s.(*component.PPURegisters).PPUMask.UpdateAll(0x5B)
			},
		},
		{
			name:  "when ppu internal registers are copied, keep all fields",
			fresh: func() (any, any) { return component.NewPPUInnerRegisters(), component.NewPPUInnerRegisters() },
			copy: func(s, d any) error {
				d.(*component.PPUInternalRegisters).SetState(s.(*component.PPUInternalRegisters).State())
				return nil
			},
		},
		{
			name:  "when background controller is copied, keep all fields",
			fresh: func() (any, any) { return component.NewBackgroundController(), component.NewBackgroundController() },
			copy: func(s, d any) error {
				d.(*component.BackgroundController).SetState(s.(*component.BackgroundController).State())
				return nil
			},
		},
		{
			name:  "when sprite controller is copied, keep all fields",
			fresh: func() (any, any) { return component.NewSpriteController(), component.NewSpriteController() },
			copy: func(s, d any) error {
				return d.(*component.SpriteController).SetState(s.(*component.SpriteController).State())
			},
		},
		{
			name:  "when frame counter is copied, keep all fields",
			fresh: func() (any, any) { return component.NewAPUFrameCounter(), component.NewAPUFrameCounter() },
			copy: func(s, d any) error {
				d.(*component.APUFrameCounter).SetState(s.(*component.APUFrameCounter).State())
				return nil
			},
		},
		{
			name:  "when length counter is copied, keep all fields",
			fresh: func() (any, any) { return newLength(), newLength() },
			copy: func(s, d any) error {
				d.(*component.APULengthCounter).SetState(s.(*component.APULengthCounter).State())
				return nil
			},
		},
		{
			name: "when pulse is copied, keep all fields",
			fresh: func() (any, any) {
				l := newLength()
				return component.NewAPUPulse(true, l), component.NewAPUPulse(true, l)
			},
			copy: func(s, d any) error {
				d.(*component.APUPulse).SetState(s.(*component.APUPulse).State())
				return nil
			},
		},
		{
			name: "when triangle is copied, keep all fields",
			fresh: func() (any, any) {
				l := newLength()
				return component.NewAPUTriangle(l), component.NewAPUTriangle(l)
			},
			copy: func(s, d any) error {
				d.(*component.APUTriangle).SetState(s.(*component.APUTriangle).State())
				return nil
			},
		},
		{
			name: "when noise is copied, keep all fields",
			fresh: func() (any, any) {
				l := newLength()
				return component.NewAPUNoise(l), component.NewAPUNoise(l)
			},
			copy: func(s, d any) error {
				d.(*component.APUNoise).SetState(s.(*component.APUNoise).State())
				return nil
			},
		},
		{
			name:  "when dmc is copied, keep all fields",
			fresh: func() (any, any) { return component.NewAPUDMC(), component.NewAPUDMC() },
			copy: func(s, d any) error {
				d.(*component.APUDMC).SetState(s.(*component.APUDMC).State())
				return nil
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src, dst := tt.fresh()
			n := 0
			fillFields(reflect.ValueOf(src), &n)
			if tt.adjust != nil {
				tt.adjust(src)
			}
			if err := tt.copy(src, dst); err != nil {
				t.Fatalf("failed to copy state\nerr: %v", err)
			}
			if !reflect.DeepEqual(src, dst) {
				t.Errorf("wrong state\nwant: %#v\ngot : %#v", src, dst)
			}
		})
	}
}
