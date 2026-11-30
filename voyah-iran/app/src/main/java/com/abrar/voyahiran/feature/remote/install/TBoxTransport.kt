package com.abrar.voyahiran.feature.remote.install

import android.content.Context
import com.jcraft.jsch.ChannelExec
import com.jcraft.jsch.ChannelSftp
import com.jcraft.jsch.JSch
import com.jcraft.jsch.Session
import java.io.File
import java.util.zip.ZipInputStream
import org.json.JSONObject

/** OEM bootstrap transport. Package authenticity is enforced by vi-setup.
 * Credentials are private provisioning data; never bundled, logged or shown in UI.
 */
internal class TBoxTransport(private val context:Context):java.io.Closeable {
    private var session:Session?=null
    private val stage="/tmp/vi-remote-install"
    fun connect() {
        val ssh=JSch()
        val identity=File(context.filesDir,"tbox-bootstrap.key")
        if(identity.isFile) ssh.addIdentity(identity.path)
        val s=ssh.getSession("root","172.16.104.20",22)
        val password=File(context.filesDir,"tbox-bootstrap.password")
        s.setPassword(if(password.isFile) password.readText().trimEnd() else "")
        // OEM initial access is deliberately independent of our package trust.
        s.setConfig("StrictHostKeyChecking","no")
        s.setConfig("PreferredAuthentications","publickey,password,keyboard-interactive")
        s.timeout=15000;s.setServerAliveInterval(5000)
        try {s.connect(8000);session=s} catch(e:Exception){s.disconnect();throw IllegalStateException("I301",e)}
    }
    private fun exec(command:String,timeout:Long=15000):Pair<Int,String> {
        val channel=session!!.openChannel("exec") as ChannelExec
        channel.setCommand(command);channel.setInputStream(null)
        val input=channel.inputStream
        val output=java.io.ByteArrayOutputStream()
        val deadline=android.os.SystemClock.elapsedRealtime()+timeout
        try {
            channel.connect(8000)
            val buffer=ByteArray(2048)
            while(true) {
                while(input.available()>0) {val n=input.read(buffer);if(n<0)break;check(output.size()+n<=65536){"I304"};output.write(buffer,0,n)}
                if(channel.isClosed && input.available()==0)break
                check(android.os.SystemClock.elapsedRealtime()<deadline){"I303"}
                Thread.sleep(40)
            }
            return channel.exitStatus to output.toString("UTF-8")
        } finally {channel.disconnect()}
    }
    fun info():JSONObject {
        val (status,value)=exec("if [ -f /data/vi-remote/package-manifest.json ]; then cat /data/vi-remote/package-manifest.json; elif [ -x /data/vi-remote/bin/vi-remote-agent ]; then echo '{\"installed\":true,\"versionCode\":0}'; else echo '{}'; fi")
        check(status==0){"I302"}
        val info=JSONObject(value)
        val complete=if(info.has("versionCode"))exec("/bin/sh /data/vi-remote/bin/install-status.sh").first==0 else false
        return JSONObject().put("installed",info.has("versionCode")).put("versionCode",info.optInt("versionCode")).put("complete",complete)
    }
    fun provision() {
        val sftp=session!!.openChannel("sftp") as ChannelSftp
        try {
            sftp.connect(8000)
            check(exec("mkdir -p /usr/local/lib/vi-remote; chmod 700 /usr/local/lib/vi-remote").first==0){"I304"}
            val remote="/usr/local/lib/vi-remote/headunit.key"
            val existing=exec("if [ -f $remote ]; then cat $remote; fi")
            check(existing.first==0){"I304"}
            val text=existing.second.trim()
            val key=if(text.isEmpty())ByteArray(32).also {java.security.SecureRandom().nextBytes(it)}.joinToString(""){"%02x".format(it.toInt() and 255)} else text
            check(Regex("[a-fA-F0-9]{64}").matches(key)){"I305"}
            if(text.isEmpty()) {sftp.put(key.byteInputStream(),"$remote.new");sftp.chmod(384,"$remote.new");sftp.rename("$remote.new",remote)}
            val local=File(context.filesDir,"remote-headunit.key")
            val temp=File(context.filesDir,"remote-headunit.key.new");temp.writeText(key);android.system.Os.chmod(temp.path,384)
            check(temp.renameTo(local)){"I305"}
        } finally {sftp.disconnect()}
    }
    fun install(progress:(Int)->Unit) {
        val zip=TBoxPayload.stage(context)
        val sftp=session!!.openChannel("sftp") as ChannelSftp
        try {
            sftp.connect(8000)
            check(exec("mkdir -p $stage; chmod 700 $stage").first==0){"I304"}
            var count=0;var total=0L;val seen=mutableSetOf<String>()
            ZipInputStream(zip.inputStream()).use {input ->
                while(true) {
                    val entry=input.nextEntry ?: break
                    check(!entry.isDirectory && Regex("[a-zA-Z0-9_.-]+").matches(entry.name) && entry.name!=".." && seen.add(entry.name)){"I102"}
                    check(++count<=256){"I102"}
                    val bounded=object:java.io.FilterInputStream(input) {
                        override fun close() {}
                        override fun read(b:ByteArray,off:Int,len:Int):Int {val n=super.read(b,off,len);if(n>0){total+=n;check(total<=256L*1024*1024){"I102"}};return n}
                    }
                    sftp.put(bounded,"$stage/${entry.name}")
                    progress((count*40/40).coerceAtMost(40))
                    input.closeEntry()
                }
            }
            check(seen.containsAll(listOf("vi-setup","manifest.json","manifest.sig"))){"I102"}
            provision()
            check(exec("chmod 700 $stage/vi-setup; nohup $stage/vi-setup $stage >$stage/result.log 2>&1 </dev/null &").first==0){"I304"}
            val deadline=android.os.SystemClock.elapsedRealtime()+15*60*1000L
            while(android.os.SystemClock.elapsedRealtime()<deadline) {
                Thread.sleep(1000)
                val result=exec("tail -c 8192 $stage/result.log")
                val log=result.second
                Regex("VI_INSTALL I[0-9]+ ([0-9]+)").findAll(log).lastOrNull()?.let {progress(40+it.groupValues[1].toInt()*59/100)}
                check(!log.contains("VI_INSTALL_ERROR") && !log.contains("ERROR:")){Regex("I[0-9]{3}").findAll(log).lastOrNull()?.value ?: "I190"}
                if(log.contains("VI_INSTALL_REBOOT")) {
                    progress(96);close();Thread.sleep(5000)
                    while(android.os.SystemClock.elapsedRealtime()<deadline) {
                        try {connect();if(info().optBoolean("complete")){progress(100);return}}catch(_:Exception){}finally {close()}
                        Thread.sleep(2000)
                    }
                    error("I208")
                }
                if(log.contains("\"complete\":true")) {check(info().optBoolean("complete")){"I205"};progress(100);return}
            }
            error("I303")
        } finally {sftp.disconnect();zip.delete()}
    }
    override fun close(){session?.disconnect();session=null}
}
