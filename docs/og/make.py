#!/usr/bin/env python3
"""Makes site/img/og.png, the picture a link to the site shows (WhatsApp,
X, Slack…): 1200×630, rendered with headless Chrome from the site's own
fonts and brand icons. Run from the repository: python3 docs/og/make.py"""
import pathlib, re, subprocess, sys, tempfile

root = pathlib.Path(__file__).resolve().parents[2]
site = root / "site"
index = (site / "index.html").read_text()
symbols = "".join(re.findall(r'<symbol id="lg-[^"]+".*?</symbol>', index, re.S))

brands = ["netflix", "hbomax", "youtube", "plex", "paramountplus", "crunchyroll", "tubi", "appletv", "trakt", "simkl"]
tiles = "".join(f'<svg viewBox="0 0 24 24"><use href="#lg-{b}"/></svg>' for b in brands)
sys.path.insert(0, str(root / "docs/brand"))
from make import lockup
logo = lockup(42)

html = f"""<!doctype html><meta charset="utf-8"><style>
@font-face {{ font-family: Inter; src: url({site.as_uri()}/fonts/inter.woff2); font-weight: 100 900; }}
html, body {{ margin: 0; width: 1200px; height: 630px; overflow: hidden; background: #0a0a0b; color: #f5f4f1; font-family: Inter; }}
body {{ position: relative; padding: 64px 72px; box-sizing: border-box; }}
.brand {{ display: flex; align-items: baseline; gap: 14px; line-height: 1; font-weight: 600; font-size: 34px; letter-spacing: -.02em; }}
.brand b {{ font-weight: 600; color: #2dd4bf; }}
h1 {{ font-weight: 600; font-size: 104px; line-height: 1; letter-spacing: -.045em; margin: 78px 0 0; }}
p {{ font-size: 27px; color: #b7b6b2; margin: 30px 0 0; }}
.row {{ position: absolute; left: 72px; right: 72px; bottom: 60px; padding-top: 34px; border-top: 1px solid rgba(255,255,255,.12); display: flex; justify-content: space-between; }}
.row svg {{ width: 44px; height: 44px; fill: #f5f4f1; }}
</style>
<svg width="0" height="0" style="position:absolute">{symbols}</svg>
<div class="brand">{logo}<span>misala<b>.tv</b></span></div>
<h1>All your streaming,<br>in one place.</h1>
<p>On the TV or in the browser: one history, on its own. Free and open source.</p>
<div class="row">{tiles}</div>
"""
with tempfile.TemporaryDirectory() as d:
    page = pathlib.Path(d) / "og.html"
    page.write_text(html)
    out = site / "img" / "og.png"
    subprocess.run(["google-chrome-stable", "--headless", "--disable-gpu", "--hide-scrollbars", "--force-device-scale-factor=1",
                    "--window-size=1200,630", f"--user-data-dir={d}/profile", f"--screenshot={out}", page.as_uri()],
                   check=True, capture_output=True)
    print(out)
