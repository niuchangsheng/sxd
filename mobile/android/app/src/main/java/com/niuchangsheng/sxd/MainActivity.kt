package com.niuchangsheng.sxd

import android.Manifest
import android.annotation.SuppressLint
import android.content.BroadcastReceiver
import android.content.ClipData
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Rect
import android.media.MediaScannerConnection
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Environment
import android.os.PowerManager
import android.provider.MediaStore
import android.provider.Settings
import android.util.Base64
import android.view.HapticFeedbackConstants
import android.view.View
import android.view.ViewGroup
import android.webkit.JavascriptInterface
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import android.widget.Toast
import androidx.activity.OnBackPressedCallback
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AlertDialog
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import androidx.core.content.FileProvider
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
import java.io.File
import java.io.FileOutputStream
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

class MainActivity : AppCompatActivity() {

    private lateinit var rootContainer: FrameLayout
    private lateinit var webView: WebView
    private var qrMenuDialog: AlertDialog? = null

    private data class SaveQrResult(
        val ok: Boolean,
        val displayPath: String = "",
        val error: String = "",
    )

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

    private val powerSaveReceiver = object : BroadcastReceiver() {
        override fun onReceive(context: Context?, intent: Intent?) {
            pushHostPowerToWeb()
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
            // 关闭边缘拉伸光晕绘制，减少前台滑动时的额外 GPU 着色开销
            overScrollMode = View.OVER_SCROLL_NEVER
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
            setGeolocationEnabled(false)
            builtInZoomControls = false
            setNeedInitialFocus(false)
            mediaPlaybackRequiresUserGesture = true
        }

        webView.addJavascriptInterface(SxdAndroidBridge(), "sxdAndroid")

        // 原生长按图片监听：长按页面内任何 base64 二维码图片（如 QQ 登录二维码）弹出识别/唤起 QQ/保存菜单
        webView.setOnLongClickListener { view ->
            val hit = (view as? WebView)?.hitTestResult ?: return@setOnLongClickListener false
            val isImageHit = hit.type == WebView.HitTestResult.IMAGE_TYPE ||
                hit.type == WebView.HitTestResult.SRC_IMAGE_ANCHOR_TYPE
            val extra = hit.extra
            if (isImageHit && !extra.isNullOrBlank() && extra.startsWith("data:image/")) {
                view.performHapticFeedback(HapticFeedbackConstants.LONG_PRESS)
                showQrImageActionDialog(extra, "识别二维码")
                true
            } else {
                false
            }
        }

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

    private var webPaused = false

    override fun onStart() {
        super.onStart()
        val filter = IntentFilter(SxdEngineService.ACTION_STATE_CHANGED)
        ContextCompat.registerReceiver(
            this,
            engineStateReceiver,
            filter,
            ContextCompat.RECEIVER_NOT_EXPORTED,
        )
        ContextCompat.registerReceiver(
            this,
            powerSaveReceiver,
            IntentFilter(PowerManager.ACTION_POWER_SAVE_MODE_CHANGED),
            ContextCompat.RECEIVER_NOT_EXPORTED,
        )
        if (::webView.isInitialized && webPaused) {
            webView.resumeTimers()
            webView.onResume()
            webPaused = false
            pushHostVisibilityToWeb(true)
        }
    }

    override fun onResume() {
        super.onResume()
        if (::webView.isInitialized && webPaused) {
            webView.resumeTimers()
            webView.onResume()
            webPaused = false
        }
        pushHostVisibilityToWeb(true)
        pushHostFocusToWeb(true)
        pushHostPowerToWeb()
        pushAndroidStateToWeb()
    }

    override fun onPause() {
        // 分屏 / 系统弹窗遮挡时立即通知前端进入失焦空闲降频档
        pushHostFocusToWeb(false)
        super.onPause()
    }

    override fun onStop() {
        runCatching { unregisterReceiver(engineStateReceiver) }
        runCatching { unregisterReceiver(powerSaveReceiver) }
        if (::webView.isInitialized && !isChangingConfigurations) {
            webPaused = true
            // 先让 JS 执行断开 SSE / 清理轮询与动画的回调，再冻结 WebView 定时器，避免切后台耗电
            val pauseJs = "window.dispatchEvent(new CustomEvent('sxd-host-visibility',{detail:{visible:false}}));"
            runCatching {
                webView.evaluateJavascript(pauseJs) {
                    if (webPaused) {
                        webView.onPause()
                        webView.pauseTimers()
                    }
                }
            }.onFailure {
                webView.onPause()
                webView.pauseTimers()
            }
        }
        super.onStop()
    }

    private fun pushHostVisibilityToWeb(visible: Boolean) {
        if (!::webView.isInitialized) return
        val flag = if (visible) "true" else "false"
        val js = "window.dispatchEvent(new CustomEvent('sxd-host-visibility',{detail:{visible:$flag}}));"
        webView.post {
            runCatching { webView.evaluateJavascript(js, null) }
        }
    }

    private fun pushHostFocusToWeb(focused: Boolean) {
        if (!::webView.isInitialized) return
        val flag = if (focused) "true" else "false"
        val js = "window.dispatchEvent(new CustomEvent('sxd-host-focus',{detail:{focused:$flag}}));"
        webView.post {
            runCatching { webView.evaluateJavascript(js, null) }
        }
    }

    private fun pushHostPowerToWeb() {
        if (!::webView.isInitialized) return
        val pm = getSystemService(Context.POWER_SERVICE) as? PowerManager
        val lowPower = pm?.isPowerSaveMode == true
        val flag = if (lowPower) "true" else "false"
        val js = "window.dispatchEvent(new CustomEvent('sxd-host-power',{detail:{lowPower:$flag}}));"
        webView.post {
            runCatching { webView.evaluateJavascript(js, null) }
        }
    }

    override fun onDestroy() {
        runCatching { qrMenuDialog?.dismiss() }
        qrMenuDialog = null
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
        val powerSaveMode = pm?.isPowerSaveMode == true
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
            put("power_save_mode", powerSaveMode)
            put("qr_scan_supported", true)
            put("qr_image_actions_supported", true)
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

    private fun pushQrActionResultToWeb(ok: Boolean, action: String, message: String) {
        if (!::webView.isInitialized) return
        val payload = JSONObject().apply {
            put("ok", ok)
            put("action", action)
            put("message", message)
        }.toString()
            .replace("\u2028", "\\u2028")
            .replace("\u2029", "\\u2029")
        val js = "window.dispatchEvent(new CustomEvent('sxd-android-qr-action', { detail: $payload }));"
        runOnUiThread {
            webView.evaluateJavascript(js, null)
        }
    }

    private fun showNativeToast(message: String) {
        runOnUiThread {
            if (!isFinishing && !isDestroyed) {
                Toast.makeText(this, message, Toast.LENGTH_LONG).show()
            }
        }
    }

    private fun decodeQrFromBitmap(bitmap: Bitmap): String? {
        return try {
            val w = bitmap.width
            val h = bitmap.height
            if (w <= 0 || h <= 0) return null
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

            decodeQrFromBitmap(bitmap)
        } catch (_: Throwable) {
            null
        } finally {
            bitmap?.recycle()
        }
    }

    private fun decodeDataUrlToBitmap(dataUrl: String): Bitmap? {
        val commaIdx = dataUrl.indexOf(',')
        if (commaIdx <= 0 || !dataUrl.substring(0, commaIdx).contains("base64", ignoreCase = true)) {
            return null
        }
        val b64 = dataUrl.substring(commaIdx + 1).trim()
        if (b64.isEmpty()) return null
        val bytes = runCatching { Base64.decode(b64, Base64.DEFAULT) }.getOrNull() ?: return null
        return BitmapFactory.decodeByteArray(bytes, 0, bytes.size)
    }

    /**
     * 将 QQ ptqrshow 返回的小尺寸二维码无损近邻放大到 720x720 并四周补足纯白留白区（Quiet Zone），
     * 确保 QQ 扫一扫从系统相册识别或暗色模式下浏览时 100% 秒识别。
     */
    private fun prepareCrispQrBitmap(src: Bitmap): Bitmap {
        val outSize = 720
        val pad = 60
        val inner = outSize - pad * 2
        val out = Bitmap.createBitmap(outSize, outSize, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(out)
        canvas.drawColor(Color.WHITE)
        val paint = Paint().apply {
            isFilterBitmap = false
            isAntiAlias = false
            isDither = false
        }
        canvas.drawBitmap(src, null, Rect(pad, pad, pad + inner, pad + inner), paint)
        return out
    }

    @Suppress("DEPRECATION")
    private fun saveCrispQrToGallery(crispBitmap: Bitmap): SaveQrResult {
        val stamp = SimpleDateFormat("yyyyMMdd_HHmmss", Locale.US).format(Date())
        val filename = "sxd_qq_qr_$stamp.png"
        val nowMs = System.currentTimeMillis()

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            val values = ContentValues().apply {
                put(MediaStore.Images.Media.DISPLAY_NAME, filename)
                put(MediaStore.Images.Media.MIME_TYPE, "image/png")
                put(MediaStore.Images.Media.RELATIVE_PATH, "${Environment.DIRECTORY_PICTURES}/SXDAssistant")
                put(MediaStore.Images.Media.DATE_ADDED, nowMs / 1000)
                put(MediaStore.Images.Media.DATE_MODIFIED, nowMs / 1000)
                put(MediaStore.Images.Media.DATE_TAKEN, nowMs)
                put(MediaStore.Images.Media.IS_PENDING, 1)
            }
            val collection = MediaStore.Images.Media.getContentUri(MediaStore.VOLUME_EXTERNAL_PRIMARY)
            val uri = contentResolver.insert(collection, values)
                ?: return SaveQrResult(ok = false, error = "创建系统相册记录失败")
            return try {
                contentResolver.openOutputStream(uri)?.use { os ->
                    if (!crispBitmap.compress(Bitmap.CompressFormat.PNG, 100, os)) {
                        throw IllegalStateException("PNG 编码失败")
                    }
                } ?: throw IllegalStateException("无法打开相册输出流")

                val done = ContentValues().apply {
                    put(MediaStore.Images.Media.IS_PENDING, 0)
                }
                contentResolver.update(uri, done, null, null)
                SaveQrResult(ok = true, displayPath = "Pictures/SXDAssistant/$filename")
            } catch (e: Throwable) {
                runCatching { contentResolver.delete(uri, null, null) }
                SaveQrResult(ok = false, error = "保存相册失败：${e.message ?: "未知错误"}")
            }
        }

        // Android 8 / 9 (API 26-28) 兼容路径
        val hasPerm = ContextCompat.checkSelfPermission(
            this,
            Manifest.permission.WRITE_EXTERNAL_STORAGE,
        ) == PackageManager.PERMISSION_GRANTED
        if (!hasPerm) {
            return SaveQrResult(
                ok = false,
                error = "当前系统需要存储权限才能写入相册，请使用「分享给 QQ」或开启存储权限",
            )
        }
        return try {
            val dir = File(
                Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_PICTURES),
                "SXDAssistant",
            )
            if (!dir.exists()) {
                dir.mkdirs()
            }
            val outFile = File(dir, filename)
            FileOutputStream(outFile).use { fos ->
                if (!crispBitmap.compress(Bitmap.CompressFormat.PNG, 100, fos)) {
                    throw IllegalStateException("PNG 编码失败")
                }
            }
            MediaScannerConnection.scanFile(
                this,
                arrayOf(outFile.absolutePath),
                arrayOf("image/png"),
                null,
            )
            SaveQrResult(ok = true, displayPath = "Pictures/SXDAssistant/$filename")
        } catch (e: Throwable) {
            SaveQrResult(ok = false, error = "保存相册失败：${e.message ?: "未知错误"}")
        }
    }

    /**
     * 打开手机 QQ（优先 com.tencent.mobileqq，其次 TIM）。
     * 注：手机 QQ 9.x 起已屏蔽外部应用通过 mqqapi://qrcode/scan_qrcode 直跳扫一扫，
     * 直接用包启动 Intent 打开 QQ 最干净稳定，不会闪白页。
     */
    private fun launchQQApp(): String {
        val qqHome = packageManager.getLaunchIntentForPackage("com.tencent.mobileqq")?.apply {
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
        if (qqHome != null && runCatching { startActivity(qqHome) }.isSuccess) {
            return "qq"
        }

        val timHome = packageManager.getLaunchIntentForPackage("com.tencent.tim")?.apply {
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
        if (timHome != null && runCatching { startActivity(timHome) }.isSuccess) {
            return "tim"
        }

        return "not_installed"
    }

    private fun writeShareableQrUri(crisp: Bitmap): Uri? {
        return try {
            val dir = File(cacheDir, "shared_qr")
            if (!dir.exists()) {
                dir.mkdirs()
            } else {
                dir.listFiles()?.forEach { runCatching { it.delete() } }
            }
            val outFile = File(dir, "sxd_qq_qr_${System.currentTimeMillis()}.png")
            FileOutputStream(outFile).use { fos ->
                if (!crisp.compress(Bitmap.CompressFormat.PNG, 100, fos)) {
                    throw IllegalStateException("PNG 编码失败")
                }
            }
            FileProvider.getUriForFile(this, "$packageName.fileprovider", outFile)
        } catch (_: Throwable) {
            null
        }
    }

    private fun buildImageSendIntent(shareUri: Uri, targetPkg: String? = null): Intent {
        return Intent(Intent.ACTION_SEND).apply {
            type = "image/png"
            putExtra(Intent.EXTRA_STREAM, shareUri)
            clipData = ClipData.newRawUri("SXD QQ QR", shareUri)
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            if (!targetPkg.isNullOrBlank()) {
                setPackage(targetPkg)
            }
        }
    }

    /**
     * 推荐单手机方案：直接定向把高清白边二维码发给手机 QQ（同步备份一份到相册兜底）。
     * 在 QQ 联系人页点「我的电脑」发送 → 点开图片长按 →「识别图中二维码」即可确认登录。
     */
    private fun handleSendQrToQQ(dataUrl: String) {
        Thread {
            val src = decodeDataUrlToBitmap(dataUrl)
            if (src == null) {
                val msg = "二维码图片解析失败，请刷新后重试"
                showNativeToast(msg)
                pushQrActionResultToWeb(false, "send_qq", msg)
                return@Thread
            }
            val crisp = prepareCrispQrBitmap(src)
            src.recycle()
            val saveRes = saveCrispQrToGallery(crisp)
            val shareUri = writeShareableQrUri(crisp)
            crisp.recycle()

            runOnUiThread {
                if (shareUri == null) {
                    val msg = if (saveRes.ok) {
                        "已保存到相册 (${saveRes.displayPath})，请切到 QQ 扫一扫 → 相册选第 1 张"
                    } else {
                        "生成二维码分享文件失败，请改用「仅保存到相册」"
                    }
                    showNativeToast(msg)
                    pushQrActionResultToWeb(saveRes.ok, "send_qq", msg)
                    return@runOnUiThread
                }

                // 优先直达手机 QQ 发送图片页，其次 TIM，最后回退系统分享面板（支持双开/分身 QQ）
                val qqIntent = buildImageSendIntent(shareUri, "com.tencent.mobileqq")
                if (runCatching { startActivity(qqIntent) }.isSuccess) {
                    val msg = "已调起 QQ 发送图片：选「我的电脑」发送后，点开图片长按「识别图中二维码」"
                    showNativeToast(msg)
                    pushQrActionResultToWeb(true, "send_qq", msg)
                    return@runOnUiThread
                }

                val timIntent = buildImageSendIntent(shareUri, "com.tencent.tim")
                if (runCatching { startActivity(timIntent) }.isSuccess) {
                    val msg = "已调起 TIM 发送图片：发给自己后长按图片「识别图中二维码」"
                    showNativeToast(msg)
                    pushQrActionResultToWeb(true, "send_qq", msg)
                    return@runOnUiThread
                }

                val chooser = Intent.createChooser(
                    buildImageSendIntent(shareUri, null),
                    "发送二维码到 QQ（选「我的电脑」后长按图片识别）",
                )
                if (runCatching { startActivity(chooser) }.isSuccess) {
                    val msg = "请在分享列表选择 QQ → 发给「我的电脑」后长按图片识别"
                    showNativeToast(msg)
                    pushQrActionResultToWeb(true, "send_qq", msg)
                } else {
                    val msg = if (saveRes.ok) {
                        "二维码已保存到相册 (${saveRes.displayPath})，请手动打开 QQ 扫一扫选择相册第 1 张"
                    } else {
                        "未检测到手机 QQ，请先保存相册后手动扫码"
                    }
                    showNativeToast(msg)
                    pushQrActionResultToWeb(saveRes.ok, "send_qq", msg)
                }
            }
        }.start()
    }

    /**
     * 标准相册方案：将 720x720 高清白边二维码存入系统相册第 1 张，再切到手机 QQ。
     */
    private fun handleSaveQrAndOpenQQ(dataUrl: String) {
        Thread {
            val src = decodeDataUrlToBitmap(dataUrl)
            if (src == null) {
                val msg = "二维码图片解析失败，请刷新后重试"
                showNativeToast(msg)
                pushQrActionResultToWeb(false, "save_and_open_qq", msg)
                return@Thread
            }
            val crisp = prepareCrispQrBitmap(src)
            src.recycle()
            val saveRes = saveCrispQrToGallery(crisp)
            crisp.recycle()

            runOnUiThread {
                val mode = launchQQApp()
                val msg = when {
                    saveRes.ok && (mode == "qq" || mode == "tim") ->
                        "二维码已存相册第 1 张，请点 QQ 右上角「+」→ 扫一扫 → 相册选择第 1 张"
                    saveRes.ok ->
                        "二维码已保存到相册 (${saveRes.displayPath})，未检测到手机 QQ，请手动打开 QQ 扫码"
                    mode == "qq" || mode == "tim" ->
                        "已打开 QQ（相册保存失败：${saveRes.error}）"
                    else ->
                        saveRes.error.ifEmpty { "未能保存二维码或打开手机 QQ" }
                }
                showNativeToast(msg)
                pushQrActionResultToWeb(saveRes.ok || mode != "not_installed", "save_and_open_qq", msg)
            }
        }.start()
    }

    private fun handleSaveQrOnly(dataUrl: String) {
        Thread {
            val src = decodeDataUrlToBitmap(dataUrl)
            if (src == null) {
                val msg = "二维码图片解析失败，请刷新后重试"
                showNativeToast(msg)
                pushQrActionResultToWeb(false, "save_gallery", msg)
                return@Thread
            }
            val crisp = prepareCrispQrBitmap(src)
            src.recycle()
            val saveRes = saveCrispQrToGallery(crisp)
            crisp.recycle()

            val msg = if (saveRes.ok) {
                "高清二维码已保存到相册 (${saveRes.displayPath})，切到 QQ 扫一扫 → 相册选第 1 张即可"
            } else {
                saveRes.error
            }
            showNativeToast(msg)
            pushQrActionResultToWeb(saveRes.ok, "save_gallery", msg)
        }.start()
    }

    private fun handleShareQrImage(dataUrl: String) {
        Thread {
            val src = decodeDataUrlToBitmap(dataUrl)
            if (src == null) {
                val msg = "二维码图片解析失败，请刷新后重试"
                showNativeToast(msg)
                pushQrActionResultToWeb(false, "share", msg)
                return@Thread
            }
            val crisp = prepareCrispQrBitmap(src)
            src.recycle()
            val shareUri = writeShareableQrUri(crisp)
            crisp.recycle()

            runOnUiThread {
                if (shareUri == null) {
                    val msg = "生成分享图片失败，请改用「仅保存到本地相册」"
                    showNativeToast(msg)
                    pushQrActionResultToWeb(false, "share", msg)
                    return@runOnUiThread
                }
                val chooser = Intent.createChooser(
                    buildImageSendIntent(shareUri, null),
                    "分享二维码到 QQ（可发给「我的电脑」长按识别）",
                )
                if (runCatching { startActivity(chooser) }.isSuccess) {
                    pushQrActionResultToWeb(true, "share", "已调起系统分享，发给 QQ 后聊天内长按即可识别")
                } else {
                    val msg = "未找到可分享的应用，请使用「仅保存到本地相册」"
                    showNativeToast(msg)
                    pushQrActionResultToWeb(false, "share", msg)
                }
            }
        }.start()
    }

    private fun showQrImageActionDialog(dataUrl: String, title: String) {
        runOnUiThread {
            if (isFinishing || isDestroyed) return@runOnUiThread
            if (qrMenuDialog?.isShowing == true) return@runOnUiThread

            val items = arrayOf(
                "直接发给 QQ 识别（推荐 · 发给我的电脑长按扫码）",
                "保存到相册并打开 QQ（+ → 扫一扫 → 相册第 1 张）",
                "仅保存高清二维码到本地相册",
                "系统分享（适配分身 QQ / TIM / 其他应用）",
            )
            qrMenuDialog = AlertDialog.Builder(this)
                .setTitle(title.ifBlank { "二维码操作" })
                .setItems(items) { _, which ->
                    when (which) {
                        0 -> handleSendQrToQQ(dataUrl)
                        1 -> handleSaveQrAndOpenQQ(dataUrl)
                        2 -> handleSaveQrOnly(dataUrl)
                        3 -> handleShareQrImage(dataUrl)
                    }
                }
                .setNegativeButton("取消", null)
                .setOnDismissListener { qrMenuDialog = null }
                .show()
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

        @JavascriptInterface
        fun showQrImageMenu(dataUrl: String, title: String) {
            if (dataUrl.isBlank()) return
            showQrImageActionDialog(dataUrl, title)
        }

        @JavascriptInterface
        fun saveQrAndOpenQQ(dataUrl: String) {
            if (dataUrl.isBlank()) return
            handleSaveQrAndOpenQQ(dataUrl)
        }

        @JavascriptInterface
        fun sendQrToQQ(dataUrl: String) {
            if (dataUrl.isBlank()) return
            handleSendQrToQQ(dataUrl)
        }

        @JavascriptInterface
        fun recognizeQrAndOpenQQ(dataUrl: String) {
            if (dataUrl.isBlank()) return
            handleSendQrToQQ(dataUrl)
        }

        @JavascriptInterface
        fun saveQrImageToGallery(dataUrl: String) {
            if (dataUrl.isBlank()) return
            handleSaveQrOnly(dataUrl)
        }

        @JavascriptInterface
        fun shareQrImage(dataUrl: String) {
            if (dataUrl.isBlank()) return
            handleShareQrImage(dataUrl)
        }
    }
}
