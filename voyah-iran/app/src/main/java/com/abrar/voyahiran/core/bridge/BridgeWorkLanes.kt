package com.abrar.voyahiran.core.bridge

import java.util.concurrent.ArrayBlockingQueue
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.locks.ReentrantLock

/** Pools isolate scheduling. Locks protect resources even across different entry points. */
internal class BridgeWorkLanes : AutoCloseable {
    enum class Lane(val workers:Int=1, val capacity:Int=4) {
        GENERAL(4,16), MAP(1,8), NAVIGATION, NAV_CONTROL, BACK(1,2), DISPLAY_CONFIG, CATALOG(1,2), OPEN,
        MUSIC, AUDIO, READ(2,16), WATCH(2,2), CLIMATE, SEATS, FRAGRANCE,
        DRIVE, SHADE, AEB, PEDESTRIAN, DOW, SESSION, CLUSTER(2,8),
        MAINTENANCE(1,6), PHONE, WINDOW, CAMERA, STARTUP, APOLLO
    }

    private val locks=Lane.values().associateWith { ReentrantLock() }
    val dowLock get()=lock(Lane.DOW)
    private val pools=Lane.values().associateWith { lane ->
        val counter=AtomicInteger()
        ThreadPoolExecutor(lane.workers,lane.workers,45,TimeUnit.SECONDS,
            ArrayBlockingQueue<Runnable>(lane.capacity), java.util.concurrent.ThreadFactory { job ->
                Thread(job,"vi-${lane.name.lowercase()}-${counter.incrementAndGet()}").apply {
                    if(lane==Lane.MAINTENANCE)priority=Thread.MIN_PRIORITY
                }
            }).apply { allowCoreThreadTimeOut(true) }
    }

    fun lane(command:List<String>?):Lane {
        val op=command?.firstOrNull() ?: return Lane.GENERAL
        val action=command.getOrNull(1).orEmpty()
        if(op.startsWith("launcher-map"))return Lane.MAP
        return when(op) {
            "launcher-drawer" -> if(action=="catalog") Lane.CATALOG else Lane.OPEN
            "screen-swap-runtime" -> Lane.MAP
            "neshan-direct" -> when(action) {
                "recenter","free-driving","follow","route-driving","route-start" -> Lane.NAVIGATION
                else -> Lane.NAV_CONTROL
            }
            "neshan-theme-android" -> Lane.NAV_CONTROL
            "steering-back" -> Lane.BACK
            "app-display","app-density","app-density-package","app-theme" -> Lane.DISPLAY_CONFIG
            "apollo-test-read","apollo-test-set","apollo-feature","apollo-reconcile","apollo-state" -> Lane.APOLLO
            "launcher-vehicle" -> when(action) {
                "watch","watch-central","watch-passenger" -> Lane.WATCH
                "read","refresh","telemetry" -> Lane.READ
                "audio" -> Lane.AUDIO
                else -> Lane.DRIVE
            }
            "passenger-comfort" -> when {
                action in listOf("scent","intensity","duration") -> Lane.FRAGRANCE
                action.substringAfter('-') in listOf("vent","heat","massage","mode") -> Lane.SEATS
                else -> Lane.CLIMATE
            }
            "raha-command" -> voice(action)
            "music-launch-window","music-startup-hide" -> Lane.MUSIC
            "music-startup-volume" -> Lane.AUDIO
            "raha-phone" -> Lane.PHONE
            "raha-seat-ui" -> Lane.SEATS
            "dow-light" -> Lane.DOW
            "sunshade-ready","sunshade-departure" -> Lane.SHADE
            "aeb-memory" -> Lane.AEB
            "pedestrian-memory" -> Lane.PEDESTRIAN
            "energy-mode-memory" -> Lane.DRIVE
            "/system/bin/am" -> if(action=="startservice" && "drive_mode" in command) Lane.DRIVE else Lane.GENERAL
            "/system/bin/service" -> if(command.getOrNull(2)=="qg.canbus") Lane.DRIVE else Lane.GENERAL
            "subscription-session","subscription-vip-session" -> Lane.SESSION
            "subscription-vin","apollo-capability","/system/bin/dumpsys","/system/bin/id" -> Lane.READ
            "cluster-map","cluster-music","cluster-navigation","cluster-h97a" -> Lane.CLUSTER
            "avm-turn","roa-hook","roa-config" -> Lane.CAMERA
            "launcher-home","launcher-startup" -> Lane.STARTUP
            "uninstall-user-app","force-stop-user-app","system-logging","local-profile-test",
            "/system/bin/pm","/system/bin/cmd" -> Lane.MAINTENANCE
            else -> Lane.GENERAL
        }
    }

    private fun voice(action:String):Lane = when {
        action.contains("SUNSHADE") -> Lane.SHADE
        action.contains("AMBIENT_LIGHT") -> Lane.DOW
        action=="SET_AUTOMATIC_EMERGENCY_BRAKING" -> Lane.AEB
        action=="SET_PEDESTRIAN_WARNING_SOUND" -> Lane.PEDESTRIAN
        action.contains("SEAT_") -> Lane.SEATS
        action.contains("FRAGRANCE") -> Lane.FRAGRANCE
        action.contains("WINDOW") || action.contains("SUNROOF") -> Lane.WINDOW
        action.contains("CLIMATE") || action.contains("DEFROSTER") ||
            action.contains("CABIN_TEMPERATURE") || action.contains("FAN_SPEED") ||
            action in setOf("SET_AC_POWER","SET_MAX_COOLING","SET_AIRFLOW_DIRECTION","SET_AIR_RECIRCULATION") -> Lane.CLIMATE
        action.startsWith("SET_AUDIO_") || action=="ADJUST_AUDIO_VOLUME" -> Lane.AUDIO
        action in setOf("SET_DRIVE_MODE","SET_ENERGY_STRATEGY","SET_BATTERY_RESERVE_TARGET",
            "SET_REGENERATION_LEVEL","ADJUST_REGENERATION_LEVEL","SET_SUSPENSION_HEIGHT",
            "ADJUST_SUSPENSION_HEIGHT","SET_HIGHWAY_SUSPENSION_ADAPTATION") -> Lane.DRIVE
        else -> Lane.GENERAL
    }

    fun lock(lane:Lane):ReentrantLock = locks.getValue(lane)

    fun execute(lane:Lane, task:Runnable)=pools.getValue(lane).execute(task)
    fun execute(command:List<String>?,task:Runnable)=execute(lane(command),task)
    override fun close() { pools.values.forEach { it.shutdownNow() } }
}
