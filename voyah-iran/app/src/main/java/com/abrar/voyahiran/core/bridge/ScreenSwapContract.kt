package com.abrar.voyahiran.core.bridge

/** Binder ownership changed in Android 10; stack operations retain their signatures. */
internal data class ScreenSwapContract(val owner: String, val api: String) {
    companion object {
        fun forSdk(sdk: Int): ScreenSwapContract? = when (sdk) {
            // Readiness is checked separately before any transfer.
            28 -> ScreenSwapContract("android.app.ActivityManager", "android.app.IActivityManager")
            30 -> ScreenSwapContract("android.app.ActivityTaskManager", "android.app.IActivityTaskManager")
            else -> null
        }
    }
}
