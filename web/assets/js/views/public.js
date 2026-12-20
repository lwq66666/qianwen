import { api, setAuth } from '../api.js';
import {
  avatar,
  bindFieldReset,
  brand,
  icon,
  setButtonLoading,
  setFormErrors,
  showFormAlert,
  toast,
} from '../ui.js';

/* ------------------------------------------------------------------ */
/* Landing                                                             */
/* ------------------------------------------------------------------ */

function landingTemplate() {
  const year = new Date().getFullYear();
  return `
  <div class="site site--landing">
    <header class="site-header wrap">
      ${brand({ href: '/', subtitle: true })}
      <nav class="site-nav" aria-label="账户">
        <a class="site-nav__login" href="/login" data-link>登录</a>
        <a class="btn btn--ink btn--sm" href="/register" data-link>
          创建账号 ${icon('arrowUpRight')}
        </a>
      </nav>
    </header>

    <main id="main">
      <section class="hero wrap" aria-labelledby="hero-title">
        <div class="hero__copy">
          <p class="eyebrow hero__eyebrow"><span class="eyebrow__dot" aria-hidden="true"></span>HUMAN-IN-THE-LOOP TEAMWORK</p>
          <h1 class="hero__title" id="hero-title">
            <span class="hero__line hero__line--first">AI 负责快，</span>
            <span class="hero__line hero__line--second">你负责对。</span>
          </h1>
          <p class="hero__lead">
            同舟是为人机混合团队打造的项目工作台。AI 队友拆解任务、调研、起草；每一份重要产出，都要经过你的<strong>“定稿章”</strong>，才会成为团队的正式结论。
          </p>
          <div class="hero__actions">
            <a class="btn btn--primary btn--lg" href="/register" data-link>
              创建团队空间 ${icon('arrowRight')}
            </a>
            <a class="btn btn--ghost btn--lg" href="/login" data-link>已有账号，登录</a>
          </div>
          <ul class="hero__proof" aria-label="产品原则">
            <li><span class="proof-dot proof-dot--blue" aria-hidden="true"></span>人类与 Agent 同在一个项目</li>
            <li><span class="proof-dot proof-dot--coral" aria-hidden="true"></span>重要输出先审核，再入库</li>
          </ul>
        </div>

        <div class="hero__stage" role="img" aria-label="产品示意：调研 Agent 提交了一份报告草稿，状态是待审核，盖着“待人定稿”的印章，等待人类通过后才进入项目知识库。">
          <div class="stage-meta">
            <span>PROJECT SPACE</span>
            <span class="stage-meta__sep" aria-hidden="true"></span>
            <span>人工智能行业调研报告</span>
          </div>

          <div class="stage-ticket" aria-hidden="true">
            <span class="stage-ticket__index">03</span>
            <span class="stage-ticket__copy">
              <strong>撰写调研报告草稿</strong>
              <span>写作 Agent · 已提交 v2</span>
            </span>
            <span class="stage-ticket__state">待审核</span>
          </div>

          <article class="proof-card" aria-hidden="true">
            <header class="proof-card__head">
              <span class="chip chip--agent">${icon('spark')}Agent 草稿</span>
              <span class="review-flag">待审核</span>
            </header>
            <p class="proof-card__kicker">调研报告 / 行业现状</p>
            <h2 class="proof-card__title">国产大模型的下一步，<br>不只是参数更大。</h2>
            <p class="proof-card__excerpt">行业关注点正从参数规模，转向推理成本、开源生态与真实场景的落地能力……</p>
            <div class="proof-card__annotation">
              <span class="proof-card__mark" aria-hidden="true">↳</span>
              <span>修改意见：补充国产大模型案例，删去重复数据。</span>
            </div>
            <footer class="proof-card__foot">
              <span class="proof-avatars">${avatar('林夏', 7, 'avatar--sm')}${avatar('周舟', 2, 'avatar--sm')}</span>
              <span>等待人类审核</span>
            </footer>
          </article>

          <div class="seal" aria-hidden="true">
            <span class="seal__big">待人<br>定稿</span>
            <span class="seal__small">HUMAN DECIDES</span>
          </div>

          <p class="stage-footnote" aria-hidden="true"><span class="stage-footnote__dot"></span>未审核的草稿，不会进入项目知识库。</p>
        </div>
      </section>

      <section class="workflow wrap" aria-labelledby="workflow-title">
        <div class="workflow__head">
          <p class="eyebrow"><span class="eyebrow__line" aria-hidden="true"></span>HOW IT MOVES / 工作方式</p>
          <h2 class="section-title" id="workflow-title">把“我来定稿”<br>写进流程里。</h2>
          <p class="workflow__intro">不是让 AI 替团队做决定。是让团队把力气花在真正需要判断的地方。</p>
        </div>
        <ol class="workflow__steps">
          <li class="workflow-step">
            <span class="workflow-step__num">01</span>
            <h3>把目标放到桌上</h3>
            <p>在项目里说清要交付什么。项目经理 Agent 把它拆成任务与依赖，方案由人类确认后才下发。</p>
            <span class="workflow-step__who">人类发起 · Agent 拆解</span>
          </li>
          <li class="workflow-step">
            <span class="workflow-step__num">02</span>
            <h3>AI 队友分头行动</h3>
            <p>调研 Agent 找素材，写作 Agent 起草。它们只把审核通过的内容当作团队事实，每一步都有记录。</p>
            <span class="workflow-step__who">Agent 执行 · 工具可追溯</span>
          </li>
          <li class="workflow-step workflow-step--gate">
            <span class="workflow-step__num">03</span>
            <h3>你点头，才算定稿</h3>
            <p>草稿停在审核闸门前。你可以直接改、驳回，或通过。通过后的版本，才会进入正式知识库。</p>
            <span class="workflow-step__who">人类审核 · 通过才入库</span>
          </li>
        </ol>
      </section>

      <section class="closing wrap" aria-labelledby="closing-title">
        <div class="closing__panel">
          <div class="closing__main">
            <p class="eyebrow eyebrow--on-dark">A SMALL PROMISE / 一点坚持</p>
            <h2 class="closing__title" id="closing-title">工具会越来越快。<br><span>判断，仍然由你。</span></h2>
          </div>
          <div class="closing__side">
            <p>从一个小项目开始，把 AI 的效率和人的判断放进同一条工作流。</p>
            <a class="btn btn--light btn--lg" href="/register" data-link>
              开始第一个项目 ${icon('arrowRight')}
            </a>
          </div>
          <span class="closing__watermark" aria-hidden="true">舟</span>
        </div>
      </section>
    </main>

    <footer class="site-footer wrap">
      <div class="site-footer__brand">
        ${brand({ href: '/', subtitle: false })}
        <span>认真协作的小组而作。</span>
      </div>
      <span class="site-footer__meta">© ${year} 同舟 · HUMAN IN THE LOOP</span>
    </footer>
  </div>`;
}

export function renderLanding(root) {
  root.innerHTML = landingTemplate();
}

/* ------------------------------------------------------------------ */
/* Auth shared                                                         */
/* ------------------------------------------------------------------ */

function rawNext() {
  return new URLSearchParams(window.location.search).get('next') || '';
}

function safeNext() {
  const next = rawNext();
  // Only allow same-origin absolute paths. Backslashes are normalized to
  // slashes by browser URL parsing, so "/\evil.example" must be rejected too.
  if (!next || !next.startsWith('/') || next.startsWith('//') || next.includes('\\') || /[\u0000-\u001f]/.test(next)) {
    return '/app';
  }
  let target;
  try {
    target = new URL(next, window.location.origin);
  } catch {
    return '/app';
  }
  if (target.origin !== window.location.origin) return '/app';
  if (target.pathname === '/login' || target.pathname === '/register') return '/app';
  return target.pathname + target.search + target.hash;
}

function switchHref(path) {
  const next = rawNext();
  return next ? `${path}?next=${encodeURIComponent(next)}` : path;
}

function authAside() {
  return `
    <aside class="auth-aside">
      ${brand({ href: '/', light: true })}
      <div class="auth-aside__middle">
        <p class="eyebrow eyebrow--on-dark">HUMAN-IN-THE-LOOP</p>
        <p class="auth-quote">先把事情<br>做出来，<br><span>再由你定稿。</span></p>
        <div class="auth-aside__note">
          <span class="auth-aside__seal" aria-hidden="true">人定稿</span>
          <p>AI 可以起草一百次。<br>成为团队结论的那一次，<br>必须由人点头。</p>
        </div>
      </div>
      <p class="auth-aside__foot">同舟 / 人机协作工作台</p>
    </aside>`;
}

function authShell({ mode, wide = false, title, description, body }) {
  return `
    <div class="auth-page">
      ${authAside()}
      <main class="auth-main" id="main">
        <div class="auth-panel${wide ? ' auth-panel--wide' : ''}">
          <a class="back-link back-link--quiet" href="/" data-link>${icon('arrowLeft')}回到首页</a>
          <p class="eyebrow">ACCOUNT / ${mode === 'login' ? '登录' : '注册'}</p>
          <h1 class="auth-title">${title}</h1>
          <p class="auth-desc">${description}</p>
          ${body}
        </div>
      </main>
    </div>`;
}

function passwordToggle(controlId) {
  return `<button class="input-action" type="button" data-toggle-password aria-controls="${controlId}" aria-pressed="false" aria-label="显示密码">显示</button>`;
}

function bindPasswordToggles(root) {
  root.querySelectorAll('[data-toggle-password]').forEach((button) => {
    button.addEventListener('click', () => {
      const target = document.getElementById(button.getAttribute('aria-controls') || '');
      if (!target) return;
      const showing = target.type === 'text';
      target.type = showing ? 'password' : 'text';
      button.textContent = showing ? '显示' : '隐藏';
      button.setAttribute('aria-pressed', String(!showing));
      button.setAttribute('aria-label', showing ? '显示密码' : '隐藏密码');
    });
  });
}

function alertMarkup(id) {
  return `
    <div class="form-alert" id="${id}" role="alert" tabindex="-1" hidden>
      ${icon('alert')}
      <span data-alert-text></span>
    </div>`;
}

/* ------------------------------------------------------------------ */
/* Login                                                               */
/* ------------------------------------------------------------------ */

function loginTemplate() {
  return authShell({
    mode: 'login',
    title: '欢迎回来。',
    description: '登录后，继续你的项目、成员和下一次审核。',
    body: `
      ${alertMarkup('login-alert')}
      <form id="login-form" novalidate>
        <div class="field">
          <div class="field__label-row"><label for="login-account">用户名或邮箱</label></div>
          <input class="input" id="login-account" name="account" type="text" autocomplete="username"
                 autocapitalize="none" spellcheck="false" maxlength="254" required
                 placeholder="例如：linxia 或 linxia@example.com" aria-describedby="login-account-error">
          <p class="field__error" id="login-account-error" data-error-for="account" aria-live="polite"></p>
        </div>
        <div class="field">
          <div class="field__label-row"><label for="login-password">密码</label></div>
          <div class="input-with-action">
            <input class="input" id="login-password" name="password" type="password"
                   autocomplete="current-password" required aria-describedby="login-password-error">
            ${passwordToggle('login-password')}
          </div>
          <p class="field__error" id="login-password-error" data-error-for="password" aria-live="polite"></p>
        </div>
        <button class="btn btn--primary btn--lg btn--full" id="login-submit" type="submit">
          登录 ${icon('arrowRight')}
        </button>
      </form>
      <p class="auth-switch">还没有账号？<a href="${switchHref('/register')}" data-link>创建一个</a></p>
      <p class="auth-fineprint">${icon('lock')} 登录状态只保存在当前浏览器，7 天后自动失效。</p>`,
  });
}

export function renderLogin(root, ctx) {
  root.innerHTML = loginTemplate();
  bindPasswordToggles(root);

  const form = document.getElementById('login-form');
  const alertNode = document.getElementById('login-alert');
  const submit = document.getElementById('login-submit');
  bindFieldReset(form);
  form.addEventListener('input', () => {
    if (!alertNode.hidden) showFormAlert(alertNode, '');
  });
  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    showFormAlert(alertNode, '');

    const account = form.elements.namedItem('account').value.trim();
    const password = form.elements.namedItem('password').value;
    const errors = {};
    if (!account) errors.account = '请输入用户名或邮箱';
    if (!password) errors.password = '请输入密码';
    if (Object.keys(errors).length > 0) {
      setFormErrors(form, errors);
      return;
    }

    setButtonLoading(submit, true, '正在登录…');
    try {
      const data = await api.login({ account, password });
      setAuth(data.user, data.csrfToken);
      toast(`欢迎回来，${data.user.displayName}。`, { tone: 'success' });
      ctx.navigate(safeNext(), { replace: true });
    } catch (error) {
      if (error.fields) setFormErrors(form, error.fields);
      showFormAlert(alertNode, error.message || '登录没有成功，请稍后再试。');
      alertNode.focus();
      setButtonLoading(submit, false);
    }
  });
}

/* ------------------------------------------------------------------ */
/* Register                                                            */
/* ------------------------------------------------------------------ */

function registerTemplate() {
  return authShell({
    mode: 'register',
    wide: true,
    title: '先认识一下。',
    description: '创建账号后，就可以邀请同学，一起把项目空间搭起来。',
    body: `
      ${alertMarkup('register-alert')}
      <form id="register-form" novalidate>
        <div class="field-grid">
          <div class="field">
            <div class="field__label-row"><label for="register-name">怎么称呼你</label></div>
            <input class="input" id="register-name" name="displayName" type="text"
                   autocomplete="nickname" maxlength="30" required placeholder="例如：林夏"
                   aria-describedby="register-name-error">
            <p class="field__error" id="register-name-error" data-error-for="displayName" aria-live="polite"></p>
          </div>
          <div class="field">
            <div class="field__label-row"><label for="register-username">用户名</label></div>
            <input class="input" id="register-username" name="username" type="text"
                   autocomplete="username" autocapitalize="none" spellcheck="false" maxlength="20" required
                   placeholder="例如：linxia" aria-describedby="register-username-hint register-username-error">
            <p class="field__hint" id="register-username-hint">3–20 位，字母开头；用于 @ 提及</p>
            <p class="field__error" id="register-username-error" data-error-for="username" aria-live="polite"></p>
          </div>
        </div>

        <div class="field">
          <div class="field__label-row"><label for="register-email">邮箱</label></div>
          <input class="input" id="register-email" name="email" type="email" autocomplete="email"
                 autocapitalize="none" spellcheck="false" maxlength="254" required placeholder="name@example.com"
                 aria-describedby="register-email-error">
          <p class="field__error" id="register-email-error" data-error-for="email" aria-live="polite"></p>
        </div>

        <div class="field">
          <div class="field__label-row"><label for="register-password">密码</label></div>
          <div class="input-with-action">
            <input class="input" id="register-password" name="password" type="password"
                   autocomplete="new-password" required aria-describedby="register-password-hint register-password-error">
            ${passwordToggle('register-password')}
          </div>
          <p class="field__hint" id="register-password-hint">至少 8 位，同时包含字母和数字</p>
          <p class="field__error" id="register-password-error" data-error-for="password" aria-live="polite"></p>
        </div>

        <div class="field">
          <div class="field__label-row"><label for="register-confirm">确认密码</label></div>
          <div class="input-with-action">
            <input class="input" id="register-confirm" name="confirm" type="password"
                   autocomplete="new-password" required aria-describedby="register-confirm-error">
            ${passwordToggle('register-confirm')}
          </div>
          <p class="field__error" id="register-confirm-error" data-error-for="confirm" aria-live="polite"></p>
        </div>

        <button class="btn btn--primary btn--lg btn--full" id="register-submit" type="submit">
          创建账号 ${icon('arrowRight')}
        </button>
      </form>
      <p class="auth-switch">已经有账号了？<a href="${switchHref('/login')}" data-link>直接登录</a></p>
      <p class="auth-fineprint">${icon('lock')} 密码只保存为不可逆的哈希；我们不会显示给任何人。</p>`,
  });
}

export function renderRegister(root, ctx) {
  root.innerHTML = registerTemplate();
  bindPasswordToggles(root);

  const form = document.getElementById('register-form');
  const alertNode = document.getElementById('register-alert');
  const submit = document.getElementById('register-submit');
  bindFieldReset(form);
  form.addEventListener('input', () => {
    if (!alertNode.hidden) showFormAlert(alertNode, '');
  });

  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    showFormAlert(alertNode, '');

    const displayName = form.elements.namedItem('displayName').value.trim();
    const rawUsername = form.elements.namedItem('username').value.trim();
    const username = rawUsername.toLowerCase();
    const email = form.elements.namedItem('email').value.trim().toLowerCase();
    const password = form.elements.namedItem('password').value;
    const confirm = form.elements.namedItem('confirm').value;

    const errors = {};
    const nameCount = Array.from(displayName).length;
    if (nameCount < 1 || nameCount > 30) errors.displayName = '昵称需为 1–30 个字符';
    if (!/^[a-z][a-z0-9_]{2,19}$/.test(username)) {
      errors.username = '用户名需以字母开头，3–20 位，只能包含字母、数字和下划线';
    }
    if (email.length > 254 || !/^[^\s@]+@[^\s@]+\.[^\s@]{2,}$/.test(email)) {
      errors.email = '请输入有效的邮箱地址';
    }
    if (new TextEncoder().encode(password).length > 72) {
      errors.password = '密码过长，最多 72 个字节（通常约 72 个英文字符）';
    } else if (Array.from(password).length < 8) {
      errors.password = '密码至少需要 8 位';
    } else if (!/[\p{L}]/u.test(password) || !/\p{Nd}/u.test(password)) {
      errors.password = '密码需要同时包含字母和数字';
    }
    if (!confirm) {
      errors.confirm = '请再输入一次密码';
    } else if (confirm !== password) {
      errors.confirm = '两次输入的密码不一致';
    }
    if (Object.keys(errors).length > 0) {
      setFormErrors(form, errors);
      return;
    }

    setButtonLoading(submit, true, '正在创建账号…');
    try {
      const data = await api.register({ username, email, displayName, password });
      setAuth(data.user, data.csrfToken);
      toast(`账号已创建，欢迎上船，${data.user.displayName}。`, { tone: 'success' });
      ctx.navigate(safeNext(), { replace: true });
    } catch (error) {
      if (error.fields) {
        setFormErrors(form, error.fields);
        if (error.code === 'ACCOUNT_TAKEN') showFormAlert(alertNode, error.message);
      } else {
        showFormAlert(alertNode, error.message || '创建账号没有成功，请稍后再试。');
        alertNode.focus();
      }
      setButtonLoading(submit, false);
    }
  });
}
