#!/bin/sh
# PostToolUse フック: Claude が編集した .go ファイルに gofmt をかける

set -eu

input=$(cat)
file=$(printf '%s' "$input" | jq -r '.tool_input.file_path // ""')

case "$file" in
  *.go) ;;
  *) exit 0 ;;
esac

if [ ! -f "$file" ]; then
  exit 0
fi

if ! gofmt -w "$file"; then
  printf 'Error: gofmt に失敗しました（構文エラーの可能性があります）: %s\n' "$file" >&2
  exit 2
fi

exit 0
