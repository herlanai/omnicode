#!/bin/bash
# Temporary backports for omnigo v0.1.16 (linear long-line rendering,
# terminal blink deadlines and GPU size checks). Never write into the module cache.
set -eu
command_name=$1
shift
module=github.com/herlanai/omnigo
if [[ "$(go list -m -f '{{.Version}}' "$module")" != v0.1.16 ]]; then
    exec go "$command_name" "$@"
fi
src="$(go list -m -f '{{.Dir}}' "$module")"
if [[ -z "$src" ]]; then
    go mod download "$module"
    src="$(go list -m -f '{{.Dir}}' "$module")"
fi
[[ -f "$src/omniui/baseui/code_editor_layout.go" ]] || exit 1
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp -R "$src" "$tmp/omnigo"
chmod -R u+w "$tmp/omnigo"
patch -s -F 0 -d "$tmp/omnigo" -p1 < "$(dirname "$0")/omnigo-long-lines.patch"
patch -s -F 0 -d "$tmp/omnigo" -p1 < "$(dirname "$0")/omnigo-terminal-blink.patch"
patch -s -F 0 -d "$tmp/omnigo" -p1 < "$(dirname "$0")/omnigo-render-size.patch"
project=$PWD
GOTOOLCHAIN=$(go env GOVERSION)
export GOTOOLCHAIN
(cd "$tmp" && go work init "$project" ./omnigo)
GOWORK="$tmp/go.work" go "$command_name" "$@"
