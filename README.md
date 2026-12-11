# nes-go

> [!IMPORTANT]
> 開発は [canpok1/game-emulator](https://github.com/canpok1/game-emulator) に移りました。このリポジトリは今後更新しません。

Go で書かれた NES（ファミコン）エミュレータ。開発ルールは [docs/development/](docs/development/) を参照してください。

## ブラウザで動かす

https://canpok1.github.io/nes-go/ を開き、手元の ROM ファイル（`.nes`）をドラッグ&ドロップするか「ROM ファイルを開く」から選ぶと動きます。ROM はブラウザの中だけで動かし、どこにも送りません。最近使った ROM はそのブラウザの localStorage に保存します（容量が足りなければ古いものから忘れます）。フォルダをたどるメニューと「終了」はありません。ゲームの状態の保存はファイルのダウンロードで、読み込みはそのファイルを選んで行います（[ウィンドウ版の説明](#ビルド済みバイナリで動かす)の「状態を保存する」）。音は画面をクリックするかキーを押してから鳴り始めます。スマートフォンでは画面を横向きにすると、ゲーム画面の左右にコントローラー（十字キー、SELECT・START、B・A）が出ます。リリースのたびに更新されます。

## ビルド済みバイナリで動かす

[Releases](https://github.com/canpok1/nes-go/releases) から環境に合うファイルをダウンロードして展開します。

| 環境 | ファイル |
|---|---|
| macOS（Apple Silicon） | `nes-go_<version>_macos_arm64.tar.gz` |
| macOS（Intel） | `nes-go_<version>_macos_x86_64.tar.gz` |
| Windows | `nes-go_<version>_windows_x86_64.zip`（ARM 版は `windows_arm64`） |
| Linux（x86_64） | `nes-go_<version>_linux_x86_64.tar.gz` |

キー操作：A＝A、B＝B、Shift＝SELECT、Space＝START、矢印キー＝十字キー。Esc でメニューを開きます（ゲームは一時停止します）。

ROM を指定せずに起動するとメニューが出ます。ROM は次のどれかで開きます。

- ウィンドウに `.nes` ファイルをドラッグ&ドロップする（フォルダを落とすと、そのフォルダを「ROM のフォルダ」にして中の `.nes` を一覧にします）
- 「最近使った ROM」（10 件まで）から選ぶ
- 「ROM のフォルダ」（ROM のフォルダの `.nes` の一覧）から選ぶ
- 「フォルダをたどって選ぶ...」で選ぶ（「[このフォルダを ROM のフォルダにする]」で、いま見ているフォルダを ROM のフォルダにできます）

メニューは上下キーで選び、Enter（またはクリック）で決定、Esc で戻ります。ゲーム中のメニューには「ゲームに戻る」（再開）と「電源を入れ直す」（電源を入れ直したように ROM を最初から動かし直す。実機のリセットボタンとは違い、RAM も消える）もあります。ゲーム中のメニューの「入力スクリプトを再生する...」で、入力スクリプト（`cmd/nes-headless -input` と同じ形式の `.txt`）を再生できます。動かしている ROM と同じフォルダの `.txt` が一覧に出ます（「[フォルダをたどって選ぶ...]」でほかのフォルダからも選べ、ゲーム中に `.txt` をウィンドウへドラッグ&ドロップしても選べます）。選ぶと、再生のしかたを聞かれます。

- 「電源を入れたところから」: ROM を最初から動かし直し、電源を入れた直後から再生します（`cmd/nes-headless` で再生したときと同じ入力になります）
- 「いまから」: ゲームの続きの次のフレームから再生します

再生しているあいだは画面の右上に進み具合（`スクリプト再生中 120/2600（Esc: メニュー）`）が出て、キーの操作は効きません。最後まで再生すると、キーの操作に戻ります。途中でやめるときは、Esc で開いたメニューの「入力スクリプトを止める」を選びます。

ゲーム中のメニューの「状態を保存する」で、そのときのゲームの状態（CPU・PPU・APU・RAM など）を、ROM と同じフォルダに `ROM の名前-日時.json` で保存します（形式は [docs/development/state-format.md](docs/development/state-format.md)。`cmd/nes-headless -save-state` と同じファイル）。「保存した状態を読み込む...」で、ROM と同じフォルダの `.json` から選んで読み込めます（ゲーム中に `.json` をウィンドウへドラッグ&ドロップしても選べます）。選ぶと、読み込み方を聞かれます。

- 「読み込んでゲームを続ける」: 保存したところから、キーの操作で続けます
- 「読み込んで入力スクリプトを再生する...」: 保存したところから、選んだ入力スクリプトを再生します（`cmd/nes-headless -load-state` で再生したときと同じ入力になります）

別の ROM の状態は読み込めません。ブラウザ版では、「状態を保存する」でファイルをダウンロードし、「状態のファイルを選んで読み込む...」でそのファイルを選びます。

メニューの「設定...」で、ウィンドウの大きさ（NES の画面の 1〜4 倍。画面に収まらない大きさは出しません）、フルスクリーン、左上の FPS の表示を変えられます。変えるとすぐに画面に反映し、次に起動したときも同じ設定で始まります。フルスクリーンはゲーム中でも F11 で切り替えられます（macOS では fn+F11。OS の操作でフルスクリーンを抜けたときも、設定はそれに合わせます）。ブラウザ版では大きさはページが決めるため、FPS の表示だけを変えられます。

最近使った ROM・ROM のフォルダ・画面の設定は、OS の設定フォルダ（macOS は `~/Library/Application Support/nes-go/config.json`、Windows は `%AppData%\nes-go\config.json`、Linux は `~/.config/nes-go/config.json`）に保存します。メニューは日本語で表示し、日本語のファイル名もそのまま出ます（フォントは [M PLUS 1p](pkg/frontend/fonts/mplus1p/README.md)。収録されていない一部の漢字や記号は □ になります）。

macOS では署名していないため、初回は次のコマンドで隔離属性を外してから実行してください。

```
xattr -d com.apple.quarantine ./nes-go
./nes-go                    # メニューから ROM を選ぶ
./nes-go <ROMファイルのパス>  # すぐに ROM を動かす
```

Windows では `nes-go.exe` をダブルクリックするとメニューから始まります。コマンドプロンプトか PowerShell から ROM のパスを引数にして起動すると、すぐに ROM を動かします。

```
nes-go.exe <ROMファイルのパス>
```

### AI（Claude など）に操作させる（MCP）

`-mcp` を付けて起動すると、MCP（Model Context Protocol）で AI がウィンドウを操作できるようになります。AI ができるのは人間がウィンドウでできることだけです（画面を見る・コントローラーのボタンを押す・メニューの各項目）。RAM を読む・1 フレームずつ進めるといったデバッグ向けの操作はありません（それらは `cmd/nes-headless` で行います）。待ち受けるのは同じ PC の中（localhost）からの接続だけです。

```
./nes-go -mcp localhost:8765                    # メニューから始める
./nes-go -mcp localhost:8765 <ROMファイルのパス>  # すぐに ROM を動かす（-mcp は ROM のパスより前に書く）
```

Claude Code からは次のコマンドで登録します（URL の末尾は何でもかまいません）。

```
claude mcp add --transport http nes-go http://localhost:8765/mcp
```

| ツール | 人間の操作で言うと |
|---|---|
| `screenshot` | ウィンドウを見る（ゲーム画面の PNG と、ROM・一時停止中か・メニューの項目・メッセージ・入力スクリプトの進み具合） |
| `press_buttons` | ボタンを押して離す（押す長さはミリ秒で指定。離したあとの画面を返す） |
| `hold_buttons` | ボタンを押しっぱなしにする・離す |
| `pause` / `resume` | メニューを開いて一時停止する・ゲームに戻る |
| `open_rom` / `list_roms` | ROM を開く・「最近使った ROM」と「ROM のフォルダ」を見る |
| `power_cycle` | 電源を入れ直す |
| `play_script` / `stop_script` | 入力スクリプトを再生する・止める |
| `save_state` / `list_states` / `load_state` | 状態を保存する・保存した状態を見る・読み込む（入力スクリプトの再生も選べる） |

ゲームは AI が考えているあいだも止まらずに進みます（止めたいときは AI が `pause` を使います）。キーボードと AI のボタンはどちらも効き、AI が操作しているあいだはウィンドウの右下に「AI 操作中」と AI が押しているボタンが出ます。ブラウザ版では使えません。

Linux 版は GL / X11 のライブラリ（`libgl1`・`libx11-6` など。デスクトップ環境なら通常入っている）が必要です。音を鳴らすには PulseAudio（または ALSA）が動いている必要があります。オーディオデバイスが無い環境では起動時にエラーで止まります（ソースからビルドする場合は `cmd/nes-go/main.go` の `ENABLE_AUDIO` を `false` にすると音なしで動きます）。

ブランチ（master・作業ブランチ）へ push するたびにスナップショットもビルドされ、Actions の実行結果ページの Artifacts（`nes-go`）から取得できます。

## リリース手順

`v*` 形式のタグを push すると、GitHub Actions（ubuntu ランナー）上で GoReleaser が動き、GitHub Release にバイナリが登録されます。あわせてブラウザ版が GitHub Pages に置かれます（最初に要るリポジトリの設定は [contributing.md](docs/development/contributing.md#リリース)）。

```
git tag v0.1.0
git push origin v0.1.0
```

## よく使いそうなコマンド

```
# 実行（ROM を省くとメニューから選ぶ。-mcp localhost:8765 で AI が MCP で操作できるようにする）
go run ./cmd/nes-go [-mcp localhost:8765] [ROMファイルのパス]

# 画面を出さずに動かし、入力スクリプトどおりに押して PNG を保存する（docs/development/contributing.md の「実 ROM での動作確認」）
go run ./cmd/nes-headless -input <入力スクリプト> -shot-every 60 -out /tmp/shots <ROMファイルのパス>
# 動かした様子を画面と音の入った MP4 で保存する（ffmpeg が必要）
go run ./cmd/nes-headless -input <入力スクリプト> -video /tmp/play.mp4 <ROMファイルのパス>
# 600 フレーム目の状態を保存し、そこから別の入力スクリプトを再生する（形式は docs/development/state-format.md）
go run ./cmd/nes-headless -input <入力スクリプト> -frames 600 -save-state /tmp/start.json <ROMファイルのパス>
go run ./cmd/nes-headless -load-state /tmp/start.json -input <続きの入力スクリプト> -shot-every 60 -out /tmp/shots <ROMファイルのパス>

# テスト（Linux では GL/X11 の開発ライブラリが必要。CI と同じ手順は .github/workflows/test.yml）
go test ./...
# エミュレータ本体だけなら、GL/X11 が無くても cgo なしでテストできる
make test-core

# フォーマット
gofmt -w .

# 開発ルールのチェック（gofmt・vet・golangci-lint・モック差分・go mod tidy 差分）
make check

# 自作のテスト ROM（test/roms/input-test）のソースを変えたら作り直し、一致を確かめる（cc65 が要る。make check には含まない）
make roms
make check-roms

# ビルド
go build -o {出力ファイル名} {ビルド対象のmain.go}

# ブラウザ版を build/web に作り、手元で配って http://localhost:8000/ で見る
make web
python3 -m http.server -d build/web 8000
```
