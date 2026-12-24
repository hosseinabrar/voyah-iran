package com.abrar.voyahiran.core.bridge

import org.junit.Assert.*
import org.junit.Test

class MapWindowGeometryTest {
    private fun fits(body: String) = MapWindowGeometry.fits("""
        Window #3 Window{aaa u0 test.map/.MainActivity}:
          mDisplayId=0 mHasSurface=true
          $body
    """.trimIndent(), "test.map", 0, 1920, 720)

    @Test fun smallCardNeverRevealsOnCentralDisplay() {
        assertFalse(fits("mFrame=[0,0][871,654]"))
        assertFalse(fits("Requested w=1920 h=720 mFrame=[145,50][1016,704]"))
        assertFalse(fits("mFrame=[0,0][0,0]"))
        assertFalse(fits("mParentFrame=[0,0][1920,720]"))
    }

    @Test fun staleCardRequestDoesNotHideAFullSizeWindow() {
        assertTrue(fits("Requested w=871 h=654 mLayoutSeq=1225\nmFrame=[145,50][1920,720]"))
    }

    @Test fun acceptsAppWindowWithSystemInsets() {
        assertTrue(fits("Requested w=1830 h=670 frame=[90,50][1920,720]"))
        assertTrue(fits("mFrame=[0,0][1920,720]"))
    }

    @Test fun ignoresOtherDisplaysAndHiddenWindows() {
        assertFalse(fits("isOnScreen=false mFrame=[0,0][1920,720]"))
        assertFalse(MapWindowGeometry.fits("Window #1 Window{aaa u0 test.map/.Main}: mDisplayId=8 mFrame=[0,0][1920,720]", "test.map", 0, 1920, 720))
    }
}
