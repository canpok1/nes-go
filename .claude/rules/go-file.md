---
paths:
  - "**/*.go"
---

# Go ファイル編集ルール

## 編集前に読むもの

- [docs/development/coding-rules.md](../../docs/development/coding-rules.md)
- テストを書く・直すときは [docs/development/testing.md](../../docs/development/testing.md)

## 進め方

- バグ修正は、先にその不具合を再現するテストを書いて落ちることを確かめてから直す
- 機能追加も、テストで確かめられる単位（レジスタの更新、アドレス変換など）はテストを先に書く

## 編集後のチェック

`.go` を編集したら次を実行し、指摘があれば直してからコミットする。CI（`.github/workflows/test.yml`）と同じ内容。gofmt は編集のたびにフックで自動的にかかる。

- `make check`（gofmt・vet・golangci-lint・モック差分・go mod tidy 差分）
- `make test`

golangci-lint の depguard（レイヤー間の依存）や forbidigo（`fmt.Errorf`・標準の `log` など）の指摘は、`.golangci.yml` を緩めて黙らせず、コードを直す。ルールそのものを変えたいときは、ユーザーに確認したうえで docs/development/ と `.golangci.yml` をそろえて変える。

`pkg/domain/interfaces.go` または `pkg/domain/pad.go` の interface を変えたら `make mock` でモックを作り直す。

いまは導入前からある違反（モックが古い、`go.sum` が未整理）のため `make check-mock` と `make check-tidy` が失敗する（[roadmap.md](../../docs/development/roadmap.md#ツールで見つかっている既存の違反)）。その修正を頼まれていない作業では、この2つが作った差分をコミットに含めない。
