#!/bin/bash
set -eu
shopt -s nullglob
cd "$(dirname "$0")/.."
source scripts/macos-target.sh
# Build a fresh bundle; never retain metadata or signatures from an earlier build.
stage=$(mktemp -d "$PWD/bin/.omnicode-package.XXXXXX")
mount=""
cleanup() {
  if [[ -n "$mount" ]]; then hdiutil detach "$mount" >/dev/null 2>&1 || true; fi
  chmod -R u+w "$stage"
  rm -rf "$stage"
}
trap cleanup EXIT
app="$stage/omnicode.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp "$build_dir/omnicode" "$app/Contents/MacOS/omnicode"
cp packaging/Info.plist "$app/Contents/Info.plist"
cp resources/omnix-LICENSE "$app/Contents/Resources/omnix-LICENSE"
cp resources/mysql-LICENSE resources/edwards25519-LICENSE "$app/Contents/Resources/"
cp bin/omnicode.icns "$app/Contents/Resources/omnicodeIcon-v3.icns"
omnigo_module=$(go list -m -f '{{.Dir}}' github.com/herlanai/omnigo)
mkdir -p "$app/Contents/Resources/licenses"
for dependency in github.com_liustack_sqlite@v0.1.7 github.com_mattn_go-sqlite3@v1.14.22 github.com_jinzhu_inflection@v1.0.0 github.com_jinzhu_now@v1.1.5 gorm.io_driver_sqlite@v1.6.0 gorm.io_gorm@v1.31.2 github.com_creack_pty@v1.1.24 github.com_ebitengine_purego@v0.11.1; do
  ditto "$omnigo_module/omniui/plugins/licenses/$dependency" "$app/Contents/Resources/licenses/$dependency"
done
ditto "$omnigo_module/omniui/baseui/fonts/inter/OFL.txt" "$app/Contents/Resources/licenses/Inter-OFL.txt"
ditto "$omnigo_module/omniui/icon/licenses" "$app/Contents/Resources/licenses/icons"
ditto "$omnigo_module/omniui/icon/lucide/LICENSE" "$app/Contents/Resources/licenses/Lucide-LICENSE"
ditto "$omnigo_module/omniui/plugins/markdown/LICENSE.goldmark" "$app/Contents/Resources/licenses/goldmark-LICENSE"
python3 scripts/prepare-native.py "$go_arch" "$app/Contents/Resources"
ditto "$build_dir/pi-runtime" "$app/Contents/Resources/pi"
codesign --force --sign - "$app/Contents/Resources/open-code-review/opencodereview"
ditto "$build_dir/lsp-runtime" "$app/Contents/Resources/lsp"
codesign --force --sign - "$app/Contents/Resources/lsp/bin/gopls"
# Seal every bundled native executable/library, including optional npm addons.
find "$app/Contents/Resources/pi" -type f \( -perm -111 -o -name '*.node' -o -name '*.dylib' \) -print0 | while IFS= read -r -d '' file; do
  if file -b "$file" | grep -q "Mach-O"; then codesign --force --sign - "$file"; fi
done
if [[ "$arch" = "$(uname -m)" ]]; then
  env PATH=/usr/bin:/bin "$app/Contents/Resources/pi/bin/node" "$app/Contents/Resources/pi/node_modules/@earendil-works/pi-coding-agent/dist/cli.js" --version
fi
# Sign nested native code before sealing the complete bundle with a local signature.
for library in "$app/Contents/Resources/"*.dylib; do
  codesign --force --sign - "$library"
done
codesign --force --sign - "$app"
codesign --verify --deep --strict "$app"
plutil -lint "$app/Contents/Info.plist"
# Replace only generated build outputs after the new bundle passes validation.
if [[ -d "$build_dir/omnicode.app" ]]; then chmod -R u+w "$build_dir/omnicode.app"; fi
rm -rf "$build_dir/omnicode.app"
mv "$app" "$build_dir/omnicode.app"
app="$build_dir/omnicode.app"
for binary in "$app/Contents/MacOS/omnicode" "$app/Contents/Resources/"*.dylib "$app/Contents/Resources/pi/bin/node" "$app/Contents/Resources/lsp/bin/gopls" "$app/Contents/Resources/open-code-review/opencodereview"; do
  lipo -verify_arch "$arch" "$binary"
done
pi_modules="$app/Contents/Resources/pi/node_modules/@earendil-works/pi-coding-agent/node_modules"
lipo -verify_arch "$arch" "$pi_modules/@earendil-works/pi-tui/native/darwin/prebuilds/darwin-$node_arch/darwin-modifiers.node"
lipo -verify_arch "$arch" "$pi_modules/@mariozechner/clipboard-darwin-$node_arch/clipboard.darwin-$node_arch.node"
# Drag-to-install disk image containing the signed application bundle.
installer="$stage/installer"
mkdir "$installer"
ditto "$app" "$installer/omnicode.app"
ln -s /Applications "$installer/Applications"
mkdir "$installer/.background"
swift packaging/dmg/background.swift assets/omnicode-icon.png "$installer/.background/installer.png"
image="bin/omnicode-macOS-${arch}.dmg"
# Finder metadata and background are created on the final volume before compression.
hdiutil create -volname "omnicode-${stage##*.}" -srcfolder "$installer" -fs HFS+ -format UDRW -ov "$stage/writable.dmg"
mount="$stage/mounted"
mkdir "$mount"
hdiutil attach "$stage/writable.dmg" -nobrowse -mountpoint "$mount"
osascript packaging/dmg/layout.applescript "$mount"
# A unique staging name avoids Finder confusing an already mounted installer.
diskutil renameVolume "$mount" omnicode
cp bin/omnicode.icns "$mount/.VolumeIcon.icns"
xcrun SetFile -a C "$mount"
cmp bin/omnicode.icns "$mount/.VolumeIcon.icns"
test -s "$mount/.DS_Store"
sync
hdiutil detach "$mount"
mount=""
hdiutil convert "$stage/writable.dmg" -format UDZO -o "$stage/omnicode.dmg"
hdiutil verify "$stage/omnicode.dmg"
# Verify the app and icon inside the actual read-only installation image.
mount="$stage/mounted"
mkdir -p "$mount"
hdiutil attach "$stage/omnicode.dmg" -readonly -nobrowse -mountpoint "$mount"
test -s "$mount/.DS_Store"
cmp "$installer/.background/installer.png" "$mount/.background/installer.png"
cmp bin/omnicode.icns "$mount/.VolumeIcon.icns"
codesign --verify --deep --strict "$mount/omnicode.app"
cmp "$app/Contents/MacOS/omnicode" "$mount/omnicode.app/Contents/MacOS/omnicode"
cmp bin/omnicode.icns "$mount/omnicode.app/Contents/Resources/omnicodeIcon-v3.icns"
lipo -verify_arch "$arch" "$mount/omnicode.app/Contents/MacOS/omnicode"
if [[ "$arch" = "$(uname -m)" ]]; then
  env PATH=/usr/bin:/bin "$app/Contents/Resources/pi/bin/node" "$app/Contents/Resources/pi/node_modules/@earendil-works/pi-coding-agent/dist/cli.js" --version
  "$app/Contents/Resources/lsp/bin/gopls" version
  env PATH=/usr/bin:/bin "$mount/omnicode.app/Contents/Resources/pi/bin/node" "$mount/omnicode.app/Contents/Resources/lsp/node_modules/pyright/index.js" --version
  test -s "$mount/omnicode.app/Contents/Resources/lsp/node_modules/pyright/langserver.index.js"
  "$app/Contents/Resources/open-code-review/opencodereview" --version
else
  printf 'Cross-built %s: architecture/signature checks passed; execution requires an Intel Mac.\n' "$arch"
fi
test "$(readlink "$mount/Applications")" = /Applications
hdiutil detach "$mount"
mount=""
# Set the DMG file icon as well as the application and mounted-volume icons.
swift packaging/dmg/file-icon.swift bin/omnicode.icns "$stage/omnicode.dmg"
xattr -p com.apple.ResourceFork "$stage/omnicode.dmg" >/dev/null
xattr -p com.apple.FinderInfo "$stage/omnicode.dmg" >/dev/null
# The staging directory is on the destination volume, so publication is atomic.
mv -f "$stage/omnicode.dmg" "$image"
xattr -p com.apple.ResourceFork "$image" >/dev/null
xattr -p com.apple.FinderInfo "$image" >/dev/null
for old in bin/omnicode-macOS-"$arch"-build*.dmg; do
  [[ -f "$old" && ! -L "$old" ]] || continue
  build=${old##*-build}
  [[ ${build%.dmg} =~ ^[0-9]+$ ]] || continue
  rm -f "$old"
done
printf 'Installer: %s\n' "$image"

# Keep the original development launch path current after architecture-specific builds.
# Archive an older real bundle instead of deleting a potentially running copy.
if [[ "$arch" = "$(uname -m)" ]]; then
  legacy="$PWD/bin/omnicode.app"
  if [[ -e "$legacy" && ! -L "$legacy" ]]; then
    previous=$(mktemp -d "$PWD/bin/.previous-omnicode.XXXXXX")
    mv "$legacy" "$previous/omnicode.app"
  fi
  ln -sfn "macos-$arch/omnicode.app" "$legacy"
fi
