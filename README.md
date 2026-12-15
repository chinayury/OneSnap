<div align="center">

<img src="docs/assets/logo.png" alt="OneSnap 图标" width="112" height="112">

# OneSnap

**一键截图 · 标注 · 保存** —— Windows 桌面截图标注工具

[![CI](https://github.com/chinayury/OneSnap/actions/workflows/ci.yml/badge.svg)](https://github.com/chinayury/OneSnap/actions/workflows/ci.yml)
[![Release](https://github.com/chinayury/OneSnap/actions/workflows/release.yml/badge.svg)](https://github.com/chinayury/OneSnap/actions/workflows/release.yml)
[![License](https://img.shields.io/badge/License-AGPL--3.0--or--later-blue.svg)](LICENSE)
[![Platform](https://img.shields.io/badge/Platform-Windows%2010%20%7C%2011%20(x64)-0078D6)](#安装)

[下载安装](#安装) · [30 秒快速上手](#30-秒快速上手) · [功能特性](#功能特性) · [常见问题](docs/FAQ.md) · [English](README.en.md)

</div>

按下快捷键，框选屏幕任意区域，立刻进入编辑器：加箭头、写文字、打序号、
打马赛克/模糊，配上好看的渐变背景，一键复制或保存。

基于 [Wails](https://wails.io) 构建：Go 原生后端 + React 画布编辑器，
安装包体积小、启动快、无运行时依赖（Windows 10/11 自带 WebView2）。

![OneSnap 演示：导入截图，框选重点，添加序号、箭头和文字，打码后复制到剪贴板](docs/assets/demo.gif)

## 30 秒快速上手

1. 从 [Releases](https://github.com/chinayury/OneSnap/releases/latest) 下载 `OneSnap-<version>-Windows-x64.zip`，解压到任意目录；
2. 双击 `OneSnap.exe`，程序驻留系统托盘（首次运行若出现 SmartScreen 提示，选择「更多信息」→「仍要运行」）；
3. 按 `Ctrl + PrintScreen` 框选区域，截图自动进入编辑器；
4. 用工具栏或快捷键标注，`Ctrl + C` 复制到剪贴板，或 `Ctrl + S` 快速保存。

想先看看效果？保存[示例图片](docs/assets/sample.png)，拖进编辑器就能试遍所有标注工具。

## 界面预览

| 编辑器 | 导出效果 |
| :--: | :--: |
| ![OneSnap 编辑器：截图上叠加了矩形框、序号、箭头、文字与马赛克，右侧是样式面板](docs/assets/screenshot-editor.png) | ![导出结果：带圆角和渐变背景的标注截图](docs/assets/screenshot-export.png) |

<details>
<summary>截图图库</summary>

![截图图库：按时间浏览历史截图，可编辑或删除](docs/assets/screenshot-library.png)

</details>

## 功能特性

**截图**

- 区域截图：原生 Win32 覆盖层，跨屏拖选，`空格` 移动选区，`Esc` 取消
- 全屏截图 / 窗口截图（带实时缩略图选择器）
- 剪贴板导入、本地图片导入、拖拽导入
- 多显示器与高 DPI（per-monitor DPI aware）支持
- 截图后动作可选（设置 → 启动）：**打开编辑器**标注，或**直接快速保存**为 PNG 到指定目录（不弹窗，托盘气泡通知保存路径）

**标注编辑器**

- 矩形 / 椭圆 / 箭头（直线与曲线）/ 直线 / 文字 / 步骤序号 / 聚光灯
- **马赛克 / 模糊**：一键遮盖敏感信息
- 裁剪（自由比例与 16:9 / 4:3 / 1:1 / 9:16 / 3:4 预设）
- 样式化背景：渐变预设、圆角、阴影、边框、自动取色
- 撤销 / 重做（Ctrl+Z / Ctrl+Shift+Z）

**导出**

- 在「设置 → 导出」选择编辑器的默认格式和 JPEG 质量。工具栏可临时切换 PNG / JPEG，保存按钮和快捷键均使用当前选择。
- 另存为、快速保存（自动命名：时间戳 / 日期 / 递增序号）、复制到剪贴板
- 另存为时可省略后缀。手动填写时，PNG 用 `.png`，JPEG 用 `.jpg` 或 `.jpeg`，大小写均可。若提示后缀不匹配，请修改文件名或在工具栏切换格式后重新保存。
- 另存为或快速保存成功后，用「复制路径」复制当前图片最近一次保存的位置
- 截图图库：浏览、编辑、删除历史截图
- 捕获后自动复制（可开关）

**系统集成**

- 全局热键（默认 `PrintScreen` 全屏、`Ctrl+PrintScreen` 区域、`Ctrl+Shift+PrintScreen` 窗口，均可自定义）
- 系统托盘：左键打开截图库，双击显示主窗口，右键菜单（跟随界面语言）
- 开机自启、关闭到托盘、最小化到托盘
- 应用内更新：在更新窗口里下载并自动重启到新版本；失败时自动恢复旧版本，或回退到 GitHub 手动下载。“稍后”只关闭本次提醒，“跳过此版本”保存成功后才会停止提醒该版本。

**双语界面**

- 中文 / English 一键切换：设置 → 通用，或托盘菜单「切换语言 / Switch Language」，即时生效并持久化
- 全部按钮带悬停备注说明（随界面语言同步）
- 选区遮罩操作提示同步切换中 / 英文

## 快捷键

| 操作 | 默认热键 | 可自定义 |
| --- | --- | --- |
| 全屏截图 | `PrintScreen` | ✓ |
| 区域截图 | `Ctrl+PrintScreen` | ✓ |
| 窗口截图 | `Ctrl+Shift+PrintScreen` | ✓ |
| 另存为 | `Ctrl+Shift+S` | 固定 |
| 快速保存 | `Ctrl+S` | 固定 |
| 复制到剪贴板 | `Ctrl+C` | 固定 |
| 粘贴剪贴板图片 | `Ctrl+V` | 固定 |
| 导入图片 | `Ctrl+O` | 固定 |
| 标注工具切换 | `V` `R` `E` `A` `L` `T` `N` `S` `M` `B` `C` | 固定 |

## 安装

1. 打开 [Releases](https://github.com/chinayury/OneSnap/releases/latest) 页面；
2. 下载 `OneSnap-<version>-Windows-x64.zip` 并解压；
3. 运行 `OneSnap.exe`（首次运行 Windows SmartScreen 可能提示，选择「仍要运行」）；
4. 程序启动后驻留托盘，直接按全局热键截图。

系统要求：Windows 10 (1809+) 或 Windows 11，x64。

- 免安装：解压即用，压缩包内附带 `LICENSE` 许可证文本。
- 配置保存在 `%APPDATA%\OneSnap\config.json`，快速保存目录默认是「图片\OneSnap」，都可以在设置里修改。
- 不收集任何数据：除检查、下载更新时访问 GitHub 外不联网，截图不会上传。

更多问题见[常见问题](docs/FAQ.md)。

## 从源码构建

依赖：Go 1.26+、Node.js 22.12+（与 CI 的 Node 22 系列一致）、[Wails CLI v2](https://wails.io/docs/gettingstarted/installation)、WebView2 Runtime（Win11 自带）。

```bash
git clone https://github.com/chinayury/OneSnap.git
cd OneSnap
wails build
```

产物位于 `build/bin/OneSnap.exe`。

开发模式（热重载）：

```bash
wails dev
```

## 项目结构

```
├── main.go                  # 入口：单实例互斥锁、Wails 启动配置
├── app.go                   # 绑定到前端的全部后端 API
├── internal/
│   ├── config/              # 配置读写、开机自启（注册表）
│   ├── hotkeys/             # 全局热键（RegisterHotKey 消息循环）
│   ├── overlay/             # 原生选区覆盖层（分层窗口 + GDI，中文提示）
│   ├── screenshot/          # 屏幕捕获、窗口捕获、剪贴板图片读写
│   ├── windows/             # 窗口枚举与缩略图
│   ├── library/             # 截图库扫描与缩略图
│   ├── tray/                # 系统托盘（中文菜单）
│   └── updater/             # GitHub Releases 更新检查与安装
├── frontend/                # React + TypeScript + Konva 编辑器
│   └── src/components/      # 工具栏、画布、标注形状、设置、库窗口
├── docs/                    # 架构、发布流程、常见问题、调研记录与开发日志
├── .github/                 # CI / Release 工作流，Issue 与 PR 模板
└── build/                   # 图标与 Windows 构建资源
```

## 与上游的差异

OneSnap 基于 WinShot 项目深度改版而来（感谢 [mrgoonie/winshot](https://github.com/mrgoonie/winshot)）。
主要变化：

- 新增**马赛克 / 模糊**标注工具
- 选区覆盖层提示与托盘菜单**中文化**（GDI 真字体渲染，支持 DPI 缩放）
- 移除云上传（Cloudflare R2 / Google Drive）及 AWS/Google SDK 重依赖，聚焦本地场景
- 修复设置保存会清空编辑器偏好/窗口尺寸等无关配置的问题
- 修复剪贴板 DIB 解析中的边界检查，并按 Go vet 规范化 unsafe 指针用法
- 全新图标、文档与构建/发布流水线

## 参与贡献

- 提问、报 Bug、提需求：请先看[常见问题](docs/FAQ.md)，再通过 [Issue 模板](https://github.com/chinayury/OneSnap/issues/new/choose)提交。
- 提交代码：阅读[贡献指南](CONTRIBUTING.md)，Fork 后从 `main` 拉分支发起 Pull Request。
- 安全问题：请按[安全策略](SECURITY.md)私下反馈，不要公开提交漏洞细节。
- 交流请遵守[行为准则](CODE_OF_CONDUCT.md)；获取帮助的渠道见 [SUPPORT.md](SUPPORT.md)。

## 路线图

- [ ] 贴图（Pin to Screen）：截图钉在桌面置顶显示
- [ ] 长截图（滚动拼接）
- [ ] GIF / MP4 录制
- [x] 中文和英文界面

## 支持项目

OneSnap 由个人在业余时间维护，永久免费。如果它帮你省下了时间，欢迎点一个 ⭐ Star、
推荐给身边的朋友，或提交 Issue 和 Pull Request。

## 许可与信息

开发者：智维ITMSKY

版权：Copyright (C) 2026 智维ITMSKY

官网：http://www.itmsky.com

许可证：GNU Affero General Public License v3.0 or later（AGPL-3.0-or-later，见 [LICENSE](LICENSE)）

SPDX-License-Identifier: AGPL-3.0-or-later

> 本程序是自由软件：你可以遵照 GNU Affero 通用公共许可证第3版或后续版本的规定，重新分发和/或修改它。
> 本程序旨在广泛共享，但不提供任何担保；甚至不包含适销性和特定用途适用性的默示保证。详情请参阅 GNU Affero General Public License。
> 如果你修改本程序并通过网络向公众提供服务（SaaS、Web、API等在线服务），你必须向该服务的使用者提供对应修改后的完整源代码。
> 你应当随本程序一同收到 GNU Affero 通用公共许可证 的副本；如未收到，详见 <https://www.gnu.org/licenses/>。
