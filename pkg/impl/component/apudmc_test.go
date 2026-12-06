package component_test

import (
	"reflect"
	"testing"

	"nes-go/pkg/impl/component"
)

// dmcMemory は DMC が読むメモリの代わり。読んだアドレスを記録する
type dmcMemory struct {
	data  map[uint16]byte
	reads []uint16
}

// fetch は DMC が読みたがっていれば読んで渡す
func (m *dmcMemory) fetch(d *component.APUDMC) {
	if addr, ok := d.NeedsFetch(); ok {
		m.reads = append(m.reads, uint16(addr))
		d.Fill(m.data[uint16(addr)])
	}
}

// runDMC は CPU サイクル cycles 回ぶん、タイマーを進めて必要なら読む（APU.Run と同じ順）
func runDMC(d *component.APUDMC, m *dmcMemory, cycles int) {
	for i := 0; i < cycles; i++ {
		d.ClockTimer()
		m.fetch(d)
	}
}

// newTestDMC は、レート $F（54 サイクル）・開始 $C000・長さ length バイトにした DMC を返す
func newTestDMC(control byte, lengthReg byte) *component.APUDMC {
	d := component.NewAPUDMC()
	d.WriteControl(control | 0x0F)
	d.WriteSampleAddress(0x00)
	d.WriteSampleLength(lengthReg)
	return d
}

func TestAPUDMCOutputLevel(t *testing.T) {
	tests := []struct {
		name   string
		level  byte // $4011
		sample byte // $C000 の値
		want   []byte
	}{
		{
			// bit が 1 なら +2、0 なら -2。下位のビットから使う（$0F なら +2 ×4、-2 ×4）
			name:   "when sample bits are played, output level changes by 2 from low bit",
			level:  64,
			sample: 0x0F,
			want:   []byte{66, 68, 70, 72, 70, 68, 66, 64},
		},
		{
			// 125 より大きければ増やさない（127 を超えない）
			name:   "when output level is 126, it does not increase",
			level:  126,
			sample: 0xFF,
			want:   []byte{126, 126, 126, 126, 126, 126, 126, 126},
		},
		{
			// 2 より小さければ減らさない（0 を下回らない）
			name:   "when output level is 1, it does not decrease",
			level:  1,
			sample: 0x00,
			want:   []byte{1, 1, 1, 1, 1, 1, 1, 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newTestDMC(0x00, 0x00) // 1 バイト
			d.WriteOutputLevel(tt.level)
			m := &dmcMemory{data: map[uint16]byte{0xC000: tt.sample}}
			d.SetEnabled(true)
			m.fetch(d) // サンプルバッファを埋める

			// 電源投入時は出力サイクルの途中（無音）なので、最初の 8 回で出力サイクルが終わり、シフトレジスタへ移る
			runDMC(d, m, 54*8)
			var got []byte
			for i := 0; i < 8; i++ {
				runDMC(d, m, 54)
				got = append(got, d.Output())
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong output levels\ngot : %v\nwant: %v", got, tt.want)
			}
		})
	}
}

func TestAPUDMCWriteOutputLevel(t *testing.T) {
	// $4011 は再生していなくても、出力レベルをそのまま変える（bit 7 は使わない）
	tests := []struct {
		name string
		data byte
		want byte
	}{
		{name: "when $4011 is written, output level is set", data: 0x45, want: 0x45},
		{name: "when bit 7 is set, it is ignored", data: 0xC5, want: 0x45},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := component.NewAPUDMC()
			d.WriteOutputLevel(tt.data)
			if got := d.Output(); got != tt.want {
				t.Errorf("wrong output level\ngot : %v\nwant: %v", got, tt.want)
			}
		})
	}
}

func TestAPUDMCMemoryReader(t *testing.T) {
	tests := []struct {
		name      string
		control   byte // $4010 の bit 7（IRQ）・bit 6（ループ）
		address   byte // $4012
		lengthReg byte // $4013
		cycles    int
		wantReads []uint16
		wantIRQ   bool
		wantLive  bool // 残りバイトが 0 より大きいか
	}{
		{
			// 長さ 1×16+1 = 17 バイトを順に読む。読むのは、サンプルバッファがシフトレジスタへ移って空になったとき（8 刻みごと）
			name:      "when sample is played, read bytes in order until length",
			address:   0x00,
			lengthReg: 0x01,
			cycles:    54 * 8 * 20,
			wantReads: []uint16{
				0xC000, 0xC001, 0xC002, 0xC003, 0xC004, 0xC005, 0xC006, 0xC007, 0xC008,
				0xC009, 0xC00A, 0xC00B, 0xC00C, 0xC00D, 0xC00E, 0xC00F, 0xC010,
			},
			wantLive: false,
		},
		{
			// $FFFF の次は $8000 に戻る（$FFC0 から 65 バイト）
			name:      "when address passes $FFFF, it wraps to $8000",
			address:   0xFF,
			lengthReg: 0x04,
			cycles:    54 * 8 * 70,
			wantReads: append(seqAddresses(0xFFC0, 64), 0x8000),
			wantLive:  false,
		},
		{
			// IRQ が有効でループしないなら、残りバイトが 0 になったときに割り込みフラグが立つ
			name:      "when IRQ is enabled and sample ends, IRQ flag is set",
			control:   0x80,
			lengthReg: 0x00,
			cycles:    10,
			wantReads: []uint16{0xC000},
			wantIRQ:   true,
		},
		{
			// ループなら、終わったら最初から読み直し、割り込みフラグは立たない。
			// 読むのは 0 サイクル目と、出力サイクルが終わる 8 刻みごと（378・810 サイクル目）
			name:      "when loop is set, sample restarts without IRQ",
			control:   0xC0,
			lengthReg: 0x00,
			cycles:    54*8*2 + 100,
			wantReads: []uint16{0xC000, 0xC000, 0xC000},
			wantIRQ:   false,
			wantLive:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := component.NewAPUDMC()
			d.WriteControl(tt.control | 0x0F)
			d.WriteSampleAddress(tt.address)
			d.WriteSampleLength(tt.lengthReg)
			m := &dmcMemory{data: map[uint16]byte{}}
			d.SetEnabled(true)
			runDMC(d, m, tt.cycles)

			if !reflect.DeepEqual(m.reads, tt.wantReads) {
				t.Errorf("wrong reads\ngot : %#04x\nwant: %#04x", m.reads, tt.wantReads)
			}
			if got := d.IRQFlag(); got != tt.wantIRQ {
				t.Errorf("wrong IRQ flag\ngot : %v\nwant: %v", got, tt.wantIRQ)
			}
			if got := d.IsActive(); got != tt.wantLive {
				t.Errorf("wrong active\ngot : %v\nwant: %v", got, tt.wantLive)
			}
		})
	}
}

// seqAddresses は start から n 個の連続したアドレスを返す
func seqAddresses(start uint16, n int) []uint16 {
	s := make([]uint16, n)
	for i := range s {
		s[i] = start + uint16(i)
	}
	return s
}

func TestAPUDMCEnableAndIRQ(t *testing.T) {
	tests := []struct {
		name string
		// operate は IRQ 有効・長さ 1 バイトの DMC を操作する。m は読み出しに使う
		operate  func(t *testing.T, d *component.APUDMC, m *dmcMemory)
		wantIRQ  bool
		wantLive bool
	}{
		{
			// 無効にすると残りバイトが 0 になり、読み出しが止まる
			name: "when disabled, bytes remaining becomes 0",
			operate: func(t *testing.T, d *component.APUDMC, m *dmcMemory) {
				d.WriteSampleLength(0x01)
				d.SetEnabled(true)
				d.SetEnabled(false)
			},
			wantLive: false,
		},
		{
			// 再生中に有効にし直しても、やり直さない（残りバイトは減ったまま）
			name: "when enabled while playing, sample does not restart",
			operate: func(t *testing.T, d *component.APUDMC, m *dmcMemory) {
				d.WriteSampleLength(0x01)
				d.SetEnabled(true)
				m.fetch(d)
				d.SetEnabled(true)
				if _, ok := d.NeedsFetch(); ok {
					// サンプルバッファが埋まっているあいだは読まない
					t.Fatalf("wrong fetch\ngot : true\nwant: false (sample buffer is filled)")
				}
			},
			wantLive: true,
		},
		{
			// $4015 を書くと（有効・無効によらず）割り込みフラグが下りる
			name: "when $4015 is written, IRQ flag is cleared",
			operate: func(t *testing.T, d *component.APUDMC, m *dmcMemory) {
				d.SetEnabled(true)
				m.fetch(d)
				d.SetEnabled(false)
			},
			wantIRQ: false,
		},
		{
			// $4010 で IRQ を無効にすると割り込みフラグが下りる
			name: "when IRQ is disabled by $4010, IRQ flag is cleared",
			operate: func(t *testing.T, d *component.APUDMC, m *dmcMemory) {
				d.SetEnabled(true)
				m.fetch(d)
				d.WriteControl(0x0F)
			},
			wantIRQ: false,
		},
		{
			// $4010 で IRQ を有効なまま書いても割り込みフラグは下りない
			name: "when $4010 is written with IRQ enabled, IRQ flag stays",
			operate: func(t *testing.T, d *component.APUDMC, m *dmcMemory) {
				d.SetEnabled(true)
				m.fetch(d)
				d.WriteControl(0x8F)
			},
			wantIRQ: true,
		},
		{
			// $4013 を書いても、再生中のサンプルの長さは変わらない
			name: "when $4013 is written while playing, current length does not change",
			operate: func(t *testing.T, d *component.APUDMC, m *dmcMemory) {
				d.WriteSampleLength(0x01)
				d.SetEnabled(true)
				d.WriteSampleLength(0x00)
				runDMC(d, m, 54*8*20)
				if len(m.reads) != 17 {
					t.Fatalf("wrong number of reads\ngot : %v\nwant: 17", len(m.reads))
				}
			},
			wantIRQ: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newTestDMC(0x80, 0x00)
			m := &dmcMemory{data: map[uint16]byte{}}
			tt.operate(t, d, m)
			if got := d.IRQFlag(); got != tt.wantIRQ {
				t.Errorf("wrong IRQ flag\ngot : %v\nwant: %v", got, tt.wantIRQ)
			}
			if got := d.IsActive(); got != tt.wantLive {
				t.Errorf("wrong active\ngot : %v\nwant: %v", got, tt.wantLive)
			}
		})
	}
}
