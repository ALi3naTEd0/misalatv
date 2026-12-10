// MiSalaTV's app for Android phones. It links to MiSalaTV on a computer of
// the home with a code, like the TV app, and then: sends what plays on the
// phone's video apps, hands over a Netflix or Prime Video session you sign
// in to here, sends a title to a TV with MiSalaTV's app, and tells you when
// a device waits to come in or a show you follow has a new episode.
// It does not run MiSalaTV itself (no engine inside).
//
// Version and signing as in app/build.gradle.kts.
plugins {
    id("com.android.application")
}

val misalatvVersion = (findProperty("misalatvVersion") as String?) ?: "0.0.0-dev"
val misalatvVersionCode = ((findProperty("misalatvVersionCode") as String?) ?: "1").toInt()
val keystore: String? = System.getenv("MISALATV_KEYSTORE")

android {
    namespace = "tv.misala.phone"
    compileSdk = 35
    defaultConfig {
        applicationId = "tv.misala.phone"
        minSdk = 26
        targetSdk = 35
        versionCode = misalatvVersionCode
        versionName = misalatvVersion
    }
    signingConfigs {
        if (keystore != null) {
            create("release") {
                storeFile = file(keystore)
                storePassword = System.getenv("MISALATV_KEYSTORE_PASSWORD")
                keyAlias = System.getenv("MISALATV_KEY_ALIAS")
                keyPassword = System.getenv("MISALATV_KEY_PASSWORD")
            }
        }
    }
    buildTypes {
        release {
            isMinifyEnabled = false
            if (keystore != null) signingConfig = signingConfigs.getByName("release")
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

dependencies {
    implementation(project(":common"))
}
