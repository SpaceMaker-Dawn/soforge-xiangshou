pluginManagement {
    repositories {
        google()
        mavenCentral()
        gradlePluginPortal()
    }
}

dependencyResolutionManagement {
    repositoriesMode.set(RepositoriesMode.FAIL_ON_PROJECT_REPOS)
    repositories {
        google()
        mavenCentral()
    }
    versionCatalogs {
        create("libs") {
            from(files("../../gradle/libs.versions.toml"))
        }
    }
}

rootProject.name = "guard-care-caregiver-android"

include(":app")
include(":android-core")
project(":android-core").projectDir = file("../../packages/android/core")
include(":android-designsystem")
project(":android-designsystem").projectDir = file("../../packages/android/designsystem")
include(":android-data")
project(":android-data").projectDir = file("../../packages/android/data")
