# PPU（2C02）

NTSC 版の PPU の要約。PPU は CPU とは別のアドレス空間（14 ビット、`$0000`〜`$3FFF`）を持ち、CPU からは `$2000`〜`$2007` のレジスタと `$4014`（OAMDMA）を通してだけ触る。PPU のアドレス空間の割り当ては [memory-map.md](./memory-map.md#ppu-のアドレス空間) にある。

出典: [PPU](https://www.nesdev.org/wiki/PPU)、[PPU programmer reference](https://www.nesdev.org/wiki/PPU_programmer_reference)（PPU の全ページを1ページにまとめたもの）

## クロックとフレームの構成

- PPU は CPU の3倍の速さで動く。CPU 1サイクル = PPU 3ドット
- 1スキャンラインは 341 ドット（dot 0〜340）、1フレームは 262 スキャンライン

| スキャンライン | 名前 | すること |
|---|---|---|
| 0〜239 | 可視ライン | 画面を描く（256 × 240 ドット） |
| 240 | ポストレンダーライン | 何もしない（PPU はアイドル） |
| 241〜260 | VBlank | 241 の dot 1 で VBlank フラグを立てる。描画しないので CPU が VRAM を書き換えてよい期間 |
| 261（-1 とも書く） | プリレンダーライン | 次のフレームの準備。dot 1 で VBlank・スプライト0ヒット・スプライトオーバーフローのフラグを下ろす。可視ラインと同じメモリアクセスをして、最初の2タイルをシフトレジスタに入れる |

- 描画が有効（PPUMASK の bit 3 か bit 4 が 1）なとき、**奇数フレームは1ドット短い**。プリレンダーラインの dot 339 の次が、次フレームの (0, 0) になる。描画が無効なら短くならない
- 描画が無効なときの1フレームは 341 × 262 = 89,342 ドット（CPU 29,780⅔ サイクル）

出典: [PPU frame timing](https://www.nesdev.org/wiki/PPU_frame_timing)、[PPU rendering](https://www.nesdev.org/wiki/PPU_rendering)、[Cycle reference chart](https://www.nesdev.org/wiki/Cycle_reference_chart)

## レジスタ（`$2000`〜`$2007`）

`$2000`〜`$2007` の8バイトが `$2008`〜`$3FFF` に8バイトごとにミラーされる。電源投入・リセットの直後は、最初のプリレンダーラインまで `$2000`・`$2001`・`$2005`・`$2006` への書き込みが無視される。

| アドレス | 名前 | R/W | ビット | 内容 |
|---|---|---|---|---|
| `$2000` | PPUCTRL | W | `VPHB SINN` | V: VBlank で NMI を出す / P: マスタ・スレーブ（常に 0） / H: スプライトの大きさ（0: 8×8、1: 8×16） / B: BG のパターンテーブル（0: `$0000`、1: `$1000`） / S: 8×8 スプライトのパターンテーブル / I: PPUDATA アクセス後のアドレス増分（0: +1、1: +32） / NN: ベースのネームテーブル（`$2000`・`$2400`・`$2800`・`$2C00`） |
| `$2001` | PPUMASK | W | `BGRs bMmG` | BGR: 色の強調 / s: スプライトを描く / b: BG を描く / M: 左端8ドットにスプライトを描く / m: 左端8ドットに BG を描く / G: グレースケール |
| `$2002` | PPUSTATUS | R | `VSO- ----` | V: VBlank / S: スプライト0ヒット / O: スプライトオーバーフロー / 下位5ビット: オープンバス（PPU の I/O ラッチの値。下記「読み書きの副作用」） |
| `$2003` | OAMADDR | W | | OAM のアドレス |
| `$2004` | OAMDATA | R/W | | OAM のデータ。書くと OAMADDR が +1 される。読んでも増えない |
| `$2005` | PPUSCROLL | W ×2 | | 1回目で X、2回目で Y のスクロール。w ラッチを `$2006` と共有する |
| `$2006` | PPUADDR | W ×2 | | VRAM アドレス。1回目で上位、2回目で下位。w ラッチを `$2005` と共有する |
| `$2007` | PPUDATA | R/W | | VRAM のデータ。アクセスのたびにアドレスが PPUCTRL の I に従って +1 か +32 |

出典: [PPU registers](https://www.nesdev.org/wiki/PPU_registers)

### 読み書きの副作用

- **`$2002` を読むと、VBlank フラグ（bit 7）が下り、w ラッチが 0 に戻る**
- PPUCTRL の V を 0 → 1 にしたとき、VBlank フラグが立っていれば **すぐに NMI が出る**
- 書き込み専用のレジスタを読むと、オープンバス（PPU の I/O ラッチに残っている値）が返る。ラッチは PPU のどのポートへの書き込みでも、読めるポートの読み出しでも更新される
- 描画中の OAMDATA への書き込みは OAM を変えず、OAMADDR がおかしな増え方をする。OAM は VBlank 中に OAMDMA で書くのがふつう
- 描画が有効（PPUMASK の bit 3 か bit 4 が 1）なとき、可視ラインとプリレンダーラインの dot 257〜320 では、OAMADDR が 0 に設定される

出典: [PPU registers](https://www.nesdev.org/wiki/PPU_registers)

### PPUADDR（`$2006`）と PPUDATA（`$2007`）

- **PPU のアドレスは 14 ビット。** PPUADDR の1回目の書き込みでは値の下位6ビットだけが使われ、bit 14・15 は捨てられる（内部レジスタ t の bit 14 は 0 にされる）。PPUDATA でアクセスするアドレスは `v & $3FFF`
  - たとえば上位に `$A6` を書くと、使われるのは `$26`（`$A6 & $3F`）で、アドレスは `$26xx`。マスクしないと `$3FFF` を超えたアドレスでアクセスしてしまう
- PPUDATA のアクセスに使うアドレスは内部レジスタ v そのもの。PPUADDR の2回目の書き込みで t が v にコピーされる（後述の「内部レジスタ」）。PPUADDR と別にアドレスを持つと、PPUSCROLL・PPUCTRL・描画による v の変化と食い違う
- **PPUDATA の読み出しは1回遅れる。** 読むと内部バッファの値を返し、そのあとバッファを今のアドレスの値で埋める。アドレスを設定したあと、最初の1回は捨て読みが要る。書き込みはバッファを変えない
- **パレット（`$3F00`〜`$3FFF`）だけは例外。** 読むとパレットの値をすぐに返す（上位2ビットはオープンバス）。このときバッファには、パレットの「下」にあるネームテーブルのミラー（アドレス - `$1000`）の値が入る
- 描画中（描画が有効で、可視ラインかプリレンダーライン）に PPUDATA へアクセスすると、+1 / +32 の代わりに、coarse X のインクリメントと Y のインクリメントが同時に起きる。ふつうのゲームは描画中に PPUDATA を触らない

出典: [PPU registers#PPUADDR](https://www.nesdev.org/wiki/PPU_registers#PPUADDR_-_VRAM_address_($2006_write))、[PPU registers#PPUDATA](https://www.nesdev.org/wiki/PPU_registers#PPUDATA_-_VRAM_data_($2007_read/write))、[PPU scrolling#$2007 reads and writes](https://www.nesdev.org/wiki/PPU_scrolling#$2007_(PPUDATA)_reads_and_writes)

## 内部レジスタ v / t / x / w

スクロールと PPUDATA のアドレスは、次の4つの内部レジスタで決まる。

| レジスタ | ビット数 | 内容 |
|---|---|---|
| v | 15 | 今の VRAM アドレス。PPUDATA のアクセス先であり、描画中は「今描いているタイル」の位置 |
| t | 15 | 一時 VRAM アドレス。画面左上のタイルの位置。描画中に v へコピーされる |
| x | 3 | fine X スクロール（タイル内の横位置 0〜7） |
| w | 1 | `$2005` / `$2006` の1回目か2回目かのトグル。`$2005` と `$2006` で **共有** する |

描画中の v と t のビット配置は次のとおり。

```
yyy NN YYYYY XXXXX
||| || ||||| +++++-- coarse X（タイル単位の横位置 0〜31）bit 0〜4
||| || +++++-------- coarse Y（タイル単位の縦位置 0〜29）bit 5〜9
||| ++-------------- ネームテーブルの選択 bit 10〜11
+++----------------- fine Y（タイル内の縦位置 0〜7）bit 12〜14
```

出典: [PPU scrolling#PPU internal registers](https://www.nesdev.org/wiki/PPU_scrolling#PPU_internal_registers)

### レジスタの読み書きによる更新

d は書き込んだ値。

| 操作 | 更新 |
|---|---|
| `$2000` 書き込み | t の bit 10〜11 ← d の bit 0〜1 |
| `$2002` 読み出し | w ← 0 |
| `$2005` 1回目（w = 0） | t の bit 0〜4（coarse X）← d の bit 3〜7、x ← d の bit 0〜2、w ← 1 |
| `$2005` 2回目（w = 1） | t の bit 12〜14（fine Y）← d の bit 0〜2、t の bit 5〜9（coarse Y）← d の bit 3〜7、w ← 0 |
| `$2006` 1回目（w = 0） | t の bit 8〜13 ← d の bit 0〜5、t の bit 14 ← 0、w ← 1 |
| `$2006` 2回目（w = 1） | t の bit 0〜7 ← d、v ← t（1〜1.5 ドット後）、w ← 0 |

- `$2005` と `$2006` は w を共有するので、`$2005` を1回だけ書いて `$2006` を書くと、`$2006` の1回目が「2回目」として扱われる。ゲームは先に `$2002` を読んで w を 0 に戻す
- PPUCTRL の NN はスクロールの bit 8（X と Y の上位ビット）にあたる。t に入るので、画面の途中で `$2000` を書くと次のラインからのネームテーブルが変わる

出典: [PPU scrolling#Register controls](https://www.nesdev.org/wiki/PPU_scrolling#Register_controls)

### 描画中の更新

描画が有効（PPUMASK の bit 3 か bit 4 が 1）なとき、可視ラインとプリレンダーラインで次が起きる。

| タイミング | 更新 |
|---|---|
| dot 8, 16, …, 256 と dot 328, 336 | coarse X をインクリメント。31 なら 0 に戻し、bit 10（横のネームテーブル）を反転 |
| dot 256 | Y をインクリメント（下記） |
| dot 257 | 水平コピー：v の bit 0〜4 と bit 10 ← t の同じビット |
| プリレンダーラインの dot 280〜304 | 垂直コピー：v の bit 5〜9、bit 11、bit 12〜14 ← t の同じビット（bit 10 はコピーしない） |

Y のインクリメント：

1. fine Y が 7 未満なら fine Y を +1 して終わり
2. fine Y が 7 なら 0 にして、coarse Y を進める
   - coarse Y が 29 なら 0 にして、bit 11（縦のネームテーブル）を反転
   - coarse Y が 31 なら 0 にする（bit 11 は反転しない。属性テーブルの領域をタイルとして読んでいる場合）
   - それ以外は +1

出典: [PPU scrolling](https://www.nesdev.org/wiki/PPU_scrolling)（At dot 256 / 257 / dots 280 to 304 / Wrapping around）

### 画面の途中でスクロールを変える（分割スクロール）

- 横だけを変える（スーパーマリオのステータスバー下など）：描画中に `$2005` の1回目と `$2000` を書く。t の coarse X・ネームテーブル bit 10 と x が変わり、次のラインの dot 257 の水平コピーで v に反映される。fine X（x）は書いた直後から効く
- 縦も変えるには、`$2006` / `$2005` を決まった順で書く必要がある（出典の「Split X/Y scroll」）。垂直コピーはプリレンダーラインでしか起きないため、`$2005` の2回目だけでは画面の途中で縦スクロールは変わらない

出典: [PPU scrolling#Examples](https://www.nesdev.org/wiki/PPU_scrolling#Examples)

## VBlank と NMI

- VBlank フラグ（PPUSTATUS bit 7）はスキャンライン 241 の dot 1 で立ち、プリレンダーラインの dot 1 で下りる。`$2002` を読んでも下りる
- NMI は「VBlank フラグが立っている」かつ「PPUCTRL の V が 1」のときに出る。CPU の NMI は立ち下がりエッジで受けるので、この条件が偽から真になったときに1回だけ出る
  - VBlank 中に V を 0 → 1 にすると、その場で NMI が出る（上記の条件が真になるため）。V を 1 のまま `$2002` を読んでフラグを下ろし、また立つことは無いので、1回の VBlank で NMI は最大1回（V を 0 → 1 に繰り返し切り替えない限り）
- VBlank フラグが立つ瞬間（スキャンライン 241 の dot 1）の前後数ドットで `$2002` を読むと結果が変わる。フラグが立つ1ドット前（dot 0）に読むと 0 が読め、そのフレームはフラグも NMI も出ない。立つのと同じドットか1ドット後（dot 1〜2）に読むとフラグは下り、そのフレームの NMI は出ない（このとき bit 7 が 1 で読めるか 0 で読めるかは、出典のページによって記述が分かれる）
- VBlank フラグを `$2002` のポーリングで待つと、上記の競合で取りこぼすことがある。ゲームは NMI を使う

出典: [PPU registers#Vblank flag](https://www.nesdev.org/wiki/PPU_registers#Vblank_flag)、[PPU registers#Vblank NMI](https://www.nesdev.org/wiki/PPU_registers#Vblank_NMI)、[NMI](https://www.nesdev.org/wiki/NMI)、[PPU frame timing#VBL Flag Timing](https://www.nesdev.org/wiki/PPU_frame_timing#VBL_Flag_Timing)

## 背景の描画

### ネームテーブルと属性テーブル

- ネームテーブル1面は 1KB（`$400` バイト）。先頭 960 バイト（32 × 30 タイル）がタイル番号、残り 64 バイトが属性テーブル
- 4面ぶんのアドレス（`$2000`・`$2400`・`$2800`・`$2C00`）があるが、本体の VRAM は 2KB（2面ぶん）しか無い。どの2面を同じ実体にするかはカートリッジ（ミラーリング）で決まる（[cartridge.md](./cartridge.md#ネームテーブルのミラーリング)）
- 属性テーブルの1バイトは 32 × 32 ドット（4 × 4 タイル）の範囲を受け持ち、2ビットずつ 16 × 16 ドットの4区画のパレット番号を持つ

```
属性バイト = (右下 << 6) | (左下 << 4) | (右上 << 2) | (左上 << 0)
```

v からのアドレス計算：

```
タイル番号のアドレス = $2000 | (v & $0FFF)
属性のアドレス       = $23C0 | (v & $0C00) | ((v >> 4) & $38) | ((v >> 2) & $07)
```

出典: [PPU nametables](https://www.nesdev.org/wiki/PPU_nametables)、[PPU attribute tables](https://www.nesdev.org/wiki/PPU_attribute_tables)、[PPU scrolling#Tile and attribute fetching](https://www.nesdev.org/wiki/PPU_scrolling#Tile_and_attribute_fetching)

### パターンテーブル

- `$0000`〜`$0FFF` と `$1000`〜`$1FFF` の2面。1タイル（8 × 8 ドット）は 16 バイト
- タイルの先頭 8 バイトが各行のビット0（下位プレーン）、続く 8 バイトが各行のビット1（上位プレーン）。各バイトの bit 7 が左端のドット
- ドットの値（0〜3）= 上位プレーンのビット × 2 + 下位プレーンのビット。0 は透明

```
アドレス = (テーブル選択 << 12) | (タイル番号 << 4) | (プレーン << 3) | fine Y
```

出典: [PPU pattern tables](https://www.nesdev.org/wiki/PPU_pattern_tables)

### 1スキャンラインの流れ（可視ラインとプリレンダーライン）

| dot | すること |
|---|---|
| 0 | アイドル |
| 1〜256 | BG のタイルを取得。8ドットごとに、ネームテーブル → 属性 → パターン下位 → パターン上位 の4回（各2ドット）。可視ラインではドットを出力する |
| 257〜320 | 次のラインのスプライト8個ぶんのパターンを取得（1個8ドット） |
| 321〜336 | 次のラインの最初の2タイルを取得し、シフトレジスタに入れる |
| 337〜340 | ネームテーブルを2回、意味の無い読み出し |

- BG のパターンは 16 ビットのシフトレジスタ2本（下位・上位プレーン）の上位8ビットに入る。属性は 1 ビットのラッチ2つから 8 ビットのシフトレジスタ2本へ入る
- シフトレジスタは dot 9, 17, 25, …, 257 で再ロードされる。毎ドット、fine X（x）で選んだビットを出力してシフトする
- 1つ目のドットが画面に出るのは dot 4 ごろ（パイプラインの遅れ）。dot ごとの正確な遅れは出典の図を見る

出典: [PPU rendering](https://www.nesdev.org/wiki/PPU_rendering)、[PPU rendering#Visible scanlines (0-239)](https://www.nesdev.org/wiki/PPU_rendering#Visible_scanlines_(0-239))

## スプライト

### OAM

OAM は 256 バイト（スプライト 64 個 × 4 バイト）。

| バイト | 内容 |
|---|---|
| 0 | Y 座標。**実際には Y + 1 のラインから描かれる**（1ライン遅れ）。`$EF`〜`$FF` なら画面外 |
| 1 | タイル番号。8×8 なら PPUCTRL の S が選ぶテーブルのタイル。8×16 なら bit 0 がパターンテーブル（0: `$0000`、1: `$1000`）、bit 1〜7 が上半分のタイル番号（下半分は次のタイル） |
| 2 | 属性。bit 0〜1: パレット（スプライトパレット 4〜7）/ bit 2〜4: 未使用（読むと 0）/ bit 5: 優先度（0: BG の前、1: BG の後ろ）/ bit 6: 左右反転 / bit 7: 上下反転 |
| 3 | X 座標（左端） |

出典: [PPU OAM](https://www.nesdev.org/wiki/PPU_OAM)

### スプライト評価

各可視ラインで、次のラインに描くスプライトを選ぶ。

| dot | すること |
|---|---|
| 1〜64 | セカンダリ OAM（32 バイト、8 個ぶん）を `$FF` で埋める。この間 `$2004` を読むと `$FF` |
| 65〜256 | OAM の 64 個を順に見て、次のラインに掛かるものを先頭から 8 個までセカンダリ OAM へコピー |
| 257〜320 | セカンダリ OAM の 8 個のパターンを取得。空きの枠はタイル `$FF` を読み、透明として捨てる |

- 1ラインに描けるスプライトは 8 個まで。9 個目以降は描かれない
- 9 個目を探す処理にハードウェアのバグがあり、スプライトオーバーフローフラグ（PPUSTATUS bit 5）は誤検出も見逃しもする。フラグはプリレンダーラインの dot 1 で下り、1フレームに1回しか立たない
- プリレンダーラインではスプライト評価をしない。そのため最初の可視ライン（ライン 0）にはスプライトが出ない。これが Y が1ライン遅れる理由

出典: [PPU sprite evaluation](https://www.nesdev.org/wiki/PPU_sprite_evaluation)

### BG とスプライトの重ね合わせ

| BG のドット | スプライトのドット | スプライトの優先度 | 出力 |
|---|---|---|---|
| 0 | 0 | どちらでも | 背景色（`$3F00`） |
| 0 | 1〜3 | どちらでも | スプライト |
| 1〜3 | 0 | どちらでも | BG |
| 1〜3 | 1〜3 | 0（前） | スプライト |
| 1〜3 | 1〜3 | 1（後ろ） | BG |

- スプライト同士は、OAM の番号が小さいものが勝つ。勝ったスプライトについて、BG との優先度を判定する。そのため「番号が小さく優先度が後ろ」のスプライトは、番号が大きく前にあるスプライトも隠す
- PPUMASK の m / M が 0 なら、左端 8 ドット（X = 0〜7）は BG / スプライトを透明として扱う

出典: [PPU rendering#Preface](https://www.nesdev.org/wiki/PPU_rendering)、[PPU sprite priority](https://www.nesdev.org/wiki/PPU_sprite_priority)

## スプライト0ヒット

**スーパーマリオブラザーズは、ステータスバーとスクロールする面の境目をスプライト0ヒットで知る。** フラグが立たないと、境目を待つループから抜けられずにゲームが止まる。

- OAM の 0 番のスプライトの不透明なドット（値が 0 以外）と、BG の不透明なドットが同じ位置で重なったとき、PPUSTATUS bit 6 が立つ
- **スプライトの優先度（OAM 属性の bit 5）には関係なく** 立つ。BG の後ろにあるスプライトでも立つ
- 一度立つとプリレンダーラインの dot 1 まで下りない。`$2002` を読んでも下りない。1フレームに1回しか検出できない
- 次のときは立たない
  - X = 255 のドット
  - BG とスプライトのどちらかの描画が無効（PPUMASK の b か s が 0）
  - X = 0〜7 で、PPUMASK の m か M が 0（左端 8 ドットを隠している）
  - スプライトか BG のどちらかが透明なドット
- 判定はドット単位で、描画中に起きる。dot 2 から立ちうる。VBlank の開始を待たずに CPU が読むことを前提にしているので、PPU と CPU の同期の粒度が粗いと、立つタイミングがずれて分割位置がずれる
- 0 番のスプライトがそのラインに描かれる 8 個に入っていないと、重なりようが無いので立たない。0 番は OAM の先頭なので、Y の範囲に入っていれば必ず 8 個に入る

出典: [PPU registers#Sprite 0 hit flag](https://www.nesdev.org/wiki/PPU_registers#Sprite_0_hit_flag)、[PPU OAM#Sprite 0 hits](https://www.nesdev.org/wiki/PPU_OAM#Sprite_0_hits)、[PPU rendering](https://www.nesdev.org/wiki/PPU_rendering)

## パレット

| アドレス | 内容 |
|---|---|
| `$3F00` | 背景色（BG もスプライトも透明なドットの色） |
| `$3F01`〜`$3F0F` | BG パレット 0〜3（各4色。各パレットの0番目は透明扱い） |
| `$3F10`〜`$3F1F` | スプライトパレット 4〜7（各4色。各パレットの0番目は透明扱い） |
| `$3F20`〜`$3FFF` | `$3F00`〜`$3F1F` のミラー |

- **`$3F10`・`$3F14`・`$3F18`・`$3F1C` は `$3F00`・`$3F04`・`$3F08`・`$3F0C` のミラー。** どちらに書いても同じ値が変わる。`$3F10` に書いた色が背景色になる
- 値は 6 ビット（64 色）。上位2ビットが明るさ、下位4ビットが色相
- ドットのパレット番号は 5 ビット：BG / スプライトの選択 1 ビット + パレット 2 ビット + ドットの値 2 ビット

出典: [PPU palettes](https://www.nesdev.org/wiki/PPU_palettes)

## 電源投入時の状態

- PPUCTRL・PPUMASK・PPUSCROLL・PPUADDR・PPUDATA の読み出しバッファ・OAMADDR は 0、w は 0
- PPUSTATUS の VBlank は不定（たいてい 1）
- 電源投入から約 29,658 CPU サイクルの間は PPUCTRL・PPUMASK・PPUSCROLL・PPUADDR への書き込みが無視される。市販のゲームは起動時に VBlank を2回待ってから PPU を設定する
- OAM・パレット・ネームテーブルの中身は不定

出典: [PPU power up state](https://www.nesdev.org/wiki/PPU_power_up_state)

## 実装メモ

出典の仕様から導かれる、エミュレータとしての注意点。

- PPUDATA のアドレスは v を使い、PPUADDR 用に別のアドレスを持たない。PPUSCROLL・PPUCTRL・描画中の更新と同じレジスタを触るため
- スプライト0ヒットやスクロールの分割は、CPU が描画中に PPU を読み書きすることが前提。CPU と PPU を「CPU 1命令ぶんのサイクル × 3 ドット」ずつ交互に進める方式でも、ずれは数ドットに収まるのでスーパーマリオは動く見込み（推測）。フレーム単位でまとめて進める方式では動かない
