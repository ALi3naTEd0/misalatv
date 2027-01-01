package tv.misala.app

import android.content.Context
import android.content.SharedPreferences
import android.util.Log
import java.net.HttpURLConnection
import java.net.URL
import java.security.MessageDigest
import java.security.cert.X509Certificate
import javax.net.ssl.HttpsURLConnection
import javax.net.ssl.SSLContext
import javax.net.ssl.X509TrustManager
import org.json.JSONObject

/**
 * HTTPS to the MiSalaTV this device is linked to, accepting only its own
 * certificate. The device learns that certificate when it links (it comes
 * inside the code's proof) or, linked before, once with its token's proof
 * (ensure). Nobody on the network can then read or change what goes over:
 * reports, the token, the Netflix and Prime sign-ins.
 */
object Secure {
    private var prefs: SharedPreferences? = null
    private var version: String? = null // this app's, for MiSalaTV's About

    fun init(context: Context) {
        if (prefs != null) return
        version = try {
            context.packageManager.getPackageInfo(context.packageName, 0).versionName
        } catch (e: Exception) {
            null
        }
        prefs = context.applicationContext.getSharedPreferences("emitter", Context.MODE_PRIVATE)
    }

    /** The certificate's SHA-256 (hex) this device accepts, if it has one. */
    val cert: String? get() = prefs?.getString("cert", null)

    /** The linked MiSalaTV's address: https once its certificate is known. */
    fun base(server: String): String = if (cert != null) server.replaceFirst("http://", "https://") else server

    /** A connection to url: pinned to the certificate when it is https. */
    fun open(url: String): HttpURLConnection {
        val c = URL(url).openConnection() as HttpURLConnection
        val pin = cert
        if (!url.startsWith(base(prefs?.getString("server", null) ?: return c) + "/")) return c
        version?.let { c.setRequestProperty("X-MiSalaTV-App", it) }
        if (c is HttpsURLConnection && pin != null) {
            trust(c) { matches(it, pin) }
        }
        return c
    }

    /** c accepts the certificate ok says yes to, and only that. */
    private fun trust(c: HttpsURLConnection, ok: (ByteArray) -> Boolean) {
        val tm = object : X509TrustManager {
            override fun checkClientTrusted(chain: Array<out X509Certificate>?, authType: String?) = throw java.security.cert.CertificateException("not a client")
            override fun checkServerTrusted(chain: Array<out X509Certificate>?, authType: String?) {
                val leaf = chain?.firstOrNull() ?: throw java.security.cert.CertificateException("no certificate")
                if (!ok(leaf.encoded)) throw java.security.cert.CertificateException("not this misala.tv's certificate")
            }
            override fun getAcceptedIssuers(): Array<X509Certificate> = arrayOf()
        }
        val ctx = SSLContext.getInstance("TLS")
        ctx.init(null, arrayOf(tm), null)
        c.sslSocketFactory = ctx.socketFactory
        // the certificate is known exactly: it names no host (the
        // computer's address can change)
        c.hostnameVerifier = javax.net.ssl.HostnameVerifier { _, _ -> true }
    }

    /** A computer met for the first time, before its certificate is known:
     * what travels is encrypted from the start, and every connection must
     * show the same certificate. Whether it is the right one is for the
     * proof to say, which covers it (pairing, and ensure). */
    class Meeting(server: String) {
        val base = server.replaceFirst("http://", "https://")
        var cert: String? = null // hex SHA-256 of the one it shows
            private set

        fun open(path: String): HttpURLConnection {
            val c = URL(base + path).openConnection() as HttpsURLConnection
            version?.let { c.setRequestProperty("X-MiSalaTV-App", it) }
            trust(c) { der ->
                val seen = cert ?: sum(der).also { cert = it }
                matches(der, seen)
            }
            return c
        }
    }

    private fun sum(der: ByteArray) = MessageDigest.getInstance("SHA-256").digest(der).joinToString("") { "%02x".format(it) }

    /** der is the certificate pinned as fp (hex SHA-256). */
    fun matches(der: ByteArray, fp: String) = MessageDigest.isEqual(sum(der).toByteArray(), fp.lowercase().toByteArray())

    /** proof is HMAC-SHA256(key, msg) in hex. */
    fun hmacOK(key: String, msg: String, proof: String): Boolean {
        if (proof.isEmpty()) return false
        val mac = javax.crypto.Mac.getInstance("HmacSHA256")
        mac.init(javax.crypto.spec.SecretKeySpec(key.toByteArray(), "HmacSHA256"))
        val want = mac.doFinal(msg.toByteArray()).joinToString("") { "%02x".format(it) }
        return MessageDigest.isEqual(want.toByteArray(), proof.lowercase().toByteArray())
    }

    /**
     * Linked before MiSalaTV had a certificate: asks for it once, checks it
     * with the token, and keeps it. An older MiSalaTV without one is asked
     * again a day later. Network calls: never on the main thread.
     */
    fun ensure() {
        val p = prefs ?: return
        if (p.getString("cert", null) != null) return
        val server = p.getString("server", null) ?: return
        val token = p.getString("token", null) ?: return
        if (System.currentTimeMillis() < p.getLong("certAskAt", 0)) return
        try {
            val meet = Meeting(server)
            val c = meet.open("/api/v1/tv/cert")
            c.connectTimeout = 3000
            c.readTimeout = 10_000
            c.setRequestProperty("Authorization", "Bearer $token")
            try {
                when (c.responseCode) {
                    200 -> {
                        val o = JSONObject(c.inputStream.bufferedReader().readText())
                        val cert = o.optString("cert")
                        if (cert == meet.cert && hmacOK(token, "misalatv-cert:$cert", o.optString("proof"))) {
                            p.edit().putString("cert", cert).apply()
                            Log.i(Emitter.TAG, "MiSalaTV on the computer is reached over HTTPS from now on")
                        }
                    }
                    404 -> p.edit().putLong("certAskAt", System.currentTimeMillis() + 86_400_000).apply()
                }
            } finally {
                c.disconnect()
            }
        } catch (e: Exception) {
            // away, or a misala.tv from before certificates
            p.edit().putLong("certAskAt", System.currentTimeMillis() + 10 * 60_000).apply()
        }
    }

    /** The key that reads what plays from away (Go: awayKey), made from the
     * token: whoever sees it on the way can neither get the token back nor
     * do anything else with it. */
    fun awayKey(token: String): String {
        val hash = MessageDigest.getInstance("SHA-256").digest(token.toByteArray()).joinToString("") { "%02x".format(it) }
        val mac = javax.crypto.Mac.getInstance("HmacSHA256")
        mac.init(javax.crypto.spec.SecretKeySpec(hash.toByteArray(), "HmacSHA256"))
        return mac.doFinal("misalatv-away".toByteArray()).joinToString("") { "%02x".format(it) }
    }

    /** Forgets the certificate and the way in from away with the link (unlinked, or linking again). */
    fun forget() {
        prefs?.edit()?.remove("cert")?.remove("certAskAt")?.remove("relay")?.apply()
    }
}
