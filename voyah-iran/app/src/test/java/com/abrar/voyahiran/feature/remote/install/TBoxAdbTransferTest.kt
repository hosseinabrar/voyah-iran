package com.abrar.voyahiran.feature.remote.install

import org.junit.Test
import org.junit.Assert.*
import java.io.ByteArrayOutputStream
import java.io.InputStream
import java.net.ServerSocket
import java.net.Socket
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit

/** Real TCP against a bounded factory-protocol peer. No vehicle required. */
class TBoxAdbTransferTest {
    private data class Frame(val name:String,val a:Int,val b:Int,val data:ByteArray)
    private fun le(n:Int)=ByteBuffer.allocate(4).order(ByteOrder.LITTLE_ENDIAN).putInt(n).array()
    private fun read(s:Socket):Frame {
        fun exact(n:Int):ByteArray {val b=ByteArray(n);var at=0;while(at<n){val k=s.getInputStream().read(b,at,n-at);check(k>0);at+=k};return b}
        val h=ByteBuffer.wrap(exact(24)).order(ByteOrder.LITTLE_ENDIAN)
        val cmd=h.int;val a=h.int;val b=h.int;val n=h.int;val sum=h.int;assertEquals(cmd.inv(),h.int)
        check(n in 0..262144);val bytes=exact(n);assertEquals(sum,bytes.sumOf{it.toInt() and 255})
        return Frame(String(le(cmd),Charsets.US_ASCII),a,b,bytes)
    }
    private fun send(s:Socket,name:String,a:Int,b:Int,data:ByteArray=byteArrayOf(),corrupt:Boolean=false) {
        val cmd=ByteBuffer.wrap(name.toByteArray()).order(ByteOrder.LITTLE_ENDIAN).int
        s.getOutputStream().write(le(cmd)+le(a)+le(b)+le(data.size)+le(data.sumOf{it.toInt() and 255}+(if(corrupt)1 else 0))+le(cmd.inv())+data)
    }
    private fun peer(block:(Int)->Unit,server:(Socket)->Unit) {
        ServerSocket(0).use {listener ->
            val executor=Executors.newSingleThreadExecutor()
            val future=executor.submit {listener.accept().use {s->s.tcpNoDelay=true;s.soTimeout=5000;server(s)}}
            try {block(listener.localPort);future.get(10,TimeUnit.SECONDS)} finally {executor.shutdownNow()}
        }
    }
    private fun transfer(max:Int,shortReads:Boolean=false) {
        val payload=ByteArray(1024*1024+37){(it*37).toByte()}
        var writes=0;var largest=0;var completed=0
        peer({port ->
            TBoxAdb("127.0.0.1",port).openSync().use {sync ->
                val source=if(shortReads)object:InputStream(){var at=0;override fun read()=if(at==payload.size)-1 else payload[at++].toInt() and 255
                    override fun read(b:ByteArray,off:Int,len:Int):Int {if(at==payload.size)return -1;val n=minOf(113,len,payload.size-at);payload.copyInto(b,off,at,at+n);at+=n;return n}}
                    else payload.inputStream()
                sync.put(source,"/tmp/large.bin")
                sync.put(byteArrayOf().inputStream(),"/tmp/empty.bin")
            }
        },{s ->
            val hello=read(s);assertEquals("CNXN",hello.name);assertEquals(262144,hello.b)
            send(s,"CNXN",0x01000000,max,"device::\u0000".toByteArray())
            assertEquals("sync:\u0000",String(read(s).data));send(s,"OKAY",7,1)
            var buffered=byteArrayOf();val file=ByteArrayOutputStream();var path=""
            while(completed<2) {
                val packet=read(s);assertEquals("WRTE",packet.name);assertEquals(1,packet.a);assertEquals(7,packet.b)
                assertTrue(packet.data.size<=max);writes++;largest=maxOf(largest,packet.data.size)
                buffered+=packet.data
                var done=false
                while(buffered.size>=8) {
                    val name=String(buffered,0,4);val n=ByteBuffer.wrap(buffered,4,4).order(ByteOrder.LITTLE_ENDIAN).int
                    if(name=="DONE") {
                        buffered=buffered.copyOfRange(8,buffered.size)
                        assertEquals(if(completed==0)"/tmp/large.bin,33152" else "/tmp/empty.bin,33152",path)
                        assertArrayEquals(if(completed==0)payload else byteArrayOf(),file.toByteArray())
                        file.reset();completed++;done=true;break
                    }
                    check(n in 0..65536);if(buffered.size<8+n)break
                    val bytes=buffered.copyOfRange(8,8+n)
                    when(name){"SEND"->path=String(bytes);"DATA"->file.write(bytes);else->error(name)}
                    buffered=buffered.copyOfRange(8+n,buffered.size)
                }
                // Reply before the last transport ACK exercises the duplex queue.
                if(done){send(s,"WRTE",7,1,"OKAY".toByteArray()+le(0));assertEquals("OKAY",read(s).name)}
                send(s,"OKAY",7,1)
            }
            assertTrue(buffered.isEmpty())
        })
        assertEquals(2,completed);assertEquals(max,largest)
        val records=(payload.size+32767)/32768
        val streamSize=8+"/tmp/large.bin,33152".toByteArray().size+records*8+payload.size+8
        assertEquals((streamSize+max-1)/max+1,writes)
        println("SYNC max=$max shortReads=$shortReads: $writes WRTE for ${payload.size} bytes + empty file, one connection")
    }
    @Test fun legacy4kStreamCoalescesRecordsAndReusesConnection()=transfer(4096)
    @Test fun negotiated64kStreamTransfersWithout4kCeiling()=transfer(65536)
    @Test fun shortInputReadsDoNotCreateTinyTransportPackets()=transfer(4096,true)
    @Test fun authenticationChallengeIsRejected() {
        peer({port -> assertThrows(IllegalStateException::class.java){TBoxAdb("127.0.0.1",port).openSync()}},
            {s->read(s);send(s,"AUTH",1,0,ByteArray(20))})
    }
    @Test fun invalidPeerMaximumIsRejected() {
        peer({port -> assertThrows(IllegalStateException::class.java){TBoxAdb("127.0.0.1",port).openSync()}},
            {s->read(s);send(s,"CNXN",0x01000000,0)})
    }
    @Test fun corruptedFrameIsRejected() {
        peer({port -> assertThrows(IllegalStateException::class.java){TBoxAdb("127.0.0.1",port).openSync()}},
            {s->read(s);send(s,"CNXN",0x01000000,4096,"device::".toByteArray(),true)})
    }
    @Test fun remoteFileFailureIsNotReportedAsSuccess() {
        peer({port -> TBoxAdb("127.0.0.1",port).openSync().use {sync->assertThrows(IllegalStateException::class.java){sync.put(byteArrayOf().inputStream(),"/tmp/no-space")}}},
            {s->read(s);send(s,"CNXN",0x01000000,4096);read(s);send(s,"OKAY",7,1);read(s);send(s,"OKAY",7,1);send(s,"WRTE",7,1,"FAIL".toByteArray()+le(0))})
    }
    @Test fun missingAcknowledgementHasBoundedDeadline() {
        peer({port ->
            val start=System.nanoTime()
            assertThrows(Exception::class.java) {
                TBoxAdb.Link("127.0.0.1",port,150).use {it.open("sync:")}
            }
            assertTrue(TimeUnit.NANOSECONDS.toMillis(System.nanoTime()-start)<2000)
        },{s->read(s);send(s,"CNXN",0x01000000,4096);read(s);Thread.sleep(250)})
    }
    @Test fun fragmentedSyncStatusIsAccepted() {
        peer({port -> TBoxAdb("127.0.0.1",port).openSync().use {it.put(byteArrayOf().inputStream(),"/tmp/empty")}},
            {s->read(s);send(s,"CNXN",0x01000000,4096);read(s);send(s,"OKAY",7,1);read(s);send(s,"OKAY",7,1)
             send(s,"WRTE",7,1,"OK".toByteArray());assertEquals("OKAY",read(s).name)
             send(s,"WRTE",7,1,"AY".toByteArray()+le(0));assertEquals("OKAY",read(s).name)})
    }

}
