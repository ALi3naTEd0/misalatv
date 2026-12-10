package tv.misala.app

import android.content.ComponentName
import android.content.Context
import android.media.session.MediaController
import android.media.session.MediaSessionManager
import android.media.session.PlaybackState
import android.os.PowerManager
import android.os.SystemClock
import org.json.JSONArray
import org.json.JSONObject

/**
 * The box's state in the shape of androidtv.Snapshot (Go): the screen, the
 * uptime clock the positions are stamped with, and each media session.
 * The app in front is left out: Android gives it only with usage access,
 * and without it the engine takes the app that plays.
 */
object Snapshots {
    fun take(context: Context): JSONObject {
        val power = context.getSystemService(PowerManager::class.java)
        val sessions = JSONArray()
        for (c in controllers(context)) {
            sessions.put(session(c))
        }
        return JSONObject()
            .put("at", System.currentTimeMillis())
            .put("awake", power.isInteractive)
            .put("uptime_ms", SystemClock.elapsedRealtime().toDouble())
            .put("sessions", sessions)
    }

    fun controllers(context: Context): List<MediaController> {
        val msm = context.getSystemService(MediaSessionManager::class.java)
        return try {
            msm.getActiveSessions(ComponentName(context, SessionListener::class.java))
        } catch (e: SecurityException) {
            emptyList() // no notification access yet
        }
    }

    private fun session(c: MediaController): JSONObject {
        val o = JSONObject().put("package", c.packageName)
        val st: PlaybackState? = c.playbackState
        if (st == null) {
            return o.put("state", 0).put("position", -1.0).put("actions", -1)
        }
        o.put("state", st.state)
            .put("position", st.position.toDouble())
            .put("speed", st.playbackSpeed.toDouble())
            .put("updated", st.lastPositionUpdateTime.toDouble())
            .put("actions", st.actions)
        val d = c.metadata?.description
        d?.title?.toString()?.takeIf { it.isNotEmpty() }?.let { o.put("title", it) }
        d?.subtitle?.toString()?.takeIf { it.isNotEmpty() }?.let { o.put("subtitle", it) }
        return o
    }
}
