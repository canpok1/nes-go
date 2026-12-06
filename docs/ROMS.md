# ROMS

テスト用のROMを`test/roms`に同梱しています。

* hello-world
    * `Hello World!`を表示する
    * 入手先: [NES研究室](http://hp.vector.co.jp/authors/VA042397/nes/sample.html)

* input-test
    * コントローラ1の 8 ボタンを NMI ごとに読み、RAM（`$0010`〜`$0012`）と画面に出す自作 ROM
    * ソースは `test/roms/input-test/input.s`。ビルド方法は同じディレクトリの README

その他のROMは、asmファイルからコンパイルすること

## 市販ゲームの ROM での動作確認

市販ゲームの ROM はリポジトリに入れません。それを前提にした入力スクリプトやテストも、clone しただけでは動かせないのでリポジトリに置きません。手元の ROM で確かめるときは、入力スクリプトを手元に用意して `cmd/nes-headless` で動かします（使い方は [contributing.md](./development/contributing.md#実-rom-での動作確認ヘッドレス)）。

```bash
go run ./cmd/nes-headless -input <手元の入力スクリプト> -shot-every 60 -out /tmp/shots <ROMファイルのパス>
```

## asmファイルからの作成方法

nesasmでコンパイルすれば作れます。

詳しくは[ｷﾞｺ猫でもわかるファミコンプログラミング](https://github.com/thentenaar/nesasm)を参照。

ただしダウンロードできるnesasmはWindows用なので、Macの場合などは[ここ](https://github.com/thentenaar/nesasm)のソースコードからビルドすればOK。
sourceディレクトリ直下でmakeすればビルドできます。