package com.abrar.voyahiran.feature.remote

import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import com.abrar.voyahiran.core.logging.AppLog
import kotlinx.coroutines.*
import org.json.JSONObject
import java.security.KeyPairGenerator
import java.security.KeyStore
import java.security.PrivateKey
import java.security.Signature
import java.security.spec.ECGenParameterSpec
import java.util.Base64

/** Background identity proof, independent of launcher, READY notice and camera.
 * The USB-provisioned encrypted channel pins the first key; there is no LAN rekey.
 * Hardware protection depends on this headunit's Keystore implementation.
 */
internal class RemotePresence(private val context: android.content.Context) {
    @Volatile private var versionCode=0
    private val scope=CoroutineScope(SupervisorJob()+Dispatchers.IO)
    fun start() { RemoteNavigation.start(scope,context){versionCode>=30}; scope.launch {
        while(isActive) {
            if(!RemoteApi.isProvisioned()){delay(60_000L);continue}
            val success=try { prove();true } catch(e:CancellationException){throw e} catch(e:Exception) {
                AppLog.changed("RemotePresence","Presence not verified: ${e.javaClass.simpleName}");false
            }
            delay(if(success)60_000L else 10_000L)
        }
    } }
    fun close(){scope.cancel()}
    private fun prove(){
        val minimum=com.abrar.voyahiran.feature.remote.install.TBoxPayload.requiredVersion()
        RemoteApi.call(JSONObject().put("action","presence-minimum").put("minimumVersion",minimum))
        val store=KeyStore.getInstance("AndroidKeyStore").apply{load(null)}
        val alias="vi-remote-presence-v1"
        if(!store.containsAlias(alias)){
            KeyPairGenerator.getInstance(KeyProperties.KEY_ALGORITHM_EC,"AndroidKeyStore").apply {
                initialize(KeyGenParameterSpec.Builder(alias,KeyProperties.PURPOSE_SIGN)
                    .setAlgorithmParameterSpec(ECGenParameterSpec("secp256r1"))
                    .setDigests(KeyProperties.DIGEST_SHA256)
                    .setUserAuthenticationRequired(false).build())
            }.generateKeyPair()
        }
        val key=store.getKey(alias,null) as PrivateKey
        val public=Base64.getUrlEncoder().withoutPadding().encodeToString(store.getCertificate(alias).publicKey.encoded)
        val challenge=JSONObject(RemoteApi.call(JSONObject().put("action","presence-challenge").put("publicKey",public)))
        val nonce=challenge.getString("challenge")
        val version=challenge.optString("versionCode").toIntOrNull() ?: 0
        check(version>=minimum){"Update required"}
        check(nonce.matches(Regex("[A-Za-z0-9_-]{43}")))
        val signature=Signature.getInstance("SHA256withECDSA").apply {
            initSign(key)
            update(message(challenge.getString("vehicle"),challenge.getString("boot"),nonce,version))
        }.sign()
        val result=JSONObject(RemoteApi.call(JSONObject().put("action","presence-proof")
            .put("challenge",nonce).put("signature",Base64.getUrlEncoder().withoutPadding().encodeToString(signature))))
        check(result.getBoolean("ok"))
        versionCode=version
        AppLog.changed("RemotePresence","Presence verified")
    }
    companion object {
        internal fun message(vehicle:String,boot:String,nonce:String,version:Int=1):ByteArray {
            check(vehicle.matches(Regex("[a-f0-9]{64}")) && boot.matches(Regex("[a-f0-9]{64}")))
            check(version>0)
            return "VI-PRESENCE2|$vehicle|$boot|$nonce|$version".toByteArray(Charsets.US_ASCII)
        }
    }
}
