plugins {
    alias(libs.plugins.android.library)
    alias(libs.plugins.kotlin.android)
    alias(libs.plugins.kotlin.compose)
    alias(libs.plugins.kotlin.serialization)
}

android {
    namespace = "id.gonvr.cctv.core"
    compileSdk = 35
    defaultConfig { minSdk = 26 }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions { jvmTarget = "17" }
    buildFeatures { compose = true }
}

dependencies {
    api(libs.coroutines)
    api(libs.okhttp)
    api(platform(libs.compose.bom))
    api(libs.compose.ui)
    api(libs.compose.foundation)
    api(libs.lifecycle.viewmodel.compose)
    api(libs.media3.exoplayer)
    api(libs.media3.ui)
    implementation(libs.serialization.json)
    implementation(libs.media3.hls)
    implementation(libs.media3.datasource)
    implementation(libs.webrtc)
    api(libs.lifecycle.runtime.compose)
    testImplementation(libs.junit)
    testImplementation(libs.mockwebserver)
}
