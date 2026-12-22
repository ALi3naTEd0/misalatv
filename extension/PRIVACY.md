# MiSalaTV browser extension: privacy

**What it reads.** On the streaming sites it lists (Netflix, Prime Video,
YouTube, HBO Max, Disney+ and others), while a video plays: the site, the
page's address, the title the page shows for the video (show, episode or
channel), and the video's position, length and size. Nothing on other
sites. No history, cookies, passwords, other tabs or anything you type.

**Where it goes.** Only to your own MiSalaTV, the program you installed,
with the token you create when you link them:

- on the same computer, at `http://127.0.0.1` or `http://localhost`;
- from another computer you linked with a code, at your MiSalaTV's address
  on your home network;
- away from home, only if you connected your MiSalaTV to misala.tv: through
  misala.tv, which passes it to your MiSalaTV and does not keep it.

It goes nowhere else, and the extension has no analytics.

**What MiSalaTV does with it.** It adds what you watched to your history,
kept on your computer. If you linked Trakt or Simkl in MiSalaTV, it sends
them what you watched (the title and when), as you chose there. You can
unlink them, hide or delete any viewing, or remove everything from
MiSalaTV at any time.

**What the extension stores.** In the browser, only your MiSalaTV's
address, the link token and the last thing it sent (to show in its menu).
Removing the extension deletes them.

Questions: https://github.com/ALi3naTEd0/misalatv/issues
