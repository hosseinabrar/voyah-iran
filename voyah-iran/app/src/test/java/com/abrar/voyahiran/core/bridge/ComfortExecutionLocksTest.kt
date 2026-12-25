package com.abrar.voyahiran.core.bridge

import org.junit.Assert.*
import org.junit.Test

class ComfortExecutionLocksTest {
    @Test fun sameEquipmentSharesLocksAcrossVoiceCardsAndAutomation() {
        BridgeWorkLanes().use { lanes ->
            fun lock(vararg args:String)=lanes.lock(lanes.lane(args.toList()))
            fun voice(action:String)=lock("raha-command",action)
            assertSame(lanes.dowLock,lock("dow-light"))
            assertSame(lanes.dowLock,voice("SET_AMBIENT_LIGHT_POWER"))
            assertSame(lock("sunshade-ready"),lock("sunshade-departure"))
            assertSame(lock("sunshade-ready"),voice("SET_SUNSHADE_POSITION"))
            assertSame(lock("aeb-memory"),voice("SET_AUTOMATIC_EMERGENCY_BRAKING"))
            assertSame(lock("pedestrian-memory"),voice("SET_PEDESTRIAN_WARNING_SOUND"))
            assertSame(lock("passenger-comfort","fan"),voice("SET_FAN_SPEED"))
            assertSame(lock("passenger-comfort","driver-heat"),voice("SET_SEAT_HEATING"))
            assertSame(lock("passenger-comfort","scent"),voice("CONFIGURE_FRAGRANCE"))
            assertSame(lock("launcher-vehicle","drive"),lock("energy-mode-memory"))
            assertSame(lock("launcher-vehicle","height"),voice("SET_DRIVE_MODE"))
            assertSame(lock("launcher-vehicle","recovery"),lock("/system/bin/service","call","qg.canbus"))
            assertSame(lock("launcher-vehicle","drive"),lock("/system/bin/am","startservice","drive_mode"))
            val independent=listOf("dow-light","aeb-memory","sunshade-ready","pedestrian-memory",
                "energy-mode-memory","system-logging","music-launch-window","unknown")
            assertEquals(independent.size,independent.map {lock(it)}.toSet().size)
        }
    }
}
