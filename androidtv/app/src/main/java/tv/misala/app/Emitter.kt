package tv.misala.app

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.os.Build
import android.util.Log
import java.io.File
import java.net.HttpURLConnection
import java.net.Inet4Address
import java.net.InetSocketAddress
import java.net.Socket
import java.net.URL
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import org.json.JSONArray
import org.json.JSONObject

/**
 * Sends what plays to MiSalaTV on a computer of the home: found on the
 * network, linked once with a code you allow there, and fed every snapshot.
 * While that computer is off, snapshots wait in a file (up to a day) and go
 * over in order when it is back. With no computer, the TV runs MiSalaTV
 * itself (Mobile.start), and onLinked/onUnlinked switch between the two.
 */
class Emitter(
    private val context: Context,
    private val onLinked: () -> Unit,
    private val onUnlinked: () -> Unit,
) {
    private val prefs = context.getSharedPreferences("emitter", Context.MODE_PRIVATE)
    private val queueFile = File(context.filesDir, "queue.jsonl")
    private val queue = ArrayDeque<String>()
    private val worker = Executors.newSingleThreadScheduledExecutor()
    private var pairing = false
    private var lookAgainAt = 0L

    val linked get() = prefs.getString("token", null) != null

    fun start() {
        worker.execute {
            if (queueFile.exists()) queueFile.readLines().filter { it.isNotBlank() }.forEach { queue.addLast(it) }
            if (!linked) findAndPair()
        }
    }

    fun stop() = worker.shutdownNow()

    /** Called with every snapshot: queued, then sent with what waits. */
    fun send(snapshot: JSONObject) {
        worker.execute {
            if (!linked) {
                if (!pairing && System.currentTimeMillis() > lookAgainAt) findAndPair()
                return@execute
            }
            queue.addLast(snapshot.toString())
            while (queue.size > MAX_QUEUE) queue.removeFirst()
            flush()
        }
    }

    private fun flush() {
        val server = prefs.getString("server", null) ?: return
        val token = prefs.getString("token", null) ?: return
        while (queue.isNotEmpty()) {
            val n = minOf(queue.size, BATCH)
            val batch = JSONArray()
            for (i in 0 until n) batch.put(JSONObject(queue.elementAt(i)))
            val code = try {
                post("$server/api/v1/tv/report", JSONObject().put("snapshots", batch), token).first
            } catch (e: Exception) {
                -1
            }
            when (code) {
                200 -> {
                    if (n > 1) Log.i(TAG, "handed over $n snapshots kept while ${hostOf(server)} was away")
                    repeat(n) { queue.removeFirst() }
                    status = "Sending to MiSalaTV on ${hostOf(server)}"
                }
                401 -> { // unlinked there: link again
                    prefs.edit().remove("token").apply()
                    status = "MiSalaTV on ${hostOf(server)} forgot this TV: linking again"
                    onUnlinked()
                    save()
                    return
                }
                else -> {
                    status = "MiSalaTV on ${hostOf(server)} is not answering: ${queue.size} waiting"
                    save()
                    return
                }
            }
        }
        save()
    }

    private fun save() {
        queueFile.writeText(queue.joinToString("\n"))
    }

    /** Looks for MiSalaTV on the home network and asks to be linked. */
    private fun findAndPair() {
        pairing = true
        try {
            val server = prefs.getString("server", null)?.takeIf { isMiSalaTV(it) } ?: find()
            if (server == null) {
                status = "No MiSalaTV found on the network: this TV keeps its own history"
                lookAgainAt = System.currentTimeMillis() + 10 * 60_000
                return
            }
            prefs.edit().putString("server", server).apply()
            val (code, body) = post("$server/api/v1/tv/pair", JSONObject().put("name", Build.MODEL), null)
            if (code != 200) {
                status = "MiSalaTV on ${hostOf(server)} said $code: it asks again in a minute"
                lookAgainAt = System.currentTimeMillis() + 60_000
                return
            }
            val ask = JSONObject(body)
            status = "Allow this TV in MiSalaTV on ${hostOf(server)}: code ${ask.getString("code")}"
            val deadline = System.currentTimeMillis() + 10 * 60_000
            while (System.currentTimeMillis() < deadline) {
                TimeUnit.SECONDS.sleep(3)
                val st = JSONObject(get("$server/api/v1/tv/pair/${ask.getString("id")}"))
                when (st.optString("state")) {
                    "allowed" -> {
                        prefs.edit().putString("token", st.getString("token")).apply()
                        status = "Linked to MiSalaTV on ${hostOf(server)} as ${st.optString("device")}"
                        onLinked()
                        return
                    }
                    "refused", "expired" -> break
                }
            }
            status = "Not linked: it asks again in a minute"
            lookAgainAt = System.currentTimeMillis() + 60_000
        } catch (e: Exception) {
            Log.w(TAG, "linking failed", e)
            status = "Linking failed (${e.javaClass.simpleName}): it tries again in a minute"
            lookAgainAt = System.currentTimeMillis() + 60_000
        } finally {
            pairing = false
        }
    }

    /** The home network's hosts with MiSalaTV's port open. */
    private fun find(): String? {
        val cm = context.getSystemService(ConnectivityManager::class.java)
        // the home network, not a VPN the TV may have on
        val home = cm.allNetworks.firstOrNull { n ->
            val caps = cm.getNetworkCapabilities(n) ?: return@firstOrNull false
            !caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN) &&
                (caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) || caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI))
        } ?: return null
        val lp = cm.getLinkProperties(home) ?: return null
        val me = lp.linkAddresses.firstOrNull { it.address is Inet4Address } ?: return null
        if (me.prefixLength < 24) return null // a large network: not scanned
        val mine = me.address.hostAddress!!
        val base = mine.substringBeforeLast('.')
        status = "Looking for MiSalaTV on $base.*"
        val pool = Executors.newFixedThreadPool(32)
        val open = (1..254).map { i ->
            pool.submit<String?> {
                val host = "$base.$i"
                if (host == mine) return@submit null // this TV's own MiSalaTV
                try {
                    Socket().use { it.connect(InetSocketAddress(host, PORT), 400) }
                    host
                } catch (e: Exception) {
                    null
                }
            }
        }.mapNotNull { it.get() }
        pool.shutdown()
        return open.map { "http://$it:$PORT" }.firstOrNull { isMiSalaTV(it) }
    }

    private fun isMiSalaTV(server: String) = try {
        get("$server/").contains("MiSalaTV")
    } catch (e: Exception) {
        false
    }

    private fun get(url: String): String {
        val c = URL(url).openConnection() as HttpURLConnection
        c.connectTimeout = 3000
        c.readTimeout = 5000
        return try {
            c.inputStream.bufferedReader().readText()
        } finally {
            c.disconnect()
        }
    }

    private fun post(url: String, body: JSONObject, token: String?): Pair<Int, String> {
        val c = URL(url).openConnection() as HttpURLConnection
        c.connectTimeout = 3000
        c.readTimeout = 60_000 // a long queue is taken in order
        c.requestMethod = "POST"
        c.doOutput = true
        c.setRequestProperty("Content-Type", "application/json")
        token?.let { c.setRequestProperty("Authorization", "Bearer $it") }
        return try {
            c.outputStream.use { it.write(body.toString().toByteArray()) }
            val code = c.responseCode
            val text = (if (code < 400) c.inputStream else c.errorStream)?.bufferedReader()?.readText() ?: ""
            code to text
        } finally {
            c.disconnect()
        }
    }

    private fun hostOf(server: String) = server.removePrefix("http://").substringBefore(':')

    companion object {
        const val TAG = "MiSalaTV"
        const val PORT = 7791
        const val BATCH = 500
        const val MAX_QUEUE = 17_280 // a day of snapshots every 5 s
        @Volatile var status = "Starting"
            set(v) {
                if (v != field) Log.i(TAG, v)
                field = v
            }
    }
}
