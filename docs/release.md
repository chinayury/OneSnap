# 发布流程

## 触发方式

推送严格 `vX.Y.Z` 格式的 tag（工作流触发器为 `v[0-9]+.[0-9]+.[0-9]+`）自动触发
`.github/workflows/release.yml`；预发布或带后缀的 tag 不会触发。

## 版本规则

- 版本号**唯一来源**：根目录 `package.json` 的 `version` 字段；
- 打 tag 前确认 `package.json` 已同步（工作流校验 tag 为严格 `vX.Y.Z` 且与版本一致，不一致直接失败）；
- 常规修复 → patch；新增用户可见功能 → minor；不兼容变更 → major。

## 工作流步骤

1. Windows runner 检出代码，先运行 `.github/scripts/validate-repo-facade.ps1` 校验门面（社区文件、文档图片、README 无硬编码版本、许可证与包元数据）；
2. 安装 Go 1.26 / Node 22 / Wails CLI v2.17.1，校验 tag 与 `package.json` 版本一致；
3. `wails build -ldflags "-X main.Version=v<version>" -clean` 产出 `build/bin/OneSnap.exe`；
4. 将 `OneSnap.exe` 与 `LICENSE` 一并打包为 `OneSnap-<version>-Windows-x64.zip`；
5. 从 `CHANGELOG.md` 提取 `## v<version>` 条目作为 Release Notes（缺失或为空则失败）；
6. 发布幂等：Release 已存在则 `--clobber` 覆盖附件并更新说明，否则新建；
7. 核对 GitHub 附件摘要与本地 ZIP 的 SHA-256，成功后清理更低版本的附件，保留历史 Release 记录与 Tag。

## 发布后检查

- [ ] Release 附件只有当前版本，且 ZIP 内含 `OneSnap.exe` 与 `LICENSE`
- [ ] Release Notes 与 CHANGELOG 对应版本条目一致
- [ ] CI（若同 tag 提交触发）成功
- [ ] 启动旧版应用应提示新版本。选择“稍后”后重启仍会提醒。
- [ ] 自动更新仅接受带 GitHub SHA-256 摘要的 ZIP；摘要不匹配、非 PE32+ 或非 x64 包会在替换前被拒绝。
- [ ] 更新替换失败或新程序启动即退出时，旧版备份能够恢复；受保护目录的 UAC 分支不执行用户可写脚本文件。
- [ ] 在隔离配置下阻止写入，点击“跳过此版本”应提示重试。恢复写入并重试后，重启不再提示同一版本，但仍提示后续版本。
- [ ] README 不包含具体版本号（产物名用 `<version>` 占位）
- [ ] 远端无 token / 密码 / 本机绝对路径

## 本地验证清单（发布前）

```bash
go build ./...
go vet -unsafeptr=false ./...
go test ./...
go mod verify
cd frontend && npm ci && npm run build && cd ..
wails build
pwsh -File .github/scripts/validate-repo-facade.ps1
```

产物可启动、托盘出现、三种截图可用、编辑器标注与导出正常；马赛克 / 模糊在默认内边距、
内边距为 0 和缩进大于 0 时均与底图对位。

Windows CI 还会在一次性 runner 上启用剪贴板往返测试和更新替换/回滚集成测试。剪贴板测试会改写系统剪贴板，只允许在一次性 VM 或 CI runner 执行，不能在交互用户桌面上运行。
