package com.abrar.voyahiran.feature.launcher

import android.accessibilityservice.AccessibilityService
import android.app.ActivityOptions
import android.content.Intent
import android.os.SystemClock
import android.os.Handler
import android.os.Looper
import android.view.accessibility.AccessibilityEvent
import com.abrar.voyahiran.core.logging.AppLog

/** Observe verified OEM navigation IDs; never infer a button from coordinates. */
class LauncherDrawerService : AccessibilityService() {
    private var lastOpen = -2000L
    private val handler = Handler(Looper.getMainLooper())
    private var targetDisplay = 0
    private val open = Runnable { openDrawer(targetDisplay) }
    override fun onServiceConnected() { AppLog.info("LauncherDrawer", "button observer connected") }
    override fun onInterrupt() = Unit
    @Suppress("DEPRECATION")
    override fun onAccessibilityEvent(event: AccessibilityEvent?) {
        // Both H97A Home buttons can be handled before the OEM Home's foreground broadcast.
        if (android.os.Build.VERSION.SDK_INT == 28 && com.abrar.voyahiran.core.compat.VehiclePlatform.isH97a &&
            event?.eventType == AccessibilityEvent.TYPE_VIEW_CLICKED &&
            event.packageName?.toString() == LauncherFallbackPolicy.PACKAGE && LauncherPreferences.enabled(this) &&
            (application as com.abrar.voyahiran.VoyahIranApplication).subscriptions.vipAllowed) {
            val node=event.source
            val id:String?
            val display:Int?
            try {
                id=node?.viewIdResourceName
                val window=node?.window
                display=try {readDisplayId(event) ?: window?.let(::readDisplayId)} finally {window?.recycle()}
            } finally {node?.recycle()}
            val homeDisplay=when(id) {
                // On passenger, screen_up_home_icon is Navigation, not Home.
                "com.qinggan.app.launcher:id/screen_up_home_icon" -> if(display==null || display==0)0 else null
                "com.qinggan.app.launcher:id/screen_down_home_icon" -> if(display==null || display==1)1 else null
                else -> null
            }
            if(homeDisplay!=null) {
                handler.removeCallbacks(open)
                try {
                    startActivity(Intent(this,if(homeDisplay==0)VoyahLauncherActivity::class.java else PassengerLauncherActivity::class.java)
                        .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_NO_ANIMATION),
                        ActivityOptions.makeBasic().apply{launchDisplayId=homeDisplay}.toBundle())
                } catch(e:Exception) {AppLog.error("LauncherDrawer","Home launch failed display=$homeDisplay",e)}
                return
            }
        }
        if (!com.abrar.voyahiran.core.compat.VehiclePlatform.launcherDrawer) return
        if (event?.eventType != AccessibilityEvent.TYPE_VIEW_CLICKED) return
        // A later navigation click cancels an opening still waiting for the OEM handler.
        handler.removeCallbacks(open)
        val source = event.source ?: run {
            AppLog.info("LauncherDrawer", "launcher click has no source node")
            return
        }
        val id: String?
        val windowDisplay: Int?
        try {
            id = source.viewIdResourceName
            val sourceWindow = source.window
            windowDisplay = try {
                sourceWindow?.let { readDisplayId(it) }
            } finally { sourceWindow?.recycle() }
        } finally { source.recycle() }
        if (!LauncherFallbackPolicy.accepts(
                com.abrar.voyahiran.core.compat.VehiclePlatform.launcherDrawer,
                event.packageName?.toString(), id)) return
        val eventDisplay = readDisplayId(event)
        val clickedDisplay = LauncherFallbackPolicy.buttonDisplay(eventDisplay, windowDisplay)
        if (eventDisplay == null) AppLog.info("LauncherDrawer",
            "resolve button display=$clickedDisplay window=$windowDisplay")
        val destination = LauncherFallbackPolicy.targetDisplay(clickedDisplay,
            com.abrar.voyahiran.core.compat.VehiclePlatform.isH97a)
        if (destination == null) {
            AppLog.info("LauncherDrawer", "keep OEM menu display=$clickedDisplay")
            return
        }
        // The VIP drawer click has already been consumed by the OEM hook.
        if(destination == 0 && LauncherPreferences.enabled(this) &&
            (application as com.abrar.voyahiran.VoyahIranApplication).subscriptions.vipAllowed &&
            android.provider.Settings.Global.getInt(contentResolver,"voyah_iran_drawer_hook_ready",0)==1) return
        targetDisplay = destination
        val now = SystemClock.elapsedRealtime()
        val fast=android.os.Build.VERSION.SDK_INT==28 && com.abrar.voyahiran.core.compat.VehiclePlatform.isH97a
        // Every OEM click opens its own page. Dropping a repeated click strands that
        // page in front; reuse our singleTask drawer for every H97A click instead.
        if(!fast && now-lastOpen<1000)return
        lastOpen=now
        if(fast)openDrawer(destination) else handler.postDelayed(open,250)
    }
    private fun readDisplayId(value: Any): Int? = runCatching {
        (value.javaClass.getMethod("getDisplayId").invoke(value) as Int).takeIf { it >= 0 }
    }.getOrNull()
    private fun openDrawer(displayId: Int) {
        if (!com.abrar.voyahiran.core.compat.VehiclePlatform.launcherDrawer) return
        try {
            val custom = LauncherPreferences.enabled(this) &&
                (application as com.abrar.voyahiran.VoyahIranApplication).subscriptions.vipAllowed
            val activity = if(custom) { if(displayId == 1) PassengerAppsActivity::class.java else LauncherAppsActivity::class.java }
                else LauncherDrawerActivity::class.java
            val fast=android.os.Build.VERSION.SDK_INT==28 && com.abrar.voyahiran.core.compat.VehiclePlatform.isH97a
            startActivity(Intent(this, activity)
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or
                    (if(custom)Intent.FLAG_ACTIVITY_CLEAR_TOP else Intent.FLAG_ACTIVITY_MULTIPLE_TASK) or
                    (if(fast)Intent.FLAG_ACTIVITY_NO_ANIMATION else 0)),
                ActivityOptions.makeBasic().apply { launchDisplayId = displayId }.toBundle())
            AppLog.info("LauncherDrawer", "drawer opened from OEM button display=$displayId")
        } catch (e: Exception) { AppLog.error("LauncherDrawer", "open failed", e) }
    }
    override fun onDestroy() { handler.removeCallbacks(open); super.onDestroy() }
}
