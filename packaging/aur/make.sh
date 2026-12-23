#!/bin/sh
# Writes the two AUR packages for a version: misalatv-bin (the release's own
# program) and misalatv (built from source).
#
#	packaging/aur/make.sh 0.1.0-beta.9 dist aur
#
# dist holds that release's files: misalatv_<version>_linux_amd64.tar.gz,
# _linux_arm64.tar.gz and _source.tar.gz.
set -eu
ver=$1 dist=$2 out=$3
here=$(dirname "$0")
# 0.1.0-beta.9 is 0.1.0beta.9 here: pacman takes that for older than 0.1.0
# (0.1.0_beta.9 would be newer, and nobody would get the final version)
pkgver=$(echo "$ver" | sed 's/-//g')
sha() { sha256sum "$dist/misalatv_${ver}_$1.tar.gz" | cut -d' ' -f1; }
amd64=$(sha linux_amd64) arm64=$(sha linux_arm64) source=$(sha source)
for p in misalatv-bin misalatv; do
	mkdir -p "$out/$p"
	sed -e "s/@PKGVER@/$pkgver/" -e "s/@VERSION@/$ver/" -e "s/@SHA_AMD64@/$amd64/" \
		-e "s/@SHA_ARM64@/$arm64/" -e "s/@SHA_SOURCE@/$source/" "$here/$p/PKGBUILD.in" >"$out/$p/PKGBUILD"
	cp "$here/misalatv.install" "$out/$p/"
done
