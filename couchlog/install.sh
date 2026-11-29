#!/bin/sh
# Install this build on this machine, only if it is safe to:
#   1. the tests pass;
#   2. `couchlog replay` passes: the matcher over your real history would not
#      send anything wrong, nor behave differently from what you accepted.
# Then it replaces ~/.local/bin/couchlog and restarts the service.
# ./install.sh -accept   accepts the replay's NEW/LOST/changed cases first
#                        (look at them before: a WRONG one is never accepted)
set -eu
cd "$(dirname "$0")"
go vet ./...
go test ./...
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
go build -o "$out/couchlog" ./cmd/couchlog
if [ "${1:-}" = "-accept" ]; then
	"$out/couchlog" replay -accept
else
	"$out/couchlog" replay
fi
install -m 755 "$out/couchlog" "$HOME/.local/bin/couchlog.new"
mv "$HOME/.local/bin/couchlog.new" "$HOME/.local/bin/couchlog"
systemctl --user restart couchlog
echo "installed and restarted"
