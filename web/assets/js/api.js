// 与 Go API 通信的唯一入口。页面代码不直接调用 fetch，便于统一处理
// JSON 信封、错误结构和登录失效。

let currentUser = null;
let csrfToken = '';

export class ApiError extends Error {
  constructor(message, info = {}) {
    super(message);
    this.name = 'ApiError';
    this.status = info.status ?? 0;
    this.code = info.code ?? '';
    this.fields = info.fields ?? null;
  }
}

export function getCurrentUser() {
  return currentUser;
}

export function getCsrfToken() {
  return csrfToken;
}

export function setAuth(user, token = '') {
  currentUser = user || null;
  csrfToken = user ? token : '';
}

export function clearAuth() {
  currentUser = null;
  csrfToken = '';
}

async function request(path, options = {}) {
  const { method = 'GET', body, notifyOnUnauthorized = true } = options;
  const headers = { Accept: 'application/json' };
  const init = { method, headers, credentials: 'same-origin' };

  if (body !== undefined) {
    headers['Content-Type'] = 'application/json';
    init.body = JSON.stringify(body);
  }
  if (!['GET', 'HEAD', 'OPTIONS'].includes(method) && csrfToken) {
    headers['X-CSRF-Token'] = csrfToken;
  }

  let response;
  try {
    response = await fetch(path, init);
  } catch {
    throw new ApiError('无法连接服务器，请确认服务已经启动后重试。', { code: 'NETWORK_ERROR' });
  }

  let payload = null;
  const text = await response.text();
  if (text) {
    try {
      payload = JSON.parse(text);
    } catch {
      // 不是 JSON 时走下面的通用错误处理。
    }
  }

  if (!response.ok) {
    const info = payload && payload.error ? payload.error : {};
    const error = new ApiError(info.message || '请求没有成功，请稍后再试。', {
      status: response.status,
      code: info.code || 'HTTP_ERROR',
      fields: info.fields || null,
    });
    if (response.status === 401 && info.code === 'AUTH_REQUIRED' && notifyOnUnauthorized) {
      clearAuth();
      window.dispatchEvent(new CustomEvent('auth:expired'));
    }
    throw error;
  }

  return payload ? payload.data : null;
}

export const api = {
  me: () => request('/api/auth/me', { notifyOnUnauthorized: false }),
  register: (input) => request('/api/auth/register', { method: 'POST', body: input, notifyOnUnauthorized: false }),
  login: (input) => request('/api/auth/login', { method: 'POST', body: input, notifyOnUnauthorized: false }),
  logout: () => request('/api/auth/logout', { method: 'POST', notifyOnUnauthorized: false }),

  listProjects: () => request('/api/projects'),
  createProject: (input) => request('/api/projects', { method: 'POST', body: input }),
  getProject: (id) => request(`/api/projects/${encodeURIComponent(id)}`),
  addMember: (id, account) => request(`/api/projects/${encodeURIComponent(id)}/members`, {
    method: 'POST',
    body: { account },
  }),
  removeMember: (id, userId) => request(
    `/api/projects/${encodeURIComponent(id)}/members/${encodeURIComponent(userId)}`,
    { method: 'DELETE' },
  ),

  getTaskPlan: (id) => request(`/api/projects/${encodeURIComponent(id)}/task-plan`),
  saveTaskPlan: (id, items) => request(`/api/projects/${encodeURIComponent(id)}/task-plan`, {
    method: 'PUT',
    body: { items },
  }),
  confirmTaskPlan: (id) => request(`/api/projects/${encodeURIComponent(id)}/task-plan/confirm`, {
    method: 'POST',
  }),
  listTasks: (id) => request(`/api/projects/${encodeURIComponent(id)}/tasks`),
  listAuditLogs: (id, limit = 20) => request(
    `/api/projects/${encodeURIComponent(id)}/audit-logs?limit=${encodeURIComponent(limit)}`,
  ),

  getBrief: (id) => request(`/api/projects/${encodeURIComponent(id)}/brief`),
  saveBrief: (id, input) => request(`/api/projects/${encodeURIComponent(id)}/brief`, {
    method: 'PUT',
    body: input,
  }),
  listMessages: (id) => request(`/api/projects/${encodeURIComponent(id)}/messages`),
  sendMessage: (id, body) => request(`/api/projects/${encodeURIComponent(id)}/messages`, {
    method: 'POST',
    body: { body },
  }),
  listAgentRuns: (id, limit = 10) => request(
    `/api/projects/${encodeURIComponent(id)}/agent-runs?limit=${encodeURIComponent(limit)}`,
  ),

  listDocuments: (id) => request(`/api/projects/${encodeURIComponent(id)}/documents`),
  createDocument: (id, input) => request(`/api/projects/${encodeURIComponent(id)}/documents`, {
    method: 'POST',
    body: input,
  }),
  addDocumentRevision: (id, documentId, content) => request(
    `/api/projects/${encodeURIComponent(id)}/documents/${encodeURIComponent(documentId)}/revisions`,
    { method: 'POST', body: { content } },
  ),
  approveDocumentRevision: (id, documentId, revisionId, comment = '') => request(
    `/api/projects/${encodeURIComponent(id)}/documents/${encodeURIComponent(documentId)}/revisions/${encodeURIComponent(revisionId)}/approve`,
    { method: 'POST', body: { comment } },
  ),
  rejectDocumentRevision: (id, documentId, revisionId, comment) => request(
    `/api/projects/${encodeURIComponent(id)}/documents/${encodeURIComponent(documentId)}/revisions/${encodeURIComponent(revisionId)}/reject`,
    { method: 'POST', body: { comment } },
  ),
  searchKnowledge: (id, query = '', limit = 20) => request(
    `/api/projects/${encodeURIComponent(id)}/knowledge?q=${encodeURIComponent(query)}&limit=${encodeURIComponent(limit)}`,
  ),
  setAgentPaused: (id, paused) => request(`/api/projects/${encodeURIComponent(id)}/agent-pause`, {
    method: 'POST',
    body: { paused },
  }),
  cancelAgentRun: (id, runId) => request(
    `/api/projects/${encodeURIComponent(id)}/agent-runs/${encodeURIComponent(runId)}/cancel`,
    { method: 'POST' },
  ),
  reassignTask: (id, taskId, target) => request(
    `/api/projects/${encodeURIComponent(id)}/tasks/${encodeURIComponent(taskId)}/reassign`,
    { method: 'POST', body: target },
  ),
  retryAgentTask: (id, taskId) => request(
    `/api/projects/${encodeURIComponent(id)}/tasks/${encodeURIComponent(taskId)}/agent-retry`,
    { method: 'POST' },
  ),

  startTask: (taskId) => request(`/api/tasks/${encodeURIComponent(taskId)}/start`, { method: 'POST' }),
  submitTask: (taskId) => request(`/api/tasks/${encodeURIComponent(taskId)}/submit`, { method: 'POST' }),
  approveTask: (taskId) => request(`/api/tasks/${encodeURIComponent(taskId)}/approve`, { method: 'POST' }),
  rejectTask: (taskId, comment) => request(`/api/tasks/${encodeURIComponent(taskId)}/reject`, {
    method: 'POST',
    body: { comment },
  }),
  cancelTask: (taskId) => request(`/api/tasks/${encodeURIComponent(taskId)}/cancel`, { method: 'POST' }),
};
