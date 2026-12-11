package tv.misala.phone

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.view.View
import android.widget.RemoteViews
import java.text.DateFormat
import java.time.Instant
import java.util.Date
import java.util.concurrent.Executors
import org.json.JSONObject
import tv.misala.app.Home

/**
 * The home screen widget: what plays at home now (any TV, browser or this
 * phone), with its progress and the time it ends; when nothing plays, the
 * next episode in Up next. Read from MiSalaTV with the phone's link; away
 * from home it keeps the last reading and says when it was. Tapping it
 * opens the app.
 */
class NowWidget : AppWidgetProvider() {
    override fun onUpdate(context: Context, manager: AppWidgetManager, ids: IntArray) {
        val done = goAsync()
        io.execute {
            try {
                refresh(context)
            } finally {
                done.finish()
            }
        }
    }

    companion object {
        private val io = Executors.newSingleThreadExecutor()

        /** Asks for a refresh off the main thread (from the app, the check, the listener). */
        fun update(context: Context) {
            val app = context.applicationContext
            io.execute { refresh(app) }
        }

        /** Reads MiSalaTV and redraws every widget. Call off the main thread. */
        fun refresh(context: Context) {
            val manager = AppWidgetManager.getInstance(context)
            val ids = manager.getAppWidgetIds(ComponentName(context, NowWidget::class.java))
            if (ids.isEmpty()) return
            val home = Home(context)
            val prefs = context.getSharedPreferences("widget", Context.MODE_PRIVATE)
            val view = if (!home.linked) {
                View0("MiSalaTV", "Link this phone", "Open the app to link it to MiSalaTV at home", null, "", null)
            } else try {
                read(home).also { prefs.edit().putString("last", it.toJson().toString()).putLong("at", System.currentTimeMillis()).apply() }
            } catch (e: Exception) {
                // away from home, or MiSalaTV off: the last reading, dated
                prefs.getString("last", null)?.let { View0.fromJson(JSONObject(it)) }?.copy(
                    ends = "As of " + DateFormat.getTimeInstance(DateFormat.SHORT).format(Date(prefs.getLong("at", 0))),
                    progress = null,
                ) ?: View0("MiSalaTV", "Not at home", "It shows what plays once the phone reaches MiSalaTV", null, "", null)
            }
            val poster = view.poster?.let { Home.poster(it) }?.let { scaled(it) }
            for (id in ids) manager.updateAppWidget(id, draw(context, view, poster))
        }

        private fun read(home: Home): View0 {
            val sessions = home.obj("/api/v1/now").optJSONArray("sessions")
            if (sessions != null) {
                // the one playing; else a paused one
                val all = (0 until sessions.length()).map { sessions.getJSONObject(it) }
                val s = all.firstOrNull { !it.optBoolean("paused") } ?: all.firstOrNull()
                if (s != null) {
                    val it0 = s.optJSONArray("items")?.optJSONObject(0)
                    val title = it0?.optString("title")?.takeIf { it.isNotEmpty() }
                        ?: s.optJSONObject("hint")?.optString("title")?.takeIf { it.isNotEmpty() }
                        ?: s.optJSONObject("app")?.optString("name").orEmpty()
                    val where = listOfNotNull(
                        s.optJSONObject("device")?.optString("name")?.takeIf { it.isNotEmpty() },
                        s.optJSONObject("app")?.optString("name")?.takeIf { it.isNotEmpty() },
                    ).joinToString(" · ")
                    val ep = it0?.let { episode(it) }.orEmpty()
                    val progress = s.optDouble("progress", Double.NaN).takeIf { !it.isNaN() }
                    val ends = when {
                        s.optBoolean("paused") -> "Paused"
                        s.has("ends_at") -> "Ends at " + time(s.optString("ends_at"))
                        else -> ""
                    } + (progress?.let { " · ${(it * 100).toInt()}%" } ?: "")
                    return View0(if (s.optBoolean("paused")) "Paused at home" else "Playing at home",
                        title, listOf(ep, where).filter { it.isNotEmpty() }.joinToString(" · "),
                        progress, ends.removePrefix(" · "), it0?.optString("poster")?.takeIf { it.isNotEmpty() })
                }
            }
            val up = home.arr("/api/v1/upnext")
            if (up.length() > 0) {
                val u = up.getJSONObject(0)
                val on = u.optJSONObject("service")?.optString("name").orEmpty()
                return View0("Up next", u.optString("title"), episode(u), null,
                    if (on.isNotEmpty()) "On $on" else "", u.optString("poster").takeIf { it.isNotEmpty() })
            }
            return View0("MiSalaTV", "Nothing playing", "What plays at home shows here", null, "", null)
        }

        private fun episode(o: JSONObject): String {
            if (o.optInt("season") == 0 && o.optInt("episode") == 0) return ""
            val name = o.optString("episode_title")
            return "S${o.optInt("season")} E${o.optInt("episode")}" + if (name.isNotEmpty()) " · $name" else ""
        }

        private fun time(iso: String) = try {
            DateFormat.getTimeInstance(DateFormat.SHORT).format(Date(Instant.parse(iso).toEpochMilli()))
        } catch (e: Exception) {
            ""
        }

        // a widget's picture travels to the launcher whole: keep it small
        private fun scaled(b: Bitmap): Bitmap {
            val w = 168
            if (b.width <= w) return b
            return Bitmap.createScaledBitmap(b, w, b.height * w / b.width, true)
        }

        private fun draw(context: Context, v: View0, poster: Bitmap?): RemoteViews {
            val rv = RemoteViews(context.packageName, R.layout.widget_now)
            rv.setTextViewText(R.id.label, v.label)
            rv.setTextViewText(R.id.title, v.title)
            rv.setTextViewText(R.id.detail, v.detail)
            rv.setTextViewText(R.id.ends, v.ends)
            rv.setViewVisibility(R.id.ends, if (v.ends.isEmpty()) View.GONE else View.VISIBLE)
            if (v.progress != null) {
                rv.setViewVisibility(R.id.progress, View.VISIBLE)
                rv.setProgressBar(R.id.progress, 1000, (v.progress * 1000).toInt().coerceIn(0, 1000), false)
            } else {
                rv.setViewVisibility(R.id.progress, View.GONE)
            }
            if (poster != null) rv.setImageViewBitmap(R.id.poster, poster)
            else rv.setImageViewResource(R.id.poster, R.mipmap.ic_launcher)
            val open = PendingIntent.getActivity(context, 0, Intent(context, MainActivity::class.java),
                PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
            rv.setOnClickPendingIntent(R.id.widget, open)
            return rv
        }
    }

    /** What a widget shows. */
    data class View0(val label: String, val title: String, val detail: String, val progress: Double?, val ends: String, val poster: String?) {
        fun toJson(): JSONObject = JSONObject().put("label", label).put("title", title).put("detail", detail)
            .put("ends", ends).put("poster", poster ?: "").also { o -> progress?.let { o.put("progress", it) } }

        companion object {
            fun fromJson(o: JSONObject) = View0(o.optString("label"), o.optString("title"), o.optString("detail"),
                o.optDouble("progress", Double.NaN).takeIf { !it.isNaN() }, o.optString("ends"), o.optString("poster").takeIf { it.isNotEmpty() })
        }
    }
}
