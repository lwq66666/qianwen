import { api } from '../api.js';
import {
  appShell,
  avatar,
  bindDialogChrome,
  bindFieldReset,
  escapeHTML,
  formatFullDate,
  hashTone,
  icon,
  openDialog,
  setButtonLoading,
  setFormErrors,
  showFormAlert,
  toast,
} from '../ui.js';

function memberRow(member, { isOwner, currentUserId }) {
  const canRemove = isOwner && member.role !== 'owner' && member.userId !== currentUserId;
  return `
    <li class="member-row">
      ${avatar(member.displayName, member.userId, 'avatar--md')}
      <div class="member-row__who">
        <strong>${escapeHTML(member.displayName)}</strong>
        <span>@${escapeHTML(member.username)}</span>
      </div>
      <span class="member-role${member.role === 'owner' ? ' member-role--owner' : ''}">${member.role === 'owner' ? '负责人' : '成员'}</span>
      ${canRemove ? `<button class="text-button text-button--danger" type="button" data-remove-member="${Number(member.userId)}" data-member-name="${escapeHTML(member.displayName)}" aria-label="移除 ${escapeHTML(member.displayName)}">移除</button>` : ''}
    </li>`;
}

function addMemberDialog() {
  return `
    <dialog class="modal" id="add-member-dialog" aria-labelledby="add-member-title">
      <div class="modal__panel">
        <header class="modal__head">
          <div>
            <p class="eyebrow">INVITE / 邀请同学</p>
            <h2 class="modal__title" id="add-member-title">把同学请进来</h2>
          </div>
          <button class="icon-btn" type="button" data-dialog-close aria-label="关闭邀请成员窗口">${icon('close')}</button>
        </header>
        <p class="modal__desc">输入对方注册时使用的用户名或邮箱。加入后，对方就能看到这个项目空间。</p>
        <form id="add-member-form" novalidate>
          <div class="form-alert form-alert--compact" role="alert" tabindex="-1" hidden>
            ${icon('alert')}
            <span data-alert-text></span>
          </div>
          <div class="field">
            <div class="field__label-row"><label for="add-member-account">用户名或邮箱</label></div>
            <input class="input" id="add-member-account" name="account" type="text" maxlength="254" required
                   autocomplete="off" autocapitalize="none" spellcheck="false"
                   placeholder="例如：zhouzhou 或 zhouzhou@example.com" aria-describedby="add-member-account-hint add-member-account-error">
            <p class="field__hint" id="add-member-account-hint">对方需要先创建同舟账号。</p>
            <p class="field__error" id="add-member-account-error" data-error-for="account" aria-live="polite"></p>
          </div>
          <div class="modal__actions">
            <button class="btn btn--ghost" type="button" data-dialog-close>取消</button>
            <button class="btn btn--primary" type="submit">邀请加入 ${icon('arrowRight')}</button>
          </div>
        </form>
      </div>
    </dialog>`;
}

function removeMemberDialog() {
  return `
    <dialog class="modal modal--small" id="remove-member-dialog" aria-labelledby="remove-member-title">
      <div class="modal__panel">
        <header class="modal__head">
          <div>
            <p class="eyebrow eyebrow--danger">REMOVE MEMBER / 移出成员</p>
            <h2 class="modal__title" id="remove-member-title">要请 <span data-remove-name></span> 离开吗？</h2>
          </div>
          <button class="icon-btn" type="button" data-dialog-close aria-label="关闭移除成员窗口">${icon('close')}</button>
        </header>
        <p class="modal__desc">移出后，对方将无法再访问这个项目空间。之后你仍然可以重新邀请。</p>
        <div class="form-alert form-alert--compact" role="alert" tabindex="-1" hidden>
          ${icon('alert')}
          <span data-alert-text></span>
        </div>
        <div class="modal__actions">
          <button class="btn btn--ghost" type="button" data-dialog-close>再想想</button>
          <button class="btn btn--danger" id="confirm-remove-member" type="button">移除成员</button>
        </div>
      </div>
    </dialog>`;
}

function projectContent(project, members, user) {
  const isOwner = project.role === 'owner';
  const rows = members.map((member) => memberRow(member, { isOwner, currentUserId: user.id })).join('');
  const description = project.description
    ? escapeHTML(project.description)
    : '这个项目还没有说明。';
  const teamNote = isOwner
    ? (members.length === 1
      ? '一个人也能开始。把同学请进来，团队就位后再一起请 AI 队友。'
      : '成员已就位。下一阶段，就可以把 AI 队友请上船了。')
    : '只有项目负责人可以邀请或移除成员。';

  return `
    <section class="page project-page tone-${hashTone(project.id)}">
      <a class="back-link" href="/app" data-link>${icon('arrowLeft')}全部项目</a>

      <header class="project-hero">
        <div class="project-hero__copy">
          <p class="eyebrow">PROJECT SPACE / 项目空间 <span class="project-hero__space">SPACE ${String(Number(project.id)).padStart(2, '0')}</span></p>
          <h1 class="project-hero__title">${escapeHTML(project.name)}</h1>
          <p class="project-hero__desc${project.description ? '' : ' is-muted'}">${description}</p>
          <div class="project-hero__meta">
            <span class="role-chip ${isOwner ? 'role-chip--owner' : 'role-chip--member'}">${isOwner ? '你是负责人' : '你是成员'}</span>
            <span class="project-meta">${icon('users')}${Number(project.memberCount)} 位成员</span>
            <span class="project-meta">创建于 ${formatFullDate(project.createdAt)}</span>
          </div>
        </div>
        <span class="project-hero__glyph" aria-hidden="true">舟</span>
      </header>

      <div class="project-layout">
        <section class="panel team-panel" aria-labelledby="team-title">
          <header class="panel__head">
            <div>
              <p class="eyebrow">TEAM / 成员</p>
              <h2 class="panel__title" id="team-title">一起做这件事的人</h2>
            </div>
            <span class="count-badge">${Number(project.memberCount)} 位</span>
          </header>
          <ul class="member-list">
            ${rows}
          </ul>
          <footer class="team-panel__foot">
            <p>${teamNote}</p>
            ${isOwner ? `<button class="btn btn--primary" type="button" data-open-add-member>${icon('plus')}邀请同学</button>` : ''}
          </footer>
        </section>

        <aside class="roadmap-panel" aria-labelledby="roadmap-title">
          <p class="eyebrow eyebrow--on-dark">ON DECK / 这个空间的下一步</p>
          <h2 class="roadmap-title" id="roadmap-title">从一张成员名单，<br>长成一支队伍。</h2>
          <p class="roadmap-lead">基础已经就位。接下来，把“说清目标 → AI 起草 → 人审核 → 进入知识库”的闭环一步一步接进来。</p>
          <ol class="roadmap-list">
            <li class="roadmap-item is-done">
              <span class="roadmap-item__mark" aria-hidden="true">${icon('check')}</span>
              <div class="roadmap-item__copy">
                <strong>项目空间与成员</strong>
                <span>已经可用：创建项目、邀请与移除成员</span>
              </div>
              <span class="roadmap-item__tag">已就位</span>
            </li>
            <li class="roadmap-item">
              <span class="roadmap-item__mark" aria-hidden="true">02</span>
              <div class="roadmap-item__copy">
                <strong>任务看板与方案确认</strong>
                <span>项目经理 Agent 拆解目标，人类确认方案后才下发</span>
              </div>
              <span class="roadmap-item__tag">下一步</span>
            </li>
            <li class="roadmap-item">
              <span class="roadmap-item__mark" aria-hidden="true">03</span>
              <div class="roadmap-item__copy">
                <strong>文档、修订与审核闸门</strong>
                <span>草稿先停在待审核；通过、驳回和再修订都有版本记录</span>
              </div>
              <span class="roadmap-item__tag">规划中</span>
            </li>
            <li class="roadmap-item">
              <span class="roadmap-item__mark" aria-hidden="true">04</span>
              <div class="roadmap-item__copy">
                <strong>项目知识库与开放 API</strong>
                <span>只有审核通过的内容进入知识库，才能被下一项任务读取</span>
              </div>
              <span class="roadmap-item__tag">规划中</span>
            </li>
          </ol>
          <p class="roadmap-foot">同舟 · 基础版本 v0.1</p>
        </aside>
      </div>

      ${isOwner ? addMemberDialog() + removeMemberDialog() : ''}
    </section>`;
}

function missingContent() {
  return `
    <section class="page missing-page">
      <div class="missing-card">
        <span class="missing-card__code" aria-hidden="true">404</span>
        <p class="eyebrow">SPACE NOT FOUND / 找不到空间</p>
        <h1>这个空间不在这里。</h1>
        <p>项目可能不存在，或者你还不是它的成员。请让项目负责人邀请你，或者回到工作台看看其他项目。</p>
        <a class="btn btn--primary" href="/app" data-link>回到工作台 ${icon('arrowRight')}</a>
      </div>
    </section>`;
}

function loadingContent() {
  return `
    <section class="page page--loading" aria-busy="true" aria-live="polite">
      <div class="skeleton skeleton--eyebrow"></div>
      <div class="skeleton skeleton--title skeleton--wide"></div>
      <div class="skeleton skeleton--lead"></div>
      <div class="loading-grid loading-grid--two" aria-hidden="true">
        <div class="skeleton-card skeleton-card--tall"></div>
        <div class="skeleton-card skeleton-card--tall skeleton-card--dark"></div>
      </div>
      <span class="sr-only">正在打开项目空间…</span>
    </section>`;
}

function errorContent(message) {
  return `
    <section class="page error-page" role="alert">
      <div class="error-card">
        <span class="error-card__mark" aria-hidden="true">${icon('alert')}</span>
        <p class="eyebrow">CONNECTION / 暂时没连上</p>
        <h1>这个项目空间还没能打开。</h1>
        <p>${escapeHTML(message || '项目加载失败，请稍后再试。')}</p>
        <button class="btn btn--primary" type="button" data-retry>重新加载 ${icon('arrowRight')}</button>
      </div>
    </section>`;
}

function bindProject(root, ctx, project) {
  const projectId = Number(project.id);

  root.querySelectorAll('[data-retry]').forEach((button) => {
    button.addEventListener('click', () => ctx.refresh());
  });

  const addDialog = document.getElementById('add-member-dialog');
  const addForm = document.getElementById('add-member-form');
  if (addDialog && addForm) {
    const addAlert = addDialog.querySelector('[role="alert"]');
    const addInput = addForm.elements.namedItem('account');
    const addSubmit = addForm.querySelector('button[type="submit"]');
    bindDialogChrome(addDialog);
    bindFieldReset(addForm);
    addForm.addEventListener('input', () => {
      if (!addAlert.hidden) showFormAlert(addAlert, '');
    });
    addDialog.addEventListener('close', () => {
      showFormAlert(addAlert, '');
      setFormErrors(addForm, {});
    });

    root.querySelectorAll('[data-open-add-member]').forEach((button) => {
      button.addEventListener('click', () => {
        showFormAlert(addAlert, '');
        setFormErrors(addForm, {});
        openDialog(addDialog);
        requestAnimationFrame(() => addInput.focus());
      });
    });

    addForm.addEventListener('submit', async (event) => {
      event.preventDefault();
      showFormAlert(addAlert, '');
      const account = addInput.value.trim();
      if (!account) {
        setFormErrors(addForm, { account: '请输入用户名或邮箱' });
        return;
      }
      setButtonLoading(addSubmit, true, '正在邀请…');
      try {
        const member = await api.addMember(projectId, account);
        addDialog.close();
        addForm.reset();
        toast(`已把 ${member.displayName} 加入项目。`, { tone: 'success' });
        ctx.navigate(`/projects/${projectId}`, { replace: true });
      } catch (error) {
        if (error.fields) {
          setFormErrors(addForm, error.fields);
        } else {
          showFormAlert(addAlert, error.message || '邀请没有成功，请稍后再试。');
          addAlert.focus();
        }
        setButtonLoading(addSubmit, false);
      }
    });
  }

  const removeDialog = document.getElementById('remove-member-dialog');
  if (removeDialog) {
    const removeAlert = removeDialog.querySelector('[role="alert"]');
    const removeName = removeDialog.querySelector('[data-remove-name]');
    const confirmButton = document.getElementById('confirm-remove-member');
    let pending = null;
    bindDialogChrome(removeDialog);
    removeDialog.addEventListener('close', () => {
      showFormAlert(removeAlert, '');
      pending = null;
    });

    root.querySelectorAll('[data-remove-member]').forEach((button) => {
      button.addEventListener('click', () => {
        pending = {
          userId: Number(button.dataset.removeMember),
          name: button.dataset.memberName || '这位成员',
        };
        removeName.textContent = pending.name;
        showFormAlert(removeAlert, '');
        openDialog(removeDialog);
      });
    });

    confirmButton.addEventListener('click', async () => {
      if (!pending) return;
      const removing = pending;
      showFormAlert(removeAlert, '');
      setButtonLoading(confirmButton, true, '正在移除…');
      try {
        await api.removeMember(projectId, removing.userId);
        removeDialog.close();
        toast(`已把 ${removing.name} 移出项目。`, { tone: 'success' });
        ctx.navigate(`/projects/${projectId}`, { replace: true });
      } catch (error) {
        showFormAlert(removeAlert, error.message || '移除没有成功，请稍后再试。');
        removeAlert.focus();
        setButtonLoading(confirmButton, false);
      }
    });
  }
}

export async function renderProject(root, ctx, projectId) {
  root.innerHTML = appShell(ctx.user, loadingContent());

  let detail;
  try {
    detail = await api.getProject(projectId);
  } catch (error) {
    if (!ctx.isCurrent()) return;
    if (error.status === 404) {
      document.title = '找不到项目 · 同舟';
      root.innerHTML = appShell(ctx.user, missingContent());
      return;
    }
    root.innerHTML = appShell(ctx.user, errorContent(error.message));
    root.querySelectorAll('[data-retry]').forEach((button) => {
      button.addEventListener('click', () => ctx.refresh());
    });
    return;
  }
  if (!ctx.isCurrent()) return;

  const { project, members } = detail;
  document.title = `${project.name} · 同舟`;
  root.innerHTML = appShell(ctx.user, projectContent(project, members, ctx.user));
  bindProject(root, ctx, project);
}
