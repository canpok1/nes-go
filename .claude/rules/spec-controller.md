---
paths:
  - "pkg/frontend/pad*.go"
  - "pkg/frontend/touch*.go"
  - "pkg/domain/pad*.go"
  - "pkg/headless/script*.go"
  - "pkg/headless/playback*.go"
  - "test/roms/input-test/*.s"
---

# コントローラを触るときに読む仕様

コントローラ（`$4016` のストローブ、`$4016` / `$4017` の読み出し）を実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の NESdev Wiki を読んで確かめる。

**作業を始める前に、Read ツールで [docs/spec/controller.md](../../docs/spec/controller.md) を読む。** 一度読んでいれば読み直さなくてよい。
