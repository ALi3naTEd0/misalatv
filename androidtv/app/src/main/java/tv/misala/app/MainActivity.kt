package tv.misala.app

import android.app.Activity
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.StateListDrawable
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.provider.Settings
import android.view.Gravity
import android.view.View
import android.widget.Button
import android.widget.HorizontalScrollView
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.ProgressBar
import android.widget.ScrollView
import android.widget.TextView
import android.widget.Toast
import java.net.Inet4Address
import java.net.NetworkInterface
import java.util.concurrent.Executors
import org.json.JSONArray
import org.json.JSONObject

/**
 * MiSalaTV on the TV: whether it works (and where it sends), what plays,
 * devices asking to come in, Up next and For you, each with a button that
 * opens the app where it plays. Every part is reachable with the remote.
 */
class MainActivity : Activity() {
    private val main = Handler(Looper.getMainLooper())
    private val io = Executors.newSingleThreadExecutor()
    private lateinit var home: Home
    private lateinit var root: LinearLayout
    private val status by lazy { text(20f, DIM) }
    private val now by lazy { LinearLayout(this).apply { orientation = LinearLayout.VERTICAL } }
    private val asks by lazy { LinearLayout(this).apply { orientation = LinearLayout.VERTICAL } }
    private val next by lazy { row() }
    private val forYou by lazy { row() }
    private var shownAsks = ""
    private val rows = Executors.newFixedThreadPool(2)
    private val refresh = object : Runnable {
        override fun run() {
            load()
            main.postDelayed(this, 5000)
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        home = Home(this)
        root = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(48), dp(32), dp(48), dp(32))
        }
        root.addView(text(34f, Color.WHITE, bold = true).apply { text = "MiSalaTV" })
        root.addView(status)
        root.addView(asks)
        root.addView(header("Now playing"))
        root.addView(now)
        root.addView(header("Up next"))
        root.addView(scroller(next))
        root.addView(header("For you"))
        root.addView(scroller(forYou))
        setContentView(ScrollView(this).apply {
            setBackgroundColor(BG)
            addView(root)
        })
    }

    override fun onResume() {
        super.onResume()
        rowsAt = 0
        // Android starts the reader on its own at boot and after a crash,
        // but not after "Force stop": opening the app brings it back
        if (Settings.Secure.getString(contentResolver, "enabled_notification_listeners")?.contains(packageName) == true) {
            android.service.notification.NotificationListenerService.requestRebind(
                android.content.ComponentName(this, SessionListener::class.java))
        }
        main.post(refresh)
    }

    override fun onPause() {
        super.onPause()
        main.removeCallbacks(refresh)
    }

    private var rowsAt = 0L

    private fun load() {
        val allowed = Settings.Secure.getString(contentResolver, "enabled_notification_listeners")
            ?.contains(packageName) == true
        io.execute {
            val st = when {
                !allowed -> "Allow notification access for MiSalaTV: Settings → Apps → Special app access → Notification access. It reads only what plays (app, title, position), not your notifications."
                home.linked -> Emitter.status
                else -> "This TV keeps its own history. Dashboard: http://${myAddress()}:7791 (on this network)"
            }
            val n = runCatching { home.obj("/api/v1/now") }.getOrNull()
            val pending = if (home.linked) null else runCatching { home.obj("/api/v1/remote").optJSONArray("pending") }.getOrNull()
            main.post {
                status.text = st
                showNow(n)
                if (pending.toString() != shownAsks) {
                    shownAsks = pending.toString()
                    showAsks(pending)
                }
            }
        }
        // the rows change slowly and Up next takes seconds: once a minute,
        // each on its own
        if (System.currentTimeMillis() - rowsAt < 60_000) return
        rowsAt = System.currentTimeMillis()
        rows.execute { fill(next, "/api/v1/upnext", upNext = true) }
        rows.execute { fill(forYou, "/api/v1/foryou", upNext = false) }
    }

    private fun fill(row: LinearLayout, path: String, upNext: Boolean) {
        val items = runCatching { home.arr(path) }.getOrNull()
        main.post {
            val key = items?.toString() ?: "x"
            if (row.tag != key) { // redrawn only when it changes: the focus stays put
                row.tag = key
                showCards(row, items, upNext)
            }
        }
    }

    private fun showNow(n: JSONObject?) {
        now.removeAllViews()
        val sessions = n?.optJSONArray("sessions") ?: JSONArray()
        var any = false
        for (i in 0 until sessions.length()) {
            val s = sessions.getJSONObject(i)
            val item = s.optJSONArray("items")?.optJSONObject(0)
            val hint = s.optJSONObject("hint")
            var title = item?.optString("title").orEmpty().ifEmpty { hint?.optString("title").orEmpty() }
            if (title.isEmpty()) continue
            val se = item?.optInt("season") ?: 0
            val ep = item?.optInt("episode") ?: 0
            if (ep > 0) title += "  ·  S$se E$ep"
            val app = s.optJSONObject("app")?.optString("name").orEmpty()
            val dev = s.optJSONObject("device")?.optString("name").orEmpty()
            val what = listOfNotNull(app.ifEmpty { null }, dev.ifEmpty { null },
                if (s.optBoolean("paused")) "paused" else null,
                s.optJSONObject("quality")?.optString("label")?.ifEmpty { null }).joinToString("  ·  ")
            now.addView(text(26f, Color.WHITE, bold = true).apply { text = title })
            now.addView(text(18f, DIM).apply { text = what })
            if (s.has("progress")) {
                now.addView(ProgressBar(this, null, android.R.attr.progressBarStyleHorizontal).apply {
                    max = 1000
                    progress = (s.optDouble("progress") * 1000).toInt()
                    layoutParams = LinearLayout.LayoutParams(dp(520), dp(10)).apply { topMargin = dp(6); bottomMargin = dp(16) }
                })
            }
            any = true
        }
        if (!any) now.addView(text(18f, DIM).apply { text = "Nothing playing" })
    }

    private fun showAsks(pending: JSONArray?) {
        asks.removeAllViews()
        for (i in 0 until (pending?.length() ?: 0)) {
            val p = pending!!.getJSONObject(i)
            asks.addView(LinearLayout(this).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                setPadding(0, dp(16), 0, 0)
                addView(text(20f, Color.WHITE).apply { text = "${p.optString("name")} (${p.optString("ip")}) wants to open MiSalaTV. Code ${p.optString("code")}  " })
                addView(button("Allow") { answer(p.getString("id"), true) })
                addView(button("Refuse") { answer(p.getString("id"), false) })
            })
        }
        asks.getChildAt(0)?.let { (it as LinearLayout).getChildAt(1).requestFocus() }
    }

    private fun answer(id: String, allow: Boolean) = io.execute {
        runCatching { home.answer(id, allow) }
        main.post { shownAsks = ""; load() }
    }

    private fun showCards(row: LinearLayout, items: JSONArray?, upNext: Boolean) {
        row.removeAllViews()
        if (items == null || items.length() == 0) {
            row.addView(text(18f, DIM).apply { text = if (items == null) "MiSalaTV is not answering" else "Nothing yet" })
            return
        }
        for (i in 0 until minOf(items.length(), 12)) {
            val it = items.getJSONObject(i)
            val services = it.optJSONArray("services")
            val links = it.optJSONObject("links")
            // For you: the first of your services that opens the title itself
            var svc = it.optJSONObject("service") ?: services?.optJSONObject(0)
            var link = it.optString("link").ifEmpty { null }
            if (link == null && links != null && services != null) {
                for (j in 0 until services.length()) {
                    val s = services.getJSONObject(j)
                    val l = links.optString(s.optString("key"))
                    if (l.isNotEmpty()) {
                        svc = s
                        link = l
                        break
                    }
                }
            }
            val line = if (upNext) {
                "S${it.optInt("season")} E${it.optInt("episode")}" + it.optString("episode_title").let { t -> if (t.isEmpty()) "" else " · $t" }
            } else {
                it.optString("because").let { b -> if (b.isEmpty()) "" else "Because you watched $b" }
            }
            row.addView(card(it.optString("title"), line, svc?.optString("name").orEmpty(), it.optString("poster"), link != null) {
                if (!Home.open(this, it.optString("app").ifEmpty { null }, svc?.optString("key"), link)) {
                    Toast.makeText(this, "${svc?.optString("name") ?: "That app"} is not on this TV", Toast.LENGTH_SHORT).show()
                }
            })
        }
    }

    private fun card(title: String, line: String, service: String, poster: String, exact: Boolean, onClick: () -> Unit): View {
        val img = ImageView(this).apply {
            scaleType = ImageView.ScaleType.CENTER_CROP
            setBackgroundColor(CARD)
            layoutParams = LinearLayout.LayoutParams(dp(150), dp(225))
        }
        if (poster.isNotEmpty()) rows.execute { Home.poster(poster)?.let { b -> main.post { img.setImageBitmap(b) } } }
        return LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            isFocusable = true
            isClickable = true
            setPadding(dp(8), dp(8), dp(8), dp(8))
            background = focusBackground()
            layoutParams = LinearLayout.LayoutParams(dp(166), LinearLayout.LayoutParams.WRAP_CONTENT).apply { rightMargin = dp(12) }
            addView(img)
            addView(text(16f, Color.WHITE, bold = true).apply { text = title; maxLines = 2 })
            if (line.isNotEmpty()) addView(text(14f, DIM).apply { text = line; maxLines = 2 })
            // "Watch on": opens the title itself; "Open": the app, to find it there
            if (service.isNotEmpty()) addView(text(14f, ACCENT).apply { text = if (exact) "Watch on $service" else "Open $service" })
            setOnClickListener { onClick() }
            setOnFocusChangeListener { v, f -> v.animate().scaleX(if (f) 1.06f else 1f).scaleY(if (f) 1.06f else 1f).setDuration(120).start() }
        }
    }

    private fun focusBackground() = StateListDrawable().apply {
        addState(intArrayOf(android.R.attr.state_focused), GradientDrawable().apply { setColor(CARD); setStroke(dp(3), ACCENT); cornerRadius = dp(10).toFloat() })
        addState(intArrayOf(), GradientDrawable().apply { setColor(Color.TRANSPARENT); cornerRadius = dp(10).toFloat() })
    }

    private fun button(label: String, onClick: () -> Unit) = Button(this).apply {
        text = label
        setOnClickListener { onClick() }
    }

    private fun header(t: String) = text(22f, Color.WHITE, bold = true).apply {
        text = t
        setPadding(0, dp(28), 0, dp(10))
    }

    private fun row() = LinearLayout(this).apply { orientation = LinearLayout.HORIZONTAL; setPadding(dp(4), dp(8), dp(4), dp(8)) }

    private fun scroller(v: View) = HorizontalScrollView(this).apply {
        isHorizontalScrollBarEnabled = false
        clipToPadding = false
        addView(v)
    }

    private fun text(size: Float, color: Int, bold: Boolean = false) = TextView(this).apply {
        textSize = size
        setTextColor(color)
        if (bold) typeface = Typeface.DEFAULT_BOLD
    }

    private fun dp(v: Int) = (v * resources.displayMetrics.density).toInt()

    private fun myAddress(): String = NetworkInterface.getNetworkInterfaces().toList()
        .filter { it.isUp && !it.isLoopback && !it.name.startsWith("tun") }
        .flatMap { it.inetAddresses.toList() }
        .firstOrNull { it is Inet4Address }?.hostAddress ?: "this TV"

    companion object {
        val BG = Color.parseColor("#101114")
        val CARD = Color.parseColor("#1c1e24")
        val DIM = Color.parseColor("#9aa0aa")
        val ACCENT = Color.parseColor("#7cc4ff")
    }
}
