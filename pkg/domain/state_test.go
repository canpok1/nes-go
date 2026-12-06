package domain

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestHexBytesJSON(t *testing.T) {
	tests := []struct {
		name    string
		json    string
		want    HexBytes
		wantErr bool
	}{
		{name: "when hex string is given, return bytes", json: `"00ff7a"`, want: HexBytes{0x00, 0xFF, 0x7A}},
		{name: "when upper case hex is given, return bytes", json: `"ABCD"`, want: HexBytes{0xAB, 0xCD}},
		{name: "when empty string is given, return empty bytes", json: `""`, want: HexBytes{}},
		{name: "when hex has odd length, return error", json: `"abc"`, wantErr: true},
		{name: "when non hex character is given, return error", json: `"zz"`, wantErr: true},
		{name: "when number is given, return error", json: `12`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got HexBytes
			err := json.Unmarshal([]byte(tt.json), &got)
			if (err != nil) != tt.wantErr {
				t.Fatalf("wrong error\nwant error: %v\ngot : %v", tt.wantErr, err)
			}
			if tt.wantErr {
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong bytes\nwant: %#v\ngot : %#v", tt.want, got)
			}
			// 書き出すと小文字の16進になり、読み直すと同じバイト列に戻る
			out, err := json.Marshal(got)
			if err != nil {
				t.Fatalf("failed to marshal\nerr: %v", err)
			}
			var again HexBytes
			if err := json.Unmarshal(out, &again); err != nil || !reflect.DeepEqual(again, tt.want) {
				t.Errorf("wrong round trip\nwant: %#v\ngot : %#v (%s, err: %v)", tt.want, again, out, err)
			}
		})
	}
}

func TestROMHash(t *testing.T) {
	prg := PRGROM{1, 2, 3}
	chr := CHRROM{4, 5}
	base := (&ROM{Header: &INESHeader{}, Prgrom: &prg, Chrrom: &chr}).Hash()

	otherCHR := CHRROM{4, 6}

	tests := []struct {
		name     string
		rom      *ROM
		wantSame bool
	}{
		{
			// iNES のヘッダは含めない（ヘッダの書き方だけが違う同じ ROM を同じものとして扱う）
			name:     "when only header is different, return the same hash",
			rom:      &ROM{Header: &INESHeader{Mirroring: MirroringVertical, HasTrainer: true}, Prgrom: &prg, Chrrom: &chr},
			wantSame: true,
		},
		{
			name:     "when chr-rom is different, return another hash",
			rom:      &ROM{Header: &INESHeader{}, Prgrom: &prg, Chrrom: &otherCHR},
			wantSame: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.rom.Hash() == base
			if got != tt.wantSame {
				t.Errorf("wrong hash comparison\nwant same: %v\ngot same : %v", tt.wantSame, got)
			}
		})
	}
}
