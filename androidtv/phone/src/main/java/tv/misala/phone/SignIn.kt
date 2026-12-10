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
    private var tryAgainAt = 0L
    /** Amazon's own sites the sign-in went through (www.amazon.com.mx, say). */
    private val amazonHosts = mutableSetOf<String>()
    private var verifyOnLoad = false // Done in pick mode: check the history page's profile // after MiSalaTV could not open a profile yet
    private val poll = object : Runnable {
        override fun run() {
            check(web.url.orEmpty(), false)
            main.postDelayed(this, 2_000)
        }
    }
    private val service by lazy { intent.getStringExtra(EXTRA) ?: "netflix" }
    /** The Prime profile to pick: then it waits for Done, not for the sign-in. */
    private val pick by lazy { intent.getStringExtra(PICK) }
    private val site get() = if (service == "prime") "https://www.primevideo.com" else "https://www.netflix.com"

    override fun onCreate(state: Bundle?) {
        super.onCreate(state)
        val name = if (service == "prime") "Prime Video" else "Netflix"
        note = TextView(this).apply {
            setPadding(32, 24, 32, 24)
            textSize = 14f
            text = if (pick != null) "Sign in to $name, open its profile menu (top right), pick $pick, then tap Done. Your password stays with $name."
            else "Sign in to $name and pick your profile. Your password stays with $name."
        }
        val cookies = CookieManager.getInstance()
        cookies.removeAllCookies(null) // start signed out: the session handed over is this one
        web = WebView(this).apply {
            settings.javaScriptEnabled = true // the sign-in pages need it
            settings.domStorageEnabled = true
            webViewClient = object : WebViewClient() {
                override fun onPageFinished(view: WebView, url: String) {
                    android.net.Uri.parse(url).host?.let { if (it.startsWith("www.amazon.") || it.startsWith("amazon.")) amazonHosts.add(it) }
                    if (verifyOnLoad && url.contains("watch-history")) {
                        verifyOnLoad = false
                        verify()
                    } else check(url, false)
                }
            }
        }
        // if it does not notice by itself (the page changed in a way it did not see)
        val done = android.widget.Button(this).apply {
            text = if (pick != null) "Done: I picked $pick" else "I'm signed in: connect"
            isAllCaps = false
            setOnClickListener {
                when {
                    pick == null -> check(web.url.orEmpty(), true)
                    web.url.orEmpty().contains("watch-history") -> verify()
                    else -> {
                        // the history page names the profile it shows
                        note.text = "Checking which profile Prime has on…"
                        verifyOnLoad = true
                        web.loadUrl("$site/settings/watch-history")
                    }
                }
            }
        }
        setContentView(LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            fitsSystemWindows = true
            addView(note)
            addView(done)
            addView(web, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f))
        })
        web.loadUrl(if (service == "prime") "$site/settings/watch-history" else "$site/login")
        main.postDelayed(poll, 2_000)
    }

    /**
     * Signed in, with a profile picked: hand the session over. Checked on
     * each page, every 2 s (Netflix changes pages without loading them) and
     * on the button (asked: says what is missing).
     */
    private fun check(url: String, asked: Boolean) {
        if (sending) return
        val jar = cookieMap(CookieManager.getInstance().getCookie(site))
        val signedIn = if (service == "prime") jar.keys.any { it.startsWith("at-") && it.endsWith("-av") } else jar.containsKey("NetflixId")
        // Netflix sets profilesNewSession when a profile is picked (as the computer's Connect waits for)
        // Signed in is enough to try: MiSalaTV checks that Netflix opens a
        // profile with the session, whatever page Netflix shows next (its
        // "open the app" page included). Not yet: it tries again in 30 s.
        if (!signedIn) {
            if (asked) note.text = "Not signed in yet: sign in on the page below first."
            return
        }
        // not while the sign-in page is still up (Netflix sets NetflixId
        // before you are in), nor more than once every 30 s
        if (!asked && pick != null) return // picking a profile: wait for Done
        if (!asked && (url.contains("/login") || url.contains("/signin") || System.currentTimeMillis() < tryAgainAt)) return
        sending = true
        if (asked) note.text = "Handing the session to MiSalaTV…"
        io.execute {
            val msg = try {
                val body = JSONObject().put("cookies", JSONObject(jar as Map<*, *>))
                if (service == "prime") {
                    // Prime renews its tokens (about hourly) through Amazon's
                    // site with that site's cookies, as a browser does: without
                    // them MiSalaTV's session got signed out an hour or two later
                    val sites = JSONObject()
                    for (h in amazonHosts) {
                        val c = cookieMap(CookieManager.getInstance().getCookie("https://$h"))
                        if (c.isNotEmpty()) sites.put(h, JSONObject(c as Map<*, *>))
                    }
                    body.put("sites", sites)
                }
                if (pick != null) body.put("picked", true)
                val r = Home(this).post("/api/v1/app/$service", body)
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
                    // tried by itself: keep waiting quietly; asked: say why
                    if (asked) note.text = msg
                    tryAgainAt = System.currentTimeMillis() + 30_000
                    sending = false
                }
            }
        }
    }

    /**
     * Pick mode: Prime's own page says which profile is on (its navigation
     * data has activeProfile). Hand the session over only with the one you
     * meant to pick, so MiSalaTV reads that profile's history.
     */
    private fun verify() {
        val js = "(function(){var h=document.documentElement.innerHTML,i=h.indexOf('\"activeProfile\"');" +
            "if(i<0)return '';var m=h.substr(i,3000).match(/\"name\":\"([^\"]+)\"/);return m?m[1]:''})()"
        web.evaluateJavascript(js) { raw ->
            val on = raw.orEmpty().trim('"')
            when {
                on.equals(pick, ignoreCase = true) -> check(web.url.orEmpty(), true)
                on.isNotEmpty() -> note.text = "Prime still has $on on. Open the profile menu (top right), pick $pick, " +
                    "wait for the page to load again, then tap Done."
                else -> note.text = "Prime did not show which profile is on yet: wait for the page to load, then tap Done again."
            }
        }
    }

    override fun onDestroy() {
        main.removeCallbacks(poll)
        web.destroy()
        io.shutdown()
        super.onDestroy()
    }

    companion object {
        const val EXTRA = "service"
        const val RESULT = "result"
        const val PICK = "pick"

        fun cookieMap(header: String?): Map<String, String> =
            header.orEmpty().split(';').mapNotNull { part ->
                val i = part.indexOf('=')
                if (i <= 0) null else part.substring(0, i).trim() to part.substring(i + 1).trim()
            }.toMap()
    }
}
