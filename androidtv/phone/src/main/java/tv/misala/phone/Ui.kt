package tv.misala.phone

import android.content.Context
import android.content.res.ColorStateList
import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.RippleDrawable
import android.view.Gravity
import android.view.View
import android.widget.Button
import android.widget.LinearLayout
import android.widget.TextView
import tv.misala.app.Inter

/** The phone app's look: the dashboard's palette, shapes and type (web/src/app.css):
 * dark and quiet, light buttons, thin lines instead of boxes. */
object Ui {
    val BG = Color.parseColor("#0A0A0B")
    val SURFACE = Color.parseColor("#1E1E21")
    const val LINE = 0x17FFFFFF
    const val FILL = 0x1CFFFFFF // a quiet button
    val TEXT = Color.parseColor("#F5F4F1")
    val TEXT_2 = Color.parseColor("#B7B6B2")
    val GREY = Color.parseColor("#8F8E8A")
    val ON_TEXT = Color.parseColor("#111112")

    fun dp(c: Context, v: Int) = (v * c.resources.displayMetrics.density).toInt()

    fun text(c: Context, size: Float, color: Int, bold: Boolean = false) = TextView(c).apply {
        textSize = size
        setTextColor(color)
        typeface = if (bold) Inter.semibold(c) else Inter.regular(c)
        if (bold) letterSpacing = -0.015f
        setLineSpacing(0f, 1.15f)
    }

    /** A pill: light with dark text, or a quiet one (ghost). */
    fun style(b: Button, ghost: Boolean = false, small: Boolean = false) = b.apply {
        isAllCaps = false
        textSize = if (small) 13f else 14f
        typeface = Inter.semibold(context)
        stateListAnimator = null
        gravity = Gravity.CENTER
        val h = dp(context, if (small) 36 else 44)
        minHeight = h; minimumHeight = h
        minWidth = 0; minimumWidth = 0
        setPadding(dp(context, if (small) 14 else 20), 0, dp(context, if (small) 14 else 20), 0)
        recolor(this, ghost)
    }

    /** Switches a styled button between light and ghost. */
    fun recolor(b: Button, ghost: Boolean) {
        val r = dp(b.context, 24).toFloat()
        val shape = GradientDrawable().apply {
            cornerRadius = r
            setColor(if (ghost) FILL else TEXT)
        }
        val mask = GradientDrawable().apply { cornerRadius = r; setColor(Color.WHITE) }
        b.background = RippleDrawable(ColorStateList.valueOf(if (ghost) 0x22FFFFFF else 0x33000000), shape, mask)
        b.setTextColor(if (ghost) TEXT else ON_TEXT)
    }

    /** A section: a hairline over it and room around, no box. */
    fun section(c: Context) = LinearLayout(c).apply {
        orientation = LinearLayout.VERTICAL
        addView(View(c).apply { setBackgroundColor(LINE) }, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, maxOf(1, dp(c, 1))).apply { bottomMargin = dp(c, 20) })
        layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(c, 24) }
    }

    fun rounded(v: View, radius: Int) = v.apply {
        background = GradientDrawable().apply { setColor(SURFACE); cornerRadius = dp(context, radius).toFloat() }
        clipToOutline = true
    }
}
