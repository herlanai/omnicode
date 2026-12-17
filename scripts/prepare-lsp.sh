#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
. ./scripts/macos-target.sh
runtime="$build_dir/lsp-runtime"
version=v0.24.0
node_version=24.15.0
cache="$PWD/bin/runtime-cache"
mkdir -p "$cache"
fingerprint="$(shasum -a 256 packaging/lsp/package-lock.json packaging/lsp/node-shasums.txt | shasum -a 256 | awk '{print $1}')-$node_version-$version-${arch}"
if [ -x "$runtime/bin/node" ] && [ -f "$runtime/.manifest" ] && [ "$(cat "$runtime/.manifest")" = "$fingerprint" ]; then exit 0; fi
stage=$(mktemp -d "$PWD/bin/lsp-stage.XXXXXX")
trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/bin"
archive="node-v${node_version}-darwin-${node_arch}.tar.gz"
if [ ! -f "$cache/$archive" ]; then
  curl -fsSL --retry 2 "https://nodejs.org/dist/v$node_version/$archive" -o "$cache/$archive.part"
  mv "$cache/$archive.part" "$cache/$archive"
fi
expected=$(awk -v name="$archive" '$2==name {print $1}' packaging/lsp/node-shasums.txt)
[ -n "$expected" ]
actual=$(shasum -a 256 "$cache/$archive" | awk '{print $1}')
[ "$actual" = "$expected" ] || { echo 'Node checksum mismatch' >&2; exit 1; }
dist="node-v${node_version}-darwin-${node_arch}"
tar -xzf "$cache/$archive" -C "$stage" "$dist/bin/node" "$dist/LICENSE"
mv "$stage/$dist/bin/node" "$stage/bin/node"
mv "$stage/$dist/LICENSE" "$stage/NODE-LICENSE"
rmdir "$stage/$dist/bin" "$stage/$dist"
go mod download "golang.org/x/tools/gopls@$version"
GOOS=darwin GOARCH="$go_arch" CGO_ENABLED=0 go build -C "$(go env GOPATH)/pkg/mod/golang.org/x/tools/gopls@$version" -o "$stage/bin/gopls" .
cp "$(go env GOPATH)/pkg/mod/golang.org/x/tools/gopls@$version/LICENSE" "$stage/GOPLS-LICENSE"
cp packaging/lsp/package*.json "$stage/"
npm ci --prefix "$stage" --ignore-scripts --omit=dev --no-audit --no-fund --cache "$PWD/bin/runtime-cache/npm"
printf '%s' "$fingerprint" > "$stage/.manifest"
rm -rf "$runtime"
mv "$stage" "$runtime"
