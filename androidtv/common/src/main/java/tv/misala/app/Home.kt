package tv.misala.app

import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.util.LruCache
import java.net.HttpURLConnection
import java.net.URL
import org.json.JSONArray
import org.json.JSONObject

/**
 * Where the screen reads from: MiSalaTV on the computer this device is
 * linked to (with its token, which reads only what the screen shows), or
 * the MiSalaTV running inside the TV app.
 */
class Home(private val context: Context) {
    private val prefs = context.getSharedPreferences("emitter", Context.MODE_PRIVATE)

    val token: String? get() = prefs.getString("token", null)
    val linked get() = token != null
    val base: String get() = if (linked) prefs.getString("server", null)?.let { Secure.base(it) } ?: LOCAL else LOCAL
    val server: String get() = base.substringAfter("://").substringBefore(':')

    init {
        Secure.init(context)
    }

    fun get(path: String): String {
        if (linked) Secure.ensure()
        val c = Secure.open(base + path)
        c.connectTimeout = 3000
        c.readTimeout = 30_000 // Up next takes seconds after a restart
        token?.takeIf { linked }?.let { c.setRequestProperty("Authorization", "Bearer $it") }
        own(c)
        return try {
            if (c.responseCode != 200) throw RuntimeException("$path: ${c.responseCode}")
            c.inputStream.bufferedReader().readText()
        } finally {
            c.disconnect()
        }
    }

    /** Where this phone reads what plays away from home (misala.tv), if the
     * linked MiSalaTV said so. An https address only. */
    var relay: String?
        get() = prefs.getString("relay", null)
        set(v) {
            val ok = v?.takeIf { it.startsWith("https://") }
            if (ok != relay) prefs.edit().putString("relay", ok).apply()
        }

    /** What plays or Up next, through misala.tv: the only two it passes. */
    fun getAway(path: String): String {
        val c = Secure.open((relay ?: throw RuntimeException("no way in from away")) + path)
        c.connectTimeout = 5000
        c.readTimeout = 30_000
        c.instanceFollowRedirects = false // the key goes nowhere else
        c.setRequestProperty("Authorization", "Bearer " + Secure.awayKey(token ?: throw RuntimeException("not linked")))
        return try {
            if (c.responseCode != 200) throw RuntimeException("$path away: ${c.responseCode}")
            c.inputStream.bufferedReader().readText()
        } finally {
            c.disconnect()
        }
    }

    /** Sends JSON to the linked MiSalaTV; the answer, or an error with what it said. */
    fun post(path: String, body: JSONObject): JSONObject {
        if (linked) Secure.ensure()
        val c = Secure.open(base + path)
        c.connectTimeout = 3000
        c.readTimeout = 30_000
        c.requestMethod = "POST"
        c.doOutput = true
        c.setRequestProperty("Content-Type", "application/json")
        token?.takeIf { linked }?.let { c.setRequestProperty("Authorization", "Bearer $it") }
        own(c)
        return try {
            c.outputStream.use { it.write(body.toString().toByteArray()) }
            val code = c.responseCode
            val text = (if (code < 400) c.inputStream else c.errorStream)?.bufferedReader()?.readText() ?: ""
            if (code != 200) throw RuntimeException(text.trim().ifEmpty { "misala.tv said $code" })
            JSONObject(text)
        } finally {
            c.disconnect()
        }
    }

    /** A call to the MiSalaTV inside this app carries its key: other apps
     * on the TV reach 127.0.0.1 too, and are not its owner. */
    private fun own(c: HttpURLConnection) {
        if (!inside(c.url.toString())) return
        val k = runCatching { java.io.File(context.filesDir, "misalatv/local.key").readText() }.getOrNull() ?: return
        localKey = k
        c.setRequestProperty("X-MiSalaTV-Local", k)
    }

    fun obj(path: String) = JSONObject(get(path))
    fun arr(path: String) = JSONArray(get(path))

    /** Answers a device waiting with a code (this TV's own MiSalaTV only). */
    fun answer(id: String, allow: Boolean, code: String? = null) {
        val c = URL("$LOCAL/api/v1/remote/pending/$id").openConnection() as HttpURLConnection
        c.requestMethod = "POST"
        c.doOutput = true
        c.setRequestProperty("Content-Type", "application/json")
        own(c)
        try {
            val body = JSONObject().put("allow", allow)
            code?.let { body.put("code", it) }
            c.outputStream.use { it.write(body.toString().toByteArray()) }
            c.responseCode
        } finally {
            c.disconnect()
        }
    }

    companion object {
        const val LOCAL = "http://127.0.0.1:7791"

        /** An address of the MiSalaTV inside this app, and not one that only
         * begins like it (http://127.0.0.1:7791@elsewhere). */
        private fun inside(url: String) = url == LOCAL || url.startsWith("$LOCAL/")

        /** The key of the MiSalaTV inside this app, once read (posters). */
        @Volatile
        private var localKey: String? = null

        private val posters = object : LruCache<String, Bitmap>(24 * 1024 * 1024) {
            override fun sizeOf(key: String, value: Bitmap) = value.byteCount
        }

        /**
         * The picture and sound as labels, each thing on its own: 4K, UHD,
         * HDR, Dolby Digital+ 5.1.
         */
        fun badges(q: JSONObject?): List<String> {
            if (q == null) return emptyList()
            // a MiSalaTV from before the grade says only whether it is 4K
            val grade = q.optString("grade").ifEmpty { if (q.optBoolean("uhd")) "UHD" else "" }
            return listOf(q.optString("resolution"), grade, q.optString("hdr"), q.optString("audio").substringBefore(" · "))
                .filter { it.isNotEmpty() }
        }

        /** A picture already in memory, or null. */
        fun ready(url: String): Bitmap? = posters.get(url)

        fun poster(url: String): Bitmap? {
            posters.get(url)?.let { return it }
            return try {
                val c = Secure.open(url)
                c.connectTimeout = 3000
                c.readTimeout = 8000
                if (inside(url)) localKey?.let { c.setRequestProperty("X-MiSalaTV-Local", it) }
                val b = c.inputStream.use { BitmapFactory.decodeStream(it) }
                c.disconnect()
                b?.also { posters.put(url, it) }
            } catch (e: Exception) {
                null
            }
        }

        /** The Android TV app of each service MiSalaTV knows. */
        private val apps = mapOf(
            "netflix" to listOf("com.netflix.ninja"),
            "prime" to listOf("com.amazon.amazonvideo.livingroom", "com.amazon.firebat", "com.amazon.avod"),
            "hbomax" to listOf("com.wbd.stream", "com.hbo.hbonow"),
            "disney" to listOf("com.disney.disneyplus"),
            "youtube" to listOf("com.google.android.youtube.tv", "com.amazon.firetv.youtube"),
            "tubi" to listOf("com.tubitv"),
            "plex" to listOf("com.plexapp.android"),
            "jellyfin" to listOf("org.jellyfin.androidtv"),
            "emby" to listOf("tv.emby.embyatv"),
            "kodi" to listOf("org.xbmc.kodi"),
            "pluto" to listOf("tv.pluto.android"),
            "vix" to listOf("com.univision.prendetv"),
            "appletv" to listOf("com.apple.atve.androidtv.appletv", "com.apple.atve.amazon.appletv"),
            "paramount" to listOf("com.cbs.ott"),
            "crunchyroll" to listOf("com.crunchyroll.crunchyroid"),
            "mubi" to listOf("com.mubi"),
            "hulu" to listOf("com.hulu.livingroomplus", "com.hulu.plus"),
            "peacock" to listOf("com.peacocktv.peacockandroid"),
        )

        /**
         * Opens what a card shows: the title itself when its link is known
         * (MiSalaTV finds the service's ID for it), else the app it was
         * last played in when it is on this TV, else the service's app.
         * False if none is installed.
         */
        fun open(context: Context, app: String?, service: String?, link: String? = null): Boolean {
            val pm = context.packageManager
            val candidates = listOfNotNull(app) + (apps[service] ?: emptyList())
            // the title itself, in the service's app: only a web link (a
            // link of another kind could make an app do something else)
            if (!link.isNullOrEmpty() && link.startsWith("https://")) {
                for (pkg in candidates) {
                    val i = Intent(Intent.ACTION_VIEW, android.net.Uri.parse(link)).setPackage(pkg)
                        .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                    if (i.resolveActivity(pm) != null) {
                        try {
                            context.startActivity(i)
                            return true
                        } catch (e: Exception) {
                            // the app said no: open it instead
                        }
                    }
                }
            }
            for (pkg in candidates) {
                val i = pm.getLeanbackLaunchIntentForPackage(pkg) ?: pm.getLaunchIntentForPackage(pkg) ?: continue
                context.startActivity(i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
                return true
            }
            return false
        }
    }
}
