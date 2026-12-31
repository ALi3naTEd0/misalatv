package tv.misala.app

import android.content.Context
import android.graphics.Typeface

/** The dashboard's typeface, in the three weights the apps use. */
object Inter {
    @Volatile private var faces: List<Typeface>? = null

    fun regular(c: Context) = of(c)[0]
    fun medium(c: Context) = of(c)[1]
    fun semibold(c: Context) = of(c)[2]

    private fun of(c: Context) = faces ?: listOf("Regular", "Medium", "SemiBold").mapIndexed { i, w ->
        runCatching { Typeface.createFromAsset(c.applicationContext.assets, "fonts/Inter-$w.ttf") }.getOrNull()
            ?: Typeface.create(if (i == 0) "sans-serif" else "sans-serif-medium", Typeface.NORMAL)
    }.also { faces = it }

    /** The name as the brand writes it, on a semibold text: "misala", then ".tv" in its green. */
    fun name(): CharSequence = android.text.SpannableString("misala.tv").apply {
        setSpan(android.text.style.ForegroundColorSpan(0xFF2DD4BF.toInt()), 6, 9, android.text.Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
    }
}
