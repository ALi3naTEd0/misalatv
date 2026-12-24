package tv.misala.app

import android.annotation.SuppressLint
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import android.net.Uri
import android.os.Build
import android.provider.Settings
import android.util.Log
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import java.security.MessageDigest
import java.util.concurrent.atomic.AtomicBoolean
import org.json.JSONArray

/**
 * Keeps the app current from MiSalaTV's releases on GitHub. Once you let
 * MiSalaTV install apps (Android's own switch, asked for one time), Android
 * 12 and later update it with nothing to press; before 12, Android asks you
 * to confirm each time. The download is checked against the release's
 * checksums, and Android itself refuses an app signed by anyone else.
 *
 * Builds made by hand look for nothing. A build for Google Play must leave
 * this out: there, the store updates it.
 */
class Update(context: Context, private val kind: String) {
    private val app = context.applicationContext
    private val prefs = app.getSharedPreferences("update", Context.MODE_PRIVATE)
    val version: String = app.packageManager.getPackageInfo(app.packageName, 0).versionName.orEmpty()

    /** A release's own build: only those update. */
    val on: Boolean get() = Build.VERSION.SDK_INT >= 26 && released(version)

    /** The newer release found, if any. */
    val latest: String? get() = prefs.getString("latest", null)?.takeIf { on && newer(it, version) }

    /** You let MiSalaTV install apps. */
    val allowed: Boolean get() = Build.VERSION.SDK_INT >= 26 && app.packageManager.canRequestPackageInstalls()

    /** It updates with nothing to press. */
    val silent: Boolean get() = Build.VERSION.SDK_INT >= 31 && allowed

    /** Why the newest version is not in place after a try, to show; null when nothing is wrong. */
    val problem: String? get() = latest?.let { v -> prefs.getString("problem", null)?.takeIf { prefs.getString("tried", null) == v } }

    /** Android's switch to let MiSalaTV install apps; false when this device has no such screen. */
    fun allow(from: Context): Boolean {
        if (Build.VERSION.SDK_INT < 26) return false
        for (i in listOf(
            Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:${app.packageName}")),
            Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES),
            Intent(Settings.ACTION_SECURITY_SETTINGS),
        )) {
            try {
                from.startActivity(i)
                return true
            } catch (e: Exception) {
                // not on this device: the next one
            }
        }
        return false
    }

    /** Looks for a newer release, at most every six hours. Off the main thread. */
    fun look() {
        val now = System.currentTimeMillis()
        if (!on || now - prefs.getLong("looked", 0) in 0 until EVERY_MS) return
        prefs.edit().putLong("looked", now).apply()
        val found = try {
            newest(JSONArray(open(API).use { it.inputStream.bufferedReader().readText() }))
        } catch (e: Exception) {
            Log.i(TAG, "could not look for a newer version: ${e.message}")
            return
        }
        prefs.edit().putString("latest", found).apply()
    }

    /**
     * Looks for a newer release and, when Android lets the app update with
     * nothing to press, puts it in place: while nothing plays and the app is
     * not on screen, and each version once. Off the main thread.
     */
    fun auto(playing: Boolean) {
        look()
        val v = latest ?: return
        if (!silent || playing || front || prefs.getString("tried", null) == v) return
        try {
            install(v)
        } catch (e: Exception) {
            Log.w(TAG, "could not update to $v", e)
        }
    }

    /** Downloads version v and hands it to Android. Off the main thread; throws with what went wrong. */
    @SuppressLint("RequestInstallPackagesPolicy")
    fun install(v: String) {
        if (!busy.compareAndSet(false, true)) return
        try {
            val name = file(kind, v)
            val want = open("$FILES/v$v/checksums.txt").use { it.inputStream.bufferedReader().readText() }.lines()
                .map { it.trim().split(Regex("\\s+")) }.firstOrNull { it.size == 2 && it[1].removePrefix("*") == name }?.get(0)
                ?: throw IOException("the release lists no $name")
            val installer = app.packageManager.packageInstaller
            for (old in installer.mySessions) runCatching { installer.abandonSession(old.sessionId) }
            val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL).apply {
                setAppPackageName(app.packageName)
                if (Build.VERSION.SDK_INT >= 31) setRequireUserAction(PackageInstaller.SessionParams.USER_ACTION_NOT_REQUIRED)
            }
            val id = installer.createSession(params)
            try {
                installer.openSession(id).use { session ->
                    val sum = MessageDigest.getInstance("SHA-256")
                    open("$FILES/v$v/$name").use { c ->
                        session.openWrite("app", 0, -1).use { out ->
                            val buf = ByteArray(64 * 1024)
                            var total = 0L
                            while (true) {
                                val n = c.inputStream.read(buf)
                                if (n < 0) break
                                total += n
                                if (total > MAX_BYTES) throw IOException("$name is too large")
                                sum.update(buf, 0, n)
                                out.write(buf, 0, n)
                            }
                            session.fsync(out)
                        }
                    }
                    val got = sum.digest().joinToString("") { "%02x".format(it) }
                    if (got != want.lowercase()) throw IOException("$name does not match the release's checksum")
                    prefs.edit().putString("tried", v).remove("problem").commit() // this process may end any moment now
                    val flags = PendingIntent.FLAG_UPDATE_CURRENT or if (Build.VERSION.SDK_INT >= 31) PendingIntent.FLAG_MUTABLE else 0
                    val back = PendingIntent.getBroadcast(app, id, Intent(app, UpdateResult::class.java), flags)
                    Log.i(TAG, "updating from $version to $v")
                    session.commit(back.intentSender)
                }
            } catch (e: Exception) {
                runCatching { installer.abandonSession(id) }
                throw e
            }
        } finally {
            busy.set(false)
        }
    }

    private fun newest(list: JSONArray): String? {
        var best = version
        for (i in 0 until list.length()) {
            val r = list.getJSONObject(i)
            val v = r.optString("tag_name").removePrefix("v")
            if (r.optBoolean("draft") || !released(v) || !newer(v, best) || ('-' in v && '-' !in version)) continue
            val assets = r.optJSONArray("assets") ?: continue
            val names = (0 until assets.length()).map { assets.getJSONObject(it).optString("name") }
            if ("checksums.txt" in names && file(kind, v) in names) best = v
        }
        return best.takeIf { it != version }
    }

    private fun open(url: String): HttpURLConnection {
        val c = URL(url).openConnection() as HttpURLConnection
        c.connectTimeout = 15_000
        c.readTimeout = 60_000
        c.setRequestProperty("User-Agent", "MiSalaTV")
        if (c.responseCode != 200) {
            val code = c.responseCode
            c.disconnect()
            throw IOException("GitHub said $code")
        }
        return c
    }

    private inline fun <T> HttpURLConnection.use(read: (HttpURLConnection) -> T): T = try { read(this) } finally { disconnect() }

    companion object {
        private const val TAG = "MiSalaTV"
        private const val API = "https://api.github.com/repos/ALi3naTEd0/misalatv/releases?per_page=30"
        private const val FILES = "https://github.com/ALi3naTEd0/misalatv/releases/download"
        private const val EVERY_MS = 6 * 3600_000L
        private const val MAX_BYTES = 200L shl 20
        private val busy = AtomicBoolean()

        /** One of the app's screens is in front: it is not closed under you. */
        @Volatile
        var front = false

        /** Told on the main thread that Android did not install a version (see problem). */
        @Volatile
        var onProblem: (() -> Unit)? = null

        internal fun failed(context: Context, why: String) {
            context.getSharedPreferences("update", Context.MODE_PRIVATE).edit().putString("problem", why).apply()
            onProblem?.invoke()
        }

        /**
         * What to show for Android's reason. Samsung's Auto Blocker, on by
         * default on newer Galaxy phones, refuses every app from outside the
         * stores even with "Allow from this source" on, and Android's
         * screen closes with no word: "Self update is blocked by unknown
         * source package" (Galaxy, Android 17, 2026-12-23).
         */
        internal fun reason(message: String?, maker: String = Build.MANUFACTURER): String? = when {
            message == null -> "Android did not install it and did not say why."
            "User rejected" in message -> null // you pressed Cancel
            "blocked by unknown source" in message && maker.equals("samsung", true) ->
                "Samsung's Auto Blocker stopped it: it refuses apps from outside the stores. It is in Settings, Security and privacy, Auto Blocker. While it is on, this app cannot update."
            else -> "Android did not install it: $message"
        }

        private fun file(kind: String, v: String) = "misalatv-${kind}_$v.apk"

        private val VERSION = Regex("""\d+\.\d+\.\d+(-[0-9A-Za-z.]+)?""")

        fun released(v: String) = VERSION.matches(v) && "dev" !in v && "dryrun" !in v

        /** a comes after b (0.1.0-beta.10 after 0.1.0-beta.9, 0.1.0 after both). */
        fun newer(a: String, b: String): Boolean {
            val x = a.substringBefore('-').split('.').map { it.toInt() }
            val y = b.substringBefore('-').split('.').map { it.toInt() }
            for (i in 0 until 3) if (x[i] != y[i]) return x[i] > y[i]
            val p = a.substringAfter('-', "")
            val q = b.substringAfter('-', "")
            if (p.isEmpty() || q.isEmpty()) return p.isEmpty() && q.isNotEmpty()
            val m = p.split('.')
            val n = q.split('.')
            for (i in 0 until minOf(m.size, n.size)) {
                if (m[i] == n[i]) continue
                val s = m[i].toIntOrNull()
                val t = n[i].toIntOrNull()
                return if (s != null && t != null) s > t else if (s != null || t != null) s == null else m[i] > n[i]
            }
            return m.size > n.size
        }
    }
}

/** What Android says of an update: it needs your OK, or it failed (done, the app starts anew). */
class UpdateResult : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        when (val s = intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)) {
            PackageInstaller.STATUS_PENDING_USER_ACTION -> {
                @Suppress("DEPRECATION")
                val ask = intent.getParcelableExtra<Intent>(Intent.EXTRA_INTENT) ?: return
                if (!Update.front) { // asked again from the app's own button
                    Update.failed(context, "Android needs your OK this time: press Update.")
                    return
                }
                try {
                    context.startActivity(ask.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
                } catch (e: Exception) {
                    Log.w("MiSalaTV", "could not ask to update", e)
                }
            }
            PackageInstaller.STATUS_SUCCESS -> Unit
            else -> {
                val m = intent.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE)
                Log.w("MiSalaTV", "not updated ($s): $m")
                Update.reason(m)?.let { Update.failed(context, it) }
            }
        }
    }
}
