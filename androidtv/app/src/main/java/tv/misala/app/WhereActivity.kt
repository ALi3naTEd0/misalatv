package tv.misala.app

import android.app.Activity
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.StateListDrawable
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.text.Editable
import android.text.TextUtils
import android.text.TextWatcher
import android.view.Gravity
import android.view.KeyEvent
import android.view.View
import android.view.ViewGroup
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputMethodManager
import android.widget.EditText
import android.widget.HorizontalScrollView
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import java.util.Locale
import java.util.concurrent.Executors
import org.json.JSONArray
import org.json.JSONObject

/**
 * Where to watch, as on the dashboard: search any film or show (with the
 * TV's keyboard or its voice search) and see every service that has it, in
 * every country at once: with a VPN, a service you have is yours anywhere.
 * Yours first; your country first in each.
 */
class WhereActivity : Activity() {
    private val main = Handler(Looper.getMainLooper())
    private val io = Executors.newFixedThreadPool(3)
    private lateinit var home: Home
    private lateinit var box: EditText
    private val results by lazy { LinearLayout(this).apply { orientation = LinearLayout.HORIZONTAL; setPadding(dp(8), dp(10), dp(8), dp(10)); clipChildren = false; clipToPadding = false } }
    private val note by lazy { text(13f, DIM) }
    private val detail by lazy { LinearLayout(this).apply { orientation = LinearLayout.VERTICAL } }
    private var seq = 0
    private var picked = ""
    private val searchLater = Runnable { search(box.text.toString()) }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        home = Home(this)
        box = EditText(this).apply {
            hint = "A movie or show…"
            setHintTextColor(DIM)
            setTextColor(Color.WHITE)
            textSize = 16f
            isSingleLine = true
            imeOptions = EditorInfo.IME_ACTION_SEARCH
            setPadding(dp(16), 0, dp(16), 0)
            background = StateListDrawable().apply {
                addState(intArrayOf(android.R.attr.state_focused), GradientDrawable().apply { setColor(CARD); setStroke(dp(2), Color.WHITE); cornerRadius = dp(10).toFloat() })
                addState(intArrayOf(), GradientDrawable().apply { setColor(CARD); setStroke(dp(1), 0x33FFFFFF); cornerRadius = dp(10).toFloat() })
            }
            addTextChangedListener(object : TextWatcher {
                override fun beforeTextChanged(s: CharSequence?, a: Int, b: Int, c: Int) {}
                override fun onTextChanged(s: CharSequence?, a: Int, b: Int, c: Int) {}
                override fun afterTextChanged(s: Editable?) {
                    main.removeCallbacks(searchLater)
                    main.postDelayed(searchLater, 400)
                }
            })
            setOnEditorActionListener { _, action, _ ->
                if (action == EditorInfo.IME_ACTION_SEARCH) {
                    main.removeCallbacks(searchLater)
                    search(text.toString())
                    hideKeyboard()
                    results.getChildAt(0)?.requestFocus()
                    true
                } else false
            }
        }
        val col = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            clipChildren = false
            setPadding(dp(35), dp(20), dp(35), dp(32))
        }
        col.addView(text(22f, Color.WHITE, bold = true).apply { text = "Where to watch"; setPadding(dp(INSET), 0, 0, 0) })
        col.addView(text(12f, DIM).apply {
            text = "Every country at once: if it streams elsewhere, a VPN gets you there. Data from TMDB and JustWatch."
            setPadding(dp(INSET), dp(2), 0, dp(12))
        })
        col.addView(box, LinearLayout.LayoutParams(dp(520), dp(44)).apply { marginStart = dp(INSET) })
        col.addView(note.apply { setPadding(dp(INSET), dp(8), 0, 0) })
        col.addView(HorizontalScrollView(this).apply {
            isHorizontalScrollBarEnabled = false
            clipToPadding = false
            clipChildren = false
            addView(results)
        })
        col.addView(detail.apply { setPadding(dp(INSET), 0, dp(INSET), 0) })
        setContentView(ScrollView(this).apply {
            setBackgroundColor(BG)
            isVerticalScrollBarEnabled = false
            addView(col)
        })
        box.requestFocus()
    }

    private fun hideKeyboard() {
        getSystemService(InputMethodManager::class.java)?.hideSoftInputFromWindow(box.windowToken, 0)
    }

    override fun dispatchKeyEvent(event: KeyEvent): Boolean {
        // down from the box goes to the results, past the keyboard
        if (event.action == KeyEvent.ACTION_DOWN && event.keyCode == KeyEvent.KEYCODE_DPAD_DOWN && box.hasFocus() && results.childCount > 0 && results.getChildAt(0).isFocusable) {
            hideKeyboard()
            results.getChildAt(0).requestFocus()
            return true
        }
        return super.dispatchKeyEvent(event)
    }

    private fun search(q: String) {
        val my = ++seq
        val text = q.trim()
        if (text.length < 2) {
            results.removeAllViews()
            note.text = ""
            return
        }
        note.text = "Searching…"
        io.execute {
            val r = runCatching { home.arr("/api/v1/search?q=" + java.net.URLEncoder.encode(text, "UTF-8")) }
            main.post {
                if (my != seq) return@post
                results.removeAllViews()
                val list = r.getOrNull()
                note.text = when {
                    list == null -> "Could not search: ${r.exceptionOrNull()?.message}"
                    list.length() == 0 -> "Nothing found."
                    else -> ""
                }
                for (i in 0 until minOf(list?.length() ?: 0, 12)) results.addView(resultCard(list!!.getJSONObject(i)))
            }
        }
    }

    private fun kindOf(r: JSONObject) = if (r.optString("kind") == "tv" || r.optString("kind") == "show") "show" else "movie"

    private fun resultCard(r: JSONObject): View {
        val img = rounded(ImageView(this).apply { scaleType = ImageView.ScaleType.CENTER_CROP })
        r.optString("poster").takeIf { it.isNotEmpty() }?.let { image(it, img) }
        return LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            isFocusable = true
            isClickable = true
            setPadding(dp(5), dp(5), dp(5), dp(6))
            background = focusBackground()
            layoutParams = LinearLayout.LayoutParams(dp(114), ViewGroup.LayoutParams.WRAP_CONTENT).apply { rightMargin = dp(12) }
            addView(img, LinearLayout.LayoutParams(dp(104), dp(156)))
            addView(text(12f, Color.WHITE, bold = true).apply { text = r.optString("title"); maxLines = 1; ellipsize = TextUtils.TruncateAt.END; setPadding(dp(2), dp(6), dp(2), 0) })
            addView(text(11f, DIM).apply {
                text = listOf(if (r.optInt("year") > 0) r.optInt("year").toString() else "", if (kindOf(r) == "show") "Series" else "Movie").filter { it.isNotEmpty() }.joinToString(" · ")
                setPadding(dp(2), 0, dp(2), 0)
            })
            setOnClickListener { pick(r) }
            setOnFocusChangeListener { v, f -> v.animate().scaleX(if (f) 1.04f else 1f).scaleY(if (f) 1.04f else 1f).setDuration(140).start() }
        }
    }

    private fun pick(r: JSONObject) {
        val key = kindOf(r) + "/" + r.optInt("tmdb")
        picked = key
        detail.removeAllViews()
        detail.addView(LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            setPadding(0, dp(14), 0, dp(6))
            r.optString("poster").takeIf { it.isNotEmpty() }?.let {
                val img = rounded(ImageView(this@WhereActivity).apply { scaleType = ImageView.ScaleType.CENTER_CROP })
                addView(img, LinearLayout.LayoutParams(dp(80), dp(120)).apply { marginEnd = dp(18) })
                image(it, img)
            }
            addView(LinearLayout(this@WhereActivity).apply {
                orientation = LinearLayout.VERTICAL
                addView(text(22f, Color.WHITE, bold = true).apply { text = r.optString("title") + if (r.optInt("year") > 0) " (${r.optInt("year")})" else "" })
                val orig = r.optString("original_title")
                if (orig.isNotEmpty() && orig != r.optString("title")) addView(text(12f, DIM).apply { text = orig })
                if (r.optString("overview").isNotEmpty()) addView(text(13f, DIM).apply { text = r.optString("overview"); maxLines = 3; ellipsize = TextUtils.TruncateAt.END; setPadding(0, dp(6), 0, 0) })
            }, LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))
        })
        val wait = text(13f, DIM).apply { text = "Looking it up…" }
        detail.addView(wait)
        io.execute {
            val w = runCatching { home.obj("/api/v1/where/$key") }
            main.post {
                if (picked != key) return@post
                detail.removeView(wait)
                val v = w.getOrNull()
                if (v == null) detail.addView(text(13f, DIM).apply { text = "Could not look it up: ${w.exceptionOrNull()?.message}" })
                else showWhere(v)
                // straight to the services: the first one takes the focus, and the page scrolls to it
                (0 until detail.childCount).map { detail.getChildAt(it) }.firstOrNull { it.isFocusable }?.requestFocus()
            }
        }
    }

    private fun showWhere(w: JSONObject) {
        val region = w.optString("region")
        val vpn = w.optBoolean("vpn")
        val rows = w.optJSONArray("rows") ?: JSONArray()
        val all = (0 until rows.length()).map { rows.getJSONObject(it) }
        if (all.isEmpty()) {
            detail.addView(text(13f, DIM).apply { text = "No service lists it anywhere yet." })
            return
        }
        fun count(r: JSONObject, k: String) = r.optJSONArray(k)?.length() ?: 0
        val watchable = all.filter { count(it, "stream") + count(it, "free") > 0 }.sortedBy { !it.optBoolean("yours") }
        val buyOnly = all.filter { count(it, "stream") + count(it, "free") == 0 }
        if (watchable.isNotEmpty()) {
            detail.addView(section("To stream"))
            for (r in watchable) detail.addView(serviceRow(r, region, vpn))
        } else {
            detail.addView(text(13f, DIM).apply { text = "It streams nowhere: only to rent or buy."; setPadding(0, dp(10), 0, 0) })
        }
        if (buyOnly.isNotEmpty()) {
            detail.addView(section("Only to rent or buy"))
            for (r in buyOnly) detail.addView(serviceRow(r, region, vpn))
        }
    }

    private fun section(t: String) = text(15f, Color.WHITE, bold = true).apply { text = t; setPadding(0, dp(16), 0, dp(4)) }

    /** One service: its logo and name, whether it is yours, and the countries by how. */
    private fun serviceRow(r: JSONObject, region: String, vpn: Boolean): View {
        val yours = r.optBoolean("yours")
        fun list(k: String) = r.optJSONArray(k)?.let { a -> (0 until a.length()).map { a.getString(it) } } ?: emptyList()
        val here = (list("stream") + list("free")).contains(region)
        return LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            isFocusable = true // the remote scrolls through them
            setPadding(dp(12), dp(10), dp(12), dp(10))
            background = StateListDrawable().apply {
                addState(intArrayOf(android.R.attr.state_focused), GradientDrawable().apply { setColor(CARD); setStroke(dp(2), Color.WHITE); cornerRadius = dp(10).toFloat() })
                addState(intArrayOf(), GradientDrawable().apply { setColor(if (yours) 0x1AFFFFFF else Color.TRANSPARENT); cornerRadius = dp(10).toFloat() })
            }
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(6) }
            val img = rounded(ImageView(this@WhereActivity).apply { scaleType = ImageView.ScaleType.CENTER_CROP })
            addView(img, LinearLayout.LayoutParams(dp(32), dp(32)).apply { marginEnd = dp(12) })
            r.optString("logo").takeIf { it.isNotEmpty() }?.let { image(it, img) }
            addView(LinearLayout(this@WhereActivity).apply {
                orientation = LinearLayout.VERTICAL
                addView(text(14f, Color.WHITE, bold = true).apply { text = r.optString("name") })
                if (yours) addView(text(11f, if (here || vpn) GREEN else AMBER).apply {
                    text = if (here) "You have it" else if (vpn) "You have it · with a VPN" else "Yours, but not in $region"
                })
            }, LinearLayout.LayoutParams(dp(190), ViewGroup.LayoutParams.WRAP_CONTENT))
            addView(LinearLayout(this@WhereActivity).apply {
                orientation = LinearLayout.VERTICAL
                for ((k, label) in listOf("stream" to "Subscription", "free" to "Free", "buy" to "Rent or buy")) {
                    val l = list(k)
                    if (l.isNotEmpty()) addView(text(12f, DIM).apply { text = "$label (${l.size}):  " + countries(l, region); maxLines = 2; ellipsize = TextUtils.TruncateAt.END })
                }
            }, LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))
        }
    }

    /** Your country first, then the US, then the rest, by name; the first few. */
    private fun countries(l: List<String>, region: String): String {
        val sorted = l.sortedWith(compareBy({ it != region }, { it != "US" }, { name(it) }))
        val shown = sorted.take(8).joinToString(", ") { if (it == region) "${name(it)} (here)" else name(it) }
        return if (sorted.size > 8) "$shown +${sorted.size - 8}" else shown
    }

    private fun name(c: String) = Locale("", c).getDisplayCountry(Locale.ENGLISH).ifEmpty { c }

    // ---- small pieces, as on the main screen ----

    private fun image(url: String, into: ImageView) {
        into.tag = url
        io.execute {
            val b = Home.poster(url) ?: return@execute
            main.post { if (into.tag == url) into.setImageBitmap(b) }
        }
    }

    private fun rounded(v: ImageView) = v.apply {
        background = GradientDrawable().apply { setColor(CARD); cornerRadius = dp(8).toFloat() }
        clipToOutline = true
    }

    private fun focusBackground() = StateListDrawable().apply {
        addState(intArrayOf(android.R.attr.state_focused), GradientDrawable().apply { setColor(CARD); setStroke(dp(3), Color.WHITE); cornerRadius = dp(12).toFloat() })
        addState(intArrayOf(), GradientDrawable().apply { setColor(Color.TRANSPARENT); cornerRadius = dp(12).toFloat() })
    }

    private fun text(size: Float, color: Int, bold: Boolean = false) = TextView(this).apply {
        textSize = size
        setTextColor(color)
        if (bold) typeface = Typeface.DEFAULT_BOLD
        gravity = Gravity.START
    }

    private fun dp(v: Int) = (v * resources.displayMetrics.density).toInt()

    companion object {
        val BG = MainActivity.BG
        val CARD = MainActivity.CARD
        val DIM = MainActivity.DIM
        val GREEN = MainActivity.GREEN
        val AMBER = MainActivity.AMBER
        const val INSET = MainActivity.INSET
    }
}
