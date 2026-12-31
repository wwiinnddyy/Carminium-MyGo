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

## 发布工作流（版本与上游对齐）

默认分支为 `mygo`，用来标识这个基于 MyGo 的独立版本。发布工作流是**围绕上游版本**设计的：版本号和功能集合始终跟随上游 [Sayuri-Genzaka/Project-Carminium](https://github.com/Sayuri-Genzaka/Project-Carminium) 的已发布版本，不独立发布新版本或新功能；本仓库只负责用自己的 MyGo 实现打包并发布对应版本。

### 版本单一来源

- [`version.json`](version.json)：与上游同结构（`version` / `build` / `codename`），每次移植上游版本时原样复制上游 tag `v<version>` 下的文件。
- [`upstream.json`](upstream.json)：记录上游仓库与参考分支。
- `go run ./tools/syncversion` 会从 `version.json` 派生 `mygo.json` 的 `version` 与 `internal/app/version_gen.go`；`go run ./tools/syncversion -check` 在 CI 与发布前校验三处一致。

### 工作流

- [`build.yml`](.github/workflows/build.yml)：在推送到 `mygo`、Pull Request、手动触发或被 release 工作流调用时运行。先校验版本文件一致，再构建 5 个平台并上传 Actions artifact（保留 14 天），不创建 tag 或 Release。
- [`release.yml`](.github/workflows/release.yml)：仅手动触发（`workflow_dispatch`，在 `mygo` 分支）。发布前校验：
  - 上游已发布对应的 `v<version>` Release；或该中间版本没有上游 Release，但上游历史中存在与本仓库完全一致的 `version.json`（`version` / `build` / `codename`）；
  - 上游该 tag 或对应提交的 `version.json` 与本仓库 `version.json` 完全一致；
  - `mygo.json`/`releases.go` 派生文件一致，`updates.github` 指向本仓库，`MYGO_UPDATER_PRIVATE_KEY` 存在；
  - 需勾选 `features_ported` 确认已移植该版本功能。

  校验通过后复用 `build.yml` 构建，再创建 tag/Release（默认草稿，可设 `draft=false` 直接发布）并上传全部产物、签名的 `update-<平台>.json`、更新归档、增量 `.delta` 与 `SHA256SUMS`。已存在同版本 Release 时需勾选 `replace_assets` 才仅替换资产。
- [`upstream-watch.yml`](.github/workflows/upstream-watch.yml)：每日检查上游最新 Release，比本仓库 `version.json` 新时创建带移植清单的 `upstream-sync` issue，不修改代码、不发布。

### 发版步骤

1. 上游发布新版本 `vX` 后（或收到 `upstream-sync` issue），在 `mygo` 分支移植上游 `main` 与 `mobile` 对应功能；
2. 复制上游 `vX` 的 `version.json` 到本仓库根目录，运行 `go run ./tools/syncversion`，提交并推送 `mygo`；
3. 等待 `build.yml` 全绿；
4. 手动运行 `release.yml`：填写 `version=X`，勾选 `features_ported`，默认 `draft=true`；
5. 在 Releases 页面检查草稿的更新说明与资产后发布（或使用 `draft=false` 直接发布）；
6. 发布后应用内更新页与 MyGo 原生更新器从本仓库 Releases 读取新版本与签名清单。

### 产物与说明

| Artifact | 平台 | 产物 |
|---|---|---|
| `desktop-windows-x64` | Windows amd64 | NSIS 安装程序、便携版 zip |
| `desktop-linux-x64` | Linux amd64 | `.tar.gz`、`.deb`、`.rpm` |
| `desktop-macos-x64` | macOS x64（Apple Silicon 需 Rosetta） | `.dmg`、`.app` 压缩包 |
| `mobile-android` | Android arm64 | `.apk`、`.aab` |
| `mobile-ios` | iOS arm64 | 未签名 `.ipa` |

- 应用内版本检查只查询本仓库 `wwiinnddyy/Carminium-MyGo` 的 Releases/标签。桌面构建在 `MYGO_UPDATER_PRIVATE_KEY` 存在时生成签名更新文件；公钥在 `mygo.json` 的 `updates.publicKey`，私钥只存仓库 Secret。草稿 Release 对应用内检查不可见，正式发布后才会提示更新。
- 发布说明由 release 工作流从上游 Release 说明中提取更新日志（去掉上游 Electron 安装包段落）并附上本仓库 MyGo 产物说明，使应用内更新页展示与上游一致的更新内容。
- 当前不签名安装包本身：macOS 应用为 ad-hoc 签名，Windows 安装包未签名，Android 使用调试密钥签名（Google Play 不接受），iOS 在 CI 中临时将 `ios.distribution` 设为 `unsigned` 产出未签名 `.ipa`（可用侧载工具签名，本地配置保持默认的 `app-store`）。需要签名分发时，可在此基础上接入证书与密钥机密。
- 仓库内自带的 macOS FFmpeg/FFprobe 是 x86_64 二进制，因此桌面 macOS 产物为 `darwin/amd64`；Apple Silicon 需要安装 Rosetta 2。

## 许可证

沿用上游的 [LGPL-3.0-or-later](LICENSE) 许可证。第三方组件及字体遵循各自的许可证。
