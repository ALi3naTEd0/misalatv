package tv.misala.phone

import android.content.Context
import android.content.res.ColorStateList
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.RippleDrawable
import android.view.Gravity
import android.view.View
import android.widget.Button
import android.widget.LinearLayout
import android.widget.TextView

/** The phone app's look: the dashboard's palette, shapes and type (web/src/app.css). */
object Ui {
    val BG = Color.parseColor("#0B0C0F")
    val SURFACE = Color.parseColor("#15171C")
    val SURFACE_2 = Color.parseColor("#0F1014")
    val LINE = Color.parseColor("#23262E")
    val LINE_2 = Color.parseColor("#2E323B")
    val TEXT = Color.parseColor("#F2F1EE")
    val TEXT_2 = Color.parseColor("#C9CDD4")
    val GREY = Color.parseColor("#9AA0AA")
    val ACCENT = Color.parseColor("#2DD4BF")
    val ON_ACCENT = Color.parseColor("#06231F")

    fun dp(c: Context, v: Int) = (v * c.resources.displayMetrics.density).toInt()

    fun text(c: Context, size: Float, color: Int, bold: Boolean = false) = TextView(c).apply {
        textSize = size
        setTextColor(color)
        typeface = Typeface.create(if (bold) "sans-serif-medium" else "sans-serif", Typeface.NORMAL)
        if (bold) setTypeface(typeface, Typeface.BOLD)
        setLineSpacing(0f, 1.15f)
    }

    /** A rounded button: filled with the accent, or an outline (ghost). */
    fun style(b: Button, ghost: Boolean = false, small: Boolean = false) = b.apply {
        isAllCaps = false
        textSize = if (small) 13f else 15f
        typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)
        stateListAnimator = null
        gravity = Gravity.CENTER
        val h = dp(context, if (small) 36 else 44)
        minHeight = h; minimumHeight = h
        minWidth = 0; minimumWidth = 0
        setPadding(dp(context, if (small) 14 else 20), 0, dp(context, if (small) 14 else 20), 0)
        recolor(this, ghost)
    }

    /** Switches a styled button between filled and ghost. */
    fun recolor(b: Button, ghost: Boolean) {
        val r = dp(b.context, 12).toFloat()
        val shape = GradientDrawable().apply {
            cornerRadius = r
            if (ghost) { setColor(Color.TRANSPARENT); setStroke(dp(b.context, 1), LINE_2) } else setColor(ACCENT)
        }
        val mask = GradientDrawable().apply { cornerRadius = r; setColor(Color.WHITE) }
        b.background = RippleDrawable(ColorStateList.valueOf(if (ghost) 0x22FFFFFF else 0x33000000), shape, mask)
        b.setTextColor(if (ghost) TEXT_2 else ON_ACCENT)
    }

    /** A card: the dashboard's panel, rounded, with a hairline border. */
    fun card(c: Context) = LinearLayout(c).apply {
        orientation = LinearLayout.VERTICAL
        setPadding(dp(c, 18), dp(c, 16), dp(c, 18), dp(c, 18))
        background = GradientDrawable().apply { setColor(SURFACE); setStroke(dp(c, 1), LINE); cornerRadius = dp(c, 16).toFloat() }
        layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(c, 14) }
    }

    /** A small label over a group of cards: "ON THE TV". */
    fun overline(c: Context, s: String) = text(c, 11f, GREY, bold = true).apply {
        text = s.uppercase()
        letterSpacing = 0.1f
        setPadding(dp(c, 4), dp(c, 22), 0, 0)
    }

    fun rounded(v: View, radius: Int) = v.apply {
        background = GradientDrawable().apply { setColor(SURFACE_2); cornerRadius = dp(context, radius).toFloat() }
        clipToOutline = true
    }
}
