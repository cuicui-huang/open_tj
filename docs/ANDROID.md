# Android 开发与验收

自 `0.5.0` 起，Android 客户端由 **MyGo + Go 共享业务核心 + React/Liquid Glass 界面 + 极薄 Kotlin 系统服务插件** 构成，支持 Android 8.0（API 26）及以上（内置原生 ABI：`arm64-v8a`、`armeabi-v7a`、`x86_64`）。

应用包名为 `dev.opentj`（桌面启动器别名保留 `dev.opentj.MainActivity`），版本号统一读取根目录 `VERSION`（`0.5.0` 对应 `versionCode = 500`，确保可从 `0.2.1` 平滑覆盖升级）。GitHub Release 使用固定密钥签名。

## 用户安装与升级

从仓库 Release 获取签名的 `OpenTJ-<VERSION>-android.apk` 在手机安装，输入同济校园 VPN 账号密码并同意系统 VPN 授权即可使用，无需电脑或 ADB。从正式版 `0.2.1` 覆盖升级 `0.5.0` 时，首次启动会在后台迁移旧 `SharedPreferences("account")` 及 Android Keystore 账号密文，确认保存至新版存储后才清理旧条目。早期使用 debug key 安装的包因签名不同无法直接覆盖 Release 包。

## 架构职责

- **共享 Go 核心 (`internal/`)**：HTTPS 登录、TLS 证书与主机名校验、网关配置解析、ATP 心跳、IPv4 隧道转发泵（安全丢弃 Android 16 等设备上的 IPv6 首包）、流量统计、指数退避重连及四站校园连通性自动检测。
- **MyGo 原生插件 (`native/android/`)**：
  - `OpenTjVpnPlugin.kt` & `OpenTjVpnService.kt`：`VpnService.prepare()` 授权、`startForeground(..., systemExempted)` 前台通知与「断开连接」快捷操作、`ConnectivityManager.NetworkCallback` 物理网络切换监听、网关 socket `protect()` + `Network.bindSocket()` 保护绑定，以及创建非阻塞 TUN 后将 FD 所有权移交 Go `FDDevice`。
  - `LegacyCredentials.kt`：兼容读取 `0.2.1` 旧版 Keystore / SharedPreferences 凭据，仅在 Go 确认迁移成功后清理。
- **共享 React 界面 (`frontend/`)**：System WebView 本地加载构建产物，WebGL2 可用时渲染液态玻璃效果，不支持时自动退回 CSS 磨砂玻璃，应用退入后台时暂停动画但保持前台 VPN 服务与 Go 隧道持续运行。

VPN 为 IPv4 全局模式（不配置 IPv6 地址/路由与 `allowBypass`），断线重连会短暂重建 TUN 接口，因此在 Manifest 中设置 `SUPPORTS_ALWAYS_ON=false`，不宣称支持系统 Always-on / Lockdown Kill Switch。

## 本地构建与测试

需安装 Go 1.27.3+、Node 22+ / pnpm、JDK 17 以及 Android SDK（`platforms;android-36`、`build-tools;35.0.0`、`ndk;27.2.12479018`）：

```sh
make android-test     # Android NDK cgo vet + 共享 Go 核心测试
make android          # Debug APK -> dist/android/debug/OpenTJ-<VERSION>-android-debug.apk
make android-release  # 非调试 release APK/AAB -> dist/android/unsigned/
make android-sign     # 使用发布 keystore + release-certificate.sha256 签名校验
```

`mygo build -platform android` 会将 Go 交叉编译为 `arm64-v8a`、`armeabi-v7a`、`x86_64` 的 `libmygoapp.so`（启用 16 KB 页对齐检查），并在打包完成后用 `aapt2` 验证非 `debuggable` 及 `zipalign -P 16 -c 4` 对齐。

## 历史验证基线（0.2.1，2026-10-20）

在 `0.2.1` 阶段曾在 vivo X200 Pro（Android 16）及 API 26/36 模拟器完成底层 `VpnService` 路由保护、Wi-Fi/移动网络切换及 IPv6 丢包策略验证，本版 Kotlin 插件完整延续上述底层机制。

## 0.5.0 真机与发行验收清单

以下真机与真账号项须在对应硬件环境实测后勾选：

- [ ] Android 8.0（API 26）与 Android 16（API 36）模拟器安装、冷启动及从 `0.2.1` 覆盖升级保留账号与设置。
- [ ] 允许/拒绝 VPN 授权与通知权限；通知栏「断开连接」与系统设置撤销 VPN 授权。
- [ ] 使用真实同济校园账号连接、DNS 解析、四项校园站自动诊断、IPv4 出口与 IPv6 阻断。
- [ ] 锁屏后台运行 30 分钟以上及 Wi-Fi / 移动网络切换自动重连。
- [ ] 使用正式发布签名密钥执行 `make android-sign` 并与 `release-certificate.sha256` 核对通过。

官方参考：
- https://developer.android.com/develop/connectivity/vpn
- https://developer.android.com/reference/android/net/VpnService.Builder
- https://developer.android.com/develop/background-work/services/fgs/service-types
