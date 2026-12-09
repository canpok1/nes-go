package launcher

import (
	"errors"
	"fmt"
	"nes-go/pkg/domain"
	"nes-go/pkg/headless"
	"nes-go/pkg/log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// StateExt ... 状態のファイル（ステートセーブ、形式は docs/development/state-format.md）の拡張子
const StateExt = ".json"

// stateFile ... 選んだ状態のファイル（名前と中身）
type stateFile struct {
	name string
	data []byte
}

// SaveState ... 動かしている ROM の状態を保存する。ゲームはフレームの区切りで一時停止している（メニューを開いている）ときに呼ぶ。
// パスで開いた ROM なら、ROM と同じフォルダに「ROM の名前-日時.json」で書く。ブラウザでは BrowserOptions.SaveFile に渡す（ダウンロード）。
// 結果はメニューのメッセージに出す
func (l *Launcher) SaveState() error {
	_, err := l.saveState()
	return err
}

// saveState ... SaveState と同じ。パスで開いた ROM なら、書いたファイルのパスも返す（ブラウザでは空）
func (l *Launcher) saveState() (string, error) {
	if l.session == nil {
		return "", errors.New("failed to save state, rom is not running")
	}
	var data []byte
	if err := l.session.runPaused(func(m Machine) error {
		var err error
		data, err = m.SaveState()
		return err
	}); err != nil {
		l.message = fmt.Sprintf("状態を保存できませんでした: %v", err)
		return "", fmt.Errorf("failed to save state: %w", err)
	}

	base := strings.TrimSuffix(filepath.Base(l.session.romPath), filepath.Ext(l.session.romPath))
	name := fmt.Sprintf("%v-%v%v", base, l.now().Format("20060102-150405"), StateExt)
	if l.opts.Browser != nil {
		if l.opts.Browser.SaveFile == nil {
			l.message = "このブラウザでは状態を保存できません"
			return "", errors.New("failed to save state, save file is not available")
		}
		if err := l.opts.Browser.SaveFile(name, data); err != nil {
			l.message = fmt.Sprintf("状態を保存できませんでした: %v", err)
			return "", fmt.Errorf("failed to save state; name: %v: %w", name, err)
		}
		l.message = fmt.Sprintf("状態をダウンロードしました: %v", name)
		return "", nil
	}
	path, err := writeNewFile(filepath.Dir(l.session.romPath), name, data)
	if err != nil {
		l.message = fmt.Sprintf("状態を保存できませんでした: %v", err)
		return "", fmt.Errorf("failed to write state: %w", err)
	}
	name = filepath.Base(path)
	log.Info("state saved: %v", path)
	l.message = fmt.Sprintf("状態を保存しました: %v", name)
	return path, nil
}

// writeNewFile ... dir に name で data を書く。同じ名前のファイルがあれば上書きせず、「-2」「-3」…を付けた名前で書く
// （同じ秒に2回保存しても前のファイルを消さないため）。書いたパスを返す
func writeNewFile(dir, name string, data []byte) (string, error) {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 1; i <= 100; i++ {
		n := name
		if i > 1 {
			n = fmt.Sprintf("%v-%v%v", base, i, ext)
		}
		path := filepath.Join(dir, n)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("failed to create file; path: %v: %w", path, err)
		}
		_, werr := f.Write(data)
		cerr := f.Close()
		if err := errors.Join(werr, cerr); err != nil {
			return "", fmt.Errorf("failed to write file; path: %v: %w", path, err)
		}
		return path, nil
	}
	return "", fmt.Errorf("failed to create file, too many files with the same name; dir: %v, name: %v", dir, name)
}

// LoadState ... 動かしている ROM に状態のファイルの中身 data を読み込み、ゲームを続ける。script が nil でなければ、
// 読み込んだ直後のフレームから再生する（cmd/nes-headless -load-state と同じ入力になる）。nil なら再生していたスクリプトをやめ、手の操作で続ける。
// 読み込めなければメニューにメッセージを出したままエラーを返す（ゲームの状態は変わらない）。読み込めたらメニューを閉じる
func (l *Launcher) LoadState(name string, data []byte, script *headless.Script) error {
	if l.session == nil {
		return errors.New("failed to load state, rom is not running")
	}
	if err := l.session.runPaused(func(m Machine) error { return m.LoadState(data) }); err != nil {
		l.message = fmt.Sprintf("%v を読み込めませんでした: %v", name, stateErrorMessage(err))
		return fmt.Errorf("failed to load state; name: %v: %w", name, err)
	}
	log.Info("state loaded: %v", name)
	if script != nil {
		l.pad.Play(script)
	} else {
		l.pad.Stop()
	}
	l.message = ""
	l.hideMenu()
	return nil
}

// stateErrorMessage ... 状態を読み込めなかった理由をメニューに出す言葉にする
func stateErrorMessage(err error) string {
	switch {
	case errors.Is(err, domain.ErrStateROMMismatch):
		return "別の ROM の状態です"
	case errors.Is(err, domain.ErrStateVersion):
		return "新しい版の nes-go で保存した状態です"
	case errors.Is(err, domain.ErrStateFormat):
		return "状態のファイルではないか、壊れています"
	default:
		return err.Error()
	}
}

func (l *Launcher) now() time.Time {
	if l.opts.Now != nil {
		return l.opts.Now()
	}
	return time.Now()
}

// pickStateFile ... 状態のファイルを選んだら、読み込み方を選ぶ画面を出す
func (l *Launcher) pickStateFile(path string) {
	l.push(l.stateChoicePage(filepath.Base(path), func() ([]byte, error) {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("failed to read state; path: %v: %w", path, err)
		}
		return data, nil
	}))
}

// statesPage ... 動かしている ROM と同じフォルダの状態のファイルの一覧
func (l *Launcher) statesPage() *page {
	return &page{build: func(p *page) {
		dir := filepath.Dir(l.ROMPath())
		p.title = "状態のファイル: " + dir
		p.add("[フォルダをたどって選ぶ...]", func() { l.push(l.browsePage(dir, browseState, l.pickStateFile)) })
		files, err := ListFiles(dir, StateExt)
		if err != nil {
			p.add(fmt.Sprintf("（読めません: %v）", err), nil)
			return
		}
		for _, f := range files {
			path := f.Path
			p.add(f.Name, func() { l.pickStateFile(path) })
		}
		if len(files) == 0 {
			p.add(fmt.Sprintf("（%v ファイルがありません）", StateExt), nil)
		}
	}}
}

// stateChoicePage ... 状態のファイルを読み込んで手で続けるか、読み込んでから入力スクリプトを再生するかを選ぶ画面。
// load は画面を作り直すたびに呼ぶ（ファイルを直したら読み直す）
func (l *Launcher) stateChoicePage(name string, load func() ([]byte, error)) *page {
	return &page{build: func(p *page) {
		data, err := load()
		if err != nil {
			p.title = name + " を読めません"
			p.add(fmt.Sprintf("（%v）", err), nil)
			p.add("キャンセル", l.back)
			return
		}
		p.title = name + " を読み込む"
		// 結果はメニューのメッセージに出すので、戻り値のエラーは使わない（以下同じ）
		p.add("読み込んでゲームを続ける", func() { _ = l.LoadState(name, data, nil) })
		if l.opts.Browser != nil {
			p.add("読み込んで入力スクリプトを再生する（ファイルを選ぶ）...", func() {
				l.pendingState = &stateFile{name: name, data: data}
				l.opts.Browser.PickFile(ScriptExt)
			})
		} else {
			p.add("読み込んで入力スクリプトを再生する...", func() {
				l.push(l.scriptsPage(func(path string) { l.loadStateAndPlay(name, data, path) }))
			})
		}
		p.add("キャンセル", l.back)
	}}
}

// loadStateAndPlay ... 状態を読み込み、path の入力スクリプトを読み込んだ直後のフレームから再生する
func (l *Launcher) loadStateAndPlay(name string, data []byte, path string) {
	script, err := LoadScript(path)
	if err != nil {
		l.message = fmt.Sprintf("%v を読めません: %v", filepath.Base(path), err)
		return
	}
	_ = l.LoadState(name, data, script)
}
