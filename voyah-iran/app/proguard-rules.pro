# Root entry point is launched by app_process outside Android component discovery.
-keep class com.abrar.voyahiran.core.bridge.BridgeServer {
    public static void main(java.lang.String[]);
}
# The installer and fixed shell commands address these components by literal name.
-keepnames class com.abrar.voyahiran.** extends android.app.Activity
-keepnames class com.abrar.voyahiran.** extends android.app.Service
-keepnames class com.abrar.raha.feedback.RahaOverlayService
# Native speech interfaces use JNI/JNA names and reflective native structures.
# Preserve vendor bindings, not our recognizer or execution implementation.
-keep class com.sun.jna.** { *; }
# JNA ships optional desktop AWT helpers. Android/Vosk never calls them.
# Suppress only these unavailable desktop types, not other missing dependencies.
-dontwarn java.awt.Component
-dontwarn java.awt.GraphicsEnvironment
-dontwarn java.awt.HeadlessException
-dontwarn java.awt.Window
-keep class org.vosk.** { *; }
-keep class com.k2fsa.sherpa.onnx.** { *; }
# Keep stack traces retraceable with the private per-release mapping file.
-keepattributes SourceFile,LineNumberTable
-renamesourcefileattribute SourceFile


-keep class com.abrar.voyahiran.core.bridge.AppInventory { public static void main(java.lang.String[]); }

-keepnames class com.abrar.voyahiran.feature.media.SteeringMediaListener

# Preserve protection ownership boundaries without preserving internal names.
# R8 may remove unused code and rename classes/members. Disabling optimization
# also prevents generated lambda holders from merging across the root/DPT boundary;
# package keep rules alone do not cover R8's newly generated shared holders.
-dontoptimize
# Keep renamed classes in a qualified namespace. The conservative reflection
# dependency scanner also examines string literals in reflective methods:
# default-package names such as "on" can collide with ordinary OEM values and
# accidentally pull the entire Android UI into the app_process exclusion graph.
# Manifest/root entry points retained by keep/keepnames keep their required names.
-repackageclasses com.abrar.voyahiran.obfuscated
-keep,allowshrinking,allowobfuscation class com.abrar.** { *; }
# Keep protection boundaries/auditable class identities, but obfuscate names.
# Generated sealing key and reader must be selected into DPT, never plain root DEX.
-keep,allowobfuscation class com.abrar.raha.intent.** { *; }
-keep,allowobfuscation class com.abrar.voyahiran.feature.remote.install.** { *; }
# JNA resolves these custom native interfaces and their method names reflectively.
-keep interface * extends com.sun.jna.Library { *; }

# The offline passenger document calls this method by its literal JavaScript name.
-keepclassmembers class * {
    @android.webkit.JavascriptInterface <methods>;
}

# JSch selects negotiated algorithms by class name.
-keep class com.jcraft.jsch.** { *; }
-dontwarn org.bouncycastle.**
-dontwarn com.jcraft.jsch.agentproxy.**

# JSch desktop agent, Kerberos and optional log adapters are not used by the
# Android TCP/password/private-key installer transport. Keep SSH algorithms above.
-dontwarn com.sun.jna.platform.win32.BaseTSD$ULONG_PTR
-dontwarn com.sun.jna.platform.win32.Kernel32
-dontwarn com.sun.jna.platform.win32.User32
-dontwarn com.sun.jna.platform.win32.WinBase$SECURITY_ATTRIBUTES
-dontwarn com.sun.jna.platform.win32.WinBase
-dontwarn com.sun.jna.platform.win32.WinDef$HWND
-dontwarn com.sun.jna.platform.win32.WinDef$LPARAM
-dontwarn com.sun.jna.platform.win32.WinDef$LRESULT
-dontwarn com.sun.jna.platform.win32.WinDef$WPARAM
-dontwarn com.sun.jna.platform.win32.WinNT$HANDLE
-dontwarn com.sun.jna.platform.win32.WinUser$COPYDATASTRUCT
-dontwarn org.apache.logging.log4j.Level
-dontwarn org.apache.logging.log4j.LogManager
-dontwarn org.apache.logging.log4j.Logger
-dontwarn org.ietf.jgss.GSSContext
-dontwarn org.ietf.jgss.GSSCredential
-dontwarn org.ietf.jgss.GSSException
-dontwarn org.ietf.jgss.GSSManager
-dontwarn org.ietf.jgss.GSSName
-dontwarn org.ietf.jgss.MessageProp
-dontwarn org.ietf.jgss.Oid
-dontwarn org.newsclub.net.unix.AFUNIXServerSocketChannel
-dontwarn org.newsclub.net.unix.AFUNIXSocketAddress
-dontwarn org.newsclub.net.unix.AFUNIXSocketChannel
-dontwarn org.slf4j.Logger
-dontwarn org.slf4j.LoggerFactory
