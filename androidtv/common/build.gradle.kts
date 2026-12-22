// What MiSalaTV's TV app (app/) and phone app (phone/) share: reading the
// device's media sessions, finding and linking to MiSalaTV on a computer of
// the home and sending it what plays, and reading its API.
plugins {
    id("com.android.library")
}

android {
    namespace = "tv.misala.common"
    compileSdk = 35
    defaultConfig {
        minSdk = 24
    }
    lint {
        fatal += "NewApi" // as in the apps, which check this code too
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}
