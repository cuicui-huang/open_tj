package dev.mygo

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.Path
import android.graphics.drawable.Icon
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.net.VpnService
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.os.ParcelFileDescriptor
import android.util.Log
import java.io.IOException
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.TimeoutException

internal data class NetworkSnapshot(
    val available: Boolean,
    val generation: Long,
    val transport: String,
)

internal class OpenTjVpnService : VpnService() {
    private val main = Handler(Looper.getMainLooper())
    private val resolver = Executors.newCachedThreadPool { runnable ->
        Thread(runnable, "OpenTJ-DNS").apply { isDaemon = true }
    }
    private val lock = Object()
    private val networks = mutableMapOf<Network, NetworkCapabilities>()
    private var selectedNetwork: Network? = null
    private var networkGeneration = 0L
    private var selectedTransport = ""
    private var callbackRegistered = false
    private var foregroundStarted = false
    private lateinit var connectivity: ConnectivityManager
    private lateinit var notifications: NotificationManager
    private val smallIcon by lazy { createNotificationIcon() }

    private val networkCallback = object : ConnectivityManager.NetworkCallback() {
        override fun onAvailable(network: Network) {
            connectivity.getNetworkCapabilities(network)?.let { updateNetwork(network, it) }
        }

        override fun onCapabilitiesChanged(network: Network, capabilities: NetworkCapabilities) {
            updateNetwork(network, capabilities)
        }

        override fun onLost(network: Network) {
            updateNetwork(network, null)
        }
    }

    override fun onCreate() {
        super.onCreate()
        connectivity = getSystemService(ConnectivityManager::class.java)
        notifications = getSystemService(NotificationManager::class.java)
        notifications.createNotificationChannel(
            NotificationChannel(CHANNEL, "校园 VPN 连接状态", NotificationManager.IMPORTANCE_LOW).apply {
                description = "显示同济校园 VPN 连接状态与快速断开操作"
                setShowBadge(false)
            }
        )
        synchronized(instanceLock) {
            activeInstance = this
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                PluginHost.emit("opentjvpn", "disconnectRequested", mapOf("source" to "notification"))
                if (!foregroundStarted) {
                    stopSelf(startId)
                }
                return START_NOT_STICKY
            }
            ACTION_CONNECT -> {
                val detail = intent.getStringExtra(EXTRA_DETAIL).orEmpty().ifEmpty { "正在连接校园网络" }
                try {
                    val note = buildNotification("Open TJ", detail, connected = false)
                    if (Build.VERSION.SDK_INT >= 34) {
                        startForeground(NOTIFICATION_ID, note, ServiceInfo.FOREGROUND_SERVICE_TYPE_SYSTEM_EXEMPTED)
                    } else {
                        startForeground(NOTIFICATION_ID, note)
                    }
                    foregroundStarted = true
                    ensureNetworkCallback()
                    seedInitialNetwork()
                    val snapshot = currentNetworkSnapshot()
                    completeStartWaiters(Result.success(snapshot))
                } catch (error: Exception) {
                    Log.e(TAG, "failed to start foreground VPN service", error)
                    foregroundStarted = false
                    completeStartWaiters(Result.failure(error))
                    stopForeground(STOP_FOREGROUND_REMOVE)
                    stopSelf(startId)
                }
                return START_NOT_STICKY
            }
            else -> {
                if (!foregroundStarted) {
                    stopSelf(startId)
                }
                return START_NOT_STICKY
            }
        }
    }

    private fun ensureNetworkCallback() {
        if (callbackRegistered) return
        connectivity.registerNetworkCallback(
            NetworkRequest.Builder()
                .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
                .addCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
                .build(),
            networkCallback,
        )
        callbackRegistered = true
    }

    private fun seedInitialNetwork() {
        val active = connectivity.activeNetwork ?: return
        val caps = connectivity.getNetworkCapabilities(active) ?: return
        updateNetwork(active, caps)
    }

    private fun updateNetwork(network: Network, capabilities: NetworkCapabilities?) {
        val event: NetworkSnapshot? = synchronized(lock) {
            if (capabilities != null &&
                capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN) &&
                capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
            ) {
                networks[network] = capabilities
            } else {
                networks.remove(network)
            }
            val nextEntry = networks.entries.maxByOrNull { (_, caps) ->
                (if (caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)) 10 else 0) +
                    (if (caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) 2 else 1)
            }
            val next = nextEntry?.key
            val transport = nextEntry?.value?.let(::transportName).orEmpty()
            if (next == selectedNetwork && transport == selectedTransport) {
                null
            } else {
                val changedNetwork = next != selectedNetwork
                selectedNetwork = next
                selectedTransport = transport
                if (changedNetwork) {
                    networkGeneration++
                }
                lock.notifyAll()
                NetworkSnapshot(available = next != null, generation = networkGeneration, transport = transport)
            }
        }
        if (event != null) {
            PluginHost.emit(
                "opentjvpn",
                "networkChanged",
                mapOf(
                    "generation" to event.generation,
                    "available" to event.available,
                    "transport" to event.transport,
                ),
            )
        }
    }

    fun currentNetworkSnapshot(): NetworkSnapshot = synchronized(lock) {
        NetworkSnapshot(
            available = selectedNetwork != null,
            generation = networkGeneration,
            transport = selectedTransport,
        )
    }

    fun resolveHost(host: String): Triple<List<String>, Long, String> {
        val (network, generation, transport) = synchronized(lock) {
            if (selectedNetwork == null) {
                seedInitialNetworkLocked()
            }
            val net = selectedNetwork
                ?: throw PluginFailure("NoNetwork", "等待可用的 Wi-Fi 或移动网络")
            Triple(net, networkGeneration, selectedTransport)
        }
        val future = resolver.submit<List<String>> {
            network.getAllByName(host).mapNotNull { it.hostAddress }.distinct()
        }
        return try {
            val deadline = System.nanoTime() + 10_000_000_000L
            while (true) {
                synchronized(lock) {
                    if (networkGeneration != generation || selectedNetwork == null) {
                        throw PluginFailure("NetworkChanged", "网络已切换，正在重试")
                    }
                }
                try {
                    val ips = future.get(250, TimeUnit.MILLISECONDS)
                    if (ips.isEmpty()) {
                        throw PluginFailure("DnsFailed", "暂时无法解析 VPN 服务器")
                    }
                    return Triple(ips, generation, transport)
                } catch (_: TimeoutException) {
                    if (System.nanoTime() >= deadline) {
                        throw PluginFailure("DnsTimeout", "域名解析超时")
                    }
                }
            }
            @Suppress("UNREACHABLE_CODE")
            Triple(emptyList(), generation, transport)
        } catch (error: java.util.concurrent.ExecutionException) {
            val cause = error.cause
            if (cause is PluginFailure) throw cause
            throw PluginFailure("DnsFailed", cause?.message ?: "暂时无法解析 VPN 服务器")
        } finally {
            future.cancel(true)
        }
    }

    private fun seedInitialNetworkLocked() {
        val active = connectivity.activeNetwork ?: return
        val caps = connectivity.getNetworkCapabilities(active) ?: return
        if (caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN) &&
            caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
        ) {
            networks[active] = caps
            selectedNetwork = active
            selectedTransport = transportName(caps)
            networkGeneration++
        }
    }

    fun protectAndBindSocket(fd: Int, expectedGeneration: Long) {
        val network = synchronized(lock) {
            if (expectedGeneration > 0 && networkGeneration != expectedGeneration) {
                throw PluginFailure("NetworkChanged", "网络发生变化，请重新连接")
            }
            selectedNetwork ?: throw PluginFailure("NoNetwork", "没有可用的底层物理网络")
        }
        if (!protect(fd)) {
            // Some vendor ROMs reject protect() until an active tunnel exists;
            // binding to the underlying physical network still prevents routing loops.
            Log.w(TAG, "VpnService.protect returned false; binding socket to physical network")
        }
        try {
            ParcelFileDescriptor.fromFd(fd).use { dup ->
                network.bindSocket(dup.fileDescriptor)
            }
        } catch (error: SecurityException) {
            throw PluginFailure("Revoked", error.message ?: "VPN 授权已撤销")
        } catch (error: IOException) {
            throw PluginFailure("GatewayNetwork", "无法绑定当前底层网络，请切换 Wi-Fi 或移动网络")
        }
    }

    fun establishTunnel(
        address: String,
        dnsServers: List<String>,
        mtu: Int,
        detail: String,
        expectedGeneration: Long,
    ): Int {
        val network = synchronized(lock) {
            if (expectedGeneration > 0 && networkGeneration != expectedGeneration) {
                throw PluginFailure("NetworkChanged", "网络发生变化，正在重新建立隧道")
            }
            selectedNetwork ?: throw PluginFailure("NoNetwork", "没有可用的底层物理网络")
        }
        val builder = Builder()
            .setSession("Open TJ")
            .setMtu(if (mtu > 0) mtu else 1280)
            .addAddress(address, 32)
            .addRoute("0.0.0.0", 0)
            .setBlocking(false)
            .setUnderlyingNetworks(arrayOf(network))
            .setConfigureIntent(openAppIntent())
        dnsServers.forEach { dns ->
            if (dns.isNotBlank()) builder.addDnsServer(dns)
        }
        if (Build.VERSION.SDK_INT >= 29) {
            val caps = connectivity.getNetworkCapabilities(network)
            builder.setMetered(caps?.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED) != true)
        }
        val pfd = builder.establish()
            ?: throw PluginFailure("Revoked", "VPN 授权已撤销，请重新授权后连接")
        val tunFd = pfd.detachFd()
        main.post {
            if (foregroundStarted) {
                notifications.notify(
                    NOTIFICATION_ID,
                    buildNotification("Open TJ", detail.ifEmpty { "已连接同济校园网" }, connected = true),
                )
            }
        }
        return tunFd
    }

    fun updateStatusNotification(title: String, detail: String, connected: Boolean) {
        if (!foregroundStarted) return
        main.post {
            if (foregroundStarted) {
                notifications.notify(
                    NOTIFICATION_ID,
                    buildNotification(
                        title.ifEmpty { "Open TJ" },
                        detail.ifEmpty { if (connected) "已连接同济校园网" else "正在连接校园网络" },
                        connected,
                    ),
                )
            }
        }
    }

    fun stopVpnForeground() {
        main.post {
            foregroundStarted = false
            if (callbackRegistered) {
                runCatching { connectivity.unregisterNetworkCallback(networkCallback) }
                callbackRegistered = false
            }
            synchronized(lock) {
                networks.clear()
                selectedNetwork = null
                selectedTransport = ""
            }
            stopForeground(STOP_FOREGROUND_REMOVE)
            stopSelf()
        }
    }

    override fun onRevoke() {
        PluginHost.emit("opentjvpn", "revoked", mapOf("reason" to "system_revoked"))
        stopVpnForeground()
        super.onRevoke()
    }

    override fun onDestroy() {
        completeStartWaiters(Result.failure(IllegalStateException("VPN 服务已终止")))
        synchronized(instanceLock) {
            if (activeInstance === this) {
                activeInstance = null
            }
        }
        foregroundStarted = false
        if (callbackRegistered) {
            runCatching { connectivity.unregisterNetworkCallback(networkCallback) }
            callbackRegistered = false
        }
        resolver.shutdownNow()
        PluginHost.emit("opentjvpn", "serviceDestroyed", emptyMap<String, Any>())
        super.onDestroy()
    }

    private fun openAppIntent(): PendingIntent {
        val intent = (packageManager.getLaunchIntentForPackage(packageName)
            ?: Intent(this, MyGoActivity::class.java)).apply {
            addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP)
        }
        return PendingIntent.getActivity(
            this,
            0,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
    }

    private fun buildNotification(title: String, detail: String, connected: Boolean): Notification {
        val stop = PendingIntent.getService(
            this,
            1,
            Intent(this, OpenTjVpnService::class.java).setAction(ACTION_STOP),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        return Notification.Builder(this, CHANNEL)
            .setSmallIcon(smallIcon)
            .setContentTitle(title)
            .setContentText(detail)
            .setSubText(if (connected) "IPv4 全局隧道" else null)
            .setContentIntent(openAppIntent())
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setCategory(Notification.CATEGORY_SERVICE)
            .addAction(Notification.Action.Builder(null, "断开连接", stop).build())
            .build()
    }

    private fun createNotificationIcon(): Icon {
        val size = 48
        val bmp = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bmp)
        val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = android.graphics.Color.WHITE
            style = Paint.Style.STROKE
            strokeWidth = 4.5f
            strokeJoin = Paint.Join.ROUND
            strokeCap = Paint.Cap.ROUND
        }
        val path = Path().apply {
            moveTo(24f, 6f)
            lineTo(39f, 12f)
            lineTo(39f, 24f)
            cubicTo(39f, 33.5f, 32f, 39.5f, 24f, 43f)
            cubicTo(16f, 39.5f, 9f, 33.5f, 9f, 24f)
            lineTo(9f, 12f)
            close()
        }
        canvas.drawPath(path, paint)
        paint.style = Paint.Style.FILL
        canvas.drawCircle(24f, 24f, 4.5f, paint)
        return Icon.createWithBitmap(bmp)
    }

    private fun transportName(caps: NetworkCapabilities): String = when {
        caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) -> "Wi-Fi"
        caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) -> "移动网络"
        caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) -> "以太网"
        else -> "其他网络"
    }

    companion object {
        private const val TAG = "OpenTjVpnService"
        private const val CHANNEL = "vpn_connection"
        private const val NOTIFICATION_ID = 1
        private const val ACTION_CONNECT = "dev.opentj.CONNECT"
        private const val ACTION_STOP = "dev.opentj.STOP"
        private const val EXTRA_DETAIL = "detail"

        private val instanceLock = Object()
        @Volatile
        private var activeInstance: OpenTjVpnService? = null
        private val startWaiters = CopyOnWriteArrayList<(Result<NetworkSnapshot>) -> Unit>()

        fun current(): OpenTjVpnService? = activeInstance

        fun startAndAwait(context: Context, detail: String, done: (Result<NetworkSnapshot>) -> Unit) {
            activeInstance?.let { existing ->
                if (existing.foregroundStarted) {
                    existing.ensureNetworkCallback()
                    existing.seedInitialNetwork()
                    done(Result.success(existing.currentNetworkSnapshot()))
                    return
                }
            }
            startWaiters.add(done)
            try {
                val intent = Intent(context, OpenTjVpnService::class.java)
                    .setAction(ACTION_CONNECT)
                    .putExtra(EXTRA_DETAIL, detail)
                context.startForegroundService(intent)
            } catch (error: Exception) {
                startWaiters.remove(done)
                done(Result.failure(error))
            }
        }

        private fun completeStartWaiters(result: Result<NetworkSnapshot>) {
            val snapshot = startWaiters.toList()
            startWaiters.clear()
            snapshot.forEach { it(result) }
        }
    }
}
