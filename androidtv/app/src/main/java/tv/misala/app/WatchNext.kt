package tv.misala.app

import android.app.Activity
import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.ComponentName
import android.content.ContentUris
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.media.tv.TvContract
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.widget.Toast
import java.util.concurrent.Executors
import org.json.JSONArray
import org.json.JSONObject

/**
 * Up next on the TV's own home screen: the next episode of each show you
 * are watching, in Android TV's "Play next" row (Google TV's "Continue
 * watching"), next to the other apps'. Choosing one opens it in its app
 * (HBO Max, Netflix…), as the MiSalaTV app's own cards do. Kept in step
 * every 30 minutes and whenever the app's screen reads Up next; one you
 * remove from the row stays out until its show moves on to another episode.
 * Android 8 and up (TvContract.WatchNextPrograms).
 */
object WatchNext {
    private const val JOB = 2
    private const val PREFS = "watchnext"
    private val io = Executors.newSingleThreadExecutor()

    fun schedule(context: Context) {
        if (Build.VERSION.SDK_INT < 26) return
        val js = context.getSystemService(JobScheduler::class.java)
        if (js.getPendingJob(JOB) != null) return
        js.schedule(JobInfo.Builder(JOB, ComponentName(context, Job::class.java))
            .setPeriodic(30 * 60_000L)
            .setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY)
            .setPersisted(true)
            .build())
    }

    /** Reads Up next from MiSalaTV and syncs the row, off the main thread. */
    fun refresh(context: Context) {
        val app = context.applicationContext
        io.execute { runCatching { val h = Home(app); if (h.linked) sync(app, h.arr("/api/v1/upnext"), h) }.onFailure { android.util.Log.w("MiSalaTV", "Play next: ${it.javaClass.simpleName}: ${it.message}") } }
    }

    /** Syncs the row with these Up next items (the screen already read them). */
    fun update(context: Context, items: JSONArray) {
        val app = context.applicationContext
        io.execute { runCatching { sync(app, items, Home(app)) }.onFailure { android.util.Log.w("MiSalaTV", "Play next: ${it.javaClass.simpleName}: ${it.message}") } }
    }

    private fun keyOf(u: JSONObject) = "${u.optInt("tmdb")}:${u.optInt("season")}:${u.optInt("episode")}"

    private fun sync(context: Context, items: JSONArray, home: Home) {
        if (Build.VERSION.SDK_INT < 26) return
        val cr = context.contentResolver
        val prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        // ours in the row now, by key; one Android marked not browsable was removed by you
        val have = mutableMapOf<String, Long>()
        val removed = prefs.getStringSet("removed", emptySet())!!.toMutableSet()
        cr.query(TvContract.WatchNextPrograms.CONTENT_URI,
            arrayOf(TvContract.WatchNextPrograms._ID, TvContract.WatchNextPrograms.COLUMN_INTERNAL_PROVIDER_ID, TvContract.WatchNextPrograms.COLUMN_BROWSABLE),
            null, null, null)?.use { c ->
            while (c.moveToNext()) {
                val key = c.getString(1) ?: continue
                if (c.getInt(2) == 0) removed += key else have[key] = c.getLong(0)
            }
        }
        val wanted = mutableMapOf<String, JSONObject>()
        for (i in 0 until minOf(items.length(), 10)) {
            val u = items.getJSONObject(i)
            if (u.optInt("tmdb") > 0) wanted[keyOf(u)] = u
        }
        // what you removed stays out only while it is that episode
        removed.retainAll(wanted.keys)
        for ((key, id) in have) {
            if (key !in wanted || key in removed) cr.delete(TvContract.buildWatchNextProgramUri(id), null, null)
        }
        val open = JSONObject()
        for ((key, u) in wanted) {
            open.put(key, u)
            if (key in removed) continue
            val v = values(context, home, key, u)
            val id = have[key]
            if (id != null) cr.update(TvContract.buildWatchNextProgramUri(id), v, null, null)
            else cr.insert(TvContract.WatchNextPrograms.CONTENT_URI, v)
        }
        android.util.Log.i("MiSalaTV", "Play next: ${wanted.size - removed.size} of Up next in the row (${removed.size} removed by you)")
        // what a card opens, by key: the card carries only the key
        prefs.edit().putString("items", open.toString()).putStringSet("removed", removed).apply()
    }

    private fun values(context: Context, home: Home, key: String, u: JSONObject): ContentValues {
        val art = runCatching {
            home.obj("/api/v1/art/show/${u.optInt("tmdb")}?season=${u.optInt("season")}&episode=${u.optInt("episode")}")
        }.getOrNull()
        val wide = art?.optString("still")?.ifEmpty { art.optString("backdrop") }.orEmpty()
        val last = parseTime(u.optString("last_at")) ?: System.currentTimeMillis()
        return ContentValues().apply {
            put(TvContract.WatchNextPrograms.COLUMN_WATCH_NEXT_TYPE, TvContract.WatchNextPrograms.WATCH_NEXT_TYPE_NEXT)
            put(TvContract.WatchNextPrograms.COLUMN_TYPE, TvContract.PreviewPrograms.TYPE_TV_EPISODE)
            put(TvContract.WatchNextPrograms.COLUMN_TITLE, u.optString("title"))
            put(TvContract.WatchNextPrograms.COLUMN_SEASON_DISPLAY_NUMBER, u.optInt("season").toString())
            put(TvContract.WatchNextPrograms.COLUMN_EPISODE_DISPLAY_NUMBER, u.optInt("episode").toString())
            u.optString("episode_title").takeIf { it.isNotEmpty() }?.let { put(TvContract.WatchNextPrograms.COLUMN_EPISODE_TITLE, it) }
            u.optJSONObject("service")?.optString("name")?.takeIf { it.isNotEmpty() }?.let {
                put(TvContract.WatchNextPrograms.COLUMN_SHORT_DESCRIPTION, "On $it · from MiSalaTV")
            }
            if (wide.isNotEmpty()) {
                put(TvContract.WatchNextPrograms.COLUMN_POSTER_ART_URI, wide)
                put(TvContract.WatchNextPrograms.COLUMN_POSTER_ART_ASPECT_RATIO, TvContract.PreviewPrograms.ASPECT_RATIO_16_9)
            } else if (u.optString("poster").isNotEmpty()) {
                put(TvContract.WatchNextPrograms.COLUMN_POSTER_ART_URI, u.optString("poster"))
                put(TvContract.WatchNextPrograms.COLUMN_POSTER_ART_ASPECT_RATIO, TvContract.PreviewPrograms.ASPECT_RATIO_2_3)
            }
            put(TvContract.WatchNextPrograms.COLUMN_LAST_ENGAGEMENT_TIME_UTC_MILLIS, last)
            put(TvContract.WatchNextPrograms.COLUMN_INTERNAL_PROVIDER_ID, key)
            put(TvContract.WatchNextPrograms.COLUMN_INTENT_URI,
                Intent(context, Open::class.java).setData(Uri.parse("misalatv://upnext/$key")).toUri(Intent.URI_INTENT_SCHEME))
        }
    }

    /** An RFC 3339 time in ms (java.time needs API 26 on every path that compiles for 24). */
    private fun parseTime(t: String): Long? = runCatching {
        val plain = t.replace(Regex("\\.\\d+"), "").replace("Z", "+00:00")
        java.text.SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ssXXX", java.util.Locale.US).parse(plain)!!.time
    }.getOrNull()

    /** The 30-minute sync. */
    class Job : JobService() {
        override fun onStartJob(params: JobParameters): Boolean {
            io.execute {
                runCatching { val h = Home(this); if (h.linked) sync(this, h.arr("/api/v1/upnext"), h) }
                jobFinished(params, false)
            }
            return true
        }

        override fun onStopJob(params: JobParameters) = true
    }

    /**
     * A card of the row chosen: opens that episode in its app. It takes
     * only the card's key and looks the rest up in what the sync kept, so
     * no other app can make it open anything else.
     */
    class Open : Activity() {
        override fun onCreate(savedInstanceState: Bundle?) {
            super.onCreate(savedInstanceState)
            val key = intent.data?.lastPathSegment.orEmpty()
            val items = runCatching { JSONObject(getSharedPreferences(PREFS, MODE_PRIVATE).getString("items", "{}")!!) }.getOrNull()
            val u = items?.optJSONObject(key)
            if (u == null) {
                startActivity(Intent(this, MainActivity::class.java))
            } else {
                val svc = u.optJSONObject("service")
                if (!Home.open(this, u.optString("app").ifEmpty { null }, svc?.optString("key"), u.optString("link").ifEmpty { null })) {
                    Toast.makeText(this, "${svc?.optString("name") ?: "That app"} is not on this TV", Toast.LENGTH_SHORT).show()
                    startActivity(Intent(this, MainActivity::class.java))
                }
            }
            finish()
        }
    }
}
