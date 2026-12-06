#!/bin/sh
# PreToolUse フック: master ブランチ上での `git commit` を止める
# 作業ブランチを切って PR を出す運用（docs/development/contributing.md）を守らせるため

set -eu

input=$(cat)
if [ -z "$input" ]; then
  printf 'Error: フックに stdin が渡されていません。\n' >&2
  exit 2
fi

command=$(printf '%s' "$input" | jq -r '.tool_input.command // ""')

case "$command" in
  *"git commit"*) ;;
  *) exit 0 ;;
esac

branch=$(git symbolic-ref --short HEAD 2>/dev/null || true)
if [ "$branch" = "master" ]; then
  printf 'Error: master ブランチへの直接コミットは禁止です。作業ブランチを切ってください。\n' >&2
  exit 2
fi

exit 0
