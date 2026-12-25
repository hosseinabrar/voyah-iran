package com.abrar.voyahiran.feature.dow

/** Experimental trigger. 4 is an OEM fault, NOT a danger warning. Verify 3 on vehicle. */
object DowContract {
    const val EXPERIMENTAL_WARNING = 3
    const val STATE_ORDINAL = 0x386
    const val STATE_ID = 0x45f
    const val SWITCH_ORDINAL = 0x1dc
    const val SWITCH_ID = 0x2b6
    const val RED = 62 // OEM atm_color_62_01, #fa4550.
    fun warningAllowed(state: Int?, doorOnly: Boolean, driverDoor: Int?) =
        state == EXPERIMENTAL_WARNING && (!doorOnly || driverDoor == 1)
    /** 350 ms completely off, then 350 ms on at full brightness. */
    const val HALF_PERIOD_MS = 350L
    fun level(elapsed: Long): Int {
        val t = elapsed.coerceAtLeast(0) % (2 * HALF_PERIOD_MS)
        return if (t < HALF_PERIOD_MS) 0 else 10
    }
}
data class AmbientSnapshot(val power: Int, val music: Int, val drive: Int, val color: Int, val brightness: Int) {
    fun valid() = power in 1..2 && music in 1..2 && drive in 0..1 && color in 1..64 && brightness in 1..10
}
data class AmbientJournal(val snapshot: AmbientSnapshot, val pending: Boolean)
interface AmbientStore {
    fun read(): AmbientJournal?
    /** Must be durable before returning. Never overwrite the original during a warning. */
    fun write(value: AmbientJournal)
}
interface AmbientPort {
    fun snapshot(): AmbientSnapshot
    fun prepareRedWhileOff(current: AmbientSnapshot?)
    fun level(value: Int)
    fun restore(snapshot: AmbientSnapshot)
    fun confirmed(snapshot: AmbientSnapshot): Boolean
}

/** Serialized by bridge execution lock. Cleanup is allowed even after entitlement expires. */
class DowAmbientEngine(
    private val port: AmbientPort,
    private val store: AmbientStore,
    private val elapsedMs: (() -> Long)? = null
) {
    var journal = store.read(); private set
    var flashing = false; private set
    private var began = 0L
    private var lastLevel = -1
    private var nextSample = 0L
    private var restoreSent: Long? = null
    private var nextRestore = 0L
    private var restoreOnActivation = true
    private var previousAcc: Int? = null
    private var blockedWarning = false

    // Schedule from absolute edges. Slow Binder calls must not shift all later pulses.
    fun waitMs(now: Long): Long {
        if (!flashing) return if (journal?.pending == true) 50L else 200L
        val elapsed = (now - began).coerceAtLeast(0)
        if (DowContract.level(elapsed) != lastLevel) return 0
        return DowContract.HALF_PERIOD_MS - elapsed % DowContract.HALF_PERIOD_MS
    }

    fun tick(now: Long, allowed: Boolean, acc: Int?, dow: Int?, stillActive: () -> Boolean = { true }) {
        if (acc == 0) restoreOnActivation = true
        if (acc == 2 && previousAcc == 0) restoreOnActivation = true
        previousAcc = acc
        val hazard = allowed && acc != null && dow == DowContract.EXPERIMENTAL_WARNING
        if (!hazard) blockedWarning = false
        if (flashing && !hazard) { flashing = false; lastLevel = -1 }
        if (acc == null) return // No writes on lost connection; durable pending recovery survives.
        if (journal?.pending == true && !flashing) {
            recover(now)
            return
        }
        if (!allowed) return
        val activating = restoreOnActivation && acc == 2 && !flashing
        if (activating && !hazard) {
            restoreOnActivation = false
            journal?.let {
                save(it.copy(pending = true))
                recover(now)
                return
            }
        }
        if (hazard && !blockedWarning) {
            if (!flashing) {
                // At power-on the saved normal state would otherwise be restored
                // immediately, then overwritten by red. Defer that restore until clear.
                val baseline = if (activating) journal?.snapshot else null
                val before = baseline ?: port.snapshot()
                check(before.valid()) { "Ambient snapshot unavailable" }
                save(AmbientJournal(before, true)) // Fsync before any physical write.
                if (!stillActive()) return // restore the journal on the next pass
                restoreOnActivation = acc != 2
                try {
                    port.prepareRedWhileOff(if (baseline == null) before else null)
                    // Start the first dark interval after the setup command returns.
                    began = elapsedMs?.invoke() ?: now
                    flashing = true; lastLevel = 0
                    return
                } catch (e: Exception) { blockedWarning = true; throw e }
            }
            val level = DowContract.level(now - began)
            if (level != lastLevel && stillActive()) {
                try { port.level(level); lastLevel = level }
                catch (e: Exception) { flashing = false; blockedWarning = true; throw e }
            }
        } else if (acc == 2 && now >= nextSample) {
            nextSample = now + 2000
            val current = port.snapshot()
            check(current.valid()) { "Ambient snapshot unavailable" }
            val saved = AmbientJournal(current, false)
            if (journal != saved) save(saved)
        }
    }
    private fun recover(now: Long) {
        val saved = journal ?: return
        if (restoreSent == null && now >= nextRestore) {
            // Bounded retries, never resume red while recovery is unconfirmed.
            nextRestore = now + 5000
            port.restore(saved.snapshot)
            restoreSent = now
        }
        val sent = restoreSent ?: return
        if (port.confirmed(saved.snapshot)) {
            save(saved.copy(pending = false))
            nextRestore = 0L; restoreSent = null; nextSample = now + 2000
        } else if (now - sent >= 2000) restoreSent = null
    }
    fun connectionLost() {
        flashing = false; lastLevel = -1; previousAcc = null
        restoreSent = null; restoreOnActivation = true
    }
    private fun save(value: AmbientJournal) { store.write(value); journal = value }
}
