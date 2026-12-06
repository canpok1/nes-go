---
paths:
  - "docs/spec/**/*.md"
---

# 仕様要約（docs/spec/）を編集するときのルール

[docs/spec/README.md](../../docs/spec/README.md) の「書き方のルール」に従う。特に次を守る。

- NESdev Wiki（https://www.nesdev.org/wiki/）の該当ページを実際に読んで確かめてから書き、節ごとに「出典」の URL を書く。記憶だけで書かない
- 実装の現状（未実装・バグ）は書かず、[docs/development/roadmap.md](../../docs/development/roadmap.md) に書く
- ファイルを足したり、コードのファイルの置き場所が変わったりしたら、`.claude/rules/spec-*.md` の `paths` と docs/spec/README.md の表を直す
- `.claude/rules/spec-*.md` から要約を `@` で import しない（理由は docs/spec/README.md の「Claude Code での使われ方」）
