# 開発ルールのチェックは CI（.github/workflows/test.yml）もこのターゲットを使う

GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
MOCKGEN       := go run github.com/golang/mock/mockgen@v1.4.0

# エミュレータ本体（ebiten に依存しないパッケージ）。cgo なし・画面なしでテストできる
# ebiten を使ってよい pkg/frontend と cmd 以外のすべて（新しいパッケージは自動で含まれる）
CORE_PKGS = $(shell go list ./... | grep -v -e '^nes-go/cmd/' -e '^nes-go/pkg/frontend')

.PHONY: all check fmt check-fmt vet lint mock check-mock check-tidy test test-core

all: check test

# テスト以外のチェックをまとめて実行する
check: check-fmt vet lint check-mock check-tidy

# フォーマットを直す
fmt:
	gofmt -w .

# フォーマットされていないファイルがあれば失敗する
check-fmt:
	@files=$$(gofmt -l .); \
	if [ -n "$$files" ]; then echo "gofmt されていないファイル:"; echo "$$files"; exit 1; fi

vet:
	go vet ./...

# golangci-lint（depguard によるレイヤー間の依存ルール・forbidigo・基本セット）。設定は .golangci.yml
lint:
	$(GOLANGCI_LINT) run ./...

# pkg/domain の interface からモックを作り直す
mock:
	$(MOCKGEN) -source=pkg/domain/interfaces.go -destination=pkg/mock_domain/mocks.go -package=mock_domain
	$(MOCKGEN) -source=pkg/domain/pad.go -destination=pkg/mock_domain/pad.go -package=mock_domain

# モックを作り直して差分が出たら失敗する（interface を変えたのにモックを作り直していない）
check-mock: mock
	@git diff --exit-code -- pkg/mock_domain || \
	(echo "pkg/mock_domain が interface と一致していません。make mock の結果をコミットしてください"; exit 1)

# go mod tidy で差分が出たら失敗する
check-tidy:
	go mod tidy
	@git diff --exit-code -- go.mod go.sum || \
	(echo "go.mod / go.sum が整理されていません。go mod tidy の結果をコミットしてください"; exit 1)

# エミュレータ本体を cgo なしでテストしてから、すべてのパッケージをテストする
# （pkg/frontend と cmd のビルドに ebiten の cgo が要る）
test: test-core
	go test ./...

# エミュレータ本体だけ。GL / X11 の開発ライブラリが無くても動く
test-core:
	CGO_ENABLED=0 go test $(CORE_PKGS)
