import { api } from '../api.js';
import {
  appShell,
  avatar,
  bindDialogChrome,
  bindFieldReset,
  countCharacters,
  dateWidget,
  escapeHTML,
  formatShortDate,
  greetingFor,
  hashTone,
  icon,
  openDialog,
  setButtonLoading,
  setFormErrors,
  showFormAlert,
  toast,
} from '../ui.js';

function projectCard(project) {
  const name = escapeHTML(project.name);
  const description = project.description
    ? `<p class="project-card__desc">${escapeHTML(project.description)}</p>`
    : '<p class="project-card__desc is-muted">还没有项目说明。</p>';
  const roleLabel = project.role === 'owner' ? '负责人' : '成员';
  const roleClass = project.role === 'owner' ? 'role-chip--owner' : 'role-chip--member';
  const extraMembers = project.memberCount > 1
    ? `<span class="avatar avatar--sm avatar--more">+${Number(project.memberCount) - 1}</span>`
    : '';

  return `
    <a class="project-card tone-${hashTone(project.id)}" href="/projects/${Number(project.id)}" data-link aria-label="打开项目：${name}">
      <div class="project-card__top">
        <span class="role-chip ${roleClass}">${roleLabel}</span>
        <span class="project-card__arrow" aria-hidden="true">${icon('arrowUpRight')}</span>
      </div>
      <div class="project-card__body">
        <h3 class="project-card__name">${name}</h3>
        ${description}
      </div>
      <div class="project-card__foot">
        <span class="avatar-stack" aria-hidden="true">
          ${avatar(project.ownerName, project.ownerId, 'avatar--sm')}
          ${extraMembers}
        </span>
        <span class="project-card__meta">${Number(project.memberCount)} 位成员<span class="meta-dot" aria-hidden="true">·</span>更新于 ${formatShortDate(project.updatedAt)}</span>
      </div>
    </a>`;
}

function emptyDesk() {
  return `
    <section class="empty-desk" aria-labelledby="empty-title">
      <div class="empty-desk__copy">
        <p class="eyebrow">FRESH START / 从一张空桌开始</p>
        <h2 class="empty-desk__title" id="empty-title">桌面空着，<br>正好开始。</h2>
        <p class="empty-desk__lead">先建一个项目，把想法和同学请进来。任务看板、文档、讨论和 AI 队友，会在这个空间里逐一就位。</p>
        <button class="btn btn--primary btn--lg" type="button" data-open-create>
          新建第一个项目 ${icon('arrowRight')}
        </button>
        <p class="empty-desk__small">${icon('lock')} 每个项目都有独立的成员与内容边界。</p>
      </div>
      <div class="desk-art" aria-hidden="true">
        <div class="desk-art__backdrop"></div>
        <div class="desk-sheet desk-sheet--left">
          <span class="desk-sheet__eyebrow">TASK / 01</span>
          <span class="desk-line desk-line--70"></span>
          <span class="desk-line desk-line--45"></span>
        </div>
        <div class="desk-sheet desk-sheet--right">
          <span class="desk-sheet__eyebrow">TASK / 02</span>
          <span class="desk-line desk-line--55"></span>
          <span class="desk-line desk-line--80"></span>
        </div>
        <div class="desk-sheet desk-sheet--main">
          <div class="desk-sheet__head">
            <span class="desk-plan-chip"></span>
            <span class="desk-sheet__label">新的项目空间</span>
          </div>
          <div class="desk-sheet__title"></div>
          <span class="desk-line desk-line--90"></span>
          <span class="desk-line desk-line--100"></span>
          <span class="desk-line desk-line--60"></span>
          <div class="desk-sheet__foot">
            <span class="desk-dot"></span>
            <span class="desk-dot desk-dot--blue"></span>
            <span class="desk-dot desk-dot--coral"></span>
          </div>
          <span class="desk-seal">待你<br>开始</span>
        </div>
      </div>
    </section>`;
}

function createProjectDialog() {
  return `
    <dialog class="modal" id="create-project-dialog" aria-labelledby="create-project-title">
      <div class="modal__panel">
        <header class="modal__head">
          <div>
            <p class="eyebrow">NEW PROJECT / 新空间</p>
            <h2 class="modal__title" id="create-project-title">新建项目</h2>
          </div>
          <button class="icon-btn" type="button" data-dialog-close aria-label="关闭新建项目窗口">${icon('close')}</button>
        </header>
        <p class="modal__desc">先定下名字和方向，成员可以稍后再邀请。</p>
        <form id="create-project-form" novalidate>
          <div class="form-alert form-alert--compact" role="alert" tabindex="-1" hidden>
            ${icon('alert')}
            <span data-alert-text></span>
          </div>
          <div class="field">
            <div class="field__label-row"><label for="project-name">项目名称</label></div>
            <input class="input" id="project-name" name="name" type="text" maxlength="60" required
                   autocomplete="off" placeholder="例如：人工智能行业调研报告"
                   aria-describedby="project-name-error">
            <p class="field__error" id="project-name-error" data-error-for="name" aria-live="polite"></p>
          </div>
          <div class="field">
            <div class="field__label-row">
              <label for="project-description">项目说明 <span class="label-optional">选填</span></label>
              <span class="char-count" data-count-for="project-description">0 / 500</span>
            </div>
            <textarea class="input textarea" id="project-description" name="description" rows="4" maxlength="500"
                      placeholder="要解决什么问题，交付什么？例如：两周内完成一份 3000 字的人工智能行业调研报告。"
                      aria-describedby="project-description-error"></textarea>
            <p class="field__error" id="project-description-error" data-error-for="description" aria-live="polite"></p>
          </div>
          <div class="modal__actions">
            <button class="btn btn--ghost" type="button" data-dialog-close>取消</button>
            <button class="btn btn--primary" type="submit">创建项目 ${icon('arrowRight')}</button>
          </div>
        </form>
      </div>
    </dialog>`;
}

function dashboardContent(user, projects) {
  const widget = dateWidget();
  const hasProjects = projects.length > 0;
  const lead = hasProjects
    ? '选一个项目继续，或者把新的想法放到桌面上。'
    : '把想法放到桌面上，团队就知道从哪里开始。';
  const section = hasProjects
    ? `
      <section class="projects-section" aria-labelledby="projects-title">
        <div class="section-bar">
          <div class="section-bar__title">
            <h2 id="projects-title">进行中的项目</h2>
            <span class="count-badge" aria-label="${projects.length} 个项目">${projects.length}</span>
          </div>
          <button class="btn btn--primary btn--md" type="button" data-open-create>
            ${icon('plus')}新建项目
          </button>
        </div>
        <div class="project-grid">
          ${projects.map(projectCard).join('')}
        </div>
      </section>`
    : emptyDesk();

  return `
    <section class="page dashboard">
      <header class="dash-head">
        <div class="dash-head__copy">
          <p class="eyebrow">WORKBENCH / 工作台</p>
          <h1 class="dash-greeting">${greetingFor()}，<span>${escapeHTML(user.displayName)}</span>。</h1>
          <p class="dash-lead">${lead}</p>
        </div>
        <div class="dash-date" aria-hidden="true">
          <span class="dash-date__day">${widget.day}</span>
          <span class="dash-date__rest">${widget.month} 月<br>${widget.weekday}</span>
        </div>
      </header>
      ${section}
      ${createProjectDialog()}
    </section>`;
}

function loadingContent() {
  return `
    <section class="page page--loading" aria-busy="true" aria-live="polite">
      <div class="skeleton skeleton--eyebrow"></div>
      <div class="skeleton skeleton--title"></div>
      <div class="skeleton skeleton--lead"></div>
      <div class="loading-grid" aria-hidden="true">
        <div class="skeleton-card"></div>
        <div class="skeleton-card"></div>
        <div class="skeleton-card"></div>
      </div>
      <span class="sr-only">正在整理你的项目…</span>
    </section>`;
}

function errorContent(message) {
  return `
    <section class="page error-page" role="alert">
      <div class="error-card">
        <span class="error-card__mark" aria-hidden="true">${icon('alert')}</span>
        <p class="eyebrow">CONNECTION / 暂时没连上</p>
        <h1>桌面暂时没有整理好。</h1>
        <p>${escapeHTML(message || '项目列表加载失败，请稍后再试。')}</p>
        <button class="btn btn--primary" type="button" data-retry>重新加载 ${icon('arrowRight')}</button>
      </div>
    </section>`;
}

function bindDashboard(root, ctx) {
  root.querySelectorAll('[data-retry]').forEach((button) => {
    button.addEventListener('click', () => ctx.refresh());
  });

  const dialog = document.getElementById('create-project-dialog');
  const form = document.getElementById('create-project-form');
  if (!dialog || !form) return;

  const alertNode = dialog.querySelector('[role="alert"]');
  const submit = form.querySelector('button[type="submit"]');
  const nameInput = form.elements.namedItem('name');
  const descriptionInput = form.elements.namedItem('description');
  const counter = dialog.querySelector('[data-count-for="project-description"]');
  const updateCounter = () => {
    counter.textContent = `${countCharacters(descriptionInput.value)} / 500`;
  };
  updateCounter();
  descriptionInput.addEventListener('input', updateCounter);
  bindFieldReset(form);
  bindDialogChrome(dialog);
  form.addEventListener('input', () => {
    if (!alertNode.hidden) showFormAlert(alertNode, '');
  });

  root.querySelectorAll('[data-open-create]').forEach((button) => {
    button.addEventListener('click', () => {
      showFormAlert(alertNode, '');
      setFormErrors(form, {});
      openDialog(dialog);
      requestAnimationFrame(() => nameInput.focus());
    });
  });

  dialog.addEventListener('close', () => {
    showFormAlert(alertNode, '');
    setFormErrors(form, {});
  });

  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    showFormAlert(alertNode, '');

    const name = nameInput.value.trim().replace(/\s+/g, ' ');
    const description = descriptionInput.value.trim();
    const errors = {};
    const nameCount = countCharacters(name);
    if (nameCount < 1 || nameCount > 60) errors.name = '项目名称需为 1–60 个字符';
    if (countCharacters(description) > 500) errors.description = '项目说明最多 500 个字符';
    if (Object.keys(errors).length > 0) {
      setFormErrors(form, errors);
      return;
    }

    setButtonLoading(submit, true, '正在创建…');
    try {
      const project = await api.createProject({ name, description });
      dialog.close();
      form.reset();
      updateCounter();
      toast('项目已创建，空间准备好了。', { tone: 'success' });
      ctx.navigate(`/projects/${Number(project.id)}`);
    } catch (error) {
      if (error.fields) {
        setFormErrors(form, error.fields);
      } else {
        showFormAlert(alertNode, error.message || '项目没有创建成功，请稍后再试。');
        alertNode.focus();
      }
      setButtonLoading(submit, false);
    }
  });
}

export async function renderDashboard(root, ctx) {
  root.innerHTML = appShell(ctx.user, loadingContent());

  let projects;
  try {
    const data = await api.listProjects();
    projects = data.projects;
  } catch (error) {
    if (!ctx.isCurrent()) return;
    root.innerHTML = appShell(ctx.user, errorContent(error.message));
    root.querySelectorAll('[data-retry]').forEach((button) => {
      button.addEventListener('click', () => ctx.refresh());
    });
    return;
  }
  if (!ctx.isCurrent()) return;

  root.innerHTML = appShell(ctx.user, dashboardContent(ctx.user, projects));
  bindDashboard(root, ctx);
}

