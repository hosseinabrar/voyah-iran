package com.abrar.voyahiran.core.compat

/** Probe the actual passenger IME; a saved preference cannot establish readiness. */
internal object PassengerImeAccess {
    const val FIXED_HASH = "c9a724ddd2486f025260b80113fd24ef73956f5c6e6bdf54eab52486a48149c7"
    fun availableToApp(): Boolean = runCatching {
        val binder = Class.forName("android.os.ServiceManager")
            .getMethod("checkService", String::class.java).invoke(null, "input_method_ext") as? android.os.IBinder
        binder?.isBinderAlive == true
    }.getOrDefault(false)
    // The root bridge can see the OEM service even before the app access fix.
    fun installedForBridge(): Boolean = runCatching {
        val bytes = java.io.File("/system/etc/selinux/plat_service_contexts").readBytes()
        java.security.MessageDigest.getInstance("SHA-256").digest(bytes)
            .joinToString("") { "%02x".format(it.toInt() and 255) } == FIXED_HASH
    }.getOrDefault(false)
}
