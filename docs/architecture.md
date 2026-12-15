# 架构说明

OneSnap 是一个 Wails v2 桌面应用：**Go 原生后端 + React WebView 前端**，
两者通过 Wails 绑定（方法调用）与事件总线通信。

## 运行时结构

```
┌───────────────────────────── Windows 进程 ─────────────────────────────┐
│                                                                        │
│  Go 后端（单实例）                    WebView2（React 编辑器）          │
│  ┌──────────────────────┐            ┌──────────────────────────┐      │
│  │ hotkeys  全局热键     │  Events    │ App.tsx  状态与捕获流程   │      │
│  │ overlay  原生选区层   │ ─────────► │ EditorCanvas (Konva)     │      │
│  │ screenshot 捕获/剪贴板│ ◄───────── │ AnnotationShapes 标注    │      │
│  │ tray     托盘         │  Bind 调用 │ Toolbars / Settings      │      │
│  │ config   配置/自启    │            │ Library / UpdateModal    │      │
│  │ library  截图库       │            └──────────────────────────┘      │
│  │ updater  更新检查     │                                              │
│  └──────────────────────┘                                              │
└────────────────────────────────────────────────────────────────────────┘
```

## 核心流程：区域截图

1. 热键触发 → Go 发出 `hotkey:region` 事件 → 前端调用 `PrepareRegionCapture`；
2. Go 隐藏主窗口，捕获整个虚拟桌面原始 RGBA（不编码 PNG，省时间）；
3. `overlay.Manager` 在独立线程创建 Win32 分层窗口（`WS_EX_LAYERED` +
   `UpdateLayeredWindow`），把截图绘制为背景并叠加 50% 暗化遮罩；
4. 用户拖选（支持空格移动），选区经 `scaleRatio` 换算为物理像素后直接
   在 Go 侧裁剪并编码 PNG，经 `region:selected` 事件回传前端；
5. 前端进入编辑器，自动复制（若启用）。

选区层提示文字用 GDI 真字体渲染（Microsoft YaHei UI，按 DPI 缩放）：
GDI 会破坏 32bpp DIB 的 alpha 通道，所以先把字形渲染到独立小 DIB，
再按灰度覆盖率混合回主像素缓冲（预乘 alpha）。

## 编辑器与标注

- 所有标注是不可变数据（`Annotation` 数组），通过 undo/redo 快照栈管理；
- 形状渲染在 `annotation-shapes.tsx`，选区/缩放用 Konva Transformer；
- **马赛克/模糊**：对整张截图预生成像素化/模糊画布（display 尺寸坐标），
  标注形状以 `clipFunc` 裁剪显示，拖动时实时同步保证像素对位。效果画布按截图自身尺寸生成，
  渲染时通过 `ScreenshotTransform`（截图在舞台上的内边距偏移与缩进缩放）定位，
  使遮盖区域与底图严格对齐，默认内边距、内边距为 0 和缩进大于 0 时均正确；
- 裁剪保留原图与标注快照，可重新选择裁剪范围。预览和已确认的编辑状态各自独立。取消或切换工具时，保留已应用的裁剪、标注和撤销记录。预览期间暂停标注的选择、拖动和撤销重做。 [ShareX 裁剪说明](https://getsharex.com/docs/image-editor) · [ksnip 发布记录](https://github.com/ksnip/ksnip/blob/master/CHANGELOG.md)
- 导出走 `stage.toDataURL/toCanvas`（隐藏 Transformer，1:1 像素比）。

从资源管理器粘贴文件列表时，OneSnap 按列表顺序打开第一张可读取的图片。遇到缺失或无法解码的文件会继续查找。ksnip 也支持粘贴图片路径。 [ksnip 发布记录](https://github.com/ksnip/ksnip/blob/master/CHANGELOG.md#release-170)

## 配置与存储

- 设置页和托盘共用已保存的语言偏好。设置页写入失败时会用当前语言提示重试，延迟返回的启动配置也不能覆盖已经生效的切换。OneSnap 保留中英文显式选择，自动跟随系统语言可另行评估。[ShareX 的界面语言一致性问题](https://github.com/ShareX/ShareX/issues/8953) · [Flameshot 的系统语言选项](https://github.com/flameshot-org/flameshot/blob/master/flameshot.example.ini)
- 读取 `%APPDATA%\OneSnap\config.json` 时，先初始化默认值，再应用文件中已有的字段。旧配置缺少字段时会沿用当前默认值，显式关闭的选项和零值仍会保留。设置弹窗管理热键、启动、快存、导出和更新检查。 [ShareX 配置定义](https://github.com/ShareX/ShareX/blob/develop/ShareX/ApplicationConfig.cs)
- 保存时先将完整的 JSON 写入同目录的临时文件，刷新到磁盘并关闭后再替换配置。目标文件被占用时，保存调用返回错误，磁盘上的原配置仍可读取。 [ShareX 写入实现](https://github.com/ShareX/ShareX/blob/develop/ShareX.HelpersLib/Settings/SettingsBase.cs)
- 设置弹窗沿用草稿，保存成功后才让截图、图库和更新检查读取新值。各入口串行保存配置，避免同时写盘时覆盖其他入口已保存的偏好。修改开机自启时，先写配置文件，再更新 Windows 注册表；注册表更新失败会尝试恢复原配置。[Greenshot 设置对话框](https://github.com/greenshot/greenshot/pull/1783)也将编辑中的设置与当前生效值分开。
- 快速保存默认目录：`图片\OneSnap`，命名模式 timestamp/date/increment。手动与热键保存共用独占创建逻辑：时间戳和日期重名时追加数字后缀，递增模式使用下一个可用编号；
- 开机自启：`HKCU\...\CurrentVersion\Run`，每次启动若启用则同步 exe 路径；
- 清空某项全局截图热键会保存空字符串，注册热键时跳过该项。旧配置缺少字段时沿用默认组合。中英文截图按钮提示显示已保存的组合，禁用时只显示动作说明。[ksnip 的单项热键禁用问题](https://github.com/ksnip/ksnip/issues/316)
- 全屏、区域和窗口截图可以分别禁用。暂缓增加全局停用开关，以免用户需要同时检查两层设置。[ShareX 热键设置](https://github.com/ShareX/ShareX/blob/develop/ShareX/Presentation/HotkeySettings/HotkeySettingsViewModel.cs)
- 启动时按语义版本比较 GitHub 最新发布与当前版本。只有最新标签与已保存的跳过标签完全相同时，才会略过该新版的提醒。

### 更新提醒

[ShareX 的更新记录](https://github.com/ShareX/sharex.github.io/blob/master/changelog.md)描述了临时关闭提醒的做法。[Sparkle](https://sparkle-project.org/documentation/api-reference/Protocols/SPUUserDriver.html)也区分稍后提醒和跳过版本。OneSnap 保留这两种选择，跳过只针对一个标签，以便后续补丁仍能提醒用户。

[Greenshot 的更新检查](https://github.com/greenshot/greenshot/blob/6d00b7a1a6a9289778db7ffb3c5f9bc6510fad09/src/Greenshot/Settings/ViewModels/SettingsViewModel.Updates.cs#L107-L149)会阻止并发检查，并根据结果显示提示。OneSnap 将这一做法用于保存跳过设置。写入期间，弹窗暂时禁用重复提交和关闭操作。写入成功后弹窗关闭。若写入失败，原设置仍生效，用户可按提示重试，或选择“稍后”关闭本次提醒。

自动更新不再跳转浏览器下载：点击“下载并更新”后，Go 后端读取 GitHub Release 附件的 `sha256` 摘要，使用可取消且带有连接、响应头和空闲超时的 HTTP 客户端下载 `OneSnap-<版本>-Windows-x64.zip`。摘要校验通过后才解压，并验证新文件是 Windows x64 PE32+ 程序。前端显示下载进度，可以取消；取消或超时后会清理 `.part` 文件并恢复按钮状态。

准备完成后，后端保存一次性更新令牌，前端只把令牌传回 `RestartForUpdate`，不能指定任意脚本路径。后端用 `-EncodedCommand` 启动固定的 PowerShell 更新逻辑，暂存文件通过预检后写入 ready 文件；应用确认 ready 后才退出当前进程。替换时先验证暂存 exe 的 SHA-256，再用 `File.Replace` 原子替换并保留旧版备份；新程序启动 8 秒后仍存活才清理备份。启动失败、暂存文件消失或替换失败都会恢复旧版并打开 GitHub 手动下载页。受保护目录需要 UAC 时，提权分支同样使用固定编码命令并重新校验摘要，不再从用户可写目录读取脚本文件。

全局热键不允许注册系统保留组合（如 Ctrl+V 粘贴、Ctrl+C 复制、Ctrl+S 保存、Win+V 剪贴板历史、Shift+Insert 粘贴、Alt+F4 等）。裸键默认只允许功能键和 PrintScreen，其他裸键会拦截正常输入。设置弹窗录入时即提示冲突，后端保存与启动注册时二次校验并跳过，避免 OneSnap 抢占其他程序的常用快捷键。旧配置中已保存的保留组合在启动时不会注册。

### 截图后动作的取舍

[WinShot](https://github.com/mrgoonie/winshot) 的标注和导出流程已由编辑器覆盖。托盘沿用其显示版本号的做法，直接展示构建时注入的版本字符串。[Flameshot](https://github.com/flameshot-org/flameshot) 支持直接保存和复制，OneSnap 的静默保存和编辑器导出共用保存逻辑，两处均需保留同名旧图。[ShareX](https://github.com/ShareX/ShareX) 支持上传到外部服务，OneSnap 的快速保存保持本地写盘，无需配置账户。

[ksnip](https://github.com/ksnip/ksnip) 支持的像素化和序号命名已由编辑器和快速保存覆盖。[Greenshot](https://github.com/greenshot/greenshot/blob/main/docs/capture-user-guide.md) 和 [ShareX](https://github.com/ShareX/sharex.github.io/blob/master/docs/region-capture.md) 支持复用上次选区。OneSnap 暂缓此项，跨屏复用前需确定显示器断开或 DPI 改变时如何恢复选区。

编辑器在另存为成功后记录后端返回的完整路径，供「复制路径」使用。取消或写盘失败会保留上次成功保存的路径。另存为和快速保存开始时都会记录当前图片的代次，以免异步写盘完成时覆盖新打开图片的路径。[Flameshot 保存实现](https://github.com/flameshot-org/flameshot/blob/master/src/utils/screenshotsaver.cpp)也在写盘成功后使用最终路径。[ShareX](https://getsharex.com/) 将另存为和复制路径列为独立动作，OneSnap 同样由用户决定何时复制另存为的路径。

编辑器快捷键只在主界面生效。打开截图库、设置、窗口选择或更新对话框时，标注、导入导出和画布快捷键暂停，关闭后恢复。例如，在截图库按 Delete 只会询问是否删除选中的截图。[Flameshot 快捷键说明](https://flameshot.org/docs/guide/key-bindings/)也按操作界面区分快捷键的用途。

编辑器从配置读取默认导出格式和 JPEG 质量，工具栏和两个保存快捷键共用当前选择。在工具栏切换格式只影响当前会话，更改默认格式或质量并保存设置后，下一次导出即生效。复制到剪贴板使用 PNG。[Greenshot 输出设置](https://getgreenshot.org/help/#output-settings)也允许为直接保存指定文件格式和 JPEG 质量。

裁剪预览可显示裁剪前的原图与选区遮罩。工具栏及快捷键在预览期间暂停复制图片、快速保存和另存为；进入预览也会取消尚在等待画布渲染的截图自动复制。编辑器在当前截图节点加载后允许应用裁剪；应用或取消后，也会等对应截图节点就绪才恢复导出。图库与已保存文件的复制路径仍可使用。[Greenshot 裁剪说明](https://getgreenshot.org/help/#cropping-the-screenshot)同样要求先确认或取消选区。

截图自动复制从读取设置到生成 PNG 共用一个取消信号。进入裁剪、清空编辑器或换图时，编辑器立即取消旧请求，并调用后端 `InvalidateClipboardWrite` 递增后端代次。编码结束后再检查一次信号，只有仍有效的截图才会写入剪贴板。Go 后端在等待以及取得剪贴板后再次核对代次，避免旧请求在等待期间覆盖新图片。[ShareX 对编辑和复制顺序的修复](https://github.com/ShareX/ShareX/pull/9155)

复制到剪贴板由前端把画布 PNG 交给 Go 后端，后端先解码并生成 DIB，再等待并用 Win32 `OpenClipboard`/`SetClipboardData` 同时写入 `CF_DIB` 和已验证的原始 `PNG` 字节，避免占用剪贴板期间进行编码。遇到其他进程短暂占用剪贴板时等待重试。每次复制由后端分配代次，图片变化时调用 `InvalidateClipboardWrite` 使旧请求失效。全局热键触发截图后窗口可能没有焦点，浏览器 `navigator.clipboard.write` 在这种场景可能被 WebView2 拒绝或静默失败，因此写入必须走后端。之后在微信、Word 等程序按 Ctrl+V 即可粘贴。

取消另存为时，后端返回取消标志，状态栏恢复显示图片尺寸。文件写入失败时仍显示错误。快速保存完成后，编辑器先核对图片代次，再复制路径。若用户已换图或清空编辑器，原文件照常保存，当前剪贴板和状态栏由新操作管理。[ksnip 取消保存的处理](https://github.com/ksnip/ksnip/blob/master/src/gui/operations/SaveOperation.cpp#L59-L99) · [Spectacle 导出后复制路径](https://github.com/KDE/spectacle/blob/master/src/ExportManager.cpp#L779-L825)

编辑器在打开“另存为”对话框前就按工具栏格式编码画布。文件筛选器只能提示格式，用户仍可能输入其他后缀。OneSnap 参照 [Flameshot 的 JPEG 后缀处理](https://github.com/flameshot-org/flameshot/blob/e9eccbfb851c5393e343a3360ae52575fadff32e/src/utils/screenshotsaver.cpp#L392-L398)，忽略大小写并接受 `.jpg` 和 `.jpeg` 两种写法。对话框筛选、写入前检查和快速保存命名共用后缀列表。返回路径缺少后缀时，沿用与 [ksnip](https://github.com/ksnip/ksnip/blob/059f022cb9c4bdd30d3e8311eb9199ca92fed4f3/src/backend/saver/ImageSaver.cpp#L27-L56) 类似的默认补全规则，补全后遇到同名文件会停止保存。

后缀与所选格式不符时，OneSnap 在写入前提示用户修改后缀或切换格式。这样可以保留用户确认的目标路径，也让用户直接从画布重新导出，避免对已经压缩的 JPEG 再次转码。

另存为借鉴 [Spectacle 的本地保存流程](https://github.com/KDE/spectacle/blob/8a439797e3733d73af8236af29a3db4558e3157a/src/ExportManager.cpp#L518-L544)，将图像写入目标目录中的临时文件，写入并关闭成功后才替换目标文件。暂存过程中出现错误会终止保存，保留原截图。替换操作报错时，编辑器会显示保存失败。

在 Windows 上，另存为覆盖已有文件时保留原文件的访问权限和 NTFS 命名数据流。若目标目录的权限继承规则会改变原件的访问权限，保存会停止并提示换一个文件名。符号链接指向的文件会更新，同一原件的其他硬链接仍能读到旧图。如果 Windows 已移走原件，OneSnap 会尝试将其移回。若原路径已被其他文件占用，错误提示会给出原件的备份位置。[Windows 文件替换与恢复语义](https://learn.microsoft.com/en-us/windows/win32/api/winbase/nf-winbase-replacefilew)

### 截图库的加载上限

打开截图库时，OneSnap 先按文件修改时间从新到旧排序，再依次解码缩略图，最多显示 500 张。缩略图使用最多 4 个 worker 分批并行生成，结果仍按原顺序组装；修改时间相同的图片按文件名排序。遇到损坏或无法读取的图片会继续向后查找，直到填满列表或扫描结束。前端每次加载分配单调 requestID，后端只接受更新的请求；新扫描或关闭图库会取消旧扫描，旧任务不再继续调度后续批次，乱序返回的旧请求也不会覆盖当前图库。[ShareX 的图库更新记录](https://getsharex.com/changelog-classic)也介绍了通过限制图片数量来缩短大型图库加载时间的做法。

截图库刷新期间暂停对当前图片的编辑和删除操作。关闭再打开图库时，以最后一次加载的结果为准。如果图库关闭时仍在删除图片，重新打开会等该请求结束再读取列表。ShareX 的历史记录也提供针对当前所选图片的编辑入口。 [ShareX 图片编辑器说明](https://getsharex.com/docs/image-editor)

## 构建版本号

版本号单一来源为根目录 `package.json` 的 `version` 字段：

- 前端经 `vite.config.ts` 的 `__APP_VERSION__` 注入（界面显示、更新检查）；
- 后端由 CI 以 `wails build -ldflags "-X main.Version=v<version>"` 注入；
- 发布 tag 必须与 `package.json` 版本一致（release 工作流强制校验）。
