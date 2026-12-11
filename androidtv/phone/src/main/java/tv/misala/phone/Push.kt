package tv.misala.phone

import android.content.Context
import com.google.firebase.messaging.FirebaseMessaging
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import java.util.concurrent.Executors
import org.json.JSONObject
import tv.misala.app.Home

/**
 * Notices away from home, with the app asleep: MiSalaTV sends them through
 * misala.tv and Firebase Cloud Messaging (the same ones the 15-minute check
 * shows at home, with the same keys, so none shows twice). Needs MiSalaTV
 * linked to a misala.tv account; without it, only the check.
 */
class Push : FirebaseMessagingService() {
    override fun onNewToken(token: String) {
        send(applicationContext, token)
    }

    override fun onMessageReceived(message: RemoteMessage) {
        val d = message.data
        val id = d["id"] ?: return
        val title = d["title"] ?: return
        Alerts.pushed(applicationContext, d["kind"] ?: "", id, title, d["text"].orEmpty())
    }

    companion object {
        private val io = Executors.newSingleThreadExecutor()

        /** Hands this phone's token to MiSalaTV (at home, or through misala.tv). */
        fun register(context: Context) {
            val app = context.applicationContext
            try {
                FirebaseMessaging.getInstance().token.addOnSuccessListener { send(app, it) }
            } catch (e: IllegalStateException) {
                // a build without google-services.json: no Firebase
            }
        }

        private fun send(context: Context, token: String) {
            io.execute {
                val home = Home(context)
                if (!home.linked) return@execute
                try {
                    val r = home.post("/api/v1/app/push", JSONObject().put("token", token))
                    context.getSharedPreferences("alerts", Context.MODE_PRIVATE).edit()
                        .putString("push", r.optString("push")).apply()
                } catch (e: Exception) {
                    // away and MiSalaTV not reachable: next time the app opens
                }
            }
        }
    }
}
