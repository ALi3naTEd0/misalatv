package tv.misala.app

import android.animation.ObjectAnimator
import android.annotation.SuppressLint
import android.app.Activity
import android.content.Context
import android.graphics.Bitmap
import android.graphics.Color
import android.graphics.Rect
import android.graphics.Typeface
import android.graphics.drawable.ClipDrawable
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.LayerDrawable
import android.graphics.drawable.StateListDrawable
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.text.TextUtils
import android.view.FocusFinder
import android.view.Gravity
import android.view.KeyEvent
import android.view.View
import android.view.ViewGroup
import android.view.animation.DecelerateInterpolator
import android.widget.FrameLayout
import android.widget.HorizontalScrollView
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.ProgressBar
import android.widget.ScrollView
import android.widget.TextView
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.ExecutorService
import java.util.concurrent.Executors
import java.util.concurrent.RejectedExecutionException
import org.json.JSONObject

/**
 * What the app's screens share: a picture that fills the right of the
 * screen and melts into the dark, a header over it for the title in focus
 * (its logo, its facts, where to watch it), and rows of cards under it.
 *
 * The remote moves from row to row: the row in focus comes up under the
 * header and the others dim; in a row, the card in focus stays at the left
 * and the row slides. Each row remembers where you were.
 */
abstract class Stage : Activity() {
    protected val main = Handler(Looper.getMainLooper())
    private val work = Executors.newFixedThreadPool(4)
    private val ahead = Executors.newSingleThreadExecutor() // pictures for later
    protected lateinit var home: Home

    private lateinit var pictures: Array<ImageView>
    private var front = 0
    private var shownPicture = ""

    /** Above the header: the top bar, the search box, notices. */
    protected lateinit var above: LinearLayout
    protected lateinit var hero: LinearLayout
    private lateinit var page: ScrollView
    protected lateinit var list: LinearLayout
    protected val rows = mutableListOf<Row>()

    /** How titles look, by "kind/tmdb?season=&episode=" (the server caches TMDB too). */
    private val art = ConcurrentHashMap<String, JSONObject>()

    protected val titles: Typeface by lazy { font("fonts/SpaceGrotesk-Bold.otf", Typeface.BOLD) }
    private val displayMedium: Typeface by lazy { font("fonts/SpaceGrotesk-Medium.otf", Typeface.NORMAL) }

    private fun font(path: String, style: Int) =
        runCatching { Typeface.createFromAsset(assets, path) }.getOrNull() ?: Typeface.create("sans-serif", style)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        home = Home(this)
        pictures = Array(2) { ImageView(this).apply { scaleType = ImageView.ScaleType.CENTER_CROP; alpha = 0f } }
        val stage = FrameLayout(this).apply {
            for (p in pictures) addView(p, FrameLayout.LayoutParams(MATCH, MATCH))
            addView(View(context).apply { background = fade(GradientDrawable.Orientation.LEFT_RIGHT) }, FrameLayout.LayoutParams(dp(PICTURE_W * 62 / 100), MATCH, Gravity.START))
            addView(View(context).apply { background = fade(GradientDrawable.Orientation.BOTTOM_TOP) }, FrameLayout.LayoutParams(MATCH, dp(PICTURE_H * 58 / 100), Gravity.BOTTOM))
            // the clock stays readable over a bright sky
            addView(View(context).apply { background = fade(GradientDrawable.Orientation.TOP_BOTTOM); alpha = 0.8f }, FrameLayout.LayoutParams(MATCH, dp(90), Gravity.TOP))
        }
        above = column()
        hero = column().apply { gravity = Gravity.BOTTOM; setPadding(dp(EDGE), 0, 0, dp(14)) }
        list = column().apply { clipChildren = false; clipToPadding = false; setPadding(0, 0, 0, dp(150)) } // room for the last row to rise too
        page = Page(this).apply { addView(list) }
        setContentView(FrameLayout(this).apply {
            setBackgroundColor(BG)
            addView(stage, FrameLayout.LayoutParams(dp(PICTURE_W), dp(PICTURE_H), Gravity.TOP or Gravity.END))
            addView(column().apply {
                addView(above, LinearLayout.LayoutParams(MATCH, WRAP))
                addView(hero, LinearLayout.LayoutParams(dp(EDGE + 500), dp(236)))
                addView(page, LinearLayout.LayoutParams(MATCH, 0, 1f))
            }, FrameLayout.LayoutParams(MATCH, MATCH))
        })
    }

    override fun onDestroy() {
        super.onDestroy()
        main.removeCallbacksAndMessages(null)
        work.shutdownNow()
        ahead.shutdownNow()
    }

    /** Runs [job] off the main thread; nothing once the screen is gone. */
    protected fun bg(job: () -> Unit) = run(work, job)

    private fun run(on: ExecutorService, job: () -> Unit) {
        try {
            on.execute { runCatching(job) }
        } catch (e: RejectedExecutionException) {
            // the screen closed
        }
    }

    // ---- the remote ----

    override fun dispatchKeyEvent(event: KeyEvent): Boolean {
        if (event.action == KeyEvent.ACTION_DOWN) {
            val done = when (event.keyCode) {
                KeyEvent.KEYCODE_DPAD_DOWN -> vertical(1)
                KeyEvent.KEYCODE_DPAD_UP -> vertical(-1)
                KeyEvent.KEYCODE_DPAD_LEFT -> sideways(-1)
                KeyEvent.KEYCODE_DPAD_RIGHT -> sideways(1)
                else -> false
            }
            if (done) return true
        }
        return super.dispatchKeyEvent(event)
    }

    protected fun rowInFocus(): Row? = rows.firstOrNull { it.strip.hasFocus() }

    private fun vertical(d: Int): Boolean {
        val open = rows.filter { it.count > 0 }
        val at = open.indexOfFirst { it.strip.hasFocus() }
        if (at >= 0) {
            val next = open.getOrNull(at + d)
            if (next != null) next.focus() else if (d < 0) above.getFocusables(View.FOCUS_DOWN).lastOrNull()?.requestFocus()
            return true
        }
        val now = currentFocus ?: return open.firstOrNull()?.focus() ?: false
        val near = FocusFinder.getInstance().findNextFocus(above, now, if (d > 0) View.FOCUS_DOWN else View.FOCUS_UP)
        if (near != null && near !== now) return near.requestFocus()
        if (d > 0) open.firstOrNull()?.focus()
        return true
    }

    private fun sideways(d: Int): Boolean {
        val row = rowInFocus() ?: return false // the top bar, a text field: as usual
        row.card(row.index + d)?.requestFocus()
        return true
    }

    /** Back goes to the start of the rows first, then out. */
    protected fun backToStart(): Boolean {
        val row = rowInFocus() ?: return false
        val first = rows.first { it.count > 0 }
        if (row === first && row.index == 0) return false
        first.index = 0
        return first.focus()
    }

    /** One row: its name and its cards. */
    inner class Row(title: String) {
        val head = text(15f, Color.WHITE).apply { text = title; typeface = displayMedium; setPadding(dp(EDGE), dp(4), 0, dp(9)) }
        val strip = LinearLayout(this@Stage).apply {
            orientation = LinearLayout.HORIZONTAL
            clipChildren = false
            clipToPadding = false
            setPadding(dp(EDGE - RING), 0, dp(EDGE), 0)
        }
        private val scroll = Strip(this@Stage).apply { addView(strip) }
        val view = column().apply {
            clipChildren = false
            clipToPadding = false
            setPadding(0, 0, 0, dp(12))
            visibility = View.GONE
            addView(head)
            addView(scroll, LinearLayout.LayoutParams(MATCH, WRAP))
        }
        var index = 0
        val count get() = strip.childCount
        private var slide: ObjectAnimator? = null

        fun card(i: Int): View? = strip.getChildAt(i)
        fun focus(): Boolean = card(index.coerceIn(0, maxOf(0, count - 1)))?.requestFocus() ?: false

        fun clear() {
            strip.removeAllViews()
            view.visibility = View.GONE
        }

        /** Adds a card; [onFocus] when the remote gets to it. */
        fun add(v: View, onFocus: () -> Unit) {
            view.visibility = View.VISIBLE
            strip.addView(v)
            val was = v.onFocusChangeListener
            v.setOnFocusChangeListener { x, f ->
                was?.onFocusChange(x, f)
                if (f) {
                    index = strip.indexOfChild(x)
                    come(x)
                    onFocus()
                }
            }
        }

        /** The card to the left edge, the row to the top, the other rows dimmed. */
        private fun come(v: View) {
            val go = {
                val x = (v.left - strip.paddingLeft).coerceIn(0, maxOf(0, strip.width - scroll.width))
                slide?.cancel()
                slide = ObjectAnimator.ofInt(scroll, "scrollX", x).apply { duration = 220; interpolator = DecelerateInterpolator(); start() }
                rise(view)
            }
            if (v.isLaidOut && !v.isLayoutRequested) go() else v.post { go() }
            for (r in rows) r.view.animate().alpha(if (r === this) 1f else 0.45f).setDuration(200).start()
        }
    }

    private var rising: ObjectAnimator? = null

    private fun rise(v: View) {
        val y = v.top.coerceIn(0, maxOf(0, list.height - page.height))
        rising?.cancel()
        rising = ObjectAnimator.ofInt(page, "scrollY", y).apply { duration = 260; interpolator = DecelerateInterpolator(); start() }
    }

    protected fun show(vararg r: Row) {
        rows.clear()
        list.removeAllViews()
        rows.addAll(r)
        for (x in r) list.addView(x.view)
        page.scrollTo(0, 0)
    }

    // The rows place themselves: the system's own scrolling, which only
    // brings the card into view, is off.
    @SuppressLint("ViewConstructor")
    private class Page(c: Context) : ScrollView(c) {
        init {
            isVerticalScrollBarEnabled = false
            isVerticalFadingEdgeEnabled = true
            setFadingEdgeLength((c.resources.displayMetrics.density * 36).toInt())
            clipChildren = false
            clipToPadding = false
            isFocusable = false
            isFillViewport = true
        }
        override fun getTopFadingEdgeStrength() = 0f
        override fun computeScrollDeltaToGetChildRectOnScreen(r: Rect?) = 0
        override fun executeKeyEvent(e: KeyEvent) = false
    }

    @SuppressLint("ViewConstructor")
    private class Strip(c: Context) : HorizontalScrollView(c) {
        init {
            isHorizontalScrollBarEnabled = false
            clipChildren = false
            clipToPadding = false
            isFocusable = false
        }
        override fun computeScrollDeltaToGetChildRectOnScreen(r: Rect?) = 0
        override fun executeKeyEvent(e: KeyEvent) = false
    }

    // ---- cards ----

    /** A picture that lifts with a white ring when in focus; [under] goes below it. */
    protected fun card(w: Int, h: Int, img: ImageView, under: View? = null, over: View? = null): LinearLayout {
        val frame = FrameLayout(this).apply {
            setPadding(dp(RING), dp(RING), dp(RING), dp(RING))
            isDuplicateParentStateEnabled = true
            foreground = StateListDrawable().apply {
                addState(intArrayOf(android.R.attr.state_focused), GradientDrawable().apply { setColor(Color.TRANSPARENT); setStroke(dp(2) + 1, Color.WHITE); cornerRadius = dp(13).toFloat() })
            }
            addView(img, FrameLayout.LayoutParams(dp(w), dp(h)))
            over?.let { addView(it, FrameLayout.LayoutParams(dp(w), dp(h))) }
        }
        return column().apply {
            isFocusable = true
            isClickable = true
            isLongClickable = true
            clipChildren = false
            defaultFocusHighlightOff(this)
            layoutParams = LinearLayout.LayoutParams(WRAP, WRAP).apply { marginEnd = dp(6) }
            addView(frame, LinearLayout.LayoutParams(WRAP, WRAP))
            under?.let { addView(it, LinearLayout.LayoutParams(dp(w), WRAP).apply { marginStart = dp(RING); topMargin = dp(4) }) }
            setOnFocusChangeListener { _, f ->
                frame.animate().scaleX(if (f) 1.06f else 1f).scaleY(if (f) 1.06f else 1f).setDuration(170).start()
                under?.animate()?.translationY(if (f) dp(4).toFloat() else 0f)?.setDuration(170)?.start()
            }
        }
    }

    private fun defaultFocusHighlightOff(v: View) {
        if (android.os.Build.VERSION.SDK_INT >= 26) v.defaultFocusHighlightEnabled = false
    }

    /** A picture's place: rounded, with the title in it until (or unless) the picture comes. */
    protected fun picture(title: String, url: String, size: Float = 13f): Pair<ImageView, TextView> {
        val img = ImageView(this).apply {
            scaleType = ImageView.ScaleType.CENTER_CROP
            background = GradientDrawable().apply { setColor(CARD); cornerRadius = dp(9).toFloat() }
            clipToOutline = true
        }
        val name = text(size, DIM).apply {
            text = title
            typeface = displayMedium
            gravity = Gravity.CENTER
            maxLines = 4
            ellipsize = TextUtils.TruncateAt.END
            setPadding(dp(12), dp(12), dp(12), dp(12))
            layoutParams = FrameLayout.LayoutParams(MATCH, MATCH)
        }
        if (url.isNotEmpty()) image(url, img) { name.visibility = View.GONE }
        return img to name
    }

    protected fun image(url: String, into: ImageView, then: () -> Unit = {}) {
        into.tag = url
        val ready = Home.ready(url)
        if (ready != null) {
            into.setImageBitmap(ready)
            then()
            return
        }
        bg {
            val b = Home.poster(url) ?: return@bg
            main.post {
                if (into.tag != url) return@post
                into.setImageBitmap(b)
                into.imageAlpha = 255
                then()
            }
        }
    }

    /** How a title looks, fetched once, handed to [then] on the main thread. */
    protected fun withArt(kind: String, tmdb: Int, season: Int, episode: Int, then: (JSONObject) -> Unit) {
        if (tmdb <= 0) return
        val key = artKey(kind, tmdb, season, episode)
        art[key]?.let { then(it); return }
        bg {
            val a = fetchArt(key) ?: return@bg
            main.post { then(a) }
        }
    }

    private fun artKey(kind: String, tmdb: Int, season: Int, episode: Int) = "$kind/$tmdb?season=$season&episode=$episode"

    protected fun artReady(kind: String, tmdb: Int, season: Int, episode: Int): JSONObject? = art[artKey(kind, tmdb, season, episode)]

    private fun fetchArt(key: String): JSONObject? = art[key]
        ?: runCatching { home.obj("/api/v1/art/$key") }.getOrNull()?.also { art[key] = it }

    /** Gets a title's look and logo before the remote gets there. */
    protected fun prepare(kind: String, tmdb: Int, season: Int, episode: Int) {
        if (tmdb <= 0) return
        run(ahead) {
            fetchArt(artKey(kind, tmdb, season, episode))?.optString("logo")?.takeIf { it.isNotEmpty() }?.let { Home.poster(it) }
        }
    }

    // ---- the picture behind ----

    protected fun backdrop(url: String) {
        if (url == shownPicture) return
        shownPicture = url
        if (url.isEmpty()) {
            for (p in pictures) p.animate().alpha(0f).setDuration(300).start()
            return
        }
        bg {
            val b: Bitmap = Home.poster(url) ?: return@bg
            main.post {
                if (shownPicture != url) return@post
                pictures[front].animate().alpha(0f).setDuration(450).start()
                front = 1 - front
                pictures[front].apply { setImageBitmap(b); animate().alpha(1f).setDuration(450).start() }
            }
        }
    }

    // ---- the header ----

    /** What the header says; what is empty is left out. */
    protected data class Header(
        val title: String,
        val eyebrow: String = "", // why it is here
        val live: Boolean = false, // it plays right now
        val logo: String = "",
        val lead: String = "", // the episode
        val facts: String = "",
        val overview: String = "",
        val progress: Double = -1.0,
        val time: String = "",
        val chips: List<String> = emptyList(),
    )

    private var drawn: Header? = null
    private var drawnFor = ""
    private var drawnLogo = false

    /** The last line of the header: what OK does, the services. */
    protected lateinit var strip: LinearLayout

    /**
     * Draws the header for [key] (it fades in when the key is new) and
     * gives true when it was drawn again, so its last line has to be too.
     */
    protected fun header(key: String, h: Header): Boolean {
        val logo = if (h.logo.isEmpty()) null else Home.ready(h.logo)
        if (key == drawnFor && h == drawn && (logo != null) == drawnLogo) return false
        val fresh = key != drawnFor
        drawnFor = key
        drawn = h
        drawnLogo = logo != null
        if (h.logo.isNotEmpty() && logo == null) bg {
            Home.poster(h.logo) ?: return@bg
            main.post { if (drawnFor == key && drawn == h) { header(key, h); redrawn(key) } }
        }
        hero.removeAllViews()
        val ink = logo?.let { ink(it) }
        if (h.eyebrow.isNotEmpty()) hero.addView(LinearLayout(this).apply {
            gravity = Gravity.CENTER_VERTICAL
            if (h.live) addView(View(context).apply { background = oval(GREEN) }, LinearLayout.LayoutParams(dp(7), dp(7)).apply { marginEnd = dp(7) })
            addView(line(12.5f, if (h.live) GREEN else ACCENT, h.eyebrow).apply { typeface = MEDIUM })
        }, gap(0))
        if (logo != null && ink != Ink.USELESS) {
            val k = minOf(dp(300).toFloat() / logo.width, dp(if (h.progress >= 0) 56 else if (h.lead.isNotEmpty()) 62 else 78).toFloat() / logo.height)
            hero.addView(ImageView(this).apply {
                setImageBitmap(logo)
                scaleType = ImageView.ScaleType.FIT_START
                contentDescription = h.title
                if (ink == Ink.WHITEN) setColorFilter(Color.WHITE)
            }, LinearLayout.LayoutParams((logo.width * k).toInt(), (logo.height * k).toInt()).apply { topMargin = dp(8); bottomMargin = dp(4) })
        } else hero.addView(text(if (h.title.length > 26) 27f else 35f, Color.WHITE).apply {
            text = h.title
            typeface = titles
            letterSpacing = -0.02f
            maxLines = 2
            ellipsize = TextUtils.TruncateAt.END
            setLineSpacing(0f, 0.95f)
        }, gap(4))
        if (h.lead.isNotEmpty()) hero.addView(line(15f, Color.WHITE, h.lead).apply { typeface = MEDIUM }, gap(5))
        if (h.facts.isNotEmpty()) hero.addView(line(12.5f, DIM, h.facts), gap(4))
        if (h.overview.isNotEmpty()) hero.addView(text(13f, SOFT).apply {
            text = h.overview
            maxLines = if (h.lead.isEmpty() && h.progress < 0) 3 else 2
            ellipsize = TextUtils.TruncateAt.END
            setLineSpacing(0f, 1.18f)
        }, gap(7))
        if (h.progress >= 0) hero.addView(LinearLayout(this).apply {
            gravity = Gravity.CENTER_VERTICAL
            addView(progressBar(h.progress), LinearLayout.LayoutParams(dp(240), dp(4)).apply { marginEnd = dp(12) })
            addView(line(12.5f, SOFT, h.time))
        }, gap(10))
        strip = LinearLayout(this).apply { gravity = Gravity.CENTER_VERTICAL; minimumHeight = dp(28) }
        for (c in h.chips) strip.addView(chip(c))
        hero.addView(strip, gap(10))
        if (fresh) {
            hero.alpha = 0f
            hero.animate().alpha(1f).setDuration(220).start()
        }
        return true
    }

    /** The header was drawn again by itself (its logo came): the last line too. */
    protected open fun redrawn(key: String) {}

    private fun gap(top: Int) = LinearLayout.LayoutParams(WRAP, WRAP).apply { topMargin = dp(top) }

    private enum class Ink { FINE, WHITEN, USELESS }

    /**
     * Logos are drawn for posters: one all in black turns white here, and
     * one that is dark but not plain (a black disc, a plate) is left for
     * the title in letters.
     */
    private fun ink(b: Bitmap): Ink {
        var sum = 0L
        var drawn = 0
        var light = 0
        var all = 0
        val sx = maxOf(1, b.width / 60)
        val sy = maxOf(1, b.height / 30)
        for (y in 0 until b.height step sy) for (x in 0 until b.width step sx) {
            all++
            val p = b.getPixel(x, y)
            if (Color.alpha(p) < 128) continue
            val l = (Color.red(p) * 299 + Color.green(p) * 587 + Color.blue(p) * 114) / 1000
            sum += l
            drawn++
            if (l > 110) light++
        }
        return when {
            drawn == 0 -> Ink.USELESS
            sum / drawn >= 60 -> Ink.FINE
            light * 20 > drawn || drawn * 10 > all * 7 -> Ink.USELESS
            else -> Ink.WHITEN
        }
    }

    // ---- small pieces ----

    protected fun progressBar(p: Double) = ProgressBar(this, null, android.R.attr.progressBarStyleHorizontal).apply {
        max = 1000
        progress = (p * 1000).toInt()
        progressDrawable = LayerDrawable(arrayOf(
            GradientDrawable().apply { setColor(0x4DFFFFFF); cornerRadius = dp(2).toFloat() },
            ClipDrawable(GradientDrawable().apply { setColor(ACCENT); cornerRadius = dp(2).toFloat() }, Gravity.START, ClipDrawable.HORIZONTAL),
        )).apply {
            setId(0, android.R.id.background)
            setId(1, android.R.id.progress)
        }
    }

    /** A label of the picture or the sound: white on a thin white outline. */
    protected fun chip(t: String) = line(10f, Color.WHITE, t).apply {
        typeface = MEDIUM
        letterSpacing = 0.04f
        setPadding(dp(6), dp(3), dp(6), dp(3))
        background = GradientDrawable().apply {
            setColor(Color.TRANSPARENT)
            setStroke(dp(1), Color.WHITE)
            cornerRadius = dp(4).toFloat()
        }
        layoutParams = LinearLayout.LayoutParams(WRAP, WRAP).apply { marginEnd = dp(5) }
    }

    /** A service's logo, small and square. */
    protected fun badge(url: String, size: Int): ImageView = ImageView(this).apply {
        scaleType = ImageView.ScaleType.CENTER_CROP
        background = GradientDrawable().apply { setColor(CARD); cornerRadius = dp(size) * 0.24f }
        clipToOutline = true
        if (url.isNotEmpty()) image(url, this)
    }

    protected fun pill(resting: Int) = StateListDrawable().apply {
        addState(intArrayOf(android.R.attr.state_focused), GradientDrawable().apply { setColor(Color.WHITE); cornerRadius = dp(20).toFloat() })
        addState(intArrayOf(), GradientDrawable().apply { setColor(resting); cornerRadius = dp(20).toFloat() })
    }

    protected fun oval(color: Int) = GradientDrawable().apply { shape = GradientDrawable.OVAL; setColor(color) }

    protected fun column() = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }

    protected fun line(size: Float, color: Int, t: String) = text(size, color).apply { text = t; maxLines = 1; ellipsize = TextUtils.TruncateAt.END }

    protected fun text(size: Float, color: Int) = TextView(this).apply {
        textSize = size
        setTextColor(color)
        includeFontPadding = false
    }

    /** For text over a picture: a soft shadow keeps it readable on a bright one. */
    protected fun <T : TextView> T.shaded(): T = apply { setShadowLayer(dp(6).toFloat(), 0f, 0f, 0xCC000000.toInt()) }

    protected fun dp(v: Int) = (v * resources.displayMetrics.density).toInt()

    /** The background's color, whole at the start and gone at the end, with no visible line. */
    private fun fade(o: GradientDrawable.Orientation) = GradientDrawable(o, IntArray(12) { i ->
        val t = i / 11f
        val a = 1f - t * t * (3f - 2f * t)
        (BG and 0xFFFFFF) or ((a * 255).toInt() shl 24)
    })

    companion object {
        // the dashboard's palette (web/src/app.css)
        val BG = Color.parseColor("#0b0c0f")
        val CARD = Color.parseColor("#1c1f26")
        val DIM = Color.parseColor("#9aa0aa")
        val SOFT = Color.parseColor("#cfd3da")
        val ACCENT = Color.parseColor("#2dd4bf")
        val GREEN = Color.parseColor("#4ade80")
        val RED = Color.parseColor("#f87171")
        val AMBER = Color.parseColor("#fbbf24")
        val MEDIUM: Typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)
        const val MATCH = ViewGroup.LayoutParams.MATCH_PARENT
        const val WRAP = ViewGroup.LayoutParams.WRAP_CONTENT
        /** The TV-safe margin: everything starts at it. */
        const val EDGE = 48
        /** Between a card's picture and its ring. */
        const val RING = 5
        const val PICTURE_W = 720
        const val PICTURE_H = 405

        fun facts(a: JSONObject?, year: Int, kind: String): String {
            val parts = mutableListOf<String>()
            val y = if (year > 0) year else a?.optInt("year") ?: 0
            if (y > 0) parts += y.toString()
            val g = a?.optJSONArray("genres")
            if (g != null && g.length() > 0) parts += (0 until minOf(2, g.length())).joinToString(", ") { g.getString(it) }
            else if (a == null) parts += if (kind == "show") "Series" else "Film"
            val min = a?.optInt("runtime_min") ?: 0
            if (min > 0) parts += if (min < 60) "$min min" else "${min / 60} h" + if (min % 60 > 0) " ${min % 60} min" else ""
            val n = a?.optInt("seasons") ?: 0
            if (n > 0) parts += if (n == 1) "1 season" else "$n seasons"
            val r = a?.optDouble("rating", 0.0) ?: 0.0
            if (r > 0) parts += "★ " + String.format(java.util.Locale.US, "%.1f", r)
            return parts.joinToString("   ·   ")
        }
    }
}
