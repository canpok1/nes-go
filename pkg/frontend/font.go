package frontend

import (
	"bytes"
	_ "embed"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// menuFontTTF ... メニューの文字に使う日本語フォント（M PLUS 1p Regular、SIL Open Font License 1.1）。
// 入手元とライセンスは fonts/mplus1p/README.md と fonts/mplus1p/OFL.txt
//
//go:embed fonts/mplus1p/MPLUS1p-Regular.ttf
var menuFontTTF []byte

// menuFontSize ... メニューの文字の大きさ（論理的な画面のドット数）
const menuFontSize = 16

// newMenuFace ... メニューの文字を描くフォントを読み込む
func newMenuFace() (text.Face, error) {
	src, err := text.NewGoTextFaceSource(bytes.NewReader(menuFontTTF))
	if err != nil {
		return nil, fmt.Errorf("failed to load menu font: %w", err)
	}
	return &text.GoTextFace{Source: src, Size: menuFontSize}, nil
}

// ellipsis ... 長すぎて切った文字列に付ける印
const ellipsis = "…"

// printable ... 制御文字（タブ・改行など）と、行や段落を区切る文字（U+2028・U+2029）を「?」にする。
// text.Draw はこれらで行を変えるので、そのまま描くと次の行に重なるため
func printable(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp) {
			b.WriteByte('?')
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// truncateRight ... 描いた幅が width を超えたら、末尾を「…」にして収める
func truncateRight(s string, width float64, face text.Face) string {
	if textWidth(s, face) <= width {
		return s
	}
	rs := []rune(s)
	// 先頭から n 文字を残す。残す文字が多いほど幅が広がるので、収まる最大の n を二分探索で探す
	n := sort.Search(len(rs), func(n int) bool {
		return textWidth(string(rs[:keepMarks(rs, n+1, -1)])+ellipsis, face) > width
	})
	if n = keepMarks(rs, n, -1); n == 0 {
		return ""
	}
	return string(rs[:n]) + ellipsis
}

// truncateLeft ... 描いた幅が width を超えたら、先頭を「…」にして収める（パスの末尾を残すため）
func truncateLeft(s string, width float64, face text.Face) string {
	if textWidth(s, face) <= width {
		return s
	}
	rs := []rune(s)
	// 先頭から n 文字を捨てる。捨てる文字が多いほど幅が狭まるので、収まる最小の n を二分探索で探す
	n := sort.Search(len(rs), func(n int) bool {
		return textWidth(ellipsis+string(rs[keepMarks(rs, n, 1):]), face) <= width
	})
	if n = keepMarks(rs, n, 1); n >= len(rs) {
		return ""
	}
	return ellipsis + string(rs[n:])
}

// keepMarks ... rs を n 文字目の前で切るとき、結合文字（濁点 U+3099 など）を前の文字から切り離さない位置に n をずらす。
// d が -1 なら前へ（結合文字ごと捨てる）、1 なら後ろへずらす。macOS のファイル名は濁点を分けた形（NFD）で来ることがあるため
func keepMarks(rs []rune, n, d int) int {
	for n > 0 && n < len(rs) && unicode.Is(unicode.Mn, rs[n]) {
		n += d
	}
	return n
}

// textWidth ... s を1行に描いたときの幅
func textWidth(s string, face text.Face) float64 {
	return text.AdvanceAt(s, len(s), face)
}
