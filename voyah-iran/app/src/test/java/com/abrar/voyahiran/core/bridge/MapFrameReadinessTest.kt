package com.abrar.voyahiran.core.bridge
import org.junit.Assert.*
import org.junit.Test
class MapFrameReadinessTest {
    @Test fun readsCompletedFramesByColumnRatherThanRequestedLayout() {
        assertEquals(120L,MapFrameReadiness.latestFrame("""
            ---PROFILEDATA---
            Flags,IntendedVsync,FrameCompleted,Other,
            0,1,100,999,
            0,2,9223372036854775807,999,
            1,3,120,999,
            ---PROFILEDATA---
        """.trimIndent()))
    }
    @Test fun unavailableOrIncompleteDataCannotUnlockCover() {
        assertEquals(0L,MapFrameReadiness.latestFrame("MAP_FITTED=1"))
        assertEquals(0L,MapFrameReadiness.latestFrame("Flags,FrameCompleted\n0,0\n0,-1\n0,unknown"))
    }
}
