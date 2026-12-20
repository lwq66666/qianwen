# 同舟 · 人机协作工作台

> **AI 负责快，你负责对。**

同舟是面向课程小组的开放团队协作软件：人类成员与 AI Agent 在同一个项目空间里协作。Agent 可以拆解、调研、起草，但每一份重要产出都要经过人类的“定稿章”，才会成为团队的正式知识。

![同舟首页](docs/screenshots/landing-desktop.png)

![v0.2 任务看板](docs/screenshots/task-board.png)

## 当前交付：v0.2 账号、项目与任务闭环地基

v0.2 在 v0.1 的账号/项目/成员之上，完成了**任务方案 → 人类确认 → 正式任务看板 → 依赖阻塞 → 开始/提交/验收/退回/取消**这一整段人工协作流程。这是可运行、可测试的阶段版本，不是完整成品；Agent 队友、聊天触发、文档审核与知识库仍在 [MVP 路线](docs/01-构想评审与MVP范围.md) 中。

| 现在已可用（已测试） | 还没有做（按路线推进） |
|---|---|
| 账号、会话、bcrypt 密码、HttpOnly Cookie、CSRF、同源/Security Headers | 项目经理 / 调研 / 写作 Agent 与运行记录（Mock 优先） |
| 项目、成员邀请/移除、负责人权限、成员视角隔离 | 聊天频道与 `@项目经理 Agent` 触发任务方案/运行 |
| **任务方案**：草案整体保存、负责人、截止日期、前置依赖、环检测、载入示例、确认生效 | 文档修订、版本对比、待审核/通过/驳回、审核闸门 |
| **任务看板**：待开始/进行中/待验收/已完成；未分配任务认领、开始、提交、验收、退回修改、取消 | 只收录 approved 版本的知识库检索、开放 API |
| 依赖阻塞计算与原因展示；移除成员后相关任务/方案项变为待认领；最近动态（审计） | 邮箱验证、找回密码、登录限流、管理员后台等生产化项 |

**页面截图：** [登录](docs/screenshots/login-desktop.png) · [注册](docs/screenshots/register-desktop.png) · [空工作台](docs/screenshots/dashboard-empty.png) · [任务方案引导](docs/screenshots/task-plan-onboarding.png) · [方案编辑器](docs/screenshots/task-plan-editor.png) · [确认方案](docs/screenshots/confirm-plan-dialog.png) · [初始任务看板](docs/screenshots/task-board-initial.png) · [有进度、退回意见与阻塞的看板](docs/screenshots/task-board-review.png) · [移动端看板](docs/screenshots/task-board-mobile.png) · [成员与概览](docs/screenshots/project-team.png)

## 立即运行（Windows）

**环境：** Go 1.26+（本机验证 1.27.3）、MySQL 8.0（本机验证 8.0.41，脚本通过 `MYSQL_HOME` 或默认路径找到安装）、现代 Edge/Chrome。**运行时不需 Node、Redis 或 Docker。**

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

> 本机开发库（`.local/`，已被 Git 忽略）中保留了这次浏览器验收创建的演示数据：负责人 `linxia`、成员 `zhouzhou`，密码均为 `Study2026!`；项目“人工智能行业调研报告”已确认任务方案并生成 4 个任务，演示了进行中、已完成、被阻塞、已取消等状态。想从空库开始，可停库后删除仓库内的 `.local/mysql-data` 目录，再执行 `.\scripts\dev.ps1`。不要删除 `D:\c++learning\qianwen\.local` 以外的路径。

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

| 变量 | 默认值（本地开发） | 说明 |
|---|---|---|
| `APP_ADDR` | `127.0.0.1:8080` | HTTP 监听地址；只在本机演示时保持回环地址 |
| `DATABASE_DSN` | `tongzhou:tongzhou_dev@tcp(127.0.0.1:3307)/tongzhou?...` | MySQL DSN；必须带数据库名。程序会固定 `parseTime`、UTC、连接时区并关闭多语句 |
| `SESSION_TTL` | `168h` | 会话有效期，1h–720h |
| `COOKIE_SECURE` | `false` | 通过 HTTPS 提供服务时改 `true`（Cookie 加 Secure，并允许 HSTS 头） |
| `BCRYPT_COST` | `12` | 生产不要调低；测试用 4 只是为速度 |

## 测试

```powershell
.\scripts\test.ps1
```

依次执行 `gofmt` 检查、`go vet ./...`、全部 Go 测试（包括真实 MySQL 的集成测试）。测试使用独立的 `tongzhou_test` 库，每个集成用例开始会清空它的业务表，**不会动开发库 `tongzhou`**。

本次交付实际运行通过的项目：原有注册/登录/登出、会话/CSRF、项目/成员/权限测试全部保留并通过；新增任务方案 CRUD 校验（空方案、标题、截止日期、成员负责人、依赖不存在/自依赖/环）、确认幂等与事务生成任务、依赖阻塞与解锁、未分配认领、负责人权限、提交/退回意见/重新提交/通过、取消、移除成员后的待认领、审计日志等 MySQL 集成测试。另用无头 Edge（Playwright）走通 v0.2 的完整页面流程：注册→建项目→邀请→任务方案引导/示例/修改负责人/环依赖拦截/保存→确认方案→四列看板→成员开始/提交→负责人退回并填写意见→成员重新提交→负责人验收→开始任务 1→移动端看板与方案。1440 与 390 宽度均无横向溢出，未出现未预期控制台错误；取消任务弹窗另外做了真实浏览器检查。详细记录与后续测试门槛见 [05-测试与验收](docs/05-测试与验收.md)。

## 文档地图

| 文档 | 你可以从中看到 |
|---|---|
| [01 · 构想评审与 MVP 范围](docs/01-构想评审与MVP范围.md) | **对初稿 13 处不合理之处的修改**、修正后的状态机/权限矩阵/演示主线、MoSCoW 取舍、两周节奏、答辩论证 |
| [02 · 架构与数据设计](docs/02-架构与数据设计.md) | 当前模块图、认证流程、完整 E-R（含任务方案/任务/依赖/审计）、迁移规则、任务状态机、审核闸门/调度目标设计、安全边界 |
| [03 · API 规范](docs/03-API规范.md) | v0.2 全部接口（含任务方案、确认、任务看板、状态流转、动态）的请求/响应/错误码、DTO、Cookie/CSRF 约定 |
| [04 · 架构决策记录 ADR](docs/04-ADR.md) | 为什么模块化单体/MySQL/原生前端/服务端会话，为什么先 Mock、Redis 延后、开放 API 后置 |
| [05 · 测试与验收](docs/05-测试与验收.md) | v0.1/v0.2 自动化矩阵、已做的真实浏览器验收、下一阶段必须先写的 Agent/审核/调度测试 |
| [CONTRIBUTING](CONTRIBUTING.md) | 分支/提交/代码规范、CSP 与转义约定、领域不变量 |
| [CHANGELOG](CHANGELOG.md) | v0.1、v0.2 各自实际新增内容与明确未做清单 |

## 技术栈与目录

- **后端：** Go 1.26+（`go.mod` 当前要求）、标准库 `net/http` ServeMux、`go-sql-driver/mysql v1.11.0`、`golang.org/x/crypto`（bcrypt）。
- **数据库：** MySQL 8.0，迁移随进程启动自动执行；当前为 10 张业务表（账号/项目 4 张 + 任务域 6 张）+ `schema_migrations`。
- **前端：** 原生 HTML + CSS + ES Modules（无框架、无构建），由 Go `embed.FS` 内嵌；只打包了 Noto Serif SC 展示字体子集。
- **本地环境：** PowerShell 脚本；隔离 MySQL 实例；无 Redis。

```text
cmd/server/               进程入口、配置加载、迁移、优雅关闭
internal/config/          环境变量、可选 .env、DSN 归一化与校验
internal/auth/            bcrypt、校验规则、会话/CSRF 随机令牌
internal/database/        连接池、迁移器、单语句 SQL 迁移
internal/store/           users/sessions/projects + 任务方案/任务/审计的事务与 SQL
internal/httpapi/         路由、认证中间件、错误信封、认证/项目/任务方案/任务 API
web/                      index.html、styles.css、js/（含 task-plan.js、task-board.js）、字体、favicon
docs/                     PRD/评审、架构、API、ADR、测试、真实截图
scripts/                  dev-db.ps1、dev.ps1、test.ps1、字体子集重建脚本
```

## 安全与业务约束（v0.2 已实现）

- 密码 bcrypt（默认 cost 12）；密码规则显式校验、数据库不存明文；登录错误统一提示，未知账号也做一次假哈希计算。
- 随机会话令牌只以 SHA-256 摘要存库；Cookie 为 `HttpOnly`、`SameSite=Lax`，HTTPS 下可加 `Secure`；登出服务端删除会话。
- 每个会话独立 CSRF Token，所有已认证写请求必须携带；跨站 `Origin` 的写请求拒绝。
- 全部 SQL 参数化；按项目 ID 访问的接口统一经过成员校验；非成员与不存在同返 404，不泄露项目是否存在。
- 严格 CSP（无内联脚本/样式）、`nosniff`、拒绝 iframe、输入大小与 Content-Type 限制；前端对所有用户文本转义。
- **方案确认**在一个数据库事务内创建任务与任务依赖；项目行锁串行化保存/确认；重复确认幂等，不重置任务进度，不重复写审计。
- **任务状态**由后端状态机与权限检查：开始前再次确认全部前置任务已 `done`；已分配任务只有负责人能开始/提交；任何项目成员可验收通过、退回或取消。完成与已取消不可再操作；已通过的方案/任务内容不可原地改写。
- **审计与归属**：确认方案、任务开始、提交、退回、通过、取消都写审计日志并保留操作者显示名快照；审计只对项目成员可见。移除成员会自动把其负责的任务与方案项改为“待认领”。

已知有意后置：登录限流/锁定、邮箱验证、找回密码、管理员后台、生产部署拓扑与 HTTPS 自动化。**当前版本不应直接暴露到公网。**

## 下一步

v0.2 已经把人类侧的任务闭环跑通。下一步是 **v0.3：Mock 项目经理 Agent + 聊天 `@` 触发**——在聊天中 `@项目经理 Agent` 或由任务入口触发，产出与当前“任务方案”同结构的草案；人类确认后才生成正式任务。之后是调研/写作 Agent、文档修订与审核闸门、approved-only 知识库。真实 LLM、自定义 Agent、开放 API 仍放在核心闭环稳定之后。

## 许可证说明

本项目为课程作业，仓库代码未声明对外开源许可证。`web/assets/fonts/` 下的 Noto Serif SC 展示子集遵循 SIL Open Font License 1.1，许可证全文与来源见同目录 `OFL.txt`、`SOURCE.txt`。
