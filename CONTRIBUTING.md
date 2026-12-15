# 参与 OneSnap 贡献

感谢你愿意改进 OneSnap！本文说明如何搭建开发环境、提交改动，以及需要遵守的约定。
English speakers: the same workflow applies; issue and PR descriptions in English are welcome.

## 开始之前

- 提问、报 Bug、提需求前，先看[常见问题](docs/FAQ.md)，并搜索[已有 Issue](https://github.com/chinayury/OneSnap/issues)，避免重复。
- 通过 [Issue 模板](https://github.com/chinayury/OneSnap/issues/new/choose)提交问题或想法。
- 较大的功能改动请先开 Issue 讨论方案，确认范围后再动手，避免做完才发现方向不符。
- 安全问题请按[安全策略](SECURITY.md)私下反馈，**不要**在公开 Issue 里贴出漏洞细节。
- 交流请遵守[行为准则](CODE_OF_CONDUCT.md)。

## 开发环境

| 依赖 | 版本 |
| --- | --- |
| Go | 1.26+ |
| Node.js | 22.12+ |
| Wails CLI | v2（`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1`） |
| WebView2 Runtime | Windows 11 自带；Windows 10 需另行安装 |

```bash
git clone https://github.com/<你的用户名>/OneSnap.git
cd OneSnap
wails dev      # 热重载开发模式
```

## 本地验证（提交前必须通过）

```bash
go build ./...
go vet -unsafeptr=false ./...
go test ./...
go mod verify
cd frontend && npm ci && npm run build && cd ..
wails build
```

- Win32 syscall 交互会读取 OS 堆指针，`go vet` 的 `unsafeptr` 检查无法证明这些转换安全，因此按上面方式关闭该项；其余检查保持开启。
- 剪贴板往返测试会改写真实系统剪贴板，只在一次性 CI runner 上启用（环境变量 `ONESNAP_CLIPBOARD_TEST=1`），**不要**在自己的交互桌面上运行。
- 更新脚本替换/回滚测试在隔离临时目录中执行（`ONESNAP_UPDATE_SCRIPT_TEST=1`）。

## 分支与提交

1. Fork 本仓库，从最新的 `main` 拉出分支：`git checkout -b fix/短描述` 或 `feat/短描述`。
2. 提交信息遵循 [Conventional Commits](https://www.conventionalcommits.org/)：`feat:`、`fix:`、`docs:`、`refactor:`、`test:`、`ci:`、`chore:`。只描述改动本身，一句话说明做了什么。
3. 修复 Issue 时，在提交信息或 PR 描述里写 `fixes #编号`，合并后会自动关闭。
4. 保持改动聚焦，一个 PR 解决一件事；不要把无关的格式化或重构混进来。

## 代码约定

- Go 源码保持 `gofmt` 规范；前端 TypeScript 通过 `tsc` 类型检查。
- 版本号唯一来源是根目录 `package.json` 的 `version`，其余位置通过构建注入或运行时读取，**不要**在源码或 README 里硬编码具体版本号。
- 新增设置项的默认值必须与历史行为兼容，不改变用户已有配置和截图数据。
- 截图、剪贴板、保存路径、多显示器 / 高 DPI、更新检查等既有能力保持向后兼容。
- 文档随代码同步：改了行为就更新 `docs/architecture.md`、`docs/release.md` 或 README；面向用户的可见变更追加到 `CHANGELOG.md`（只追加，不改历史条目）。

## 提交 Pull Request

- 确认本地验证全部通过，PR 描述说明动机、改动点和验证方式。
- 勾选 [PR 模板](.github/PULL_REQUEST_TEMPLATE.md)里的检查项。
- CI（Windows runner）必须全绿；维护者会 review，可能需要按反馈调整。
- 不强制推送公共分支，不改写已发布历史。

## 许可

提交贡献即表示你同意你的改动以本项目的 [AGPL-3.0-or-later](LICENSE) 许可证发布。
