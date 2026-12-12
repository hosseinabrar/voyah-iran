package com.abrar.voyahiran.core.bridge

import android.content.ComponentName
import com.abrar.voyahiran.core.shell.CommandResult
import com.abrar.voyahiran.core.shell.ProcessCommandRunner

internal object LauncherStartupBridge {
    private val policy=LauncherStartupPolicy()
    @Synchronized fun open(): CommandResult {
        if(!BridgeSubscriptionSession.vipActive)return CommandResult(75,"Waiting for local VIP session")
        val bootComplete=Class.forName("android.os.SystemProperties")
            .getMethod("get",String::class.java).invoke(null,"sys.boot_completed")=="1"
        if(!bootComplete)return CommandResult(75,"Waiting for Android boot completion")
        val modern=android.os.Build.VERSION.SDK_INT>=29
        val owner=Class.forName(if(modern)"android.app.ActivityTaskManager" else "android.app.ActivityManager")
        val type=Class.forName(if(modern)"android.app.IActivityTaskManager" else "android.app.IActivityManager")
        val api=owner.getMethod("getService").invoke(null)
        val stacks=type.getMethod("getAllStackInfos").invoke(api) as List<*>
        val reports=mutableListOf<String>()
        var ready=0
        for(display in listOf(0,1)) {
            val activity=if(display==0)"VoyahLauncherActivity" else "PassengerLauncherActivity"
            val visible=stacks.filterNotNull().filter {
                it.javaClass.getField("displayId").getInt(it)==display && it.javaClass.getField("visible").getBoolean(it)
            }.map {it.javaClass.getField("topActivity").get(it) as? ComponentName}
            fun ours(c:ComponentName?)=c?.packageName=="com.abrar.voyahiran" && c.className=="com.abrar.voyahiran.feature.launcher.$activity"
            // A visible camera/other app or an unknown foreground defers startup.
            // Never turn this temporary observation into permanent completion.
            val surface=when {
                display==1 && PassengerDisplayPower.isOff() -> LauncherStartupPolicy.Surface.POWERED_OFF
                visible.isEmpty() || visible.any {it==null} -> LauncherStartupPolicy.Surface.UNKNOWN
                visible.any {it?.packageName!="com.qinggan.app.launcher" && !ours(it)} -> LauncherStartupPolicy.Surface.OTHER
                ours(visible.first()) -> LauncherStartupPolicy.Surface.OUR_HOME
                else -> LauncherStartupPolicy.Surface.FACTORY_HOME
            }
            val action=policy.observe(display,surface,android.os.SystemClock.elapsedRealtime())
            reports.add("display=$display surface=$surface action=$action")
            if(action==LauncherStartupPolicy.Action.READY)ready++
            if(action!=LauncherStartupPolicy.Action.START)continue
            val result=ProcessCommandRunner(useBridge=false).run(listOf("/system/bin/am","start","--user","0","--display",display.toString(),
                "-f",(android.content.Intent.FLAG_ACTIVITY_NEW_TASK or android.content.Intent.FLAG_ACTIVITY_CLEAR_TOP).toString(),
                "-n","com.abrar.voyahiran/.feature.launcher.$activity"),2)
            // Acceptance by ActivityManager does not prove that the window survived boot.
            reports.add("display=$display ${result.output}")
        }
        return CommandResult(if(ready==2)0 else 75,reports.joinToString("\n"))
    }
}
