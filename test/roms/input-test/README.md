# 入力テスト ROM

コントローラ1の入力を確かめるための自作 ROM（マッパー0、PRG-ROM 16KB・CHR-ROM 8KB）。`test/it/input_test.go` が使う。

- NMI ごとに `$4016` から 8 ボタンを読み、RAM に書く
  - `$0010`: 直近の NMI で読んだボタン（bit 7 から A B SELECT START UP DOWN LEFT RIGHT）
  - `$0011`: これまでに一度でも押されたボタン
  - `$0012`: NMI の回数
- 画面には 8 ボタンぶんの枠を並べ、押している間だけ塗りつぶす（左から A B SELECT START UP DOWN LEFT RIGHT）

## ビルド

ソース（`input.s`）とメモリ配置（`nrom.cfg`）から、cc65 の ca65 / ld65 で作る。ビルド済みの `input.nes` もコミットしているので、テストを動かすだけなら cc65 は要らない。

```bash
make roms        # input.nes を作り直す
make check-roms  # 作り直した結果がコミット済みの input.nes と一致するか確かめる（CI でも実行する）
```

ソースを変えたら `make roms` の結果もコミットする。
