package com.abrar.voyahiran.core.compat

/** Model aliases shared by app UI, root bridge and launcher eligibility. */
object VehicleIdentity {
    private val h97a = Regex("(?i)(?<![a-z0-9])h97a(?![a-z0-9])")
    private val h97c = Regex("(?i)(?<![a-z0-9])h97c(?![a-z0-9])")
    fun isH97a(vararg identifiers: String): Boolean = identifiers.any {
        h97a.containsMatchIn(it) || it.trim().startsWith("qti/f0506h/f0506h:9/", ignoreCase = true)
    }
    fun isH97aOrC(vararg identifiers: String): Boolean =
        isH97a(*identifiers) || identifiers.any(h97c::containsMatchIn)
}
