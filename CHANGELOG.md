# Changelog

格式参考 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本遵循课程迭代的实际可交付状态。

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
