package com.niuchangsheng.sxd

import android.Manifest
import android.annotation.SuppressLint
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.PowerManager
import android.provider.Settings
import android.webkit.JavascriptInterface
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.OnBackPressedCallback
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import androidx.webkit.WebViewAssetLoader
import com.niuchangsheng.sxd.core.mobile.Mobile
import org.json.JSONObject

class MainActivity : AppCompatActivity() {

    private lateinit var webView: WebView

    private val notificationPermLauncher = registerForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { _ ->
        pushAndroidStateToWeb()
    }

    private val engineStateReceiver = object : BroadcastReceiver() {
        override fun onReceive(context: Context?, intent: Intent?) {
            pushAndroidStateToWeb()
        }
    }

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        webView = WebView(this)
        setContentView(webView)

        // 适配 Android 15 (SDK 35) 强制 Edge-to-Edge 系统栏边距，防止顶栏/底部 Tab 被状态栏或导航栏遮挡
        ViewCompat.setOnApplyWindowInsetsListener(webView) { v, insets ->
            val bars = insets.getInsets(WindowInsetsCompat.Type.systemBars())
            v.setPadding(bars.left, bars.top, bars.right, bars.bottom)
            insets
        }

        val assetLoader = WebViewAssetLoader.Builder()
            .setHttpAllowed(true)
            .addPathHandler("/assets/", WebViewAssetLoader.AssetsPathHandler(this))
            .build()

        webView.settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true
            databaseEnabled = true
            mixedContentMode = WebSettings.MIXED_CONTENT_ALWAYS_ALLOW
            allowFileAccess = false
            allowContentAccess = false
            cacheMode = WebSettings.LOAD_DEFAULT
        }

        webView.addJavascriptInterface(SxdAndroidBridge(), "sxdAndroid")

        webView.webViewClient = object : WebViewClient() {
            override fun shouldInterceptRequest(
                view: WebView,
                request: WebResourceRequest,
            ): WebResourceResponse? {
                return assetLoader.shouldInterceptRequest(request.url)
            }

            override fun onPageFinished(view: WebView?, url: String?) {
                super.onPageFinished(view, url)
                pushAndroidStateToWeb()
            }
        }

        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                if (webView.canGoBack()) {
                    webView.goBack()
                } else {
                    moveTaskToBack(true)
                }
            }
        })

        // 采用 http://appassets.androidplatform.net/assets/ui/index.html 托管内嵌 SPA，
        // 避免访问 Tailscale 内网 HTTP 节点 (http://100.x.y.z:8080) 时触发浏览器 Mixed Content 拦截。
        webView.loadUrl("http://appassets.androidplatform.net/assets/ui/index.html")
    }

    override fun onStart() {
        super.onStart()
        val filter = IntentFilter(SxdEngineService.ACTION_STATE_CHANGED)
        ContextCompat.registerReceiver(
            this,
            engineStateReceiver,
            filter,
            ContextCompat.RECEIVER_NOT_EXPORTED,
        )
    }

    override fun onResume() {
        super.onResume()
        pushAndroidStateToWeb()
    }

    override fun onStop() {
        runCatching { unregisterReceiver(engineStateReceiver) }
        super.onStop()
    }

    override fun onDestroy() {
        webView.destroy()
        super.onDestroy()
    }

    private fun buildAndroidInfoJson(): String {
        val pm = getSystemService(Context.POWER_SERVICE) as? PowerManager
        val ignoringBattery = pm?.isIgnoringBatteryOptimizations(packageName) == true
        val notifGranted = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            ContextCompat.checkSelfPermission(
                this,
                Manifest.permission.POST_NOTIFICATIONS,
            ) == PackageManager.PERMISSION_GRANTED
        } else {
            true
        }
        val versionName = runCatching {
            packageManager.getPackageInfo(packageName, 0).versionName ?: "android"
        }.getOrDefault("android")

        val engineJson = runCatching { JSONObject(Mobile.getStatusJSON()) }
            .getOrElse { JSONObject().put("running", false) }
        if (!engineJson.has("config_path") || engineJson.optString("config_path").isEmpty()) {
            engineJson.put("config_path", Mobile.defaultConfigPath(filesDir.absolutePath))
        }
        if (!engineJson.has("data_dir") || engineJson.optString("data_dir").isEmpty()) {
            engineJson.put("data_dir", filesDir.absolutePath)
        }

        return JSONObject().apply {
            put("platform", "android")
            put("version", versionName)
            put("sdk_int", Build.VERSION.SDK_INT)
            put("ignoring_battery_optimizations", ignoringBattery)
            put("notification_permission_granted", notifGranted)
            put("local_engine", engineJson)
        }.toString()
    }

    private fun pushAndroidStateToWeb() {
        if (!::webView.isInitialized) return
        val payload = buildAndroidInfoJson()
        val js = "window.dispatchEvent(new CustomEvent('sxd-android-state', { detail: $payload }));"
        runOnUiThread {
            webView.evaluateJavascript(js, null)
        }
    }

    inner class SxdAndroidBridge {
        @JavascriptInterface
        fun getAndroidInfoJson(): String = buildAndroidInfoJson()

        @JavascriptInterface
        fun startLocalEngine() {
            runOnUiThread {
                val intent = Intent(this@MainActivity, SxdEngineService::class.java).apply {
                    action = SxdEngineService.ACTION_START
                }
                ContextCompat.startForegroundService(this@MainActivity, intent)
            }
        }

        @JavascriptInterface
        fun stopLocalEngine() {
            runOnUiThread {
                val intent = Intent(this@MainActivity, SxdEngineService::class.java).apply {
                    action = SxdEngineService.ACTION_STOP
                }
                startService(intent)
            }
        }

        @JavascriptInterface
        fun notifyNetworkChanged() {
            runCatching { Mobile.notifyNetworkChanged() }
        }

        @JavascriptInterface
        fun requestNotificationPermission() {
            runOnUiThread {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                    notificationPermLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
                } else {
                    pushAndroidStateToWeb()
                }
            }
        }

        @JavascriptInterface
        fun requestBatteryOptimizationExemption() {
            runOnUiThread {
                val direct = Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS).apply {
                    data = Uri.parse("package:$packageName")
                }
                val fallback = Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS)
                runCatching { startActivity(direct) }
                    .onFailure { runCatching { startActivity(fallback) } }
            }
        }

        @JavascriptInterface
        fun openAppSettings() {
            runOnUiThread {
                val intent = Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS).apply {
                    data = Uri.parse("package:$packageName")
                }
                runCatching { startActivity(intent) }
            }
        }
    }
}
