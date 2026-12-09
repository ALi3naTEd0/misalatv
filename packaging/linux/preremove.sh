#!/bin/sh
# Removed, not upgraded: stop starting it at sign-in. Your history stays in
# ~/.config/misalatv.
case "$1" in upgrade|1) exit 0 ;; esac
systemctl --global disable misalatv.service >/dev/null 2>&1 || true
user="${SUDO_USER:-}"
if [ -n "$user" ] && [ "$user" != root ]; then
	systemctl --user -M "$user@" stop misalatv.service >/dev/null 2>&1 || true
fi
exit 0
