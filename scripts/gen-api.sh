#!/usr/bin/env bash
# Regenerates the files the operation registry generates (plan section 2):
#
#   api/openapi.json          the OpenAPI 3.1 description (tools/openapi)
#   web/src/api/schema.d.ts   the UI's TypeScript types (openapi-typescript)
#
# Run it after any change to internal/api, or to internal/workflow's config
# types, and commit both files with that change.
#
#   scripts/gen-api.sh            writes them in place
#   scripts/gen-api.sh DIR        writes them under DIR instead, as
#                                 scripts/check-api-drift.sh does
#
# It needs Go and npm. The TypeScript generator is pinned by
# tools/openapi/package-lock.json and installed with npm ci into a temporary
# directory, so no node_modules lands in the repository; the TypeScript
# compiler then type-checks the generated file.
set -euo pipefail
cd "$(dirname "$0")/.."
root=$(pwd)

out=${1:-$root}
mkdir -p "$out/api" "$out/web/src/api"
out=$(cd "$out" && pwd)

# The OpenAPI description, from the registry, without a database.
BATON_OPENAPI_OUT="$out/api/openapi.json" go test -count=1 -run '^TestWriteOpenAPI$' ./tools/openapi >/dev/null
if [ ! -s "$out/api/openapi.json" ]; then
  echo "gen-api: tools/openapi wrote no description" >&2
  exit 1
fi

# The TypeScript types, from the description.
tool=$(mktemp -d "${TMPDIR:-/tmp}/baton-gen-api.XXXXXX")
trap 'rm -rf "$tool"' EXIT
cp tools/openapi/package.json tools/openapi/package-lock.json "$tool/"
(cd "$tool" && npm ci --no-audit --no-fund --loglevel=error >/dev/null)
"$tool/node_modules/.bin/openapi-typescript" "$out/api/openapi.json" --output "$out/web/src/api/schema.d.ts" >/dev/null
"$tool/node_modules/.bin/tsc" --noEmit --strict "$out/web/src/api/schema.d.ts"

if [ "$out" = "$root" ]; then
  echo "gen-api: wrote api/openapi.json and web/src/api/schema.d.ts; commit both with the contract change"
fi
