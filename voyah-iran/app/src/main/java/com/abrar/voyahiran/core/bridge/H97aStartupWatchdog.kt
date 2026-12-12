package com.abrar.voyahiran.core.bridge

import android.os.SystemClock
import com.abrar.voyahiran.core.compat.VehiclePlatform
import com.abrar.voyahiran.core.logging.AppLog
import com.abrar.voyahiran.core.shell.ProcessCommandRunner
import java.util.concurrent.atomic.AtomicBoolean

/** Lives in init's bridge process, so a missed broadcast/dead APK cannot disable recovery. */
internal object H97aStartupWatchdog {
    private val started=AtomicBoolean(false)
    fun start() {
        if(!VehiclePlatform.isH97a || android.os.Build.VERSION.SDK_INT!=28 || !started.compareAndSet(false,true))return
        Thread({
            val runner=ProcessCommandRunner(useBridge=false)
            var nextService=0L
            while(!Thread.currentThread().isInterrupted) {
                try {
                    val boot=Class.forName("android.os.SystemProperties").getMethod("get",String::class.java).invoke(null,"sys.boot_completed")
                    if(boot=="1") {
                        val now=SystemClock.elapsedRealtime()
                        if(now>=nextService) {
                            nextService=now+60_000
                            // Idempotent START_STICKY service; no activity, no remote/CAN command.
                            // SubscriptionManager validates entitlement before enabling any feature.
                            val result=runner.run(listOf("/system/bin/am","start-foreground-service","--user","0","-n",
                                "com.abrar.voyahiran/.feature.subscription.SubscriptionService"),5)
                            AppLog.changed("StartupWatchdog","service exit=${result.exitCode} timeout=${result.timedOut} ${result.output}")
                        }
                        if(BridgeSubscriptionSession.vipActive) {
                            val enabled=runner.run(listOf("/system/bin/settings","get","global","voyah_iran_launcher_home"),2)
                            if(enabled.exitCode==0 && !enabled.timedOut && enabled.output.trim()=="1") {
                                val result=LauncherStartupBridge.open()
                                AppLog.changed("StartupWatchdog",result.output)
                            }
                        }
                    }
                } catch(e:Exception) { AppLog.changed("StartupWatchdog","retry after ${e.javaClass.simpleName}: ${e.message}") }
                try {Thread.sleep(5000)} catch(_:InterruptedException) {Thread.currentThread().interrupt()}
            }
        },"voyah-h97a-startup-watchdog").apply {isDaemon=true;start()}
    }
}
