import { api } from '../api.js';
import {
  agentLabel,
  bindDialogChrome,
  countCharacters,
  escapeHTML,
  formatDateTime,
  formatFullDate,
  icon,
  openDialog,
  setButtonLoading,
  showFormAlert,
  toast,
} from '../ui.js';

let keyCounter = 0;

function planOriginText(view) {
  const plan = view.workspace.plan;
  const run = (view.workspace.runs || []).find((item) => Number(item.id) === Number(plan?.sourceAgentRunId));
  return run && run.output && run.output.simulated === false
    ? '项目经理 Agent 起草 · AI 生成'
    : '项目经理 Agent 起草 · 模拟';
}

function newClientKey() {
  keyCounter += 1;
  const random = Math.random().toString(36).slice(2, 6);
  return `item_${Date.now().toString(36)}_${keyCounter}_${random}`;
}

function itemFromServer(item) {
  return {
    clientKey: item.clientKey,
    title: item.title || '',
    description: item.description || '',
    assigneeUserId: item.assigneeUserId ?? null,
    assigneeAgentKey: item.assigneeAgentKey ?? null,
    dueDate: item.dueDate || '',
    dependsOn: Array.isArray(item.dependsOn) ? [...item.dependsOn] : [],
  };
}

function itemsFromPlan(plan) {
  return (plan.items || []).map(itemFromServer);
}

function emptyItem() {
  return { clientKey: newClientKey(), title: '', description: '', assigneeUserId: null, dueDate: '', dependsOn: [] };
}

function dateAfter(days) {
  const date = new Date();
  date.setHours(12, 0, 0, 0);
  date.setDate(date.getDate() + days);
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${date.getFullYear()}-${month}-${day}`;
}

function sampleItems() {
  const keys = [newClientKey(), newClientKey(), newClientKey(), newClientKey()];
  return [
    { clientKey: keys[0], title: '搜集行业现状素材', description: '调研人工智能行业现状，整理 3–5 个关键趋势与可引用的数据或案例。', assigneeUserId: null, dueDate: dateAfter(3), dependsOn: [] },
    { clientKey: keys[1], title: '搜集技术趋势与风险素材', description: '补充技术趋势与风险挑战两类素材，为后续撰写准备足够的一手材料。', assigneeUserId: null, dueDate: dateAfter(3), dependsOn: [] },
    { clientKey: keys[2], title: '撰写调研报告草稿', description: '整合已审核的素材，形成约 3000 字的调研报告草稿。', assigneeUserId: null, dueDate: dateAfter(8), dependsOn: [keys[0], keys[1]] },
    { clientKey: keys[3], title: '校对并生成终稿', description: '检查结构、格式与错别字，确认全文一致后提交终稿。', assigneeUserId: null, dueDate: dateAfter(11), dependsOn: [keys[2]] },
  ];
}

function formatDueDate(value) {
  if (!value) return '';
  const parts = value.split('-');
  if (parts.length !== 3) return value;
  return `${Number(parts[1])} 月 ${Number(parts[2])} 日`;
}

function memberName(members, userId) {
  const member = members.find((item) => Number(item.userId) === Number(userId));
  return member ? member.displayName : '待认领';
}

const TASK_AGENT_KEYS = ['research_agent', 'writing_agent'];

function assigneeName(members, item) {
  if (item.assigneeAgentKey) return agentLabel(item.assigneeAgentKey);
  return memberName(members, item.assigneeUserId);
}

function assigneeOptions(members, selected, selectedAgentKey = null) {
  const options = [`<option value="">待认领</option>`];
  for (const member of members) {
    const value = Number(member.userId);
    options.push(`<option value="${value}"${Number(selected) === value ? ' selected' : ''}>${escapeHTML(member.displayName)}${member.role === 'owner' ? '（负责人）' : ''}</option>`);
  }
  for (const key of TASK_AGENT_KEYS) {
    options.push(`<option value="agent:${key}"${selectedAgentKey === key ? ' selected' : ''}>${escapeHTML(agentLabel(key))}（AI）</option>`);
  }
  return options.join('');
}

function itemMarkup(item, index, items, members) {
  const key = escapeHTML(item.clientKey);
  const title = escapeHTML(item.title);
  const description = escapeHTML(item.description);
  const dueDate = escapeHTML(item.dueDate || '');
  const others = items.filter((other) => other.clientKey !== item.clientKey);
  const chips = others.length > 0
    ? others.map((other) => {
      const selected = item.dependsOn.includes(other.clientKey);
      const label = escapeHTML(other.title.trim() || '未命名任务');
      return `<button class="dep-chip${selected ? ' is-selected' : ''}" type="button" data-plan-dep="${escapeHTML(other.clientKey)}" aria-pressed="${selected}">
        <span class="dep-chip__dot" aria-hidden="true"></span><span data-dep-label="${escapeHTML(other.clientKey)}">${label}</span>
      </button>`;
    }).join('')
    : '<span class="plan-deps__empty">只有这一个任务时，不需要前置任务。</span>';
  const number = String(index + 1).padStart(2, '0');

  return `
    <article class="plan-item" data-plan-item="${key}">
      <header class="plan-item__head">
        <span class="plan-item__num" aria-hidden="true">${number}</span>
        <label class="sr-only" for="plan-title-${key}">任务 ${index + 1} 名称</label>
        <input class="input plan-item__title" id="plan-title-${key}" data-plan-field="title" type="text"
               maxlength="80" autocomplete="off" placeholder="任务名称，例如：搜集行业现状素材" value="${title}">
        <button class="icon-btn plan-item__remove" type="button" data-plan-remove
                aria-label="删除任务 ${index + 1}：${title || '未命名任务'}" title="删除这个任务">${icon('close')}</button>
      </header>

      <div class="plan-item__meta">
        <div class="field">
          <label for="plan-assignee-${key}">负责人</label>
          <select class="input select" id="plan-assignee-${key}" data-plan-field="assigneeUserId">
            ${assigneeOptions(members, item.assigneeUserId, item.assigneeAgentKey)}
          </select>
        </div>
        <div class="field">
          <label for="plan-due-${key}">截止日期 <span class="label-optional">选填</span></label>
          <input class="input" id="plan-due-${key}" data-plan-field="dueDate" type="date" value="${dueDate}">
        </div>
      </div>

      <div class="field">
        <label for="plan-desc-${key}">任务说明 <span class="label-optional">选填</span></label>
        <textarea class="input textarea plan-item__desc" id="plan-desc-${key}" data-plan-field="description" rows="2"
                  maxlength="500" placeholder="交付物、范围或验收标准">${description}</textarea>
      </div>

      <div class="plan-deps">
        <span class="plan-deps__label">前置任务</span>
        <div class="plan-deps__chips">${chips}</div>
        <p class="plan-deps__hint">选中后，必须等这些前置任务都通过验收，这个任务才能开始。</p>
      </div>
    </article>`;
}

function confirmDialogMarkup() {
  return `
    <dialog class="modal" id="confirm-plan-dialog" aria-labelledby="confirm-plan-title">
      <div class="modal__panel">
        <header class="modal__head">
          <div>
            <p class="eyebrow">CONFIRM PLAN / 方案生效</p>
            <h2 class="modal__title" id="confirm-plan-title">把它们变成正式任务？</h2>
          </div>
          <button class="icon-btn" type="button" data-dialog-close aria-label="关闭确认方案窗口">${icon('close')}</button>
        </header>
        <p class="modal__desc">确认后会生成 <strong data-confirm-plan-count>0</strong> 条正式任务，负责人、截止时间和前置依赖会一起生效。确认后方案内容不能再修改；未满足依赖的任务会先保持阻塞。</p>
        <div class="form-alert form-alert--compact" role="alert" tabindex="-1" hidden>
          ${icon('alert')}
          <span data-alert-text></span>
        </div>
        <div class="modal__actions">
          <button class="btn btn--ghost" type="button" data-dialog-close>再检查一下</button>
          <button class="btn btn--primary" id="confirm-plan-final" type="button">确认并生成任务 ${icon('arrowRight')}</button>
        </div>
      </div>
    </dialog>`;
}

function onboardingMarkup() {
  return `
    <div class="tab-view task-plan-view">
      <section class="task-onboarding panel">
        <div class="task-onboarding__copy">
          <p class="eyebrow">STEP 01 / 先有方案，再有任务</p>
          <h2 class="task-page-title">把目标拆成<br>能推进的任务。</h2>
          <p class="task-page-lead">先写下要做的事、谁负责、何时交付，以及谁必须等谁。确认之前，它只是一份可以随时修改的草案，不会出现在正式看板上。</p>
          <div class="task-onboarding__actions">
            <button class="btn btn--primary btn--lg" type="button" data-plan-new>创建空白方案 ${icon('arrowRight')}</button>
            <button class="btn btn--ghost btn--lg" type="button" data-plan-sample>载入示例方案</button>
          </div>
          <ul class="onboarding-points">
            <li><span class="onboarding-points__num">01</span><span>写下来：任务、负责人、截止日期和前置依赖。</span></li>
            <li><span class="onboarding-points__num">02</span><span>人来确认：点击确认前，不会生成任何正式任务。</span></li>
            <li><span class="onboarding-points__num">03</span><span>再开始：被前置任务阻塞的卡片会清楚标出原因。</span></li>
          </ul>
        </div>

        <div class="plan-blueprint" aria-hidden="true">
          <p class="plan-blueprint__label">TASK PLAN / 草案预览</p>
          <div class="blueprint-row">
            <span class="blueprint-num">01</span>
            <div class="blueprint-box"><span></span><span></span></div>
            <span class="blueprint-pill">待开始</span>
          </div>
          <div class="blueprint-row">
            <span class="blueprint-num">02</span>
            <div class="blueprint-box"><span></span><span></span></div>
            <span class="blueprint-pill">待开始</span>
          </div>
          <div class="blueprint-join"><span></span>前置满足后<small>↓</small></div>
          <div class="blueprint-row blueprint-row--focus">
            <span class="blueprint-num">03</span>
            <div class="blueprint-box"><span></span><span></span></div>
            <span class="blueprint-pill blueprint-pill--blocked">被阻塞</span>
          </div>
          <span class="blueprint-stamp">待<br>确认</span>
          <p class="blueprint-foot">正式任务只在人类确认方案后生成</p>
        </div>
      </section>
    </div>`;
}

function editorMarkup(view) {
  const { workspace, members } = view;
  const plan = workspace.plan;
  const items = workspace.planDraft || [];
  const saved = plan && plan.status === 'draft';
  return `
    <div class="tab-view task-plan-view">
      <header class="task-page-head">
        <div>
          <p class="eyebrow">TASK PLAN / 任务方案</p>
          <h2 class="task-page-title">先把事情拆清楚，再开始。</h2>
          <p class="task-page-lead">写下每个任务、负责人、截止日期和前置依赖。确认前，一切都可以改。</p>
        </div>
        <div class="task-page-head__side">
          <span class="plan-status plan-status--draft"><span class="plan-status__dot" aria-hidden="true"></span>草案 · 尚未生效</span>
          <span class="plan-updated">${saved ? `上次保存 ${formatDateTime(plan.updatedAt)}` : '新的方案'}</span>
          ${plan?.sourceAgentRunId ? `<span class="plan-origin">${icon('spark')}${escapeHTML(planOriginText(view))}</span>` : ''}
        </div>
      </header>

      <form id="task-plan-form" class="plan-editor" novalidate>
        <div class="form-alert" id="plan-alert" role="alert" tabindex="-1" hidden>
          ${icon('alert')}
          <span data-alert-text></span>
        </div>

        <div class="plan-list" data-plan-list>
          ${items.map((item, index) => itemMarkup(item, index, items, members)).join('')}
        </div>

        <button class="plan-add" type="button" data-plan-add>${icon('plus')}再加一个任务</button>

        <div class="plan-footer">
          <p class="plan-footer__tip">${icon('lock')}<span>确认前仍是草案；确认后才会生成正式任务，方案内容也不能再改。</span></p>
          <div class="plan-footer__actions">
            <button class="btn btn--ghost" type="submit" data-plan-save>保存草案</button>
            <button class="btn btn--primary" type="button" data-plan-confirm-open>确认任务方案 ${icon('arrowRight')}</button>
          </div>
        </div>
      </form>

      ${confirmDialogMarkup()}
    </div>`;
}

function confirmedMarkup(view) {
  const { workspace, members } = view;
  const plan = workspace.plan;
  const items = plan.items || [];
  const titleByKey = new Map(items.map((item) => [item.clientKey, item.title]));
  const rows = items.map((item, index) => {
    const deps = (item.dependsOn || []).map((key) => titleByKey.get(key) || '已移除任务');
    return `
      <li class="confirmed-item">
        <span class="confirmed-item__num" aria-hidden="true">${String(index + 1).padStart(2, '0')}</span>
        <div class="confirmed-item__body">
          <div class="confirmed-item__title-row">
            <h3>${escapeHTML(item.title)}</h3>
            ${deps.length > 0 ? `<span class="confirmed-item__dep-count">${deps.length} 个前置</span>` : ''}
          </div>
          ${item.description ? `<p class="confirmed-item__desc">${escapeHTML(item.description)}</p>` : ''}
          <div class="confirmed-item__meta">
            <span class="confirmed-meta">${icon('users')}${escapeHTML(assigneeName(members, item))}</span>
            ${item.dueDate ? `<span class="confirmed-meta">${icon('calendar')}${formatDueDate(item.dueDate)} 截止</span>` : ''}
            ${deps.length > 0 ? `<span class="confirmed-item__deps">前置：${deps.map((title) => escapeHTML(title)).join('、')}</span>` : ''}
          </div>
        </div>
      </li>`;
  }).join('');

  return `
    <div class="tab-view task-plan-view">
      <header class="task-page-head">
        <div>
          <p class="eyebrow">TASK PLAN / 已确认方案</p>
          <h2 class="task-page-title">这份方案，已经生效。</h2>
          <p class="task-page-lead">方案已固化为正式任务。接下来请到看板开始、提交与验收；被前置任务阻塞的卡片会标出等待原因。</p>
        </div>
        <div class="task-page-head__side">
          <span class="plan-status plan-status--confirmed"><span class="plan-status__dot" aria-hidden="true"></span>已确认</span>
          ${plan.confirmedAt ? `<span class="plan-updated">${formatFullDate(plan.confirmedAt)} 确认</span>` : ''}
        </div>
      </header>

      <section class="confirmed-plan panel" aria-labelledby="confirmed-plan-title">
        <div class="confirmed-plan__meta">
          <span>${escapeHTML(plan.confirmedByName || '项目成员')} 确认</span>
          <span class="meta-dot" aria-hidden="true">·</span>
          <span>共 ${items.length} 个任务</span>
          <span class="meta-dot" aria-hidden="true">·</span>
          <span>确认后的方案保持只读</span>
          ${plan.sourceAgentRunId ? `<span class="plan-origin plan-origin--inline">${icon('spark')}${escapeHTML(planOriginText(view))}</span>` : ''}
        </div>
        <ol class="confirmed-list">${rows}</ol>
        <div class="plan-footer">
          <p class="plan-footer__tip">${icon('flag')}<span>下一步：在任务看板上开始任务、提交验收，等待前置任务全部完成。</span></p>
          <div class="plan-footer__actions">
            <button class="btn btn--primary" type="button" data-goto-board>打开任务看板 ${icon('arrowRight')}</button>
          </div>
        </div>
      </section>
    </div>`;
}

function updateDependencyLabels(root, item) {
  root.querySelectorAll('[data-dep-label]').forEach((node) => {
    if (node.dataset.depLabel === item.clientKey) {
      node.textContent = item.title.trim() || '未命名任务';
    }
  });
}

function wouldCreateCycle(items, fromKey, dependencyKey) {
  // 新增 fromKey → dependencyKey（from 依赖 dependency）。若从 dependency 出发
  // 沿着其已有前置依赖能走回 from，就形成环。
  const byKey = new Map(items.map((item) => [item.clientKey, item]));
  const stack = [dependencyKey];
  const seen = new Set();
  while (stack.length > 0) {
    const current = stack.pop();
    if (current === fromKey) return true;
    if (seen.has(current)) continue;
    seen.add(current);
    const node = byKey.get(current);
    if (node) stack.push(...node.dependsOn);
  }
  return false;
}

function showPlanAlert(root, message) {
  const alert = root.querySelector('#plan-alert');
  if (!alert) return;
  showFormAlert(alert, message);
  if (message) alert.focus();
}

function markFieldInvalid(root, key, fieldName) {
  const itemEl = Array.from(root.querySelectorAll('[data-plan-item]')).find((node) => node.dataset.planItem === key);
  if (!itemEl) return;
  const field = itemEl.querySelector(`[data-plan-field="${fieldName}"]`);
  if (field) {
    field.setAttribute('aria-invalid', 'true');
    field.focus();
  }
}

function normalizeAndValidate(view) {
  const items = (view.workspace.planDraft || []).map((item) => ({
    clientKey: item.clientKey,
    title: item.title.replace(/\s+/g, ' ').trim(),
    description: item.description.trim(),
    assigneeUserId: item.assigneeUserId === null || item.assigneeUserId === '' ? null : Number(item.assigneeUserId),
    assigneeAgentKey: item.assigneeAgentKey || null,
    dueDate: item.dueDate ? item.dueDate : null,
    dependsOn: [...new Set(item.dependsOn)],
  }));
  const memberIDs = new Set(view.members.map((member) => Number(member.userId)));
  const keys = new Set(items.map((item) => item.clientKey));
  if (items.length === 0) return { error: '任务方案至少需要 1 个任务。' };
  if (items.length > 30) return { error: '任务方案最多 30 个任务，请先拆成更小的方案。' };
  for (let index = 0; index < items.length; index += 1) {
    const item = items[index];
    const prefix = `第 ${index + 1} 个任务`;
    if (!/^[A-Za-z0-9][A-Za-z0-9_-]{0,39}$/.test(item.clientKey)) {
      return { error: `${prefix}的任务编号不合法，请刷新页面后重试。` };
    }
    if (item.title.length < 1 || countCharacters(item.title) > 80) {
      return { error: `${prefix}需要填写 1–80 个字符的任务名称。`, key: item.clientKey, field: 'title' };
    }
    if (countCharacters(item.description) > 500) {
      return { error: `${prefix}的说明最多 500 个字符。`, key: item.clientKey, field: 'description' };
    }
    if (item.assigneeUserId !== null && !memberIDs.has(item.assigneeUserId)) {
      return { error: `${prefix}的负责人必须是当前项目成员，请重新选择。`, key: item.clientKey, field: 'assigneeUserId' };
    }
    if (item.assigneeAgentKey !== null) {
      if (!TASK_AGENT_KEYS.includes(item.assigneeAgentKey)) {
        return { error: `${prefix}的 AI 负责人不是内置 Agent，请重新选择。`, key: item.clientKey, field: 'assigneeUserId' };
      }
      if (item.assigneeUserId !== null) {
        return { error: `${prefix}只能分配给一位人类成员或一个内置 Agent。`, key: item.clientKey, field: 'assigneeUserId' };
      }
    }
    if (item.dueDate && !/^\d{4}-\d{2}-\d{2}$/.test(item.dueDate)) {
      return { error: `${prefix}的截止日期格式不正确。`, key: item.clientKey, field: 'dueDate' };
    }
    for (const dependency of item.dependsOn) {
      if (dependency === item.clientKey) {
        return { error: '任务不能依赖自己，请检查前置任务。', key: item.clientKey, field: 'title' };
      }
      if (!keys.has(dependency)) {
        return { error: `第 ${index + 1} 个任务引用了不存在的前置任务。` };
      }
    }
  }
  // 与后端一致的环检测（Kahn 拓扑排序）。
  const indegree = new Map();
  const dependents = new Map();
  for (const item of items) {
    indegree.set(item.clientKey, item.dependsOn.length);
    for (const dependency of item.dependsOn) {
      if (!dependents.has(dependency)) dependents.set(dependency, []);
      dependents.get(dependency).push(item.clientKey);
    }
  }
  const queue = items.filter((item) => indegree.get(item.clientKey) === 0).map((item) => item.clientKey);
  let visited = 0;
  while (queue.length > 0) {
    const key = queue.shift();
    visited += 1;
    for (const next of dependents.get(key) || []) {
      indegree.set(next, indegree.get(next) - 1);
      if (indegree.get(next) === 0) queue.push(next);
    }
  }
  if (visited !== items.length) return { error: '任务依赖不能形成循环，请检查前置任务。' };
  return { items };
}

function reportPlanError(root, result) {
  showPlanAlert(root, result.error || '任务方案有需要修改的地方。');
  if (result.key && result.field) markFieldInvalid(root, result.key, result.field);
}

function handlePlanApiError(root, error) {
  const message = error.fields && error.fields.items ? error.fields.items : (error.message || '任务方案保存失败，请稍后再试。');
  showPlanAlert(root, message);
}

function bindEditor(panel, view) {
  const root = panel.querySelector('.tab-view');
  const { workspace, members, project } = view;
  const projectId = Number(project.id);
  const form = root.querySelector('#task-plan-form');
  const alertNode = root.querySelector('#plan-alert');
  const saveButton = root.querySelector('[data-plan-save]');
  const confirmOpen = root.querySelector('[data-plan-confirm-open]');
  const confirmDialog = root.querySelector('#confirm-plan-dialog');
  const confirmFinal = root.querySelector('#confirm-plan-final');
  const confirmAlert = confirmDialog.querySelector('[role="alert"]');
  const confirmCount = confirmDialog.querySelector('[data-confirm-plan-count]');
  let pendingItems = null;
  let busy = false;

  bindDialogChrome(confirmDialog);

  const clearAlertOnEdit = () => {
    if (!alertNode.hidden) showFormAlert(alertNode, '');
  };

  form.addEventListener('input', (event) => {
    const field = event.target.closest('[data-plan-field]');
    if (!field) return;
    const itemEl = field.closest('[data-plan-item]');
    if (!itemEl) return;
    const item = workspace.planDraft.find((candidate) => candidate.clientKey === itemEl.dataset.planItem);
    if (!item) return;
    const fieldName = field.dataset.planField;
    if (fieldName === 'title') {
      item.title = field.value;
      updateDependencyLabels(root, item);
    } else if (fieldName === 'description') {
      item.description = field.value;
    } else if (fieldName === 'assigneeUserId') {
      if (field.value.startsWith('agent:')) {
        item.assigneeUserId = null;
        item.assigneeAgentKey = field.value.slice('agent:'.length);
      } else {
        item.assigneeUserId = field.value === '' ? null : Number(field.value);
        item.assigneeAgentKey = null;
      }
    } else if (fieldName === 'dueDate') {
      item.dueDate = field.value;
    }
    field.removeAttribute('aria-invalid');
    clearAlertOnEdit();
  });

  form.addEventListener('click', (event) => {
    const addButton = event.target.closest('[data-plan-add]');
    if (addButton) {
      const item = emptyItem();
      workspace.planDraft.push(item);
      renderTaskPlanTab(panel, view);
      requestAnimationFrame(() => {
        const input = Array.from(panel.querySelectorAll('[data-plan-item]'))
          .find((node) => node.dataset.planItem === item.clientKey)
          ?.querySelector('[data-plan-field="title"]');
        input?.focus();
        panel.querySelector('.tab-view')?.scrollIntoView({ block: 'nearest' });
      });
      return;
    }

    const removeButton = event.target.closest('[data-plan-remove]');
    if (removeButton) {
      const itemEl = removeButton.closest('[data-plan-item]');
      const key = itemEl?.dataset.planItem;
      if (!key) return;
      if (workspace.planDraft.length <= 1) {
        showPlanAlert(root, '方案里至少要保留一个任务。');
        return;
      }
      workspace.planDraft = workspace.planDraft.filter((item) => item.clientKey !== key);
      for (const item of workspace.planDraft) {
        item.dependsOn = item.dependsOn.filter((dependency) => dependency !== key);
      }
      renderTaskPlanTab(panel, view);
      requestAnimationFrame(() => panel.querySelector('[data-plan-add]')?.focus());
      return;
    }

    const depButton = event.target.closest('[data-plan-dep]');
    if (depButton) {
      const itemEl = depButton.closest('[data-plan-item]');
      const item = workspace.planDraft.find((candidate) => candidate.clientKey === itemEl?.dataset.planItem);
      if (!item) return;
      const dependencyKey = depButton.dataset.planDep;
      const index = item.dependsOn.indexOf(dependencyKey);
      if (index >= 0) {
        item.dependsOn.splice(index, 1);
      } else {
        if (wouldCreateCycle(workspace.planDraft, item.clientKey, dependencyKey)) {
          showPlanAlert(root, '不能这样设置：这两个任务会互相等待，形成循环依赖。');
          return;
        }
        item.dependsOn.push(dependencyKey);
      }
      const selected = item.dependsOn.includes(dependencyKey);
      depButton.classList.toggle('is-selected', selected);
      depButton.setAttribute('aria-pressed', String(selected));
      clearAlertOnEdit();
    }
  });

  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (!workspace.planDraft) return;
    const result = normalizeAndValidate(view);
    if (result.error) {
      reportPlanError(root, result);
      return;
    }
    setButtonLoading(saveButton, true, '正在保存…');
    confirmOpen.disabled = true;
    try {
      const saved = await api.saveTaskPlan(projectId, result.items);
      workspace.plan = saved;
      workspace.planDraft = itemsFromPlan(saved);
      toast('方案草案已保存。');
      renderTaskPlanTab(panel, view);
    } catch (error) {
      handlePlanApiError(root, error);
      setButtonLoading(saveButton, false);
      confirmOpen.disabled = false;
    }
  });

  confirmOpen.addEventListener('click', () => {
    const result = normalizeAndValidate(view);
    if (result.error) {
      reportPlanError(root, result);
      return;
    }
    pendingItems = result.items;
    confirmCount.textContent = String(pendingItems.length);
    showFormAlert(confirmAlert, '');
    openDialog(confirmDialog);
  });

  confirmDialog.addEventListener('close', () => {
    showFormAlert(confirmAlert, '');
  });

  confirmFinal.addEventListener('click', async () => {
    if (busy || !pendingItems) return;
    busy = true;
    showFormAlert(confirmAlert, '');
    setButtonLoading(confirmFinal, true, '正在生成任务…');
    try {
      const saved = await api.saveTaskPlan(projectId, pendingItems);
      workspace.plan = saved;
      const confirmed = await api.confirmTaskPlan(projectId);
      workspace.plan = confirmed.plan;
      workspace.tasks = confirmed.tasks;
      confirmDialog.close();
      toast(`方案已确认，${confirmed.tasks.length} 个任务已进入看板。`, { tone: 'success' });
      view.ctx.navigate(`/projects/${projectId}?tab=board`, { replace: true });
    } catch (error) {
      const message = error.fields && error.fields.items ? error.fields.items : (error.message || '方案确认没有成功，请稍后再试。');
      showFormAlert(confirmAlert, message);
      confirmAlert.focus();
      setButtonLoading(confirmFinal, false);
      busy = false;
    }
  });
}

export function renderTaskPlanTab(panel, view) {
  const { workspace, members } = view;
  const plan = workspace.plan;
  if (plan && plan.status === 'draft' && !Array.isArray(workspace.planDraft)) {
    workspace.planDraft = itemsFromPlan(plan);
  }

  if (plan && plan.status === 'confirmed') {
    panel.innerHTML = confirmedMarkup(view);
    const root = panel.querySelector('.tab-view');
    root.querySelector('[data-goto-board]')?.addEventListener('click', () => view.selectTab('board'));
    return;
  }

  if (Array.isArray(workspace.planDraft)) {
    panel.innerHTML = editorMarkup(view);
    bindEditor(panel, view);
    return;
  }

  panel.innerHTML = onboardingMarkup();
  const root = panel.querySelector('.tab-view');
  root.querySelector('[data-plan-new]')?.addEventListener('click', () => {
    workspace.planDraft = [emptyItem()];
    renderTaskPlanTab(panel, view);
    requestAnimationFrame(() => panel.querySelector('[data-plan-field="title"]')?.focus());
  });
  root.querySelector('[data-plan-sample]')?.addEventListener('click', () => {
    workspace.planDraft = sampleItems();
    renderTaskPlanTab(panel, view);
    requestAnimationFrame(() => panel.querySelector('[data-plan-field="title"]')?.focus());
  });
}
