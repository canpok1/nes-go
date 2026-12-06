# 開発者向け情報

## 前提条件

- Go: `go.mod` は `go 1.13` のままだが、CI は `go-version: stable`（最新の安定版）で動かしている。手元も最新の安定版でよい
- ebiten v1.10.2 が cgo で GL / X11（macOS では Cocoa）を使うため、C コンパイラが要る
- Linux では次のパッケージが要る（CI と同じ）

  ```bash
  sudo apt-get install -y libgl1-mesa-dev xorg-dev xvfb
  ```

## よく使うコマンド

開発ルールのチェックは `Makefile` にまとめてあり、CI も同じターゲットを使う。golangci-lint と mockgen は `go run パッケージ@バージョン` で動かすので、事前のインストールは要らない（初回だけビルドに時間がかかる）。

```bash
# 実行（引数に ROM のパス）
go run ./cmd/nes-go <ROMファイルのパス>

# nestest を $C000 から実行して実行ログを出す（リポジトリのルートで実行する）
go run ./cmd/cpu-test

# テスト以外のチェックをまとめて実行（check-fmt・vet・lint・check-mock・check-tidy）
make check

# チェックとテストをすべて
make

# 個別に
make fmt         # gofmt -w .
make check-fmt   # gofmt されていないファイルがあれば失敗
make vet         # go vet ./...
make lint        # golangci-lint（設定は .golangci.yml）
make mock        # pkg/domain の interface からモックを作り直す
make check-mock  # モックを作り直して差分が出たら失敗
make check-tidy  # go mod tidy で差分が出たら失敗
make test        # go test ./...（Linux では xvfb-run -a を付ける）

# 特定のテストだけ
go test ./pkg/impl/component/ -run TestCPUStatusRegisterUpdateN              # macOS
xvfb-run -a go test ./pkg/impl/component/ -run TestCPUStatusRegisterUpdateN  # Linux
```

- `check-mock` と `check-tidy` は、作り直したモックや整理した `go.mod` / `go.sum` を作業ツリーに残す。差分が出たら中身を確かめてコミットする
- golangci-lint v2.15.0 は Go 1.26 以上を要する。手元の Go が古くても、Go のツールチェーン自動切り替えで新しい Go が取得される
- Linux で `make lint` と `make test` を動かすには、前提条件の GL / X11 ライブラリが要る（ebiten v1 の cgo を型検査・ビルドするため）

Linux でテストに `xvfb-run` が要るのは、ebiten v1 がパッケージの初期化時にウィンドウシステムを要求し、`pkg/impl` を import するテスト（`test/it`）が起動できないため。

README にある `go run cmd/sample/main.go` は古い記述で、`cmd/sample` は存在しない。

## 開発ルールを強制するツール

| ツール | 何を守らせるか | 設定 |
|---|---|---|
| golangci-lint の depguard | レイヤー間の依存ルール（[architecture.md](./architecture.md#依存方向)） | `.golangci.yml` |
| golangci-lint の forbidigo | `fmt.Errorf`・標準の `errors.New`・`fmt.Print*`・標準の `log` を使わない（[coding-rules.md](./coding-rules.md)） | `.golangci.yml` |
| golangci-lint の基本セット | errcheck・govet・ineffassign・staticcheck・unused・misspell、gofmt | `.golangci.yml` |
| `make check-mock` | interface を変えたらモックを作り直す（[testing.md](./testing.md#モックの作り直し)） | `Makefile` |
| `make check-tidy` | `go.mod` / `go.sum` を整理しておく | `Makefile` |
| Claude Code のフック | Claude が編集した `.go` に gofmt をかける。master 上での `git commit` を止める | `.claude/settings.json`・`.claude/hooks/` |

導入前からある違反は、いったん報告しないようにしている（直すのは別の PR）。

- golangci-lint：`.golangci.yml` の `new-from-rev` で、導入時点の master（PR #3 のマージコミット）より後に追加・変更した行だけを報告する。既存の行を書き換えると、その行の既存の違反も報告される
- `check-mock`・`check-tidy`：CI では失敗しても警告（`::warning::`）に留めている
- 既存の違反の一覧は [roadmap.md](./roadmap.md#ツールで見つかっている既存の違反)。直したら `new-from-rev` と CI の警告扱いを外す

Claude Code のフックは `jq` を使う（macOS 15 以降は標準で入っている）。

## CI

`.github/workflows/` に3つある。

| ワークフロー | ランナー | 内容 |
|---|---|---|
| `test.yml` | ubuntu-latest | 全ブランチの push で、`make check-fmt` → `go vet ./...` → `make lint` → `make check-mock`（いまは警告のみ）→ `make check-tidy`（いまは警告のみ）→ `make test` |
| `pr-checklist.yml` | ubuntu-latest | PR の作成・本文の編集・push・ドラフト解除のたびに、ドラフトでない PR の本文に、テンプレートの「PR作成者向けチェックリスト」の項目がすべてあり、すべてチェックされているか確かめる。節や項目が無い、チェックが残っている、のどれでも失敗する（[review.md](./review.md)） |
| `release.yml` | macos-latest | GoReleaser（全ブランチの push と `v*` タグ）。ブランチ push ではスナップショットをビルドし Artifacts（`nes-go-macos`）に添付、`v*` タグの push で GitHub Release に登録 |

- `test.yml` は `new-from-rev` のために `fetch-depth: 0` で全履歴を取得している
- macOS 向けは amd64 のみ（`.goreleaser.yaml`）。ebiten v1.10.2 は darwin/arm64 でビルドできないため。Apple Silicon では Rosetta 2 で動かす
- PR を出す前に、手元で `make check` と `make test` を通しておく

## リリース

`v*` 形式のタグを push すると GitHub Release にバイナリが登録される。

```bash
git tag v0.1.0
git push origin v0.1.0
```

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
