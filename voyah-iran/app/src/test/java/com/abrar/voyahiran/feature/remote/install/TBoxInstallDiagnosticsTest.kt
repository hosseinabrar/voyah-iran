package com.abrar.voyahiran.feature.remote.install
import org.junit.Test
import org.junit.Assert.*
class TBoxInstallDiagnosticsTest {
 @Test fun retainsCodesAndStorageButDropsPrivateOutput() {
  val log="VI_INSTALL I111 6\nVI_DIAG storage_available_kib=38760 storage_required_kib=51200\nsecret-token=private\nERROR: I112\nVI_INSTALL_ERROR I112\nERROR: password=private"
  val summary=TBoxInstallDiagnostics.deviceSummary(log)
  assertTrue(summary.contains("storage_available_kib=38760"));assertTrue(summary.contains("ERROR: I112"))
  assertFalse(summary.contains("private"));assertEquals(4,summary.lines().size)
 }
}
