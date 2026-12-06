package impl

// Bus（CPU・PPU から見たメモリマップ）のテスト（docs/spec/memory-map.md、cartridge.md、controller.md）

import (
	"errors"
	"nes-go/pkg/domain"
	"nes-go/pkg/mock_domain"
	"testing"

	"go.uber.org/mock/gomock"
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
	b.Setup(rom, ppu, cpu, NewAPU(), vram, pad1, pad2)
	return b, vram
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
	// WRAM のミラー（0x0800〜0x1FFF）への書き込みは addr & 0x07FF に入る
	tests := []struct {
		name      string
		addr      domain.Address
		wantIndex int
	}{
		{name: "when write 0x0800 (mirror 1), store to WRAM[0x000]", addr: 0x0800, wantIndex: 0x000},
		{name: "when write 0x0FFF (mirror 1), store to WRAM[0x7FF]", addr: 0x0FFF, wantIndex: 0x7FF},
		{name: "when write 0x1000 (mirror 2), store to WRAM[0x000]", addr: 0x1000, wantIndex: 0x000},
		{name: "when write 0x17FF (mirror 2), store to WRAM[0x7FF]", addr: 0x17FF, wantIndex: 0x7FF},
		{name: "when write 0x1800 (mirror 3), store to WRAM[0x000]", addr: 0x1800, wantIndex: 0x000},
		{name: "when write 0x1FFF (mirror 3), store to WRAM[0x7FF]", addr: 0x1FFF, wantIndex: 0x7FF},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _ := newTestBus(0x4000, nil, nil, nil, nil)
			if err := b.WriteByCPU(tt.addr, 0xAB); err != nil {
				t.Fatalf("unexpected error; %v", err)
			}
			if got := b.wram[tt.wantIndex]; got != 0xAB {
				t.Errorf("wrong WRAM\ngot : %#v\nwant: %#v", got, 0xAB)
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
			// 0x4015 は APU のステータス。電源投入時はどのチャンネルも鳴っておらず、フレーム割り込みフラグも立っていない
			name:    "when read 0x4015 (APU status), return APU status 0x00",
			prgSize: 0x4000,
			addr:    0x4015,
			want:    0x00,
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
		ignored    bool   // 書き込みが無視される（読むと書く前の値が返る）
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
			// 0x4017 への書き込みは APU のフレームカウンタ（コントローラ2へは送らない）
			name: "when write 0x4017 (APU frame counter), store data",
			addr: 0x4017,
		},
		{
			// マッパー0 の 0x4020〜0x5FFF には何もつながっていない
			name:    "when write 0x4020 (EX ROM), ignore it",
			addr:    0x4020,
			ignored: true,
		},
		{
			name:    "when write 0x5FFF (EX ROM), ignore it",
			addr:    0x5FFF,
			ignored: true,
		},
		{
			// PRG-ROM への書き込みは何も起きない
			name:    "when write 0x8000 (PRG-ROM), ignore it",
			addr:    0x8000,
			ignored: true,
		},
		{
			name:    "when write 0xFFFF (PRG-ROM), ignore it",
			addr:    0xFFFF,
			ignored: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _ := newTestBus(0x4000, nil, nil, nil, nil)
			var data byte = 0xAB
			var before byte
			if tt.ignored {
				var err error
				if before, err = b.ReadByRecorder(tt.addr); err != nil {
					t.Fatalf("failed to read before write\nerr: %v", err)
				}
			}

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
			if tt.addr == 0x4017 {
				// 0x4017 を読むとコントローラ2 になるので、書いた値は io で確かめる
				if got := b.io[0x17]; got != data {
					t.Errorf("wrong data\ngot : %#v\nwant: %#v", got, data)
				}
				return
			}
			got, err := b.ReadByCPU(tt.addr)
			if err != nil {
				t.Fatalf("failed to read\nerr: %v", err)
			}
			if tt.ignored {
				data = before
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
			ppuErr:     errors.New("ppu error"),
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
	// 読む順番は A, B, Select, Start, Up, Down, Left, Right。8回読んだあとは 1 を返し続ける（純正コントローラ）。
	// ストローブは 0x4016 への書き込みで、両方のコントローラに効く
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
			name:    "when A of pad1 is pressed, return 1 at 1st read and 1 after 8 reads",
			addr:    0x4016,
			pressed: domain.ButtonTypeA,
			want:    []byte{1, 0, 0, 0, 0, 0, 0, 0, 1, 1},
		},
		{
			name:    "when Right of pad1 is pressed, return 1 at 8th read and 1 after 8 reads",
			addr:    0x4016,
			pressed: domain.ButtonTypeRight,
			want:    []byte{0, 0, 0, 0, 0, 0, 0, 1, 1, 1},
		},
		{
			name:    "when Start of pad2 is pressed and strobe 0x4016, return 1 at 4th read and 1 after 8 reads",
			addr:    0x4017,
			pressed: domain.ButtonTypeStart,
			want:    []byte{0, 0, 0, 1, 0, 0, 0, 0, 1, 1},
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

			// ストローブ（どちらのコントローラも 0x4016 に書く）
			if err := b.WriteByCPU(0x4016, 0x01); err != nil {
				t.Fatalf("failed to write\nerr: %v", err)
			}
			if err := b.WriteByCPU(0x4016, 0x00); err != nil {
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
	// 1 を書いている間は常に A を返し続け、0 を書いた時点から順に読める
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
			name:   "when write only 0x01, return A while strobe is high",
			writes: []byte{0x01},
			want:   1,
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
	tests := []struct {
		name      string
		mirroring domain.Mirroring
		setup     func(v *domain.VRAM)
		addr      domain.Address
		want      byte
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
			// 水平ミラーリング: $2000=$2400、$2800=$2C00
			name:      "when horizontal mirroring and read 0x2401, return NameTable0[1]",
			mirroring: domain.MirroringHorizontal,
			setup:     func(v *domain.VRAM) { v.NameTable0[1] = 0xA2 },
			addr:      0x2401,
			want:      0xA2,
		},
		{
			name:      "when horizontal mirroring and read 0x2FFF, return AttributeTable1[0x3F]",
			mirroring: domain.MirroringHorizontal,
			setup:     func(v *domain.VRAM) { v.AttributeTable1[0x3F] = 0xA4 },
			addr:      0x2FFF,
			want:      0xA4,
		},
		{
			// 垂直ミラーリング: $2000=$2800、$2400=$2C00
			name:      "when vertical mirroring and read 0x2801, return NameTable0[1]",
			mirroring: domain.MirroringVertical,
			setup:     func(v *domain.VRAM) { v.NameTable0[1] = 0xA3 },
			addr:      0x2801,
			want:      0xA3,
		},
		{
			name:      "when vertical mirroring and read 0x2C01, return NameTable1[1]",
			mirroring: domain.MirroringVertical,
			setup:     func(v *domain.VRAM) { v.NameTable1[1] = 0xA7 },
			addr:      0x2C01,
			want:      0xA7,
		},
		{
			name:      "when four screen and read 0x2C01, return NameTable3[1]",
			mirroring: domain.MirroringFourScreen,
			setup:     func(v *domain.VRAM) { v.NameTable3[1] = 0xA8 },
			addr:      0x2C01,
			want:      0xA8,
		},
		{
			name:  "when read 0x3001 (mirror of 0x2001), return NameTable0[1]",
			setup: func(v *domain.VRAM) { v.NameTable0[1] = 0xA5 },
			addr:  0x3001,
			want:  0xA5,
		},
		{
			// 0x3EFF は 0x2EFF のミラー（水平ミラーリングでは NameTable1[0x2FF]）
			name:  "when read 0x3EFF, return the same as 0x2EFF",
			setup: func(v *domain.VRAM) { v.NameTable1[0x2FF] = 0xA6 },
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
			name:  "when read 0x3F10 (mirror of 0x3F00), return BackgroundPalette[0][0]",
			setup: func(v *domain.VRAM) { v.BackgroundPalette[0][0] = 0x0D },
			addr:  0x3F10,
			want:  0x0D,
		},
		{
			name:  "when read 0x3F25 (mirror of 0x3F05), return BackgroundPalette[1][1]",
			setup: func(v *domain.VRAM) { v.BackgroundPalette[1][1] = 0x16 },
			addr:  0x3F25,
			want:  0x16,
		},
		{
			name:  "when read 0x3F3F (mirror of 0x3F1F), return SpritePalette[3][3]",
			setup: func(v *domain.VRAM) { v.SpritePalette[3][3] = 0x0F },
			addr:  0x3F3F,
			want:  0x0F,
		},
		{
			name:  "when read 0x3FFF (mirror of 0x3F1F), return SpritePalette[3][3]",
			setup: func(v *domain.VRAM) { v.SpritePalette[3][3] = 0x17 },
			addr:  0x3FFF,
			want:  0x17,
		},
		{
			// PPU のアドレスは 14 ビット。0x4000 は 0x0000 のミラー
			name: "when read 0x4010, return the same as 0x0010",
			addr: 0x4010,
			want: 0x10,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, vram := newTestBus(0x4000, nil, nil, nil, nil)
			b.mirroring = tt.mirroring
			if tt.setup != nil {
				tt.setup(vram)
			}

			got, err := b.ReadByPPU(tt.addr)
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
	tests := []struct {
		name      string
		mirroring domain.Mirroring
		chrRAM    bool // CHR-ROM のサイズが 0（CHR-RAM）
		addr      domain.Address
		readAddr  domain.Address // 書いた値が読めるはずのアドレス
		data      byte           // 省略時は 0x2A
		want      byte           // 省略時は data
	}{
		{
			// CHR-ROM への書き込みは何も起きない（CHR-ROM[0x0010] は 0x10 のまま）
			name:     "when write 0x0010 (CHR-ROM), ignore it",
			addr:     0x0010,
			readAddr: 0x0010,
			want:     0x10,
		},
		{
			name:     "when write 0x1001 (CHR-ROM), ignore it",
			addr:     0x1001,
			readAddr: 0x1001,
			want:     0x81, // パターンテーブル1 は最上位ビットが反転している
		},
		{
			name:     "when write 0x1000 (CHR-RAM), store data",
			chrRAM:   true,
			addr:     0x1000,
			readAddr: 0x1000,
		},
		{
			name:     "when write 0x2001 (name table 0), read it from 0x2001",
			addr:     0x2001,
			readAddr: 0x2001,
		},
		{
			name:      "when horizontal mirroring and write 0x27C2, read it from 0x23C2",
			mirroring: domain.MirroringHorizontal,
			addr:      0x27C2,
			readAddr:  0x23C2,
		},
		{
			name:      "when vertical mirroring and write 0x2C03, read it from 0x2403",
			mirroring: domain.MirroringVertical,
			addr:      0x2C03,
			readAddr:  0x2403,
		},
		{
			name:      "when vertical mirroring and write 0x3401 (mirror of 0x2401), read it from 0x2C01",
			mirroring: domain.MirroringVertical,
			addr:      0x3401,
			readAddr:  0x2C01,
		},
		{
			name:     "when write 0x3F00, read it from 0x3F10 (mirror)",
			addr:     0x3F00,
			readAddr: 0x3F10,
		},
		{
			name:     "when write 0x3F14, read it from 0x3F04 (mirror)",
			addr:     0x3F14,
			readAddr: 0x3F04,
		},
		{
			name:     "when write 0x3F33 (mirror of 0x3F13), read it from 0x3F13",
			addr:     0x3F33,
			readAddr: 0x3F13,
		},
		{
			// パレットの値は 6 ビット
			name:     "when write 0xFF to palette, read 0x3F",
			addr:     0x3F01,
			readAddr: 0x3F01,
			data:     0xFF,
			want:     0x3F,
		},
		{
			// PPU のアドレスは 14 ビット。0xA654 は 0x2654
			name:     "when write 0xA654, read it from 0x2654",
			addr:     0xA654,
			readAddr: 0x2654,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _ := newTestBus(0x4000, nil, nil, nil, nil)
			b.mirroring = tt.mirroring
			b.chrWritable = tt.chrRAM
			data := tt.data
			if data == 0 {
				data = 0x2A
			}
			want := tt.want
			if want == 0 {
				want = data
			}

			err := b.WriteByPPU(tt.addr, data)

			if err != nil {
				t.Fatalf("failed to write\nerr: %v", err)
			}
			got, err := b.ReadByPPU(tt.readAddr)
			if err != nil {
				t.Fatalf("failed to read\nerr: %v", err)
			}
			if got != want {
				t.Errorf("wrong data\ngot : %#v\nwant: %#v", got, want)
			}
		})
	}
}

func TestBusSetupCHRRAMAndMirroring(t *testing.T) {
	tests := []struct {
		name          string
		chrSize       int
		mirroring     domain.Mirroring
		wantWritable  bool
		wantMirroring domain.Mirroring
	}{
		{name: "when CHR-ROM is 8KB and vertical, CHR is read only and mirroring is vertical", chrSize: 0x2000, mirroring: domain.MirroringVertical, wantWritable: false, wantMirroring: domain.MirroringVertical},
		{name: "when CHR-ROM is 0 (CHR-RAM), CHR is writable", chrSize: 0, mirroring: domain.MirroringHorizontal, wantWritable: true, wantMirroring: domain.MirroringHorizontal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prg := make(domain.PRGROM, 0x4000)
			chr := make(domain.CHRROM, tt.chrSize)
			rom := &domain.ROM{
				Header: &domain.INESHeader{PRGROMSize: 1, CHRROMSize: uint8(tt.chrSize / 0x2000), Mirroring: tt.mirroring},
				Prgrom: &prg,
				Chrrom: &chr,
			}
			b := NewBus().(*Bus)
			b.Setup(rom, nil, nil, nil, domain.NewVRAM(), nil, nil)

			if b.chrWritable != tt.wantWritable || len(*b.charactorROM) != 0x2000 {
				t.Errorf("wrong CHR\ngot : writable=%v size=%#x\nwant: writable=%v size=0x2000", b.chrWritable, len(*b.charactorROM), tt.wantWritable)
			}
			if b.mirroring != tt.wantMirroring {
				t.Errorf("wrong mirroring\ngot : %v\nwant: %v", b.mirroring, tt.wantMirroring)
			}
		})
	}
}

func TestBusOAMDMAStallCycles(t *testing.T) {
	tests := []struct {
		name      string
		apuCycles int  // 書き込む命令の頭までに進めた CPU サイクル数
		write     bool // OAMDMA に書くか
		want      int
	}{
		{name: "when OAMDMA is not written, stall cycles is 0", write: false, want: 0},
		{
			// 命令の頭が 0 なら、書き込みは 3、止まるのは 4（偶数 = get）サイクル目。読み出しを get にそろえる 1 サイクルが入る
			name:  "when CPU halts on get cycle, stall cycles is 514",
			write: true,
			want:  514,
		},
		{
			// 命令の頭が 1 なら、止まるのは 5（奇数 = put）サイクル目。次の get からすぐ読める
			name:      "when CPU halts on put cycle, stall cycles is 513",
			apuCycles: 1,
			write:     true,
			want:      513,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mPPU := mock_domain.NewMockPPU(ctrl)
			mPPU.EXPECT().WriteRegisters(domain.Address(0x4014), byte(0x02)).Return(nil).AnyTimes()
			b, _ := newTestBus(0x4000, mPPU, nil, nil, nil)
			b.apu.Run(tt.apuCycles)

			if tt.write {
				if err := b.WriteByCPU(0x4014, 0x02); err != nil {
					t.Fatalf("failed to write\nerr: %v", err)
				}
			}
			if got := b.TakeStallCycles(); got != tt.want {
				t.Errorf("wrong stall cycles\ngot : %v\nwant: %v", got, tt.want)
			}
			if got := b.TakeStallCycles(); got != 0 {
				t.Errorf("wrong stall cycles after take\ngot : %v\nwant: 0", got)
			}
		})
	}
}

func TestBusAddStallCycles(t *testing.T) {
	tests := []struct {
		name string
		adds []int // AddStallCycles に渡す値（DMC の DMA）
		want int
	}{
		{name: "when stall cycles are added, take returns them", adds: []int{4}, want: 4},
		{name: "when stall cycles are added twice, take returns the sum", adds: []int{3, 4}, want: 7},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _ := newTestBus(0x4000, nil, nil, nil, nil)
			for _, c := range tt.adds {
				b.AddStallCycles(c)
			}
			if got := b.TakeStallCycles(); got != tt.want {
				t.Errorf("wrong stall cycles\ngot : %v\nwant: %v", got, tt.want)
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
