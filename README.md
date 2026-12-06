# nes-go

Go で書かれた NES（ファミコン）エミュレータ。開発ルールは [docs/development/](docs/development/) を参照してください。

## macOS で動かす（ビルド済みバイナリ）

[Releases](https://github.com/canpok1/nes-go/releases) から `nes-go_<version>_macos_x86_64.tar.gz` をダウンロードして展開します。
Intel 向けのバイナリですが、Apple Silicon の Mac でも Rosetta 2 で動きます（初回起動時に Rosetta のインストールを求められることがあります）。
署名していないため、初回は次のコマンドで隔離属性を外してから実行してください。

```
xattr -d com.apple.quarantine ./nes-go
./nes-go <ROMファイルのパス>
```

ブランチ（main・作業ブランチ）へ push するたびにスナップショットもビルドされ、Actions の実行結果ページの Artifacts（`nes-go-macos`）から取得できます。

## リリース手順

`v*` 形式のタグを push すると、GitHub Actions（macOS ランナー）上で GoReleaser が動き、GitHub Release にバイナリが登録されます。

```
git tag v0.1.0
git push origin v0.1.0
```

## よく使いそうなコマンド

```
# 実行
go run ./cmd/nes-go <ROMファイルのパス>

# テスト（Linux では GL/X11 の開発ライブラリと Xvfb が必要。CI と同じ手順は .github/workflows/test.yml）
go test ./...          # macOS
xvfb-run -a go test ./...  # Linux

# フォーマット
gofmt -w .

# 開発ルールのチェック（gofmt・vet・golangci-lint・モック差分・go mod tidy 差分）
make check

# ビルド
go build -o {出力ファイル名} {ビルド対象のmain.go}
```
