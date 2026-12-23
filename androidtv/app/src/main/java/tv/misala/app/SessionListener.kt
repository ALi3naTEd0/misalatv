package tv.misala.app

import android.media.session.MediaController
import android.media.session.MediaSessionManager
import android.media.session.PlaybackState
import android.media.MediaMetadata
import android.content.ComponentName
import android.os.Handler
import android.os.Looper
import android.service.notification.NotificationListenerService
import android.util.Log
import org.json.JSONObject
import java.util.TimeZone
import tv.misala.engine.mobile.Mobile

/**
 * Runs while notification access is on: Android keeps it alive. Logs a
 * snapshot when any session changes and every 5 s (tag MiSalaTV).
 * Notifications themselves are never read.
 */
class SessionListener : NotificationListenerService() {
    private val main = Handler(Looper.getMainLooper())
    private val watched = mutableMapOf<MediaController, MediaController.Callback>()
    private var last = ""
    private var emitter: Emitter? = null
    private val me by lazy { ComponentName(this, SessionListener::class.java) }

    private val tick = object : Runnable {
        override fun run() {
            report()
            update()
            main.postDelayed(this, 5_000)
        }
    }

    private var updateAt = 0L // the next look for a newer app (uptime)
    private var playing = false

    /** A newer app, while nothing plays (Update looks at GitHub far less often). */
    private fun update() {
        val now = android.os.SystemClock.uptimeMillis()
        if (updateAt == 0L) updateAt = now + 60_000
        if (now < updateAt) return
        updateAt = now + 5 * 60_000
        val quiet = !playing
        Thread { runCatching { Update(this, "androidtv").auto(!quiet) } }.start()
    }

    private val changed = MediaSessionManager.OnActiveSessionsChangedListener { list ->
        watch(list ?: emptyList())
        report()
    }

    /**
     * `dumpsys activity service …/SessionListener pair <id>`: the code this
     * TV shows for its pairing request id, for the MiSalaTV that installed
     * this app over ADB (it links with no code to type). Only a caller with
     * DUMP (ADB, the system) gets here: other apps cannot read it.
     */
    override fun dump(fd: java.io.FileDescriptor?, writer: java.io.PrintWriter, args: Array<out String>?) {
        val a = Emitter.asking
        if (args != null && args.size == 2 && args[0] == "pair" && a != null && a.first == args[1]) {
            writer.println("pair-code=${a.second}")
        }
    }

    override fun onListenerConnected() {
        // With MiSalaTV on a computer of the home, this TV sends it what
        // plays; on its own, it runs MiSalaTV itself.
        emitter = Emitter(this, "tv", onLinked = { Mobile.stop() }, onUnlinked = { startEngine() }, onOpen = { o ->
            // a title your phone sent to this TV
            main.post {
                val ok = try {
                    Home.open(this, o.optString("app").ifEmpty { null }, o.optString("service").ifEmpty { null }, o.optString("link").ifEmpty { null })
                } catch (e: Exception) {
                    Log.w(TAG, "could not open what the phone sent", e)
                    false
                }
                Log.i(TAG, "phone sent ${o.optString("title")}: ${if (ok) "opened" else "no app for it"}")
            }
        })
        if (!emitter!!.linked) startEngine()
        emitter!!.start()
        val msm = getSystemService(MediaSessionManager::class.java)
        msm.addOnActiveSessionsChangedListener(changed, ComponentName(this, SessionListener::class.java), main)
        watch(Snapshots.controllers(this, me))
        main.post(tick)
        Log.i(TAG, "connected: reading media sessions")
    }

    private fun startEngine() {
        try {
            Mobile.start(filesDir.resolve("misalatv").path, TimeZone.getDefault().id, BuildConfig.VERSION_NAME)
        } catch (e: Exception) {
            Log.e(TAG, "MiSalaTV did not start", e)
        }
    }

    override fun onListenerDisconnected() {
        emitter?.stop()
        emitter = null
        getSystemService(MediaSessionManager::class.java).removeOnActiveSessionsChangedListener(changed)
        watch(emptyList())
        main.removeCallbacks(tick)
    }

    private fun watch(list: List<MediaController>) {
        for ((c, cb) in watched) c.unregisterCallback(cb)
        watched.clear()
        for (c in list) {
            val cb = object : MediaController.Callback() {
                override fun onPlaybackStateChanged(state: PlaybackState?) = report()
                override fun onMetadataChanged(metadata: MediaMetadata?) = report()
            }
            c.registerCallback(cb, main)
            watched[c] = cb
        }
    }

    private fun report() {
        val snap = Snapshots.take(this, me)
        playing = snap.optJSONArray("sessions")?.let { a -> (0 until a.length()).any { a.getJSONObject(it).optInt("state") in PLAYING } } == true
        // quality, for the computer when linked (the engine in the app
        // has no ADB reader to grant it)
        if (emitter?.linked == true) {
            val sessions = snap.optJSONArray("sessions")
            val playing = (0 until (sessions?.length() ?: 0)).map { sessions!!.getJSONObject(it) }
                .firstOrNull { it.optInt("state") == 3 }?.optString("package")
            Quality.attach(this, snap, playing)
        }
        val s = snap.toString()
        // the uptime moves every time: compare without it
        val key = JSONObject(s).apply { remove("uptime_ms"); remove("at"); remove("shell") }.toString()
        if (emitter?.linked == true) emitter?.send(snap) else Mobile.report(s)
        if (key != last) {
            Log.i(TAG, key) // without the quality outputs (long)
        }
        last = key
    }

    companion object {
        const val TAG = "MiSalaTV"
        private val PLAYING = setOf(PlaybackState.STATE_PLAYING, PlaybackState.STATE_PAUSED, PlaybackState.STATE_BUFFERING)
    }
}
