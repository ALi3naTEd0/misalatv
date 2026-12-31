package tv.misala.phone

import android.app.Activity
import android.app.NotificationManager
import android.content.ComponentName
import android.content.Intent
import android.graphics.Typeface
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.provider.Settings
import android.view.Gravity
import android.view.View
import android.widget.Button
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import android.widget.Toast
import java.util.concurrent.Executors
import org.json.JSONArray
import org.json.JSONObject
import tv.misala.app.Emitter
import tv.misala.app.Home
import tv.misala.app.Update

/**
 * "This phone", the app's own screen (the dashboard is MainActivity): linking
 * to MiSalaTV, recording what plays here, connecting Netflix and Prime
 * Video, and Up next and For you with a button that plays each on the TV.
 */
class Connect : Activity() {
    private val main = Handler(Looper.getMainLooper())
    private val io = Executors.newFixedThreadPool(3)
    private val home by lazy { Home(this) }
    private val emitter by lazy { Emitter(this, "phone") }
    private lateinit var status: TextView
    private lateinit var linkBox: LinearLayout
    private lateinit var listenBox: LinearLayout
    private lateinit var tvLine: TextView
    private lateinit var netflixBtn: Button
    private lateinit var primeBtn: Button
    private lateinit var primeAsk: LinearLayout
    private lateinit var updateBox: LinearLayout
    private val update by lazy { Update(this, "phone") }
    private var updating = ""
    private lateinit var upNext: LinearLayout
    private lateinit var forYou: LinearLayout
    private var tvs = listOf<String>()
    private var tv: String? = null

    private val refresh = object : Runnable {
        override fun run() {
            showLink()
            main.postDelayed(this, 2_000)
        }
    }

    override fun onCreate(state: Bundle?) {
        super.onCreate(state)
        val col = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(20), dp(24), dp(20), dp(32))
        }
        col.addView(text(34f, Ui.TEXT, bold = true).apply { text = "This phone"; letterSpacing = -0.035f })
        col.addView(text(14f, GREY).apply { text = "Its link to misala.tv, what it records, and your accounts."; setPadding(0, dp(4), 0, 0) })

        val link = section("misala.tv").also { col.addView(it) }
        status = text(14f, Ui.TEXT_2).also { link.addView(it) }
        linkBox = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }.also { link.addView(it) }

        val listen = section("What plays on this phone").also { col.addView(it) }
        listenBox = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }.also { listen.addView(it) }

        val accounts = section("Netflix and Prime Video").also { col.addView(it) }
        accounts.addView(text(14f, GREY).apply {
            text = "Netflix and Prime do not say what plays on a TV: misala.tv reads your account's viewing activity instead. Sign in here once."
        })
        netflixBtn = button("Connect Netflix") { signIn("netflix") }.also { accounts.addView(it) }
        primeBtn = button("Connect Prime Video") { signIn("prime") }.also { accounts.addView(it) }
        primeAsk = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }.also { accounts.addView(it) }

        val version = section("This app").also { col.addView(it) }
        updateBox = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }.also { version.addView(it) }

        val next = section("Up next").also { col.addView(it) }
        tvLine = text(14f, GREY).also { next.addView(it) }
        upNext = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }.also { next.addView(it) }
        val mine = section("For you").also { col.addView(it) }
        forYou = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }.also { mine.addView(it) }

        val scroll = ScrollView(this).apply {
            setBackgroundColor(BG)
            fitsSystemWindows = true // Android 15 draws apps under the bars
            addView(col)
        }
        setContentView(scroll)
        // from the notice of a new version: straight to it
        if (intent.getBooleanExtra(UPDATE, false)) main.postDelayed({ scroll.smoothScrollTo(0, version.top) }, 400)
    }

    override fun onResume() {
        super.onResume()
        Update.front = true
        Update.onProblem = { showUpdate() }
        main.post(refresh)
        showListen()
        showUpdate()
        bg {
            update.look()
            main.post { showUpdate() }
        }
        load()
    }

    override fun onPause() {
        Update.front = false
        Update.onProblem = null
        main.removeCallbacks(refresh)
        super.onPause()
    }

    override fun onDestroy() {
        main.removeCallbacksAndMessages(null)
        io.shutdownNow()
        super.onDestroy()
    }

    /** Off the main thread; nothing once the screen closed (an answer that
     * comes after that still asks for its posters). */
    private fun bg(job: () -> Unit) {
        try {
            io.execute(job)
        } catch (e: java.util.concurrent.RejectedExecutionException) {
            // closed
        }
    }

    private var wasLinked: Boolean? = null

    private fun showLink() {
        val linked = home.linked
        status.text = if (linked && !Emitter.status.startsWith("Starting")) Emitter.status.let {
            if (it.startsWith("Not linked") || it.startsWith("Linking")) "Linked to misala.tv on ${home.server}" else it
        } else if (linked) "Linked to misala.tv on ${home.server}" else Emitter.status.let {
            if (it == "Starting") "Not linked yet" else it
        }
        if (wasLinked == linked) return
        wasLinked = linked
        linkBox.removeAllViews()
        if (!linked) {
            linkBox.addView(text(14f, GREY).apply {
                text = "At home, on the Wi-Fi of the computer running misala.tv: link this phone, then allow it there with the code it shows."
            })
            linkBox.addView(button("Link to misala.tv") { emitter.link() })
        } else {
            linkBox.addView(button("Unlink", ghost = true) {
                emitter.unlink()
                wasLinked = null
            })
            load()
        }
    }

    /** Notification access: what lets the app read the phone's players. */
    private fun showListen() {
        listenBox.removeAllViews()
        val me = ComponentName(this, PhoneListener::class.java)
        val on = if (Build.VERSION.SDK_INT >= 27) getSystemService(NotificationManager::class.java).isNotificationListenerAccessGranted(me)
        else Settings.Secure.getString(contentResolver, "enabled_notification_listeners").orEmpty()
            .split(':').any { ComponentName.unflattenFromString(it) == me } // Android 8.0 has no call for it
        if (on) {
            listenBox.addView(text(14f, Ui.TEXT_2).apply {
                text = "✓ On: what plays in Netflix, YouTube, Prime, HBO Max, Disney+, Plex and other video apps goes to your history. Music and calls are left out."
            })
        } else {
            listenBox.addView(text(14f, GREY).apply {
                text = "Turn on notification access for misala.tv: it is what lets an app see what other apps play. No notification is read." +
                    if (Build.VERSION.SDK_INT >= 33) " If Android says it is a restricted setting, open misala.tv's App info, ⋮ menu, Allow restricted settings, and try again." else ""
            })
            listenBox.addView(button("Open notification access") {
                startActivity(Intent(Settings.ACTION_NOTIFICATION_LISTENER_SETTINGS))
            })
        }
    }

    /** The app's version, a newer one, and letting it update by itself. */
    private fun showUpdate() {
        updateBox.removeAllViews()
        val v = update.latest
        updateBox.addView(text(14f, Ui.TEXT_2).apply {
            text = when {
                updating.isNotEmpty() -> updating
                v != null -> "$v is out. You have ${update.version}."
                else -> "Version ${update.version}"
            }
        })
        if (!update.on) return
        if (!update.allowed) {
            updateBox.addView(text(14f, GREY).apply {
                text = "Let misala.tv install its own updates: turn on \"Allow from this source\" once" +
                    if (Build.VERSION.SDK_INT >= 31) ", and new versions install by themselves." else "."
            })
            updateBox.addView(button("Allow updates") { if (!update.allow(this)) toast("This phone has no setting for it") })
        } else if (v != null && updating.isEmpty()) {
            update.problem?.let { why -> updateBox.addView(text(14f, GREY).apply { text = why }) }
            updateBox.addView(button("Update now") {
                updating = "Downloading $v…"
                showUpdate()
                bg {
                    val err = try { update.install(v); null } catch (e: Exception) { "Could not update: ${e.message}" }
                    main.post {
                        updating = ""
                        showUpdate()
                        err?.let { toast(it) }
                    }
                }
            })
        } else if (update.silent) {
            updateBox.addView(text(14f, GREY).apply { text = "New versions install by themselves." })
        }
    }

    private fun signIn(service: String) {
        if (!home.linked) {
            toast("Link this phone to misala.tv first")
            return
        }
        startActivityForResult(Intent(this, SignIn::class.java).putExtra(SignIn.EXTRA, service), 2)
    }

    override fun onActivityResult(request: Int, result: Int, data: Intent?) {
        if (request == 2 && result == RESULT_OK) {
            toast(data?.getStringExtra(SignIn.RESULT) ?: "Connected")
            services()
        }
    }

    /** The TVs, Up next and For you, from MiSalaTV. */
    private fun load() {
        if (!home.linked) {
            tvLine.text = "Link this phone first."
            return
        }
        bg {
            val got = try {
                home.obj("/api/v1/app/tvs").getJSONArray("tvs").let { a -> (0 until a.length()).map { a.getString(it) } }
            } catch (e: Exception) {
                null
            }
            main.post {
                if (got == null) {
                    tvLine.text = "misala.tv on ${home.server} is not answering (away from home?)"
                    return@post
                }
                tvs = got
                if (tv !in tvs) tv = tvs.firstOrNull()
                showTV()
            }
        }
        services()
        row(upNext, "/api/v1/upnext")
        row(forYou, "/api/v1/foryou")
    }

    /** Netflix and Prime: "✓ Connected" once MiSalaTV has a working session. */
    private fun services() {
        bg {
            val st = try { home.obj("/api/v1/app/services") } catch (e: Exception) { null } ?: return@bg
            main.post {
                show(netflixBtn, "Netflix", st.optJSONObject("netflix"))
                show(primeBtn, "Prime Video", st.optJSONObject("prime"))
                askProfile(st.optJSONObject("prime"))
            }
        }
    }

    /**
     * Prime keeps one history per profile: until you say the one read is
     * yours, ask (as the dashboard does). Another one: connect again and
     * pick it in Prime's own profile menu.
     */
    private fun askProfile(p: JSONObject?) {
        primeAsk.removeAllViews()
        val who = p?.optString("profile").orEmpty()
        if (p?.optBoolean("connected") != true || who.isEmpty()) return
        val others = p.optJSONArray("profiles")?.let { a -> (0 until a.length()).map { a.getString(it) } }.orEmpty() - who
        if (p.optBoolean("confirmed")) {
            // confirmed: a quiet way to read another profile instead
            for (other in others) {
                primeAsk.addView(button("Read $other's profile instead", ghost = true, small = true) {
                    startActivityForResult(Intent(this, SignIn::class.java).putExtra(SignIn.EXTRA, "prime").putExtra(SignIn.PICK, other), 2)
                })
            }
            return
        }
        primeAsk.addView(text(14f, GREY).apply {
            text = "Prime keeps a history per profile, and misala.tv reads $who's. Is that the one you watch as?"
        })
        primeAsk.addView(button("Yes, $who is mine", small = true) {
            bg {
                val ok = try { home.post("/api/v1/app/prime/confirm", JSONObject()); true } catch (e: Exception) { false }
                main.post {
                    if (ok) services() else toast("misala.tv did not answer: try again")
                }
            }
        })
        for (other in others) {
            primeAsk.addView(button("No, I'm $other", ghost = true, small = true) {
                startActivityForResult(Intent(this, SignIn::class.java).putExtra(SignIn.EXTRA, "prime").putExtra(SignIn.PICK, other), 2)
            })
        }
    }

    private fun show(b: Button, name: String, s: JSONObject?) {
        val on = s?.optBoolean("connected") == true
        val who = s?.optString("profile").orEmpty()
        b.text = when {
            on && who.isNotEmpty() -> "✓ $name connected · $who"
            on -> "✓ $name connected"
            s?.optString("error").orEmpty().isNotEmpty() -> "Connect $name again"
            else -> "Connect $name"
        }
        // connected: a quiet button, still there to connect again
        Ui.recolor(b, ghost = on)
    }

    private fun showTV() {
        tvLine.text = when {
            tvs.isEmpty() -> "No TV has misala.tv's app linked yet: Play on TV appears once one does."
            tvs.size == 1 -> "Play on TV sends the title to ${tv}."
            else -> "Play on TV sends it to $tv (tap here to change)."
        }
        tvLine.setOnClickListener {
            if (tvs.size > 1) {
                tv = tvs[(tvs.indexOf(tv) + 1) % tvs.size]
                showTV()
            }
        }
    }

    private fun row(box: LinearLayout, path: String) {
        bg {
            val items = try { home.arr(path) } catch (e: Exception) { JSONArray() }
            main.post {
                box.removeAllViews()
                if (items.length() == 0) box.addView(text(14f, GREY).apply { text = "Nothing yet" })
                for (i in 0 until items.length()) box.addView(item(items.getJSONObject(i)))
            }
        }
    }

    /** One title: poster, what it is, and Play on TV. */
    private fun item(it: JSONObject): View {
        val services = it.optJSONArray("services")
        val links = it.optJSONObject("links")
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
        val title = it.optString("title")
        val line = if (it.has("season")) {
            "S${it.optInt("season")} E${it.optInt("episode")}" + it.optString("episode_title").let { t -> if (t.isNotEmpty()) " · $t" else "" }
        } else it.optString("because").let { b -> if (b.isEmpty()) "" else "Because you watched $b" }
        val poster = Ui.rounded(ImageView(this).apply { scaleType = ImageView.ScaleType.CENTER_CROP }, 6) as ImageView
        it.optString("poster").takeIf { p -> p.isNotEmpty() }?.let { url ->
            bg { Home.poster(url)?.let { b -> main.post { poster.setImageBitmap(b) } } }
        }
        val info = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(14), dp(2), 0, 0)
            addView(text(15f, Ui.TEXT, bold = true).apply { text = title })
            if (line.isNotEmpty()) addView(text(13f, GREY).apply { text = line })
            svc?.optString("name")?.takeIf { n -> n.isNotEmpty() }?.let { n -> addView(text(13f, GREY).apply { text = n }) }
            if (tvs.isNotEmpty()) addView(button(if (link != null) "Play on TV" else "Open on TV", ghost = true, small = true) {
                send(title, link, it.optString("app"), svc?.optString("key"))
            })
        }
        return LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            setPadding(0, dp(10), 0, dp(10))
            addView(poster, LinearLayout.LayoutParams(dp(64), dp(96)))
            addView(info, LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f))
        }
    }

    private fun send(title: String, link: String?, app: String?, service: String?) {
        val body = JSONObject().put("tv", tv).put("title", title)
        link?.let { body.put("link", it) }
        app?.takeIf { it.isNotEmpty() }?.let { body.put("app", it) }
        service?.let { body.put("service", it) }
        bg {
            val msg = try {
                val r = home.post("/api/v1/app/open", body)
                "Opening $title on ${r.optString("tv")}"
            } catch (e: Exception) {
                "Not sent: ${e.message}"
            }
            main.post { toast(msg) }
        }
    }

    /** A section with its title, as in the dashboard. */
    private fun section(title: String) = Ui.section(this).apply {
        addView(text(20f, Ui.TEXT, bold = true).apply { text = title; setPadding(0, 0, 0, dp(6)) })
    }

    private fun text(size: Float, color: Int, bold: Boolean = false): TextView = Ui.text(this, size, color, bold)

    private fun button(label: String, ghost: Boolean = false, small: Boolean = false, onClick: () -> Unit) = Ui.style(Button(this), ghost, small).apply {
        text = label
        setOnClickListener { onClick() }
        layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply {
            topMargin = dp(10)
        }
    }

    private fun toast(s: String) = Toast.makeText(this, s, Toast.LENGTH_LONG).show()

    private fun dp(v: Int) = (v * resources.displayMetrics.density).toInt()

    companion object {
        const val UPDATE = "update"
        private val BG = Ui.BG
        private val GREY = Ui.GREY
    }
}
