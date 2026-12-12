package tv.misala.app

import android.app.Activity
import android.graphics.Bitmap
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.ClipDrawable
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.LayerDrawable
import android.graphics.drawable.StateListDrawable
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.provider.Settings
import android.text.TextUtils
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.Button
import android.widget.FrameLayout
import android.widget.HorizontalScrollView
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.ProgressBar
import android.widget.ScrollView
import android.widget.TextView
import android.widget.Toast
import java.net.Inet4Address
import java.net.NetworkInterface
import java.text.DateFormat
import java.util.Date
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.Executors
import org.json.JSONArray
import org.json.JSONObject

/**
 * MiSalaTV on the TV, in the style of the TV's own home screen: what plays
 * now as a large header over its backdrop (poster, episode, where, progress,
 * when it ends, the picture's quality), then Up next and For you as rows of
 * cards for the remote. The backdrop follows the card in focus. When nothing
 * plays, the header offers the first of Up next. Devices asking to come in,
 * and whether it works, at the top.
 */
class MainActivity : Activity() {
    private val main = Handler(Looper.getMainLooper())
    private val io = Executors.newSingleThreadExecutor()
    private val rows = Executors.newFixedThreadPool(3)
    private lateinit var home: Home
    private lateinit var backdrop: ImageView
    private val page by lazy { ScrollView(this) }
    private val status by lazy { text(12f, DIM) }
    private val dot by lazy { View(this) }
    private val warning by lazy { text(13f, AMBER).apply { visibility = View.GONE } }
    private val asks by lazy { LinearLayout(this).apply { orientation = LinearLayout.VERTICAL } }
    private val hero by lazy { LinearLayout(this).apply { orientation = LinearLayout.HORIZONTAL } }
    private val also by lazy { text(12f, DIM).apply { visibility = View.GONE } }
    private val nextRow by lazy { row() }
    private val forYouRow by lazy { row() }
    private val listRow by lazy { row() }
    private var focused: JSONObject? = null
    private val where = ConcurrentHashMap<String, JSONObject>()
    private var shownAsks = ""
    private var heroKey = ""
    private var heroBackdrop = ""
    private var upNext: JSONArray? = null
    private var nowJson: JSONObject? = null
    private var shownBackdrop = ""
    /** The wide images of each title, by "kind/tmdb/season/episode" (the server caches TMDB too). */
    private val art = ConcurrentHashMap<String, JSONObject>()
    private val refresh = object : Runnable {
        override fun run() {
            load()
            main.postDelayed(this, 5000)
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        home = Home(this)
        backdrop = ImageView(this).apply { scaleType = ImageView.ScaleType.CENTER_CROP; alpha = 0f }
        // dark to the left and the bottom, where the text is; the picture shows on the right
        val scrimSide = View(this).apply {
            background = GradientDrawable(GradientDrawable.Orientation.LEFT_RIGHT, intArrayOf(BG, (BG and 0xFFFFFF) or 0xF2000000.toInt(), (BG and 0xFFFFFF) or 0x99000000.toInt(), (BG and 0xFFFFFF) or 0x1A000000))
        }
        val scrimBottom = View(this).apply {
            background = GradientDrawable(GradientDrawable.Orientation.BOTTOM_TOP, intArrayOf(BG, (BG and 0xFFFFFF) or 0xCC000000.toInt(), BG and 0xFFFFFF))
        }
        // the header stays put, as on the TV's home: the rows scroll under it
        val top = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(35), dp(20), dp(35), 0)
        }
        top.addView(topBar().apply { setPadding(dp(INSET), 0, dp(INSET), 0) })
        top.addView(warning.apply {
            setPadding(dp(12), dp(7), dp(14), dp(7))
            background = GradientDrawable().apply { setColor((AMBER and 0xFFFFFF) or 0x24000000); setStroke(dp(1), (AMBER and 0xFFFFFF) or 0x55000000); cornerRadius = dp(10).toFloat() }
        }, LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(12); marginStart = dp(INSET); marginEnd = dp(INSET) })
        top.addView(asks.apply { setPadding(dp(INSET), 0, dp(INSET), 0) })
        hero.setPadding(dp(INSET), 0, dp(INSET), 0)
        top.addView(hero, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(176)).apply { topMargin = dp(14) })
        top.addView(also.apply { setPadding(dp(INSET), dp(4), dp(INSET), 0) })
        val col = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            clipChildren = false
            setPadding(dp(35), 0, dp(35), dp(28))
        }
        col.addView(header("Up next"))
        col.addView(scroller(nextRow))
        col.addView(header("For you"))
        col.addView(scroller(forYouRow))
        col.addView(header("My list"))
        col.addView(scroller(listRow))
        setContentView(FrameLayout(this).apply {
            setBackgroundColor(BG)
            addView(backdrop, FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(370)))
            addView(scrimSide, FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(370)))
            addView(scrimBottom, FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(370)))
            addView(LinearLayout(this@MainActivity).apply {
                orientation = LinearLayout.VERTICAL
                addView(top)
                addView(page.apply {
                    isVerticalScrollBarEnabled = false
                    isVerticalFadingEdgeEnabled = true
                    setFadingEdgeLength(dp(24))
                    clipChildren = false
                    addView(col)
                }, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f))
            })
        })
        showHero(null, null)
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

    private fun topBar() = LinearLayout(this).apply {
        orientation = LinearLayout.HORIZONTAL
        gravity = Gravity.CENTER_VERTICAL
        addView(ImageView(this@MainActivity).apply { setImageResource(applicationInfo.icon) }, LinearLayout.LayoutParams(dp(22), dp(22)).apply { marginEnd = dp(10) })
        addView(text(18f, Color.WHITE, bold = true).apply { text = "MiSalaTV"; letterSpacing = -0.01f })
        // the dashboard's Where to watch: any title, every service, every country
        addView(LinearLayout(this@MainActivity).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            isFocusable = true
            isClickable = true
            setPadding(dp(10), dp(5), dp(12), dp(5))
            background = StateListDrawable().apply {
                addState(intArrayOf(android.R.attr.state_focused), GradientDrawable().apply { setColor(Color.WHITE); cornerRadius = dp(16).toFloat() })
                addState(intArrayOf(), GradientDrawable().apply { setColor(0x22FFFFFF); cornerRadius = dp(16).toFloat() })
            }
            val icon = ImageView(this@MainActivity).apply { setImageResource(android.R.drawable.ic_menu_search) }
            val label = text(12f, Color.WHITE).apply { text = "Where to watch" }
            addView(icon, LinearLayout.LayoutParams(dp(16), dp(16)).apply { marginEnd = dp(6) })
            addView(label)
            setOnFocusChangeListener { _, f ->
                label.setTextColor(if (f) BG else Color.WHITE)
                icon.setColorFilter(if (f) BG else Color.WHITE)
            }
            icon.setColorFilter(Color.WHITE)
            setOnClickListener { startActivity(android.content.Intent(this@MainActivity, WhereActivity::class.java)) }
        }, LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply { marginStart = dp(20) })
        addView(View(this@MainActivity), LinearLayout.LayoutParams(0, 1, 1f))
        addView(LinearLayout(this@MainActivity).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(dp(10), dp(5), dp(12), dp(5))
            background = GradientDrawable().apply { setColor(0x14FFFFFF); cornerRadius = dp(14).toFloat() }
            addView(dot, LinearLayout.LayoutParams(dp(7), dp(7)).apply { marginEnd = dp(8) })
            addView(status.apply { maxLines = 1; ellipsize = TextUtils.TruncateAt.END })
        })
    }

    private fun load() {
        val allowed = Settings.Secure.getString(contentResolver, "enabled_notification_listeners")
            ?.contains(packageName) == true
        io.execute {
            val st = if (home.linked) Emitter.status else "This TV keeps its own history  ·  ${myAddress()}:7791"
            val n = runCatching { home.obj("/api/v1/now") }.getOrNull()
            val pending = if (home.linked) null else runCatching { home.obj("/api/v1/remote").optJSONArray("pending") }.getOrNull()
            main.post {
                status.text = st
                val ok = !home.linked || st.startsWith("Sending") || st.startsWith("Linked")
                dot.background = GradientDrawable().apply { shape = GradientDrawable.OVAL; setColor(if (ok) GREEN else AMBER) }
                warning.visibility = if (allowed) View.GONE else View.VISIBLE
                warning.text = "Turn on notification access to record what plays:  Settings → Apps → Special app access → Notification access"
                nowJson = n
                showHero(n, upNext)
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
        if (nextRow.childCount == 0) nextRow.addView(text(13f, DIM).apply { text = "Looking for what comes next…" })
        rows.execute { fill(nextRow, "/api/v1/upnext", upNext = true) }
        rows.execute { fill(forYouRow, "/api/v1/foryou", upNext = false) }
        rows.execute { fill(listRow, "/api/v1/watchlist", upNext = false) }
    }

    private fun fill(row: LinearLayout, path: String, upNext: Boolean) {
        val items = runCatching { home.arr(path) }.getOrNull()
        main.post {
            if (upNext) {
                this.upNext = items
                showHero(nowJson, items)
            }
            val key = items?.toString() ?: "x"
            if (row.tag != key) { // redrawn only when it changes: the focus stays put
                row.tag = key
                showCards(row, items, upNext)
            }
        }
    }

    // ---- the header: what plays, else the first of Up next ----

    private fun showHero(n: JSONObject?, next: JSONArray?) {
        if (focused != null) return // the card in focus has the header
        val sessions = n?.optJSONArray("sessions") ?: JSONArray()
        val playing = (0 until sessions.length()).map { sessions.getJSONObject(it) }.filter { titleOf(it).isNotEmpty() }
            .sortedBy { it.optBoolean("paused") } // one playing before one paused
        val s = playing.firstOrNull()
        if (s != null) {
            val item = s.optJSONArray("items")?.optJSONObject(0)
            val se = item?.optInt("season") ?: 0
            val ep = item?.optInt("episode") ?: 0
            val epLine = if (ep > 0) "S$se E$ep" + item?.optString("episode_title").orEmpty().let { if (it.isEmpty()) "" else "  ·  $it" } else ""
            val where = listOf(s.optJSONObject("app")?.optString("name").orEmpty(), s.optJSONObject("device")?.optString("name").orEmpty())
                .filter { it.isNotEmpty() }.joinToString("  ·  ")
            val progress = if (s.has("progress")) s.optDouble("progress") else -1.0
            val time = timeLine(s)
            val chips = qualityChips(s.optJSONObject("quality"))
            val label = if (s.optBoolean("paused")) "PAUSED" else "NOW PLAYING"
            val key = listOf(label, titleOf(s), epLine, where, (progress * 200).toInt(), time, chips).joinToString("|")
            if (key != heroKey) {
                heroKey = key
                drawHero(label, titleOf(s), epLine, where, progress, time, chips, item?.optString("poster").orEmpty(), null)
            }
            val tmdb = item?.optJSONObject("ids")?.optInt("tmdb") ?: 0
            if (tmdb > 0) withArt(if (ep > 0) "show" else "movie", tmdb, se, ep) { a -> heroBackdrop = a.optString("backdrop"); if (!anyCardFocused()) showBackdrop(heroBackdrop) }
            val others = playing.drop(1).map { titleOf(it) + "  ·  " + it.optJSONObject("device")?.optString("name").orEmpty() }
            also.visibility = if (others.isEmpty()) View.GONE else View.VISIBLE
            also.text = "Also playing: " + others.joinToString("   ·   ")
            return
        }
        also.visibility = View.GONE
        val u = next?.optJSONObject(0)
        if (u != null) {
            val svc = u.optJSONObject("service")
            val epLine = "S${u.optInt("season")} E${u.optInt("episode")}" + u.optString("episode_title").let { if (it.isEmpty()) "" else "  ·  $it" }
            val key = "next|" + u.toString()
            if (key != heroKey) {
                heroKey = key
                drawHero("UP NEXT", u.optString("title"), epLine, svc?.optString("name")?.let { if (it.isEmpty()) "" else "Last watched on $it" } ?: "",
                    -1.0, "", emptyList(), u.optString("poster"), u)
            }
            withArt("show", u.optInt("tmdb"), u.optInt("season"), u.optInt("episode")) { a -> heroBackdrop = a.optString("backdrop"); if (!anyCardFocused()) showBackdrop(heroBackdrop) }
            return
        }
        if (heroKey != "none") {
            heroKey = "none"
            drawHero("", "Nothing playing", "", "What plays on this TV, and on every screen of the house, shows here.", -1.0, "", emptyList(), "", null)
            heroBackdrop = ""
            showBackdrop("")
        }
    }

    /** The card in focus, in the header: what it is, and where to watch it. */
    private fun showFocused(label: String, it: JSONObject, kind: String, upNext: Boolean) {
        val sub = if (upNext) "S${it.optInt("season")} E${it.optInt("episode")}" + it.optString("episode_title").let { t -> if (t.isEmpty()) "" else "  ·  $t" }
        else listOf(if (it.optInt("year") > 0) it.optInt("year").toString() else "", if (kind == "show") "Series" else "Film")
            .filter { s -> s.isNotEmpty() }.joinToString("  ·  ")
        heroKey = "focus|" + it.optInt("tmdb")
        drawHero(label, it.optString("title"), sub, it.optString("overview"), -1.0, "", emptyList(), it.optString("poster"), null)
        val tmdb = it.optInt("tmdb")
        if (tmdb <= 0) return
        val key = "$kind/$tmdb"
        val show = { w: JSONObject -> if (focused === it) showWhere(w) }
        where[key]?.let { w -> show(w); return }
        rows.execute {
            val w = runCatching { home.obj("/api/v1/where/$kind/$tmdb") }.getOrNull() ?: return@execute
            where[key] = w
            main.post { show(w) }
        }
    }

    /**
     * Where to watch, in your country: your services first (logo and name),
     * then the other ones with it, free, and to rent or buy. With a VPN, your
     * services that have it elsewhere too.
     */
    private fun showWhere(w: JSONObject) {
        val col = (hero.getChildAt(hero.childCount - 1) as? LinearLayout) ?: return
        val region = w.optString("region")
        val vpn = w.optBoolean("vpn")
        val rows = w.optJSONArray("rows") ?: return
        data class Spot(val name: String, val logo: String, val how: String, val yours: Boolean)
        val spots = mutableListOf<Spot>()
        for (i in 0 until rows.length()) {
            val r = rows.getJSONObject(i)
            fun has(k: String) = r.optJSONArray(k)?.let { a -> (0 until a.length()).any { j -> a.getString(j) == region } } == true
            val yours = r.optBoolean("yours")
            val how = when {
                has("stream") -> ""
                has("free") -> "free"
                yours && vpn && (r.optJSONArray("stream")?.length() ?: 0) > 0 -> "VPN"
                has("buy") -> "rent"
                else -> continue
            }
            spots += Spot(r.optString("name"), r.optString("logo"), how, yours)
        }
        val sorted = spots.map { it.copy(name = it.name.replace(Regex("(?i)\\s+(with ads|standard with ads|basic with ads)$"), "").replace("Amazon Prime Video", "Prime Video").replace("Disney Plus", "Disney+")) }
            .distinctBy { it.name }
            .sortedWith(compareBy({ it.how == "rent" }, { it.how == "VPN" }, { !it.yours })).take(4)
        val strip = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(0, dp(10), 0, 0)
        }
        if (sorted.isEmpty()) strip.addView(text(12f, DIM).apply { text = "Not streaming in $region" })
        for (sp in sorted) {
            strip.addView(LinearLayout(this).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                setPadding(dp(4), dp(3), dp(10), dp(3))
                background = GradientDrawable().apply {
                    setColor(if (sp.yours) 0x33FFFFFF else 0x1AFFFFFF)
                    cornerRadius = dp(8).toFloat()
                    if (sp.yours) setStroke(dp(1), 0x66FFFFFF)
                }
                if (sp.logo.isNotEmpty()) {
                    val img = rounded(ImageView(this@MainActivity).apply { scaleType = ImageView.ScaleType.CENTER_CROP })
                    addView(img, LinearLayout.LayoutParams(dp(20), dp(20)).apply { marginEnd = dp(6) })
                    image(sp.logo, img)
                }
                addView(text(11f, if (sp.yours) Color.WHITE else DIM).apply { maxLines = 1; text = if (sp.how.isEmpty()) sp.name else "${sp.name} · ${sp.how}" })
            }, LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply { marginEnd = dp(8) })
        }
        col.addView(strip)
    }

    private fun titleOf(s: JSONObject): String {
        val item = s.optJSONArray("items")?.optJSONObject(0)
        return item?.optString("title").orEmpty().ifEmpty { s.optJSONObject("hint")?.optString("title").orEmpty() }
    }

    /** "23 min left · ends at 22:41" while it plays. */
    private fun timeLine(s: JSONObject): String {
        val ends = s.optString("ends_at").takeIf { it.isNotEmpty() } ?: return ""
        val at = parseTime(ends) ?: return ""
        val left = ((at - System.currentTimeMillis()) / 60_000).coerceAtLeast(0)
        val clock = DateFormat.getTimeInstance(DateFormat.SHORT).format(Date(at))
        return if (s.optBoolean("paused")) "$left min left" else "$left min left  ·  ends at $clock"
    }

    /** An RFC 3339 time ("2026-12-10T22:41:07.5-06:00", or "Z") in ms; java.time needs API 26. */
    private fun parseTime(t: String): Long? = runCatching {
        val plain = t.replace(Regex("\\.\\d+"), "").replace("Z", "+00:00")
        java.text.SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ssXXX", java.util.Locale.US).parse(plain)!!.time
    }.getOrNull()

    private fun qualityChips(q: JSONObject?): List<String> {
        if (q == null) return emptyList()
        return listOf(q.optString("resolution"), q.optString("codec"), q.optString("hdr"), q.optString("audio")).filter { it.isNotEmpty() }
    }

    private fun drawHero(label: String, title: String, sub: String, where: String, progress: Double, time: String,
                         chips: List<String>, poster: String, upNextItem: JSONObject?) {
        hero.removeAllViews()
        hero.gravity = Gravity.CENTER_VERTICAL
        if (poster.isNotEmpty()) {
            val img = rounded(ImageView(this).apply { scaleType = ImageView.ScaleType.CENTER_CROP })
            hero.addView(img, LinearLayout.LayoutParams(dp(100), dp(150)).apply { marginEnd = dp(24) })
            image(poster, img)
            img.elevation = dp(6).toFloat()
        }
        val col = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
        if (label.isNotEmpty()) col.addView(text(11f, ACCENT, bold = true).apply {
            text = label
            letterSpacing = 0.14f
            setPadding(dp(8), dp(2), dp(8), dp(2))
            background = GradientDrawable().apply { setColor((ACCENT and 0xFFFFFF) or 0x26000000); cornerRadius = dp(6).toFloat() }
        }, LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply { bottomMargin = dp(6) })
        col.addView(text(30f, Color.WHITE, bold = true).apply { text = title; maxLines = 1; ellipsize = TextUtils.TruncateAt.END; letterSpacing = -0.01f; setShadowLayer(12f, 0f, 2f, 0x99000000.toInt()) })
        if (sub.isNotEmpty()) col.addView(text(15f, 0xFFE6E8EC.toInt()).apply { text = sub; maxLines = 1; ellipsize = TextUtils.TruncateAt.END; setPadding(0, dp(2), 0, 0) })
        if (where.isNotEmpty()) col.addView(text(13f, DIM).apply { text = where; maxLines = 2; ellipsize = TextUtils.TruncateAt.END; setPadding(0, dp(6), 0, 0); setLineSpacing(0f, 1.15f) })
        if (progress >= 0) {
            col.addView(ProgressBar(this, null, android.R.attr.progressBarStyleHorizontal).apply {
                max = 1000
                this.progress = (progress * 1000).toInt()
                progressDrawable = bar()
            }, LinearLayout.LayoutParams(dp(320), dp(4)).apply { topMargin = dp(10) })
        }
        if (time.isNotEmpty()) col.addView(text(12f, DIM).apply { text = time; setPadding(0, dp(5), 0, 0) })
        if (chips.isNotEmpty()) {
            col.addView(LinearLayout(this).apply {
                orientation = LinearLayout.HORIZONTAL
                setPadding(0, dp(8), 0, 0)
                for (c in chips) addView(chip(c))
            })
        }
        if (upNextItem != null) {
            val (svc, link) = target(upNextItem)
            col.addView(Button(this).apply {
                text = if (link != null) "Watch on ${svc?.optString("name")}" else "Open ${svc?.optString("name") ?: "it"}"
                isAllCaps = false
                textSize = 13f
                setTextColor(BG)
                background = StateListDrawable().apply {
                    addState(intArrayOf(android.R.attr.state_focused), GradientDrawable().apply { setColor(Color.WHITE); cornerRadius = dp(18).toFloat() })
                    addState(intArrayOf(), GradientDrawable().apply { setColor(ACCENT); cornerRadius = dp(18).toFloat() })
                }
                typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)
                stateListAnimator = null
                setPadding(dp(20), 0, dp(20), 0)
                setOnClickListener { play(upNextItem, svc, link) }
            }, LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, dp(36)).apply { topMargin = dp(14) })
        }
        hero.addView(col, LinearLayout.LayoutParams(dp(520), ViewGroup.LayoutParams.WRAP_CONTENT))
    }

    // ---- devices asking to come in ----

    private fun showAsks(pending: JSONArray?) {
        asks.removeAllViews()
        // an OK pressed just as a request appears was meant for something else
        val shownAt = android.os.SystemClock.uptimeMillis()
        val meant = { android.os.SystemClock.uptimeMillis() - shownAt > 1500 }
        for (i in 0 until (pending?.length() ?: 0)) {
            val p = pending!!.getJSONObject(i)
            asks.addView(LinearLayout(this).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                setPadding(dp(16), dp(12), dp(16), dp(12))
                background = GradientDrawable().apply { setColor(CARD); setStroke(dp(1), (ACCENT and 0xFFFFFF) or 0x66000000); cornerRadius = dp(12).toFloat() }
                val typed = p.optBoolean("typed")
                addView(text(14f, Color.WHITE).apply {
                    text = if (typed) "${p.optString("name")} (${p.optString("ip")}) wants to link: type the code it shows"
                    else "${p.optString("name")} (${p.optString("ip")}) wants to open MiSalaTV · code ${p.optString("code")}"
                }, LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))
                // a device that shows its own code: you type it, so a press
                // of OK alone never lets anything in
                val field = if (typed) android.widget.EditText(this@MainActivity).apply {
                    inputType = android.text.InputType.TYPE_CLASS_NUMBER
                    filters = arrayOf(android.text.InputFilter.LengthFilter(6))
                    hint = "000000"
                    setTextColor(Color.WHITE)
                    setHintTextColor(DIM)
                    textSize = 18f
                    minEms = 4
                }.also { addView(it) } else null
                addView(button("Allow") {
                    if (!meant()) return@button
                    val code = field?.text?.toString()?.trim()
                    if (field != null && code?.length != 6) field.error = "6 digits" else answer(p.getString("id"), true, code)
                })
                addView(button("Refuse") { answer(p.getString("id"), false) })
            }, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(14) })
        }
    }

    private fun answer(id: String, allow: Boolean, code: String? = null) = io.execute {
        runCatching { home.answer(id, allow, code) }
        main.post { shownAsks = ""; load() }
    }

    // ---- the rows ----

    /** The service that opens an item, and the link to the title itself if known. */
    private fun target(it: JSONObject): Pair<JSONObject?, String?> {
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
        return svc to link
    }

    private fun play(it: JSONObject, svc: JSONObject?, link: String?) {
        if (!Home.open(this, it.optString("app").ifEmpty { null }, svc?.optString("key"), link)) {
            Toast.makeText(this, "${svc?.optString("name") ?: "That app"} is not on this TV", Toast.LENGTH_SHORT).show()
        }
    }

    private fun showCards(row: LinearLayout, items: JSONArray?, upNext: Boolean) {
        val hadFocus = row.findFocus() != null
        row.removeAllViews()
        if (items == null || items.length() == 0) {
            row.addView(text(13f, DIM).apply { text = if (items == null) "MiSalaTV is not answering" else if (upNext) "Nothing to go on with yet" else "Nothing yet" })
            return
        }
        for (i in 0 until minOf(items.length(), 12)) {
            val it = items.getJSONObject(i)
            val (svc, link) = target(it)
            val service = svc?.optString("name").orEmpty()
            val action = if (service.isEmpty()) "" else if (link != null) "Watch on $service" else "Open $service"
            val kind = if (upNext || it.optString("kind") == "show") "show" else "movie"
            val card = if (upNext) {
                val line = "S${it.optInt("season")} E${it.optInt("episode")}" + it.optString("episode_title").let { t -> if (t.isEmpty()) "" else " · $t" }
                wideCard(it.optString("title"), line, action, it.optString("poster")) { img ->
                    withArt(kind, it.optInt("tmdb"), it.optInt("season"), it.optInt("episode")) { a ->
                        a.optString("still").ifEmpty { a.optString("backdrop") }.takeIf { s -> s.isNotEmpty() }?.let { s -> image(s, img) }
                    }
                }
            } else {
                val line = it.optString("because").let { b -> if (b.isEmpty()) "" else "Because you watched $b" }
                    .ifEmpty { it.optString("new_on").let { n -> if (n.isEmpty()) "" else "New on $n" } }
                    .ifEmpty { if (it.optInt("year") > 0) it.optInt("year").toString() else "" }
                posterCard(it.optString("title"), line, action, it.optString("poster"))
            }
            val label = when (row) { nextRow -> "UP NEXT"; forYouRow -> "FOR YOU"; else -> "MY LIST" }
            card.setOnClickListener { _ -> play(it, svc, link) }
            card.setOnFocusChangeListener { v, f ->
                v.animate().scaleX(if (f) 1.06f else 1f).scaleY(if (f) 1.06f else 1f).translationZ(if (f) dp(8).toFloat() else 0f).setDuration(160).start()
                if (f) {
                    focused = it
                    showFocused(label, it, kind, upNext)
                    withArt(kind, it.optInt("tmdb"), it.optInt("season"), it.optInt("episode")) { a -> if (v.hasFocus()) showBackdrop(a.optString("backdrop")) }
                } else main.postDelayed({
                    if (!anyCardFocused()) {
                        focused = null
                        heroKey = ""
                        showHero(nowJson, this@MainActivity.upNext)
                        showBackdrop(heroBackdrop)
                    }
                }, 50)
            }
            row.addView(card)
        }
        if (hadFocus || (upNext && !anyCardFocused())) {
            row.getChildAt(0)?.requestFocus()
            if (!hadFocus) page.post { page.scrollTo(0, 0) } // the header stays in sight
        }
    }

    private fun anyCardFocused(): Boolean {
        val f = currentFocus ?: return false
        return f.parent === nextRow || f.parent === forYouRow || f.parent === listRow
    }

    /** Up next: an episode's frame, 16:9. */
    private fun wideCard(title: String, line: String, action: String, poster: String, still: (ImageView) -> Unit): View {
        val img = rounded(ImageView(this).apply { scaleType = ImageView.ScaleType.CENTER_CROP })
        if (poster.isNotEmpty()) image(poster, img) // until the still comes
        still(img)
        return cardOf(img, dp(208), dp(117), title, line, action)
    }

    /** For you: a poster, 2:3. */
    private fun posterCard(title: String, line: String, action: String, poster: String): View {
        val img = rounded(ImageView(this).apply { scaleType = ImageView.ScaleType.CENTER_CROP })
        if (poster.isNotEmpty()) image(poster, img)
        return cardOf(img, dp(104), dp(156), title, line, action)
    }

    private fun cardOf(img: ImageView, w: Int, h: Int, title: String, line: String, action: String) = LinearLayout(this).apply {
        orientation = LinearLayout.VERTICAL
        isFocusable = true
        isClickable = true
        setPadding(dp(5), dp(5), dp(5), dp(6))
        background = focusBackground()
        layoutParams = LinearLayout.LayoutParams(w + dp(10), ViewGroup.LayoutParams.WRAP_CONTENT).apply { rightMargin = dp(12) }
        addView(img, LinearLayout.LayoutParams(w, h))
        addView(text(12.5f, Color.WHITE, bold = true).apply { text = title; maxLines = 1; ellipsize = TextUtils.TruncateAt.END; setPadding(dp(3), dp(8), dp(3), 0) })
        if (line.isNotEmpty()) addView(text(11f, DIM).apply { text = line; maxLines = 1; ellipsize = TextUtils.TruncateAt.END; setPadding(dp(3), dp(1), dp(3), 0) })
        // "Watch on": opens the title itself; "Open": the app, to find it there
        if (action.isNotEmpty()) addView(text(11f, ACCENT).apply { text = action; maxLines = 1; setPadding(dp(3), dp(3), dp(3), 0) })
    }

    // ---- images ----

    /** The wide images of a title, fetched once, handed to [then] on the main thread. */
    private fun withArt(kind: String, tmdb: Int, season: Int, episode: Int, then: (JSONObject) -> Unit) {
        if (tmdb <= 0) return
        val key = "$kind/$tmdb?season=$season&episode=$episode"
        art[key]?.let { then(it); return }
        rows.execute {
            val a = runCatching { home.obj("/api/v1/art/$key") }.getOrNull() ?: return@execute
            art[key] = a
            main.post { then(a) }
        }
    }

    private fun image(url: String, into: ImageView) {
        into.tag = url
        rows.execute {
            val b = Home.poster(url) ?: return@execute
            main.post { if (into.tag == url) into.setImageBitmap(b) }
        }
    }

    private fun showBackdrop(url: String) {
        if (url == shownBackdrop) return
        shownBackdrop = url
        if (url.isEmpty()) {
            backdrop.animate().alpha(0f).setDuration(300).start()
            return
        }
        rows.execute {
            val b: Bitmap = Home.poster(url) ?: return@execute
            main.post {
                if (shownBackdrop != url) return@post
                backdrop.animate().alpha(0f).setDuration(150).withEndAction {
                    backdrop.setImageBitmap(b)
                    backdrop.animate().alpha(0.8f).setDuration(350).start()
                }.start()
            }
        }
    }

    // ---- small pieces ----

    private fun rounded(v: ImageView) = v.apply {
        background = GradientDrawable().apply { setColor(CARD); cornerRadius = dp(10).toFloat() }
        clipToOutline = true
    }

    private fun bar() = LayerDrawable(arrayOf(
        GradientDrawable().apply { setColor(0x40FFFFFF); cornerRadius = dp(3).toFloat() },
        ClipDrawable(GradientDrawable().apply { setColor(ACCENT); cornerRadius = dp(3).toFloat() }, Gravity.START, ClipDrawable.HORIZONTAL),
    )).apply {
        setId(0, android.R.id.background)
        setId(1, android.R.id.progress)
    }

    private fun chip(t: String) = text(10f, Color.WHITE, bold = true).apply {
        text = t
        letterSpacing = 0.04f
        setPadding(dp(8), dp(3), dp(8), dp(3))
        background = GradientDrawable().apply { setColor(0x1FFFFFFF); setStroke(dp(1), 0x33FFFFFF); cornerRadius = dp(6).toFloat() }
        layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply { marginEnd = dp(8) }
    }

    private fun focusBackground() = StateListDrawable().apply {
        addState(intArrayOf(android.R.attr.state_focused), GradientDrawable().apply { setColor(CARD); setStroke(dp(2), Color.WHITE); cornerRadius = dp(14).toFloat() })
        addState(intArrayOf(), GradientDrawable().apply { setColor(Color.TRANSPARENT); cornerRadius = dp(14).toFloat() })
    }

    private fun button(label: String, onClick: () -> Unit) = Button(this).apply {
        text = label
        isAllCaps = false
        textSize = 13f
        typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)
        stateListAnimator = null
        minHeight = dp(34); minimumHeight = dp(34)
        setPadding(dp(18), 0, dp(18), 0)
        val txt = android.content.res.ColorStateList(arrayOf(intArrayOf(android.R.attr.state_focused), intArrayOf()), intArrayOf(BG, Color.WHITE))
        setTextColor(txt)
        background = StateListDrawable().apply {
            addState(intArrayOf(android.R.attr.state_focused), GradientDrawable().apply { setColor(Color.WHITE); cornerRadius = dp(17).toFloat() })
            addState(intArrayOf(), GradientDrawable().apply { setColor(0x26FFFFFF); cornerRadius = dp(17).toFloat() })
        }
        layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, dp(34)).apply { marginStart = dp(10) }
        setOnClickListener { onClick() }
    }

    private fun header(t: String) = text(16f, Color.WHITE, bold = true).apply {
        text = t
        letterSpacing = 0.01f
        setPadding(dp(INSET), dp(16), 0, dp(2))
    }

    private fun row() = LinearLayout(this).apply { orientation = LinearLayout.HORIZONTAL; setPadding(dp(8), dp(10), dp(8), dp(10)); clipChildren = false; clipToPadding = false }

    private fun scroller(v: View) = HorizontalScrollView(this).apply {
        isHorizontalScrollBarEnabled = false
        clipToPadding = false
        clipChildren = false
        addView(v)
    }

    private fun text(size: Float, color: Int, bold: Boolean = false) = TextView(this).apply {
        textSize = size
        setTextColor(color)
        typeface = if (bold) Typeface.create("sans-serif", Typeface.BOLD) else Typeface.create("sans-serif", Typeface.NORMAL)
    }

    private fun dp(v: Int) = (v * resources.displayMetrics.density).toInt()

    private fun myAddress(): String = NetworkInterface.getNetworkInterfaces().toList()
        .filter { it.isUp && !it.isLoopback && !it.name.startsWith("tun") }
        .flatMap { it.inetAddresses.toList() }
        .firstOrNull { it is Inet4Address }?.hostAddress ?: "this TV"

    companion object {
        // the dashboard's palette (web/src/app.css)
        val BG = Color.parseColor("#0b0c0f")
        val CARD = Color.parseColor("#1c1f26")
        val DIM = Color.parseColor("#9aa0aa")
        val ACCENT = Color.parseColor("#2dd4bf")
        val GREEN = Color.parseColor("#4ade80")
        val AMBER = Color.parseColor("#fbbf24")
        /** Where a card's picture starts in its row (row 8 + card 5): every other part lines up with it. */
        const val INSET = 13
    }
}
