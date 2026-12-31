# Carminium-MyGo

本项目 **Fork 自 [Sayuri-Genzaka/Project-Carminium](https://github.com/Sayuri-Genzaka/Project-Carminium)**，是 Project Carminium 音乐播放器的独立移植版，不是上游官方发行版。

这个版本用 Go 和 [MyGo](https://github.com/egoist/mygo) 实现桌面应用和界面，使用 Zig 构建原生音频插件。原项目的设计、资源和代码归原作者及贡献者所有。

## 本地运行

需要 Go 1.27.3 或更高版本、Git LFS，以及 MyGo 构建原生插件所需的 Zig 工具链。FFmpeg 和 FFprobe 通过 Git LFS 分发。

```sh
git lfs install
git clone https://github.com/wwiinnddyy/Carminium-MyGo.git
cd Carminium-MyGo
go tool mygo dev
```

如果克隆时跳过了 LFS 下载，请在仓库中运行 `git lfs pull`。运行 `go tool mygo build` 可将应用打包到 `build/`。

## 移动端（MyGo）

上游的 `mobile` 分支采用 Tauri；本仓库改用 MyGo 复用 Go 业务层、播放器状态机、曲库、歌词和 Material 组件。移动端 shell 使用 `github.com/egoist/mygo/ui/mobile`，提供底部导航、可拖拽 Sheet、移动端 Now Playing 页面和系统文件选择器。

需要 Android Studio + Android SDK/NDK/JDK，或 macOS 上的 Xcode。开发命令：

```sh
# Android 模拟器或已连接设备
go tool mygo devices
go tool mygo dev -platform android

# iOS 模拟器或已连接设备（macOS）
go tool mygo devices
go tool mygo dev -platform ios
```

当前移动端播放路径使用 MyGo 的移动音频输出和本地文件解码器；从系统文件选择器导入的音乐会复制到应用沙盒。网络音源、桌面托盘、Windows 独占音频和桌面歌词属于桌面专属能力，不会出现在移动端主壳中。

**注意：** 此版本沿用原版 Carminium 的用户数据目录。与原版交替使用前，请先备份曲库和设置。

## GitHub Actions 打包

默认分支为 `mygo`，用来标识这个基于 MyGo 的独立版本。仓库自带 [`.github/workflows/build.yml`](.github/workflows/build.yml)，在推送到 `mygo`、提交 Pull Request、推送 `v*` 标签或手动触发时构建桌面与移动端安装包：

| Artifact | 平台 | 产物 |
|---|---|---|
| `desktop-windows-x64` | Windows amd64 | NSIS 安装程序、便携版 zip |
| `desktop-linux-x64` | Linux amd64 | `.tar.gz`、`.deb`、`.rpm` |
| `desktop-macos-x64` | macOS x64（Apple Silicon 需 Rosetta） | `.dmg`、`.app` 压缩包 |
| `mobile-android` | Android arm64 | `.apk`、`.aab` |
| `mobile-ios` | iOS arm64 | 未签名 `.ipa` |

- 每次运行都会把产物作为 Actions artifact 上传（保留 14 天）。
- 推送与 `mygo.json` 版本一致的 `v*` 标签，或手动触发时勾选 `release`，会创建或更新一个**草稿** GitHub Release，并附加全部产物与 `SHA256SUMS`；发布前可在 Releases 页面检查。
- 应用内版本检查与本仓库的 GitHub Release 对接（`wwiinnddyy/Carminium-MyGo`）。桌面构建在 `MYGO_UPDATER_PRIVATE_KEY` 机密存在时会同时生成签名的更新文件（`update-<平台>.json`、更新归档与增量 `.delta`）并随 Release 上传；把草稿 Release 正式发布后，已安装的应用即可检查并自动更新。公钥保存在 `mygo.json` 的 `updates.publicKey`，私钥只存放在仓库 Secret 中。
- 当前工作流不做发布签名：macOS 应用为 ad-hoc 签名，Windows 安装包未签名，Android 使用调试密钥签名（Google Play 不接受），iOS 在 CI 中临时将 `ios.distribution` 设为 `unsigned` 以产出未签名 `.ipa`（可用侧载工具签名，本地配置保持默认的 `app-store`）。需要签名分发时，可在此基础上接入证书与密钥机密。
- 仓库内自带的 macOS FFmpeg/FFprobe 是 x86_64 二进制，因此桌面 macOS 产物为 `darwin/amd64`；Apple Silicon 需要安装 Rosetta 2。
- 手动触发时可用 `version` 输入覆盖构建版本号，默认使用 `mygo.json` 的 `version`。

## 许可证

沿用上游的 [LGPL-3.0-or-later](LICENSE) 许可证。第三方组件及字体遵循各自的许可证。
