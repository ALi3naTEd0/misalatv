#!/usr/bin/env python3
"""Writes the landing's inner pages (site/download.html, apps.html,
how-it-works.html, faq.html) and its sitemap. The menu, the footer, the
download cards and the icons are taken from site/index.html, so they are
written once: change them there and run this again.

    python3 docs/site/make.py
"""
import html
import pathlib
import re

SITE = pathlib.Path(__file__).resolve().parents[2] / 'site'
BASE = 'https://misala.tv/'
GITHUB = 'https://github.com/ALi3naTEd0/misalatv'
index = (SITE / 'index.html').read_text()


def cut(pattern, text=index):
    found = re.findall(pattern, text, re.S)
    assert len(found) == 1, f'{pattern}: {len(found)} matches'
    return found[0]


def inner(fragment):
    """The home's links, from another page."""
    return re.sub(r'href="#(\w*)"', lambda m: 'href="./"' if m[1] in ('top', '') else f'href="./#{m[1]}"', fragment)


def section(ident):
    return cut(rf'<section id="{ident}".*?</section>')


header = inner(cut(r'<header class="nav">.*?</header>'))
footer = inner(cut(r'<footer>.*?</footer>'))
posters = ' Posters and stills on this page come from TMDB and belong to their studios; they are shown as examples.'
assert posters in footer
footer = footer.replace(posters, '')  # the inner pages show none
symbols = dict((m[1], m[0]) for m in re.finditer(r'<symbol id="([\w-]+)".*?</symbol>', index, re.S))
ask = cut(r'<div class="ask">.*?</div>\s*</div>', section('faq'))
servers = cut(r'<div class="oses">.*?</div>', section('install'))
note = cut(r'<p class="muted small center" id="release-note">.*?</p>', section('install'))
apps = cut(r'<div class="oses apps">.*?</div>', section('apps')).replace('oses apps', 'oses exts')
apps = apps.replace(cut(r'\s*<a class="card os" href="[^"]*#install">.*?</a>', apps), '')  # Docker is the server: it is in Download
exts = cut(r'<div class="oses exts">.*?</div>', section('extension'))
questions = re.findall(r'<details>.*?</details>', section('faq'), re.S)


def cmd(text):
    return f'<pre tabindex="0"><code>{html.escape(text)}</code></pre>'


def q(question, answer):
    return f'<details><summary>{question}</summary><p>{answer}</p></details>'


def final(title, lead, *buttons):
    links = ''.join(f'<a class="btn {"ghost " if i else ""}big" href="{href}">{text}</a>' for i, (href, text) in enumerate(buttons))
    return f'''<section class="final reveal" aria-labelledby="final-h">
  <h2 id="final-h">{title}</h2>
  <p class="lead center">{lead}</p>
  <div class="ctas center">{links}</div>
</section>'''


PAGES = {}

PAGES['download'] = dict(
    title='Download misala.tv for Windows, macOS, Linux and Docker',
    description='Get misala.tv free: from the Microsoft Store on Windows, an installer on macOS, apt, dnf or yay on Linux, and Docker for a NAS. Install it once at home and it keeps the history of what you watch.',
    h1='Download misala.tv',
    lead='Free and open source. Install it once, on a computer that stays on at home, and open it from any browser.',
    body=f'''<section class="install top">
  {servers}
  {note}
</section>

<section class="doc" aria-label="Install it on your system">
  <article id="windows"><h2>Windows</h2><div>
    <p>Get it from the <a href="https://apps.microsoft.com/detail/9N2NGKQZN9P2">Microsoft Store</a> and open it. No warnings, and the Store keeps it up to date. Or from a terminal:</p>
    {cmd('winget install 9N2NGKQZN9P2 --source msstore')}
    <p>Removing the Store's app deletes your history with it: save a copy first in Settings → Backup.</p>
  </div></article>
  <article id="macos"><h2>macOS</h2><div>
    <p>Download the <code>.pkg</code> above and open it. It works on Apple silicon and Intel, from macOS 12, and starts when you sign in.</p>
    <p>It is not signed yet, so the first time macOS can't verify the developer: open System Settings → Privacy &amp; Security, press <b>Open Anyway</b>, and open the package again. When macOS asks about devices on your local network, say <b>Allow</b>: that is how misala.tv sees your TVs.</p>
  </div></article>
  <article id="linux"><h2>Linux</h2><div>
    <p>Ubuntu, Debian, Mint, Pop!_OS and Fedora: one line adds <a href="https://ali3nated0.github.io/misalatv/">misala.tv's repository</a>, so new versions come with your system's updates.</p>
    {cmd('curl -fsSL https://ali3nated0.github.io/misalatv/install.sh | sudo sh')}
    <p>Arch, Manjaro and EndeavourOS:</p>
    {cmd('yay -S misalatv-bin')}
    <p>On x86-64 and ARM, a Raspberry Pi included.</p>
  </div></article>
  <article id="docker"><h2>Docker</h2><div>
    <p>For a NAS, Unraid or a home server, on x86-64 and ARM. The host's network lets it find your TVs.</p>
    {cmd("""docker run -d --name misalatv --restart unless-stopped \\
  --network host -v misalatv:/config \\
  -e TZ=America/Mexico_City ghcr.io/ali3nated0/misalatv""")}
    <p>Put your own time zone in <code>TZ</code>, then open <code>http://your-server:7791</code>. The page asks for a key: it is in the log, <code>docker logs misalatv</code>, and works once. <a href="{GITHUB}#install">Docker Compose and more</a></p>
    <p>Umbrel and Home Assistant have <a href="https://github.com/ALi3naTEd0/misalatv-apps">our own store</a>; Unraid and CasaOS, <a href="{GITHUB}/tree/main/packaging/homeserver">a template each</a>.</p>
  </div></article>
</section>

<section class="install reveal">
  <h2>After you install it</h2>
  <ol class="steps after">
    <li><b>Open it.</b> misala.tv works in the background and opens its setup in your browser.</li>
    <li><b>Follow the setup.</b> Country, TVs (it finds them), Plex, Trakt, Simkl. Every step is optional.</li>
    <li><b>Add the rest when you want.</b> <a href="apps">The apps and the browser extension</a> link to it.</li>
  </ol>
</section>''',
    final=final('Something not working?', 'Most answers are one page away, and there are people on Discord.', ('faq', 'Read the FAQ'), ('https://discord.gg/242PSpcWTe', 'Ask on Discord')))

PAGES['apps'] = dict(
    title='misala.tv apps: Android phone, Android TV, Chrome and Firefox',
    description='The misala.tv app for Android phones and Android TV, and its extension for Chrome, Edge, Brave and Firefox: what you watch on the TV, the phone and the browser, in one history.',
    h1='Apps and browser extension',
    lead='The TV, the phone and the browser, in the same history. They link to the computer at home.',
    body=f'''<section class="install top">
  {apps}
</section>

<section class="doc" aria-label="Apps">
  <article id="phone"><h2>Android phone</h2><div>
    <p>Your dashboard as an app, with a widget of what is playing and notices when a new episode is out or a title needs you. It can also add what you watch on the phone itself.</p>
    <p>Open the <code>.apk</code> and allow your browser to install it. In misala.tv, turn on Settings → Remote access: on your home Wi-Fi the app finds it, and you allow the phone with a code. Android 8 or newer.</p>
  </div></article>
  <article id="tv"><h2>Android TV</h2><div>
    <p>Up next, For you and Where to watch, on the big screen. There is nothing to download: once misala.tv is linked to your Android TV or Google TV, it installs the app there and keeps it up to date. Android 7 or newer.</p>
    <p>To link a TV or box, turn on Developer options and USB debugging on it, then add it in misala.tv's Settings and accept the question on the TV.</p>
  </div></article>
  <article id="iphone"><h2>iPhone and iPad</h2><div>
    <p>There is no app, but the dashboard opens in Safari and adds to your home screen. At home over Wi-Fi, or anywhere with a free <a href="./#account">misala.tv account</a>.</p>
  </div></article>
</section>

<section id="extension" class="install">
  <h2>In the browser</h2>
  <p class="lead center">What you watch on Netflix, Prime Video, YouTube, HBO Max, Disney+, Tubi, Pluto TV, ViX and more in the browser, in the same history, with its quality.</p>
  {exts}
  <ol class="steps after">
    <li><b>Add it</b> from your browser's store. It updates itself.</li>
    <li><b>Link it:</b> the extension's button → Link to misala.tv. The browser shows up with your TVs.</li>
    <li><b>Play something.</b> It shows in Now playing. The extension reads only those sites: no history, cookies or other tabs.</li>
  </ol>
</section>''',
    final=final('First, the server.', 'The apps and the extension need misala.tv running on a computer at home.', ('download', 'Download misala.tv'), ('how-it-works', 'How it works')))

PAGES['how-it-works'] = dict(
    title='How misala.tv works: from your TV to Trakt and Simkl',
    description='How misala.tv knows what plays on your Android TV, Plex or browser, finds the exact Netflix or Prime Video episode, and sends it to Trakt and Simkl by ID. Your history stays on your computer.',
    h1='How it works',
    lead='One small program on a computer at home hears what your TV plays, works out the exact title, and keeps it. This is the whole path.',
    body=f'''<section class="doc top" aria-label="From play to history">
  <article id="hears"><h2>It hears what plays</h2><div>
    <p>misala.tv asks each source over your home network, every few seconds:</p>
    <ul class="list">
      <li><b>Android TV and Google TV:</b> the app, whether it plays or is paused, the position and the real quality.</li>
      <li><b>Plex, Jellyfin, Emby and Kodi:</b> the exact title, from the server or the player itself. No webhooks and no Plex Pass.</li>
      <li><b>VLC and mpv on that computer:</b> the film or episode, from the file's name and length. Music and home videos stay out.</li>
      <li><b>Your browser:</b> the streaming site and its title, through <a href="apps#extension">the extension</a>.</li>
    </ul>
  </div></article>
  <article id="identifies"><h2>It finds the exact title</h2><div>
    <p>Many TV apps say the title. Netflix and Prime Video say only that they are playing, so misala.tv reads your own profile's viewing activity and lines it up with the TV until it has the episode.</p>
    <p>You sign in yourself, on the service's own page. Your password never reaches misala.tv. When it isn't sure, it asks you, and it remembers what you answer.</p>
  </div></article>
  <article id="counts"><h2>It counts what you really watched</h2><div>
    <p>A viewing counts at 80, 85 or 90 %, as you choose. A pause and a resume are one viewing, not two. Trailers and previews stay out. If it was someone else, mark it “Not mine” and it comes back out, from Trakt and Simkl too.</p>
  </div></article>
  <article id="sends"><h2>It sends it, if you want</h2><div>
    <p>To Trakt and Simkl, by the title's ID and only once, at the end or live while you watch. To Discord, as your status. All of it is optional: without them, misala.tv is your history on its own.</p>
  </div></article>
</section>

<section class="wide reveal" aria-labelledby="away-h">
  <h2 id="away-h" class="center">Away from home</h2>
  <p class="lead center">With a free misala.tv account, your phone opens your dashboard from anywhere.</p>
  <img class="arch" src="img/architecture.svg" width="960" height="640" loading="lazy" alt="Your home: the TVs report to misala.tv on your computer, which keeps the history. A phone anywhere signs in to your account, whose relay passes requests down a connection misala.tv opened from home, and keeps nothing.">
  <p class="muted center after-pic">misala.tv opens the connection itself, so there are no ports to forward. The account passes your pages along and keeps none of them. At home you can skip the account: Remote access opens it over your Wi-Fi.</p>
</section>''',
    final=final('See it with your own TV.', 'The setup finds your devices, and every step is optional.', ('download', 'Download misala.tv'), ('faq', 'Read the FAQ')))

more = [
    ('Getting started', [
        questions[0],
        q('Is this MiSalaTV?', 'Yes, the same app with its new name. The Microsoft Store still says MiSalaTV.'),
        q('What do I need?', 'A computer that stays on at home, with Windows, macOS or Linux, or a NAS that runs Docker, on the same network as your TVs. A Raspberry Pi is enough. <a href="download">Download misala.tv</a>'),
        questions[2],
        q('Which streaming services work?', 'On Android TV, any app that plays video is recorded. Tested with real viewings there: Netflix, Prime Video, HBO Max, Disney+, YouTube, Tubi and Plex. In the browser: Netflix, Prime Video, HBO Max, YouTube, Tubi, Pluto TV, ViX and USA Network. Others, such as Apple TV, Crunchyroll, Paramount+, Peacock, Hulu and MUBI, are there but not confirmed yet. ' f'<a href="{GITHUB}/blob/main/docs/services.md">The full list</a>'),
        q('Is it finished?', 'Not yet: it is a beta. It works every day on its author’s setup, and new versions come often. Expect rough edges, and say so when you find one.'),
    ]),
    ('Trakt, Simkl and Plex', [
        q('Is misala.tv an alternative to Trakt or Simkl?', 'No, it works with them. Trakt and Simkl remember what you watch. misala.tv notices it: on your TV, in your browser, on Plex and in the players on your computer, and sends the same to both. If you use neither, it keeps your history on its own.'),
        questions[1],
        q('How do I connect Trakt, Simkl or Discord?', 'In Settings, each one on its own. For Trakt and Simkl, press Connect: misala.tv shows a code, and you type it at trakt.tv/activate or simkl.com/pin. For Discord, turn on the status there, with Discord open on the same computer.'),
        q('Can it send Netflix or Prime Video to Trakt from a TV?', 'Yes. Connect Netflix or Prime Video and Trakt in Settings, and watch on your Android TV as always. misala.tv finds the exact episode and sends it to Trakt once you have watched enough of it.'),
        q('Do I need Plex Pass?', 'No. misala.tv asks your Plex server itself, without webhooks. Jellyfin, Emby and Kodi link in Settings too.'),
        q('Does it work with VLC or mpv?', 'Yes, on the computer misala.tv runs on: Settings → Players on this computer. It knows a film or an episode by the file’s name and length, and leaves out music and home videos. On Windows and macOS, VLC also needs its web interface on; Settings says where.'),
        q('Will it send things twice?', 'Not by itself: each viewing goes once, by its ID. If another tool already sends the same thing to Trakt or Simkl, let only one of them do it.'),
        q('Can I bring the history I already have?', 'Yes, from Letterboxd, IMDb, TV Time or a spreadsheet, in Settings → Data. It counts as seen and shapes your suggestions. It is not sent to Trakt or Simkl.'),
    ]),
    ('How it behaves', [
        questions[3],
        q('Someone else watched on my TV. What then?', 'Mark it “Not mine” and it leaves your history, and Trakt and Simkl with it. On Netflix, misala.tv reads only your own profile.'),
        q('Does it slow down the TV or change what plays?', 'It only asks the TV what is playing. It doesn’t touch the video, the ads or the apps.'),
        questions[4],
    ]),
    ('Your data', [
        questions[5],
        q('Does misala.tv see my Netflix password?', 'No. You sign in on Netflix’s own page, in a window misala.tv opens. It keeps that session on your computer to read your viewing activity.'),
        q('How do I remove it?', 'Like any other program. On Windows, the Store’s version takes your history with it, so save a copy first in Settings → Backup. On Linux the history stays in <code>~/.config/misalatv</code> until you delete it. On macOS, run <code>sudo misalatv-uninstall</code>.'),
    ]),
]
groups = '\n'.join(f'  <h2 class="group">{name}</h2>\n  ' + '\n  '.join(inner(item) for item in items) for name, items in more)
PAGES['faq'] = dict(
    title='misala.tv FAQ: TVs, streaming services, Trakt and privacy',
    description='Answers about misala.tv: which TVs and streaming services work, sending Netflix and Prime Video to Trakt or Simkl, Plex without Plex Pass, what it costs and where your history is kept.',
    h1='Frequently asked questions',
    lead='What people ask before installing it, and after.',
    body=f'''<section class="faq top">
{groups}
  {ask}
</section>''',
    final=final('Start your history tonight.', 'Install it once at home. From then on, everything you watch puts itself in order.', ('download', 'Download misala.tv'), ('apps', 'See the apps')))


def page(name, p):
    menu = header.replace(f'<a href="{name}">', f'<a href="{name}" aria-current="page">')
    content = f'''<section class="phead">
  <h1>{p['h1']}</h1>
  <p class="lead center">{p['lead']}</p>
</section>

{p['body']}

{p['final']}'''
    used = ''.join(symbols[i] for i in dict.fromkeys(re.findall(r'href="#(lg-[\w-]+)"', content)))
    sprite = f'<svg width="0" height="0" style="position:absolute" aria-hidden="true">{used}</svg>\n' if used else ''
    title, desc = html.escape(p['title']), html.escape(p['description'])
    return f'''<!doctype html>
<!-- Written by docs/site/make.py: change it there. -->
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{title}</title>
<meta name="description" content="{desc}">
<link rel="canonical" href="{BASE}{name}">
<meta property="og:title" content="{title}">
<meta property="og:description" content="{desc}">
<meta property="og:type" content="website">
<meta property="og:site_name" content="misala.tv">
<meta property="og:url" content="{BASE}{name}">
<meta property="og:image" content="{BASE}img/og.png">
<meta property="og:image:width" content="1200">
<meta property="og:image:height" content="630">
<meta name="twitter:card" content="summary_large_image">
<meta name="theme-color" content="#0a0a0b">
<link rel="icon" href="favicon.svg" type="image/svg+xml">
<link rel="preload" href="fonts/inter.woff2" as="font" type="font/woff2" crossorigin>
<link rel="stylesheet" href="style.css">
</head>
<body>
<div class="scrollbar" aria-hidden="true"><i></i></div>
<a class="skip" href="#main">Skip to content</a>

{menu}

<main id="main">
{sprite}
{content}

</main>

{footer}

<script src="common.js" defer></script>
</body>
</html>
'''


for name, p in PAGES.items():
    (SITE / f'{name}.html').write_text(page(name, p))
urls = ''.join(f'  <url><loc>{BASE}{name}</loc></url>\n' for name in ['', *PAGES])
(SITE / 'sitemap.xml').write_text(f'<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n{urls}</urlset>\n')
print('wrote', ', '.join(PAGES), 'and sitemap.xml')
