#!/usr/bin/env python3
"""Makes every picture of MiSalaTV's mark, a TV over a sofa, from the
drawing below: python3 docs/brand/make.py (needs resvg, ImageMagick and
headless Chrome). With "public" it also writes the README's and the site's;
pushing the site's publishes the landing.

The screen says what goes on: lit (green) while something plays, amber when
a title waits for you, an outline at rest. Each app's icon is the lit one."""
import pathlib, subprocess, sys, tempfile

ROOT = pathlib.Path(__file__).resolve().parents[2]
TILE, SOFA, LIT, ASK = "#1a1a1d", "#f5f4f1", "#2dd4bf", "#f5b95b"

# on a 64 grid; small has no cushions
ARMS = "M2 41a4.5 4.5 0 0 1 9 0v7h42v-7a4.5 4.5 0 0 1 9 0v11a5 5 0 0 1-5 5H7a5 5 0 0 1-5-5z"
CUSHIONS = ('<rect x="13" y="38" width="18" height="8" rx="2.5"/>'
            '<rect x="33" y="38" width="18" height="8" rx="2.5"/>')


def screen(x, y, w, h, r, light, line):
    if light:
        return f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="{r}" fill="{light}"/>'
    return (f'<rect x="{x + line / 2}" y="{y + line / 2}" width="{w - line}" height="{h - line}" rx="{max(r - line / 2, 0)}" '
            f'fill="none" stroke="{SOFA}" stroke-width="{line}"/>')


def mark(light=LIT):
    return screen(14, 7, 36, 21, 3, light, 3) + f'<g fill="{SOFA}"><path d="{ARMS}"/>{CUSHIONS}</g>'


def svg(side, body):
    return f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {side} {side}">{body}</svg>\n'


def lockup(height):
    """The mark beside the name, cut to the drawing: aligned by their
    baselines, the name stands on the same floor as the sofa."""
    return f'<svg viewBox="2 7 60 50" width="{height * 1.2:g}" height="{height}">{mark()}</svg>'


def tile(light=LIT, room=0.70, radius=0.25, inset=0.0, ground=TILE):
    """The mark on its tile, 64 units a side: room is the mark's share of it."""
    t = 64 * (1 - 2 * inset)
    k, o = t * room / 64, 64 * inset
    back = f'<rect x="{o:g}" y="{o:g}" width="{t:g}" height="{t:g}" rx="{t * radius:g}" fill="{ground}"/>'
    m = 32 - 32 * k
    return svg(64, f'{back}<g transform="translate({m:g} {m:g}) scale({k:g})">{mark(light)}</g>')


def tiny(side, light=LIT):
    """Drawn on the pixels of a 16 or 24 px icon."""
    if side == 16:
        s, sofa = screen(4, 3, 8, 5, 1, light, 1), "M2 10a1 1 0 0 1 2 0v1h8v-1a1 1 0 0 1 2 0v2a1 1 0 0 1-1 1H3a1 1 0 0 1-1-1z"
    else:
        s, sofa = screen(6, 4, 12, 8, 1.5, light, 1.5), "M3 15.5a1.5 1.5 0 0 1 3 0V17h12v-1.5a1.5 1.5 0 0 1 3 0v3a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 18.5z"
    return svg(side, f'<rect width="{side}" height="{side}" rx="{side / 4:g}" fill="{TILE}"/>{s}<path d="{sofa}" fill="{SOFA}"/>')


def png(path, side, art):
    path = ROOT / path if isinstance(path, str) else path
    path.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.NamedTemporaryFile("w", suffix=".svg") as f:
        f.write(art); f.flush()
        subprocess.run(["resvg", "-w", str(side), "-h", str(side), f.name, str(path)], check=True, stdout=subprocess.DEVNULL)


def icon(path, side, light=LIT):
    """An app's icon at that size: the small ones are drawn on their pixels."""
    grid = {16: 16, 24: 24, 32: 16, 48: 24}.get(side)
    png(path, side, tiny(grid, light) if grid else tile(light, room=0.76 if side <= 64 else 0.70))


def ico(path, sides, light=LIT):
    with tempfile.TemporaryDirectory() as d:
        files = [pathlib.Path(d) / f"{s}.png" for s in sides]
        for f, s in zip(files, sides):
            icon(f, s, light)
        subprocess.run(["magick", *map(str, files), str(ROOT / path)], check=True)


def main():
    web = "misalatv/web/public/"
    (ROOT / web / "favicon.svg").write_text(tile(room=0.78))
    for n in (192, 512):
        icon(f"{web}icon-{n}.png", n)
    full = dict(radius=0)
    png(web + "icon-maskable.png", 512, tile(room=0.56, **full))
    png(web + "apple-touch-icon.png", 180, tile(room=0.66, **full))
    for dpi, n in (("xhdpi", 96), ("xxhdpi", 144), ("xxxhdpi", 192)):
        icon(f"androidtv/app/src/main/res/mipmap-{dpi}/ic_launcher.png", n)
    adaptive(ROOT / "androidtv/phone/src/main/res")
    beside(ROOT / "androidtv/common/src/main/res/drawable/mark.xml")
    for n in (16, 32, 48, 128):
        icon(f"extension/icons/icon-{n}.png", n)
    icon("extension/store/icon-128.png", 128)
    png("packaging/macos/app/AppIcon.png", 1024, tile(inset=100 / 1024))
    ico("packaging/windows/misalatv.ico", (16, 24, 32, 48, 64, 128, 256))
    for name, light in (("on", LIT), ("ask", ASK), ("rest", None)):
        ico(f"misalatv/internal/tray/{name}.ico", (16, 24, 32, 48, 64), light)
    msix = "packaging/windows/msix/Assets/"
    for n in (16, 24, 32, 48, 256):
        for kind in ("", "_altform-unplated"):
            icon(f"{msix}Square44x44Logo.targetsize-{n}{kind}.png", n)
    for scale in (1, 2):
        icon(f"{msix}Square44x44Logo.scale-{scale}00.png", 44 * scale)
        icon(f"{msix}StoreLogo.scale-{scale}00.png", 50 * scale)
        png(f"{msix}Square150x150Logo.scale-{scale}00.png", 150 * scale, tile(inset=1 / 6))
    banner(ROOT / "androidtv/app/src/main/res/drawable-xhdpi/banner.png")
    if "public" in sys.argv[1:]:
        (ROOT / "docs/img/logo.svg").write_text(tile())
        (ROOT / "site/favicon.svg").write_text(tile(room=0.78))
        ico("site/favicon.ico", (16, 32, 48))
        png("site/apple-touch-icon.png", 180, tile(room=0.66, **full))


def rounded(x, y, w, h, r):
    """A rounded rectangle as a path: Android's drawings have no <rect>."""
    a = f"a{r},{r} 0 0 1 "
    return (f"M{x + r},{y}h{w - 2 * r}{a}{r},{r}v{h - 2 * r}{a}-{r},{r}h-{w - 2 * r}{a}-{r},-{r}v-{h - 2 * r}{a}{r},-{r}z")


def beside(out):
    """The mark for the apps' top bar, cut like lockup."""
    sofa = ARMS + rounded(13, 38, 18, 8, 2.5) + rounded(33, 38, 18, 8, 2.5)
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(f"""<?xml version="1.0" encoding="utf-8"?>
<!-- Made by docs/brand/make.py -->
<vector xmlns:android="http://schemas.android.com/apk/res/android"
    android:width="28.8dp" android:height="24dp" android:viewportWidth="60" android:viewportHeight="50">
    <group android:translateX="-2" android:translateY="-7">
        <path android:fillColor="{LIT}" android:pathData="{rounded(14, 7, 36, 21, 3)}" />
        <path android:fillColor="{SOFA}" android:pathData="{sofa}" />
    </group>
</vector>
""")


def adaptive(res):
    """The phone's icon in layers: each launcher cuts it to its own shape."""
    k = 0.72  # inside the circle every launcher keeps
    at = 54 - 32 * k
    sofa = ARMS + rounded(13, 38, 18, 8, 2.5) + rounded(33, 38, 18, 8, 2.5)
    note = "<!-- Made by docs/brand/make.py -->"
    head = f'<?xml version="1.0" encoding="utf-8"?>\n{note}\n'
    (res / "drawable/ic_launcher_mark.xml").write_text(f"""{head}<vector xmlns:android="http://schemas.android.com/apk/res/android"
    android:width="108dp" android:height="108dp" android:viewportWidth="108" android:viewportHeight="108">
    <group android:translateX="{at:g}" android:translateY="{at:g}" android:scaleX="{k}" android:scaleY="{k}">
        <path android:fillColor="{LIT}" android:pathData="{rounded(14, 7, 36, 21, 3)}" />
        <path android:fillColor="{SOFA}" android:pathData="{sofa}" />
    </group>
</vector>
""")
    (res / "values/ic_launcher.xml").write_text(f"""{head}<resources>
    <color name="ic_launcher_ground">{TILE}</color>
</resources>
""")
    folder = res / "mipmap-anydpi"
    folder.mkdir(exist_ok=True)
    (folder / "ic_launcher.xml").write_text(f"""{head}<adaptive-icon xmlns:android="http://schemas.android.com/apk/res/android">
    <background android:drawable="@color/ic_launcher_ground" />
    <foreground android:drawable="@drawable/ic_launcher_mark" />
    <monochrome android:drawable="@drawable/ic_launcher_mark" />
</adaptive-icon>
""")


def banner(out):
    """Android TV's home screen: the mark and the name."""
    font = (ROOT / "site/fonts/inter.woff2").as_uri()
    html = f"""<!doctype html><meta charset="utf-8"><style>
@font-face {{ font-family: Inter; src: url({font}); font-weight: 100 900; }}
body {{ margin: 0; width: 640px; height: 360px; background: #0a0a0b; color: {SOFA}; display: flex; align-items: center; justify-content: center;
  font: 600 84px/1 Inter; letter-spacing: -.035em; }}
div {{ display: flex; align-items: baseline; gap: 24px; }} b {{ font-weight: 600; color: {LIT}; }}
</style><div>{lockup(100)}<span>misala<b>.tv</b></span></div>"""
    with tempfile.TemporaryDirectory() as d:
        page = pathlib.Path(d) / "banner.html"
        page.write_text(html)
        subprocess.run(["google-chrome-stable", "--headless", "--disable-gpu", "--hide-scrollbars", "--force-device-scale-factor=1",
                        "--window-size=640,360", f"--user-data-dir={d}/profile", f"--screenshot={out}", page.as_uri()],
                       check=True, capture_output=True, timeout=60)


if __name__ == "__main__":
    main()
