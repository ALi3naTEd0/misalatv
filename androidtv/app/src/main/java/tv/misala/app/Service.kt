package tv.misala.app

import org.json.JSONObject

/**
 * A service that has a title, from MiSalaTV's Where to watch: a service
 * and its plan with ads are one, with the countries of both.
 */
class Service(val name: String, val logo: String, val group: Int, val here: Boolean, val countries: List<String>, val how: String) {
    /** Its key, as MiSalaTV names the services (Home.open); "" if it has none. */
    val key: String get() = when (name) {
        "Netflix" -> "netflix"
        "Prime Video" -> "prime"
        "HBO Max" -> "hbomax"
        "Disney+" -> "disney"
        "YouTube" -> "youtube"
        "Tubi TV", "Tubi" -> "tubi"
        "Plex" -> "plex"
        "Pluto TV" -> "pluto"
        "ViX", "VIX" -> "vix"
        "Apple TV", "Apple TV+", "Apple TV Plus" -> "appletv"
        "Paramount+", "Paramount Plus" -> "paramount"
        "Crunchyroll" -> "crunchyroll"
        "MUBI" -> "mubi"
        "Hulu" -> "hulu"
        "Peacock", "Peacock Premium" -> "peacock"
        else -> ""
    }

    /** Sold inside another one ("HBO Max Amazon Channel"): not a service of its own. */
    val resold get() = name.endsWith("Channel") || name.endsWith("Channels")

    companion object {
        const val YOURS = 0
        const val STREAM = 1
        const val FREE = 2
        const val BUY = 3

        private val plan = Regex("(?i)\\s+(standard |basic )?with ads$")

        fun of(w: JSONObject): List<Service> {
            val region = w.optString("region")
            val rows = w.optJSONArray("rows") ?: return emptyList()
            class Sum(val logo: String) {
                var yours = false
                val stream = sortedSetOf<String>()
                val free = sortedSetOf<String>()
                val buy = sortedSetOf<String>()
            }
            val sums = LinkedHashMap<String, Sum>()
            for (i in 0 until rows.length()) {
                val r = rows.getJSONObject(i)
                val name = r.optString("name").replace(plan, "").replace("Amazon Prime Video", "Prime Video").replace("Disney Plus", "Disney+")
                val s = sums.getOrPut(name) { Sum(r.optString("logo")) }
                s.yours = s.yours || r.optBoolean("yours")
                fun add(k: String, to: MutableSet<String>) = r.optJSONArray(k)?.let { a -> for (j in 0 until a.length()) to += a.getString(j) }
                add("stream", s.stream)
                add("free", s.free)
                add("buy", s.buy)
            }
            return sums.map { (name, s) ->
                val watch = s.stream + s.free
                val group = when {
                    s.yours && watch.isNotEmpty() -> YOURS
                    s.stream.isNotEmpty() -> STREAM
                    s.free.isNotEmpty() -> FREE
                    else -> BUY
                }
                val on = watch.ifEmpty { s.buy }
                val how = when {
                    s.stream.isNotEmpty() -> "Subscription"
                    s.free.isNotEmpty() -> "Free"
                    else -> "Rent or buy"
                }
                Service(name, s.logo, group, region in on, on.toList(), how)
            }.sortedWith(compareBy({ it.group }, { it.resold }, { !it.here }, { -it.countries.size }))
        }
    }
}
