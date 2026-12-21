import java.util.Properties

plugins { id("com.android.application") }

val tboxProtection = providers.gradleProperty("voyah.protection").orElse("false").map {
    it.toBooleanStrictOrNull() ?: error("voyah.protection must be true or false")
}
val tboxBundle = rootProject.file("../voyah-iran-remote/TBox/remote/TBox-remote/dist/headunit-payload.zip")
val tboxAssets = layout.buildDirectory.dir("generated/tbox/assets")
val tboxJava = layout.buildDirectory.dir("generated/tbox/java")
val prepareTBoxPayload = tasks.register<Exec>("prepareTBoxPayload") {
    inputs.file(tboxBundle)
    inputs.file("tools/SealTBoxPayload.java")
    inputs.property("protection", tboxProtection)
    outputs.dir(tboxAssets); outputs.dir(tboxJava)
    doFirst {
        require(tboxBundle.isFile) { "Build the signed TBox release payload before building Voyah Iran" }
        delete(tboxAssets, tboxJava)
        commandLine(File(System.getProperty("java.home"), "bin/java").absolutePath,
            file("tools/SealTBoxPayload.java").absolutePath, tboxBundle.absolutePath,
            tboxAssets.get().asFile.absolutePath, tboxJava.get().asFile.absolutePath,
            tboxProtection.get().toString())
    }
}
tasks.named("preBuild").configure { dependsOn(prepareTBoxPayload) }

val releaseMinify = providers.gradleProperty("voyah.minify").orNull?.let {
    it.toBooleanStrictOrNull() ?: error("voyah.minify must be true or false")
} ?: true

val mapLocalProperties = Properties().apply {
    rootProject.file("local.properties").takeIf { it.isFile }?.inputStream()?.use { load(it) }
}
fun neshanKey(property: String, environment: String): String {
    val value = providers.gradleProperty(property).orNull ?: providers.environmentVariable(environment).orNull
        ?: mapLocalProperties.getProperty(property, "")
    return "\"" + value.replace("\\", "\\\\").replace("\"", "\\\"").replace("\n", "").replace("\r", "") + "\""
}

android {
    sourceSets.getByName("main") {
        // preBuild above explicitly owns generation for these concrete paths.
        assets.srcDir(tboxAssets.get().asFile)
        java.srcDir(tboxJava.get().asFile)
    }
    namespace = "com.abrar.voyahiran"
    compileSdk = 36
    buildToolsVersion = "37.0.0"
    defaultConfig {
        applicationId = "com.abrar.voyahiran"
        // Supported vehicle head units run ARM64. Do not package phone/emulator ABIs.
        ndk { abiFilters += "arm64-v8a" }
        minSdk = 28
        targetSdk = 32
        versionCode = 29
        versionName = "4.1.1"
        buildConfigField("String", "NESHAN_MAP_KEY", neshanKey("neshan.mapKey", "NESHAN_MAP_KEY"))
        buildConfigField("String", "NESHAN_SEARCH_KEY", neshanKey("neshan.searchKey", "NESHAN_SEARCH_KEY"))
        buildConfigField("String", "SUBSCRIPTION_URL", "\"http://voyah-iran.ir/registerOrRenewSubscription\"")
        testInstrumentationRunner = "android.test.InstrumentationTestRunner"
    }
    buildFeatures { viewBinding = true; buildConfig = true }
    androidResources { noCompress += listOf("onnx", "sealed") }
    testOptions { unitTests.isIncludeAndroidResources = true }
    // Publish credentials live only in the invoking process environment.
    val publishStore = System.getenv("VI_PUBLISH_KEYSTORE")
    if (!publishStore.isNullOrBlank()) {
        signingConfigs.create("installerPublish") {
            storeFile = file(publishStore)
            storePassword = System.getenv("VI_DPT_STORE_PASSWORD")
            keyAlias = System.getenv("VI_PUBLISH_ALIAS")
            keyPassword = System.getenv("VI_DPT_KEY_PASSWORD")
        }
    }
    buildTypes {
        release {
            if (!publishStore.isNullOrBlank()) {
                signingConfig = signingConfigs.getByName("installerPublish")
            }
            isMinifyEnabled = releaseMinify
            isShrinkResources = releaseMinify
            isDebuggable = false
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    lint {
        // Offline head-unit distribution. targetSdk is deliberately pinned to the tested platform contract.
        disable += "ExpiredTargetSdkVersion"
        warningsAsErrors = true
    }
}

dependencies {
    implementation("com.github.mwiede:jsch:2.28.8")
    implementation("com.google.zxing:core:3.5.3")
    implementation(files("libs/hiddenapibypass-6.1.aar"))
    implementation("net.java.dev.jna:jna:5.18.1@aar")
    implementation(project(":raha-feedback"))
    implementation(project(":raha-runtime"))
    implementation(files("../raha-runtime/libs/sherpa-onnx-1.13.8.aar"))
    implementation(project(":command-core"))
    implementation(libs.androidx.activity)
    implementation(libs.androidx.lifecycle.viewmodel)
    implementation(libs.androidx.lifecycle.runtime)
    implementation(libs.androidx.constraintlayout)
    implementation(libs.kotlinx.coroutines.android)
    testImplementation(libs.junit)
    testImplementation("org.json:json:20240303")
    testImplementation(libs.robolectric)
}

// Robolectric's older ASM cannot inspect the JDK 25 bundled with Android Studio.
// Only host-side test bytecode tooling is affected; no runtime dependency ships in the APK.
configurations.matching { it.name.endsWith("UnitTestRuntimeClasspath") }.configureEach {
    resolutionStrategy.force("org.ow2.asm:asm:9.9", "org.ow2.asm:asm-tree:9.9",
        "org.ow2.asm:asm-commons:9.9", "org.ow2.asm:asm-analysis:9.9", "org.ow2.asm:asm-util:9.9")
}

// Loaded inside the OEM process: never load our protected APK's ClassLoader there.
// Only these Android-only presentation widgets are exposed, not application logic.
val clusterSources = rootProject.file("cluster-renderer/src")
val clusterClasses = layout.buildDirectory.dir("cluster-renderer/classes")
val clusterAssets = layout.buildDirectory.dir("generated/cluster-renderer/assets")
val compileClusterRenderer by tasks.registering(JavaCompile::class) {
    source(fileTree(clusterSources) { include("**/*.java") })
    classpath = files(androidComponents.sdkComponents.bootClasspath)
    destinationDirectory.set(clusterClasses)
    sourceCompatibility = "1.8"
    targetCompatibility = "1.8"
}
val clusterRendererJar by tasks.registering(Jar::class) {
    dependsOn(compileClusterRenderer)
    from(clusterClasses)
    archiveFileName.set("cluster-renderer.jar")
    destinationDirectory.set(layout.buildDirectory.dir("cluster-renderer"))
}
abstract class ClusterRendererDexTask : JavaExec() {
    @get:OutputDirectory
    abstract val assetDirectory: DirectoryProperty
}
val dexClusterRenderer by tasks.registering(ClusterRendererDexTask::class) {
    dependsOn(clusterRendererJar)
    val jar = clusterRendererJar.flatMap { it.archiveFile }
    assetDirectory.set(clusterAssets)
    classpath = files(androidComponents.sdkComponents.sdkDirectory.map { it.file("build-tools/${android.buildToolsVersion}/lib/d8.jar") })
    mainClass.set("com.android.tools.r8.D8")
    inputs.file(jar)
    inputs.files(androidComponents.sdkComponents.bootClasspath)
    doFirst {
        val output = assetDirectory.get().dir("cluster/renderer").asFile
        output.mkdirs()
        args = listOf("--release", "--min-api", "28", "--lib", androidComponents.sdkComponents.bootClasspath.get().first().asFile.path,
            "--output", output.path, jar.get().asFile.path)
    }
}
android.sourceSets.getByName("test").java.srcDir(clusterSources)
androidComponents.onVariants { variant ->
    variant.sources.assets?.addGeneratedSourceDirectory(dexClusterRenderer) { it.assetDirectory }
}


// One pinned source for installer + delayed on-device microG provisioning.
val microgAssetsSource = rootProject.file("../voyah-iran-installer/tools/patch/microg")
abstract class MicrogAssetsTask : Sync() {
    @get:OutputDirectory abstract val assetDirectory: DirectoryProperty
}
val prepareMicrogAssets by tasks.registering(MicrogAssetsTask::class) {
    assetDirectory.set(layout.buildDirectory.dir("generated/microg/assets"))
    from(microgAssetsSource) { include("companion.apk", "provision.dex", "LICENSE.txt"); into("microg") }
    into(assetDirectory)
}
androidComponents.onVariants { variant ->
    variant.sources.assets?.addGeneratedSourceDirectory(prepareMicrogAssets) { it.assetDirectory }
}

// Static remote artwork is rasterized offline; QR data remains generated at runtime.
val verifyRemoteArtwork by tasks.registering {
    val sources = fileTree("src/main/java/com/abrar/voyahiran/feature/remote") { include("**/*.kt") }
    val icons = fileTree("src/main/res") { include("drawable*/ic_remote_*.xml") }
    inputs.files(sources, icons)
    doLast {
        val forbidden = Regex("Canvas\\(|clipPath\\(|setColorFilter\\(|drawBitmap\\(|Bitmap\\.createBitmap\\(original")
        sources.forEach { source ->
            source.readLines().forEachIndexed { index, line ->
                check(!forbidden.containsMatchIn(line)) {
                    "${source.name}:${index + 1}: bake static remote artwork offline instead of drawing/tinting it at runtime."
                }
            }
        }
        icons.forEach { check(!it.readText().contains("<vector")) { "${it.name}: use an offline raster asset." } }
    }
}
tasks.named("preBuild").configure { dependsOn(verifyRemoteArtwork) }
