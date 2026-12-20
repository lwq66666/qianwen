import { api } from '../api.js';
import {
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

const RUN_STATUS_LABEL = {
  queued: '排队中',
  running: '生成中',
  succeeded: '已完成',
  failed: '失败',
};

function formatMessageBody(body) {
  return escapeHTML(body)
    .replace(/@项目经理\s*Agent/gi, (match) => `<span class="chat-mention">${match}</span>`)
    .replace(/\r?\n/g, '<br>');
}

function activeRun(runs) {
  return (runs || []).find((run) => run.status === 'queued' || run.status === 'running') || null;
}

function findRun(runs, runId) {
  if (runId == null) return null;
  return (runs || []).find((run) => Number(run.id) === Number(runId)) || null;
}

function messagesMarkup(workspace) {
  const messages = workspace.messages || [];
  if (messages.length === 0) {
    return `
      <div class="chat-empty">
        <span class="chat-empty__mark" aria-hidden="true">${icon('chat')}</span>
        <strong>还没有讨论消息。</strong>
        <p>写下第一条，或者 @项目经理 Agent 根据简报起草任务方案。</p>
      </div>`;
  }
  return messages.map((message) => {
    const run = message.authorKind === 'agent' ? findRun(workspace.runs, message.agentRunId) : null;
    const time = `<time datetime="${escapeHTML(message.createdAt)}">${escapeHTML(formatDateTime(message.createdAt))}</time>`;
    if (message.authorKind === 'agent') {
      const failed = run && run.status === 'failed';
      const simulated = run && run.output ? run.output.simulated !== false : null;
      const badgeText = simulated === false ? 'AI 生成' : (simulated === true ? '模拟 Agent' : 'Agent');
      const badgeClass = simulated === false ? 'agent-badge agent-badge--live' : 'agent-badge';
      return `
        <article class="chat-message chat-message--agent">
          <span class="agent-avatar" aria-hidden="true">${icon('spark')}</span>
          <div class="chat-message__content">
            <header class="chat-message__meta">
              <strong>${escapeHTML(message.authorName)}</strong>
              <span class="${badgeClass}">${badgeText}</span>
              ${time}
            </header>
            <div class="chat-bubble chat-bubble--agent${failed ? ' chat-bubble--failed' : ''}">
              <p>${formatMessageBody(message.body)}</p>
              ${failed ? '<span class="chat-run-failed">这次运行没有产出方案</span>' : ''}
              ${run && run.status === 'succeeded' ? `<button class="chat-plan-link" type="button" data-open-plan>查看任务方案草案 ${icon('arrowRight')}</button>` : ''}
            </div>
          </div>
        </article>`;
    }
    return `
      <article class="chat-message chat-message--human">
        ${avatar(message.authorName, message.authorUserId ?? message.authorName, 'avatar--sm')}
        <div class="chat-message__content">
          <header class="chat-message__meta">
            <strong>${escapeHTML(message.authorName)}</strong>
            ${time}
          </header>
          <div class="chat-bubble chat-bubble--human"><p>${formatMessageBody(message.body)}</p></div>
        </div>
      </article>`;
  }).join('');
}

function runProgressMarkup(run) {
  if (!run) return '';
  const agentName = run.agentName || 'Agent';
  const isTaskRun = run.taskId != null;
  const text = run.status === 'queued'
    ? '已收到请求，正在排队…'
    : (isTaskRun ? '正在阅读简报和已批准知识，撰写待审核修订…' : '正在阅读简报、整理任务方案…');
  const note = isTaskRun
    ? 'Agent 只提交待审核修订，不会直接完成任务；完成后仍需人类在【文档】批准。'
    : 'Agent 只起草方案，不会直接生成正式任务；完成后仍由你在【任务方案】确认。';
  return `
    <div class="agent-progress" role="status">
      <span class="agent-avatar agent-avatar--small" aria-hidden="true">${icon('spark')}</span>
      <div class="agent-progress__copy">
        <strong>${escapeHTML(agentName)} ${escapeHTML(text)}</strong>
        <span>${escapeHTML(note)}</span>
      </div>
      <span class="typing-dots" aria-hidden="true"><i></i><i></i><i></i></span>
    </div>`;
}

function briefRow(label, value) {
  if (!value) return '';
  return `<div class="brief-row"><span class="brief-row__label">${label}</span><p>${escapeHTML(value)}</p></div>`;
}

function briefCardMarkup(brief) {
  if (!brief) {
    return `
      <div class="brief-empty">
        <span class="brief-empty__mark" aria-hidden="true">${icon('plan')}</span>
        <p class="eyebrow">PROJECT BRIEF / 项目简报</p>
        <h3>先写清要做什么。</h3>
        <p>项目经理 Agent 会先读这份简报，再拆任务。空着的时候，它不会开始。</p>
        <button class="btn btn--primary btn--sm" type="button" data-open-brief>填写项目简报 ${icon('arrowRight')}</button>
      </div>`;
  }
  return `
    <header class="brief-card__head">
      <div>
        <p class="eyebrow">PROJECT BRIEF / 项目简报</p>
        <h3>这次，要做到什么程度？</h3>
      </div>
      <span class="brief-version">v${Number(brief.version)}</span>
    </header>
    <div class="brief-body">
      <div class="brief-row brief-row--goal"><span class="brief-row__label">目标</span><p>${escapeHTML(brief.goal)}</p></div>
      ${briefRow('交付物', brief.deliverables)}
      ${briefRow('重点范围', brief.focusAreas)}
      ${briefRow('约束条件', brief.constraints)}
      ${brief.dueDate ? `<div class="brief-row brief-row--due"><span class="brief-row__label">截止日期</span><p>${icon('calendar')}${escapeHTML(brief.dueDate)}</p></div>` : ''}
    </div>
    <footer class="brief-card__foot">
      <span>第 ${Number(brief.version)} 版 · ${escapeHTML(brief.createdByName)} · ${escapeHTML(formatDateTime(brief.createdAt))} 保存</span>
      <button class="btn btn--ghost btn--sm" type="button" data-open-brief>编辑简报</button>
    </footer>`;
}

function chatMarkup(view) {
  const { workspace } = view;
  const messages = workspace.messages || [];
  const run = activeRun(workspace.runs);
  return `
    <div class="tab-view chat-view">
      <header class="task-page-head task-page-head--chat">
        <div>
          <p class="eyebrow">DISCUSSION / 项目讨论</p>
          <h2 class="task-page-title">把话留在项目里。</h2>
          <p class="task-page-lead">在这里和同伴对齐进展，或者 @项目经理 Agent 根据项目简报起草任务方案。Agent 的产出只是待确认草案，不会跳过你的判断。</p>
          ${view.project.agentPaused ? `<p class="chat-paused-note">${icon('spark')}Agent 自动化当前已暂停：@项目经理 Agent 的运行会排队，直到在【文档】恢复自动化。</p>` : ''}
        </div>
      </header>

      <div class="project-chat-layout">
        <section class="chat-panel panel" aria-labelledby="chat-title">
          <header class="chat-panel__head">
            <div>
              <p class="eyebrow">CHANNEL / #项目讨论</p>
              <h3 id="chat-title">项目讨论</h3>
            </div>
            <span class="chat-count" data-chat-count>${messages.length} 条消息</span>
          </header>
          <div class="chat-messages" id="chat-messages" data-chat-messages>${messagesMarkup(workspace)}</div>
          <div id="chat-run-status" aria-live="polite">${runProgressMarkup(run)}</div>
          <form class="chat-composer" id="chat-form" novalidate>
            <div class="form-alert form-alert--compact" id="chat-alert" role="alert" tabindex="-1" hidden>
              ${icon('alert')}
              <span data-alert-text></span>
            </div>
            <label class="sr-only" for="chat-body">消息内容</label>
            <textarea class="input textarea chat-composer__textarea" id="chat-body" name="body" rows="3" maxlength="2000"
                      placeholder="说点什么，或 @项目经理 Agent 帮你把简报拆成任务方案…"
                      aria-describedby="chat-composer-hint chat-body-error"></textarea>
            <p class="field__error" id="chat-body-error" data-error-for="body" aria-live="polite"></p>
            <div class="chat-composer__foot">
              <span class="chat-composer__hint" id="chat-composer-hint">Enter 发送 · Shift + Enter 换行</span>
              <span class="char-count" data-count-for="chat-body">0 / 2000</span>
            </div>
            <div class="chat-composer__actions">
              <button class="btn btn--ghost btn--sm chat-mention-btn" id="mention-pm-button" type="button" data-mention-pm>
                ${icon('spark')}@项目经理 Agent
              </button>
              <button class="btn btn--primary btn--sm" id="chat-send" type="submit">发送消息 ${icon('send')}</button>
            </div>
          </form>
        </section>

        <aside class="brief-card panel" id="brief-card">${briefCardMarkup(workspace.brief)}</aside>
      </div>

      <dialog class="modal" id="brief-dialog" aria-labelledby="brief-dialog-title">
        <div class="modal__panel">
          <header class="modal__head">
            <div>
              <p class="eyebrow">PROJECT BRIEF / 项目简报</p>
              <h2 class="modal__title" id="brief-dialog-title">写下要一起完成的事。</h2>
            </div>
            <button class="icon-btn" type="button" data-dialog-close aria-label="关闭项目简报窗口">${icon('close')}</button>
          </header>
          <p class="modal__desc">简报是项目经理 Agent 的需求来源。每次保存都会成为新版本，不覆盖历史版本；Agent 只使用触发那一刻的最新版快照。</p>
          <form id="brief-form" novalidate>
            <div class="form-alert form-alert--compact" role="alert" tabindex="-1" hidden>
              ${icon('alert')}
              <span data-alert-text></span>
            </div>
            <div class="field">
              <div class="field__label-row">
                <label for="brief-goal">项目目标</label>
                <span class="char-count" data-count-for="goal">0 / 500</span>
              </div>
              <textarea class="input textarea" id="brief-goal" name="goal" maxlength="500" rows="3" required
                        placeholder="例如：两周内完成一份 3000 字的人工智能行业调研报告，覆盖行业现状、技术趋势与风险挑战。"
                        aria-describedby="brief-goal-error"></textarea>
              <p class="field__error" id="brief-goal-error" data-error-for="goal" aria-live="polite"></p>
            </div>
            <div class="field">
              <div class="field__label-row">
                <label for="brief-deliverables">交付物 <span class="label-optional">选填</span></label>
                <span class="char-count" data-count-for="deliverables">0 / 500</span>
              </div>
              <textarea class="input textarea" id="brief-deliverables" name="deliverables" maxlength="500" rows="2"
                        placeholder="例如：一份 3000 字的 Markdown 调研报告终稿。"></textarea>
              <p class="field__error" data-error-for="deliverables" aria-live="polite"></p>
            </div>
            <div class="field">
              <div class="field__label-row">
                <label for="brief-focus">重点范围 <span class="label-optional">选填</span></label>
                <span class="char-count" data-count-for="focusAreas">0 / 500</span>
              </div>
              <textarea class="input textarea" id="brief-focus" name="focusAreas" maxlength="500" rows="2"
                        placeholder="例如：行业现状、技术趋势、风险挑战。"></textarea>
              <p class="field__error" data-error-for="focusAreas" aria-live="polite"></p>
            </div>
            <div class="field">
              <div class="field__label-row">
                <label for="brief-constraints">约束条件 <span class="label-optional">选填</span></label>
                <span class="char-count" data-count-for="constraints">0 / 500</span>
              </div>
              <textarea class="input textarea" id="brief-constraints" name="constraints" maxlength="500" rows="2"
                        placeholder="例如：两周内完成；引用素材需可追溯。"></textarea>
              <p class="field__error" data-error-for="constraints" aria-live="polite"></p>
            </div>
            <div class="field">
              <div class="field__label-row"><label for="brief-due">截止日期 <span class="label-optional">选填</span></label></div>
              <input class="input" id="brief-due" name="dueDate" type="date">
              <p class="field__error" data-error-for="dueDate" aria-live="polite"></p>
            </div>
            <div class="modal__actions">
              <button class="btn btn--ghost" type="button" data-dialog-close>取消</button>
              <button class="btn btn--primary" type="submit">保存为新版本 ${icon('arrowRight')}</button>
            </div>
          </form>
        </div>
      </dialog>
    </div>`;
}

export function renderProjectChatTab(panel, view) {
  const { workspace, project } = view;
  const projectId = Number(project.id);
  const messages = workspace.messages || [];
  panel.innerHTML = chatMarkup(view);
  const root = panel.querySelector('.tab-view');
  const form = root.querySelector('#chat-form');
  const textarea = root.querySelector('#chat-body');
  const alertNode = root.querySelector('#chat-alert');
  const sendButton = root.querySelector('#chat-send');
  const mentionButton = root.querySelector('#mention-pm-button');
  const messagesHost = root.querySelector('[data-chat-messages]');
  const runHost = root.querySelector('#chat-run-status');
  const countNode = root.querySelector('[data-chat-count]');
  const briefHost = root.querySelector('#brief-card');
  const briefDialog = root.querySelector('#brief-dialog');
  const briefForm = root.querySelector('#brief-form');
  const briefAlert = briefDialog.querySelector('[role="alert"]');
  const briefSubmit = briefForm.querySelector('button[type="submit"]');
  let pollTimer = null;
  let polling = false;
  let dataGeneration = 0;
  let lastSignature = '';
  let sending = false;
  let briefSaving = false;

  const alive = () => root.isConnected;
  const signatureFor = (list) => list.map((message) => message.id).join(',');
  const updateCounter = () => {
    const counter = form.querySelector('[data-count-for="chat-body"]');
    counter.textContent = `${countCharacters(textarea.value)} / 2000`;
  };
  const showChatAlert = (message) => showFormAlert(alertNode, message);
  const clearChatAlert = () => {
    if (!alertNode.hidden) showFormAlert(alertNode, '');
  };
  const notifyMeta = () => {
    const active = activeRun(workspace.runs);
    view.updateTabMeta?.('chat', active ? '运行中' : String((workspace.messages || []).length));
  };

  function paintMessages(forceScroll = false) {
    const list = workspace.messages || [];
    const signature = signatureFor(list);
    if (!forceScroll && signature === lastSignature) return;
    const grew = signature !== lastSignature && lastSignature !== '';
    lastSignature = signature;
    messagesHost.innerHTML = messagesMarkup(workspace);
    countNode.textContent = `${list.length} 条消息`;
    if (forceScroll || grew) {
      requestAnimationFrame(() => {
        messagesHost.scrollTop = messagesHost.scrollHeight;
      });
    }
  }

  function paintRunStatus() {
    runHost.innerHTML = runProgressMarkup(activeRun(workspace.runs));
  }

  function paintBriefCard() {
    briefHost.innerHTML = briefCardMarkup(workspace.brief);
  }

  function openBriefDialog() {
    const brief = workspace.brief;
    briefForm.reset();
    showFormAlert(briefAlert, '');
    setFormErrors(briefForm, {});
    const values = {
      goal: brief?.goal || '',
      deliverables: brief?.deliverables || '',
      focusAreas: brief?.focusAreas || '',
      constraints: brief?.constraints || '',
      dueDate: brief?.dueDate || '',
    };
    for (const [name, value] of Object.entries(values)) {
      const field = briefForm.elements.namedItem(name);
      if (field) field.value = value;
    }
    paintBriefCounters();
    openDialog(briefDialog);
    requestAnimationFrame(() => briefForm.elements.namedItem('goal')?.focus());
  }

  function paintBriefCounters() {
    for (const name of ['goal', 'deliverables', 'focusAreas', 'constraints']) {
      const field = briefForm.elements.namedItem(name);
      const counter = briefForm.querySelector(`[data-count-for="${name}"]`);
      if (field && counter) counter.textContent = `${countCharacters(field.value)} / 500`;
    }
  }

  bindDialogChrome(briefDialog);
  bindFieldReset(briefForm);
  briefForm.addEventListener('input', () => {
    paintBriefCounters();
    if (!briefAlert.hidden) showFormAlert(briefAlert, '');
  });
  briefForm.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (briefSaving) return;
    showFormAlert(briefAlert, '');
    const payload = {
      goal: briefForm.elements.namedItem('goal').value.trim(),
      deliverables: briefForm.elements.namedItem('deliverables').value.trim(),
      focusAreas: briefForm.elements.namedItem('focusAreas').value.trim(),
      constraints: briefForm.elements.namedItem('constraints').value.trim(),
      dueDate: briefForm.elements.namedItem('dueDate').value || null,
    };
    const errors = {};
    if (countCharacters(payload.goal) < 1 || countCharacters(payload.goal) > 500) {
      errors.goal = '项目目标需要填写 1–500 个字符。';
    }
    if (Object.keys(errors).length > 0) {
      setFormErrors(briefForm, errors);
      return;
    }
    briefSaving = true;
    setButtonLoading(briefSubmit, true, '正在保存…');
    try {
      const saved = await api.saveBrief(projectId, payload);
      workspace.brief = saved;
      briefDialog.close();
      clearChatAlert();
      toast(`项目简报已保存为 v${saved.version}。`, { tone: 'success' });
      paintBriefCard();
      briefSaving = false;
      setButtonLoading(briefSubmit, false);
    } catch (error) {
      if (error.fields) {
        setFormErrors(briefForm, error.fields);
      } else {
        showFormAlert(briefAlert, error.message || '项目简报保存失败，请稍后再试。');
        briefAlert.focus();
      }
      setButtonLoading(briefSubmit, false);
      briefSaving = false;
    }
  });
  briefDialog.addEventListener('close', () => {
    showFormAlert(briefAlert, '');
    setFormErrors(briefForm, {});
  });

  briefHost.addEventListener('click', (event) => {
    if (event.target.closest('[data-open-brief]')) openBriefDialog();
  });

  textarea.addEventListener('input', () => {
    updateCounter();
    clearChatAlert();
    const field = textarea.closest('.field');
    textarea.removeAttribute('aria-invalid');
    if (field) field.classList.remove('has-error');
  });
  updateCounter();

  textarea.addEventListener('keydown', (event) => {
    if (event.key === 'Enter' && !event.shiftKey && !event.isComposing && event.keyCode !== 229) {
      event.preventDefault();
      form.requestSubmit();
    }
  });

  mentionButton.addEventListener('click', () => {
    clearChatAlert();
    if (!workspace.brief) {
      showChatAlert('先填写项目简报，项目经理 Agent 才知道要拆什么。');
      openBriefDialog();
      return;
    }
    if (activeRun(workspace.runs)) {
      showChatAlert('项目经理 Agent 正在处理上一条请求，请稍候。');
      return;
    }
    if (workspace.plan) {
      showChatAlert('项目已有任务方案，项目经理 Agent 不会覆盖现有内容；请到任务方案中查看现有草案。');
      return;
    }
    if (!/@项目经理\s*Agent/i.test(textarea.value)) {
      const mention = '@项目经理 Agent ';
      const start = textarea.selectionStart ?? textarea.value.length;
      const end = textarea.selectionEnd ?? start;
      textarea.value = textarea.value.slice(0, start) + mention + textarea.value.slice(end);
      const cursor = start + mention.length;
      textarea.setSelectionRange(cursor, cursor);
      updateCounter();
    }
    textarea.focus();
  });

  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (sending) return;
    clearChatAlert();
    const body = textarea.value.trim();
    if (body.length === 0 || countCharacters(body) > 2000) {
      setFormErrors(form, { body: '消息需要填写 1–2000 个字符。' });
      return;
    }
    sending = true;
    setButtonLoading(sendButton, true, '正在发送…');
    try {
      const result = await api.sendMessage(projectId, body);
      dataGeneration += 1;
      workspace.messages = [...(workspace.messages || []), result.message];
      if (result.run) {
        workspace.runs = [result.run, ...(workspace.runs || []).filter((run) => Number(run.id) !== Number(result.run.id))];
      }
      textarea.value = '';
      updateCounter();
      paintMessages(true);
      paintRunStatus();
      notifyMeta();
      setButtonLoading(sendButton, false);
      sending = false;
      schedulePoll(result.run ? 500 : 3200);
    } catch (error) {
      if (error.fields) {
        setFormErrors(form, error.fields);
      } else {
        showChatAlert(error.message || '消息发送失败，请稍后再试。');
        alertNode.focus();
      }
      setButtonLoading(sendButton, false);
      sending = false;
    }
  });

  root.addEventListener('click', async (event) => {
    const openPlan = event.target.closest('[data-open-plan]');
    if (!openPlan) return;
    if (workspace.plan) {
      view.selectTab('plan');
    } else {
      try {
        workspace.plan = await api.getTaskPlan(projectId);
        view.updateTabMeta?.('plan', workspace.plan.status === 'confirmed' ? '已确认' : '草案');
        view.selectTab('plan');
      } catch (error) {
        if (error.code === 'PLAN_NOT_FOUND') {
          view.ctx.refresh();
        } else {
          toast(error.message || '任务方案暂时无法打开，请稍后再试。', { tone: 'error' });
        }
      }
    }
  });

  function schedulePoll(delay) {
    window.clearTimeout(pollTimer);
    pollTimer = window.setTimeout(() => {
      if (alive()) void poll();
    }, delay);
  }

  async function poll() {
    if (!alive() || polling) return;
    polling = true;
    const generation = dataGeneration;
    try {
      const [messageResult, runResult] = await Promise.all([
        api.listMessages(projectId),
        api.listAgentRuns(projectId, 10),
      ]);
      if (!alive() || generation !== dataGeneration) return;
      workspace.messages = messageResult.messages || [];
      workspace.runs = runResult.runs || [];
      paintMessages();
      paintRunStatus();
      notifyMeta();
      const succeeded = (workspace.runs || []).some((run) => run.status === 'succeeded');
      if (succeeded && !workspace.plan) {
        try {
          const plan = await api.getTaskPlan(projectId);
          if (!alive()) return;
          workspace.plan = plan;
          view.updateTabMeta?.('plan', plan.status === 'confirmed' ? '已确认' : '草案');
        } catch (error) {
          if (error.code !== 'PLAN_NOT_FOUND') throw error;
        }
      }
    } catch {
      // 短暂网络失败不应让已经写好的消息或输入草稿消失；下一轮轮询继续尝试。
    } finally {
      polling = false;
      if (alive()) schedulePoll(activeRun(workspace.runs) ? 650 : 3200);
    }
  }

  paintMessages(true);
  paintRunStatus();
  notifyMeta();
  schedulePoll(activeRun(workspace.runs) ? 500 : 3200);
}
