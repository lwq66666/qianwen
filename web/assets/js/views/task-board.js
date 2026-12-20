import { api } from '../api.js';
import {
  agentLabel,
  avatar,
  bindDialogChrome,
  bindFieldReset,
  countCharacters,
  escapeHTML,
  formatDateTime,
  icon,
  openDialog,
  setButtonLoading,
  setFormErrors,
  showFormAlert,
  toast,
} from '../ui.js';

const STATUS_LABEL = {
  todo: '待开始',
  in_progress: '进行中',
  in_review: '待验收',
  done: '已完成',
  cancelled: '已取消',
};

const LANES = [
  { status: 'todo', title: '待开始', hint: '依赖满足后，由负责人开始', empty: '没有等待开始的任务' },
  { status: 'in_progress', title: '进行中', hint: '有人正在推进', empty: '暂无进行中的任务' },
  { status: 'in_review', title: '待验收', hint: '提交之后，等团队确认', empty: '没有等待验收的任务' },
  { status: 'done', title: '已完成', hint: '验收通过，才算完成', empty: '还没有完成的任务' },
];

const REVISION_STATUS_LABEL = {
  pending: '待审核',
  approved: '已批准',
  changes_requested: '需修改',
  superseded: '已被替代',
};

function todayString() {
  const date = new Date();
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`;
}

function formatDueDate(value) {
  const parts = String(value || '').split('-');
  if (parts.length !== 3) return String(value || '');
  return `${Number(parts[1])} 月 ${Number(parts[2])} 日`;
}

function memberFor(task, members) {
  return members.find((member) => Number(member.userId) === Number(task.assigneeUserId)) || null;
}

function assigneeMarkup(task, members) {
  if (task.assigneeAgentKey) {
    return `<span class="task-assignee task-assignee--agent"><span class="agent-avatar agent-avatar--tiny" aria-hidden="true">${icon('spark')}</span><span>${escapeHTML(agentLabel(task.assigneeAgentKey))}</span></span>`;
  }
  const member = memberFor(task, members);
  if (!member) {
    return `<span class="task-assignee task-assignee--vacant">${icon('users')}待认领</span>`;
  }
  return `<span class="task-assignee">${avatar(member.displayName, member.userId, 'avatar--xs')}<span>${escapeHTML(member.displayName)}</span></span>`;
}

function dependenciesMarkup(task) {
  const deps = task.dependsOn || [];
  if (deps.length === 0) return '';
  return `
    <div class="task-deps${task.isBlocked && task.status !== 'cancelled' ? ' is-blocked' : ''}">
      <span class="task-deps__label">${task.isBlocked && task.status !== 'cancelled' ? '等待前置' : '前置任务'}</span>
      <div class="task-deps__list">
        ${deps.map((dep) => `
          <span class="task-dep task-dep--${escapeHTML(dep.status)}">
            <span class="task-dep__dot" aria-hidden="true"></span>
            <span class="task-dep__text">${escapeHTML(dep.title)}</span>
            <span class="task-dep__state">${STATUS_LABEL[dep.status] || escapeHTML(dep.status)}</span>
          </span>`).join('')}
      </div>
    </div>`;
}

function actionButtonsMarkup(task, activeTaskIds) {
  const actions = task.actions || [];
  if (actions.length === 0) return '';
  const buttons = actions.map((action) => {
    const id = Number(task.id);
    switch (action) {
      case 'start':
        return `<button class="task-action task-action--primary" type="button" data-task-action="start" data-task-id="${id}">${icon('play')}${task.assigneeUserId == null ? '认领并开始' : '开始任务'}</button>`;
      case 'submit':
        return `<button class="task-action task-action--primary" type="button" data-task-action="submit" data-task-id="${id}">${icon('send')}提交验收</button>`;
      case 'approve':
        return `<button class="task-action task-action--primary" type="button" data-task-action="approve" data-task-id="${id}">${icon('check')}验收通过</button>`;
      case 'reject':
        return `<button class="task-action task-action--ghost" type="button" data-task-action="reject" data-task-id="${id}">${icon('undo')}退回修改</button>`;
      case 'revise':
        return `<button class="task-action task-action--primary" type="button" data-task-action="revise" data-task-id="${id}">${icon('file')}写修订并送审</button>`;
      case 'review':
        return `<button class="task-action task-action--primary" type="button" data-task-action="review" data-task-id="${id}">${icon('check')}去审核修订</button>`;
      case 'reassign':
        return `<button class="task-action task-action--ghost" type="button" data-task-action="reassign" data-task-id="${id}">${icon('users')}改派</button>`;
      case 'retry':
        if (activeTaskIds.has(id)) return '';
        return `<button class="task-action task-action--ghost" type="button" data-task-action="retry" data-task-id="${id}">${icon('spark')}重试 Agent</button>`;
      case 'cancel':
        return `<button class="task-action task-action--quiet" type="button" data-task-action="cancel" data-task-id="${id}">取消</button>`;
      default:
        return '';
    }
  }).join('');
  return `<footer class="task-card__actions">${buttons}</footer>`;
}

function taskCardMarkup(task, members, today, activeTaskIds) {
  const id = Number(task.id);
  const number = String(task.number || id).padStart(2, '0');
  const isOverdue = Boolean(task.dueDate) && task.dueDate < today && !['done', 'cancelled'].includes(task.status);
  const feedback = task.lastReviewComment
    ? `<div class="task-feedback"><span class="task-feedback__label">退回意见</span><p>${escapeHTML(task.lastReviewComment)}</p></div>`
    : '';
  const docChip = task.documentId
    ? `<span class="task-doc-chip task-doc-chip--${escapeHTML(task.latestRevisionStatus || 'pending')}">${icon('file')}修订 v${Number(task.latestRevisionNo || 1)} · ${escapeHTML(REVISION_STATUS_LABEL[task.latestRevisionStatus] || '待审核')}</span>`
    : '';
  const agentActive = activeTaskIds.has(id)
    ? `<span class="task-agent-running">${icon('spark')}Agent 处理中</span>`
    : '';
  return `
    <article class="task-card task-card--${escapeHTML(task.status)}" id="task-card-${id}" data-task-card="${id}">
      <header class="task-card__head">
        <span class="task-card__num">TASK ${number}</span>
        <span class="task-card__flags">${agentActive}${docChip}${task.isBlocked && task.status === 'todo' ? `<span class="task-blocked-pill">${icon('lock')}被阻塞</span>` : ''}</span>
      </header>
      <h3 class="task-card__title" id="task-title-${id}">${escapeHTML(task.title)}</h3>
      ${task.description ? `<p class="task-card__desc">${escapeHTML(task.description)}</p>` : ''}
      <div class="task-card__meta">
        ${assigneeMarkup(task, members)}
        ${task.dueDate ? `<span class="task-due${isOverdue ? ' is-overdue' : ''}">${icon('calendar')}<span>${formatDueDate(task.dueDate)}${isOverdue ? ' · 已逾期' : ''}</span></span>` : ''}
      </div>
      ${dependenciesMarkup(task)}
      ${feedback}
      ${actionButtonsMarkup(task, activeTaskIds)}
    </article>`;
}

function laneMarkup(lane, tasks, members, today, activeTaskIds) {
  const laneTasks = tasks.filter((task) => task.status === lane.status);
  const cards = laneTasks.length > 0
    ? laneTasks.map((task) => taskCardMarkup(task, members, today, activeTaskIds)).join('')
    : `<p class="task-lane__empty">${lane.empty}</p>`;
  return `
    <section class="task-lane task-lane--${lane.status}" aria-labelledby="lane-title-${lane.status}">
      <header class="task-lane__head">
        <div class="task-lane__title">
          <span class="task-lane__dot" aria-hidden="true"></span>
          <h3 id="lane-title-${lane.status}">${lane.title}</h3>
          <span class="task-lane__count">${laneTasks.length}</span>
        </div>
        <p class="task-lane__hint">${lane.hint}</p>
      </header>
      <div class="task-lane__cards">${cards}</div>
    </section>`;
}

function activityMarkup(logs) {
  if (!logs || logs.length === 0) return '';
  const shown = logs.slice(0, 8);
  return `
    <section class="activity-panel" aria-labelledby="activity-title">
      <header class="activity-panel__head">
        <div>
          <p class="eyebrow">ACTIVITY / 最近动态</p>
          <h2 class="activity-panel__title" id="activity-title">谁把什么往前推了一步。</h2>
        </div>
        <span class="activity-panel__count">最近 ${shown.length} 条</span>
      </header>
      <ol class="activity-list">
        ${shown.map((log) => `
          <li class="activity-item">
            ${avatar(log.actorName, log.actorName, 'avatar--sm')}
            <div class="activity-item__body">
              <p><strong>${escapeHTML(log.actorName)}</strong><span>${escapeHTML(log.summary)}</span></p>
              <time datetime="${escapeHTML(log.createdAt)}">${escapeHTML(formatDateTime(log.createdAt))}</time>
            </div>
          </li>`).join('')}
      </ol>
    </section>`;
}

function cancelledTrayMarkup(tasks) {
  if (tasks.length === 0) return '';
  return `
    <details class="cancelled-tray">
      <summary>
        <span class="cancelled-tray__title">${icon('close')}已取消</span>
        <span class="cancelled-tray__count">${tasks.length}</span>
        <span class="cancelled-tray__hint">保留记录，可展开查看</span>
      </summary>
      <ul class="cancelled-list">
        ${tasks.map((task) => `
          <li class="cancelled-item">
            <span class="cancelled-item__num">TASK ${String(task.number || task.id).padStart(2, '0')}</span>
            <span class="cancelled-item__title">${escapeHTML(task.title)}</span>
            <span class="cancelled-item__meta">取消于 ${task.cancelledAt ? escapeHTML(formatDateTime(task.cancelledAt)) : '—'}</span>
          </li>`).join('')}
      </ul>
    </details>`;
}

function emptyBoardMarkup() {
  return `
    <div class="tab-view task-board-view">
      <section class="panel board-empty">
        <span class="board-empty__mark" aria-hidden="true">${icon('board')}</span>
        <p class="eyebrow">TASK BOARD / 任务看板</p>
        <h2 class="task-page-title">看板还在等第一批任务。</h2>
        <p class="task-page-lead">先到「任务方案」写下要做的事并确认，正式任务才会出现在这里。</p>
        <button class="btn btn--primary" type="button" data-go-plan>去制定任务方案 ${icon('arrowRight')}</button>
      </section>
    </div>`;
}

function boardMarkup(view) {
  const { workspace, members } = view;
  const tasks = workspace.tasks || [];
  if (tasks.length === 0) return emptyBoardMarkup();
  const active = tasks.filter((task) => task.status !== 'cancelled');
  const cancelled = tasks.filter((task) => task.status === 'cancelled');
  const doneCount = active.filter((task) => task.status === 'done').length;
  const today = todayString();
  const logs = workspace.logs || [];
  const activeTaskIds = new Set(
    (workspace.runs || [])
      .filter((run) => run.taskId != null && ['queued', 'running'].includes(run.status))
      .map((run) => Number(run.taskId)),
  );
  return `
    <div class="tab-view task-board-view">
      <header class="task-page-head task-page-head--board">
        <div>
          <p class="eyebrow">TASK BOARD / 任务看板</p>
          <h2 class="task-page-title">让每一步，都看得见。</h2>
          <p class="task-page-lead">方案已经生效。任务按依赖推进：前置任务全部通过验收后，后面的任务才会解锁。</p>
        </div>
        <div class="board-head__side">
          ${view.project.agentPaused ? `<span class="agent-paused-pill">${icon('spark')}Agent 自动化已暂停</span>` : ''}
          <div class="board-progress">
            <strong>${doneCount} <span>/ ${active.length}</span></strong>
            <span>任务已完成</span>
          </div>
          <button class="btn btn--ghost btn--md" type="button" data-go-plan>${icon('plan')}查看任务方案</button>
        </div>
      </header>

      <div class="task-board">
        ${LANES.map((lane) => laneMarkup(lane, tasks, members, today, activeTaskIds)).join('')}
      </div>

      ${cancelledTrayMarkup(cancelled)}
      ${activityMarkup(logs)}

      <dialog class="modal" id="reject-task-dialog" aria-labelledby="reject-task-title">
        <div class="modal__panel">
          <header class="modal__head">
            <div>
              <p class="eyebrow eyebrow--danger">REQUEST CHANGES / 退回修改</p>
              <h2 class="modal__title" id="reject-task-title">哪里还需要再改改？</h2>
            </div>
            <button class="icon-btn" type="button" data-dialog-close aria-label="关闭退回修改窗口">${icon('close')}</button>
          </header>
          <p class="modal__desc">任务「<strong data-reject-task-title></strong>」会回到“进行中”，由负责人继续处理。请把修改意见写清楚。</p>
          <form id="reject-task-form" novalidate>
            <div class="form-alert form-alert--compact" role="alert" tabindex="-1" hidden>
              ${icon('alert')}
              <span data-alert-text></span>
            </div>
            <div class="field">
              <div class="field__label-row">
                <label for="reject-comment">修改意见</label>
                <span class="char-count" data-count-for="reject-comment">0 / 500</span>
              </div>
              <textarea class="input textarea" id="reject-comment" name="comment" maxlength="500" rows="4"
                        placeholder="例如：补充国产大模型相关内容，删减重复案例。"
                        aria-describedby="reject-comment-error"></textarea>
              <p class="field__error" id="reject-comment-error" data-error-for="comment" aria-live="polite"></p>
            </div>
            <div class="modal__actions">
              <button class="btn btn--ghost" type="button" data-dialog-close>再想想</button>
              <button class="btn btn--danger" type="submit">退回修改 ${icon('undo')}</button>
            </div>
          </form>
        </div>
      </dialog>

      <dialog class="modal modal--small" id="cancel-task-dialog" aria-labelledby="cancel-task-title">
        <div class="modal__panel">
          <header class="modal__head">
            <div>
              <p class="eyebrow eyebrow--danger">CANCEL TASK / 取消任务</p>
              <h2 class="modal__title" id="cancel-task-title">确定要取消它吗？</h2>
            </div>
            <button class="icon-btn" type="button" data-dialog-close aria-label="关闭取消任务窗口">${icon('close')}</button>
          </header>
          <p class="modal__desc">任务「<strong data-cancel-task-title></strong>」会进入“已取消”并保留记录；依赖它的任务会继续被阻塞。</p>
          <div class="form-alert form-alert--compact" role="alert" tabindex="-1" hidden>
            ${icon('alert')}
            <span data-alert-text></span>
          </div>
          <div class="modal__actions">
            <button class="btn btn--ghost" type="button" data-dialog-close>保留任务</button>
            <button class="btn btn--danger" id="confirm-cancel-task" type="button">取消任务</button>
          </div>
        </div>
      </dialog>

      <dialog class="modal modal--small" id="reassign-task-dialog" aria-labelledby="reassign-task-title">
        <div class="modal__panel">
          <header class="modal__head">
            <div>
              <p class="eyebrow">REASSIGN / 改派任务</p>
              <h2 class="modal__title" id="reassign-task-title">把这项任务交给谁？</h2>
            </div>
            <button class="icon-btn" type="button" data-dialog-close aria-label="关闭改派任务窗口">${icon('close')}</button>
          </header>
          <p class="modal__desc">任务「<strong data-reassign-task-title></strong>」还没开始，可以改派给项目成员或内置 Agent。开始之后就不能再改派。</p>
          <form id="reassign-task-form" novalidate>
            <div class="form-alert form-alert--compact" role="alert" tabindex="-1" hidden>
              ${icon('alert')}
              <span data-alert-text></span>
            </div>
            <div class="field">
              <label for="reassign-target">新负责人</label>
              <select class="input" id="reassign-target" name="target">
                ${members.map((member) => `<option value="user:${Number(member.userId)}">${escapeHTML(member.displayName)}${member.role === 'owner' ? '（负责人）' : ''}</option>`).join('')}
                <option value="agent:research_agent">调研 Agent（内置 AI）</option>
                <option value="agent:writing_agent">写作校对 Agent（内置 AI）</option>
              </select>
              <p class="field__error" data-error-for="target" aria-live="polite"></p>
            </div>
            <div class="modal__actions">
              <button class="btn btn--ghost" type="button" data-dialog-close>再想想</button>
              <button class="btn btn--primary" type="submit">保存改派 ${icon('arrowRight')}</button>
            </div>
          </form>
        </div>
      </dialog>
    </div>`;
}

function bindBoard(panel, view) {
  const root = panel.querySelector('.tab-view');
  const tasks = view.workspace.tasks || [];
  const tasksByID = new Map(tasks.map((task) => [Number(task.id), task]));
  root.querySelectorAll('[data-go-plan]').forEach((button) => {
    button.addEventListener('click', () => view.selectTab('plan'));
  });
  if (tasks.length === 0) return;

  const rejectDialog = root.querySelector('#reject-task-dialog');
  const rejectForm = root.querySelector('#reject-task-form');
  const rejectAlert = rejectDialog.querySelector('[role="alert"]');
  const rejectTarget = rejectDialog.querySelector('[data-reject-task-title]');
  const rejectComment = rejectForm.elements.namedItem('comment');
  const rejectCounter = rejectDialog.querySelector('[data-count-for="reject-comment"]');
  const rejectSubmit = rejectForm.querySelector('button[type="submit"]');
  bindDialogChrome(rejectDialog);
  bindFieldReset(rejectForm);
  let rejectTaskID = null;
  const updateRejectCounter = () => {
    rejectCounter.textContent = `${countCharacters(rejectComment.value)} / 500`;
  };
  rejectForm.addEventListener('input', () => {
    updateRejectCounter();
    if (!rejectAlert.hidden) showFormAlert(rejectAlert, '');
  });
  rejectDialog.addEventListener('close', () => {
    showFormAlert(rejectAlert, '');
    setFormErrors(rejectForm, {});
    rejectTaskID = null;
  });

  const cancelDialog = root.querySelector('#cancel-task-dialog');
  const cancelAlert = cancelDialog.querySelector('[role="alert"]');
  const cancelTarget = cancelDialog.querySelector('[data-cancel-task-title]');
  const cancelConfirm = root.querySelector('#confirm-cancel-task');
  bindDialogChrome(cancelDialog);
  let cancelTaskID = null;
  cancelDialog.addEventListener('close', () => {
    showFormAlert(cancelAlert, '');
    cancelTaskID = null;
  });

  const reassignDialog = root.querySelector('#reassign-task-dialog');
  const reassignForm = root.querySelector('#reassign-task-form');
  const reassignAlert = reassignDialog.querySelector('[role="alert"]');
  const reassignTarget = reassignDialog.querySelector('[data-reassign-task-title]');
  const reassignSelect = reassignForm.elements.namedItem('target');
  const reassignSubmit = reassignForm.querySelector('button[type="submit"]');
  bindDialogChrome(reassignDialog);
  bindFieldReset(reassignForm);
  let reassignTaskID = null;
  reassignDialog.addEventListener('close', () => {
    showFormAlert(reassignAlert, '');
    setFormErrors(reassignForm, {});
    reassignTaskID = null;
  });

  const directMessages = {
    start: '任务已经开始。',
    submit: '已提交验收，等待团队确认。',
    approve: '验收通过，任务完成。',
  };
  async function runDirectAction(button, task, action) {
    if (button.disabled) return;
    setButtonLoading(button, true, action === 'start' ? '正在开始…' : action === 'submit' ? '正在提交…' : '正在验收…');
    try {
      if (action === 'start') await api.startTask(task.id);
      if (action === 'submit') await api.submitTask(task.id);
      if (action === 'approve') await api.approveTask(task.id);
      toast(directMessages[action] || '操作成功。', { tone: 'success' });
      view.ctx.refresh();
    } catch (error) {
      toast(error.message || '操作没有成功，请稍后再试。', { tone: 'error' });
      if (['INVALID_TASK_STATE', 'TASK_BLOCKED', 'NOT_TASK_ASSIGNEE', 'TASK_NOT_FOUND'].includes(error.code)) {
        view.ctx.refresh();
      } else {
        setButtonLoading(button, false);
      }
    }
  }

  root.addEventListener('click', async (event) => {
    const actionButton = event.target.closest('[data-task-action]');
    if (!actionButton) return;
    const task = tasksByID.get(Number(actionButton.dataset.taskId));
    if (!task) return;
    const action = actionButton.dataset.taskAction;
    if (action === 'reject') {
      rejectTaskID = Number(task.id);
      rejectTarget.textContent = task.title;
      rejectComment.value = '';
      updateRejectCounter();
      showFormAlert(rejectAlert, '');
      setFormErrors(rejectForm, {});
      openDialog(rejectDialog);
      requestAnimationFrame(() => rejectComment.focus());
      return;
    }
    if (action === 'cancel') {
      cancelTaskID = Number(task.id);
      cancelTarget.textContent = task.title;
      showFormAlert(cancelAlert, '');
      openDialog(cancelDialog);
      return;
    }
    if (action === 'reassign') {
      reassignTaskID = Number(task.id);
      reassignTarget.textContent = task.title;
      reassignSelect.value = task.assigneeAgentKey
        ? `agent:${task.assigneeAgentKey}`
        : (task.assigneeUserId != null ? `user:${Number(task.assigneeUserId)}` : `user:${Number(members[0].userId)}`);
      showFormAlert(reassignAlert, '');
      setFormErrors(reassignForm, {});
      openDialog(reassignDialog);
      requestAnimationFrame(() => reassignSelect.focus());
      return;
    }
    if (action === 'revise') {
      view.pendingRevisionTaskId = Number(task.id);
      view.selectTab('docs');
      return;
    }
    if (action === 'review') {
      view.pendingReviewDocumentId = task.documentId;
      view.pendingReviewRevisionId = task.latestRevisionId;
      view.selectTab('docs');
      return;
    }
    if (action === 'retry') {
      if (actionButton.disabled) return;
      setButtonLoading(actionButton, true, '正在重试…');
      try {
        await api.retryAgentTask(Number(view.project.id), task.id);
        toast('已重新派发 Agent 运行。', { tone: 'success' });
        view.ctx.refresh();
      } catch (error) {
        toast(error.message || '重试没有成功，请稍后再试。', { tone: 'error' });
        if (['INVALID_TASK_STATE', 'AGENT_BUSY', 'REVISION_PENDING', 'INVALID_DOCUMENT_STATE', 'BRIEF_REQUIRED'].includes(error.code)) {
          view.ctx.refresh();
        } else {
          setButtonLoading(actionButton, false);
        }
      }
      return;
    }
    void runDirectAction(actionButton, task, action);
  });

  reassignForm.addEventListener('submit', async (event) => {
    event.preventDefault();
    showFormAlert(reassignAlert, '');
    const value = reassignSelect.value || '';
    if (!value.startsWith('user:') && !value.startsWith('agent:')) {
      setFormErrors(reassignForm, { target: '请选择新负责人。' });
      return;
    }
    setButtonLoading(reassignSubmit, true, '正在改派…');
    const payload = value.startsWith('user:')
      ? { assigneeUserId: Number(value.slice('user:'.length)) }
      : { assigneeAgentKey: value.slice('agent:'.length) };
    try {
      await api.reassignTask(Number(view.project.id), reassignTaskID, payload);
      reassignDialog.close();
      toast('任务已改派。', { tone: 'success' });
      view.ctx.refresh();
    } catch (error) {
      if (error.fields) {
        const message = Object.values(error.fields)[0] || error.message;
        showFormAlert(reassignAlert, message);
      } else {
        showFormAlert(reassignAlert, error.message || '改派没有成功，请稍后再试。');
      }
      reassignAlert.focus();
      setButtonLoading(reassignSubmit, false);
    }
  });

  rejectForm.addEventListener('submit', async (event) => {
    event.preventDefault();
    showFormAlert(rejectAlert, '');
    const comment = rejectComment.value.trim();
    if (comment.length === 0 || countCharacters(comment) > 500) {
      setFormErrors(rejectForm, { comment: '请填写 1–500 个字符的退回意见' });
      return;
    }
    if (!rejectTaskID) return;
    setButtonLoading(rejectSubmit, true, '正在退回…');
    try {
      await api.rejectTask(rejectTaskID, comment);
      rejectDialog.close();
      toast('已退回修改，负责人会看到你的意见。', { tone: 'success' });
      view.ctx.refresh();
    } catch (error) {
      if (error.fields) {
        setFormErrors(rejectForm, error.fields);
      } else {
        showFormAlert(rejectAlert, error.message || '退回没有成功，请稍后再试。');
        rejectAlert.focus();
      }
      setButtonLoading(rejectSubmit, false);
    }
  });

  cancelConfirm.addEventListener('click', async () => {
    if (!cancelTaskID) return;
    const task = tasksByID.get(Number(cancelTaskID));
    setButtonLoading(cancelConfirm, true, '正在取消…');
    try {
      await api.cancelTask(cancelTaskID);
      cancelDialog.close();
      toast(`已取消任务「${task ? task.title : ''}」。`, { tone: 'success' });
      view.ctx.refresh();
    } catch (error) {
      showFormAlert(cancelAlert, error.message || '取消失败，请稍后再试。');
      cancelAlert.focus();
      setButtonLoading(cancelConfirm, false);
    }
  });
}

export function renderTaskBoardTab(panel, view) {
  panel.innerHTML = boardMarkup(view);
  bindBoard(panel, view);
}
