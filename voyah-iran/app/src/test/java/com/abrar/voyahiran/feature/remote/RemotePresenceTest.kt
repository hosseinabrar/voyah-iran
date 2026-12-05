package com.abrar.voyahiran.feature.remote

import org.junit.Assert.*
import org.junit.Test
import java.security.KeyPairGenerator
import java.security.Signature
import java.security.spec.ECGenParameterSpec

class RemotePresenceTest {
    @Test fun bindsSignatureToVehicleBootAndNonce(){
        val key=KeyPairGenerator.getInstance("EC").apply{initialize(ECGenParameterSpec("secp256r1"))}.generateKeyPair()
        val message=RemotePresence.message("a".repeat(64),"b".repeat(64),"c".repeat(43))
        assertEquals("VI-PRESENCE2|${"a".repeat(64)}|${"b".repeat(64)}|${"c".repeat(43)}|1",String(message,Charsets.US_ASCII))
        val signature=Signature.getInstance("SHA256withECDSA").apply{initSign(key.private);update(message)}.sign()
        fun valid(data:ByteArray)=Signature.getInstance("SHA256withECDSA").run{initVerify(key.public);update(data);verify(signature)}
        assertTrue(valid(message))
        assertFalse(valid(RemotePresence.message("d".repeat(64),"b".repeat(64),"c".repeat(43))))
        assertFalse(valid(RemotePresence.message("a".repeat(64),"d".repeat(64),"c".repeat(43))))
        assertFalse(valid(RemotePresence.message("a".repeat(64),"b".repeat(64),"d".repeat(43))))
        assertTrue(runCatching{RemotePresence.message("a|b","b".repeat(64),"c".repeat(43))}.isFailure)
    }
}
