#!/bin/sh
# Cross-build an offline Docker context using verified release assets.
set -eu
cd "$(dirname "$0")/.."
if [ "$#" -eq 0 ]; then set -- amd64; fi
for arch in "$@"; do
    case "$arch" in
        amd64|arm64) ;;
        *) echo "Expected amd64 or arm64" >&2; exit 2 ;;
    esac
done

# A source checkout can use the same private Go toolchain as make test.
if [ -x .local/toolchain/go/bin/go ]; then
    export PATH="$PWD/.local/toolchain/go/bin:$PATH"
    export GOCACHE="${GOCACHE:-$PWD/.local/cache/gobuild}"
    export GOPATH="${GOPATH:-$PWD/.local/cache/gopath}"
fi

# Build the same UI once for all target architectures.
make ui
for arch in "$@"; do
    dir="dist/linux-$arch"
    sh scripts/fetch-cores.sh "linux-$arch" "$dir"
    CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -ldflags="-s -w" -o "$dir/mewbox" ./cmd/mewbox
done
