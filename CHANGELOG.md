# 变更记录

## 0.5.0

- **架构统一**：macOS（14+）与 Android（8.0+）正式合并为单一工程（**MyGo `v1.0.0-beta.13` + 共享 Go 业务核心 + React 19 + TypeScript + Tailwind CSS 4 + Liquid Glass UI**），移除独立 Jetpack Compose / Kotlin 协议实现与旧 MyGo 原生绘制视图。
- **结束 Windows 支持**：自 `0.5.0` 起彻底移除 Windows 客户端代码、Wintun DLL、UAC Helper、PowerShell 逻辑、`golang.zx2c4.com/wireguard` / `wintun` 依赖以及 Windows CI/发布产物；macOS `utun` 改为纯 Go `x/sys/unix` Darwin 实现。
- **Apple Native Liquid Glass 界面与自适应布局**：
  - macOS 默认 `820 × 580`（最小 `420 × 500`）采用 Apple `insetGrouped` 与左边栏（支持 `⌘1`–`⌘4`、`⌘L` 与菜单栏快捷玻璃面板）、单胶囊 `GlassButton` 主操作及 `0.5px` Retina 分隔线；窄窗口与 Android 切换为无 LOGO 紧凑顶栏菜单 + 安全区适配浮动玻璃底栏，WebGL2 不可用时自动降级为 CSS 毛玻璃效果，后台暂停动画节省功耗。
  - 新增统一 `Overview` / `Account` / `Logs` / `Settings` 页面，保留全部实时流量曲线（未连接收起并显示上次累计）、校园四站并发诊断、Console 风格虚拟滚动脱敏日志、友好钥匙串错误提示（如 `OSStatus -128`）、系统权限门控与开源许可查看器。
- **关键缺陷修复与跨端一致性**：
  - 修复桌面端 `defer` 覆盖 `RestoreReport` 确认返回值导致的网络恢复状态误报。
  - 修复冷启动 `MaybeAutoConnect()` 未触发钥匙串/凭据库懒加载导致自动连接失效的问题。
  - 两端统一共享网关主动终止会话（reason 1/8 停止重试）、认证/TLS/协议错误停连、常规断线 `2/4/8/16/30s` 退避重试、网络切换排空旧会话与连接成功后自动诊断（并在断开/重连时取消过期探针）。
- **构建与兼容性延续**：
  - 统一根目录 `VERSION`（`0.5.0`），macOS 延续 `local.motionvpn.prototype` 与 Keychain 迁移，Android 延续 `dev.opentj`、`dev.opentj.MainActivity`、`versionCode = 500` 及 `release-certificate.sha256` 签名校验，并在首次启动安全迁移 `0.2.1` 旧版账号与 Keystore 凭据。
  - GitHub Actions 拆分为共享测试（`test.yml`）、macOS 构建发布（`macos.yml`）和 Android 构建签名发布（`android.yml`）。

## 0.4.0（历史版本 — 末代含 Windows 版本）

- 新增 Windows 10/11 连接支持：Wintun 网卡、UAC 提权、路由/DNS/代理/IPv6
  设置与回滚，使用与 macOS 相同的网关协议与心跳。
- helper 通信按平台拆分：macOS 使用 Unix socket + osascript，Windows 使用
  本地回环 TCP + ShellExecute `runas`，两端都用随机令牌握手。
- Windows 包内置 `wintun.dll`（amd64/arm64），需要管理员权限；当前为未签名
  免安装 exe，SmartScreen 可能提示。
- Linux 继续提供界面预览，连接仍不可用。
- 网络层拆为 `network_darwin.go` / `network_windows.go` / `network_linux.go`，
  监督器不再直接调用 macOS 命令。

## 0.3.0

- macOS 客户端改用 Go + MyGo 原生 UI 重写，移除 SwiftUI 与 stdin/stdout JSON
  事件协议，后端与界面合并为单一 Go 程序。
- 拆分为 `client`、`vpn`、`app`、`settings`、`credentials`、`logging` 包，
  新增视图与状态机单元测试。
- 菜单栏面板改为 MyGo flyout，新增托盘速率标题；配置、凭据、日志路径保持兼容。
- 修复 `host_network_modified` 未记录，导致网关断线后不重试、网络恢复结果误报。
- 管理员授权与 utun 配置期间保持网关心跳，避免慢授权导致会话被回收。
- 网关主动终止会话时不再无限重连，并按原因码给出可操作的提示。
- CI 并行构建 macOS、Windows、Linux 的 arm64/amd64 六个产物并随 Release 发布；
  push 到 main 自动发布 `v<版本>-main.<sha>` 预发布，标签发布正式版本。
- Windows/Linux 版本目前仅用于界面预览，连接仍限 macOS。

## Android 0.2.1（预览版）

- 添加 Android 原生预览客户端，含系统 VPN 授权、后台通知、流量与日志界面。
- 将网关协议移植为独立 Kotlin 模块，加入 Go/Kotlin 共用协议样例与测试。
- 支持 Android Keystore 凭据加密、底层网络切换与分类自动重连。
- 修复部分厂商在 TUN 建立前拒绝 `protect` 导致的持续重连，并安全忽略 IPv6 首包。
- 添加 Android 测试、打包、CI 和真机验收文档。
- Android 使用独立版本文件和 `android-v*` 标签；GitHub Actions 自动构建、
  固定密钥签名并验证 Android 8/16 安装后发布可直接下载的 APK。
- 统一 Android 产物目录为 `dist/android`，提供公开签名指纹及 SHA-256 校验文件。

## 0.2.1

- 加入项目 Logo 与 macOS 应用图标。
- 简化 README，支持 GitHub Actions 双架构构建及标签自动发布。
- 修正 CI 架构验证命令。

## 0.2.0

- 将现有 SwiftUI + Go 客户端提取为独立项目。
- 提供统一测试、构建、Universal ZIP 打包与签名公证脚本。
- 清理历史代理依赖，补齐第三方许可证与发布文档。
- 保持现有凭据标识、网络行为、菜单栏和流量日志功能。
