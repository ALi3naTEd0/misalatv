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

// Notices away from home come through Firebase Cloud Messaging, with
// MiSalaTV's own Firebase project: google-services.json (from its console)
// next to this file. Read here instead of with Google's plugin; without the
// file the app builds and works the same, with only its 15-minute check.
val firebase: Map<String, String> = file("google-services.json").takeIf { it.exists() }?.let { f ->
    @Suppress("UNCHECKED_CAST")
    val j = groovy.json.JsonSlurper().parse(f) as Map<String, Any?>
    val project = j["project_info"] as Map<String, Any?>
    val client = (j["client"] as List<Map<String, Any?>>).first {
        ((it["client_info"] as Map<String, Any?>)["android_client_info"] as Map<String, Any?>)["package_name"] == "tv.misala.phone"
    }
    mapOf(
        "google_app_id" to (client["client_info"] as Map<String, Any?>)["mobilesdk_app_id"] as String,
        "gcm_defaultSenderId" to project["project_number"] as String,
        "project_id" to project["project_id"] as String,
        "google_api_key" to ((client["api_key"] as List<Map<String, Any?>>).first()["current_key"] as String),
    )
} ?: emptyMap()

android {
    namespace = "tv.misala.phone"
    compileSdk = 35
    defaultConfig {
        applicationId = "tv.misala.phone"
        minSdk = 26
        targetSdk = 35
        versionCode = misalatvVersionCode
        versionName = misalatvVersion
        for ((k, v) in firebase) resValue("string", k, v)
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
        resValues = true // the Firebase values above
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

dependencies {
    implementation(project(":common"))
    implementation("com.google.firebase:firebase-messaging:26.0.3")
}
