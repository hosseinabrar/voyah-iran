package com.abrar.voyahiran.feature.subscription

import android.content.Context
import android.content.Intent
import com.abrar.voyahiran.VoyahIranApplication
import com.abrar.voyahiran.core.logging.AppLog
import com.abrar.voyahiran.core.shell.ProcessCommandRunner
import com.abrar.voyahiran.feature.steering.service.StarBackService
import com.abrar.voyahiran.feature.drivememory.service.DriveMemoryService
import com.abrar.voyahiran.feature.voice.RahaService
import com.abrar.voyahiran.feature.voice.VoicePreferences
import kotlinx.coroutines.*
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

enum class SubscriptionStatus { CHECKING, ACTIVE, OFFLINE, BLOCKED, VEHICLE_UNAVAILABLE }
class SubscriptionManager(private val app: VoyahIranApplication) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private val repository = SubscriptionRepository(app)
    private val wake = Channel<Unit>(Channel.CONFLATED)
    private val remoteWake = Channel<Unit>(Channel.CONFLATED)
    private val runtimeWake = Channel<Unit>(Channel.CONFLATED)
    private val runtimeLock = Mutex()
    /** Wake renewals use the already verified grant, never DNS/HTTP or feature provisioning. */
    fun screenAwake() {
        start()
        AppLog.info("LauncherWake", "Immediate local runtime renewal requested")
        runtimeWake.trySend(Unit)
    }
    private var started = false
    @Volatile private var grant: SubscriptionGrant? = null
    @Volatile private var denied = false
    private var announced = false
    private val mutable = MutableStateFlow(SubscriptionStatus.CHECKING)
    val state = mutable.asStateFlow()
    private val vipMutable = MutableStateFlow(false)
    val vipState = vipMutable.asStateFlow()
    private val remoteMutable = MutableStateFlow(false)
    val remoteState = remoteMutable.asStateFlow()
    val remoteAllowed: Boolean get() = allowed && grant?.remoteAccess == true
    val allowed: Boolean get() = SubscriptionAccessPolicy.allowed(grant,repository.now(),denied)
    val vipAllowed: Boolean get() = SubscriptionAccessPolicy.vipAllowed(grant,repository.now(),denied)
    fun refresh() {
        if (!allowed && !denied) mutable.value = SubscriptionStatus.CHECKING
        start()
        wake.trySend(Unit)
    }
    @Synchronized fun start() {
        if(started) return
        started = true
        scope.launch { while(isActive) { if(grant != null || denied) syncRemote(); withTimeoutOrNull(30_000) { remoteWake.receive() } } }
        scope.launch {
            while (isActive) {
                var retry=30_000L
                try {
                    // Initial VIN/token validation belongs to the initialization loop below.
                    if (grant != null || denied) updateRuntimeSession()
                } catch (e: CancellationException) { throw e }
                catch (e: Exception) { retry=1000L;AppLog.error("Subscription", "Runtime heartbeat failed; retry in 1s", e) }
                withTimeoutOrNull(retry) { runtimeWake.receive() }
            }
        }
        // Independent of network renewal/VIN calls; one serialized bundle-only check per 10 s.
        scope.launch(Dispatchers.IO) {
            while (isActive) {
                delay(10_000)
                try { com.abrar.voyahiran.feature.apollo.data.ApolloControl.sync(app, verify = true) }
                catch (e: CancellationException) { throw e }
                catch (e: Exception) { AppLog.error("Apollo", "Periodic reconciliation failed; retry in 10 seconds", e) }
            }
        }
        scope.launch(Dispatchers.IO) {
            while (isActive) {
                try { com.abrar.voyahiran.feature.apollo.data.AvmTurnControl.update(app, "read") }
                catch (e: CancellationException) { throw e }
                catch (e: Exception) { AppLog.error("AvmTurn", "Startup/runtime sync failed", e) }
                delay(10_000)
            }
        }
        scope.launch {
            var vin: String? = null
            var nextRefresh = 0L
            var retries = 0
            var wasAllowed = false
            var previousVip: Boolean? = null
            while(isActive) {
                var initializationFailed = false
                val nowElapsed = android.os.SystemClock.elapsedRealtime()
                try {
                    if(vin == null) {
                        vin = withContext(Dispatchers.IO) { repository.readVin() }
                        grant = withContext(Dispatchers.IO) { repository.cached(vin) }
                        denied = repository.blocked()
                    }
                    vipMutable.value = vipAllowed
                    remoteMutable.value = remoteAllowed
                    remoteWake.trySend(Unit)
                    // A valid local grant unlocks features before waiting for the network.
                    if(allowed && !wasAllowed) {
                        updateRuntimeSession()
                        wasAllowed=startFeatures()
                        if (wasAllowed) previousVip=vipAllowed
                        if(wasAllowed) { mutable.value=SubscriptionStatus.ACTIVE; announced=false }
                        else {
                            // Do not let DNS/HTTP renewal block retrying local startup.
                            // Recheck grant expiry and the runtime session on every retry.
                            delay(100)
                            continue
                        }
                    }
                    syncApollo() // Apply local Voyah Iran subscription state before waiting for the network.
                    if(!allowed && wasAllowed) nextRefresh=0
                    if(nowElapsed >= nextRefresh) {
                        if(!allowed) mutable.value = if(denied) SubscriptionStatus.BLOCKED else SubscriptionStatus.CHECKING
                        if(!allowed) announce()
                        try {
                            grant = withContext(Dispatchers.IO) { repository.renew(vin) }
                            denied = false; retries=0; nextRefresh=nowElapsed+6*60*60*1000L
                            AppLog.info("Subscription", "signed grant accepted expiresAt=${grant!!.expiresAt}")
                        } catch(e: Exception) {
                            if(e is CancellationException) throw e
                            denied = repository.blocked()
                            retries=(retries+1).coerceAtMost(5)
                            nextRefresh=nowElapsed+(if(allowed) 300000L else 30000L)*retries
                            mutable.value=if(denied) SubscriptionStatus.BLOCKED else if(allowed && wasAllowed) SubscriptionStatus.ACTIVE else SubscriptionStatus.OFFLINE
                            AppLog.info("Subscription", "refresh failed type=${e.javaClass.simpleName} active=$allowed blocked=$denied retry=$retries")
                        }
                    }
                    updateRuntimeSession()
                    if (previousVip != vipAllowed) {
                        wasAllowed = false
                        if (!vipAllowed) {
                            app.stopService(Intent(app,RahaService::class.java))
                            app.stopService(Intent(app,DriveMemoryService::class.java))
                            app.driveMemoryController.detach()
                        }
                        previousVip = vipAllowed
                    }
                    vipMutable.value = vipAllowed
                    remoteMutable.value = remoteAllowed
                    remoteWake.trySend(Unit)
                    if(allowed) {
                        if(!wasAllowed) wasAllowed=startFeatures()
                        if(wasAllowed) { mutable.value=SubscriptionStatus.ACTIVE; announced=false }
                        else mutable.value=SubscriptionStatus.VEHICLE_UNAVAILABLE
                        withContext(Dispatchers.IO) { repository.checkpoint() }
                    } else if(mutable.value==SubscriptionStatus.ACTIVE) mutable.value=SubscriptionStatus.OFFLINE
                } catch(e: Exception) {
                    if(e is CancellationException) throw e
                    mutable.value=SubscriptionStatus.VEHICLE_UNAVAILABLE
                    initializationFailed = true
                    AppLog.error("Subscription", "VIN or runtime initialization failed", e)
                }
                syncApollo()
                try {
                    withContext(Dispatchers.IO) { com.abrar.voyahiran.feature.keyboard.data.KeyboardVipControl.sync(app) }
                } catch (e: CancellationException) { throw e }
                catch (e: Exception) { AppLog.error("Keyboard", "VIP reconciliation failed; will retry", e) }
                vipMutable.value = vipAllowed
                    remoteMutable.value = remoteAllowed
                    remoteWake.trySend(Unit)
                if(!allowed) {
                    if(wasAllowed) { app.stopService(Intent(app,RahaService::class.java)); app.stopService(Intent(app,DriveMemoryService::class.java)); wasAllowed=false }
                    // Restore the star button even if the previous app process died with a recovery journal.
                    if(app.starBackup.read()!=null) StarBackService.request(app,StarBackService.RESUME)
                    announce()
                }
                val forced=withTimeoutOrNull(if(initializationFailed || vin==null || (allowed && !wasAllowed)) 100L else 30000L) { wake.receive(); true } == true
                if(forced)nextRefresh=0
            }
        }
    }
    private suspend fun syncRemote() {
        val value = remoteAllowed to (grant?.expiresAt ?: 0L)
        try {
            withContext(Dispatchers.IO) {
                com.abrar.voyahiran.feature.remote.RemoteApi.call(org.json.JSONObject()
                    .put("action","entitlement").put("remoteAccess",value.first).put("expires",value.second)
                    .put("subscriptionToken",if(value.first) repository.remotePairingToken() else ""))
            }
        } catch(e: CancellationException) { throw e }
        catch(e: Exception) { AppLog.info("Remote","Entitlement sync pending: ${e.javaClass.simpleName}") }
    }
    private suspend fun syncApollo() {
        try {
            withContext(Dispatchers.IO) { com.abrar.voyahiran.feature.apollo.data.ApolloControl.sync(app) }
        } catch (e: Exception) {
            if (e is CancellationException) throw e
            AppLog.error("Apollo", "Subscription/startup sync failed; will retry", e)
        }
    }
    private suspend fun announce() {
        if(announced) return
        val result=withContext(Dispatchers.IO) { ProcessCommandRunner().run(listOf("su","0","subscription-ui","open"),5) }
        announced=result.exitCode==0
    }
    private suspend fun updateRuntimeSession() = runtimeLock.withLock {
        val seconds=if(allowed) (grant!!.expiresAt-repository.now()).coerceIn(0,90).toInt() else 0
        val result=withContext(Dispatchers.IO) { ProcessCommandRunner().run(listOf("su","0","subscription-session",seconds.toString()),3) }
        check(!result.timedOut && result.exitCode == 0) {
            "Runtime session was not accepted: ${result.output}"
        }
        val vipResult=withContext(Dispatchers.IO) { ProcessCommandRunner().run(listOf("su","0","subscription-vip-session",if(vipAllowed) seconds.toString() else "0", if(vipAllowed) (grant!!.expiresAt-repository.now()).coerceIn(0,34560000).toString() else "0"),3) }
        check(!vipResult.timedOut && vipResult.exitCode == 0) { "VIP runtime session was not accepted" }
    }
    private suspend fun startFeatures(): Boolean = try {
        com.abrar.voyahiran.feature.launcher.LauncherStartup.request(app)
        try { com.abrar.voyahiran.feature.launcher.LauncherPreferences.provision(vipAllowed && com.abrar.voyahiran.feature.launcher.LauncherPreferences.enabled(app)) }
        catch (e: Exception) { if(e is CancellationException) throw e; AppLog.error("Launcher", "startup provisioning failed", e) }
        if(app.starBackup.desired || app.starBackup.read()!=null) StarBackService.request(app,StarBackService.RESUME)
        // A failed read before registration may have left this shared controller running.
        // Reset its connection so start() re-arms the saved restore targets.
        app.driveMemoryController.detach()
        if(app.driveMemoryController.hasActiveMemory) DriveMemoryService.request(app,DriveMemoryService.RESUME)
        if(vipAllowed && VoicePreferences(app).enabled) withContext(Dispatchers.IO) {
            val result = ProcessCommandRunner().run(listOf("su","0","raha-service","start"),5)
            check(result.exitCode == 0 && !result.timedOut) {
                "Raha startup not accepted: exit=${result.exitCode} ${result.output}"
            }
        }
        try { com.abrar.voyahiran.feature.media.MediaControl.provision(app) }
        catch (e: Exception) {
            if (e is CancellationException) throw e
            AppLog.error("SteeringMedia", "startup access failed", e)
        }
        try { com.abrar.voyahiran.feature.navigation.NavigationPreferences.provision(app) }
        catch (e: Exception) {
            if (e is CancellationException) throw e
            AppLog.error("NeshanDriving", "startup access failed", e)
        }
        AppLog.info("Subscription", "startup features dispatched after runtime session accepted")
        true
    } catch(e: Exception) {
        if(e is CancellationException) throw e
        AppLog.info("Subscription","Feature startup deferred: ${e.javaClass.simpleName}: ${e.message}")
        false
    }
}
