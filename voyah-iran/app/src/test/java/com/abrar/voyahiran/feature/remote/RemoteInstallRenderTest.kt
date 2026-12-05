package com.abrar.voyahiran.feature.remote

import android.app.Application
import android.graphics.Bitmap
import android.graphics.Canvas
import android.view.Gravity
import android.view.View
import android.widget.FrameLayout
import com.abrar.voyahiran.R
import com.abrar.voyahiran.databinding.ActivityMainBinding
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.*
import java.io.File

@RunWith(RobolectricTestRunner::class)
@Config(sdk=[30],application=Application::class,qualifiers="fa-rIR-w1775dp-h670dp-land-night-mdpi")
@GraphicsMode(GraphicsMode.Mode.NATIVE)
class RemoteInstallRenderTest {
 @Test fun constrainedHeight() {
  val context=org.robolectric.RuntimeEnvironment.getApplication()
  val view=RemoteInstallView(context,true,96,false,null,{},{})
  view.measure(View.MeasureSpec.makeMeasureSpec(1030,View.MeasureSpec.EXACTLY),View.MeasureSpec.makeMeasureSpec(550,View.MeasureSpec.AT_MOST))
  view.layout(0,0,view.measuredWidth,view.measuredHeight)
  org.junit.Assert.assertTrue(view.measuredHeight<=550)
  (0 until view.childCount).forEach { val child=view.getChildAt(it);org.junit.Assert.assertTrue(child.top>=0 && child.bottom<=view.height) }
 }
 @Test fun loading()=render("loading",false)
 @Test fun missingKey()=render("key-required",false)
 @Test fun install()=render("install",false)
 @Test fun update()=render("update",true)
 @Test fun reboot()=render("reboot",true,96)
 @Test fun progress()=render("progress",true,62)
 @Test fun complete()=render("complete",true,complete=true)
 @Test fun failure()=render("failure",true,error="I301")
 @Test @Config(qualifiers="fa-rIR-w1775dp-h670dp-land-mdpi") fun light()=render("install-light",false)
 private fun render(name:String,update:Boolean,progress:Int?=null,complete:Boolean=false,error:String?=null) {
  val controller=org.robolectric.Robolectric.buildActivity(androidx.activity.ComponentActivity::class.java)
  val c=controller.get();c.setTheme(R.style.Theme_VoyahIran);controller.setup()
  val b=ActivityMainBinding.inflate(android.view.LayoutInflater.from(c))
  listOf(b.settingsPage.root,b.displayMediaMapPage.root,b.comfortPage.root,b.apolloPage.root,b.voicePage.root,b.permissionsPage.root,b.aboutPage.root,b.diagnosticsPage.root).forEach{it.visibility=View.GONE}
  b.remotePage.visibility=View.VISIBLE;b.remoteTab.visibility=View.VISIBLE;b.remoteTab.isSelected=true;b.settingsTab.isSelected=false
  b.remotePage.addView(if(name=="loading") remoteLoadingView(c) else RemoteFlowView(c,"ریموت کنترل"),android.widget.LinearLayout.LayoutParams(-1,-1))
  val root=FrameLayout(c);root.addView(b.root,FrameLayout.LayoutParams(-1,-1))
  if(name!="loading") {
  root.addView(View(c).apply {setBackgroundColor(0x99000000.toInt())},FrameLayout.LayoutParams(-1,-1))
  val panel=if(name=="key-required") RemoteKeyRequiredView(c){} else RemoteInstallView(c,update,progress,complete,error,{},{},stage=if(name=="reboot") com.abrar.voyahiran.feature.remote.install.TBoxInstallStage.REBOOTING else com.abrar.voyahiran.feature.remote.install.TBoxInstallStage.INSTALLING)
  val designHeight=if(progress!=null && !complete && error==null)340f else 310f
  val fitScale=minOf(1775f*0.58f/570f,630f*0.84f/designHeight)
  root.addView(panel,FrameLayout.LayoutParams(if(name=="key-required")596 else (570f*fitScale).toInt(),-2,Gravity.CENTER))
  };c.setContentView(root)
  org.robolectric.Shadows.shadowOf(android.os.Looper.getMainLooper()).idle()
  root.measure(View.MeasureSpec.makeMeasureSpec(1775,View.MeasureSpec.EXACTLY),View.MeasureSpec.makeMeasureSpec(670,View.MeasureSpec.EXACTLY));root.layout(0,0,1775,670)
  System.getenv("VI_REMOTE_NOTICE_RENDER")?.let{output->
   val image=Bitmap.createBitmap(1775,670,Bitmap.Config.ARGB_8888);root.draw(Canvas(image))
   if(name=="loading") repeat(20) { Thread.sleep(25);org.robolectric.Shadows.shadowOf(android.os.Looper.getMainLooper()).idle();root.draw(Canvas(image)) }
   File(output,"tbox-$name.png").apply{parentFile.mkdirs();outputStream().use{image.compress(Bitmap.CompressFormat.PNG,100,it)}}
   if(name=="reboot") {
    val panel=root.getChildAt(root.childCount-1) as android.view.ViewGroup
    val label=(0 until panel.childCount).map {panel.getChildAt(it)}.filterIsInstance<android.widget.TextView>().first {it.text.contains("منتظر")}
    val initialBounds=android.graphics.Rect(label.left,label.top,label.right,label.bottom)
    listOf(1,2,3,0).forEachIndexed {index,visible ->
     val text=label.text as android.text.Spanned
     val hidden=text.getSpans(0,text.length,android.text.style.ForegroundColorSpan::class.java).sumOf {text.getSpanEnd(it)-text.getSpanStart(it)}
     org.junit.Assert.assertEquals(visible,3-hidden)
     text.getSpans(0,text.length,android.text.style.ForegroundColorSpan::class.java).forEach {
      org.junit.Assert.assertEquals(text.length-4,text.getSpanStart(it))
      org.junit.Assert.assertEquals(text.length-1-visible,text.getSpanEnd(it))
     }
     org.junit.Assert.assertEquals(initialBounds,android.graphics.Rect(label.left,label.top,label.right,label.bottom))
     root.draw(Canvas(image))
     File(output,"reboot-frame-$index.png").outputStream().use {image.compress(Bitmap.CompressFormat.PNG,100,it)}
     org.robolectric.Shadows.shadowOf(android.os.Looper.getMainLooper()).idleFor(java.time.Duration.ofMillis(450))
    }
   }
  };controller.pause().stop().destroy()
 }
}
