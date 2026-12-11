package com.abrar.voyahiran.feature.voice

/** Feedback values: internal=0, external=1, automatic=2. */
internal object AirCirculationPolicy {
    fun toggleTarget(current: Int): Int {
        require(current in 0..2)
        return if (current == 0) 1 else 0
    }
    // The HVAC ignores a second key edge while the first is still being handled.
    const val MIN_PULSE_INTERVAL_MS = 500L
}
