# レビューの指示

nes-go（Go で書いた NES エミュレータ）の変更をレビューするときの観点。Claude Code の `/code-review` と、自己レビュー用のエージェント（.claude/agents/）がこのファイルを読む。`/code-review` はデフォルトブランチ（master）にマージされたこのファイルを読むので、変更はマージしてから効く。自己レビューの進め方は docs/development/review.md にある。

## 重要度

- **必ず直す**：エミュレーションの誤り（実機と違う振る舞い）、nestest 照合テスト（test/it/cpu_test.go）を壊す変更、`domain.Recorder` の出力形式の変更、レイヤー間の依存ルールの破り方（docs/development/architecture.md）、振る舞いを変えたのにテストが無い
- **直したほうがよい**：docs/development/ のルールから外れた書き方、テストの書き方の不備、ドキュメントの更新漏れ
- **気になる点**：命名や書き方の好み。1回のレビューで5件まで

## 報告しないもの

- CI と `make check` が検出するもの：フォーマット（gofmt）、go vet、golangci-lint の指摘（import の向きを決める depguard、`fmt.Errorf`・標準の `log` などを禁じる forbidigo、staticcheck など）、モックの作り直し忘れ、`go.mod` / `go.sum` の整理
- 変更していない行にある既存の違反。導入前からある違反の一覧は docs/development/roadmap.md の「ツールで見つかっている既存の違反」にある
- 生成されたファイル：pkg/mock_domain/ 配下
- テスト用 ROM（test/roms/ 配下のバイナリと nestest.log）

## コーディング規約の観点

coding-rule-reviewer エージェントが見る。根拠は docs/development/coding-rules.md と docs/development/architecture.md。

- エラー：下位のエラーを `xerrors.Errorf(": %w", err)` で包んで返しているか。新しいエラーのメッセージは英語で `failed to <動詞>, <理由>; <名前>: <値>` の形か
- CPU 命令：命令を足したとき、4か所（pkg/domain/consts.go の `Mnemonic` と `OpcodeProps`、pkg/impl/instruction/ の命令ファイル、instruction.go の `Factory.Make`）がそろっているか。`Execute` で `recorder` の `Mnemonic`・`Documented`・`AddressingMode`・`Data` を設定しているか。サイクル数の追加分（ページをまたぐとき・分岐するとき）を `Execute` で足しているか
- PPU：修正を使われていない pkg/impl/ppu.go ではなく ppu2.go に入れているか
- 置き場所：pkg/domain に実装の詳細を入れていないか。pkg/impl/component に impl の外で使うものを入れていないか。新しいパッケージの依存の向きが architecture.md と .golangci.yml の depguard にそろっているか
- 命名：エクスポートする識別子に `// 名前 ...` のコメントがあるか。アドレスを `domain.Address` で扱っているか。`pkg/impl` のコンストラクタが domain の interface を返しているか

## テストの観点

test-reviewer エージェントが見る。根拠は docs/development/testing.md。

- 振る舞いを変える変更（バグ修正・機能追加）に、それを確かめるテストがあるか。バグ修正なら、修正前に落ちるテストか
- 単体テストはテーブル駆動で、ケース名が英語の `when <条件>, <期待する結果>` の形か。失敗メッセージに got と want が出るか
- テストのパッケージ名が、同じディレクトリの既存テストとそろっているか
- nestest 照合テスト（test/it/cpu_test.go）の比べ方や `domain.Recorder` の出力形式を変えていないか

## ドキュメントの観点

doc-sync-reviewer エージェントが見る。

- パッケージ構成・依存の向き・コマンド・Makefile・CI・ルールを変えたのに、docs/development/、.claude/CLAUDE.md、README.md、このファイルが古いままになっていないか
- 既知の課題（docs/development/roadmap.md）を直したのに、roadmap.md に残っていないか
- ドキュメント同士で食い違いやリンク切れがないか
- コードのファイルを足した・移したのに、`.claude/rules/spec-*.md` の `paths` と docs/spec/README.md の表が古いままになっていないか
- docs/spec/ を変えたとき、docs/spec/README.md の「書き方のルール」（節ごとに出典の URL がある、実装の現状を書かない）に沿っているか

## NES の仕様の観点

`/code-review` がバグを探すときに見るほか、nes-spec-reviewer エージェントが見る。実機の振る舞いと合っているかを見る。

**根拠はまず docs/spec/ の仕様要約にする。** 変更したコードが要約の記述と食い違っていないかを確かめ、指摘には要約の該当箇所（`docs/spec/<ファイル>.md` の節）と、要約の「出典」にある NESdev Wiki の URL を添える。要約に書いていないことは NESdev Wiki（https://www.nesdev.org/wiki/）で確かめる。要約そのものが誤っていると判断したときは、コードではなく要約の修正を指摘する。

- CPU（docs/spec/cpu.md）：フラグ（N・V・Z・C）の更新、サイクル数（ページをまたぐとき・分岐が成立したときの追加）、6502 のバグの再現（`JMP ($xxFF)` のページ境界など）、スタックの扱い、割り込み（NMI はエッジ・IRQ はレベル、BRK と B フラグ）
- CPU 命令の変更は、test/roms/cpu-test/nestest.log の該当する命令の行と照らし合わせる
- メモリマップ（docs/spec/memory-map.md）：ミラーリングのアドレス計算、範囲外アクセス、`$4016` / `$4017` の読み書きの行き先、OAMDMA
- PPU（docs/spec/ppu.md）：レジスタ（`$2000`〜`$2007`）の読み書きの副作用、PPUADDR の 14 ビットマスク、PPUDATA の読み出しバッファ、内部レジスタ v / t / x / w の更新規則とタイミング、スキャンライン・ドットのタイミング、NMI の発生条件、スプライト0ヒットの条件、パレットのミラー
- カートリッジ（docs/spec/cartridge.md）：iNES ヘッダの各ビット、トレーナー、NROM の PRG-ROM の配置、ネームテーブルのミラーリング（水平・垂直の向き）
- コントローラ（docs/spec/controller.md）・APU（docs/spec/apu.md）：ストローブとボタンの順番、`$4015` の読み出しとフレーム IRQ
- テストの期待値が docs/spec/ の記述と食い違っていないか（誤った期待値のテストは、誤った振る舞いを固定してしまう）
- 既知の課題（docs/development/roadmap.md）：直したなら roadmap.md を更新したか、悪化させていないか

## 指摘の書き方

- 指摘ごとに、重要度・場所（`ファイル:行`）・内容（何が問題か、どう直すとよいか）を書く
- 振る舞いについての指摘は、名前からの推測ではなくコードの `ファイル:行` を根拠にする。推測で指摘するときは「推測」と明記する
