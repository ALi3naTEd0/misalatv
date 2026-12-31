# misala.tv

The dashboard for everything you watch. It finds the TVs on your network, knows what plays on them, keeps the history here and, if you want, sends it to Trakt and Simkl.

## First time

1. Start the app and press **Open Web UI**. The page asks for a key.
2. Go back to this app's **Log** tab. Near the end there is a line with `key=ABCD-2345` (yours is different).
3. Type it on the page. That phone or computer is in, and the setup assistant opens.

The key works once. The next devices show a 4-digit code, and you allow them from a device that is already in. Lost them all? Restart the app: the log has a new key.

## Good to know

- The dashboard is on port 7791 of your Home Assistant. That port must be free.
- Your history and settings are part of Home Assistant's backups. The app stops for a moment while they are made.
- To read an Android TV or Google TV, turn on USB debugging on it. The setup assistant says how.
