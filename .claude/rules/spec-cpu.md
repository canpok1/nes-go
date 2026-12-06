---
paths:
  - "pkg/impl/cpu*.go"
  - "pkg/impl/instruction/**/*.go"
  - "pkg/impl/component/cpuregisters*.go"
  - "pkg/domain/consts.go"
  - "pkg/domain/nes.go"
  - "test/it/**/*.go"
---

# CPU を触るときに読む仕様

CPU（命令・フラグ・アドレッシングモード・サイクル数・割り込み）を実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の NESdev Wiki を読んで確かめる。

**作業を始める前に、Read ツールで [docs/spec/cpu.md](../../docs/spec/cpu.md) を読む。** 一度読んでいれば読み直さなくてよい。

- 割り込みの発生元（PPU の NMI、APU のフレーム IRQ）を触るときは [docs/spec/ppu.md](../../docs/spec/ppu.md#vblank-と-nmi) と [docs/spec/apu.md](../../docs/spec/apu.md#フレームカウンタ4017) も読む
- 命令の振る舞いを変えたら、`test/roms/cpu-test/nestest.log` の該当する命令の行と照らし合わせる
