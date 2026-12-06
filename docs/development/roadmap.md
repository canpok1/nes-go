# 現在の方針と既知の課題

## 目標

**スーパーマリオブラザーズがプレイできること。** 対象のマッパーは NROM（mapper 0）。

ROM は手元で用意する。市販ゲームの ROM はリポジトリに入れない。

## 進める順序

メンテナが決めた順序。上から順に進める。

1. ~~GoReleaser で macOS 向けバイナリを GitHub Release に登録する~~（PR #1 で完了）
2. ~~現行のテストを CI で回す~~（PR #2 で完了）
3. テストを充実させる
4. ライブラリを更新する（Go のバージョン、`golang.org/x/xerrors` → 標準の `errors`、`github.com/golang/mock` → `go.uber.org/mock` など）
5. ebiten v2 へ移行する

テストを先に充実させるのは、ライブラリ更新と ebiten v2 移行で振る舞いが変わっていないことを確かめるため。

## 既知の課題

コードを読んで見つかっているもの。直すときは、先にこの挙動を再現するテストを書く。

Bus（`pkg/impl/bus_test.go`）・PPU レジスタ（`pkg/impl/ppu2_test.go`、`pkg/impl/component/ppuregisters_test.go`）・iNES の解析（`pkg/domain/rom_test.go`）には、下の課題の多くを現状の振る舞いのまま期待値にしたテストがある（ケース名に `known bug`、またはコメントに「現状の振る舞い（実機と異なる）」と書いてある）。テストがある課題は、新しくテストを書く代わりにそのケースの期待値を実機の振る舞いに書き換え、落ちることを確かめてから直す。

### 未実装

- APU が無い（`$4000`〜`$4017` への書き込みは配列に保存するだけ）
- スプライト0ヒット・スプライトオーバーフローが無い（スーパーマリオのステータスバーの分割表示に必要）
- iNES ヘッダは PRG / CHR のサイズしか読んでいない。ミラーリング（flags6）・マッパー番号・CHR-RAM に未対応。ネームテーブルは4面を独立に持っている
- OAMDMA 中の CPU 停止サイクルを数えていない

### 疑わしい実装

- `pkg/impl/bus.go` の CPU からの WRAM ミラーへの書き込みで、index を `(addr - 0x0800) & 0x17FF` で求めている。`$1800` 以上で WRAM（`0x0800` バイト）の範囲を超えて panic する（`$1000`〜`$17FF` は bit 11 が落ちてたまたま正しい位置に書き込まれる）
- `pkg/impl/bus.go` の PPU メモリのミラー計算が `%` の除数を1つ間違えている（`0x2EFF - 0x2000`、`0x3F1F - 0x3F00`）。`$3EFF` が `$2000` に、`$3F3F` が `$3F00` になり、`$3F3F` 以上はすべて正しい位置からずれる（`$3FFF` は `$3F06`）
- `pkg/impl/bus.go` の CPU からの拡張 ROM（`$4020`〜`$5FFF`）への書き込みの判定が `$4000`〜`$401F` になっていて到達せず、範囲外のエラーになる
- パッド（`$4016` / `$4017`）は8回読んだあと 0 を返し続ける（純正コントローラは 1）。ストローブは書いたポートのカウンタだけを戻す（実機では `$4016` への書き込みが両方に効き、`$4017` への書き込みは APU のフレームカウンタ）
- `pkg/impl/component/ppuregisters.go` の `PPUCtrl.UpdateAll` がビット 2 を `SpriteTileSelect` にも使っている（スプライトサイズは実機ではビット 5）。ビット 5・6 は保持しない
- `$2002`（PPUSTATUS）を読むと内部レジスタ w はクリアされるが、PPUDATA が使う `PPUAddr` の書き込み回数はクリアされない
- `$2004`（OAMDATA）の読み出しは OAM を読まず、常に 0 を返す
- `pkg/impl/ppu2.go` の `ReadRegisters` / `WriteRegisters` のアドレス範囲チェックが `addr < 0x2000 && addr > 0x3FFF` で常に偽。範囲外のアドレスも `addr % 8` で畳まれる
- `pkg/domain/rom.go` の `parseROM` は、本体がヘッダのサイズより短くてもエラーにせず panic する
- `pkg/impl/cpu.go` に、I フラグと B フラグがともに 0 なら毎命令 IRQ を起こす分岐がある（IRQ 線の概念が無い）。NMI のサイクル数が 0
- スーパーマリオを動かすと `$8EBB` の `STA $2007` でクラッシュする。PPUADDR を 14 ビットでマスクせずに `WriteByPPU` へ渡しているため。直すときは、PPUDATA のアクセスに PPU 内部レジスタ v（`& 0x3FFF`）を使って `PPUAddr` との重複をなくし、PPUDATA 読み出しのバッファも足す方針

### ツールで見つかっている既存の違反

開発ルールを強制するツールを導入した時点（2026-12-06）で、既存コードに次の違反がある。いまは報告しないようにしてあり（[contributing.md](./contributing.md#開発ルールを強制するツール)）、別の PR で直す。直したら `.golangci.yml` の `new-from-rev` と、`test.yml` の `check-mock`・`check-tidy` の警告扱いを外す。

- golangci-lint：37件
  - staticcheck 23件：常に真になる比較（`addr >= 0` など、SA4003）が多い。ほかに空の分岐、不要な `fmt.Sprintf` など
  - unused 7件：`pkg/impl/ppu.go` の `flatten`、`ppu2.go` の `colors`・`swapbit`、`PPURegisters` の `ppuaddr*` フィールド、`Bus.wramMirror`
  - errcheck 4件：`renderer.go` の ebiten 呼び出しの戻り値、`rom.go` の `f.Close`
  - govet 2件：Go 1.13 指定の `go.mod` と新しい Go の組み合わせで出る `ioutil.ReadAll` のインライン化の警告
  - misspell 1件（`occured`）
- `make check-mock`：`pkg/mock_domain/mocks.go` に `Bus.ReadByRecorder` が無い
- `make check-tidy`：`go.sum` に足りない行がある

### 無害なもの

- macOS で出る `Cocoa: Failed to retrieve display name` は、ebiten v1 が使っている古い GLFW の警告で、動作には影響しない
