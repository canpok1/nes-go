"""PR 本文の「PR作成者向けチェックリスト」を確かめる（docs/development/review.md）。

テンプレート（.github/pull_request_template.md）のチェックリストの項目が、
PR 本文にすべてあり、すべてチェックされていれば成功する。
本文の項目は、テンプレートの項目の文言で始まっていればよい（後ろに理由などを書き足してよい）。

使い方: python3 check_pr_checklist.py <テンプレートのパス> <本文のファイルのパス>
"""

import re
import sys

HEADING = "## PR作成者向けチェックリスト"
ITEM = re.compile(r"^\s*[-*] \[(?P<mark>[ xX])\] (?P<text>.+?)\s*$")


def checklist_items(markdown):
    """チェックリストの節にある項目を (チェック済みか, 文言) の一覧で返す。節が無ければ None。"""
    lines = markdown.replace("\r\n", "\n").split("\n")
    in_section = False
    found = False
    items = []
    for line in lines:
        if line.startswith("## "):
            in_section = line.strip().startswith(HEADING)
            found = found or in_section
            continue
        if in_section:
            m = ITEM.match(line)
            if m:
                items.append((m.group("mark") != " ", m.group("text")))
    return items if found else None


def main():
    template_path, body_path = sys.argv[1], sys.argv[2]
    with open(template_path, encoding="utf-8") as f:
        required = [text for _, text in checklist_items(f.read()) or []]
    with open(body_path, encoding="utf-8") as f:
        body_items = checklist_items(f.read())

    if not required:
        print(f"::error::テンプレート {template_path} にチェックリストの項目がありません")
        return 1

    if body_items is None:
        print(f"::error::PR 本文に「{HEADING}」がありません。.github/pull_request_template.md の項目を貼ってください")
        return 1

    errors = []
    for req in required:
        matches = [checked for checked, text in body_items if text.startswith(req)]
        if not matches:
            errors.append(f"項目がありません: {req}")
        elif not all(matches):
            errors.append(f"チェックされていません: {req}")

    extra_unchecked = [
        text for checked, text in body_items
        if not checked and not any(text.startswith(req) for req in required)
    ]
    for text in extra_unchecked:
        errors.append(f"チェックされていません（テンプレートに無い項目）: {text}")

    if errors:
        print("::error::PR作成者向けチェックリストが完了していません。すべての項目をそろえてチェックするまで、PR はドラフトにしてください")
        for e in errors:
            print(f"- {e}")
        return 1

    print(f"チェックリストの {len(required)} 項目はすべてチェック済みです")
    return 0


if __name__ == "__main__":
    sys.exit(main())
