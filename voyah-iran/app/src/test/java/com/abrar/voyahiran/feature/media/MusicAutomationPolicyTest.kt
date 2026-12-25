package com.abrar.voyahiran.feature.media

import org.junit.Assert.*
import org.junit.Test

class MusicAutomationPolicyTest {
    @Test fun coldPlaybackGetsTimeBeforeOpeningPlayerWindow() {
        assertFalse(MusicAutomationPolicy.windowDue(1, false))
        assertTrue(MusicAutomationPolicy.windowDue(2, false))
        for (attempt in 2..7) assertFalse(MusicAutomationPolicy.windowDue(attempt, true))
        assertTrue(MusicAutomationPolicy.windowDue(8, true))
    }

    @Test fun latePlaybackIsConfirmedWithoutAnotherPlay() = kotlinx.coroutines.runBlocking {
        var elapsed = 0L
        for (start in listOf(0L, 510L, 8000L, 9000L)) {
            elapsed = 0L
            val confirmed = MusicAutomationPolicy.awaitPlayback({ elapsed += it }) { elapsed >= start }
            assertEquals(start <= 8000L, confirmed)
            assertEquals(minOf(8000L, (start + 249) / 250 * 250), elapsed)
        }
    }

    @Test fun initialOpenDoesNotPauseNewPlayback() {
        val policy = MusicAutomationPolicy()
        assertFalse(policy.doorOpened(1))
        assertFalse(policy.doorOpened(1))
    }
    @Test fun eachOpeningPausesExactlyOnce() {
        val policy = MusicAutomationPolicy()
        assertFalse(policy.doorOpened(0))
        assertTrue(policy.doorOpened(1))
        assertFalse(policy.doorOpened(1))
        assertFalse(policy.doorOpened(0))
        assertTrue(policy.doorOpened(1))
    }
    @Test fun unknownDataIsNeverTreatedAsDoorOpening() {
        val policy = MusicAutomationPolicy()
        assertFalse(policy.doorOpened(0))
        assertFalse(policy.doorOpened(-1))
        assertFalse(policy.doorOpened(1))
        assertFalse(policy.doorOpened(255))
    }
    @Test fun disablingOrReconnectingResetsDoorBaseline() {
        val policy = MusicAutomationPolicy()
        policy.doorOpened(0)
        policy.resetDoor()
        assertFalse(policy.doorOpened(1))
    }
}
