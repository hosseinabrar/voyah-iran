package com.abrar.voyahiran.feature.remote.install

import android.content.Context
import com.abrar.voyahiran.feature.subscription.SubscriptionRepository
import com.jcraft.jsch.ChannelExec
import com.jcraft.jsch.ChannelSftp
import com.jcraft.jsch.JSch
import com.jcraft.jsch.Session
import java.io.File
import java.util.zip.ZipInputStream
import java.util.zip.ZipFile
import org.json.JSONObject

/** OEM bootstrap transport. Package authenticity is enforced by vi-setup.
 * Custom credentials are private provisioning data; never bundled, logged or shown in UI.
 */
internal class TBoxTransport(private val context:Context):java.io.Closeable {
    private var session:Session?=null
    private var adb:TBoxAdb?=null
    private val stage="/tmp/vi-remote-install"
    fun connect() {
        val ssh=JSch()
        val identity=File(context.filesDir,"tbox-bootstrap.key")
        if(identity.isFile) ssh.addIdentity(identity.path)
        val s=ssh.getSession("root","172.16.104.20",22)
        val password=File(context.filesDir,"tbox-bootstrap.password")
        // Owner-supplied bootstrap default; a private override (including empty) takes precedence.
        s.setPassword(if(password.isFile) password.readText().trimEnd() else "12345")
        // OEM initial access is deliberately independent of our package trust.
        s.setConfig("StrictHostKeyChecking","no")
        s.setConfig("PreferredAuthentications","publickey,password,keyboard-interactive")
        s.timeout=15000;s.setServerAliveInterval(5000)
        try {s.connect(8000);session=s} catch(e:Exception){
            s.disconnect()
            try {TBoxAdb().also {it.check();adb=it}} catch(fallback:Exception) {throw IllegalStateException("I301",fallback)}
        }
    }
    private fun exec(command:String,timeout:Long=15000):Pair<Int,String> {
        adb?.let {return it.exec(command,timeout)}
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
    private interface Files {
        fun connect(timeout:Int)
        fun put(input:java.io.InputStream,path:String)
        fun chmod(mode:Int,path:String)
        fun rename(from:String,to:String)
        fun disconnect()
    }
    private fun files():Files {
        val bridge=adb
        if(bridge!=null)return object:Files {
            private fun quote(path:String)="'"+path.replace("'","'\"'\"'")+"'"
            private var sync:TBoxAdb.SyncSession?=null
            override fun connect(timeout:Int) {}
            override fun put(input:java.io.InputStream,path:String) {
                val current=sync ?: bridge.openSync().also {sync=it}
                current.put(input,path)
            }
            override fun chmod(mode:Int,path:String) {check(bridge.exec("chmod ${mode.toString(8)} ${quote(path)}").first==0){"I304"}}
            override fun rename(from:String,to:String) {check(bridge.exec("mv ${quote(from)} ${quote(to)}").first==0){"I304"}}
            override fun disconnect() {sync?.close();sync=null}
        }
        val channel=session!!.openChannel("sftp") as ChannelSftp
        return object:Files {
            override fun connect(timeout:Int)=channel.connect(timeout)
            override fun put(input:java.io.InputStream,path:String)=channel.put(input,path)
            override fun chmod(mode:Int,path:String)=channel.chmod(mode,path)
            override fun rename(from:String,to:String)=channel.rename(from,to)
            override fun disconnect()=channel.disconnect()
        }
    }
    fun info():JSONObject {
        val (status,value)=exec("if [ -f /data/vi-remote/package-manifest.json ]; then cat /data/vi-remote/package-manifest.json; elif [ -x /data/vi-remote/bin/r1 ]; then echo '{\"installed\":true,\"versionCode\":0}'; else echo '{}'; fi")
        check(status==0){"I302"}
        val info=JSONObject(value)
        val probe=if(info.has("versionCode"))exec("/bin/sh /data/vi-remote/bin/install-status.sh") else null
        val code=probe?.second?.let {Regex("incomplete (I[0-9]{3})").find(it)?.groupValues?.get(1)}
        val failed=if(code=="I205")exec("systemctl is-failed --quiet vi-remote-sms.service vi-remote-agent.service vi-remote-collector.service").first==0 else false
        return JSONObject().put("installed",info.has("versionCode")).put("versionCode",info.optInt("versionCode"))
            .put("complete",probe?.first==0).put("statusCode",code).put("serviceFailed",failed)
    }
    fun provision() {
        val sftp=files()
        try {
            sftp.connect(8000)
            check(exec("mkdir -p /usr/local/lib/vi-remote; chmod 700 /usr/local/lib/vi-remote").first==0){"I304"}
            val remote="/usr/local/lib/vi-remote/.c8"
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
    fun install(progress:(Int,TBoxInstallStage)->Unit) {
        progress(0,TBoxInstallStage.PREPARING)
        val zip=TBoxPayload.stage(context)
        val sftp=files()
        try {
            sftp.connect(8000)
            check(exec("mkdir -p $stage; chmod 700 $stage").first==0){"I304"}
            progress(1,TBoxInstallStage.PREPARING_DEVICE)
            ZipFile(zip).use { archive ->
                for(name in listOf("vi-setup","install-guard.sh","manifest.json","manifest.sig")) {
                    val entry=archive.getEntry(name) ?: error("I102")
                    archive.getInputStream(entry).use {sftp.put(it,"$stage/$name")}
                }
            }
            // Release the preparation stream before running device-side setup.
            if(adb!=null)sftp.disconnect()
            val prepared=exec("chmod 700 $stage/vi-setup && $stage/vi-setup --prepare $stage",60000)
            check(prepared.first==0 && prepared.second.contains("VI_INSTALL_PREPARED")){Regex("VI_INSTALL_ERROR (I[0-9]{3})").find(prepared.second)?.groupValues?.get(1) ?: "I106"}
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
                    progress((count*40/40).coerceAtMost(40),TBoxInstallStage.TRANSFERRING)
                    input.closeEntry()
                }
            }
            check(seen.containsAll(listOf("vi-setup","manifest.json","manifest.sig"))){"I102"}
            if(adb!=null)sftp.disconnect()
            provision()
            progress(40,TBoxInstallStage.VERIFYING)
            check(exec("chmod 700 $stage/vi-setup; nohup $stage/vi-setup $stage >$stage/result.log 2>&1 </dev/null &").first==0){"I304"}
            val deadline=android.os.SystemClock.elapsedRealtime()+15*60*1000L
            while(android.os.SystemClock.elapsedRealtime()<deadline) {
                Thread.sleep(1000)
                val result=exec("tail -c 8192 $stage/result.log")
                val log=result.second
                if(log.contains("VI_INSTALL_ERROR") || log.contains("ERROR:")) {
                    java.io.File(context.filesDir,"tbox-install-device-error.txt").runCatching {
                        writeText(TBoxInstallDiagnostics.deviceSummary(log))
                    }
                }
                Regex("VI_INSTALL (I[0-9]+) ([0-9]+)").findAll(log).lastOrNull()?.let {progress(minOf(95,40+it.groupValues[2].toInt()*59/100),TBoxInstallStage.checkpoint(it.groupValues[1]))}
                check(!log.contains("VI_INSTALL_ERROR") && !log.contains("ERROR:")){Regex("ERROR: (I[0-9]{3})").find(log)?.groupValues?.get(1) ?: Regex("VI_INSTALL_ERROR (I[0-9]{3})").find(log)?.groupValues?.get(1) ?: "I190"}
                val radioReboot=log.contains("VI_INSTALL_REBOOT")
                if(radioReboot || log.contains("\"complete\":true")) {
                    close()
                    if(radioReboot) {
                        progress(96,TBoxInstallStage.REBOOTING)
                        Thread.sleep(5000)
                    }
                    var rebootDeadline=minOf(deadline,android.os.SystemClock.elapsedRealtime()+6*60*1000L)
                    var fixRebootFrom:String?=null
                    var lastCode="I208"
                    while(android.os.SystemClock.elapsedRealtime()<rebootDeadline) {
                        var fixesFailed=false
                        var vinUnavailable=false
                        val state=try {
                            connect()
                            val previousBoot=fixRebootFrom
                            if(previousBoot!=null) {
                                val (status,current)=exec("cat /proc/sys/kernel/random/boot_id")
                                if(status!=0 || current.trim().isEmpty() || current.trim()==previousBoot) null else {
                                    progress(98,TBoxInstallStage.CHECKING)
                                    info()
                                }
                            } else {
                                val bootCommand=if(radioReboot)
                                    "cat /data/vi-remote/radio/reboot-from && echo && cat /proc/sys/kernel/random/boot_id"
                                else "cat /proc/sys/kernel/random/boot_id"
                                val (rc,boot)=exec(bootCommand)
                                val ids=boot.trim().split(Regex("\\s+"))
                                val ready=rc==0 && boot.isNotBlank() && (if(radioReboot)
                                    ids.size==2 && ids.first()!=ids.last() else ids.size==1)
                                if(!ready) null else {
                                    // r11 reads the original OEM identifier even when C is displayed as X.
                                    val (result,oemId)=exec(
                                        "if [ -f /mnt/hirain_app/usr/etc/software_versions.xml ]; then " +
                                        "/data/vi-remote/bin/r7 r11 /mnt/hirain_app/usr/etc/software_versions.xml; " +
                                        "else /data/vi-remote/bin/r7 r11 /mnt/hirain_app/etc/software_versions.xml; fi"
                                    )
                                    val family=oemId.trim().take(4)
                                    if(result!=0 || family !in setOf("H97C","H97X")) {
                                        lastCode="I103"
                                        throw IllegalStateException(lastCode)
                                    }
                                    if(family=="H97C") {
                                        progress(96,TBoxInstallStage.POST_REBOOT)
                                        Thread.sleep(10_000)
                                        // readVin validates the 17-character VIN alphabet before shell interpolation.
                                        val vin=runCatching { SubscriptionRepository(context).readVin() }.getOrNull()
                                        vinUnavailable=vin==null
                                        if(vin!=null) {
                                            fixesFailed=exec("/bin/sh /data/vi-remote/bin/x-to-c-fixes.sh '$vin'").first!=0
                                            if(!fixesFailed) {
                                                // Record before dispatch: a lost connection may mean reboot already started.
                                                fixRebootFrom=ids.last()
                                                lastCode="I316"
                                                rebootDeadline=minOf(deadline,android.os.SystemClock.elapsedRealtime()+6*60*1000L)
                                                progress(97,TBoxInstallStage.REBOOTING)
                                                val (code,_)=exec("nohup /bin/sh -c 'sleep 3; /sbin/reboot' </dev/null >/dev/null 2>&1 &")
                                                if(code==0) lastCode="I208"
                                            }
                                        }
                                    }
                                    if(vinUnavailable || fixesFailed || fixRebootFrom!=null) null else {
                                        progress(98,TBoxInstallStage.CHECKING)
                                        info()
                                    }
                                }
                            }
                        } catch(_:Exception){null}finally {close()}
                        check(!vinUnavailable){"I137"}
                        check(!fixesFailed){"I136"}
                        if(state!=null) {
                            if(state.optBoolean("complete")){progress(100,TBoxInstallStage.CHECKING);return}
                            state.optString("statusCode").takeIf {Regex("I[0-9]{3}").matches(it)}?.let {lastCode=it}
                            // Terminal service failure is not a slow reconnect. Surface it now.
                            check(!state.optBoolean("serviceFailed")){lastCode}
                        }
                        Thread.sleep(2000)
                    }
                    error(lastCode)
                }
            }
            error("I303")
        } finally {sftp.disconnect();zip.delete()}
    }
    override fun close(){session?.disconnect();session=null;adb=null}
}
