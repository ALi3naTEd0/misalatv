package tv.misala.phone

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import java.time.Instant
import java.util.concurrent.Executors
import tv.misala.app.Home
import tv.misala.app.Update

/**
 * Every 15 minutes, while the phone reaches MiSalaTV (at home): a
 * notification for each device waiting to come in (with its code; you
 * allow it on the computer), and for each show that comes back to Up next
 * with a new episode (one you did not just watch the one before of).
 * The first check only learns what is there, so installing the app does
 * not notify everything at once.
 */
class Alerts : JobService() {
    private val io = Executors.newSingleThreadExecutor()

    override fun onStartJob(params: JobParameters): Boolean {
        io.execute {
            try {
                check(this)
            } catch (e: Exception) {
                // away from home or MiSalaTV off: next time
            }
            NowWidget.refresh(this) // the widget, every 15 min too
            try {
                updates(this)
            } catch (e: Exception) {
                android.util.Log.w("MiSalaTV", "update check", e)
            }
            jobFinished(params, false)
        }
        return true
    }

    override fun onStopJob(params: JobParameters) = true

    companion object {
        private const val JOB = 1
        private const val CHANNEL_ASKS = "asks"
        private const val CHANNEL_EPISODES = "episodes"
        private const val CHANNEL_UPDATES = "updates"
        /** A show is new in Up next if you watched its last episode longer ago than this. */
        private const val JUST_WATCHED_MS = 20 * 3600_000L

        fun schedule(context: Context) {
            val js = context.getSystemService(JobScheduler::class.java)
            if (js.getPendingJob(JOB) != null) return
            js.schedule(
                JobInfo.Builder(JOB, ComponentName(context, Alerts::class.java))
                    .setPeriodic(15 * 60_000L)
                    .setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY)
                    .setPersisted(true)
                    .build(),
            )
        }

        fun channels(context: Context) {
            val nm = context.getSystemService(NotificationManager::class.java)
            nm.createNotificationChannel(NotificationChannel(CHANNEL_ASKS, "Devices asking to come in", NotificationManager.IMPORTANCE_HIGH))
            nm.createNotificationChannel(NotificationChannel(CHANNEL_EPISODES, "New episodes", NotificationManager.IMPORTANCE_DEFAULT))
            nm.createNotificationChannel(NotificationChannel(CHANNEL_UPDATES, "New versions of misala.tv", NotificationManager.IMPORTANCE_LOW))
        }

        fun check(context: Context) {
            val home = Home(context)
            if (!home.linked) return
            val prefs = context.getSharedPreferences("alerts", Context.MODE_PRIVATE)
            val first = !prefs.getBoolean("seeded", false)
            val nm = context.getSystemService(NotificationManager::class.java)

            // devices waiting to come in
            val seenAsks = prefs.getStringSet("asks", emptySet())!!
            val said = home.obj("/api/v1/app/alerts")
            // how the widget reads it away from home (an older MiSalaTV does not say)
            if (said.has("relay")) home.relay = said.optString("relay")
            val asks = said.getJSONArray("asks")
            val nowAsks = mutableSetOf<String>()
            for (i in 0 until asks.length()) {
                val a = asks.getJSONObject(i)
                val id = a.getString("id")
                nowAsks += id
                if (first || id in seenAsks) continue
                notify(context, nm, CHANNEL_ASKS, id.hashCode(), "${a.optString("name")} wants to come in",
                    if (a.optString("code").isEmpty()) "If it is yours, type the code it shows in misala.tv on ${home.server}."
                    else "Code ${a.optString("code")}. Allow it in misala.tv on ${home.server}, if it is yours.")
            }

            // shows back in Up next with a new episode
            val seenShows = prefs.getStringSet("upnext", emptySet())!!
            val up = home.arr("/api/v1/upnext")
            val nowShows = mutableSetOf<String>()
            val now = System.currentTimeMillis()
            for (i in 0 until up.length()) {
                val u = up.getJSONObject(i)
                val key = "${u.optInt("tmdb")}:${u.optInt("season")}:${u.optInt("episode")}"
                nowShows += key
                if (first || key in seenShows || u.has("progress")) continue // one you left unfinished is not news
                val last = try { Instant.parse(u.optString("last_at")).toEpochMilli() } catch (e: Exception) { now }
                if (now - last < JUST_WATCHED_MS) continue // you just watched the one before
                val ep = "S${u.optInt("season")} E${u.optInt("episode")}" +
                    u.optString("episode_title").let { if (it.isNotEmpty()) " · $it" else "" }
                notify(context, nm, CHANNEL_EPISODES, key.hashCode(), "New: ${u.optString("title")}",
                    "$ep, on ${u.optJSONObject("service")?.optString("name").orEmpty()}")
            }

            // new seasons and episodes of what you watched, here or as Trakt and
            // Simkl have it (an older MiSalaTV does not know, or is still reading)
            val seenNews = prefs.getStringSet("news", null)
            val news = try { home.arr("/api/v1/news?for=notice") } catch (e: Exception) { null }
            val nowNews = (seenNews ?: emptySet()).toMutableSet()
            val since = java.time.LocalDate.now().minusDays(if (seenNews == null) 2 else 10).toString()
            val sent = prefs.getStringSet("pushed", emptySet())!!
            for (i in 0 until (news?.length() ?: 0)) {
                val n = news!!.getJSONObject(i)
                val coming = n.optBoolean("upcoming") // until its day is over
                if (coming && (n.optString("air_date") > java.time.LocalDate.now().toString() || java.time.LocalTime.now().hour < 9)) continue
                val key = "${n.optInt("tmdb")}:${n.optInt("season")}:${n.optInt("episode")}"
                if (!nowNews.add(key) || first || key in nowShows || key in seenShows || key in sent) continue
                if (n.optString("air_date") < since) continue // the dashboard has it; the first time only learns them
                val what = if (n.optInt("episode") == 1) "Season ${n.optInt("season")} ${if (coming) "starts today" else "is out"}"
                    else "S${n.optInt("season")} E${n.optInt("episode")}" +
                        n.optString("episode_title").let { if (it.isNotEmpty()) " · $it" else "" }
                val on = n.optJSONObject("service")?.optString("name").orEmpty()
                notify(context, nm, CHANNEL_EPISODES, key.hashCode(), "New: ${n.optString("title")}",
                    if (on.isEmpty()) what else "$what, on $on")
            }

            // what came meanwhile by push (Push) counts as seen
            synchronized(lock) {
                val p = prefs.getStringSet("pushed", emptySet())!!
                prefs.edit().putStringSet("asks", nowAsks + p).putStringSet("upnext", nowShows + p)
                    .putBoolean("seeded", true).apply()
                if (news != null) prefs.edit().putStringSet("news", nowNews).apply()
            }
        }

        /** A newer app: put in place by itself, or a notice (once per version) when Android needs your OK or refused it. */
        private fun updates(context: Context) {
            val u = Update(context, "phone")
            u.auto(PhoneListener.playing)
            val v = u.latest ?: return
            val prefs = context.getSharedPreferences("alerts", Context.MODE_PRIVATE)
            if ((u.silent && u.problem == null) || prefs.getString("update", null) == v) return
            prefs.edit().putString("update", v).apply()
            channels(context)
            val open = PendingIntent.getActivity(context, 1, Intent(context, Connect::class.java).putExtra(Connect.UPDATE, true), PendingIntent.FLAG_IMMUTABLE)
            notify(context, context.getSystemService(NotificationManager::class.java), CHANNEL_UPDATES, 1, "misala.tv $v is out", u.problem ?: "Tap to update the app.", open)
        }

        private val lock = Any()

        /**
         * A notice that came by push: shown unless the check already showed
         * it, and kept so the check does not show it again.
         */
        fun pushed(context: Context, kind: String, id: String, title: String, text: String) {
            val prefs = context.getSharedPreferences("alerts", Context.MODE_PRIVATE)
            val set = if (kind == "ask") "asks" else "upnext"
            synchronized(lock) {
                val seen = prefs.getStringSet(set, emptySet())!!
                if (id in seen) return
                val pushed = (prefs.getStringSet("pushed", emptySet())!! + id).toList().takeLast(50).toSet()
                prefs.edit().putStringSet(set, seen + id).putStringSet("pushed", pushed).apply()
            }
            channels(context)
            val nm = context.getSystemService(NotificationManager::class.java)
            notify(context, nm, if (kind == "ask") CHANNEL_ASKS else CHANNEL_EPISODES, id.hashCode(), title, text)
        }

        private fun notify(context: Context, nm: NotificationManager, channel: String, id: Int, title: String, text: String,
                           open: PendingIntent = PendingIntent.getActivity(context, 0, Intent(context, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)) {
            nm.notify(id, Notification.Builder(context, channel)
                .setSmallIcon(android.R.drawable.ic_media_play)
                .setContentTitle(title)
                .setContentText(text)
                .setStyle(Notification.BigTextStyle().bigText(text))
                .setContentIntent(open)
                .setAutoCancel(true)
                .build())
        }
    }
}
