// 小型 DOM/文案工具箱：没有框架，也没有第三方运行时依赖。

const HTML_ESCAPES = {
  '&': '&amp;',
  '<': '&lt;',
  '>': '&gt;',
  '"': '&quot;',
  "'": '&#39;',
};

export function escapeHTML(value) {
  return String(value ?? '').replace(/[&<>"']/g, (character) => HTML_ESCAPES[character]);
}

export function hashTone(seed) {
  const value = String(seed ?? '');
  let hash = 0;
  for (let i = 0; i < value.length; i += 1) {
    hash = (hash * 31 + value.charCodeAt(i)) >>> 0;
  }
  return hash % 5;
}

export function avatar(name, seed, extraClass = '') {
  const characters = Array.from(String(name ?? '').trim());
  const initial = characters.length > 0 ? characters[0].toUpperCase() : '?';
  return `<span class="avatar avatar--tone-${hashTone(seed ?? name)} ${extraClass}" aria-hidden="true">${escapeHTML(initial)}</span>`;
}

const ICONS = {
  plus: '<path d="M12 5v14M5 12h14"/>',
  arrowRight: '<path d="M5 12h14M13 6l6 6-6 6"/>',
  arrowLeft: '<path d="M19 12H5M11 18l-6-6 6-6"/>',
  arrowUpRight: '<path d="M7 17 17 7M8 7h9v9"/>',
  users: '<path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M22 21v-2a4 4 0 0 0-3-3.87M16 3.13a4 4 0 0 1 0 7.75"/>',
  logout: '<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><path d="m16 17 5-5-5-5M21 12H9"/>',
  close: '<path d="m6 6 12 12M18 6 6 18"/>',
  check: '<path d="m5 12 4.2 4.2L19 6.5"/>',
  home: '<path d="m3 11 9-8 9 8"/><path d="M5 9.5V21h14V9.5M9.5 21v-6h5v6"/>',
  spark: '<path d="M12 3.5c.7 4.7 2.8 7 7.5 8.5-4.7 1.5-6.8 3.8-7.5 8.5-.7-4.7-2.8-7-7.5-8.5C9.2 10.5 11.3 8.2 12 3.5Z"/>',
  alert: '<circle cx="12" cy="12" r="9"/><path d="M12 8v5M12 16h.01"/>',
  lock: '<rect x="4" y="10" width="16" height="11" rx="2.5"/><path d="M8 10V7a4 4 0 0 1 8 0v3"/>',
  chevronRight: '<path d="m9 5 7 7-7 7"/>',
  plan: '<path d="M9 4h6v3H9z"/><path d="M9 4H6a1 1 0 0 0-1 1v15h14V5a1 1 0 0 0-1-1h-3"/><path d="M8 11h8M8 15h5"/>',
  board: '<rect x="3" y="4" width="18" height="16" rx="2.5"/><path d="M9 4v16M15 4v16"/>',
  calendar: '<rect x="3" y="5" width="18" height="16" rx="2.5"/><path d="M16 3v4M8 3v4M3 10h18"/>',
  play: '<path d="m8 5 11 7-11 7V5Z"/>',
  send: '<path d="m22 2-7 20-4-9-9-4 20-7Z"/><path d="M22 2 11 13"/>',
  undo: '<path d="M9 14 4 9l5-5"/><path d="M4 9h10a6 6 0 0 1 0 12h-3"/>',
  flag: '<path d="M5 21V4M5 5h13l-2.5 4L18 13H5"/>',
  chat: '<path d="M21 11.5a8.5 8.5 0 0 1-8.5 8.5H7l-4 3v-6.2A8.5 8.5 0 1 1 21 11.5Z"/><path d="M8 10h8M8 14h5"/>',
  file: '<path d="M14 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9Z"/><path d="M14 3v6h6M8 13h8M8 17h5"/>',
  book: '<path d="M4 5.5A2.5 2.5 0 0 1 6.5 3H20v16H6.5A2.5 2.5 0 0 0 4 21.5Z"/><path d="M4 5.5v16M8 7h8M8 11h5"/>',
  search: '<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/>',
};

export const AGENT_LABELS = Object.freeze({
  project_manager: '项目经理 Agent',
  research_agent: '调研 Agent',
  writing_agent: '写作校对 Agent',
});

export function agentLabel(key) {
  if (!key) return 'AI Agent';
  return AGENT_LABELS[key] || key;
}

export function icon(name, extraClass = '') {
  const body = ICONS[name];
  if (!body) return '';
  return `<svg class="icon ${extraClass}" viewBox="0 0 24 24" width="24" height="24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">${body}</svg>`;
}

export function brandMark() {
  return `
    <span class="brand__mark" aria-hidden="true">
      <svg viewBox="0 0 36 36" width="36" height="36" focusable="false">
        <rect width="36" height="36" rx="11" fill="#ED5B3B"/>
        <path d="M8 21.6h20l-4.1 6a2.2 2.2 0 0 1-1.8 1H13.9a2.2 2.2 0 0 1-1.8-1l-4.1-6Z" fill="#FBFCF8"/>
        <path d="M18 8.2v11.8M18 9.2c4 .8 7 3.3 8.6 7.2H18M18 10.5c-3 .9-5 3.1-6.2 5.9H18" fill="none" stroke="#FBFCF8" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"/>
      </svg>
    </span>`;
}

export function brand({ href = '/', subtitle = true, light = false } = {}) {
  return `
    <a class="brand${light ? ' brand--light' : ''}" href="${href}" data-link aria-label="同舟 · 人机协作工作台">
      ${brandMark()}
      <span class="brand__text">
        <span class="brand__word">同舟</span>
        ${subtitle ? '<span class="brand__sub">人机协作工作台</span>' : ''}
      </span>
    </a>`;
}

export function greetingFor(date = new Date()) {
  const hour = date.getHours();
  if (hour < 5) return '夜深了';
  if (hour < 11) return '早上好';
  if (hour < 13) return '中午好';
  if (hour < 18) return '下午好';
  return '晚上好';
}

const shortDateFormat = new Intl.DateTimeFormat('zh-CN', { month: 'long', day: 'numeric' });
const fullDateFormat = new Intl.DateTimeFormat('zh-CN', { year: 'numeric', month: 'long', day: 'numeric' });
const weekdayFormat = new Intl.DateTimeFormat('zh-CN', { weekday: 'short' });
const dateTimeFormat = new Intl.DateTimeFormat('zh-CN', {
  month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false,
});

export function formatShortDate(iso) {
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? '' : shortDateFormat.format(date);
}

export function formatFullDate(iso) {
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? '' : fullDateFormat.format(date);
}

export function formatDateTime(iso) {
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? '' : dateTimeFormat.format(date);
}

export function dateWidget(now = new Date()) {
  return {
    day: String(now.getDate()).padStart(2, '0'),
    month: now.getMonth() + 1,
    weekday: weekdayFormat.format(now),
  };
}

export function appShell(user, content, { active = 'home' } = {}) {
  return `
    <div class="shell">
      <aside class="sidebar">
        ${brand({ href: '/app', light: true })}

        <div class="side-section">
          <p class="side-label">空间导航</p>
          <nav class="side-nav" aria-label="主导航">
            <a class="side-link${active === 'home' ? ' is-active' : ''}" href="/app" data-link>
              ${icon('home')}
              <span>工作台</span>
              ${active === 'home' ? '<span class="side-link__dot" aria-hidden="true"></span>' : ''}
            </a>
          </nav>
        </div>

        <div class="side-principle">
          <span class="side-principle__seal" aria-hidden="true">人定稿</span>
          <p>AI 可以把活干快，<br>正式结论由人拍板。</p>
        </div>

        <div class="side-foot">
          <span class="side-version">完整版本 · v1.0</span>
          <div class="side-user">
            ${avatar(user.displayName, user.id, 'avatar--md')}
            <div class="side-user__meta">
              <strong>${escapeHTML(user.displayName)}</strong>
              <span>@${escapeHTML(user.username)}</span>
            </div>
            <button class="icon-btn icon-btn--dark" type="button" data-action="logout" aria-label="退出登录" title="退出登录">
              ${icon('logout')}
            </button>
          </div>
        </div>
      </aside>

      <div class="shell__content">
        <main id="main" class="main" tabindex="-1">
          <div class="main__inner">${content}</div>
        </main>
      </div>
    </div>`;
}

export function toast(message, { tone = 'default', duration = 4200 } = {}) {
  const host = document.getElementById('toasts');
  if (!host) return;
  const item = document.createElement('div');
  item.className = `toast${tone === 'error' ? ' toast--error' : ''}${tone === 'success' ? ' toast--success' : ''}`;
  item.setAttribute('role', 'status');
  const marker = document.createElement('span');
  marker.className = 'toast__marker';
  marker.setAttribute('aria-hidden', 'true');
  const text = document.createElement('span');
  text.textContent = message;
  item.append(marker, text);
  host.appendChild(item);
  requestAnimationFrame(() => item.classList.add('is-in'));

  const dismiss = () => {
    window.clearTimeout(timer);
    item.classList.remove('is-in');
    item.classList.add('is-out');
    window.setTimeout(() => item.remove(), 240);
  };
  const timer = window.setTimeout(dismiss, duration);
  item.addEventListener('click', dismiss);
}

export function setFormErrors(form, fields) {
  form.querySelectorAll('[data-error-for]').forEach((node) => {
    node.textContent = '';
  });
  form.querySelectorAll('[aria-invalid="true"]').forEach((input) => {
    input.removeAttribute('aria-invalid');
    const field = input.closest('.field');
    if (field) field.classList.remove('has-error');
  });

  let firstInvalid = null;
  for (const [name, message] of Object.entries(fields || {})) {
    const input = form.elements.namedItem(name);
    if (!input || typeof input === 'string' || !input.setAttribute) continue;
    input.setAttribute('aria-invalid', 'true');
    const field = input.closest('.field');
    if (field) {
      field.classList.add('has-error');
      const errorNode = Array.from(field.querySelectorAll('[data-error-for]'))
        .find((node) => node.dataset.errorFor === name);
      if (errorNode) errorNode.textContent = message;
    }
    if (!firstInvalid) firstInvalid = input;
  }
  if (firstInvalid) firstInvalid.focus();
  return firstInvalid;
}

export function clearFieldError(input) {
  if (!input || !input.closest) return;
  const field = input.closest('.field');
  if (!field) return;
  field.classList.remove('has-error');
  input.removeAttribute('aria-invalid');
  field.querySelectorAll('[data-error-for]').forEach((node) => {
    node.textContent = '';
  });
}

export function bindFieldReset(form) {
  form.addEventListener('input', (event) => {
    if (event.target instanceof HTMLElement && event.target.matches('input, textarea')) {
      clearFieldError(event.target);
    }
  });
}

export function setButtonLoading(button, loading, loadingLabel = '处理中…') {
  if (!button) return;
  if (loading) {
    button.dataset.originalHtml = button.innerHTML;
    button.disabled = true;
    button.setAttribute('aria-busy', 'true');
    button.textContent = loadingLabel;
  } else {
    button.disabled = false;
    button.removeAttribute('aria-busy');
    if (button.dataset.originalHtml) {
      button.innerHTML = button.dataset.originalHtml;
      delete button.dataset.originalHtml;
    }
  }
}

export function showFormAlert(alertNode, message) {
  if (!alertNode) return;
  const text = alertNode.querySelector('[data-alert-text]');
  if (text) {
    text.textContent = message;
  } else {
    alertNode.textContent = message;
  }
  alertNode.hidden = !message;
}

export function openDialog(dialog) {
  if (!dialog) return;
  if (typeof dialog.showModal === 'function') {
    if (!dialog.open) dialog.showModal();
  } else {
    dialog.setAttribute('open', '');
  }
}

export function bindDialogChrome(dialog) {
  if (!dialog) return;
  dialog.querySelectorAll('[data-dialog-close]').forEach((button) => {
    button.addEventListener('click', () => dialog.close());
  });
  dialog.addEventListener('click', (event) => {
    if (event.target === dialog) dialog.close();
  });
}

export function countCharacters(text) {
  return Array.from(String(text ?? '')).length;
}
