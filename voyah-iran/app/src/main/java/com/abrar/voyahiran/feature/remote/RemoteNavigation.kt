package com.abrar.voyahiran.feature.remote

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.PowerManager
import com.abrar.voyahiran.VoyahIranApplication
import com.abrar.voyahiran.feature.navigation.NavigationPreferences
import com.abrar.voyahiran.feature.navigation.NeshanVoiceNavigation
import kotlinx.coroutines.*
import org.json.JSONObject

/** Only a coordinate pair crosses the local channel. Never launch a phone-supplied URI. */
internal object RemoteNavigation {
    fun start(scope: CoroutineScope, context: Context, compatible: () -> Boolean) {
        val app = context.applicationContext as VoyahIranApplication
        val power = app.getSystemService(PowerManager::class.java)
        fun ready() = compatible() && app.subscriptions.remoteAllowed && power.isInteractive
        scope.launch(Dispatchers.IO) {
            while (isActive) {
                delay(3000)
                if (!ready()) continue
                try {
                    val request = JSONObject(RemoteApi.call(JSONObject().put("action","navigation-next")))
                    if (!request.optBoolean("ok")) continue
                    val status = try {
                        withContext(Dispatchers.Main.immediate) {
                            if (!ready()) "failed" else dispatch(app, request.getDouble("latitude"), request.getDouble("longitude"))
                        }
                    } catch (e: CancellationException) { throw e }
                    catch (_: Exception) { "failed" }
                    RemoteApi.call(JSONObject().put("action","navigation-ack").put("id",request.getString("id")).put("name",status))
                } catch (e: CancellationException) { throw e }
                catch (_: Exception) { delay(3000) }
            }
        }
    }

    private suspend fun dispatch(app: VoyahIranApplication, lat:Double, lon:Double):String {
        require(lat in -90.0..90.0 && lon in -180.0..180.0)
        val pkg = NavigationPreferences(app).navigator.substringBefore('#')
        if (pkg.isBlank()) return "no_map"
        if (pkg == NavigationPreferences.NESHAN) {
            NeshanVoiceNavigation.navigate(app,"phone", NeshanVoiceNavigation.Destination("مقصد",lat,lon)) {
                !app.subscriptions.remoteAllowed
            }
        } else {
            val uri = when (pkg) {
                "com.google.android.apps.maps" -> "google.navigation:q=$lat,$lon"
                "com.waze" -> "waze://?ll=$lat,$lon&navigate=yes"
                "ir.balad" -> "https://balad.ir/directions/driving?destination=$lon,$lat"
                else -> "geo:$lat,$lon?q=$lat,$lon"
            }
            val intent = Intent(Intent.ACTION_VIEW,Uri.parse(uri)).setPackage(pkg).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            if (intent.resolveActivity(app.packageManager)==null) return "no_map"
            app.startActivity(intent)
        }
        return "accepted"
    }
}
