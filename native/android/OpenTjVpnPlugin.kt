package dev.mygo

import android.Manifest
import android.app.Activity
import android.content.pm.PackageManager
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.VpnService
import android.os.Build
import org.json.JSONArray
import org.json.JSONObject
import java.util.concurrent.Executors

internal class OpenTjVpnPlugin : MyGoPlugin {
    private val ioExecutor = Executors.newCachedThreadPool { runnable ->
        Thread(runnable, "OpenTJ-PluginIO").apply { isDaemon = true }
    }

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        val context = PluginHost.context
        when (method) {
            "getStatus" -> {
                val vpnPrepared = VpnService.prepare(context) == null
                val notificationGranted = if (Build.VERSION.SDK_INT >= 33) {
                    context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED
                } else {
                    true
                }
                val service = OpenTjVpnService.current()
                val snapshot = service?.currentNetworkSnapshot() ?: currentNetworkFallback(context)
                reply.success(
                    mapOf(
                        "vpnPrepared" to vpnPrepared,
                        "notificationGranted" to notificationGranted,
                        "serviceRunning" to (service != null),
                        "networkAvailable" to snapshot.available,
                        "networkGeneration" to snapshot.generation,
                        "networkTransport" to snapshot.transport,
                    )
                )
            }

            "requestNotificationPermission" -> {
                if (Build.VERSION.SDK_INT < 33) {
                    reply.success(mapOf("granted" to true))
                    return
                }
                if (context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED) {
                    reply.success(mapOf("granted" to true))
                    return
                }
                PluginHost.requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS)) { granted ->
                    reply.success(mapOf("granted" to granted))
                }
            }

            "prepareVpn" -> {
                val intent = VpnService.prepare(context)
                if (intent == null) {
                    reply.success(mapOf("granted" to true))
                    return
                }
                try {
                    PluginHost.startForResult(intent) { resultCode, _ ->
                        reply.success(mapOf("granted" to (resultCode == Activity.RESULT_OK)))
                    }
                } catch (error: Exception) {
                    reply.failure(PluginFailure("VpnPrepareFailed", error.message ?: "无法发起系统 VPN 授权"))
                }
            }

            "startService" -> {
                if (VpnService.prepare(context) != null) {
                    reply.failure(PluginFailure("Unauthorized", "尚未获得系统 VPN 授权"))
                    return
                }
                val detail = args.optString("detail", "")
                OpenTjVpnService.startAndAwait(context, detail) { result ->
                    result.onSuccess { snapshot ->
                        reply.success(
                            mapOf(
                                "generation" to snapshot.generation,
                                "available" to snapshot.available,
                                "transport" to snapshot.transport,
                            )
                        )
                    }.onFailure { error ->
                        reply.failure(PluginFailure("ServiceStartFailed", error.message ?: "无法启动后台 VPN 服务"))
                    }
                }
            }

            "resolveHost" -> {
                val host = args.optString("host", "").trim()
                if (host.isEmpty()) {
                    reply.failure(PluginFailure("InvalidArgument", "missing host"))
                    return
                }
                val service = OpenTjVpnService.current()
                if (service == null) {
                    reply.failure(PluginFailure("ServiceNotRunning", "VPN 前台服务未启动"))
                    return
                }
                ioExecutor.execute {
                    try {
                        val (ips, generation, transport) = service.resolveHost(host)
                        reply.success(
                            mapOf(
                                "addresses" to ips,
                                "generation" to generation,
                                "transport" to transport,
                            )
                        )
                    } catch (error: PluginFailure) {
                        reply.failure(error)
                    } catch (error: Exception) {
                        reply.failure(PluginFailure("DnsFailed", error.message ?: "域名解析失败"))
                    }
                }
            }

            "protectSocket" -> {
                val fd = args.optInt("fd", -1)
                val expectedGeneration = args.optLong("expectedGeneration", 0L)
                if (fd < 0) {
                    reply.failure(PluginFailure("InvalidArgument", "invalid socket fd"))
                    return
                }
                val service = OpenTjVpnService.current()
                if (service == null) {
                    reply.failure(PluginFailure("ServiceNotRunning", "VPN 前台服务未启动"))
                    return
                }
                ioExecutor.execute {
                    try {
                        service.protectAndBindSocket(fd, expectedGeneration)
                        reply.success(null)
                    } catch (error: PluginFailure) {
                        reply.failure(error)
                    } catch (error: Exception) {
                        reply.failure(PluginFailure("ProtectSocketFailed", error.message ?: "套接字保护失败"))
                    }
                }
            }

            "establishTunnel" -> {
                val address = args.optString("address", "").trim()
                val mtu = args.optInt("mtu", 1280)
                val detail = args.optString("detail", "")
                val expectedGeneration = args.optLong("expectedGeneration", 0L)
                val dnsArray = args.optJSONArray("dns") ?: JSONArray()
                val dnsList = (0 until dnsArray.length()).mapNotNull { idx ->
                    dnsArray.optString(idx, "").takeIf { it.isNotBlank() }
                }
                if (address.isEmpty()) {
                    reply.failure(PluginFailure("InvalidArgument", "missing tunnel address"))
                    return
                }
                val service = OpenTjVpnService.current()
                if (service == null) {
                    reply.failure(PluginFailure("ServiceNotRunning", "VPN 前台服务未启动"))
                    return
                }
                ioExecutor.execute {
                    try {
                        val tunFd = service.establishTunnel(address, dnsList, mtu, detail, expectedGeneration)
                        reply.success(mapOf("fd" to tunFd, "interface" to "tun0"))
                    } catch (error: PluginFailure) {
                        reply.failure(error)
                    } catch (error: Exception) {
                        reply.failure(PluginFailure("EstablishFailed", error.message ?: "无法创建 Android VPN 接口"))
                    }
                }
            }

            "updateNotification" -> {
                val title = args.optString("title", "Open TJ")
                val detail = args.optString("detail", "")
                val connected = args.optBoolean("connected", false)
                OpenTjVpnService.current()?.updateStatusNotification(title, detail, connected)
                reply.success(null)
            }

            "stopService" -> {
                OpenTjVpnService.current()?.stopVpnForeground()
                reply.success(null)
            }

            "loadLegacyAccount" -> {
                ioExecutor.execute {
                    reply.success(LegacyCredentials.load(context))
                }
            }

            "clearLegacyAccount" -> {
                ioExecutor.execute {
                    LegacyCredentials.clear(context)
                    reply.success(null)
                }
            }

            else -> reply.failure(PluginFailure("NoMethod", method))
        }
    }

    private fun currentNetworkFallback(context: android.content.Context): NetworkSnapshot {
        val cm = context.getSystemService(ConnectivityManager::class.java) ?: return NetworkSnapshot(false, 0, "")
        val net = cm.activeNetwork ?: return NetworkSnapshot(false, 0, "")
        val caps = cm.getNetworkCapabilities(net) ?: return NetworkSnapshot(false, 0, "")
        val usable = caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) &&
            caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
        val transport = when {
            caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) -> "Wi-Fi"
            caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) -> "移动网络"
            caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) -> "以太网"
            else -> ""
        }
        return NetworkSnapshot(usable, 0, transport)
    }
}
