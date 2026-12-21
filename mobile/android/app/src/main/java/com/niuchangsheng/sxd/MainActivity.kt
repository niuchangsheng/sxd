package com.niuchangsheng.sxd

import android.Manifest
import android.annotation.SuppressLint
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Color
import android.view.ViewGroup
import android.widget.FrameLayout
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
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.webkit.WebViewAssetLoader
import com.google.zxing.BarcodeFormat
import com.google.zxing.BinaryBitmap
import com.google.zxing.DecodeHintType
import com.google.zxing.MultiFormatReader
import com.google.zxing.RGBLuminanceSource
import com.google.zxing.common.GlobalHistogramBinarizer
import com.google.zxing.common.HybridBinarizer
import com.journeyapps.barcodescanner.ScanContract
import com.journeyapps.barcodescanner.ScanOptions
import com.niuchangsheng.sxd.core.mobile.Mobile
import org.json.JSONObject

class MainActivity : AppCompatActivity() {

    private lateinit var rootContainer: FrameLayout
    private lateinit var webView: WebView

    private val notificationPermLauncher = registerForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { _ ->
        pushAndroidStateToWeb()
    }

    private val qrScanLauncher = registerForActivityResult(ScanContract()) { result ->
        val content = result.contents
        if (!content.isNullOrBlank()) {
            pushQrResultToWeb(ok = true, content = content)
        } else {
            pushQrResultToWeb(ok = false, cancelled = true)
        }
    }

    private val galleryQrLauncher = registerForActivityResult(
        ActivityResultContracts.GetContent(),
    ) { uri ->
        if (uri == null) {
            pushQrResultToWeb(ok = false, cancelled = true)
            return@registerForActivityResult
        }
        Thread {
            val decoded = decodeQrFromUri(uri)
            if (!decoded.isNullOrBlank()) {
                pushQrResultToWeb(ok = true, content = decoded)
            } else {
                pushQrResultToWeb(ok = false, error = "未能从所选图片中识别到有效二维码，请确认图片清晰完整")
            }
        }.start()
    }

    private val engineStateReceiver = object : BroadcastReceiver() {
        override fun onReceive(context: Context?, intent: Intent?) {
            pushAndroidStateToWeb()
        }
    }

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        val isNight = (resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES
        rootContainer = FrameLayout(this).apply {
            layoutParams = ViewGroup.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT,
            )
            setBackgroundColor(if (isNight) Color.parseColor("#191C1B") else Color.parseColor("#FFFFFF"))
        }
        webView = WebView(this).apply {
            layoutParams = FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT,
                FrameLayout.LayoutParams.MATCH_PARENT,
            )
        }
        rootContainer.addView(webView)
        setContentView(rootContainer)
        applySystemBarAppearance(isNight)

        // 关键修复：Chromium WebView 会忽略直接设在自身上的 setPadding，导致 Android 15 (SDK 35)
        // Edge-to-Edge 与挖孔屏下顶栏贴在状态栏下面无法点击。改由外层 FrameLayout 承接
        // systemBars + displayCutout + ime insets，物理下移整个 WebView 视口并消费 insets 避免重复留白。
        ViewCompat.setOnApplyWindowInsetsListener(rootContainer) { v, insets ->
            val bars = insets.getInsets(
                WindowInsetsCompat.Type.systemBars() or
                    WindowInsetsCompat.Type.displayCutout() or
                    WindowInsetsCompat.Type.ime(),
            )
            v.setPadding(bars.left, bars.top, bars.right, bars.bottom)
            WindowInsetsCompat.CONSUMED
        }
        ViewCompat.requestApplyInsets(rootContainer)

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

    private fun applySystemBarAppearance(isDark: Boolean) {
        if (::rootContainer.isInitialized) {
            rootContainer.setBackgroundColor(
                if (isDark) Color.parseColor("#191C1B") else Color.parseColor("#FFFFFF"),
            )
        }
        val controller = WindowCompat.getInsetsController(window, window.decorView)
        controller.isAppearanceLightStatusBars = !isDark
        controller.isAppearanceLightNavigationBars = !isDark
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
            put("qr_scan_supported", true)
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

    private fun pushQrResultToWeb(
        ok: Boolean,
        content: String = "",
        error: String = "",
        cancelled: Boolean = false,
    ) {
        if (!::webView.isInitialized) return
        val payload = JSONObject().apply {
            put("ok", ok)
            if (content.isNotEmpty()) put("content", content)
            if (error.isNotEmpty()) put("error", error)
            if (cancelled) put("cancelled", true)
        }.toString()
            .replace("\u2028", "\\u2028")
            .replace("\u2029", "\\u2029")
        val js = "window.dispatchEvent(new CustomEvent('sxd-android-qr', { detail: $payload }));"
        runOnUiThread {
            webView.evaluateJavascript(js, null)
        }
    }

    private fun decodeQrFromUri(uri: Uri): String? {
        var bitmap: Bitmap? = null
        return try {
            val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
            contentResolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it, null, bounds) }
            if (bounds.outWidth <= 0 || bounds.outHeight <= 0) return null

            var sample = 1
            val maxDim = maxOf(bounds.outWidth, bounds.outHeight)
            while (maxDim / sample > 1600) {
                sample *= 2
            }
            val opts = BitmapFactory.Options().apply {
                inSampleSize = sample
                inPreferredConfig = Bitmap.Config.ARGB_8888
            }
            bitmap = contentResolver.openInputStream(uri)?.use {
                BitmapFactory.decodeStream(it, null, opts)
            } ?: return null

            val w = bitmap.width
            val h = bitmap.height
            val pixels = IntArray(w * h)
            bitmap.getPixels(pixels, 0, w, 0, 0, w, h)
            val source = RGBLuminanceSource(w, h, pixels)
            val hints = mapOf(
                DecodeHintType.POSSIBLE_FORMATS to listOf(BarcodeFormat.QR_CODE),
                DecodeHintType.TRY_HARDER to true,
                DecodeHintType.CHARACTER_SET to "UTF-8",
            )
            val reader = MultiFormatReader().apply { setHints(hints) }
            runCatching { reader.decodeWithState(BinaryBitmap(HybridBinarizer(source))).text }
                .getOrElse {
                    reader.reset()
                    runCatching { reader.decodeWithState(BinaryBitmap(GlobalHistogramBinarizer(source))).text }.getOrNull()
                }
        } catch (_: Throwable) {
            null
        } finally {
            bitmap?.recycle()
        }
    }

    inner class SxdAndroidBridge {
        @JavascriptInterface
        fun getAndroidInfoJson(): String = buildAndroidInfoJson()

        @JavascriptInterface
        fun setThemeMode(isDark: Boolean) {
            runOnUiThread {
                applySystemBarAppearance(isDark)
            }
        }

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

        @JavascriptInterface
        fun scanQrCode() {
            runOnUiThread {
                val opts = ScanOptions().apply {
                    setDesiredBarcodeFormats(ScanOptions.QR_CODE)
                    setPrompt("将神仙道节点二维码放入框内自动识别")
                    setBeepEnabled(true)
                    setBarcodeImageEnabled(false)
                    setOrientationLocked(true)
                }
                runCatching { qrScanLauncher.launch(opts) }
                    .onFailure {
                        pushQrResultToWeb(ok = false, error = "启动相机扫码失败：${it.message ?: "请检查相机权限"}")
                    }
            }
        }

        @JavascriptInterface
        fun pickQrImageFromGallery() {
            runOnUiThread {
                runCatching { galleryQrLauncher.launch("image/*") }
                    .onFailure {
                        pushQrResultToWeb(ok = false, error = "打开相册失败：${it.message ?: "请重试"}")
                    }
            }
        }
    }
}
