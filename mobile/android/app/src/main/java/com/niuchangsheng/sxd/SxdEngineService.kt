package com.niuchangsheng.sxd

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.os.Build
import android.os.IBinder
import android.os.PowerManager
import android.util.Log
import androidx.core.app.NotificationCompat
import com.niuchangsheng.sxd.core.mobile.Mobile
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicLong

/**
 * 托管手机本机辅助挂机引擎的 ForegroundService。
 *
 * 职责：
 * 1. 按 Android 14+ dataSync 规范维持前台通知保活，通知栏自带「停止本机引擎」快捷按钮；
 * 2. 在后台线程启动/停止 gomobile 封装的 sxdcore.aar 核心引擎（释放 gamedata.db 至 filesDir）；
 * 3. 监听 ConnectivityManager.NetworkCallback，在 Wi-Fi 与 4G/5G 切换时防抖回调 Mobile.notifyNetworkChanged()。
 */
class SxdEngineService : Service() {

    companion object {
        private const val TAG = "SxdEngineService"
        const val ACTION_START = "com.niuchangsheng.sxd.action.START_ENGINE"
        const val ACTION_STOP = "com.niuchangsheng.sxd.action.STOP_ENGINE"
        const val ACTION_STATE_CHANGED = "com.niuchangsheng.sxd.action.ENGINE_STATE_CHANGED"
        const val EXTRA_STATUS_JSON = "status_json"

        private const val CHANNEL_ID = "sxd_engine_keepalive"
        private const val NOTIFICATION_ID = 1001
        private const val NETWORK_NOTIFY_DEBOUNCE_MS = 4000L
    }

    private val executor = Executors.newSingleThreadExecutor()
    private var connectivityManager: ConnectivityManager? = null
    private var networkCallback: ConnectivityManager.NetworkCallback? = null
    private var wakeLock: PowerManager.WakeLock? = null
    private val lastNetworkNotifyMs = AtomicLong(0L)
    @Volatile
    private var hasSeenInitialNetwork = false
    @Volatile
    private var lastNetworkFingerprint: String = ""

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        ensureNotificationChannel()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                stopEngineAndSelf()
                return START_NOT_STICKY
            }
            else -> {
                enterForeground("正在启动手机本机挂机引擎...")
                startEngineAsync()
                return START_STICKY
            }
        }
    }

    private fun enterForeground(contentText: String) {
        val notification = buildNotification(contentText)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            startForeground(
                NOTIFICATION_ID,
                notification,
                ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC,
            )
        } else {
            startForeground(NOTIFICATION_ID, notification)
        }
    }

    private fun startEngineAsync() {
        executor.execute {
            try {
                acquirePartialWakeLock()
                val versionName = runCatching {
                    packageManager.getPackageInfo(packageName, 0).versionName ?: "android"
                }.getOrDefault("android")

                val statusJson = Mobile.start(
                    filesDir.absolutePath,
                    cacheDir.absolutePath,
                    versionName,
                )
                registerNetworkCallback()
                updateNotification("本机辅助挂机运行中 · 点击打开控制台")
                broadcastState(statusJson)
            } catch (e: Exception) {
                Log.e(TAG, "Failed to start local Go engine", e)
                broadcastState(Mobile.getStatusJSON())
                stopEngineAndSelf()
            }
        }
    }

    private fun stopEngineAndSelf() {
        executor.execute {
            unregisterNetworkCallback()
            runCatching { Mobile.stop() }
                .onFailure { Log.w(TAG, "Mobile.stop returned error", it) }
            releasePartialWakeLock()
            broadcastState(Mobile.getStatusJSON())
            stopForeground(STOP_FOREGROUND_REMOVE)
            stopSelf()
        }
    }

    private fun registerNetworkCallback() {
        if (networkCallback != null) return
        val cm = getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager ?: return
        connectivityManager = cm
        hasSeenInitialNetwork = false

        fun networkFingerprint(network: Network, caps: NetworkCapabilities?): String {
            val transport = when {
                caps == null -> "unknown"
                caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) -> "wifi"
                caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) -> "cell"
                caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) -> "eth"
                caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN) -> "vpn"
                else -> "other"
            }
            return if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
                "${network.networkHandle}:$transport"
            } else {
                "$network:$transport"
            }
        }

        val cb = object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: Network) {
                val resolvedCaps = runCatching { cm.getNetworkCapabilities(network) }.getOrNull()
                val handleKey = networkFingerprint(network, resolvedCaps)
                if (!hasSeenInitialNetwork) {
                    hasSeenInitialNetwork = true
                    lastNetworkFingerprint = handleKey
                    return
                }
                if (handleKey != lastNetworkFingerprint) {
                    lastNetworkFingerprint = handleKey
                    triggerNetworkChangedDebounced()
                }
            }

            override fun onCapabilitiesChanged(network: Network, caps: NetworkCapabilities) {
                if (!caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)) return
                val handleKey = networkFingerprint(network, caps)
                if (!hasSeenInitialNetwork) {
                    hasSeenInitialNetwork = true
                    lastNetworkFingerprint = handleKey
                    return
                }
                // 仅在网络句柄或传输类型真实变化时重连，忽略信号强度/速率抖动避免频繁唤醒省电
                if (handleKey != lastNetworkFingerprint) {
                    lastNetworkFingerprint = handleKey
                    triggerNetworkChangedDebounced()
                }
            }
        }
        networkCallback = cb

        val req = NetworkRequest.Builder()
            .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
            .build()
        runCatching { cm.registerNetworkCallback(req, cb) }
            .onFailure { Log.w(TAG, "registerNetworkCallback failed", it) }
    }

    private fun unregisterNetworkCallback() {
        val cb = networkCallback ?: return
        networkCallback = null
        runCatching { connectivityManager?.unregisterNetworkCallback(cb) }
    }

    private fun triggerNetworkChangedDebounced() {
        val now = System.currentTimeMillis()
        val prev = lastNetworkNotifyMs.get()
        if (now - prev < NETWORK_NOTIFY_DEBOUNCE_MS) return
        if (lastNetworkNotifyMs.compareAndSet(prev, now)) {
            executor.execute {
                if (Mobile.isRunning()) {
                    Log.i(TAG, "Network changed -> Mobile.notifyNetworkChanged()")
                    runCatching { Mobile.notifyNetworkChanged() }
                }
            }
        }
    }

    private fun acquirePartialWakeLock() {
        if (wakeLock?.isHeld == true) return
        val pm = getSystemService(Context.POWER_SERVICE) as? PowerManager ?: return
        wakeLock = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "sxd-helper:engine").apply {
            setReferenceCounted(false)
            acquire(12 * 60 * 60 * 1000L) // 上限 12 小时兜底释放
        }
    }

    private fun releasePartialWakeLock() {
        runCatching {
            if (wakeLock?.isHeld == true) {
                wakeLock?.release()
            }
        }
        wakeLock = null
    }

    private fun ensureNotificationChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val channel = NotificationChannel(
                CHANNEL_ID,
                "本机挂机保活服务",
                NotificationManager.IMPORTANCE_LOW,
            ).apply {
                description = "用于保持神仙道助手本机辅助挂机引擎在后台稳定运行"
                setShowBadge(false)
            }
            val nm = getSystemService(NotificationManager::class.java)
            nm?.createNotificationChannel(channel)
        }
    }

    private fun buildNotification(contentText: String): Notification {
        val openIntent = Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        val openPending = PendingIntent.getActivity(
            this,
            0,
            openIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )

        val stopIntent = Intent(this, SxdEngineService::class.java).apply {
            action = ACTION_STOP
        }
        val stopPending = PendingIntent.getService(
            this,
            1,
            stopIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )

        return NotificationCompat.Builder(this, CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_stat_sxd)
            .setContentTitle("神仙道助手 · 本机引擎")
            .setContentText(contentText)
            .setOngoing(true)
            .setContentIntent(openPending)
            .addAction(0, "停止本机引擎", stopPending)
            .build()
    }

    private fun updateNotification(contentText: String) {
        val nm = getSystemService(Context.NOTIFICATION_SERVICE) as? NotificationManager ?: return
        nm.notify(NOTIFICATION_ID, buildNotification(contentText))
    }

    private fun broadcastState(statusJson: String) {
        val intent = Intent(ACTION_STATE_CHANGED).apply {
            setPackage(packageName)
            putExtra(EXTRA_STATUS_JSON, statusJson)
        }
        sendBroadcast(intent)
    }

    override fun onTimeout(startId: Int, fgsType: Int) {
        // Android 15 (SDK 35) 对 dataSync 类型前台服务存在 6 小时配额上限，到期时主动优雅停机避免系统抛出 RemoteServiceException
        Log.w(TAG, "dataSync FGS timeout reached (startId=$startId, type=$fgsType); stopping local engine gracefully")
        stopEngineAndSelf()
    }

    override fun onDestroy() {
        unregisterNetworkCallback()
        runCatching { Mobile.stop() }
        releasePartialWakeLock()
        executor.shutdown()
        super.onDestroy()
    }
}
