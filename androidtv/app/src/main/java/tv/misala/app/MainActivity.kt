package tv.misala.app

import android.content.ComponentName
import android.content.Intent
import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import android.os.Bundle
import android.provider.Settings
import android.service.notification.NotificationListenerService
import android.view.Gravity
import android.view.View
import android.widget.Button
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextClock
import android.widget.TextView
import android.widget.Toast
import java.net.Inet4Address
import java.net.NetworkInterface
import java.text.DateFormat
import java.util.Date
import java.util.concurrent.ConcurrentHashMap
import org.json.JSONArray
import org.json.JSONObject

/**
 * MiSalaTV on the TV, as a TV home screen (see Stage): rows of cards for
 * the remote (what plays on every screen of the house, Up next, For you,
 * My list) and, over them, the one in focus: its logo and picture, what it
 * is about, and where to watch it. OK opens it; holding OK shows every
 * service that has it. Devices asking to come in, and what is wrong, at the
 * top, only when there is something.
 */
class MainActivity : Stage() {
    private val status by lazy { line(12f, SOFT, "").shaded() }
    private val dot by lazy { View(this) }
    private val warning by lazy { notice(WARN) }
    private val asks by lazy { column() }
    private val nowRow by lazy { Row("Playing now") }
    private val nextRow by lazy { Row("Up next") }
    private val forYouRow by lazy { Row("For you") }
    private val listRow by lazy { Row("My list") }
    private val where = ConcurrentHashMap<String, JSONObject>()
    private var shownAsks = ""
    private var answering = true
    private var moved = false // the remote was used: the focus is yours

    /** What a card stands for. */
    private class Pick(val row: Row, val key: String, var json: JSONObject) {
        val now = json.has("items") || json.has("hint")
        private val item get() = if (now) json.optJSONArray("items")?.optJSONObject(0) else json
        val tmdb get() = if (now) item?.optJSONObject("ids")?.optInt("tmdb") ?: 0 else json.optInt("tmdb")
        val season get() = item?.optInt("season") ?: 0
        val episode get() = item?.optInt("episode") ?: 0
        val kind get() = if (episode > 0 || json.optString("kind") == "show") "show" else "movie"
        val title get() = item?.optString("title").orEmpty().ifEmpty { json.optJSONObject("hint")?.optString("title").orEmpty() }
        val poster get() = item?.optString("poster").orEmpty()
        val year get() = if (episode > 0) 0 else item?.optInt("year") ?: 0
        val line: String
            get() = if (episode <= 0) "" else "S$season E$episode" + item?.optString("episode_title").orEmpty().let { if (it.isEmpty()) "" else "  ·  $it" }
    }

    private var picked: Pick? = null
    private val bars = HashMap<String, android.widget.ProgressBar>() // of Playing now, by key

    private val refresh = object : Runnable {
        override fun run() {
            load()
            main.postDelayed(this, 5000)
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        above.setPadding(dp(EDGE), dp(24), dp(EDGE), 0)
        above.addView(topBar())
        above.addView(warning.apply { visibility = View.GONE }, LinearLayout.LayoutParams(WRAP, WRAP).apply { topMargin = dp(10); bottomMargin = dp(8) })
        above.addView(asks)
        show(nowRow, nextRow, forYouRow, listRow)
        header("wait", Header("MiSalaTV", overview = "Looking for what comes next…"))
    }

    override fun onResume() {
        super.onResume()
        Update.front = true
        Update.onProblem = { update.problem?.let { Toast.makeText(this, it, Toast.LENGTH_LONG).show() } }
        rowsAt = 0
        // Android starts the reader on its own at boot and after a crash,
        // but not after "Force stop": opening the app brings it back
        if (allowed()) NotificationListenerService.requestRebind(ComponentName(this, SessionListener::class.java))
        main.post(refresh)
    }

    override fun onPause() {
        super.onPause()
        Update.front = false
        Update.onProblem = null
        main.removeCallbacks(refresh)
    }

    override fun onUserInteraction() {
        super.onUserInteraction()
        moved = true
    }

    @Deprecated("The remote's Back, without AndroidX")
    override fun onBackPressed() {
        @Suppress("DEPRECATION")
        if (!backToStart()) super.onBackPressed()
    }

    private fun allowed() = Settings.Secure.getString(contentResolver, "enabled_notification_listeners")?.contains(packageName) == true

    /** Amazon's own mark of a Fire TV, whose settings are not known to offer notification access: ADB gives it. */
    private val fireTV by lazy { packageManager.hasSystemFeature("amazon.hardware.fire_tv") }

    private fun topBar() = LinearLayout(this).apply {
        gravity = Gravity.CENTER_VERTICAL
        addView(ImageView(context).apply { setImageResource(applicationInfo.icon) }, LinearLayout.LayoutParams(dp(24), dp(24)).apply { marginEnd = dp(10) })
        addView(text(17f, INK).apply { text = Inter.name(context); typeface = titles; letterSpacing = -0.02f })
        // the dashboard's Where to watch: any title, every service, every country
        addView(LinearLayout(context).apply {
            gravity = Gravity.CENTER_VERTICAL
            isFocusable = true
            isClickable = true
            if (android.os.Build.VERSION.SDK_INT >= 26) defaultFocusHighlightEnabled = false
            setPadding(dp(12), 0, dp(15), 0)
            background = pill(FILL)
            val icon = ImageView(context).apply { setImageResource(R.drawable.ic_search) }
            val label = line(13f, INK, "Where to watch").apply { typeface = medium }
            addView(icon, LinearLayout.LayoutParams(dp(15), dp(15)).apply { marginEnd = dp(7) })
            addView(label)
            setOnFocusChangeListener { _, f ->
                label.setTextColor(if (f) ON_INK else INK)
                icon.setColorFilter(if (f) ON_INK else INK)
            }
            setOnClickListener { startActivity(Intent(context, WhereActivity::class.java)) }
        }, LinearLayout.LayoutParams(WRAP, dp(32)).apply { marginStart = dp(24) })
        addView(updateLabel.apply {
            typeface = medium
            gravity = Gravity.CENTER_VERTICAL
            isFocusable = true
            isClickable = true
            if (android.os.Build.VERSION.SDK_INT >= 26) defaultFocusHighlightEnabled = false
            setPadding(dp(15), 0, dp(15), 0)
            background = pill(FILL)
            visibility = View.GONE
            setOnFocusChangeListener { _, f -> setTextColor(if (f) ON_INK else INK) }
            setOnClickListener { updateNow() }
        }, LinearLayout.LayoutParams(WRAP, dp(32)).apply { marginStart = dp(10) })
        addView(View(context), LinearLayout.LayoutParams(0, 1, 1f))
        addView(dot, LinearLayout.LayoutParams(dp(6), dp(6)).apply { marginEnd = dp(8) })
        addView(status)
        addView(TextClock(context).apply {
            textSize = 15f
            setTextColor(INK)
            typeface = medium
            includeFontPadding = false
        }.shaded(), LinearLayout.LayoutParams(WRAP, WRAP).apply { marginStart = dp(18) })
    }

    private fun notice(color: Int) = text(13f, color).apply {
        setPadding(dp(14), dp(8), dp(14), dp(8))
        background = GradientDrawable().apply { setColor(CARD); cornerRadius = dp(8).toFloat() }
    }

    private val updateLabel by lazy { line(13f, INK, "") }
    private val update by lazy { Update(this, "androidtv") }
    private var updating = false

    /** A newer app that needs you: allow it once, or press Update. */
    private fun updateNow() {
        val v = update.latest ?: return
        if (updating) return
        if (!update.allowed) {
            Toast.makeText(this, "Turn on MiSalaTV here, then come back and press Update", Toast.LENGTH_LONG).show()
            if (!update.allow(this)) Toast.makeText(this, "This TV has no setting for it", Toast.LENGTH_LONG).show()
            return
        }
        updating = true
        updateLabel.text = "Downloading…"
        bg {
            val err = try { update.install(v); null } catch (e: Exception) { "Could not update: ${e.message}" }
            main.post {
                updating = false
                err?.let { Toast.makeText(this, it, Toast.LENGTH_LONG).show() }
            }
        }
    }

    private var rowsAt = 0L
    private var address = "this TV" // where its own dashboard opens

    private fun load() {
        val allowed = allowed()
        bg {
            val full = Emitter.status
            update.look()
            val newer = update.latest
            if (!home.linked) address = myAddress()
            val n = runCatching { home.obj("/api/v1/now") }.getOrNull()
            val pending = if (home.linked) null else runCatching { home.obj("/api/v1/remote").optJSONArray("pending") }.getOrNull()
            main.post {
                // a code to type on the computer matters more than the state
                val code = !home.linked && full.startsWith("Type ")
                val color = if (code) WARN else if (n != null) LIVE else BAD
                status.text = if (code) full else if (n != null) "Connected" else "Not connected"
                status.setTextColor(if (n != null && !code) SOFT else color)
                dot.background = oval(color)
                warning.visibility = if (allowed) View.GONE else View.VISIBLE
                warning.text = if (fireTV) "To record what plays here: turn on ADB debugging (Settings → My Fire TV → Developer options), then add this TV in MiSalaTV on your computer"
                    else "To record what plays here: Settings → Apps → Special app access → Notification access → MiSalaTV"
                answering = n != null
                updateLabel.visibility = if (newer == null) View.GONE else View.VISIBLE
                if (!updating) updateLabel.text = "Update to $newer"
                if (n != null) showNow(n)
                idle()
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
        fill(nextRow, "/api/v1/upnext")
        fill(forYouRow, "/api/v1/foryou")
        fill(listRow, "/api/v1/watchlist")
    }

    // ---- the rows ----

    private fun fill(row: Row, path: String) = bg {
        val items = runCatching { home.arr(path) }.getOrNull() ?: return@bg
        main.post {
            val key = items.toString()
            if (row.view.tag == key) return@post // drawn again only when it changes: the focus stays put
            row.view.tag = key
            val picks = (0 until minOf(items.length(), 16)).map { items.getJSONObject(it) }
                .map { Pick(row, listOf(it.optString("kind"), it.optInt("tmdb"), it.optInt("season"), it.optInt("episode")).joinToString("/"), it) }
            draw(row, picks)
            idle()
        }
    }

    private fun showNow(n: JSONObject) {
        val sessions = n.optJSONArray("sessions") ?: JSONArray()
        val picks = (0 until sessions.length()).map { sessions.getJSONObject(it) }
            .sortedBy { it.optBoolean("paused") } // one playing before one paused
            .map { s -> Pick(nowRow, "", s).let { Pick(nowRow, listOf("now", s.optJSONObject("device")?.optInt("id"), it.title, it.line).joinToString("/"), s) } }
            .filter { it.title.isNotEmpty() }
        val keys = picks.joinToString("|") { it.key }
        if (nowRow.view.tag != keys) {
            nowRow.view.tag = keys
            bars.clear()
            draw(nowRow, picks)
        }
        for (p in picks) {
            bars[p.key]?.let { it.progress = (p.json.optDouble("progress", 0.0) * 1000).toInt() }
            (nowPicks[p.key] ?: continue).json = p.json
        }
        picked?.takeIf { it.row === nowRow }?.let { about(it) }
    }

    private val nowPicks = HashMap<String, Pick>()

    private fun draw(row: Row, picks: List<Pick>) {
        val had = row.strip.hasFocus()
        val was = if (had) picked?.key else null
        row.clear()
        if (row === nowRow) nowPicks.clear()
        for (p in picks) {
            if (row === nowRow) nowPicks[p.key] = p
            val v = if (row === nowRow || row === nextRow) wide(p) else poster(p)
            v.setOnClickListener { play(p) }
            v.setOnLongClickListener { everywhere(p); true }
            row.add(v) { pick(p) }
        }
        for (p in picks.take(8)) prepare(p.kind, p.tmdb, p.season, p.episode)
        when {
            had && row.count > 0 -> {
                row.index = maxOf(0, picks.indexOfFirst { it.key == was })
                row.focus()
            }
            had -> rows.firstOrNull { it.count > 0 }?.focus()
            // until you use the remote, the first card has the focus
            !moved && row === rows.firstOrNull { it.count > 0 } -> { row.index = 0; row.focus() }
        }
    }

    /** An episode's frame, 16:9, its name under it. */
    private fun wide(p: Pick): View {
        val (img, name) = picture(p.title, "", 15f)
        val over = FrameLayout(this).apply { addView(name) }
        val hide = { name.visibility = View.GONE }
        val fallback = { if (p.poster.isNotEmpty()) image(p.poster, img) { hide() } }
        if (p.tmdb > 0) withArt(p.kind, p.tmdb, p.season, p.episode) { a ->
            val u = a.optString("still").ifEmpty { a.optString("backdrop").replace("/w1280/", "/w780/") }
            if (u.isEmpty()) fallback() else image(u, img) { hide() }
        } else fallback()
        if (p.now && p.json.has("progress")) over.addView(progressBar(p.json.optDouble("progress")).also { bars[p.key] = it },
            FrameLayout.LayoutParams(MATCH, dp(3), Gravity.BOTTOM).apply { setMargins(dp(10), 0, dp(10), dp(10)) })
        val under = column().apply {
            addView(line(13f, INK, p.title).apply { typeface = medium })
            val sub = p.line.ifEmpty { if (p.now) p.json.optJSONObject("device")?.optString("name").orEmpty() else "" }
            if (sub.isNotEmpty()) addView(line(11.5f, DIM, sub).apply { setPadding(0, dp(3), 0, 0) })
        }
        return card(WIDE_W, WIDE_H, img, under, over)
    }

    /** A film or a show: its poster, which already says its name. */
    private fun poster(p: Pick): View {
        val (img, name) = picture(p.title, p.poster)
        val over = FrameLayout(this).apply {
            addView(name)
            if (p.json.optString("new_on").isNotEmpty()) addView(line(10f, ON_INK, "New").apply {
                typeface = titles
                setPadding(dp(6), dp(3), dp(6), dp(3))
                background = GradientDrawable().apply { setColor(INK); cornerRadius = dp(4).toFloat() }
            }, FrameLayout.LayoutParams(WRAP, WRAP).apply { setMargins(dp(7), dp(7), 0, 0) })
        }
        return card(POSTER_W, POSTER_H, img, null, over).apply { contentDescription = p.title }
    }

    // ---- the header: the card in focus ----

    private val settle = Runnable { picked?.let { about(it, look = true) } }

    /** The remote got to a card: the header follows once it stops. */
    private fun pick(p: Pick) {
        picked = p
        main.removeCallbacks(settle)
        main.postDelayed(settle, 130)
    }

    private fun about(p: Pick, look: Boolean = false) {
        if (picked !== p) return
        val a = artReady(p.kind, p.tmdb, p.season, p.episode)
        val j = p.json
        val paused = j.optBoolean("paused")
        val device = j.optJSONObject("device")?.optString("name").orEmpty()
        val app = j.optJSONObject("app")?.optString("name").orEmpty()
        val eyebrow = when {
            p.now -> (if (paused) "Paused on " else "Now on ") + app.ifEmpty { device }
            p.row === nextRow -> listOf(ago(j.optString("last_at")), j.optJSONObject("service")?.optString("name").orEmpty()).filter { it.isNotEmpty() }.joinToString("  ·  ")
            j.optString("new_on").isNotEmpty() -> "New on ${j.optString("new_on")}"
            j.optString("because").isNotEmpty() -> "Because you watched ${j.optString("because")}"
            else -> ""
        }
        val h = Header(
            title = p.title,
            eyebrow = eyebrow,
            aside = if (p.now && app.isNotEmpty() && device != app) device else "",
            now = p.now,
            live = p.now && !paused,
            logo = a?.optString("logo").orEmpty(),
            lead = p.line,
            facts = if (p.now) "" else facts(a, p.year, p.kind), // the time left says more
            overview = a?.optString("overview").orEmpty().ifEmpty { j.optString("overview") },
            progress = if (p.now && j.has("progress")) j.optDouble("progress") else -1.0,
            time = if (p.now) timeLine(j) else "",
            quality = if (p.now) Home.badges(j.optJSONObject("quality")).joinToString("  ·  ") else "",
        )
        if (header(p.key, h)) last(p)
        if (a == null) {
            if (look) {
                backdrop("")
                withArt(p.kind, p.tmdb, p.season, p.episode) { about(p, look = true) }
            }
        } else backdrop(a.optString("backdrop"))
    }

    override fun redrawn(key: String) {
        picked?.takeIf { it.key == key }?.let { last(it) }
    }

    /** The header's last line: what OK does, and the other services that have it. */
    private fun last(p: Pick) {
        if (p.now) return // its quality is there
        val into = strip
        val (svc, link) = target(p.json)
        val name = svc?.optString("name").orEmpty()
        into.addView(LinearLayout(this).apply {
            gravity = Gravity.CENTER_VERTICAL
            setPadding(dp(10), 0, dp(13), 0)
            background = GradientDrawable().apply { setColor(FILL); cornerRadius = dp(14).toFloat() }
            addView(ImageView(context).apply { setImageResource(R.drawable.ic_play) }, LinearLayout.LayoutParams(dp(14), dp(14)).apply { marginEnd = dp(5) })
            addView(line(12.5f, INK, if (name.isEmpty()) "Where to watch" else if (link != null) "Watch on $name" else "Open $name").apply { typeface = medium })
        }, LinearLayout.LayoutParams(WRAP, dp(28)).apply { marginEnd = dp(14) })
        if (p.tmdb <= 0) return
        val key = "${p.kind}/${p.tmdb}"
        val show = { w: JSONObject -> if (picked === p && strip === into) services(into, w, name) }
        where[key]?.let { show(it); return }
        bg {
            val w = runCatching { home.obj("/api/v1/where/$key") }.getOrNull() ?: return@bg
            where[key] = w
            main.post { show(w) }
        }
    }

    private fun services(into: LinearLayout, w: JSONObject, opens: String) {
        val spots = Service.of(w).filter { it.group != Service.BUY && it.name != opens && !it.resold && (it.here || it.group == Service.YOURS) }
            .sortedBy { it.group }.take(6)
        if (spots.isNotEmpty()) {
            into.addView(line(12f, SOFT, if (opens.isEmpty()) "On" else "Also on").apply { setPadding(0, 0, dp(8), 0) })
            for (s in spots) into.addView(badge(s.logo, 24).apply { contentDescription = s.name }, LinearLayout.LayoutParams(dp(24), dp(24)).apply { marginEnd = dp(6) })
        }
    }

    /** Nothing in focus and nothing to show: say why. */
    private fun idle() {
        if (rows.any { it.count > 0 }) {
            if (picked == null && !moved) rows.first { it.count > 0 }.focus()
            return
        }
        if (nextRow.view.tag == null && answering) return // still looking
        picked = null
        backdrop("")
        if (answering) header("none", Header("Nothing here yet", overview = "What plays on this TV shows here: the next episode, what to watch, and your list."
            + if (home.linked) "" else " To set it up, open http://${address}:7791 on a phone or computer at home."))
        // its own MiSalaTV runs with the notification reader
        else if (!home.linked && !allowed()) header("access", Header("One step left", overview = (if (fireTV) "MiSalaTV on your computer gives this TV notification access, as it says above. " else "Give MiSalaTV notification access in this TV's settings, as it says above. ") + "It reads only what the players say is playing, and no notifications."))
        else header("off", Header("MiSalaTV is not answering", overview = if (home.linked) "The computer (${home.server}) is off or not on this network. This TV keeps what plays and sends it when it is back." else "It is starting. This takes a few seconds."))
    }

    /** "Watched yesterday", from an RFC 3339 time. */
    private fun ago(t: String): String {
        val at = parseTime(t) ?: return ""
        val day = { ms: Long -> (ms + java.util.TimeZone.getDefault().getOffset(ms)) / 86_400_000 }
        return when (val d = day(System.currentTimeMillis()) - day(at)) {
            0L -> "Watched today"
            1L -> "Watched yesterday"
            in 2..13 -> "Watched $d days ago"
            else -> "Watched on " + DateFormat.getDateInstance(DateFormat.MEDIUM, java.util.Locale.US).format(Date(at))
        }
    }

    /** "23 min left · ends at 22:41" while it plays. */
    private fun timeLine(s: JSONObject): String {
        val at = parseTime(s.optString("ends_at")) ?: return ""
        val left = ((at - System.currentTimeMillis()) / 60_000).coerceAtLeast(0)
        val clock = DateFormat.getTimeInstance(DateFormat.SHORT).format(Date(at))
        return if (s.optBoolean("paused")) "$left min left" else "$left min left  ·  ends at $clock"
    }

    /** An RFC 3339 time ("2026-12-10T22:41:07.5-06:00", or "Z") in ms; java.time needs API 26. */
    private fun parseTime(t: String): Long? = runCatching {
        val plain = t.replace(Regex("\\.\\d+"), "").replace("Z", "+00:00")
        java.text.SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ssXXX", java.util.Locale.US).parse(plain)!!.time
    }.getOrNull()

    // ---- opening things ----

    /** The service that opens an item, and the link to the title itself if known. */
    private fun target(it: JSONObject): Pair<JSONObject?, String?> {
        val services = it.optJSONArray("services")
        val links = it.optJSONObject("links")
        // For you: the first of your services that opens the title itself
        // (New on Netflix: Netflix before the rest)
        val newOn = it.optString("new_on")
        val fresh = (0 until (services?.length() ?: 0)).map { i -> services!!.getJSONObject(i) }
            .firstOrNull { s -> newOn.isNotEmpty() && s.optString("name") == newOn }
        var svc = it.optJSONObject("service") ?: fresh ?: services?.optJSONObject(0)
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

    private fun play(p: Pick) {
        if (p.now) {
            val app = p.json.optJSONObject("app")
            val id = app?.optString("id")
            if (!Home.open(this, id, id)) toast("${app?.optString("name") ?: "That app"} is not on this TV")
            return
        }
        val (svc, link) = target(p.json)
        if (svc == null) return everywhere(p) // none of your services has it
        if (!Home.open(this, p.json.optString("app").ifEmpty { null }, svc.optString("key"), link)) toast("${svc.optString("name")} is not on this TV")
    }

    /** Every service that has it, in every country. */
    private fun everywhere(p: Pick) {
        if (p.tmdb <= 0) return
        startActivity(Intent(this, WhereActivity::class.java).putExtra(WhereActivity.TITLE, JSONObject()
            .put("kind", p.kind).put("tmdb", p.tmdb).put("title", p.title).put("year", p.year).put("poster", p.poster).put("overview", p.json.optString("overview")).toString()))
    }

    private fun toast(t: String) = Toast.makeText(this, t, Toast.LENGTH_SHORT).show()

    // ---- devices asking to come in ----

    private fun showAsks(pending: JSONArray?) {
        val had = asks.hasFocus()
        asks.removeAllViews()
        // an OK pressed just as a request appears was meant for something else
        val shownAt = android.os.SystemClock.uptimeMillis()
        val meant = { android.os.SystemClock.uptimeMillis() - shownAt > 1500 }
        for (i in 0 until (pending?.length() ?: 0)) {
            val p = pending!!.getJSONObject(i)
            asks.addView(LinearLayout(this).apply {
                gravity = Gravity.CENTER_VERTICAL
                setPadding(dp(18), dp(10), dp(12), dp(10))
                background = GradientDrawable().apply { setColor(CARD); cornerRadius = dp(14).toFloat() }
                val typed = p.optBoolean("typed")
                addView(column().apply {
                    addView(line(14f, INK, p.optString("name") + if (typed) " wants to link" else " wants to open MiSalaTV").apply { typeface = medium })
                    addView(line(12f, DIM, if (typed) "Type the code it shows  ·  ${p.optString("ip")}" else "It should show the code ${p.optString("code")}  ·  ${p.optString("ip")}").apply { setPadding(0, dp(3), 0, 0) })
                }, LinearLayout.LayoutParams(0, WRAP, 1f))
                // a device that shows its own code: you type it, so a press
                // of OK alone never lets anything in
                val field = if (typed) EditText(context).apply {
                    inputType = android.text.InputType.TYPE_CLASS_NUMBER
                    filters = arrayOf(android.text.InputFilter.LengthFilter(6))
                    hint = "000000"
                    setTextColor(INK)
                    typeface = medium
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
            }, LinearLayout.LayoutParams(MATCH, WRAP).apply { topMargin = dp(12) })
        }
        if (had) (asks.getFocusables(View.FOCUS_DOWN).firstOrNull() ?: rows.firstOrNull { it.count > 0 }?.card(0))?.requestFocus()
    }

    private fun button(label: String, onClick: () -> Unit) = Button(this).apply {
        text = label
        isAllCaps = false
        textSize = 13f
        typeface = medium
        stateListAnimator = null
        minHeight = 0
        minimumHeight = 0
        setPadding(dp(18), 0, dp(18), 0)
        setTextColor(android.content.res.ColorStateList(arrayOf(intArrayOf(android.R.attr.state_focused), intArrayOf()), intArrayOf(ON_INK, INK)))
        background = pill(FILL)
        layoutParams = LinearLayout.LayoutParams(WRAP, dp(34)).apply { marginStart = dp(10) }
        setOnClickListener { onClick() }
    }

    private fun answer(id: String, allow: Boolean, code: String? = null) = bg {
        runCatching { home.answer(id, allow, code) }
        main.post { shownAsks = ""; load() }
    }

    private fun myAddress(): String = NetworkInterface.getNetworkInterfaces().toList()
        .filter { it.isUp && !it.isLoopback && !it.name.startsWith("tun") }
        .flatMap { it.inetAddresses.toList() }
        .firstOrNull { it is Inet4Address }?.hostAddress ?: "this TV"

    private companion object {
        const val WIDE_W = 216
        const val WIDE_H = 122
        const val POSTER_W = 112
        const val POSTER_H = 168
    }
}
