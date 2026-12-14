"""Helpers tvsync_reconcile.py needs: config, credentials, Trakt/Simkl/TMDB
HTTP and Plex GUID resolution. Taken unchanged from the retired Python
dashboard (tvhistory_dashboard.py / tvhistory_db.py) when MiSalaTV moved to Go.
It reads the same config as before: ~/.config/tvpresence/config.toml [history].
"""
from __future__ import annotations

import json
import os
import re
import sqlite3
import sys
import time
import tomllib
import urllib.error
import urllib.parse
import urllib.request
from datetime import datetime, timezone
from pathlib import Path


def app_dir(kind: str, app: str = "tvpresence") -> Path:
    """Per-platform config ("config") or data ("data") directory, tvpresence's or MiSalaTV's.

    Linux: XDG (~/.config/tvpresence, ~/.local/share/tvpresence)
    macOS: ~/Library/Application Support/tvpresence
    Windows: %APPDATA%\\tvpresence (config), %LOCALAPPDATA%\\tvpresence (data)
    TVPRESENCE_CONFIG_DIR / TVPRESENCE_DATA_DIR override everything.
    """
    override = os.environ.get("TVPRESENCE_CONFIG_DIR" if kind == "config" else "TVPRESENCE_DATA_DIR")
    if override and app == "tvpresence":
        return Path(override).expanduser()
    home = Path.home()
    if sys.platform == "win32":
        var, fallback = ("APPDATA", "Roaming") if kind == "config" else ("LOCALAPPDATA", "Local")
        return Path(os.environ.get(var) or home / "AppData" / fallback) / app
    if sys.platform == "darwin":
        return home / "Library" / "Application Support" / app
    var, fallback = ("XDG_CONFIG_HOME", ".config") if kind == "config" else ("XDG_DATA_HOME", ".local/share")
    return Path(os.environ.get(var) or home / fallback) / app


CONFIG_DIR = app_dir("config")
HOME = Path.home()
CONFIG_FILE = CONFIG_DIR / "config.toml"
UA = "tvhistory/1.0 (+local dashboard)"


def load_cfg() -> dict:
    h = {}
    if CONFIG_FILE.exists():
        with CONFIG_FILE.open("rb") as f:
            h = tomllib.load(f).get("history") or {}
    return {
        "bind": h.get("dashboard_bind", "127.0.0.1"),
        "port": int(h.get("dashboard_port", 7790)),
        "lang": h.get("tmdb_language", "en-US"),
        "plex": bool(h.get("plex_enabled", True)),
        "plex_url": h.get("plex_url", "http://127.0.0.1:32400").rstrip("/"),
        "plex_account": int(h.get("plex_account_id", 1)),       # 1 = server owner
        "plex_user": h.get("plex_user", ""),                    # optional: account name
        "plex_interval": int(h.get("plex_interval", 300)),      # often: watched files get deleted and the IDs go with them
        "plex_days": int(h.get("plex_import_days", 7)),         # look-back on the first import
        "plex_db": h.get("plex_db") or default_plex_db(),
        "env_files": [Path(p).expanduser() for p in h.get("env_files", [])],   # extra .env files with keys
        "misalatv_dir": Path(h.get("misalatv_dir") or app_dir("config", "misalatv")).expanduser(),  # its tokens folder has the Trakt sign-in
        "simkl_dir": Path(h.get("simkl_dir", "~/.config/simkl")).expanduser(),  # .env (SIMKL_CLIENT_ID) + token.json
        "auto_push": bool(h.get("auto_push", True)),            # send identified sessions when they end
        "auto_push_min_ratio": float(h.get("auto_push_min_ratio", 0.8)),  # watched share of the runtime
    }


def default_plex_db() -> str:
    rel = Path("Plex Media Server/Plug-in Support/Databases/com.plexapp.plugins.library.db")
    if sys.platform == "win32":
        return str(Path(os.environ.get("LOCALAPPDATA") or HOME / "AppData/Local") / rel)
    if sys.platform == "darwin":
        return str(HOME / "Library/Application Support" / rel)
    return str(Path("/var/lib/plex") / rel)


CFG = load_cfg()


def read_env(path: Path) -> dict:
    out = {}
    if path.exists():
        for line in path.read_text().splitlines():
            line = line.strip()
            if line and not line.startswith("#") and "=" in line:
                k, v = line.split("=", 1)
                out[k.strip()] = v.strip().strip('"').strip("'")
    return out


_cache: dict = {}


def secret(name: str) -> str:
    """Environment variable, else the first .env file that defines it:
    <config dir>/.env, then [history] env_files."""
    val = os.environ.get(name, "")
    for f in [CONFIG_DIR / ".env", *CFG["env_files"]]:
        val = val or read_env(f).get(name, "")
    if not val:
        raise RuntimeError(f"{name} not found (set it in {CONFIG_DIR / '.env'})")
    return val


def tmdb_key() -> str:
    if "tmdb" not in _cache:
        _cache["tmdb"] = secret("TMDB_API_KEY")
    return _cache["tmdb"]


def trakt_token() -> dict:
    """MiSalaTV's own Trakt sign-in (Settings → Connect)."""
    f = CFG["misalatv_dir"] / "tokens" / "trakt.json"
    if not f.exists():
        raise RuntimeError(f"Trakt is not connected in MiSalaTV (Settings → Connect): no {f}")
    return json.loads(f.read_text())


def trakt_headers(auth: bool) -> dict:
    tok = trakt_token()  # read each time: MiSalaTV renews it while a long run goes on
    h = {"trakt-api-key": tok["client_id"], "trakt-api-version": "2"}
    if auth:
        # Not renewed here: the refresh token is single-use and it is MiSalaTV's
        if tok.get("expires_at") and tok["expires_at"] < time.time():
            raise RuntimeError("Trakt token expired: start MiSalaTV, which renews it, and try again")
        h["Authorization"] = f"Bearer {tok['access_token']}"
    return h


def simkl_creds() -> tuple[str, str]:
    d = CFG["simkl_dir"]
    cid = read_env(d / ".env").get("SIMKL_CLIENT_ID", "")
    tok = json.loads((d / "token.json").read_text()).get("access_token", "") if (d / "token.json").exists() else ""
    if not cid or not tok:
        raise RuntimeError(f"Missing Simkl credentials in {d}")
    return cid, tok


def http_json(method: str, url: str, headers: dict | None = None, body=None, timeout=20):
    h = {"User-Agent": UA, "Accept": "application/json", **(headers or {})}
    data = None
    if body is not None:
        data = json.dumps(body).encode()
        h["Content-Type"] = "application/json"
    req = urllib.request.Request(url, data=data, headers=h, method=method)
    try:
        with urllib.request.urlopen(req, timeout=timeout) as r:
            raw = r.read()
            return r.status, (json.loads(raw) if raw else None)
    except urllib.error.HTTPError as e:
        raw = e.read()
        try:
            return e.code, json.loads(raw)
        except Exception:
            return e.code, raw.decode("utf-8", "replace")[:300]


def cached(key, ttl, fn):
    hit = _cache.get(("c",) + key)
    if hit and hit[0] > time.time():
        return hit[1]
    val = fn()
    _cache[("c",) + key] = (time.time() + ttl, val)
    return val


def tmdb(path: str, **params):
    params = {"api_key": tmdb_key(), "language": CFG["lang"], **params}
    url = f"https://api.themoviedb.org/3{path}?{urllib.parse.urlencode(params)}"

    def fetch():
        st, j = http_json("GET", url)
        if st != 200:
            raise RuntimeError(f"TMDB {st} on {path}")
        return j
    return cached(("tmdb", path, tuple(sorted(params.items()))), 6 * 3600, fetch)


def iso(ts: float) -> str:
    return datetime.fromtimestamp(ts, timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.000Z")


def plex_token() -> str:
    return secret("PLEX_TOKEN")


def guid_ids(md: dict | None) -> dict:
    """External IDs of a Plex item (new agents: Guid[]; old ones: legacy guid)."""
    ids: dict = {}
    for g in (md or {}).get("Guid") or []:
        gid = g.get("id", "")
        for pre, key in (("imdb://", "imdb"), ("tmdb://", "tmdb"), ("tvdb://", "tvdb")):
            if gid.startswith(pre):
                v = gid[len(pre):]
                ids[key] = v if key == "imdb" else (int(v) if v.isdigit() else None)
    m = re.match(r"com\.plexapp\.agents\.(imdb|themoviedb|thetvdb)://([^?/]+)", (md or {}).get("guid", ""))
    if m:
        k = {"imdb": "imdb", "themoviedb": "tmdb", "thetvdb": "tvdb"}[m.group(1)]
        v = m.group(2)
        if k == "imdb" and v.startswith("tt"):
            ids.setdefault("imdb", v)
        elif k != "imdb" and v.isdigit():
            ids.setdefault(k, int(v))
    return {k: v for k, v in ids.items() if v}


VIEW_COLS = 'id, metadata_type, guid, grandparent_guid, title, grandparent_title, parent_index, "index", viewed_at, originally_available_at'


def plex_resolve(guid: str | None) -> tuple[dict, dict]:
    """Plex GUID (plex://show/…) -> (external ids, provider metadata)."""
    if not guid:
        return {}, {}
    if guid.startswith("plex://"):
        rk = guid.rsplit("/", 1)[-1]

        def fetch():
            st, j = http_json("GET", f"https://metadata.provider.plex.tv/library/metadata/{rk}",
                              {"X-Plex-Token": plex_token()})
            if st != 200 or not isinstance(j, dict):
                raise RuntimeError(f"Plex metadata provider {st}")
            return ((j.get("MediaContainer") or {}).get("Metadata") or [{}])[0]
        try:
            md = cached(("plexmd", rk), 7 * 86400, fetch)
        except RuntimeError:
            md = {}
        ids = guid_ids(md)
        if not ids:
            # The provider can 404 on a GUID Plex just assigned (new titles) while the
            # local library already holds the external IDs: use those.
            local = plex_local_guids(guid)
            ids, md = guid_ids(local), {**local, **md}
        if not ids:
            raise RuntimeError("Plex: no external IDs for " + guid)
        return ids, md
    return guid_ids({"guid": guid}), {}


def plex_local_guids(guid: str) -> dict:
    """External IDs Plex stored in its own library for a GUID (tags of type 314),
    completed with TMDB external_ids. Empty if the item is no longer in the library."""
    try:
        c = sqlite3.connect(Path(CFG["plex_db"]).as_uri() + "?mode=ro", uri=True, timeout=10)
        try:
            row = c.execute("SELECT id, title, year FROM metadata_items WHERE guid=? LIMIT 1", (guid,)).fetchone()
            if not row:
                return {}
            tags = [t for (t,) in c.execute(
                "SELECT t.tag FROM taggings tg JOIN tags t ON t.id=tg.tag_id"
                " WHERE tg.metadata_item_id=? AND t.tag_type=314", (row[0],))]
        finally:
            c.close()
    except sqlite3.Error:
        return {}
    md = {"title": row[1], "year": row[2], "Guid": [{"id": t} for t in tags]}
    ids = guid_ids(md)
    if ids.get("tmdb") and not (ids.get("imdb") and ids.get("tvdb")):
        kind = "movie" if "/movie/" in guid else "tv"
        try:
            ext = tmdb(f"/{kind}/{ids['tmdb']}/external_ids")
            for k, src in (("imdb", "imdb_id"), ("tvdb", "tvdb_id")):
                if ext.get(src) and k not in ids:
                    md["Guid"].append({"id": f"{k}://{ext[src]}"})
        except Exception:
            pass
    return md
