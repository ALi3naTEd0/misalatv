# misala.tv for Android TV, Google TV and phones

Three Gradle modules: `app/` is the TV app, `phone/` the phone app, and
`common/` what they share (reading media sessions, finding and linking to
misala.tv on the home network, sending it what plays, reading its API).

## The TV app

The app for the TV itself: it reads what plays on the box from Android's
media sessions (with notification access, which reads no notifications)
and runs misala.tv's engine inside it, with its database and the dashboard
on port 7791 for the home network. No computer and no ADB needed.

With misala.tv on a computer of the home, the app finds it on the home
network (not through a VPN the TV may have on), asks to be linked with a
4-digit code you allow there (the dashboard, or `misalatv allow <code>`),
and sends it what plays instead: a box misala.tv read over ADB keeps its
device and history, and ADB steps aside while the app reports. While that
computer is off, the app keeps what it reads (up to a day) and hands it
over in order when it is back, so nothing watched meanwhile is lost.

It starts on its own: Android starts the reader (notification access) at
boot and again if the system kills it; after "Force stop" in the TV's
settings, opening the app brings it back. On the Mi Box it was sending
again 27 s after a reboot (what it read before the network was up waited
and went over) and 4 s after its process was killed mid-video.

Its screen shows whether it works and where it sends, what plays, devices
asking to come in (when misala.tv runs on the TV), Up next and For you;
a card says "Watch on Netflix" when it opens the title itself (misala.tv
finds the service's ID for it in Wikidata, which knows the popular
titles: Netflix, HBO Max, Tubi, Disney+, Prime Video, Apple TV), and
"Open HBO Max" when it can only open the app.

It also opens what your phone sends it ("Play on TV" in the phone app):
the title comes with the answer to its next report, within 5 s.

## The phone app

The only misala.tv app a phone needs: it opens on the **dashboard** of the
misala.tv it is linked to, the same page as on the computer, inside the
app (no need to add the dashboard to the home screen as well). The phone
was allowed in once, with its code, so the dashboard asks for no second
one: with its token the app asks misala.tv for a dashboard cookie
(`POST /api/v1/app/dashboard`, one per phone; it shows in Remote access
as "<phone> · app", where Remove takes it away and the app asks for a
new one) and keeps it in its web view. Links to other sites (Trakt, IMDb…)
open in the browser. Where the computer does not answer (away from home,
or it is off) the app says so, with **Try again** and, when this
misala.tv is linked to an account, **Open your account** in the browser.

**This phone** (top right) is the app's own screen. It links to misala.tv the
same way as the TV app (at home, on its Wi-Fi, with a code you allow
there; known by its install ID, so a new address keeps its device), and
then:

- **What plays on the phone** goes to your history as a device of its own,
  with notification access: only the video apps misala.tv knows (Netflix,
  YouTube, Prime Video, HBO Max, Disney+, Plex, Tubi…), never music, calls
  or anything else. Nothing is sent while nothing plays; away from home it
  waits on the phone and goes over when it is back.
  Most apps name what plays (HBO Max: show and episode). Prime Video's
  app names nothing and Netflix's often only "Episode 1", so those two are
  identified from your account's viewing activity once connected: Prime
  lists a title a few minutes in, so the session shows up named a couple
  of minutes after it starts. While nothing plays the phone shows as
  **Linked** on the dashboard, not Off.
- **Connect Netflix / Prime Video**: you sign in on the service's own page
  in the app; once you are in (and picked a profile) the session goes to
  misala.tv, which reads your viewing activity with it, as Connect Netflix
  does with a window on the computer. The phone keeps no copy afterwards.
  Your password stays on the service's page; misala.tv gets the session
  only. Once connected the button says **✓ Netflix connected · <profile>**
  (or Prime Video) and still connects again if the session stops working.
- **Which Prime Video profile**: Prime keeps one watch history per
  profile, and a session reads the history of the profile that was on
  when it was made. After connecting, the app says whose history it reads
  and asks: **Yes, <profile> is mine**, or **No, I'm <other>**. The second
  one opens Prime again: sign in, open Prime's profile menu (top right),
  pick your profile, wait for the page to load again and tap **Done**. The
  app checks on Prime's own watch-history page which profile is on, and
  hands the session over only when it is the one you picked (otherwise it
  says which one Prime still has on). Later, **Read <other>'s profile
  instead** switches again. misala.tv never switches profiles by itself:
  Amazon refuses that. Netflix has no such step: its viewing activity is
  the account's profile you picked when signing in.
- **Play on TV**: Up next and For you, each with a button that opens the
  title (or its app) on a TV with misala.tv's app.
- **Notifications** every 15 minutes while it reaches misala.tv: a device
  waiting to come in (with its code), a show back in Up next with a new
  episode.

The phone talks to misala.tv over the home network only for now (over
HTTPS with misala.tv's own certificate, as the TV app); away from home it keeps what plays for later, and
the dashboard is on your account in the browser.

## Updates

Both apps look at misala.tv's releases on GitHub every six hours
(`common/.../Update.kt`) and update through Android's own installer, checked
against the release's checksums; Android refuses an app signed with another
key. You allow it once, in Android's "Install unknown apps" for misala.tv:
**This phone → Allow updates** on the phone, the **Update** button on the TV.
From Android 12 on it is then silent, while nothing plays and the app is not
on screen, each version tried once; before 12 Android asks to confirm. A TV
misala.tv reads over USB debugging also gets the app from the computer. Hand
builds never look, and a build for Google Play must leave this out.

## Releases

A `v*` tag builds `misalatv-androidtv_<version>.apk` and
`misalatv-phone_<version>.apk` in CI (the "Android apps" job in
.github/workflows/release.yml), the TV app with misala.tv's TMDB key
inside, both signed with misala.tv's key (the ANDROID_KEYSTORE* secrets), so
each version installs over the last. A manual run of the workflow builds
the same APKs, kept 3 days, published nowhere. A local release build
takes its version from `-PmisalatvVersion=$(packaging/version.sh)`, and the TV app
has no TMDB key: set MISALATV_TMDB_KEY or link the TV to a PC.

## Build

Needs the Android SDK (platform 35), the NDK and Go with gomobile:

```bash
(cd misalatv && go install golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind)  # the version go.mod pins
export ANDROID_HOME=~/Android/sdk ANDROID_NDK_HOME=~/Android/ndk/r30
cd misalatv && gomobile bind -target=android/arm,android/arm64 -androidapi 24 \
  -javapkg tv.misala.engine -o ../androidtv/app/libs/misalatv.aar ./mobile
cd ../androidtv && gradle assembleDebug   # Gradle 9.9+; both apps
```

A release build adds the TMDB key the same way the other releases do
(`-ldflags "-X github.com/ALi3naTEd0/misalatv/internal/identify.DefaultKey=…"`);
without it sessions are recorded but not identified.

## Try it on a box

```bash
adb install -r app/build/outputs/apk/debug/app-debug.apk
adb shell cmd notification allow_listener tv.misala.androidtv/tv.misala.app.SessionListener
```

(or on the TV: Settings → Apps → Special app access → Notification access → misala.tv.)
