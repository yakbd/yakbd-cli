// TEST-ONLY host app: an otherwise empty app that carries folders written by `yakbd compile -target androidime`
// or `-target android`, the way their README tells a developer: each folder's src/main/ joins the app's sources,
// and its service.xml or receiver.xml is pasted into <application> of the manifest generated here. Never part of
// compile's output. Properties:
//   -PhostId=<applicationId>   the app's id (each host its own)
//   -PhostDirs=<dir>,<dir>...  the folders yakbd wrote
//   -PhostMinSdk=<n>           minSdk (default 35)
//   -PhostTests=<dir>          JVM tests to run with `gradle test` (runtime/android/test; needs a keyboard folder
//                              compiled with -package org.yakbd.runtime)
// Build it from a copy outside the repository (tools/androidime-check/build.sh does).
plugins {
    id("com.android.application") version "8.7.3"
    id("org.jetbrains.kotlin.android") version "2.1.0"
}

val hostId = providers.gradleProperty("hostId").get()
val hostDirs = providers.gradleProperty("hostDirs").get().split(",").filter { it.isNotBlank() }.map { file(it) }
val hostMinSdk = providers.gradleProperty("hostMinSdk").orNull?.toInt() ?: 35
val hostTests = providers.gradleProperty("hostTests").orNull?.let { file(it) }

val entries = hostDirs.flatMap { d ->
    listOf("service.xml", "receiver.xml").map { File(d, it) }.filter { it.exists() }.map { it.readText() }
}
require(entries.isNotEmpty()) { "no service.xml or receiver.xml in $hostDirs" }
val hostManifest = layout.buildDirectory.file("host/AndroidManifest.xml").get().asFile
hostManifest.parentFile.mkdirs()
hostManifest.writeText(
    "<?xml version=\"1.0\" encoding=\"utf-8\"?>\n" +
        "<manifest xmlns:android=\"http://schemas.android.com/apk/res/android\">\n" +
        "<application android:label=\"$hostId\" android:allowBackup=\"false\">\n" +
        entries.joinToString("") + "</application>\n</manifest>\n"
)

android {
    namespace = "org.yakbd.host"
    compileSdk = 35
    defaultConfig {
        applicationId = hostId
        minSdk = hostMinSdk
        targetSdk = 35
        versionCode = 1
        versionName = "1"
    }
    sourceSets["main"].apply {
        manifest.srcFile(hostManifest)
        java.srcDirs(hostDirs.flatMap { listOf(File(it, "src/main/kotlin"), File(it, "src/main/java")) })
        res.srcDirs(hostDirs.map { File(it, "src/main/res") })
        assets.srcDirs(hostDirs.map { File(it, "src/main/assets") })
    }
    if (hostTests != null) {
        sourceSets["test"].java.srcDir(File(hostTests, "kotlin"))
        sourceSets["test"].resources.srcDir(File(hostTests, "resources"))
        // the touch runtime file of the first folder, for the test that loads what yakbd compiled
        val asset = File(hostDirs[0], "src/main/assets/yakbd").listFiles()?.firstOrNull { it.name.endsWith(".json") }
        testOptions.unitTests.all { if (asset != null) it.systemProperty("yakbd.asset", asset.path) }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions {
        jvmTarget = "17"
    }
}

dependencies {
    testImplementation("junit:junit:4.13.2")
}
