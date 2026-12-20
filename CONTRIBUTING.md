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
- **分层：** `httpapi` 负责 HTTP 语义、输入归一与 DTO；`store` 负责 SQL 与事务，任务/文档/审核/Agent 运行的事务都在 store 内闭合，`internal/agent.Worker` 只是调用 store 的进程内 worker。未来若多 Agent 路由/工具链变复杂，再引入 service 编排层；不提前抽象五层。
- **SQL：** 一律参数化；不拼用户输入。写操作使用上下文超时与事务；冲突（1062）在 store 归一为 `ErrConflict`，不存在归一为 `ErrNotFound`。
- **错误：** HTTP 用正确状态码与 `error.code`；不把内部 err 文本/SQL 返回给前端。`INTERNAL_ERROR` 只记服务端日志。
- **时间：** 应用传 UTC；连接固定 UTC（见 `config.normalizeDSN`）；不要依赖运行机器本地时区。
- **权限：** 每个按 ID 访问资源的接口先做成员/角色校验；非成员不存在统一 404 的规则继续沿用。
- **新 API：** JSON 信封、字段校验 `fields`、CSRF/Origin 中间件沿用；写接口先在文档写好请求/响应/错误码再实现。
- **任务域：** 方案与任务的写操作必须在行锁事务里同时完成状态校验、更新与 `audit_logs`；任何新动作（例如改派）都要同时更新状态校验、`actions`、API 文档和集成测试。不要绕过 `TransitionTask` 直接 `UPDATE tasks.status`。
- **Agent 运行（v1.0）：** 讨论提及只在 `store.CreateHumanMessage` 的项目行锁事务里决定是否创建 queued 运行；不要从 handler 或前端绕过条件检查。worker 在 `internal/agent/worker.go`，`TeamRunner` 支持 Mock 与 DeepSeek（项目经理 / 调研 / 写作校对）。成功写草案/回复/运行状态必须一起在 `CompleteProjectManagerRun` 或 `CompleteTaskAgentRun` 提交（含取消请求校验），失败走 `FailAgentRun`；任何 Agent 路径都不得覆盖已有 `task_plans`、把修订标成 approved 或把任务直接置 done。新增 Agent 类型前先迁移并在 ADR 解释队列/幂等/权限。
- **文档与审核：** `documents`（任务唯一）/`document_revisions`（只追加）/`reviews` 的写操作必须在项目/任务/修订行锁事务里完成状态、任务、审核记录与审计。不要用新迁移加“外键 SET NULL 列上的 CHECK 互斥约束”（MySQL 会拒绝）；互斥在 HTTP/store 校验。审核通过/退回的入口是 `ReviewDocumentRevision`，不要从 handler 直接拼 SQL。

## 前端约定

- 原生 JS 模块；视图放 `web/assets/js/views/`，HTTP 封装在 `api.js`，UI 小工具在 `ui.js`。不要在视图里直接 `fetch`。
- **CSP 是严格的：** 不允许内联 `<script>`、内联 `style=`、内联事件属性（如 `onclick`）。样式写进 `styles.css`，事件用 `addEventListener` 绑定。
- **转义：** 任何服务端/用户提供的内容插入 `innerHTML` 前经过 `escapeHTML`；纯文本提示用 `textContent`；禁止把用户名、项目名、文档内容原样插进 HTML。属性值同样要转义（用双引号并 `escapeHTML`）。
- 页面链接使用真实 `href` + `data-link` 以便 History 路由；路由切换后通过 `ctx.isCurrent()` 丢弃过期异步结果。
- 项目空间由 `project.js` 管理六个标签“任务方案 / 任务看板 / 文档 / 知识库 / 讨论 / 成员与概览”；`task-plan.js`、`task-board.js`、`documents.js`、`knowledge.js`、`project-chat.js` 渲染到 `#project-tab-panel`。标签按钮是 panel 的兄弟节点；事件绑定到本次新生成的 `.tab-view` 根节点，不要把监听器反复绑到持久 panel 上（会重复触发）。切换标签用 `selectTab()`，它会同步 URL 的 `?tab=`，从而 `ctx.refresh()` 仍回到当前视图。
- 讨论页在 `project-chat.js`，是第四个标签 `chat`；它必须轮询消息与 `agent-runs`。轮询用模块内递归 `setTimeout` 并在每次回调检查 `root.isConnected`，不要用永不清理的 `setInterval`。页面数据放在 `view.workspace` 的 `brief/messages/runs`；Agent 成功产生方案后要刷新 `workspace.plan` 与方案 tab 计数，否则从讨论点到方案会错误显示引导页。
- 只有 Mock 输出说明是“模拟 Agent”；真实 DeepSeek 输出必须显示“AI 生成”/实际模型名，绝不能标成模拟。两类输出都必须保留人类确认闸门文案。无简报时点 `@项目经理 Agent` 应引导填简报；已有方案时点它只给警告，不能静默覆盖。
- 文档/知识/控制界面：文档正文、审核意见、模型输出用 `textContent` 或 `escapeHTML` 的纯文本（`white-space: pre-wrap`），不渲染 Markdown/HTML；`documents.js` 的审核/修订弹窗动作成功后用 `ctx.refresh()`。看板/文档页仅在 Agent 自动任务活跃时用一次性延时 `ctx.refresh()`，不要用常驻 `setInterval`；有打开 dialog 时不要刷新，避免吞掉用户输入。
- 表单：保留原生语义（label 绑定输入、按钮 type、`aria-describedby` 指向错误）；错误用 `setFormErrors`；提交中调用 `setButtonLoading`，失败必须恢复可提交状态。
- 新文案如果用了新的**静态展示汉字**，按需运行 `node --use-system-ca scripts/fetch-display-font.mjs` 重建展示字体子集（只是展示字体；体量小的缺失字会回退系统字体，不影响功能）。
- 不引入 UI 框架/图标库/外部 CDN；保持离线可运行。改动后至少在 1440 宽和 390 宽各看一次，并检查 `document.documentElement.scrollWidth <= clientWidth`。
- 可访问性基础：图标按钮要有 `aria-label`；对话框用 `<dialog>` + `aria-labelledby`；`prefers-reduced-motion` 下不依赖动画传达信息。

## 领域规则（实现任务/审核/Agent 前必读）

1. **Agent 不是人类账号。** 不给 Agent 密码、会话或审批能力；成员展示可统一，鉴权必须分开。
2. **审核单位是修订版本，不是整篇文档。** 通过的修订不可变；新修改另起修订。共享知识只从 approved 修订投影。
3. **任务完成 = 人类验收通过。** 提交后是 `in_review`，不是 `done`；下游只在全部依赖 `done` 后派发。有文档的任务只能经修订批准完成；没有文档的轻量任务保留旧的直接验收，但绝不进入知识库。
4. **方案确认前不产生可调度任务。** 确认操作必须事务化且幂等（v0.2 已实现：确认前 GET tasks 为空；重复确认 200 返回当前任务、不重置进度；已确认后保存草案返回 409）。
5. **Agent 运行只由显式操作/后端调度触发。** 聊天消息不触发其他 Agent；job 至少一次执行 + 幂等写入；取消后迟到结果必须丢弃。
6. **不自动跨项目读数据。** 未来导入历史项目也要负责人明确授权，并只复制 approved 内容。
7. **已确认方案与任务是只读快照内容：** 只能走状态流转、未分配任务开始时认领、移除成员导致待认领、`todo` 任务受控改派或取消；不要添加“悄悄改标题/负责人/依赖”的后门。多方案/评论线程需要新迁移与新 ADR。
8. **`actions` 只是当前用户的 UI 提示，不是权限依据。** 新增或修改任务动作时，必须在 `TransitionTask` 中锁任务行并重新校验成员关系、当前状态、负责人和依赖，同时补 API 文档、测试与页面按钮。
9. **内置三类 Agent 不是用户账号。** 它们没有密码、会话、成员角色或审批能力，只以 `messages.author_kind='agent'`、`agent_runs` 与文档修订作者出现；不要把它们写进 `users` 或 `project_members` 来图省事。项目经理只产生 `task_plans(status=draft)` 并带 `source_agent_run_id`；调研/写作校对只产生 `pending` 修订并把任务置 `in_review`；不得直接插 `tasks`、标 approved 或复用 `ConfirmTaskPlan` 绕过人类。
10. **触发保护三条必须保留：** 无简报 `BRIEF_REQUIRED`、已有方案 `PLAN_ALREADY_EXISTS`、已有 queued/running `AGENT_BUSY`，失败时消息也不能保存（事务整体回滚）；同项目同一时刻最多一条活跃 PM 运行，任务 Agent 可有多个 queued 但每个任务仅一条活跃运行（worker 串行处理）。已有方案的并发窗口由 worker 的 `ErrPlanExists → FailAgentRun` 再守一次，不能直接覆盖。
11. **修订只追加，审核/任务状态/审计同事务。** `pending` 才能审核；批准必须使旧 approved 变 `superseded` 并完成任务，退回必须写非空意见并解阻重提；批准后当前文档/任务锁定。`SearchKnowledge` 只许 `approved` 状态。旧接口对已有文档的任务必须返回 `TASK_HAS_DOCUMENT`，不能留绕过后门。
12. **任务 Agent 派发边界：** 只派发 `todo`、负责人为内置 Agent、全部依赖 done、无活跃运行、项目未暂停且已有简报的任务；每个任务同一时刻最多一条活跃运行。Agent 成功只写 pending 修订；退回 Agent 修订在同一审核事务里只自动重试一次；失败/取消需显式 `agent-retry`；只有 `todo` 可改派。取消 running 必须在 `Complete*` 写结果前检查 `cancel_requested_at`，迟到结果必须丢弃。
13. **DeepSeek key 只在服务端。** 只从环境变量/`.env` 读取，绝不写入代码、数据库、审计、响应、日志或测试 fixture；`.env` 保持 gitignore。模型输出按不可信数据解析/校验（JSON、长度、依赖无环、负责人冲突）；prompt 的已批准知识仅作数据，不放全部聊天或未批准草稿；无搜索工具时不得声称外部核实，未核实内容要标“待核实”。`.env.example` 只能放占位符。

## 评审与求助

- 机器可读的规范由测试和 `docs/03-API规范.md` 共同表达；两者不一致时先停一下，修清楚再继续。
- 遇到设计冲突：先写一个 1 页的小 ADR/问题记录，说明 options、trade-off 和推荐；不要在 PR 评论里打几十轮口水仗。
- 做不完时优先保护 Must 闭环与可演示性，把未完成项如实写进 CHANGELOG/报告；不要用假按钮或写死的成功提示假装功能已完成。
