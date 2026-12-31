# misala.tv on a home server

| Platform | What to use | State |
| --- | --- | --- |
| Unraid | [`unraid/misalatv.xml`](unraid/misalatv.xml), saved in `/boot/config/plugins/dockerMan/templates-user/` | works by hand; not in Community Applications yet |
| CasaOS, ZimaOS | [`casaos/docker-compose.yml`](casaos/docker-compose.yml): Custom Install → Import | works by hand; not in the store yet |
| Umbrel | our store, [`misalatv-apps`](https://github.com/ALi3naTEd0/misalatv-apps) (made from [`umbrel/`](umbrel/)) | in the store |
| Home Assistant | the same store (made from [`homeassistant/`](homeassistant/)) | in the store |

All four use the published image, `ghcr.io/ali3nated0/misalatv`, on the host's
network. Each runs it as the user that owns the folder that platform makes.

**The first device.** A server open to the network writes a key in its log
each time it starts; the page takes it once. With a terminal, `docker exec
misalatv misalatv allow <code>` lets in the code a page shows.

**The store.** Umbrel and Home Assistant each read a whole repository, so theirs
is separate. `make.sh <version> <folder>` writes what goes in it, for both, once
that version's image is out; it goes in `misalatv-apps`, replacing everything
there.

Checked with the real image: starting as each platform's user, writing in its
folder, the key and, for Home Assistant, a restart. Not yet tried inside the
platforms themselves.
