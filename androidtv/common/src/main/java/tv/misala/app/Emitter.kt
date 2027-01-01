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
 * While that computer is off (or the phone is away from home), snapshots
 * wait in a file and go over in order when it is back. With no computer,
 * the TV runs MiSalaTV itself (Mobile.start), and onLinked/onUnlinked
 * switch between the two.
 *
 * kind is "tv" or "phone"; onOpen gets each title a phone sent to this TV
 * (it comes with the answer to a report).
 */
class Emitter(
    private val context: Context,
    private val kind: String = "tv",
    private val onLinked: () -> Unit = {},
    private val onUnlinked: () -> Unit = {},
    private val onOpen: (JSONObject) -> Unit = {},
) {
    private val self = if (kind == "phone") "phone" else "TV"
    private var retryAt = 0L
    private val prefs = context.getSharedPreferences("emitter", Context.MODE_PRIVATE)
    private val queueFile = File(context.filesDir, "queue.jsonl")
    private val queue = ArrayDeque<String>()
    private val worker = Executors.newSingleThreadScheduledExecutor()
    private var pairing = false
    private var lookAgainAt = 0L

    val linked get() = prefs.getString("token", null) != null

    init {
        Secure.init(context)
    }

    fun start() {
        worker.execute {
            if (queueFile.exists()) queueFile.readLines().filter(::whole).forEach { queue.addLast(it) }
            if (!linked) findAndPair()
        }
    }

    fun stop() = worker.shutdownNow()

    /** Looks for MiSalaTV and asks to be linked now (the phone's button). */
    fun link() {
        worker.execute { if (!linked && !pairing) findAndPair() }
    }

    /** Forgets the link: the next link asks for a code again. */
    fun unlink() {
        prefs.edit().remove("token").apply()
        Secure.forget()
        status = "Not linked"
    }

    /** This install's ID: how MiSalaTV knows the phone when its address changes. */
    private val install: String
        get() = prefs.getString("install", null) ?: java.util.UUID.randomUUID().toString().also {
            prefs.edit().putString("install", it).apply()
        }

    /** Called with every snapshot: queued, then sent with what waits. */
    fun send(snapshot: JSONObject) {
        worker.execute {
            if (!linked) {
                if (!pairing && System.currentTimeMillis() > lookAgainAt) findAndPair()
                return@execute
            }
            queue.addLast(snapshot.toString())
            while (queue.size > MAX_QUEUE) queue.removeFirst()
            // away: try again in a minute, not with every snapshot
            if (System.currentTimeMillis() < retryAt) {
                if (queue.size % 60 == 0) save()
                return@execute
            }
            flush()
        }
    }

    private fun flush() {
        val plain = prefs.getString("server", null) ?: return
        val token = prefs.getString("token", null) ?: return
        Secure.ensure() // linked before HTTPS: its certificate, once
        val server = Secure.base(plain)
        var most = BATCH
        while (queue.isNotEmpty()) {
            val n = minOf(queue.size, most)
            val batch = JSONArray()
            for (i in 0 until n) batch.put(JSONObject(queue.elementAt(i)))
            val (code, body) = try {
                post("$server/api/v1/tv/report", JSONObject().put("snapshots", batch), token)
            } catch (e: Exception) {
                -1 to ""
            }
            when (code) {
                200 -> {
                    retryAt = 0
                    // titles a phone sent to this TV
                    try {
                        JSONObject(body).optJSONArray("open")?.let { a ->
                            for (i in 0 until a.length()) onOpen(a.getJSONObject(i))
                        }
                    } catch (e: Exception) {
                        Log.w(TAG, "bad report answer", e)
                    }
                    if (n > 1) Log.i(TAG, "handed over $n snapshots kept while ${hostOf(server)} was away")
                    repeat(n) { queue.removeFirst() }
                    most = minOf(BATCH, most * 2)
                    status = "Sending to misala.tv on ${hostOf(server)}"
                }
                // one it cannot take would hold back all the rest: found by halves, and dropped
                400 -> if (n > 1) most = n / 2 else {
                    queue.removeFirst()
                    Log.w(TAG, "a snapshot was refused: dropped")
                }
                401 -> { // unlinked there: link again
                    prefs.edit().remove("token").apply()
                    Secure.forget()
                    status = "misala.tv on ${hostOf(server)} forgot this $self: linking again"
                    onUnlinked()
                    save()
                    return
                }
                else -> {
                    retryAt = System.currentTimeMillis() + 60_000
                    status = "misala.tv on ${hostOf(server)} is not answering: ${queue.size} waiting"
                    save()
                    return
                }
            }
        }
        save()
    }

    /** Written beside and then swapped: a TV unplugged meanwhile keeps the old one. */
    private fun save() {
        val next = File(queueFile.path + ".new")
        try {
            next.writeText(queue.joinToString("\n"))
            if (!next.renameTo(queueFile)) Log.w(TAG, "the queue could not be saved")
        } catch (e: java.io.IOException) { // no room: what waits stays in memory
            Log.w(TAG, "the queue could not be saved", e)
        }
    }

    /** A line cut short by a power loss would stop every later send. */
    private fun whole(line: String) = try {
        JSONObject(line)
        true
    } catch (e: org.json.JSONException) {
        false
    }

    /** Looks for MiSalaTV on the home network and asks to be linked. */
    private fun findAndPair() {
        pairing = true
        try {
            val server = prefs.getString("server", null)?.takeIf { isMiSalaTV(it) } ?: find()
            if (server == null) {
                status = if (kind == "phone") "No misala.tv found on this network: link the phone at home, on its Wi-Fi"
                else "No misala.tv found on the network: this TV keeps its own history"
                lookAgainAt = System.currentTimeMillis() + 10 * 60_000
                return
            }
            prefs.edit().putString("server", server).apply()
            Secure.forget() // a new link brings its own certificate
            // This device's own code, never sent: you type it in MiSalaTV,
            // and its answer proves it got it. A look-alike on the network
            // cannot, so this device links only to the MiSalaTV you allowed
            // it in. (The TV app MiSalaTV installed reads it over ADB.)
            val secret = "%06d".format(java.security.SecureRandom().nextInt(1_000_000))
            val ask0 = JSONObject().put("name", Build.MODEL).put("proof", true)
            if (kind == "phone") ask0.put("kind", "phone").put("install", install)
            val meet = Secure.Meeting(server)
            val (code, body) = send(meet.open("/api/v1/tv/pair"), ask0, null)
            if (code != 200) {
                status = "misala.tv on ${hostOf(server)} said $code: it asks again in a minute"
                lookAgainAt = System.currentTimeMillis() + 60_000
                return
            }
            val ask = JSONObject(body)
            val id = ask.getString("id")
            asking = id to secret
            status = "Type ${secret.substring(0, 3)} ${secret.substring(3)} in misala.tv on ${hostOf(server)} to link this $self"
            val deadline = System.currentTimeMillis() + 10 * 60_000
            while (System.currentTimeMillis() < deadline) {
                TimeUnit.SECONDS.sleep(3)
                val st = JSONObject(read(meet.open("/api/v1/tv/pair/$id")))
                when (st.optString("state")) {
                    "allowed" -> {
                        val token = st.getString("token")
                        val cert = st.optString("cert")
                        // the proof covers the certificate too: only the
                        // MiSalaTV you typed the code in could send it
                        if (cert != meet.cert || !Secure.hmacOK(secret, "misalatv-pair:$id:$token:$cert", st.optString("proof"))) {
                            // not the code shown here: a mistyped code, an
                            // older MiSalaTV, or not your MiSalaTV at all
                            status = if (st.optString("proof").isEmpty()) "misala.tv on ${hostOf(server)} is too old to link this $self: update it"
                            else "The code typed in misala.tv on ${hostOf(server)} was not this $self's: it asks again in a few minutes"
                            prefs.edit().remove("server").apply()
                            lookAgainAt = System.currentTimeMillis() + 5 * 60_000
                            return
                        }
                        prefs.edit().putString("token", token).putString("cert", cert).apply()
                        status = "Linked to misala.tv on ${hostOf(server)} as ${st.optString("device")}"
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
            asking = null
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
        status = "Looking for misala.tv on $base.*"
        val pool = Executors.newFixedThreadPool(32)
        val open = try { (1..254).map { i ->
            pool.submit<String?> {
                val host = "$base.$i"
                if (host == mine) return@submit null // this device's own MiSalaTV
                try {
                    Socket().use { it.connect(InetSocketAddress(host, PORT), 400) }
                    host
                } catch (e: Exception) {
                    null
                }
            }
        }.mapNotNull { it.get() } } finally { pool.shutdown() }
        return open.map { "http://$it:$PORT" }.firstOrNull { isMiSalaTV(it) }
    }

    private fun isMiSalaTV(server: String) = try {
        get("$server/").contains("MiSalaTV")
    } catch (e: Exception) {
        false
    }

    private fun get(url: String) = read(Secure.open(url))

    private fun read(c: HttpURLConnection): String {
        c.connectTimeout = 3000
        c.readTimeout = 5000
        return try {
            c.inputStream.bufferedReader().readText()
        } finally {
            c.disconnect()
        }
    }

    private fun post(url: String, body: JSONObject, token: String?) = send(Secure.open(url), body, token)

    private fun send(c: HttpURLConnection, body: JSONObject, token: String?): Pair<Int, String> {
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

    private fun hostOf(server: String) = server.substringAfter("://").substringBefore(':')

    companion object {
        /** The pairing request this device is making and the code it shows:
         * what dumpsys gives MiSalaTV on the computer (SessionListener.dump). */
        @Volatile
        var asking: Pair<String, String>? = null

        const val TAG = "MiSalaTV"
        const val PORT = 7791
        const val BATCH = 500
        const val MAX_QUEUE = 17_280 // a day of playing, a snapshot every 5 s
        @Volatile var status = "Starting"
            set(v) {
                if (v != field) Log.i(TAG, v)
                field = v
            }
    }
}
