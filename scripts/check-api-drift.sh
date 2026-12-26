#!/usr/bin/env bash
# Fails when the committed API files differ from what the operation registry
# generates (plan section 2): api/openapi.json and web/src/api/schema.d.ts.
# It regenerates both into a temporary directory with scripts/gen-api.sh,
# compares them with the committed ones, and prints the fix.
# Started with sh, it runs again under bash, whose syntax it uses.
if [ -z "${BASH_VERSION:-}" ] || shopt -qo posix; then exec bash "$0" "$@"; fi
set -euo pipefail
cd "$(dirname "$0")/.."

tmp=$(mktemp -d "${TMPDIR:-/tmp}/baton-api-drift.XXXXXX")
trap 'rm -rf "$tmp"' EXIT

scripts/gen-api.sh "$tmp"

drift=0
for f in api/openapi.json web/src/api/schema.d.ts; do
  if [ ! -f "$f" ]; then
    echo "API drift: $f is not committed"
    drift=1
  elif ! cmp -s "$tmp/$f" "$f"; then
    echo "API drift: $f differs from what the registry generates:"
    diff -u "$f" "$tmp/$f" | head -40 || true
    drift=1
  fi
done

if [ "$drift" -ne 0 ]; then
  echo
  echo "Fix: run scripts/gen-api.sh and commit api/openapi.json and web/src/api/schema.d.ts"
  echo "in the same commit as the change to internal/api (or to internal/workflow's config types)."
  exit 1
fi

# The API reference's operations, the names in the first cell of each row of
# section A2's tables in docs/phase-1/api-reference.md, are api/openapi.json's
# operations, both ways.
ref=$(awk '/^### A2\./ { on = 1; next } /^### A3\./ { on = 0 } on && /^\| `/ { split($0, c, "|"); print c[2] }' \
  docs/phase-1/api-reference.md | grep -o '`[a-z_]*\(\.[a-z_]*\)\{1,\}`' | tr -d '`' | sort -u)
ops=$(grep -o '"operationId": *"[^"]*"' api/openapi.json | sed 's/.*"\([^"]*\)"$/\1/' | sort -u)
refdrift=0
for op in $(comm -23 <(echo "$ops") <(echo "$ref")); do
  echo "API reference: $op has no row in section A2 of docs/phase-1/api-reference.md"
  refdrift=1
done
for op in $(comm -13 <(echo "$ops") <(echo "$ref")); do
  echo "API reference: section A2 of docs/phase-1/api-reference.md has a row for $op, which api/openapi.json does not describe"
  refdrift=1
done
if [ "$refdrift" -ne 0 ]; then
  echo
  echo "Fix: add or remove the rows in section A2 of docs/phase-1/api-reference.md to match the registry (api/openapi.json)."
  exit 1
fi
echo "API drift: none; api/openapi.json and web/src/api/schema.d.ts match the registry, and the API reference has a row for each of its $(echo "$ops" | wc -l | tr -d ' ') operations"
