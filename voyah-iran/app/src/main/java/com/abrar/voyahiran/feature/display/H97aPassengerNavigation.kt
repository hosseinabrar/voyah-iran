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
                if (component.packageName == "com.qinggan.app.launcher" &&
                    component.className in setOf("com.qinggan.secondlauncher.activity.SecondMainActivity",
                        "com.qinggan.secondlauncher.activity.AllAppActivity")) {
                    val drawer = component.className.endsWith(".AllAppActivity")
                    handler.postDelayed({
                        if (revision == generation &&
                            com.abrar.voyahiran.feature.launcher.LauncherPreferences.enabled(context) &&
                            (context.applicationContext as com.abrar.voyahiran.VoyahIranApplication).subscriptions.vipAllowed) {
                            try {
                                context.startActivity(Intent(context,
                                    if(drawer) com.abrar.voyahiran.feature.launcher.PassengerAppsActivity::class.java
                                    else com.abrar.voyahiran.feature.launcher.PassengerLauncherActivity::class.java)
                                    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_NO_ANIMATION),
                                    android.app.ActivityOptions.makeBasic().apply { launchDisplayId = 1 }.toBundle())
                            } catch (e: Exception) {
                                AppLog.error("PassengerNavigation", "Passenger Home launch failed", e)
                            }
                        }
                    }, if(drawer)100 else 0)
                    return
                }
                if (!isPassengerHome(component) && !eligible(component.packageName)) return
                handler.postDelayed({ if (revision == generation) update(component, revision) }, 100)
            }
        }, IntentFilter("android.intent.action.TOP_ACTIVITY_CHANGED"))
    }
    private fun isPassengerHome(component: ComponentName) =
        component.packageName == context.packageName &&
            component.className == "com.abrar.voyahiran.feature.launcher.PassengerLauncherActivity"

    private fun eligible(pkg: String): Boolean = try {
        val info = context.packageManager.getApplicationInfo(pkg, 0)
        // Leave camera, OEM home and all factory applications under factory policy.
        info.uid >= 10000 &&
            info.flags and (ApplicationInfo.FLAG_SYSTEM or ApplicationInfo.FLAG_UPDATED_SYSTEM_APP) == 0
    } catch (_: Exception) { false }

    private fun update(component: ComponentName, revision: Int) {
        val pkg = component.packageName
        val home = isPassengerHome(component)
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
                    if (finished || revision != generation || (!home && !eligible(pkg))) return
                    val event = eventType.getConstructor().newInstance()
                    eventType.getField("mSource").set(event, context.packageName)
                    eventType.getMethod("setEventType", String::class.java).invoke(event, "navigation_bar_visibility")
                    eventType.getMethod("setData", Bundle::class.java).invoke(event, Bundle().apply {
                        putString("package", pkg)
                        // Hide only our exact Home; a later settings activity must retain navigation.
                        putString("activity", if (home) component.className else "")
                        putInt("extra_navigation_bar_visible_type", 3) // Passenger only; never both screens.
                        putBoolean("visible", !home)
                    })
                    Messenger(binder).send(Message.obtain(null, 3).apply {
                        obj = Bundle().apply { putParcelable("event", event as Parcelable) }
                    })
                    AppLog.info("PassengerNavigation", "OEM passenger bar visible=${!home} requested for $component")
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
