# CPU（2A03 の 6502 部分）

NES の CPU は Ricoh 2A03（NTSC 版）。MOS 6502 と同じ命令を持ち、**10進モード（BCD）だけが無効** になっている。APU とコントローラの I/O も同じチップに入っている（[apu.md](./apu.md)、[controller.md](./controller.md)）。クロックは NTSC で約 1.789773 MHz。

出典: [CPU](https://www.nesdev.org/wiki/CPU)、[2A03](https://www.nesdev.org/wiki/2A03)、[Cycle reference chart](https://www.nesdev.org/wiki/Cycle_reference_chart)

## レジスタ

| レジスタ | ビット数 | 内容 |
|---|---|---|
| A | 8 | アキュムレータ |
| X, Y | 8 | インデックスレジスタ |
| PC | 16 | プログラムカウンタ |
| S | 8 | スタックポインタ。スタックは `$0100`〜`$01FF` に固定で、アドレスは `$0100 + S`。プッシュは「`$0100 + S` に書いてから S を -1」、プルは「S を +1 してから読む」。`$00` / `$FF` を越えるとページ内で折り返す |
| P | 8 | ステータスレジスタ（下記） |

出典: [CPU registers](https://www.nesdev.org/wiki/CPU_registers)

## ステータスレジスタ（P）

```
7  bit  0
NV1B DIZC
|||| ||||
|||| |||+- C: キャリー
|||| ||+-- Z: ゼロ
|||| |+--- I: 割り込み禁止（1 で IRQ を受けない。NMI は受ける）
|||| +---- D: 10進モード（NES では演算に影響しない。値の保存はできる）
|||+------ B: レジスタとしては存在しない。スタックに積んだ値にだけ現れる
||+------- 1: レジスタとしては存在しない。スタックに積むときは常に 1
|+-------- V: オーバーフロー
+--------- N: ネガティブ（結果の bit 7）
```

- **B（bit 4）と bit 5 は CPU の中には無い。** スタックに積むときだけ値が決まる
  - PHP・BRK：B = 1、bit 5 = 1 で積む
  - NMI・IRQ：B = 0、bit 5 = 1 で積む
  - PLP・RTI：スタックから戻すとき、bit 4 と bit 5 は無視する
- 主なフラグの更新
  - C：ADC・SBC・CMP / CPX / CPY・ASL / LSR / ROL / ROR・SEC / CLC。INC / DEC は C を変えない
  - Z・N：値を結果として持つほとんどの命令（ロード・転送・演算・インクリメントなど）
  - V：ADC・SBC（符号付きのオーバーフロー）、BIT（オペランドの bit 6）、CLV
  - BIT：N ← オペランドの bit 7、V ← オペランドの bit 6、Z ← (A AND オペランド) == 0
  - CMP：C ← A >= M（符号なし）、Z ← A == M、N ← (A - M) の bit 7。V は変えない
  - ADC の V：両方の入力が正で結果が負、または両方が負で結果が正のとき 1。SBC の V：結果の符号が A と違い、M と同じとき 1
  - SBC は「A - M - (1 - C)」。C は借りが無いとき 1

出典: [Status flags](https://www.nesdev.org/wiki/Status_flags)、[Instruction reference](https://www.nesdev.org/wiki/Instruction_reference)

## アドレッシングモード

| モード | 書き方 | 実効アドレス |
|---|---|---|
| 暗黙 / アキュムレータ | `CLC` / `ASL A` | なし |
| 即値 | `#$nn` | オペランドそのもの |
| ゼロページ | `$nn` | `$00nn` |
| ゼロページ,X / ,Y | `$nn,X` | `($nn + X) & $FF`（**ゼロページ内で折り返す**） |
| 絶対 | `$nnnn` | `$nnnn` |
| 絶対,X / ,Y | `$nnnn,X` | `$nnnn + X`（ページをまたぎうる） |
| 相対（分岐） | `$nn` | 次の命令のアドレス + 符号付き 8 ビット |
| 間接（JMP だけ） | `($nnnn)` | `$nnnn` から読んだ 16 ビット（下記のバグあり） |
| 間接,X | `($nn,X)` | ゼロページの `($nn + X) & $FF` と `($nn + X + 1) & $FF` から読んだ 16 ビット |
| 間接,Y | `($nn),Y` | ゼロページの `$nn` と `($nn + 1) & $FF` から読んだ 16 ビット + Y |

- **ポインタの読み出しもゼロページ内で折り返す。** `($FF),Y` の上位バイトは `$0100` ではなく `$0000` から読む
- **JMP 間接のバグ：** ポインタのアドレスが `$xxFF` のとき、上位バイトを次のページからではなく同じページの先頭から読む。`JMP ($03FF)` は下位を `$03FF`、上位を `$0300` から読む

出典: [CPU addressing modes](https://www.nesdev.org/wiki/CPU_addressing_modes)、[Instruction reference#JMP](https://www.nesdev.org/wiki/Instruction_reference#JMP)

## サイクル数

命令ごとの基本サイクル数は [6502 instructions](https://www.nesdev.org/wiki/6502_instructions) と [Instruction reference](https://www.nesdev.org/wiki/Instruction_reference) の表にある。追加分は次のとおり。

- **読み出し命令** で、絶対,X・絶対,Y・間接,Y の実効アドレスが **ページをまたぐと +1**（LDA・ADC・CMP・AND など）
- **書き込み命令**（STA など）と **読み書き命令**（INC・ASL など）は、ページをまたぐかどうかにかかわらず常にその1サイクルを含む（表の値がすでに多い）。追加はしない
- **分岐命令：** 成立しなければ 2、成立すれば 3、成立して分岐先が次の命令と別のページなら 4
- ページをまたぐ読み出しでは、CPU はまず「下位だけ足したアドレス」をダミーで読んでから正しいアドレスを読む。ほとんどのアドレスでは副作用が無いが、PPU や APU のレジスタでは読むことで状態が変わりうる

出典: [CPU addressing modes](https://www.nesdev.org/wiki/CPU_addressing_modes)、[Instruction reference](https://www.nesdev.org/wiki/Instruction_reference)

## 割り込み

| 種類 | ベクタ | きっかけ | I = 1 で止まるか |
|---|---|---|---|
| NMI | `$FFFA`〜`$FFFB` | /NMI 線の立ち下がり（エッジ）。NES では PPU の VBlank | 止まらない |
| RESET | `$FFFC`〜`$FFFD` | 電源投入・リセット | ― |
| IRQ | `$FFFE`〜`$FFFF` | /IRQ 線が Low の間（レベル）。APU のフレームカウンタ・DMC、マッパー | 止まる |
| BRK | `$FFFE`〜`$FFFF`（IRQ と共有） | BRK 命令 | 止まらない |

割り込みの処理（7 サイクル）：

1. PC の上位、下位の順にスタックへ積む（BRK は BRK の次の次のアドレス、つまり BRK の後ろの1バイトを飛ばしたアドレスを積む）
2. P を積む（BRK は B = 1、NMI・IRQ は B = 0。bit 5 は 1）
3. I を 1 にする
4. ベクタから PC を読む

- **IRQ はレベルで受ける。** 線が Low の間、I = 0 になるたびに割り込む。割り込みの原因（APU のフラグなど）を下ろさない限り、IRQ は出続ける。原因が無いのに IRQ を起こしてはいけない
- **NMI はエッジで受ける。** 線が High → Low になったときに1回だけ受け付け、処理するまで覚えておく
- 割り込みは命令の終わり（正確には最後から2番目のサイクルの終わり）で確かめる。NMI と IRQ が同時なら NMI が先
- CLI・SEI・PLP は I を変える前に割り込みを確かめるので、効くのが1命令遅れる。RTI は I を戻してから確かめるので、すぐ効く
- RESET は割り込みと同じ手順を書き込みを止めた状態で行う。S が 3 減り、I が 1 になり、`$FFFC` から PC を読む
- RTI は P、PC の順に戻し、そのアドレスへ戻る。RTS は PC を戻して **+1** する（JSR は「次の命令 - 1」を積むため）

出典: [CPU interrupts](https://www.nesdev.org/wiki/CPU_interrupts)、[NMI](https://www.nesdev.org/wiki/NMI)、[IRQ](https://www.nesdev.org/wiki/IRQ)、[Instruction reference#BRK](https://www.nesdev.org/wiki/Instruction_reference#BRK)

## 電源投入時とリセット時の状態

| | 電源投入時 | リセット時 |
|---|---|---|
| A, X, Y | 0 | 変わらない |
| PC | `$FFFC`〜`$FFFD` から読む | `$FFFC`〜`$FFFD` から読む |
| S | `$FD` | 3 減る |
| P | I = 1、ほかは 0 | I = 1、ほかは変わらない |
| 内部 RAM | 不定 | 変わらない |

出典: [CPU power up state](https://www.nesdev.org/wiki/CPU_power_up_state)

## 非公式命令

公式に定義されていないオペコードにも、決まった動きをするものがある（LAX・SAX・DCP・ISC・SLO・RLA・SRE・RRA、複数バイトの NOP など）。nestest はこれらも確かめる。市販のゲームはほとんど使わない。

即値の非公式命令（どれも 2 サイクル）:

| 命令 | オペコード | 動き |
|---|---|---|
| ANC #i | `$0B`・`$2B` | AND #i。N と Z を立て、C に N（結果の bit 7）を入れる |
| ALR #i | `$4B` | AND #i のあと LSR A |
| ARR #i | `$6B` | AND #i のあと ROR A。N・Z は通常どおり、C は結果の bit 6、V は bit 6 XOR bit 5 |
| AXS #i | `$CB` | X = (A AND X) - #i（ボローを使わない）。N・Z・C を CMP と同じように更新する |
| XAA #i（ANE） | `$8B` | A = (A OR 定数) AND X AND #i。定数は CPU の個体で変わる（不安定） |
| LAX #i（LXA） | `$AB` | A = X = (A OR 定数) AND #i。定数は CPU の個体で変わる（不安定） |

上位バイト + 1 と AND して書く命令（不安定。DMC の DMA で割り込まれると AND が抜ける）:

| 命令 | オペコード | サイクル | 書く値 |
|---|---|---|---|
| AHX（SHA） | `$93` (d),Y・`$9F` a,Y | 6・5 | A AND X AND (H + 1) |
| SHX | `$9E` a,Y | 5 | X AND (H + 1) |
| SHY | `$9C` a,X | 5 | Y AND (H + 1) |
| TAS（SHS） | `$9B` a,Y | 5 | S = A AND X にしてから、A AND X AND (H + 1) |

H はオペランドのアドレスの上位バイト。インデックスを足してページをまたぐと、書き込み先の上位バイトが書く値に置き換わる。

- LAS a,Y（`$BB`、4 サイクル、ページをまたぐと +1）: A = X = S = M AND S。N・Z を更新する
- STP（JAM、`$02`・`$12` など 12 個）: CPU が止まり、リセットまで動かない

出典: [Programming with unofficial opcodes](https://www.nesdev.org/wiki/Programming_with_unofficial_opcodes)、[6502 "Illegal" Opcodes Demystified](https://www.masswerk.at/nowgobang/2021/6502-illegal-opcodes)

出典: [CPU unofficial opcodes](https://www.nesdev.org/wiki/CPU_unofficial_opcodes)

## 実装メモ

- 命令ごとの基本サイクル数は `pkg/domain/consts.go` の `OpcodeProps` に持っている
- nestest（`test/roms/cpu-test/`）は `$C000` から自動で実行する。期待するログ（nestest.log）の初期状態は P = `$24`、S = `$FD`。命令の振る舞いを変えたら、nestest.log の該当する命令の行と照らし合わせる
- NES の 6502 は10進モードが無いので、ADC / SBC で D フラグを見て BCD 演算をしてはいけない
