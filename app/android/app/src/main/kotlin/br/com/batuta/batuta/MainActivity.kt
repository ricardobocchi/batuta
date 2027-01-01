package br.com.batuta.batuta

import android.Manifest
import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Intent
import android.os.Build
import android.os.Bundle
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel

/** Completa o plugin de notificações: permissão, canal e o toque que abriu o aplicativo. */
class MainActivity : FlutterActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            getSystemService(NotificationManager::class.java).createNotificationChannel(
                NotificationChannel("pendencias", "Pendências", NotificationManager.IMPORTANCE_HIGH),
            )
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
    }

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "batuta/push").setMethodCallHandler { call, result ->
            when (call.method) {
                "prepare" -> result.success(prepare())
                "takeTap" -> result.success(takeTap())
                else -> result.notImplemented()
            }
        }
    }

    /** Falso quando o aplicativo foi compilado sem o google-services.json: registrar derrubaria o aplicativo. */
    private fun prepare(): Boolean {
        if (resources.getIdentifier("google_app_id", "string", packageName) == 0) return false
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 1) // não pergunta de novo depois de respondida
        }
        return true
    }

    /** Verdadeiro uma vez para cada notificação que abriu o aplicativo. O Firebase põe esse campo em todas. */
    private fun takeTap(): Boolean {
        val tapped = intent?.hasExtra("google.message_id") ?: false
        intent?.removeExtra("google.message_id")
        return tapped
    }
}
