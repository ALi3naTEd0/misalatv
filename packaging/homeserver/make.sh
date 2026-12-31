#!/bin/sh
# Lays out the app store for Umbrel and Home Assistant (both read a
# repository of their own) in $2, for the released version $1:
#   packaging/homeserver/make.sh 0.1.0-beta.10 out
# The image of that version must be on ghcr.io already.
# The result goes in github.com/ALi3naTEd0/misalatv-apps
set -eu
ver=${1#v}; out=$2; here=$(cd "$(dirname "$0")" && pwd)
case $ver in ''|*[!0-9A-Za-z.-]*) echo "not a version: $ver" >&2; exit 1;; esac
mkdir -p "$out"
cp -R "$here/umbrel/." "$here/homeassistant/." "$out/"
cp "$here/icon.png" "$out/misalatv/icon.png"
cp "$here/store/README.md" "$here/../../LICENSE" "$out/"
for f in misala-tv/umbrel-app.yml misala-tv/docker-compose.yml misalatv/config.yaml misalatv/Dockerfile; do
	sed "s/@VERSION@/$ver/g" "$here/$(case $f in misala-tv/*) echo umbrel;; *) echo homeassistant;; esac)/$f" > "$out/$f"
done
if grep -rn '@VERSION@' "$out" --include='*.y*ml' --include=Dockerfile; then exit 1; fi
