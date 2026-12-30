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

**注意：** 此版本沿用原版 Carminium 的用户数据目录。与原版交替使用前，请先备份曲库和设置。

## 许可证

沿用上游的 [LGPL-3.0-or-later](LICENSE) 许可证。第三方组件及字体遵循各自的许可证。
