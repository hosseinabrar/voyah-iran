package com.abrar.voyahiran.feature.launcher

import android.media.session.PlaybackState
import org.junit.Assert.assertEquals
import org.junit.Test

class LauncherMediaButtonsTest {
    private fun keys(button: Int, playing: Boolean, state: Int?) = buildList<Int> {
        dispatchMediaButton(button, playing, state) { add(it) }
    }

    @Test fun pausedSessionSkipsThenPlaysEvenWithStaleCard() {
        assertEquals(listOf(87, 126), keys(2, true, PlaybackState.STATE_PAUSED))
        assertEquals(listOf(88, 126), keys(0, false, PlaybackState.STATE_STOPPED))
        assertEquals(listOf(87, 126), keys(2, false, null))
    }

    @Test fun activeSessionOnlySkips() {
        assertEquals(listOf(87), keys(2, false, PlaybackState.STATE_PLAYING))
        assertEquals(listOf(88), keys(0, false, PlaybackState.STATE_BUFFERING))
        assertEquals(listOf(88), keys(0, true, null))
    }

    @Test fun playPauseRemainsASingleCommand() {
        assertEquals(listOf(126), keys(1, false, null))
        assertEquals(listOf(127), keys(1, true, null))
    }
}
