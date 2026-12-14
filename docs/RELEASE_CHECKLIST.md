# 发布验收

每次发布记录版本、commit、系统版本、CPU 架构和执行结果。未执行的项保持未勾选。

## macOS

- [ ] `make test` 通过，`make package` 成功，Universal 二进制（`arm64` / `x86_64`）与 `.zip`/`.dmg`/`.sha256` 有效。
- [ ] `mygo.config.ts` 标识 `local.motionvpn.prototype` 与根目录 `VERSION` 一致。
- [ ] 正式证书签名、公证、stapler 与 Gatekeeper 验证通过（如有发布证书）。
- [ ] Apple Silicon 与 Intel 真机；macOS 14 最低目标及当前系统冷启动、菜单栏与窗口交互验证。
- [ ] 正确/错误凭据、取消管理员授权、连接超时均有可理解反馈；冷启动自动连接可读取 Keychain。
- [ ] 同济四站诊断、DNS、IPv4 全局路径与主动断开/退出后路由/DNS/代理/IPv6 恢复核对。
- [ ] 睡眠/唤醒、网络切换、断网重连和长时间运行稳定性。
- [ ] 从旧版本升级保留账号、Keychain 凭据与偏好配置。
- [ ] 发布说明、`LICENSE`、`licenses/` 与 `THIRD_PARTY_NOTICES.md` 随包齐全。

## Android

- [ ] 根目录 `VERSION`、`android-v*` 标签与 `versionCode`（`0.5.0` → `500`）一致，`dev.opentj` 与 `dev.opentj.MainActivity` 保留。
- [ ] `make android-test`、CI 测试以及 `make android-release` APK（`arm64-v8a` / `armeabi-v7a` / `x86_64`，16 KB zipalign）和 AAB 构建通过。
- [ ] 固定发布签名与 `release-certificate.sha256` 匹配，APK/AAB `.sha256` 正确。
- [ ] 签名 APK 在 Android API 26 与 API 36 模拟器安装、冷启动与覆盖安装通过。
- [ ] 从正式 `0.2.1` 覆盖升级后旧版 `SharedPreferences` 与 Keystore 凭据安全迁移并保留设置。
- [ ] 真机连接同济真实账号验证登录、DNS、校园四站自动检测、IPv4 出口与 IPv6 阻断。
- [ ] 锁屏后台运行 30 分钟以上、通知栏断开、系统撤销授权及 Wi-Fi/移动网络切换验证。
