#!/usr/bin/env bash
# Cross-compiles cmd/spike with CGO_ENABLED=0 for Linux, macOS and Windows on
# amd64 and arm64, from this one machine, and prints each binary's size, as
# built by default and stripped of symbols (-ldflags "-s -w").
#
#   scripts/cross-build.sh
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p bin
printf '%-15s %12s %12s  %s\n' target default stripped "go version -m: CGO_ENABLED"
for os in linux darwin windows; do
  for arch in amd64 arm64; do
    ext=""
    [ "$os" = windows ] && ext=.exe
    full="bin/spike-$os-$arch$ext"
    small="bin/spike-$os-$arch-stripped$ext"
    CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -o "$full" ./cmd/spike
    CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w" -o "$small" ./cmd/spike
    size() { wc -c <"$1" | tr -d ' '; }
    cgo=$(go version -m "$full" | awk '$2 == "CGO_ENABLED=0" || $2 ~ /^CGO_ENABLED=/ {print $2}' | head -1)
    printf '%-15s %12s %12s  %s\n' "$os/$arch" "$(size "$full")" "$(size "$small")" "$cgo"
  done
done
