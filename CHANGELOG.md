# Changelog

格式参考 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本遵循课程迭代的实际可交付状态。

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
