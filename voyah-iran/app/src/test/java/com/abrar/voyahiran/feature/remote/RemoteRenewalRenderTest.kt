package com.abrar.voyahiran.feature.remote

import android.app.Application
import android.graphics.Bitmap
import android.graphics.Canvas
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.FrameLayout
import android.widget.TextView
import com.abrar.voyahiran.R
import com.abrar.voyahiran.databinding.ActivityMainBinding
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.*
import java.io.File

@RunWith(RobolectricTestRunner::class)
@Config(sdk=[30],application=Application::class,qualifiers="fa-rIR-w1775dp-h670dp-land-night-mdpi")
@GraphicsMode(GraphicsMode.Mode.NATIVE)
class RemoteRenewalRenderTest {
 @Test fun beforeRenewal()=render(false,"dark")
 @Test fun afterRenewal()=render(true,"dark")
 @Test @Config(qualifiers="fa-rIR-w1775dp-h670dp-land-mdpi") fun lightTheme()=render(false,"light")
 private fun render(after:Boolean,theme:String) {
  val controller=org.robolectric.Robolectric.buildActivity(androidx.activity.ComponentActivity::class.java)
  val c=controller.get();c.setTheme(R.style.Theme_VoyahIran);controller.setup()
  val now=1806500000L
  val devices=JSONArray().apply {repeat(3){i->put(JSONObject().put("id","id-$i")
   .put("name",listOf("گوشی من","گوشی دوم","گوشی سوم")[i]).put("lastAccessAt",1806500000L-3600).put("platform",if(i==1)"Android" else "iOS")
   .put("expiresAt",now+86400*(if(after&&i==1)30 else listOf(23,5,2)[i]))
   .put("wakeNumbers",JSONArray().put(listOf("+989121234567","+989129876543","+989361234567")[i]).apply {if(i==0)put("+989351234567")}))}}
  val b=ActivityMainBinding.inflate(android.view.LayoutInflater.from(c))
  listOf(b.settingsPage.root,b.displayMediaMapPage.root,b.comfortPage.root,b.apolloPage.root,b.voicePage.root,b.permissionsPage.root,b.aboutPage.root,b.diagnosticsPage.root).forEach{it.visibility=View.GONE}
  b.remotePage.visibility=View.VISIBLE;b.remoteTab.visibility=View.VISIBLE;b.remoteTab.isSelected=true;b.settingsTab.isSelected=false
  b.remotePage.addView(RemoteDevicesView(c,devices,{}, {}, {}),android.widget.LinearLayout.LayoutParams(-1,-1))
  val root=FrameLayout(c);root.addView(b.root,FrameLayout.LayoutParams(-1,-1))
  root.addView(View(c).apply {setBackgroundColor(0x99000000.toInt())},FrameLayout.LayoutParams(-1,-1))
  var renewed="";var revoked="";var closed=false
  val panel=RemoteRenewalView(c,devices,now,if(after)setOf("id-1") else emptySet(),false,{renewed=it},{revoked=it},{closed=true})
  root.addView(panel,FrameLayout.LayoutParams(1194,603,Gravity.CENTER))
  c.setContentView(root)
  org.robolectric.Shadows.shadowOf(android.os.Looper.getMainLooper()).idle()
  root.measure(View.MeasureSpec.makeMeasureSpec(1775,View.MeasureSpec.EXACTLY),View.MeasureSpec.makeMeasureSpec(670,View.MeasureSpec.EXACTLY));root.layout(0,0,1775,670)
  val texts=mutableListOf<TextView>()
  fun visit(v:View){if(v is TextView){texts.add(v);assertEquals("clipped ${v.text}",0,v.layout?.let {l->(0 until l.lineCount).sumOf{l.getEllipsisCount(it)}}?:0)};if(v is ViewGroup)repeat(v.childCount){visit(v.getChildAt(it))}}
  visit(panel)
  assertEquals(3,texts.count{it.text=="لغو دسترسی"})
  assertEquals(3,texts.count{it.text.toString().startsWith("گوشی ")})
  assertEquals(2,texts.count{it.text=="–"})
  assertFalse(texts.any{it.text.toString().contains("فقط از داخل")})
  texts.first{it.text=="تمدید ۳۰ روزه"}.performClick();assertEquals("id-0",renewed)
  texts.first{it.text=="لغو دسترسی"}.performClick();assertEquals("id-0",revoked)
  texts.single{it.text==if(after)"بستن" else "بعداً"}.performClick();assertTrue(closed)
  if(after)assertFalse(texts.single{it.text=="تمدید شد"}.isEnabled)
  org.robolectric.Shadows.shadowOf(android.os.Looper.getMainLooper()).idle()
  System.getenv("VI_REMOTE_NOTICE_RENDER")?.let{output->
   val image=Bitmap.createBitmap(1775,670,Bitmap.Config.ARGB_8888);root.draw(Canvas(image))
   File(output,"renewal-$theme-${if(after)"after" else "before"}.png").apply{parentFile.mkdirs();outputStream().use{image.compress(Bitmap.CompressFormat.PNG,100,it)}}
  }
  controller.pause().stop().destroy()
 }
}
