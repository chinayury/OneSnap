<!-- 感谢贡献！请勾选已完成的检查项，并简要说明改动。 -->

## 改动说明 / Summary

<!-- 这个 PR 做了什么？为什么需要它？关联 Issue 请写 fixes #编号。 -->

## 改动类型 / Type

- [ ] Bug 修复 / fix
- [ ] 新功能 / feat
- [ ] 文档 / docs
- [ ] 重构 / refactor
- [ ] 测试 / test
- [ ] CI / 构建 / ci

## 验证 / Verification

- [ ] `go build ./...` 通过
- [ ] `go vet -unsafeptr=false ./...` 通过
- [ ] `go test ./...` 通过
- [ ] `cd frontend && npm ci && npm run build` 通过
- [ ] `wails build` 通过，产物可启动
- [ ] 已覆盖正常 / 边界 / 异常场景（如适用）

## 检查清单 / Checklist

- [ ] 提交信息遵循 Conventional Commits
- [ ] 未在源码或 README 硬编码具体版本号
- [ ] 新增设置项默认值与历史行为兼容，未改变用户已有配置 / 截图数据
- [ ] 文档已随代码同步（architecture / release / README / CHANGELOG）
- [ ] 未包含密钥、本机绝对路径或敏感信息
- [ ] 改动聚焦，未混入无关重构
