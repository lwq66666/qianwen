# 贡献指南

这是一个 4 人左右的课程项目，流程以**能合并、能演示、能追溯**为目标，不做形式主义。

## 本地开发

```powershell
.\scripts\dev.ps1          # 启动本地 MySQL（如未运行）+ Go 服务，Ctrl+C 停 Web
.\scripts\dev-db.ps1 status
.\scripts\dev-db.ps1 stop  # 停本地 MySQL 实例
.\scripts\test.ps1         # gofmt 检查 + go vet + 单元/MySQL 集成测试
```

- 运行环境：Go 1.26+、MySQL 8.0、现代浏览器（Edge/Chrome）；运行时不需要 Node、Redis、Docker。
- 本地配置写 `.env`（从 `.env.example` 复制），不要提交；`.local/` 是隔离的开发数据库/日志/临时文件，已被忽略。
- 只运行 `go test ./internal/auth ./internal/config` 可不启动 MySQL；完整 `go test ./...` 需要 `TEST_DATABASE_DSN`，最简单是直接 `.\scripts\test.ps1`。
- 前端是原生 ES Modules，没有构建步骤；改 `web/` 后需重启 Go 进程（资源是 `embed.FS` 打包的）。

## 分支与提交

- 分支：`feat/<模块>-<短描述>`、`fix/<短描述>`、`docs/<短描述>`、`chore/<短描述>`；例如 `feat/task-plan-confirm`。
- 每个分支只做一个可评审的变化；不把无关重构混进功能 PR。
- 提交信息建议 Conventional Commits：
  - `feat: 确认任务方案时事务化创建任务与依赖`
  - `fix: 修复非成员读取项目详情泄露存在性`
  - `docs: 补充审核状态机与验收用例`
  - `test: 覆盖驳回后不满足下游依赖`
- 每条提交能独立说明“为什么”，不要只写“update”。

## 合并前检查清单

- [ ] `.\scripts\test.ps1` 通过（含 MySQL 集成测试；不是只跑过自己改的包）。
- [ ] 新接口/字段有测试；正常路径、错误路径、越权路径至少各考虑一次。
- [ ] **不**修改已应用的迁移文件；新增迁移按 `0005_...sql` 递增，单文件一条语句。
- [ ] API 变化更新了 `docs/03-API规范.md`；重要取舍新增/修改 ADR，不静默改旧 ADR 的结论。
- [ ] 新环境变量加入 `.env.example` 并在 README/启动文档说明；无真实密钥、密码、数据库文件进入 git。
- [ ] UI 变化截图放在 `docs/screenshots/`（桌面至少一张；涉移动端再附 390 宽）；没有控制台错误与横向溢出。
- [ ] 自查权限：这个接口/工具调用是否真的在服务端验证了项目成员关系与能力？不能只靠隐藏按钮。

## 后端约定

- **Go 风格：** 提交前 `gofmt -w cmd internal web\embed.go`；`go vet ./...` 必须干净。
- **分层：** 当前 `httpapi` 处理 HTTP 语义与校验、`store` 负责 SQL、`auth` 负责密码/令牌。任务/审核出现后再引入 service/事务协调层，不在简单 CRUD 上提前抽象五层。
- **SQL：** 一律参数化；不拼用户输入。写操作使用上下文超时与事务；冲突（1062）在 store 归一为 `ErrConflict`，不存在归一为 `ErrNotFound`。
- **错误：** HTTP 用正确状态码与 `error.code`；不把内部 err 文本/SQL 返回给前端。`INTERNAL_ERROR` 只记服务端日志。
- **时间：** 应用传 UTC；连接固定 UTC（见 `config.normalizeDSN`）；不要依赖运行机器本地时区。
- **权限：** 每个按 ID 访问资源的接口先做成员/角色校验；非成员不存在统一 404 的规则继续沿用。
- **新 API：** JSON 信封、字段校验 `fields`、CSRF/Origin 中间件沿用；写接口先在文档写好请求/响应/错误码再实现。

## 前端约定

- 原生 JS 模块；视图放 `web/assets/js/views/`，HTTP 封装在 `api.js`，UI 小工具在 `ui.js`。不要在视图里直接 `fetch`。
- **CSP 是严格的：** 不允许内联 `<script>`、内联 `style=`、内联事件属性（如 `onclick`）。样式写进 `styles.css`，事件用 `addEventListener` 绑定。
- **转义：** 任何服务端/用户提供的内容插入 `innerHTML` 前经过 `escapeHTML`；纯文本提示用 `textContent`；禁止把用户名、项目名、文档内容原样插进 HTML。属性值同样要转义（用双引号并 `escapeHTML`）。
- 页面链接使用真实 `href` + `data-link` 以便 History 路由；路由切换后通过 `ctx.isCurrent()` 丢弃过期异步结果。
- 表单：保留原生语义（label 绑定输入、按钮 type、`aria-describedby` 指向错误）；错误用 `setFormErrors`；提交中调用 `setButtonLoading`，失败必须恢复可提交状态。
- 新文案如果用了新的**静态展示汉字**，按需运行 `node --use-system-ca scripts/fetch-display-font.mjs` 重建展示字体子集（只是展示字体；体量小的缺失字会回退系统字体，不影响功能）。
- 不引入 UI 框架/图标库/外部 CDN；保持离线可运行。改动后至少在 1440 宽和 390 宽各看一次，并检查 `document.documentElement.scrollWidth <= clientWidth`。
- 可访问性基础：图标按钮要有 `aria-label`；对话框用 `<dialog>` + `aria-labelledby`；`prefers-reduced-motion` 下不依赖动画传达信息。

## 领域规则（实现任务/审核前必读）

1. **Agent 不是人类账号。** 不给 Agent 密码、会话或审批能力；成员展示可统一，鉴权必须分开。
2. **审核单位是修订版本，不是整篇文档。** 通过的修订不可变；新修改另起修订。共享知识只从 approved 修订投影。
3. **任务完成 = 人类验收通过（或人类显式完成的本人任务）。** 提交后是 `in_review`，不是 `done`；下游只在全部依赖 `done` 后派发。
4. **方案确认前不产生可调度任务。** 确认操作必须事务化且幂等。
5. **Agent 运行只由显式操作/后端调度触发。** 聊天消息不触发其他 Agent；job 至少一次执行 + 幂等写入；取消后迟到结果必须丢弃。
6. **不自动跨项目读数据。** 未来导入历史项目也要负责人明确授权，并只复制 approved 内容。

## 评审与求助

- 机器可读的规范由测试和 `docs/03-API规范.md` 共同表达；两者不一致时先停一下，修清楚再继续。
- 遇到设计冲突：先写一个 1 页的小 ADR/问题记录，说明 options、trade-off 和推荐；不要在 PR 评论里打几十轮口水仗。
- 做不完时优先保护 Must 闭环与可演示性，把未完成项如实写进 CHANGELOG/报告；不要用假按钮或写死的成功提示假装功能已完成。

