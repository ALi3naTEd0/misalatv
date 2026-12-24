#!/bin/sh
# Install this build on this machine, only if it is safe to:
#   1. the tests pass;
#   2. `misalatv replay` passes: the matcher over your real history would not
#      send anything wrong, nor behave differently from what you accepted.
# Then it restarts the service with this build. With MiSalaTV's package
# installed (AUR, .deb, .rpm) the build goes over it, not in its place: the
# package stays as it is, and -back returns to it.
# Without the package it replaces ~/.local/bin/misalatv.
# ./install.sh -accept   accepts the replay's NEW/LOST/changed cases first
#                        (look at them before: a WRONG one is never accepted)
# ./install.sh -back     back to the package
set -eu
cd "$(dirname "$0")"
units="$HOME/.config/systemd/user"
over="$units/misalatv.service.d/dev.conf"
if [ "${1:-}" = "-back" ]; then
	if [ ! -e "$over" ]; then echo "the package is what runs already"; exit 0; fi
	mv "$over" "$over.off"
	systemctl --user daemon-reload
	systemctl --user restart misalatv
	# a build that changed the history's format leaves it unreadable for an
	# older package: then the build stays until a release has that change
	i=0
	until curl -fs -o /dev/null http://127.0.0.1:7791/api/v1/status; do
		i=$((i + 1))
		if [ $i -gt 20 ]; then
			mv "$over.off" "$over"
			systemctl --user daemon-reload
			systemctl --user restart misalatv
			echo "the package does not start with this history: the build stays (journalctl --user -u misalatv)" >&2
			exit 1
		fi
		sleep 0.5
	done
	rm -f "$over.off"
	echo "back to the package: $(/usr/bin/misalatv version)"
	exit 0
fi
go vet ./...
go test ./...
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
# the version the dashboard shows: the release's, plus commits since it
ver=$(../packaging/version.sh)
go build -ldflags "-X main.version=${ver:-dev}" -o "$out/misalatv" ./cmd/misalatv
# MiSalaTV was Couchlog: its service stops before MiSalaTV's first start moves
# its folder (~/.config/couchlog -> ~/.config/misalatv), once.
if [ -e "$units/couchlog.service" ]; then
	systemctl --user disable --now couchlog.service
fi
packaged=""
if [ -e /usr/lib/systemd/user/misalatv.service ] && [ ! -e "$units/misalatv.service" ]; then packaged=1; fi
if [ -z "$packaged" ] && [ ! -e "$units/misalatv.service" ]; then
	mkdir -p "$units"
	install -m 644 ../systemd/misalatv.service "$units/misalatv.service"
	systemctl --user daemon-reload
	systemctl --user enable misalatv.service
fi
if [ "${1:-}" = "-accept" ]; then
	"$out/misalatv" replay -accept
else
	"$out/misalatv" replay
fi
if [ -n "$packaged" ]; then
	bin="$HOME/.local/share/misalatv-dev/misalatv"
	mkdir -p "$(dirname "$bin")" "$(dirname "$over")"
	printf '# misalatv/install.sh: a build of the code instead of the package\n[Service]\nExecStart=\nExecStart=%%h/.local/share/misalatv-dev/misalatv server\n' >"$over"
	systemctl --user daemon-reload
else
	bin="$HOME/.local/bin/misalatv"
fi
install -m 755 "$out/misalatv" "$bin.new"
mv "$bin.new" "$bin"
systemctl --user restart misalatv
rm -f "$units/couchlog.service" "$HOME/.local/bin/couchlog"
echo "installed and restarted"
if [ -n "$packaged" ]; then echo "this build runs instead of the package; ./install.sh -back returns to it"; fi
