# ROMS

テスト用のROMを`test/roms`に同梱しています。

* hello-world
    * `Hello World!`を表示する
    * 入手先: [NES研究室](http://hp.vector.co.jp/authors/VA042397/nes/sample.html)

* input-test
    * コントローラ1の 8 ボタンを NMI ごとに読み、RAM（`$0010`〜`$0012`）と画面に出す自作 ROM
    * このリポジトリ用に書いた自作 ROM なので、配布条件の問題は無い
    * ソースは `test/roms/input-test/input.s`。ビルドには cc65 が要る（手順は同じディレクトリの README）

* accuracycoin
    * NES の精度テストを 147 項目まとめた ROM。START を押すと全項目を実行し、結果を RAM（`$0400`〜`$04FF`）と画面に出す
    * 入手先: [100thCoin/AccuracyCoin](https://github.com/100thCoin/AccuracyCoin)（MIT ライセンス。コミットとハッシュは `test/roms/accuracycoin/README.md`）

その他のROMは、asmファイルからコンパイルすること。他の人が作った ROM は、配布条件（ライセンス）が明記されたものだけを同梱する（[testing.md](./development/testing.md#テスト用-rom)）

## 市販ゲームの ROM での動作確認

市販ゲームの ROM はリポジトリに入れません。それを前提にした入力スクリプトやテストも、clone しただけでは動かせないのでリポジトリに置きません。手元の ROM で確かめるときは、入力スクリプトを手元に用意して `cmd/nes-headless` で動かします（使い方は [contributing.md](./development/contributing.md#実-rom-での動作確認ヘッドレス)）。

```bash
go run ./cmd/nes-headless -input <手元の入力スクリプト> -shot-every 60 -out /tmp/shots <ROMファイルのパス>
# 画面と音の入った MP4 で見るとき（ffmpeg が必要）
go run ./cmd/nes-headless -input <手元の入力スクリプト> -video /tmp/play.mp4 <ROMファイルのパス>
```

## asmファイルからの作成方法

nesasmでコンパイルすれば作れます。

詳しくは[ｷﾞｺ猫でもわかるファミコンプログラミング](https://github.com/thentenaar/nesasm)を参照。

ただしダウンロードできるnesasmはWindows用なので、Macの場合などは[ここ](https://github.com/thentenaar/nesasm)のソースコードからビルドすればOK。
sourceディレクトリ直下でmakeすればビルドできます。