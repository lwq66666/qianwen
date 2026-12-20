import { api } from '../api.js';
import {
  agentLabel,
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

const REVISION_LABEL = {
  pending: '待审核',
  approved: '已批准',
  changes_requested: '需修改',
  superseded: '已被替代',
};

const RUN_LABEL = {
  queued: '排队中',
  running: '生成中',
  succeeded: '已完成',
  failed: '失败',
  cancelled: '已取消',
};

function flatPreview(text, max = 260) {
  const flat = String(text || '').replace(/\s+/g, ' ').trim();
  const runes = Array.from(flat);
  return runes.length > max ? `${runes.slice(0, max).join('')}…` : flat;
}

function taskFor(view, taskId) {
  return (view.workspace.tasks || []).find((task) => Number(task.id) === Number(taskId)) || null;
}

function taskLabel(task) {
  if (!task) return '关联任务';
  return `TASK ${String(task.number || task.id).padStart(2, '0')} · ${task.title}`;
}

function latestRevision(doc) {
  return (doc.revisions || [])[0] || null;
}

function revisionStatus(revision) {
  if (!revision) return '<span class="doc-status doc-status--draft">尚无修订</span>';
  return `<span class="doc-status doc-status--${escapeHTML(revision.status)}">${escapeHTML(REVISION_LABEL[revision.status] || revision.status)}</span>`;
}

function authorMarkup(revision) {
  if (!revision) return '';
  const isAgent = revision.authorKind === 'agent';
  return `${isAgent ? `<span class="agent-avatar agent-avatar--tiny" aria-hidden="true">${icon('spark')}</span>` : ''}<span>${escapeHTML(revision.authorName)}</span>${isAgent ? `<span class="agent-badge">${escapeHTML(agentLabel(revision.authorAgentKey))}</span>` : ''}`;
}

function docActions(doc, view) {
  const latest = latestRevision(doc);
  const task = taskFor(view, doc.taskId);
  const buttons = [];
  if (latest && latest.status === 'pending') {
    buttons.push(`<button class="btn btn--primary btn--sm" type="button" data-doc-review="${Number(doc.id)}">${icon('check')}审核修订</button>`);
  }
  if (latest && latest.status === 'changes_requested' && task && (task.actions || []).includes('revise')) {
    buttons.push(`<button class="btn btn--primary btn--sm" type="button" data-doc-revise="${Number(doc.id)}">${icon('file')}修改并重新提交</button>`);
  }
  buttons.push(`<button class="btn btn--ghost btn--sm" type="button" data-doc-view="${Number(doc.id)}">${icon('file')}查看全文${doc.revisions.length > 1 ? '与历史' : ''}</button>`);
  return buttons.join('');
}

function documentCardMarkup(doc, view) {
  const latest = latestRevision(doc);
  const task = taskFor(view, doc.taskId);
  const feedback = latest && latest.status === 'changes_requested' && latest.reviewComment
    ? `<div class="doc-feedback"><span>${icon('undo')}上轮退回意见</span><p>${escapeHTML(latest.reviewComment)}</p><em>${escapeHTML(latest.reviewedByName || '审核者')}</em></div>`
    : '';
  const approvedMeta = latest && latest.status === 'approved'
    ? `<span class="doc-approved-line">${icon('check')}${escapeHTML(latest.reviewedByName || '项目成员')} 批准于 ${escapeHTML(formatDateTime(latest.reviewedAt))} · 已进入知识库</span>`
    : '';
  return `
    <article class="doc-card doc-card--${escapeHTML(latest ? latest.status : 'empty')}" data-document-card="${Number(doc.id)}">
      <header class="doc-card__head">
        <div class="doc-card__title-wrap">
          <span class="doc-card__task">${escapeHTML(taskLabel(task))}</span>
          <h3 class="doc-card__title">${escapeHTML(doc.title)}</h3>
        </div>
        <div class="doc-card__status">${revisionStatus(latest)}<span class="doc-revision-no">修订 v${Number(latest ? latest.revisionNo : 1)}</span></div>
      </header>
      <div class="doc-card__meta">
        <span class="doc-author">${authorMarkup(latest)}</span>
        <span>${escapeHTML(formatDateTime(latest ? latest.createdAt : doc.createdAt))} 提交</span>
        ${doc.revisions.length > 1 ? `<span>共 ${doc.revisions.length} 个修订</span>` : ''}
      </div>
      <blockquote class="doc-card__preview">${escapeHTML(flatPreview(latest ? latest.content : ''))}</blockquote>
      ${feedback}
      ${approvedMeta ? `<div class="doc-card__approved">${approvedMeta}</div>` : ''}
      <footer class="doc-card__actions">${docActions(doc, view)}</footer>
    </article>`;
}

function actionableTasks(view) {
  return (view.workspace.tasks || []).filter(
    (task) => task.status === 'in_progress' && !task.documentId && (task.actions || []).includes('submit'),
  );
}

function agentRunsMarkup(view) {
  const runs = view.workspace.runs || [];
  const activeCount = runs.filter((run) => run.status === 'queued' || run.status === 'running').length;
  const items = runs.map((run) => {
    const target = run.taskId != null
      ? `任务「${escapeHTML((taskFor(view, run.taskId) || {}).title || `#${run.taskId}`)}」`
      : '项目经理 · 任务方案草案';
    const cancellable = run.status === 'queued' || run.status === 'running';
    const cancelLabel = run.status === 'running' && run.cancelRequestedAt ? '取消中…' : '取消运行';
    return `
      <li class="agent-run-row">
        <span class="agent-run-row__name">${icon('spark')}${escapeHTML(run.agentName || agentLabel(run.agentKey))}</span>
        <span class="agent-run-status agent-run-status--${escapeHTML(run.status)}">${escapeHTML(RUN_LABEL[run.status] || run.status)}</span>
        <span class="agent-run-row__target">${target}</span>
        <time datetime="${escapeHTML(run.createdAt)}">${escapeHTML(formatDateTime(run.createdAt))}</time>
        ${run.status === 'failed' && run.errorMessage ? `<p class="agent-run-row__error">${escapeHTML(run.errorMessage)}</p>` : ''}
        ${cancellable ? `<button class="btn btn--ghost btn--sm agent-run-row__cancel" type="button" data-cancel-agent-run="${Number(run.id)}"${run.status === 'running' && run.cancelRequestedAt ? ' disabled' : ''}>${escapeHTML(cancelLabel)}</button>` : ''}
      </li>`;
  }).join('');
  return `
    <details class="agent-runs-panel"${activeCount > 0 ? ' open' : ''}>
      <summary>
        <span class="agent-runs-panel__title">${icon('spark')}Agent 运行记录</span>
        <span class="agent-runs-panel__meta">${activeCount > 0 ? `${activeCount} 个进行中 · ` : ''}最近 ${runs.length} 条</span>
      </summary>
      ${runs.length > 0 ? `<ul class="agent-run-list">${items}</ul>` : '<p class="agent-runs-empty">还没有 Agent 运行记录。项目经理 Agent 会在你 @ 它之后运行；调研/写作 Agent 会在被分配的任务解锁后运行。</p>'}
    </details>`;
}

function agentControlMarkup(view) {
  const paused = Boolean(view.project.agentPaused);
  return `
    <section class="agent-control-panel${paused ? ' is-paused' : ''}" aria-label="Agent 自动化控制">
      <div class="agent-control-panel__copy">
        <span class="agent-avatar agent-avatar--small" aria-hidden="true">${icon('spark')}</span>
        <div>
          <strong>Agent 自动化${paused ? '已暂停' : '已开启'}</strong>
          <p>${paused
            ? '暂停期间不会派发新的 Agent 任务，也不会认领排队中的运行；正在运行的请求会自然结束，已排队的运行可单独取消。'
            : '项目经理 Agent 会起草任务方案；调研 / 写作校对 Agent 会在被分配的任务解锁后自动工作，并且只提交待审核修订。'}</p>
        </div>
      </div>
      <button class="btn btn--ghost btn--sm" type="button" data-toggle-agent-pause>${paused ? '恢复自动化' : '暂停自动化'}</button>
    </section>`;
}

function dialogsMarkup() {
  return `
    <dialog class="modal" id="document-view-dialog" aria-labelledby="document-view-title">
      <div class="modal__panel">
        <header class="modal__head">
          <div>
            <p class="eyebrow">DOCUMENT / 文档与修订历史</p>
            <h2 class="modal__title" id="document-view-title" data-doc-view-title></h2>
          </div>
          <button class="icon-btn" type="button" data-dialog-close aria-label="关闭文档窗口">${icon('close')}</button>
        </header>
        <p class="modal__desc" data-doc-view-meta></p>
        <div class="doc-view-revisions" data-doc-view-revisions></div>
        <div class="modal__actions">
          <button class="btn btn--ghost" type="button" data-dialog-close>关闭</button>
        </div>
      </div>
    </dialog>

    <dialog class="modal" id="revision-dialog" aria-labelledby="revision-dialog-title">
      <div class="modal__panel">
        <header class="modal__head">
          <div>
            <p class="eyebrow" data-revision-eyebrow>DOCUMENT REVISION / 提交修订</p>
            <h2 class="modal__title" id="revision-dialog-title" data-revision-dialog-title>写下一版修订。</h2>
          </div>
          <button class="icon-btn" type="button" data-dialog-close aria-label="关闭修订窗口">${icon('close')}</button>
        </header>
        <p class="modal__desc" data-revision-desc></p>
        <form id="revision-form" novalidate>
          <div class="form-alert form-alert--compact" role="alert" tabindex="-1" hidden>
            ${icon('alert')}<span data-alert-text></span>
          </div>
          <div class="field" data-revision-title-field>
            <label for="revision-title">文档标题</label>
            <input class="input" id="revision-title" name="title" maxlength="160" autocomplete="off">
            <p class="field__error" data-error-for="title" aria-live="polite"></p>
          </div>
          <div class="doc-feedback" data-revision-feedback hidden>
            <span>${icon('undo')}上轮退回意见</span><p data-revision-feedback-text></p>
          </div>
          <div class="field">
            <div class="field__label-row">
              <label for="revision-content">修订正文</label>
              <span class="char-count" data-count-for="revision-content">0 / 8000</span>
            </div>
            <textarea class="input textarea doc-revision-textarea" id="revision-content" name="content" rows="14" maxlength="8000"
                      placeholder="写下这一版要提交审核的完整正文。正文会原样保存为纯文本，不会渲染 HTML。"></textarea>
            <p class="field__error" data-error-for="content" aria-live="polite"></p>
          </div>
          <div class="modal__actions">
            <button class="btn btn--ghost" type="button" data-dialog-close>先不提交</button>
            <button class="btn btn--primary" type="submit">提交修订并送审 ${icon('arrowRight')}</button>
          </div>
        </form>
      </div>
    </dialog>

    <dialog class="modal" id="document-review-dialog" aria-labelledby="document-review-title">
      <div class="modal__panel">
        <header class="modal__head">
          <div>
            <p class="eyebrow">REVIEW / 审核修订</p>
            <h2 class="modal__title" id="document-review-title">这份修订，是否定稿？</h2>
          </div>
          <button class="icon-btn" type="button" data-dialog-close aria-label="关闭审核窗口">${icon('close')}</button>
        </header>
        <p class="modal__desc" data-review-meta></p>
        <div class="doc-review-content" data-review-content></div>
        <form id="document-review-form" novalidate>
          <div class="form-alert form-alert--compact" role="alert" tabindex="-1" hidden>
            ${icon('alert')}<span data-alert-text></span>
          </div>
          <div class="field">
            <div class="field__label-row">
              <label for="document-review-comment">审核意见 <span class="label-optional">通过时选填，退回时必填</span></label>
              <span class="char-count" data-count-for="document-review-comment">0 / 500</span>
            </div>
            <textarea class="input textarea" id="document-review-comment" name="comment" rows="3" maxlength="500"
                      placeholder="通过可以写一句结论；退回请把需要修改的地方写清楚。"></textarea>
            <p class="field__error" data-error-for="comment" aria-live="polite"></p>
          </div>
          <div class="modal__actions">
            <button class="btn btn--ghost" type="button" data-dialog-close>再看一遍</button>
            <button class="btn btn--danger" id="doc-review-reject" type="button">退回修改 ${icon('undo')}</button>
            <button class="btn btn--primary" id="doc-review-approve" type="button">通过并定稿 ${icon('check')}</button>
          </div>
        </form>
      </div>
    </dialog>`;
}

function documentsMarkup(view) {
  const docs = view.workspace.documents || [];
  const actionable = actionableTasks(view);
  const docCards = docs.map((doc) => documentCardMarkup(doc, view)).join('');
  const actionableCards = actionable.map((task) => `
    <article class="doc-action-card">
      <span class="doc-action-card__num">TASK ${String(task.number || task.id).padStart(2, '0')}</span>
      <div class="doc-action-card__copy">
        <h3>${escapeHTML(task.title)}</h3>
        <p>这项任务正在进行中，还没有提交过修订。写一份正文并提交，它会进入待审核；也可以先由负责人继续准备。</p>
      </div>
      <button class="btn btn--primary btn--sm" type="button" data-doc-new="${Number(task.id)}">${icon('file')}写修订并送审</button>
    </article>`).join('');
  return `
    <div class="tab-view documents-view">
      <header class="task-page-head">
        <div>
          <p class="eyebrow">DOCUMENTS / 文档与修订</p>
          <h2 class="task-page-title">草稿要经过一双手，<br>才能变成结论。</h2>
          <p class="task-page-lead">每次提交都会生成新的待审核修订；通过后才进入知识库，退回则回到“进行中”等待修改。修订是只追加的，旧版本始终可追溯。</p>
        </div>
        <div class="task-page-head__side">
          <span class="plan-status plan-status--draft"><span class="plan-status__dot" aria-hidden="true"></span>人类审核闸门</span>
          <span class="plan-updated">${docs.length} 份文档 · ${(view.workspace.tasks || []).filter((task) => task.documentId && task.status === 'in_review').length} 份待审核</span>
        </div>
      </header>

      ${agentControlMarkup(view)}
      ${agentRunsMarkup(view)}

      ${actionableCards ? `<section class="doc-action-list" aria-label="等待提交修订的任务"><p class="eyebrow">READY TO SUBMIT / 等待提交修订</p>${actionableCards}</section>` : ''}

      ${docCards ? `<section class="doc-list" aria-label="项目文档">${docCards}</section>` : `
        <section class="panel doc-empty">
          <span class="doc-empty__mark" aria-hidden="true">${icon('file')}</span>
          <p class="eyebrow">NO DOCUMENTS YET / 还没有文档</p>
          <h3>先让一份草稿，进入审核。</h3>
          <p>负责人开始一项任务后，可以在这里写下正文并提交修订；被分配了 Agent 的任务会自动产生待审核修订。</p>
          <button class="btn btn--ghost btn--sm" type="button" data-go-board>${icon('board')}去任务看板</button>
        </section>`}

      ${dialogsMarkup()}
    </div>`;
}

function renderDocView(doc, view) {
  const revisions = (doc.revisions || []).map((revision) => `
    <article class="doc-revision${revision.status === 'approved' ? ' is-approved' : ''}">
      <header class="doc-revision__head">
        <span class="doc-revision__no">修订 v${Number(revision.revisionNo)}</span>
        ${revisionStatus(revision)}
        <span class="doc-revision__by">${authorMarkup(revision)}</span>
        <time datetime="${escapeHTML(revision.createdAt)}">${escapeHTML(formatDateTime(revision.createdAt))}</time>
      </header>
      ${revision.reviewComment ? `<p class="doc-revision__comment">${revision.reviewedByName ? `${escapeHTML(revision.reviewedByName)}：` : ''}${escapeHTML(revision.reviewComment)}</p>` : ''}
      <div class="doc-revision__content">${escapeHTML(revision.content)}</div>
    </article>`).join('');
  return { revisions };
}

export function renderDocumentsTab(panel, view) {
  panel.innerHTML = documentsMarkup(view);
  const root = panel.querySelector('.tab-view');
  const projectId = Number(view.project.id);
  const titleNode = root.querySelector('[data-doc-view-title]');
  const viewMeta = root.querySelector('[data-doc-view-meta]');
  const viewRevisions = root.querySelector('[data-doc-view-revisions]');
  const viewDialog = root.querySelector('#document-view-dialog');
  const revisionDialog = root.querySelector('#revision-dialog');
  const revisionForm = root.querySelector('#revision-form');
  const revisionAlert = revisionDialog.querySelector('[role="alert"]');
  const revisionCount = revisionDialog.querySelector('[data-count-for="revision-content"]');
  const revisionContent = revisionForm.elements.namedItem('content');
  const revisionTitle = revisionForm.elements.namedItem('title');
  const revisionTitleField = revisionForm.querySelector('[data-revision-title-field]');
  const revisionFeedback = revisionForm.querySelector('[data-revision-feedback]');
  const revisionSubmit = revisionForm.querySelector('button[type="submit"]');
  const reviewDialog = root.querySelector('#document-review-dialog');
  const reviewForm = root.querySelector('#document-review-form');
  const reviewAlert = reviewDialog.querySelector('[role="alert"]');
  const reviewMeta = reviewDialog.querySelector('[data-review-meta]');
  const reviewContent = reviewDialog.querySelector('[data-review-content]');
  const reviewComment = reviewForm.elements.namedItem('comment');
  const reviewCommentCount = reviewDialog.querySelector('[data-count-for="document-review-comment"]');
  const reviewApprove = root.querySelector('#doc-review-approve');
  const reviewReject = root.querySelector('#doc-review-reject');
  let revisionContext = null;
  let reviewContext = null;
  let revisionBusy = false;
  let reviewBusy = false;

  bindDialogChrome(viewDialog);
  bindDialogChrome(revisionDialog);
  bindDialogChrome(reviewDialog);
  bindFieldReset(revisionForm);
  bindFieldReset(reviewForm);

  function updateRevisionCounter() {
    revisionCount.textContent = `${countCharacters(revisionContent.value)} / 8000`;
  }
  revisionForm.addEventListener('input', () => {
    updateRevisionCounter();
    if (!revisionAlert.hidden) showFormAlert(revisionAlert, '');
  });
  reviewForm.addEventListener('input', () => {
    reviewCommentCount.textContent = `${countCharacters(reviewComment.value)} / 500`;
    if (!reviewAlert.hidden) showFormAlert(reviewAlert, '');
  });
  revisionDialog.addEventListener('close', () => {
    showFormAlert(revisionAlert, '');
    setFormErrors(revisionForm, {});
    revisionContext = null;
    revisionBusy = false;
  });
  reviewDialog.addEventListener('close', () => {
    showFormAlert(reviewAlert, '');
    setFormErrors(reviewForm, {});
    reviewContext = null;
    reviewBusy = false;
  });
  viewDialog.addEventListener('close', () => {
    viewRevisions.replaceChildren();
  });

  function openDocView(documentId) {
    const doc = (view.workspace.documents || []).find((item) => Number(item.id) === Number(documentId));
    if (!doc) {
      toast('这份文档不存在，页面可能已经更新。', { tone: 'error' });
      view.ctx.refresh();
      return;
    }
    titleNode.textContent = doc.title;
    const task = taskFor(view, doc.taskId);
    viewMeta.textContent = `${taskLabel(task)} · 最近更新 ${formatDateTime(doc.updatedAt)} · 只有人类批准且未被替代的修订会进入知识库。`;
    viewRevisions.innerHTML = renderDocView(doc, view).revisions;
    openDialog(viewDialog);
  }

  function openRevisionForNewTask(taskIdValue) {
    const task = taskFor(view, taskIdValue);
    if (!task) return;
    revisionContext = { mode: 'new', taskId: Number(task.id), documentId: null };
    revisionTitleField.hidden = false;
    revisionTitle.value = task.title;
    revisionContent.value = '';
    revisionFeedback.hidden = true;
    revisionDialog.querySelector('[data-revision-dialog-title]').textContent = '写下一版修订。';
    revisionDialog.querySelector('[data-revision-eyebrow]').textContent = 'DOCUMENT REVISION / 首次提交';
    revisionDialog.querySelector('[data-revision-desc]').textContent = `为任务「${task.title}」写一份正文。提交后任务进入“待审核”，人类审核通过才会完成并进入知识库。`;
    updateRevisionCounter();
    showFormAlert(revisionAlert, '');
    setFormErrors(revisionForm, {});
    openDialog(revisionDialog);
    requestAnimationFrame(() => revisionContent.focus());
  }

  function openRevisionForDoc(documentId) {
    const doc = (view.workspace.documents || []).find((item) => Number(item.id) === Number(documentId));
    const latest = doc ? latestRevision(doc) : null;
    if (!doc || !latest) return;
    revisionContext = { mode: 'revise', taskId: Number(doc.taskId), documentId: Number(doc.id) };
    revisionTitleField.hidden = true;
    revisionTitle.value = doc.title;
    revisionContent.value = latest.content;
    revisionFeedback.hidden = !latest.reviewComment;
    revisionDialog.querySelector('[data-revision-feedback-text]').textContent = latest.reviewComment || '';
    revisionDialog.querySelector('[data-revision-dialog-title]').textContent = `修订 v${Number(latest.revisionNo) + 1}：改完，再送审。`;
    revisionDialog.querySelector('[data-revision-eyebrow]').textContent = `DOCUMENT REVISION / 修改「${doc.title}」`;
    revisionDialog.querySelector('[data-revision-desc]').textContent = '修改会保存为同一份文档的新修订；旧的退回版本保留在历史中。提交后任务回到“待审核”。';
    updateRevisionCounter();
    showFormAlert(revisionAlert, '');
    setFormErrors(revisionForm, {});
    openDialog(revisionDialog);
    requestAnimationFrame(() => revisionContent.focus());
  }

  function openReview(documentIdValue, revisionIdValue = null) {
    const doc = (view.workspace.documents || []).find((item) => Number(item.id) === Number(documentIdValue));
    if (!doc) return;
    const revision = (doc.revisions || []).find((item) => Number(item.id) === Number(revisionIdValue || (latestRevision(doc) || {}).id));
    if (!revision || revision.status !== 'pending') {
      toast('这个修订已经不在待审核状态。', { tone: 'error' });
      view.ctx.refresh();
      return;
    }
    reviewContext = { documentId: Number(doc.id), revisionId: Number(revision.id) };
    const task = taskFor(view, doc.taskId);
    reviewMeta.innerHTML = `任务「<strong>${escapeHTML(task ? task.title : '关联任务')}</strong>」· 修订 v${Number(revision.revisionNo)} · ${escapeHTML(revision.authorName)} 提交`;
    reviewContent.textContent = revision.content;
    reviewComment.value = '';
    reviewCommentCount.textContent = '0 / 500';
    showFormAlert(reviewAlert, '');
    setFormErrors(reviewForm, {});
    openDialog(reviewDialog);
    requestAnimationFrame(() => reviewComment.focus());
  }

  revisionForm.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (revisionBusy || !revisionContext) return;
    showFormAlert(revisionAlert, '');
    const content = revisionContent.value.trim();
    const fields = {};
    if (countCharacters(content) < 1 || countCharacters(content) > 8000) fields.content = '修订正文需要填写 1–8000 个字符。';
    if (revisionContext.mode === 'new') {
      const title = revisionTitle.value.trim();
      if (countCharacters(title) < 1 || countCharacters(title) > 160) fields.title = '文档标题需要填写 1–160 个字符。';
      if (Object.keys(fields).length > 0) {
        setFormErrors(revisionForm, fields);
        return;
      }
    } else if (Object.keys(fields).length > 0) {
      setFormErrors(revisionForm, fields);
      return;
    }
    revisionBusy = true;
    setButtonLoading(revisionSubmit, true, '正在提交…');
    try {
      if (revisionContext.mode === 'new') {
        await api.createDocument(projectId, { taskId: revisionContext.taskId, title: revisionTitle.value.trim(), content });
        toast('修订 v1 已提交，等待团队审核。', { tone: 'success' });
      } else {
        await api.addDocumentRevision(projectId, revisionContext.documentId, content);
        toast('新修订已提交，等待团队审核。', { tone: 'success' });
      }
      revisionDialog.close();
      view.ctx.refresh();
    } catch (error) {
      if (error.fields) {
        setFormErrors(revisionForm, error.fields);
      } else {
        showFormAlert(revisionAlert, error.message || '提交没有成功，请稍后再试。');
        revisionAlert.focus();
      }
      setButtonLoading(revisionSubmit, false);
      revisionBusy = false;
    }
  });

  async function submitReview(decision) {
    if (reviewBusy || !reviewContext) return;
    showFormAlert(reviewAlert, '');
    const comment = reviewComment.value.trim();
    if (decision === 'reject' && (countCharacters(comment) < 1 || countCharacters(comment) > 500)) {
      setFormErrors(reviewForm, { comment: '请填写 1–500 个字符的退回意见。' });
      reviewComment.focus();
      return;
    }
    if (countCharacters(comment) > 500) {
      setFormErrors(reviewForm, { comment: '审核意见最多 500 个字符。' });
      return;
    }
    reviewBusy = true;
    const clicked = decision === 'approve' ? reviewApprove : reviewReject;
    const other = decision === 'approve' ? reviewReject : reviewApprove;
    other.disabled = true;
    setButtonLoading(clicked, true, decision === 'approve' ? '正在批准…' : '正在退回…');
    try {
      if (decision === 'approve') {
        await api.approveDocumentRevision(projectId, reviewContext.documentId, reviewContext.revisionId, comment);
        toast('修订已批准并进入知识库，关联任务完成。', { tone: 'success' });
      } else {
        await api.rejectDocumentRevision(projectId, reviewContext.documentId, reviewContext.revisionId, comment);
        toast('修订已退回，任务回到进行中等待修改。', { tone: 'success' });
      }
      reviewDialog.close();
      view.ctx.refresh();
    } catch (error) {
      if (error.fields) {
        setFormErrors(reviewForm, error.fields);
      } else {
        showFormAlert(reviewAlert, error.message || '审核没有成功，请刷新后再试。');
        reviewAlert.focus();
      }
      setButtonLoading(clicked, false);
      other.disabled = false;
      reviewBusy = false;
    }
  }
  reviewApprove.addEventListener('click', () => void submitReview('approve'));
  reviewReject.addEventListener('click', () => void submitReview('reject'));

  root.addEventListener('click', async (event) => {
    const viewButton = event.target.closest('[data-doc-view]');
    if (viewButton) {
      openDocView(viewButton.dataset.docView);
      return;
    }
    const reviewButton = event.target.closest('[data-doc-review]');
    if (reviewButton) {
      openReview(reviewButton.dataset.docReview);
      return;
    }
    const reviseButton = event.target.closest('[data-doc-revise]');
    if (reviseButton) {
      openRevisionForDoc(reviseButton.dataset.docRevise);
      return;
    }
    const newButton = event.target.closest('[data-doc-new]');
    if (newButton) {
      openRevisionForNewTask(newButton.dataset.docNew);
      return;
    }
    if (event.target.closest('[data-go-board]')) {
      view.selectTab('board');
      return;
    }
    const pauseButton = event.target.closest('[data-toggle-agent-pause]');
    if (pauseButton) {
      const nextPaused = !view.project.agentPaused;
      setButtonLoading(pauseButton, true, nextPaused ? '正在暂停…' : '正在恢复…');
      try {
        await api.setAgentPaused(projectId, nextPaused);
        toast(nextPaused ? '已暂停 Agent 自动化。' : '已恢复 Agent 自动化。', { tone: 'success' });
        view.ctx.refresh();
      } catch (error) {
        toast(error.message || '操作没有成功，请稍后再试。', { tone: 'error' });
        setButtonLoading(pauseButton, false);
      }
      return;
    }
    const cancelButton = event.target.closest('[data-cancel-agent-run]');
    if (cancelButton) {
      if (cancelButton.disabled) return;
      setButtonLoading(cancelButton, true, '正在取消…');
      try {
        const result = await api.cancelAgentRun(projectId, cancelButton.dataset.cancelAgentRun);
        const status = result.run ? result.run.status : 'cancelled';
        toast(status === 'running' ? '已请求取消，当前步骤结束后会丢弃这次结果。' : '已取消排队的运行。', { tone: 'success' });
        view.ctx.refresh();
      } catch (error) {
        toast(error.message || '取消没有成功，请稍后再试。', { tone: 'error' });
        if (error.code === 'INVALID_AGENT_RUN_STATE' || error.code === 'AGENT_RUN_NOT_FOUND') view.ctx.refresh();
        else setButtonLoading(cancelButton, false);
      }
    }
  });

  if (view.pendingViewDocumentId != null) {
    const pendingId = view.pendingViewDocumentId;
    view.pendingViewDocumentId = null;
    openDocView(pendingId);
  } else if (view.pendingReviewDocumentId != null) {
    const pendingDoc = view.pendingReviewDocumentId;
    const pendingRev = view.pendingReviewRevisionId;
    view.pendingReviewDocumentId = null;
    view.pendingReviewRevisionId = null;
    openReview(pendingDoc, pendingRev);
  } else if (view.pendingRevisionTaskId != null) {
    const pendingTask = view.pendingRevisionTaskId;
    view.pendingRevisionTaskId = null;
    openRevisionForNewTask(pendingTask);
  }
}

