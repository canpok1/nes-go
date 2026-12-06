# NES の仕様要約

nes-go を実装・レビューするときに参照する、NES（NTSC 版ファミコン）の仕様の要約。一次情報は [NESdev Wiki](https://www.nesdev.org/wiki/NES_reference_guide) で、各節の「出典」に元のページを書いてある。

この要約は「実装でまちがえやすい点」と「スーパーマリオブラザーズを動かすのに要る点」に絞っている。網羅はしていないので、ここに無いこと・ここの記述で判断がつかないことは出典のページを読む。

## コンポーネント別の要約

| ドキュメント | 内容 | 主に関係するコード |
|---|---|---|
| [cpu.md](./cpu.md) | CPU（2A03 の 6502 部分）：レジスタ、フラグ、アドレッシングモード、サイクル数、割り込み | `pkg/impl/cpu.go`、`pkg/impl/instruction/`、`pkg/impl/component/cpuregisters.go` |
| [ppu.md](./ppu.md) | PPU（2C02）：レジスタ `$2000`〜`$2007`、内部レジスタ v / t / x / w、スクロール、フレームのタイミング、描画、スプライト、スプライト0ヒット、パレット | `pkg/impl/ppu2.go`、`pkg/impl/component/` の PPU 関係、`pkg/domain/vram.go` |
| [apu.md](./apu.md) | APU：レジスタ `$4000`〜`$4017`、フレームカウンタ、長さカウンタ、矩形波・エンベロープ・スイープ・三角波・ノイズ・DMC・ミキサー | `pkg/impl/apu.go`、`pkg/impl/component/apu*.go`、`pkg/impl/bus.go`（`$4000`〜`$4017` の入口） |
| [memory-map.md](./memory-map.md) | CPU と PPU のアドレス空間、ミラー、割り込みベクタ、OAMDMA | `pkg/impl/bus.go` |
| [cartridge.md](./cartridge.md) | iNES ファイル形式、マッパー0（NROM）、ネームテーブルのミラーリング | `pkg/domain/rom.go` |
| [controller.md](./controller.md) | 標準コントローラ（`$4016` / `$4017`） | `pkg/frontend/pad.go`、`pkg/frontend/touch.go`、`pkg/domain/pad.go`、`pkg/headless/script.go`、`pkg/impl/bus.go` |

`pkg/impl/bus.go` はアドレスごとに複数の要約にまたがる。bus.go を開いたときは memory-map.md を読むよう指示され、そこから触るアドレスに応じた要約へ案内する（`.claude/rules/spec-memory-map.md`）。

## スーパーマリオブラザーズで特に効く点

スーパーマリオブラザーズ（NROM・PRG 32KB・CHR 8KB・垂直ミラーリング）が依存している仕様。ここをまちがえると起動しない・表示が崩れる。

- PPUADDR（`$2006`）とPPUDATA（`$2007`）のアドレスは 14 ビット（[ppu.md](./ppu.md#ppuaddr2006と-ppudata2007)）
- PPUDATA の読み出しは1回遅れのバッファを返す（[ppu.md](./ppu.md#ppuaddr2006と-ppudata2007)）
- スプライト0ヒットでステータスバーとスクロール面を分ける（[ppu.md](./ppu.md#スプライト0ヒット)）。フラグが立たないとゲームが先へ進まない
- 画面の途中で PPUSCROLL / PPUCTRL を書いて横スクロールを変える。v / t / x / w の更新規則とタイミングが要る（[ppu.md](./ppu.md#内部レジスタ-v--t--x--w)）
- ネームテーブルのミラーリングを iNES ヘッダの flags 6 から決める（[cartridge.md](./cartridge.md#ネームテーブルのミラーリング)）
- NMI（VBlank の開始）で毎フレームの処理を回す（[ppu.md](./ppu.md#vblank-と-nmi)、[cpu.md](./cpu.md#割り込み)）
- OAMDMA（`$4014`）でスプライトを毎フレーム転送する（[memory-map.md](./memory-map.md#oamdma4014)）
- コントローラの読み方（[controller.md](./controller.md)）
- 効果音と BGM に APU を使う。音が出なくてもゲームは進むが、`$4015` の読み出しやフレーム IRQ の扱いをまちがえると止まることがある（[apu.md](./apu.md)）

## 書き方のルール

この要約を足す・直すときは次に従う。

- **一次情報を確かめて書く。** NESdev Wiki の該当ページを読み、節ごとに「出典」として URL を書く。記憶や他のエミュレータのコードだけを根拠にしない
- 出典に書いていないこと（エミュレータでの実装の工夫、nes-go 固有の事情）は「実装メモ」として分けて書き、仕様と混ぜない
- NTSC 版を前提にする。PAL 版などとの違いは要るときだけ書く
- 実装の現状（未実装・バグ）は書かない。それは [docs/development/roadmap.md](../development/roadmap.md) の「既知の課題」に書く。仕様は実装が変わっても変わらないため
- 用語・数値の表記：アドレスは `$2000` のように `$` 付きの16進数。ビットは「bit 7」のように番号で書き、bit 0 が最下位
- 1ファイルが長くなりすぎたら（目安 400 行）、コンポーネントの中でファイルを分ける。`.claude/rules/` の指示で作業の前に丸ごと読まれるため、長いほどコンテキストを使う

## Claude Code での使われ方

`.claude/rules/spec-*.md` が、コードのパスとこの要約を結び付けている。たとえば `pkg/impl/ppu2.go` を読む・編集すると `.claude/rules/spec-ppu.md` が読み込まれ、作業の前に [ppu.md](./ppu.md) を読むよう指示される。ファイルを足したり置き場所を変えたりしたら、`.claude/rules/spec-*.md` の `paths` とこの README の表も直す。

ルールから要約を `@docs/spec/ppu.md` の形で取り込む（import）ことはしない。Claude Code 2.1.337 で試したところ、`paths` 付きのルールの中の import は、そのルールの `paths` に一致しないときでも、ほかのルールが読み込まれた時点で一緒に展開された。import にすると、どの `.go` を開いても全コンポーネントの要約が読み込まれてしまう。

レビューでは、REVIEW.md の「NES の仕様の観点」に従い、変更がこの要約と食い違っていないかを確かめる。
