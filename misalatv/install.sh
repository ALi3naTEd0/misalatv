#!/bin/sh
# Install this build on this machine, only if it is safe to:
#   1. the tests pass;
#   2. `misalatv replay` passes: the matcher over your real history would not
#      send anything wrong, nor behave differently from what you accepted.
# Then it replaces ~/.local/bin/misalatv and restarts the service.
# ./install.sh -accept   accepts the replay's NEW/LOST/changed cases first
#                        (look at them before: a WRONG one is never accepted)
set -eu
cd "$(dirname "$0")"
go vet ./...
go test ./...
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
# the version the dashboard shows: the release tag, plus commits since it
ver=$(git describe --tags --always --dirty 2>/dev/null | sed 's/^v//')
go build -ldflags "-X main.version=${ver:-dev}" -o "$out/misalatv" ./cmd/misalatv
# MiSalaTV was Couchlog: its service stops before MiSalaTV's first start moves
# its folder (~/.config/couchlog -> ~/.config/misalatv), once.
units="$HOME/.config/systemd/user"
if [ -e "$units/couchlog.service" ]; then
	systemctl --user disable --now couchlog.service
fi
if [ ! -e "$units/misalatv.service" ]; then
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
install -m 755 "$out/misalatv" "$HOME/.local/bin/misalatv.new"
mv "$HOME/.local/bin/misalatv.new" "$HOME/.local/bin/misalatv"
systemctl --user restart misalatv
rm -f "$units/couchlog.service" "$HOME/.local/bin/couchlog"
echo "installed and restarted"
