# Open TJ 0.5.0 全面重构计划

## 一、重构目标

将 Open TJ 重构为一个仅支持 **macOS 和 Android** 的跨平台校园 VPN 客户端，采用 **MyGo + Go + React + Liquid Glass UI** 的统一技术架构。

两个平台共用一套界面、一套 VPN 协议、一套状态管理和一套业务逻辑，仅保留必要的系统原生适配代码。

当前 Android 客户端实际使用 Kotlin 和 Jetpack Compose，重构后将移除现有独立 Android UI 和重复的 Kotlin 协议实现。

### 最终技术选型

| 技术领域 | 采用方案 |
|---|---|
| 应用框架 | MyGo `v1.0.0-beta.13` |
| 核心语言 | Go 1.27.3+ |
| 前端框架 | React 19 + TypeScript |
| 构建工具 | Vite + pnpm |
| 样式系统 | Tailwind CSS 4 |
| 组件库 | 指定的 Liquid Glass UI |
| 前后端通信 | MyGo Bindings + Events |
| macOS 渲染 | WKWebView |
| Android 渲染 | Android System WebView |
| macOS 网络 | utun + 管理员 Helper |
| Android 网络 | VpnService + MyGo 原生模块 |
| 版本管理 | 统一版本号，独立发布 |
| 最低系统版本 | macOS 14、Android 8.0 |

MyGo 当前已支持 Android 原生模块、WebView、Go 服务复用以及 APK/AAB 构建。指定的 Liquid Glass UI 使用 React、Tailwind CSS 和 WebGL2，采用 MyGo 本地 Web 前端可以直接集成该组件库。([github.com](https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.13))

## 二、目标项目架构

```mermaid
flowchart TB
    subgraph UI["共享界面层 · React + Liquid Glass"]
        Overview["概览"]
        Account["账号"]
        Logs["日志"]
        Settings["设置"]
        Components["统一玻璃组件系统"]
        Components --> Overview
        Components --> Account
        Components --> Logs
        Components --> Settings
    end

    subgraph MyGo["MyGo 跨平台应用框架"]
        Binding["类型化 Bindings"]
        Events["实时 Events"]
        Lifecycle["应用生命周期"]
    end

    subgraph Core["共享业务核心 · Go"]
        State["连接状态管理"]
        Auth["认证与协议"]
        Tunnel["隧道与流量转发"]
        Retry["自动重连"]
        Probe["连通性诊断"]
        Storage["设置与凭据接口"]
    end

    UI <--> MyGo
    MyGo <--> Core

    subgraph Mac["macOS 原生适配"]
        UTUN["utun / Helper"]
        Keychain["Keychain"]
        Tray["菜单栏 / 登录启动"]
    end

    subgraph Android["Android 原生适配"]
        VPN["VpnService"]
        Keystore["Keystore"]
        Notification["前台服务 / 系统通知"]
    end

    Core <--> Mac
    Core <--> Android
```

### 重构后的目录

```text
open_tj/
├── main.go
├── go.mod
├── go.sum
├── mygo.config.ts
├── VERSION
├── Makefile
│
├── frontend/
│   ├── package.json
│   ├── vite.config.ts
│   └── src/
│       ├── components/
│       │   ├── liquid-glass/    官方组件源码
│       │   ├── layout/          自适应布局
│       │   └── vpn/             VPN 业务组件
│       ├── pages/
│       │   ├── Overview.tsx
│       │   ├── Account.tsx
│       │   ├── Logs.tsx
│       │   └── Settings.tsx
│       ├── hooks/
│       ├── services/
│       ├── bindings/
│       ├── styles/
│       └── App.tsx
│
├── internal/
│   ├── app/                     应用服务与状态管理
│   ├── protocol/                共享网关协议
│   ├── vpn/                     会话与重连
│   ├── tunnel/                  双向数据转发
│   ├── diagnostics/             网络诊断
│   ├── platform/
│   │   ├── darwin/              macOS 原生适配
│   │   └── android/             Android 原生适配
│   ├── credentials/
│   ├── settings/
│   └── logging/
│
├── native/
│   └── android/                 MyGo Kotlin 原生插件
├── assets/
├── testdata/
├── scripts/
├── docs/
├── licenses/
└── .github/workflows/
```

代码共享目标为 UI 页面和业务逻辑完全共用，整体应用自有代码共享率以 90% 以上为工程目标。

## 三、彻底移除 Windows

### 3.1 删除 Windows 专属实现

完整移除以下内容。

- Windows 网络配置、路由、DNS、代理和 IPv6 处理代码。
- Windows UAC 管理员 Helper。
- PowerShell 调用与输出解析。
- Wintun DLL、嵌入资源及释放逻辑。
- Windows 专属测试、构建标签和兼容分支。
- Windows 图标、安装包、资源目录及专属许可证。
- Windows 快捷键、平台提示和界面降级代码。

重新整理 macOS 的 utun 设备适配，使用 Darwin 专属实现及 `x/sys/unix`，清理当前由 WireGuard TUN 包引入的 Wintun 依赖。保留第三方框架自身因跨平台支持而需要的内部依赖。

### 3.2 清理工程与发布配置

- 删除 Windows 构建矩阵、交叉编译检查和打包任务。
- 清理 Makefile、Shell 脚本、`.gitignore` 和 MyGo 配置。
- 删除 Windows 使用手册，更新 README、架构文档、发布说明及第三方依赖清单。
- 保留历史版本记录，并注明从 `0.5.0` 起结束 Windows 支持。

完成后，项目自身维护的构建目标仅包含 macOS 和 Android。

## 四、统一 VPN 业务核心

### 4.1 合并协议实现

以现有 Go 客户端为基础，将 Android Kotlin 实现中更完善的行为迁移到共享 Go 模块。

| 功能 | 重构方案 |
|---|---|
| HTTPS 登录 | 统一 Go 实现 |
| TLS 证书与主机名验证 | 统一 Go 实现 |
| 网关配置解析 | 统一 Go 实现 |
| LDAP 认证方式 | 共用账号模型 |
| IPv4 数据转发 | 统一 Go 数据泵 |
| 心跳保活 | 统一 Go 实现 |
| 流量统计 | 共用采样与累计逻辑 |
| 自动重连 | 共用重试策略 |
| 网络诊断 | 共用 DNS、TCP、TLS 探针 |
| 错误分类 | 共用中文错误信息 |
| 日志 | 共用结构化日志模型 |

保留已有共享协议测试样例，补充配置解析、网关终止、异常响应及重连测试。

### 4.2 平台抽象

定义共享接口，隔离系统差异。

| 接口 | 职责 |
|---|---|
| `TunnelDevice` | 读取、写入和关闭隧道数据包 |
| `TunnelProvider` | 系统授权、建立隧道、释放资源 |
| `NetworkProvider` | 底层网络选择、DNS 解析、网关连接 |
| `CredentialStore` | 凭据读取、保存和删除 |
| `Lifecycle` | 睡眠、唤醒、后台运行、网络切换 |
| `Notifier` | 系统通知与连接状态反馈 |

### 4.3 macOS 原生适配

保留并整理现有 macOS 成熟能力。

- 管理员授权和独立 Helper 进程。
- Unix Socket 通信与令牌握手。
- utun 创建及网络配置。
- DNS、路由、代理、IPv6 快照和恢复。
- 菜单栏快捷面板、关闭窗口后台运行。
- 开机自启、睡眠唤醒和系统通知。
- 退出应用前等待网络恢复。

### 4.4 Android 原生适配

采用 MyGo Kotlin 原生模块接入现有 Android 系统能力，移除 Compose UI 和独立 Kotlin 协议模块。MyGo 官方提供了 Kotlin 原生插件及其构建集成能力。([mygo.run](https://mygo.run/docs/mobile/plugins))

Kotlin 层只承担系统相关职责。

- `VpnService.prepare()` 授权。
- 创建和释放 Android VPN 接口。
- 前台服务与常驻通知。
- VPN 撤销授权与通知栏断开。
- Wi-Fi、移动网络切换监听。
- Android Keystore。
- 底层网络选择及网关套接字绑定。

Android VPN 文件描述符通过原生模块交给 Go，明确文件描述符所有权，由 Go 直接处理数据包。VPN 数据流独立于 WebView 和前端生命周期，前端重新载入时通过状态快照恢复界面。

### 4.5 同步修复已发现的问题

- 修复桌面端 `defer` 导致网络恢复结果丢失的问题。
- 修复启动自动连接与钥匙串延迟读取的冲突。
- 统一 Android 和 macOS 对网关主动终止会话的处理。
- 正常断线按 `2、4、8、16、30` 秒退避重试。
- 网络切换时取消旧会话并等待资源释放。
- 凭据错误、证书验证失败、协议不兼容及网关主动终止时停止自动重试。
- 两端连接成功后均自动检测一次校园站点。
- 断开和重连时取消旧诊断任务，防止过期结果回写。

## 五、Apple Liquid Glass 界面重构

### 5.1 视觉设计

采用已确认的 **浅色通透、跟随系统深色模式** 方案。

整体视觉参考 Apple 系统设置、控制中心、iOS 浮动标签栏以及 macOS 原生工具窗口。

| 设计元素 | 规范 |
|---|---|
| 浅色背景 | 银白、浅灰、柔和蓝色渐变 |
| 深色背景 | 深石墨灰、低亮度蓝色渐变 |
| 品牌强调色 | 同济蓝，亮色模式以 `#007AFF` 为基础 |
| 连接成功 | Apple Green `#34C759` |
| 警告状态 | Apple Orange `#FF9500` |
| 错误状态 | Apple Red `#FF3B30` |
| 字体 | 系统字体，优先使用 Apple 系统字体与苹方 |
| 图标 | 统一圆角线性图标 |
| 卡片圆角 | 20–28px |
| 按钮 | 胶囊形与圆形玻璃按钮 |
| 动效 | 弹性过渡、玻璃折射、按压反馈 |
| 触控区域 | 最小 44 × 44 CSS px |

### 5.2 直接集成指定组件库

通过 Liquid Glass UI 官方组件注册表将组件源码引入项目，锁定依赖版本，保留 MIT 许可和第三方声明。组件库提供 WebGL2 玻璃效果，以及基于 UI SDK 的键盘、焦点和无障碍交互。([liquidglass.onemorethink.dev](https://liquidglass.onemorethink.dev/docs/installation))

| 应用组件 | Liquid Glass 组件 |
|---|---|
| 连接、断开、重试 | Button / Action Button |
| 主导航栏 | Tabs |
| 连接状态 | Badge |
| 信息面板 | Card |
| 认证方式选择 | Select |
| 更多操作 | Dropdown Menu |
| 账号密码 | Input |
| 记住密码 | Switch |
| 自动连接 | Switch |
| 日志搜索 | Search |
| 日志级别 | Button Group |
| 详细信息 | Accordion |
| 确认操作 | Dialog |
| 操作提示 | Toast |
| 快捷操作面板 | Popover / Menu |
| 加载状态 | Sweep |

连接状态环、实时速率曲线等业务专属组件基于同一套玻璃材质、颜色和动效规范实现。

系统授权窗口、Android 常驻通知等由操作系统控制的界面继续使用平台原生能力。

### 5.3 macOS 布局

默认窗口采用约 `880 × 640`，允许缩放，宽度达到 `720px` 时使用侧栏布局。

```text
╭─────────────────────────────────────────────────────╮
│  🔴 🟡 🟢                                            │
│                                                     │
│  Open TJ        概览                                 │
│                                                     │
│  ╭────────╮    ╭─────────────────────────────────╮   │
│  │  概览   │    │                                 │   │
│  ╰────────╯    │          ◯  已连接               │   │
│                │            01:32:18             │   │
│     账号       │                                 │   │
│                │          [ 断开连接 ]            │   │
│     日志       ╰─────────────────────────────────╯   │
│                                                     │
│     设置       ╭───────────────╮ ╭───────────────╮   │
│                │ ↓ 下载        │ │ ↑ 上传        │   │
│                │ 12.8 MB/s     │ │ 2.4 MB/s      │   │
│                │  ╱╲__╱╲___    │ │  __╱╲__╱╲     │   │
│                ╰───────────────╯ ╰───────────────╯   │
│                                                     │
│                ╭─────────────────────────────────╮   │
│  ● 已连接      │ 校园网络检测              4/4   │   │
│                ╰─────────────────────────────────╯   │
╰─────────────────────────────────────────────────────╯
```

- 半透明玻璃侧栏和悬浮选中态。
- 统一标题栏与内容背景。
- 原生窗口控制按钮和拖动区域。
- 支持 `⌘1` 至 `⌘4` 快捷切换。
- 菜单栏快捷面板采用同一套玻璃视觉。
- 窄窗口自动切换为紧凑布局。

### 5.4 Android 布局

采用单栏滚动、浮动玻璃底部导航，适配系统安全区域、手势导航和软键盘。

```text
╭────────────────────────────╮
│                            │
│  Open TJ                ⋯  │
│                            │
│  ╭──────────────────────╮  │
│  │                      │  │
│  │          ◯           │  │
│  │                      │  │
│  │        已连接         │  │
│  │       01:32:18       │  │
│  │                      │  │
│  │     [ 断开连接 ]      │  │
│  ╰──────────────────────╯  │
│                            │
│  ╭──────────╮╭──────────╮  │
│  │ ↓ 下载   ││ ↑ 上传   │  │
│  │ 12.8MB/s ││ 2.4MB/s  │  │
│  │ ╱╲__╱╲   ││ __╱╲__   │  │
│  ╰──────────╯╰──────────╯  │
│                            │
│  ╭──────────────────────╮  │
│  │ 校园网络检测     4/4  │  │
│  ╰──────────────────────╯  │
│                            │
│  ╭──────────────────────╮  │
│  │ 概览  账号  日志  设置 │  │
│  ╰──────────────────────╯  │
╰────────────────────────────╯
```

上述布局中的数值仅用于说明界面结构。正式界面展示真实的连接状态、速率和检测结果。

### 5.5 页面功能

**概览**

- 大尺寸玻璃连接按钮和动态状态环。
- 连接时长、实时上传下载速率。
- 最近 60 秒流量趋势与累计流量。
- 校园网关、软件镜像站、统一身份认证、同济主页检测。
- 手动刷新检测结果。
- 网络异常与恢复结果提示。

**账号**

- 用户名、密码、密码显示切换。
- LDAP3、LDAP2、LDAP、本地数据库认证方式。
- 记住密码与凭据读取状态。
- 连接期间锁定账号编辑。
- 首次启动自动进入账号页面。

**日志**

- 实时日志、级别筛选、全文搜索。
- 自动跟随、展开详情、复制、清空。
- 虚拟滚动列表。
- 统一敏感信息脱敏。
- macOS 保留本地轮转日志，Android 默认使用内存日志。

**设置**

- 跟随系统外观。
- 启动时自动连接。
- 连接成功通知。
- macOS 开机自启。
- 应用版本、网关、开源许可证。
- Android VPN 授权和通知权限状态。

### 5.6 性能与兼容性

- 所有前端资源本地打包，支持离线启动。
- WebGL2 可用时启用完整玻璃折射效果。
- WebGL2 不可用或上下文丢失时，自动采用 CSS 模糊、半透明背景和高光边框。
- 为旧版 Android WebView 提供兼容样式及构建降级。
- 页面隐藏和应用进入后台时暂停视觉动画。
- 流量数据每秒更新一次，仅刷新相关组件。
- 支持减少动态效果、增强对比度、键盘导航和屏幕阅读器。

## 六、前后端接口与数据管理

### 6.1 MyGo 服务接口

由 Go 持有权威连接状态，React 负责显示和用户输入。

| 方法 | 功能 |
|---|---|
| `GetSnapshot()` | 获取应用完整状态 |
| `Connect(request)` | 发起连接 |
| `Disconnect()` | 断开并释放资源 |
| `UpdatePreferences(request)` | 保存偏好 |
| `ForgetCredentials()` | 删除已保存凭据 |
| `RefreshDiagnostics()` | 重新检测网络 |
| `GetLogs(query)` | 查询日志 |
| `ClearLogs()` | 清空日志 |
| `GetCapabilities()` | 返回当前平台可用能力 |

实时状态通过 MyGo Events 推送。

```text
vpn:state
vpn:traffic
vpn:diagnostics
vpn:log
app:preferences
app:capabilities
```

事件携带会话标识和递增序号，处理断线重连、页面重载及异步结果乱序。

### 6.2 连接状态机

```mermaid
stateDiagram-v2
    [*] --> Idle
    Idle --> Authorizing
    Authorizing --> Connecting
    Authorizing --> Idle
    Connecting --> Connected
    Connecting --> Failed
    Connected --> Disconnecting
    Connected --> Reconnecting
    Connected --> Suspended
    Suspended --> Reconnecting
    Reconnecting --> Connecting
    Reconnecting --> Failed
    Disconnecting --> Idle
    Disconnecting --> RecoveryRequired
    Failed --> Connecting
    RecoveryRequired --> Idle
```

所有重连路径均须完成上一会话的资源释放和相应平台的恢复确认。

### 6.3 数据兼容

- 保留 macOS Bundle ID `local.motionvpn.prototype`。
- 保留现有 macOS Keychain service 和偏好文件迁移能力。
- 保留 Android package ID `dev.opentj`。
- 保留 Android 原有签名体系和 Keystore 凭据读取兼容性。
- 兼容 Android 旧版 SharedPreferences 账号信息，迁移验证成功后再清理旧数据。
- 密码由原生凭据层持有，前端通过已保存凭据标识触发连接。
- 用户新输入的密码仅用于当次提交，禁止写入浏览器持久化存储、日志和状态快照。

## 七、构建与发布体系

首个统一版本定为 **0.5.0**，根目录 `VERSION` 作为唯一版本来源。

| 项目 | macOS | Android |
|---|---|---|
| 版本号 | 0.5.0 | 0.5.0 |
| 发布标签 | `v0.5.0` | `android-v0.5.0` |
| CPU 架构 | arm64、amd64 | arm64-v8a、armeabi-v7a、x86_64、x86 |
| 发布产物 | Universal ZIP、DMG | 签名 APK、AAB |
| 签名 | 延续现有 macOS 签名配置 | 延续现有 Android 固定密钥 |
| 自动发布 | 独立工作流 | 独立工作流 |

Android `versionCode` 延续现有计算公式，`0.5.0` 对应 `500`，确保支持从原有 `0.2.1` 覆盖升级。

统一开发命令。

```bash
make setup          # 检查并准备开发环境
make dev            # macOS 开发运行
make dev-android    # Android 开发运行

make test           # 共享 Go 核心及前端测试
make android-test   # Android 原生适配与集成测试

make build          # macOS 本机构建
make package        # macOS Universal 打包
make android        # Android 调试构建
make android-release
make build-all      # macOS + Android
```

GitHub Actions 分为共享测试、macOS 构建、Android 构建三个工作流。共享业务或前端变更触发两端验证，发布标签分别触发对应平台发布。

## 八、实施阶段

| 阶段 | 工作内容 | 完成标准 |
|---|---|---|
| 1 | 清理 Windows 代码与构建配置 | macOS 原有测试通过，Windows 应用代码和资源移除 |
| 2 | 升级 MyGo，建立统一工程 | 同一项目在 Mac 和 Android 启动本地 React 页面 |
| 3 | 验证 Android 原生模块 | VPN 授权、前台服务、文件描述符交接、后台运行验证通过 |
| 4 | 抽取共享 Go 核心 | 两端复用认证、协议、转发、重连和诊断 |
| 5 | 集成 Liquid Glass | 官方组件在两个平台完成实际渲染和交互验证 |
| 6 | 重构四个业务页面 | 自适应布局、深浅模式、操作与数据绑定完成 |
| 7 | 迁移凭据与设置 | 旧版本覆盖升级后可读取已有账号和偏好 |
| 8 | 删除旧版实现 | 移除旧 MyGo 原生视图、Compose UI 和 Kotlin 重复协议 |
| 9 | 重构 CI/CD | 统一版本管理、双平台独立构建与签名验证 |
| 10 | 回归与验收 | 编译、测试、界面检查和真实设备验收完成 |

先完成 MyGo Android 原生模块和玻璃组件的可行性验证，再移除旧 Android 实现，确保迁移过程中始终有可对照的运行基线。

## 九、测试与验收标准

### 核心功能

- [x] 两端使用同一个 Go VPN 协议模块。（`internal/{protocol,vpn,tunnel,diagnostics,app}` 共用，`go test -race` 通过）
- [x] 两端使用同一套 React 页面及 Liquid Glass 组件。（`frontend/` 单一代码库在 Vite 构建、Vitest 与 `ego-browser` 下通过）
- [x] 正确账号登录成功，错误凭据停止重复提交。（共享 Go `protocol`/`vpn` 单测与状态机测试通过；真实账号实网验收见末项）
- [x] 正常断开后网络恢复状态正确。（`internal/vpn/supervisor.go` 显式确认后返回，`internal/vpn` 与 `internal/app` 单测通过）
- [x] 网络异常后正常重连。（`2/4/8/16/30s` 退避及网络切换测试通过）
- [x] 网关主动终止后停止重连。（`GatewayClosedError` reason 1/8 单测通过）
- [x] 启动自动连接能够读取保存的凭据。（`TestColdStartAutoConnectLoadsCredentialsLazily` 与 `TestApplyMigratedPreferencesSavesAndBroadcasts` 通过）
- [x] 两端连接成功后均自动检测校园站点。（共享 `diagnostics` 探针与取消过期诊断单测通过）
- [x] 重复点击、取消连接、退出应用均正确释放资源。（并发保护、断开等待与 `RequestQuit` 单测通过）

### 界面与性能

- [x] macOS 宽窗、窄窗布局正常。（`880×640` 宽窗、`390×844` 窄窗与 `320×380` 托盘视图经 `ego-browser` 实测渲染零溢出）
- [x] Android 小屏、大屏及横竖屏布局正常。（`390×844` 窄屏底栏与宽屏自适应布局经 `ego-browser` 与 Vitest 核验；真机横竖屏待实机补充）
- [x] 浅色与深色模式自动切换。（`useTheme` + `浅色`/`深色`/`跟随系统` 经 `ego-browser` 实际切换并截图核验）
- [x] 玻璃折射、下拉菜单、开关、按钮和弹窗交互正常。（WebGL2 折射、ActionButton 液滴、Switch、Accordion、移动端 `⋯` 菜单经 `ego-browser` 实测通过，0 控制台错误）
- [x] WebGL2 降级模式可操作。（`data-webgl2="off"` CSS 降级样式经 Vitest 与 `ego-browser` 核验）
- [x] 后台暂停动画，VPN 会话持续运行。（`.paused-animations` 与 Android `VpnService` 前台保活桥接代码及单测通过）
- [ ] 长时间运行无持续性内存增长。（需在实机持续连接场景下长时采样观测）

### 平台与发布

- [x] macOS Apple Silicon、Intel 构建通过。（`darwin/arm64`、`darwin/amd64` 与 `darwin/universal` `.app`/`.zip`/`.dmg`、`lipo`、`codesign` 与 SHA-256 校验通过）
- [ ] Android API 26、36 模拟器安装及冷启动通过。（已验证 release APK 具备 `minSdk=26`、`targetSdk=36`、`versionCode=500`、16 KB `zipalign` 与非 debuggable 清单；本机未装模拟器系统镜像，由 CI `smoke` 任务或真机验收）
- [ ] Android Wi-Fi 与移动网络切换正常。（Kotlin `NetworkCallback`、Go 会话重建与 `internal/platform/android` 单测通过；需真机实网切换验收）
- [ ] Android 通知栏断开、系统撤销授权正常。（Kotlin 事件分发与 Go `OnDisconnectRequested`/`OnRevoked` 桥接单测通过；需真机/模拟器交互验收）
- [ ] Android 锁屏后台持续连接至少 30 分钟。（需真实 Android 设备熄屏长连验收）
- [ ] macOS 睡眠唤醒、退出恢复网络通过。（`Power.OnSuspend`/`OnResume` 与 `RequestQuit` 逻辑及单测通过；需真实 macOS 休眠唤醒实机验收）
- [ ] 两端旧版本覆盖升级保留账号与设置。（macOS `LegacyDefaults`/`LegacyKeychain` 与 Android `SharedPreferences`+Keystore 延迟迁移单测通过；需真实 `0.2.1` 环境覆盖安装实测）
- [x] 项目自身的 Windows 实现、资源和发布目标全部移除。（`apps/`、`docs/WINDOWS.md`、Windows 许可证及脚本/工作流均已清除，经 `rg` 核验）
- [x] Go 竞态检测、静态检查、前端类型检查及回归测试通过。（`go test -count=1 -race ./...`、`make test`、`make android-test`、Darwin/Android NDK `go vet`、`tsc --noEmit`、Vite build 与 Vitest 全部通过）
- [ ] 使用真实校园账号完成两端连接、校园资源访问、DNS、IPv4 出口及断开恢复验收。（需在真实同济校园账号与实网环境下现场验收）

## 十、已确认的实施决策

| 决策 | 最终选择 |
|---|---|
| Windows | 完全移除客户端及维护工作 |
| 跨平台框架 | MyGo |
| 组件库 | 直接使用指定 Liquid Glass UI |
| 界面技术 | React 19 + TypeScript + Tailwind CSS 4 |
| 页面布局 | Mac 宽窗侧栏，手机与窄窗浮动底栏 |
| 视觉方向 | 浅色通透、同济蓝、跟随系统深色模式 |
| 业务语言 | 共享 Go 核心 |
| Android 原生部分 | 仅保留系统 VPN 与平台能力适配 |
| 网络诊断 | 两端连接成功后自动检测 |
| 版本管理 | 统一版本、独立发布 |
| 首个重构版本 | 0.5.0 |

当前本机已经具备 Go 开发环境，实施阶段还需准备 Android SDK、NDK 和完整的前端工具链。MyGo 移动端将固定使用已核对的 Beta 版本，优先通过原生 VPN 服务生命周期和 WebGL2 渲染验证控制迁移风险。
