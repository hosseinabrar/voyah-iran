package com.abrar.voyahiran.core.bridge
import org.junit.Assert.*
import org.junit.Test
import java.io.File
class LauncherMapAnchorTest {
 @Test fun anchorsHaveIndependentTasksOnEachPreview() {
  for(display in listOf(7,9)){
   val args=LauncherMapBridge.anchorLaunchArguments(display)
   assertEquals(display.toString(),args[args.indexOf("--display")+1])
   val flags=args[args.indexOf("-f")+1].removePrefix("0x").toLong(16)
   assertEquals(0x18000000L,flags and 0x18000000L)
  }
  val anchor=Regex("<activity[^>]*LauncherMapAnchorActivity[^>]*>").find(File("src/main/AndroidManifest.xml").readText())!!.value
  assertTrue(anchor.contains("android:launchMode=\"standard\""))
  assertFalse(anchor.contains("singleTask"))
 }
}
