# 開発ルールのチェックは CI（.github/workflows/test.yml）もこのターゲットを使う

GOLANGCI_LINT_PKG := github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
GOLANGCI_LINT     := go run $(GOLANGCI_LINT_PKG)
MOCKGEN       := go run go.uber.org/mock/mockgen@v0.6.0

# エミュレータ本体（ebiten に依存しないパッケージ）。cgo なし・画面なしでテストできる
# ebiten を使ってよい pkg/frontend と cmd 以外のすべて（新しいパッケージは自動で含まれる）
CORE_PKGS = $(shell go list ./... | grep -v -e '^nes-go/cmd/' -e '^nes-go/pkg/frontend')

.PHONY: all check fmt check-fmt vet lint mock check-mock check-tidy test test-core roms check-roms web lint-web

all: check test

# テスト以外のチェックをまとめて実行する
check: check-fmt vet lint lint-web check-mock check-tidy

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

# ブラウザ版（GOOS=js）でだけビルドするファイル（*_js.go）も vet と golangci-lint にかける。
# go run では golangci-lint 自体が js 向けにビルドされてしまうので、build/bin に入れてから GOOS を付けて動かす
lint-web:
	GOOS=js GOARCH=wasm go vet ./...
	GOBIN=$(CURDIR)/build/bin go install $(GOLANGCI_LINT_PKG)
	GOOS=js GOARCH=wasm $(CURDIR)/build/bin/golangci-lint run ./...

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

# 自作のテスト ROM をソースからビルドする（cc65 の ca65 / ld65 が要る。brew install cc65 / apt install cc65）
INPUT_ROM_DIR = test/roms/input-test
roms:
	ca65 -o $(INPUT_ROM_DIR)/input.o $(INPUT_ROM_DIR)/input.s
	ld65 -C $(INPUT_ROM_DIR)/nrom.cfg -o $(INPUT_ROM_DIR)/input.nes $(INPUT_ROM_DIR)/input.o
	rm -f $(INPUT_ROM_DIR)/input.o

# テスト ROM を作り直して差分が出たら失敗する（ソースを変えたのに .nes をコミットしていない）
check-roms: roms
	@git diff --exit-code -- $(INPUT_ROM_DIR)/input.nes || \
	(echo "$(INPUT_ROM_DIR)/input.nes がソースと一致していません。make roms の結果をコミットしてください"; exit 1)

# ブラウザ版（WebAssembly）を build/web に作る。GitHub Pages へはリリースのときに .github/workflows/release.yml が置く。
# WEB_VERSION はページに出す版（省略すると dev）。手元で見るには build/web を HTTP で配る（例: python3 -m http.server -d build/web）
WEB_DIR     = build/web
WEB_VERSION ?= dev
web:
	mkdir -p $(WEB_DIR)
	cp web/game.html $(WEB_DIR)/
	sed 's|__VERSION__|$(WEB_VERSION)|' web/index.html > $(WEB_DIR)/index.html
	install -m 644 "$$(go env GOROOT)/lib/wasm/wasm_exec.js" $(WEB_DIR)/
	GOOS=js GOARCH=wasm go build -trimpath -ldflags "-s -w" -o $(WEB_DIR)/nes-go.wasm ./cmd/nes-go
