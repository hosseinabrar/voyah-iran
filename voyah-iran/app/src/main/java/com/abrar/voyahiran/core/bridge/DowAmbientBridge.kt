package com.abrar.voyahiran.core.bridge

import android.os.Binder
import android.os.Parcel
import android.os.SystemClock
import android.util.AtomicFile
import com.abrar.voyahiran.core.logging.AppLog
import com.abrar.voyahiran.core.shell.CommandResult
import com.abrar.voyahiran.feature.dow.*
import org.json.JSONObject
import java.io.File
import java.util.concurrent.locks.ReentrantLock
import java.util.concurrent.locks.LockSupport

/** Resident worker: no shell/bridge requests per pulse; shares the dedicated DOW command lock. */
internal object DowAmbientBridge {
    @Volatile private var until = 0L
    private val manualTest = DowManualTest() // Accessed under the bridge execution lock.
    @Volatile private var status = "idle"
    @Volatile private var source: Source? = null
    @Volatile private var reader: Thread? = null
    @Volatile private var writer: Thread? = null
    private var engine: DowAmbientEngine? = null
    private var doorOnly = true

    // Only the reader does periodic CAN polling. Only the writer owns the engine,
    // journal and lighting output. A new connection gets its own callback and sample.
    private class Source(val sdk: RahaVehicleBridge.OemSession) : Binder() {
        val inputs = DowInputs()
        @Volatile var phase: DowAmbientBundle.Phase? = null
        @Volatile var confirmed: DowAmbientBundle.Phase? = null
        val identity = sdk.stateIdentity("DOW_STATE")
        @Volatile var failure: Exception? = null

        override fun onTransact(code: Int, data: Parcel, reply: Parcel?, flags: Int): Boolean {
            if (code == INTERFACE_TRANSACTION) { reply?.writeString("com.qinggan.canbus.ICanBusServiceCallback"); return true }
            data.enforceInterface("com.qinggan.canbus.ICanBusServiceCallback")
            if (source !== this) return true
            when (code) {
                0x27, 0x1 -> LockSupport.unpark(reader) // ACC or door
                0x24 -> if (data.readInt() != 0) {
                    val ordinal = data.readInt()
                    val id = data.readInt()
                    if (identity.first == ordinal && identity.second == id) {
                        if (data.dataAvail() >= 4) {
                            inputs.warning(data.readInt(), SystemClock.elapsedRealtime())
                            LockSupport.unpark(writer)
                        } else LockSupport.unpark(reader)
                    }
                }
            }
            return true
        }
    }

    private fun sampleLoop() {
        while (true) {
            val current = source
            if (current == null || current.failure != null) {
                LockSupport.park()
                continue
            }
            try {
                val start = current.inputs.revision
                val at = SystemClock.elapsedRealtime()
                val sdk = current.sdk
                current.inputs.publish(start, DowInputs.Sample(at,
                    sdk.acc().takeIf { it == 0 || it == 2 },
                    sdk.vehicle("DOW_STATE").takeIf { it in 0..7 },
                    sdk.driverDoor().takeIf { it in 0..1 }))
            } catch (e: Exception) { current.failure = e }
            LockSupport.unpark(writer)
            val phase = current.phase
            if (phase != null && SystemClock.elapsedRealtime() - phase.sentAt in 0L..DowAmbientBundle.PHASE_VALID_MS) {
                // Failure of optional light feedback must not disconnect CAN.
                current.confirmed = try {
                    phase.takeIf { it.matches { key -> current.sdk.vehicle("VEHICLE_AMBIENT_LIGHT_$key") } }
                } catch (_: Exception) { null }
            }
            LockSupport.parkNanos(200_000_000L)
        }
    }

    private fun disconnect() {
        val old = source ?: return
        source = null
        runCatching { old.sdk.watch(old, false) }
    }

    fun command(value: String): CommandResult {
        if (value == "test-stop") {
            manualTest.stop()
            LockSupport.unpark(writer)
            return CommandResult(0, "DOW_TEST_STOPPED; real warnings remain active")
        }
        if (value == "test-start") {
            if (!BridgeSubscriptionSession.vipActive) return CommandResult(126, "VIP inactive")
            val vehicle = source?.sdk ?: RahaVehicleBridge.OemSession()
            if (!manualTest.start(SystemClock.elapsedRealtime(), BridgeSubscriptionSession.vipActive, vehicle.acc(), vehicle.speed()))
                return CommandResult(126, "Manual test requires powered stationary vehicle")
            LockSupport.unpark(writer)
            return CommandResult(0, "DOW_TEST_STARTED; expires in 10 seconds")
        }
        if (value == "enable" || value == "enable-always") {
            if (!BridgeSubscriptionSession.vipActive) return CommandResult(126, "VIP inactive")
            until = SystemClock.elapsedRealtime() + 15_000
            doorOnly = value != "enable-always"
            LockSupport.unpark(reader)
        } else if (value == "disable") until = 0
        else return CommandResult(0, status)
        LockSupport.unpark(writer)
        return CommandResult(0, "DOW_ACCEPTED")
    }
    fun start(lock: ReentrantLock) {
        reader = Thread(::sampleLoop, "voyah-dow-can").apply { isDaemon = true }
        writer = Thread({
            var retryAt = 0L
            while (true) {
                val now = SystemClock.elapsedRealtime()
                val delay = when {
                    now < retryAt -> retryAt - now
                    !lock.tryLock() -> 2L
                    else -> try {
                        step(now)
                    } catch (e: Throwable) {
                        if (e is ThreadDeath || e is VirtualMachineError) throw e
                        status = "error: " + (e.message ?: e.javaClass.simpleName)
                        AppLog.error("DowAmbient", "worker failed; original snapshot retained", e)
                        engine?.connectionLost()
                        disconnect()
                        retryAt = SystemClock.elapsedRealtime() + 5000
                        5000L
                    } finally { lock.unlock() }
                }
                // unpark also covers a signal arriving just before this wait.
                if (delay > 0) LockSupport.parkNanos(delay * 1_000_000L)
            }
        }, "voyah-dow-ambient").apply { isDaemon = true }
        reader!!.start()
        writer!!.start()
    }

    private fun step(now: Long): Long {
        val control = engine ?: DowAmbientEngine(Port(), Journal(), SystemClock::elapsedRealtime).also { engine = it }
        val entitled = BridgeSubscriptionSession.vipActive
        val automatic = now < until && entitled
        val testing = manualTest.pending(now, entitled)
        if (!automatic && !testing && control.journal?.pending != true && !control.flashing) {
            disconnect()
            status = "idle"
            return 1000
        }
        val current = source
        if (current == null) {
            val fresh = Source(RahaVehicleBridge.OemSession())
            fresh.sdk.watch(fresh, true)
            source = fresh
            LockSupport.unpark(reader)
            return 25
        }
        current.failure?.let { throw it }
        val sample = current.inputs.fresh(SystemClock.elapsedRealtime())
        val acc = sample?.acc
        val dow = sample?.state
        val door = sample?.door
        AppLog.changed("DowAmbient", "acc=$acc state=$dow driverDoor=$door doorOnly=$doorOnly trigger=3 EXPERIMENTAL")
        val manual = testing && sample != null && manualTest.active(now, entitled, acc, current.sdk.speed())
        val warning = manual || (automatic && DowContract.warningAllowed(dow, doorOnly, door))
        val wasFlashing = control.flashing
        val start = SystemClock.elapsedRealtime()
        control.tick(start, automatic || manual, acc, if (warning) DowContract.EXPERIMENTAL_WARNING else null) {
            // A clear, closure or loss of connectivity may arrive during snapshot/fsync.
            val at = SystemClock.elapsedRealtime()
            val latest = current.inputs.fresh(at)
            current.failure == null && latest?.acc != null && BridgeSubscriptionSession.vipActive &&
                ((manual && manualTest.active(at, true, latest.acc, current.sdk.speed())) ||
                 (at < until && DowContract.warningAllowed(latest.state, doorOnly, latest.door)))
        }
        val end = SystemClock.elapsedRealtime()
        if (control.flashing != wasFlashing || end - start >= 100)
            AppLog.info("DowAmbient", "flashing=${control.flashing} outputMs=${end-start}" +
                if (!manual && !wasFlashing && control.flashing && sample != null)
                    " sinceDowMs=${end-sample.warningAt} doorOnly=$doorOnly" else "")
        status = when {
            control.flashing -> "flashing"
            control.journal?.pending == true -> "restore-pending"
            else -> "listening"
        }
        val wait = control.waitMs(SystemClock.elapsedRealtime())
        return if (testing) minOf(25L, wait) else wait
    }

    private fun session() = checkNotNull(source).sdk
    private class Journal : AmbientStore {
        private val file = AtomicFile(File("/data/local/voyahiran-dow-ambient.json"))
        override fun read(): AmbientJournal? {
            if (!file.baseFile.exists() && !File(file.baseFile.path + ".bak").exists()) return null
            val json = JSONObject(file.openRead().use { it.readBytes().toString(Charsets.UTF_8) })
            check(json.getInt("version") == 1)
            val s = AmbientSnapshot(json.getInt("power"), json.getInt("music"), json.getInt("drive"),
                json.getInt("color"), json.getInt("brightness"))
            check(s.valid()) { "Invalid saved ambient state; refuse overwrite" }
            return AmbientJournal(s, json.getBoolean("pending"))
        }
        override fun write(value: AmbientJournal) {
            check(value.snapshot.valid())
            val s = value.snapshot
            val bytes = JSONObject().put("version", 1).put("pending", value.pending).put("power", s.power)
                .put("music", s.music).put("drive", s.drive).put("color", s.color).put("brightness", s.brightness)
                .toString().toByteArray()
            val stream = file.startWrite()
            try { stream.write(bytes); stream.fd.sync(); file.finishWrite(stream) }
            catch (e: Exception) { file.failWrite(stream); throw e }
        }
    }
    private class Port : AmbientPort {
        private val prefix = "VEHICLE_AMBIENT_LIGHT_"
        private fun drive(value: Int) = DowAmbientSettings.set(value)
        override fun snapshot() = AmbientSnapshot(
            session().vehicle(prefix + "SWITCH"), session().vehicle(prefix + "MUSICAL_RHYTHM_SWITCH"),
            DowAmbientSettings.read(), session().vehicle(prefix + "COLOR"), session().vehicle(prefix + "BRIGHTNESS_LEVEL"))
        override fun prepareRedWhileOff(current: AmbientSnapshot?) {
            val started = SystemClock.elapsedRealtime()
            check(BridgeSubscriptionSession.vipActive)
            // Driving synchronisation is an Android preference, not a CAN bundle field.
            if (current?.drive != 0) drive(0)
            session().writeAmbientBundle(DowAmbientBundle.warning(0))
            source?.phase = DowAmbientBundle.Phase(0, SystemClock.elapsedRealtime())
            LockSupport.unpark(reader)
            AppLog.info("DowAmbient", "red prepared while off elapsedMs=${SystemClock.elapsedRealtime() - started}")
        }
        override fun level(value: Int) {
            check(BridgeSubscriptionSession.vipActive)
            require(value == 0 || value == 10)
            val start = SystemClock.elapsedRealtime()
            val current = checkNotNull(source)
            val fields = DowAmbientBundle.pulse(value, current.phase, current.confirmed, start)
            current.sdk.writeAmbientBundle(fields)
            current.phase = DowAmbientBundle.Phase(value, SystemClock.elapsedRealtime())
            LockSupport.unpark(reader)
            val elapsed = SystemClock.elapsedRealtime() - start
            if (elapsed >= 50) AppLog.info("DowAmbient", "slow pulse level=$value binderMs=$elapsed")
        }
        override fun restore(snapshot: AmbientSnapshot) {
            check(snapshot.valid())
            source?.phase = null
            drive(snapshot.drive)
            session().writeAmbientBundle(DowAmbientBundle.restore(snapshot))
            AppLog.info("DowAmbient", "restore sent; awaiting feedback")
        }
        override fun confirmed(snapshot: AmbientSnapshot) = snapshot() == snapshot
    }
}
