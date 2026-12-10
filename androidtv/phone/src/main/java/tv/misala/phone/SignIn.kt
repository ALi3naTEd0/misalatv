package tv.misala.phone

import android.app.Activity
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.LinearLayout
import android.widget.TextView
import java.util.concurrent.Executors
import org.json.JSONObject
import tv.misala.app.Home

/**
 * Sign in to Netflix or Prime Video here, on the service's own page: once
 * you are in (and picked a profile), the session goes to MiSalaTV, which
 * reads your viewing activity with it, the same as Connect Netflix does
 * with a window on the computer. You type your password on the service's
 * page only; MiSalaTV never sees it. Nothing on the page is touched: only
 * the cookie names are looked at, to know when you are in. Afterwards the
 * session is wiped from this phone's web view, so the phone never reads
 * the service itself.
 */
class SignIn : Activity() {
    private val main = Handler(Looper.getMainLooper())
    private val io = Executors.newSingleThreadExecutor()
    private lateinit var web: WebView
    private lateinit var note: TextView
    private var sending = false
    private val service by lazy { intent.getStringExtra(EXTRA) ?: "netflix" }
    private val site get() = if (service == "prime") "https://www.primevideo.com" else "https://www.netflix.com"

    override fun onCreate(state: Bundle?) {
        super.onCreate(state)
        val name = if (service == "prime") "Prime Video" else "Netflix"
        note = TextView(this).apply {
            setPadding(32, 24, 32, 24)
            textSize = 14f
            text = "Sign in to $name and pick your profile. Your password stays with $name."
        }
        val cookies = CookieManager.getInstance()
        cookies.removeAllCookies(null) // start signed out: the session handed over is this one
        web = WebView(this).apply {
            settings.javaScriptEnabled = true // the sign-in pages need it
            settings.domStorageEnabled = true
            webViewClient = object : WebViewClient() {
                override fun onPageFinished(view: WebView, url: String) = check(url)
            }
        }
        setContentView(LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            addView(note)
            addView(web, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f))
        })
        web.loadUrl(if (service == "prime") "$site/settings/watch-history" else "$site/login")
    }

    /** Signed in, with a profile picked: hand the session over. */
    private fun check(url: String) {
        if (sending) return
        val jar = cookieMap(CookieManager.getInstance().getCookie(site))
        val ready = if (service == "prime") {
            jar.keys.any { it.startsWith("at-") && it.endsWith("-av") }
        } else {
            // NetflixId comes with the sign-in; the browse page once a profile is picked
            jar.containsKey("NetflixId") && url.contains("/browse")
        }
        if (!ready) return
        sending = true
        note.text = "Handing the session to MiSalaTV…"
        io.execute {
            val msg = try {
                val r = Home(this).post("/api/v1/app/$service", JSONObject().put("cookies", JSONObject(jar as Map<*, *>)))
                val who = r.optString("profile")
                if (who.isNotEmpty()) "Connected as $who" else "Connected"
            } catch (e: Exception) {
                "Not connected: ${e.message}"
            }
            main.post {
                val ok = msg.startsWith("Connected")
                if (ok) {
                    // the phone keeps no session: only MiSalaTV reads with it
                    CookieManager.getInstance().removeAllCookies(null)
                    web.clearCache(true)
                    setResult(RESULT_OK, intent.putExtra(RESULT, msg))
                    finish()
                } else {
                    note.text = msg
                    sending = false
                }
            }
        }
    }

    override fun onDestroy() {
        web.destroy()
        io.shutdown()
        super.onDestroy()
    }

    companion object {
        const val EXTRA = "service"
        const val RESULT = "result"

        fun cookieMap(header: String?): Map<String, String> =
            header.orEmpty().split(';').mapNotNull { part ->
                val i = part.indexOf('=')
                if (i <= 0) null else part.substring(0, i).trim() to part.substring(i + 1).trim()
            }.toMap()
    }
}
