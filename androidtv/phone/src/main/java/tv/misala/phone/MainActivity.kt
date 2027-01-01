package tv.misala.phone

import android.annotation.SuppressLint
import android.app.Activity
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.view.Gravity
import android.view.View
import android.webkit.CookieManager
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Button
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import java.util.concurrent.Executors
import org.json.JSONObject
import tv.misala.app.Brand
import tv.misala.app.Home
import tv.misala.app.Inter
import tv.misala.app.Secure
import tv.misala.app.Update

/**
 * The app opens on the dashboard of the MiSalaTV it is linked to, inside
 * it: the same page as on the computer, so the phone needs no other app.
 * Linking, notification access, Netflix and Prime Video and Play on TV
 * are under Connect.
 *
 * The phone was allowed in once, with its code: with its token it asks
 * MiSalaTV for the dashboard's cookie and keeps it in its web view, so the
 * dashboard asks for no second code. Away from home, where the computer
 * does not answer, it offers misala.tv in the browser.
 */
class MainActivity : Activity() {
    private val main = Handler(Looper.getMainLooper())
    private val io = Executors.newSingleThreadExecutor()
    private val home by lazy { Home(this) }
    private val prefs by lazy { getSharedPreferences("dashboard", Context.MODE_PRIVATE) }
    private lateinit var web: WebView
    private lateinit var panel: LinearLayout
    /** The app's own bar: for its messages, and for a dashboard from before
     * it had "This phone" in its own. */
    private lateinit var bar: LinearLayout
    private var pageHasBar = false
    /** The server the web view shows, once loaded. */
    private var shown: String? = null

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(state: Bundle?) {
        super.onCreate(state)
        web = WebView(this).apply {
            setBackgroundColor(BG)
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            // the dashboard leaves out its own icon and name: the bar above has them
            settings.userAgentString = settings.userAgentString + " MiSalaTV-App"
            // the web view has no Web Share: the dashboard's Share opens the phone's share sheet here
            addJavascriptInterface(ShareBridge(), "MiSalaTVApp")
            // Backup and CSV exports: saved where you choose, through the
            // pinned connection (the system's downloader would not trust
            // MiSalaTV's own certificate)
            setDownloadListener { url, _, disposition, mime, _ -> save(url, disposition, mime) }
            // Restore and Import: the file picker
            webChromeClient = object : android.webkit.WebChromeClient() {
                override fun onShowFileChooser(view: WebView, cb: android.webkit.ValueCallback<Array<Uri>>, params: FileChooserParams): Boolean {
                    picking?.onReceiveValue(null)
                    picking = cb
                    val pick = Intent(Intent.ACTION_GET_CONTENT).addCategory(Intent.CATEGORY_OPENABLE).setType("*/*")
                    return try {
                        startActivityForResult(pick, PICK)
                        true
                    } catch (e: Exception) {
                        picking = null
                        false
                    }
                }
            }
            webViewClient = object : WebViewClient() {
                override fun shouldOverrideUrlLoading(view: WebView, req: WebResourceRequest): Boolean {
                    val base = shown ?: return false
                    if (req.url.host == Uri.parse(base).host) return false
                    // Trakt, IMDb, misala.tv…: in the browser (a link of
                    // another kind could make an app do something else)
                    if (req.url.scheme == "https" || req.url.scheme == "http") try {
                        startActivity(Intent(Intent.ACTION_VIEW, req.url))
                    } catch (e: Exception) {
                        // nothing opens it
                    }
                    return true
                }

                // MiSalaTV's own certificate, pinned when the phone linked:
                // that one only (tv.misala.app.Secure)
                override fun onReceivedSslError(view: WebView, handler: android.webkit.SslErrorHandler, err: android.net.http.SslError) {
                    val pin = Secure.cert
                    val der = android.net.http.SslCertificate.saveState(err.certificate).getByteArray("x509-certificate")
                    val ours = shown?.let { Uri.parse(it).host } == Uri.parse(err.url).host
                    if (pin != null && der != null && ours && Secure.matches(der, pin)) handler.proceed() else handler.cancel()
                }

                override fun onPageFinished(view: WebView, url: String) {
                    // the dashboard says so as it starts (ShareBridge.start)
                    main.postDelayed({ if (shown != null && !pageHasBar) bar.visibility = View.VISIBLE }, 1500)
                }

                override fun onReceivedError(view: WebView, req: WebResourceRequest, err: WebResourceError) {
                    if (req.isForMainFrame) away()
                }
            }
        }
        panel = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(24), dp(32), dp(24), dp(24))
            setBackgroundColor(BG)
            gravity = Gravity.CENTER
            visibility = View.GONE
        }
        bar = LinearLayout(this).apply {
            visibility = View.GONE
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(dp(16), dp(8), dp(12), dp(8))
            setBackgroundColor(BG)
            addView(Brand.lockup(context, text(17f, Ui.TEXT, bold = true).apply { text = Inter.name(); letterSpacing = -0.02f }, 24), LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f))
            addView(button("This phone", ghost = true, small = true) { connect() }.apply {
                (layoutParams as LinearLayout.LayoutParams).topMargin = 0 // level with the name
            })
        }
        val body = FrameLayout(this).apply {
            addView(web)
            addView(panel)
        }
        setContentView(LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setBackgroundColor(BG)
            fitsSystemWindows = true // Android 15 draws apps under the bars
            addView(bar)
            addView(body, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f))
        })

        Alerts.channels(this)
        Alerts.schedule(this)
        if (Build.VERSION.SDK_INT >= 33) requestPermissions(arrayOf("android.permission.POST_NOTIFICATIONS"), 1)
        if (state == null && !home.linked) connect() // first open: link it
    }

    override fun onResume() {
        super.onResume()
        Update.front = true
        NowWidget.update(this)
        Push.register(this)
        if (!home.linked) {
            shown = null
            web.loadUrl("about:blank")
            say("Link this phone to misala.tv to see your history here.", connectFirst = true)
        } else if (shown != home.base) {
            open()
        }
    }

    override fun onPause() {
        Update.front = false
        super.onPause()
    }

    override fun onDestroy() {
        io.shutdownNow()
        web.destroy()
        super.onDestroy()
    }

    @Deprecated("Back in the dashboard goes back a page")
    override fun onBackPressed() {
        if (panel.visibility != View.VISIBLE && web.canGoBack()) web.goBack() else @Suppress("DEPRECATION") super.onBackPressed()
    }

    private fun connect() = startActivity(Intent(this, Connect::class.java))

    /**
     * Share, from the dashboard: text to the share sheet, and the "now
     * watching" picture straight to Instagram (Story, Reel, Chats or Feed),
     * else to the share sheet. Only the linked MiSalaTV's page may call it.
     */
    inner class ShareBridge {
        /** The dashboard has "This phone" in its own bar: ours goes. */
        @android.webkit.JavascriptInterface
        fun start() {
            main.post {
                if (!ours()) return@post
                pageHasBar = true
                bar.visibility = View.GONE
            }
        }

        @android.webkit.JavascriptInterface
        fun phone() {
            main.post { if (ours()) connect() }
        }

        @android.webkit.JavascriptInterface
        fun share(text: String) {
            main.post {
                if (!ours()) return@post
                startActivity(Intent.createChooser(Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, text.take(2000)), null))
            }
        }

        @android.webkit.JavascriptInterface
        fun shareImage(png: String, text: String, toInstagram: Boolean) {
            val bytes = picture(png) ?: return
            main.post {
                if (!ours()) return@post
                val send = sending(bytes, text)
                // Instagram takes a picture in four places (Feed, Story, Reel,
                // Messages): its menu shows those, every other app left out
                val takers = packageManager.queryIntentActivities(send, 0)
                val hasIg = takers.any { it.activityInfo.packageName == "com.instagram.android" }
                val chooser = Intent.createChooser(send, if (toInstagram && hasIg) "Instagram" else null).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                if (toInstagram && hasIg) chooser.putExtra(Intent.EXTRA_EXCLUDE_COMPONENTS, takers
                    .filter { it.activityInfo.packageName != "com.instagram.android" }
                    .map { android.content.ComponentName(it.activityInfo.packageName, it.activityInfo.name) }.toTypedArray())
                val to = chooser
                try { startActivity(to) } catch (e: Exception) { /* nothing takes it */ }
            }
        }

        /** The picture straight to WhatsApp's list of chats, the words as its caption; without WhatsApp, the share sheet. */
        @android.webkit.JavascriptInterface
        fun shareWhatsApp(png: String, text: String) {
            val bytes = picture(png) ?: return
            main.post {
                if (!ours()) return@post
                val send = sending(bytes, text)
                val takers = packageManager.queryIntentActivities(send, 0).map { it.activityInfo.packageName }
                val wa = listOf("com.whatsapp", "com.whatsapp.w4b").firstOrNull { it in takers }
                try {
                    startActivity(if (wa != null) Intent(send).setPackage(wa) else Intent.createChooser(send, null).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION))
                } catch (e: Exception) { /* nothing takes it */ }
            }
        }

        private fun picture(png: String): ByteArray? {
            if (png.length > 12 shl 20) return null // over 8 MB once decoded
            val b = try { android.util.Base64.decode(png, android.util.Base64.DEFAULT) } catch (e: Exception) { return null }
            return b.takeIf { it.size <= 8 shl 20 }
        }

        /** What hands the picture over. Its name is new each time: apps keep what they once read under a name. */
        private fun sending(bytes: ByteArray, text: String): Intent {
            val dir = Shared.dir(this@MainActivity)
            // the last hour's stay: an app may still be reading one
            dir.listFiles()?.filter { it.lastModified() < System.currentTimeMillis() - 3_600_000 }?.forEach { it.delete() }
            val name = "now-watching-${System.currentTimeMillis()}.png"
            java.io.File(dir, name).writeBytes(bytes)
            val uri = Shared.uri(this@MainActivity, name)
            return Intent(Intent.ACTION_SEND).setType("image/png")
                .putExtra(Intent.EXTRA_STREAM, uri)
                .putExtra(Intent.EXTRA_TEXT, text.take(2000))
                .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                .apply { clipData = android.content.ClipData.newRawUri(null, uri) } // what the permission goes with
        }

        private fun ours(): Boolean {
            val base = shown ?: return false
            val at = web.url ?: return false
            return sameSite(at, base)
        }
    }

    /** Two addresses of one server: same scheme, host and port. */
    private fun sameSite(a: String, b: String): Boolean {
        val x = Uri.parse(a)
        val y = Uri.parse(b)
        return x.scheme == y.scheme && x.authority == y.authority
    }

    private var picking: android.webkit.ValueCallback<Array<Uri>>? = null
    private var saving: String? = null // the download waiting for a place

    /** A download from the dashboard: asks where, then saveTo fetches it. */
    private fun save(url: String, disposition: String?, mime: String?) {
        val base = shown ?: return
        if (!sameSite(url, base)) return
        saving = url
        val name = android.webkit.URLUtil.guessFileName(url, disposition, mime)
        val where = Intent(Intent.ACTION_CREATE_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE)
            .setType(mime?.takeIf { it.isNotBlank() } ?: "application/octet-stream")
            .putExtra(Intent.EXTRA_TITLE, name)
        try {
            startActivityForResult(where, SAVE)
        } catch (e: Exception) {
            saving = null
        }
    }

    private fun saveTo(url: String, to: Uri) {
        io.execute {
            val ok = try {
                val c = Secure.open(url)
                c.connectTimeout = 5000
                c.readTimeout = 60_000
                CookieManager.getInstance().getCookie(url)?.let { c.setRequestProperty("Cookie", it) }
                try {
                    if (c.responseCode != 200) throw IOException("misala.tv said ${c.responseCode}")
                    val out = contentResolver.openOutputStream(to) ?: throw IOException("cannot write there")
                    out.use { o -> c.inputStream.use { it.copyTo(o) } }
                } finally {
                    c.disconnect()
                }
                true
            } catch (e: Exception) {
                try { android.provider.DocumentsContract.deleteDocument(contentResolver, to) } catch (_: Exception) { }
                false
            }
            main.post { android.widget.Toast.makeText(this, if (ok) "Saved" else "Could not save the file", android.widget.Toast.LENGTH_SHORT).show() }
        }
    }

    @Deprecated("Activity results, without AndroidX")
    override fun onActivityResult(req: Int, code: Int, data: Intent?) {
        super.onActivityResult(req, code, data)
        when (req) {
            PICK -> {
                val got = data?.data?.takeIf { code == RESULT_OK }
                picking?.onReceiveValue(got?.let { arrayOf(it) })
                picking = null
            }
            SAVE -> {
                val url = saving
                saving = null
                val to = data?.data
                if (code == RESULT_OK && url != null && to != null) saveTo(url, to)
            }
        }
    }

    /** Loads the dashboard, with its cookie (asked for if it has none that works). */
    private fun open() {
        val base = home.base
        say("Opening misala.tv on ${home.server}…")
        io.execute {
            val ok = try {
                cookie(base)
                true
            } catch (e: Exception) {
                false
            }
            main.post {
                if (home.base != base) return@post
                if (!ok) {
                    away()
                    return@post
                }
                panel.visibility = View.GONE
                shown = base
                pageHasBar = false
                web.loadUrl("$base/")
            }
        }
    }

    /** Makes sure the web view has a cookie MiSalaTV lets in; throws if it does not answer. */
    private fun cookie(base: String) {
        val kept = prefs.getString("value", null)?.takeIf { prefs.getString("for", null) == base }
        if (kept != null && lets(base, kept)) {
            set(base, kept)
            return
        }
        val r = home.post("/api/v1/app/dashboard", JSONObject())
        val value = r.getString("value")
        prefs.edit().putString("value", value).putString("for", base)
            // an https page only (misala.tv): never another kind of link
            .putString("away", r.optString("away").takeIf { it.startsWith("https://") && Uri.parse(it).host != null }).apply()
        set(base, value)
    }

    /** Whether MiSalaTV still lets this cookie in. */
    private fun lets(base: String, value: String): Boolean {
        val c = Secure.open("$base/api/v1/remote")
        c.connectTimeout = 3000
        c.readTimeout = 10_000
        c.setRequestProperty("Cookie", "$COOKIE=$value")
        return try {
            when (c.responseCode) {
                200 -> true
                401 -> false
                else -> throw IOException("misala.tv said ${c.responseCode}")
            }
        } finally {
            c.disconnect()
        }
    }

    private fun set(base: String, value: String) {
        val cm = CookieManager.getInstance()
        cm.setCookie(base, "$COOKIE=$value; Path=/; Max-Age=315360000; HttpOnly; SameSite=Lax" + if (base.startsWith("https://")) "; Secure" else "")
        cm.flush()
    }

    /** The computer does not answer: away from home, or it is off. */
    private fun away() {
        shown = null
        say("misala.tv on ${home.server} is not answering: away from home, or the computer is off.", retry = true)
    }

    private fun say(msg: String, retry: Boolean = false, connectFirst: Boolean = false) {
        panel.removeAllViews()
        panel.visibility = View.VISIBLE
        if (retry || connectFirst) bar.visibility = View.VISIBLE
        // centred, the dashboard's empty state
        panel.addView(ImageView(this).apply { setImageResource(R.mipmap.ic_launcher) }, LinearLayout.LayoutParams(dp(64), dp(64)).apply { bottomMargin = dp(18) })
        panel.addView(text(16f, Ui.TEXT_2).apply { text = msg; gravity = Gravity.CENTER })
        if (connectFirst) {
            panel.addView(button("Link to misala.tv") { connect() })
            return
        }
        if (!retry) return
        panel.addView(button("Try again") { open() })
        val site = prefs.getString("away", null)
        if (site != null) {
            panel.addView(text(14f, GREY).apply {
                text = "Away from home, your account opens it (signed in, choose Open)."
                gravity = Gravity.CENTER
                setPadding(0, dp(28), 0, 0)
            })
            panel.addView(button("Open your account", ghost = true) {
                startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(site)))
            })
        }
    }

    private fun text(size: Float, color: Int, bold: Boolean = false): TextView = Ui.text(this, size, color, bold)

    private fun button(label: String, ghost: Boolean = false, small: Boolean = false, onClick: () -> Unit) = Ui.style(Button(this), ghost, small).apply {
        text = label
        setOnClickListener { onClick() }
        layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply {
            topMargin = dp(14)
        }
    }

    private fun dp(v: Int) = (v * resources.displayMetrics.density).toInt()

    companion object {
        private const val COOKIE = "misalatv_device"
        private const val PICK = 7 // request codes: a file for the dashboard
        private const val SAVE = 8 // where to save a download
        private val BG = Ui.BG
        private val GREY = Ui.GREY
    }
}
