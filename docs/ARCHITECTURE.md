# 架构

## 总览

自 `0.5.0` 起，Open TJ 从「桌面 Go 原生 UI + Android 独立 Kotlin 实现」演进为 **MyGo + 共享 Go 业务核心 + 共享 React/Liquid Glass 界面** 的双端统一架构（支持 macOS 14+ 与 Android 8.0+；Windows 支持已于 `0.5.0` 移除）：

```text
frontend/                    React 19 + TypeScript + Tailwind CSS 4 + Liquid Glass UI
main.go + platform_*.go      MyGo 应用入口、类型化 Bindings/Events 桥与平台生命周期
internal/                    跨平台共享 Go 核心与系统原生适配器
native/android/              MyGo Kotlin 原生模块（VpnService / Keystore / 网络回调）
testdata/vpn-protocol.json   协议回归向量样例
```

前端页面与业务逻辑超过 90% 由两平台共享，操作系统差异全部收敛在 `internal/platform/{darwin,android}` 与 `native/android/`。

## 分层职责

| 模块 | 职责 |
|---|---|
| `frontend/src/` | `Overview`、`Account`、`Logs`、`Settings`、`TrayView`、`AppShell` 与 `Liquid Glass UI`；状态完全由 Go 下发快照和单调事件流驱动 |
| `internal/app` | `Service` 与纯 JSON `Bindings`；管理 `seq` / `sessionId` 事件序列、内存日志、诊断生命周期与懒加载凭据 |
| `internal/protocol` | 同济校园 VPN HTTPS 登录、TLS 证书与主机名校验、网关配置解析与 ATP 心跳/控制帧编解码 |
| `internal/vpn` | `Supervisor` 统一连接状态机、`2/4/8/16/30s` 退避重试、网关主动终止（reason 1/8）停连与明确网络恢复确认 |
| `internal/tunnel` | 基于 `TunnelDevice` 的 IPv4 数据转发、IPv6 首包安全丢弃、1 秒采样流量统计 |
| `internal/diagnostics` | 并发探测同济网关、软件镜像站、统一认证与主页（DNS / TCP / TLS / 首字节耗时与中文建议） |
| `internal/platform/darwin` | 纯 Go `x/sys/unix` `utun`、独立 `--helper` 特权进程（Unix socket + 随机令牌 + AppleScript）、路由/DNS/代理/IPv6 快照与回滚、菜单栏 |
| `internal/platform/android` | `FDDevice` 文件描述符桥、底层物理网络选择、`protect`/`bindSocket`、`SharedPreferences` 账号迁移 |
| `native/android` | `OpenTjVpnPlugin` 与 `OpenTjVpnService`（前景服务 `systemExempted`、`VpnService.Builder`、网络变更广播、通知断开） |

依赖方向单向：`main → app → vpn → (protocol, tunnel, diagnostics, platform)`。

## 关键行为与修复

1. **统一断线与恢复确认**：桌面端不再因 `defer` 丢失 `RestoreReport` 确认结果，`Supervisor` 在关闭隧道前显式确认宿主网络回滚完成后再汇报 `idle` 或 `recovery_required`。
2. **冷启动凭据懒加载**：`Service` 构造时不触发系统钥匙串弹窗，`MaybeAutoConnect()` 通过 `UseSavedPassword: true` 延迟读取凭据。
3. **Android 数据面零拷贝移交**：`OpenTjVpnService.establishTunnel` 创建非阻塞 TUN 后将 FD 所有权完全 `detachFd()` 移交 Go `FDDevice`，前端 WebView 休眠或重建不影响后台隧道。
4. **旧版本无缝覆盖升级**：
   - macOS 保留 `local.motionvpn.prototype` 与 `local.motionvpn.prototype.credentials` Keychain 服务。
   - Android 保留 `dev.opentj`、`dev.opentj.MainActivity` 启动器别名及 `versionCode = 500`；在 `WhenReady` 后异步将 `0.2.1` `SharedPreferences("account")` 与 Keystore 凭据迁移至 `mygo.Secrets` 并持久化 `preferences.json`，确认成功后再清理旧条目。
5. **敏感信息保护**：前端输入密码仅通过单次 RPC 传给 Go，严禁写入 `localStorage`、`sessionStorage`、快照事件或诊断日志；日志与错误均先经过敏感字段脱敏。

## 测试边界

- `make test` 运行全量 `go test -race ./...`、`go vet`（含 Darwin 双架构交叉检查）、TypeScript 类型检查、Vite 生产构建及 Vitest 单元测试。
- `make android-test` 使用 Android NDK Clang 执行 `CGO_ENABLED=1 GOOS=android GOARCH=arm64 go vet ./...` 并复测 Android/Go 核心单测。
- 真实校园网络访问与管理员/VPN 系统授权依赖实机环境，见 [发布验收](RELEASE_CHECKLIST.md)。
