package com.abrar.voyahiran.core.bridge

import android.os.Process
import com.abrar.voyahiran.core.logging.AppLog
import com.abrar.voyahiran.core.shell.CommandResult
import com.abrar.voyahiran.core.shell.ProcessCommandRunner
import java.io.DataInputStream
import java.io.DataOutputStream
import java.io.File
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.util.concurrent.ArrayBlockingQueue
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit

/** Started by init using app_process, not an exported Android component. */
object BridgeServer {
    // Long-poll CAN watches must never occupy the command workers. Both launchers
    // can wait for two seconds at once; the old two-worker pool then dropped taps.
    private val watchPool=ThreadPoolExecutor(2,2,0,TimeUnit.SECONDS,ArrayBlockingQueue<Runnable>(2))
    private val roa = RoaHookManager()
    private val neshan = NeshanHookManager()
    @JvmStatic fun main(args: Array<String>) {
        check(Process.myUid() == 0) { "Bridge must be started by the installer/init as root" }
        BridgeSystemLiveness.start()
        val token = File("/data/local/tmp/voyahiran-bridge/bridge.token").readText().trim()
        check(token.matches(Regex("[a-f0-9]{64}")))
        val runner = ProcessCommandRunner(useBridge = false)
        SystemLoggingControl.restoreAtBoot()
        LocalProfileTest.startAtBoot()
        // App stopping is suspended pending vehicle tests; boost controls system logging only.
        roa.start()
        neshan.start()
        AppleMusicHookManager().start()
        OemNavigationManager.start()
        LauncherBackdropBridge.start()
        MicrogAutoSetup.start()
        val execution = java.util.concurrent.locks.ReentrantLock()
        DowAmbientBridge.start(comfortLocks.dow)
        val pool = ThreadPoolExecutor(4, 4, 0, TimeUnit.SECONDS, ArrayBlockingQueue<Runnable>(16))
        ServerSocket(BridgePolicy.PORT, 8, InetAddress.getByName("127.0.0.1")).use { server ->
            AppLog.info("BridgeServer", "ready protocol=1 uid=${Process.myUid()} port=${BridgePolicy.PORT}")
            H97aStartupWatchdog.start()
            while (true) {
                val socket = server.accept()
                try { pool.execute { handle(socket, token, runner, execution) } }
                catch (_: java.util.concurrent.RejectedExecutionException) { socket.close() }
            }
        }
    }

    private val workLanes = BridgeWorkLanes()

    private val comfortLocks = ComfortExecutionLocks()

    private fun handle(socket: Socket, token: String, runner: ProcessCommandRunner, execution: java.util.concurrent.locks.ReentrantLock, prepared: BridgeRequest? = null) {
        var handedOff=false
        try {
            try {
                socket.soTimeout = 3000
                val input = DataInputStream(socket.getInputStream())
                val output = DataOutputStream(socket.getOutputStream())
                val parsed = prepared ?: BridgeProtocol.read(input, token)
                if (prepared == null) {
                    val resolved = BridgePolicy.resolve(parsed.arguments, android.os.Build.VERSION.SDK_INT)
                    try {
                        workLanes.execute(resolved, Runnable { handle(socket, token, runner, execution, parsed) })
                        handedOff = true
                    } catch (_: java.util.concurrent.RejectedExecutionException) {
                        reply(output, parsed.id, CommandResult(75, "Bridge busy; no command executed"))
                    }
                    return
                }
                val request = parsed.id
                val command = BridgePolicy.resolve(parsed.arguments, android.os.Build.VERSION.SDK_INT)
                val operationLock = if (workLanes.isDisplay(command?.firstOrNull().orEmpty())) workLanes.displayLock else comfortLocks.forOperation(command?.firstOrNull().orEmpty(), execution)
                if(command!=null && command.firstOrNull()=="launcher-vehicle" && command.getOrNull(1) in listOf("watch","watch-central","watch-passenger")) {
                    try {
                        watchPool.execute {
                            socket.use {
                                try {reply(output,request,LauncherVehicleBridge.execute(command[1],command[2]))}
                                catch(e:Exception){AppLog.error("BridgeServer","watch failed",e)}
                            }
                        }
                        handedOff=true
                    } catch(_:java.util.concurrent.RejectedExecutionException) {
                        reply(output,request,CommandResult(75,"Bridge busy; no command executed"))
                    }
                    return
                }
                val result = if (command == null) CommandResult(126, "Operation denied")
                // Display ACK polling must not hold up vehicle/startup commands.
                else if (command.first() == "app-display") AppDisplayBridge.set(command[1] == "enable")
                else if (command.first() == "app-density") AppDensityBridge.set(command[1])
                else if (command.first() == "app-density-package") AppDensityBridge.setPackage(command[1], command[2])
                else if (command.first() == "app-theme") AppThemeBridge.set(command[1])
                // A Back press must not wait behind long vehicle operations. Its DOWN/UP pair
                // has a separate lock and cannot change a task's display or global focus.
                else if (command == listOf("steering-back", "center")) LegacySteeringBack.press()
                else if(command.first()=="launcher-vehicle" && command[1] in listOf("read","refresh","telemetry")) LauncherVehicleBridge.execute(command[1],command.getOrElse(2){""})
                else if(command==listOf("launcher-vehicle","audio","read")) LauncherVehicleBridge.execute("audio","read")
                else if (command.first()=="neshan-direct" && command.getOrNull(1) in listOf("follow","route-driving","route-start")) neshan.uiAction(command[1],command.getOrNull(2)?.toIntOrNull())
                else if (command.take(2) == listOf("neshan-direct", "free-driving")) neshan.freeDriving(command.getOrNull(2)?.toIntOrNull())
                else if (command.take(2) == listOf("neshan-direct", "recenter")) neshan.recenter(command.getOrNull(2)?.toIntOrNull())
                else if (command.first() == "cluster-h97a") H97aClusterBridge.command(command[1])
                else if (command.first() == "cluster-music") ClusterMusicBridge.command(command[1])
                else if (command.first() == "launcher-startup") LauncherStartupBridge.open()
                else if (command.first() == "cluster-map") ClusterMapBridge.command(command[1],command[2])
                // Renewals must not be rejected while a map/vehicle operation owns the mutation lock.
                // Subscription session writes have their own serialization, and do not move tasks.
                else if (command.first() == "subscription-session") BridgeSubscriptionSession.update(command[1].toInt())
                else if (command.first() == "subscription-vip-session") BridgeSubscriptionSession.updateVip(command[1].toInt(), command[2].toInt())
                else if (!operationLock.tryLock()) CommandResult(75, "Bridge busy; no command executed")
                else try {
                    AppLog.info("BridgeServer", "request=$request operation=${command.first()} accepted")
                    when (command.first()) {
                        "launcher-drawer" -> LauncherAppsBridge.execute(command)
                        "launcher-vehicle" -> LauncherVehicleBridge.execute(command[1],command.getOrElse(2){""})
                        "passenger-comfort" -> PassengerComfortBridge.execute(command[1],command[2])
                        "uninstall-user-app", "force-stop-user-app" -> {
                            val inventory = runner.run(listOf("/system/bin/pm", "list", "packages", "-3", "--user", "0"), 15)
                            if (inventory.exitCode != 0 || inventory.timedOut ||
                                inventory.output.lineSequence().none { it.trim() == "package:" + command[1] })
                                CommandResult(126, "Not a removable user application")
                            else if (command.first() == "force-stop-user-app")
                                runner.run(listOf("/system/bin/am", "force-stop", "--user", "0", command[1]), parsed.timeout)
                            else runner.run(listOf("/system/bin/pm", "uninstall", "--user", "0", command[1]), parsed.timeout)
                        }
                        "launcher-map-theme", "launcher-map-clean", "launcher-map", "launcher-map-claim", "launcher-map-status", "launcher-map-geometry", "launcher-map-frame", "launcher-map-release", "launcher-map-route" -> LauncherMapBridge.execute(command)
                        "launcher-home" -> {
                            val enable=command[1]=="enable" && BridgeSubscriptionSession.vipActive
                            val access=if(enable && android.os.Build.VERSION.SDK_INT==28) runner.run(LauncherDrawerAccess.arguments,5) else CommandResult(0,"")
                            if(access.exitCode!=0 || access.timedOut) access else runner.run(listOf("/system/bin/settings","put","global","voyah_iran_launcher_home",if(enable)"1" else "0"),3).also {
                                if(it.exitCode==0 && !it.timedOut) LauncherAppsBridge.enabledForLegacy=enable
                            }
                        }
                        "music-startup-volume" -> CommandResult(0,LauncherAudioBridge.startupVolume(command[1].toInt()).toString())
                        "music-startup-hide" -> MusicStartupWindow.hide(command[1])
                        "music-launch-window" -> MusicLaunchGuard.execute(command)
                        "raha-phone" -> OemPhoneBridge.execute(command)
                        "local-profile-test" -> LocalProfileTest.execute(command[1])
                        "apollo-capability" -> ApolloCapability.read()
                        "avm-turn" -> AvmTurnBridge.execute(command[1])
                        "sunshade-departure" -> RahaVehicleBridge.closeSunshadeOnDeparture()
                        "dow-light" -> DowAmbientBridge.command(command[1])
                        "sunshade-ready" -> RahaVehicleBridge.openSunshadeOnReady()
                        "aeb-memory" -> AebMemoryBridge.apply(command[1].toInt())
                        "energy-mode-memory" -> EnergyModeMemoryBridge.apply(command[1].toInt())
                        "pedestrian-memory" -> PedestrianMemoryBridge.apply(command[1].toInt())
                        "apollo-test-read" -> ApolloExperimentBridge.execute()
                        "apollo-test-set" -> ApolloExperimentBridge.execute(command[1], command[2].toInt())
                        "apollo-feature" -> ApolloBundle.setFeature(command[1], command[2] == "on")
                        "apollo-reconcile" -> ApolloBundle.reconcile(command[1].toInt())
                        "apollo-state" -> ApolloBundle.apply(command[1].toInt())
                        "system-logging" -> SystemLoggingControl.command(command[1])
                        "neshan-direct" -> neshan.command(command[1],command.getOrNull(2)?.toIntOrNull())
                        "neshan-theme-android" -> NeshanThemeBridge.execute()
                        "cluster-navigation" -> OemClusterNavigation.command(command)
                        "subscription-vin" -> VehicleIdentity.read()
                        "raha-command" -> RahaVehicleBridge.execute(command[1], command[2])
                        "raha-seat-ui" -> OemSeatPopup.show()
                        "screen-swap-runtime" -> OemScreenSwapManager.command(command[1])
                        "roa-hook" -> roa.command(command[1])
                        "roa-config" -> RearCameraConfiguration.enable()
                        else -> runner.run(command, parsed.timeout)
                    }
                } finally { operationLock.unlock() }
                reply(output,request,result)
            } catch (error: Exception) {
                AppLog.error("BridgeServer", "request-failed no-replay", error)
            }
        } finally {if(!handedOff)socket.close()}
    }
    private fun reply(output:DataOutputStream,request:String,result:CommandResult){
        output.writeInt(BridgePolicy.MAGIC)
        output.writeUTF(request)
        output.writeInt(result.exitCode)
        output.writeUTF(result.output.take(8000))
        output.writeBoolean(result.timedOut)
        output.flush()
    }
}

