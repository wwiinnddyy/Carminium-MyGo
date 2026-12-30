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

## 许可证

沿用上游的 [LGPL-3.0-or-later](LICENSE) 许可证。第三方组件及字体遵循各自的许可证。
