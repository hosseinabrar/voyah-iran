package com.abrar.voyahiran.feature.display

import android.content.*
import android.content.pm.ApplicationInfo
import android.os.*
import com.abrar.voyahiran.core.compat.VehiclePlatform
import com.abrar.voyahiran.core.logging.AppLog
import dalvik.system.PathClassLoader

/** H97A ordinary apps do not publish the OEM passenger navigation visibility event. */
internal class H97aPassengerNavigation(private val context: Context) {
    private val handler = Handler(Looper.getMainLooper())
    private var generation = 0
    private val eventType by lazy {
        val apk = context.packageManager.getApplicationInfo("com.qinggan.app.launcher", 0).sourceDir
        val loader = object : PathClassLoader(apk, javaClass.classLoader) {
            override fun loadClass(name: String, resolve: Boolean): Class<*> {
                if (name == "com.qinggan.bus.QGBusEvent" || name.startsWith("com.qinggan.bus.QGBusEvent\$")) {
                    synchronized(this) {
                        val loaded = findLoadedClass(name) ?: findClass(name)
                        if (resolve) resolveClass(loaded)
                        return loaded
                    }
                }
                return super.loadClass(name, resolve)
            }
        }
        loader.loadClass("com.qinggan.bus.QGBusEvent")
    }
    fun start() {
        if (Build.VERSION.SDK_INT != 28 || !VehiclePlatform.isH97a) return
        context.registerReceiver(object : BroadcastReceiver() {
            override fun onReceive(c: Context, intent: Intent) {
                if (intent.getIntExtra("displayId", -1) != 1) return
                val revision = ++generation // Also invalidate a pending request when OEM camera/home takes over.
                val component = ComponentName.unflattenFromString(
                    intent.getStringExtra("android.intent.extra.COMPONENT_NAME") ?: return) ?: return
                if (!eligible(component.packageName)) return
                handler.postDelayed({ if (revision == generation) show(component.packageName, revision) }, 100)
            }
        }, IntentFilter("android.intent.action.TOP_ACTIVITY_CHANGED"))
    }
    private fun eligible(pkg: String): Boolean = try {
        val info = context.packageManager.getApplicationInfo(pkg, 0)
        // Leave camera, OEM home and all factory applications under factory policy.
        pkg != context.packageName && info.uid >= 10000 &&
            info.flags and (ApplicationInfo.FLAG_SYSTEM or ApplicationInfo.FLAG_UPDATED_SYSTEM_APP) == 0
    } catch (_: Exception) { false }

    private fun show(pkg: String, revision: Int) {
        var bound = false
        var finished = false
        lateinit var connection: ServiceConnection
        fun cleanup() {
            finished = true
            if (bound) {
                bound = false
                try { context.unbindService(connection) } catch (_: IllegalArgumentException) { }
            }
        }
        connection = object : ServiceConnection {
            override fun onServiceConnected(name: ComponentName, binder: IBinder) {
                try {
                    if (finished || revision != generation || !eligible(pkg)) return
                    val event = eventType.getConstructor().newInstance()
                    eventType.getField("mSource").set(event, context.packageName)
                    eventType.getMethod("setEventType", String::class.java).invoke(event, "navigation_bar_visibility")
                    eventType.getMethod("setData", Bundle::class.java).invoke(event, Bundle().apply {
                        putString("package", pkg)
                        putString("activity", "") // OEM checks the live passenger top package before showing.
                        putInt("extra_navigation_bar_visible_type", 3) // Passenger only; never both screens.
                        putBoolean("visible", true)
                    })
                    Messenger(binder).send(Message.obtain(null, 3).apply {
                        obj = Bundle().apply { putParcelable("event", event as Parcelable) }
                    })
                    AppLog.info("PassengerNavigation", "OEM passenger bar requested for $pkg")
                } catch (e: Exception) {
                    AppLog.error("PassengerNavigation", "OEM passenger bar request failed", e)
                } finally { cleanup() }
            }
            override fun onServiceDisconnected(name: ComponentName) = cleanup()
            override fun onNullBinding(name: ComponentName) = cleanup()
            override fun onBindingDied(name: ComponentName) = cleanup()
        }
        try {
            bound = context.bindService(Intent("com.qinggan.QGBus.QGBusService").setPackage("com.qinggan.QGBus"),
                connection, Context.BIND_AUTO_CREATE)
            check(bound) { "OEM event bus binding refused" }
            handler.postDelayed({ if (!finished) { AppLog.info("PassengerNavigation", "OEM event bus timeout"); cleanup() } }, 3000)
        } catch (e: Exception) {
            cleanup()
            AppLog.error("PassengerNavigation", "OEM event bus unavailable", e)
        }
    }
}
