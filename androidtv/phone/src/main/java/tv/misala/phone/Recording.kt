package tv.misala.phone

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import android.util.Log

/**
 * Keeps the app awake while a video plays: Samsung freezes background apps
 * ("FreecessController: FZ … reason: Bg"), and a frozen app reports
 * nothing, so what plays went over in bursts, with gaps not counted as
 * watched (2026-12-10). A foreground service is not frozen; it shows a
 * quiet notification while something plays and goes away when it stops.
 */
class Recording : Service() {
    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val app = intent?.getStringExtra(APP).orEmpty()
        val nm = getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(
            NotificationChannel(CHANNEL, "While a video plays", NotificationManager.IMPORTANCE_MIN).apply {
                description = "Shown while MiSalaTV records what plays on this phone"
                setShowBadge(false)
            }
        )
        val open = PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)
        val n = Notification.Builder(this, CHANNEL)
            .setSmallIcon(android.R.drawable.ic_media_play)
            .setContentTitle(if (app.isNotEmpty()) "Recording $app" else "Recording what plays")
            .setContentText("MiSalaTV adds it to your history")
            .setContentIntent(open)
            .setOngoing(true)
            .build()
        try {
            if (Build.VERSION.SDK_INT >= 34) startForeground(1, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
            else startForeground(1, n)
        } catch (e: Exception) {
            Log.w("MiSalaTV", "could not stay awake while it plays", e)
            stopSelf()
        }
        return START_NOT_STICKY
    }

    companion object {
        private const val CHANNEL = "recording"
        private const val APP = "app"

        fun start(context: Context, app: String) {
            try {
                context.startForegroundService(Intent(context, Recording::class.java).putExtra(APP, app))
            } catch (e: Exception) {
                // Android may refuse it from the background: reports then come as the system allows
                Log.w("MiSalaTV", "could not start the recording service", e)
            }
        }

        fun stop(context: Context) {
            context.stopService(Intent(context, Recording::class.java))
        }
    }
}
