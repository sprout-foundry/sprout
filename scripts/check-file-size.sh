#!/bin/bash
# scripts/check-file-size.sh — enforce the "under 500 lines per file" budget.
#
# Non-test .go files over 500 lines are over budget. Tests (*_test.go) are exempt.
#   - a file not listed in scripts/file-size-grandfathered.txt is new debt  -> FAIL
#   - a listed file that grew past its recorded line count                -> FAIL
#   - a listed file that shrank past its recorded count                    -> ok (report)
#   - stale grandfathered entries (file deleted or now under budget)       -> reported, not failing
#
# The grandfather list is a frozen debt inventory. New work must not add
# over-budget files; existing ones may only shrink. Entries are dropped as
# files get split/shrunk under the budget.
#
# Compatible with bash 3.2 (macOS): no associative arrays.

set -uo pipefail
cd "$(dirname "$0")/.." || exit 1

budget=500
grandfather_file="scripts/file-size-grandfathered.txt"

find . -name '*.go' -not -name '*_test.go' -not -path './node_modules/*' -not -path './.sprout/*' -not -path './webui/public/*' -not -path './pkg/webui/static/*' -not -path './.git/*' -not -path '*/dist/*' | sort | while IFS= read -r file; do
    rel="${file#./}"
    lines=$(wc -l < "$file" | tr -d "[:space:]")
    [ "$lines" -le "$budget" ] && continue

    expected=""
    while IFS= read -r line || [ -n "$line" ]; do
        line="${line%%#*}"
        line="$(echo "$line" | xargs)"
        [ -z "$line" ] && continue
        p="${line% *}"
        n="${line##* }"
        [ "$p" = "$rel" ] && expected="$n"
    done < "$grandfather_file"

    if [ -z "$expected" ]; then
        echo "over-budget, not grandfathered: $rel ($lines lines)"
        exit 1
    fi

    if [ "$lines" -gt "$expected" ]; then
        echo "grew past its grandfathered size: $rel ($lines > $expected)"
        exit 1
    fi

    [ "$lines" -lt "$expected" ] && echo "shrunk ($expected -> $lines): $rel — eligible to drop from the grandfather list"
done

status=$?

# Stale grandfather entries: file deleted or now under budget.
while IFS= read -r line || [ -n "$line" ]; do
    line="${line%%#*}"
    line="$(echo "$line" | xargs)"
    [ -z "$line" ] && continue
    p="${line% *}"
    n="${line##* }"
    case "$p" in
        */*) ;;
        *) continue ;;
    esac
    [[ "$n" =~ ^[0-9]+$ ]] || continue
    if [ ! -f "$p" ]; then
        echo "stale grandfathered entry (file deleted): $p — drop the line"
        continue
    fi
    lines=$(wc -l < "$p" | tr -d "[:space:]")
    if [ "$lines" -le "$budget" ]; then
        echo "stale grandfathered entry (under budget): $p ($lines lines) — drop the line"
    fi
done < "$grandfather_file"

echo ""
if [ "$status" -ne 0 ]; then
    echo "check-file-size: FAIL — over-budget file(s) need work (see above)"
    exit "$status"
fi
echo "check-file-size: ok — no new over-budget files, nothing grew past its grandfathered size"
exit 0
