#!/bin/sh
# Build Couchlog's macOS installer (.pkg) from the two darwin builds.
#
#   build-pkg.sh VERSION ARM64_BINARY AMD64_BINARY OUT.pkg
#
# One universal binary goes to /usr/local/bin/couchlog. The postinstall
# script starts it for the signed-in user as a LaunchAgent (at every login,
# restarted if it crashes) and opens the dashboard. The package is not
# signed: the first time, macOS asks to allow it in Privacy & Security.
set -eu

ver=$1 arm=$2 amd=$3 out=$4
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

mkdir -p "$work/root/usr/local/bin" "$work/scripts"
lipo -create -output "$work/root/usr/local/bin/couchlog" "$arm" "$amd"
# Apple silicon refuses to run code with no signature at all: an ad-hoc one
# is enough for a binary installed by a package (it carries no quarantine).
codesign --force --sign - "$work/root/usr/local/bin/couchlog"
install -m 755 "$here/uninstall.sh" "$work/root/usr/local/bin/couchlog-uninstall"
install -m 755 "$here/postinstall" "$work/scripts/postinstall"
chmod 755 "$work/root/usr/local/bin/couchlog"

pkgbuild --root "$work/root" --scripts "$work/scripts" \
  --identifier io.github.ali3nated0.couchlog --version "$ver" \
  --install-location / "$out"
echo "built $out"
