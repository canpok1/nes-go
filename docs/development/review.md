# 自己レビュー

PR はすべて、実装者が自分でレビューしてからレビュー待ちにする。CI でのレビュー（自動レビューボット）は使わない。

## ルール

1. PR は **ドラフトで作る**
2. 自己レビューをして、指摘に対応する（手順は下）
3. PR 本文の「PR作成者向けチェックリスト」（`.github/pull_request_template.md`）を **すべてチェック** する
4. すべてチェックしてから、ドラフトを解除してレビュー待ちにする

チェックが残ったままドラフトを解除すると、CI の `pr-checklist`（`.github/workflows/pr-checklist.yml`）が失敗する。本文を編集してチェックを付けると、もう一度確かめる。

- GitHub の仕組み上、ドラフトの解除そのものは止められない。また、ワークフローの `GITHUB_TOKEN` では PR をドラフトに戻せない（試したところ `convertPullRequestToDraft` が `Resource not accessible by integration` で拒否された）
- `pr-checklist` が失敗している PR をマージできないようにするには、master のブランチ保護（またはルールセット）で `pr-checklist` を必須のチェックにする

- 該当しない項目は、理由を本文に書いたうえでチェックする（例: 「ドキュメントのみの変更のためテスト不要」）
- チェックリストの項目は削らない。項目を変えたいときは、テンプレートとこのドキュメントを変える PR を出す

## 自己レビューの手順

### Claude Code で実装したとき

`/self-review` スキル（`.claude/skills/self-review/`）を使う。次をまとめて行い、指摘を報告する。

- `make check` と `make test`
- `rule-reviewer` エージェント：REVIEW.md の「ルールの観点」
- `nes-spec-reviewer` エージェント：REVIEW.md の「NES の仕様の観点」

指摘を確かめて直し、直したら `/self-review` をもう一度実行する。指摘に対応しない場合は、理由を PR 本文に書く。

### 手で実装したとき

[REVIEW.md](../../REVIEW.md) の観点で `git diff origin/master...HEAD` を読む。Claude Code があれば `/self-review` を使ってもよい。

## レビューの観点

観点はリポジトリのルートの [REVIEW.md](../../REVIEW.md) に書く。重要度の定義、報告しないもの（CI で検出できるもの、既存の違反）、ルールの観点、NES の仕様の観点がある。

`REVIEW.md` は Claude Code の機能で決まっているファイル名で、次のように読まれる（2026-12 時点の [公式ドキュメント](https://code.claude.com/docs/en/code-review-customize)）。

| 読むもの | REVIEW.md を読むか |
|---|---|
| `/self-review`（このリポジトリのスキル）と `rule-reviewer`・`nes-spec-reviewer` | 読む（手順の中で明示的に読ませている） |
| Claude Code の `/code-review`（`/review`）コマンド | 読まない。CLAUDE.md は読むので、CLAUDE.md から REVIEW.md を参照させている |
| GitHub の Code Review（管理された自動レビュー） | 読む。ただしこのリポジトリでは使っていない |

観点を変えるときは REVIEW.md を変え、このドキュメントとエージェントの定義（`.claude/agents/`）に食い違いが出ないようにする。
