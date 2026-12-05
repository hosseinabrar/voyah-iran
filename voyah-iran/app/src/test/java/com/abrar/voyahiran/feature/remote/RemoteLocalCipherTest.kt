package com.abrar.voyahiran.feature.remote

import org.junit.Assert.*
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.json.JSONObject
import java.util.Base64
import javax.crypto.Cipher
import javax.crypto.spec.GCMParameterSpec
import javax.crypto.spec.SecretKeySpec

@RunWith(RobolectricTestRunner::class)
class RemoteLocalCipherTest {
    private val hex="12".repeat(32)
    private fun reply(id:String,status:Int=200,body:String="[]"):JSONObject {
        val nonce=ByteArray(12){3}
        val c=Cipher.getInstance("AES/GCM/NoPadding")
        c.init(Cipher.ENCRYPT_MODE,SecretKeySpec(ByteArray(32){0x12},"AES"),GCMParameterSpec(128,nonce))
        c.updateAAD("VI-HU1|reply|$id".toByteArray())
        return JSONObject().put("id",id).put("data",Base64.getUrlEncoder().withoutPadding().encodeToString(nonce+c.doFinal(JSONObject().put("status",status).put("body",body).toString().toByteArray())))
    }
    @Test fun recognizesAuthenticatedKeyRejection() {
        val cipher=RemoteLocalCipher(hex);val id="ab".repeat(32)
        val error=runCatching {cipher.response(reply(id,409,"vehicle_key_required\n"),id)}.exceptionOrNull()
        assertTrue(error is RemoteKeyRequiredException)
        assertFalse(runCatching {cipher.response(reply(id,409,"other error"),id)}.exceptionOrNull() is RemoteKeyRequiredException)
    }
    @Test fun bindsResponseToFreshRequestAndRejectsTampering() {
        val cipher=RemoteLocalCipher(hex)
        val request=cipher.request(JSONObject().put("action","list"),"56".repeat(32))
        val id=request.getString("id")
        assertEquals(64,id.length)
        assertNotEquals(id,cipher.request(JSONObject(),"56".repeat(32)).getString("id"))
        assertEquals("[]",cipher.response(reply(id),id))
        assertTrue(runCatching {cipher.response(reply(id),"00".repeat(32))}.isFailure)
        val changed=reply(id)
        val raw=Base64.getUrlDecoder().decode(changed.getString("data"));raw[15]=(raw[15].toInt() xor 1).toByte()
        changed.put("data",Base64.getUrlEncoder().withoutPadding().encodeToString(raw))
        assertTrue(runCatching {cipher.response(changed,id)}.isFailure)
        assertTrue(runCatching {cipher.response(request,id)}.isFailure) // no reflection
        assertTrue(runCatching {RemoteLocalCipher("")}.isFailure)
    }
}
