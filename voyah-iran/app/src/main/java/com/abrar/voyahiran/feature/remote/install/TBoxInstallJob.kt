package com.abrar.voyahiran.feature.remote.install

import android.content.Context
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow

internal object TBoxInstallJob {
    data class State(val running:Boolean=false,val progress:Int=0,val complete:Boolean=false,val error:String?=null,val stage:TBoxInstallStage=TBoxInstallStage.CONNECTING)
    private val scope=CoroutineScope(SupervisorJob()+Dispatchers.IO)
    private val mutable=MutableStateFlow(State())
    val state=mutable.asStateFlow()
    @Synchronized fun start(context:Context) {
        if(mutable.value.running)return
        mutable.value=State(running=true)
        val app=context.applicationContext
        java.io.File(app.filesDir,"tbox-install-device-error.txt").delete()
        java.io.File(app.filesDir,"tbox-install-last-error.txt").delete()
        scope.launch {
            try {
                TBoxTransport(app).use {transport ->transport.connect();transport.install {percent,stage ->mutable.value=State(running=true,progress=percent,stage=stage)}}
                mutable.value=State(progress=100,complete=true)
            } catch(e:Exception) {
                val code=generateSequence<Throwable>(e){it.cause}.mapNotNull {it.message?.takeIf {m ->Regex("I[0-9]{3}").matches(m)}}.firstOrNull()
                    ?: when(e) {
                        is java.net.SocketTimeoutException -> "I303"
                        is java.io.IOException, is com.jcraft.jsch.SftpException -> "I304"
                        else -> "I190"
                    }
                // Compact local diagnostics: no commands, keys, payload or personal data.
                val frames=generateSequence<Throwable>(e){it.cause}.take(4).joinToString("\n") { cause ->
                    cause.javaClass.simpleName+":"+cause.stackTrace.take(6).joinToString("|") { "${it.className}.${it.methodName}:${it.lineNumber}" }
                }
                val detail="${mutable.value.stage.name}:${mutable.value.progress}:$code\n$frames"
                android.util.Log.e("VIInstall",detail)
                java.io.File(app.filesDir,"tbox-install-last-error.txt").runCatching {writeText(detail)}
                mutable.value=State(error=code)
            }
        }
    }
}
