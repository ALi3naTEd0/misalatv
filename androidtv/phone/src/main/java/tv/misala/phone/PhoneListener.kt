package tv.misala.phone

import android.content.ComponentName
import android.media.MediaMetadata
import android.media.session.MediaController
import android.media.session.MediaSessionManager
import android.media.session.PlaybackState
import android.os.Handler
import android.os.Looper
import android.service.notification.NotificationListenerService
import tv.misala.app.Emitter
import tv.misala.app.Snapshots

/**
 * Runs while notification access is on: sends MiSalaTV what the phone's
 * video apps play. Music, podcasts and calls are left out (only VIDEO_APPS
 * are read), and nothing is sent while nothing plays: one snapshot when it
 * stops, then quiet. Notifications themselves are never read.
 */
class PhoneListener : NotificationListenerService() {
    private val main = Handler(Looper.getMainLooper())
    private val watched = mutableMapOf<MediaController, MediaController.Callback>()
    private var emitter: Emitter? = null
    private var playing = false
    private val me by lazy { ComponentName(this, PhoneListener::class.java) }

    private val tick = object : Runnable {
        override fun run() {
            report()
            if (playing) main.postDelayed(this, 5_000)
        }
    }

    private val stopRecording = Runnable { if (!playing) Recording.stop(this) }

    private val changed = MediaSessionManager.OnActiveSessionsChangedListener { list ->
        watch(list ?: emptyList())
        report()
    }

    override fun onListenerConnected() {
        emitter = Emitter(this, "phone").also { it.start() }
        getSystemService(MediaSessionManager::class.java).addOnActiveSessionsChangedListener(changed, me, main)
        watch(Snapshots.controllers(this, me))
        report()
    }

    private fun appName(sessions: org.json.JSONArray): String {
        for (i in 0 until sessions.length()) {
            val s = sessions.getJSONObject(i)
            if (s.optInt("state") in ACTIVE) return NAMES[s.optString("package")] ?: ""
        }
        return ""
    }

    override fun onListenerDisconnected() {
        main.removeCallbacks(stopRecording)
        Recording.stop(this)
        emitter?.stop()
        emitter = null
        getSystemService(MediaSessionManager::class.java).removeOnActiveSessionsChangedListener(changed)
        watch(emptyList())
        main.removeCallbacks(tick)
    }

    private fun watch(list: List<MediaController>) {
        for ((c, cb) in watched) c.unregisterCallback(cb)
        watched.clear()
        for (c in list.filter { it.packageName in VIDEO_APPS }) {
            val cb = object : MediaController.Callback() {
                override fun onPlaybackStateChanged(state: PlaybackState?) = report()
                override fun onMetadataChanged(metadata: MediaMetadata?) = report()
            }
            c.registerCallback(cb, main)
            watched[c] = cb
        }
    }

    private fun report() {
        val snap = Snapshots.take(this, me, VIDEO_APPS)
        val sessions = snap.getJSONArray("sessions")
        val now = (0 until sessions.length()).any {
            sessions.getJSONObject(it).optInt("state") in ACTIVE
        }
        if (!now && !playing) return // quiet while nothing plays
        val wasPlaying = playing
        playing = now
        emitter?.send(snap)
        if (playing) {
            main.removeCallbacks(stopRecording)
            if (!wasPlaying) Recording.start(this, appName(sessions))
        } else if (wasPlaying) {
            // switching titles stops playback for a moment: stay awake a while,
            // or Samsung freezes the app before the next one starts
            main.removeCallbacks(stopRecording)
            main.postDelayed(stopRecording, 120_000)
        }
        if (playing && !wasPlaying) {
            main.removeCallbacks(tick)
            main.postDelayed(tick, 5_000)
        }
    }

    companion object {
        /** Playing, buffering, fast-forwarding…: what keeps the 5 s tick going; paused counts too. */
        private val ACTIVE = setOf(
            PlaybackState.STATE_PLAYING, PlaybackState.STATE_PAUSED, PlaybackState.STATE_BUFFERING,
            PlaybackState.STATE_FAST_FORWARDING, PlaybackState.STATE_REWINDING, PlaybackState.STATE_CONNECTING,
        )

        private val NAMES = mapOf(
            "com.netflix.mediaclient" to "Netflix", "com.amazon.avod.thirdpartyclient" to "Prime Video",
            "com.wbd.stream" to "HBO Max", "com.hbo.hbonow" to "HBO Max", "com.disney.disneyplus" to "Disney+",
            "com.google.android.youtube" to "YouTube", "com.tubitv" to "Tubi", "com.plexapp.android" to "Plex",
            "tv.pluto.android" to "Pluto TV", "com.apple.atve.android.appletv" to "Apple TV",
        )

        /** The phone apps of the video services MiSalaTV knows. */
        val VIDEO_APPS = setOf(
            "com.netflix.mediaclient", "com.amazon.avod.thirdpartyclient", "com.wbd.stream", "com.hbo.hbonow",
            "com.disney.disneyplus", "com.apple.atve.android.appletv", "com.google.android.youtube", "com.tubitv",
            "com.plexapp.android", "com.crunchyroll.crunchyroid", "com.univision.prendetv.mobile",
            "com.clarovideo.android", "org.jellyfin.mobile", "com.mb.android", "tv.pluto.android", "com.cbs.app",
            "com.mubi", "com.peacocktv.peacockandroid", "com.hulu.plus", "com.mercadolibre.mercadoplay",
        )
    }
}
