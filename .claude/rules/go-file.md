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

`.go` を編集したら次を実行し、指摘があれば直してからコミットする。CI（`.github/workflows/test.yml`）と同じ内容。

- `gofmt -l .` → 出力があれば `gofmt -w .` で修正
- `go vet ./...`
- `go test ./...`（Linux では `xvfb-run -a go test ./...`）

`pkg/domain/interfaces.go` または `pkg/domain/pad.go` の interface を変えたら、`pkg/mock_domain/` のモックも作り直す（手順は testing.md）。
