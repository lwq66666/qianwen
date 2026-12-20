import { api } from '../api.js';
import { escapeHTML, formatDateTime, icon } from '../ui.js';

function flatten(text, max = 220) {
  const flat = String(text || '').replace(/\s+/g, ' ').trim();
  const runes = Array.from(flat);
  return runes.length > max ? `${runes.slice(0, max).join('')}…` : flat;
}

function knowledgeMarkup(query) {
  return `
    <div class="tab-view knowledge-view">
      <header class="task-page-head">
        <div>
          <p class="eyebrow">KNOWLEDGE / 项目知识库</p>
          <h2 class="task-page-title">只有定稿，<br>才值得被查。</h2>
          <p class="task-page-lead">这里只检索人类已经批准、且没有被新版本替代的修订。待审核、需修改、已被替代的内容都不会出现在结果里；团队共享的知识有明确的人类来源。</p>
        </div>
        <div class="task-page-head__side">
          <span class="plan-status plan-status--confirmed"><span class="plan-status__dot" aria-hidden="true"></span>approved-only</span>
          <span class="plan-updated">只读 · 来自本项目的已批准修订</span>
        </div>
      </header>

      <section class="knowledge-search-panel" aria-label="搜索已批准知识">
        <form class="knowledge-search" id="knowledge-search-form" role="search" novalidate>
          <label class="sr-only" for="knowledge-search">搜索已批准知识</label>
          <span class="knowledge-search__icon" aria-hidden="true">${icon('search')}</span>
          <input class="input knowledge-search__input" id="knowledge-search" name="q" type="search" maxlength="100"
                 placeholder="搜索标题或正文，例如：风险挑战、数据来源…" value="${escapeHTML(query)}" autocomplete="off">
          <button class="btn btn--primary btn--sm" type="submit">${icon('search')}搜索知识库</button>
        </form>
        <p class="field__error" data-error-for="q" aria-live="polite"></p>
        <p class="knowledge-search__hint">关键词匹配标题与正文；当前最多返回 20 条。搜索词最多 100 个字符。</p>
      </section>

      <div class="knowledge-results" data-knowledge-results aria-live="polite">
        <p class="knowledge-loading">正在检索已批准的知识…</p>
      </div>
    </div>`;
}

function hitMarkup(hit) {
  return `
    <article class="knowledge-hit">
      <header class="knowledge-hit__head">
        <div>
          <p class="eyebrow">APPROVED KNOWLEDGE / 已批准知识</p>
          <h3>${escapeHTML(hit.title)}</h3>
        </div>
        <span class="knowledge-hit__rev">修订 v${Number(hit.revisionNo)}</span>
      </header>
      <p class="knowledge-hit__snippet">${escapeHTML(hit.snippet || flatten(hit.content))}</p>
      <footer class="knowledge-hit__foot">
        <span>作者 ${escapeHTML(hit.authorName || '项目成员')}</span>
        <span>${escapeHTML(hit.approvedByName || '项目成员')} 批准于 ${escapeHTML(formatDateTime(hit.approvedAt))}</span>
        <button class="btn btn--ghost btn--sm" type="button" data-knowledge-open="${Number(hit.documentId)}">${icon('file')}打开已批准原文</button>
      </footer>
    </article>`;
}

export function renderKnowledgeTab(panel, view) {
  const projectId = Number(view.project.id);
  const initialQuery = view.knowledgeQuery || '';
  panel.innerHTML = knowledgeMarkup(initialQuery);
  const root = panel.querySelector('.tab-view');
  const form = root.querySelector('#knowledge-search-form');
  const input = form.elements.namedItem('q');
  const results = root.querySelector('[data-knowledge-results]');
  let requestSequence = 0;

  function setResultsMessage(title, detail, actionLabel = '', actionKind = '') {
    results.innerHTML = `
      <div class="knowledge-empty">
        <span class="knowledge-empty__mark" aria-hidden="true">${icon('book')}</span>
        <h3>${escapeHTML(title)}</h3>
        <p>${escapeHTML(detail)}</p>
        ${actionLabel ? `<button class="btn btn--primary btn--sm" type="button" data-knowledge-${escapeHTML(actionKind)}>${escapeHTML(actionLabel)} ${icon('arrowRight')}</button>` : ''}
      </div>`;
  }

  async function runSearch(query) {
    const sequence = ++requestSequence;
    view.knowledgeQuery = query;
    results.innerHTML = '<p class="knowledge-loading">正在检索已批准的知识…</p>';
    try {
      const data = await api.searchKnowledge(projectId, query, 20);
      if (sequence !== requestSequence || !panel.isConnected) return;
      const hits = data.hits || [];
      if (hits.length === 0) {
        const approvedCount = (view.workspace.documents || []).reduce(
          (count, doc) => count + (doc.revisions || []).filter((rev) => rev.status === 'approved').length, 0,
        );
        if (query) {
          setResultsMessage('没有找到匹配的已批准内容。', '换一个更短的关键词试试，或者先到【文档】批准更多修订。已批准内容的全文仍可在文档中阅读。');
        } else if (approvedCount === 0) {
          setResultsMessage('还没有已批准的知识。', '待审核或退回的修订都不会出现在这里。先到【文档】审核一份修订，批准后它才会出现在知识库。', '去文档审核', 'go-docs');
        } else {
          setResultsMessage('还没有可检索的已批准知识。', '已批准的内容可能已被新版本替代，请到【文档】查看当前有效的修订。', '去文档审核', 'go-docs');
        }
        return;
      }
      results.innerHTML = `
        <div class="knowledge-results__head">
          <p class="eyebrow">SEARCH RESULTS / 检索结果</p>
          <span>找到 ${hits.length} 条已批准知识${query ? `，关键词「${escapeHTML(query)}」` : ''}</span>
        </div>
        <div class="knowledge-hit-list">${hits.map(hitMarkup).join('')}</div>`;
    } catch (error) {
      if (sequence !== requestSequence || !panel.isConnected) return;
      setResultsMessage('这次检索没有成功。', error.message || '网络可能短暂中断，请稍后再试。');
    }
  }

  form.addEventListener('submit', (event) => {
    event.preventDefault();
    const query = input.value.trim();
    const errorNode = root.querySelector('[data-error-for="q"]');
    errorNode.textContent = '';
    if (Array.from(query).length > 100) {
      errorNode.textContent = '搜索词最多 100 个字符。';
      input.setAttribute('aria-invalid', 'true');
      input.focus();
      return;
    }
    input.removeAttribute('aria-invalid');
    void runSearch(query);
  });
  root.addEventListener('click', (event) => {
    if (event.target.closest('[data-knowledge-go-docs]')) {
      view.selectTab('docs');
      return;
    }
    const openButton = event.target.closest('[data-knowledge-open]');
    if (!openButton) return;
    view.pendingViewDocumentId = Number(openButton.dataset.knowledgeOpen);
    view.selectTab('docs');
  });
  void runSearch(initialQuery);
}

