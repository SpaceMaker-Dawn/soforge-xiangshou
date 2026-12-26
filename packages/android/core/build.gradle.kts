plugins {
    alias(libs.plugins.android.library)
    alias(libs.plugins.kotlin.android)
    alias(libs.plugins.kotlin.serialization)
}

apply(from = rootProject.file("../../gradle/guardcare-config.gradle"))
val guardcare = extra["guardcare"] as Map<*, *>
val sdk = guardcare["sdk"] as Map<*, *>

android {
    namespace = "com.guardcare.core"
    compileSdk = (sdk["compile"] as Number).toInt()

    defaultConfig {
        minSdk = (sdk["min"] as Number).toInt()
        consumerProguardFiles("consumer-rules.pro")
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
    implementation(libs.androidx.core.ktx)
    implementation(libs.kotlinx.coroutines.android)
    implementation(libs.kotlinx.serialization.json)
    api(libs.retrofit)
    implementation(libs.retrofit.kotlinx.serialization)
    api(libs.okhttp)
    implementation(libs.okhttp.logging)

    testImplementation(libs.junit)
}
