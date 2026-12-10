// MiSalaTV's app for Android TV and Google TV (the phone apps will be separate). For now it reads the media
// sessions of the apps on the box (with notification access) and logs a
// snapshot in the shape of androidtv.Snapshot (misalatv/internal/source/
// androidtv/native.go), to compare with what ADB reads. The Go engine comes
// inside it later (gomobile).
plugins {
    id("com.android.application")
}

android {
    namespace = "tv.misala.app"
    compileSdk = 35
    defaultConfig {
        applicationId = "tv.misala.androidtv"
        minSdk = 24
        targetSdk = 35
        versionCode = 1
        versionName = "0.0.1-probe"
    }
    packaging {
        jniLibs.useLegacyPackaging = true // the engine's .so unpacked, as Go expects
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

dependencies {
    implementation(files("libs/misalatv.aar"))
}
