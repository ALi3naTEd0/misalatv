#!/bin/sh
# Build MiSalaTV's macOS installer (.pkg) from the two darwin builds.
#
#   build-pkg.sh VERSION ARM64_BINARY AMD64_BINARY OUT.pkg
#
# One universal binary goes to /usr/local/bin/misalatv. The postinstall
# script starts it for the signed-in user as a LaunchAgent (at every login,
# restarted if it crashes) and opens the dashboard; misala.tv.app in
# Applications opens it again later. The package is not
# signed: the first time, macOS asks to allow it in Privacy & Security.
set -eu

ver=$1 arm=$2 amd=$3 out=$4
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

mkdir -p "$work/root/usr/local/bin" "$work/scripts"
lipo -create -output "$work/root/usr/local/bin/misalatv" "$arm" "$amd"
# Apple silicon refuses to run code with no signature at all: an ad-hoc one
# is enough for a binary installed by a package (it carries no quarantine).
codesign --force --sign - "$work/root/usr/local/bin/misalatv"
install -m 755 "$here/uninstall.sh" "$work/root/usr/local/bin/misalatv-uninstall"
install -m 755 "$here/postinstall" "$work/scripts/postinstall"
chmod 755 "$work/root/usr/local/bin/misalatv"

# misala.tv.app in Applications: MiSalaTV has no window, so the app opens its
# dashboard (and starts it if it is not running).
app="$work/root/Applications/misala.tv.app/Contents"
mkdir -p "$app/MacOS" "$app/Resources"
install -m 755 "$here/app/MiSalaTV" "$app/MacOS/MiSalaTV"
sed "s/VERSION/${ver%%-*}/" "$here/app/Info.plist" > "$app/Info.plist"
set="$work/AppIcon.iconset"
mkdir -p "$set"
for px in 16 32 128 256 512; do
  sips -z $px $px "$here/app/AppIcon.png" --out "$set/icon_${px}x${px}.png" >/dev/null
  sips -z $((px * 2)) $((px * 2)) "$here/app/AppIcon.png" --out "$set/icon_${px}x${px}@2x.png" >/dev/null
done
iconutil -c icns "$set" -o "$app/Resources/AppIcon.icns"
codesign --force --sign - "$work/root/Applications/misala.tv.app"

# Install the app where it says, even if a copy exists somewhere else.
pkgbuild --analyze --root "$work/root" "$work/components.plist"
plutil -replace 0.BundleIsRelocatable -bool NO "$work/components.plist"

pkgbuild --root "$work/root" --scripts "$work/scripts" \
  --component-plist "$work/components.plist" \
  --identifier io.github.ali3nated0.misalatv --version "$ver" \
  --install-location / "$work/misalatv-component.pkg"

# The installer people open: refuses, with a clear message, a Mac whose
# macOS is too old, before installing anything.
sed "s/VERSION/$ver/" "$here/distribution.xml" > "$work/distribution.xml"
productbuild --distribution "$work/distribution.xml" --package-path "$work" "$out"
echo "built $out"
