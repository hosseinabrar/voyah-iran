package com.abrar.voyahiran.feature.dow

import org.junit.Assert.*
import org.junit.Test

class DowAmbientEngineTest {
    @Test fun doorModeRequiresConfirmedOpenDriverDoorAndDowThree() {
        for (door in listOf(null, -1, 0, 1, 2)) for (state in listOf(null, 0, 1, 2, 3, 4)) {
            assertEquals(state == 3 && door == 1, DowContract.warningAllowed(state, true, door))
            assertEquals(state == 3, DowContract.warningAllowed(state, false, door))
        }
    }
    @Test fun closingDoorRestoresAndReopeningStartsNewWarning() {
        val port = Port(original); val store = Store(); val engine = DowAmbientEngine(port, store)
        fun tick(time: Long, door: Int?) = engine.tick(time, true, 2,
            if (DowContract.warningAllowed(3, true, door)) 3 else null)
        tick(0, 0); assertFalse(engine.flashing)
        tick(25, 1); assertTrue(engine.flashing)
        tick(50, 0); assertFalse(engine.flashing); assertEquals("restore", port.calls.last())
        tick(75, 1); assertTrue(engine.flashing)
        tick(100, null); assertFalse(engine.flashing)
    }
    private val original = AmbientSnapshot(1, 2, 1, 19, 4)
    private class Store(var journal: AmbientJournal? = null) : AmbientStore {
        var fail = false
        override fun read() = journal
        override fun write(value: AmbientJournal) { check(!fail); journal = value }
    }
    private class Port(var current: AmbientSnapshot) : AmbientPort {
        val calls = mutableListOf<String>()
        var confirm = true
        var fail = false
        var onNormal: () -> Unit = {}
        override fun snapshot() = current
        override fun prepareRedWhileOff(current: AmbientSnapshot?) { onNormal(); calls += "red-off"; check(!fail) }
        override fun level(value: Int) { calls += "level:" + value; check(!fail) }
        override fun restore(snapshot: AmbientSnapshot) { calls += "restore"; check(!fail); if (confirm) current = snapshot }
        override fun confirmed(snapshot: AmbientSnapshot) = confirm && current == snapshot
    }
    @Test fun experimentalValueIsNotFaultAndCurveIsBoundedAndPeriodic() {
        assertNotEquals(4, DowContract.EXPERIMENTAL_WARNING)
        assertEquals(0, DowContract.level(0)); assertEquals(0, DowContract.level(349))
        assertEquals(10, DowContract.level(350)); assertEquals(10, DowContract.level(699))
        for (t in 0L..2000) {
            assertTrue(DowContract.level(t) in listOf(0, 10))
            assertEquals(DowContract.level(t), DowContract.level(t + 700))
        }
    }
    @Test fun durablySavesBeforeFirstWriteAndOnlyOnceDuringWarning() {
        val store = Store(); val port = Port(original)
        port.onNormal = { assertEquals(AmbientJournal(original, true), store.journal) }
        val engine = DowAmbientEngine(port, store)
        for (t in 0L..2000 step 25) engine.tick(t, true, 2, 3)
        assertTrue(engine.flashing); assertEquals(1, port.calls.count { it == "red-off" })
        assertEquals(original, store.journal!!.snapshot); assertTrue(store.journal!!.pending)
        assertTrue(port.calls.contains("level:10")); assertTrue(port.calls.contains("level:0"))
        assertFalse(port.calls.contains("level:1"))
    }
    @Test fun anyStateChangeRestoresPowerModeColorAndBrightness() {
        for (next in listOf(null, 0, 1, 2, 4, 5, 6, 7)) {
            val store = Store(); val port = Port(original); val engine = DowAmbientEngine(port, store)
            engine.tick(0, true, 2, 3); engine.tick(100, true, 2, next)
            assertFalse(engine.flashing); assertFalse(store.journal!!.pending)
            assertEquals(original, port.current); assertEquals("restore", port.calls.last())
        }
    }
    @Test fun disableAndVipExpiryRestoreWithoutErasingBaseline() {
        val store = Store(); val port = Port(original); val engine = DowAmbientEngine(port, store)
        engine.tick(0, true, 2, 3); engine.tick(100, false, 2, 3)
        assertFalse(engine.flashing); assertEquals(AmbientJournal(original, false), store.journal)
    }
    @Test fun rebootDuringWarningRollsBackBeforeAnyNewWarningEvenWithoutVip() {
        val store = Store(AmbientJournal(original, true)); val port = Port(original.copy(power = 2, color = 62))
        DowAmbientEngine(port, store).tick(0, false, 2, 3)
        assertEquals(listOf("restore"), port.calls); assertFalse(store.journal!!.pending)
    }
    @Test fun normalHiddenMemoryRestoresAtNextActivation() {
        val store = Store(); val port = Port(original); val engine = DowAmbientEngine(port, store)
        engine.tick(0, true, 2, 1); engine.tick(100, true, 0, 1)
        port.current = original.copy(color = 5)
        engine.tick(200, true, 2, 1)
        assertEquals(original, port.current); assertEquals("restore", port.calls.last())
    }
    @Test fun startupWithStoredNormalMemoryRestoresInsteadOfLearningFactoryReset() {
        val store = Store(AmbientJournal(original, false)); val port = Port(original.copy(color = 5))
        DowAmbientEngine(port, store).tick(0, true, 2, 1)
        assertEquals(original, port.current)
    }
    @Test fun unconfirmedRestoreRetainsJournalAndDoesNotRestartRed() {
        val store = Store(AmbientJournal(original, true)); val port = Port(original).apply { confirm = false }
        val engine = DowAmbientEngine(port, store)
        for (t in 0L..4999 step 25) engine.tick(t, true, 2, 3)
        assertTrue(store.journal!!.pending); assertEquals(listOf("restore"), port.calls)
        port.confirm = true; engine.tick(5000, true, 2, 3)
        assertFalse(store.journal!!.pending)
    }
    @Test fun lostConnectionNeverWritesAndReconnectRecovers() {
        val store = Store(); val port = Port(original); val engine = DowAmbientEngine(port, store)
        engine.tick(0, true, 2, 3); engine.connectionLost()
        val count = port.calls.size
        engine.tick(100, true, null, null); assertEquals(count, port.calls.size)
        engine.tick(200, true, 2, 3); assertEquals("restore", port.calls.last())
    }
    @Test fun durableStorageFailurePreventsPhysicalWrites() {
        val store = Store().apply { fail = true }; val port = Port(original)
        try { DowAmbientEngine(port, store).tick(0, true, 2, 3); fail() } catch (_: IllegalStateException) {}
        assertTrue(port.calls.isEmpty())
    }
    @Test fun partialApplyFailureLeavesDurableRecovery() {
        val store = Store(); val port = Port(original).apply { fail = true }; val engine = DowAmbientEngine(port, store)
        try { engine.tick(0, true, 2, 3); fail() } catch (_: IllegalStateException) {}
        assertTrue(store.journal!!.pending); assertEquals(original, store.journal!!.snapshot)
        port.fail = false; engine.tick(100, true, 2, 3)
        assertFalse(store.journal!!.pending); assertFalse(engine.flashing)
        engine.tick(3000, true, 2, 3); assertFalse(engine.flashing)
    }
    @Test fun idleMemoryTracksUserChangesAndInvalidSnapshotCannotOverwriteIt() {
        val store = Store(); val port = Port(original); val engine = DowAmbientEngine(port, store)
        engine.tick(0, true, 2, 1)
        port.current = original.copy(color = 5, power = 2); engine.tick(2000, true, 2, 1)
        assertEquals(5, store.journal!!.snapshot.color)
        port.current = original.copy(color = 255)
        try { engine.tick(4000, true, 2, 1); fail() } catch (_: IllegalStateException) {}
        assertEquals(5, store.journal!!.snapshot.color)
    }
    @Test fun warningContinuesAfterAccOffAndCanStartWhileExiting() {
        val store = Store(); val port = Port(original); val engine = DowAmbientEngine(port, store)
        engine.tick(0, true, 2, 3); engine.tick(100, true, 0, 3)
        assertTrue(engine.flashing); assertFalse(port.calls.contains("restore"))
        engine.tick(200, true, 0, 1); assertFalse(engine.flashing); assertEquals("restore", port.calls.last())
        val off = DowAmbientEngine(Port(original), Store())
        off.tick(0, true, 0, 3); assertTrue(off.flashing)
    }
    @Test fun noEntitlementOrUnknownPowerOrFaultNeverStartsWarning() {
        for ((allowed, acc, state) in listOf(Triple(false,2,3),Triple(true,2,4),Triple(true,null,3))) {
            val port = Port(original); val engine = DowAmbientEngine(port, Store())
            engine.tick(0, allowed, acc, state); assertFalse(engine.flashing); assertTrue(port.calls.isEmpty())
        }
    }

    @Test fun slowSetupAndWritesDoNotAccumulateDriftOrRepeatOn() {
        val port = Port(original)
        val engine = DowAmbientEngine(port, Store()) { 135L }
        engine.tick(0,true,2,3)
        assertEquals(350L, engine.waitMs(135))
        engine.tick(484,true,2,3)
        assertEquals(listOf("red-off"),port.calls)
        engine.tick(485,true,2,3)
        assertEquals(listOf("red-off","level:10"),port.calls)
        assertEquals(260L,engine.waitMs(575))
        engine.tick(835,true,2,3)
        assertEquals("level:0",port.calls.last())
        // Miss two edges: never replay missed pulses in a burst.
        engine.tick(1585,true,2,3)
        assertEquals(3,port.calls.size)
        assertEquals(300L,engine.waitMs(1585))
        assertEquals(0L,engine.waitMs(1900))
    }

    @Test fun secondWarningRestoresImmediatelyAfterFirstWasConfirmed() {
        val port = Port(original)
        val engine = DowAmbientEngine(port, Store())
        for (start in listOf(0L,500L)) {
            engine.tick(start,true,2,3)
            engine.tick(start+200,true,2,1)
            assertFalse(engine.journal!!.pending)
        }
        assertEquals(listOf("red-off","restore","red-off","restore"),port.calls)
    }

    @Test fun noLateRedWhenWarningClearsDuringStorage() {
        val port = Port(original)
        val engine = DowAmbientEngine(port, Store())
        engine.tick(0,true,2,3) { false }
        assertTrue(port.calls.isEmpty())
        engine.tick(25,true,2,1)
        assertFalse(engine.flashing)
        assertFalse(engine.journal!!.pending)
    }

    @Test fun warningAtWakeUsesSavedBaselineWithoutIntermediateRestore() {
        val port = Port(original.copy(color=8))
        val engine = DowAmbientEngine(port,Store(AmbientJournal(original,false)))
        engine.tick(0,true,2,3)
        assertEquals(listOf("red-off"),port.calls)
        engine.tick(50,true,2,1)
        assertEquals(original,port.current)
    }

    @Test fun callbacksWinOverInFlightReadButCannotRenewStaleDoor() {
        val input = DowInputs()
        val sample = DowInputs.Sample(0,2,1,1)
        input.warning(3, 0)
        input.publish(0,sample)
        assertEquals(3,input.fresh(1)?.state)
        val revision = input.revision
        input.warning(1, 0)
        input.publish(revision,sample.copy(state=3))
        assertEquals(1,input.fresh(1)?.state)
        input.warning(3, 0)
        assertNull(input.fresh(751))
        input.publish(input.revision,sample.copy(at=800))
        assertEquals(1,input.fresh(800)?.state)
        input.warning(255, 801)
        assertNull(input.fresh(801)?.state)
    }
}
