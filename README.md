# Open TJ

<img src="assets/logo.png" alt="Open TJ" width="128">

同济大学校园 VPN 跨平台客户端，支持 **macOS（14+）** 与 **Android（8.0+）**。

自 **0.5.0** 起采用统一架构：**MyGo + 共享 Go 业务核心 + React 19 + Tailwind CSS 4 + Liquid Glass UI**，两端共用同一套 VPN 协议、重连状态机、网络诊断与玻璃拟态界面，仅保留必要的系统原生适配（macOS `utun`/Helper/菜单栏 与 Android `VpnService`/前台通知）。Windows 支持已自 `0.5.0` 起正式结束。

## 下载与使用

| 平台 | 下载 | 系统要求 |
| --- | --- | --- |
| macOS | [下载 Universal ZIP / DMG](https://github.com/cuicui-huang/open_tj/releases/latest) | macOS 14 及以上，Apple Silicon / Intel |
| Android | [下载 APK](https://github.com/cuicui-huang/open_tj/releases/tag/android-v0.5.0) · [发布说明](docs/ANDROID_RELEASE_NOTES.md) | Android 8.0（API 26）及以上（arm64-v8a / armeabi-v7a / x86_64） |

**macOS：** 下载 `OpenTJ-*-macos-universal.dmg` 或 `.zip`，将 **Open TJ.app** 拖入「应用程序」，打开后输入同济校园账号并点击连接，按系统提示完成管理员授权。关闭主窗口后应用继续常驻菜单栏，使用菜单栏或桌面面板可查看实时速率并安全断开。未公证开发包如被 Gatekeeper 提示，可前往「系统设置 → 隐私与安全性」选择「仍要打开」。

**Android：** 下载固定密钥签名的发布 `.apk` 安装后输入同济校园账号并授予系统 VPN 权限即可连接（可选允许通知以便在通知栏查看状态与快速断开）。从 `0.2.1` 覆盖升级 `0.5.0` 时会自动迁移旧版账号与加密凭据，无需手动清除数据。详情见 [Android 指南](docs/ANDROID.md)。

## 项目目录

```text
main.go                     统一入口、嵌入式版本号、MyGo 生命周期与服务绑定
platform_darwin.go          macOS 菜单栏、单实例、睡眠/唤醒、开机自启与偏好迁移
platform_android.go         Android 后台保活与 0.2.1 凭据延迟迁移
mygo.config.ts              MyGo 统一构建、macOS DMG/签名与 Android Manifest/包配置
VERSION                     两端统一版本号（当前 0.5.0）
release-certificate.sha256  Android 发布签名证书 SHA-256 指纹
native/android/             MyGo Kotlin 原生 VPN 插件（VpnService / Keystore / 网络监听）
internal/
  app/                      状态快照、安全日志与 Bindings/Events 服务
  protocol/                 共享同济网关 HTTPS/TLS 认证、ATP 心跳与报文编解码
  vpn/                      统一连接状态机、指数退避重连与网络恢复确认
  tunnel/                   共享 TUN ↔ TLS 双向数据泵与流量统计
  diagnostics/              校园网关/镜像站/统一认证/同济主页并发探针
  platform/darwin|android/  macOS utun/Helper/网络恢复 与 Android FDDevice/保护绑定
  credentials/              系统 Keychain / Keystore 统一凭据接口
  settings/                 非密钥偏好 JSON 存储
  logging/                  结构化与 JSONL 轮转脱敏日志
frontend/                   React 19 + TypeScript + Tailwind CSS 4 + Liquid Glass UI
testdata/                   跨平台协议向量测试数据
scripts/                    测试、打包、签名与发布脚本
docs/                       架构、Android、分发与验收文档
licenses/                   第三方开源许可证
.github/workflows/          共享测试、macOS、Android 独立工作流
```

## 开发构建

前置依赖：Go 1.27.3+、Node 22+、pnpm；Android 构建额外需要 JDK 17 与 Android SDK（Platform 36、Build Tools 35.0.0、NDK 27.2.12479018）。MyGo 工具固定在 `go.mod` 中，无需全局安装。

```sh
make setup            # 检查环境、安装前端依赖并运行 mygo doctor
make dev              # 启动 macOS 热重载开发环境
make dev-android      # 启动 Android 调试开发环境
make test             # Go -race 竞态测试、跨平台 vet、TypeScript 检查、Vite 构建与 Vitest
make android-test     # Android NDK cgo vet 与共享核心测试
make package          # 生成 macOS Universal .app、.zip、.dmg 与 .sha256
make android          # 生成本地 debug APK
make android-release  # 生成未签名 release APK / AAB
make build-all        # 构建 macOS Universal + Android release
```

## 发行与标签

- 统一使用根目录 `VERSION`；macOS 发布使用 `v<VERSION>` 标签，Android 发布使用 `android-v<VERSION>` 标签。
- CI 配置与签名发布步骤见 [分发指南](docs/DISTRIBUTION.md) 与 [架构说明](docs/ARCHITECTURE.md)。

## 许可证

[MIT](LICENSE) · 第三方依赖声明见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)
