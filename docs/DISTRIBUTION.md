# 分发指南

自 `0.5.0` 起，Open TJ 使用**根目录统一版本号 `VERSION`**，仅维护 **macOS Universal** 与 **Android（arm64-v8a / armeabi-v7a / x86_64）** 两个平台，Windows 与 Linux 构建及分发已正式停用。

## macOS 本地验证包

在项目根目录执行：

```sh
make test
make package
# 可选单架构：ARCHS=arm64 make package
```

`make package` 通过 `go tool mygo build -platform darwin/universal` 生成双架构 `Open TJ.app` 与 `.dmg`，并在 `dist/macos/` 输出 `OpenTJ-<VERSION>-macos-universal.zip`、`OpenTJ-<VERSION>-macos-universal.dmg` 及对应 `.sha256` 校验文件。默认采用 ad-hoc 签名，正式向互联网分发应进行 Developer ID 签名与 Apple 公证。

## macOS 正式分发

1. 在发布机钥匙串准备 `Developer ID Application` 证书，并使用 `xcrun notarytool store-credentials` 配置钥匙串 profile（例如 `open-tj-notary`）。
2. 更新根目录 `VERSION` 与 `CHANGELOG.md` / `docs/RELEASE_NOTES.md`。
3. 执行签名公证流程：

```sh
export SIGN_IDENTITY="Developer ID Application: Your Name (TEAMID)"
export NOTARY_PROFILE="open-tj-notary"
make release
```

`make release` 会运行全部测试、构建 Universal `.app`/`.dmg`、提交 Apple Notary Service 公证、`stapler staple` 装订票据、`spctl` Gatekeeper 校验，并重新生成最终 ZIP/DMG 与 `.sha256`。

## Android 本地构建与发布签名

公开签名证书指纹维护在根目录 [`release-certificate.sha256`](../release-certificate.sha256)。发布版本号须满足 `major.minor.patch`（`minor`/`patch` < 100），Android `versionCode` 由 `major * 10000 + minor * 100 + patch` 计算（`0.5.0` 为 `500`）。

```sh
make android-test     # NDK cgo vet + 共享 Go 单测
make android          # 调试签名 APK -> dist/android/debug/
make android-release  # 未签名正式 APK + AAB -> dist/android/unsigned/
```

使用固定发布密钥签名（环境变量提供 `ANDROID_KEYSTORE_FILE`、`ANDROID_KEYSTORE_PASSWORD`、`ANDROID_KEY_ALIAS`、`ANDROID_KEY_PASSWORD`）：

```sh
make android-sign     # 输出 dist/android/release/OpenTJ-<VERSION>-android.apk/.aab + 校验文件
```

`scripts/android-sign.sh` 会拒绝 debuggable APK、强制 `zipalign -P 16`、启用 APK v2/v3 签名并校验证书指纹与 `release-certificate.sha256` 一致。

## GitHub Actions 工作流

仓库 `.github/workflows/` 包含三个独立工作流：

1. **`test.yml`**：在 push/PR 运行共享 Go `-race` 测试、Darwin 双架构 vet、TypeScript/Vite/Vitest 前端测试以及 Android NDK `cgo` vet。
2. **`macos.yml`**：构建 Universal macOS `.zip`/`.dmg` 并上传 artifact；推送与 `VERSION` 一致的 `v<VERSION>` 标签时创建 macOS GitHub Release。
3. **`android.yml`**：运行 `make android-test` 与 `make android-release`；推送 `android-v<VERSION>` 标签（或手动触发 `main`）时使用 Secrets（`ANDROID_KEYSTORE_BASE64`、`ANDROID_KEYSTORE_PASSWORD`、`ANDROID_KEY_ALIAS`、`ANDROID_KEY_PASSWORD`）完成签名、在 Android API 26 与 API 36 模拟器执行安装冷启动/覆盖安装验证，并在 `android-v<VERSION>` 标签下发布公开预发布版本。
