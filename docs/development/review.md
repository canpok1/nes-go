# 自己レビュー

PR はすべて、実装者が自分でレビューしてからレビュー待ちにする。CI でのレビュー（自動レビューボット）は使わない。

## ルール

1. PR は **ドラフトで作る**
2. 自己レビューをして、指摘に対応する（手順は下）
3. PR 本文の「PR作成者向けチェックリスト」（`.github/pull_request_template.md`）を **すべてチェック** する
4. すべてチェックしてから、ドラフトを解除してレビュー待ちにする

ドラフトを解除すると、CI の `pr-checklist`（`.github/workflows/pr-checklist.yml`、判定は `.github/scripts/check_pr_checklist.py`）が本文を確かめ、次のどれかに当てはまると失敗する。本文を編集すると、もう一度確かめる。

- 「## PR作成者向けチェックリスト」の節が無い（テンプレートを使わずに書いた、節ごと消した）
- テンプレートにある項目が本文に無い（項目を消した）。本文の項目は、テンプレートの文言で始まっていればよく、後ろに理由を書き足してよい
- チェックされていない項目がある（テンプレートに無い項目を書き足した場合も含む）

- GitHub の仕組み上、ドラフトの解除そのものは止められない。また、ワークフローの `GITHUB_TOKEN` では PR をドラフトに戻せない（試したところ `convertPullRequestToDraft` が `Resource not accessible by integration` で拒否された）
- `pr-checklist` が失敗している PR をマージできないようにするには、master のブランチ保護（またはルールセット）で、`pr-checklist` ワークフローのチェック `checklist` を必須にする

- 該当しない項目は、理由を本文に書いたうえでチェックする（例: 「ドキュメントのみの変更のためテスト不要」）
- チェックリストの項目は削らない。項目を変えたいときは、テンプレートとこのドキュメントを変える PR を出す

## 自己レビューの手順

### 1. ツールのチェック

`make check` と `make test` を実行する（導入前からある `check-mock`・`check-tidy` の失敗は [roadmap.md](./roadmap.md#ツールで見つかっている既存の違反) の既知の違反。作り直されたモックや `go.sum` の差分は、その修正の PR でなければコミットしない）。

### 2. レビュー

次の5つを **同時に** 動かす。観点はリポジトリのルートの [REVIEW.md](../../REVIEW.md) に書いてあり、それぞれが自分の担当の節だけを見る。

| レビュー | 担当する REVIEW.md の節 | 中身 |
|---|---|---|
| `/code-review`（Claude Code の組み込みコマンド） | NES の仕様の観点（とバグ全般） | 差分のバグを探す |
| `nes-spec-reviewer` エージェント | NES の仕様の観点 | docs/spec/ の仕様要約（と出典の NESdev Wiki）との食い違い |
| `coding-rule-reviewer` エージェント | コーディング規約の観点 | エラーの包み方、CPU 命令の4か所、recorder、PPU の修正先、置き場所 |
| `test-reviewer` エージェント | テストの観点 | テストの有無、テーブル駆動・ケース名 |
| `doc-sync-reviewer` エージェント | ドキュメントの観点 | docs・`.claude/rules/`・CLAUDE.md・REVIEW.md・README の更新漏れ |

Claude Code に頼むときは「自己レビューして」と言えばよい（CLAUDE.md にこの手順を書いてある）。エージェントの定義は `.claude/agents/` にある。観点を1つの大きなレビューにまとめず分けているのは、観点が多いと見落としが出やすいため。NES の仕様を `/code-review` と `nes-spec-reviewer` の両方が見るのは、`/code-review` が master にマージされた REVIEW.md しか読まず、作業ツリーの docs/spec/ を根拠にする保証が無いため。

### 3. 指摘への対応

指摘を確かめて、正しいものは直す。直したら、もう一度レビューする。対応しない指摘は、理由を PR 本文に書く。対応し終えたら、チェックリストの「自己レビューを実施し、指摘に対応した」にチェックを付ける。

Claude Code を使わずに実装したときは、REVIEW.md の観点で `git diff origin/master...HEAD` を読む。

## REVIEW.md について

`REVIEW.md` は Claude Code の機能で決まっているファイル名で、リポジトリのルートに置く。

- `/code-review` は **デフォルトブランチ（master）にマージされた** REVIEW.md を読む。作業ブランチでの変更は、マージするまで効かない。読んだかどうかは、レビュー結果の冒頭の「Followed REVIEW.md from the default branch at …」の1行で分かる（[参考記事](https://note.com/claudecode_lab/n/nb936d795912d)。公式ドキュメントの[ローカルレビューのページ](https://code.claude.com/docs/en/code-review-local)には「読まない」とあるが、新しい版では読む）
- 自己レビュー用のエージェントは、作業ツリーの REVIEW.md を手順の中で読む
- GitHub の Code Review（管理された自動レビュー）も読むが、このリポジトリでは使っていない

観点を変えるときは REVIEW.md を変え、エージェントの定義（`.claude/agents/`）やこのドキュメントと食い違わないようにする。
