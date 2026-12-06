package launcher

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"nes-go/pkg/headless"
	"nes-go/pkg/log"
	"path"
	"slices"
	"strings"
)

// browserConfigName ... ブラウザで設定を置く Storage の名前
const browserConfigName = "config.json"

// browserROMDir ... ブラウザで最近使った ROM の中身を置く Storage の名前の頭。続けてファイル名を付ける
const browserROMDir = "roms/"

// Storage ... ブラウザで設定と ROM の中身を覚えておく先（localStorage など）。名前は「/」区切り
type Storage interface {
	// ReadFile ... name の中身。無ければ fs.ErrNotExist を包んだエラーを返す
	ReadFile(name string) ([]byte, error)
	// WriteFile ... name に data を書く。入りきらないときはエラーを返す
	WriteFile(name string, data []byte) error
	// Remove ... name を消す。無くてもエラーにしない
	Remove(name string) error
	// List ... prefix で始まる名前をすべて返す
	List(prefix string) ([]string, error)
}

// BrowserOptions ... ブラウザで動かすときの設定。ブラウザではファイルをパスで開けず、フォルダもたどれないので、
// ROM と入力スクリプトはドラッグ&ドロップかファイルを選ぶ画面で受け取り、最近使った ROM は中身ごと Storage に覚えておく
type BrowserOptions struct {
	Storage Storage
	// PickFile ... ext（ROMExt か ScriptExt）のファイルを選ぶ画面を出す。選ばれたファイルは DropFiles で渡す
	PickFile func(ext string)
}

// File ... ブラウザで受け取ったファイル（名前と中身）
type File struct {
	Name string
	Data []byte
}

// DropFiles ... ブラウザで落としたり選んだりしたファイルを受け取る。.nes なら開いて最近使った ROM に入れ、
// どれも .nes でなく、ゲーム中に .txt を受け取ったときは、入力スクリプトの再生のしかたを選ぶ画面を出す
func (l *Launcher) DropFiles(files []File) {
	var script *File
	for i, f := range files {
		if hasExt(f.Name, ROMExt) {
			_ = l.openFile(f)
			return
		}
		if script == nil && hasExt(f.Name, ScriptExt) {
			script = &files[i]
		}
	}
	if script != nil {
		if l.session == nil {
			l.message = fmt.Sprintf("Open a ROM before playing an input script (%v)", script.Name)
			l.showMenu()
			return
		}
		data := script.Data
		l.showMenu()
		l.push(l.scriptChoicePage(script.Name, func() (*headless.Script, error) {
			s, err := headless.ParseScript(strings.NewReader(string(data)))
			if err != nil {
				return nil, fmt.Errorf("failed to parse script: %w", err)
			}
			return s, nil
		}))
		return
	}
	if len(files) > 0 {
		l.message = fmt.Sprintf("Unsupported file: %v (drop a %v file or a %v input script)", files[0].Name, ROMExt, ScriptExt)
		l.showMenu()
	}
}

// openFile ... 受け取った ROM を動かし、次に開けるよう中身を Storage に覚えておく
func (l *Launcher) openFile(f File) error {
	if l.opts.Browser == nil {
		return errors.New("failed to open file, browser options are not set")
	}
	name := browserROMDir + path.Base(f.Name)
	if err := l.openData(name, f.Data, nil); err != nil {
		return err
	}
	if !l.storeROM(name, f.Data) {
		// 中身を覚えられなければ、最近使った ROM から開けないので入れない
		l.config.RemoveRecent(name)
		l.saveConfig()
	}
	return nil
}

// storeROM ... ROM の中身を Storage に書く。入りきらなければ、最近使った ROM の古いものから消して書き直す。書けたら true
func (l *Launcher) storeROM(name string, data []byte) bool {
	st := l.opts.Browser.Storage
	for {
		err := st.WriteFile(name, data)
		if err == nil {
			return true
		}
		// RecentROMs は新しい順なので、後ろから探す
		i := len(l.config.RecentROMs) - 1
		for i >= 0 && l.config.RecentROMs[i] == name {
			i--
		}
		if i < 0 {
			log.Warn("failed to store rom, it is not added to recent roms: %v", err)
			return false
		}
		log.Info("storage is full, forget %v: %v", l.config.RecentROMs[i], err)
		l.config.RemoveRecent(l.config.RecentROMs[i])
		l.saveConfig()
	}
}

// loadBrowserConfig ... Storage の設定を読む。無ければ空の設定を返す
func loadBrowserConfig(st Storage) (*Config, error) {
	b, err := st.ReadFile(browserConfigName)
	if errors.Is(err, fs.ErrNotExist) {
		return &Config{}, nil
	}
	if err != nil {
		return &Config{}, fmt.Errorf("failed to read config: %w", err)
	}
	return parseConfig(b)
}

// saveBrowserConfig ... 設定を Storage に書き、最近使った ROM から外れた ROM の中身を消す
func (l *Launcher) saveBrowserConfig() {
	st := l.opts.Browser.Storage
	b, err := json.Marshal(l.config)
	if err != nil {
		log.Warn("failed to encode config: %v", err)
		return
	}
	if err := st.WriteFile(browserConfigName, b); err != nil {
		log.Warn("failed to save config: %v", err)
	}
	names, err := st.List(browserROMDir)
	if err != nil {
		log.Warn("failed to list stored roms: %v", err)
		return
	}
	for _, n := range names {
		if slices.Contains(l.config.RecentROMs, n) {
			continue
		}
		if err := st.Remove(n); err != nil {
			log.Warn("failed to remove stored rom; name: %v: %v", n, err)
		}
	}
}

// MemoryStorage ... メモリに置く Storage。ページを閉じると消える（localStorage を使えないときと、テストで使う）
type MemoryStorage struct {
	files map[string][]byte
	limit int // 中身の合計の上限（バイト）。0 なら上限なし
}

// NewMemoryStorage ...
func NewMemoryStorage() *MemoryStorage {
	return &MemoryStorage{files: map[string][]byte{}}
}

// NewLimitedMemoryStorage ... 中身の合計が limit バイトを超える書き込みを断る MemoryStorage（入りきらないときのテスト用）
func NewLimitedMemoryStorage(limit int) *MemoryStorage {
	return &MemoryStorage{files: map[string][]byte{}, limit: limit}
}

// ReadFile ...
func (s *MemoryStorage) ReadFile(name string) ([]byte, error) {
	b, ok := s.files[name]
	if !ok {
		return nil, fmt.Errorf("failed to read; name: %v: %w", name, fs.ErrNotExist)
	}
	return slices.Clone(b), nil
}

// WriteFile ...
func (s *MemoryStorage) WriteFile(name string, data []byte) error {
	if s.limit > 0 {
		total := len(data)
		for n, b := range s.files {
			if n != name {
				total += len(b)
			}
		}
		if total > s.limit {
			return fmt.Errorf("failed to write, storage is full; name: %v", name)
		}
	}
	s.files[name] = slices.Clone(data)
	return nil
}

// Remove ...
func (s *MemoryStorage) Remove(name string) error {
	delete(s.files, name)
	return nil
}

// List ...
func (s *MemoryStorage) List(prefix string) ([]string, error) {
	names := []string{}
	for n := range s.files {
		if strings.HasPrefix(n, prefix) {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	return names, nil
}
