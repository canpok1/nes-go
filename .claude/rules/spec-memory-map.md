---
paths:
  - "pkg/impl/bus*.go"
---

# バス（メモリマップ）を触るときに読む仕様

CPU・PPU のアドレス空間、ミラー、`$4000`〜`$4017` の I/O、OAMDMA を実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の NESdev Wiki を読んで確かめる。

**作業を始める前に、Read ツールで [docs/spec/memory-map.md](../../docs/spec/memory-map.md) を読む。** 一度読んでいれば読み直さなくてよい。

触るアドレスに応じて、次も読む。

- `$2000`〜`$3FFF`（PPU のレジスタ）、PPU のアドレス空間：[docs/spec/ppu.md](../../docs/spec/ppu.md)
- `$4000`〜`$4015`・`$4017` の書き込み（APU）：[docs/spec/apu.md](../../docs/spec/apu.md)
- `$4016`・`$4017` の読み出し（コントローラ）：[docs/spec/controller.md](../../docs/spec/controller.md)
- NMI の受け渡し（PPU → CPU）：[docs/spec/cpu.md](../../docs/spec/cpu.md#割り込み)、[docs/spec/ppu.md](../../docs/spec/ppu.md#vblank-と-nmi)
- `$6000`〜`$FFFF`（カートリッジ）、ネームテーブルのミラーリング：[docs/spec/cartridge.md](../../docs/spec/cartridge.md)
