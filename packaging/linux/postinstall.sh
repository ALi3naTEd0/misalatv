#!/bin/sh
# MiSalaTV runs as a user service: started at every sign-in for every user,
# and now for whoever installed it.
systemctl --global enable misalatv.service >/dev/null 2>&1 || true
user="${SUDO_USER:-}"
if [ -n "$user" ] && [ "$user" != root ]; then
	systemctl --user -M "$user@" daemon-reload >/dev/null 2>&1 || true
	systemctl --user -M "$user@" restart misalatv.service >/dev/null 2>&1 || true
fi
# An update that came with the system's own: whoever is signed in and runs it
# gets the new version now, not at the next sign-in.
for dir in /run/user/*; do
	id=${dir##*/}
	name=$(id -nu "$id" 2>/dev/null) || continue
	[ "$name" = "$user" ] && continue
	systemctl --user -M "$name@" daemon-reload >/dev/null 2>&1 || true
	systemctl --user -M "$name@" try-restart misalatv.service >/dev/null 2>&1 || true
done
# only the first time: an update says nothing
case "${1:-}" in configure) [ -n "${2:-}" ] && exit 0 ;; [2-9]) exit 0 ;; esac
cat <<'MSG'

misala.tv is installed. It starts on its own each time you sign in.
To start it now:   systemctl --user enable --now misalatv
Then open:         http://127.0.0.1:7791   (or misala.tv in your app menu)

MSG
exit 0
