# パッケージ構成と依存方向

このドキュメントは、現行コード（`master`）から読み取れる構成をまとめたもの。読み取れない部分は「推測」と明記する。

## パッケージ構成

```
cmd/nes-go/           本体。ebiten のウィンドウで、メニューから選んだ ROM（引数があればその ROM）を動かす。
                      -mcp を付けると pkg/mcpserver を localhost で立て、AI が人間と同じ操作をできるようにする（mcp_other.go。ブラウザ版は mcp_js.go で断る）。
                      GOOS=js でビルドするとブラウザ版になる（platform_js.go・platform_other.go で設定の置き場所と ROM の開き方を分ける）
cmd/cpu-test/         nestest.nes を $C000 から実行する確認用
cmd/nes-headless/     画面を出さずに ROM を動かす確認用。入力スクリプトでパッドを押し、指定フレームの画面を PNG で、音を WAV で、画面と音を MP4 で、状態を JSON で保存する。保存した状態から始めることもできる
pkg/domain/           NES 全体のループ（NES 構造体）、interface 定義、iNES ヘッダの解析、VRAM、
                      定数表（オペコード表・パレット）、実行ログ（Recorder）、状態のファイルの保存・読み込み（state.go。形式は state-format.md）
pkg/impl/             domain の interface の実装
  bus.go              CPU / PPU から見たメモリマップ
  cpu.go              CPU（命令のフェッチ・デコード、NMI / IRQ）
  apu.go              APU（矩形波・三角波・ノイズ・DMC・フレームカウンタ・長さカウンタ・$4015 / $4017、音のサンプルの生成）
  ppu2.go             PPU（ドット単位）
  state.go            CPU・PPU・APU・Bus の状態の保存・読み込み（形式は state-format.md）
pkg/impl/component/   CPU / PPU / APU の内部部品（レジスタ、PPU 内部レジスタ v/t/x/w、
                      BG / スプライトの制御（BG のシフトレジスタ、OAM を含む）、APU のフレームカウンタ・長さカウンタ・エンベロープ・矩形波・三角波・ノイズ・DMC・ミキサー・48 kHz への間引き）、
                      部品の状態の取り出しと戻し（state.go）
pkg/impl/instruction/ CPU 命令。1命令1ファイル
pkg/frontend/         描画・入力・音。ebiten を使う（cmd だけが使う）
  renderer.go         ebiten による描画（domain.Renderer の実装）
  pad.go              ebiten のキー入力によるパッド（domain.Pad の実装）
  audio.go            ebiten の audio による音の再生（domain.AudioSink の実装）。リングバッファでエミュレータの速さを音声に合わせる
  app.go              ウィンドウ（ebiten.Game の実装）。ゲームの画面にメニューを重ねて描き、キー・マウス・ドラッグ&ドロップを pkg/launcher に渡す
  touch.go            タッチ操作。横長の画面の中央にゲーム画面、左に十字キー、右に SELECT・START と B・A を置き、指の位置をパッドのボタン（touchPad）と
                      メニューの操作に直す。touch_draw.go がコントローラーを描く。一度でも画面を触るか、指で操作する端末のブラウザ版で有効になる
  display.go          画面の設定（ウィンドウの大きさ・フルスクリーン）を、変わったときだけ ebiten のウィンドウに反映する。OS の操作でフルスクリーンが変わったら設定に合わせる
  font.go             メニューの文字のフォント（fonts/ を go:embed で埋め込む）の読み込みと、描いた幅での文字列の切り詰め
  fonts/mplus1p/      同梱フォント M PLUS 1p（SIL Open Font License 1.1。入手元とライセンス文も置く）
  browser_js.go       ブラウザ版だけ。localStorage（launcher.Storage の実装）と、ページのファイルを選ぶ画面から届くファイルの受け取り、ファイルのダウンロード（SaveFile）、指で操作する端末かの判定（IsTouchDevice）
  audio_js.go・audio_other.go  音のリングバッファの上限（ブラウザとデスクトップで違う）
pkg/launcher/         ROM を選ぶメニューの中身と、選んだ ROM を動かす NES の開始・一時停止・停止。最近使った ROM・画面の設定（ウィンドウの大きさ・フルスクリーン・FPS の表示）の保存。
                      ブラウザ版（BrowserOptions）では ROM を中身で受け取り、設定と最近使った ROM の中身を Storage に置く。
                      ゲーム中の入力スクリプトの再生（pkg/headless の PlaybackPad）と、状態の保存・読み込みの指示（state.go。ブラウザ版の保存は BrowserOptions.SaveFile）。ebiten を使わない（cmd/nes-go が使う。画面なしでテストできる）
                      AI など外から人間と同じ操作を頼む窓口 Remote（remote.go。ボタン・画面の写し・メニューの各項目。ゲームループの Update の中で順に行う）
pkg/mcpserver/        AI（Claude など）が MCP（公式 Go SDK）で、人間がウィンドウでできる操作（画面を見る・ボタン・メニューの各項目）だけを行うサーバー。
                      launcher.Remote を Controller として受け取る。RAM を読む・フレーム単位の操作は出さない（デバッグは cmd/nes-headless）。ebiten も pkg/domain も使わない
pkg/headless/         画面を出さない Renderer と、入力スクリプトどおりに押す Pad、音を WAV に溜める AudioSink、画面と音を ffmpeg で MP4 にする VideoWriter。ebiten を使わない
                      （cmd/nes-headless とテストが使う）。手の操作と入力スクリプトの再生を切り替える PlaybackPad（pkg/launcher が使う）
pkg/log/              ログ出力（レベル付き、printf 形式）
pkg/mock_domain/      MockGen で生成した domain の interface のモック
test/it/              結合テスト（nestest の実行ログ照合など）
test/roms/            テスト用 ROM（hello-world、nestest、自作の入力テスト ROM、AccuracyCoin）
web/                  ブラウザ版のページ（make web が build/web に WebAssembly と一緒に置く）
```

## 依存方向

import 文から読み取れる依存は次のとおり。

```
cmd/* ──→ pkg/impl ──→ pkg/impl/instruction ──→ pkg/impl/component ──→ pkg/domain ──→ pkg/log
   │             └──────────────────────────────→ pkg/impl/component
   ├────→ pkg/frontend ──→ ebiten
   │            ├────────────────────────────────────────────────────→ pkg/domain, pkg/log
   │            └──→ pkg/launcher
   ├────→ pkg/launcher ──────────────────────────────────────────────→ pkg/domain, pkg/log
   │            └──→ pkg/headless
   ├────→ pkg/mcpserver ──→ pkg/launcher, MCP の Go SDK（github.com/modelcontextprotocol/go-sdk）
   └────→ pkg/headless ──────────────────────────────────────────────→ pkg/domain
```

- `pkg/domain` は標準ライブラリと `pkg/log` だけに依存している。ebiten にも `pkg/impl` にも依存しない
- `pkg/impl/component` は `pkg/domain` だけに依存している
- ebiten を import しているのは `pkg/frontend`・`cmd/*` だけ。エミュレータ本体（`pkg/domain`・`pkg/impl` 配下・`test/`）は ebiten に依存しないので、cgo も GL / X11 も画面も無しでテストできる（`make test-core`）
- `pkg/frontend` を import するのは `cmd/*` だけ。エミュレータ本体は `domain.Renderer`・`domain.Pad` の interface を通して使う

この形を崩さない。特に次は入れない。

- `pkg/domain` から `pkg/impl` 配下や ebiten への import
- `pkg/impl` 配下から ebiten や `pkg/frontend` への import
- `pkg/frontend` から `pkg/impl` 配下への import
- `pkg/headless` から `pkg/impl` 配下・`pkg/frontend`（ebiten）への import
- `pkg/launcher` から `pkg/impl` 配下・`pkg/frontend`（ebiten）への import。NES の部品は `cmd/nes-go` が `launcher.MachineFactory` で組み立てて渡す
- `pkg/mcpserver` から `pkg/impl` 配下・`pkg/frontend`（ebiten）・`pkg/domain` への import。AI に出すのは人間と同じ操作だけなので、エミュレータの中身を見ない
- `pkg/mcpserver` と `cmd` 以外からの MCP の SDK の import

この依存ルールは golangci-lint の depguard で検査している（`.golangci.yml` の `depguard.rules`、`make lint`）。新しいパッケージを足すときは、ここと `.golangci.yml` の両方に置き場所と依存してよい先を書き足す。

なお `domain → impl` のような逆向きの import は、そもそも Go の import 循環としてコンパイルエラーになる。depguard が実際に効くのは、ebiten と `pkg/frontend` の使用箇所の制限と、これから足すパッケージの依存の向きである。

ブラウザの API（`syscall/js`）を使うのは `pkg/frontend` の `*_js.go` と `cmd/nes-go/platform_js.go` だけにする。ほかのパッケージはブラウザでも同じコードで動くようにし、違いは interface（`launcher.Storage`・`frontend.FileSource`）で受け取る。

ebiten（v2）を差し替えたり更新したりするときに書き換えるのは `pkg/frontend` と `cmd/*` だけで済む。ebiten を触るファイルをこの外に増やさない。

## 各パッケージの置き場所の目安

| パッケージ | 置くもの |
|---|---|
| `pkg/domain` | 複数の実装から使う型と定数（`Address`、`Mnemonic`、`AddressingMode`、`OpcodeProps`、`Screen`、`Palette` など）、interface（`CPU`・`PPU`・`APU`・`Bus`・`Renderer`・`Pad`・`AudioSink`）、ハードウェアに依存しないロジック（iNES ヘッダ解析、座標変換） |
| `pkg/impl` | interface の実装本体。コンストラクタは `NewCPU`・`NewBus`・`NewPPU2`・`NewAPU` のように **domain の interface 型を返す** |
| `pkg/impl/component` | `pkg/impl` の中だけで使う部品（コミット「implパッケージ外で使わないものをcomponentパッケージに集約」）。コンストラクタは具象型のポインタを返す（`NewCPURegisters() *CPURegisters`） |
| `pkg/frontend` | 描画・入力・音など、ebiten を使う domain の interface の実装（`Renderer`・`Pad`・`AudioSink`）。コンストラクタは domain の interface 型を返す |
| `pkg/headless` | 画面もキーボードも使わない domain の interface の実装（`Renderer`・`Pad`（`ScriptPad`・`PlaybackPad`）・`AudioSink`（`WAVSink`・`VideoWriter`））と入力スクリプトの解析。`PlaybackPad` は手で操作するパッドを包んで入力スクリプトの再生と切り替える（キーボードは包んだパッドが読む）。`VideoWriter` だけは PATH 上の ffmpeg を子プロセスで動かし、一時ファイルを作る。ebiten に依存しないので `make test-core` の対象になる。`Frame()` などを呼べるよう、コンストラクタは具象型のポインタを返す |
| `pkg/launcher` | メニューの画面の中身（項目・カーソル・スクロール）と操作、NES を回す goroutine の開始・一時停止・停止、入力スクリプトの読み込みと再生の指示、状態のファイルの保存・読み込みの指示（state.go）、設定ファイルと設定の画面（画面の設定は `Launcher.Display` で返し、`pkg/frontend` の `display.go` が変わったときだけウィンドウへ反映する）。ブラウザ版の設定（`BrowserOptions`）と、設定・ROM の中身の置き場所の interface（`Storage`）。外から人間と同じ操作を頼む窓口 `Remote`（remote.go。ボタン・画面の写し・メニューの各項目と「AI 操作中」の表示に使う状態）。描き方とキーの割り当て（フルスクリーンの F11 を含む）は `pkg/frontend`（`app.go`・`font.go`）が持つ |
| `pkg/mcpserver` | MCP のツールの定義と、ツールの入力を `Controller`（`launcher.Remote` が満たす）の呼び出しに直す処理。ミリ秒→フレーム数の換算・状態の文章化。`New` は SDK の `*mcp.Server` を返す |
| `pkg/impl/instruction` | CPU 命令。追加方法は [coding-rules.md](./coding-rules.md#cpu-命令の追加変更) |

## 実行フロー

1. `cmd/nes-go/main.go` が `frontend.App`（ウィンドウ）・`Pad`・`AudioSink`（`ENABLE_AUDIO` のとき）と、`Bus`・`CPU`・`PPU`・`APU` を組み立てて `domain.NES` を作る関数（`launcher.MachineFactory`）を作り、`launcher.Launcher` に渡す。引数に ROM があれば `Launcher.Open` ですぐに動かし、`App.Run` で ebiten のゲームループを始める。`-mcp <アドレス>`（localhost だけ）を付けると `pkg/mcpserver` の MCP サーバーを別の goroutine で立て、AI の操作を `Launcher.Remote()` に渡す（フラグは ROM のパスより前に書く。ほかの設定は `main.go` 冒頭の定数）
    - ROM を開くたびに（メニューで選ぶ・ドラッグ&ドロップ・電源を入れ直す）、`Launcher` は動いている NES を止めてから、`MachineFactory` で新しい `domain.NES` を作って `Setup` し、goroutine で `Run1Cycle` を回す。`AudioSink`（audio.Context はプロセスに1つ）と `Pad` は使い回す
    - メニューを開いているあいだは、`Launcher` が `Renderer` を包んだもの（`gatedRenderer`）が、フレームを渡したあとで待つので NES が一時停止する。止めるときは待っている `Render` がエラーを返し、goroutine が終わる。`Run1Cycle` のエラーや panic は goroutine の中で受け止め、メニューにメッセージを出す
    - 1P のパッドは `headless.PlaybackPad` で包んで渡す。メニューで入力スクリプトを選ぶと、次のフレームの区切り（`Pad.Load`）からスクリプトの入力を返し、最後まで再生すると手の操作に戻る（フレームの途中で入力の出どころを変えないため、`Play`・`Stop` は次の `Load` で切り替える）。「電源を入れたところから」は ROM を開き直してから最初のフレームで再生を始めるので、`cmd/nes-headless -input` と同じ入力になる。「いまから」はゲームの続きの次のフレームから始める
    - 状態の保存・読み込み（`Launcher.SaveState`・`LoadState`）は、メニューを開いて NES が一時停止しているあいだに、NES の goroutine で行う（`session.runPaused`）。NES は `gatedRenderer.Render` の中、つまりフレームを描き終えたところで待っているので、`NES.SaveState`・`LoadState` を呼べる。読み込んだら `PlaybackPad` の `Play`（入力スクリプトを選んだとき）か `Stop` を頼み、メニューを閉じる。再開した最初の `Pad.Load` から効くので、`cmd/nes-headless -load-state` と同じ入力になる。デスクトップでは ROM と同じフォルダに `ROM の名前-日時.json` で書き、ブラウザでは `BrowserOptions.SaveFile`（ページの `nesgoSaveFile` によるダウンロード）に渡す
    - MCP の操作（`launcher.Remote`）は、MCP サーバーの goroutine から関数を列に積み、ゲームループの `Launcher.Update` の最初にまとめて行う（メニューの操作と同じ goroutine なので、ロックが要らない）。AI のボタンは `remotePad` が手のパッドと OR して `PlaybackPad` の内側に渡すので、スクリプトの再生中は効かない（`Remote` も押す・押し続けるを断る）。押す時間はフレーム数に直し、`gatedRenderer.Render` が呼ぶ `Remote.frame` がフレームの区切りで離す。`Remote.frame` は画面の写し（`screenshot`）もとっておく
    - `NES.Run`（goroutine で `Run1Cycle` を回し、メインの goroutine で `Renderer.Run` を呼ぶ）は `cmd/nes-go` では使わない
    - 設定の置き場所と ROM の開き方は `setupPlatform`（`platform_other.go`・`platform_js.go`）が決める。ブラウザ版（`GOOS=js`）は `launcher.BrowserOptions` を渡し、ROM をパスではなく中身で受け取って（ドラッグ&ドロップ・ファイルを選ぶ画面 → `Launcher.DropFiles`）、`NES.SetupROM` で開く。設定と最近使った ROM の中身は localStorage に置く
2. `NES.Setup` が ROM を読み、`Bus.Setup` で各部品をつなぐ
3. `Run1Cycle` は `Launcher` の goroutine で回り、メインの goroutine は `App.Run`（ebiten のゲームループ）になる。エミュレータの速さは、音を鳴らすときは `frontend.AudioPlayer` が合わせる（APU が渡したサンプルがリングバッファの上限を超えると `AudioSink.Write` が再生の進みを待つ）。音を鳴らさないとき（`ENABLE_AUDIO = false`、またはオーディオを開けなかったとき）は、`Renderer.Render` が次のフレームの時刻まで待って実機の速さ（約 60.1fps）に合わせる。`Renderer.Render` は受け取ったフレームを保持する。ゲームループの `App.Draw` がそれを画面に描き、メニューを開いていれば重ねて描く（2つの goroutine の間はミューテックスで受け渡す）。`pkg/headless` の Renderer と `WAVSink` は待たないので、`cmd/nes-headless` は全速で走る（`-video` のときは `VideoWriter` が ffmpeg のエンコードを待つぶん遅くなる）
4. `Run1Cycle` は **CPU 1命令** 単位で進む。前の命令のサイクル数 × 3 だけ PPU を進める（命令粒度の同期で、サイクル単位ではない）。OAMDMA で CPU が止まるサイクル（513 / 514。get / put の区別に `APU.CPUCycles` を使う）と DMC の DMA のサイクル（APU が `Bus.AddStallCycles` で伝える）は、Bus が数えて `Bus.TakeStallCycles` で CPU の命令のサイクル数に足す
5. PPU が scanline 240 に達すると `Screen` を返し、描画する（`Renderer.Render`）。`Run1Cycle` は Render を呼んだところで返し（`NES.AtFrameEnd` が true）、次の `Run1Cycle` はパッドの状態を読む（1フレームに1回）ところから始める。このフレームの区切りで状態を保存・読み込みする（`NES.SaveState`・`LoadState`、[state-format.md](./state-format.md)）と、次のフレームの入力から効く。Render の中（メニューで一時停止しているあいだ）で保存・読み込みしてもよい
6. NMI は PPU → `Bus.SendNMI` → `CPU.ReceiveNMI` の立ち上がりで発火する
7. APU も `Run1Cycle` で前の命令のサイクル数だけ進む（`APU.Run`）。`$4000`〜`$4013`・`$4015`・`$4017` の書き込みと `$4015` の読み出しは Bus が APU へ渡す。フレーム割り込みは APU → `Bus.SendIRQ` → `CPU.ReceiveIRQ` で伝わり、CPU は IRQ 線が立っていて I = 0 なら命令の終わりで割り込む（レベルで受ける）
8. `NES.AudioSink` があれば、APU は CPU サイクルごとのミキサーの出力をそのサンプルレートに間引き、512 サンプルずつ `AudioSink.Write` に渡す（端数は `APU.FlushAudio` で渡す）。`pkg/headless` の `WAVSink` は溜めて WAV に書き出す（`cmd/nes-headless -wav`）。`VideoWriter` も音を溜め、フレームごとに ffmpeg へ流した映像と最後にまとめて MP4 にする（`cmd/nes-headless -video`）。`AudioSink` が無ければサンプルを作らない

## 実行ログ（Recorder）

`domain.Recorder` は CPU が1命令実行するたびに PC・オペランド・ニーモニック・レジスタ・PPU の dot / scanline・サイクル数を記録し、`String()` で nestest.log と同じ形式の1行を返す。

- nestest 照合テストはこの文字列を nestest.log と比べている。**形式を変えるとテストが壊れる**
- 各命令の `Execute` は `recorder.Mnemonic`・`Documented`・`AddressingMode`・`Data`（読み書きした値）を設定する責任を持つ
