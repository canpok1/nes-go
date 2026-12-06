# 状態のファイルの形式（ステートセーブ）

エミュレータの状態（CPU・PPU・APU・RAM など）を保存したファイルの形式。`cmd/nes-headless -save-state` とウィンドウ版・ブラウザ版のメニューの「状態を保存する」が書き、`-load-state` とメニューの読み込みが読む。
実装は `pkg/domain/state.go`（ファイル全体と `nes`）、`pkg/impl/state.go`（`cpu`・`ppu`・`apu`・`bus`）、`pkg/impl/component/state.go`（部品）。

## 方針

- **JSON（UTF-8）で、圧縮しない。** Go（gob など）にも、プログラムの版にも依存しない。キー名はここに書いたものが形式で、Go のフィールド名とは別に決める
- **部品の種類をキーにして、部品ごとの状態を値に置く。** 読み込むときは、**電源を入れた直後の値を初期値にして、ファイルにあるキーだけ上書きする**。知らないキーは無視する
    - そのため、キーを足してもプログラムの版に関係なく読める（古いファイルは、足したキーが電源を入れた直後の値のまま読める）
    - 形式の版（`version`）は、**キーの意味が変わって古いファイルを正しく読めなくなるときだけ**上げる。キーを足すだけなら上げない
- **別の ROM の状態は読み込まない。** `rom_sha256` がいま開いている ROM と違えば断る
- 読み込みに失敗したとき（壊れている、領域の大きさが違う、値が範囲外など）は、エミュレータの状態を変えない
- 画面のバッファと、音を 48 kHz に間引く途中経過（フィルタ）は保存しない。画面は読み込んだ次のフレームで描き直され、音は鳴らしている続きのまま使う

## いつ保存するか

保存・読み込みは、CPU の命令の区切り（`NES.Run1Cycle` の呼び出しの合間）か、フレームを描き終えたところ（`Renderer.Render` の中）で行う。
入力スクリプトと組み合わせるときは、**フレームを描き終えたところ**（`NES.AtFrameEnd()` が true）で保存する。読み込んだあとの最初のフレームの入力（`Pad.Load`）からスクリプトが効き、同じ状態から同じ入力を与えれば、同じフレームが同じ順で出る（`test/it/state_test.go`）。

## 全体

```json
{
  "format": "nes-go-state",
  "version": 1,
  "rom_sha256": "16b20dbf...",
  "nes": { ... },
  "cpu": { ... },
  "ppu": { ... },
  "apu": { ... },
  "bus": { ... }
}
```

| キー | 値 |
|---|---|
| `format` | `"nes-go-state"` で固定。違えば状態のファイルではないとして断る |
| `version` | 形式の版（整数）。このプログラムの版（`domain.StateFormatVersion`、いまは 1）より新しければ断る。無いか 1 未満なら、壊れたファイルとして断る |
| `rom_sha256` | ROM の PRG-ROM と CHR-ROM をつなげたものの SHA-256（16進の小文字）。iNES のヘッダとトレーナーは含めない |
| `nes`・`cpu`・`ppu`・`apu`・`bus` | 部品ごとの状態（下記）。無ければその部品は電源を入れた直後の状態になる |

数値は JSON の数値（10進）。バイト列は16進の文字列（`"00ff..."`、1バイト2文字）で書く。

## `nes`（命令とフレームの区切りのどこにいるか）

| キー | 値 |
|---|---|
| `ppu_delay_cycle` | 電源を入れた直後に PPU を止めておく残りの CPU サイクル（電源投入時は 7） |
| `cpu_before_cycle` | 直前の命令のサイクル数（次に PPU・APU をこのサイクル数ぶん進める） |
| `frame_ended` | フレームを描き終えたところか。true なら、次はパッドの読み込みから始める |
| `cpu_cycle` | 電源を入れてからの CPU サイクル数（実行ログの CYC） |

## `cpu`

| キー | 値 |
|---|---|
| `registers` | `a`・`x`・`y`・`s`（スタックポインタ）・`p`（ステータス、bit 7 から N V R B D I Z C）・`pc` |
| `reset_pending` | 次の命令の前にリセットを受け付けるか（電源投入時は true） |
| `nmi_pending` | 次の命令の前に NMI を受け付けるか |
| `nmi_line` | NMI 線の状態（立ち上がりで NMI を出すため、前の値を覚える） |
| `irq_line` | IRQ 線の状態 |

## `ppu`

| キー | 値 |
|---|---|
| `registers` | `ppuctrl`・`ppumask`（$2000・$2001 に書いた値）、`vblank`・`sprite_zero_hit`・`sprite_overflow`（PPUSTATUS の各ビット）、`oamaddr`、`oamdma`（最後に $4014 に書いた値） |
| `internal_registers` | `v`・`t`（15 ビット）・`x`（fine X、3 ビット）・`w`（書き込みトグル） |
| `background` | BG のシフトレジスタ `pattern_shift_low`・`pattern_shift_high`・`attribute_shift_low`・`attribute_shift_high`（16 ビット）と、次のタイル `next_tile_index`・`next_attribute`（パレット番号 0〜3）・`next_pattern_low`・`next_pattern_high` |
| `sprite` | `oam`（256 バイト）と `line_sprites`（次のラインに描くスプライト。OAM の番号の小さい順に最大 8 個。`x`・`attribute`・`pattern_low`・`pattern_high`（左端のドットが bit 7、左右反転は済ませたもの）・`sprite_zero`） |
| `dot`・`scanline` | いまの位置（dot 0〜340、scanline 0〜261）。範囲外なら断る |
| `odd_frame` | 奇数フレームか |
| `read_buffer` | PPUDATA の読み出しバッファ |
| `io_latch` | PPU の I/O ラッチ（書き込み専用のレジスタを読んだときに返る値） |
| `frame_returned` | このフレームの画面をもう渡したか |

## `apu`

| キー | 値 |
|---|---|
| `frame_counter` | `five_step`・`irq_inhibit`・`irq_flag`・`cycle`（シーケンスの頭からの CPU サイクル）・`write_delay`・`write_value`（効くのを待っている $4017 の書き込み） |
| `length_counters` | 矩形波 1・矩形波 2・三角波・ノイズの順に4つ。`enabled`・`halt`・`value` |
| `pulse1`・`pulse2` | `duty`・`step`・`timer_period`・`timer_value`・`envelope`・`sweep_enabled`・`sweep_period`・`sweep_negate`・`sweep_shift`・`sweep_divider`・`sweep_reload` |
| `triangle` | `step`・`timer_period`・`timer_value`・`control`・`linear_reload`・`linear_value`・`reload_flag` |
| `noise` | `mode`・`timer_period`・`timer_value`・`shift`（15 ビットの LFSR）・`envelope` |
| `dmc` | `irq_enabled`・`loop`・`irq_flag`・`timer_period`・`timer_value`・`sample_address`・`sample_length`・`current_address`・`bytes_remaining`・`sample_buffer`・`buffer_filled`・`shift`・`bits_remaining`・`silence`・`output_level` |
| `dmc_load_pending` | $4015 で DMC を始めた直後の読み出し（ロード DMA）を待っているか |
| `cpu_cycles` | 電源を入れてからの CPU サイクル数（get / put サイクルの区別に使う） |
| `irq_line` | APU が CPU へ出している IRQ の状態 |

`envelope` は `start`・`loop`・`constant`・`volume`・`divider`・`decay`。

## `bus`

| キー | 値 |
|---|---|
| `wram` | CPU の RAM（$0000〜$07FF、2KB） |
| `io` | $4000〜$401F に最後に書いた値（32 バイト） |
| `exram` | 拡張 RAM（$6000〜$7FFF、8KB） |
| `chr_ram` | CHR-RAM（8KB）。CHR-RAM の ROM のときだけ書く。CHR-ROM の ROM に対して `chr_ram` のある状態を読み込もうとしたら断る |
| `name_tables` | ネームテーブル $2000・$2400・$2800・$2C00 の4面（属性テーブルを含めて 1KB ずつ）。ミラーリングで使われない面も書く |
| `palettes` | パレット $3F00〜$3F1F（32 バイト）。$3F10・$3F14・$3F18・$3F1C は $3F00・$3F04・$3F08・$3F0C のミラーで、読み書きはミラー元へ行くので、ファイルのこの4バイトは使われない（電源投入時の 0 のまま） |
| `stall_cycles` | OAMDMA などで CPU を止める残りのサイクル数 |
| `pad_strobe` | コントローラのストローブ（$4016 の bit 0） |
| `pad_read_counts` | 1P・2P のコントローラを、ストローブのあと何回読んだか |

バイト列の大きさが違うとき、値が範囲外（パッドの読み出し回数が 0〜8 でない、矩形波の `duty` が 3 を超えるなど、使うと表の範囲を外れる値）のときは断る。`nes` の `cpu_before_cycle`・`bus` の `stall_cycles` は 0〜1024、`ppu_delay_cycle` は 0〜7。パッドのボタンの状態は保存しない（フレームの区切りで保存すると、読み込んだ直後にパッドを読み込み直すため）。

## 状態を足すとき

部品に状態（フィールド）を足したら、次をそろえる。足し忘れると、読み込んだあとの振る舞いが保存しなかったときとずれる。

1. `pkg/impl/component/state.go` の `XxxState` と `State`・`SetState`、または `pkg/impl/state.go` の `cpuState` などにキーを足す（キー名は英語の snake_case）
2. このドキュメントの表に足す
3. キーの意味を変えるときだけ `domain.StateFormatVersion` を上げる

`pkg/impl/component/state_test.go`・`pkg/impl/state_test.go` は、部品のフィールドをすべて埋めて保存・読み込みし、同じ中身に戻るかを確かめる。足し忘れるとここで失敗する（状態に入れないフィールドは、テストの `skip` に理由と一緒に書く）。
