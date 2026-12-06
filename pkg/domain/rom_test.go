package domain

import (
	"fmt"
	"io"
	"os"
	"reflect"
	"testing"
)

func TestParseINESHeader(t *testing.T) {
	tests := []struct {
		name        string
		openRom     func() ([]byte, error)
		want        *INESHeader
		makeWantErr func() error
	}{
		{
			name:    "when rom is valid, return header",
			openRom: func() ([]byte, error) { return openROM("../../test/roms/hello-world/hello-world.nes") },
			want: &INESHeader{
				PRGROMSize: 0x02,
				CHRROMSize: 0x01,
				Mirroring:  MirroringVertical,
			},
			makeWantErr: func() error { return nil },
		},
		{
			name:    "when rom is nil, return error",
			openRom: func() ([]byte, error) { return nil, nil },
			want:    nil,
			makeWantErr: func() error {
				return fmt.Errorf("failed to parse, rom is nil")
			},
		},
		{
			// flags7 が無い 7 バイトなら flags6 だけ読む
			name:    "when rom is 7 bytes, read flags6 only",
			openRom: func() ([]byte, error) { return []byte{'N', 'E', 'S', 0x1A, 0x01, 0x01, 0x11}, nil },
			want: &INESHeader{
				PRGROMSize: 0x01,
				CHRROMSize: 0x01,
				Mirroring:  MirroringVertical,
				MapperNo:   0x01,
			},
			makeWantErr: func() error { return nil },
		},
		{
			name:    "when rom is too short, return error",
			openRom: func() ([]byte, error) { return []byte{0x00, 0x01, 0x02, 0x03, 0x04}, nil },
			want:    nil,
			makeWantErr: func() error {
				return fmt.Errorf("failed to parse, rom is too short")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rom, err := tt.openRom()
			if err != nil {
				t.Errorf("failed to open rom\nerr: %#v", err)
				return
			}

			wantErr := tt.makeWantErr()

			got, err := parseINESHeader(rom)

			if wantErr == nil && err != nil {
				t.Errorf("wrong error\ngot : %+v\nwant: %+v", err, wantErr)
			}
			if wantErr != nil {
				errMsg := err.Error()
				wantErrMsg := wantErr.Error()
				if errMsg != wantErrMsg {
					t.Errorf("wrong error msg\ngot : %+v\nwant: %+v", errMsg, wantErrMsg)
				}
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong output\ngot: %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}

func TestFetchROM(t *testing.T) {
	tests := []struct {
		name     string
		romPath  string
		hasError bool
	}{
		{
			name:     "when rom is valid, not return error",
			romPath:  "../../test/roms/hello-world/hello-world.nes",
			hasError: false,
		},
	}

	for _, tt := range tests {
		if _, err := FetchROM(tt.romPath); (err != nil) != tt.hasError {
			t.Errorf("wrong error\ngot: %#v\nhasError: %#v", err, tt.hasError)
			return
		}
	}
}

func TestParseROMFromBytes(t *testing.T) {
	const path = "../../test/roms/hello-world/hello-world.nes"
	valid, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fromFile, err := FetchROM(path)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		data    []byte
		want    *ROM
		wantErr bool
	}{
		{name: "when data is valid ines, return same rom as fetch rom", data: valid, want: fromFile},
		{name: "when data is too short, return error", data: []byte{0x4E, 0x45}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseROM(tt.data)
			if (err != nil) != tt.wantErr {
				t.Fatalf("wrong error\ngot : %#v\nwantErr: %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong rom\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}

func TestTilePatternToColorMap(t *testing.T) {
	tests := []struct {
		name string
		tile TilePattern
		want [][]byte
	}{
		{
			name: "when tile pattern is all 0, return all 0 colorMap",
			tile: TilePattern([]byte{
				0x00, // 0b 0000 0000
				0x00, // 0b 0000 0000
				0x00, // 0b 0000 0000
				0x00, // 0b 0000 0000
				0x00, // 0b 0000 0000
				0x00, // 0b 0000 0000
				0x00, // 0b 0000 0000
				0x00, // 0b 0000 0000

				0x00, // 0b 0000 0000
				0x00, // 0b 0000 0000
				0x00, // 0b 0000 0000
				0x00, // 0b 0000 0000
				0x00, // 0b 0000 0000
				0x00, // 0b 0000 0000
				0x00, // 0b 0000 0000
				0x00, // 0b 0000 0000
			}),
			want: [][]byte{
				{0, 0, 0, 0, 0, 0, 0, 0},
				{0, 0, 0, 0, 0, 0, 0, 0},
				{0, 0, 0, 0, 0, 0, 0, 0},
				{0, 0, 0, 0, 0, 0, 0, 0},
				{0, 0, 0, 0, 0, 0, 0, 0},
				{0, 0, 0, 0, 0, 0, 0, 0},
				{0, 0, 0, 0, 0, 0, 0, 0},
				{0, 0, 0, 0, 0, 0, 0, 0},
			},
		},
		{
			name: "when tile pattern is all 0xFF, return all 3 colorMap",
			tile: TilePattern([]byte{
				0xFF, // 0b 1111 1111
				0xFF, // 0b 1111 1111
				0xFF, // 0b 1111 1111
				0xFF, // 0b 1111 1111
				0xFF, // 0b 1111 1111
				0xFF, // 0b 1111 1111
				0xFF, // 0b 1111 1111
				0xFF, // 0b 1111 1111

				0xFF, // 0b 1111 1111
				0xFF, // 0b 1111 1111
				0xFF, // 0b 1111 1111
				0xFF, // 0b 1111 1111
				0xFF, // 0b 1111 1111
				0xFF, // 0b 1111 1111
				0xFF, // 0b 1111 1111
				0xFF, // 0b 1111 1111
			}),
			want: [][]byte{
				{3, 3, 3, 3, 3, 3, 3, 3},
				{3, 3, 3, 3, 3, 3, 3, 3},
				{3, 3, 3, 3, 3, 3, 3, 3},
				{3, 3, 3, 3, 3, 3, 3, 3},
				{3, 3, 3, 3, 3, 3, 3, 3},
				{3, 3, 3, 3, 3, 3, 3, 3},
				{3, 3, 3, 3, 3, 3, 3, 3},
				{3, 3, 3, 3, 3, 3, 3, 3},
			},
		},
		{
			// このページのパターンでテスト
			// https://qiita.com/bokuweb/items/1575337bef44ae82f4d3#%E3%82%AD%E3%83%A3%E3%83%A9%E3%82%AF%E3%82%BF%E3%83%BCrom
			name: "when tile pattern is hert, return hert pattern colorMap",
			tile: TilePattern([]byte{
				0x66, // 0b 0110 0110
				0x7F, // 0b 0111 1111
				0xFF, // 0b 1111 1111
				0xFF, // 0b 1111 1111
				0xFF, // 0b 1111 1111
				0x7E, // 0b 0111 1110
				0x3C, // 0b 0011 1100
				0x18, // 0b 0001 1000

				0x66, // 0b 0110 0110
				0x5F, // 0b 0101 1111
				0xBF, // 0b 1011 1111
				0xBF, // 0b 1011 1111
				0xFF, // 0b 1111 1111
				0x7E, // 0b 0111 1110
				0x3C, // 0b 0011 1100
				0x18, // 0b 0001 1000
			}),
			want: [][]byte{
				{0, 3, 3, 0, 0, 3, 3, 0},
				{0, 3, 1, 3, 3, 3, 3, 3},
				{3, 1, 3, 3, 3, 3, 3, 3},
				{3, 1, 3, 3, 3, 3, 3, 3},
				{3, 3, 3, 3, 3, 3, 3, 3},
				{0, 3, 3, 3, 3, 3, 3, 0},
				{0, 0, 3, 3, 3, 3, 0, 0},
				{0, 0, 0, 3, 3, 0, 0, 0},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.tile.toColorMap()
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong output\ntile: %#v\ngot: %#v\nwant: %#v", tt.tile, got, tt.want)
			}
		})
	}
}

func openROM(p string) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, fmt.Errorf("failed to open rom\nromPath: %#v\nerr: %w", p, err)
	}
	defer f.Close()

	b, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("failed to open rom\nromPath: %#v\nerr: %w", p, err)
	}
	return b, nil
}

// makeINESROM はテスト用の iNES 形式のバイト列を作る。
// ヘッダの 4・5 バイト目に PRG / CHR のサイズ、6〜15 バイト目に flags を入れ、
// PRG-ROM は 0x01、CHR-ROM は 0x02 で埋める。
func makeINESROM(prgSize, chrSize uint8, flags []byte, bodySize int) []byte {
	rom := make([]byte, 0x10+bodySize)
	copy(rom, []byte{'N', 'E', 'S', 0x1A, prgSize, chrSize})
	copy(rom[6:0x10], flags)
	prgEnd := 0x10 + int(prgSize)*0x4000
	for i := 0x10; i < len(rom); i++ {
		if i < prgEnd {
			rom[i] = 0x01
		} else {
			rom[i] = 0x02
		}
	}
	return rom
}

// makeINESROMWithTrainer はトレーナー付きの iNES を作る。トレーナーは 0x03、PRG-ROM は 0x01、CHR-ROM は 0x02 で埋める
func makeINESROMWithTrainer(prgSize, chrSize uint8) []byte {
	body := makeINESROM(prgSize, chrSize, []byte{0x04}, int(prgSize)*0x4000+int(chrSize)*0x2000)
	trainer := make([]byte, 0x200)
	for i := range trainer {
		trainer[i] = 0x03
	}
	rom := append([]byte{}, body[:0x10]...)
	rom = append(rom, trainer...)
	return append(rom, body[0x10:]...)
}

func TestParseROM(t *testing.T) {
	// ヘッダは PRG / CHR のサイズとミラーリング・マッパー番号・トレーナーの有無を読む。
	// CHR-ROM のサイズが 0（CHR-RAM）なら空の CHR-ROM にする（CHR-RAM は Bus が用意する）
	tests := []struct {
		name       string
		rom        []byte
		wantHeader *INESHeader
		wantPRGLen int
		wantCHRLen int
	}{
		{
			name:       "when PRG is 1 and CHR is 1, return 16KB PRG-ROM and 8KB CHR-ROM",
			rom:        makeINESROM(1, 1, nil, 0x4000+0x2000),
			wantHeader: &INESHeader{PRGROMSize: 1, CHRROMSize: 1},
			wantPRGLen: 0x4000,
			wantCHRLen: 0x2000,
		},
		{
			name:       "when PRG is 2 and CHR is 1, return 32KB PRG-ROM and 8KB CHR-ROM",
			rom:        makeINESROM(2, 1, nil, 0x8000+0x2000),
			wantHeader: &INESHeader{PRGROMSize: 2, CHRROMSize: 1},
			wantPRGLen: 0x8000,
			wantCHRLen: 0x2000,
		},
		{
			name:       "when CHR is 0 (CHR-RAM), return empty CHR-ROM",
			rom:        makeINESROM(1, 0, nil, 0x4000),
			wantHeader: &INESHeader{PRGROMSize: 1, CHRROMSize: 0},
			wantPRGLen: 0x4000,
			wantCHRLen: 0,
		},
		{
			name:       "when flags6 has vertical mirroring and mapper 1, return them",
			rom:        makeINESROM(1, 1, []byte{0x11}, 0x4000+0x2000),
			wantHeader: &INESHeader{PRGROMSize: 1, CHRROMSize: 1, Mirroring: MirroringVertical, MapperNo: 1},
			wantPRGLen: 0x4000,
			wantCHRLen: 0x2000,
		},
		{
			name:       "when flags6 has four screen bit, return four screen",
			rom:        makeINESROM(1, 1, []byte{0x09}, 0x4000+0x2000),
			wantHeader: &INESHeader{PRGROMSize: 1, CHRROMSize: 1, Mirroring: MirroringFourScreen},
			wantPRGLen: 0x4000,
			wantCHRLen: 0x2000,
		},
		{
			name:       "when flags7 has upper nibble of mapper number, return mapper 0x42",
			rom:        makeINESROM(1, 1, []byte{0x20, 0x40}, 0x4000+0x2000),
			wantHeader: &INESHeader{PRGROMSize: 1, CHRROMSize: 1, MapperNo: 0x42},
			wantPRGLen: 0x4000,
			wantCHRLen: 0x2000,
		},
		{
			// トレーナー（512 バイト）は読み飛ばす
			name:       "when flags6 has trainer bit, skip 512 bytes trainer",
			rom:        makeINESROMWithTrainer(1, 1),
			wantHeader: &INESHeader{PRGROMSize: 1, CHRROMSize: 1, HasTrainer: true},
			wantPRGLen: 0x4000,
			wantCHRLen: 0x2000,
		},
		{
			name:       "when rom has extra bytes after CHR-ROM, ignore them",
			rom:        makeINESROM(1, 1, nil, 0x4000+0x2000+0x10),
			wantHeader: &INESHeader{PRGROMSize: 1, CHRROMSize: 1},
			wantPRGLen: 0x4000,
			wantCHRLen: 0x2000,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseROM(tt.rom)
			if err != nil {
				t.Fatalf("failed to parse\nerr: %v", err)
			}

			if !reflect.DeepEqual(got.Header, tt.wantHeader) {
				t.Errorf("wrong header\ngot : %#v\nwant: %#v", got.Header, tt.wantHeader)
			}
			if len(*got.Prgrom) != tt.wantPRGLen {
				t.Errorf("wrong PRG-ROM length\ngot : %#v\nwant: %#v", len(*got.Prgrom), tt.wantPRGLen)
			}
			if len(*got.Chrrom) != tt.wantCHRLen {
				t.Errorf("wrong CHR-ROM length\ngot : %#v\nwant: %#v", len(*got.Chrrom), tt.wantCHRLen)
			}
			for i, b := range *got.Prgrom {
				if b != 0x01 {
					t.Errorf("wrong PRG-ROM data\nindex: %#v\ngot : %#v\nwant: %#v", i, b, 0x01)
					break
				}
			}
			for i, b := range *got.Chrrom {
				if b != 0x02 {
					t.Errorf("wrong CHR-ROM data\nindex: %#v\ngot : %#v\nwant: %#v", i, b, 0x02)
					break
				}
			}
		})
	}
}

func TestParseROMWithShortBody(t *testing.T) {
	// ヘッダのサイズより本体が短い（壊れた）ROM はエラーにする
	tests := []struct {
		name       string
		rom        []byte
		wantErrMsg string
	}{
		{
			name:       "when PRG-ROM is shorter than header says, return error",
			rom:        makeINESROM(2, 1, nil, 0x4000),
			wantErrMsg: "failed to parse, rom is shorter than header says; size: 16400, want: 40976",
		},
		{
			name:       "when CHR-ROM is shorter than header says, return error",
			rom:        makeINESROM(1, 1, nil, 0x4000+0x1000),
			wantErrMsg: "failed to parse, rom is shorter than header says; size: 20496, want: 24592",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseROM(tt.rom)
			if err == nil || err.Error() != tt.wantErrMsg {
				t.Errorf("wrong error\ngot : %v\nwant: %v", err, tt.wantErrMsg)
			}
		})
	}
}

func TestFetchROMSize(t *testing.T) {
	tests := []struct {
		name       string
		romPath    string
		wantHeader *INESHeader
		wantPRGLen int
		wantCHRLen int
	}{
		{
			name:       "when rom is hello-world, return 32KB PRG-ROM and 8KB CHR-ROM",
			romPath:    "../../test/roms/hello-world/hello-world.nes",
			wantHeader: &INESHeader{PRGROMSize: 2, CHRROMSize: 1, Mirroring: MirroringVertical},
			wantPRGLen: 0x8000,
			wantCHRLen: 0x2000,
		},
		{
			name:       "when rom is nestest, return 16KB PRG-ROM and 8KB CHR-ROM",
			romPath:    "../../test/roms/cpu-test/nestest.nes",
			wantHeader: &INESHeader{PRGROMSize: 1, CHRROMSize: 1},
			wantPRGLen: 0x4000,
			wantCHRLen: 0x2000,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FetchROM(tt.romPath)
			if err != nil {
				t.Fatalf("failed to fetch rom\nerr: %v", err)
			}
			if !reflect.DeepEqual(got.Header, tt.wantHeader) {
				t.Errorf("wrong header\ngot : %#v\nwant: %#v", got.Header, tt.wantHeader)
			}
			if len(*got.Prgrom) != tt.wantPRGLen {
				t.Errorf("wrong PRG-ROM length\ngot : %#v\nwant: %#v", len(*got.Prgrom), tt.wantPRGLen)
			}
			if len(*got.Chrrom) != tt.wantCHRLen {
				t.Errorf("wrong CHR-ROM length\ngot : %#v\nwant: %#v", len(*got.Chrrom), tt.wantCHRLen)
			}
		})
	}
}

func TestFetchROMError(t *testing.T) {
	tests := []struct {
		name    string
		romPath string
	}{
		{
			name:    "when rom file does not exist, return error",
			romPath: "../../test/roms/not-exist.nes",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FetchROM(tt.romPath)
			if err == nil {
				t.Errorf("wrong error\ngot : %v\nwant: error", err)
			}
			if got != nil {
				t.Errorf("wrong output\ngot : %#v\nwant: nil", got)
			}
		})
	}
}

func TestCHRROMGetTilePattern(t *testing.T) {
	// 各バイトにタイル番号（下位8ビット）を入れ、パターンテーブル1（0x1000〜）は最上位ビットを反転する。
	// 返る16バイトがすべて want なら、正しいタイルを切り出せている
	chr := make(CHRROM, 0x2000)
	for i := range chr {
		chr[i] = byte(i>>4) ^ byte(i>>12)*0x80
	}

	tests := []struct {
		name          string
		patternTblIdx uint8
		no            uint8
		want          byte
	}{
		{
			name:          "when pattern table is 0 and no is 0, return CHR-ROM[0x0000:0x0010]",
			patternTblIdx: 0,
			no:            0,
			want:          0x00,
		},
		{
			name:          "when pattern table is 0 and no is 0xFF, return CHR-ROM[0x0FF0:0x1000]",
			patternTblIdx: 0,
			no:            0xFF,
			want:          0xFF,
		},
		{
			name:          "when pattern table is 1 and no is 0x01, return CHR-ROM[0x1010:0x1020]",
			patternTblIdx: 1,
			no:            0x01,
			want:          0x81,
		},
		{
			name:          "when pattern table is 1 and no is 0xFF, return CHR-ROM[0x1FF0:0x2000]",
			patternTblIdx: 1,
			no:            0xFF,
			want:          0x7F,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := chr.GetTilePattern(tt.patternTblIdx, tt.no)
			if len(*got) != 0x10 {
				t.Fatalf("wrong length\ngot : %#v\nwant: %#v", len(*got), 0x10)
			}
			for i, b := range *got {
				if b != tt.want {
					t.Errorf("wrong tile pattern\nindex: %#v\ngot : %#v\nwant: %#v", i, b, tt.want)
					break
				}
			}
		})
	}
}
