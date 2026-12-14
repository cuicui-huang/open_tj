Open TJ 0.5.0（Android）现与 macOS 桌面端共用同一套 **Go 网关协议核心、状态机与 React + Liquid Glass 界面**，支持 Android 8.0（API 26）及以上（`arm64-v8a` / `armeabi-v7a` / `x86_64`）。

## 本版本要点

- 以 MyGo 原生 Kotlin `VpnService` 插件配合共享 Go 核心重构客户端，移除重复 Kotlin 协议实现与独立 Compose 界面。
- 全新 Apple Liquid Glass 质感移动端布局：顶部紧凑操作菜单、平滑动态连接状态环、实时速率趋势、四项校园站自动连通性检测，以及适配全面屏安全区与软键盘的悬浮玻璃底栏。
- 统一网关主动终止停连、`2/4/8/16/30s` 退避重试、Wi-Fi/移动网络无缝重建会话，以及后台暂停 WebGL2 动画保活隧道。
- 保持 `dev.opentj` 包名、`versionCode = 500` 与固定发布签名指纹；从 `0.2.1` 覆盖升级时在首次启动安全迁移已保存账号与密钥后再清理旧条目。

## 下载、校验与限制

1. 下载发布签名 `OpenTJ-0.5.0-android.apk`，对比 `.apk.sha256` 与 `release-certificate.sha256`。
2. 直接覆盖安装即可保留旧版已保存账号；首次连接前允许系统 VPN 授权及可选通知权限。
3. 断线重连期间会临时释放隧道接口，不提供系统级 Always-on / Lockdown / Kill Switch。实机与模拟器验收情况详见 [Android 指南](docs/ANDROID.md)。
