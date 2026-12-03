package com.abrar.voyahiran.feature.remote
import android.app.Application
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.view.Gravity
import android.view.View
import android.widget.FrameLayout
import com.abrar.voyahiran.R
import com.abrar.voyahiran.databinding.ActivityMainBinding
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Test
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.runner.RunWith
import org.robolectric.RuntimeEnvironment
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.*
import java.io.File
@RunWith(RobolectricTestRunner::class)
@Config(sdk=[30],application=Application::class,qualifiers="fa-rIR-w1775dp-h670dp-land-night-mdpi")
@GraphicsMode(GraphicsMode.Mode.NATIVE)
class RemoteNoticeRenderTest {
 @Test fun barDrainsSymmetrically() {
  val c=RuntimeEnvironment.getApplication()
  val bitmap=Bitmap.createBitmap(2,2,Bitmap.Config.ARGB_8888)
  val bar=NoticeBar(c,bitmap,bitmap)
  for(f in listOf(1f,.75f,.5f,.25f,0f)) {
   bar.fraction=f
   bar.measure(View.MeasureSpec.makeMeasureSpec(1000,View.MeasureSpec.EXACTLY),View.MeasureSpec.makeMeasureSpec(10,View.MeasureSpec.EXACTLY))
   bar.layout(0,0,1000,10)
   assertEquals((1000*(1-f)/2).toInt(),bar.getChildAt(0).left)
   assertEquals(1000,bar.getChildAt(0).left+bar.getChildAt(2).right)
  }
 }
 @Test fun threePhones()=render(3,"dark")
 @Test @Config(qualifiers="fa-rIR-w1775dp-h670dp-land-mdpi") fun onePhoneLight()=render(1,"light")
 private fun render(count:Int,theme:String) {
  val output=System.getenv("VI_REMOTE_NOTICE_RENDER");assumeTrue(output!=null)
  val controller=org.robolectric.Robolectric.buildActivity(androidx.activity.ComponentActivity::class.java)
  val c=controller.get();c.setTheme(R.style.Theme_VoyahIran);controller.setup()
  val b=ActivityMainBinding.inflate(android.view.LayoutInflater.from(c))
  listOf(b.settingsPage.root,b.displayMediaMapPage.root,b.comfortPage.root,b.apolloPage.root,b.voicePage.root,b.permissionsPage.root,b.aboutPage.root,b.diagnosticsPage.root).forEach{it.visibility=View.GONE}
  val devices=JSONArray().apply {repeat(count) {put(JSONObject().put("id","id-$it").put("name",listOf("گوشی من","گوشی دوم","گوشی سوم")[it]).put("lastAccessAt",1806500000L-3600).put("platform",if(it==1)"Android" else "iOS").put("wakeNumbers",JSONArray().put(listOf("+989121234567","+989129876543","+989361234567")[it]).apply {if(it==0)put("+989351234567")}))}}
  b.remotePage.visibility=View.VISIBLE;b.remoteTab.visibility=View.VISIBLE;b.remoteTab.isSelected=true;b.settingsTab.isSelected=false
  b.remotePage.addView(RemoteDevicesView(c,devices,{}, {}, {}),android.widget.LinearLayout.LayoutParams(-1,-1))
  val root=FrameLayout(c);root.addView(b.root,FrameLayout.LayoutParams(-1,-1))
  root.addView(View(c).apply {setBackgroundColor(0x99000000.toInt())},FrameLayout.LayoutParams(-1,-1))
  fun bitmap(name:String)=c.assets.open(name).use {BitmapFactory.decodeStream(it)!!}
  val panel=RemoteNoticeView(c,devices,bitmap("remote/pairing-phone.webp"),bitmap("passenger/baked/clock-stack-bar-blue-cap.png"),bitmap("passenger/baked/clock-stack-bar-blue-body.png")) {}
  root.addView(panel,FrameLayout.LayoutParams(1070,602,Gravity.CENTER))
  c.setContentView(root)
  org.robolectric.Shadows.shadowOf(android.os.Looper.getMainLooper()).idle()
  root.measure(View.MeasureSpec.makeMeasureSpec(1775,View.MeasureSpec.EXACTLY),View.MeasureSpec.makeMeasureSpec(670,View.MeasureSpec.EXACTLY));root.layout(0,0,1775,670)
  fun check(v:View) {if(v is android.widget.TextView) {assertEquals("clipped text ${v.text}",0,v.layout?.let { l -> (0 until l.lineCount).sumOf {l.getEllipsisCount(it)}} ?: 0)};if(v is android.view.ViewGroup)repeat(v.childCount){check(v.getChildAt(it))}}
  check(panel)
  org.robolectric.Shadows.shadowOf(android.os.Looper.getMainLooper()).idle()
  val img=Bitmap.createBitmap(1775,670,Bitmap.Config.ARGB_8888);root.draw(Canvas(img))
  File(output!!,"notice-$theme-$count.png").apply {parentFile.mkdirs();outputStream().use{img.compress(Bitmap.CompressFormat.PNG,100,it)}}
 }
}
