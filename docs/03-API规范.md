# 03 · HTTP API 规范（v0.1）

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

## 4. 错误码总表

| HTTP | `error.code` | 含义 / 前端建议 |
|---|---|---|
| 400 | `INVALID_JSON` | JSON 无效、含未知字段、多个对象；检查请求体 |
| 401 | `AUTH_REQUIRED` | 会话缺失/过期；清空本地 auth 状态并去登录 |
| 401 | `INVALID_CREDENTIALS` | 登录账号或密码错误；表单顶部统一提示 |
| 403 | `CSRF_INVALID` | 缺少/错误 CSRF，或 Origin 不匹配；刷新页面重新取 `csrfToken` |
| 403 | `FORBIDDEN` | 已登录但角色权限不足（非 owner 管理成员） |
| 403 | `ACCOUNT_DISABLED` | 账号停用 |
| 404 | `NOT_FOUND` | 未知 API 路径 |
| 404 | `PROJECT_NOT_FOUND` | 项目不存在或当前用户不是成员（故意合并） |
| 404 | `USER_NOT_FOUND` | 要邀请的账号未注册；`fields.account` |
| 404 | `MEMBER_NOT_FOUND` | 要移除的人不在项目中 |
| 409 | `ACCOUNT_TAKEN` | 注册用户名/邮箱已占用 |
| 409 | `ALREADY_MEMBER` | 重复邀请；`fields.account` |
| 409 | `USER_DISABLED` | 被邀请账号已停用 |
| 413 | `PAYLOAD_TOO_LARGE` | JSON 请求体超过 64 KiB |
| 415 | `UNSUPPORTED_MEDIA_TYPE` | 写接口的 Content-Type 不是 application/json |
| 422 | `VALIDATION_ERROR` | 字段校验失败，看 `fields` |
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

- 当前路径均为 `/api/...`（v0.1，未在路径里写版本号）。在课程项目内以“新增字段/新增接口向后兼容，破坏性变更升 `/api/v2`”为约定。
- v0.1 不承诺 SDK、OpenAPI、webhook。第 3 列的开放 API、API Key、Agent 注册/拉取任务协议在实现前，任何文档都不会把它们写成已可用接口；届时将另立 `/api/open/v1` 规范并附上鉴权、幂等、限流与错误码。

