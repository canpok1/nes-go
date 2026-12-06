---
name: self-review
description: PR をレビュー待ちにする前に、実装者として変更差分を自己レビューする。make check・make test と、ルール・NES の仕様の観点のレビューエージェントを実行して指摘を報告する。PR を作る前、ドラフトを解除する前、「自己レビューして」と言われたときに使う。
allowed-tools: Agent, Bash, Read, Grep, Glob
user-invocable: true
---

# 自己レビュー

進め方は `docs/development/review.md`、レビューの観点はリポジトリのルートの `REVIEW.md` が正本。このスキルは指摘の報告までを行い、修正は呼び出し元（実装者）が精査して行う。

## 手順

1. 差分を確認する
   - `git fetch origin master` のうえ、`git diff --stat origin/master...HEAD` と `git status --short` で対象を把握する
   - 未コミットの変更があれば、それも対象に含めることを報告に書く
2. ツールのチェックを実行する
   - `make -k check` と `make test`（`-k` で、途中が失敗しても残りのチェックを続ける）
   - 失敗したら、その出力を報告に含める（導入前からある `check-mock`・`check-tidy` の失敗は docs/development/roadmap.md の既知の違反として扱い、差分と無関係なら指摘にしない）
   - `check-mock`・`check-tidy` は作り直したモックや整理した `go.mod` / `go.sum` を作業ツリーに残す。実行前に `pkg/mock_domain`・`go.mod`・`go.sum` に変更が無かったなら、`git checkout -- pkg/mock_domain go.mod go.sum` で元に戻す
3. 次の2つのサブエージェントを **同時に** 呼び出す。どちらにも「`origin/master...HEAD` の差分（と未コミットの変更）をレビューする」ことを伝える
   - `rule-reviewer`：`REVIEW.md` の「ルールの観点」
   - `nes-spec-reviewer`：`REVIEW.md` の「NES の仕様の観点」
4. 結果をまとめて報告する
   - ツールのチェック結果
   - 指摘を `REVIEW.md` の重要度の順（必ず直す / 直したほうがよい / 気になる点）に並べ、ファイルと行を添える
   - 指摘が無ければ「指摘なし」と書く

## 報告のあと（呼び出し元がすること）

- 指摘を確かめ、正しいものは直す。直したら、もう一度このスキルを実行する
- 対応しない指摘は、理由を PR 本文に書く
- 指摘に対応し終えたら、PR 本文の「PR作成者向けチェックリスト」の「自己レビューを実施し、指摘に対応した」にチェックを付ける
