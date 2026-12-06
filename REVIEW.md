# レビューの指示

nes-go（Go で書いた NES エミュレータ）の変更をレビューするときの観点。実装者の自己レビュー（`/self-review` スキルとそのエージェント）は、このファイルを読んで観点にする。自己レビューの進め方は docs/development/review.md にある。

## 重要度

- **必ず直す**：エミュレーションの誤り（実機と違う振る舞い）、nestest 照合テスト（test/it/cpu_test.go）を壊す変更、`domain.Recorder` の出力形式の変更、レイヤー間の依存ルールの破り方（docs/development/architecture.md）、振る舞いを変えたのにテストが無い
- **直したほうがよい**：docs/development/ のルールから外れた書き方、ドキュメントの更新漏れ
- **気になる点**：命名や書き方の好み。1回のレビューで5件まで

## 報告しないもの

- CI と `make check` が検出するもの：フォーマット（gofmt）、go vet、golangci-lint の指摘（import の向きを決める depguard、`fmt.Errorf`・標準の `log` などを禁じる forbidigo、staticcheck など）、モックの作り直し忘れ、`go.mod` / `go.sum` の整理
- 変更していない行にある既存の違反。導入前からある違反の一覧は docs/development/roadmap.md の「ツールで見つかっている既存の違反」にある
- 生成されたファイル：pkg/mock_domain/ 配下
- テスト用 ROM（test/roms/ 配下のバイナリと nestest.log）

## ルールの観点

docs/development/ のルールに沿っているかを見る。

- エラー：下位のエラーを `xerrors.Errorf(": %w", err)` で包んで返しているか。新しいエラーのメッセージは英語で `failed to <動詞>, <理由>; <名前>: <値>` の形か（docs/development/coding-rules.md）
- CPU 命令：命令を足したとき、4か所（pkg/domain/consts.go の `Mnemonic` と `OpcodeProps`、pkg/impl/instruction/ の命令ファイル、instruction.go の `Factory.Make`）がそろっているか。`Execute` で `recorder` の `Mnemonic`・`Documented`・`AddressingMode`・`Data` を設定しているか
- PPU：修正を使われていない pkg/impl/ppu.go ではなく ppu2.go に入れているか
- 置き場所：pkg/domain に実装の詳細や ebiten への依存を入れていないか。pkg/impl/component に impl の外で使うものを入れていないか（docs/development/architecture.md）
- テスト：振る舞いを変える変更にテストがあるか。単体テストはテーブル駆動で、ケース名が英語の `when <条件>, <期待する結果>` の形か（docs/development/testing.md）
- ドキュメント：ルール・構成・コマンドを変えたのに、docs/development/、CLAUDE.md、このファイルが古いままになっていないか

## NES の仕様の観点

実機の振る舞いと合っているかを見る。仕様の根拠は NESdev Wiki（https://www.nesdev.org/wiki/）などで確かめ、指摘には根拠の URL を添える。

- CPU：フラグ（N・V・Z・C）の更新、サイクル数（ページをまたぐとき・分岐が成立したときの追加）、6502 のバグの再現（`JMP ($xxFF)` のページ境界など）、スタックの扱い、割り込み（NMI・IRQ・BRK）
- CPU 命令の変更は、test/roms/cpu-test/nestest.log の該当する命令の行と照らし合わせる
- メモリマップ：ミラーリングのアドレス計算、範囲外アクセス
- PPU：レジスタ（`$2000`〜`$2007`）の読み書きの副作用、PPUADDR の 14 ビットマスク、内部レジスタ v / t / x / w の更新タイミング、スキャンライン・ドットのタイミング、NMI の発生条件
- 既知の課題（docs/development/roadmap.md）：直したなら roadmap.md を更新したか、悪化させていないか

## 指摘の書き方

- 指摘ごとに、重要度・場所（`ファイル:行`）・内容（何が問題か、どう直すとよいか）を書く
- 振る舞いについての指摘は、名前からの推測ではなくコードの `ファイル:行` を根拠にする。推測で指摘するときは「推測」と明記する
