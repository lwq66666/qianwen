# 03 · HTTP API 规范（v1.0）

Base URL（本地）：`http://127.0.0.1:8080`。当前只有内部 Web API，**尚未提供**面向第三方 Agent 的开放 API；外部开放与 Agent Key 机制属于后续里程碑，见 [01-构想评审与MVP范围.md](01-构想评审与MVP范围.md)。

## 1. 通用约定

### 1.1 报文

- 请求与响应均为 UTF-8 JSON，时间字段为 RFC 3339（UTC，例如 `2026-12-20T14:05:03.123Z`）。
- 所有带请求体的接口必须发送 `Content-Type: application/json`（允许带 `; charset=utf-8`）。缺失或其他类型返回 **415**。
- 请求体最大 64 KiB；只接受一个 JSON 对象；未知字段、格式错误、多个 JSON 值返回 **400 `INVALID_JSON`**。
- 成功统一为：

```json
{ "data": { } }
```

  列表的 `data` 字段始终返回数组（没有数据时为 `[]`），不是 `null`。
- 失败统一为：

```json
{
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "请检查填写内容。",
    "fields": {
      "username": "用户名需以字母开头，3–20 位，只能包含小写字母、数字和下划线"
    }
  }
}
```

  `fields` 仅字段级错误时存在；前端应把 key 映射到对应输入框，而不是只弹一个笼统提示。
- 除 `GET /api/health` 的降级响应外，所有错误都使用上面的 `error` 信封。调试信息、SQL、堆栈只在服务端日志中，不返回客户端。

### 1.2 认证、Cookie 与 CSRF

- 注册/登录成功后，服务端通过 `Set-Cookie` 下发：

```http
Set-Cookie: tz_session=<随机不透明令牌>; Path=/; Max-Age=604800; Expires=...; HttpOnly; SameSite=Lax
```

  本地 HTTP 演示时 `Secure` 为空；`COOKIE_SECURE=true` 时带 `Secure`。前端不需要、也无法用 JavaScript 读取该 Cookie。
- `GET /api/auth/me`、登录、注册响应会给出 `csrfToken`。前端把它保存在内存（**不要**写入 localStorage）；所有已认证的写请求（`POST`/`PUT`/`PATCH`/`DELETE`）必须带：

```http
X-CSRF-Token: <csrfToken>
```

- 已认证写请求缺少或不匹配 CSRF Token → **403 `CSRF_INVALID`**；Cookie 缺失/过期/账号 disabled → **401 `AUTH_REQUIRED`**。
- 任何非 GET/HEAD/OPTIONS 请求若带 `Origin` 头，其 host 必须等于请求 `Host`；否则 403。前端用同源 `fetch(path, {credentials:'same-origin'})` 即可。
- 前端收到 401 `AUTH_REQUIRED` 时应清空本地用户与令牌状态并跳转登录页，不要在页面里死循环重试。
- 会话默认有效期 7 天（`SESSION_TTL` 可调，1h–720h），登出后服务端立即删除会话。当前不提供刷新令牌/滑动续期。

### 1.3 校验规则

| 字段 | 规则 |
|---|---|
| `username` | 去首尾空白→转小写；`^[a-z][a-z0-9_]{2,19}$`（3–20 位，字母开头） |
| `displayName` | 去首尾空白；1–30 个 Unicode 字符 |
| `email` | 去首尾空白→转小写；≤254 字符；常见邮箱格式；全库唯一（大小写不敏感） |
| `password` | 8–72 字节；至少一个字母与一个数字（支持 Unicode 字母/数字；bcrypt 上限 72 字节）；不 trim；只在注册时提交 |
| 项目 `name` | 去首尾空白并折叠连续空白；1–60 个 Unicode 字符 |
| 项目 `description` | 去首尾空白；≤500 个 Unicode 字符；可空 |
| 账号 `account` | 用户名或邮箱，去空白/转小写后精确查找 |

字段错误的 HTTP 状态为 **422**、`code=VALIDATION_ERROR`。唯一键冲突（用户名或邮箱已占用）为 **409 `ACCOUNT_TAKEN`**，尽量在 `fields` 中定位到 `username` / `email`。

## 2. 数据对象（响应 DTO）

**User**（登录/注册/`me` 中出现，含 `email`）：

```json
{
  "id": 1,
  "username": "linxia",
  "displayName": "林夏",
  "email": "linxia@example.com",
  "createdAt": "2026-12-20T14:02:11.221Z"
}
```

**Project**：

```json
{
  "id": 1,
  "name": "人工智能行业 调研报告",
  "description": "两周内完成一份 3000 字的行业调研。",
  "status": "active",
  "role": "owner",
  "ownerId": 1,
  "ownerName": "林夏",
  "memberCount": 2,
  "createdAt": "2026-12-20T14:05:03.123Z",
  "updatedAt": "2026-12-20T14:08:43.820Z"
}
```

`role` 是**当前登录用户**在该项目的角色：`owner`（负责人）或 `member`（普通成员）。项目列表只返回当前用户所属的 active 项目。

**Member**（成员列表/邀请结果；**不包含**邮箱、密码哈希、会话信息）：

```json
{
  "userId": 2,
  "username": "zhouzhou",
  "displayName": "周舟",
  "role": "member",
  "joinedAt": "2026-12-20T14:08:43.820Z"
}
```

`role` 为 `owner` 或 `member`。成员列表按 owner 优先、加入时间升序返回。

## 3. 接口清单

| 方法与路径 | 认证 | CSRF | 说明 |
|---|---|---|---|
| `GET /api/health` | 否 | 否 | 健康检查（含 MySQL Ping） |
| `GET /api/auth/me` | 可选 | 否 | 当前会话状态；未登录返回 200 + `authenticated:false` |
| `POST /api/auth/register` | 否 | 否 | 注册并自动登录 |
| `POST /api/auth/login` | 否 | 否 | 用户名/邮箱 + 密码登录 |
| `POST /api/auth/logout` | 是 | 是 | 删除当前会话并清 Cookie |
| `GET /api/projects` | 是 | 否 | 当前用户的项目列表 |
| `POST /api/projects` | 是 | 是 | 新建项目（创建者为 owner） |
| `GET /api/projects/{id}` | 是 | 否 | 项目详情 + 成员列表（仅成员） |
| `POST /api/projects/{id}/members` | 是（owner） | 是 | 按用户名或邮箱添加已注册成员 |
| `DELETE /api/projects/{id}/members/{userId}` | 是（owner） | 是 | 移除普通成员；负责人不可被移除 |
| `GET /api/projects/{id}/task-plan` | 是（成员） | 否 | 当前任务方案（草案或已确认）；没有则 404 `PLAN_NOT_FOUND` |
| `PUT /api/projects/{id}/task-plan` | 是（成员） | 是 | 整体保存/替换任务方案草案；确认后 409 |
| `POST /api/projects/{id}/task-plan/confirm` | 是（成员） | 是 | 确认方案：事务生成正式任务与依赖；幂等；无请求体 |
| `GET /api/projects/{id}/tasks` | 是（成员） | 否 | 正式任务列表，含依赖、阻塞与当前用户可执行动作 |
| `GET /api/projects/{id}/audit-logs?limit=20` | 是（成员） | 否 | 最近审计动态；`limit` 1–50，默认 20 |
| `GET /api/projects/{id}/brief` | 是（成员） | 否 | 最新版本的项目简报；没有则 404 `BRIEF_NOT_FOUND` |
| `PUT /api/projects/{id}/brief` | 是（成员） | 是 | 保存项目简报：每次追加新版本，不覆盖历史 |
| `GET /api/projects/{id}/messages` | 是（成员） | 否 | 项目讨论消息，按 id 升序 |
| `POST /api/projects/{id}/messages` | 是（成员） | 是 | 发消息；正文含 `@项目经理 Agent` 且满足前置条件时同事务创建 queued 运行 |
| `GET /api/projects/{id}/agent-runs?limit=10` | 是（成员） | 否 | 最近 Agent 运行记录；`limit` 1–50，默认 10 |
| `GET /api/projects/{id}/documents` | 是（成员） | 否 | 全部文档与只追加的修订历史（含正文） |
| `POST /api/projects/{id}/documents` | 是（成员） | 是 | 在 `in_progress` 任务上创建文档、提交修订 v1 并置任务待审核 |
| `POST /api/projects/{id}/documents/{docId}/revisions` | 是（成员） | 是 | 在 `changes_requested` 后为同文档提交新修订并送审 |
| `POST /api/projects/{id}/documents/{docId}/revisions/{revisionId}/approve` | 是（成员） | 是 | 批准 `pending` 修订、完成任务；旧 approved 变 superseded |
| `POST /api/projects/{id}/documents/{docId}/revisions/{revisionId}/reject` | 是（成员） | 是 | 退回 `pending` 修订；`comment` 1–500 字必填 |
| `GET /api/projects/{id}/knowledge?q=&limit=20` | 是（成员） | 否 | **仅 approved 且未被替代**的修订检索；`q` ≤100 字、`limit` 1–50 |
| `POST /api/projects/{id}/agent-pause` | 是（成员） | 是 | `{ "paused": true/false }` 暂停/恢复项目 Agent 自动化 |
| `POST /api/projects/{id}/agent-runs/{runId}/cancel` | 是（成员） | 是 | 取消 queued 运行，或给 running 运行写取消请求（结果丢弃） |
| `POST /api/projects/{id}/tasks/{taskId}/agent-retry` | 是（成员） | 是 | 为 `in_progress` 的 Agent 任务重新入队一次运行；无请求体 |
| `POST /api/projects/{id}/tasks/{taskId}/reassign` | 是（成员） | 是 | 仅 `todo` 任务可改派给成员或内置 Agent |
| `POST /api/tasks/{id}/start` | 是（成员） | 是 | `todo → in_progress`；依赖必须全完成；未分配任务由开始者认领 |
| `POST /api/tasks/{id}/submit` | 是（成员/负责人） | 是 | `in_progress → in_review` |
| `POST /api/tasks/{id}/approve` | 是（成员） | 是 | `in_review → done`（验收通过） |
| `POST /api/tasks/{id}/reject` | 是（成员） | 是 | `in_review → in_progress`；JSON body `{ "comment": "..." }` |
| `POST /api/tasks/{id}/cancel` | 是（成员） | 是 | 非终态任务 → `cancelled`；无请求体 |

未匹配的 `/api/...` 返回 **404 `NOT_FOUND`**（JSON）。其他不支持的方法由 `http.ServeMux` 返回 405；当前不提供批量/分页参数，课程规模不需要。

### 3.1 健康检查

**`GET /api/health`**

- 200：`{"data":{"status":"ok","database":"ok"}}`
- MySQL Ping 失败时 503：`{"data":{"status":"unavailable","database":"unreachable"}}`。  
  这是唯一不使用 `error` 信封的降级响应，供探针区分存活与就绪。

### 3.2 注册、登录、会话

**`POST /api/auth/register`**

```json
{
  "username": "LinXia",
  "email": "LinXia@Example.com",
  "displayName": " 林夏 ",
  "password": "Study2026!"
}
```

用户名、邮箱归一化为小写，displayName 去掉首尾空白；密码原样做 bcrypt。

成功 **201**：

```json
{
  "data": {
    "user": { "id": 1, "username": "linxia", "displayName": "林夏", "email": "linxia@example.com", "createdAt": "..." },
    "csrfToken": "64 位十六进制字符串"
  }
}
```

响应同时下发 `tz_session` Cookie。之后可直接调用需要认证的接口。

可能的错误：

- 422 `VALIDATION_ERROR`，`fields` 中逐个列出字段问题。
- 409 `ACCOUNT_TAKEN`；若某一项占用可定位字段：`fields.username` / `fields.email`；并发冲突时可能只有 `message`。
- 415 / 400 / 413：Content-Type、JSON 格式、请求体大小问题。

**`POST /api/auth/login`**

```json
{ "account": "linxia 或 linxia@example.com", "password": "Study2026!" }
```

成功 **200**，结构同注册的 `data`（新的会话、新的 `csrfToken` 和 Cookie）。

- 账号不存在或密码错误：**401 `INVALID_CREDENTIALS`**，消息固定为“账号或密码不正确。”，不区分两种情况。
- 密码正确但账号 `disabled`：**403 `ACCOUNT_DISABLED`**。
- 422 空账号/空密码等字段校验。

**`GET /api/auth/me`**

未登录/会话无效（清理过期 Cookie）：

```json
{ "data": { "authenticated": false } }
```

已登录：

```json
{
  "data": {
    "authenticated": true,
    "user": { "id": 1, "username": "linxia", "displayName": "林夏", "email": "linxia@example.com", "createdAt": "..." },
    "csrfToken": "..."
  }
}
```

该接口不返回 401；它用于应用启动时判断登录态。会话过期/被撤销/Cookie 被篡改都返回 `authenticated:false`。

**`POST /api/auth/logout`**

- 需要有效会话与 `X-CSRF-Token`；无请求体。
- 成功 **204 No Content**，无响应体；同时 `Set-Cookie` 过期清除。
- 会话不存在后再次调用会得到 401 `AUTH_REQUIRED`（因为需要先通过认证中间件）。

### 3.3 项目与成员

**`GET /api/projects`** → 200：

```json
{ "data": { "projects": [ /* Project[]，按 updatedAt 降序 */ ] } }
```

没有项目时 `projects: []`。非成员的项目不会出现在列表里。

**`POST /api/projects`**

```json
{ "name": "人工智能行业调研报告", "description": "两周内完成一份 3000 字的行业调研。" }
```

- 需要 CSRF。成功 **201**，`data` 是 Project；当前用户自动成为 `role: owner`，`memberCount: 1`。
- 名称 1–60 字符、描述 ≤500 字符，否则 422 `VALIDATION_ERROR`（fields: `name`/`description`）。

**`GET /api/projects/{id}`** → 200：

```json
{ "data": { "project": { /* Project，role 为当前用户角色 */ }, "members": [ /* Member[]，owner 优先 */ ] } }
```

非成员或项目不存在统一 **404 `PROJECT_NOT_FOUND`**，不区分两者。

**`POST /api/projects/{id}/members`**

```json
{ "account": "zhouzhou 或 zhouzhou@example.com" }
```

- 仅项目 `owner` 可用；普通成员调用 → **403 `FORBIDDEN`**。
- 成功 **201**，`data` 是新增的 Member（`role: member`）。
- 未注册用户 → **404 `USER_NOT_FOUND`**，`fields.account` 有可展示提示。
- 已是成员 → **409 `ALREADY_MEMBER`**；禁用账号 → **409 `USER_DISABLED`**。
- `account` 为空/过长 → 422；缺 CSRF → 403。

**`DELETE /api/projects/{id}/members/{userId}`**

- 需要 owner + CSRF；无请求体。成功 **204**。
- 移除不存在的普通成员 → **404 `MEMBER_NOT_FOUND`**。
- 目标是负责人（或自己）→ **422 `CANNOT_REMOVE_OWNER`**。
- 普通成员调用 → **403 `FORBIDDEN`**。

### 3.4 任务方案（TaskPlan）

以下接口都要求当前用户是项目成员（owner 或 member 均可）；非成员/项目不存在 → **404 `PROJECT_NOT_FOUND`**。写接口缺/错 CSRF → 403 `CSRF_INVALID`。

**TaskPlan DTO：**

```json
{
  "id": 1,
  "projectId": 1,
  "status": "draft",
  "createdBy": 1,
  "createdByName": "林夏",
  "confirmedBy": null,
  "confirmedByName": "",
  "confirmedAt": null,
  "sourceAgentRunId": null,
  "createdAt": "2026-12-20T15:30:04.125Z",
  "updatedAt": "2026-12-20T15:31:20.340Z",
  "items": [
    {
      "clientKey": "item_mxw07fia_1_gxf4",
      "title": "搜集行业现状素材",
      "description": "调研人工智能行业现状……",
      "assigneeUserId": 1,
      "assigneeAgentKey": null,
      "dueDate": "2026-12-23",
      "dependsOn": []
    },
    {
      "clientKey": "item_mxw07fia_3_oxqn",
      "title": "撰写调研报告草稿",
      "description": "整合已审核的素材……",
      "assigneeUserId": 1,
      "assigneeAgentKey": null,
      "dueDate": "2026-12-28",
      "dependsOn": ["item_mxw07fia_1_gxf4", "item_mxw07fia_2_50q1"]
    }
  ]
}
```

`status` 实际为 `draft` 或 `confirmed`（数据库枚举保留 `withdrawn` 但没有接口）。`assigneeUserId`、`assigneeAgentKey`、`dueDate`、`confirmedBy`、`confirmedAt`、`sourceAgentRunId` 可以为 `null`；`dependsOn` 始终为数组。`dueDate` 是**日期字符串 `YYYY-MM-DD`**，不是 RFC3339 时间戳。`sourceAgentRunId` 非空表示这份草案最初由某次项目经理 Agent 运行起草（Mock 或 DeepSeek，见 3.9），人类后续编辑/保存/确认后仍保留；人类创建的方案为 `null`。`assigneeUserId`（当前项目成员）与 `assigneeAgentKey`（`research_agent` 或 `writing_agent`）**二选一，不能同时填写**；空/未填写即待认领。

**`GET /api/projects/{id}/task-plan`** → 200 TaskPlan；该项目尚无方案 → **404 `PLAN_NOT_FOUND`**。

**`PUT /api/projects/{id}/task-plan`**

整体替换草案（不存在则先创建草案）。请求：

```json
{
  "items": [
    {
      "clientKey": "item_mxw07fia_1_gxf4",
      "title": "搜集行业现状素材",
      "description": "调研人工智能行业现状……",
      "assigneeUserId": 1,
      "assigneeAgentKey": null,
      "dueDate": "2026-12-23",
      "dependsOn": []
    },
    {
      "clientKey": "item_mxw07fia_3_oxqn",
      "title": "撰写调研报告草稿",
      "description": "",
      "assigneeUserId": null,
      "assigneeAgentKey": "research_agent",
      "dueDate": null,
      "dependsOn": ["item_mxw07fia_1_gxf4"]
    }
  ]
}
```

保存规则：

- 每次提交是**整份草案的完整替换**，不接受局部 PATCH。成功 200，`data` 是保存后的 TaskPlan（`status: draft`）。
- `items` 数量 1–30；`clientKey` 唯一，格式 `^[A-Za-z0-9][A-Za-z0-9_-]{0,39}$`，只用于在同一次编辑中表达依赖（后续任务 ID 由确认事务生成）。
- `title` 去首尾空白并折叠连续空白后 1–80 字；`description` 去首尾空白后 ≤500 字；`dueDate` 为 `null`/空串或合法 `YYYY-MM-DD`；`assigneeUserId` 为 `null` 或**当前项目成员**的 `userId`。
- `dependsOn` 中的每个 key 必须存在于本次 `items`，不能自依赖、不能重复；所有任务之间的依赖图必须无环。
- `assigneeUserId`/`assigneeAgentKey` 可省略或为 `null`；两者同时设置、未知 Agent key、或人类 userId 不是当前项目成员 → 422 `VALIDATION_ERROR`（`fields.items`）。
- 任何一项不合法 → **422 `VALIDATION_ERROR`**，`fields.items` 给出可展示的中文提示；整个提交不生效。
- 已经是 `confirmed` 的方案不能再保存 → **409 `PLAN_ALREADY_CONFIRMED`**。未确认前可反复保存；保存是原子的，不会留下半个方案。

**`POST /api/projects/{id}/task-plan/confirm`**

- 无请求体；需要 CSRF。人类项目成员均可确认（v0.2 不强制负责人独占或双人复核）。
- 成功 **200**：

```json
{ "data": { "plan": { /* 已确认 TaskPlan，status=confirmed */ }, "tasks": [ /* 新建的 Task[]，初始 status=todo */ ] } }
```

- 在一个事务里：方案置 `confirmed`、写入确认人和确认时间、为每个项创建 `tasks`、按 `dependsOn` 创建 `task_dependencies`、写一条 `task_plan.confirmed` 审计。全部成功或全部回滚。
- 若方案已确认，重复调用是幂等的：返回**当前**的方案和任务（保留已推进的状态），不新建任务、不重置状态、不重复写审计。
- 尚未创建方案 → 404 `PLAN_NOT_FOUND`；方案为空或当前状态不能确认 → 422 / 409。
- v0.2 每个项目至多一份方案；确认后方案只读，也没有“撤回确认/重开方案”的接口。要重新规划需要新项目（后续版本会补多方案/修订）。

### 3.5 任务看板与状态流转

**Task DTO：**

```json
{
  "id": 3,
  "projectId": 1,
  "number": 3,
  "title": "撰写调研报告草稿",
  "description": "整合已审核的素材，形成约 3000 字的调研报告草稿。",
  "status": "todo",
  "assigneeUserId": 1,
  "assigneeAgentKey": null,
  "dueDate": "2026-12-28",
  "isBlocked": true,
  "dependsOn": [
    { "id": 1, "title": "搜集行业现状素材", "status": "in_progress" },
    { "id": 2, "title": "搜集技术趋势与风险素材", "status": "done" }
  ],
  "blockedBy": [
    { "id": 1, "title": "搜集行业现状素材", "status": "in_progress" }
  ],
  "actions": ["cancel"],
  "documentId": null,
  "latestRevisionId": null,
  "latestRevisionNo": null,
  "latestRevisionStatus": "",
  "createdAt": "2026-12-20T15:31:35.654Z",
  "updatedAt": "2026-12-20T15:33:10.001Z",
  "startedAt": null,
  "submittedAt": null,
  "completedAt": null,
  "cancelledAt": null
}
```

- `number` 是按任务 ID 升序的展示序号（1 起）；`status` 为 `todo | in_progress | in_review | done | cancelled`。
- `dependsOn` 是**全部前置任务**（包含已完成的），供界面展示依赖；`blockedBy` 只含尚未 `done` 的前置任务；`isBlocked = len(blockedBy) > 0`。前置任务被取消也算未完成，因此 `blockedBy` 会包含 `status:"cancelled"`。
- `actions` 是**针对当前请求用户和当前任务状态**计算的可执行动作子集：`start`、`submit`、`approve`、`reject`、`revise`、`review`、`retry`、`reassign`、`cancel`。它是 UI 的便利提示，后端在每个动作接口仍会重新校验全部规则。
- `assigneeAgentKey` 为 `research_agent` 或 `writing_agent` 时，任务由对应内置 Agent 负责：人类不能对它调用 start/revise/submit（403 `NOT_TASK_ASSIGNEE`）；依赖全部 done 后 worker 自动派发，成功后由 Agent 提交待审核修订。人类负责人仍是 `assigneeUserId`。
- `documentId` 非空表示该任务有文档修订；`latestRevisionId/latestRevisionNo/latestRevisionStatus` 是最近一次修订（`pending`/`approved`/`changes_requested`/`superseded`）。有文档的 `in_progress` 任务 actions 给 `revise`（实际提交走文档接口），`in_review` 给 `review`（审核走文档接口）；直接调用旧的 `submit/approve/reject` 会得到 409 `TASK_HAS_DOCUMENT`。`revise`/`review` 只是导航提示，没有 `/api/tasks/{id}/revise` 路径。
- `retry` 只在 `in_progress` 的 Agent 任务 actions 中出现；有活跃 queued/running 时前端应隐藏按钮（服务端 `agent-retry` 也会返回 409 `AGENT_BUSY`）。`reassign` 只对 `todo` 任务出现。
- `lastReviewComment` 仅在最近一次被退回且之后尚未通过验收时出现（1–500 字）；通过后清空，字段省略。`dueDate` 可能为 `null`；各时间戳未发生时是 `null`。

**`GET /api/projects/{id}/tasks`** → 200：

```json
{ "data": { "tasks": [ /* Task[]，按任务序号/ID 升序 */ ] } }
```

没有任务时 `tasks: []`（例如方案还没确认）。任务只由确认事务创建，`POST /api/tasks` 不存在。

**状态流转接口（都返回 200 + 更新后的 Task DTO；均为 POST、无请求体，除了 reject）：**

| 路径 | 当前状态 | 谁可以调用 | 效果 / 校验 |
|---|---|---|---|
| `/api/tasks/{id}/start` | `todo` | 已分配时仅该任务的 `assigneeUserId`；未分配时任意项目成员 | 必须所有前置任务 `done`，否则 409 `TASK_BLOCKED`；未分配任务把 `assigneeUserId` 设为调用者（认领）；置 `in_progress`、写 `startedAt` 与 `task.started` 审计 |
| `/api/tasks/{id}/submit` | `in_progress` | 任务负责人；若任务未分配（如负责人被移除）任意项目成员 | 置 `in_review`、写 `submittedAt` 与 `task.submitted` 审计。已分配给他人的任务 → 403 `NOT_TASK_ASSIGNEE` |
| `/api/tasks/{id}/approve` | `in_review` | 任意项目成员（含提交人；v0.2 不强制双人复核） | 置 `done`、写 `completedAt`、`reviewedBy/At`，清空 `lastReviewComment`，写 `task.approved` 审计 |
| `/api/tasks/{id}/reject` | `in_review` | 任意项目成员 | 请求体 `{ "comment": "请补充近三年的数据案例。" }`；`comment` 去首尾空白后 1–500 字，否则 422 `VALIDATION_ERROR`（`fields.comment`）。任务回 `in_progress`、`submittedAt=null`、`lastReviewComment=comment`、写 `task.rejected` 审计 |
| `/api/tasks/{id}/cancel` | `todo` / `in_progress` / `in_review`（非终态） | 任意项目成员 | 置 `cancelled`、`cancelledAt`、写 `task.cancelled` 审计。已 `done`/`cancelled` → 409 `INVALID_TASK_STATE` |

其他错误：

- 状态不满足上表（例：对 `todo` 任务调用 approve，对 `done` 任务调用 start/cancel）→ **409 `INVALID_TASK_STATE`**。
- 对已分配给别人的任务调用 start/submit → **403 `NOT_TASK_ASSIGNEE`**（start 也会先检查依赖；依赖未满足时返回 409 `TASK_BLOCKED`）。
- 任务不存在，或当前用户不是该任务所属项目成员 → 统一 **404 `TASK_NOT_FOUND`**（不泄露任务是否存在）；未登录/过期 → 401 `AUTH_REQUIRED`；缺 CSRF → 403 `CSRF_INVALID`。
- 后端使用行锁 + 事务，状态检查、权限检查、更新和审计在一个事务里提交；重复点击的并发请求只有一个能成功，其余得到合适的 409/403，不会重复审计或把终态改回去。

**移除成员与任务：** 负责人移除某成员时，数据库事务会把该成员在该项目 `tasks.assignee_user_id` 与方案项负责人置 `NULL`；任务本身不删除。之后看板上显示“待认领”，`in_progress` 的未分配任务可由剩余项目成员接手提交。

### 3.6 审计动态

**`GET /api/projects/{id}/audit-logs?limit=20`**（成员）

- `limit` 可选，1–50 的整数，默认 20；非法 → 422 `VALIDATION_ERROR`（`fields.limit`）。
- 成功 200：

```json
{
  "data": {
    "logs": [
      {
        "id": 17,
        "action": "task.approved",
        "entityType": "task",
        "entityId": 2,
        "summary": "验收通过了任务「搜集技术趋势与风险素材」",
        "actorName": "林夏",
        "createdAt": "2026-12-20T15:34:00.000Z"
      }
    ]
  }
}
```

- 返回按 `id` 倒序（最新在前）。`actorName` 是操作当时的显示名快照；即使成员之后被移除，历史动态仍可读。`entityId` 可能为 `null`。
- v0.2 会写审计的动作：`task_plan.confirmed`、`task.started`、`task.submitted`、`task.approved`、`task.rejected`、`task.cancelled`。v0.3 未新增审计动作：草案保存、项目简报保存、讨论消息、Agent 运行、登录、成员邀请/移除、查看等不写动态（Agent 运行另有 3.9 的专用记录与讨论回复）；`details` 原始 JSON 不在该接口暴露（退回意见通过 Task 的 `lastReviewComment` 返回）。
- 非成员/项目不存在 → 404 `PROJECT_NOT_FOUND`；成员可以读取全部日志（没有 owner-only 限制）。

### 3.7 项目简报（Project Brief）

以下接口要求项目成员；非成员/项目不存在 → 404 `PROJECT_NOT_FOUND`；写接口需 CSRF。

**Brief DTO：**

```json
{
  "id": 2,
  "projectId": 1,
  "version": 2,
  "goal": "两周内完成一份 3000 字的人工智能行业调研报告，覆盖行业现状、技术趋势与风险挑战。",
  "deliverables": "一份 3000 字的 Markdown 调研报告终稿。",
  "focusAreas": "行业现状、技术趋势、风险挑战与落地机会",
  "constraints": "两周内完成；引用素材需可追溯。",
  "dueDate": "2026-12-31",
  "createdBy": 1,
  "createdByName": "林夏",
  "createdAt": "2026-12-20T15:59:12.345Z"
}
```

**`GET /api/projects/{id}/brief`** → 200 Brief DTO（最新版本，即 `version` 最大的一条）；项目还没有任何简报 → **404 `BRIEF_NOT_FOUND`**。

**`PUT /api/projects/{id}/brief`**

```json
{
  "goal": "两周内完成一份 3000 字的人工智能行业调研报告，覆盖行业现状、技术趋势与风险挑战。",
  "deliverables": "一份 3000 字的 Markdown 调研报告终稿。",
  "focusAreas": "行业现状、技术趋势、风险挑战与落地机会",
  "constraints": "两周内完成；引用素材需可追溯。",
  "dueDate": "2026-12-31"
}
```

- 每次成功 `PUT` 追加一条新 revision 并返回 200，`data` 是保存后的最新 Brief DTO；`version` 从 1 递增，旧版本保留在数据库但不提供单独读取旧版本接口。
- `goal` 去首尾空白后 1–500 字；`deliverables`、`focusAreas`、`constraints` 去首尾空白后各 ≤500 字（可空串）；`dueDate` 为 `null`/空串或合法 `YYYY-MM-DD`。
- 字段不合法 → 422 `VALIDATION_ERROR`，`fields.goal/deliverables/focusAreas/constraints/dueDate` 给出原因；整个保存不生效。
- 任何项目成员都可保存/修改（不限于负责人）；保存只更新项目 `updatedAt`，不写 `audit_logs`。
- Agent 运行使用**触发那一刻**的最新版作为输入快照（`agent_runs.input_json` / `briefRevisionId`）；之后修改简报不会改变已在进行的运行。

### 3.8 项目讨论与 `@项目经理 Agent` 触发

以下接口要求项目成员；非成员/项目不存在 → 404 `PROJECT_NOT_FOUND`；`POST` 需 CSRF。

**Message DTO：**

```json
{
  "id": 3,
  "projectId": 1,
  "authorKind": "human",
  "authorUserId": 1,
  "authorName": "林夏",
  "agentKey": null,
  "agentRunId": null,
  "body": "@项目经理 Agent 请根据项目简报拆解任务。",
  "createdAt": "2026-12-20T15:59:40.123Z"
}
```

- `authorKind` 为 `human` 或 `agent`。人类消息 `authorUserId` 非空、`agentKey/agentRunId` 为 `null`；Agent 消息 `authorUserId` 为 `null`、`authorName: "项目经理 Agent"`、`agentKey: "project_manager"`、`agentRunId` 指向产生它的运行。
- `authorName` 是写入时的显示名快照；成员/账号之后被移除/删除，历史消息仍显示当时的名字。`body` 是纯文本（可包含换行），不渲染 HTML/Markdown。

**`GET /api/projects/{id}/messages`** → 200：

```json
{ "data": { "messages": [ /* Message[]，按 id 升序 */ ] } }
```

返回项目全部消息（当前不分页、不可编辑/删除），没有消息时 `messages: []`。

**`POST /api/projects/{id}/messages`**

```json
{ "body": "@项目经理 Agent 请根据项目简报拆解任务，按两路调研并行、再汇合写作与校对来安排。" }
```

- 正文去首尾空白后 1–2000 字（按 Unicode 字符计），为空/超长 → 422 `VALIDATION_ERROR`（`fields.body`）；最大请求体 64 KiB 不变。
- 回复 **201**：

```json
{
  "data": {
    "message": { /* 已保存的人类 Message DTO */ },
    "run": null
  }
}
```

普通消息（不含提及）只会保存消息，`run` 为 `null`，不要求已有简报。

- **触发识别：** 服务端用大小写不敏感、容许空白的模式 `@项目经理\s*Agent` 检测正文。只要包含该提及，就尝试触发唯一内置的 `project_manager`；前端“@项目经理 Agent”按钮只是便捷插入文本。
- 触发条件按下列顺序检查（在项目行锁事务中）；任一不满足即返回 **409**，并且**整笔回滚、不保存这条消息，也不创建运行**：
  1. 同项目已有 `queued` 或 `running` 运行 → `AGENT_BUSY`（“项目经理 Agent 正在处理上一条请求，请等它完成后再试。”）
  2. 同项目已有任务方案（草案或已确认）→ `PLAN_ALREADY_EXISTS`（“项目已有任务方案，项目经理 Agent 不会覆盖现有内容；…”）
  3. 还没有项目简报 → `BRIEF_REQUIRED`（“还没有项目简报。请先填写目标、交付物与重点范围，再 @项目经理 Agent。”）
- 全部条件满足时，在同一事务中插入人类消息与一条 `agent_runs`（`queued`，保存触发人姓名快照、`triggerMessageId`、最新 `briefRevisionId` 与 `input_json` 简报快照），返回 201 且 `run` 是 queued 的 AgentRun DTO（见 3.9）。
- 触发/运行不改变任务方案或任务；正式任务仍只能由人类确认方案产生。Agent 运行中的说明与成功/失败回复通过 `POST` 后由 worker 追加为 `authorKind: "agent"` 的消息；没有“直接调用 Agent”的 HTTP 接口。
- 非项目成员读取/发送 → 404 `PROJECT_NOT_FOUND`；未登录 → 401；缺 CSRF → 403。消息与运行查询不写 `audit_logs`。

### 3.9 Agent 运行记录（AgentRun）

**AgentRun DTO：**

```json
{
  "id": 1,
  "projectId": 1,
  "taskId": null,
  "agentKey": "project_manager",
  "agentName": "项目经理 Agent",
  "status": "succeeded",
  "triggeredByUserId": 1,
  "triggeredByName": "林夏",
  "triggerMessageId": 3,
  "briefRevisionId": 2,
  "cancelRequestedAt": null,
  "output": {
    "simulated": true,
    "summary": "项目经理 Agent（模拟）根据项目简报 v2 起草任务方案：两路调研并行，随后汇合写作与校对。",
    "items": [
      { "clientKey": "pm_1", "title": "搜集行业现状素材", "description": "…", "assigneeUserId": null, "dueDate": null, "dependsOn": [] },
      { "clientKey": "pm_3", "title": "撰写调研报告草稿", "description": "…", "assigneeUserId": null, "dueDate": null, "dependsOn": ["pm_1", "pm_2"] }
    ]
  },
  "createdAt": "2026-12-20T15:59:40.125Z",
  "startedAt": "2026-12-20T15:59:40.430Z",
  "finishedAt": "2026-12-20T15:59:40.435Z"
}
```

- `status` 为 `queued | running | succeeded | failed | cancelled`；`startedAt`/`finishedAt` 未发生时为 `null`；`cancelRequestedAt` 只在 running 时收到取消请求后非空。`errorMessage` 只在失败时出现；`output` 只在 succeeded 后出现，是 runner 的原始 JSON 输出（示例只列了两项，实际为 4 项）。`input` 快照不在 API 暴露，保存在数据库 `agent_runs.input_json`。
- `agentKey` 可为 `project_manager` / `research_agent` / `writing_agent`；`agentName` 是服务端映射的显示名。`taskId` 在项目经理运行中为 `null`，调研/写作任务运行指向对应任务；这类运行由 worker 自动派发，`triggeredByUserId` 为 `null`、`triggeredByName` 为 `"系统调度"`、`triggerMessageId` 为 `null`。
- 项目经理成功运行：写入 output（`simulated:true` 的 Mock 或 `simulated:false` + 实际 `model` 的 DeepSeek），含 4 个 `items`；在讨论区追加 Agent 回复；在项目尚无方案的前提下创建 `task_plans`（`status=draft`、`sourceAgentRunId=run.id`、`createdBy` 为触发者），items 负责人为 `null`、只有最后一项继承简报的 `dueDate`。**没有正式任务**，直到人类确认方案。
- 调研/写作任务成功运行：`output` 形如 `{ "content": "完整中文正文", "simulated": false, "model": "…" }`；在同一事务中创建/追加该任务文档的 `pending` 修订（`authorKind=agent`、`authorAgentKey`、`authorName=调研 Agent/写作校对 Agent`），任务置 `in_review`，在讨论区追加 Agent 提交消息，并写 `revision.submitted` 审计。人类仍须审核批准。
- 若触发后、worker 完成前人类已经创建了方案，运行转为 `failed`，`errorMessage` 说明已有方案，频道收到“不覆盖人类内容”的 Agent 回复；人类草案完全保留，无 output。
- 内部错误/运行异常、任务状态被取消或改派、已有 pending 修订等同样转为 `failed` 并在频道说明，不保存产出；只有在 `in_progress` 的 Agent 任务无活跃运行、无 pending/approved 修订时人类可用 `agent-retry` 重新入队（见 3.13）。Mock/DeepSeek 的 HTTP/解析错误均记录为 failed，不自动无限重试。

**`GET /api/projects/{id}/agent-runs?limit=10`**（成员）

- `limit` 可选 1–50 的整数，默认 10；非法 → 422 `VALIDATION_ERROR`（`fields.limit`）。
- 成功 200：`{ "data": { "runs": [ /* AgentRun[]，按 id 倒序（最新在前） */ ] } }`；没有运行时 `runs: []`。
- 运行记录保留输入/输出/状态/model/时间，是 Agent 执行的可追溯来源；运行本身不写 `audit_logs`，但派发、审核退回、取消请求/取消、重试、改派等人类/系统动作会写审计。当前 `limit` 只返回最近 N 条（按 id 倒序）。

### 3.10 文档、修订与人类审核

以下接口都要求项目成员；非成员/项目不存在 → 404 `PROJECT_NOT_FOUND`；写接口均需 CSRF。项目成员均可读取文档与修订历史；提交新修订的权限与任务提交规则一致（负责人或未分配时的项目成员；Agent 负责的任务只能由 Agent worker 提交）。

**Document DTO：**

```json
{
  "id": 1,
  "projectId": 1,
  "taskId": 3,
  "title": "调研报告草稿",
  "createdByUserId": 1,
  "createdByName": "林夏",
  "createdAt": "2026-12-21T00:31:10.000Z",
  "updatedAt": "2026-12-21T00:32:40.000Z",
  "revisions": [
    {
      "id": 2,
      "documentId": 1,
      "revisionNo": 2,
      "content": "修订后的完整正文……",
      "status": "pending",
      "authorKind": "human",
      "authorUserId": 1,
      "authorAgentKey": null,
      "authorName": "林夏",
      "createdAt": "2026-12-21T00:32:40.000Z",
      "reviewedByUserId": null,
      "reviewedByName": "",
      "reviewedAt": null,
      "reviewComment": ""
    },
    {
      "id": 1,
      "documentId": 1,
      "revisionNo": 1,
      "content": "第一版正文……",
      "status": "changes_requested",
      "authorKind": "human",
      "authorUserId": 1,
      "authorAgentKey": null,
      "authorName": "林夏",
      "createdAt": "2026-12-21T00:31:10.000Z",
      "reviewedByUserId": 2,
      "reviewedByName": "周舟",
      "reviewedAt": "2026-12-21T00:32:00.000Z",
      "reviewComment": "请补充数据来源。"
    }
  ]
}
```

- `revisions` 按 `revisionNo DESC` 返回（在列表/详情中最新在前），历史不可变、只追加。`status` 为 `pending | approved | changes_requested | superseded`。Agent 提交时 `authorKind:"agent"`、`authorUserId:null`、`authorAgentKey:"research_agent"|"writing_agent"`、`authorName` 为显示名；人类提交 `authorKind:"human"`、`authorUserId` 非空。
- `reviewedByName/reviewedAt/reviewComment` 是该修订被审核后的快照；`reviewedByName` 空串表示尚未审核，`reviewedAt` 可 `null`。正文是纯文本（最多 8000 个 Unicode 字符，允许换行），不渲染 HTML/Markdown。

**`GET /api/projects/{id}/documents`** → 200：`{ "data": { "documents": [ /* Document[]，按 updatedAt/id 倒序 */ ] } }`。没有文档时 `documents: []`。

**`POST /api/projects/{id}/documents`**

```json
{ "taskId": 3, "title": "调研报告草稿", "content": "首次提交的完整正文……" }
```

- 只能为**当前用户负责或未分配、且 `in_progress`、尚无文档**的任务创建；成功 **201** 返回 Document DTO：新建文档 + 修订 v1 `pending`、任务进入 `in_review`、写 `revision.submitted` 审计。
- `title` 去首尾空白并折叠空白后 1–160 字；`content` 去首尾空白后 1–8000 字；`taskId` 必须为正整数。
- 任务不存在/不属于项目 → 404 `TASK_NOT_FOUND`；已有文档 → 409 `DOCUMENT_EXISTS`（之后只能追加修订）；任务不在 `in_progress` → 409 `INVALID_DOCUMENT_STATE`；已分配给别人 → 403 `NOT_TASK_ASSIGNEE`；字段问题 → 422 `VALIDATION_ERROR`（`fields.title/content/taskId`）。

**`POST /api/projects/{id}/documents/{docId}/revisions`**

```json
{ "content": "按退回意见修改后的完整正文……" }
```

- 追加修订并提交审核；成功 **201** 返回 Document DTO。仅当文档最新修订为 `changes_requested` 且任务 `in_progress`、当前用户有提交权时可调用；新修订 `revisionNo = 上一版+1`、`pending`，任务回到 `in_review`，写 `revision.submitted` 审计。
- 若最新修订 `pending` → 409 `REVISION_PENDING`；`approved`/`superseded` 或任务终态 → 409 `INVALID_DOCUMENT_STATE`；正文为空/超过 8000 字 → 422 `VALIDATION_ERROR`（`fields.content`）；文档不存在 → 404 `DOCUMENT_NOT_FOUND`。
- v1.0 每任务仅一份文档；批准后该任务/文档锁定，不支持在已批准文档上继续追加修订（需要新的任务/文档）。

**`POST /api/projects/{id}/documents/{docId}/revisions/{revisionId}/approve`**

请求体可省略，或 `{ "comment": "通过意见（选填，≤500 字）" }`。

- 任意项目成员可审核（不强制双人复核；提交人也可批准）。成功 **200** 返回更新后的 Document DTO：
  - 修订 `pending → approved`，写 `reviews(decision='approved')`、审核人/时间/意见快照；
  - 同一文档此前 `approved` 的修订 → `superseded`；
  - 关联任务 `in_review → done`（`completedAt/reviewedBy/reviewedAt`，清空 `lastReviewComment`）；
  - 写 `revision.approved` 审计，并立刻可被 `GET .../knowledge` 命中。
- 修订不是 `pending` → 409 `INVALID_REVISION_STATE`；任务/文档状态不允许 → 409 `INVALID_DOCUMENT_STATE`；文档/修订不存在或不属本项目 → 404 `DOCUMENT_NOT_FOUND` / `REVISION_NOT_FOUND`；意见超 500 字 → 422。

**`POST /api/projects/{id}/documents/{docId}/revisions/{revisionId}/reject`**

```json
{ "comment": "请补充近三年的数据案例，并说明来源。" }
```

- `comment` 去首尾空白后 **1–500 字必填**；成功 **200** 返回 Document DTO：修订 → `changes_requested`，任务从 `in_review` 回 `in_progress`（`submittedAt:null`、`lastReviewComment=comment`），写 `reviews(decision='rejected')` 与 `revision.rejected` 审计。
- 若任务负责人是内置 Agent，同一审核事务还会自动排入一次重试运行（worker 之后以 v(N+1) 重提）；人类负责人则等待人工修改后调用 AddRevision。
- 空意见/超 500 字 → 422 `VALIDATION_ERROR`（`fields.comment`）；修订状态/任务状态错误同上。

**任务联动与绕过防护：** 有文档的任务，Task DTO 的 `actions` 为 `revise`（`in_progress`，页面导航到文档编辑）或 `review`（`in_review`，页面打开审核弹窗）；对这类任务直接调用旧的 `POST /api/tasks/{id}/submit|approve|reject` 均返回 409 `TASK_HAS_DOCUMENT`。取消一个 `in_review` 任务时，其 `pending` 修订转为 `changes_requested` 并写入“任务已取消，修订不再继续审核。”，之后不能批准或重提。没有文档的任务仍保留 v0.2 的直接提交/验收（旧接口兼容）但不产生知识。

### 3.11 知识库检索（approved-only）

**`GET /api/projects/{id}/knowledge?q=&limit=20`**（成员）

- `q` 可选，按标题/正文做大小写不敏感的包含匹配（`%`、`_` 被当普通字符），去首尾空白后 ≤100 字；空/省略时列出所有当前已批准修订。`limit` 可选 1–50，默认 20。非法 → 422 `VALIDATION_ERROR`（`fields.q` / `fields.limit`）。
- 成功 200：`{ "data": { "hits": [KnowledgeHit[] 按批准时间/修订 id 倒序] } }`；没有结果时 `hits: []`。

```json
{
  "documentId": 1,
  "revisionId": 2,
  "taskId": 3,
  "title": "调研报告草稿",
  "revisionNo": 2,
  "authorName": "林夏",
  "approvedByName": "周舟",
  "approvedAt": "2026-12-21T00:32:40.000Z",
  "snippet": "……围绕数据来源整理的关键结论……"
}
```

- **只返回** `document_revisions.status='approved'` 且未被新批准版本标为 `superseded` 的修订；`pending`/`changes_requested`/`superseded` 永不命中。`snippet` 是折叠空白后的短摘录（最多约 180 字符，围绕命中处截取）；完整正文由成员在文档接口/界面查看。非成员 → 404 `PROJECT_NOT_FOUND`。

### 3.12 Agent 负责人、自动派发与退回重试

- `TaskPlan.items[]` 与 `Task` DTO 的 `assigneeAgentKey` 可取 `research_agent`（调研 Agent）或 `writing_agent`（写作校对 Agent）。它与 `assigneeUserId` 互斥；同时填入或未知 key → 422 `VALIDATION_ERROR`（`fields.items`）。`PUT /task-plan` 可以保存 Agent 负责人；`POST /task-plan/confirm` 原样生成 `tasks.assignee_agent_key`。成员被移除只会清空其人类负责人（任务变待认领），不影响 Agent 负责人。
- 自动派发不是公开 API，而是 worker 的行为：任务为 `todo`、负责人为内置 Agent、**全部前置任务 `done`**、同任务没有 queued/running 运行、项目未暂停、项目已有简报时，worker 自动创建 `agent_runs(taskId, agentKey=assigneeAgentKey, triggeredByName="系统调度")` 并把任务置 `in_progress` + `startedAt`（写 `task.dispatched` 审计）。人类不能对 Agent 负责的任务调用 start/submit/revise（403 `NOT_TASK_ASSIGNEE`）；任务看板不会为这些任务提供开始/提交按钮。
- 成功运行时 worker 自动写文档 pending 修订、置任务 `in_review` 并在讨论区回复；`POST /api/tasks/{id}/approve` 等旧接口对已有文档的任务被 `TASK_HAS_DOCUMENT` 拦截，人类必须走 3.10 的审核。
- 审核退回 Agent 修订后，同一事务自动排入一次重试运行；重试成功生成同文档 `revisionNo+1` 的 pending 修订，重试时的输入包括上一版正文、退回意见和所有 approved 知识。若重试运行失败/取消，任务停在 `in_progress`，等待人类用 3.13 的 `agent-retry` 或取消/改派处理；不会无限自动重试。
- Agent 运行输出：项目经理为 `items`（4 个草案项）；调研/写作任务为 `{ "content": "...", "simulated": boolean, "model": "..." }`。`simulated:false` 为真实模型（DeepSeek），Mock 为 `true`；前端据此显示“AI 生成”/“模拟 Agent”。

### 3.13 运行控制、Agent 重试与任务改派

以下接口均要求项目成员和 CSRF，操作者需为项目成员；成功和失败响应仍使用统一 `data`/`error` 信封。

**`POST /api/projects/{id}/agent-pause`**

```json
{ "paused": true }
```

- 成功 200：`{ "data": { "agentPaused": true } }`；写 `agent.paused` / `agent.resumed` 审计（entity `project`）。
- 暂停后 worker 不再派发新的 Agent 任务、也不认领任何 queued 运行（包括项目经理运行）；running 中的请求自然执行到结束；queued 运行仍可通过取消接口取消。恢复后继续处理。
- `paused` 缺失/非布尔 → 422 `VALIDATION_ERROR`（`fields.paused`）。

**`POST /api/projects/{id}/agent-runs/{runId}/cancel`**（无请求体）

- queued：立即 `status:"cancelled"`、`cancelRequestedAt`/`finishedAt` 非空；写 `agent.cancelled` 审计。对应 Agent 任务留在 `in_progress`（可 `agent-retry`），不会产生文档修订。
- running：返回 200，`run.status` 仍为 `"running"`，但 `cancelRequestedAt` 非空并写 `agent.cancel_requested` 审计；worker 在完成/写草案或修订前检查到取消请求时丢弃结果，运行最终为 `cancelled`，在讨论频道追加一条“已按人类请求取消…”说明，不创建方案/文档修订。
- 已 cancelled 或 running 已带 cancelRequestedAt 的重复取消幂等返回 200；`succeeded`/`failed` 等终态 → 409 `INVALID_AGENT_RUN_STATE`；运行不存在/不属本项目 → 404 `AGENT_RUN_NOT_FOUND`。

**`POST /api/projects/{id}/tasks/{taskId}/agent-retry`**（无请求体）

- 仅 `in_progress`、负责人是内置 Agent、当前无 queued/running 运行、文档最新状态为空或 `changes_requested` 的任务可重新入队；成功 **202**：`{ "data": { "taskId": 3, "runId": 17 } }`，写 `task.retry_requested` 审计。任务保持 `in_progress`，worker 之后按 3.12 重试并提交 pending 修订。
- 任务不是可重试状态 → 409 `INVALID_TASK_STATE`；已有活跃运行 → 409 `AGENT_BUSY`；有 pending 修订 → 409 `REVISION_PENDING`；文档已批准等状态 → 409 `INVALID_DOCUMENT_STATE`；项目无简报 → 409 `BRIEF_REQUIRED`。

**`POST /api/projects/{id}/tasks/{taskId}/reassign`**

```json
{ "assigneeAgentKey": "research_agent" }
```

或 `{ "assigneeUserId": 2 }`（`assigneeUserId` 与 `assigneeAgentKey` 必须且只能提供一个）。

- 只允许改派 `todo` 任务；目标必须是当前项目成员或内置 Agent。成功 200 返回更新后的 Task DTO，任务 `assigneeUserId/assigneeAgentKey` 更新并写 `task.reassigned` 审计；改派给 Agent 且依赖满足后由 worker 自动派发。
- 两者同时提供或都缺失 → 422 `VALIDATION_ERROR`（`fields.assignee`）；未知 Agent key / 非项目成员 → 422；已开始/已完成/已取消任务 → 409 `INVALID_TASK_STATE`（不静默修改已开始任务，可取消后新建）；任务不存在/不属本项目 → 404 `TASK_NOT_FOUND`。

## 4. 错误码总表

| HTTP | `error.code` | 含义 / 前端建议 |
|---|---|---|
| 400 | `INVALID_JSON` | JSON 无效、含未知字段、多个对象；检查请求体 |
| 401 | `AUTH_REQUIRED` | 会话缺失/过期；清空本地 auth 状态并去登录 |
| 401 | `INVALID_CREDENTIALS` | 登录账号或密码错误；表单顶部统一提示 |
| 403 | `CSRF_INVALID` | 缺少/错误 CSRF，或 Origin 不匹配；刷新页面重新取 `csrfToken` |
| 403 | `FORBIDDEN` | 已登录但角色权限不足（非 owner 管理成员） |
| 403 | `ACCOUNT_DISABLED` | 账号停用 |
| 403 | `NOT_TASK_ASSIGNEE` | 已分配给其他成员或内置 Agent 的任务，只有负责人可开始/提交；Agent 任务不允许人类代交 |
| 404 | `NOT_FOUND` | 未知 API 路径 |
| 404 | `PROJECT_NOT_FOUND` | 项目不存在或当前用户不是成员（故意合并） |
| 404 | `USER_NOT_FOUND` | 要邀请的账号未注册；`fields.account` |
| 404 | `MEMBER_NOT_FOUND` | 要移除的人不在项目中 |
| 404 | `PLAN_NOT_FOUND` | 项目还没有任务方案 |
| 404 | `BRIEF_NOT_FOUND` | 项目还没有项目简报 |
| 404 | `TASK_NOT_FOUND` | 任务不存在，或当前用户不是该任务所属项目成员 |
| 404 | `DOCUMENT_NOT_FOUND` | 文档不存在或不属于该项目 |
| 404 | `REVISION_NOT_FOUND` | 修订不存在或不属于该文档 |
| 404 | `AGENT_RUN_NOT_FOUND` | 这次 Agent 运行不存在或不属于该项目 |
| 409 | `ACCOUNT_TAKEN` | 注册用户名/邮箱已占用 |
| 409 | `ALREADY_MEMBER` | 重复邀请；`fields.account` |
| 409 | `USER_DISABLED` | 被邀请账号已停用 |
| 409 | `PLAN_ALREADY_CONFIRMED` | 方案已确认，不能再保存草案（确认接口重复调用仍返回 200，不报错） |
| 409 | `INVALID_TASK_STATE` | 当前任务状态不允许该动作（如对 done 再 approve/cancel） |
| 409 | `TASK_BLOCKED` | 还有前置任务未 done，任务不能开始 |
| 409 | `BRIEF_REQUIRED` | 讨论中 @项目经理 Agent，但项目还没有项目简报；消息未保存 |
| 409 | `PLAN_ALREADY_EXISTS` | @项目经理 Agent 时已有草案或已确认方案，Agent 不覆盖；消息未保存 |
| 409 | `AGENT_BUSY` | 同项目已有活跃的项目经理运行（@触发时）或该 Agent 任务已有活跃运行（重试时）；稍后再试 |
| 409 | `DOCUMENT_EXISTS` | 该任务已有一份文档；只能查看或在其 `changes_requested` 后追加修订 |
| 409 | `REVISION_PENDING` | 已有 pending 修订等待审核，不能再追加/重试；先审核 |
| 409 | `INVALID_REVISION_STATE` | 该修订已不是 pending（已批准/退回/替代），不能再次审核 |
| 409 | `INVALID_DOCUMENT_STATE` | 任务/文档状态不允许该操作（如任务非 in_progress 或修订已批准后继续改） |
| 409 | `TASK_HAS_DOCUMENT` | 任务已有文档修订，旧的直接 submit/approve/reject 被禁用；请走文档接口 |
| 409 | `INVALID_AGENT_RUN_STATE` | Agent 运行已是终态，不能取消或请求不再适用 |
| 413 | `PAYLOAD_TOO_LARGE` | JSON 请求体超过 64 KiB |
| 415 | `UNSUPPORTED_MEDIA_TYPE` | 写接口的 Content-Type 不是 application/json |
| 422 | `VALIDATION_ERROR` | 字段校验失败：表单/简报/文档 `fields.<字段>`（标题/正文/审核意见等）；任务方案 `fields.items`；消息正文 `fields.body`；知识搜索 `fields.q`；审计/运行 `limit` 用 `fields.limit`；改派用 `fields.assignee*` |
| 422 | `CANNOT_REMOVE_OWNER` | 试图移除项目负责人 |
| 500 | `INTERNAL_ERROR` | 服务端未预期错误；不要展示内部细节，稍后重试 |
| 503 | —（health 专用） | `/api/health` 的数据库不可达降级响应 |

## 5. 调用流程示例（前端视角）

```js
// 1. 应用启动：获取当前状态（未登录不会抛 401）
const me = await fetch('/api/auth/me', { credentials: 'same-origin' }).then(r => r.json());
let csrfToken = me.data.authenticated ? me.data.csrfToken : '';

// 2. 登录
const login = await fetch('/api/auth/login', {
  method: 'POST',
  credentials: 'same-origin',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ account: 'linxia', password: 'Study2026!' }),
}).then(async (response) => {
  const payload = await response.json();
  if (!response.ok) throw Object.assign(new Error(payload.error.message), payload.error);
  return payload.data;
});
csrfToken = login.csrfToken;

// 3. 已认证写请求：Cookie 自动携带，CSRF 放请求头
const created = await fetch('/api/projects', {
  method: 'POST',
  credentials: 'same-origin',
  headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrfToken },
  body: JSON.stringify({ name: '新项目', description: '' }),
}).then(r => r.json());
```

实际前端封装在 `web/assets/js/api.js`，视图代码不直接调用 `fetch`。

## 6. 版本与兼容策略

- 当前路径均为 `/api/...`（v1.0，未在路径里写版本号）。在课程项目内以“新增字段/新增接口向后兼容，破坏性变更升 `/api/v2`”为约定。v0.2 给 Task DTO 新增 `dependsOn`（与 `blockedBy` 并存）；v0.3 给 TaskPlan DTO 新增 `sourceAgentRunId`；v1.0 新增 `assigneeAgentKey`、文档修订元数据、运行 `taskId/cancelRequestedAt` 与仅追加的文档/审核/知识/控制接口，均为向后兼容。
- v1.0 不承诺 SDK、OpenAPI、webhook。第 3 列新增的只是内部 Web API；开放 API、API Key、Agent 注册/拉取任务协议在实现前不会被写成已可用接口；届时将另立 `/api/open/v1` 规范并附上鉴权、幂等、限流与错误码。
- v1.0 对“没有文档的任务”保留 v0.2 的 `submit/approve/reject` 轻量验收（不进入知识库）；一旦任务有文档修订，这些直接接口会返回 `TASK_HAS_DOCUMENT`，必须走文档审核接口。前端通过 Task DTO 的 `actions` 适配这条分支。
