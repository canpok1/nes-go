# テストの書き方

現行のテストから読み取れる書き方をまとめたもの。推測で補ったものは「推測」と明記する。

## テストの種類と置き場所

| 種類 | 置き場所 | 例 |
|---|---|---|
| 単体テスト | 対象と同じディレクトリに `<対象>_test.go` | `pkg/domain/rom_test.go`、`pkg/impl/component/cpuregisters_test.go` |
| 結合テスト | `test/it/` | `test/it/cpu_test.go`（nestest の実行ログ照合）、`test/it/input_test.go`（入力スクリプトで押したボタンが自作の入力テスト ROM から読めるか）、`test/it/accuracycoin_test.go`（精度テスト ROM の AccuracyCoin の項目ごとの結果）、`test/it/nes_test.go`（`NES.Run1Cycle` が CPU・PPU・APU を進める順序、フレームを描いたところで返り次の呼び出しでパッドを読むこと。`pkg/domain` からはモックを使えないため、ここに置く）、`test/it/launcher_test.go`（`pkg/launcher` が本物の NES を動かし、メニューを開くと一時停止するか。入力スクリプトを電源投入から再生し、終わると手の操作に戻るか。一時停止中に状態を保存し、読み込めるか）、`test/it/remote_test.go`（外から（MCP から）押したボタンが本物の NES から入力テスト ROM に読まれ、画面を取り出せるか）、`test/it/state_test.go`（状態を保存して読み込むと、同じ入力でフレームごとの画面と RAM が一致するか。壊れたファイル・別の ROM のファイルを断るか。無いキーを電源投入時の値にし、知らないキーを無視するか） |

テストのパッケージ名は2通りある。

- `pkg/domain` は同じパッケージ（`package domain`）。非公開関数の `parseINESHeader` を直接テストしている
- `pkg/impl/component` は外部テストパッケージ（`package component_test`）。公開 API だけを使う

（推測）非公開関数を直接確かめたいときは同じパッケージ、そうでなければ `_test` パッケージ、という使い分けと読める。新しく書くときは、同じディレクトリの既存テストに合わせる。

## 単体テストはテーブル駆動で書く

既存の単体テストはすべてこの形。

```go
func TestCPUStatusRegisterUpdateN(t *testing.T) {
	tests := []struct {
		name string
		ans  byte
		want bool
	}{
		{
			name: "When ans is 0x80, Negative is true",
			ans:  0x80,
			want: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			r := component.NewCPUStatusRegister()
			r.UpdateN(test.ans)
			got := r.Negative
			if got != test.want {
				t.Errorf("wrong parameter\nwant:%v\ngot :%v", test.want, got)
			}
		})
	}
}
```

- ケースの `name` は英語で `when <条件>, <期待する結果>` の形（例: `"when rom is too short, return error"`）
- 失敗メッセージは `wrong ...` のあとに改行区切りで `got` と `want` を並べる
- 構造体の比較は `reflect.DeepEqual`、値の表示は `%#v`
- エラーを期待するケースは、期待するエラーを作る関数（`makeWantErr func() error`）をケースに持たせ、`err.Error()` の文字列を比べている（`rom_test.go`）
- テスト用 ROM を読むときは、テストファイルからの相対パスで `test/roms/` を指す（`"../../test/roms/hello-world/hello-world.nes"`）

## 既知のバグを含む現状の振る舞いを固定するテスト

リファクタやライブラリ更新で振る舞いが変わっていないことを確かめるため、実機と違う振る舞い（[roadmap.md](./roadmap.md#既知の課題) の既知の課題）も、いまの振る舞いのまま期待値にしているテストがある。

- そのケースには、ケース名に `(known bug)` を付けるか、直前に `// 現状の振る舞い（実機と異なる）: ...` のコメントで実機ではどうなるかを書く
- panic する振る舞いは `recover` で受けて「panic すること」を期待値にする
- バグを直すときは、そのケースの期待値を実機の振る舞いに書き換え、修正前に落ちることを確かめてから直す

## モック（go.uber.org/mock）

- `go.uber.org/mock` v0.6.0 を使っている（`go.mod`）。開発が止まった `github.com/golang/mock` の後継で、golangci-lint の depguard で旧版の import を禁止している
- モックは `pkg/mock_domain/` にあり、MockGen で `pkg/domain` の interface から生成したもの。手で編集しない
- `test/it/cpu_test.go`（`Renderer` と `Pad`）、`pkg/impl/bus_test.go`（`PPU` と `Pad`）、`pkg/impl/apu_test.go`（`Bus`）、`test/it/nes_test.go`（`CPU`・`PPU`・`APU`・`Bus`・`AudioSink`）で使っている
- `gomock.NewController(t)` に `*testing.T` を渡すと、テストの終わりに期待した呼び出しを自動で確かめる（`ctrl.Finish()` は要らない）

```go
ctrl := gomock.NewController(t)

mRenderer := mock_domain.NewMockRenderer(ctrl)
mRenderer.EXPECT().Run().AnyTimes()
```

### モックの作り直し

`make mock` でモックを作り直す。

```bash
make mock
```

中身は次の2行（`go run go.uber.org/mock/mockgen@v0.6.0` で実行するので、mockgen のインストールは要らない）。

```bash
mockgen -source=pkg/domain/interfaces.go -destination=pkg/mock_domain/mocks.go -package=mock_domain
mockgen -source=pkg/domain/pad.go        -destination=pkg/mock_domain/pad.go   -package=mock_domain
```

`pkg/domain/interfaces.go` か `pkg/domain/pad.go` の interface を変えたら、`make mock` で作り直してコミットに含める。作り直し忘れは `make check-mock`（CI でも実行）で分かる。

## nestest 照合テスト（`test/it/cpu_test.go`）

CPU の正しさは、nestest.nes を実行した結果を、実機相当のエミュレータが出した `test/roms/cpu-test/nestest.log` と1行ずつ比べて確かめている（約9000行）。

- `impl.NewCPU(&firstPC)` で PC を `$C000` から始める（nestest の自動テストモード）
- `nes.Run1Cycle()` を1回呼ぶごとに1命令進み、`recorder.String()` を nestest.log の対応する行と比べる
- 比べ方
  - 0〜64 文字目（PC・オペランド・逆アセンブル・A/X/Y）は完全一致
  - P レジスタ（65〜66 文字目）はビット4・5（B フラグ相当）を無視して比べる（`& 0xCF`）
  - 67 文字目以降（SP・PPU の dot / scanline・CYC）は完全一致
- 最初に不一致になった行でテストを止め、行番号と got / want の全文を出す

このテストがあるので、次を守る。

- CPU 命令・Bus・PPU のタイミングを変えたら、必ずこのテストを通す
- `domain.Recorder` の出力形式（桁位置）を変えない
- 各命令の `Execute` で `recorder` の各フィールドを正しく設定する（設定漏れは逆アセンブル列の不一致として出る）

ログレベルが `LevelDebug` で、`Run1Cycle` が1命令ごとに実行ログを出すため、`go test -v` だと出力が非常に多い。

## テスト用 ROM

- `test/roms/hello-world/`（`Hello World!` を表示）、`test/roms/cpu-test/`（nestest）、`test/roms/input-test/`（自作の入力テスト ROM）、`test/roms/accuracycoin/`（AccuracyCoin、MIT）がある。入手先は [docs/ROMS.md](../ROMS.md)
- `.gitignore` に `test/roms/` が入っているが、上の4つは追跡されている。新しいテスト用 ROM を足すときは `git add -f` が要る
- 自作のテスト ROM は ca65 のソースとビルド済みの `.nes` を両方コミットする（clone しただけでテストが動くように）。ソースを変えたら `make roms` で作り直し、CI の `make check-roms` が一致を確かめる
- 他の人が作ったテスト ROM は、配布条件（ライセンス）が明記されているものだけを入れ、ライセンスの文書と入手先（コミット・ハッシュ）を同じディレクトリに置く
- AccuracyCoin のテストは、不合格の項目も含めて今の結果を `test/roms/accuracycoin/expected.tsv` に固定している。エミュレータを直して結果が変わったら `go test ./test/it/ -run TestAccuracyCoin -update-accuracycoin` で書き直し、差分（合格が増えた・落ちた項目）を PR に書く。実行に十数秒かかる
- 実 ROM を動かす結合テストは `pkg/headless` の Renderer と ScriptPad を使い、入力スクリプトでボタンを押す（例: `test/it/input_test.go`）。f フレーム目を描いた直後にパッドがスクリプトの f-1 フレーム目（0 始まり）へ進むので、NMI で読んだボタンが RAM に見えるのは f+1 フレーム目
- 配布条件が明確な自作・テスト用 ROM だけを入れる。市販ゲームの ROM は入れない
- **テストに必要なものはすべてリポジトリに置く。** clone しただけで `make test` が通り、何も skip されないようにする。リポジトリに無いファイル（市販ゲームの ROM など）や環境変数を前提にしたテストは書かない。手元の ROM での確認は `cmd/nes-headless` で行う（[docs/ROMS.md](../ROMS.md#市販ゲームの-rom-での動作確認)）

## Linux での実行

ebiten を使う `pkg/frontend` と `cmd` 以外（エミュレータ本体の `pkg/domain`・`pkg/impl` 配下、`pkg/headless`・`pkg/launcher`・`test/` など）は ebiten に依存しないので、画面が無くてもテストできる。GL / X11 の開発ライブラリも無い環境では `make test-core`（cgo なし）で実行する（[contributing.md](./contributing.md)）。
