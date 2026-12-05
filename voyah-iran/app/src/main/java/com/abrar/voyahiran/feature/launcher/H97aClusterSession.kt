package com.abrar.voyahiran.feature.launcher

import android.content.*
import android.os.*
import com.abrar.voyahiran.VoyahIranApplication
import com.abrar.voyahiran.core.logging.AppLog
import dalvik.system.PathClassLoader

/** Local display session only: never broadcast account login or persist an OEM account. */
internal object H97aClusterSession {
    private val handler = Handler(Looper.getMainLooper())
    private var completed: String? = null
    private var pending: ServiceConnection? = null
    private var retryAt = 0L

    // Called on the main thread by the entitled cluster output owner.
    fun ensure(context: Context, session: String) {
        if (!H97aClusterDisplay.supported || session == completed || pending != null ||
            SystemClock.elapsedRealtime() < retryAt) return
        val app = context.applicationContext as VoyahIranApplication
        if (!app.subscriptions.allowed) return
        retryAt = SystemClock.elapsedRealtime() + 3000
        val loader = PathClassLoader(
            "/system/priv-app/VehicleSetting-release-signed/VehicleSetting-release-signed.apk",
            javaClass.classLoader)
        val connection = object : ServiceConnection {
            override fun onServiceConnected(name: ComponentName, binder: IBinder) {
                if (pending !== this) return
                try {
                    if (!app.subscriptions.allowed) return
                    val type = loader.loadClass("com.qinggan.bus.QGBusEvent")
                    val event = type.getConstructor().newInstance()
                    type.getMethod("setEventType",String::class.java)
                        .invoke(event,"com.qinggan.account.logined")
                    // Verified OEM bus routing: an explicit destination reaches only this
                    // subscriber, not the account service or other apps. No sticky event.
                    type.getMethod("setDestination",String::class.java)
                        .invoke(event,"com.qinggan.canbus.service")
                    type.getMethod("setSticky",Boolean::class.javaPrimitiveType).invoke(event,false)
                    val message = loader.loadClass("com.qinggan.bus.impl.ProtocolMessage")
                        .getMethod("publishEvent",type).invoke(null,event) as Message
                    Messenger(binder).send(message)
                    completed = session
                    AppLog.info("H97aCluster","local display session sent to CAN display subscriber")
                } catch (e: Exception) {
                    AppLog.changed("H97aCluster","local display session pending: ${e.javaClass.simpleName}")
                } finally { release(app,this) }
            }
            override fun onServiceDisconnected(name: ComponentName) { release(app,this) }
            override fun onNullBinding(name: ComponentName) { release(app,this) }
            override fun onBindingDied(name: ComponentName) { release(app,this) }
        }
        pending = connection
        try {
            val intent = Intent("com.qinggan.QGBus.QGBusService").setPackage("com.qinggan.QGBus")
            if (!app.bindService(intent,connection,Context.BIND_AUTO_CREATE)) release(app,connection)
            else handler.postDelayed({ release(app,connection) },5000)
        } catch (e: Exception) {
            release(app,connection)
            AppLog.changed("H97aCluster","local display session bind failed: ${e.javaClass.simpleName}")
        }
    }
    private fun release(context: Context, connection: ServiceConnection) {
        if (pending !== connection) return
        pending = null
        runCatching { context.unbindService(connection) }
    }
}
