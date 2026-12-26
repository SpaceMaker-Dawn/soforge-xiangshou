plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.android)
    alias(libs.plugins.kotlin.compose)
}

apply(from = rootProject.file("../../gradle/guardcare-config.gradle"))
val guardcare = extra["guardcare"] as Map<*, *>
val sdk = guardcare["sdk"] as Map<*, *>
val apps = guardcare["apps"] as Map<*, *>
val appConfig = apps["caregiver"] as Map<*, *>
val apiBaseUrl = guardcare["apiBaseUrl"] as String
val demoMode = guardcare["demoMode"] as Boolean

android {
    namespace = "com.guardcare.caregiver"
    compileSdk = (sdk["compile"] as Number).toInt()

    defaultConfig {
        applicationId = appConfig["applicationId"] as String
        minSdk = (sdk["min"] as Number).toInt()
        targetSdk = (sdk["target"] as Number).toInt()
        versionCode = 1
        versionName = "1.0.0"

        buildConfigField("String", "API_BASE_URL", "\"$apiBaseUrl\"")
        buildConfigField("boolean", "DEMO_MODE", demoMode.toString())
        resValue("string", "app_name", appConfig["label"] as String)
    }

    buildTypes {
        release {
            isMinifyEnabled = false
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
        }
    }

    buildFeatures {
        compose = true
        buildConfig = true
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions {
        jvmTarget = "17"
    }

    packaging {
        resources {
            excludes += "/META-INF/{AL2.0,LGPL2.1}"
        }
    }
}

dependencies {
    implementation(project(":android-core"))
    implementation(project(":android-designsystem"))
    implementation(project(":android-data"))

    implementation(platform(libs.androidx.compose.bom))
    implementation(libs.androidx.activity.compose)
    implementation(libs.androidx.compose.ui)
    implementation(libs.androidx.compose.ui.graphics)
    implementation(libs.androidx.compose.ui.tooling.preview)
    implementation(libs.androidx.compose.material3)
    implementation(libs.androidx.compose.material.icons.core)
    debugImplementation(libs.androidx.compose.ui.tooling)

    implementation(libs.androidx.core.ktx)
    implementation(libs.androidx.lifecycle.runtime.ktx)
    implementation(libs.androidx.lifecycle.runtime.compose)
    implementation(libs.androidx.lifecycle.viewmodel.compose)
    implementation(libs.androidx.navigation.compose)
    implementation(libs.kotlinx.coroutines.android)
    implementation(libs.kotlinx.serialization.json)

    testImplementation(libs.junit)
}
