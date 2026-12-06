# 開発者向け情報

## 前提条件

- Go: `go.mod` は `go 1.13` のままだが、CI は `go-version: stable`（最新の安定版）で動かしている。手元も最新の安定版でよい
- ebiten v1.10.2 が cgo で GL / X11（macOS では Cocoa）を使うため、C コンパイラが要る
- Linux では次のパッケージが要る（CI と同じ）

  ```bash
  sudo apt-get install -y libgl1-mesa-dev xorg-dev xvfb
  ```

## よく使うコマンド

```bash
# 実行（引数に ROM のパス）
go run ./cmd/nes-go <ROMファイルのパス>

# nestest を $C000 から実行して実行ログを出す
go run ./cmd/cpu-test

# フォーマット確認（出力があれば NG）
gofmt -l .
# フォーマット修正
gofmt -w .

# 静的解析
go vet ./...

# テスト
go test ./...              # macOS
xvfb-run -a go test ./...  # Linux（画面の代わりに Xvfb を使う）

# 特定のテストだけ
xvfb-run -a go test ./pkg/impl/component/ -run TestCPUStatusRegisterUpdateN
```

Linux でテストに `xvfb-run` が要るのは、ebiten v1 がパッケージの初期化時にウィンドウシステムを要求し、`pkg/impl` を import するテスト（`test/it`）が起動できないため。

README にある `go run cmd/sample/main.go` は古い記述で、`cmd/sample` は存在しない。

## CI

`.github/workflows/` に2つある。どちらも全ブランチの push で動く。

| ワークフロー | ランナー | 内容 |
|---|---|---|
| `test.yml` | ubuntu-latest | `gofmt -l .` が空であること → `go vet ./...` → `xvfb-run -a go test ./...` |
| `release.yml` | macos-latest | GoReleaser。ブランチ push ではスナップショットをビルドし Artifacts（`nes-go-macos`）に添付、`v*` タグの push で GitHub Release に登録 |

- macOS 向けは amd64 のみ（`.goreleaser.yaml`）。ebiten v1.10.2 は darwin/arm64 でビルドできないため。Apple Silicon では Rosetta 2 で動かす
- PR を出す前に、手元で `test.yml` と同じ3つ（gofmt・vet・test）を通しておく

## リリース

`v*` 形式のタグを push すると GitHub Release にバイナリが登録される。

```bash
git tag v0.1.0
git push origin v0.1.0
```

## ブランチと PR

- デフォルトブランチは `master`
- 作業ブランチを切って PR を出し、`master` へマージする（PR #1・#2 はこの形で、スカッシュマージによりコミットの件名に `(#番号)` が付いている）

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
