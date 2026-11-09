package com.abrar.voyahiran.core.compat

import org.junit.Assert.*
import org.junit.Test

class VehicleIdentityTest {
    @Test fun legacyProductFirmwareHasAllH97aEligibility() {
        for (build in listOf("35", "60", "62")) {
            val fingerprint = "qti/f0506h/f0506h:9/PQ3B.190801.002/$build:user/jenkins-$build,test-keys"
            assertTrue(VehicleIdentity.isH97a("f0506h", "f0506h_for_arm64", fingerprint))
            assertTrue(VehicleIdentity.isH97aOrC(fingerprint))
            assertTrue(com.abrar.voyahiran.feature.launcher.LauncherFallbackPolicy.requiresDrawer(fingerprint))
        }
    }
    @Test fun existingModelsAndUnknownProductsStayDistinct() {
        assertTrue(VehicleIdentity.isH97a("jenkins-PRJ_H97a_8155_OTA_1123-62"))
        assertTrue(VehicleIdentity.isH97a(" QTI/F0506H/F0506H:9/build "))
        assertTrue(VehicleIdentity.isH97aOrC("Qinggan/H97C/h97c:11/release"))
        for (value in listOf("h97c", "h97x", "h97a2", "f0506h", "qti/f0506h/f0506h:11/build", "other/qti/f0506h/f0506h:9/build"))
            assertFalse(value, VehicleIdentity.isH97a(value))
        assertFalse(VehicleIdentity.isH97aOrC("h97x"))
    }
}
