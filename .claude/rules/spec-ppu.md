---
paths:
  - "pkg/impl/ppu*.go"
  - "pkg/frontend/renderer*.go"
  - "pkg/impl/component/ppu*.go"
  - "pkg/impl/component/backgroundcontroller*.go"
  - "pkg/impl/component/spritecontroller*.go"
  - "pkg/impl/component/shiftregister*.go"
  - "pkg/domain/vram*.go"
  - "pkg/domain/palette*.go"
  - "pkg/domain/sprite*.go"
  - "pkg/domain/tile*.go"
  - "pkg/domain/screen*.go"
  - "pkg/domain/nes.go"
---

# PPU を触るときに読む仕様

PPU（レジスタ `$2000`〜`$2007`、内部レジスタ v / t / x / w、スクロール、フレームのタイミング、描画、スプライト、スプライト0ヒット、パレット）を実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の NESdev Wiki を読んで確かめる。

**作業を始める前に、Read ツールで [docs/spec/ppu.md](../../docs/spec/ppu.md) を読む。** 一度読んでいれば読み直さなくてよい。

- PPU のアドレス空間（ネームテーブル・パレットのミラー）は [docs/spec/memory-map.md](../../docs/spec/memory-map.md#ppu-のアドレス空間) と [docs/spec/cartridge.md](../../docs/spec/cartridge.md#ネームテーブルのミラーリング) にある
