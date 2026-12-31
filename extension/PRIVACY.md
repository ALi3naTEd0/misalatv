# misala.tv browser extension: privacy

**What it reads.** On the streaming sites it lists (Netflix, Prime Video,
YouTube, HBO Max, Disney+ and others), while a video plays: the site, the
page's address, the title the page shows for the video (show, episode or
channel), and the video's position, length and size. Nothing on other
sites. No history, cookies, passwords, other tabs or anything you type.

**Where it goes.** Only to your own misala.tv, the program you installed,
with the token you create when you link them:

- on the same computer, at `http://127.0.0.1` or `http://localhost`;
- from another computer you linked with a code, at your misala.tv's address
  on your home network;
- away from home, only if you linked your computer to an account: through
  misala.tv's cloud, which passes it to your computer and does not keep it.

It goes nowhere else, and the extension has no analytics.

**What misala.tv does with it.** It adds what you watched to your history,
kept on your computer. If you linked Trakt or Simkl in misala.tv, it sends
them what you watched (the title and when), as you chose there. You can
unlink them, hide or delete any viewing, or remove everything from
misala.tv at any time.

**What the extension stores.** In the browser, only your misala.tv's
address, the link token and the last thing it sent (to show in its menu).
Removing the extension deletes them.

Questions: https://github.com/ALi3naTEd0/misalatv/issues
