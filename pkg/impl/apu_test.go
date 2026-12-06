package impl

import (
	"nes-go/pkg/domain"
	"nes-go/pkg/mock_domain"
	"testing"

	"go.uber.org/mock/gomock"
)

// apuWrite は APU のレジスタへの書き込み
type apuWrite struct {
	addr domain.Address
	data byte
}

func TestAPUReadStatus(t *testing.T) {
	tests := []struct {
		name   string
		writes []apuWrite
		cycles int // 書き込みのあと進める CPU サイクル数
		want   byte
	}{
		{
			name: "when power on, return 0x00",
			want: 0x00,
		},
		{
			// 長さカウンタが 0 より大きいチャンネルのビットが立つ
			name: "when all channels are enabled and length counters are loaded, return 0x0F",
			writes: []apuWrite{
				{0x4015, 0x0F},
				{0x4003, 0x08}, {0x4007, 0x08}, {0x400B, 0x08}, {0x400F, 0x08},
			},
			want: 0x0F,
		},
		{
			// 無効なチャンネルの長さカウンタはロードされない
			name: "when only pulse 2 is enabled, return 0x02",
			writes: []apuWrite{
				{0x4015, 0x02},
				{0x4003, 0x08}, {0x4007, 0x08}, {0x400B, 0x08}, {0x400F, 0x08},
			},
			want: 0x02,
		},
		{
			// 無効にすると長さカウンタが 0 になる
			name: "when noise is disabled after load, return 0x00",
			writes: []apuWrite{
				{0x4015, 0x08},
				{0x400F, 0x08},
				{0x4015, 0x00},
			},
			want: 0x00,
		},
		{
			// 番号 0x03 は 2。半フレーム（4 ステップのモードで 14,913・29,829 サイクル目）で1ずつ減って 0 になる
			name: "when length counter is 2 and clocked twice by half frames, return 0x00",
			writes: []apuWrite{
				{0x4017, 0x40},
				{0x4015, 0x01},
				{0x4003, 0x03 << 3},
			},
			cycles: 3 + 29829,
			want:   0x00,
		},
		{
			name: "when length counter is 2 and clocked once by half frame, return 0x01",
			writes: []apuWrite{
				{0x4017, 0x40},
				{0x4015, 0x01},
				{0x4003, 0x03 << 3},
			},
			cycles: 3 + 14913,
			want:   0x01,
		},
		{
			// 停止フラグ（$4000 の bit 5）が立っていれば減らない
			name: "when length counter is halted, return 0x01 after half frames",
			writes: []apuWrite{
				{0x4017, 0x40},
				{0x4015, 0x01},
				{0x4000, 0x20},
				{0x4003, 0x03 << 3},
			},
			cycles: 3 + 29829,
			want:   0x01,
		},
		{
			// 三角波の停止フラグは $4008 の bit 7
			name: "when triangle length counter is halted by 0x4008 bit 7, return 0x04 after half frames",
			writes: []apuWrite{
				{0x4017, 0x40},
				{0x4015, 0x04},
				{0x4008, 0x80},
				{0x400B, 0x03 << 3},
			},
			cycles: 3 + 29829,
			want:   0x04,
		},
		{
			// 4 ステップのモードで割り込みが許可されていれば、29,828 サイクル目にフレーム割り込みフラグが立つ
			name:   "when frame IRQ flag is set, return 0x40",
			cycles: 29828,
			want:   0x40,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mBus := mock_domain.NewMockBus(ctrl)
			mBus.EXPECT().SendIRQ(gomock.Any()).AnyTimes()

			a := NewAPU()
			a.SetBus(mBus)
			for _, w := range tt.writes {
				a.WriteRegister(w.addr, w.data)
			}
			a.Run(tt.cycles)

			if got := a.ReadStatus(); got != tt.want {
				t.Errorf("wrong status\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}

func TestAPUFrameIRQ(t *testing.T) {
	tests := []struct {
		name string
		// operate は APU を操作し、そのあいだに Bus へ送られる SendIRQ を mBus に期待させる
		operate func(a domain.APU, mBus *mock_domain.MockBus)
	}{
		{
			name: "when frame IRQ flag is set, send IRQ to bus",
			operate: func(a domain.APU, mBus *mock_domain.MockBus) {
				mBus.EXPECT().SendIRQ(true).Times(1)
				a.Run(29828)
			},
		},
		{
			name: "when frame IRQ flag is not set yet, not send IRQ",
			operate: func(a domain.APU, mBus *mock_domain.MockBus) {
				a.Run(29827)
			},
		},
		{
			// IRQ はレベルなので、フラグが立ち続けているあいだは送り直さない
			name: "when frame IRQ flag stays set, send IRQ only once",
			operate: func(a domain.APU, mBus *mock_domain.MockBus) {
				mBus.EXPECT().SendIRQ(true).Times(1)
				a.Run(29828)
				a.Run(100)
			},
		},
		{
			// $4015 を読むとフラグが下り、IRQ も下りる
			name: "when read status after frame IRQ, clear IRQ",
			operate: func(a domain.APU, mBus *mock_domain.MockBus) {
				gomock.InOrder(
					mBus.EXPECT().SendIRQ(true).Times(1),
					mBus.EXPECT().SendIRQ(false).Times(1),
				)
				a.Run(29828)
				a.ReadStatus()
			},
		},
		{
			// $4017 に I = 1 を書くとフラグが下り、IRQ も下りる
			name: "when write 0x40 to 0x4017 after frame IRQ, clear IRQ",
			operate: func(a domain.APU, mBus *mock_domain.MockBus) {
				gomock.InOrder(
					mBus.EXPECT().SendIRQ(true).Times(1),
					mBus.EXPECT().SendIRQ(false).Times(1),
				)
				a.Run(29828)
				a.WriteRegister(0x4017, 0x40)
			},
		},
		{
			// 5 ステップのモードではフレーム割り込みを出さない
			name: "when 5-step mode, not send IRQ",
			operate: func(a domain.APU, mBus *mock_domain.MockBus) {
				a.WriteRegister(0x4017, 0x80)
				a.Run(37282 * 2)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mBus := mock_domain.NewMockBus(ctrl)

			a := NewAPU()
			a.SetBus(mBus)
			tt.operate(a, mBus)
		})
	}
}

func TestBusAPURegisters(t *testing.T) {
	tests := []struct {
		name    string
		operate func(t *testing.T, b *Bus, c *CPU)
	}{
		{
			// Bus は 0x4015・0x4003 の書き込みを APU へ渡し、0x4015 の読み出しを APU から返す
			name: "when write 0x4015 and 0x4003 via bus, read 0x4015 returns pulse 1 bit",
			operate: func(t *testing.T, b *Bus, c *CPU) {
				mustWrite(t, b, 0x4015, 0x01)
				mustWrite(t, b, 0x4003, 0x08)
				got, err := b.ReadByCPU(0x4015)
				if err != nil {
					t.Fatalf("failed to read\nerr: %v", err)
				}
				if got != 0x01 {
					t.Errorf("wrong status\ngot : %#v\nwant: %#v", got, 0x01)
				}
			},
		},
		{
			// 実行ログ用の読み出しは APU の状態を変えない（nestest.log に合わせて最後に書いた値を返す）
			name: "when read 0x4015 by recorder, return last written value and not clear frame IRQ flag",
			operate: func(t *testing.T, b *Bus, c *CPU) {
				b.apu.Run(29828)
				got, err := b.ReadByRecorder(0x4015)
				if err != nil {
					t.Fatalf("failed to read\nerr: %v", err)
				}
				if got != 0xFF {
					t.Errorf("wrong data\ngot : %#v\nwant: %#v", got, 0xFF)
				}
				if !c.irqActive {
					t.Errorf("wrong IRQ\ngot : %v\nwant: %v", c.irqActive, true)
				}
			},
		},
		{
			// APU のフレーム割り込みは Bus を通して CPU の IRQ 線に届く
			name: "when frame IRQ flag is set, CPU receives IRQ via bus",
			operate: func(t *testing.T, b *Bus, c *CPU) {
				b.apu.Run(29828)
				if !c.irqActive {
					t.Errorf("wrong IRQ\ngot : %v\nwant: %v", c.irqActive, true)
				}
				if _, err := b.ReadByCPU(0x4015); err != nil {
					t.Fatalf("failed to read\nerr: %v", err)
				}
				if c.irqActive {
					t.Errorf("wrong IRQ after reading 0x4015\ngot : %v\nwant: %v", c.irqActive, false)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, b := newTestCPU(t)
			b.apu.SetBus(b)
			tt.operate(t, b, c)
		})
	}
}

func mustWrite(t *testing.T, b *Bus, addr domain.Address, data byte) {
	t.Helper()
	if err := b.WriteByCPU(addr, data); err != nil {
		t.Fatalf("failed to write\nerr: %v", err)
	}
}
