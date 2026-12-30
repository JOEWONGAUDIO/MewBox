#!/bin/sh
# Usage: scripts/fetch-cores.sh [linux-amd64|linux-arm64|darwin-amd64|darwin-arm64] [output-dir]
# CORE_ASSET_DIR may point to a local copy of the original, unmodified release assets.
set -eu

mihomo_tag=v1.19.36
concord_tag=v0.1.1+3
script_dir=$(CDPATH= cd "$(dirname "$0")" && pwd)
platform=$(printf '%s' "${1:-$(uname -s)-$(uname -m)}" | tr '[:upper:]/' '[:lower:]-')

case "$platform" in
    darwin-*|linux-*) os=${platform%%-*} ;;
    *) echo "Unsupported OS in $platform" >&2; exit 2 ;;
esac
case "${platform#*-}" in
    x86_64|amd64) arch=amd64; go_arch=amd64-compatible; rust_arch=x86_64 ;;
    aarch64|arm64) arch=arm64; go_arch=arm64; rust_arch=aarch64 ;;
    *) echo "Unsupported architecture in $platform" >&2; exit 2 ;;
esac
case "$os" in
    darwin) target=apple-darwin ;;
    linux) target=unknown-linux-musl ;;
esac

out=${2:-"$script_dir/../.local/cores/$os-$arch"}
mkdir -p "$out"
work=$(mktemp -d "$out/.fetch-cores.XXXXXXXX")
cleanup() {
    for file in "$work"/*; do
        if [ -f "$file" ]; then rm "$file"; fi
    done
    rmdir "$work"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

check_sha256() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum -c -
    else
        shasum -a 256 -c -
    fi
}

fetch() {
    repo=$1
    tag=$2
    asset=$3
    digest=$(awk -v file="$asset" '$2 == file { print $1 }' "$script_dir/checksums.txt")
    if [ "${#digest}" -ne 64 ]; then
        echo "Missing or ambiguous SHA-256 for $asset" >&2
        exit 1
    fi
    echo "Fetching $asset" >&2
    if [ -n "${CORE_ASSET_DIR:-}" ]; then
        cp "$CORE_ASSET_DIR/$asset" "$work/$asset"
    else
        curl -q -fsSL --proto '=https' --proto-redir '=https' --retry 3 \
            --connect-timeout 20 --speed-time 60 --speed-limit 256 --max-time 3600 \
            -o "$work/$asset" "https://github.com/$repo/releases/download/$tag/$asset"
    fi
    (CDPATH= cd "$work" && printf '%s  %s\n' "$digest" "$asset" | check_sha256)
}

mihomo="mihomo-$os-$go_arch-$mihomo_tag.gz"
concord="concord-$(printf '%s' "$concord_tag" | tr '+' '.')-$rust_arch-$target"
fetch MetaCubeX/mihomo "$mihomo_tag" "$mihomo"
fetch concord-net/concord "$(printf '%s' "$concord_tag" | sed 's/+/%2B/')" "$concord"

# Stage both binaries before replacing either installed core.
gzip -dc "$work/$mihomo" > "$work/mihomo"
chmod 755 "$work/mihomo" "$work/$concord"
mv -f "$work/mihomo" "$out/mihomo"
mv -f "$work/$concord" "$out/concord"
