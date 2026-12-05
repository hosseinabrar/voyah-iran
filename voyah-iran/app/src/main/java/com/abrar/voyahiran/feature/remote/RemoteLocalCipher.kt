package com.abrar.voyahiran.feature.remote

import java.security.SecureRandom
import java.util.Base64
import javax.crypto.Cipher
import javax.crypto.spec.GCMParameterSpec
import javax.crypto.spec.SecretKeySpec
import org.json.JSONObject

/** Per-car installer credential. No TOFU, server-provided key or plaintext fallback. */
internal class RemoteLocalCipher(keyHex:String) {
    private val key:SecretKeySpec
    init {
        require(keyHex.matches(Regex("[0-9a-f]{64}")))
        key=SecretKeySpec(keyHex.chunked(2).map {it.toInt(16).toByte()}.toByteArray(),"AES")
    }
    fun request(body:JSONObject,boot:String):JSONObject {
        require(boot.matches(Regex("[0-9a-f]{64}")))
        val random=SecureRandom()
        val id=ByteArray(32).also(random::nextBytes).joinToString("") {"%02x".format(it)}
        val nonce=ByteArray(12).also(random::nextBytes)
        val cipher=Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.ENCRYPT_MODE,key,GCMParameterSpec(128,nonce))
        cipher.updateAAD("VI-HU1|request|$id".toByteArray(Charsets.US_ASCII))
        val raw=JSONObject().put("boot",boot).put("at",System.currentTimeMillis()).put("body",body).toString().toByteArray(Charsets.UTF_8)
        return JSONObject().put("id",id).put("data",Base64.getUrlEncoder().withoutPadding().encodeToString(nonce+cipher.doFinal(raw)))
    }
    fun response(packet:JSONObject,id:String):String {
        check(packet.getString("id")==id)
        val raw=Base64.getUrlDecoder().decode(packet.getString("data"));check(raw.size>=28)
        val cipher=Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.DECRYPT_MODE,key,GCMParameterSpec(128,raw.copyOfRange(0,12)))
        cipher.updateAAD("VI-HU1|reply|$id".toByteArray(Charsets.US_ASCII))
        val result=JSONObject(String(cipher.doFinal(raw.copyOfRange(12,raw.size)),Charsets.UTF_8))
        if(result.getInt("status")!=200 && result.optString("body").trim()=="vehicle_key_required") throw RemoteKeyRequiredException()
        check(result.getInt("status")==200) {"TBox local request rejected"}
        return result.getString("body")
    }
}
