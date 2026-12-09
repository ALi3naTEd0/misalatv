#!/bin/sh
# MiSalaTV runs as a user service: started at every sign-in for every user,
# and now for whoever installed it.
systemctl --global enable misalatv.service >/dev/null 2>&1 || true
user="${SUDO_USER:-}"
if [ -n "$user" ] && [ "$user" != root ]; then
	systemctl --user -M "$user@" daemon-reload >/dev/null 2>&1 || true
	systemctl --user -M "$user@" restart misalatv.service >/dev/null 2>&1 || true
fi
cat <<'MSG'

MiSalaTV is installed. It starts on its own each time you sign in.
To start it now:   systemctl --user enable --now misalatv
Then open:         http://127.0.0.1:7791   (or MiSalaTV in your app menu)

MSG
exit 0
