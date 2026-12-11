package tv.misala.app

import android.content.Context
import android.content.pm.PackageManager
import android.os.SystemClock
import java.util.concurrent.Executors
import org.json.JSONObject

/**
 * The picture's size, range (HDR10, HLG), codec and audio of what plays,
 * read the way MiSalaTV on a computer reads them over ADB: Android gives
 * them to no app, only to one holding the DUMP permission, which MiSalaTV
 * grants this app over ADB once (pm grant; pm revoke takes it back). The
 * very commands the computer parses (androidtv.go; a test checks they
 * match), all but the kernel log: since Android 13 an app reading the log
 * asks you every time. Read every 10 s while something plays, off the
 * main thread; the next snapshot carries the outputs, by command, once.
 */
object Quality {
    private const val SURFACE = """dumpsys SurfaceFlinger | awk '/^\* Layer/{v=/SurfaceView\[/} v&&/^\* Layer|geomContentCrop|dataspace=/'"""
    // each decoder record trimmed to the fields the computer reads (70 KB -> 11 KB)
    private const val TRIM = """ | sed -E 's/android\.media\.mediacodec\.(encoder|height|width|mime|mode|codec)=/K~\1=/g; s/android\.media\.mediacodec\.[a-zA-Z0-9_.-]+=[^,)]*(, )?//g; s/K~/android.media.mediacodec./g'"""
    private const val VIDEO_METRICS = "dumpsys media.metrics | grep 'mediacodec.height' | grep 'mime=video' | tail -15" + TRIM
    private const val AUDIO_METRICS = "dumpsys media.metrics | grep 'mode=audio' | tail -20" + TRIM
    private const val AUDIO = """dumpsys media.audio_flinger | grep -E "Output thread|Standby: |HAL format: |Tracks|\(AUDIO_FORMAT_PCM_FLOAT\)""""
    // the app's processes: pidof sees only this app's since Android 10, so
    // also the owner of its media session
    private fun codec(app: String) = """{ pidof """ + app + """; dumpsys media_session | awk '/ownerPid=/{p=${'$'}1} /package=""" + app +
        """${'$'}/{sub(/ownerPid=/,"",p); sub(/,/,"",p); print p}'; } | sort -u; echo @@; dumpsys media.resource_manager | grep -E 'Pid:|Name:|-codec'"""
    private val PKG = Regex("^[\\w.]+$")

    private val io = Executors.newSingleThreadExecutor()
    @Volatile private var latest: JSONObject? = null
    @Volatile private var readAt = 0L
    @Volatile private var running = false
    private var lastSizes = ""
    @Volatile private var sent = true // latest went out already: once per reading

    fun granted(context: Context) =
        context.checkSelfPermission("android.permission.DUMP") == PackageManager.PERMISSION_GRANTED

    /** Adds to snap what was read lately, and reads again when due. */
    fun attach(context: Context, snap: JSONObject, playing: String?) {
        val ok = granted(context)
        snap.put("dump", ok)
        if (!ok || playing == null) return
        val now = SystemClock.elapsedRealtime()
        if (!sent) latest?.takeIf { now - readAt < 20_000 }?.let { snap.put("shell", it); sent = true }
        if (now - readAt >= 10_000 && !running) {
            running = true
            io.execute {
                try {
                    val out = JSONObject()
                    val cmds = mutableListOf(SURFACE, VIDEO_METRICS, AUDIO_METRICS, AUDIO)
                    if (PKG.matches(playing)) cmds += codec(playing)
                    for (c in cmds) run(c)?.let { out.put(c, it) }
                    // what each read gave, when that changes (a command the box refuses shows here)
                    val sizes = cmds.joinToString(" ") { c -> "${c.substringBefore(' ', c).take(8)}/${c.split(' ').getOrNull(1)}=${out.optString(c).length}" }
                    if (sizes != lastSizes) {
                        android.util.Log.i("MiSalaTV", "quality read: $sizes; ${out.optString(cmds.last()).take(120).replace('\n', ' ')}")
                        lastSizes = sizes
                    }
                    latest = out
                    sent = false
                    readAt = SystemClock.elapsedRealtime()
                } finally {
                    running = false
                }
            }
        }
    }

    private fun run(cmd: String): String? = try {
        val p = ProcessBuilder("sh", "-c", cmd).redirectErrorStream(true).start()
        // a command that hangs is stopped (Process.waitFor(timeout) needs Android 8)
        val watchdog = Thread { try { Thread.sleep(15_000); p.destroy() } catch (_: InterruptedException) {} }
        watchdog.isDaemon = true
        watchdog.start()
        val text = p.inputStream.bufferedReader().use { r ->
            val sb = StringBuilder()
            val buf = CharArray(8192)
            while (sb.length < 256 * 1024) {
                val n = r.read(buf)
                if (n < 0) break
                sb.append(buf, 0, n)
            }
            sb.toString()
        }
        p.destroy() // done, or cut at the limit
        watchdog.interrupt()
        text
    } catch (e: Exception) {
        null
    }
}
