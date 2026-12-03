package com.abrar.voyahiran.feature.remote.install

import org.junit.Test
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import java.security.MessageDigest

class TBoxAdbTest {
    /** Opt-in against the factory transport via a loopback headunit bridge. */
    @Test fun liveFactoryShellAndBinarySync() {
        val port=System.getenv("VI_TBOX_ADB_TEST_PORT")?.toIntOrNull()
        assumeTrue(port!=null)
        val adb=TBoxAdb("127.0.0.1",port!!)
        adb.check()
        val result=adb.exec("printf 'hello\\n'; exit 7")
        assertEquals(7,result.first);assertEquals("hello\n",result.second)
        val data=ByteArray(70001){(it*37).toByte()}
        val path="/tmp/vi-adb-transfer-test"
        try {
            adb.put(data.inputStream(),path)
            val hash=MessageDigest.getInstance("SHA-256").digest(data).joinToString(""){"%02x".format(it.toInt() and 255)}
            val check=adb.exec("sha256sum $path")
            assertEquals(0,check.first);assertEquals(hash,check.second.trim().substringBefore(' '))
        } finally {adb.exec("rm -f $path")}
    }

    @Test fun livePreparedLargeTransfer() {
        val port=System.getenv("VI_TBOX_ADB_TEST_PORT")?.toIntOrNull()
        val payload=System.getenv("VI_TBOX_ADB_TEST_PAYLOAD")
        assumeTrue(port!=null && payload!=null)
        val adb=TBoxAdb("127.0.0.1",port!!)
        val stage="/tmp/vi-remote-install"
        assertEquals(0,adb.exec("mkdir -p $stage").first)
        java.util.zip.ZipFile(payload!!).use {zip ->
            for(name in listOf("vi-setup","install-guard.sh","manifest.json","manifest.sig")) {
                zip.getInputStream(zip.getEntry(name)).use {adb.put(it,"$stage/$name")}
            }
            val prepared=adb.exec("chmod 700 $stage/vi-setup; $stage/vi-setup --prepare $stage",60000)
            assertEquals(prepared.second,0,prepared.first)
            assertTrue(prepared.second.contains("VI_INSTALL_PREPARED"))
            try {
                val before=adb.exec("cat /proc/sys/kernel/random/boot_id").second
                val entry=zip.getEntry("radio-prebuilt.tar.gz")
                val digest=MessageDigest.getInstance("SHA-256")
                val started=System.nanoTime()
                zip.getInputStream(entry).use {input ->
                    java.security.DigestInputStream(input,digest).use {adb.put(it,"$stage/${entry.name}")}
                }
                val expected=digest.digest().joinToString(""){"%02x".format(it.toInt() and 255)}
                val check=adb.exec("sha256sum $stage/${entry.name}")
                assertEquals(0,check.first)
                assertEquals(expected,check.second.trim().substringBefore(' '))
                assertEquals(before,adb.exec("cat /proc/sys/kernel/random/boot_id").second)
                println("Large transfer verified: ${entry.size} bytes in ${(System.nanoTime()-started)/1000000} ms")
            } finally {
                assertEquals(0,adb.exec("/bin/sh $stage/install-guard.sh stop",20000).first)
                adb.exec("rm -f $stage/radio-prebuilt.tar.gz")
            }
        }
    }
}
