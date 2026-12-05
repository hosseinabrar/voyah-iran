package com.abrar.voyahiran.feature.launcher

import org.junit.Assert.*
import org.junit.Test

class LauncherEntrancePolicyTest {
    @Test fun quickPanelKeepsPresentedContent() {
        assertTrue(LauncherEntrancePolicy.keepVisible(false,false,true,false))
    }
    @Test fun actualPauseStillHidesWithoutCamera() {
        assertFalse(LauncherEntrancePolicy.keepVisible(false,false,false,false))
    }
    @Test fun appOpenedFromPanelStillHides() {
        assertFalse(LauncherEntrancePolicy.keepVisible(false,true,true,false))
    }
    @Test fun coldLauncherStillEnters() {
        assertFalse(LauncherEntrancePolicy.keepVisible(true,false,true,false))
        assertFalse(LauncherEntrancePolicy.keepVisible(true,false,false,true))
    }
    @Test fun avmExceptionPreserved() {
        assertTrue(LauncherEntrancePolicy.keepVisible(false,false,false,true))
        assertFalse(LauncherEntrancePolicy.keepVisible(false,true,false,true))
    }
    @Test fun repeatedHomePreservesFrameButRealAppRearmsEntrance() {
        val state=LauncherHomeContinuity()
        assertFalse(state.keepVisible)
        state.foreground(false,true)
        assertFalse("Cold launch still animates",state.keepVisible)
        state.presented()
        repeat(3) {
            state.foreground(false,true)
            state.foreground(true,false)
            assertTrue("Factory Home round trip preserves shown content",state.keepVisible)
        }
        state.foreground(false,false)
        assertFalse("Apps, drawer and camera are real departures",state.keepVisible)
        state.foreground(false,true)
        state.foreground(true,false)
        assertFalse("Returning through factory Home must not erase the departure",state.keepVisible)
        state.presented()
        assertTrue(state.keepVisible)
    }
}
