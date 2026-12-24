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

    /** The name as the brand writes it, on a semibold text: "MiSala", then a lighter "TV". */
    fun name(c: Context): CharSequence = android.text.SpannableString("MiSalaTV").apply {
        val light = regular(c)
        // TypefaceSpan takes a typeface only from Android 9 on
        setSpan(object : android.text.style.MetricAffectingSpan() {
            override fun updateMeasureState(p: android.text.TextPaint) { p.typeface = light }
            override fun updateDrawState(p: android.text.TextPaint) { p.typeface = light }
        }, 6, 8, android.text.Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
    }
}
