package impl

import (
	"errors"
	"math"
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
		name         string
		cyclesBefore int // 書き込みの前に進める CPU サイクル数
		writes       []apuWrite
		cycles       int // 書き込みのあと進める CPU サイクル数
		want         byte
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
			// 番号 0x03 は 2。半フレーム（4 ステップのモードで 14,913・29,829 サイクル目）で1ずつ減って 0 になる。
			// サイクル 0 からの STA $4017 は書き込みが奇数（put）サイクル（頭から 3 サイクル後）になるので、3 サイクル後に効く
			name: "when length counter is 2 and clocked twice by half frames, return 0x00",
			writes: []apuWrite{
				{0x4017, 0x40},
				{0x4015, 0x01},
				{0x4003, 0x03 << 3},
			},
			cycles: 4 + 29829,
			want:   0x00,
		},
		{
			name: "when length counter is 2 and clocked once by half frame, return 0x01",
			writes: []apuWrite{
				{0x4017, 0x40},
				{0x4015, 0x01},
				{0x4003, 0x03 << 3},
			},
			cycles: 4 + 14913,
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
			cycles: 4 + 29829,
			want:   0x01,
		},
		{
			// 命令の頭が偶数サイクルなら書き込みは奇数（put）サイクルになり、3 サイクル後に効く。2回目の半フレームは 3 + 29,829 サイクル目
			name: "when write 0x4017 at put cycle, length counter is clocked twice after 3 + 29829 cycles",
			writes: []apuWrite{
				{0x4017, 0x40},
				{0x4015, 0x01},
				{0x4003, 0x03 << 3},
			},
			cycles: 3 + 29829,
			want:   0x00,
		},
		{
			// 命令の頭が奇数サイクルなら書き込みは偶数（get）サイクルになり、4 サイクル後に効くので、3 + 29,829 サイクル目では2回目の半フレームがまだ来ていない
			name:         "when write 0x4017 at get cycle, length counter is clocked once after 3 + 29829 cycles",
			cyclesBefore: 1,
			writes: []apuWrite{
				{0x4017, 0x40},
				{0x4015, 0x01},
				{0x4003, 0x03 << 3},
			},
			cycles: 3 + 29829,
			want:   0x01,
		},
		{
			// 矩形波 2 の停止フラグは $4004 の bit 5
			name: "when pulse 2 length counter is halted by 0x4004 bit 5, return 0x02 after half frames",
			writes: []apuWrite{
				{0x4017, 0x40},
				{0x4015, 0x02},
				{0x4004, 0x20},
				{0x4007, 0x03 << 3},
			},
			cycles: 4 + 29829,
			want:   0x02,
		},
		{
			// ノイズの停止フラグは $400C の bit 5
			name: "when noise length counter is halted by 0x400C bit 5, return 0x08 after half frames",
			writes: []apuWrite{
				{0x4017, 0x40},
				{0x4015, 0x08},
				{0x400C, 0x20},
				{0x400F, 0x03 << 3},
			},
			cycles: 4 + 29829,
			want:   0x08,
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
			cycles: 4 + 29829,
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
			a.Run(tt.cyclesBefore)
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
			// Bus をつなぐ前に立った IRQ は、つないだときに伝える
			name: "when frame IRQ flag is set before SetBus, send IRQ on SetBus",
			operate: func(a domain.APU, mBus *mock_domain.MockBus) {
				a.SetBus(nil)
				a.Run(29828)
				mBus.EXPECT().SendIRQ(true).Times(1)
				a.SetBus(mBus)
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

// testAudioSink は APU から受け取ったサンプルを溜める
type testAudioSink struct {
	sampleRate int
	samples    []float32
	writes     int
}

func (s *testAudioSink) SampleRate() int {
	return s.sampleRate
}

func (s *testAudioSink) Write(samples []float32) {
	s.samples = append(s.samples, samples...)
	s.writes++
}

func TestAPUChannelSound(t *testing.T) {
	tests := []struct {
		name     string
		writes   []apuWrite
		wantFreq int     // 1 秒間に 0 を上向きにまたぐ回数（0 なら無音を期待する）
		wantPeak float32 // サンプルの絶対値の最大がこれ以上（無音のときはこれ未満）
	}{
		{
			// 周期 t = 253 なら 1,789,773 ÷ (16 × 254) ≒ 440 Hz
			name: "when pulse 1 plays timer 253 with duty 50% and volume 15, output about 440 Hz",
			writes: []apuWrite{
				{0x4015, 0x01},
				{0x4000, 0xBF},
				{0x4002, 253},
				{0x4003, 0x08},
			},
			wantFreq: 440,
			wantPeak: 0.05,
		},
		{
			// 矩形波 2 も同じ式。t = 126 なら 1,789,773 ÷ (16 × 127) ≒ 881 Hz
			name: "when pulse 2 plays timer 126, output about 881 Hz",
			writes: []apuWrite{
				{0x4015, 0x02},
				{0x4004, 0xBF},
				{0x4006, 126},
				{0x4007, 0x08},
			},
			wantFreq: 881,
			wantPeak: 0.05,
		},
		{
			// 三角波は 32 ステップで、タイマーは CPU クロック。t = 126 なら 1,789,773 ÷ (32 × 127) ≒ 440 Hz
			name: "when triangle plays timer 126, output about 440 Hz",
			writes: []apuWrite{
				{0x4015, 0x04},
				{0x4008, 0xFF},
				{0x400A, 126},
				{0x400B, 0x08},
			},
			wantFreq: 440,
			wantPeak: 0.05,
		},
		{
			// 線形カウンタのリロード値が 0 なら、三角波は止まって鳴らない
			name: "when triangle linear counter is 0, output silence",
			writes: []apuWrite{
				{0x4015, 0x04},
				{0x4008, 0x80},
				{0x400A, 126},
				{0x400B, 0x08},
			},
			wantFreq: 0,
			wantPeak: 0.001,
		},
		{
			// $4015 で有効にしていないチャンネルは鳴らない
			name: "when pulse 1 is not enabled, output silence",
			writes: []apuWrite{
				{0x4000, 0xBF},
				{0x4002, 253},
				{0x4003, 0x08},
			},
			wantFreq: 0,
			wantPeak: 0.001,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sink := &testAudioSink{sampleRate: 48000}
			a := NewAPU()
			a.SetAudioSink(sink)
			for _, w := range tt.writes {
				a.WriteRegister(w.addr, w.data)
			}
			// 命令単位で進むのに近づけるため、少しずつ進める
			for c := 0.0; c < cpuClockHz; c += 4 {
				a.Run(4)
			}

			if len(sink.samples) < 47000 {
				t.Fatalf("wrong number of samples\ngot : %v\nwant: about 48000", len(sink.samples))
			}
			if sink.writes < 2 {
				t.Errorf("wrong number of writes\ngot : %v\nwant: more than 1 (samples are passed in chunks)", sink.writes)
			}

			// フィルタが落ち着くまでの最初の 0.1 秒は見ない
			samples := sink.samples[4800:]
			var peak float32
			crossings := 0
			for i, v := range samples {
				if v > peak {
					peak = v
				}
				if -v > peak {
					peak = -v
				}
				if i > 0 && samples[i-1] < 0 && v >= 0 {
					crossings++
				}
			}
			// 見たサンプルの長さ（秒）で割って 1 秒あたりに直す。512 サンプルに満たない最後の端数は Sink へ渡っていない
			freq := int(math.Round(float64(crossings) / (float64(len(samples)) / float64(sink.sampleRate))))

			if tt.wantFreq == 0 {
				if peak >= tt.wantPeak {
					t.Errorf("wrong peak\ngot : %v\nwant: less than %v", peak, tt.wantPeak)
				}
				return
			}
			if peak < tt.wantPeak {
				t.Errorf("wrong peak\ngot : %v\nwant: at least %v", peak, tt.wantPeak)
			}
			if freq < tt.wantFreq-3 || freq > tt.wantFreq+3 {
				t.Errorf("wrong frequency\ngot : %v Hz\nwant: %v Hz", freq, tt.wantFreq)
			}
		})
	}
}

func TestAPUNoiseSound(t *testing.T) {
	tests := []struct {
		name       string
		writes     []apuWrite
		wantSilent bool
		// 0.25 秒で 0 を上向きにまたぐ回数の範囲（周期が短いほど多い）。wantSilent なら見ない
		minCrossings, maxCrossings int
	}{
		{
			// P = 4 は 64 CPU サイクルごと（約 28 kHz）にシフトレジスタが進むので、細かく揺れる
			name: "when noise period is short, output sound with many crossings",
			writes: []apuWrite{
				{0x4015, 0x08},
				{0x400C, 0x3F},
				{0x400E, 0x04},
				{0x400F, 0x08},
			},
			minCrossings: 500,
			maxCrossings: 6000,
		},
		{
			// P = 15 は 4068 CPU サイクルごと（約 440 Hz）にしか進まないので、またぐ回数は少ない
			name: "when noise period is long, output sound with few crossings",
			writes: []apuWrite{
				{0x4015, 0x08},
				{0x400C, 0x3F},
				{0x400E, 0x0F},
				{0x400F, 0x08},
			},
			minCrossings: 3,
			maxCrossings: 150,
		},
		{
			// $4015 で有効にしていないと長さカウンタがロードされず、鳴らない
			name: "when noise is not enabled, output silence",
			writes: []apuWrite{
				{0x400C, 0x3F},
				{0x400E, 0x04},
				{0x400F, 0x08},
			},
			wantSilent: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sink := &testAudioSink{sampleRate: 48000}
			a := NewAPU()
			a.SetAudioSink(sink)
			for _, w := range tt.writes {
				a.WriteRegister(w.addr, w.data)
			}
			for c := 0.0; c < cpuClockHz/4; c += 4 {
				a.Run(4)
			}
			a.FlushAudio()

			var peak float32
			crossings := 0
			samples := sink.samples[2400:]
			for i, v := range samples {
				peak = max(peak, v, -v)
				if i > 0 && samples[i-1] < 0 && v >= 0 {
					crossings++
				}
			}
			if tt.wantSilent {
				if peak >= 0.001 {
					t.Errorf("wrong peak\ngot : %v\nwant: less than 0.001", peak)
				}
				return
			}
			if peak < 0.02 {
				t.Errorf("wrong peak\ngot : %v\nwant: at least 0.02", peak)
			}
			// 見たサンプルは 0.2 秒ぶん（最初の 0.05 秒を除く）なので、0.25 秒あたりに直す
			crossings = crossings * 12000 / len(samples)
			if crossings < tt.minCrossings || crossings > tt.maxCrossings {
				t.Errorf("wrong crossings per 0.25 s\ngot : %v\nwant: %v to %v", crossings, tt.minCrossings, tt.maxCrossings)
			}
		})
	}
}

func TestAPUFrameClocks(t *testing.T) {
	tests := []struct {
		name   string
		writes []apuWrite
		// wantDecay が true なら、後半のピークが前半のピークより小さいことを期待する
		wantDecay bool
		// wantSilentEnd が true なら、最後の 0.1 秒がほぼ無音であることを期待する
		wantSilentEnd bool
	}{
		{
			// 音量固定なしなら、四分フレームごとにエンベロープが減衰して音が小さくなる（V = 15 で 16 四分フレームごとに 1 下がる）
			name: "when envelope is not constant, volume decays by quarter frames",
			writes: []apuWrite{
				{0x4015, 0x01},
				{0x4000, 0xAF},
				{0x4002, 253},
				{0x4003, 0x08},
			},
			wantDecay: true,
		},
		{
			// 長さカウンタを停止しなければ、半フレームごとに減って 0 になり無音になる（番号 0x03 は 2、約 2 半フレーム）
			name: "when length counter is not halted, sound stops after length counter reaches 0",
			writes: []apuWrite{
				{0x4015, 0x01},
				{0x4000, 0x9F},
				{0x4002, 253},
				{0x4003, 0x03 << 3},
			},
			wantSilentEnd: true,
		},
		{
			// 三角波の線形カウンタは四分フレームで減る。リロード値 3 なら 4 四分フレームで止まり、無音になる
			name: "when triangle linear counter runs out by quarter frames, sound stops",
			writes: []apuWrite{
				{0x4015, 0x04},
				{0x4008, 0x03},
				{0x400A, 126},
				{0x400B, 0x08},
			},
			wantSilentEnd: true,
		},
		{
			// ノイズも音量固定なしなら、四分フレームごとにエンベロープが減衰する
			name: "when noise envelope is not constant, volume decays by quarter frames",
			writes: []apuWrite{
				{0x4015, 0x08},
				{0x400C, 0x2F},
				{0x400E, 0x04},
				{0x400F, 0x08},
			},
			wantDecay: true,
		},
		{
			// ノイズの長さカウンタも半フレームで減り、0 になると無音になる
			name: "when noise length counter is not halted, sound stops after length counter reaches 0",
			writes: []apuWrite{
				{0x4015, 0x08},
				{0x400C, 0x1F},
				{0x400E, 0x04},
				{0x400F, 0x03 << 3},
			},
			wantSilentEnd: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sink := &testAudioSink{sampleRate: 48000}
			a := NewAPU()
			a.SetAudioSink(sink)
			for _, w := range tt.writes {
				a.WriteRegister(w.addr, w.data)
			}
			for c := 0.0; c < cpuClockHz; c += 4 {
				a.Run(4)
			}
			a.FlushAudio()

			peak := func(samples []float32) float32 {
				var p float32
				for _, v := range samples {
					p = max(p, v, -v)
				}
				return p
			}
			n := len(sink.samples)
			first := peak(sink.samples[2400 : n/2])
			second := peak(sink.samples[n/2:])
			last := peak(sink.samples[n-4800:])

			if tt.wantDecay && !(second < first*0.8) {
				t.Errorf("wrong decay\ngot : first half peak %v, second half peak %v\nwant: second half is smaller", first, second)
			}
			if tt.wantSilentEnd && last > 0.001 {
				t.Errorf("wrong silence\ngot : last peak %v\nwant: less than 0.001", last)
			}
		})
	}
}

func TestAPUAudioSink(t *testing.T) {
	tests := []struct {
		name        string
		clearSink   bool // Sink を渡したあと SetAudioSink(nil) で外すか
		cycles      int
		flushes     int
		wantSamples int
		wantWrites  int
	}{
		{
			// Sink を外せばサンプルを作らず、Run も FlushAudio も外した Sink へ書かない
			name:        "when audio sink is cleared by nil, write nothing to the old sink",
			clearSink:   true,
			cycles:      10000,
			flushes:     1,
			wantSamples: 0,
			wantWrites:  0,
		},
		{
			// 512 サンプルに満たない端数は Run では渡さない（10000 サイクル ≒ 268 サンプル）
			name:        "when samples are less than 512, not write until flush",
			cycles:      10000,
			flushes:     0,
			wantSamples: 0,
			wantWrites:  0,
		},
		{
			// FlushAudio で端数を渡す
			name:        "when flushed, write remaining samples",
			cycles:      10000,
			flushes:     1,
			wantSamples: 268,
			wantWrites:  1,
		},
		{
			// 渡すサンプルが無ければ、FlushAudio は空のサンプルで Write を呼ばない
			name:        "when flushed twice, second flush writes nothing",
			cycles:      10000,
			flushes:     2,
			wantSamples: 268,
			wantWrites:  1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sink := &testAudioSink{sampleRate: 48000}
			a := NewAPU()
			a.SetAudioSink(sink)
			if tt.clearSink {
				a.SetAudioSink(nil)
			}
			a.Run(tt.cycles)
			for i := 0; i < tt.flushes; i++ {
				a.FlushAudio()
			}
			if got := len(sink.samples); got != tt.wantSamples {
				t.Errorf("wrong number of samples\ngot : %v\nwant: %v", got, tt.wantSamples)
			}
			if sink.writes != tt.wantWrites {
				t.Errorf("wrong number of writes\ngot : %v\nwant: %v", sink.writes, tt.wantWrites)
			}
		})
	}
}

func TestAPUDMC(t *testing.T) {
	tests := []struct {
		name string
		// operate は APU を操作し、そのあいだの Bus の呼び出しを mBus に期待させる
		operate    func(a domain.APU, mBus *mock_domain.MockBus)
		wantStatus byte // 最後に読む $4015
	}{
		{
			// $4015 で始めるとすぐサンプルバッファを埋める。開始直後の読み出し（ロード DMA）は CPU を 3 サイクル止める
			name: "when DMC is enabled, read first byte from bus and stall CPU 3 cycles",
			operate: func(a domain.APU, mBus *mock_domain.MockBus) {
				mBus.EXPECT().ReadByCPU(domain.Address(0xC040)).Return(byte(0x55), nil).Times(1)
				mBus.EXPECT().AddStallCycles(3).Times(1)
				a.WriteRegister(0x4012, 0x01) // $C040
				a.WriteRegister(0x4013, 0x01) // 17 バイト
				a.WriteRegister(0x4015, 0x10)
				a.Run(1)
			},
			wantStatus: 0x10,
		},
		{
			// 再生中の読み出し（リロード DMA）は CPU を 4 サイクル止める。レート $F（54 サイクル）で 8 刻みすると 2 バイト目を読む
			name: "when DMC reads next byte while playing, stall CPU 4 cycles",
			operate: func(a domain.APU, mBus *mock_domain.MockBus) {
				gomock.InOrder(
					mBus.EXPECT().ReadByCPU(domain.Address(0xC000)).Return(byte(0x00), nil),
					mBus.EXPECT().AddStallCycles(3),
					mBus.EXPECT().ReadByCPU(domain.Address(0xC001)).Return(byte(0x00), nil),
					mBus.EXPECT().AddStallCycles(4),
				)
				a.WriteRegister(0x4010, 0x0F)
				a.WriteRegister(0x4013, 0x01)
				a.WriteRegister(0x4015, 0x10)
				a.Run(54*7 + 1)
			},
			wantStatus: 0x10,
		},
		{
			// IRQ が有効なら、最後のバイトを読んだときに DMC の割り込みフラグが立ち、IRQ を送る。$4015 の bit 7 で読め、読んでも下りない
			name: "when DMC sample ends with IRQ enabled, send IRQ and set bit 7",
			operate: func(a domain.APU, mBus *mock_domain.MockBus) {
				mBus.EXPECT().ReadByCPU(gomock.Any()).Return(byte(0x00), nil).Times(1)
				mBus.EXPECT().AddStallCycles(3).Times(1)
				mBus.EXPECT().SendIRQ(true).Times(1)
				a.WriteRegister(0x4010, 0x8F)
				a.WriteRegister(0x4013, 0x00) // 1 バイト
				a.WriteRegister(0x4015, 0x10)
				a.Run(1)
				a.ReadStatus()
			},
			wantStatus: 0x80,
		},
		{
			// $4015 を書くと DMC の割り込みフラグが下り、IRQ を取り下げる
			name: "when $4015 is written, clear DMC IRQ and release IRQ",
			operate: func(a domain.APU, mBus *mock_domain.MockBus) {
				mBus.EXPECT().ReadByCPU(gomock.Any()).Return(byte(0x00), nil).Times(1)
				mBus.EXPECT().AddStallCycles(3).Times(1)
				gomock.InOrder(
					mBus.EXPECT().SendIRQ(true),
					mBus.EXPECT().SendIRQ(false),
				)
				a.WriteRegister(0x4010, 0x8F)
				a.WriteRegister(0x4013, 0x00)
				a.WriteRegister(0x4015, 0x10)
				a.Run(1)
				a.WriteRegister(0x4015, 0x00)
			},
			wantStatus: 0x00,
		},
		{
			// $4010 で IRQ を無効にしても DMC の割り込みフラグが下り、IRQ を取り下げる
			name: "when IRQ is disabled by $4010, clear DMC IRQ and release IRQ",
			operate: func(a domain.APU, mBus *mock_domain.MockBus) {
				mBus.EXPECT().ReadByCPU(gomock.Any()).Return(byte(0x00), nil).Times(1)
				mBus.EXPECT().AddStallCycles(3).Times(1)
				gomock.InOrder(
					mBus.EXPECT().SendIRQ(true),
					mBus.EXPECT().SendIRQ(false),
				)
				a.WriteRegister(0x4010, 0x8F)
				a.WriteRegister(0x4013, 0x00)
				a.WriteRegister(0x4015, 0x10)
				a.Run(1)
				a.WriteRegister(0x4010, 0x0F)
			},
			wantStatus: 0x00,
		},
		{
			// 最後のバイトがサンプルバッファに残っているうちに $4015 で始め直すと、その場では読まない。
			// 次の読み出しはバッファが空になってからのリロード DMA なので 4 サイクル止める
			name: "when DMC is restarted while sample buffer is filled, next read stalls 4 cycles",
			operate: func(a domain.APU, mBus *mock_domain.MockBus) {
				gomock.InOrder(
					mBus.EXPECT().ReadByCPU(domain.Address(0xC000)).Return(byte(0x00), nil),
					mBus.EXPECT().AddStallCycles(3),
					mBus.EXPECT().ReadByCPU(domain.Address(0xC000)).Return(byte(0x00), nil),
					mBus.EXPECT().AddStallCycles(4),
				)
				a.WriteRegister(0x4010, 0x0F)
				a.WriteRegister(0x4013, 0x00) // 1 バイト
				a.WriteRegister(0x4015, 0x10)
				a.Run(1)                      // 1 バイト目を読んで終わる（バッファには残っている）
				a.WriteRegister(0x4015, 0x10) // 始め直す
				a.Run(54 * 7)                 // 8 刻み目でバッファが空になり、読む（1 バイトなのでまた終わる）
			},
			wantStatus: 0x00,
		},
		{
			// 読み出しに失敗しても止まらず、0 を渡して進める（CPU は止める）
			name: "when bus read fails, fill 0 and continue",
			operate: func(a domain.APU, mBus *mock_domain.MockBus) {
				mBus.EXPECT().ReadByCPU(domain.Address(0xC000)).Return(byte(0x00), errors.New("read error")).Times(1)
				mBus.EXPECT().AddStallCycles(3).Times(1)
				a.WriteRegister(0x4013, 0x01)
				a.WriteRegister(0x4015, 0x10)
				a.Run(1)
			},
			wantStatus: 0x10,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mBus := mock_domain.NewMockBus(ctrl)

			a := NewAPU()
			a.SetBus(mBus)
			tt.operate(a, mBus)

			if got := a.ReadStatus(); got != tt.wantStatus {
				t.Errorf("wrong status\ngot : %#02x\nwant: %#02x", got, tt.wantStatus)
			}
		})
	}
}

func TestAPUDMCSound(t *testing.T) {
	// $FF を流すと出力レベルが +2 ずつ上がり、$00 を流すと -2 ずつ下がる。出力の変化がミキサーへ届くことを確かめる
	tests := []struct {
		name   string
		sample byte
		wantUp bool // 出力（サンプル）が最初より大きくなるか
	}{
		{name: "when sample bits are all 1, output rises", sample: 0xFF, wantUp: true},
		{name: "when sample bits are all 0, output falls", sample: 0x00, wantUp: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mBus := mock_domain.NewMockBus(ctrl)
			mBus.EXPECT().ReadByCPU(gomock.Any()).Return(tt.sample, nil).AnyTimes()
			mBus.EXPECT().AddStallCycles(gomock.Any()).AnyTimes()
			mBus.EXPECT().SendIRQ(gomock.Any()).AnyTimes()

			sink := &testAudioSink{sampleRate: 48000}
			a := NewAPU()
			a.SetBus(mBus)
			a.SetAudioSink(sink)
			a.WriteRegister(0x4011, 64)
			a.WriteRegister(0x4010, 0x0F)
			a.WriteRegister(0x4013, 0xFF)
			a.WriteRegister(0x4015, 0x10)
			// フィルタを通す前の変化を見るため、最初の数サンプルと、少し進めたあとのサンプルを比べる（90 Hz のハイパスが効く前）
			a.Run(2000)
			a.FlushAudio()
			first := sink.samples[0]
			last := sink.samples[len(sink.samples)-1]
			if got := last > first; got != tt.wantUp {
				t.Errorf("wrong direction\ngot : first %v, last %v\nwant: rises = %v", first, last, tt.wantUp)
			}
		})
	}
}

func TestAPUCPUCycles(t *testing.T) {
	tests := []struct {
		name string
		runs []int // Run に渡す CPU サイクル数
		want uint64
	}{
		{name: "when power on, return 0", want: 0},
		{name: "when run several times, return total cycles", runs: []int{7, 2, 513}, want: 522},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := NewAPU()
			for _, c := range tt.runs {
				a.Run(c)
			}
			if got := a.CPUCycles(); got != tt.want {
				t.Errorf("wrong cycles\ngot : %v\nwant: %v", got, tt.want)
			}
		})
	}
}
