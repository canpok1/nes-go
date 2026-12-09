# 開発者向け情報

## 前提条件

- Go: 1.25 以上（`go.mod` の `go 1.25.0`）。CI は `go-version: stable`（最新の安定版）で動かしている。手元が Go 1.21 以上なら、古くてもツールチェーンの自動切り替えで必要な版が取得される（golangci-lint v2.15.0 は Go 1.26 以上を要し、`make lint` のときはその版が取得される）
- ebiten v2 は Linux では cgo で GL / X11 を使うため、Linux で `pkg/frontend` と `cmd` をビルドするには C コンパイラが要る（macOS・Windows では cgo は要らない）
- Linux では次のパッケージが要る（CI と同じ）

  ```bash
  sudo apt-get install -y libgl1-mesa-dev xorg-dev
  ```

- ebiten を使う `pkg/frontend` と `cmd` 以外（エミュレータ本体の `pkg/domain`・`pkg/impl` 配下、`pkg/headless`・`pkg/launcher`・`test/` など）は ebiten に依存しないので、`make test-core` なら C コンパイラも上のパッケージも要らない

## よく使うコマンド

開発ルールのチェックは `Makefile` にまとめてあり、CI も同じターゲットを使う。golangci-lint と mockgen は `go run パッケージ@バージョン` で動かすので、事前のインストールは要らない（初回だけビルドに時間がかかる）。

```bash
# 実行（引数に ROM のパス）
go run ./cmd/nes-go [-mcp localhost:8765] [ROMファイルのパス]   # ROM を省くとメニューから選ぶ。-mcp で AI が MCP で操作できる

# 画面を出さずに ROM を動かし、入力スクリプトどおりにパッドを押して PNG を保存する（後述）
go run ./cmd/nes-headless -input <入力スクリプト> -shot-every 60 -out /tmp/shots <ROMファイルのパス>

# nestest を $C000 から実行して実行ログを出す（リポジトリのルートで実行する）
go run ./cmd/cpu-test

# テスト以外のチェックをまとめて実行（check-fmt・vet・lint・lint-web・check-mock・check-tidy）
make check

# チェックとテストをすべて
make

# 個別に
make fmt         # gofmt -w .
make check-fmt   # gofmt されていないファイルがあれば失敗
make vet         # go vet ./...
make lint        # golangci-lint（設定は .golangci.yml）
make lint-web    # ブラウザ版（GOOS=js GOARCH=wasm）として go vet と golangci-lint をかける（*_js.go を検査するため。golangci-lint は build/bin に入れる）
make web         # ブラウザ版を build/web に作る（WEB_VERSION=v0.1.0 でページに出す版を指定。後述の「ブラウザ版」）
make mock        # pkg/domain の interface からモックを作り直す
make check-mock  # モックを作り直して差分が出たら失敗
make check-tidy  # go mod tidy で差分が出たら失敗
make test        # make test-core のあと go test ./...
make test-core   # エミュレータ本体（pkg/frontend と cmd 以外）だけを cgo なしでテスト（GL / X11 が無くても動く）
make roms        # 自作のテスト ROM をソースからビルド。.s を変えたら実行して .nes もコミットする（cc65 が要る。brew install cc65 / apt install cc65）
make check-roms  # 自作のテスト ROM を作り直して差分が出たら失敗

# 特定のテストだけ
go test ./pkg/impl/component/ -run TestCPUStatusRegisterUpdateN
```

- `check-mock` と `check-tidy` は、作り直したモックや整理した `go.mod` / `go.sum` を作業ツリーに残す。差分が出たら中身を確かめてコミットする
- golangci-lint v2.15.0 は Go 1.26 以上を要する。手元の Go が古くても、Go のツールチェーン自動切り替えで新しい Go が取得される
- Linux で `make check`（vet・lint）と `make test` を動かすには、前提条件の GL / X11 ライブラリが要る（`pkg/frontend` と `cmd` の ebiten の cgo を型検査・ビルドするため）。画面（Xvfb）は要らない

## ブラウザ版

`make web` で、WebAssembly（`GOOS=js GOARCH=wasm`）でビルドした `cmd/nes-go` と、それを動かすページを `build/web` に作る。cgo も GL / X11 も要らない。

```bash
make web
python3 -m http.server -d build/web 8000   # http://localhost:8000/ を開く（file:// では WebAssembly を読めない）
```

| ファイル | 内容 |
|---|---|
| `web/index.html` | 説明・キー操作・「ROM ファイルを開く」ボタンのあるページ。エミュレータは iframe（`game.html`）で読み込む。`__VERSION__` を `make web` が `WEB_VERSION` に置き換える |
| `web/game.html` | WebAssembly を動かすページ。ファイルを選ぶ画面（`nesgoPickFile`）と、選んだファイルを Go へ渡す処理（`nesgoReceiveFile`）、Go が作ったファイル（状態のファイル）をダウンロードさせる処理（`nesgoSaveFile`）を持つ |
| `wasm_exec.js` | Go に付いてくる WebAssembly の起動用スクリプト。`make web` が `$(go env GOROOT)/lib/wasm/` から写す |

デスクトップ版との違いは `cmd/nes-go/platform_js.go`・`pkg/frontend/*_js.go`・`launcher.BrowserOptions` にまとめてある。

- ブラウザはファイルをパスで開けないので、ROM と入力スクリプトはドラッグ&ドロップかファイルを選ぶ画面で中身を受け取る（`Launcher.DropFiles`）。フォルダをたどる画面・ROM のフォルダ・「終了」は出さない
- 設定と最近使った ROM の中身は localStorage（キーは `nes-go/` で始まる）に置く。入りきらないときは最近使った ROM の古いものから忘れる
- 音はブラウザの決まりで、ページをクリックするかキーを押してから鳴る。ebiten がまとめて読むので、リングバッファの上限をデスクトップより多くしている（`pkg/frontend/audio_js.go`）
- スマートフォンなど指で操作する端末（CSS の `pointer: coarse`）では、横向きでエミュレータを画面いっぱいに広げ、ゲーム画面の左右にコントローラーを描く（`pkg/frontend/touch.go`）。縦向きなら `index.html` が横にするよう案内する。メニューの項目は指を離したときに決める。ブラウザがファイルを選ぶ画面を出せるのは、指を離した（touchend）直後だけのため。間に合わないときは `game.html` が「ファイルを選ぶ」ボタンを出す。スマートフォンのブラウザは知らない拡張子を `accept` に書くとファイルを選べなくなることがあるので、指で操作する端末では絞らない
- 手元でスマートフォンの見た目を確かめるには、Playwright の `devices['iPhone 13 landscape']` などで開き、CDP の `Input.dispatchTouchEvent` で触る（同時押しもできる）。自作の入力テスト ROM を開くと、押したボタンの枠が塗られる
- Go の WebAssembly は1スレッドで動き、ネイティブより4倍ほど遅い。CPU の命令ごとの割り当てと defer を避けているのはこのため（AccuracyCoin の 1200 フレームで、ネイティブ約 370 fps に対し Node.js の WebAssembly で約 85 fps）

## 実 ROM での動作確認（ヘッドレス）

`cmd/nes-headless` は ebiten を使わずに ROM を動かす。ウィンドウも Xvfb も要らず、cgo なし（`CGO_ENABLED=0`）でビルドできる。

```bash
go run ./cmd/nes-headless [フラグ] <ROMファイルのパス>
```

| フラグ | 内容 |
|---|---|
| `-frames N` | N フレーム動かして終わる。省略すると入力スクリプトの長さ + 1（電源を入れたときは、スクリプトは 2 フレーム目から効くため） |
| `-input <パス>` | 入力スクリプト。フレームごとに押すボタンを書く |
| `-shots 60,120` | 指定したフレームの画面を PNG で保存する |
| `-shot-every N` | N フレームごとに PNG を保存する |
| `-out <ディレクトリ>` | PNG の保存先（既定はカレントディレクトリ） |
| `-watch 0x0770,0x075F` | PNG を保存するときに、CPU のアドレスの値をログに出す（ゲームの状態の確認用） |
| `-cpuprofile <パス>` | CPU プロファイルを書き出す（`go tool pprof` で読む。性能の調査用） |
| `-wav <パス>` | 音を WAV（48 kHz・16 ビット・モノラル）で保存する。省略すると音のサンプルを作らない |
| `-video <パス>` | 画面と音を MP4（H.264・AAC、約 60.1fps）で保存する。[ffmpeg](https://ffmpeg.org/) が要る（下記） |
| `-video-scale N` | `-video` の画面を N 倍に拡大する（既定 3 = 768x720。ドットがぼやけないよう最近傍で拡大する） |
| `-save-state <パス>` | 状態のファイル（JSON、[state-format.md](./state-format.md)）を保存する。`-save-frame` のフレームを描き終えたところで保存する |
| `-save-frame N` | `-save-state` で保存するフレーム番号（省略すると最後のフレーム） |
| `-load-state <パス>` | 電源を入れる代わりに、保存した状態から始める。入力スクリプトは読み込んだ直後のフレームから効き、フレーム番号は 1 から数え直す |

入力スクリプトは1行に「フレーム数 ボタン...」を書く（`pkg/headless/script.go`）。ボタンは `A` `B` `SELECT` `START` `UP` `DOWN` `LEFT` `RIGHT`、何も押さない行は `-`。`#` 以降はコメント。

```
120 -          # 120 フレーム何もしない
2   START      # 2 フレーム START を押す
60  RIGHT B    # 60 フレーム右と B を押す
```

- フレームは PPU がスキャンライン 240 に達した回数で数える（`-shots` などの番号は 1 始まり）。パッドの状態は各フレームを描いた直後に、次のフレームのぶんを読む（[architecture.md](./architecture.md#実行フロー)）。そのため 1 フレーム目は何も押しておらず、スクリプトの1行目は 2 フレーム目から効く
- 市販ゲームの ROM はリポジトリに入れない。手元の ROM のパスを渡す

### 途中の状態から始める（`-save-state`・`-load-state`）

ステージの始まりなどで状態を保存しておけば、そこから入力スクリプトを何度でも同じように試せる。同じ状態から同じ入力を与えれば、毎回同じフレームになる。

```bash
# 電源を入れてから 600 フレーム目を描き終えたところの状態を保存する
go run ./cmd/nes-headless -input <そこまでの入力スクリプト> -frames 600 -save-state /tmp/start.json <ROMファイルのパス>
# 保存した状態から、別の入力スクリプトを再生する
go run ./cmd/nes-headless -load-state /tmp/start.json -input <続きの入力スクリプト> -shot-every 60 -out /tmp/shots <ROMファイルのパス>
```

- 状態のファイルは ROM ごと。別の ROM の状態は読み込みを断る
- 形式は [state-format.md](./state-format.md)。JSON なので、レジスタや RAM の値を目で確かめられる

### 動画で保存する（`-video`）

入力スクリプトで動かした様子を、画面と音の入った MP4 で見られる。

```bash
go run ./cmd/nes-headless -input <入力スクリプト> -video /tmp/play.mp4 <ROMファイルのパス>
```

- [ffmpeg](https://ffmpeg.org/)（H.264 の libx264 と AAC を含むもの）を PATH に入れておく。macOS は `brew install ffmpeg`、Ubuntu は `sudo apt install ffmpeg`。見つからないときは ROM を動かす前にエラーで止まる
- 画面はフレームごとに ffmpeg へ流して一時ファイルにし、音は終わるまでメモリに溜めて、最後に1つの MP4 にまとめる（`pkg/headless/video.go`）。ffmpeg のエンコードを待つので、`-video` を付けないときより遅くなる
- テストは ffmpeg を使わない（テストのバイナリを ffmpeg の代わりに動かして、渡すデータと引数を確かめる）。ffmpeg が無くても `make test` は通る

## 開発ルールを強制するツール

| ツール | 何を守らせるか | 設定 |
|---|---|---|
| golangci-lint の depguard | レイヤー間の依存ルール（[architecture.md](./architecture.md#依存方向)）。置き換え済みの `golang.org/x/xerrors`・`github.com/golang/mock` を import しない | `.golangci.yml` |
| golangci-lint の forbidigo | `fmt.Print*`・標準の `log` を使わない（[coding-rules.md](./coding-rules.md)） | `.golangci.yml` |
| golangci-lint の基本セット | errcheck・govet・ineffassign・staticcheck・unused・misspell、gofmt | `.golangci.yml` |
| `make check-mock` | interface を変えたらモックを作り直す（[testing.md](./testing.md#モックの作り直し)） | `Makefile` |
| `make check-tidy` | `go.mod` / `go.sum` を整理しておく | `Makefile` |
| `make check-roms` | 自作のテスト ROM のソースを変えたら `.nes` も作り直してコミットする（[testing.md](./testing.md#テスト用-rom)） | `Makefile` |
| Claude Code のフック | Claude が編集した `.go` に gofmt をかける。master 上での `git commit` を止める | `.claude/settings.json`・`.claude/hooks/` |

Claude Code のフックは `jq` を使う（macOS 15 以降は標準で入っている）。

## CI

`.github/workflows/` に3つある。

| ワークフロー | ランナー | 内容 |
|---|---|---|
| `test.yml` | ubuntu-latest | 全ブランチの push で、`make check-fmt` → `go vet ./...` → `make lint` → `make lint-web` → `make web` → `make check-mock` → `make check-tidy` → `make check-roms`（cc65 を入れて実行） → `make test`（`make test-core` を含む） |
| `pr-checklist.yml` | ubuntu-latest | PR の作成・本文の編集・push・ドラフト解除のたびに、ドラフトでない PR の本文に、テンプレートの「PR作成者向けチェックリスト」の項目がすべてあり、すべてチェックされているか確かめる。節や項目が無い、チェックが残っている、のどれでも失敗する（[review.md](./review.md)） |
| `release.yml` | ubuntu-latest | GoReleaser（全ブランチの push と `v*` タグ）。ブランチ push ではスナップショットをビルドし Artifacts（`nes-go`）に添付、`v*` タグの push で GitHub Release に登録。あわせてブラウザ版を `make web` で作り、`v*` タグのときは GitHub Pages に置く |

- 作るのは macOS（amd64・arm64）・Windows（amd64・arm64）・Linux（amd64）（`.goreleaser.yaml`）。macOS と Windows は `CGO_ENABLED=0` で ubuntu からクロスビルドする。Linux は cgo が要るため、ランナーと同じ amd64 だけ
- PR を出す前に、手元で `make check` と `make test` を通しておく

## リリース

`v*` 形式のタグを push すると GitHub Release にバイナリが登録され、ブラウザ版が GitHub Pages（https://canpok1.github.io/nes-go/）に置かれる。GitHub のリリースの画面で新しいタグを作ってリリースしても、タグが push されるので同じく動く。

```bash
git tag v0.1.0
git push origin v0.1.0
```

GitHub Pages に置くには、リポジトリの設定が2つ要る（最初の1回だけ）。

1. Settings → Pages の「Build and deployment」の Source を「GitHub Actions」にする
2. Settings → Environments → `github-pages` の「Deployment branches and tags」に、タグ `v*` を許可するルールを足す（既定では master ブランチからしか置けず、タグからのデプロイが環境の保護ルールで止まる）

## ブランチと PR

- デフォルトブランチは `master`
- 作業ブランチを切って PR を出し、`master` へマージする（スカッシュマージで、コミットの件名に `(#番号)` が付く）
- PR はドラフトで作り、自己レビューと「PR作成者向けチェックリスト」をすべて済ませてからドラフトを解除する（[review.md](./review.md)）

## コミットメッセージ

履歴は `種別：内容` の形式（全角コロン）で統一されている。内容は日本語で、何をしたかを書く。

| 種別 | 使いどころ | 例 |
|---|---|---|
| 機能追加 | 新しい機能・命令・テスト | `機能追加：OAMDMAとスプライトの反転を追加` |
| バグ修正 | 不具合の修正 | `バグ修正：PLA命令のフラグ更新漏れ` |
| リファクタ | 振る舞いを変えない整理 | `リファクタ：命令ごとにファイルを分割` |
| 設定修正 | `.gitignore` などの設定 | `設定修正：テストROMと.DS_Store等を.gitignoreに追加` |
| CI追加 | CI の追加・変更 | `CI追加：pushのたびにフォーマット確認・vet・テストを実行する` |

nestest の照合を進めたときは、`バグ修正：nestestの5003行目までログが一致するよう修正` のように到達した行を書いている。
