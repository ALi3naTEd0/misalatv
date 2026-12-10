#!/bin/sh
# Lays out the build context of docker/Dockerfile in $1 from Linux binaries
# already built: docker/context.sh <dir> amd64=<binary> arm64=<binary> ...
# The CA certificates and time zones come from this machine (CI: Ubuntu).
set -eu
out=$1; shift
rm -rf "$out"
mkdir -p "$out/bin" "$out/rootfs/etc/ssl/certs" "$out/rootfs/usr/share" "$out/dirs/config" "$out/dirs/tmp"
for pair in "$@"; do
	arch=${pair%%=*}; bin=${pair#*=}
	cp "$bin" "$out/bin/misalatv-$arch"
	chmod 755 "$out/bin/misalatv-$arch"
done
for f in /etc/ssl/certs/ca-certificates.crt /etc/ssl/cert.pem /etc/ca-certificates/extracted/tls-ca-bundle.pem; do
	if [ -f "$f" ]; then cp -L "$f" "$out/rootfs/etc/ssl/certs/ca-certificates.crt"; break; fi
done
[ -s "$out/rootfs/etc/ssl/certs/ca-certificates.crt" ] || { echo "no CA certificates found" >&2; exit 1; }
# time zones: the clock of your history, and the country (zone.tab) that
# decides where a title streams
cp -rL /usr/share/zoneinfo "$out/rootfs/usr/share/zoneinfo"
[ -f "$out/rootfs/usr/share/zoneinfo/zone.tab" ] || { echo "no zone.tab" >&2; exit 1; }
cp "$(dirname "$0")/Dockerfile" "$out/Dockerfile"
