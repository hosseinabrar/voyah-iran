package com.abrar.voyahiran.core.bridge

import org.junit.Assert.*
import org.junit.Test
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit

class BridgeWorkLanesTest {
    @Test fun saturatedVehicleWorkersDoNotDelayMapOrRecenter() {
        BridgeWorkLanes().use { lanes ->
            val entered=CountDownLatch(4)
            val release=CountDownLatch(1)
            repeat(4) { lanes.execute(listOf("raha-command","test"), Runnable {
                entered.countDown(); release.await()
            }) }
            try {
                assertTrue(entered.await(2,TimeUnit.SECONDS))
                repeat(16) { lanes.execute(listOf("launcher-vehicle","read"), Runnable { release.await() }) }
                val map=CountDownLatch(1)
                val center=CountDownLatch(1)
                lanes.execute(listOf("launcher-map","map","0"), Runnable { map.countDown() })
                lanes.execute(listOf("neshan-direct","recenter","2"), Runnable { center.countDown() })
                assertTrue(map.await(1,TimeUnit.SECONDS))
                assertTrue(center.await(1,TimeUnit.SECONDS))
            } finally { release.countDown() }
        }
    }
    @Test fun displayMutationsShareOnlyTheirOwnLane() {
        BridgeWorkLanes().use { lanes ->
            assertTrue(lanes.isDisplay("launcher-map-status"))
            assertTrue(lanes.isDisplay("screen-swap-runtime"))
            assertTrue(lanes.isDisplay("launcher-drawer"))
            assertFalse(lanes.isDisplay("raha-command"))
            assertFalse(lanes.isDisplay("launcher-vehicle"))
        }
    }
}
