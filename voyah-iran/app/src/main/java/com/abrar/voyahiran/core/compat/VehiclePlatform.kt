package com.abrar.voyahiran.core.compat

/** Framework/launcher hooks are verified for Android 11. Vehicle options remain SDK-driven. */
object VehiclePlatform {
    val customLauncher: Boolean get() = (android.os.Build.VERSION.SDK_INT == 28 && isH97a) ||
        (android.os.Build.VERSION.SDK_INT == 30 &&
        listOf(android.os.Build.DEVICE, android.os.Build.PRODUCT, android.os.Build.MODEL,
            android.os.Build.BOARD, android.os.Build.FINGERPRINT)
            .any { Regex("(?i)(?<![a-z0-9])h97[cx](?![a-z0-9])").containsMatchIn(it) })
    private val identifiers: Array<String> by lazy {
        arrayOf(android.os.Build.DEVICE, android.os.Build.PRODUCT, android.os.Build.MODEL,
            android.os.Build.BOARD, android.os.Build.FINGERPRINT,
            runCatching {
                Class.forName("android.os.SystemProperties").getMethod("get", String::class.java)
                    .invoke(null, "ro.vendor.build.fingerprint") as String
            }.getOrDefault(""))
    }
    val isH97a: Boolean get() = VehicleIdentity.isH97a(*identifiers)
    val launcherDrawer: Boolean get() = VehicleIdentity.isH97aOrC(*identifiers)
    val localProfileTest: Boolean get() = VehicleIdentity.isH97aOrC(*identifiers)
    val screenSwap: Boolean get() = when (android.os.Build.VERSION.SDK_INT) {
        28 -> isH97a && PassengerImeAccess.availableToApp()
        30 -> true
        else -> false
    }
    val frameworkHooks: Boolean get() = android.os.Build.VERSION.SDK_INT == 30
    // Separate from OEM launcher/screen-swap hooks, which still use Android 11 contracts.
    val displayFrameworkHooks: Boolean get() = android.os.Build.VERSION.SDK_INT in setOf(28, 30)
    val frameworkUnavailable: String get() = "این قابلیت نمایشگر هنوز برای اندروید ${android.os.Build.VERSION.RELEASE} آماده نشده است."
}
