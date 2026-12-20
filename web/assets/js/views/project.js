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
import { renderTaskPlanTab } from './task-plan.js';
import { renderTaskBoardTab } from './task-board.js';
import { renderProjectChatTab } from './project-chat.js';
import { renderDocumentsTab } from './documents.js';
import { renderKnowledgeTab } from './knowledge.js';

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
        <p class="modal__desc">移出后，对方将无法再访问这个项目空间；对方负责的任务会变为“待认领”，之后你仍然可以重新邀请。</p>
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

function roadmapPanel() {
  return `
    <aside class="roadmap-panel" aria-labelledby="roadmap-title">
      <p class="eyebrow eyebrow--on-dark">SHIP LOG / 同舟第一个完整版本</p>
      <h2 class="roadmap-title" id="roadmap-title">从一张成员名单，<br>长成一支能交付的队伍。</h2>
      <p class="roadmap-lead">成员、任务、三位内置 Agent、人类审核闸门与知识库已经连成闭环。v1.0 已可交付演示；接下来，是真实检索与更开放的协作。</p>
      <ol class="roadmap-list">
        <li class="roadmap-item is-done">
          <span class="roadmap-item__mark" aria-hidden="true">${icon('check')}</span>
          <div class="roadmap-item__copy">
            <strong>项目空间与成员</strong>
            <span>已经可用：创建项目、邀请与移除成员</span>
          </div>
          <span class="roadmap-item__tag">已就位</span>
        </li>
        <li class="roadmap-item is-done">
          <span class="roadmap-item__mark" aria-hidden="true">${icon('check')}</span>
          <div class="roadmap-item__copy">
            <strong>任务方案与任务看板</strong>
            <span>已经可用：先确认方案，任务按依赖推进、提交与验收</span>
          </div>
          <span class="roadmap-item__tag">已就位</span>
        </li>
        <li class="roadmap-item is-done">
          <span class="roadmap-item__mark" aria-hidden="true">${icon('check')}</span>
          <div class="roadmap-item__copy">
            <strong>项目经理 Agent 与讨论频道</strong>
            <span>已就位：填写简报，在讨论中 @项目经理 Agent 起草任务方案</span>
          </div>
          <span class="roadmap-item__tag">已就位</span>
        </li>
        <li class="roadmap-item is-done">
          <span class="roadmap-item__mark" aria-hidden="true">${icon('check')}</span>
          <div class="roadmap-item__copy">
            <strong>文档修订、审核闸门与知识库</strong>
            <span>已就位：每次提交都是新修订，只有人类批准的内容才进入知识库</span>
          </div>
          <span class="roadmap-item__tag">已就位</span>
        </li>
        <li class="roadmap-item is-done">
          <span class="roadmap-item__mark" aria-hidden="true">${icon('check')}</span>
          <div class="roadmap-item__copy">
            <strong>DeepSeek 与运行控制</strong>
            <span>真实模型 / Mock 可切换；可暂停自动化、取消运行、重试与改派</span>
          </div>
          <span class="roadmap-item__tag">已就位</span>
        </li>
        <li class="roadmap-item">
          <span class="roadmap-item__mark" aria-hidden="true">→</span>
          <div class="roadmap-item__copy">
            <strong>下一程</strong>
            <span>真实搜索来源、更多模型与评测、团队通知、开放 API</span>
          </div>
          <span class="roadmap-item__tag">后续</span>
        </li>
      </ol>
      <p class="roadmap-foot">同舟 · v1.0 完整版本</p>
    </aside>`;
}

function teamTabMarkup(project, members, user) {
  const isOwner = project.role === 'owner';
  const rows = members.map((member) => memberRow(member, { isOwner, currentUserId: user.id })).join('');
  let teamNote;
  if (!isOwner) {
    teamNote = '你可以查看方案、推进任务；只有负责人可以邀请或移除成员。';
  } else if (members.length === 1) {
    teamNote = '一个人也能开始。把同学请进来，再把下一步拆成任务。';
  } else {
    teamNote = '成员已就位。去「任务方案」把下一步拆成任务，再开始推进。';
  }
  return `
    <div class="tab-view team-view">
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
        ${roadmapPanel()}
      </div>
      ${isOwner ? addMemberDialog() + removeMemberDialog() : ''}
    </div>`;
}

function tabMeta(workspace, memberCount) {
  const plan = workspace.plan;
  return {
    plan: plan ? (plan.status === 'confirmed' ? '已确认' : '草案') : '未创建',
    board: String((workspace.tasks || []).filter((task) => task.status !== 'cancelled').length),
    docs: String((workspace.documents || []).length),
    knowledge: String((workspace.documents || []).reduce((count, doc) => count + (doc.revisions || []).filter((rev) => rev.status === 'approved').length, 0)),
    chat: (workspace.runs || []).some((run) => run.status === 'queued' || run.status === 'running')
      ? '运行中'
      : String((workspace.messages || []).length),
    team: String(memberCount),
  };
}

function tabButton(key, label, iconName, active, meta) {
  const selected = key === active;
  return `
    <button class="project-tab${selected ? ' is-active' : ''}" type="button" role="tab"
            id="project-tab-${key}" aria-selected="${selected}" aria-controls="project-tab-panel"
            tabindex="${selected ? '0' : '-1'}" data-project-tab="${key}">
      ${icon(iconName)}
      <span class="project-tab__label">${label}</span>
      <span class="project-tab__meta">${escapeHTML(meta)}</span>
    </button>`;
}

function tabsMarkup(active, meta) {
  return `
    <div class="project-tabs">
      <div class="project-tabs__list" role="tablist" aria-label="项目空间视图">
        ${tabButton('plan', '任务方案', 'plan', active, meta.plan)}
        ${tabButton('board', '任务看板', 'board', active, meta.board)}
        ${tabButton('docs', '文档', 'file', active, meta.docs)}
        ${tabButton('knowledge', '知识库', 'book', active, meta.knowledge)}
        ${tabButton('chat', '讨论', 'chat', active, meta.chat)}
        ${tabButton('team', '成员与概览', 'users', active, meta.team)}
      </div>
    </div>`;
}

function projectPageMarkup(project, members, user, activeTab, workspace) {
  const isOwner = project.role === 'owner';
  const description = project.description
    ? escapeHTML(project.description)
    : '这个项目还没有说明。';
  const meta = tabMeta(workspace, members.length);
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

      ${tabsMarkup(activeTab, meta)}
      <div id="project-tab-panel" class="project-tab-panel" role="tabpanel"
           aria-labelledby="project-tab-${activeTab}" tabindex="0"></div>
    </section>`;
}

function bindTeamTab(panel, ctx, project) {
  const root = panel.querySelector('.team-view');
  if (!root) return;
  const projectId = Number(project.id);
  const addDialog = root.querySelector('#add-member-dialog');
  const addForm = root.querySelector('#add-member-form');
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
        ctx.navigate(`/projects/${projectId}?tab=team`, { replace: true });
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

  const removeDialog = root.querySelector('#remove-member-dialog');
  if (removeDialog) {
    const removeAlert = removeDialog.querySelector('[role="alert"]');
    const removeName = removeDialog.querySelector('[data-remove-name]');
    const confirmButton = root.querySelector('#confirm-remove-member');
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
        ctx.navigate(`/projects/${projectId}?tab=team`, { replace: true });
      } catch (error) {
        showFormAlert(removeAlert, error.message || '移除没有成功，请稍后再试。');
        removeAlert.focus();
        setButtonLoading(confirmButton, false);
      }
    });
  }
}

function bindProjectPage(panel, ctx, project, members, user, workspace, initialTab) {
  // 标签按钮与内容面板是兄弟节点；按钮位于 panel 外，必须从页面范围选取。
  const tabs = Array.from(document.querySelectorAll('[data-project-tab]'));
  let activeTab = null;
  let autoRefreshTimer = null;
  const view = {
    project,
    members,
    user,
    workspace,
    ctx,
    selectTab: (tab) => selectTab(tab),
    updateTabMeta: (key, value) => {
      const button = tabs.find((item) => item.dataset.projectTab === key);
      const meta = button?.querySelector('.project-tab__meta');
      if (meta) meta.textContent = value;
    },
  };

  function paintTab(tab) {
    panel.setAttribute('aria-labelledby', `project-tab-${tab}`);
    if (tab === 'plan') {
      renderTaskPlanTab(panel, view);
    } else if (tab === 'board') {
      renderTaskBoardTab(panel, view);
    } else if (tab === 'docs') {
      renderDocumentsTab(panel, view);
    } else if (tab === 'knowledge') {
      renderKnowledgeTab(panel, view);
    } else if (tab === 'chat') {
      renderProjectChatTab(panel, view);
    } else {
      panel.innerHTML = teamTabMarkup(project, members, user);
      bindTeamTab(panel, ctx, project);
    }
  }

  function selectTab(tab, { focusTab = false, updateUrl = true } = {}) {
    if (!['plan', 'board', 'docs', 'knowledge', 'chat', 'team'].includes(tab)) return;
    const isFirstPaint = activeTab === null;
    if (!isFirstPaint && tab === activeTab) {
      if (focusTab) tabs.find((button) => button.dataset.projectTab === tab)?.focus();
      return;
    }
    activeTab = tab;
    tabs.forEach((button) => {
      const selected = button.dataset.projectTab === tab;
      button.classList.toggle('is-active', selected);
      button.setAttribute('aria-selected', String(selected));
      button.tabIndex = selected ? 0 : -1;
    });
    tabs.find((button) => button.dataset.projectTab === tab)?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
    if (updateUrl) {
      const url = new URL(window.location.href);
      url.searchParams.set('tab', tab);
      window.history.replaceState(null, '', url.pathname + url.search + url.hash);
    }
    paintTab(tab);
    scheduleAutomationRefresh();
    if (focusTab) tabs.find((button) => button.dataset.projectTab === tab)?.focus();
  }

  tabs.forEach((button) => {
    button.addEventListener('click', () => selectTab(button.dataset.projectTab));
  });
  const tablist = document.querySelector('.project-tabs__list[role="tablist"]');
  tablist?.addEventListener('keydown', (event) => {
    if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return;
    const current = event.target.closest('[data-project-tab]');
    if (!current) return;
    event.preventDefault();
    const currentIndex = tabs.indexOf(current);
    let nextIndex = currentIndex;
    if (event.key === 'ArrowLeft') nextIndex = (currentIndex - 1 + tabs.length) % tabs.length;
    if (event.key === 'ArrowRight') nextIndex = (currentIndex + 1) % tabs.length;
    if (event.key === 'Home') nextIndex = 0;
    if (event.key === 'End') nextIndex = tabs.length - 1;
    selectTab(tabs[nextIndex].dataset.projectTab, { focusTab: true });
  });

  selectTab(initialTab);

  function scheduleAutomationRefresh() {
    window.clearTimeout(autoRefreshTimer);
    if (!['board', 'docs'].includes(activeTab)) return;
    const activeRun = (workspace.runs || []).some((run) => run.status === 'queued' || run.status === 'running');
    const waitingAgentTask = (workspace.tasks || []).some(
      (task) => task.assigneeAgentKey && task.status === 'todo' && !task.isBlocked,
    );
    if (!activeRun && !waitingAgentTask) return;
    autoRefreshTimer = window.setTimeout(() => {
      if (!panel.isConnected || document.querySelector('dialog[open]')) return;
      if (['board', 'docs'].includes(activeTab)) ctx.refresh();
    }, 1600);
  }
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

function bindRetry(root, ctx) {
  root.querySelectorAll('[data-retry]').forEach((button) => {
    button.addEventListener('click', () => ctx.refresh());
  });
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
    bindRetry(root, ctx);
    return;
  }
  if (!ctx.isCurrent()) return;

  let workspace;
  try {
    const [planResult, tasksResult, logsResult, briefResult, messagesResult, runsResult, documentsResult] = await Promise.all([
      api.getTaskPlan(projectId).catch((error) => {
        if (error.code === 'PLAN_NOT_FOUND') return null;
        throw error;
      }),
      api.listTasks(projectId),
      api.listAuditLogs(projectId, 20),
      api.getBrief(projectId).catch((error) => {
        if (error.code === 'BRIEF_NOT_FOUND') return null;
        throw error;
      }),
      api.listMessages(projectId),
      api.listAgentRuns(projectId, 10),
      api.listDocuments(projectId),
    ]);
    workspace = {
      plan: planResult,
      tasks: tasksResult.tasks || [],
      logs: logsResult.logs || [],
      brief: briefResult,
      messages: messagesResult.messages || [],
      runs: runsResult.runs || [],
      documents: documentsResult.documents || [],
      planDraft: null,
    };
  } catch (error) {
    if (!ctx.isCurrent()) return;
    if (error.status === 404 && error.code === 'PROJECT_NOT_FOUND') {
      document.title = '找不到项目 · 同舟';
      root.innerHTML = appShell(ctx.user, missingContent());
      return;
    }
    root.innerHTML = appShell(ctx.user, errorContent(error.message));
    bindRetry(root, ctx);
    return;
  }
  if (!ctx.isCurrent()) return;

  const { project, members } = detail;
  document.title = `${project.name} · 同舟`;
  const requested = new URLSearchParams(window.location.search).get('tab');
  const initialTab = ['plan', 'board', 'docs', 'knowledge', 'chat', 'team'].includes(requested)
    ? requested
    : (workspace.tasks.length > 0 ? 'board' : 'plan');
  root.innerHTML = appShell(ctx.user, projectPageMarkup(project, members, ctx.user, initialTab, workspace));
  const panel = document.getElementById('project-tab-panel');
  bindProjectPage(panel, ctx, project, members, ctx.user, workspace, initialTab);
}
