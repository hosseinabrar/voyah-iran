package com.abrar.voyahiran.feature.dow

/** Per CAN connection. Never hold this monitor across an OEM call. */
internal class DowInputs {
    data class Sample(val at: Long, val acc: Int?, val state: Int?, val door: Int?, val warningAt: Long = at)
    @Volatile private var latest: Sample? = null
    private var lastWarning: Int? = null
    private var warningAt = 0L
    @Volatile var revision = 0L
        private set

    fun fresh(now: Long): Sample? = latest?.takeIf { now - it.at in 0..750L }

    // A DOW callback must not refresh the age of the door or power readings.
    @Synchronized fun warning(value: Int, at: Long) {
        revision++
        lastWarning = value.takeIf { it in 0..7 }
        if (latest?.state != lastWarning) warningAt = at
        latest = latest?.copy(state = lastWarning, warningAt = warningAt)
    }

    @Synchronized fun publish(start: Long, sample: Sample) {
        // A newer warning may have arrived while the reader was inside Binder.
        val state = if (start == revision) sample.state else lastWarning
        if (start == revision && (latest == null || latest?.state != state)) warningAt = sample.at
        latest = sample.copy(state = state, warningAt = warningAt)
    }
}
