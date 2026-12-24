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
            addView(ImageView(c).apply {
                setImageResource(tv.misala.common.R.drawable.mark)
                baselineAlignBottom = true
            }, LinearLayout.LayoutParams(px(heightDp * 1.2f), px(heightDp.toFloat())).apply { marginEnd = px(9f) })
            addView(name)
        }
    }
}
