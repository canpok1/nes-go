//go:build js

package frontend

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"nes-go/pkg/launcher"
	"strings"
	"sync"
	"syscall/js"
)

// localStoragePrefix ... localStorage のキーの頭。同じオリジンのほかのページと混ざらないようにする
const localStoragePrefix = "nes-go/"

// LocalStorage ... ブラウザの localStorage に設定と ROM の中身を置く（launcher.Storage の実装）。
// localStorage は文字列しか置けないので、中身は base64 にする
type LocalStorage struct {
	ls js.Value
}

// NewLocalStorage ... localStorage を使えなければ（プライベートブラウズの設定などで）エラーを返す
func NewLocalStorage() (launcher.Storage, error) {
	ls, err := call(func() js.Value { return js.Global().Get("localStorage") })
	if err != nil {
		return nil, fmt.Errorf("failed to get localStorage: %w", err)
	}
	if ls.IsNull() || ls.IsUndefined() {
		return nil, errors.New("failed to get localStorage, it is not available")
	}
	return &LocalStorage{ls: ls}, nil
}

// call ... JavaScript の例外（js.Error の panic）をエラーにして返す
func call(f func() js.Value) (v js.Value, err error) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(js.Error); ok {
				err = e
				return
			}
			panic(r)
		}
	}()
	return f(), nil
}

// ReadFile ...
func (s *LocalStorage) ReadFile(name string) ([]byte, error) {
	v, err := call(func() js.Value { return s.ls.Call("getItem", localStoragePrefix+name) })
	if err != nil {
		return nil, fmt.Errorf("failed to read localStorage; name: %v: %w", name, err)
	}
	if v.IsNull() {
		return nil, fmt.Errorf("failed to read localStorage; name: %v: %w", name, fs.ErrNotExist)
	}
	b, err := base64.StdEncoding.DecodeString(v.String())
	if err != nil {
		return nil, fmt.Errorf("failed to decode localStorage; name: %v: %w", name, err)
	}
	return b, nil
}

// WriteFile ... 入りきらないときは setItem の例外（QuotaExceededError）をエラーにして返す
func (s *LocalStorage) WriteFile(name string, data []byte) error {
	_, err := call(func() js.Value {
		return s.ls.Call("setItem", localStoragePrefix+name, base64.StdEncoding.EncodeToString(data))
	})
	if err != nil {
		return fmt.Errorf("failed to write localStorage; name: %v: %w", name, err)
	}
	return nil
}

// Remove ...
func (s *LocalStorage) Remove(name string) error {
	if _, err := call(func() js.Value { return s.ls.Call("removeItem", localStoragePrefix+name) }); err != nil {
		return fmt.Errorf("failed to remove localStorage; name: %v: %w", name, err)
	}
	return nil
}

// List ...
func (s *LocalStorage) List(prefix string) ([]string, error) {
	names := []string{}
	n := s.ls.Get("length").Int()
	for i := 0; i < n; i++ {
		k, err := call(func() js.Value { return s.ls.Call("key", i) })
		if err != nil {
			return nil, fmt.Errorf("failed to list localStorage: %w", err)
		}
		if k.IsNull() {
			continue
		}
		if name, ok := strings.CutPrefix(k.String(), localStoragePrefix); ok && strings.HasPrefix(name, prefix) {
			names = append(names, name)
		}
	}
	return names, nil
}

// FilePicker ... ページのファイルを選ぶ画面で選ばれたファイルを受け取る（FileSource の実装）。
// ページ（web/game.html）の JavaScript が、選ばれたファイルを nesgoReceiveFile(name, Uint8Array) で渡す
type FilePicker struct {
	mu    sync.Mutex
	files []launcher.File
}

// NewFilePicker ... ページから呼ぶ nesgoReceiveFile を登録する。1回だけ呼ぶ。
// cmd が Pick（BrowserOptions.PickFile）と FileSource の両方として使うので、具象型のポインタを返す
func NewFilePicker() *FilePicker {
	p := &FilePicker{}
	js.Global().Set("nesgoReceiveFile", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) < 2 {
			return nil
		}
		data := make([]byte, args[1].Get("length").Int())
		js.CopyBytesToGo(data, args[1])
		p.mu.Lock()
		p.files = append(p.files, launcher.File{Name: args[0].String(), Data: data})
		p.mu.Unlock()
		return nil
	}))
	return p
}

// Pick ... ext のファイルを選ぶ画面を出す（ページの nesgoPickFile を呼ぶ）。launcher.BrowserOptions の PickFile に渡す
func (p *FilePicker) Pick(ext string) {
	f := js.Global().Get("nesgoPickFile")
	if f.Type() != js.TypeFunction {
		return
	}
	f.Invoke(ext)
}

// TakeFiles ...
func (p *FilePicker) TakeFiles() []launcher.File {
	p.mu.Lock()
	defer p.mu.Unlock()
	files := p.files
	p.files = nil
	return files
}

// SaveFile ... data を name のファイルとしてダウンロードさせる（ページの nesgoSaveFile を呼ぶ）。launcher.BrowserOptions の SaveFile に渡す。
// ページに nesgoSaveFile が無い（古いページが残っている）ときと、JavaScript の例外はエラーにして返す
func SaveFile(name string, data []byte) error {
	f := js.Global().Get("nesgoSaveFile")
	if f.Type() != js.TypeFunction {
		return errors.New("failed to save file, page does not support download; reload the page")
	}
	if _, err := call(func() js.Value {
		a := js.Global().Get("Uint8Array").New(len(data))
		js.CopyBytesToJS(a, data)
		return f.Invoke(name, a)
	}); err != nil {
		return fmt.Errorf("failed to save file; name: %v: %w", name, err)
	}
	return nil
}

// IsTouchDevice ... 主な入力が指（タッチパネル）の端末か。CSS の pointer: coarse で見分ける
func IsTouchDevice() bool {
	v, err := call(func() js.Value { return js.Global().Call("matchMedia", "(pointer: coarse)") })
	if err != nil || !v.Truthy() {
		return false
	}
	return v.Get("matches").Truthy()
}
