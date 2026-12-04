#!/bin/sh
# couchlog-uninstall: stop Couchlog and remove what the macOS installer put
# on this Mac. Your settings and history stay in
# ~/Library/Application Support/couchlog unless you pass --all.
set -eu
label=io.github.ali3nated0.couchlog

case "${1:-}" in
  -h|--help)
    echo "usage: sudo couchlog-uninstall [--all]   (--all also deletes your Couchlog settings and history)"
    exit 0 ;;
esac
if [ "$(id -u)" != 0 ]; then
  echo "run it with sudo: sudo couchlog-uninstall ${1:-}"; exit 1
fi

user=$(stat -f %Su /dev/console)
home=$(dscl . -read "/Users/$user" NFSHomeDirectory 2>/dev/null | awk '{print $2}')
if [ -n "$home" ]; then
  launchctl bootout "gui/$(id -u "$user")/$label" 2>/dev/null || true
  rm -f "$home/Library/LaunchAgents/$label.plist"
  rm -rf "$home/Library/Logs/Couchlog"
  if [ "${1:-}" = "--all" ]; then rm -rf "$home/Library/Application Support/couchlog"; fi
fi
rm -f /usr/local/bin/couchlog /usr/local/bin/couchlog-uninstall
pkgutil --forget io.github.ali3nated0.couchlog >/dev/null 2>&1 || true
echo "Couchlog removed."
