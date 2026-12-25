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
    @Test fun slowCatalogDoesNotBlockOpenMapMusicOrRenewals() {
        BridgeWorkLanes().use { lanes ->
            val gate=CountDownLatch(1)
            val entered=CountDownLatch(1)
            val catalog=lanes.lane(listOf("launcher-drawer","catalog"))
            lanes.execute(catalog,Runnable {
                val lock=lanes.lock(catalog)
                lock.lock()
                try { entered.countDown(); gate.await() } finally { lock.unlock() }
            })
            try {
                assertTrue(entered.await(2,TimeUnit.SECONDS))
                val independent=listOf("launcher-drawer open","launcher-map","music-launch-window",
                    "subscription-vip-session","passenger-comfort fan","passenger-comfort driver-heat",
                    "launcher-vehicle watch-central","launcher-vehicle read","dow-light","system-logging")
                val ready=CountDownLatch(independent.size)
                val routes=independent.map {lanes.lane(it.split(" "))}
                assertEquals(independent.size,routes.toSet().size)
                routes.forEach { route -> lanes.execute(route,Runnable {
                    val lock=lanes.lock(route)
                    if(lock.tryLock()) {lock.unlock();ready.countDown()}
                }) }
                assertTrue(ready.await(2,TimeUnit.SECONDS))
            } finally { gate.countDown() }
        }
    }

    @Test fun sameResourceIsOrderedAndOverloadNeverRunsOnReceiver() {
        BridgeWorkLanes().use { lanes ->
            val gate=CountDownLatch(1)
            val first=CountDownLatch(1)
            val lane=BridgeWorkLanes.Lane.CLIMATE
            val order=java.util.concurrent.CopyOnWriteArrayList<Int>()
            val done=CountDownLatch(lane.capacity)
            lanes.execute(listOf("passenger-comfort","fan"),Runnable {first.countDown();gate.await()})
            try {
                assertTrue(first.await(2,TimeUnit.SECONDS))
                repeat(lane.capacity) { i ->
                    lanes.execute(listOf("raha-command","SET_AC_POWER"),Runnable {order.add(i);done.countDown()})
                }
                assertTrue(order.isEmpty())
                assertThrows(java.util.concurrent.RejectedExecutionException::class.java) {
                    lanes.execute(lane,Runnable {fail("overflow executed")})
                }
            } finally {gate.countDown()}
            assertTrue(done.await(2,TimeUnit.SECONDS))
            assertEquals((0 until lane.capacity).toList(),order)
        }
    }

    @Test fun slowSetupCannotStarveBackOrNavigationActions() {
        BridgeWorkLanes().use { lanes ->
            val gate=CountDownLatch(1)
            val entered=CountDownLatch(2)
            for (op in listOf("neshan-direct enable","app-density 160")) {
                lanes.execute(op.split(" "),Runnable {entered.countDown();gate.await()})
            }
            try {
                assertTrue(entered.await(2,TimeUnit.SECONDS))
                val ready=CountDownLatch(2)
                for (op in listOf("neshan-direct recenter 2","steering-back center")) {
                    lanes.execute(op.split(" "),Runnable {ready.countDown()})
                }
                assertTrue(ready.await(2,TimeUnit.SECONDS))
            } finally {gate.countDown()}
        }
    }

    @Test fun displayMutationsShareOnlyTheirOwnLane() {
        BridgeWorkLanes().use { lanes ->
            fun route(op:String)=lanes.lane(listOf(op))
            assertEquals(route("launcher-map"),route("launcher-map-status"))
            assertEquals(route("launcher-map"),route("screen-swap-runtime"))
            assertNotEquals(route("launcher-map"),route("launcher-drawer"))
            assertNotEquals(route("launcher-map"),route("raha-command"))
            assertNotEquals(route("launcher-map"),route("launcher-vehicle"))
        }
    }
}
