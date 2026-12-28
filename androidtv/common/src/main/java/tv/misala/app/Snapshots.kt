package tv.misala.app

import android.content.ComponentName
import android.content.Context
import android.media.MediaMetadata
import android.media.session.MediaController
import android.media.session.MediaSessionManager
import android.media.session.PlaybackState
import android.os.Build
import android.os.PowerManager
import android.os.SystemClock
import org.json.JSONArray
import org.json.JSONObject

/**
 * The device's state in the shape of androidtv.Snapshot (Go): the screen,
 * the uptime clock the positions are stamped with, and each media session.
 * The app in front is left out: Android gives it only with usage access,
 * and without it the engine takes the app that plays.
 *
 * listener is the app's NotificationListenerService (its notification
 * access is what lets it read other apps' sessions); only, when set, keeps
 * the sessions of those apps alone (the phone sends video apps, not music
 * or calls).
 */
object Snapshots {
    fun take(context: Context, listener: ComponentName, only: Set<String>? = null): JSONObject {
        val power = context.getSystemService(PowerManager::class.java)
        val sessions = JSONArray()
        for (c in controllers(context, listener)) {
            if (only == null || c.packageName in only) sessions.put(session(c))
        }
        return JSONObject()
            .put("at", System.currentTimeMillis())
            .put("awake", power.isInteractive)
            .put("uptime_ms", SystemClock.elapsedRealtime().toDouble())
            .put("sessions", sessions)
    }

    fun controllers(context: Context, listener: ComponentName): List<MediaController> {
        val msm = context.getSystemService(MediaSessionManager::class.java)
        return try {
            msm.getActiveSessions(listener)
        } catch (e: SecurityException) {
            emptyList() // no notification access yet
        }
    }

    private fun session(c: MediaController): JSONObject {
        val o = JSONObject().put("package", c.packageName)
        if (Build.VERSION.SDK_INT >= 30) { // Android 11: asking before it (Fire OS 7) ends the app
            c.tag.takeIf { it.isNotEmpty() }?.let { o.put("tag", it) } // Prime's phone player: one per playback
        }
        val st: PlaybackState? = c.playbackState
        if (st == null) {
            return o.put("state", 0).put("position", -1.0).put("actions", -1)
        }
        o.put("state", st.state)
            .put("position", st.position.toDouble())
            .put("speed", st.playbackSpeed.toDouble())
            .put("updated", st.lastPositionUpdateTime.toDouble())
            .put("actions", st.actions)
        // Tubi puts its own number for the title here
        st.activeQueueItemId.takeIf { it > 0 }?.let { o.put("item", it) }
        val m = c.metadata
        // Android stops the position it gives here at this length
        m?.getLong(MediaMetadata.METADATA_KEY_DURATION)?.takeIf { it > 0 }?.let { o.put("duration", it) }
        val d = m?.description
        d?.title?.toString()?.takeIf { it.isNotEmpty() }?.let { o.put("title", it) }
        d?.subtitle?.toString()?.takeIf { it.isNotEmpty() }?.let { o.put("subtitle", it) }
        return o
    }
}
