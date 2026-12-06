package launcher

import (
	"fmt"
	"nes-go/pkg/headless"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ROMExt ... ROM ファイルの拡張子
const ROMExt = ".nes"

// ScriptExt ... 入力スクリプト（headless.ParseScript の形式）の拡張子
const ScriptExt = ".txt"

// DirEntry ... メニューに出すフォルダの中身
type DirEntry struct {
	Name  string
	Path  string
	IsDir bool
}

// hasExt ... 大文字小文字を問わず、name の拡張子が ext か
func hasExt(name, ext string) bool {
	return strings.EqualFold(filepath.Ext(name), ext)
}

// ListDir ... dir の中のサブフォルダと、拡張子が exts のどれかのファイルを、フォルダ・ファイルの順に名前順で返す。
// 名前が「.」で始まるもの（隠しファイル）は出さない
func ListDir(dir string, exts ...string) ([]DirEntry, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("failed to read dir; dir: %v: %w", dir, err)
	}
	dirs := []DirEntry{}
	files := []DirEntry{}
	for _, e := range ents {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		p := filepath.Join(dir, name)
		isDir := e.IsDir()
		if e.Type()&os.ModeSymlink != 0 {
			// シンボリックリンクは指す先で判断する
			if st, err := os.Stat(p); err == nil {
				isDir = st.IsDir()
			}
		}
		if isDir {
			dirs = append(dirs, DirEntry{Name: name, Path: p, IsDir: true})
			continue
		}
		for _, ext := range exts {
			if hasExt(name, ext) {
				files = append(files, DirEntry{Name: name, Path: p})
				break
			}
		}
	}
	byName := func(s []DirEntry) {
		sort.Slice(s, func(i, j int) bool { return strings.ToLower(s[i].Name) < strings.ToLower(s[j].Name) })
	}
	byName(dirs)
	byName(files)
	return append(dirs, files...), nil
}

// ListFiles ... dir の中の、拡張子が exts のどれかのファイルだけを名前順で返す（サブフォルダは見ない）
func ListFiles(dir string, exts ...string) ([]DirEntry, error) {
	ents, err := ListDir(dir, exts...)
	if err != nil {
		return nil, err
	}
	files := []DirEntry{}
	for _, e := range ents {
		if !e.IsDir {
			files = append(files, e)
		}
	}
	return files, nil
}

// LoadScript ... path の入力スクリプトを読む
func LoadScript(path string) (*headless.Script, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open script; path: %v: %w", path, err)
	}
	defer func() {
		_ = f.Close()
	}()
	script, err := headless.ParseScript(f)
	if err != nil {
		return nil, fmt.Errorf("failed to parse script; path: %v: %w", path, err)
	}
	return script, nil
}
