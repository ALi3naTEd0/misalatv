package tv.misala.app

import android.content.Context
import android.view.Gravity
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView

/** The mark and the name, both standing on the same floor. */
object Brand {
    fun lockup(c: Context, name: TextView, heightDp: Int): LinearLayout {
        val px = { dp: Float -> (dp * c.resources.displayMetrics.density).toInt() }
        return LinearLayout(c).apply {
            gravity = Gravity.TOP // what lets a row align by its baselines
            isBaselineAligned = true
            setPadding(0, 0, 0, px(12f)) // centred in its bar, the name is level with the buttons' text
            addView(ImageView(c).apply {
                setImageResource(tv.misala.common.R.drawable.mark)
                baselineAlignBottom = true
            }, LinearLayout.LayoutParams(px(heightDp * 1.2f), px(heightDp.toFloat())).apply { marginEnd = px(9f) })
            addView(name)
        }
    }
}
