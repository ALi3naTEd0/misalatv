package tv.misala.phone

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapShader
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.Shader
import android.os.Build
import android.os.Bundle
import android.os.SystemClock
import android.util.SizeF
import android.view.View
import android.widget.RemoteViews
import java.text.DateFormat
import java.time.OffsetDateTime
import java.util.Date
import java.util.concurrent.Executors
import org.json.JSONArray
import org.json.JSONObject
import tv.misala.app.Home

/**
 * The home screen widget: what plays at home now (any TV, browser or this
 * phone), with its progress and the time it ends; when nothing plays, the
 * next episode in Up next. With notification access on, it follows along
 * while the screen is on (live). Read from MiSalaTV with the phone's link; away
 * from home, through misala.tv when MiSalaTV is linked to it. With neither
 * it keeps the last reading and says when it was. Tapping it
 * opens the app. Two layouts: widget_now for a low widget, widget_now_tall
 * when there is room.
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

    /** Resized: Android 12 picks the layout by itself, older ones need a redraw. */
    override fun onAppWidgetOptionsChanged(context: Context, manager: AppWidgetManager, id: Int, options: Bundle) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.S) onUpdate(context, manager, intArrayOf(id))
    }

    companion object {
        private const val TALL_W = 250
        private const val TALL_H = 160

        private val io = Executors.newSingleThreadExecutor()

        /** Asks for a refresh off the main thread (from the app, the check, the listener). */
        fun update(context: Context) {
            val app = context.applicationContext
            io.execute { refresh(app) }
        }

        /** Follows what plays (PhoneListener, while the screen is on): a
         * refresh now, then says in how many ms to ask again. */
        fun live(context: Context, next: (Long) -> Unit) {
            val app = context.applicationContext
            io.execute { next(try { refresh(app, true) } catch (e: Exception) { AWAY }) }
        }

        private const val PLAYING = 5_000L // as often as the dashboard
        private const val QUIET = 15_000L
        private const val AWAY = 60_000L // no widget, not linked or nobody answers
        private const val PLAYING_AWAY = 15_000L // through misala.tv, on mobile data
        private const val QUIET_AWAY = 60_000L
        private const val HOME_AGAIN = 60_000L // away: home is tried this often

        // only used on io, but for the 15-minute check
        private var drawn: Pair<List<Int>, View0>? = null // what the widgets show
        private var awayAt = 0L // when home last did not answer, on the phone's uptime clock; 0 at home
        private var missed = 0 // reads in a row without an answer
        private var next: Pair<Long, View0>? = null // Up next, when it was read

        /**
         * Reads MiSalaTV and redraws every widget; live leaves them alone
         * when nothing changed. Returns when to ask again. Call off the main
         * thread.
         */
        @Synchronized
        fun refresh(context: Context, live: Boolean = false): Long {
            val manager = AppWidgetManager.getInstance(context)
            val ids = manager.getAppWidgetIds(ComponentName(context, NowWidget::class.java))
            if (ids.isEmpty()) return AWAY
            var wait = QUIET
            val home = Home(context)
            val prefs = context.getSharedPreferences("widget", Context.MODE_PRIVATE)
            val view = if (!home.linked) {
                wait = AWAY
                View0("misala.tv", "Link this phone", "Open the app to link it to misala.tv at home", null, "", null)
            } else try {
                read(home, live).also {
                    missed = 0
                    wait = if (awayAt != 0L) (if (it.playing) PLAYING_AWAY else QUIET_AWAY) else if (it.playing) PLAYING else QUIET
                    // kept for when the phone is away, at most once a minute when the same
                    if (it == drawn?.second && System.currentTimeMillis() - prefs.getLong("at", 0) in 0..60_000) return@also
                    prefs.edit().putString("last", it.toJson().toString()).putLong("at", System.currentTimeMillis()).apply()
                }
            } catch (e: Exception) {
                if (live && ++missed < 3) return PLAYING // a slip of the Wi-Fi, most likely
                wait = AWAY
                // away from home, or MiSalaTV off: the last reading, dated
                prefs.getString("last", null)?.let { View0.fromJson(JSONObject(it)) }?.copy(
                    ends = "As of " + DateFormat.getTimeInstance(DateFormat.SHORT).format(Date(prefs.getLong("at", 0))),
                    progress = null,
                ) ?: View0("misala.tv", "Not at home", "It shows what plays once the phone reaches misala.tv", null, "", null)
            }
            val poster = view.poster?.let { Home.poster(it) }?.let { rounded(it) }
            val now = ids.toList() to view
            if (live && now == drawn) return wait
            for (id in ids) manager.updateAppWidget(id, sized(context, manager, id, view, poster))
            drawn = if (view.poster == null || poster != null) now else null // the poster did not come: again next time
            return wait
        }

        /** From home, else through misala.tv; away, home is tried once a minute. */
        private fun ask(home: Home, path: String): String {
            val now = SystemClock.elapsedRealtime()
            if (home.relay == null) awayAt = 0
            if (awayAt == 0L || now - awayAt >= HOME_AGAIN) {
                try {
                    return home.get(path).also { awayAt = 0 }
                } catch (e: Exception) {
                    if (home.relay == null) throw e
                    awayAt = now
                }
            }
            return home.getAway(path)
        }

        private fun read(home: Home, live: Boolean): View0 {
            val sessions = JSONObject(ask(home, "/api/v1/now")).optJSONArray("sessions")
            if (sessions != null) {
                // the one playing; else a paused one
                val all = (0 until sessions.length()).map { sessions.getJSONObject(it) }
                val s = all.firstOrNull { !it.optBoolean("paused") } ?: all.firstOrNull()
                if (s != null) {
                    val it0 = s.optJSONArray("items")?.optJSONObject(0)
                    val app = s.optJSONObject("app")?.optString("name").orEmpty()
                    val known = it0?.optString("title")?.takeIf { it.isNotEmpty() }
                        ?: s.optJSONObject("hint")?.optString("title")?.takeIf { it.isNotEmpty() }
                    // no title yet (Prime tells it some minutes in): the app,
                    // said once, and that it is being looked up
                    val title = known ?: app
                    val where = listOfNotNull(
                        s.optJSONObject("device")?.optString("name")?.takeIf { it.isNotEmpty() },
                        app.takeIf { it.isNotEmpty() && known != null },
                    ).joinToString(" · ")
                    val ep = if (known == null) "Finding the title…" else it0?.let { episode(it) }.orEmpty()
                    val progress = s.optDouble("progress", Double.NaN).takeIf { !it.isNaN() }
                    val ends = when {
                        s.optBoolean("paused") -> "Paused"
                        s.has("ends_at") -> "Ends at " + time(s.optString("ends_at"))
                        known == null && s.has("started_at") -> "Since " + time(s.optString("started_at"))
                        else -> ""
                    } + (progress?.let { " · ${(it * 100).toInt()}%" } ?: "")
                    next = null // Up next may move on after this
                    return View0(if (s.optBoolean("paused")) "Paused at home" else "Playing at home",
                        title, ep, progress, ends.removePrefix(" · "), it0?.optString("poster")?.takeIf { it.isNotEmpty() }, where, quality(s.optJSONObject("quality")), playing = true, paused = s.optBoolean("paused"))
                }
            }
            // Up next changes with the hours, not the seconds
            next?.let { (at, v) -> if (live && System.currentTimeMillis() - at in 0..600_000) return v }
            return upNext(home).also { next = System.currentTimeMillis() to it }
        }

        private fun upNext(home: Home): View0 {
            val up = JSONArray(ask(home, "/api/v1/upnext"))
            if (up.length() > 0) {
                val u = up.getJSONObject(0)
                val on = u.optJSONObject("service")?.optString("name").orEmpty()
                return View0(if (u.has("progress")) "Continue" else "Up next", u.optString("title"), episode(u), null,
                    if (on.isNotEmpty()) "On $on" else "", u.optString("poster").takeIf { it.isNotEmpty() })
            }
            return View0("misala.tv", "Nothing playing", "What plays at home shows here", null, "", null)
        }

        /** Picture and sound, short enough for one row: 4K, UHD, HDR, HEVC, DD+ 5.1. */
        private fun quality(q: JSONObject?): List<String> = Home.badges(q)
            .map { it.replace("Dolby Digital", "DD").replace("Dolby Vision", "DV").removePrefix("Dolby ") }.distinct()

        private fun episode(o: JSONObject): String {
            if (o.optInt("season") == 0 && o.optInt("episode") == 0) return ""
            val name = o.optString("episode_title")
            return "S${o.optInt("season")} E${o.optInt("episode")}" + if (name.isNotEmpty()) " · $name" else ""
        }

        private fun time(iso: String) = try {
            DateFormat.getTimeInstance(DateFormat.SHORT).format(Date(OffsetDateTime.parse(iso).toInstant().toEpochMilli()))
        } catch (e: Exception) {
            ""
        }

        // A widget's picture travels to the launcher whole: 300 px is enough for
        // the tall one. The corners go in the picture: a widget can't clip a
        // view before Android 12.
        private fun rounded(b: Bitmap): Bitmap {
            val w = minOf(b.width, 300)
            val small = if (b.width == w) b else Bitmap.createScaledBitmap(b, w, b.height * w / b.width, true)
            val out = Bitmap.createBitmap(small.width, small.height, Bitmap.Config.ARGB_8888)
            val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply { shader = BitmapShader(small, Shader.TileMode.CLAMP, Shader.TileMode.CLAMP) }
            val r = w * 0.08f
            Canvas(out).drawRoundRect(0f, 0f, small.width.toFloat(), small.height.toFloat(), r, r, paint)
            return out
        }

        /** The widget with the layout that fits its size. */
        private fun sized(context: Context, manager: AppWidgetManager, id: Int, v: View0, poster: Bitmap?): RemoteViews {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                return RemoteViews(mapOf(
                    SizeF(0f, 0f) to draw(context, v, poster, false),
                    SizeF(TALL_W.toFloat(), TALL_H.toFloat()) to draw(context, v, poster, true),
                ))
            }
            // upright, a widget is as narrow as its minimum and as tall as its maximum
            val o = manager.getAppWidgetOptions(id)
            val tall = o.getInt(AppWidgetManager.OPTION_APPWIDGET_MIN_WIDTH) >= TALL_W &&
                o.getInt(AppWidgetManager.OPTION_APPWIDGET_MAX_HEIGHT) >= TALL_H
            return draw(context, v, poster, tall)
        }

        private fun draw(context: Context, v: View0, poster: Bitmap?, tall: Boolean): RemoteViews {
            val rv = RemoteViews(context.packageName, if (tall) R.layout.widget_now_tall else R.layout.widget_now)
            rv.setTextViewText(R.id.label, v.label)
            rv.setViewVisibility(R.id.dot, if (v.playing && !v.paused) View.VISIBLE else View.GONE)
            rv.setTextViewText(R.id.title, v.title)
            // the tall one has a line for the episode and one for the device and app
            val detail = if (tall) v.detail else listOf(v.detail, v.where).filter { it.isNotEmpty() }.joinToString(" · ")
            rv.setTextViewText(R.id.detail, detail)
            rv.setViewVisibility(R.id.detail, if (detail.isEmpty()) View.GONE else View.VISIBLE)
            if (tall) {
                rv.setTextViewText(R.id.where, v.where)
                rv.setViewVisibility(R.id.where, if (v.where.isEmpty()) View.GONE else View.VISIBLE)
                rv.setTextViewText(R.id.quality, v.chips.joinToString(" · "))
                rv.setViewVisibility(R.id.quality, if (v.chips.isEmpty()) View.GONE else View.VISIBLE)
                // an episode and the quality leave room for one line of title
                rv.setInt(R.id.title, "setMaxLines", if (detail.isNotEmpty() && v.chips.isNotEmpty()) 1 else 2)
            }
            // the low one has no row for the quality: it follows the end time
            val ends = if (tall) v.ends else (listOf(v.ends) + v.chips).filter { it.isNotEmpty() }.joinToString(" · ")
            rv.setTextViewText(R.id.ends, ends)
            rv.setViewVisibility(R.id.ends, if (ends.isEmpty()) View.GONE else View.VISIBLE)
            if (v.progress != null) {
                rv.setViewVisibility(R.id.progress, View.VISIBLE)
                rv.setProgressBar(R.id.progress, 1000, (v.progress * 1000).toInt().coerceIn(0, 1000), false)
            } else {
                rv.setViewVisibility(R.id.progress, View.GONE)
            }
            if (poster != null) rv.setImageViewBitmap(R.id.poster, poster)
            rv.setViewVisibility(R.id.poster, if (poster != null) View.VISIBLE else View.GONE)
            rv.setViewVisibility(R.id.icon, if (poster != null) View.GONE else View.VISIBLE)
            val open = PendingIntent.getActivity(context, 0, Intent(context, MainActivity::class.java),
                PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
            rv.setOnClickPendingIntent(R.id.widget, open)
            return rv
        }
    }

    /** What a widget shows. */
    data class View0(val label: String, val title: String, val detail: String, val progress: Double?, val ends: String, val poster: String?,
        val where: String = "", val chips: List<String> = emptyList(), val playing: Boolean = false, val paused: Boolean = false) {
        fun toJson(): JSONObject = JSONObject().put("label", label).put("title", title).put("detail", detail)
            .put("ends", ends).put("poster", poster ?: "").put("where", where).put("chips", JSONArray(chips)).also { o -> progress?.let { o.put("progress", it) } }

        companion object {
            fun fromJson(o: JSONObject) = View0(o.optString("label"), o.optString("title"), o.optString("detail"),
                o.optDouble("progress", Double.NaN).takeIf { !it.isNaN() }, o.optString("ends"), o.optString("poster").takeIf { it.isNotEmpty() }, o.optString("where"),
                o.optJSONArray("chips")?.let { a -> (0 until a.length()).map { a.getString(it) } }.orEmpty())
        }
    }
}
