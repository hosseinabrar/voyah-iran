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
    fun put(input:InputStream,path:String) {
        require(path.startsWith("/") && !path.contains('\u0000'))
        Link(host,port,120000).use {link ->
            link.open("sync:")
            fun record(name:String,bytes:ByteArray) {link.write(name.toByteArray()+le(bytes.size)+bytes)}
            record("SEND","$path,33152".toByteArray()) // regular file, 0600
            val buffer=ByteArray(32768)
            while(true) {val n=input.read(buffer);if(n<0)break;if(n>0)record("DATA",buffer.copyOf(n))}
            link.write("DONE".toByteArray()+le((System.currentTimeMillis()/1000).toInt()))
            val result=ByteArrayOutputStream()
            while(result.size()<8) {result.write(link.read() ?: error("I304"));check(result.size()<=65536){"I304"}}
            check(result.toByteArray().copyOfRange(0,4).contentEquals("OKAY".toByteArray())){"I304"}
        }
    }
    private class Link(host:String,port:Int,timeout:Long):java.io.Closeable {
        private val socket=Socket().apply {tcpNoDelay=true}
        private val until=System.nanoTime()+timeout*1_000_000
        private val watchdog=java.util.Timer("tbox-adb-deadline",true).apply {schedule(object:java.util.TimerTask(){override fun run(){socket.close()}},timeout)}
        private var peer=0
        private val queued=ArrayDeque<ByteArray>()
        init {
            try {
                socket.connect(InetSocketAddress(host,port),minOf(timeout,8000).toInt())
                packet("CNXN",0x01000000,4096,"host::\u0000".toByteArray())
                check(receive().name=="CNXN"){"I301"}
            } catch(e:Exception) {watchdog.cancel();socket.close();throw e}
        }
        private data class Packet(val name:String,val a:Int,val b:Int,val data:ByteArray)
        private fun receive():Packet {
            fun exact(n:Int):ByteArray {
                val bytes=ByteArray(n);var at=0
                while(at<n) {
                    val left=(until-System.nanoTime())/1_000_000;check(left>0){"I303"}
                    socket.soTimeout=minOf(left,Int.MAX_VALUE.toLong()).toInt().coerceAtLeast(1)
                    val count=socket.getInputStream().read(bytes,at,n-at);check(count>0){"I304"};at+=count
                };return bytes
            }
            val h=ByteBuffer.wrap(exact(24)).order(ByteOrder.LITTLE_ENDIAN)
            val cmd=h.int;val a=h.int;val b=h.int;val n=h.int;val sum=h.int;val magic=h.int
            check(magic==cmd.inv() && n in 0..1048576){"I304"}
            val data=exact(n);check(data.sumOf{it.toInt() and 255}==sum){"I304"}
            return Packet(String(le(cmd),Charsets.US_ASCII),a,b,data)
        }
        private fun packet(name:String,a:Int,b:Int,data:ByteArray=byteArrayOf()) {
            check(System.nanoTime()<until){"I303"}
            val cmd=ByteBuffer.wrap(name.toByteArray()).order(ByteOrder.LITTLE_ENDIAN).int
            socket.getOutputStream().write(le(cmd)+le(a)+le(b)+le(data.size)+le(data.sumOf{it.toInt() and 255})+le(cmd.inv())+data)
        }
        fun open(service:String) {
            packet("OPEN",1,0,(service+"\u0000").toByteArray())
            val p=receive();check(p.name=="OKAY" && p.b==1){"I301"};peer=p.a
        }
        fun write(data:ByteArray) {
            var offset=0
            while(offset<data.size) {
                val end=minOf(offset+4096,data.size);packet("WRTE",1,peer,data.copyOfRange(offset,end));offset=end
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
    companion object {private fun le(n:Int)=ByteBuffer.allocate(4).order(ByteOrder.LITTLE_ENDIAN).putInt(n).array()}
}
