#!/bin/sh
# misalatv-uninstall: stop MiSalaTV and remove what the macOS installer put
# on this Mac. Your settings and history stay in
# ~/Library/Application Support/misalatv unless you pass --all.
set -eu
label=io.github.ali3nated0.misalatv

case "${1:-}" in
  -h|--help)
    echo "usage: sudo misalatv-uninstall [--all]   (--all also deletes your misala.tv settings and history)"
    exit 0 ;;
esac
if [ "$(id -u)" != 0 ]; then
  echo "run it with sudo: sudo misalatv-uninstall ${1:-}"; exit 1
fi

user=$(stat -f %Su /dev/console)
home=$(dscl . -read "/Users/$user" NFSHomeDirectory 2>/dev/null | awk '{print $2}')
if [ -n "$home" ]; then
  launchctl bootout "gui/$(id -u "$user")/$label" 2>/dev/null || true
  # as the user, never as root: a link they planted in their home must
  # not make root delete anything outside it
  sudo -u "$user" -H rm -f "$home/Library/LaunchAgents/$label.plist"
  sudo -u "$user" -H rm -rf "$home/Library/Logs/MiSalaTV"
  if [ "${1:-}" = "--all" ]; then sudo -u "$user" -H rm -rf "$home/Library/Application Support/misalatv"; fi
fi
rm -f /usr/local/bin/misalatv /usr/local/bin/misalatv-uninstall
rm -rf "/Applications/misala.tv.app" "/Applications/MiSalaTV.app"
pkgutil --forget io.github.ali3nated0.misalatv >/dev/null 2>&1 || true
echo "misala.tv removed."
