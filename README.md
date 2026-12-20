# 同舟 · 人机协作工作台

> **AI 负责快，你负责对。**

同舟是面向课程小组的开放团队协作软件：人类成员与 AI Agent 在同一个项目空间里协作。Agent 可以拆解、调研、起草，但每一份重要产出都要经过人类的“定稿章”，才会成为团队的正式知识。

![同舟首页](docs/screenshots/landing-desktop.png)

![v1.0 项目讨论、Agent 协作与审核](docs/screenshots/project-chat.png)

![v1.0 approved-only 知识库](docs/screenshots/knowledge-base.png)

## 当前交付：v1.0 · 同舟第一个完整版本

**这是第一个可完整演示的版本。** 填写项目简报 → 在讨论中 `@项目经理 Agent` 起草任务方案 → 人类确认并分配负责人（可以是成员，也可以是调研/写作校对 Agent）→ 被分配的 Agent 在依赖解锁后自动工作，提交待审核文档修订 → 人类批准后任务完成并进入知识库。DeepSeek 真实模型与离线 Mock 可切换；Agent 永远不能审批、定稿或绕过人类闸门。

| 现在已可用（已测试） | 还没有做（按路线推进） |
|---|---|
| 账号、会话、bcrypt、HttpOnly Cookie、CSRF；项目、成员邀请/移除、负责人权限、成员隔离（v0.1） | 真实网页搜索与来源核查、更多模型、自定义 Agent 与 Agent 间调度 |
| **任务方案 + 看板**：草案编辑、环检测、确认事务、依赖阻塞、开始/提交/验收/退回/取消、任务审计（v0.2） | 修订版本对比、Markdown 预览、任务评论/未读通知、消息编辑与附件 |
| **项目简报 + 讨论 + 项目经理 Agent**：版本化简报、`@项目经理 Agent`、模拟/真实草案、运行记录（v0.3） | 多方案/方案修订历史；已开始任务的直接改派（当前需取消后新建任务） |
| **文档与修订**：一份任务一份文档；每次提交追加新修订；待审核/已批准/需修改/已被替代状态；完整历史可看（v0.4） | 真实搜索工具与引用抓取、工具调用日志、模型评测面板 |
| **人类审核闸门 + 知识库**：批准/退回、退回意见必填、通过后才完成任务；知识库只检索 approved 且未被替代的修订（v0.4） | 自定义角色模板、跨项目经同意的知识导入、开放 API、API Key |
| **多 Agent 自动派发**：调研 Agent、写作校对 Agent 可被分配任务；依赖解锁后自动开始，产出只提交待审核修订；退回后自动重试（v0.5） | 登录限流、邮箱验证、找回密码、管理员后台等生产化项 |
| **DeepSeek 真实模型 / Mock 可切换；运行控制**：暂停/恢复自动化、取消排队或运行中的 Agent 运行、失败重试 Agent、待开始任务改派；`agent_runs` 保留模型与输入输出（v0.6） | 生产部署加固、HTTPS 自动化、监控告警、真正的实时推送 |

**页面截图：** [项目讨论与 DeepSeek 项目经理 Agent](docs/screenshots/project-chat.png) · [等待审核的文档修订](docs/screenshots/documents-review.png) · [审核弹窗](docs/screenshots/document-review-dialog.png) · [全部批准后的文档](docs/screenshots/documents-approved.png) · [修订历史](docs/screenshots/document-history.png) · [approved-only 知识库搜索](docs/screenshots/knowledge-base.png) · [移动端文档](docs/screenshots/documents-mobile.png) · [多 Agent 任务看板](docs/screenshots/task-board-agent-review.png) · [Agent 起草的任务方案](docs/screenshots/task-plan-agent-draft.png) · [项目简报编辑](docs/screenshots/brief-dialog.png) · [移动端讨论](docs/screenshots/project-chat-mobile.png) · [方案编辑器](docs/screenshots/task-plan-editor.png) · [确认方案](docs/screenshots/confirm-plan-dialog.png) · [有退回与验收的看板](docs/screenshots/task-board-review.png) · [成员与概览](docs/screenshots/project-team.png)

## 立即运行（Windows）

**环境：** Go 1.26+（本机验证 1.27.3）、MySQL 8.0（本机验证 8.0.41，脚本通过 `MYSQL_HOME` 或默认路径找到安装）、现代 Edge/Chrome。**运行时不需 Node、Redis 或 Docker。** 默认 `AGENT_PROVIDER=mock` 完全离线可用；启用 DeepSeek 时需要服务器能访问 `https://api.deepseek.com`。

```powershell
# 在仓库根目录 D:\c++learning\qianwen
.\scripts\dev.ps1
```

脚本会：

1. 启动属于本仓库的独立 MySQL 实例（首次运行会在 `.local/mysql-data` 初始化，只监听 `127.0.0.1:3307`，自动创建 `tongzhou` 和 `tongzhou_test` 库及开发账号）；
2. 启动 Go 服务并自动执行数据库迁移；
3. 打开 **http://127.0.0.1:8080** 即可注册使用。

在运行窗口按 `Ctrl+C` 停止 Web 服务；开发数据库会继续运行，可用下面的命令管理：

```powershell
.\scripts\dev-db.ps1 status
.\scripts\dev-db.ps1 stop
.\scripts\dev-db.ps1 start
```

> 本机开发库（`.local/`，已被 Git 忽略）中保留了这次 v1.0 真实 DeepSeek 浏览器验收创建的演示数据：负责人 `linxia`、成员 `zhouzhou`，密码均为 `Study2026!`；项目“人工智能行业调研报告”有 v1 项目简报、8 条讨论消息、6 次全部成功的 DeepSeek Agent 运行（项目经理、调研、写作校对）、4 份文档 / 5 个修订（首次调研修订被退回、Agent 自动重试 v2 后通过）和 4 条 approved 知识，4 个任务全部 `done`。想从空库开始，可停库后删除仓库内的 `.local/mysql-data` 目录，再执行 `.\scripts\dev.ps1`。不要删除 `D:\c++learning\qianwen\.local` 以外的路径。

### 使用已有的 MySQL

不必使用脚本的隔离实例。复制 `.env.example` 为 `.env`，把 `DATABASE_DSN` 改成你的连接串，例如：

```sql
CREATE DATABASE tongzhou CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
CREATE USER 'tongzhou_app'@'127.0.0.1' IDENTIFIED BY '换成你的强密码';
GRANT ALL PRIVILEGES ON tongzhou.* TO 'tongzhou_app'@'127.0.0.1';
```

```dotenv
DATABASE_DSN=tongzhou_app:换成你的强密码@tcp(127.0.0.1:3306)/tongzhou?parseTime=true&loc=UTC&charset=utf8mb4
```

然后运行 `.\scripts\dev.ps1 -SkipDb`。库本身要先创建；表、索引和 `schema_migrations` 由程序启动时自动迁移。

### 配置项

程序直接读取环境变量；仓库根目录下可选的 `.env` 只是开发便利，**已存在的环境变量优先**，`.env` 不提交。

`AGENT_PROVIDER` 默认 `mock`（离线、确定性）。本机为这次真实模型验收创建了被 Git 忽略的 `.env`，其中 `AGENT_PROVIDER=deepseek` 与 `DEEPSEEK_API_KEY` 只供 Go 服务端读取；密钥不会下发浏览器、写入数据库或出现在响应/日志里。**任何情况下都不要把 `.env` 提交到仓库**；换成自己的 key 时直接修改本地 `.env` 即可。没有 key 或想跑离线演示时设回 `AGENT_PROVIDER=mock`。

| 变量 | 默认值（本地开发） | 说明 |
|---|---|---|
| `APP_ADDR` | `127.0.0.1:8080` | HTTP 监听地址；只在本机演示时保持回环地址 |
| `DATABASE_DSN` | `tongzhou:tongzhou_dev@tcp(127.0.0.1:3307)/tongzhou?...` | MySQL DSN；必须带数据库名。程序会固定 `parseTime`、UTC、连接时区并关闭多语句 |
| `SESSION_TTL` | `168h` | 会话有效期，1h–720h |
| `COOKIE_SECURE` | `false` | 通过 HTTPS 提供服务时改 `true`（Cookie 加 Secure，并允许 HSTS 头） |
| `BCRYPT_COST` | `12` | 生产不要调低；测试用 4 只是为速度 |
| `AGENT_PROVIDER` | `mock` | `mock` 或 `deepseek`；`deepseek` 时必须同时设置 key |
| `DEEPSEEK_API_KEY` | 空 | DeepSeek 密钥，仅服务端使用；不要提交或写进文档 |
| `DEEPSEEK_BASE_URL` | `https://api.deepseek.com` | OpenAI 兼容的 Chat Completions 基地址 |
| `DEEPSEEK_MODEL` | `deepseek-chat` | 模型名；实际返回的模型名也会记入运行输出 |
| `AGENT_REQUEST_TIMEOUT` | `90s` | 单次模型请求超时，10s–300s |

## 测试

```powershell
.\scripts\test.ps1
```

依次执行 `gofmt` 检查、`go vet ./...`、全部 Go 测试（包括真实 MySQL 的集成测试）。测试使用独立的 `tongzhou_test` 库，每个集成用例开始会清空它的业务表，**不会动开发库 `tongzhou`**。

本次交付实际运行通过的项目：v0.1–v0.3 的账号/项目/权限/任务方案/看板/依赖/审计/简报/讨论/项目经理测试全部回归通过；新增 v0.4 文档修订与审核闸门（草稿不进入知识库、退回可重提、批准后才完成任务、非法状态/权限/绕过路径被拒绝）、v0.5 多 Agent 自动派发（两个无依赖调研任务并行开始、审批逐级解锁写作/校对、退回自动重试生成同文档 v2、最终 4 份 approved 知识）、v0.6 暂停/恢复、排队与运行中取消、结果丢弃、Agent 重试和待开始任务改派，以及 DeepSeek 适配器（httptest 校验请求、JSON 解析/重试、错误不泄露 key）。另外用真实 DeepSeek key 通过应用 API 跑通“项目经理 → 并行调研 → 写作 → 终稿审核”的完整流水线（4 个任务全部 done，4 条知识）。最后用无头 Edge（Playwright）在干净库用真实 DeepSeek 跑通 v1.0 页面流程：注册/建项目/邀请 → 简报 → 讨论 @PM → AI 草案 → 分配两位调研/两位写作校对 Agent → 确认 → 自动调研 → 退回第一份修订 → Agent 自动重试 v2 → 逐级批准 → 终稿进入知识库 → 历史与知识检索 → 暂停/恢复 UI → 390 宽移动端文档/讨论。整条流程 `pageerror` 与未预期 console error 为 0。详细记录见 [05-测试与验收](docs/05-测试与验收.md)。

## 文档地图

| 文档 | 你可以从中看到 |
|---|---|
| [01 · 构想评审与 MVP 范围](docs/01-构想评审与MVP范围.md) | **对初稿 13 处不合理之处的修改**、修正后的状态机/权限矩阵/演示主线、MoSCoW 取舍、两周节奏、答辩论证 |
| [02 · 架构与数据设计](docs/02-架构与数据设计.md) | 当前模块图、认证流程、完整 E-R（账号/项目、任务域、简报/消息/运行、文档/修订/审核）、迁移规则、状态机、worker 与 DeepSeek 边界 |
| [03 · API 规范](docs/03-API规范.md) | v1.0 全部接口（含文档修订、审核、知识检索、多 Agent 派发、暂停/取消/改派/重试）的请求/响应、DTO、Cookie/CSRF 约定 |
| [04 · 架构决策记录 ADR](docs/04-ADR.md) | 为什么模块化单体/MySQL/原生前端/服务端会话，为什么先 Mock、Redis 延后、开放 API 后置 |
| [05 · 测试与验收](docs/05-测试与验收.md) | v0.1–v1.0 自动化矩阵、真实 DeepSeek 实测与浏览器验收、已知限制和后续测试门槛 |
| [CONTRIBUTING](CONTRIBUTING.md) | 分支/提交/代码规范、CSP 与转义约定、领域不变量 |
| [CHANGELOG](CHANGELOG.md) | v0.1–v1.0 各版本实际新增内容与明确未做清单 |

## 技术栈与目录

- **后端：** Go 1.26+（`go.mod` 当前要求）、标准库 `net/http` ServeMux、`go-sql-driver/mysql v1.11.0`、`golang.org/x/crypto`（bcrypt）。
- **数据库：** MySQL 8.0，迁移随进程启动自动执行；当前为 16 张业务表（账号/项目 4 + 任务域 6 + 简报/消息/Agent 运行 3 + 文档/修订/审核 3）+ `schema_migrations`。
- **前端：** 原生 HTML + CSS + ES Modules（无框架、无构建），由 Go `embed.FS` 内嵌；只打包了 Noto Serif SC 展示字体子集。
- **本地环境：** PowerShell 脚本；隔离 MySQL 实例；无 Redis。

```text
cmd/server/               进程入口、配置加载、迁移、优雅关闭
internal/config/          环境变量、可选 .env、DSN 归一化与校验
internal/auth/            bcrypt、校验规则、会话/CSRF 随机令牌
internal/database/        连接池、迁移器、单语句 SQL 迁移
internal/store/           users/sessions/projects + 任务/审计 + 简报/消息/agent_runs 的 SQL 与事务
internal/agent/           Mock + DeepSeek runner（项目经理 / 调研 / 写作校对）与轮询 agent_runs 的进程内 worker
internal/httpapi/         路由、认证中间件、错误信封、认证/项目/任务/简报/消息/运行/文档/审核/知识/控制 API
web/                      index.html、styles.css、js/（含 task-plan.js、task-board.js、project-chat.js、documents.js、knowledge.js）、字体、favicon
docs/                     PRD/评审、架构、API、ADR、测试、真实截图
scripts/                  dev-db.ps1、dev.ps1、test.ps1、字体子集重建脚本
```

## 安全与业务约束（v1.0 已实现）

- 密码 bcrypt（默认 cost 12）；密码规则显式校验、数据库不存明文；登录错误统一提示，未知账号也做一次假哈希计算。
- 随机会话令牌只以 SHA-256 摘要存库；Cookie 为 `HttpOnly`、`SameSite=Lax`，HTTPS 下可加 `Secure`；登出服务端删除会话。
- 每个会话独立 CSRF Token，所有已认证写请求必须携带；跨站 `Origin` 的写请求拒绝。
- 全部 SQL 参数化；按项目 ID 访问的接口统一经过成员校验；非成员与不存在同返 404，不泄露项目是否存在。
- 严格 CSP（无内联脚本/样式）、`nosniff`、拒绝 iframe、输入大小与 Content-Type 限制；前端对所有用户文本转义。
- **方案确认**在一个数据库事务内创建任务与任务依赖；项目行锁串行化保存/确认；重复确认幂等，不重置任务进度，不重复写审计。
- **任务状态**由后端状态机与权限检查：开始前再次确认全部前置任务已 `done`；已分配任务只有负责人能开始/提交；任何项目成员可验收通过、退回或取消。完成与已取消不可再操作；已通过的方案/任务内容不可原地改写。
- **审计与归属**：确认方案、任务开始、提交、退回、通过、取消都写审计日志并保留操作者显示名快照；审计只对项目成员可见。移除成员会自动把其负责的任务与方案项改为“待认领”。
- **项目简报**每次保存追加新版本（版本号在项目行锁下递增），不会覆盖历史；Agent 运行保存触发时的简报快照 `input_json`，之后修改简报不会改变已在进行的运行输入。
- **讨论与触发**只对项目成员开放；消息纯文本渲染并转义。只有包含 `@项目经理 Agent`（允许大小写和空格变化）的人类消息会尝试创建运行；无简报、已有草案/已确认方案或已有 queued/running 运行时返回明确的 409，且不会留下半条触发消息。
- **Agent 不是人类账号**：项目经理 / 调研 / 写作校对 Agent 没有密码、会话或审批能力，只在 `agent_runs` 中以运行身份出现。项目经理只生成草案；调研和写作校对只把产出写成 `pending` 修订；任何 Agent 都没有把任务直接置 `done` 或把修订标为 `approved` 的接口。Mock 输出明确标 `simulated: true`，DeepSeek 输出标实际返回的 `model`。
- **修订是唯一审核单位**：每次提交新增 `document_revisions`（`pending`），旧修订保留；批准后才把任务置 `done`，并把此前 approved 版本标为 `superseded`；退回必须带 1–500 字意见，任务回 `in_progress`、修订为 `changes_requested`。有文档的任务禁用旧的直接 submit/approve/reject，避免绕过审核。没有修订的“轻量任务”仍保留 v0.2 的直接验收路径，但不产生知识。
- **approved-only 知识库**：`GET .../knowledge` 只查询 `status='approved'` 且未被替代的修订，支持标题/正文关键词；默认/已替代/需修改的修订不可能命中。结果只返回短摘录与来源，全文需要项目成员在文档里查看；所有文本前端都转义。
- **多 Agent 派发**：任务可分配给内置 `research_agent` / `writing_agent`（与人类成员二选一，不能双选）。确认方案或被批准的任务解锁下游后，worker 只对“依赖全 `done`、`todo`、负责人是内置 Agent、项目未暂停”的任务自动入队并置 `in_progress`；Agent 提交 pending 修订后任务才到 `in_review` 等人类审核。退回 Agent 修订会自动排入一次重试，生成同文档新修订；失败/取消的任务可用“重试 Agent”或改派处置。
- **运行队列与控制**：MySQL `agent_runs` 记录 `queued → running → succeeded/failed/cancelled`；worker 用 `FOR UPDATE SKIP LOCKED` 认领；冲突/取消时结果丢弃；进程重启会重新排队中断的运行（已请求取消的置为 cancelled）。项目暂停自动化会阻止新派发和认领 queued 运行；`queued` 可立即取消，`running` 写入取消请求后到完成校验时丢弃结果；`failed` 的 Agent 任务可重试，`todo` 任务可改派。所有控制动作写 `audit_logs`。
- **DeepSeek 密钥与输出边界**：API key 只从环境变量/.env 读取，只在 Go 服务端的 Authorization 头里使用，绝不下发浏览器、不写入数据库/审计/响应/仓库；`.env` 已被 gitignore。模型通过服务端固定提示词与 JSON 模式调用；方案输出经过 key/长度/依赖存在性/无环校验，任务正文限制 ≤8000 字并转义展示；已批准知识在提示词中仅作为参考数据，外部/模型文本不能成为权限指令。真实模型仍不联网搜索，提示词要求对未核实的事实标“待核实”，人类审核仍是事实与质量的最终闸门。

已知有意后置：登录限流/锁定、邮箱验证、找回密码、管理员后台、生产部署拓扑与 HTTPS 自动化。**当前版本不应直接暴露到公网。**

## 下一步

**v1.0 已经完成原定的核心 Must 闭环**：人类成员 / Agent 协作、任务方案与依赖、项目经理 + 调研 + 写作校对角色、文档修订与人类审核闸门、approved-only 知识库、暂停/取消/重试/改派、审计与自动化/真实模型测试均已具备。之后可做的 Should/Could：真实网络搜索与引用追溯、更多模型与自定义 Agent、修订版本对比/Markdown 预览、任务评论与未读通知、多方案/方案修订历史、开放 API 与生产化加固（登录限流、邮箱验证、部署监控）。

## 许可证说明

本项目为课程作业，仓库代码未声明对外开源许可证。`web/assets/fonts/` 下的 Noto Serif SC 展示子集遵循 SIL Open Font License 1.1，许可证全文与来源见同目录 `OFL.txt`、`SOURCE.txt`。
