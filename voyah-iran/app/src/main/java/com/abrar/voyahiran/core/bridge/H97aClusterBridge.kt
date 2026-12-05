package com.abrar.voyahiran.core.bridge

import android.os.*
import com.abrar.voyahiran.core.compat.VehiclePlatform
import com.abrar.voyahiran.core.logging.AppLog
import com.abrar.voyahiran.core.shell.CommandResult
import dalvik.system.PathClassLoader
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit

/** H97A uses the Pateo music page on physical display 2, not NAV_PRESENTATION_PUSH. */
internal object H97aClusterBridge {
    private var api: Api? = null
    private var renewed = 0L
    private var started = false
    private var stockCheckAt = 0L
    private val runner = com.abrar.voyahiran.core.shell.ProcessCommandRunner(useBridge = false)
    private var rendered = false
    private var acknowledged = -1L
    private val worker = Executors.newSingleThreadScheduledExecutor { r -> Thread(r, "H97aClusterLease").apply { isDaemon = true } }
    @Volatile private var wanted = false
    @Volatile private var generation = 0L
    @Volatile private var theme = 4
    @Synchronized fun command(action: String): CommandResult {
        if (action == "stop") { stop(); return CommandResult(0, "Released") }
        if (Build.VERSION.SDK_INT != 28 || !VehiclePlatform.isH97a) return CommandResult(1, "Unsupported cluster")
        if (!BridgeSubscriptionSession.active) { stop(); return CommandResult(126, "Subscription inactive") }
        return try {
            val resuming = renewed == 0L
            renewed = SystemClock.elapsedRealtime()
            if (api?.alive != true) {
                api = Api(); rendered = false; acknowledged = -1
                api!!.ready()
            }
            if(resuming) { api?.ready(); generation++ }
            if (SystemClock.elapsedRealtime() >= stockCheckAt) {
                stockCheckAt = SystemClock.elapsedRealtime() + 2000
                val running = runner.run(listOf("/system/bin/pidof","com.pateonavi.naviapp"),2)
                if(running.exitCode == 0 && running.output.trim().isNotEmpty()) {
                    val stopped = runner.run(listOf("/system/bin/am","force-stop","com.pateonavi.naviapp"),3)
                    check(stopped.exitCode == 0 && !stopped.timedOut)
                    stockNavigationStopped()
                }
            }
            if (action == "ready") rendered = true
            if (action == "refresh") { /* A lease never acknowledges an unrendered frame. */ }
            if (!started) {
                started = true
                worker.scheduleWithFixedDelay({ synchronized(this) {
                    if (api != null && renewed > 0 && (!BridgeSubscriptionSession.active || SystemClock.elapsedRealtime() - renewed > 3500)) stop()
                    else if (rendered && wanted && acknowledged != generation) {
                        runCatching { api?.view(); acknowledged = generation }
                            .onFailure { AppLog.changed("H97aCluster", "frame acknowledgement failed: ${it.message}"); api = null }
                    }
                } }, 0, 100, TimeUnit.MILLISECONDS)
            }
            api?.theme()?.takeIf { it in setOf(1,2,4) }?.let { theme = it }
            CommandResult(0, "requested=${if(wanted)1 else 0} generation=$generation theme=$theme session=${api?.session}")
        } catch (e: Exception) { stop(); CommandResult(1, "H97A cluster unavailable: ${e.cause ?: e}") }
    }
    /** OEM treats Pateo observer death as navigation/video death, even for the music page. */
    fun stockNavigationStopped() {
        worker.schedule({ synchronized(this) {
            if (api != null && BridgeSubscriptionSession.active && SystemClock.elapsedRealtime() - renewed < 3500) {
                runCatching { api?.ready(); generation++; acknowledged = -1 }
                    .onFailure { AppLog.changed("H97aCluster", "readiness recovery failed: ${it.message}"); api = null }
            }
        } }, 300, TimeUnit.MILLISECONDS)
    }
    private fun stop() {
        // No navigation-page request/configuration was made; remove our callback by binder death
        // only at process exit. The OEM API has no display-callback unregister operation.
        rendered = false; renewed = 0; acknowledged = -1
        // Retain a live callback registration, but expire its authority. Reuse it next lease.
    }
    private class Api {
        val binder: IBinder
        private val canBinder: IBinder
        val alive get() = binder.isBinderAlive && canBinder.isBinderAlive
        val session = java.util.UUID.randomUUID().toString()
        private val type: Class<*>
        private val remote: Any
        private val callback: Any
        private val canType: Class<*>
        private val can: Any
        private val stateType: Class<*>
        private val themeState: Any
        init {
            val loader = PathClassLoader("/system/priv-app/VehicleSetting-release-signed/VehicleSetting-release-signed.apk", javaClass.classLoader)
            type = loader.loadClass("com.qinggan.navi.IDisplayManagerService")
            binder = Class.forName("android.os.ServiceManager").getMethod("getService", String::class.java).invoke(null, "qg.display_manager") as IBinder
            check(binder.interfaceDescriptor == type.name)
            remote = loader.loadClass(type.name + "\$Stub").getMethod("asInterface", IBinder::class.java).invoke(null, binder)!!
            val cb = loader.loadClass("com.qinggan.navi.IDisplayStateCallback")
            val stub = loader.loadClass(cb.name + "\$Stub")
            fun code(name: String) = stub.getDeclaredField("TRANSACTION_$name").apply { isAccessible = true }.getInt(null)
            val music = code("onMusicDisplayState")
            val navi = code("onNaviDisplayState")
            val receiver = object : Binder() {
                override fun onTransact(code: Int, data: Parcel, reply: Parcel?, flags: Int): Boolean {
                    if (code == INTERFACE_TRANSACTION) { reply?.writeString(cb.name); return true }
                    data.enforceInterface(cb.name)
                    if (code == music) {
                        val state = data.readInt(); data.readInt(); val nextTheme = data.readInt()
                        wanted = state == 1
                        if (nextTheme in setOf(1,2,4)) theme = nextTheme
                        generation++
                        AppLog.info("H97aCluster", "music requested=$wanted theme=$theme generation=$generation")
                    } else if (code == navi) {
                        if (data.readInt() == 1) { wanted = false; generation++ }
                    }
                    reply?.writeNoException(); return true
                }
            }
            canType = loader.loadClass("com.qinggan.canbus.ICanBusService")
            canBinder = Class.forName("android.os.ServiceManager").getMethod("getService",String::class.java).invoke(null,"qg.canbus") as IBinder
            can = loader.loadClass(canType.name + "\$Stub").getMethod("asInterface",IBinder::class.java).invoke(null,canBinder)!!
            stateType = loader.loadClass("com.qinggan.canbus.VehicleState")
            themeState = loader.loadClass("com.qinggan.canbus.DFVehicleState").getField("IPK_THEM_MODE").get(null)!!
            callback = stub.getMethod("asInterface", IBinder::class.java).invoke(null, receiver)!!
            type.getMethod("registerDisplayStateCallbacks", cb).invoke(remote, callback)
        }
        fun theme(): Int? = runCatching { canType.getMethod("getVehicleState",stateType).invoke(can,themeState) as Int }.getOrNull()
        fun ready() { type.getMethod("syncReadyTypeState", Int::class.javaPrimitiveType, Int::class.javaPrimitiveType).invoke(remote, 0, 1) }
        fun view() { type.getMethod("notifyViewTypeState", Int::class.javaPrimitiveType, Int::class.javaPrimitiveType, Int::class.javaPrimitiveType).invoke(remote, 15, 1, 0) }
    }
}
