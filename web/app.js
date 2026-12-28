(() => {
  'use strict';

  const SVG_NS = 'http://www.w3.org/2000/svg';

  const ICON_PATHS = {
    panel: [
      ['rect', { x: 3, y: 4, width: 18, height: 16, rx: 2 }],
      ['path', { d: 'M15 4v16' }]
    ],
    close: [['path', { d: 'M6 6l12 12M18 6L6 18' }]],
    edit: [
      ['path', { d: 'M4 20h4l10.5-10.5-4-4L4 16v4z' }],
      ['path', { d: 'M13.2 6.8l4 4' }]
    ],
    archive: [
      ['path', { d: 'M4 7h16v13H4z' }],
      ['path', { d: 'M4 7l2-3h12l2 3' }],
      ['path', { d: 'M9 12h6' }]
    ],
    lock: [
      ['rect', { x: 5, y: 10, width: 14, height: 10, rx: 2 }],
      ['path', { d: 'M8 10V7a4 4 0 0 1 8 0v3' }]
    ],
    reopen: [
      ['path', { d: 'M4 12a8 8 0 1 0 2.3-5.6' }],
      ['path', { d: 'M4 4v4.5h4.5' }]
    ],
    empty: [
      ['rect', { x: 4, y: 3, width: 16, height: 18, rx: 2 }],
      ['path', { d: 'M8 8h8M8 12h8M8 16h5' }]
    ]
  };

  function makeIcon(name, size = 14) {
    const definition = ICON_PATHS[name];
    if (!definition) return document.createTextNode('');
    const svg = document.createElementNS(SVG_NS, 'svg');
    svg.setAttribute('viewBox', '0 0 24 24');
    svg.setAttribute('aria-hidden', 'true');
    svg.setAttribute('focusable', 'false');
    svg.classList.add('btn-svg');
    if (size) {
      svg.style.width = `${size}px`;
      svg.style.height = `${size}px`;
    }
    for (const [tagName, attributes] of definition) {
      const child = document.createElementNS(SVG_NS, tagName);
      for (const [attribute, value] of Object.entries(attributes)) {
        child.setAttribute(attribute, String(value));
      }
      svg.append(child);
    }
    return svg;
  }

  function h(tagName, properties, ...children) {
    const element = document.createElement(tagName);
    if (properties) {
      for (const [key, value] of Object.entries(properties)) {
        if (value === null || value === undefined || value === false) continue;
        if (key === 'class') {
          element.className = value;
        } else if (key === 'text') {
          element.textContent = String(value);
        } else if (key === 'dataset') {
          for (const [dataKey, dataValue] of Object.entries(value)) {
            if (dataValue !== null && dataValue !== undefined) {
              element.dataset[dataKey] = String(dataValue);
            }
          }
        } else if (key === 'on') {
          for (const [eventName, handler] of Object.entries(value)) {
            if (typeof handler === 'function') element.addEventListener(eventName, handler);
          }
        } else if (key in element) {
          try {
            element[key] = value;
          } catch (error) {
            element.setAttribute(key, String(value));
          }
        } else {
          element.setAttribute(key, String(value));
        }
      }
    }
    const flattened = children.flat(Infinity);
    for (const child of flattened) {
      if (child === null || child === undefined || child === false) continue;
      if (typeof child === 'string' || typeof child === 'number') {
        element.append(document.createTextNode(String(child)));
      } else {
        element.append(child);
      }
    }
    return element;
  }

  function pad2(value) {
    return String(value).padStart(2, '0');
  }

  function parseDate(value) {
    if (!value) return null;
    const date = new Date(value);
    return Number.isNaN(date.getTime()) ? null : date;
  }

  function formatTableTime(value) {
    const date = parseDate(value);
    if (!date) return '—';
    const now = new Date();
    const monthDay = `${pad2(date.getMonth() + 1)}-${pad2(date.getDate())}`;
    const clock = `${pad2(date.getHours())}:${pad2(date.getMinutes())}`;
    if (date.getFullYear() !== now.getFullYear()) {
      return `${date.getFullYear()}-${monthDay} ${clock}`;
    }
    return `${monthDay} ${clock}`;
  }

  function formatDateTime(value) {
    const date = parseDate(value);
    if (!date) return '—';
    return `${date.getFullYear()}-${pad2(date.getMonth() + 1)}-${pad2(date.getDate())} ${pad2(date.getHours())}:${pad2(date.getMinutes())}`;
  }

  function formatFullTime(value) {
    const date = parseDate(value);
    if (!date) return '';
    return `${date.getFullYear()}-${pad2(date.getMonth() + 1)}-${pad2(date.getDate())} ${pad2(date.getHours())}:${pad2(date.getMinutes())}:${pad2(date.getSeconds())}`;
  }

  function toLocalInput(value) {
    const date = value instanceof Date ? value : new Date(value);
    if (Number.isNaN(date.getTime())) return '';
    return `${date.getFullYear()}-${pad2(date.getMonth() + 1)}-${pad2(date.getDate())}T${pad2(date.getHours())}:${pad2(date.getMinutes())}`;
  }

  function localToIso(value) {
    if (!value) return null;
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return null;
    return date.toISOString();
  }

  function itemKey(item) {
    return String(item && item.id !== undefined && item.id !== null ? item.id : '');
  }

  function normalizeItem(raw) {
    const item = raw && typeof raw === 'object' ? raw : {};
    const events = Array.isArray(item.events)
      ? item.events
          .filter((event) => event && typeof event === 'object')
          .map((event) => ({
            ...event,
            id: event.id !== undefined && event.id !== null ? String(event.id) : '',
            text: event.text === undefined || event.text === null ? '' : String(event.text),
            timestamp:
              event.timestamp === undefined || event.timestamp === null
                ? ''
                : String(event.timestamp)
          }))
      : [];
    const numericSeq = Number(item.seq);
    return {
      ...item,
      id: item.id !== undefined && item.id !== null ? String(item.id) : '',
      seq: Number.isFinite(numericSeq) ? numericSeq : 0,
      subject: item.subject === undefined || item.subject === null ? '' : String(item.subject),
      person: item.person === undefined || item.person === null ? '' : String(item.person),
      closedAt:
        item.closedAt === undefined || item.closedAt === null ? null : String(item.closedAt),
      events
    };
  }

  function bySeq(a, b) {
    return a.seq - b.seq;
  }

  function requireItemResponse(response) {
    if (!response || typeof response !== 'object' || response.id === undefined || response.id === null) {
      throw new Error('后端返回的事项数据不完整');
    }
    return normalizeItem(response);
  }

  function requireItemFromState(id) {
    const item = state.items.find((candidate) => itemKey(candidate) === String(id));
    if (!item) throw new Error('事项不存在，可能已被删除或更新');
    return item;
  }

  const state = {
    loading: true,
    loaded: false,
    error: null,
    items: [],
    version: null,
    nextSeq: null,
    meta: null,
    metaError: null,
    query: '',
    closedOpen: false,
    selectedId: null,
    inspectorOpen: true,
    shutdown: false
  };

  const dom = {
    searchInput: document.getElementById('search-input'),
    searchClear: document.getElementById('search-clear'),
    newItemBtn: document.getElementById('new-item-btn'),
    menuBtn: document.getElementById('menu-btn'),
    menuWrap: document.getElementById('menu-wrap'),
    menu: document.getElementById('overflow-menu'),
    menuDataPath: document.getElementById('menu-data-path'),
    menuVersion: document.getElementById('menu-version'),
    quitBtn: document.getElementById('quit-btn'),
    totalActive: document.getElementById('total-active'),
    totalClosed: document.getElementById('total-closed'),
    previewActiveCount: document.getElementById('preview-active-count'),
    previewClosedCount: document.getElementById('preview-closed-count'),
    matchInfo: document.getElementById('match-info'),
    matchCount: document.getElementById('match-count'),
    previewPane: document.getElementById('preview-pane'),
    previewTable: document.getElementById('preview-table'),
    previewBody: document.getElementById('preview-body'),
    tableWrap: document.getElementById('table-wrap'),
    loadingState: document.getElementById('loading-state'),
    loadError: document.getElementById('load-error'),
    loadErrorMessage: document.getElementById('load-error-message'),
    retryBtn: document.getElementById('retry-btn'),
    inspectorToggle: document.getElementById('inspector-toggle'),
    inspector: document.getElementById('inspector'),
    inspectorBackdrop: document.getElementById('inspector-backdrop'),
    newItemDialog: document.getElementById('new-item-dialog'),
    newItemForm: document.getElementById('new-item-form'),
    newItemSubject: document.getElementById('new-item-subject'),
    newItemPerson: document.getElementById('new-item-person'),
    newItemStartText: document.getElementById('new-item-start-text'),
    newItemStartTime: document.getElementById('new-item-start-time'),
    newItemError: document.getElementById('new-item-error'),
    newItemSubmit: document.getElementById('new-item-submit'),
    editItemDialog: document.getElementById('edit-item-dialog'),
    editItemForm: document.getElementById('edit-item-form'),
    editItemSubject: document.getElementById('edit-item-subject'),
    editItemPerson: document.getElementById('edit-item-person'),
    editItemError: document.getElementById('edit-item-error'),
    editItemSubmit: document.getElementById('edit-item-submit'),
    editEventDialog: document.getElementById('edit-event-dialog'),
    editEventForm: document.getElementById('edit-event-form'),
    editEventText: document.getElementById('edit-event-text'),
    editEventTime: document.getElementById('edit-event-time'),
    editEventError: document.getElementById('edit-event-error'),
    editEventSubmit: document.getElementById('edit-event-submit'),
    closeDialog: document.getElementById('close-dialog'),
    closeForm: document.getElementById('close-form'),
    closeText: document.getElementById('close-text'),
    closeTime: document.getElementById('close-time'),
    closeError: document.getElementById('close-error'),
    closeSubmit: document.getElementById('close-submit'),
    reopenDialog: document.getElementById('reopen-dialog'),
    reopenForm: document.getElementById('reopen-form'),
    reopenError: document.getElementById('reopen-error'),
    reopenConfirm: document.getElementById('reopen-confirm'),
    quitDialog: document.getElementById('quit-dialog'),
    quitForm: document.getElementById('quit-form'),
    quitError: document.getElementById('quit-error'),
    quitConfirm: document.getElementById('quit-confirm'),
    toastStack: document.getElementById('toast-stack')
  };

  const narrowQuery = window.matchMedia('(max-width: 1100px)');
  const searchHaystacks = new WeakMap();

  let loadPromise = null;
  let editItemId = null;
  let editEventContext = null;
  let closeItemId = null;
  let reopenItemId = null;

  /* ---------- API ---------- */

  async function api(path, options = {}) {
    const method = options.method || 'GET';
    const init = {
      method,
      headers: { Accept: 'application/json' },
      cache: 'no-store'
    };
    if (options.body !== undefined) {
      init.headers['Content-Type'] = 'application/json';
      init.body = JSON.stringify(options.body);
    }
    let response;
    try {
      response = await fetch(path, init);
    } catch (error) {
      throw new Error(`无法连接后端服务：${error && error.message ? error.message : '网络错误'}`);
    }
    let raw = '';
    try {
      raw = await response.text();
    } catch (error) {
      raw = '';
    }
    let payload = null;
    if (raw) {
      try {
        payload = JSON.parse(raw);
      } catch (error) {
        payload = null;
      }
    }
    if (!response.ok) {
      let message;
      if (payload && typeof payload === 'object' && payload.error !== undefined && payload.error !== null) {
        message = String(payload.error);
      } else if (payload && typeof payload === 'object' && payload.message !== undefined && payload.message !== null) {
        message = String(payload.message);
      } else if (raw && raw.length <= 300 && !raw.trim().startsWith('<')) {
        message = raw.trim();
      } else {
        message = `请求失败（HTTP ${response.status}）`;
      }
      const error = new Error(message || '请求失败');
      error.status = response.status;
      throw error;
    }
    return payload;
  }

  /* ---------- loading ---------- */

  function countTotals() {
    let active = 0;
    let closed = 0;
    for (const item of state.items) {
      if (item.closedAt === null) active += 1;
      else closed += 1;
    }
    return { active, closed };
  }

  function setPlaceholderCounts() {
    dom.totalActive.textContent = '–';
    dom.totalClosed.textContent = '–';
    dom.previewActiveCount.textContent = '–';
    dom.previewClosedCount.textContent = '–';
    dom.matchInfo.hidden = true;
    dom.matchCount.textContent = '0';
  }

  function syncControls() {
    const usable = state.loaded && !state.loading;
    dom.searchInput.disabled = !usable;
    dom.newItemBtn.disabled = !usable || state.shutdown;
    dom.newItemBtn.title = state.shutdown ? '服务已退出' : '';
    dom.searchClear.hidden = state.query.length === 0;
    dom.inspectorToggle.disabled = !usable;
    dom.searchClear.disabled = !usable;
  }

  function syncInspectorVisibility() {
    const visible = state.loaded && state.inspectorOpen && !state.loading;
    dom.inspector.hidden = !visible;
    dom.inspectorBackdrop.hidden = !(visible && narrowQuery.matches);
    dom.inspectorToggle.setAttribute('aria-expanded', String(state.inspectorOpen));
  }

  function setLoadingUI() {
    dom.tableWrap.setAttribute('aria-busy', 'true');
    dom.loadingState.hidden = false;
    dom.loadError.hidden = true;
    dom.previewTable.hidden = true;
    dom.inspector.hidden = true;
    dom.inspectorBackdrop.hidden = true;
    setPlaceholderCounts();
    syncControls();
  }

  function showLoadError(message) {
    dom.tableWrap.setAttribute('aria-busy', 'false');
    dom.loadingState.hidden = true;
    dom.loadError.hidden = false;
    dom.loadErrorMessage.textContent = message || '未知错误';
    dom.previewTable.hidden = true;
    dom.inspector.hidden = true;
    dom.inspectorBackdrop.hidden = true;
    setPlaceholderCounts();
    syncControls();
  }

  function loadData() {
    if (loadPromise) return loadPromise;
    loadPromise = doLoad().finally(() => {
      loadPromise = null;
    });
    return loadPromise;
  }

  async function doLoad() {
    state.loading = true;
    state.error = null;
    setLoadingUI();

    const [stateResult, metaResult] = await Promise.allSettled([api('/api/state'), api('/api/meta')]);

    if (metaResult.status === 'fulfilled') {
      state.meta = metaResult.value || null;
      state.metaError = null;
    } else {
      state.meta = null;
      state.metaError = metaResult.reason && metaResult.reason.message ? metaResult.reason.message : '元数据加载失败';
    }
    renderMeta();

    if (stateResult.status !== 'fulfilled') {
      const message = stateResult.reason && stateResult.reason.message ? stateResult.reason.message : '加载失败';
      state.loading = false;
      state.loaded = false;
      state.error = message;
      state.items = [];
      showLoadError(message);
      return;
    }

    const rawState = stateResult.value;
    if (!rawState || typeof rawState !== 'object' || !Array.isArray(rawState.items)) {
      state.loading = false;
      state.loaded = false;
      state.error = '后端返回的数据格式不正确';
      showLoadError(state.error);
      return;
    }

    state.items = rawState.items.map(normalizeItem).sort(bySeq);
    state.version = rawState.version !== undefined ? rawState.version : null;
    state.nextSeq = rawState.nextSeq !== undefined ? rawState.nextSeq : null;
    state.loaded = true;
    state.error = null;
    state.loading = false;

    const stillSelected = state.items.some((item) => itemKey(item) === state.selectedId);
    if (!stillSelected) {
      const firstActive = state.items.find((item) => item.closedAt === null);
      const fallback = firstActive || state.items[0] || null;
      state.selectedId = fallback ? itemKey(fallback) : null;
    }
    state.closedOpen = false;

    dom.tableWrap.setAttribute('aria-busy', 'false');
    dom.loadingState.hidden = true;
    dom.loadError.hidden = true;
    dom.previewTable.hidden = false;

    renderTable();
    renderInspector({ scroll: 'top' });
    syncInspectorVisibility();
    syncControls();

    if (state.metaError) {
      showToast(`元数据加载失败：${state.metaError}`, 'error');
    }
  }

  function renderMeta() {
    const dataPath = state.meta && state.meta.dataPath !== undefined && state.meta.dataPath !== null
      ? String(state.meta.dataPath)
      : '';
    dom.menuDataPath.textContent = dataPath || '—';
    dom.menuDataPath.title = dataPath || (state.metaError ? `元数据加载失败：${state.metaError}` : '');
    const version = state.meta && state.meta.version !== undefined && state.meta.version !== null
      ? String(state.meta.version)
      : '';
    dom.menuVersion.textContent = version ? `v${version}` : '—';
    dom.menuVersion.title = state.metaError || '';
    if (state.meta && state.meta.app) {
      dom.menu.setAttribute('aria-label', `${String(state.meta.app)} 菜单`);
    }
  }

  /* ---------- search / filtering ---------- */

  function searchableText(item) {
    let haystack = searchHaystacks.get(item);
    if (haystack !== undefined) return haystack;
    const parts = [item.subject, item.person];
    for (const event of item.events) parts.push(event.text);
    haystack = parts.join('\n').normalize('NFKC').toLowerCase();
    searchHaystacks.set(item, haystack);
    return haystack;
  }

  function queryTokens() {
    const query = state.query.trim();
    if (!query) return [];
    let normalized = query;
    try {
      normalized = query.normalize('NFKC');
    } catch (error) {
      normalized = query;
    }
    return normalized.toLowerCase().split(/\s+/).filter(Boolean);
  }

  function filterItems() {
    const tokens = queryTokens();
    const active = [];
    const closed = [];
    for (const item of state.items) {
      if (tokens.length) {
        const haystack = searchableText(item);
        let matched = true;
        for (const token of tokens) {
          if (!haystack.includes(token)) {
            matched = false;
            break;
          }
        }
        if (!matched) continue;
      }
      if (item.closedAt === null) active.push(item);
      else closed.push(item);
    }
    return { active, closed, searching: tokens.length > 0 };
  }

  /* ---------- table ---------- */

  function latestEvent(item) {
    return item.events.length ? item.events[item.events.length - 1] : null;
  }

  function selectItem(rawId, options = {}) {
    const key = String(rawId);
    if (state.selectedId === key) {
      if (options.focusRow) {
        const row = findRow(key);
        if (row) row.focus({ preventScroll: true });
      }
      return;
    }
    state.selectedId = key;
    renderTable();
    renderInspector({ scroll: 'top' });
    if (options.scroll) scrollRowIntoView(key);
    if (options.focusRow) {
      const row = findRow(key);
      if (row) row.focus({ preventScroll: true });
    }
  }

  function findRow(rawId) {
    const key = String(rawId);
    for (const row of dom.previewBody.children) {
      if (row.dataset && row.dataset.itemId === key) return row;
    }
    return null;
  }

  function scrollRowIntoView(rawId) {
    const row = findRow(rawId);
    if (row) row.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  }

  function buildRow(item, rowNumber, closed) {
    const key = itemKey(item);
    const last = latestEvent(item);
    const latestText = last ? last.text : '—';
    const latestTimestamp = last ? last.timestamp : item.updatedAt;
    const selected = state.selectedId === key;
    const row = h(
      'tr',
      {
        class: `sheet-row${closed ? ' is-closed' : ''}${selected ? ' is-selected' : ''}`,
        dataset: {
          testid: closed ? 'closed-row' : 'preview-row',
          itemId: key,
          seq: String(item.seq)
        },
        tabIndex: -1
      },
      h('td', { class: 'c-index', title: '行号', text: String(rowNumber) }),
      h('td', { class: 'c-subject', title: item.subject || '（未填写主题）', text: item.subject || '（未填写主题）' }),
      h('td', { class: 'c-person', title: item.person || '未填写', text: item.person || '—' }),
      h('td', { class: 'c-count', title: `事件 ${item.events.length} 条`, text: String(item.events.length) }),
      h('td', { class: 'c-latest', title: latestText, text: latestText }),
      h('td', {
        class: 'c-time',
        title: latestTimestamp ? formatFullTime(latestTimestamp) : '',
        text: latestTimestamp ? formatTableTime(latestTimestamp) : '—'
      }),
      h(
        'td',
        { class: 'c-status' },
        h(
          'span',
          { class: `status${closed ? ' status-closed' : ''}` },
          h('i', { class: `status-dot ${closed ? 'status-dot-closed' : 'status-dot-active'}`, 'aria-hidden': 'true' }),
          closed ? '已关闭' : '进行中'
        )
      )
    );
    row.addEventListener('click', () => {
      if (state.selectedId === key) {
        row.focus({ preventScroll: true });
        return;
      }
      selectItem(key, { focusRow: true, scroll: true });
    });
    return row;
  }

  function buildEmptyRow(message) {
    return h(
      'tr',
      { class: 'empty-row' },
      h('td', { colspan: '7', text: message })
    );
  }

  function toggleClosedGroup() {
    state.closedOpen = !state.closedOpen;
    renderTable();
    const toggle = dom.previewBody.querySelector('[data-testid="closed-group-toggle"]');
    if (toggle) {
      toggle.focus({ preventScroll: true });
      toggle.scrollIntoView({ block: 'nearest' });
    }
  }

  function renderTable(options = {}) {
    const totals = countTotals();
    const filtered = filterItems();
    const active = filtered.active;
    const closed = filtered.closed;
    const searching = filtered.searching;
    const activeMatches = active.length;
    const closedMatches = closed.length;

    dom.totalActive.textContent = String(totals.active);
    dom.totalClosed.textContent = String(totals.closed);
    dom.previewActiveCount.textContent = searching
      ? `${activeMatches} / ${totals.active}`
      : String(totals.active);
    dom.previewClosedCount.textContent = searching
      ? `${closedMatches} / ${totals.closed}`
      : String(totals.closed);

    if (searching) {
      dom.matchInfo.hidden = false;
      dom.matchCount.textContent = String(activeMatches + closedMatches);
      dom.matchInfo.title = `进行中 ${activeMatches} 条，已关闭 ${closedMatches} 条`;
    } else {
      dom.matchInfo.hidden = true;
      dom.matchCount.textContent = '0';
      dom.matchInfo.removeAttribute('title');
    }

    const previousScrollTop = dom.tableWrap.scrollTop;
    const fragment = document.createDocumentFragment();

    if (activeMatches === 0) {
      let message;
      if (searching) message = '没有匹配的进行中事项';
      else if (totals.closed === 0) message = '暂无事项';
      else message = '暂无进行中事项';
      fragment.append(buildEmptyRow(message));
    } else {
      active.forEach((item, index) => {
        fragment.append(buildRow(item, index + 1, false));
      });
    }

    const showClosedGroup = searching ? closedMatches > 0 : totals.closed > 0;
    if (showClosedGroup) {
      const groupCount = searching ? closedMatches : totals.closed;
      const header = h(
        'tr',
        { class: 'group-row', dataset: { testid: 'closed-group-header' } },
        h(
          'td',
          { colspan: '7' },
          h(
            'button',
            {
              class: 'group-toggle',
              type: 'button',
              dataset: { testid: 'closed-group-toggle' },
              'aria-expanded': state.closedOpen ? 'true' : 'false',
              on: { click: toggleClosedGroup }
            },
            h('span', { class: 'group-arrow', 'aria-hidden': 'true', text: state.closedOpen ? '▾' : '▸' }),
            h('span', { class: 'group-title', text: `已关闭（${groupCount}）` })
          )
        )
      );
      fragment.append(header);
      if (state.closedOpen) {
        closed.forEach((item, index) => {
          fragment.append(buildRow(item, activeMatches + index + 1, true));
        });
      }
    }

    dom.previewBody.replaceChildren(fragment);
    dom.previewTable.hidden = !state.loaded;
    if (options.resetScroll) {
      dom.tableWrap.scrollTop = 0;
    } else {
      dom.tableWrap.scrollTop = previousScrollTop;
    }
  }

  /* ---------- inspector ---------- */

  function inspectorHeader(item) {
    const closed = Boolean(item && item.closedAt !== null);
    const head = h(
      'div',
      { class: 'inspector-head' },
      h('h2', { class: 'inspector-title', text: '事件链' })
    );
    if (item) {
      head.append(
        h(
          'span',
          { class: `status-pill${closed ? ' is-closed' : ''}` },
          h('i', {
            class: `status-dot ${closed ? 'status-dot-closed' : 'status-dot-active'}`,
            'aria-hidden': 'true'
          }),
          closed ? '已关闭' : '进行中'
        )
      );
    }
    head.append(
      h('span', { class: 'inspector-head-spacer' }),
      h(
        'button',
        {
          class: 'btn btn-icon inspector-collapse',
          type: 'button',
          title: '收起事件链',
          'aria-label': '收起事件链',
          dataset: { testid: 'inspector-collapse' },
          on: { click: () => closeInspectorWithFocus() }
        },
        makeIcon('panel', 14)
      )
    );
    return head;
  }

  function emptyInspector() {
    return h(
      'div',
      { class: 'inspector-body' },
      h(
        'div',
        { class: 'inspector-empty' },
        makeIcon('empty', 28),
        h('strong', { text: '选择一条事项' }),
        h('span', { text: '右侧会显示完整事件链与操作' })
      )
    );
  }

  function eventKind(item, index, total) {
    if (item.closedAt !== null && total > 0 && index === total - 1) return 'close';
    if (index === 0) return 'start';
    return 'progress';
  }

  function makeEventItem(item, event, index, total) {
    const kind = eventKind(item, index, total);
    const labels = { start: '开始', progress: '进展', close: '关闭' };
    const eventId = String(event.id);
    const time = h('time', {
      class: 'event-time',
      dataset: { testid: 'event-time' },
      text: formatDateTime(event.timestamp),
      title: formatFullTime(event.timestamp),
      dateTime: event.timestamp || ''
    });
    const editButton = h(
      'button',
      {
        class: 'event-edit-btn',
        type: 'button',
        title: '编辑事件',
        'aria-label': '编辑事件',
        dataset: { testid: 'edit-event-btn', eventId },
        on: { click: () => openEditEventDialog(itemKey(item), eventId) }
      },
      makeIcon('edit', 13)
    );
    return h(
      'li',
      {
        class: `event-item is-${kind}`,
        dataset: { testid: 'event-item', eventId }
      },
      h('span', { class: 'event-rail', 'aria-hidden': 'true' }, h('i', { class: 'event-dot' })),
      h(
        'div',
        { class: 'event-body' },
        h(
          'div',
          { class: 'event-meta' },
          h('span', { class: `event-badge is-${kind}`, text: labels[kind] }),
          time,
          h('span', { class: 'event-meta-spacer' }),
          editButton
        ),
        h('p', { class: 'event-text', dataset: { testid: 'event-text' }, text: event.text })
      )
    );
  }

  function buildComposer(item) {
    const form = h(
      'form',
      { class: 'inspector-composer', novalidate: true },
      h(
        'div',
        { class: 'composer-head' },
        h('span', { class: 'composer-label', text: '记录进展' }),
        h(
          'button',
          {
            class: 'btn close-item-btn',
            type: 'button',
            dataset: { testid: 'close-item-btn' },
            on: {
              click: () => {
                closeItemId = itemKey(item);
                openCloseDialog();
              }
            }
          },
          makeIcon('archive', 12),
          '关闭事项'
        )
      ),
      h('textarea', {
        class: 'composer-text',
        rows: 3,
        spellcheck: 'false',
        placeholder: '输入进展内容，支持换行与长文本',
        'aria-label': '记录进展',
        dataset: { testid: 'add-event-text' }
      }),
      h(
        'div',
        { class: 'composer-row' },
        h('input', {
          type: 'datetime-local',
          'aria-label': '进展时间',
          dataset: { testid: 'add-event-time' },
          value: toLocalInput(new Date())
        }),
        h('button', {
          class: 'btn btn-primary composer-submit',
          type: 'submit',
          dataset: { testid: 'add-event-submit' },
          text: '记录进展'
        })
      ),
      h('p', { class: 'composer-hint', text: 'Ctrl / ⌘ + Enter 提交' })
    );

    const textarea = form.querySelector('[data-testid="add-event-text"]');
    const timeInput = form.querySelector('[data-testid="add-event-time"]');
    const submitButton = form.querySelector('[data-testid="add-event-submit"]');

    textarea.addEventListener('keydown', (event) => {
      if (event.key === 'Enter' && (event.ctrlKey || event.metaKey)) {
        event.preventDefault();
        if (typeof form.requestSubmit === 'function') form.requestSubmit();
        else form.dispatchEvent(new Event('submit', { cancelable: true, bubbles: true }));
      }
    });

    form.addEventListener('submit', async (event) => {
      event.preventDefault();
      if (submitButton.disabled) return;
      const text = textarea.value.trim();
      if (!text) {
        showToast('请填写进展内容', 'error');
        textarea.focus();
        return;
      }
      const timestamp = localToIso(timeInput.value);
      if (!timestamp) {
        showToast('请选择有效的进展时间', 'error');
        timeInput.focus();
        return;
      }
      submitButton.disabled = true;
      submitButton.textContent = '记录中…';
      try {
        const updated = requireItemResponse(
          await api(`/api/items/${encodeURIComponent(itemKey(item))}/events`, {
            method: 'POST',
            body: { text, timestamp }
          })
        );
        upsertItem(updated);
        renderTable();
        renderInspector({ scroll: 'bottom' });
        showToast('进展已记录');
        const nextTextarea = dom.inspector.querySelector('[data-testid="add-event-text"]');
        if (nextTextarea) nextTextarea.focus({ preventScroll: true });
      } catch (error) {
        showToast(error.message || '记录进展失败', 'error');
        submitButton.disabled = false;
        submitButton.textContent = '记录进展';
      }
    });

    return form;
  }

  function renderInspector(options = {}) {
    const item = selectedItem();
    const previousBody = dom.inspector.querySelector('.inspector-body');
    const previousScrollTop = previousBody ? previousBody.scrollTop : 0;

    if (!item) {
      dom.inspector.replaceChildren(inspectorHeader(null), emptyInspector());
      return;
    }

    const closed = item.closedAt !== null;
    const heading = h('h2', { class: 'item-subject', text: item.subject || '（未填写主题）' });

    const editButton = h(
      'button',
      {
        class: 'btn item-edit-btn',
        type: 'button',
        dataset: { testid: 'edit-item-btn' },
        on: { click: openEditItemDialog }
      },
      makeIcon('edit', 12),
      '编辑'
    );

    const personBlock = h(
      'div',
      { class: 'item-person-block' },
      h('span', { class: 'item-field-label', text: '相关人员' }),
      h('div', {
        class: `item-person${item.person ? '' : ' is-empty'}`,
        text: item.person || '未填写'
      })
    );

    const meta = h(
      'div',
      { class: 'item-meta' },
      personBlock,
      editButton
    );

    const events = item.events;
    const eventList = h(
      'ol',
      { class: 'event-list', dataset: { testid: 'event-list' } },
      events.length
        ? events.map((event, index) => makeEventItem(item, event, index, events.length))
        : h('li', { class: 'event-empty', text: '该事项还没有事件' })
    );

    const caption = h(
      'div',
      { class: 'event-caption' },
      h('span', { text: `事件 ${events.length} 条` }),
      h('span', { class: 'event-caption-line', 'aria-hidden': 'true' })
    );

    const bodyChildren = [heading, meta];

    if (closed) {
      const banner = h(
        'div',
        { class: 'closed-banner' },
        h('span', { class: 'closed-banner-mark', 'aria-hidden': 'true' }, makeIcon('lock', 12)),
        h(
          'div',
          { class: 'closed-banner-copy' },
          h('strong', { text: '事项已关闭' }),
          h('span', { text: `关闭于 ${formatDateTime(item.closedAt)}` })
        ),
        h(
          'button',
          {
            class: 'btn',
            type: 'button',
            dataset: { testid: 'reopen-btn' },
            on: { click: openReopenDialog }
          },
          '撤销关闭'
        )
      );
      bodyChildren.push(banner);
    }

    bodyChildren.push(caption, eventList);
    const body = h('div', { class: 'inspector-body' }, bodyChildren);
    const parts = [inspectorHeader(item), body];

    if (!closed) {
      parts.push(buildComposer(item));
    }

    dom.inspector.replaceChildren(...parts);

    const nextBody = dom.inspector.querySelector('.inspector-body');
    if (!nextBody) return;
    const scrollMode = options.scroll || 'preserve';
    if (scrollMode === 'bottom') {
      nextBody.scrollTop = nextBody.scrollHeight;
    } else if (scrollMode === 'top') {
      nextBody.scrollTop = 0;
    } else {
      nextBody.scrollTop = previousScrollTop;
    }
  }

  function selectedItem() {
    if (state.selectedId === null) return null;
    return state.items.find((item) => itemKey(item) === state.selectedId) || null;
  }

  function upsertItem(item) {
    const key = itemKey(item);
    const next = state.items.filter((candidate) => itemKey(candidate) !== key);
    next.push(item);
    next.sort(bySeq);
    state.items = next;
  }

  function moveSelection(delta) {
    const rows = Array.from(dom.previewBody.querySelectorAll('tr[data-item-id]'));
    if (!rows.length) return;
    let index = rows.findIndex((row) => row.dataset.itemId === state.selectedId);
    let target;
    if (index === -1) {
      target = delta > 0 ? rows[0] : rows[rows.length - 1];
    } else {
      index = Math.max(0, Math.min(rows.length - 1, index + delta));
      target = rows[index];
    }
    if (!target) return;
    selectItem(target.dataset.itemId, { scroll: true, focusRow: true });
  }

  /* ---------- compact dialogs / busy helpers ---------- */

  function clearDialogError(element) {
    if (!element) return;
    element.textContent = '';
    element.hidden = true;
  }

  function showDialogError(element, message) {
    if (!element) return;
    element.textContent = message || '操作失败';
    element.hidden = false;
  }

  function setBusy(button, busy, idleLabel, busyLabel) {
    if (!button) return;
    if (busy) {
      if (!button.dataset.idleLabel) button.dataset.idleLabel = button.textContent;
      button.textContent = busyLabel || '处理中…';
      button.disabled = true;
    } else {
      button.textContent = idleLabel || button.dataset.idleLabel || button.textContent;
      button.disabled = false;
    }
  }

  function showDialog(dialog) {
    if (!dialog.open) dialog.showModal();
  }

  /* ---------- new item ---------- */

  function openNewItemDialog() {
    if (!state.loaded) return;
    dom.newItemForm.reset();
    dom.newItemSubject.value = '';
    dom.newItemPerson.value = '';
    dom.newItemStartText.value = '事项开始';
    dom.newItemStartTime.value = toLocalInput(new Date());
    clearDialogError(dom.newItemError);
    setBusy(dom.newItemSubmit, false, '创建事项');
    showDialog(dom.newItemDialog);
    dom.newItemSubject.focus();
  }

  async function submitNewItem() {
    if (dom.newItemSubmit.disabled) return;
    clearDialogError(dom.newItemError);
    const subject = dom.newItemSubject.value.trim();
    const person = dom.newItemPerson.value.trim();
    const startText = dom.newItemStartText.value.trim();
    if (!subject) {
      showDialogError(dom.newItemError, '请填写事项主题');
      dom.newItemSubject.focus();
      return;
    }
    if (!startText) {
      showDialogError(dom.newItemError, '请填写开始事件');
      dom.newItemStartText.focus();
      return;
    }
    const startTimestamp = localToIso(dom.newItemStartTime.value);
    if (!startTimestamp) {
      showDialogError(dom.newItemError, '请选择有效的开始时间');
      dom.newItemStartTime.focus();
      return;
    }
    setBusy(dom.newItemSubmit, true, '创建事项', '创建中…');
    try {
      const created = requireItemResponse(
        await api('/api/items', {
          method: 'POST',
          body: { subject, person, startText, startTimestamp }
        })
      );
      upsertItem(created);
      state.selectedId = itemKey(created);
      state.query = '';
      dom.searchInput.value = '';
      dom.searchClear.hidden = true;
      dom.newItemDialog.close();
      renderTable();
      renderInspector({ scroll: 'top' });
      scrollRowIntoView(itemKey(created));
      showToast('事项已创建');
    } catch (error) {
      showDialogError(dom.newItemError, error.message || '创建事项失败');
    } finally {
      setBusy(dom.newItemSubmit, false, '创建事项');
    }
  }

  /* ---------- edit item ---------- */

  function openEditItemDialog() {
    const item = selectedItem();
    if (!item) return;
    editItemId = itemKey(item);
    dom.editItemSubject.value = item.subject;
    dom.editItemPerson.value = item.person;
    clearDialogError(dom.editItemError);
    setBusy(dom.editItemSubmit, false, '保存修改');
    showDialog(dom.editItemDialog);
    dom.editItemSubject.focus();
    dom.editItemSubject.select();
  }

  async function submitEditItem() {
    if (dom.editItemSubmit.disabled || editItemId === null) return;
    clearDialogError(dom.editItemError);
    const subject = dom.editItemSubject.value.trim();
    const person = dom.editItemPerson.value.trim();
    if (!subject) {
      showDialogError(dom.editItemError, '请填写事项主题');
      dom.editItemSubject.focus();
      return;
    }
    setBusy(dom.editItemSubmit, true, '保存修改', '保存中…');
    try {
      const updated = requireItemResponse(
        await api(`/api/items/${encodeURIComponent(editItemId)}`, {
          method: 'PATCH',
          body: { subject, person }
        })
      );
      upsertItem(updated);
      dom.editItemDialog.close();
      renderTable();
      renderInspector({ scroll: 'preserve' });
      if (state.selectedId === itemKey(updated)) scrollRowIntoView(itemKey(updated));
      showToast('事项已更新');
    } catch (error) {
      showDialogError(dom.editItemError, error.message || '更新事项失败');
    } finally {
      setBusy(dom.editItemSubmit, false, '保存修改');
    }
  }

  /* ---------- edit event ---------- */

  function openEditEventDialog(itemId, eventId) {
    const item = state.items.find((candidate) => itemKey(candidate) === String(itemId));
    if (!item) return;
    const event = item.events.find((candidate) => String(candidate.id) === String(eventId));
    if (!event) return;
    editEventContext = { itemId: String(itemId), eventId: String(eventId) };
    dom.editEventText.value = event.text;
    dom.editEventTime.value = toLocalInput(event.timestamp);
    clearDialogError(dom.editEventError);
    setBusy(dom.editEventSubmit, false, '保存修改');
    showDialog(dom.editEventDialog);
    dom.editEventText.focus();
    dom.editEventText.select();
  }

  async function submitEditEvent() {
    if (dom.editEventSubmit.disabled || !editEventContext) return;
    clearDialogError(dom.editEventError);
    const text = dom.editEventText.value.trim();
    if (!text) {
      showDialogError(dom.editEventError, '请填写事件正文');
      dom.editEventText.focus();
      return;
    }
    const timestamp = localToIso(dom.editEventTime.value);
    if (!timestamp) {
      showDialogError(dom.editEventError, '请选择有效的事件时间');
      dom.editEventTime.focus();
      return;
    }
    setBusy(dom.editEventSubmit, true, '保存修改', '保存中…');
    try {
      const updated = requireItemResponse(
        await api(
          `/api/items/${encodeURIComponent(editEventContext.itemId)}/events/${encodeURIComponent(editEventContext.eventId)}`,
          {
            method: 'PATCH',
            body: { text, timestamp }
          }
        )
      );
      upsertItem(updated);
      dom.editEventDialog.close();
      renderTable();
      renderInspector({ scroll: 'preserve' });
      showToast('事件已更新');
    } catch (error) {
      showDialogError(dom.editEventError, error.message || '更新事件失败');
    } finally {
      setBusy(dom.editEventSubmit, false, '保存修改');
    }
  }

  /* ---------- close / reopen ---------- */

  function openCloseDialog() {
    if (closeItemId === null) {
      const item = selectedItem();
      if (!item) return;
      closeItemId = itemKey(item);
    }
    const item = requireItemFromState(closeItemId);
    if (item.closedAt !== null) return;
    dom.closeText.value = '事项关闭';
    dom.closeTime.value = toLocalInput(new Date());
    clearDialogError(dom.closeError);
    setBusy(dom.closeSubmit, false, '关闭事项');
    showDialog(dom.closeDialog);
    dom.closeText.focus();
    dom.closeText.select();
  }

  async function submitCloseItem() {
    if (dom.closeSubmit.disabled || closeItemId === null) return;
    clearDialogError(dom.closeError);
    const text = dom.closeText.value.trim();
    if (!text) {
      showDialogError(dom.closeError, '请填写关闭说明');
      dom.closeText.focus();
      return;
    }
    const timestamp = localToIso(dom.closeTime.value);
    if (!timestamp) {
      showDialogError(dom.closeError, '请选择有效的关闭时间');
      dom.closeTime.focus();
      return;
    }
    setBusy(dom.closeSubmit, true, '关闭事项', '关闭中…');
    try {
      const updated = requireItemResponse(
        await api(`/api/items/${encodeURIComponent(closeItemId)}/close`, {
          method: 'POST',
          body: { text, timestamp }
        })
      );
      upsertItem(updated);
      dom.closeDialog.close();
      renderTable();
      renderInspector({ scroll: 'top' });
      scrollRowIntoView(itemKey(updated));
      showToast('事项已关闭');
    } catch (error) {
      showDialogError(dom.closeError, error.message || '关闭事项失败');
    } finally {
      setBusy(dom.closeSubmit, false, '关闭事项');
    }
  }

  function openReopenDialog() {
    const item = selectedItem();
    if (!item || item.closedAt === null) return;
    reopenItemId = itemKey(item);
    clearDialogError(dom.reopenError);
    setBusy(dom.reopenConfirm, false, '确认撤销');
    showDialog(dom.reopenDialog);
    const cancel = dom.reopenDialog.querySelector('.dialog-actions [data-close-dialog]');
    if (cancel) cancel.focus();
  }

  async function submitReopen() {
    if (dom.reopenConfirm.disabled || reopenItemId === null) return;
    clearDialogError(dom.reopenError);
    setBusy(dom.reopenConfirm, true, '确认撤销', '撤销中…');
    try {
      const updated = requireItemResponse(
        await api(`/api/items/${encodeURIComponent(reopenItemId)}/reopen`, {
          method: 'POST',
          body: {}
        })
      );
      upsertItem(updated);
      dom.reopenDialog.close();
      renderTable();
      renderInspector({ scroll: 'top' });
      scrollRowIntoView(itemKey(updated));
      showToast('已撤销关闭');
    } catch (error) {
      showDialogError(dom.reopenError, error.message || '撤销关闭失败');
    } finally {
      setBusy(dom.reopenConfirm, false, '确认撤销');
    }
  }

  /* ---------- quit ---------- */

  function openQuitDialog() {
    clearDialogError(dom.quitError);
    setBusy(dom.quitConfirm, false, '退出服务');
    showDialog(dom.quitDialog);
    const cancel = dom.quitDialog.querySelector('.dialog-actions [data-close-dialog]');
    if (cancel) cancel.focus();
  }

  async function submitQuit() {
    if (dom.quitConfirm.disabled) return;
    clearDialogError(dom.quitError);
    setBusy(dom.quitConfirm, true, '退出服务', '退出中…');
    try {
      await api('/api/shutdown', { method: 'POST', body: {} });
      state.shutdown = true;
      dom.quitDialog.close();
      syncControls();
      showToast('服务已退出，可以关闭此页面');
    } catch (error) {
      showDialogError(dom.quitError, error.message || '退出服务失败');
      setBusy(dom.quitConfirm, false, '退出服务');
    }
  }

  /* ---------- inspector open/close ---------- */

  function setInspectorOpen(open, options = {}) {
    state.inspectorOpen = Boolean(open);
    syncInspectorVisibility();
    if (options.focusToggle) dom.inspectorToggle.focus();
  }

  function closeInspectorWithFocus() {
    setInspectorOpen(false, { focusToggle: true });
  }

  function toggleInspector() {
    if (!state.loaded) return;
    setInspectorOpen(!state.inspectorOpen);
  }

  /* ---------- menu ---------- */

  function openMenu() {
    if (!dom.menu.hidden) return;
    dom.menu.hidden = false;
    dom.menuBtn.setAttribute('aria-expanded', 'true');
    dom.menu.focus({ preventScroll: true });
  }

  function closeMenu(returnFocus = false) {
    if (dom.menu.hidden) return;
    dom.menu.hidden = true;
    dom.menuBtn.setAttribute('aria-expanded', 'false');
    if (returnFocus) dom.menuBtn.focus({ preventScroll: true });
  }

  /* ---------- toast ---------- */

  function showToast(message, kind = 'success') {
    const toast = h(
      'div',
      {
        class: `toast${kind === 'error' ? ' is-error' : ''}`,
        role: kind === 'error' ? 'alert' : 'status',
        dataset: { testid: 'toast', kind }
      },
      h('span', { class: 'toast-icon', 'aria-hidden': 'true', text: kind === 'error' ? '!' : '✓' }),
      h('span', { class: 'toast-text', text: String(message) })
    );
    dom.toastStack.append(toast);
    while (dom.toastStack.children.length > 3) {
      dom.toastStack.firstElementChild.remove();
    }
    window.setTimeout(() => {
      if (toast.isConnected) toast.remove();
    }, kind === 'error' ? 4200 : 2600);
  }

  /* ---------- keyboard ---------- */

  function isEditableTarget(target) {
    if (!(target instanceof Element)) return false;
    return Boolean(target.closest('input, textarea, select, [contenteditable="true"]'));
  }

  function handleGlobalKeydown(event) {
    if (event.defaultPrevented) return;
    if (document.querySelector('dialog[open]')) return;

    const editable = isEditableTarget(event.target);

    if (event.key === 'Escape') {
      if (!dom.menu.hidden) {
        closeMenu(true);
        event.preventDefault();
      }
      return;
    }

    if (
      event.key === '/' &&
      !editable &&
      !event.ctrlKey &&
      !event.metaKey &&
      !event.altKey
    ) {
      if (!dom.menu.hidden) closeMenu(false);
      event.preventDefault();
      dom.searchInput.focus();
      dom.searchInput.select();
      return;
    }

    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      if (editable || !dom.menu.hidden) return;
      if (!state.loaded || state.loading) return;
      if (event.ctrlKey || event.metaKey || event.altKey) return;
      event.preventDefault();
      moveSelection(event.key === 'ArrowDown' ? 1 : -1);
    }
  }

  /* ---------- initialization ---------- */

  function bindEvents() {
    dom.searchInput.addEventListener('input', () => {
      state.query = dom.searchInput.value;
      dom.searchClear.hidden = state.query.length === 0;
      renderTable({ resetScroll: true });
    });

    dom.searchClear.addEventListener('click', () => {
      dom.searchInput.value = '';
      state.query = '';
      dom.searchClear.hidden = true;
      renderTable({ resetScroll: true });
      dom.searchInput.focus();
    });

    dom.newItemBtn.addEventListener('click', openNewItemDialog);
    dom.newItemForm.addEventListener('submit', (event) => {
      event.preventDefault();
      submitNewItem();
    });

    dom.editItemForm.addEventListener('submit', (event) => {
      event.preventDefault();
      submitEditItem();
    });

    dom.editEventForm.addEventListener('submit', (event) => {
      event.preventDefault();
      submitEditEvent();
    });

    dom.closeForm.addEventListener('submit', (event) => {
      event.preventDefault();
      submitCloseItem();
    });

    dom.reopenForm.addEventListener('submit', (event) => {
      event.preventDefault();
      submitReopen();
    });

    dom.quitForm.addEventListener('submit', (event) => {
      event.preventDefault();
      submitQuit();
    });

    dom.retryBtn.addEventListener('click', () => {
      loadData();
    });

    document.querySelectorAll('[data-close-dialog]').forEach((button) => {
      button.addEventListener('click', () => {
        const dialog = button.closest('dialog');
        if (dialog) dialog.close();
      });
    });

    document.querySelectorAll('dialog.dialog').forEach((dialog) => {
      dialog.addEventListener('input', () => {
        const error = dialog.querySelector('.dialog-error');
        if (error && !error.hidden) clearDialogError(error);
      });
    });

    dom.menuBtn.addEventListener('click', () => {
      if (dom.menu.hidden) openMenu();
      else closeMenu(true);
    });

    dom.quitBtn.addEventListener('click', () => {
      closeMenu(false);
      openQuitDialog();
    });

    document.addEventListener('pointerdown', (event) => {
      if (!dom.menu.hidden && !dom.menuWrap.contains(event.target)) {
        closeMenu(false);
      }
    });

    document.addEventListener('focusin', (event) => {
      if (!dom.menu.hidden && !dom.menuWrap.contains(event.target)) {
        closeMenu(false);
      }
    });

    dom.inspectorToggle.addEventListener('click', toggleInspector);
    dom.inspectorBackdrop.addEventListener('click', () => {
      setInspectorOpen(false, { focusToggle: true });
    });

    document.addEventListener('keydown', handleGlobalKeydown);

    narrowQuery.addEventListener('change', (event) => {
      if (event.matches) {
        state.inspectorOpen = false;
      }
      syncInspectorVisibility();
    });
  }

  function init() {
    state.inspectorOpen = !narrowQuery.matches;
    dom.menu.tabIndex = -1;
    dom.inspector.hidden = true;
    dom.inspectorBackdrop.hidden = true;
    dom.inspectorToggle.setAttribute('aria-expanded', String(state.inspectorOpen));
    bindEvents();
    syncControls();
    loadData();
  }

  init();
})();
