package com.abrar.voyahiran.feature.remote.install

import android.content.Context
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow

internal object TBoxInstallJob {
    data class State(val running:Boolean=false,val progress:Int=0,val complete:Boolean=false,val error:String?=null)
    private val scope=CoroutineScope(SupervisorJob()+Dispatchers.IO)
    private val mutable=MutableStateFlow(State())
    val state=mutable.asStateFlow()
    @Synchronized fun start(context:Context) {
        if(mutable.value.running)return
        mutable.value=State(running=true)
        val app=context.applicationContext
        scope.launch {
            try {
                TBoxTransport(app).use {transport ->transport.connect();transport.install {mutable.value=State(running=true,progress=it)}}
                mutable.value=State(progress=100,complete=true)
            } catch(e:Exception) {
                val code=e.message?.takeIf {Regex("I[0-9]{3}").matches(it)} ?: "I190"
                mutable.value=State(error=code)
            }
        }
    }
}
