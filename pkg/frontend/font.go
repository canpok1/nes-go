package frontend

import (
	"bytes"
	_ "embed"
	"fmt"
	"strings"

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

// printable ... 制御文字（タブ・改行など）を「?」にする。改行で行が崩れないようにするため
func printable(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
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
	for n := len(rs) - 1; n > 0; n-- {
		if t := string(rs[:n]) + ellipsis; textWidth(t, face) <= width {
			return t
		}
	}
	return ""
}

// truncateLeft ... 描いた幅が width を超えたら、先頭を「…」にして収める（パスの末尾を残すため）
func truncateLeft(s string, width float64, face text.Face) string {
	if textWidth(s, face) <= width {
		return s
	}
	rs := []rune(s)
	for n := 1; n < len(rs); n++ {
		if t := ellipsis + string(rs[n:]); textWidth(t, face) <= width {
			return t
		}
	}
	return ""
}

// textWidth ... s を1行に描いたときの幅
func textWidth(s string, face text.Face) float64 {
	return text.AdvanceAt(s, len(s), face)
}
