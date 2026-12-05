package com.abrar.voyahiran.feature.remote.install

/** Allowlisted diagnostics only: never persist commands, credentials or OEM data. */
internal object TBoxInstallDiagnostics {
    private val allowed=Regex("(?:VI_INSTALL I[0-9]{3} [0-9]{1,3}|VI_INSTALL_ERROR I[0-9]{3}|ERROR: I[0-9]{3}|VI_DIAG storage_available_kib=[0-9]+ storage_required_kib=[0-9]+|VI_DIAG radio_volume=(?:ota|extdata) (?:mounted=0|available_kib=[0-9]+ required_kib=[0-9]+))")
    fun deviceSummary(log:String):String=log.lineSequence().map {it.trim()}
        .filter {allowed.matches(it)}.toList().takeLast(24).joinToString("\n").take(4096)
}
