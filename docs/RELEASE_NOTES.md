Open TJ 0.5.0（macOS & Android）采用 **MyGo + Go 共享核心 + React 19 + Apple Native Liquid Glass UI** 全新统一架构。

## 本版本要点

- 桌面与移动端共用同一套 Go 网关协议核心与 React + Liquid Glass 界面，随系统自动切换浅色/深色通透模式。
- macOS 采用 Apple `insetGrouped` 分组层次（`#f5f5f7` / `#1c1c1e`）与原生左边栏（默认 `820 × 580`，支持 `⌘1`–`⌘4`、`⌘L` 与菜单栏快捷玻璃面板），单胶囊 `GlassButton` 主操作、窄窗口紧凑底栏与菜单栏面板风格一致。
- 优化系统钥匙串拒绝访问（`OSStatus -128` 等）提示文案，断连时收起多余空图并保留上一次流量累计摘要，账号与设置对齐 macOS 系统设置行距与 `0.5px` Retina 分隔线。
- 重构 `utun` 适配为纯 Go Darwin 实现并**从 0.5.0 起结束 Windows 支持**（移除 Windows 代码及 Wintun/WireGuard TUN 依赖）。
- 修复启动自动连接读取保存凭据、异常退避后网络恢复确认等核心问题。
- 延续 `local.motionvpn.prototype` 与原有钥匙串服务名（macOS 14+ Universal），Android 保持 `dev.opentj`、`versionCode = 500` 并支持 `0.2.1` 账号安全迁移。

## 安装与校验

### macOS（Universal，支持 Apple Silicon 与 Intel）
下载 `OpenTJ-0.5.0-macos-universal.dmg` 或 `OpenTJ-0.5.0-macos-universal.zip`，将 **Open TJ.app** 拖入「应用程序」。`.sha256` 文件用于核对下载完整性。如未公证构建首次运行被 Gatekeeper 拦截，可至「系统设置 → 隐私与安全性」选择「仍要打开」。

### Android（8.0 / API 26+）
下载 `OpenTJ-0.5.0-android.apk`（或测试构建 `OpenTJ-0.5.0-android-unsigned.apk`）与对应 `.sha256` 校验文件安装，首次连接需允许系统 VPN 授权。
