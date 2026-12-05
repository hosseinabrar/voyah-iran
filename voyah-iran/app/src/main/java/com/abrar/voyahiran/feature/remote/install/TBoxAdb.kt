package com.abrar.voyahiran.feature.remote.install

import java.io.ByteArrayOutputStream
import java.io.InputStream
import java.net.InetSocketAddress
import java.net.Socket
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.util.ArrayDeque
import java.util.UUID

/** Bounded client for the factory X adbd. No daemon or authentication setting is changed.
 * Firmware accepts CNXN without AUTH. AUTH is rejected, never bypassed. */
internal class TBoxAdb(private val host:String="172.16.104.20",private val port:Int=5555) {
    fun check() {check(exec("id -u").let {it.first==0 && it.second.trim()=="0"}){"I301"}}
    fun exec(command:String,timeout:Long=15000):Pair<Int,String> {
        val marker="VI_"+UUID.randomUUID().toString().replace("-","")
        Link(host,port,timeout).use {link ->
            link.open("shell:")
            // Legacy factory shell ignores shell:<command>. Use its interactive
            // root shell with unpredictable, line-delimited output/exit markers.
            link.write(("stty -echo; printf '\\n${marker}_BEGIN\\n'; ( $command ); vi_status=\$?; printf '\\n${marker}_END:%s\\n' \"\$vi_status\"; exit\n").toByteArray())
            val out=ByteArrayOutputStream()
            while(true) {
                val bytes=link.read() ?: error("I304")
                out.write(bytes);check(out.size()<=131072){"I304"}
                val text=out.toString("UTF-8").replace("\r","")
                val start=text.indexOf("\n${marker}_BEGIN\n")
                val end=Regex("\n${marker}_END:([0-9]+)\n").find(text)
                if(start>=0 && end!=null) return end.groupValues[1].toInt() to text.substring(start+marker.length+8,end.range.first)
            }
        }
    }
    fun put(input:InputStream,path:String) = openSync().use {it.put(input,path)}

    /** Keep one SYNC stream for a batch. File data remains bounded in memory. */
    fun openSync():SyncSession = SyncSession(Link(host,port,600000,15000))
    internal class SyncSession internal constructor(private val link:Link):java.io.Closeable {
        init {try {link.open("sync:")} catch(e:Exception) {link.close();throw e}}
        fun put(input:InputStream,path:String) {
            require(path.startsWith("/") && !path.contains('\u0000'))
            link.beginOperation(600000)
            // Coalesce SYNC headers/data across record boundaries. A 32KiB DATA
            // plus its 8-byte header used to incur a separate 8-byte WRTE/ACK.
            val pending=ByteArray(link.maxData)
            var used=0
            fun flush() {if(used>0){link.write(pending,used);used=0}}
            fun append(bytes:ByteArray,count:Int=bytes.size) {
                var offset=0
                while(offset<count) {
                    val n=minOf(count-offset,pending.size-used)
                    bytes.copyInto(pending,used,offset,offset+n);used+=n;offset+=n
                    if(used==pending.size)flush()
                }
            }
            fun record(name:String,bytes:ByteArray,count:Int=bytes.size) {
                append(name.toByteArray()+le(count));append(bytes,count)
            }
            try {
                record("SEND","$path,33152".toByteArray()) // regular file, 0600
                val buffer=ByteArray(32768) // preserve the factory-tested SYNC record limit
                while(true) {
                    var n=0
                    while(n<buffer.size) {
                        val count=input.read(buffer,n,buffer.size-n)
                        if(count<0)break
                        if(count==0){val one=input.read();if(one<0)break;buffer[n++]=one.toByte()}
                        else n+=count
                    }
                    if(n==0)break
                    record("DATA",buffer,n)
                }
                append("DONE".toByteArray()+le((System.currentTimeMillis()/1000).toInt()));flush()
                val result=ByteArrayOutputStream()
                while(result.size()<8) {result.write(link.read() ?: error("I304"));check(result.size()<=65536){"I304"}}
                val bytes=result.toByteArray()
                check(bytes.size==8 && bytes.copyOfRange(0,4).contentEquals("OKAY".toByteArray()) &&
                    ByteBuffer.wrap(bytes,4,4).order(ByteOrder.LITTLE_ENDIAN).int==0){"I304"}
            } catch(e:Exception) {link.close();throw e}
        }
        override fun close()=link.close()
    }
    internal class Link(host:String,port:Int,timeout:Long,private val idleTimeout:Long=timeout):java.io.Closeable {
        private val socket=Socket().apply {tcpNoDelay=true}
        private var until=0L
        private val watchdog=java.util.Timer("tbox-adb-deadline",true)
        private var deadlineTask:java.util.TimerTask?=null
        var maxData=4096
            private set
        fun beginOperation(timeout:Long) {
            deadlineTask?.cancel();watchdog.purge()
            until=System.nanoTime()+timeout*1_000_000
            deadlineTask=object:java.util.TimerTask(){override fun run(){socket.close()}}
            watchdog.schedule(deadlineTask,timeout)
        }
        private var peer=0
        private val queued=ArrayDeque<ByteArray>()
        init {
            try {
                beginOperation(timeout)
                socket.connect(InetSocketAddress(host,port),minOf(timeout,8000).toInt())
                packet("CNXN",0x01000000,MAX_DATA,"host::\u0000".toByteArray())
                val hello=receive()
                check(hello.name=="CNXN" && hello.a>=0x01000000 && hello.b>=4096){"I301"}
                maxData=minOf(hello.b,MAX_DATA)
            } catch(e:Exception) {watchdog.cancel();socket.close();throw e}
        }
        private data class Packet(val name:String,val a:Int,val b:Int,val data:ByteArray)
        private fun receive():Packet {
            fun exact(n:Int):ByteArray {
                val bytes=ByteArray(n);var at=0
                while(at<n) {
                    val left=(until-System.nanoTime())/1_000_000;check(left>0){"I303"}
                    socket.soTimeout=minOf(left,idleTimeout).toInt().coerceAtLeast(1)
                    val count=socket.getInputStream().read(bytes,at,n-at);check(count>0){"I304"};at+=count
                };return bytes
            }
            val h=ByteBuffer.wrap(exact(24)).order(ByteOrder.LITTLE_ENDIAN)
            val cmd=h.int;val a=h.int;val b=h.int;val n=h.int;val sum=h.int;val magic=h.int
            check(magic==cmd.inv() && n in 0..MAX_DATA){"I304"}
            val data=exact(n);check(data.sumOf{it.toInt() and 255}==sum){"I304"}
            return Packet(String(le(cmd),Charsets.US_ASCII),a,b,data)
        }
        private fun packet(name:String,a:Int,b:Int,data:ByteArray=byteArrayOf()) {
            check(System.nanoTime()<until){"I303"}
            val cmd=ByteBuffer.wrap(name.toByteArray()).order(ByteOrder.LITTLE_ENDIAN).int
            val frame=ByteArray(24+data.size)
            ByteBuffer.wrap(frame).order(ByteOrder.LITTLE_ENDIAN).apply {
                putInt(cmd);putInt(a);putInt(b);putInt(data.size)
                putInt(data.sumOf{it.toInt() and 255});putInt(cmd.inv());put(data)
            }
            socket.getOutputStream().write(frame)
        }
        fun open(service:String) {
            packet("OPEN",1,0,(service+"\u0000").toByteArray())
            val p=receive();check(p.name=="OKAY" && p.b==1){"I301"};peer=p.a
        }
        fun write(data:ByteArray,count:Int=data.size) {
            var offset=0
            while(offset<count) {
                val end=minOf(offset+maxData,count);packet("WRTE",1,peer,data.copyOfRange(offset,end));offset=end
                while(true) {
                    val p=receive();check(p.a==peer && p.b==1){"I304"}
                    if(p.name=="OKAY")break
                    check(p.name=="WRTE"){"I304"};check(queued.sumOf{it.size}+p.data.size<=131072){"I304"}
                    queued.add(p.data);packet("OKAY",1,peer)
                }
            }
        }
        fun read():ByteArray? {
            if(queued.isNotEmpty())return queued.removeFirst()
            val p=receive();check(p.a==peer && p.b==1){"I304"}
            if(p.name=="CLSE")return null
            check(p.name=="WRTE"){"I304"};packet("OKAY",1,peer);return p.data
        }
        override fun close(){watchdog.cancel();socket.close()}
    }
    companion object {private const val MAX_DATA=256*1024;private fun le(n:Int)=ByteBuffer.allocate(4).order(ByteOrder.LITTLE_ENDIAN).putInt(n).array()}
}
