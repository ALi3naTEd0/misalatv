# MiSalaTV for Android TV and Google TV

The app for the TV itself: it reads what plays on the box from Android's
media sessions (with notification access, which reads no notifications)
and runs MiSalaTV's engine inside it, with its database and the dashboard
on port 7791 for the home network. No computer and no ADB needed.

With MiSalaTV on a computer of the home, the app finds it on the home
network (not through a VPN the TV may have on), asks to be linked with a
4-digit code you allow there (the dashboard, or `misalatv allow <code>`),
and sends it what plays instead: a box MiSalaTV read over ADB keeps its
device and history, and ADB steps aside while the app reports. While that
computer is off, the app keeps what it reads (up to a day) and hands it
over in order when it is back, so nothing watched meanwhile is lost.

It starts on its own: Android starts the reader (notification access) at
boot and again if the system kills it; after "Force stop" in the TV's
settings, opening the app brings it back. On the Mi Box it was sending
again 27 s after a reboot (what it read before the network was up waited
and went over) and 4 s after its process was killed mid-video.

Its screen shows whether it works and where it sends, what plays, devices
asking to come in (when MiSalaTV runs on the TV), Up next and For you;
a card says "Watch on Netflix" when it opens the title itself (MiSalaTV
finds the service's ID for it in Wikidata, which knows the popular
titles: Netflix, HBO Max, Tubi, Disney+, Prime Video, Apple TV), and
"Open HBO Max" when it can only open the app.

Releases: a `v*` tag builds `misalatv-androidtv_<version>.apk` in CI (the
"Android TV app" job in .github/workflows/release.yml), with MiSalaTV's
TMDB key inside and signed with MiSalaTV's key (the ANDROID_KEYSTORE*
secrets), so each version installs over the last. A manual run of the
workflow builds the same APK, kept 3 days, published nowhere. A local
build has no TMDB key: set MISALATV_TMDB_KEY or link the TV to a PC.

## Build

Needs the Android SDK (platform 35), the NDK and Go with gomobile:

```bash
go install golang.org/x/mobile/cmd/gomobile@latest golang.org/x/mobile/cmd/gobind@latest
export ANDROID_HOME=~/Android/sdk ANDROID_NDK_HOME=~/Android/ndk/r30
cd misalatv && gomobile bind -target=android/arm,android/arm64 -androidapi 24 \
  -javapkg tv.misala.engine -o ../androidtv/app/libs/misalatv.aar ./mobile
cd ../androidtv && gradle assembleDebug   # Gradle 9.9+
```

A release build adds the TMDB key the same way the other releases do
(`-ldflags "-X github.com/ALi3naTEd0/misalatv/internal/identify.DefaultKey=…"`);
without it sessions are recorded but not identified.

## Try it on a box

```bash
adb install -r app/build/outputs/apk/debug/app-debug.apk
adb shell cmd notification allow_listener tv.misala.androidtv/tv.misala.app.SessionListener
```

(or on the TV: Settings → Apps → Special app access → Notification access → MiSalaTV.)
