# コーディング規約

現行コードから読み取れる書き方をまとめたもの。既存コードに合わせることを優先する。コードから読み取れず推測で補ったものは「推測」と明記する。

## フォーマット・静的解析

- `gofmt` に従う（CI で `make check-fmt` を実行。`-s` の簡略化はかけない）
- `go vet ./...` を通す（CI で実行）
- golangci-lint を通す（CI で `make lint`。設定は `.golangci.yml`）。有効な linter は [contributing.md](./contributing.md#開発ルールを強制するツール)
- Claude Code で `.go` を編集すると、フックで自動的に gofmt がかかる

## エラー処理

エラーは標準の `errors` / `fmt.Errorf` で作り、呼び出し元へ返すたびに包む（`golang.org/x/xerrors` は Go 1.13 以降標準に取り込まれたため置き換えた。golangci-lint の depguard で import を禁止している）。

```go
// 新しいエラー：何に失敗したか + 理由 + 関係する値
err = fmt.Errorf("failed to make address, AddressingMode is not supported; mode: %#v", b.ocp.AddressingMode)

// 下位のエラーを返すとき：既存のコードはメッセージを足さず ": %w" で包んでいる
if err != nil {
	return fmt.Errorf(": %w", err)
}
```

- `": %w"` で包む書き方は `xerrors` 時代のもの。`xerrors` は包んだ位置のフレーム情報を持ち、`NES.Run` がエラー時に `log.Warn("%+v", err)` で呼び出し経路を表示していた。標準の `fmt.Errorf` はフレーム情報を持たないので、いまの `%+v` はメッセージをつないだ1行（`: : failed to ...`）になる
- 新しく包むときは、どこで失敗したか分かるよう `fmt.Errorf("failed to fetch: %w", err)` のように文脈を足してよい
- メッセージは英語の小文字始まりで、`failed to <動詞>, <理由>; <名前>: <値>` の形が多い
- 固定のメッセージには `errors.New` を使っている（`pkg/domain/rom.go`）
- 起動時の致命的なエラー（ROM パスが無いなど）は `cmd` で `panic(fmt.Errorf(...))` している

## ログ

`pkg/log` を使う。標準の `log` や `fmt.Println` を直接使わない（forbidigo で禁止。`pkg/log` の中だけは例外）。

| 関数 | 使いどころ（現行コードでの使われ方） |
|---|---|
| `log.Trace` | 命令の開始・終了など、1命令ごとに出る細かい情報 |
| `log.Debug` | 実行ログ（`Recorder.String()`）など、デバッグ時に見る情報 |
| `log.Info` | 起動時の ROM パス、処理の終了など |
| `log.Warn` | エラー発生時 |
| `log.Fatal` | 定義はあるが、現行コードでは使われていない |

- 引数は printf 形式（`log.Trace("begin[%#x][%v][%v][%#v] ...", pc, mne, mode, op)`）
- 1命令ごとに呼ばれる場所のログや、引数を作るのが重いログ（`Recorder.String()` など）は `if log.IsEnabled(log.LevelTrace) { ... }` で囲む。ログを出さないときも引数の評価と書式化が走り、エミュレータが遅くなるため
- レベル・レベル表示・タイムスタンプの有無は `log.SetLogLevel` などで切り替える。`cmd/*/main.go` 冒頭の定数で設定している

## 命名・コメント

- エクスポートする識別子には `// 名前 ...` のコメントを付ける（315箇所）。中身の説明が無くても、この形でよい。説明を書くときは日本語でよい
- 定数で表すもの（ニーモニック、アドレッシングモード、ボタン）は `pkg/domain/consts.go` などに型付き定数で置く（`type Mnemonic string`、`type AddressingMode string`）
- アドレスは `uint16` ではなく `domain.Address` 型で扱う
- コンストラクタは `NewXxx`。`pkg/impl` と `pkg/frontend` のコンストラクタは domain の interface を返し、`pkg/impl/component` のものは具象型のポインタを返す（[architecture.md](./architecture.md)）。domain の interface の実装ではない `frontend.NewApp`（ウィンドウ）・`frontend.NewFilePicker`（ブラウザのファイル選択。`Pick` と `FileSource` の両方として使う）・`launcher.New`・`launcher.NewMemoryStorage` は具象型のポインタを返す。`frontend.NewLocalStorage` は `launcher.Storage` を返す。`mcpserver.New` は SDK の `*mcp.Server` を返す
- `cmd/*/main.go` の設定定数は `LOGLEVEL`・`FIRST_PC` のような大文字スネークケースになっている。（推測）Go の慣習からは外れるが、既存に合わせる
- コード中の説明コメントは日本語で書かれている（例: `// Pフラグのビット4,5は異なっててよいため、ビット4,5だけ0にして比較`）

## 戻り値

- 処理の途中で何度もエラーを返す関数は、名前付き戻り値 `(cycle int, err error)` にし、`defer` で終了時のログを出す形を使っている（CPU 命令の `Execute`）
- それ以外の関数は通常の戻り値を使っている

## CPU 命令の追加・変更

命令は `pkg/impl/instruction/` に **1ニーモニック1ファイル**（ファイル名はニーモニックの小文字、例: `adc.go`）で置く（コミット「リファクタ：命令ごとにファイルを分割」）。非公式命令（LAX・SAX・DCP・ISC・SLO・RLA・SRE・RRA・ANC・ALR・ARR・XAA・AXS・LAS・AHX・SHX・SHY・TAS・STP）も同じ形で置いている。AHX・SHX・SHY・TAS の書き込みは `instruction.go` の `storeANDedWithHigh` を共有する。非公式命令の単体テストは `pkg/impl/instruction/unofficial_test.go`（Bus は gomock）。

追加するときは次の4か所をそろえる。

1. `pkg/domain/consts.go` の `Mnemonic` 定数（新しいニーモニックのとき）
2. `pkg/domain/consts.go` の `OpcodeProps`：オペコード → `OpcodeProp{ニーモニック, アドレッシングモード, 基本サイクル数, 公式命令か}`
3. `pkg/impl/instruction/<ニーモニック>.go`：`BaseInstruction` を埋め込んだ構造体と `Execute`
4. `pkg/impl/instruction/instruction.go` の `Factory.Make` の `switch` に1行追加

`Execute` の書き方は既存の命令（例: `adc.go`・`lda.go`）に合わせる。

```go
// ADC ...
type ADC struct {
	BaseInstruction
}

// Execute ...
func (c *ADC) Execute(op []byte) (cycle int, err error) {
	mne := c.ocp.Mnemonic
	mode := c.ocp.AddressingMode
	cycle = c.ocp.Cycle

	if log.IsEnabled(log.LevelTrace) {
		log.Trace("begin[%#x][%v][%v][%#v] ...", c.registers.PC, mne, mode, op)
	}

	c.recorder.Mnemonic = mne
	c.recorder.Documented = c.ocp.Documented
	c.recorder.AddressingMode = mode

	defer func() {
		if err != nil {
			log.Warn("end[%v][%v][%#v] => %v", mne, mode, op, err)
		} else if log.IsEnabled(log.LevelTrace) {
			log.Trace("end[%v][%v][%#v] => completed", mne, mode, op)
		}
	}()

	// アドレスは c.makeAddress(op) で求める。ページをまたいだかも返る
	// メモリは c.bus.ReadByCPU / WriteByCPU で読み書きする
	// 読み書きした値は c.recorder.Data に入れる（nestest の実行ログに出る）
	// フラグは c.registers.P.UpdateN / UpdateZ / UpdateC などで更新する
	return
}
```

- サイクル数は `OpcodeProps` の基本値から始め、ページをまたいだとき・分岐したときの追加分を `Execute` の中で足す（`lda.go` は `IndexedAbsoluteX` / `IndexedAbsoluteY` / `IndirectIndexed` でページをまたぐと `cycle++`）
- `Factory.Make` に無いニーモニックは `BaseInstruction.Execute` に落ち、エラーになる
- オペランドは `BaseInstruction.FetchAsOperand` がアドレッシングモードに応じて読み、`op` として渡される。スタック操作は `c.pushStack` / `c.popStack` を使う（CPU から渡される関数）

## PPU

- PPU は `pkg/impl/ppu2.go`（`NewPPU2`）。1ドットずつ進め（`run1Cycle`）、ドットとスキャンラインに応じて BG のタイル取得・ドットの出力・スプライト評価・フラグの更新をする
- PPU の内部状態は `pkg/impl/component/` の部品に持たせている。レジスタと内部レジスタ v / t / x / w は `ppuregisters.go`、BG のシフトレジスタは `backgroundcontroller.go`、OAM と次のラインのスプライトは `spritecontroller.go`
- PPUSCROLL・PPUADDR・PPUDATA のアドレスは内部レジスタ v / t / x / w だけで持つ。別にアドレスを持たない（[docs/spec/ppu.md](../spec/ppu.md#ppuaddr2006と-ppudata2007)）
- PPU のメモリ（パターンテーブル・ネームテーブル・パレット）は `Bus.ReadByPPU` / `WriteByPPU` を通して読み書きする。ミラーリング（iNES ヘッダの flags 6）と 14 ビットのマスクは Bus が受け持つ
