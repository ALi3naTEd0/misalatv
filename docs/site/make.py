#!/usr/bin/env python3
"""Writes the landing's inner pages (site/download.html, apps.html,
how-it-works.html, the guides *-to-trakt.html, faq.html) and its sitemap. The menu, the footer, the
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

STEP_INSTALL = '''  <article id="install"><h2>1. Install misala.tv</h2><div>
    <p><a href="download">Download it</a> and open it. Its setup opens in your browser, and every step below is also in Settings.</p>
  </div></article>'''

STEP_TV = '''  <article id="tv"><h2>2. Let it see your TV</h2><div>
    <p>On the TV, open Settings → System → About and select <b>Android TV OS build</b> seven times. Then, in Settings → System → Developer options, turn on <b>USB debugging</b>, and <b>Network debugging</b> if it is there. The names change a little from one brand to another.</p>
    <p>In misala.tv, look for your TV and add it. The TV asks whether to allow it: tick <b>Always allow from this computer</b> and choose <b>Allow</b>. Only the computers you accept there can connect.</p>
  </div></article>'''


def step_trakt(n):
    return f'''  <article id="trakt"><h2>{n}. Connect Trakt</h2><div>
    <p>In Settings → Trakt, Simkl and Discord, press <b>Connect</b> and type the code it shows at trakt.tv/activate. Simkl connects the same way, and you can use both.</p>
  </div></article>'''


PAGES['netflix-to-trakt'] = dict(
    title='How to send Netflix on Android TV to Trakt automatically',
    description='Netflix on a TV never says which episode is playing, so most scrobblers miss it. How to get what you watch on Netflix on Android TV or Google TV into Trakt or Simkl by itself, for free.',
    h1='Netflix on your TV, to Trakt',
    lead='How to get what you watch on Netflix on Android TV or Google TV into Trakt by itself. It is free, and you set it up once.',
    body=f'''<section class="doc top" aria-label="Netflix on Android TV to Trakt">
  <article id="why"><h2>Why it usually fails</h2><div>
    <p>A browser extension can read the title on Netflix's page, but it can't see your TV. And on Android TV, the Netflix app says only that something is playing: not the show, not the episode.</p>
    <p>misala.tv fills that gap. It hears when your TV plays, reads your own profile's viewing activity on Netflix, and lines the two up until it has the exact episode. Then it sends it to Trakt by its ID.</p>
  </div></article>
  <article id="need"><h2>What you need</h2><div>
    <ul class="list">
      <li>An Android TV or Google TV: a box, or a TV that runs it. LG webOS, Samsung and Roku don't work.</li>
      <li>A computer that stays on at home, on the same network, with Windows, macOS or Linux.</li>
      <li>Chrome, Edge, Brave or Chromium on that computer, for signing in to Netflix.</li>
      <li>Your Netflix and Trakt accounts. Trakt's free one is enough.</li>
    </ul>
  </div></article>
{STEP_INSTALL}
{STEP_TV}
  <article id="netflix"><h2>3. Connect Netflix</h2><div>
    <p>In Settings → Netflix, press <b>Connect Netflix</b> and sign in on Netflix's own page. Your password never reaches misala.tv. Choose the profile you watch with: it is the only one it reads.</p>
  </div></article>
{step_trakt(4)}
  <article id="play"><h2>5. Watch something</h2><div>
    <p>Play Netflix on the TV as always. The title appears in Now playing once Netflix adds it to your activity, usually a few minutes in. When you have watched 80 % of it, it goes to Trakt. You can change that to 85 or 90 %.</p>
  </div></article>
  <article id="limits"><h2>Good to know</h2><div>
    <ul class="list">
      <li><b>It is not an official connection.</b> Netflix has no public way to read your activity. If it changes its page, this can stop until misala.tv is updated.</li>
      <li><b>It asks when it isn't sure</b>, instead of sending a guess. If it wasn't you, “Not mine” takes it back out of Trakt.</li>
      <li><b>One tool at a time.</b> If something else already sends your Netflix to Trakt, turn one of them off so nothing goes twice.</li>
      <li><b>It is a beta</b>, used every day with a Xiaomi Mi Box. Other TVs with Google TV should work the same, but have not been tried yet.</li>
    </ul>
  </div></article>
</section>

<section class="faq">
  <h2 class="group">Other ways you watch</h2>
  {q('And Netflix in the browser?', 'Add <a href="apps#extension">the extension for Chrome or Firefox</a>. What you watch there goes into the same history, and to Trakt too.')}
  {q('And Prime Video?', 'It doesn’t say the title on a TV either, so it connects in Settings too. <a href="prime-video-to-trakt">Prime Video to Trakt, step by step</a>')}
  {q('And HBO Max, Disney+ or Tubi on the TV?', 'There is nothing to connect: misala.tv reads the title from the TV. <a href="android-tv-to-trakt">Android TV to Trakt, step by step</a>')}
  {q('Will it send what I watched before?', 'No. It sends what you watch from the day you set it up.')}
</section>''',
    final=final('Watch tonight, find it in Trakt.', 'Free and open source. Your history stays on your computer.', ('download', 'Download misala.tv'), ('how-it-works', 'How it works')))

PAGES['prime-video-to-trakt'] = dict(
    title='How to send Prime Video on Android TV to Trakt automatically',
    description='Prime Video on a TV never says what is playing. How to get the movies and episodes you watch on Prime Video on Android TV or Google TV into Trakt or Simkl by itself, for free.',
    h1='Prime Video on your TV, to Trakt',
    lead='How to get what you watch on Prime Video on Android TV or Google TV into Trakt by itself. It is free, and you set it up once.',
    body=f'''<section class="doc top" aria-label="Prime Video on Android TV to Trakt">
  <article id="why"><h2>Why it usually fails</h2><div>
    <p>On Android TV, the Prime Video app gives its own name where the title should be. Anything listening to the TV knows that Prime Video is playing, and nothing else.</p>
    <p>Amazon does keep a watch history for each profile. misala.tv reads yours, compares it with when your TV was playing, and finds the exact movie or episode. Then it sends it to Trakt by its ID.</p>
  </div></article>
  <article id="need"><h2>What you need</h2><div>
    <ul class="list">
      <li>An Android TV or Google TV: a box, or a TV that runs it. LG webOS, Samsung and Roku don't work.</li>
      <li>A computer that stays on at home, on the same network, with Windows, macOS or Linux.</li>
      <li>Chrome, Edge, Brave or Chromium on that computer, for signing in to Prime Video.</li>
      <li>Your Prime Video and Trakt accounts. Trakt's free one is enough.</li>
    </ul>
  </div></article>
{STEP_INSTALL}
{STEP_TV}
  <article id="prime"><h2>3. Connect Prime Video</h2><div>
    <p>In Settings → Prime Video, press <b>Connect Prime Video</b> and sign in on Amazon's own page. Your password never reaches misala.tv.</p>
    <p>Each Prime profile has its own history, and misala.tv reads only one. If you have several, it asks <b>which one the TV uses</b>: with the wrong one, nothing you watch there is found.</p>
  </div></article>
{step_trakt(4)}
  <article id="play"><h2>5. Watch something</h2><div>
    <p>Play Prime Video on the TV as always. Amazon may add the title to your history while you watch or only when you stop, so it can show up late. When you have watched 80 % of it, or 85 or 90 if you prefer, it goes to Trakt, even if the title came afterwards.</p>
  </div></article>
  <article id="limits"><h2>Good to know</h2><div>
    <ul class="list">
      <li><b>A window may open for a few seconds.</b> Amazon closes the session every so often. misala.tv opens it again by itself on the computer, and only needs you if Amazon asks for the password.</li>
      <li><b>Using a VPN?</b> Keep one country for Prime Video. Jumping between countries often makes Amazon sign you out.</li>
      <li><b>It is not an official connection.</b> If Amazon changes its page, this can stop until misala.tv is updated.</li>
      <li><b>If it wasn't you</b>, “Not mine” takes it back out of Trakt.</li>
      <li><b>It is a beta</b>, used with a Xiaomi Mi Box. Other TVs with Google TV should work the same, but have not been tried yet.</li>
    </ul>
  </div></article>
</section>

<section class="faq">
  <h2 class="group">Other ways you watch</h2>
  {q('And Prime Video in the browser?', 'Add <a href="apps#extension">the extension for Chrome or Firefox</a>. What you watch there goes into the same history, and to Trakt too.')}
  {q('And Netflix?', 'It works in a similar way. <a href="netflix-to-trakt">Netflix to Trakt, step by step</a>')}
  {q('And HBO Max, Disney+ or Tubi on the TV?', 'There is nothing to connect: misala.tv reads the title from the TV. <a href="android-tv-to-trakt">Android TV to Trakt, step by step</a>')}
</section>''',
    final=final('Watch tonight, find it in Trakt.', 'Free and open source. Your history stays on your computer.', ('download', 'Download misala.tv'), ('how-it-works', 'How it works')))

PAGES['android-tv-to-trakt'] = dict(
    title='Android TV to Trakt: HBO Max, Disney+, YouTube and more',
    description='How to send what you watch on Android TV or Google TV to Trakt or Simkl by itself: HBO Max, Disney+, YouTube, Tubi, Netflix, Prime Video and Plex, with one free program at home.',
    h1='Android TV to Trakt',
    lead='One program at home sends what you watch on your TV to Trakt or Simkl, whichever app you use. Nothing to install on each app.',
    body=f'''<section class="doc top" aria-label="Android TV to Trakt">
  <article id="apps"><h2>Which apps work</h2><div>
    <ul class="list">
      <li><b>HBO Max, Disney+, YouTube and Tubi:</b> the TV gives the title, so there is nothing to connect.</li>
      <li><b>Netflix and Prime Video:</b> they don't give it, so each one is connected once. <a href="netflix-to-trakt">Netflix, step by step</a> · <a href="prime-video-to-trakt">Prime Video, step by step</a></li>
      <li><b>Plex:</b> from your own server, on any device.</li>
      <li><b>Others</b>, such as Apple TV, Crunchyroll, Paramount+, Pluto TV or ViX, are there but not confirmed yet on a TV. <a href="{GITHUB}/blob/main/docs/services.md">The full list</a></li>
    </ul>
  </div></article>
  <article id="need"><h2>What you need</h2><div>
    <ul class="list">
      <li>An Android TV or Google TV: a box, or a TV that runs it. LG webOS, Samsung and Roku don't work.</li>
      <li>A computer that stays on at home, on the same network, with Windows, macOS or Linux.</li>
      <li>A Trakt or Simkl account. The free one is enough.</li>
    </ul>
  </div></article>
{STEP_INSTALL}
{STEP_TV}
{step_trakt(3)}
  <article id="play"><h2>4. Watch something</h2><div>
    <p>Open an app on the TV and play. The title shows in Now playing, with the time left and the real quality. When you have watched 80 % of it, or 85 or 90 if you prefer, it goes to Trakt. A pause and a resume count as one viewing.</p>
  </div></article>
  <article id="limits"><h2>Good to know</h2><div>
    <ul class="list">
      <li><b>It asks when it isn't sure</b>, instead of sending a guess: some apps give only part of the title.</li>
      <li><b>If it wasn't you</b>, “Not mine” takes it back out of Trakt and Simkl.</li>
      <li><b>Without Trakt or Simkl</b> it works too: your history stays on your computer.</li>
      <li><b>It is a beta</b>, used every day with a Xiaomi Mi Box. Other TVs with Google TV should work the same, but have not been tried yet.</li>
    </ul>
  </div></article>
</section>''',
    final=final('Watch tonight, find it in Trakt.', 'Free and open source. Your history stays on your computer.', ('download', 'Download misala.tv'), ('how-it-works', 'How it works')))

more = [
    ('Getting started', [
        questions[0],
        q('Is this MiSalaTV?', 'Yes, the same app with its new name.'),
        q('What do I need?', 'A computer that stays on at home, with Windows, macOS or Linux, or a NAS that runs Docker, on the same network as your TVs. A Raspberry Pi is enough. <a href="download">Download misala.tv</a>'),
        questions[2],
        q('Which streaming services work?', 'On Android TV, any app that plays video is recorded. Tested with real viewings there: Netflix, Prime Video, HBO Max, Disney+, YouTube, Tubi and Plex. In the browser: Netflix, Prime Video, HBO Max, YouTube, Tubi, Pluto TV, ViX and USA Network. Others, such as Apple TV, Crunchyroll, Paramount+, Peacock, Hulu and MUBI, are there but not confirmed yet. ' f'<a href="{GITHUB}/blob/main/docs/services.md">The full list</a>'),
        q('Is it finished?', 'Not yet: it is a beta. It works every day on its author’s setup, and new versions come often. Expect rough edges, and say so when you find one.'),
    ]),
    ('Trakt, Simkl and Plex', [
        q('Is misala.tv an alternative to Trakt or Simkl?', 'No, it works with them. Trakt and Simkl remember what you watch. misala.tv notices it: on your TV, in your browser, on Plex and in the players on your computer, and sends the same to both. If you use neither, it keeps your history on its own.'),
        questions[1],
        q('How do I connect Trakt, Simkl or Discord?', 'In Settings, each one on its own. For Trakt and Simkl, press Connect: misala.tv shows a code, and you type it at trakt.tv/activate or simkl.com/pin. For Discord, turn on the status there, with Discord open on the same computer.'),
        q('Can it send Netflix or Prime Video to Trakt from a TV?', 'Yes. Connect Netflix or Prime Video and Trakt in Settings, and watch on your Android TV as always. misala.tv finds the exact episode and sends it to Trakt once you have watched enough of it. Step by step: <a href="netflix-to-trakt">Netflix</a>, <a href="prime-video-to-trakt">Prime Video</a>, <a href="android-tv-to-trakt">any other app</a>'),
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
<link rel="icon" href="favicon.ico" sizes="48x48">
<link rel="icon" href="favicon.svg" type="image/svg+xml">
<link rel="apple-touch-icon" href="apple-touch-icon.png">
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
