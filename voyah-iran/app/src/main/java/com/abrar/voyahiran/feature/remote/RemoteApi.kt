package com.abrar.voyahiran.feature.remote

import java.net.HttpURLConnection
import java.net.URL
import org.json.JSONObject

/** Local headunit -> TBox link; never sent through the public relay. */
object RemoteApi {
    @Volatile private var credential: java.io.File? = null
    fun configure(files:java.io.File) { credential=java.io.File(files,"remote-headunit.key") }
    internal fun isProvisioned() = credential?.isFile == true
    private fun java.io.InputStream.readBytesBounded(limit:Int):ByteArray {
        val out=java.io.ByteArrayOutputStream()
        val buffer=ByteArray(512)
        while(true) {val n=read(buffer);if(n<0)break;check(out.size()+n<=limit);out.write(buffer,0,n)}
        return out.toByteArray()
    }
    fun call(body: JSONObject): String {
        val keyFile=credential ?: error("Headunit credentials missing")
        val stat=android.system.Os.lstat(keyFile.path)
        check(android.system.OsConstants.S_ISREG(stat.st_mode) && stat.st_uid==android.os.Process.myUid() && (stat.st_mode and 63)==0) {"Unsafe headunit credentials"}
        val cipher=RemoteLocalCipher(keyFile.readText().trim())
        val challenge=URL("http://172.16.104.20:18782/local/challenge").openConnection() as HttpURLConnection
        val boot=try {
            challenge.connectTimeout=3000;challenge.readTimeout=3000;challenge.instanceFollowRedirects=false
            check(challenge.responseCode==200)
            val bytes=challenge.inputStream.use {it.readBytesBounded(1024)}
            JSONObject(String(bytes,Charsets.UTF_8)).getString("boot")
        } finally {challenge.disconnect()}
        val packet=cipher.request(body,boot)
        val c = URL("http://172.16.104.20:18782/local").openConnection() as HttpURLConnection
        try {
            c.requestMethod = "POST"
            c.connectTimeout = 3000
            c.readTimeout = 5000
            c.instanceFollowRedirects = false
            c.doOutput = true
            c.setRequestProperty("Content-Type", "application/json")
            val bytes = packet.toString().toByteArray(Charsets.UTF_8)
            c.setFixedLengthStreamingMode(bytes.size)
            c.outputStream.use { it.write(bytes) }
            check(c.responseCode == 200) { "TBox remote HTTP ${c.responseCode}" }
            return c.inputStream.bufferedReader().use { input ->
                val result = StringBuilder()
                val buffer = CharArray(2048)
                while (true) {
                    val count = input.read(buffer)
                    if (count < 0) break
                    result.append(buffer,0,count)
                    check(result.length <= 32768)
                }
                cipher.response(JSONObject(result.toString()),packet.getString("id"))
            }
        } finally { c.disconnect() }
    }
}
