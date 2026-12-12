package tv.misala.app

import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.StateListDrawable
import android.os.Bundle
import android.text.Editable
import android.text.TextWatcher
import android.view.Gravity
import android.view.KeyEvent
import android.view.View
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputMethodManager
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import android.widget.Toast
import java.util.Locale
import org.json.JSONObject

/**
 * Where to watch, as on the dashboard: search any film or show (with the
 * TV's keyboard or its voice search), then see every service that has it,
 * in every country at once: with a VPN, a service you have is yours
 * anywhere. Yours first; the one in focus says in which countries.
 */
class WhereActivity : Stage() {
    private lateinit var box: EditText
    private val note by lazy { line(13f, DIM, HINT) }
    private val results by lazy { Row("") }
    private val groups by lazy { listOf(Row("On your services"), Row("Streaming"), Row("Free"), Row("Rent or buy")) }
    private var seq = 0
    private var picked: JSONObject? = null
    private var direct = false // opened on a title: Back leaves
    private val searchLater = Runnable { search(box.text.toString()) }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        box = EditText(this).apply {
            hint = "A movie or show…"
            setHintTextColor(DIM)
            setTextColor(Color.WHITE)
            textSize = 17f
            isSingleLine = true
            imeOptions = EditorInfo.IME_ACTION_SEARCH
            setPadding(dp(46), 0, dp(20), 0)
            background = StateListDrawable().apply {
                addState(intArrayOf(android.R.attr.state_focused), GradientDrawable().apply { setColor(CARD); setStroke(dp(2) + 1, Color.WHITE); cornerRadius = dp(24).toFloat() })
                addState(intArrayOf(), GradientDrawable().apply { setColor(CARD); cornerRadius = dp(24).toFloat() })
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
                    results.focus()
                    true
                } else false
            }
        }
        results.head.visibility = View.GONE
        results.view.setPadding(0, dp(10), 0, dp(12)) // room for the ring
        above.addView(text(26f, Color.WHITE).apply { text = "Where to watch"; typeface = titles; letterSpacing = -0.02f })
        above.addView(FrameLayout(this).apply {
            addView(box, FrameLayout.LayoutParams(MATCH, MATCH))
            addView(ImageView(context).apply { setImageResource(R.drawable.ic_search); setColorFilter(DIM) }, FrameLayout.LayoutParams(dp(18), dp(18), Gravity.CENTER_VERTICAL).apply { marginStart = dp(18) })
        }, LinearLayout.LayoutParams(dp(480), dp(46)).apply { topMargin = dp(12) })
        above.addView(note, LinearLayout.LayoutParams(WRAP, WRAP).apply { topMargin = dp(10); bottomMargin = dp(4) })
        above.setPadding(dp(EDGE), dp(24), dp(EDGE), 0)
        val asked = intent.getStringExtra(TITLE)?.let { runCatching { JSONObject(it) }.getOrNull() }
        if (asked != null) {
            direct = true
            open(asked)
        } else searching()
    }

    /** The search page: the box and what it finds. */
    private fun searching() {
        picked = null
        backdrop("")
        hero.visibility = View.GONE
        above.visibility = View.VISIBLE
        show(results)
        if (!results.focus()) box.requestFocus()
    }

    @Deprecated("The remote's Back, without AndroidX")
    override fun onBackPressed() {
        @Suppress("DEPRECATION")
        if (picked != null && !direct) searching() else super.onBackPressed()
    }

    private fun hideKeyboard() {
        getSystemService(InputMethodManager::class.java)?.hideSoftInputFromWindow(box.windowToken, 0)
    }

    override fun dispatchKeyEvent(event: KeyEvent): Boolean {
        // down from the box goes to the results, past the keyboard
        if (event.action == KeyEvent.ACTION_DOWN && event.keyCode == KeyEvent.KEYCODE_DPAD_DOWN && box.hasFocus()) hideKeyboard()
        return super.dispatchKeyEvent(event)
    }

    private fun search(q: String) {
        val my = ++seq
        val text = q.trim()
        if (text.length < 2) {
            results.clear()
            note.text = HINT
            return
        }
        bg {
            val r = runCatching { home.arr("/api/v1/search?q=" + java.net.URLEncoder.encode(text, "UTF-8")) }
            main.post {
                if (my != seq) return@post
                val found = r.getOrNull()
                note.text = when {
                    found == null -> "Could not search: ${r.exceptionOrNull()?.message}"
                    found.length() == 0 -> "Nothing found for “$text”"
                    else -> HINT
                }
                results.clear()
                results.index = 0
                for (i in 0 until minOf(found?.length() ?: 0, 12)) {
                    val t = found!!.getJSONObject(i)
                    results.add(result(t)) {}
                }
            }
        }
    }

    private fun kindOf(r: JSONObject) = if (r.optString("kind") == "tv" || r.optString("kind") == "show") "show" else "movie"

    private fun result(r: JSONObject): View {
        val (img, name) = picture(r.optString("title"), r.optString("poster"))
        val under = column().apply {
            addView(line(12.5f, Color.WHITE, r.optString("title")).apply { typeface = MEDIUM })
            addView(line(11.5f, DIM, listOf(if (r.optInt("year") > 0) r.optInt("year").toString() else "", if (kindOf(r) == "show") "Series" else "Film")
                .filter { it.isNotEmpty() }.joinToString("  ·  ")).apply { setPadding(0, dp(3), 0, 0) })
        }
        return card(108, 162, img, under, name).apply { setOnClickListener { hideKeyboard(); open(r) } }
    }

    // ---- one title ----

    private fun open(r: JSONObject) {
        picked = r
        above.visibility = View.GONE
        hero.visibility = View.VISIBLE
        (hero.layoutParams as LinearLayout.LayoutParams).height = dp(292)
        for (g in groups) { g.clear(); g.index = 0 }
        show(*groups.toTypedArray())
        said = ""
        about(r)
        val kind = kindOf(r)
        withArt(kind, r.optInt("tmdb"), 0, 0) { a -> if (picked === r) { about(r); backdrop(a.optString("backdrop")) } }
        bg {
            val w = runCatching { home.obj("/api/v1/where/$kind/${r.optInt("tmdb")}") }
            main.post {
                if (picked !== r) return@post
                val v = w.getOrNull()
                if (v == null) say("Could not look it up: ${w.exceptionOrNull()?.message}") else services(v)
            }
        }
    }

    private fun about(r: JSONObject) {
        val a = artReady(kindOf(r), r.optInt("tmdb"), 0, 0)
        val orig = r.optString("original_title")
        val h = Header(
            title = r.optString("title"),
            eyebrow = "Where to watch",
            logo = a?.optString("logo").orEmpty(),
            lead = if (orig.isNotEmpty() && orig != r.optString("title")) orig else "",
            facts = facts(a, r.optInt("year"), kindOf(r)),
            overview = a?.optString("overview").orEmpty().ifEmpty { r.optString("overview") },
        )
        if (header("where/" + r.optInt("tmdb"), h)) say(said)
    }

    override fun redrawn(key: String) = say(said)

    private var said = ""

    /** The header's last line: the countries of the service in focus. */
    private fun say(t: String) {
        said = t
        strip.removeAllViews()
        strip.addView(text(13f, Color.WHITE).apply { text = t.ifEmpty { "Looking it up…" }; minLines = 2; maxLines = 2; setLineSpacing(0f, 1.15f) })
    }

    private fun services(w: JSONObject) {
        val region = w.optString("region")
        val vpn = w.optBoolean("vpn")
        val all = Service.of(w)
        if (all.isEmpty()) return say("No service lists it anywhere yet.")
        if (all.none { it.group != Service.BUY }) say("It streams nowhere: only to rent or buy.")
        for ((i, g) in groups.withIndex()) {
            for (s in all.filter { it.group == i }.take(20)) g.add(tile(s, region, vpn)) { say(countries(s, region)) }
        }
        rows.firstOrNull { it.count > 0 }?.focus()
    }

    /** A service: its logo and name, and whether it is for you here. */
    private fun tile(s: Service, region: String, vpn: Boolean): View = LinearLayout(this).apply {
        gravity = Gravity.CENTER_VERTICAL
        isFocusable = true
        isClickable = true
        if (android.os.Build.VERSION.SDK_INT >= 26) defaultFocusHighlightEnabled = false
        setPadding(dp(12), 0, dp(16), 0)
        val label = line(14f, Color.WHITE, s.name).apply { typeface = MEDIUM }
        val many = if (s.countries.size == 1) name(s.countries[0]) else "${s.countries.size} countries"
        val (sub, color) = when {
            s.here -> "In ${name(region)}" to GREEN
            s.group == Service.YOURS && vpn -> "VPN  ·  $many" to ACCENT
            s.group == Service.YOURS -> "Not in ${name(region)}  ·  $many" to AMBER
            else -> many to DIM
        }
        val more: TextView = line(11.5f, color, sub).apply { setPadding(0, dp(4), 0, 0) }
        addView(badge(s.logo, 42), LinearLayout.LayoutParams(dp(42), dp(42)).apply { marginEnd = dp(12) })
        addView(column().apply { addView(label); addView(more) }, LinearLayout.LayoutParams(0, WRAP, 1f))
        background = StateListDrawable().apply {
            addState(intArrayOf(android.R.attr.state_focused), GradientDrawable().apply { setColor(Color.WHITE); cornerRadius = dp(14).toFloat() })
            addState(intArrayOf(), GradientDrawable().apply { setColor(CARD); cornerRadius = dp(14).toFloat() })
        }
        layoutParams = LinearLayout.LayoutParams(dp(214), dp(66)).apply { marginStart = dp(RING); marginEnd = dp(9); topMargin = dp(4); bottomMargin = dp(6) }
        setOnFocusChangeListener { v, f ->
            label.setTextColor(if (f) BG else Color.WHITE)
            more.setTextColor(if (f) 0xFF4B5160.toInt() else color)
            v.animate().scaleX(if (f) 1.04f else 1f).scaleY(if (f) 1.04f else 1f).setDuration(160).start()
        }
        setOnClickListener {
            if (s.key.isEmpty() || !Home.open(this@WhereActivity, null, s.key)) Toast.makeText(context, "${s.name} is not on this TV", Toast.LENGTH_SHORT).show()
        }
    }

    /** Your country first, then the US, then the rest, by name; the first few. */
    private fun countries(s: Service, region: String): String {
        val sorted = s.countries.sortedWith(compareBy({ it != region }, { it != "US" }, { name(it) }))
        val shown = sorted.take(7).joinToString(", ") { name(it) }
        return "${s.how} in $shown" + if (sorted.size > 7) " and ${sorted.size - 7} more" else ""
    }

    private fun name(c: String) = Locale("", c).getDisplayCountry(Locale.ENGLISH).ifEmpty { c }

    companion object {
        /** The title to open on, as JSON (kind, tmdb, title, year, overview). */
        const val TITLE = "title"
        private const val HINT = "Every service, in every country at once. Data from TMDB and JustWatch."
    }
}
