# XL短剧

Windows 桌面短剧播放器，基于 Go 1.25 + Wails v2.10.2 + Vue 3 + Vite 6 + TypeScript 构建，二次元视觉风格，独立 SQLite 数据存储，自有更新源与分发通道。

## 功能

- **双播放引擎**：设置中切换「自研播放接口」（HEVC → H.264 实时流式转码，分片 fMP4 边下边播）与「原生接口（上游）」（直连上游明文 MP4）。
- **实时流式转码**：4 MiB Range 分块下载上游 MP4，`moov` 位于头部，首块即可解复用；随包 `ffmpeg.exe` 优先 CUDA/NVENC 硬编，失败降级 `libx264 ultrafast`；输出落 `%APPDATA%\XL短剧\cache`，1 GB LRU。首帧 1.16 s（480p 实测），1080p 首片约 2 s，转码完成后自动恢复全 Range 拖动。
- **播放器形态**：竖屏刷剧 / 沉浸式横屏（快捷键 `R`）、小窗置顶、全屏、倍速、清晰度、弹幕、自动连播、点赞收藏、历史续播、选集面板、签名源直连代理。
- **独立数据**：`%APPDATA%\XL短剧\xl-duanju.db`（`history` / `favorites` / `kv`），与上游 `%APPDATA%\hgplayer` 完全隔离。
- **自有更新源**：`updates/latest.json`，设置页「检查更新」读取版本、SHA-256 与 Release 下载地址。

## 目录

```
app/                    Wails 主工程
  app.go                Go 绑定（AppInfo / PlayInfo / StreamURL / CheckUpdate 等）
  main.go               窗口启动配置
  internal/api/         公共接口直连客户端
  internal/config/      设置持久化与默认更新源
  internal/device/      设备指纹参数
  internal/playback/    上游 CDP 9222 PlayInfo 桥接
  internal/storage/     独立 SQLite 存储
  internal/stream/      本地回环流服务（/transcode /proxy /health）
  internal/transcode/   分块下载 + ffmpeg 实时流式转码
  frontend/             Vue 3 + Vite 前端（二次元 UI）
  resources/ffmpeg.exe  随包 ffmpeg（构建时注入，不入版本库）
scripts/pack.ps1        Windows 分发包构建与 SHA-256 清单
updates/latest.json     自有更新清单
.github/workflows/      CI 构建与 Release 自动化
```

## 构建

前置条件：Windows 10/11、Go 1.25+、Node.js 20+、Wails v2.10.2、ffmpeg（含 `libx264` 与 `h264_nvenc`）。

1. 放置 `ffmpeg.exe` 到 `app/resources/ffmpeg.exe`（可从 [gyan.dev](https://www.gyan.dev/ffmpeg/builds/) 下载 essentials build，需含 `libx264` 与 `h264_nvenc`）。
2. 安装前端依赖：`cd app/frontend && npm ci`
3. 构建：`cd app && wails build -platform windows/amd64 -o XL短剧.exe`
4. 打包：`powershell -ExecutionPolicy Bypass -File scripts/pack.ps1 -Version 1.0.2`

产物：`dist/XL-Duanju-v1.0.2-windows-amd64.zip`，包含 `XL短剧.exe`、`ffmpeg.exe`、WebView2 安装器与说明文件。

## 运行

解压分发包后双击 `XL短剧.exe` 即可。自研引擎依赖本机的上游播放桥接（`127.0.0.1:9222` CDP）与本地媒体源；设置中可切换原生接口、代理地址、CDP 端口与预加载大小。

## 版本与更新

- 当前版本：`1.0.2`
- 更新清单：`updates/latest.json`
- Release：`https://github.com/189XIAOXUE/xl-duanju/releases`
