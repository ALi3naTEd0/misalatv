#!/usr/bin/env python3
"""Makes site/img/og.png, the picture a link to the site shows (WhatsApp,
X, Slack…): 1200×630, rendered with headless Chrome from the site's own
fonts and brand icons. Run from the repository: python3 docs/og/make.py"""
import pathlib, re, subprocess, tempfile

root = pathlib.Path(__file__).resolve().parents[2]
site = root / "site"
index = (site / "index.html").read_text()
symbols = "".join(re.findall(r'<symbol id="lg-[^"]+".*?</symbol>', index, re.S))

brands = [("netflix", "#e50914"), ("hbomax", "#ffffff"), ("youtube", "#ff0033"), ("plex", "#ebaf00"),
          ("paramountplus", "#0064ff"), ("crunchyroll", "#f47521"), ("tubi", "#ffff13"), ("appletv", "#ffffff"),
          ("trakt", "#ed1c24"), ("simkl", "#ffffff")]
tiles = "".join(f'<span class="t"><svg viewBox="0 0 24 24" fill="{c}"><use href="#lg-{b}"/></svg></span>' for b, c in brands)
logo = (site / "favicon.svg").read_text()

html = f"""<!doctype html><meta charset="utf-8"><style>
@font-face {{ font-family: Inter; src: url({site.as_uri()}/fonts/inter.woff2); font-weight: 100 900; }}
@font-face {{ font-family: SG; src: url({site.as_uri()}/fonts/space-grotesk.woff2); font-weight: 300 700; }}
html, body {{ margin: 0; width: 1200px; height: 630px; overflow: hidden; background: #0b0c0f; color: #f4f5f7; font-family: Inter; }}
body {{ position: relative; padding: 64px 72px; box-sizing: border-box;
  background: radial-gradient(620px 380px at 88% 18%, rgba(45,212,191,.22), transparent 70%),
              radial-gradient(520px 320px at 8% 100%, rgba(139,92,246,.18), transparent 70%), #0b0c0f; }}
.brand {{ display: flex; align-items: center; gap: 16px; font-family: SG; font-weight: 700; font-size: 38px; }}
.brand svg {{ width: 56px; height: 56px; }}
h1 {{ font-family: SG; font-weight: 700; font-size: 84px; line-height: 1.02; letter-spacing: -.025em; margin: 46px 0 0; }}
.hl {{ background: linear-gradient(92deg, #2dd4bf, #99f6e4 60%, #2dd4bf); -webkit-background-clip: text; color: transparent; }}
p {{ font-size: 27px; color: #b4b8c2; margin: 22px 0 0; }}
.row {{ position: absolute; left: 72px; right: 72px; bottom: 60px; display: flex; gap: 14px; }}
.t {{ width: 72px; height: 72px; border-radius: 18px; background: #15171c; border: 1px solid #23262e; display: grid; place-items: center; }}
.t svg {{ width: 38px; height: 38px; }}
.tag {{ position: absolute; right: 72px; top: 72px; padding: 10px 18px; border-radius: 99px; background: #15171c; border: 1px solid #23262e;
  font-size: 20px; color: #b4b8c2; }}
</style>
<svg width="0" height="0" style="position:absolute">{symbols}</svg>
<div class="brand">{logo}MiSalaTV</div>
<span class="tag">Free · open source</span>
<h1>All your streaming,<br><span class="hl">in one place.</span></h1>
<p>On the TV or in the browser: one history, on its own. Sent to Trakt and Simkl.</p>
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
