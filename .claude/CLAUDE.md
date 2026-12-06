- 日本語で回答してください。

## プロジェクト概要

nes-go は Go で書かれた NES（ファミコン）エミュレータ。現在の目標は **スーパーマリオブラザーズがプレイできること**。
進め方と既知の課題は [docs/development/roadmap.md](../docs/development/roadmap.md) を参照する。

## CLAUDE.md の方針

- このファイルはできるだけシンプルに保つ
- 詳細なルールは `docs/development/` に置き、ここからリンクする
- 特定のファイルを編集するときだけ必要なルールは `.claude/rules/` に置く（`paths` に一致するファイルを扱うときに読み込まれる）

## 参照するドキュメント

| 内容 | ドキュメント |
|---|---|
| よく使うコマンド・開発ルールを強制するツール・CI・ブランチとコミット | [docs/development/contributing.md](../docs/development/contributing.md) |
| パッケージ構成・依存方向・実行フロー | [docs/development/architecture.md](../docs/development/architecture.md) |
| コーディング規約（エラー・ログ・命名・CPU 命令の追加） | [docs/development/coding-rules.md](../docs/development/coding-rules.md) |
| テストの書き方（テーブル駆動・gomock・nestest 照合） | [docs/development/testing.md](../docs/development/testing.md) |
| 自己レビューと PR を出すときのルール | [docs/development/review.md](../docs/development/review.md) |
| レビューの観点（重要度・報告しないもの・規約・テスト・ドキュメント・NES の仕様） | [REVIEW.md](../REVIEW.md) |
| 状態のファイル（ステートセーブ）の形式 | [docs/development/state-format.md](../docs/development/state-format.md) |
| 現在の方針・既知の課題 | [docs/development/roadmap.md](../docs/development/roadmap.md) |
| テスト用 ROM | [docs/ROMS.md](../docs/ROMS.md) |
| NES の仕様の要約（CPU・PPU・APU・メモリマップ・iNES/マッパー0・コントローラ） | [docs/spec/README.md](../docs/spec/README.md) |

## 守ること

- 市販ゲームの ROM（スーパーマリオなど）はリポジトリに入れない。テストやドキュメントにも中身を貼らない
- nestest 照合テスト（`test/it/cpu_test.go`）が通らなくなる変更はしない。`domain.Recorder` の出力形式はこのテストの前提なので変えない
- エミュレーションの振る舞いを実装・修正するときは、[docs/spec/](../docs/spec/README.md) の仕様要約に従う。対象のコードを開くと `.claude/rules/spec-*.md` が読むべき要約を示す。要約に無いことは NESdev Wiki で確かめ、記憶だけで実装しない
- `.go` を変更したら、コミット前に `make check` と `make test` を通す（[contributing.md](../docs/development/contributing.md)）。レイヤー間の依存ルールや使ってはいけない関数は golangci-lint で検査している
- master に直接コミットしない（フックで止まる）。作業ブランチを切って PR を出す
- PR はドラフトで作り、自己レビューして指摘に対応し、PR作成者向けチェックリストをすべてチェックしてからドラフトを解除する（[review.md](../docs/development/review.md)）。チェックが残ったまま解除すると CI（pr-checklist）が失敗する

## レビュー

- 変更をレビューするとき（`/code-review` を含む）は、[REVIEW.md](../REVIEW.md) の観点・重要度・報告しないものに従う
- 「自己レビューして」と頼まれたら、`make check`・`make test` を実行したうえで、`/code-review` と `nes-spec-reviewer`・`coding-rule-reviewer`・`test-reviewer`・`doc-sync-reviewer` の4つのエージェントを同時に動かし、指摘をまとめて報告する（[review.md](../docs/development/review.md#自己レビューの手順)）

## GitHub の Issue と PR

- Issue・PR・コメントの本文は日本語で書く
- 作成後に、レイアウト崩れなどの不備がないか確認する
