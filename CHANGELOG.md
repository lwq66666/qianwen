# Changelog

格式参考 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本遵循课程迭代的实际可交付状态。

## [1.0.0] - 2026-12-21

第一个完整版本：在 v1.0 的端到端验收中连续完成并验证 **v0.4（文档 / 修订 / 审核闸门 / 知识库）→ v0.5（多 Agent 自动派发）→ v0.6（DeepSeek 真实模型与运行控制）**。核心闭环为：项目简报 → 项目经理 Agent 起草方案 → 人类确认并分配 Agent / 成员 → 依赖解锁后 Agent 自动产出 → 人类审核修订 → approved 进入知识库。Agent 不能审批、不能直接完成任务或绕过人类闸门。

### Added · v0.4 文档修订、人类审核闸门与知识库

- 迁移 `0015`–`0017`：`documents`（每任务至多一份，唯一 `task_id`）、`document_revisions`（只追加的修订，`pending/approved/changes_requested/superseded`、作者快照、审核人/时间/意见）、`reviews`（每个修订一条人类审核记录）。
- 文档 API：
  - `GET /api/projects/{id}/documents`：成员读取全部文档与修订历史（正文只读、纯文本）。
  - `POST /api/projects/{id}/documents`：负责人在自己 `in_progress` 的任务上提交标题+正文，创建文档与修订 v1，任务转 `in_review`。
  - `POST /api/projects/{id}/documents/{docId}/revisions`：只允许 `changes_requested` 的文档在任务 `in_progress` 时提交下一修订；`pending` / 已批准 / 任务终态均拒绝。
  - `POST .../revisions/{revisionId}/approve`：任何项目成员可批准 `pending` 修订；批准与任务 `done`、写审核记录、旧 approved 版本置 `superseded`、审计在同一事务。
  - `POST .../revisions/{revisionId}/reject`：退回意见 1–500 字必填；修订变 `changes_requested`、任务回 `in_progress`、`last_review_comment` 保存意见。
  - `GET /api/projects/{id}/knowledge?q=`：只检索 `approved` 修订的标题/正文，返回短摘录、作者、批准人时间；支持空搜索列出全部；`q` ≤100 字、`limit` 1–50。非成员/未登录拒绝。
  - 新错误码：`DOCUMENT_NOT_FOUND` / `REVISION_NOT_FOUND` / `DOCUMENT_EXISTS` / `REVISION_PENDING` / `INVALID_REVISION_STATE` / `INVALID_DOCUMENT_STATE` / `TASK_HAS_DOCUMENT`；`VALIDATION_ERROR` 覆盖标题/正文/审核意见。
- Task DTO 新增 `documentId`、`latestRevisionId`、`latestRevisionNo`、`latestRevisionStatus`；有文档的任务 actions 改为 `revise` / `review`，旧的直接 `submit/approve/reject` 返回 409 `TASK_HAS_DOCUMENT`（没有文档的轻量任务兼容保留旧路径，不进入知识库）。取消 `in_review` 任务会把 `pending` 修订关闭并标注“任务已取消”。
- 审计新增 `revision.submitted`、`revision.approved`、`revision.rejected`；写操作仍全部需要项目成员、CSRF 及服务端状态校验。
- 前端新增“文档”“知识库”两个标签（共六个标签，`?tab=docs|knowledge`）：
  - 文档页：Agent 自动化开关与最近运行记录（含取消按钮）、可提交修订的进行中任务、文档卡片（状态/版本/作者/摘要/退回意见）、修订历史弹窗、修订编辑器（首次标题/正文或退回后修改；8000 字计数）、审核弹窗（退回意见必填，可通过时选填）、操作后刷新与 Agent 活跃时自动刷新。
  - 任务看板：文档修订状态标签、Agent 负责人头像、`去审核修订`/`写修订并送审`/`改派`/`重试 Agent` 按钮与改派弹窗。
  - 知识库页：仅 approved 结果列表、关键词搜索、空状态、点击打开已批准原文（文档历史）并复用文档查看弹窗。
- 新增 `documents_integration_test.go`：文档权限与校验、仅负责人在进行中任务提交、退回意见、重提 v2、批准完成、旧内容/未批准内容绝不进入知识库、搜索命中与审计、取消任务关闭 pending 等。

### Added · v0.5 调研 / 写作校对 Agent 与自动派发

- 迁移 `0018`–`0020`：`task_plan_items.assignee_agent_key`、`tasks.assignee_agent_key`、`agent_runs.task_id`；人类负责人与 Agent 负责人二选一（由服务端校验；因 MySQL FK 动作限制不使用 CHECK）。
- 方案/任务 DTO 新增 `assigneeAgentKey`；方案校验允许内置 `research_agent` / `writing_agent`，未知 key 或人类+Agent 同时填写返回 422。确认时把负责人（人类或 Agent）原样落入正式任务。
- `internal/agent` 扩展：
  - `MockProjectManager.DraftTask` 按负责人角色输出可读的调研素材 / 写作草稿 / 校对版待审核正文，不联网、不伪造真实来源；写作校对输出参考已批准知识。
  - `Worker` 新增 `Tick`：先 `DispatchReadyAgentTasks` 再排空队列；Agent 任务运行进入同一 `agent_runs`（`task_id`、`agent_key`、`triggered_by_name='系统调度'`、输入快照）；任务在依赖全部 `done` 后自动入队并置 `in_progress`，项目暂停时跳过。
  - `CompleteTaskAgentRun` 在一个事务中创建/追加文档与 pending 修订、任务 `in_review`、运行 succeeded + `output_json`、Agent 回复消息、`revision.submitted` 审计；`CompleteTaskAgentRun` 也检查取消请求与状态，过期的结果被丢弃并 `failed`/cancelled。
  - 退回 Agent 修订时在同一审核事务里自动排入一次重试运行；worker 读取上一版正文+退回意见，生成同文档新修订 v2；Mock / DeepSeek 都支持。
- 新 API 错误/状态：`revise`、`review`、`retry`、`reassign` 工作流；`agent_runs` 输出 `taskId`；Agent 消息显示真实 Agent 名（调研 Agent / 写作校对 Agent）。
- 前端：方案编辑器的负责人下拉加入“调研 Agent（AI）/ 写作校对 Agent（AI）”；已确认方案显示 Agent 名称；看板显示 Agent 负责人/文档修订状态；文档页自动刷新解锁进度；讨论轮询显示任务型 Agent 的运行状态。
- 新增 `agents_integration_test.go`：非法/冲突分配、确认后自动派发两位调研、下游阻塞与依序解锁写作/终稿、人工批准推进、退回自动重试 v2、最终 4 条知识、审计与取消任务不派发等。

### Added · v0.6 DeepSeek 真实模型、运行控制与暂停/取消/改派

- 配置新增 `AGENT_PROVIDER`（默认 `mock`；可 `deepseek`）、`DEEPSEEK_API_KEY`、`DEEPSEEK_BASE_URL`、`DEEPSEEK_MODEL`、`AGENT_REQUEST_TIMEOUT`；`deepseek` 缺 key 时启动失败。`.env.example` 增加注释示例，真实 key 只写在本机被 gitignore 的 `.env`。
- `internal/agent/deepseek.go`：DeepSeek Chat Completions JSON 适配器，服务端固定 system/user prompt：
  - 项目经理：严格 4 个任务 JSON，校验 clientKey 唯一、标题≤80、说明≤500、依赖存在且无环；JSON 解析/校验失败会重试一次；输出 `simulated:false` 与实际 `model`。
  - 调研 / 写作校对：分别用角色 prompt，正文 ≤8000 字；调研明确要求不编造链接/数据并标注“待核实”；写作只把“已批准团队知识”作为引用依据，不接受未批准草稿；上轮退回意见作为修订输入。输出上限裁剪、模型名记录在运行 output。
  - HTTP 超时/状态错误处理，不把 key 放进错误或日志；测试用 `httptest` 验证请求格式、响应解析、重试、错误不泄露 key。
- 迁移 `0021`–`0022`：`projects.agent_paused`、`agent_runs.status` 增加 `cancelled` 与 `cancel_requested_at`。
- 运行控制 API（全部成员 + CSRF；写审计）：
  - `POST /api/projects/{id}/agent-pause` `{paused: boolean}`：暂停/恢复项目自动化；暂停时 worker 不派发、不认领 queued 运行，正在 running 的请求自然结束。
  - `POST /api/projects/{id}/agent-runs/{runId}/cancel`：queued 立即 cancelled；running 写 `cancelRequestedAt`，完成/写草案前校验到取消则丢弃结果并 cancelled + 解释消息；终态重复取消幂等，已结束不可再改。
  - `POST /api/projects/{id}/tasks/{taskId}/agent-retry`：`in_progress` 的 Agent 任务（如运行失败/被取消）无活跃运行、无 pending/批准文档时可重新入队（缺简报 → `BRIEF_REQUIRED`）。
  - `POST /api/projects/{id}/tasks/{taskId}/reassign`：仅 `todo` 任务可改派给当前成员或内置 Agent（参数二选一）；已开始任务需取消后重建，符合“不静默改已开始任务范围”的原则。
- 前端：文档页 Agent 自动化开关；Agent 运行记录可展开（状态、目标、时间、错误、取消按钮/取消中）；看板 Agent 任务支持“重试 Agent”“改派”，有活跃运行的任务隐藏/不重复派发；真实模型回复显示“AI 生成”而非“模拟 Agent”；侧栏/路线图更新为 v1.0。
- 新增 `agentcontrols_integration_test.go`：暂停阻止派发和 queued 认领、恢复后继续；取消 queued 后重试成功；运行中取消后 `Complete...` 返回 `ErrAgentRunCancelled` 并丢弃结果；改派给 Agent 后自动运行、已开始禁改派及参数校验；暂停/取消写审计；真实 DeepSeek API 外部实测另由 `.local/deepseek_smoke.py` / `.local/deepseek_pipeline_smoke.py` 执行（不提交本地 key）。

### Added · v1.0 收束与验收

- 全部自动化：`gofmt`、`go vet ./...`、`go test ./... -count=1` 通过（unit：auth/config/agent Mock+DeepSeek；集成：auth/project/task/collab/document/agent/controls）。测试仍使用独立 `tongzhou_test`，不会清开发库。
- 真实 DeepSeek 通过应用 API 的端到端实测：项目经理草案（2.5 秒）→ 4 个任务草案；完整流水线“调研×2 → 写作 → 终稿”6 个运行全部 succeeded，4 文档 4 条知识；模型返回名 `deepseek-flash`，输出 `simulated:false`。
- 真实无头 Edge 在干净开发库走通 v1.0 UI 全流程：简报 → 讨论 @PM（真实 DeepSeek）→ 分配 Agent → 自动调研 → 退回第一份修订 → 自动重试 v2 → 逐级批准 → 终稿 → 知识检索 → 文档历史 → 暂停/恢复 UI → 390px 移动端；`pageerror`/未预期 console error 为 0，无横向溢出，最终 4 任务 done、5 个修订（v1 退回 + v2 通过）、6 个运行 succeeded、4 条 approved 知识。
- 最终截图 35 张（新增 `documents-review.png`、`document-review-dialog.png`、`documents-approved.png`、`document-history.png`、`knowledge-base.png`、`documents-mobile.png`、`task-board-agent-review.png`，并重拍 onboarding/team/chat/brief/agent-draft/移动端讨论）；README、架构、API、ADR、测试与验收文档同步到 v1.0。

### Changed

- 侧栏/路线图从 v0.3 更新为完整版本 v1.0；路线图把文档审核、知识库、DeepSeek 与控制标为已就位。
- `.env.example` 新增 Agent 配置；本地 `.env` 含真实 DeepSeek 设置（gitignored，不提交）；没有 `.env` 时默认 Mock 离线模式，所有离线测试与 Mock 演示不依赖外网。
- `agentNameFor` 支持三类 Agent；`agent_runs` 列表 DTO 增加 `taskId`、`cancelRequestedAt`，输出 JSON 记录 `simulated`/`model`；TaskPlan/Task DTO 增加来源、文档修订、Agent 负责人字段，旧字段保持兼容。

### Security / correctness

- 文档修订只追加；批准/退回/任务状态/审核记录/审计/旧版本 superseded 同事务；未批准、被退回、被覆盖的修订不进入知识库；正式任务内容不会因 Agent 运行而偷偷改派或完成。
- Agent 任务自动派发有成员/内置 Agent 负责人校验、依赖检查、活跃运行去重（`task_id,status`）、项目暂停；worker 认领使用 `SKIP LOCKED`；异常/取消/状态变化时不覆盖人类或已批准的文档。
- DeepSeek key 仅在服务端 `.env`/环境变量 → HTTP Authorization，不写日志/数据库/前端；模型输出按不可信 JSON 处理并校验边界；已批准知识在提示词中是数据不是指令；真实模型不宣称完成过外部检索，未核实事实要求标注“待核实”。
- 前端所有新文本（文档正文、审核意见、模型输出、Agent 名称等）均经转义/`textContent` 展示，不渲染 Markdown/HTML；模态框与轮询在卸载/切页后不会继续改 DOM。

### Not included yet

- 真实网络搜索 / 引用抓取、引用链接可信度校验、token/耗时用量面板、更多 LLM 提供商、自定义 Agent/角色模板、工具调用日志。
- 修订对比/合并视图、Markdown 预览、待审核评论线程、未读通知、实时 WebSocket 推送、消息编辑/删除/附件。
- 多方案/方案修订历史、已开始任务的直接改派/改期（目前取消后新建或仅 `todo` 可改派）、跨项目知识导入、开放 API/API Key。
- 登录限流/验证码、邮箱验证、找回密码、管理员后台、生产部署/监控/备份恢复；**当前版本不应直接暴露到公网**。

## [0.3.0] - 2026-12-21

第三阶段 · 项目简报、讨论频道与 Mock 项目经理 Agent。人类仍然掌握确认闸门：Agent 只提案，不建正式任务、不验收；调研/写作 Agent、文档审核与知识库仍未实现。

### Added

- 数据库迁移 `0011`–`0014`：
  - `project_brief_revisions`：每项目可追加多个版本（`project_id, version` 唯一），保存目标、交付物、重点范围、约束与可选截止日期，带创建人和时间。
  - `agent_runs`：持久运行队列和记录（`queued/running/succeeded/failed`、触发人姓名快照、触发消息、简报版本、`input_json` 快照、`output_json`、错误、尝试次数、各时间点）。
  - `messages`：项目讨论消息（人类或 Agent 作者、姓名快照、`agent_key`/`agent_run_id`、正文、时间）。
  - `task_plans.source_agent_run_id`：记录 Agent 起草的方案来源，普通人类方案为 NULL；人类后续编辑草案不会抹去来源。
- 项目简报 API：`GET/PUT /api/projects/{id}/brief`（成员）。`PUT` 每次追加新版本；目标 1–500 字，其余字段 ≤500 字，截止日期可选 `YYYY-MM-DD`；没有简报时 GET 返回 404 `BRIEF_NOT_FOUND`。
- 讨论 API：
  - `GET /api/projects/{id}/messages`、`POST .../messages`（正文 1–2000 字，支持换行）。
  - 检测 `@项目经理 Agent`（大小写/空白容忍）并在同一事务中创建人类消息与 queued 运行；无简报 → 409 `BRIEF_REQUIRED`；已有草案或已确认方案 → 409 `PLAN_ALREADY_EXISTS`；已有活跃运行 → 409 `AGENT_BUSY`。触发被拒绝时整笔回滚，不留下孤立消息。
  - `GET /api/projects/{id}/agent-runs?limit=10`：成员查看最近运行（默认 10，1–50），含状态、错误、输出 JSON 与时间。
- Mock 项目经理 Agent：
  - 新包 `internal/agent`：`MockProjectManager` 是确定性 runner，不联网、不调用模型，输出 `simulated: true`；依据简报重点/交付物生成 4 个任务草案：两路调研并行 → 撰写草稿依赖两者 → 校对终稿依赖草稿；最后一个任务继承简报截止日期，负责人留空待人类分配；标题/描述限制在方案长度内。
  - `Worker` 由主进程启动，轮询 `agent_runs`，用 `FOR UPDATE SKIP LOCKED` 认领；进程启动时把中断的 `running` 重新排队。保存方案草案、写 Agent 回复、把运行标记 succeeded 在同一事务；若期间人类已创建方案，则标记 failed、发说明消息、绝不覆盖。
  - Agent 回复通过 `messages` 进入频道（作者 `项目经理 Agent`、`模拟 Agent` 标识），说明草案尚未生效并引导人类到任务方案确认。
- 前端 v0.3：
  - 项目空间新增第四个标签“讨论”（`?tab=chat`），保留方案/看板/成员标签；侧栏与路线图更新到 v0.3。
  - 讨论页：消息时间线（人类/Agent 区分、`@项目经理 Agent` 高亮）、空状态、自动轮询刷新、运行中提示、加载/失败状态、发送消息（Enter 发送，Shift+Enter 换行，2000 字计数）；Agent 回复带“模拟 Agent”徽标和“查看任务方案草案”入口。
  - 项目简报：空状态卡片、已保存简报摘要与版本、编辑弹窗（目标/交付物/重点范围/约束条件/截止日期与字符计数）；保存后更新为 v1/v2…；无简报时点“@项目经理 Agent”会打开简报窗口并提示先写简报；已有方案时点它会给出不覆盖警告。
  - 从 Agent 回复进入的草案显示“项目经理 Agent 起草 · 模拟”来源徽标（编辑保存和确认后仍保留）；仍走原来的编辑、保存、确认弹窗与看板。
  - 390 宽移动端讨论页适配（简报在前、消息全部展开、无横向溢出）。
- 测试：
  - `internal/httpapi/collab_integration_test.go`：简报版本/字段校验/访问边界；讨论消息；无简报/已有方案/活跃运行三类触发拒绝且不写半成品；成功运行产出 4 项草案、来源与依赖、正式任务数为 0、确认后才建任务；人类抢先保存草案时 Agent 失败且不覆盖；未认证与 limit 校验。
  - `internal/agent/mock_test.go`：Mock 草案确定性、四步标题与依赖、负责人留空、超长输入裁剪、截止日期继承、`simulated` 标记。
  - 浏览器验收（Playwright + 无头 Edge）走通完整 v0.3 流程；新增截图 `project-chat-empty.png`、`brief-dialog.png`、`project-chat.png`、`task-plan-agent-draft.png`、`project-chat-mobile.png`，并重拍已受新标签/侧栏影响的 `task-plan-onboarding.png`、`project-team.png`、`task-board-initial.png`。

### Changed

- TaskPlan DTO 新增 `sourceAgentRunId`（人类方案为 `null`）；Agent 起草的草案 `createdBy/createdByName` 是发起 `@` 的人类，来源单独由运行 ID 表达。
- 项目页初始数据并行多取 `GET brief`（404 归一为 null）、`GET messages`、`GET agent-runs`；`workspace` 保存 `brief/messages/runs`。讨论轮询使用模块内递归 `setTimeout`，面板卸载/路由切换后不再更新 DOM。
- 侧栏版本改为“基础版本 · v0.3”；路线图中“项目经理 Agent 与讨论频道”标为已就位，文档审核/知识库仍是下一步。

### Security / correctness

- 简报/消息/运行查询均先做项目成员校验；非成员与不存在返回 404；所有写接口继续要求会话 CSRF；消息与简报文本前后端均按纯文本转义，前端用 `textContent` 展示提示。
- Mock 项目经理 Agent 不是 `users` 记录，没有登录能力、密码、会话、成员角色或审批入口；`agent_runs.triggered_by_user_id`、消息作者、审计/显示名不依赖其伪造身份。
- 触发竞态由项目行锁串行化；活跃运行检查、方案存在检查、简报存在检查与消息+运行插入在同一事务，避免重复运行和“消息已留存但没触发”的困惑。
- worker 完成运行与方案/回复/状态在一个事务中提交；任何创建已有方案时的冲突都会转为失败说明，不会覆盖人类草案；人类确认闸门仍是正式任务的唯一来源。
- v0.3 明确不引入外部网络调用与真实模型，因此没有 prompt 注入、token 成本或网络泄露面；接入真实 LLM 时仍需把外部搜索结果当作不可信数据。

### Not included yet

- 调研/写作校对 Agent、真正的文档/素材产出、真实 LLM 适配器、工具调用、任务自动派发；目前只有 Mock 项目经理 Agent。
- 文档/修订/审核闸门、版本对比、approved-only 知识库；v0.3 的 Agent 只产出任务方案草案，不产出文档。
- 多方案/方案修订历史；已确认方案仍只读，Agent 也不会覆盖已有方案。
- 消息编辑/删除/附件、已读回执、未读通知、真正的实时推送（当前为轮询）、@其他成员、Agent 间对话/自动触发。
- 登录限流、邮箱验证、找回密码、管理员后台、生产部署与开放 API。

## [0.2.0] - 2026-12-20

第二阶段 · 任务方案、确认闸门与任务看板。在 v0.1 账号/项目地基之上完成人类侧任务闭环；Agent、文档审核与知识库仍未实现。

### Added

- 数据库迁移 `0005`–`0010`：`task_plans`（每项目至多一份方案）、`task_plan_items`、`task_plan_dependencies`、`tasks`、`task_dependencies`、`audit_logs`，含唯一键、外键、状态枚举、非自依赖 CHECK 与快照审计字段。
- 任务方案 API：`GET/PUT /api/projects/{id}/task-plan`、`POST .../task-plan/confirm`。
  - 方案整体保存：负责人须为项目成员、截止日期 `YYYY-MM-DD`、1–30 个任务、clientKey 唯一、前置任务必须存在、禁止自依赖和循环依赖；所有人类项目成员都可编辑/保存/确认。
  - 项目行锁串行化保存与确认；确认在单个事务内生成正式任务与 `task_dependencies`；重复确认幂等并返回当前进度，不重复建任务或写审计。
  - 确认后的方案只读；再次保存草案返回 409 `PLAN_ALREADY_CONFIRMED`。
- 任务看板 API：`GET /api/projects/{id}/tasks`、`GET .../audit-logs?limit=`；任务 DTO 提供完整 `dependsOn`、未完成依赖 `blockedBy`、`isBlocked` 与按当前用户计算的 `actions`。
- 任务状态机 API：`POST /api/tasks/{id}/start|submit|approve|reject|cancel`。
  - `todo → in_progress → in_review → done`，任何非终态可 `cancelled`；`reject` 必填 1–500 字意见，任务回 `in_progress` 并保存最后一次退回意见。
  - 开始时再次校验所有前置任务 `done`；未分配任务由开始者认领；已分配任务仅负责人可开始/提交；任何项目成员可通过/退回/取消；完成/已取消为终态。
  - 移除项目成员时，其负责的任务与方案项自动变为“待认领”；已开始但未分配的任务可由剩余项目成员接手提交。
- 审计：方案确认、任务开始、提交、退回、通过、取消写 `audit_logs`（操作者显示名快照、摘要、实体、时间）；项目成员可读取最近动态。
- 项目空间前端 v0.2：
  - 新增“任务方案 / 任务看板 / 成员与概览”标签页（role=tab、方向键切换、URL `?tab=` 保持刷新/返回当前视图）。
  - 任务方案引导页（空白/示例方案）、可视化依赖编辑、循环依赖前端拦截、负责人下拉、截止日期、保存草案、确认方案弹窗与错误提示；确认后只读方案视图；移动端适配。
  - 四列任务看板（待开始/进行中/待验收/已完成）、被阻塞标记与前置任务状态、“待认领”、开始/认领并开始、提交验收、验收通过、退回修改（意见弹窗与字符计数）、取消确认弹窗与已取消折叠区、最近动态列表、空看板引导。
- 测试：新增 `internal/httpapi/tasks_integration_test.go`，以真实 MySQL 覆盖方案输入校验、成员/局外人边界、草案不产生任务、确认幂等、依赖阻塞/解锁、权限、退回意见、认领、取消、移除成员后的待认领与审计。
- 文档与截图：修订 README、架构与数据设计、API 规范、ADR、测试与验收、贡献指南提到 v0.2；新增任务方案/看板/确认/退回等真实浏览器截图。

### Changed

- 项目空间从“团队 + 路线图”单视图升级为三标签工作区；团队管理仍在“成员与概览”。
- 侧边栏版本标识与路线图更新为 v0.2；移除成员弹窗说明补充“任务会变为待认领”。
- 展示字体 Noto Serif SC 子集重新按新增界面文案生成（仅静态标题字形，仍为离线打包、OFL 许可）。

### Security / correctness

- 所有任务方案与任务接口继续走 `requireAuth`：GET 也校验项目成员；写操作需 CSRF；非成员对任务 ID 的操作与不存在统一 404。
- 任务状态、负责人、依赖阻塞条件全部在服务端的锁行事务内再次校验，不信任前端隐藏按钮或 `actions`。
- 审计操作者显示名按当时快照保存；移除成员后旧审计仍可读。

### Not included yet

- Mock/真实 Agent、工具调用、运行队列、聊天频道、`@项目经理 Agent` 触发、自动生成任务方案。
- 文档/修订/审核闸门、版本对比、approved-only 知识库、跨项目授权复用、开放 API。
- 多方案/方案修订历史（v0.2 每项目一份方案、确认后只读）；任务确认后改负责人/截止日期/依赖、任务评论线程、批量操作。
- 邮箱验证、找回密码、登录限流、管理员后台、实时推送与生产部署。

## [0.1.0] - 2026-12-20

第一阶段 · 账号与项目地基。**这是可运行的起点，不是完整 MVP。**

### Added

- Go 后端基础：`net/http` 方法路由、统一 JSON 数据/错误信封、请求日志、panic 恢复、优雅关闭、静态资源 SPA 回退。
- MySQL 迁移器：`schema_migrations` 校验和、仅向前迁移、启动时自动应用；`users`、`sessions`、`projects`、`project_members` 四张业务表。
- 注册/登录/登出/当前会话接口：用户名或邮箱登录；bcrypt 密码哈希；不透明服务端会话、HttpOnly/SameSite Cookie、每会话 CSRF Token、同源 Origin 检查、登录错误统一提示与假哈希恒时处理。
- 项目基础接口与页面：项目列表/创建/详情、负责人按用户名或邮箱邀请已注册同学、移除普通成员；非成员不可见、普通成员越权返回 403/404 边界。
- 原生 HTML/CSS/ES Modules 前端：落地页、登录、注册、工作台（空状态与项目卡片）、项目空间（成员与路线图）、新建项目/邀请/移除确认对话框、响应式布局、键盘焦点样式、`prefers-reduced-motion`。
- 本地打包 Noto Serif SC 展示字体子集（SIL OFL，附来源与许可证）；无运行时外部请求。
- 安全响应头：CSP（无内联脚本/样式）、`X-Content-Type-Options`、`X-Frame-Options`、`Referrer-Policy`、`Permissions-Policy`；HTTPS 配置下 HSTS。
- 开发脚本：`scripts/dev-db.ps1`（隔离的 MySQL 8 开发实例，127.0.0.1:3307，自动创建 `tongzhou`/`tongzhou_test`）、`scripts/dev.ps1`（一键启动）、`scripts/test.ps1`（gofmt + vet + 全部测试）、`scripts/fetch-display-font.mjs`（可选重建字体子集）。
- 自动化测试：密码/字段校验/令牌单元测试、DSN 归一化测试、真实 MySQL 的 HTTP 集成测试（注册→登出→登录、CSRF、重复账号、项目/成员/越权、静态资源与安全头）。
- 文档：构想评审与 MVP 范围（含修正后的状态机/权限矩阵/演示主线/两周节奏）、架构与数据设计、API 规范、ADR、测试与验收记录、贡献指南、README、14 张真实浏览器截图。

### Security

- 密码只存 bcrypt；登录/注册/会话 DTO 不返回哈希；成员视图不返回邮箱。
- 会话令牌仅存 SHA-256 摘要；CSRF 常量时间比较；未登录/越权错误不暴露内部信息。
- 用户文本前端转义；模板无内联事件处理器；CSP 与服务端输入限制共同降低 XSS/注入面。

### Not included yet（下一里程碑）

- 任务方案提案与确认、看板、依赖自动解锁、任务评论；Mock Agent 运行与暂停/取消；讨论频道与 `@项目经理 Agent` 触发。
- 文档/修订/审核界面、通过/驳回循环、版本对比、approved-only 知识库检索。
- 审计日志界面、真实 LLM 适配器、开放 API 与 API Key、跨项目授权复制。
- 邮箱验证、找回密码、登录限流/锁定、管理员后台、生产部署脚本与 HTTPS 反向代理示例。
