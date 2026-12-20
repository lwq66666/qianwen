import { api, getCurrentUser, setAuth } from './api.js';
import { appShell, brand, escapeHTML, icon, toast } from './ui.js';
import { renderLanding, renderLogin, renderRegister } from './views/public.js';
import { renderDashboard } from './views/dashboard.js';
import { renderProject } from './views/project.js';

const root = document.getElementById('app');
let renderVersion = 0;

const routes = [
  { match: /^\/$/, access: 'guest', title: '同舟 · 人机协作工作台', view: renderLanding },
  { match: /^\/login$/, access: 'guest', title: '登录 · 同舟', view: renderLogin },
  { match: /^\/register$/, access: 'guest', title: '创建账号 · 同舟', view: renderRegister },
  { match: /^\/app$/, access: 'auth', title: '工作台 · 同舟', view: renderDashboard },
  {
    match: /^\/projects\/(\d+)$/,
    access: 'auth',
    title: '项目空间 · 同舟',
    view: renderProject,
    params: (match) => [Number(match[1])],
  },
];

function normalizePath(pathname) {
  const trimmed = pathname.replace(/\/+$/, '');
  return trimmed || '/';
}

function matchRoute(path) {
  for (const route of routes) {
    const match = path.match(route.match);
    if (match) {
      return { route, params: route.params ? route.params(match) : [] };
    }
  }
  return null;
}

function navigate(to, { replace = false } = {}) {
  const target = new URL(to, window.location.origin);
  if (target.origin !== window.location.origin) {
    window.location.assign(target.href);
    return;
  }
  const next = target.pathname + target.search + target.hash;
  if (replace) {
    window.history.replaceState(null, '', next);
  } else {
    window.history.pushState(null, '', next);
  }
  void renderRoute({ scroll: true });
}

function makeContext(version) {
  return {
    user: getCurrentUser(),
    isCurrent: () => version === renderVersion,
    navigate,
    refresh: () => renderRoute({ scroll: false }),
  };
}

async function renderRoute({ scroll = true } = {}) {
  const version = ++renderVersion;
  const user = getCurrentUser();
  const path = normalizePath(window.location.pathname);
  const matched = matchRoute(path);

  if (!matched) {
    renderNotFound(user);
    return;
  }

  const { route, params } = matched;
  if (route.access === 'auth' && !user) {
    const next = window.location.pathname + window.location.search;
    navigate(`/login?next=${encodeURIComponent(next)}`, { replace: true });
    return;
  }
  if (route.access === 'guest' && user) {
    navigate('/app', { replace: true });
    return;
  }

  document.title = route.title;
  if (scroll) window.scrollTo(0, 0);
  const ctx = makeContext(version);
  try {
    await route.view(root, ctx, ...params);
  } catch (error) {
    if (version !== renderVersion) return;
    console.error(error);
    renderFatal(error && error.message ? error.message : '页面遇到了一点问题。');
  }
}

function renderNotFound(user) {
  document.title = '页面不存在 · 同舟';
  const card = `
    <div class="missing-card">
      <span class="missing-card__code" aria-hidden="true">404</span>
      <p class="eyebrow">PAGE NOT FOUND / 走错甲板了</p>
      <h1>这一页不在船上。</h1>
      <p>链接可能已经失效，或者地址敲错了一个字。回到工作台，继续手上的事情。</p>
      <a class="btn btn--primary" href="${user ? '/app' : '/'}" data-link>${user ? '回到工作台' : '回到首页'} ${icon('arrowRight')}</a>
    </div>`;

  if (user) {
    root.innerHTML = appShell(user, `<section class="page missing-page">${card}</section>`);
  } else {
    root.innerHTML = `
      <div class="public-missing">
        <header class="site-header wrap">
          ${brand({ href: '/', subtitle: true })}
          <nav class="site-nav" aria-label="账户">
            <a class="site-nav__login" href="/login" data-link>登录</a>
            <a class="btn btn--ink btn--sm" href="/register" data-link>创建账号 ${icon('arrowUpRight')}</a>
          </nav>
        </header>
        <main class="wrap missing-page" id="main">${card}</main>
      </div>`;
  }
}

function renderFatal(message) {
  root.innerHTML = `
    <main class="boot-error" id="main">
      <div class="boot-error__card">
        <p class="eyebrow">SOMETHING WENT OFF COURSE</p>
        <h1>船身晃了一下。</h1>
        <p>${escapeHTML(message || '页面遇到了一点问题。')}</p>
        <button class="btn btn--primary" type="button" data-reload>重新加载 ${icon('arrowRight')}</button>
      </div>
    </main>`;
  const retry = root.querySelector('[data-reload]');
  if (retry) retry.addEventListener('click', () => window.location.reload());
}

function renderBootError(error) {
  root.innerHTML = `
    <main class="boot-error" id="main">
      <div class="boot-error__card">
        ${brand({ href: '/', subtitle: true })}
        <p class="eyebrow">OFFLINE / 暂时没连上</p>
        <h1>码头还没准备好。</h1>
        <p>${escapeHTML(error && error.message ? error.message : '无法连接同舟服务。')}</p>
        <button class="btn btn--primary" type="button" data-reload>重新连接 ${icon('arrowRight')}</button>
      </div>
    </main>`;
  const retry = root.querySelector('[data-reload]');
  if (retry) retry.addEventListener('click', () => window.location.reload());
}

async function handleLogout(button) {
  if (button) button.disabled = true;
  try {
    await api.logout();
  } catch (error) {
    if (error.code !== 'AUTH_REQUIRED') {
      toast(error.message || '退出登录没有成功，请稍后再试。', { tone: 'error' });
      if (button) button.disabled = false;
      return;
    }
  }
  setAuth(null);
  navigate('/', { replace: true });
  toast('已退出登录。');
}

async function boot() {
  try {
    const data = await api.me();
    if (data.authenticated) {
      setAuth(data.user, data.csrfToken);
    } else {
      setAuth(null);
    }
  } catch (error) {
    renderBootError(error);
    return;
  }
  await renderRoute();
}

document.addEventListener('click', (event) => {
  if (!(event.target instanceof Element)) return;

  const logoutButton = event.target.closest('[data-action="logout"]');
  if (logoutButton) {
    event.preventDefault();
    void handleLogout(logoutButton);
    return;
  }

  const link = event.target.closest('a[data-link]');
  if (!link) return;
  if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
  if (link.target || link.hasAttribute('download')) return;
  const href = link.getAttribute('href');
  if (!href) return;
  const target = new URL(link.href, window.location.href);
  if (target.origin !== window.location.origin) return;
  event.preventDefault();
  navigate(target.pathname + target.search + target.hash);
});

window.addEventListener('popstate', () => {
  void renderRoute({ scroll: false });
});

window.addEventListener('auth:expired', () => {
  const path = normalizePath(window.location.pathname);
  if (path === '/login' || path === '/register') return;
  const next = window.location.pathname + window.location.search;
  toast('登录已过期，请重新登录。', { tone: 'error' });
  navigate(`/login?next=${encodeURIComponent(next)}`, { replace: true });
});

void boot();

