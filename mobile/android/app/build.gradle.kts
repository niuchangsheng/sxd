import org.gradle.api.GradleException

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

val appVersionName = providers.environmentVariable("SXD_VERSION").orElse("0.1.0").get()
val appVersionCode = providers.environmentVariable("SXD_VERSION_CODE").orElse("1").get().toIntOrNull() ?: 1

val releaseKeystoreFile = providers.environmentVariable("SXD_KEYSTORE_FILE").orNull?.takeIf { it.isNotBlank() }
val releaseKeystorePassword = providers.environmentVariable("SXD_KEYSTORE_PASSWORD").orNull?.takeIf { it.isNotBlank() }
val releaseKeyAlias = providers.environmentVariable("SXD_KEY_ALIAS").orNull?.takeIf { it.isNotBlank() }
val releaseKeyPassword = providers.environmentVariable("SXD_KEY_PASSWORD").orNull?.takeIf { it.isNotBlank() }
val requireReleaseSigning = providers.environmentVariable("SXD_REQUIRE_RELEASE_SIGNING").orElse("0").get() == "1"

val hasReleaseSigning = releaseKeystoreFile != null &&
    file(releaseKeystoreFile).isFile &&
    releaseKeystorePassword != null &&
    releaseKeyAlias != null &&
    releaseKeyPassword != null

android {
    namespace = "com.niuchangsheng.sxd"
    compileSdk = 35

    defaultConfig {
        applicationId = "com.niuchangsheng.sxd"
        minSdk = 26
        targetSdk = 35
        versionCode = appVersionCode
        versionName = appVersionName

        ndk {
            abiFilters += listOf("arm64-v8a")
        }
    }

    signingConfigs {
        if (hasReleaseSigning) {
            create("release") {
                storeFile = file(releaseKeystoreFile!!)
                storePassword = releaseKeystorePassword!!
                keyAlias = releaseKeyAlias!!
                keyPassword = releaseKeyPassword!!
                enableV1Signing = true
                enableV2Signing = true
                enableV3Signing = true
            }
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = false
            if (hasReleaseSigning) {
                signingConfig = signingConfigs.getByName("release")
            } else if (requireReleaseSigning) {
                throw GradleException(
                    "SXD_REQUIRE_RELEASE_SIGNING=1 但缺少有效的 Release Keystore 环境变量 " +
                        "(SXD_KEYSTORE_FILE / SXD_KEYSTORE_PASSWORD / SXD_KEY_ALIAS / SXD_KEY_PASSWORD)"
                )
            } else {
                // 仅本地临时调试未提供 keystore 时回退默认 debug 签名
                signingConfig = signingConfigs.getByName("debug")
            }
        }
        debug {
            applicationIdSuffix = ""
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    kotlinOptions {
        jvmTarget = "17"
    }

    packaging {
        jniLibs {
            useLegacyPackaging = false
        }
    }
}

dependencies {
    implementation(fileTree(mapOf("dir" to "libs", "include" to listOf("*.aar", "*.jar"))))
    implementation("androidx.core:core-ktx:1.15.0")
    implementation("androidx.appcompat:appcompat:1.7.0")
    implementation("androidx.webkit:webkit:1.12.1")
    implementation("com.journeyapps:zxing-android-embedded:4.3.0")
    implementation("com.google.zxing:core:3.5.3")
}
