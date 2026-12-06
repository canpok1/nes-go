# ROMS

テスト用のROMを`test/roms`に同梱しています。

* hello-world
    * `Hello World!`を表示する
    * 入手先: [NES研究室](http://hp.vector.co.jp/authors/VA042397/nes/sample.html)

その他のROMは、asmファイルからコンパイルすること

## 最初のステージのクリア

市販ゲームの ROM はリポジトリに入れません。手元に用意したマッパー0の ROM（PRG-ROM 32KB・CHR-ROM 8KB）で、最初のステージをクリアできるかを次の方法で確かめます。

* 入力スクリプト: `test/scripts/mapper0-stage1-clear.txt`（ボタンを押すタイミングだけを書いたもので、ROM の中身は含みません）
* テスト: ROM のパスを環境変数 `NES_GO_STAGE_CLEAR_ROM` に入れて実行します。未設定なら飛ばします

```bash
NES_GO_STAGE_CLEAR_ROM=<ROMファイルのパス> go test ./test/it/ -run TestStageClear -v
```

* 画面で確かめるときは `cmd/nes-headless` で PNG を保存します（ゴールは 1830 フレーム前後、次のステージの開始画面は 2600 フレーム前後）

```bash
go run ./cmd/nes-headless -input test/scripts/mapper0-stage1-clear.txt -shots 1830,2600 -out /tmp/shots <ROMファイルのパス>
```

## asmファイルからの作成方法

nesasmでコンパイルすれば作れます。

詳しくは[ｷﾞｺ猫でもわかるファミコンプログラミング](https://github.com/thentenaar/nesasm)を参照。

ただしダウンロードできるnesasmはWindows用なので、Macの場合などは[ここ](https://github.com/thentenaar/nesasm)のソースコードからビルドすればOK。
sourceディレクトリ直下でmakeすればビルドできます。