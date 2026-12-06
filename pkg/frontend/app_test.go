package frontend

import "testing"

func TestPrintable(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "when string is ascii, keep it", in: "game-1.nes", want: "game-1.nes"},
		{name: "when string has non ascii, replace each rune with ?", in: "ゲーム.nes", want: "???.nes"},
		{name: "when string has control code, replace it with ?", in: "a\tb", want: "a?b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := printable(tt.in); got != tt.want {
				t.Errorf("wrong string\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}

func TestTruncate(t *testing.T) {
	tests := []struct {
		name      string
		in        string
		n         int
		wantRight string
		wantLeft  string
	}{
		{name: "when string fits, keep it", in: "abcdef", n: 6, wantRight: "abcdef", wantLeft: "abcdef"},
		{name: "when string is too long, cut it with ...", in: "abcdefgh", n: 6, wantRight: "abc...", wantLeft: "...fgh"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := truncateRight(tt.in, tt.n); got != tt.wantRight {
				t.Errorf("wrong truncateRight\ngot : %#v\nwant: %#v", got, tt.wantRight)
			}
			if got := truncateLeft(tt.in, tt.n); got != tt.wantLeft {
				t.Errorf("wrong truncateLeft\ngot : %#v\nwant: %#v", got, tt.wantLeft)
			}
		})
	}
}
