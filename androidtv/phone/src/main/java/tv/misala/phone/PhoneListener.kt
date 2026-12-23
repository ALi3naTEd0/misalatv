package tv.misala.phone

import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.media.MediaMetadata
import android.media.session.MediaController
import android.media.session.MediaSessionManager
import android.media.session.PlaybackState
import android.os.Handler
import android.os.Looper
import android.os.PowerManager
import android.service.notification.NotificationListenerService
import tv.misala.app.Emitter
import tv.misala.app.Snapshots

/**
 * Runs while notification access is on: sends MiSalaTV what the phone's
 * video apps play. Music, podcasts and calls are left out (only VIDEO_APPS
 * are read), and nothing is sent while nothing plays: one snapshot when it
 * stops, then quiet. Notifications themselves are never read.
 *
 * Being always there, it also keeps the home screen widget up to date while
 * the screen is on.
 */
class PhoneListener : NotificationListenerService() {
    private val main = Handler(Looper.getMainLooper())
    private val watched = mutableMapOf<MediaController, MediaController.Callback>()
    private var emitter: Emitter? = null
    private val me by lazy { ComponentName(this, PhoneListener::class.java) }

    private val tick = object : Runnable {
        override fun run() {
            report()
            if (playing) main.postDelayed(this, 5_000)
        }
    }

    private var turn = 0 // of the widget's refreshes: an answer from an older one is the last of its kind
    private val again = Runnable { follow() }

    private fun follow() {
        if (!getSystemService(PowerManager::class.java).isInteractive) return
        val mine = turn
        NowWidget.live(this) { ms -> main.post { if (mine == turn) main.postDelayed(again, ms) } }
    }

    private val screen = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            if (intent.action == Intent.ACTION_SCREEN_ON) followWidget() else stopFollowing()
        }
    }

    private fun followWidget() {
        stopFollowing()
        follow()
    }

    private fun stopFollowing() {
        turn++
        main.removeCallbacks(again)
    }

    private val changed = MediaSessionManager.OnActiveSessionsChangedListener { list ->
        watch(list ?: emptyList())
        report()
    }

    override fun onListenerConnected() {
        emitter = Emitter(this, "phone").also { it.start() }
        getSystemService(MediaSessionManager::class.java).addOnActiveSessionsChangedListener(changed, me, main)
        watch(Snapshots.controllers(this, me))
        report()
        registerReceiver(screen, IntentFilter(Intent.ACTION_SCREEN_ON).apply { addAction(Intent.ACTION_SCREEN_OFF) })
        followWidget()
    }

    override fun onListenerDisconnected() {
        emitter?.stop()
        emitter = null
        playing = false
        getSystemService(MediaSessionManager::class.java).removeOnActiveSessionsChangedListener(changed)
        watch(emptyList())
        main.removeCallbacks(tick)
        stopFollowing()
        runCatching { unregisterReceiver(screen) }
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
        if (playing != wasPlaying) {
            // the widget, once MiSalaTV has taken it in
            main.postDelayed({ NowWidget.update(this) }, 4_000)
        }
        if (playing && !wasPlaying) {
            main.removeCallbacks(tick)
            main.postDelayed(tick, 5_000)
        }
    }

    companion object {
        /** Something plays on the phone: its app does not update meanwhile. */
        @Volatile
        var playing = false
            private set

        /** Playing, buffering, fast-forwarding…: what keeps the 5 s tick going; paused counts too. */
        private val ACTIVE = setOf(
            PlaybackState.STATE_PLAYING, PlaybackState.STATE_PAUSED, PlaybackState.STATE_BUFFERING,
            PlaybackState.STATE_FAST_FORWARDING, PlaybackState.STATE_REWINDING, PlaybackState.STATE_CONNECTING,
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
