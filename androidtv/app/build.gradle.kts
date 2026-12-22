// MiSalaTV's app for Android TV and Google TV (the phone apps will be
// separate). It reads what plays from the box's media sessions (with
// notification access) and runs MiSalaTV's engine inside it
// (libs/misalatv.aar, made by `gomobile bind ./mobile`, see README.md).
//
// The version comes from Gradle properties (-PmisalatvVersion=0.2.0
// -PmisalatvVersionCode=12); a release build is signed with the key the
// MISALATV_KEYSTORE* environment variables name (CI has it as secrets).
plugins {
    id("com.android.application")
}

val misalatvVersion = (findProperty("misalatvVersion") as String?) ?: "0.0.0-dev"
val misalatvVersionCode = ((findProperty("misalatvVersionCode") as String?) ?: "1").toInt()
val keystore: String? = System.getenv("MISALATV_KEYSTORE")

android {
    namespace = "tv.misala.app"
    compileSdk = 35
    defaultConfig {
        applicationId = "tv.misala.androidtv"
        minSdk = 24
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
    lint {
        // a call an older Android lacks ends the app there: no release with one
        checkDependencies = true
        fatal += "NewApi"
    }
    buildFeatures {
        buildConfig = true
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
    implementation(project(":common"))
    implementation(files("libs/misalatv.aar"))
}
