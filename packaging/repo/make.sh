#!/bin/bash
# Makes MiSalaTV's own apt and dnf repository from a release's packages:
#
#	packaging/repo/make.sh pkgs site
#
# pkgs holds the .deb and .rpm files (the .rpm already signed: nfpm does it),
# site is what GitHub Pages serves. It holds one version, the latest. The
# signing key is the only one in this user's gpg keyring. Needs apt-utils,
# createrepo-c and gnupg.
set -euo pipefail
pkgs=$(realpath "$1"); mkdir -p "$2"; site=$(realpath "$2")
here=$(dirname "$(realpath "$0")")
sign() { gpg --batch --yes --digest-algo SHA512 "$@"; }

mkdir -p "$site/deb/pool" "$site/rpm"
cp "$pkgs"/*.deb "$site/deb/pool/"
cp "$pkgs"/*.rpm "$site/rpm/"

cd "$site/deb"
for arch in amd64 arm64; do
	d=dists/stable/main/binary-$arch
	mkdir -p "$d"
	apt-ftparchive --arch "$arch" packages pool > "$d/Packages"
	grep -q '^Package: misalatv$' "$d/Packages"
	gzip -9kn "$d/Packages"
done
apt-ftparchive -o APT::FTPArchive::Release::Origin=MiSalaTV -o APT::FTPArchive::Release::Label=MiSalaTV \
	-o APT::FTPArchive::Release::Suite=stable -o APT::FTPArchive::Release::Codename=stable \
	-o APT::FTPArchive::Release::Components=main -o "APT::FTPArchive::Release::Architectures=amd64 arm64" \
	release dists/stable > "$site/Release.new"
mv "$site/Release.new" dists/stable/Release
sign --clearsign -o dists/stable/InRelease dists/stable/Release
sign --armor --detach-sign -o dists/stable/Release.gpg dists/stable/Release

cd "$site/rpm"
createrepo_c -q .
sign --armor --detach-sign -o repodata/repomd.xml.asc repodata/repomd.xml

cp "$here/misalatv.sources" "$here/misalatv.repo" "$here/misalatv.asc" "$here/index.html" "$site/"
touch "$site/.nojekyll"
