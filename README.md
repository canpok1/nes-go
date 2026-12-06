# nes-go

Go で書かれた NES（ファミコン）エミュレータ。開発ルールは [docs/development/](docs/development/) を参照してください。

## ビルド済みバイナリで動かす

[Releases](https://github.com/canpok1/nes-go/releases) から環境に合うファイルをダウンロードして展開します。

| 環境 | ファイル |
|---|---|
| macOS（Apple Silicon） | `nes-go_<version>_macos_arm64.tar.gz` |
| macOS（Intel） | `nes-go_<version>_macos_x86_64.tar.gz` |
| Windows | `nes-go_<version>_windows_x86_64.zip`（ARM 版は `windows_arm64`） |
| Linux（x86_64） | `nes-go_<version>_linux_x86_64.tar.gz` |

キー操作：A＝A、B＝B、Shift＝SELECT、Space＝START、矢印キー＝十字キー。

macOS では署名していないため、初回は次のコマンドで隔離属性を外してから実行してください。

```
xattr -d com.apple.quarantine ./nes-go
./nes-go <ROMファイルのパス>
```

Windows では、コマンドプロンプトか PowerShell から ROM のパスを引数にして起動します（ダブルクリックでは ROM を指定できず、何も表示されずに終了します）。

```
nes-go.exe <ROMファイルのパス>
```

Linux 版は GL / X11 のライブラリ（`libgl1`・`libx11-6` など。デスクトップ環境なら通常入っている）が必要です。音を鳴らすには PulseAudio（または ALSA）が動いている必要があります。オーディオデバイスが無い環境では起動時にエラーで止まります（ソースからビルドする場合は `cmd/nes-go/main.go` の `ENABLE_AUDIO` を `false` にすると音なしで動きます）。

ブランチ（master・作業ブランチ）へ push するたびにスナップショットもビルドされ、Actions の実行結果ページの Artifacts（`nes-go`）から取得できます。

## リリース手順

`v*` 形式のタグを push すると、GitHub Actions（ubuntu ランナー）上で GoReleaser が動き、GitHub Release にバイナリが登録されます。

```
git tag v0.1.0
git push origin v0.1.0
```

## よく使いそうなコマンド

```
# 実行
go run ./cmd/nes-go <ROMファイルのパス>

# 画面を出さずに動かし、入力スクリプトどおりに押して PNG を保存する（docs/development/contributing.md の「実 ROM での動作確認」）
go run ./cmd/nes-headless -input <入力スクリプト> -shot-every 60 -out /tmp/shots <ROMファイルのパス>
# 動かした様子を画面と音の入った MP4 で保存する（ffmpeg が必要）
go run ./cmd/nes-headless -input <入力スクリプト> -video /tmp/play.mp4 <ROMファイルのパス>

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
```
