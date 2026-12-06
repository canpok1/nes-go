package impl

// Bus の現状の振る舞いを固定するテスト。
// 実機と違う振る舞い（既知のバグ・未実装）もそのまま期待値にしており、該当するケースには
// 「現状の振る舞い（実機と異なる）」とコメントで書いている。直すときはテストも一緒に直す
// （docs/development/roadmap.md の「既知の課題」）。

import (
	"nes-go/pkg/domain"
	"nes-go/pkg/mock_domain"
	"testing"

	"github.com/golang/mock/gomock"
	"golang.org/x/xerrors"
)

// newTestBus はテスト用に Setup 済みの Bus を返す。
// PRG-ROM は prgSize バイトで、各バイトに「先頭からのオフセットの下位8ビット」を入れ、
// 16KB ごとのバンクを区別できるよう2つ目のバンク（0x4000〜）は最上位ビットを反転する。
// CHR-ROM は 0x2000 バイトで、同じく「オフセットの下位8ビット」を入れ、
// パターンテーブル1（0x1000〜）は最上位ビットを反転する。
func newTestBus(prgSize int, ppu domain.PPU, cpu domain.CPU, pad1, pad2 domain.Pad) (*Bus, *domain.VRAM) {
	prg := make(domain.PRGROM, prgSize)
	for i := range prg {
		prg[i] = byte(i) ^ byte(i>>14)*0x80
	}
	chr := make(domain.CHRROM, 0x2000)
	for i := range chr {
		chr[i] = byte(i) ^ byte(i>>12)*0x80
	}
	rom := &domain.ROM{
		Header: &domain.INESHeader{PRGROMSize: uint8(prgSize / 0x4000), CHRROMSize: 1},
		Prgrom: &prg,
		Chrrom: &chr,
	}
	vram := domain.NewVRAM()

	b := NewBus().(*Bus)
	b.Setup(rom, ppu, cpu, vram, pad1, pad2)
	return b, vram
}

// didPanic は f が panic したかを返す。
func didPanic(f func()) (panicked bool) {
	defer func() {
		if r := recover(); r != nil {
			panicked = true
		}
	}()
	f()
	return false
}

func TestBusNotSetup(t *testing.T) {
	wantErrMsg := "bus setup is not completed"

	tests := []struct {
		name string
		call func(b domain.Bus) error
	}{
		{
			name: "when ReadByCPU is called before Setup, return error",
			call: func(b domain.Bus) error { _, err := b.ReadByCPU(0x0000); return err },
		},
		{
			name: "when WriteByCPU is called before Setup, return error",
			call: func(b domain.Bus) error { return b.WriteByCPU(0x0000, 0x01) },
		},
		{
			name: "when ReadByPPU is called before Setup, return error",
			call: func(b domain.Bus) error { _, err := b.ReadByPPU(0x0000); return err },
		},
		{
			name: "when WriteByPPU is called before Setup, return error",
			call: func(b domain.Bus) error { return b.WriteByPPU(0x2000, 0x01) },
		},
		{
			name: "when ReadByRecorder is called before Setup, return error",
			call: func(b domain.Bus) error { _, err := b.ReadByRecorder(0x0000); return err },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.call(NewBus())
			if err == nil {
				t.Fatalf("wrong error\ngot : %v\nwant: %v", err, wantErrMsg)
			}
			if err.Error() != wantErrMsg {
				t.Errorf("wrong error msg\ngot : %v\nwant: %v", err.Error(), wantErrMsg)
			}
		})
	}
}

func TestBusReadByCPUFromWRAMMirror(t *testing.T) {
	tests := []struct {
		name      string
		writeAddr domain.Address
		readAddr  domain.Address
	}{
		{
			name:      "when read 0x0123 after writing 0x0123, return written data",
			writeAddr: 0x0123,
			readAddr:  0x0123,
		},
		{
			name:      "when read 0x0923 (mirror 1) after writing 0x0123, return written data",
			writeAddr: 0x0123,
			readAddr:  0x0923,
		},
		{
			name:      "when read 0x1123 (mirror 2) after writing 0x0123, return written data",
			writeAddr: 0x0123,
			readAddr:  0x1123,
		},
		{
			name:      "when read 0x1923 (mirror 3) after writing 0x0123, return written data",
			writeAddr: 0x0123,
			readAddr:  0x1923,
		},
		{
			name:      "when read 0x0123 after writing 0x1123 (mirror 2), return written data",
			writeAddr: 0x1123,
			readAddr:  0x0123,
		},
		{
			name:      "when read 0x07FF after writing 0x0FFF (mirror 1), return written data",
			writeAddr: 0x0FFF,
			readAddr:  0x07FF,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _ := newTestBus(0x4000, nil, nil, nil, nil)
			var want byte = 0xAB

			if err := b.WriteByCPU(tt.writeAddr, want); err != nil {
				t.Fatalf("failed to write\nerr: %v", err)
			}
			got, err := b.ReadByCPU(tt.readAddr)
			if err != nil {
				t.Fatalf("failed to read\nerr: %v", err)
			}
			if got != want {
				t.Errorf("wrong data\ngot : %#v\nwant: %#v", got, want)
			}
		})
	}
}

func TestBusWriteByCPUToWRAMMirror(t *testing.T) {
	// 現状の振る舞い（実機と異なる）: WRAM のミラーへの書き込みは index を
	// (addr - 0x0800) & 0x17FF で求めているため、0x1800 以上（ミラー3）では WRAM（0x0800 バイト）の
	// 範囲を超えて panic する。実機では addr & 0x07FF に書き込まれる。
	// 0x1000〜0x17FF（ミラー2）は & 0x17FF で bit 11 が落ちるので、たまたま正しい位置に書き込まれる。
	tests := []struct {
		name      string
		addr      domain.Address
		wantPanic bool
	}{
		{
			name:      "when write 0x0800 (mirror 1), not panic",
			addr:      0x0800,
			wantPanic: false,
		},
		{
			name:      "when write 0x0FFF (mirror 1), not panic",
			addr:      0x0FFF,
			wantPanic: false,
		},
		{
			name:      "when write 0x1000 (mirror 2), not panic",
			addr:      0x1000,
			wantPanic: false,
		},
		{
			name:      "when write 0x17FF (mirror 2), not panic",
			addr:      0x17FF,
			wantPanic: false,
		},
		{
			name:      "when write 0x1800 (mirror 3), panic (known bug)",
			addr:      0x1800,
			wantPanic: true,
		},
		{
			name:      "when write 0x1FFF (mirror 3), panic (known bug)",
			addr:      0x1FFF,
			wantPanic: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _ := newTestBus(0x4000, nil, nil, nil, nil)
			got := didPanic(func() { _ = b.WriteByCPU(tt.addr, 0xAB) })
			if got != tt.wantPanic {
				t.Errorf("wrong panic\ngot : %v\nwant: %v", got, tt.wantPanic)
			}
		})
	}
}

func TestBusReadByCPUFromMemory(t *testing.T) {
	tests := []struct {
		name    string
		prgSize int
		addr    domain.Address
		want    byte
	}{
		{
			name:    "when read 0x4000 (APU), return initial value 0x00",
			prgSize: 0x4000,
			addr:    0x4000,
			want:    0x00,
		},
		{
			name:    "when read 0x4004 (APU), return initial value 0xFF",
			prgSize: 0x4000,
			addr:    0x4004,
			want:    0xFF,
		},
		{
			name:    "when read 0x4015 (APU status), return initial value 0xFF",
			prgSize: 0x4000,
			addr:    0x4015,
			want:    0xFF,
		},
		{
			name:    "when read 0x4020 (EX ROM), return 0x00",
			prgSize: 0x4000,
			addr:    0x4020,
			want:    0x00,
		},
		{
			name:    "when read 0x6000 (EX RAM), return 0x00",
			prgSize: 0x4000,
			addr:    0x6000,
			want:    0x00,
		},
		{
			name:    "when PRG-ROM is 16KB and read 0x8001, return PRG-ROM[0x0001]",
			prgSize: 0x4000,
			addr:    0x8001,
			want:    0x01,
		},
		{
			name:    "when PRG-ROM is 16KB and read 0xC001, return PRG-ROM[0x0001] (mirror)",
			prgSize: 0x4000,
			addr:    0xC001,
			want:    0x01,
		},
		{
			name:    "when PRG-ROM is 32KB and read 0x8001, return PRG-ROM[0x0001]",
			prgSize: 0x8000,
			addr:    0x8001,
			want:    0x01,
		},
		{
			name:    "when PRG-ROM is 32KB and read 0xC0FF, return PRG-ROM[0x40FF]",
			prgSize: 0x8000,
			addr:    0xC0FF,
			want:    0x7F,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _ := newTestBus(tt.prgSize, nil, nil, nil, nil)
			got, err := b.ReadByCPU(tt.addr)
			if err != nil {
				t.Fatalf("failed to read\nerr: %v", err)
			}
			if got != tt.want {
				t.Errorf("wrong data\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}

func TestBusWriteByCPUToMemory(t *testing.T) {
	tests := []struct {
		name       string
		addr       domain.Address
		wantErrMsg string // 空ならエラーなし。エラーなしのときは同じアドレスを読んで書いた値が返ることも確かめる
	}{
		{
			name:       "when write 0x4000 (APU), store data",
			addr:       0x4000,
			wantErrMsg: "",
		},
		{
			name:       "when write 0x6000 (EX RAM), store data",
			addr:       0x6000,
			wantErrMsg: "",
		},
		{
			name:       "when write 0x7FFF (EX RAM), store data",
			addr:       0x7FFF,
			wantErrMsg: "",
		},
		{
			// 現状の振る舞い（実機と異なる）: 拡張 ROM の判定が 0x4000〜0x401F になっていて到達しないため、
			// 「cannot write EX ROM」ではなく範囲外のエラーになる
			name:       "when write 0x4020 (EX ROM), return out of range error (known bug)",
			addr:       0x4020,
			wantErrMsg: "addr out of range; addr: 0x4020",
		},
		{
			name:       "when write 0x8000 (PRG-ROM), return error",
			addr:       0x8000,
			wantErrMsg: "cannot write PRG-ROM; addr: 0x8000",
		},
		{
			name:       "when write 0xFFFF (PRG-ROM), return error",
			addr:       0xFFFF,
			wantErrMsg: "cannot write PRG-ROM; addr: 0xffff",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _ := newTestBus(0x4000, nil, nil, nil, nil)
			var data byte = 0xAB

			err := b.WriteByCPU(tt.addr, data)

			if tt.wantErrMsg != "" {
				if err == nil {
					t.Fatalf("wrong error\ngot : %v\nwant: %v", err, tt.wantErrMsg)
				}
				if err.Error() != tt.wantErrMsg {
					t.Errorf("wrong error msg\ngot : %v\nwant: %v", err.Error(), tt.wantErrMsg)
				}
				return
			}
			if err != nil {
				t.Fatalf("failed to write\nerr: %v", err)
			}
			got, err := b.ReadByCPU(tt.addr)
			if err != nil {
				t.Fatalf("failed to read\nerr: %v", err)
			}
			if got != data {
				t.Errorf("wrong data\ngot : %#v\nwant: %#v", got, data)
			}
		})
	}
}

func TestBusReadByCPUFromPPURegisters(t *testing.T) {
	// PPU レジスタのミラー（0x2008〜0x3FFF）は、アドレスを畳まずにそのまま PPU へ渡す。
	// 畳むのは PPU 側（addr % 8）
	tests := []struct {
		name       string
		addr       domain.Address
		ppuData    byte
		ppuErr     error
		want       byte
		wantErrMsg string
	}{
		{
			name:    "when read 0x2002, pass 0x2002 to PPU and return its data",
			addr:    0x2002,
			ppuData: 0x80,
			want:    0x80,
		},
		{
			name:    "when read 0x200A (mirror), pass 0x200A to PPU as is",
			addr:    0x200A,
			ppuData: 0x80,
			want:    0x80,
		},
		{
			name:    "when read 0x3FFF (mirror), pass 0x3FFF to PPU as is",
			addr:    0x3FFF,
			ppuData: 0x12,
			want:    0x12,
		},
		{
			name:       "when PPU returns error, return wrapped error",
			addr:       0x2007,
			ppuErr:     xerrors.New("ppu error"),
			wantErrMsg: ": ppu error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			mPPU := mock_domain.NewMockPPU(ctrl)
			mPPU.EXPECT().ReadRegisters(tt.addr).Return(tt.ppuData, tt.ppuErr)
			b, _ := newTestBus(0x4000, mPPU, nil, nil, nil)

			got, err := b.ReadByCPU(tt.addr)

			if tt.wantErrMsg != "" {
				if err == nil {
					t.Fatalf("wrong error\ngot : %v\nwant: %v", err, tt.wantErrMsg)
				}
				if err.Error() != tt.wantErrMsg {
					t.Errorf("wrong error msg\ngot : %v\nwant: %v", err.Error(), tt.wantErrMsg)
				}
				return
			}
			if err != nil {
				t.Fatalf("failed to read\nerr: %v", err)
			}
			if got != tt.want {
				t.Errorf("wrong data\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}

func TestBusWriteByCPUToPPURegisters(t *testing.T) {
	tests := []struct {
		name string
		addr domain.Address
	}{
		{
			name: "when write 0x2000, pass 0x2000 to PPU",
			addr: 0x2000,
		},
		{
			name: "when write 0x2007, pass 0x2007 to PPU",
			addr: 0x2007,
		},
		{
			name: "when write 0x3FFF (mirror), pass 0x3FFF to PPU as is",
			addr: 0x3FFF,
		},
		{
			name: "when write 0x4014 (OAMDMA), pass 0x4014 to PPU",
			addr: 0x4014,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			var data byte = 0xAB
			mPPU := mock_domain.NewMockPPU(ctrl)
			mPPU.EXPECT().WriteRegisters(tt.addr, data).Return(nil)
			b, _ := newTestBus(0x4000, mPPU, nil, nil, nil)

			if err := b.WriteByCPU(tt.addr, data); err != nil {
				t.Errorf("failed to write\nerr: %v", err)
			}
		})
	}
}

func TestBusReadByCPUFromPad(t *testing.T) {
	// 読む順番は A, B, Select, Start, Up, Down, Left, Right。
	// 現状の振る舞い（実機と異なる）: 8回読んだあとは 0 を返し続ける（純正コントローラは 1 を返す）。
	// また、ストローブ（1 を書いてから 0 を書く）は書いたポートのカウンタだけを戻す
	// （実機では 0x4016 への書き込みが両方のコントローラに効き、0x4017 への書き込みは APU のフレームカウンタ）。
	order := []domain.ButtonType{
		domain.ButtonTypeA,
		domain.ButtonTypeB,
		domain.ButtonTypeSelect,
		domain.ButtonTypeStart,
		domain.ButtonTypeUp,
		domain.ButtonTypeDown,
		domain.ButtonTypeLeft,
		domain.ButtonTypeRight,
	}

	tests := []struct {
		name    string
		addr    domain.Address
		pressed domain.ButtonType
		want    []byte // ストローブ後に 10 回読んだ結果
	}{
		{
			name:    "when A of pad1 is pressed, return 1 at 1st read and 0 after 8 reads (known bug)",
			addr:    0x4016,
			pressed: domain.ButtonTypeA,
			want:    []byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0},
		},
		{
			name:    "when Right of pad1 is pressed, return 1 at 8th read and 0 after 8 reads (known bug)",
			addr:    0x4016,
			pressed: domain.ButtonTypeRight,
			want:    []byte{0, 0, 0, 0, 0, 0, 0, 1, 0, 0},
		},
		{
			name:    "when Start of pad2 is pressed, return 1 at 4th read and 0 after 8 reads (known bug)",
			addr:    0x4017,
			pressed: domain.ButtonTypeStart,
			want:    []byte{0, 0, 0, 1, 0, 0, 0, 0, 0, 0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			mPad := mock_domain.NewMockPad(ctrl)
			for _, button := range order {
				mPad.EXPECT().IsPressed(button).Return(button == tt.pressed).AnyTimes()
			}
			var b *Bus
			if tt.addr == 0x4016 {
				b, _ = newTestBus(0x4000, nil, nil, mPad, nil)
			} else {
				b, _ = newTestBus(0x4000, nil, nil, nil, mPad)
			}

			// ストローブ
			if err := b.WriteByCPU(tt.addr, 0x01); err != nil {
				t.Fatalf("failed to write\nerr: %v", err)
			}
			if err := b.WriteByCPU(tt.addr, 0x00); err != nil {
				t.Fatalf("failed to write\nerr: %v", err)
			}

			got := make([]byte, 0, len(tt.want))
			for range tt.want {
				data, err := b.ReadByCPU(tt.addr)
				if err != nil {
					t.Fatalf("failed to read\nerr: %v", err)
				}
				got = append(got, data)
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Errorf("wrong data\ngot : %v\nwant: %v", got, tt.want)
					break
				}
			}
		})
	}
}

func TestBusPadStrobe(t *testing.T) {
	// 現状の振る舞い（実機と異なる）: 1 を書いてから 0 を書いたときだけカウンタを戻す。
	// 実機では 1 を書いている間は常に A を返し続け、0 を書いた時点から順に読める
	tests := []struct {
		name   string
		writes []byte // 1回読んだあとに 0x4016 へ書く値
		want   byte   // そのあと 0x4016 を読んだ結果
	}{
		{
			name:   "when write 0x01 then 0x00, reset read count and return A",
			writes: []byte{0x01, 0x00},
			want:   1,
		},
		{
			name:   "when write only 0x00, not reset read count and return B",
			writes: []byte{0x00},
			want:   0,
		},
		{
			name:   "when write only 0x01, not reset read count and return B (known bug)",
			writes: []byte{0x01},
			want:   0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			mPad := mock_domain.NewMockPad(ctrl)
			mPad.EXPECT().IsPressed(domain.ButtonTypeA).Return(true).AnyTimes()
			mPad.EXPECT().IsPressed(gomock.Not(domain.ButtonTypeA)).Return(false).AnyTimes()
			b, _ := newTestBus(0x4000, nil, nil, mPad, nil)
			// 1回目の読み出し（A）でカウンタを進めておく
			if _, err := b.ReadByCPU(0x4016); err != nil {
				t.Fatalf("failed to read\nerr: %v", err)
			}
			for _, w := range tt.writes {
				if err := b.WriteByCPU(0x4016, w); err != nil {
					t.Fatalf("failed to write\nerr: %v", err)
				}
			}

			got, err := b.ReadByCPU(0x4016)
			if err != nil {
				t.Fatalf("failed to read\nerr: %v", err)
			}
			if got != tt.want {
				t.Errorf("wrong data\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}

// newRecorderTestBus は TestBusReadByRecorder 用の Bus を返す。
// PPU には期待する呼び出しを設定しないので、PPU が呼ばれると gomock が失敗にする。
// パッド1は A だけが押されている（A 以外を問い合わせても gomock が失敗にする）。
func newRecorderTestBus(ctrl *gomock.Controller) *Bus {
	mPPU := mock_domain.NewMockPPU(ctrl)
	mPad := mock_domain.NewMockPad(ctrl)
	mPad.EXPECT().IsPressed(domain.ButtonTypeA).Return(true).AnyTimes()
	b, _ := newTestBus(0x4000, mPPU, nil, mPad, nil)
	return b
}

func TestBusReadByRecorder(t *testing.T) {
	tests := []struct {
		name string
		addr domain.Address
		want byte
	}{
		{
			name: "when read 0x2002 (PPU register), return 0 without reading PPU",
			addr: 0x2002,
			want: 0x00,
		},
		{
			name: "when read 0x3FFF (PPU register mirror), return 0 without reading PPU",
			addr: 0x3FFF,
			want: 0x00,
		},
		{
			name: "when read 0x8001 (PRG-ROM), return PRG-ROM[0x0001]",
			addr: 0x8001,
			want: 0x01,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			b := newRecorderTestBus(ctrl)
			got, err := b.ReadByRecorder(tt.addr)
			if err != nil {
				t.Fatalf("failed to read\nerr: %v", err)
			}
			if got != tt.want {
				t.Errorf("wrong data\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}

	t.Run("when read 0x4016 (pad1) twice, not advance read count", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		b := newRecorderTestBus(ctrl)
		for i := 0; i < 2; i++ {
			got, err := b.ReadByRecorder(0x4016)
			if err != nil {
				t.Fatalf("failed to read\nerr: %v", err)
			}
			if got != 1 {
				t.Errorf("wrong data at %d\ngot : %#v\nwant: %#v", i, got, 1)
			}
		}
	})
}

func TestBusReadByPPU(t *testing.T) {
	// 現状の振る舞い（実機と異なる）: ネームテーブル4面を独立に持つため、0x2400 以上のネームテーブル・属性テーブルは
	// 実機（NROM の水平・垂直ミラーリング）とは別の場所から読む。該当するケースには (known bug) を付けている
	tests := []struct {
		name       string
		setup      func(v *domain.VRAM)
		addr       domain.Address
		want       byte
		wantErrMsg string
	}{
		{
			name: "when read 0x0010 (pattern table 0), return CHR-ROM[0x0010]",
			addr: 0x0010,
			want: 0x10,
		},
		{
			name: "when read 0x1FFF (pattern table 1), return CHR-ROM[0x1FFF]",
			addr: 0x1FFF,
			want: 0x7F,
		},
		{
			name:  "when read 0x2001 (name table 0), return NameTable0[1]",
			setup: func(v *domain.VRAM) { v.NameTable0[1] = 0xA0 },
			addr:  0x2001,
			want:  0xA0,
		},
		{
			name:  "when read 0x23C1 (attribute table 0), return AttributeTable0[1]",
			setup: func(v *domain.VRAM) { v.AttributeTable0[1] = 0xA1 },
			addr:  0x23C1,
			want:  0xA1,
		},
		{
			// 現状の振る舞い（実機と異なる）: ミラーリングに対応しておらず、ネームテーブル4面を独立に持つ。
			// 実機（NROM）では水平・垂直ミラーリングで 0x2400 は 0x2000 か 0x2800 と同じ場所になる
			name:  "when read 0x2401 (name table 1), return NameTable1[1] (known bug)",
			setup: func(v *domain.VRAM) { v.NameTable1[1] = 0xA2 },
			addr:  0x2401,
			want:  0xA2,
		},
		{
			name:  "when read 0x2801 (name table 2), return NameTable2[1] (known bug)",
			setup: func(v *domain.VRAM) { v.NameTable2[1] = 0xA3 },
			addr:  0x2801,
			want:  0xA3,
		},
		{
			name:  "when read 0x2FFF (attribute table 3), return AttributeTable3[0x3F] (known bug)",
			setup: func(v *domain.VRAM) { v.AttributeTable3[0x3F] = 0xA4 },
			addr:  0x2FFF,
			want:  0xA4,
		},
		{
			name:  "when read 0x3001 (mirror of 0x2001), return NameTable0[1]",
			setup: func(v *domain.VRAM) { v.NameTable0[1] = 0xA5 },
			addr:  0x3001,
			want:  0xA5,
		},
		{
			// 現状の振る舞い（実機と異なる）: ミラーの計算が % 0x0EFF のため、0x3EFF は 0x2EFF ではなく 0x2000 になる
			name:  "when read 0x3EFF, return NameTable0[0] (known bug)",
			setup: func(v *domain.VRAM) { v.NameTable0[0] = 0xA6 },
			addr:  0x3EFF,
			want:  0xA6,
		},
		{
			name:  "when read 0x3F05 (background palette), return BackgroundPalette[1][1]",
			setup: func(v *domain.VRAM) { v.BackgroundPalette[1][1] = 0x15 },
			addr:  0x3F05,
			want:  0x15,
		},
		{
			name:  "when read 0x3F1E (sprite palette), return SpritePalette[3][2]",
			setup: func(v *domain.VRAM) { v.SpritePalette[3][2] = 0x2E },
			addr:  0x3F1E,
			want:  0x2E,
		},
		{
			name:  "when read 0x3F25 (mirror of 0x3F05), return BackgroundPalette[1][1]",
			setup: func(v *domain.VRAM) { v.BackgroundPalette[1][1] = 0x16 },
			addr:  0x3F25,
			want:  0x16,
		},
		{
			// 現状の振る舞い（実機と異なる）: ミラーの計算が % 0x1F のため、0x3F3F 以上はすべて正しい位置からずれる。
			// 0x3F3F は 0x3F1F ではなく 0x3F00 になる
			name:  "when read 0x3F3F, return BackgroundPalette[0][0] (known bug)",
			setup: func(v *domain.VRAM) { v.BackgroundPalette[0][0] = 0x0F },
			addr:  0x3F3F,
			want:  0x0F,
		},
		{
			// 現状の振る舞い（実機と異なる）: 0x3FFF は 0x3F1F ではなく 0x3F06 になる
			name:  "when read 0x3FFF, return BackgroundPalette[1][2] (known bug)",
			setup: func(v *domain.VRAM) { v.BackgroundPalette[1][2] = 0x17 },
			addr:  0x3FFF,
			want:  0x17,
		},
		{
			// 現状の振る舞い（実機と異なる）: アドレスを 14 ビットでマスクしないため、0x4000 以上は範囲外のエラーになる
			// （スーパーマリオが $8EBB の STA $2007 で落ちる原因）。実機では 0x4000 は 0x0000 のミラー
			name:       "when read 0x4000, return out of range error (known bug)",
			addr:       0x4000,
			wantErrMsg: "addr out of range; addr: 0x4000",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, vram := newTestBus(0x4000, nil, nil, nil, nil)
			if tt.setup != nil {
				tt.setup(vram)
			}

			got, err := b.ReadByPPU(tt.addr)

			if tt.wantErrMsg != "" {
				if err == nil {
					t.Fatalf("wrong error\ngot : %v\nwant: %v", err, tt.wantErrMsg)
				}
				if err.Error() != tt.wantErrMsg {
					t.Errorf("wrong error msg\ngot : %v\nwant: %v", err.Error(), tt.wantErrMsg)
				}
				return
			}
			if err != nil {
				t.Fatalf("failed to read\nerr: %v", err)
			}
			if got != tt.want {
				t.Errorf("wrong data\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}

func TestBusWriteByPPU(t *testing.T) {
	// 現状の振る舞い（実機と異なる）: ネームテーブル4面を独立に持つため、0x2400 以上のネームテーブル・属性テーブルは
	// 実機（NROM の水平・垂直ミラーリング）とは別の場所に書き込まれる。該当するケースには (known bug) を付けている
	tests := []struct {
		name       string
		addr       domain.Address
		check      func(v *domain.VRAM) byte // 書いた値が入っているはずの場所を読む
		wantErrMsg string
	}{
		{
			name:       "when write 0x0000 (pattern table 0), return read only error",
			addr:       0x0000,
			wantErrMsg: "PatternTable0(CHR-ROM) is read only; addr: 0x0",
		},
		{
			name:       "when write 0x1000 (pattern table 1), return read only error",
			addr:       0x1000,
			wantErrMsg: "PatternTable1(CHR-ROM) is read only; addr: 0x1000",
		},
		{
			name:  "when write 0x2001 (name table 0), store to NameTable0[1]",
			addr:  0x2001,
			check: func(v *domain.VRAM) byte { return v.NameTable0[1] },
		},
		{
			name:  "when write 0x27C2 (attribute table 1), store to AttributeTable1[2] (known bug)",
			addr:  0x27C2,
			check: func(v *domain.VRAM) byte { return v.AttributeTable1[2] },
		},
		{
			name:  "when write 0x2C03 (name table 3), store to NameTable3[3] (known bug)",
			addr:  0x2C03,
			check: func(v *domain.VRAM) byte { return v.NameTable3[3] },
		},
		{
			name:  "when write 0x3401 (mirror of 0x2401), store to NameTable1[1] (known bug)",
			addr:  0x3401,
			check: func(v *domain.VRAM) byte { return v.NameTable1[1] },
		},
		{
			name:  "when write 0x3F00, store to BackgroundPalette[0][0]",
			addr:  0x3F00,
			check: func(v *domain.VRAM) byte { return v.BackgroundPalette[0][0] },
		},
		{
			name:  "when write 0x3F00, also store to SpritePalette[0][0] (mirror of 0x3F10)",
			addr:  0x3F00,
			check: func(v *domain.VRAM) byte { return v.SpritePalette[0][0] },
		},
		{
			name:  "when write 0x3F14, also store to BackgroundPalette[1][0] (mirror of 0x3F04)",
			addr:  0x3F14,
			check: func(v *domain.VRAM) byte { return v.BackgroundPalette[1][0] },
		},
		{
			name:  "when write 0x3F33 (mirror of 0x3F13), store to SpritePalette[0][3]",
			addr:  0x3F33,
			check: func(v *domain.VRAM) byte { return v.SpritePalette[0][3] },
		},
		{
			// 現状の振る舞い（実機と異なる）: アドレスを 14 ビットでマスクしない（スーパーマリオが落ちる原因）
			name:       "when write 0xA654, return out of range error (known bug)",
			addr:       0xA654,
			wantErrMsg: "addr out of range; addr: 0xa654",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, vram := newTestBus(0x4000, nil, nil, nil, nil)
			var data byte = 0x2A

			err := b.WriteByPPU(tt.addr, data)

			if tt.wantErrMsg != "" {
				if err == nil {
					t.Fatalf("wrong error\ngot : %v\nwant: %v", err, tt.wantErrMsg)
				}
				if err.Error() != tt.wantErrMsg {
					t.Errorf("wrong error msg\ngot : %v\nwant: %v", err.Error(), tt.wantErrMsg)
				}
				return
			}
			if err != nil {
				t.Fatalf("failed to write\nerr: %v", err)
			}
			if got := tt.check(vram); got != data {
				t.Errorf("wrong data\ngot : %#v\nwant: %#v", got, data)
			}
		})
	}
}

func TestBusGetPalette(t *testing.T) {
	tests := []struct {
		name string
		no   uint8
		want func(v *domain.VRAM) *domain.Palette
	}{
		{
			name: "when no is 0, return BackgroundPalette[0]",
			no:   0,
			want: func(v *domain.VRAM) *domain.Palette { return &v.BackgroundPalette[0] },
		},
		{
			name: "when no is 3, return BackgroundPalette[3]",
			no:   3,
			want: func(v *domain.VRAM) *domain.Palette { return &v.BackgroundPalette[3] },
		},
		{
			name: "when no is 4, return SpritePalette[0]",
			no:   4,
			want: func(v *domain.VRAM) *domain.Palette { return &v.SpritePalette[0] },
		},
		{
			name: "when no is 7, return SpritePalette[3]",
			no:   7,
			want: func(v *domain.VRAM) *domain.Palette { return &v.SpritePalette[3] },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, vram := newTestBus(0x4000, nil, nil, nil, nil)
			got := b.GetPalette(tt.no)
			want := tt.want(vram)
			if got != want {
				t.Errorf("wrong palette\ngot : %p\nwant: %p", got, want)
			}
		})
	}
}

func TestBusSendNMI(t *testing.T) {
	tests := []struct {
		name   string
		active bool
	}{
		{
			name:   "when active is true, pass true to CPU",
			active: true,
		},
		{
			name:   "when active is false, pass false to CPU",
			active: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			mCPU := mock_domain.NewMockCPU(ctrl)
			mCPU.EXPECT().ReceiveNMI(tt.active)
			b, _ := newTestBus(0x4000, nil, mCPU, nil, nil)

			b.SendNMI(tt.active)
		})
	}
}
