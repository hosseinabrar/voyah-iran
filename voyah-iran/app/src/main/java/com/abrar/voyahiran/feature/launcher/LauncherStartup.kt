package com.abrar.voyahiran.feature.launcher

import android.content.Context
import com.abrar.voyahiran.VoyahIranApplication
import com.abrar.voyahiran.core.logging.AppLog
import com.abrar.voyahiran.core.shell.ProcessCommandRunner
import kotlinx.coroutines.*

/** Initial HOME does not depend on injection into the factory launcher. */
internal object LauncherStartup {
    private val scope=CoroutineScope(SupervisorJob()+Dispatchers.IO)
    private var job: Job?=null
    @Volatile private var completed=false
    @Synchronized fun request(context: Context) {
        val app=context.applicationContext as VoyahIranApplication
        LauncherStartupTrace.record(app,"request enabled=${LauncherPreferences.enabled(app)} vip=${app.subscriptions.vipAllowed} completed=$completed running=${job?.isActive}")
        if(completed || job?.isActive==true || !LauncherPreferences.enabled(app) || !app.subscriptions.vipAllowed)return
        job=scope.launch {
            repeat(180) {
                if(!LauncherPreferences.enabled(app) || !app.subscriptions.vipAllowed)return@launch
                val result=try { ProcessCommandRunner().run(listOf("su","0","launcher-startup"),5) }
                catch(e:CancellationException) {throw e}
                catch(e:Exception) {
                    AppLog.error("LauncherStartup","Startup attempt failed; retrying",e)
                    delay(1000)
                    return@repeat
                }
                LauncherStartupTrace.record(app,"attempt=$it exit=${result.exitCode} timeout=${result.timedOut} ${result.output}")
                if(result.exitCode==0 && !result.timedOut) {
                    completed=true
                    AppLog.info("LauncherStartup",result.output)
                    return@launch
                }
                AppLog.changed("LauncherStartup","direct launch pending: ${result.output}")
                delay(500)
            }
        }
    }
}
