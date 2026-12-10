package tv.misala.app

import android.app.Activity
import android.os.Bundle
import android.provider.Settings
import android.widget.TextView

/** What the TV shows: whether MiSalaTV can read the media sessions. */
class MainActivity : Activity() {
    private lateinit var text: TextView

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        text = TextView(this).apply {
            textSize = 24f
            setPadding(96, 64, 96, 64)
        }
        setContentView(text)
    }

    override fun onResume() {
        super.onResume()
        val allowed = Settings.Secure.getString(contentResolver, "enabled_notification_listeners")
            ?.contains(packageName) == true
        text.text = if (allowed) {
            "MiSalaTV\n\nReading what plays on this TV.\n\n" + Snapshots.take(this).toString(2)
        } else {
            "MiSalaTV\n\nAllow notification access for MiSalaTV in Settings → Apps → Special app access. " +
                "It reads only what plays (app, title, position), not your notifications."
        }
    }
}
