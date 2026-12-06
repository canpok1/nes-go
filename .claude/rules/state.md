---
paths:
  - "pkg/impl/*.go"
  - "pkg/impl/component/*.go"
  - "pkg/domain/nes.go"
  - "pkg/domain/state.go"
  - "pkg/domain/rom.go"
---

# 部品の状態を変えるとき（ステートセーブ）

CPU・PPU・APU・Bus とその部品（`pkg/impl/component`）にフィールドを足したり意味を変えたりしたら、状態のファイルの保存・読み込みにもそろえる。
手順と形式は [docs/development/state-format.md](../../docs/development/state-format.md) の「状態を足すとき」。

- ROM の中身の読み方を変えたら、状態のファイルが ROM を見分けるハッシュ（`ROM.Hash`）も見直す
- 状態のファイルのキー名は形式そのもの。Go のフィールド名を変えても、キー名は変えない
- キーを足すだけなら `domain.StateFormatVersion` は上げない。キーの意味が変わるときだけ上げる
- 状態に入れないフィールド（つなぐ先・画面のバッファなど）は、`pkg/impl/state_test.go`・`pkg/impl/component/state_test.go` の `skip` に足す
