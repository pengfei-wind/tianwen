(() => {
  'use strict';

  const SECT_NAMES = {
    1: '无双',
    2: '影舞',
    3: '碧云',
    4: '蜀山',
    5: '昆仑',
    6: '蓬莱',
    7: '星魂',
    8: '天玄',
  };

  const RACE_NAMES = {
    1: '人族',
    2: '妖族',
    3: '海族',
    4: '羽族',
  };

  const ACCOUNT_STATUS = {
    0: { label: '正常', cls: 'badge-success' },
    1: { label: '禁言', cls: 'badge-warning' },
    2: { label: '封禁', cls: 'badge-danger' },
  };

  const CHAR_STATUS = {
    0: { label: '正常', cls: 'badge-success' },
    1: { label: '冻结', cls: 'badge-warning' },
    2: { label: '在售', cls: 'badge-info' },
  };

  const ROLE_META = {
    readonly: { label: '只读只查', cls: 'badge-neutral' },
    operator: { label: '运维操作员', cls: 'badge-info' },
    superadmin: { label: '超级管理员', cls: 'badge-gold' },
  };

  const CATEGORY_META = {
    equip: { label: '装备', cls: 'badge-gold' },
    consumable: { label: '消耗品', cls: 'badge-info' },
    material: { label: '材料', cls: 'badge-success' },
  };

  const VIEW_META = {
    dashboard: { title: '概览', subtitle: 'sqlite · overview' },
    accounts: { title: '账号', subtitle: 'table: accounts' },
    characters: { title: '角色', subtitle: 'table: characters' },
    mails: { title: '邮件 / 发物', subtitle: 'table: mails' },
    transfers: { title: '转移记录', subtitle: 'table: character_transfers' },
    audit: { title: '审计与安全', subtitle: 'table: admin_audit_logs' },
  };

  const state = {
    basePath: resolveBasePath(),
    authStatus: { initialized: true, access_key_required: false, path_prefix: '' },
    admin: null,
    csrfToken: '',
    expiresAt: null,
    backupEnabled: false,
    activeView: 'dashboard',
    accounts: { page: 1, pageSize: 20, total: 0, expandedIds: new Set() },
    characters: { page: 1, pageSize: 20, total: 0 },
    mails: { page: 1, pageSize: 20, total: 0, selectedAttachment: null },
    transfers: { page: 1, pageSize: 20, total: 0 },
    audit: { page: 1, pageSize: 30, total: 0 },
    drawer: {
      open: false,
      charId: null,
      tab: 'base',
      containerTab: 'bag',
      data: null,
      rawJsonStale: false,
      selectedGrantItem: null,
    },
  };

  function resolveBasePath() {
    let p = window.location.pathname || '/';
    if (p.endsWith('/index.html')) {
      p = p.slice(0, -'/index.html'.length);
    }
    if (p.endsWith('/')) {
      p = p.slice(0, -1);
    }
    return p;
  }

  class ApiError extends Error {
    constructor(message, status, code) {
      super(message);
      this.name = 'ApiError';
      this.status = status;
      this.code = code || '';
    }
  }

  function $(id) {
    return document.getElementById(id);
  }

  function el(tag, props, ...children) {
    const node = document.createElement(tag);
    if (props) {
      for (const [key, val] of Object.entries(props)) {
        if (val === undefined || val === null || val === false) {
          continue;
        }
        if (key === 'className') {
          node.className = val;
        } else if (key === 'text') {
          node.textContent = String(val);
        } else if (key === 'dataset' && typeof val === 'object') {
          for (const [dk, dv] of Object.entries(val)) {
            if (dv !== undefined && dv !== null) {
              node.dataset[dk] = String(dv);
            }
          }
        } else if (key.startsWith('on') && typeof val === 'function') {
          node.addEventListener(key.slice(2).toLowerCase(), val);
        } else if (key === 'htmlFor') {
          node.htmlFor = String(val);
        } else if (key === 'checked' || key === 'disabled' || key === 'readOnly' || key === 'required' || key === 'selected') {
          node[key] = Boolean(val);
        } else if (key === 'value') {
          node.value = String(val);
        } else if (key === 'colSpan') {
          node.colSpan = Number(val);
        } else {
          node.setAttribute(key, val === true ? '' : String(val));
        }
      }
    }
    for (const child of children) {
      appendChildSafe(node, child);
    }
    return node;
  }

  function appendChildSafe(parent, child) {
    if (child === undefined || child === null || child === false) {
      return;
    }
    if (Array.isArray(child)) {
      for (const item of child) {
        appendChildSafe(parent, item);
      }
      return;
    }
    if (child instanceof Node) {
      parent.appendChild(child);
    } else {
      parent.appendChild(document.createTextNode(String(child)));
    }
  }

  function canOperate() {
    return Boolean(state.admin && (state.admin.role === 'operator' || state.admin.role === 'superadmin'));
  }

  function isSuperAdmin() {
    return Boolean(state.admin && state.admin.role === 'superadmin');
  }

  function formatNumber(n) {
    if (n === undefined || n === null || Number.isNaN(Number(n))) {
      return '0';
    }
    return Number(n).toLocaleString('zh-CN');
  }

  function formatBytes(bytes) {
    const val = Number(bytes) || 0;
    if (val < 1024) {
      return `${val} B`;
    }
    if (val < 1024 * 1024) {
      return `${(val / 1024).toFixed(1)} KB`;
    }
    if (val < 1024 * 1024 * 1024) {
      return `${(val / (1024 * 1024)).toFixed(2)} MB`;
    }
    return `${(val / (1024 * 1024 * 1024)).toFixed(2)} GB`;
  }

  function formatTime(raw) {
    if (raw === undefined || raw === null || raw === '' || raw === 0) {
      return '-';
    }
    let dt;
    if (typeof raw === 'number') {
      dt = new Date(raw < 1e12 ? raw * 1000 : raw);
    } else if (/^\d+$/.test(String(raw))) {
      const num = Number(raw);
      if (num === 0) {
        return '-';
      }
      dt = new Date(num < 1e12 ? num * 1000 : num);
    } else {
      dt = new Date(raw);
    }
    if (Number.isNaN(dt.getTime())) {
      return String(raw);
    }
    const pad = (v) => String(v).padStart(2, '0');
    return `${dt.getFullYear()}-${pad(dt.getMonth() + 1)}-${pad(dt.getDate())} ${pad(dt.getHours())}:${pad(dt.getMinutes())}:${pad(dt.getSeconds())}`;
  }

  function shortHash(hash) {
    if (!hash) {
      return '-';
    }
    const s = String(hash);
    if (s.length <= 16) {
      return s;
    }
    return `${s.slice(0, 10)}...${s.slice(-6)}`;
  }

  function statusBadge(map, code) {
    const info = map[code] || { label: `未知(${code})`, cls: 'badge-neutral' };
    return el('span', { className: `badge ${info.cls}`, text: info.label });
  }

  function categoryBadge(cat) {
    const info = CATEGORY_META[cat] || { label: cat || '未知', cls: 'badge-neutral' };
    return el('span', { className: `badge ${info.cls}`, text: info.label });
  }

  function sectRaceLabel(sectCode, raceCode, gender) {
    const sect = SECT_NAMES[sectCode] || `门派${sectCode}`;
    const race = RACE_NAMES[raceCode] || `种族${raceCode}`;
    const sex = gender === 0 ? '女' : gender === 1 ? '男' : '';
    return sex ? `${sect} · ${race}(${sex})` : `${sect} · ${race}`;
  }

  function parseOptionalInt(raw) {
    const s = String(raw ?? '').trim();
    if (s === '') {
      return null;
    }
    const n = Number(s);
    if (!Number.isFinite(n) || !Number.isInteger(n)) {
      return NaN;
    }
    return n;
  }

  function showToast(message, type = 'info', durationMs = 4200) {
    const container = $('toast-container');
    const closeBtn = el('button', { type: 'button', className: 'toast-close', text: '×', 'aria-label': '关闭提示' });
    const toast = el('div', { className: `toast toast-${type}` }, el('span', { text: message }), closeBtn);

    let timer = null;
    const dismiss = () => {
      if (timer) {
        clearTimeout(timer);
      }
      toast.remove();
    };
    closeBtn.addEventListener('click', dismiss);
    container.appendChild(toast);
    if (durationMs > 0) {
      timer = setTimeout(dismiss, durationMs);
    }
  }

  function clearSessionMemory() {
    state.admin = null;
    state.csrfToken = '';
    state.expiresAt = null;
    state.backupEnabled = false;
    state.accounts.expandedIds.clear();
  }

  async function apiFetch(path, options = {}) {
    const method = (options.method || 'GET').toUpperCase();
    const headers = new Headers(options.headers || {});
    headers.set('Accept', 'application/json');

    const isMutation = method !== 'GET' && method !== 'HEAD' && method !== 'OPTIONS';
    if (isMutation) {
      if (state.csrfToken) {
        headers.set('X-CSRF-Token', state.csrfToken);
      }
      if (options.body !== undefined) {
        headers.set('Content-Type', 'application/json');
      }
    }

    const fetchOpts = {
      method,
      headers,
      credentials: 'same-origin',
    };
    if (options.body !== undefined) {
      fetchOpts.body = typeof options.body === 'string' ? options.body : JSON.stringify(options.body);
    }

    const res = await fetch(`${state.basePath}${path}`, fetchOpts);
    const contentType = res.headers.get('Content-Type') || '';
    let payload = null;
    if (contentType.includes('application/json')) {
      try {
        payload = await res.json();
      } catch (_) {
        payload = null;
      }
    } else {
      const txt = await res.text();
      payload = txt ? { error: txt } : null;
    }

    if (res.status === 401 && !options.suppressUnauthorized) {
      handleUnauthorized();
      throw new ApiError((payload && payload.error) || '登录状态已失效，请重新登录', 401, payload && payload.code);
    }

    if (!res.ok) {
      const msg = (payload && payload.error) || `请求失败（HTTP ${res.status}）`;
      throw new ApiError(msg, res.status, payload && payload.code);
    }

    return payload;
  }

  function handleUnauthorized() {
    const wasLoggedIn = Boolean(state.admin);
    clearSessionMemory();
    closeModal();
    closeCharacterDrawer();
    enterLoginScreen();
    if (wasLoggedIn) {
      showToast('会话已过期或未授权，请重新登录', 'warning');
    }
    refreshAuthStatus().catch(() => {});
  }

  function openModal({ title, bodyNodes, footerNodes }) {
    $('modal-title').textContent = title || '';
    const body = $('modal-body');
    const footer = $('modal-footer');
    body.replaceChildren();
    footer.replaceChildren();
    for (const node of bodyNodes || []) {
      appendChildSafe(body, node);
    }
    for (const node of footerNodes || []) {
      appendChildSafe(footer, node);
    }
    $('modal-backdrop').classList.remove('hidden');
  }

  function closeModal() {
    $('modal-backdrop').classList.add('hidden');
    $('modal-dialog').classList.remove('modal-wide');
    $('modal-body').replaceChildren();
    $('modal-footer').replaceChildren();
  }

  function openConfirmModal({ title, message, confirmLabel = '确认执行', danger = false, onConfirm }) {
    const cancelBtn = el('button', { type: 'button', className: 'btn btn-ghost', text: '取消', onClick: closeModal });
    const confirmBtn = el('button', {
      type: 'button',
      className: danger ? 'btn btn-danger' : 'btn btn-primary',
      text: confirmLabel,
      onClick: async () => {
        confirmBtn.disabled = true;
        try {
          await onConfirm();
          closeModal();
        } catch (err) {
          showToast(err.message || '操作失败', 'error');
        } finally {
          confirmBtn.disabled = false;
        }
      },
    });
    openModal({
      title,
      bodyNodes: [el('p', { className: 'alert-body', text: message })],
      footerNodes: [cancelBtn, confirmBtn],
    });
  }

  function openTypedConfirmModal({ title, warningText, expectedValue, inputLabel, confirmLabel, onConfirm }) {
    const input = el('input', {
      type: 'text',
      className: 'input mono',
      placeholder: expectedValue,
      autocomplete: 'off',
    });
    const confirmBtn = el('button', {
      type: 'button',
      className: 'btn btn-danger',
      text: confirmLabel || '确认删除',
      disabled: true,
    });
    const cancelBtn = el('button', { type: 'button', className: 'btn btn-ghost', text: '取消', onClick: closeModal });

    input.addEventListener('input', () => {
      confirmBtn.disabled = input.value.trim() !== expectedValue;
    });

    confirmBtn.addEventListener('click', async () => {
      if (input.value.trim() !== expectedValue) {
        return;
      }
      confirmBtn.disabled = true;
      try {
        await onConfirm(input.value.trim());
        closeModal();
      } catch (err) {
        showToast(err.message || '操作失败', 'error');
        confirmBtn.disabled = false;
      }
    });

    openModal({
      title,
      bodyNodes: [
        el('div', { className: 'alert alert-danger', text: warningText }),
        el(
          'div',
          { className: 'field-group' },
          el('label', { className: 'field-label', text: `${inputLabel}（请准确输入：${expectedValue}）` }),
          input
        ),
      ],
      footerNodes: [cancelBtn, confirmBtn],
    });
    input.focus();
  }

  function renderPagination(container, page, pageSize, total, onPageChange) {
    const totalPages = Math.max(1, Math.ceil((total || 0) / pageSize));
    const prevBtn = el('button', {
      type: 'button',
      className: 'btn btn-secondary btn-xs',
      text: '上一页',
      disabled: page <= 1,
      onClick: () => onPageChange(page - 1),
    });
    const nextBtn = el('button', {
      type: 'button',
      className: 'btn btn-secondary btn-xs',
      text: '下一页',
      disabled: page >= totalPages,
      onClick: () => onPageChange(page + 1),
    });

    container.replaceChildren(
      el('span', { className: 'mono', text: `共 ${formatNumber(total || 0)} 条 · 第 ${page} / ${totalPages} 页` }),
      el('div', { className: 'pagination-controls' }, prevBtn, nextBtn)
    );
  }

  function renderEmptyRow(tbody, colSpan, message) {
    tbody.replaceChildren(
      el('tr', null, el('td', { className: 'empty-cell', colSpan, text: message || '暂无数据' }))
    );
  }

  function createCatalogPicker({ onSelect }) {
    let selectedKey = '';
    let searchTimer = null;

    const categorySel = el(
      'select',
      { className: 'select' },
      el('option', { value: 'all', text: '全部分类' }),
      el('option', { value: 'equip', text: '装备' }),
      el('option', { value: 'consumable', text: '消耗品' }),
      el('option', { value: 'material', text: '材料' })
    );
    const keywordInput = el('input', {
      type: 'text',
      className: 'input',
      placeholder: '按物品名称或模板 ID 搜索目录...',
    });
    const searchBtn = el('button', { type: 'button', className: 'btn btn-secondary btn-sm', text: '搜索' });
    const listBox = el('div', { className: 'catalog-list' });

    async function loadCatalog() {
      listBox.replaceChildren(el('div', { className: 'catalog-empty', text: '正在检索游戏配置目录...' }));
      try {
        const params = new URLSearchParams({
          category: categorySel.value,
          keyword: keywordInput.value.trim(),
          limit: '50',
        });
        const res = await apiFetch(`/api/catalog/items?${params.toString()}`);
        const items = (res && res.items) || [];
        if (items.length === 0) {
          listBox.replaceChildren(el('div', { className: 'catalog-empty', text: '未匹配到符合条件的配置物品' }));
          return;
        }
        const nodes = items.map((item) => {
          const itemKey = `${item.category}:${item.template_id}`;
          const btn = el(
            'button',
            {
              type: 'button',
              className: `catalog-option${selectedKey === itemKey ? ' is-selected' : ''}`,
              onClick: () => {
                selectedKey = itemKey;
                for (const child of listBox.children) {
                  child.classList.remove('is-selected');
                }
                btn.classList.add('is-selected');
                onSelect(item);
              },
            },
            el(
              'div',
              { className: 'catalog-option-main' },
              el(
                'div',
                { className: 'catalog-option-title' },
                categoryBadge(item.category),
                el('span', { text: item.name }),
                el('span', { className: 'mono text-muted', text: `#${item.template_id}` })
              ),
              el('div', { className: 'catalog-option-detail', text: item.detail || '无补充说明' })
            ),
            el('span', { className: 'mono text-muted', text: `叠加上限 ${item.max_stack || 1}` })
          );
          return btn;
        });
        listBox.replaceChildren(...nodes);
      } catch (err) {
        listBox.replaceChildren(el('div', { className: 'catalog-empty text-danger', text: err.message || '目录加载失败' }));
      }
    }

    function scheduleSearch() {
      if (searchTimer) {
        clearTimeout(searchTimer);
      }
      searchTimer = setTimeout(loadCatalog, 240);
    }

    categorySel.addEventListener('change', loadCatalog);
    keywordInput.addEventListener('input', scheduleSearch);
    searchBtn.addEventListener('click', loadCatalog);

    const root = el(
      'div',
      { className: 'catalog-picker' },
      el('div', { className: 'catalog-search-row' }, categorySel, keywordInput, searchBtn),
      listBox
    );

    return {
      root,
      reload: loadCatalog,
      clearSelection() {
        selectedKey = '';
        for (const child of listBox.children) {
          child.classList.remove('is-selected');
        }
      },
    };
  }

  async function refreshAuthStatus() {
    const status = await apiFetch('/api/auth/status', { suppressUnauthorized: true });
    state.authStatus = status || { initialized: false, access_key_required: false, path_prefix: '' };
    applyLoginScreenState();
  }

  function applyLoginScreenState() {
    const initWarn = $('init-warning');
    const accessGroup = $('login-access-key-group');
    const submitBtn = $('login-submit-btn');

    if (state.authStatus.initialized === false) {
      initWarn.classList.remove('hidden');
      submitBtn.disabled = true;
    } else {
      initWarn.classList.add('hidden');
      submitBtn.disabled = false;
    }

    if (state.authStatus.access_key_required) {
      accessGroup.classList.remove('hidden');
    } else {
      accessGroup.classList.add('hidden');
      $('login-access-key').value = '';
    }
  }

  function enterLoginScreen() {
    $('boot-screen').classList.add('hidden');
    $('app-shell').classList.add('hidden');
    $('login-screen').classList.remove('hidden');
    applyLoginScreenState();
  }

  function enterAppShell() {
    $('boot-screen').classList.add('hidden');
    $('login-screen').classList.add('hidden');
    $('app-shell').classList.remove('hidden');
    updateAdminIdentityUI();
    applyRoleVisibility();
    const initialView = resolveViewFromHash();
    switchView(initialView, { updateHash: true });
  }

  function updateAdminIdentityUI() {
    const admin = state.admin;
    if (!admin) {
      return;
    }
    $('admin-username-label').textContent = admin.username || '-';
    const roleEl = $('admin-role-badge');
    const rm = ROLE_META[admin.role] || { label: admin.role || '-', cls: 'badge-neutral' };
    roleEl.className = `badge ${rm.cls}`;
    roleEl.textContent = rm.label;
    $('admin-meta-label').textContent = `TOTP: ${admin.totp_enabled ? '已启用' : '未启用'} · IP: ${admin.last_login_ip || '-'}`;
    $('session-expiry-badge').textContent = `会话截止: ${formatTime(state.expiresAt)}`;

    if (admin.role === 'readonly') {
      $('readonly-indicator').classList.remove('hidden');
    } else {
      $('readonly-indicator').classList.add('hidden');
    }
  }

  function applyRoleVisibility() {
    const createAccBtn = $('btn-create-account');
    if (canOperate()) {
      createAccBtn.classList.remove('hidden');
    } else {
      createAccBtn.classList.add('hidden');
    }

    const gmForm = $('gm-mail-form');
    const gmNote = $('gm-mail-readonly-note');
    if (canOperate()) {
      gmForm.classList.remove('hidden');
      gmNote.classList.add('hidden');
    } else {
      gmForm.classList.add('hidden');
      gmNote.classList.remove('hidden');
    }

    const backupBtn = $('btn-trigger-backup');
    if (isSuperAdmin()) {
      backupBtn.classList.remove('hidden');
      backupBtn.disabled = !state.backupEnabled;
      backupBtn.title = state.backupEnabled ? '使用 VACUUM INTO 创建一致性数据库备份' : '服务端未配置 TW_ADMIN_BACKUP_DIR，Web 备份已禁用';
    } else {
      backupBtn.classList.add('hidden');
    }
  }

  function resolveViewFromHash() {
    const hash = (window.location.hash || '').replace(/^#/, '').trim();
    if (VIEW_META[hash]) {
      return hash;
    }
    return 'dashboard';
  }

  function closeMobileSidebar() {
    $('sidebar').classList.remove('is-open');
    $('sidebar-backdrop').classList.add('hidden');
  }

  function switchView(viewName, options = {}) {
    if (!VIEW_META[viewName]) {
      viewName = 'dashboard';
    }
    state.activeView = viewName;

    if (options.updateHash) {
      const targetHash = `#${viewName}`;
      if (window.location.hash !== targetHash) {
        window.history.replaceState(null, '', targetHash);
      }
    }

    const meta = VIEW_META[viewName];
    $('view-title').textContent = meta.title;
    $('view-subtitle').textContent = meta.subtitle;

    for (const btn of $('sidebar-nav').querySelectorAll('.nav-item')) {
      btn.classList.toggle('is-active', btn.dataset.view === viewName);
    }
    for (const sec of document.querySelectorAll('.view-section')) {
      sec.classList.toggle('hidden', sec.id !== `view-${viewName}`);
    }

    closeMobileSidebar();
    loadActiveView();
  }

  function loadActiveView() {
    switch (state.activeView) {
      case 'dashboard':
        loadDashboard();
        break;
      case 'accounts':
        loadAccounts();
        break;
      case 'characters':
        loadCharacters();
        break;
      case 'mails':
        loadMails();
        if (mailCatalogPicker && canOperate()) {
          mailCatalogPicker.reload();
        }
        break;
      case 'transfers':
        loadTransfers();
        break;
      case 'audit':
        loadAuditLogs();
        break;
      default:
        break;
    }
  }

  async function boot() {
    bindGlobalEvents();
    initMailCatalogWidget();
    try {
      await refreshAuthStatus();
      if (state.authStatus.initialized === false) {
        enterLoginScreen();
        return;
      }
      const me = await apiFetch('/api/auth/me', { suppressUnauthorized: true });
      if (me && me.admin) {
        state.admin = me.admin;
        state.csrfToken = me.csrf_token || '';
        state.expiresAt = me.expires_at || null;
        state.backupEnabled = Boolean(me.backup_enabled);
        enterAppShell();
      } else {
        enterLoginScreen();
      }
    } catch (_) {
      enterLoginScreen();
    }
  }

  async function handleLoginSubmit(evt) {
    evt.preventDefault();
    if (state.authStatus.initialized === false) {
      return;
    }
    const errBox = $('login-error');
    errBox.classList.add('hidden');
    errBox.textContent = '';

    const username = $('login-username').value.trim();
    const password = $('login-password').value;
    const totpCode = $('login-totp').value.trim();
    const accessKey = $('login-access-key').value;

    if (!username || !password) {
      errBox.textContent = '请填写管理员用户名和登录密码';
      errBox.classList.remove('hidden');
      return;
    }

    const submitBtn = $('login-submit-btn');
    submitBtn.disabled = true;
    try {
      const loginRes = await apiFetch('/api/auth/login', {
        method: 'POST',
        suppressUnauthorized: true,
        body: {
          username,
          password,
          totp_code: totpCode,
          access_key: accessKey,
        },
      });
      state.admin = loginRes.admin;
      state.csrfToken = loginRes.csrf_token || '';
      state.expiresAt = loginRes.expires_at || null;

      try {
        const me = await apiFetch('/api/auth/me');
        if (me && me.admin) {
          state.admin = me.admin;
          state.csrfToken = me.csrf_token || state.csrfToken;
          state.expiresAt = me.expires_at || state.expiresAt;
          state.backupEnabled = Boolean(me.backup_enabled);
        }
      } catch (_) {
      }

      $('login-password').value = '';
      $('login-totp').value = '';
      $('login-access-key').value = '';

      showToast(`欢迎回来，${state.admin.username}`, 'success');
      enterAppShell();
    } catch (err) {
      errBox.textContent = err.message || '登录失败，请核对账号、密码与验证码';
      errBox.classList.remove('hidden');
    } finally {
      submitBtn.disabled = state.authStatus.initialized === false;
    }
  }

  async function handleLogout() {
    try {
      await apiFetch('/api/auth/logout', { method: 'POST', body: {} });
    } catch (_) {
    }
    clearSessionMemory();
    closeModal();
    closeCharacterDrawer();
    enterLoginScreen();
    showToast('已退出登录', 'info');
    refreshAuthStatus().catch(() => {});
  }

  function openChangePasswordModal() {
    const curInput = el('input', { type: 'password', className: 'input', autocomplete: 'current-password', placeholder: '请输入当前密码' });
    const newInput = el('input', { type: 'password', className: 'input', autocomplete: 'new-password', placeholder: '至少 12 位，含大小写/数字/符号至少 3 类' });
    const confirmInput = el('input', { type: 'password', className: 'input', autocomplete: 'new-password', placeholder: '请再次输入新密码' });

    const cancelBtn = el('button', { type: 'button', className: 'btn btn-ghost', text: '取消', onClick: closeModal });
    const saveBtn = el('button', {
      type: 'button',
      className: 'btn btn-primary',
      text: '确认修改',
      onClick: async () => {
        const cur = curInput.value;
        const next = newInput.value;
        const again = confirmInput.value;
        if (!cur || !next) {
          showToast('请完整填写当前密码与新密码', 'warning');
          return;
        }
        if (next !== again) {
          showToast('两次输入的新密码不一致', 'warning');
          return;
        }
        saveBtn.disabled = true;
        try {
          await apiFetch('/api/auth/change-password', {
            method: 'POST',
            body: { current_password: cur, new_password: next },
          });
          showToast('管理员密码已更新', 'success');
          closeModal();
        } catch (err) {
          showToast(err.message || '密码修改失败', 'error');
        } finally {
          saveBtn.disabled = false;
        }
      },
    });

    openModal({
      title: '修改当前管理员密码',
      bodyNodes: [
        el('div', { className: 'alert alert-info', text: '密码策略要求不少于 12 位，且包含大写字母、小写字母、数字与特殊符号中的至少 3 类。' }),
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '当前密码' }), curInput),
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '新密码' }), newInput),
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '确认新密码' }), confirmInput),
      ],
      footerNodes: [cancelBtn, saveBtn],
    });
    curInput.focus();
  }

  function renderChainBanner(bannerEl, isValid, errorMsg) {
    bannerEl.classList.remove('hidden', 'banner-success', 'banner-danger');
    if (isValid) {
      bannerEl.classList.add('banner-success');
      bannerEl.replaceChildren(
        el('span', { text: '审计哈希链正常' }),
        el('span', { className: 'badge badge-success', text: 'CHAIN VALID' })
      );
    } else {
      bannerEl.classList.add('banner-danger');
      bannerEl.replaceChildren(
        el('span', { text: `审计哈希链校验异常：${errorMsg || '检测到记录断链或篡改，请立即排查 admin.db！'}` }),
        el('span', { className: 'badge badge-danger', text: 'CHAIN BROKEN' })
      );
    }
  }

  async function loadDashboard() {
    try {
      const data = await apiFetch('/api/dashboard');
      const stats = data.stats || {};
      const security = data.security || {};
      const recent = data.recent_audits || [];

      if (security.backup_enabled !== undefined) {
        state.backupEnabled = Boolean(security.backup_enabled);
        applyRoleVisibility();
      }

      renderChainBanner($('dashboard-chain-banner'), Boolean(data.audit_chain_valid), data.audit_chain_error);

      const cards = [
        createStatCard(
          '游戏账号总数',
          formatNumber(stats.accounts_total),
          [
            `正常 ${formatNumber(stats.accounts_normal)}`,
            `禁言 ${formatNumber(stats.accounts_muted)}`,
            `封禁 ${formatNumber(stats.accounts_banned)}`,
          ],
          el('span', { className: 'badge badge-info', text: 'ACCOUNTS' })
        ),
        createStatCard(
          '游戏角色总数',
          formatNumber(stats.characters_total),
          [
            `冻结 ${formatNumber(stats.characters_frozen)}`,
            `在售 ${formatNumber(stats.characters_onsale)}`,
          ],
          el('span', { className: 'badge badge-gold', text: 'CHARACTERS' })
        ),
        createStatCard(
          '游戏内邮件',
          formatNumber(stats.mails_total),
          [
            `未读 ${formatNumber(stats.mails_unread)}`,
            `未领附件 ${formatNumber(stats.mails_unclaimed)}`,
          ],
          el('span', { className: 'badge badge-warning', text: 'MAILS' })
        ),
        createStatCard(
          '跨账号转移流水',
          formatNumber(stats.transfers_total),
          ['包含历史所有角色转号记录'],
          el('span', { className: 'badge badge-neutral', text: 'TRANSFERS' })
        ),
        createStatCard(
          '游戏数据库体积',
          formatBytes(stats.db_size_bytes),
          [`日志模式: ${String(stats.journal_mode || 'unknown').toUpperCase()}`],
          el('span', {
            className: String(stats.journal_mode || '').toLowerCase() === 'wal' ? 'badge badge-success' : 'badge badge-warning',
            text: String(stats.journal_mode || '-').toUpperCase(),
          })
        ),
        createStatCard(
          '审计链完整性',
          data.audit_chain_valid ? '完整' : '异常',
          [data.audit_chain_valid ? 'SHA-256 链式校验正常' : (data.audit_chain_error || '存在校验失败记录')],
          el('span', {
            className: data.audit_chain_valid ? 'badge badge-success' : 'badge badge-danger',
            text: data.audit_chain_valid ? '已验证' : '告警',
          })
        ),
      ];
      $('dashboard-stats-grid').replaceChildren(...cards);

      const kvPairs = [
        ['监听地址', security.listen_addr || '-'],
        ['允许远程绑定', security.allow_remote ? '已显式开启' : '仅本机回环 (安全)'],
        ['会话 IP 绑定', security.bind_ip ? '已启用' : '未启用'],
        ['前置密钥门禁', security.access_key_enabled ? '已启用' : '未启用'],
        ['IP 白名单条目', `${formatNumber(security.ip_allowlist_count || 0)} 条`],
        ['Web 备份目录', security.backup_enabled ? '已配置可用' : '未配置（已禁用）'],
      ];
      $('dashboard-security-body').replaceChildren(
        ...kvPairs.map(([label, val]) =>
          el('div', { className: 'kv-item' }, el('div', { className: 'kv-label', text: label }), el('div', { className: 'kv-value mono', text: val }))
        )
      );

      const tbody = $('dashboard-recent-audits');
      if (recent.length === 0) {
        renderEmptyRow(tbody, 5, '暂无审计操作记录');
      } else {
        tbody.replaceChildren(
          ...recent.map((row) =>
            el(
              'tr',
              null,
              el('td', { className: 'mono', text: formatTime(row.created_at) }),
              el('td', { className: 'mono', text: row.admin_username || '-' }),
              el('td', null, el('span', { className: 'badge badge-neutral mono', text: row.action || '-' })),
              el('td', { className: 'mono', text: row.target_type ? `${row.target_type}:${row.target_id || '-'}` : '-' }),
              el('td', { className: 'mono text-muted', text: row.client_ip || '-' })
            )
          )
        );
      }
    } catch (err) {
      showToast(err.message || '加载概览数据失败', 'error');
    }
  }

  function createStatCard(label, value, breakdowns, badgeNode) {
    return el(
      'div',
      { className: 'stat-card' },
      el('div', { className: 'stat-card-top' }, el('span', { className: 'stat-label', text: label }), badgeNode),
      el('div', { className: 'stat-value mono', text: value }),
      el('div', { className: 'stat-breakdown' }, ...breakdowns.map((item) => el('span', { text: item })))
    );
  }

  function handleTriggerBackup() {
    if (!isSuperAdmin() || !state.backupEnabled) {
      return;
    }
    openConfirmModal({
      title: '执行游戏数据库安全备份',
      message: '将通过 SQLite VACUUM INTO 在服务端配置的安全目录中生成一致性快照文件，确认立即执行？',
      confirmLabel: '开始备份',
      onConfirm: async () => {
        const res = await apiFetch('/api/system/backup', { method: 'POST', body: {} });
        const box = $('dashboard-backup-result');
        box.classList.remove('hidden');
        box.replaceChildren(
          el('div', { text: `备份成功：${res.filename}` }),
          el('div', { className: 'mono', text: `大小 ${formatBytes(res.size_bytes)} · 时间 ${formatTime(res.created_at)}` })
        );
        showToast(`安全备份已生成：${res.filename}`, 'success');
        loadDashboard();
      },
    });
  }

  async function loadAccounts() {
    const tbody = $('accounts-table-body');
    const keyword = $('accounts-keyword').value.trim();
    const status = $('accounts-status').value;
    const params = new URLSearchParams({
      page: String(state.accounts.page),
      page_size: String(state.accounts.pageSize),
    });
    if (keyword) {
      params.set('keyword', keyword);
    }
    if (status !== '') {
      params.set('status', status);
    }

    try {
      const res = await apiFetch(`/api/accounts?${params.toString()}`);
      const items = res.items || [];
      state.accounts.total = res.total || 0;

      if (items.length === 0) {
        renderEmptyRow(tbody, 9, '未查询到符合条件的游戏账号');
      } else {
        const rows = [];
        for (const acc of items) {
          const isExpanded = state.accounts.expandedIds.has(acc.account_id);
          const actionBtns = [
            el('button', {
              type: 'button',
              className: 'btn btn-ghost btn-xs',
              text: isExpanded ? '收起角色' : '角色槽位',
              onClick: () => toggleAccountExpand(acc.account_id),
            }),
          ];

          if (canOperate()) {
            actionBtns.push(
              el('button', {
                type: 'button',
                className: 'btn btn-secondary btn-xs',
                text: '编辑',
                onClick: () => openEditAccountModal(acc),
              }),
              el('button', {
                type: 'button',
                className: 'btn btn-secondary btn-xs',
                text: '重置密码',
                onClick: () => openResetAccountPwdModal(acc),
              }),
              el('button', {
                type: 'button',
                className: 'btn btn-secondary btn-xs',
                text: '二级密码',
                onClick: () => openSecurityPwdModal(acc),
              })
            );
          }

          if (isSuperAdmin()) {
            actionBtns.push(
              el('button', {
                type: 'button',
                className: 'btn btn-ghost-danger btn-xs',
                text: '删除',
                onClick: () => openDeleteAccountModal(acc),
              })
            );
          }

          rows.push(
            el(
              'tr',
              null,
              el('td', { className: 'mono', text: acc.account_id }),
              el('td', { className: 'mono', text: acc.username }),
              el('td', null, el('span', { className: 'badge badge-gold mono', text: `VIP ${acc.vip_level || 0}` })),
              el('td', null, statusBadge(ACCOUNT_STATUS, acc.status)),
              el(
                'td',
                null,
                el('span', {
                  className: acc.has_security_password ? 'badge badge-info' : 'badge badge-neutral',
                  text: acc.has_security_password ? '已设置' : '未设置',
                })
              ),
              el('td', { className: 'mono', text: `${acc.char_count || 0} / 3` }),
              el('td', { className: 'mono text-muted', text: formatTime(acc.created_at) }),
              el('td', { className: 'mono text-muted', text: formatTime(acc.last_login_at) }),
              el('td', { className: 'col-actions' }, el('div', { className: 'action-group' }, ...actionBtns))
            )
          );

          if (isExpanded) {
            const slotContainer = el('td', { colSpan: 9 }, el('span', { className: 'text-muted', text: '正在加载角色槽位...' }));
            rows.push(el('tr', { className: 'expand-row' }, slotContainer));
            loadAccountSlotsInto(acc.account_id, slotContainer);
          }
        }
        tbody.replaceChildren(...rows);
      }

      renderPagination($('accounts-pagination'), state.accounts.page, state.accounts.pageSize, state.accounts.total, (p) => {
        state.accounts.page = p;
        loadAccounts();
      });
    } catch (err) {
      showToast(err.message || '账号列表加载失败', 'error');
    }
  }

  function toggleAccountExpand(accountId) {
    if (state.accounts.expandedIds.has(accountId)) {
      state.accounts.expandedIds.delete(accountId);
    } else {
      state.accounts.expandedIds.add(accountId);
    }
    loadAccounts();
  }

  async function loadAccountSlotsInto(accountId, containerTd) {
    try {
      const detail = await apiFetch(`/api/accounts/${accountId}`);
      const chars = (detail && detail.characters) || [];
      const bySlot = new Map();
      for (const ch of chars) {
        bySlot.set(Number(ch.slot_index), ch);
      }

      const cards = [0, 1, 2].map((slot) => {
        const ch = bySlot.get(slot);
        if (!ch) {
          return el(
            'div',
            { className: 'slot-card slot-card-empty' },
            el('div', { className: 'mono', text: `槽位 ${slot} · 空闲` })
          );
        }
        return el(
          'div',
          { className: 'slot-card' },
          el(
            'div',
            { className: 'slot-card-head' },
            el('strong', { text: ch.name }),
            statusBadge(CHAR_STATUS, ch.status)
          ),
          el(
            'div',
            { className: 'slot-card-meta mono' },
            el('span', { text: `槽位 ${slot}` }),
            el('span', { text: `ID #${ch.char_id}` }),
            el('span', { text: `Lv.${ch.level} (${ch.reincarnation || 0}转)` }),
            el('span', { text: sectRaceLabel(ch.sect_code, ch.race_code, ch.gender) }),
            el('span', { text: `地图 ${ch.map_id}` })
          ),
          el(
            'div',
            null,
            el('button', {
              type: 'button',
              className: 'btn btn-secondary btn-xs',
              text: '维护此角色',
              onClick: () => openCharacterDrawer(ch.char_id),
            })
          )
        );
      });

      containerTd.replaceChildren(el('div', { className: 'slot-cards' }, ...cards));
    } catch (err) {
      containerTd.replaceChildren(el('span', { className: 'text-danger', text: err.message || '加载槽位失败' }));
    }
  }

  function openCreateAccountModal() {
    const userInput = el('input', { type: 'text', className: 'input', placeholder: '请输入游戏登录用户名' });
    const pwdInput = el('input', { type: 'password', className: 'input', placeholder: '请输入初始登录密码' });
    const vipInput = el('input', { type: 'number', className: 'input mono', min: '0', max: '20', value: '0' });
    const statusSel = el(
      'select',
      { className: 'select' },
      el('option', { value: '0', text: '正常 (0)' }),
      el('option', { value: '1', text: '禁言 (1)' }),
      el('option', { value: '2', text: '封禁 (2)' })
    );

    const cancelBtn = el('button', { type: 'button', className: 'btn btn-ghost', text: '取消', onClick: closeModal });
    const saveBtn = el('button', {
      type: 'button',
      className: 'btn btn-primary',
      text: '创建账号',
      onClick: async () => {
        const username = userInput.value.trim();
        const password = pwdInput.value;
        const vip = parseOptionalInt(vipInput.value);
        const status = Number(statusSel.value);
        if (!username || !password) {
          showToast('用户名和初始密码不能为空', 'warning');
          return;
        }
        if (Number.isNaN(vip) || vip < 0) {
          showToast('VIP 等级必须为非负整数', 'warning');
          return;
        }
        saveBtn.disabled = true;
        try {
          await apiFetch('/api/accounts', {
            method: 'POST',
            body: { username, password, vip_level: vip || 0, status },
          });
          showToast(`游戏账号 ${username} 已创建`, 'success');
          closeModal();
          loadAccounts();
        } catch (err) {
          showToast(err.message || '创建账号失败', 'error');
        } finally {
          saveBtn.disabled = false;
        }
      },
    });

    openModal({
      title: '新建游戏账号',
      bodyNodes: [
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '用户名' }), userInput),
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '初始密码' }), pwdInput),
        el(
          'div',
          { className: 'form-row-2' },
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: 'VIP 等级' }), vipInput),
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '初始状态' }), statusSel)
        ),
      ],
      footerNodes: [cancelBtn, saveBtn],
    });
    userInput.focus();
  }

  function openEditAccountModal(acc) {
    const vipInput = el('input', { type: 'number', className: 'input mono', min: '0', max: '20', value: String(acc.vip_level || 0) });
    const statusSel = el(
      'select',
      { className: 'select' },
      el('option', { value: '0', text: '正常 (0)', selected: acc.status === 0 }),
      el('option', { value: '1', text: '禁言 (1)', selected: acc.status === 1 }),
      el('option', { value: '2', text: '封禁 (2)', selected: acc.status === 2 })
    );

    const cancelBtn = el('button', { type: 'button', className: 'btn btn-ghost', text: '取消', onClick: closeModal });
    const saveBtn = el('button', {
      type: 'button',
      className: 'btn btn-primary',
      text: '保存变更',
      onClick: async () => {
        const vip = parseOptionalInt(vipInput.value);
        if (Number.isNaN(vip) || vip < 0) {
          showToast('VIP 等级必须为非负整数', 'warning');
          return;
        }
        saveBtn.disabled = true;
        try {
          await apiFetch(`/api/accounts/${acc.account_id}`, {
            method: 'PATCH',
            body: { vip_level: vip || 0, status: Number(statusSel.value) },
          });
          showToast(`账号 ${acc.username} 已更新`, 'success');
          closeModal();
          loadAccounts();
        } catch (err) {
          showToast(err.message || '更新账号失败', 'error');
        } finally {
          saveBtn.disabled = false;
        }
      },
    });

    openModal({
      title: `编辑账号：${acc.username} (#${acc.account_id})`,
      bodyNodes: [
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: 'VIP 等级' }), vipInput),
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '账号状态' }), statusSel),
      ],
      footerNodes: [cancelBtn, saveBtn],
    });
  }

  function openResetAccountPwdModal(acc) {
    const pwdInput = el('input', { type: 'password', className: 'input', placeholder: '请输入新的玩家登录密码' });
    const cancelBtn = el('button', { type: 'button', className: 'btn btn-ghost', text: '取消', onClick: closeModal });
    const saveBtn = el('button', {
      type: 'button',
      className: 'btn btn-primary',
      text: '确认重置',
      onClick: async () => {
        const newPwd = pwdInput.value;
        if (!newPwd) {
          showToast('请输入新密码', 'warning');
          return;
        }
        saveBtn.disabled = true;
        try {
          await apiFetch(`/api/accounts/${acc.account_id}/reset-password`, {
            method: 'POST',
            body: { new_password: newPwd },
          });
          showToast(`账号 ${acc.username} 登录密码已重置`, 'success');
          closeModal();
        } catch (err) {
          showToast(err.message || '密码重置失败', 'error');
        } finally {
          saveBtn.disabled = false;
        }
      },
    });

    openModal({
      title: `重置登录密码：${acc.username}`,
      bodyNodes: [
        el('div', { className: 'alert alert-warning', text: '重置后将生成全新随机盐并覆盖原有密码哈希，请及时告知账号持有人。' }),
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '新登录密码' }), pwdInput),
      ],
      footerNodes: [cancelBtn, saveBtn],
    });
    pwdInput.focus();
  }

  function openSecurityPwdModal(acc) {
    const secInput = el('input', { type: 'password', className: 'input', placeholder: '输入新二级安全密码（或点击右侧清除）' });
    const cancelBtn = el('button', { type: 'button', className: 'btn btn-ghost', text: '取消', onClick: closeModal });
    const clearBtn = el('button', {
      type: 'button',
      className: 'btn btn-ghost-danger',
      text: '清除二级密码',
      disabled: !acc.has_security_password,
      onClick: async () => {
        clearBtn.disabled = true;
        try {
          await apiFetch(`/api/accounts/${acc.account_id}/security-password`, {
            method: 'POST',
            body: { security_password: '' },
          });
          showToast(`已清除账号 ${acc.username} 的二级安全密码`, 'success');
          closeModal();
          loadAccounts();
        } catch (err) {
          showToast(err.message || '清除二级密码失败', 'error');
          clearBtn.disabled = false;
        }
      },
    });
    const saveBtn = el('button', {
      type: 'button',
      className: 'btn btn-primary',
      text: '设置二级密码',
      onClick: async () => {
        const val = secInput.value.trim();
        if (!val) {
          showToast('请输入要设置的二级安全密码，或直接点击“清除二级密码”', 'warning');
          return;
        }
        saveBtn.disabled = true;
        try {
          await apiFetch(`/api/accounts/${acc.account_id}/security-password`, {
            method: 'POST',
            body: { security_password: val },
          });
          showToast(`账号 ${acc.username} 二级安全密码已更新`, 'success');
          closeModal();
          loadAccounts();
        } catch (err) {
          showToast(err.message || '设置二级密码失败', 'error');
        } finally {
          saveBtn.disabled = false;
        }
      },
    });

    openModal({
      title: `二级安全密码：${acc.username}`,
      bodyNodes: [
        el('p', {
          className: 'alert-body text-secondary',
          text: `当前状态：${acc.has_security_password ? '已设置（出于安全考虑不回显明文）' : '未设置'}。二级安全密码用于装备销毁、角色交易确认等敏感场景。`,
        }),
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '新二级安全密码' }), secInput),
      ],
      footerNodes: [cancelBtn, clearBtn, saveBtn],
    });
    secInput.focus();
  }

  function openDeleteAccountModal(acc) {
    openTypedConfirmModal({
      title: `永久删除账号：${acc.username}`,
      warningText: `此操作将级联删除账号 #${acc.account_id} 及其名下全部角色与关联邮件，删除后无法撤销！`,
      expectedValue: acc.username,
      inputLabel: '二次确认用户名',
      confirmLabel: '永久删除账号',
      onConfirm: async (confirmUsername) => {
        await apiFetch(`/api/accounts/${acc.account_id}`, {
          method: 'DELETE',
          body: { confirm_username: confirmUsername },
        });
        state.accounts.expandedIds.delete(acc.account_id);
        showToast(`账号 ${acc.username} 已永久删除`, 'success');
        loadAccounts();
      },
    });
  }

  async function loadCharacters() {
    const tbody = $('chars-table-body');
    const params = new URLSearchParams({
      page: String(state.characters.page),
      page_size: String(state.characters.pageSize),
    });

    const keyword = $('chars-keyword').value.trim();
    const status = $('chars-status').value;
    const sect = $('chars-sect').value;
    const minLevel = $('chars-min-level').value.trim();
    const maxLevel = $('chars-max-level').value.trim();

    if (keyword) {
      params.set('keyword', keyword);
    }
    if (status !== '') {
      params.set('status', status);
    }
    if (sect !== '') {
      params.set('sect_code', sect);
    }
    if (minLevel !== '') {
      params.set('min_level', minLevel);
    }
    if (maxLevel !== '') {
      params.set('max_level', maxLevel);
    }

    try {
      const res = await apiFetch(`/api/characters?${params.toString()}`);
      const items = res.items || [];
      state.characters.total = res.total || 0;

      if (items.length === 0) {
        renderEmptyRow(tbody, 10, '未查询到符合条件的角色');
      } else {
        tbody.replaceChildren(
          ...items.map((ch) =>
            el(
              'tr',
              null,
              el('td', { className: 'mono', text: ch.char_id }),
              el('td', null, el('strong', { text: ch.name })),
              el('td', { className: 'mono', text: `${ch.username || '-'} (#${ch.account_id}) · 槽位 ${ch.slot_index}` }),
              el('td', { text: sectRaceLabel(ch.sect_code, ch.race_code, ch.gender) }),
              el('td', { className: 'mono', text: `Lv.${ch.level} · ${ch.reincarnation || 0}转` }),
              el('td', null, statusBadge(CHAR_STATUS, ch.status)),
              el(
                'td',
                { className: 'mono' },
                el('span', { className: 'text-gold', text: formatNumber(ch.silver_coins) }),
                ' / ',
                el('span', { className: 'text-secondary', text: formatNumber(ch.reserve_coins) }),
                ' / ',
                el('span', { className: 'text-accent', text: formatNumber(ch.immortal_crystals) })
              ),
              el('td', null, el('span', { className: 'badge badge-info mono', text: `Rev #${ch.revision}` })),
              el('td', { className: 'mono text-muted', text: formatTime(ch.updated_at) }),
              el(
                'td',
                { className: 'col-actions' },
                el('button', {
                  type: 'button',
                  className: 'btn btn-secondary btn-xs',
                  text: '维护详情',
                  onClick: () => openCharacterDrawer(ch.char_id),
                })
              )
            )
          )
        );
      }

      renderPagination($('chars-pagination'), state.characters.page, state.characters.pageSize, state.characters.total, (p) => {
        state.characters.page = p;
        loadCharacters();
      });
    } catch (err) {
      showToast(err.message || '角色列表加载失败', 'error');
    }
  }

  async function openCharacterDrawer(charId, preserveTab = false) {
    state.drawer.charId = charId;
    state.drawer.open = true;
    state.drawer.selectedGrantItem = null;
    if (!preserveTab) {
      state.drawer.tab = 'base';
      state.drawer.containerTab = 'bag';
    }

    $('char-drawer-backdrop').classList.remove('hidden');
    $('char-drawer').classList.remove('hidden');
    $('drawer-body').replaceChildren(el('div', { className: 'empty-cell', text: '正在加载角色完整存档...' }));
    syncDrawerTabButtons();

    await reloadCharacterDrawer();
  }

  function closeCharacterDrawer() {
    state.drawer.open = false;
    state.drawer.charId = null;
    state.drawer.data = null;
    state.drawer.selectedGrantItem = null;
    $('char-drawer-backdrop').classList.add('hidden');
    $('char-drawer').classList.add('hidden');
  }

  function syncDrawerTabButtons() {
    for (const btn of $('drawer-tabs').querySelectorAll('.tab-btn')) {
      btn.classList.toggle('is-active', btn.dataset.tab === state.drawer.tab);
    }
  }

  async function reloadCharacterDrawer() {
    if (!state.drawer.charId) {
      return;
    }
    try {
      const detail = await apiFetch(`/api/characters/${state.drawer.charId}`);
      state.drawer.data = detail;
      state.drawer.rawJsonStale = false;
      renderDrawerHeader();
      renderDrawerBody();
    } catch (err) {
      showToast(err.message || '加载角色存档失败', 'error');
      $('drawer-body').replaceChildren(el('div', { className: 'alert alert-danger', text: err.message || '无法加载角色数据' }));
    }
  }

  function renderDrawerHeader() {
    const ch = state.drawer.data && state.drawer.data.character;
    if (!ch) {
      return;
    }
    $('drawer-char-title').textContent = `${ch.name} (#${ch.char_id})`;
    $('drawer-char-rev').textContent = `Rev #${ch.revision}`;

    const st = CHAR_STATUS[ch.status] || { label: `未知(${ch.status})`, cls: 'badge-neutral' };
    const stBadge = $('drawer-char-status');
    stBadge.className = `badge ${st.cls}`;
    stBadge.textContent = st.label;

    $('drawer-char-meta').textContent =
      `账号 ${ch.username || '-'} (#${ch.account_id}) · 槽位 ${ch.slot_index} · ${sectRaceLabel(ch.sect_code, ch.race_code, ch.gender)} · 更新于 ${formatTime(ch.updated_at)}`;

    const footer = $('drawer-footer');
    if (isSuperAdmin()) {
      footer.classList.remove('hidden');
    } else {
      footer.classList.add('hidden');
    }
  }

  function renderDrawerBody() {
    const body = $('drawer-body');
    if (!state.drawer.data || !state.drawer.data.character) {
      return;
    }
    switch (state.drawer.tab) {
      case 'base':
        renderCharBaseTab(body);
        break;
      case 'inventory':
        renderCharInventoryTab(body);
        break;
      case 'transfer':
        renderCharTransferTab(body);
        break;
      case 'rawjson':
        renderCharRawJsonTab(body);
        break;
      default:
        break;
    }
  }

  function renderCharBaseTab(body) {
    const ch = state.drawer.data.character;
    const ext = state.drawer.data.extended || {};
    const editable = canOperate();

    const summaryPills = [
      `升级经验上限 ${formatNumber(ext.next_level_exp)}`,
      `宠物 ${formatNumber(ext.pet_count)}`,
      `技能 ${formatNumber(ext.skill_count)}`,
      `羽翼 ${ext.wing_name || '无'} (Lv.${ext.wing_level || 0})`,
      `武魂 ${ext.soul_name || '无'} (${ext.soul_stage || 0}阶)`,
      `体力 ${formatNumber(ext.stamina)}`,
      `活力 ${formatNumber(ext.vitality_energy)}`,
      `门贡 ${formatNumber(ext.sect_contribution)}`,
      `帮贡 ${formatNumber(ext.guild_contribution)}`,
      `人气 ${formatNumber(ext.popularity)}`,
      `侠义 ${formatNumber(ext.chivalry_points)}`,
      `竞技积分 ${formatNumber(ext.arena_points)}`,
    ];

    const inputs = {};
    function makeTextField(key, label, value, extra = {}) {
      const inp = el('input', {
        type: extra.type || 'text',
        className: `input${extra.mono ? ' mono' : ''}`,
        value: value === undefined || value === null ? '' : String(value),
        disabled: !editable,
        min: extra.min,
        max: extra.max,
      });
      inputs[key] = inp;
      return el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: label }), inp);
    }

    const statusSel = el(
      'select',
      { className: 'select', disabled: !editable },
      el('option', { value: '0', text: '正常 (0)', selected: ch.status === 0 }),
      el('option', { value: '1', text: '冻结 (1)', selected: ch.status === 1 }),
      el('option', { value: '2', text: '在售 (2)', selected: ch.status === 2 })
    );
    inputs.status = statusSel;

    const form = el(
      'form',
      { className: 'form-stack' },
      el(
        'div',
        { className: 'section-block' },
        el('h4', { className: 'section-block-title', text: '扩展快照概览（只读）' }),
        el('div', { className: 'pill-strip' }, ...summaryPills.map((t) => el('span', { className: 'info-pill mono', text: t })))
      ),
      el(
        'div',
        { className: 'section-block' },
        el('h4', { className: 'section-block-title', text: '基础档案与坐标' }),
        el(
          'div',
          { className: 'form-row-3' },
          makeTextField('name', '角色名称', ch.name),
          makeTextField('level', '等级', ch.level, { type: 'number', mono: true, min: '1', max: '127' }),
          makeTextField('reincarnation', '转生次数', ch.reincarnation, { type: 'number', mono: true, min: '0', max: '20' })
        ),
        el(
          'div',
          { className: 'form-row-3' },
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '角色状态' }), statusSel),
          makeTextField('title', '角色称号', ext.title),
          makeTextField('realm_badge', '境界徽章', ext.realm_badge)
        ),
        el(
          'div',
          { className: 'form-row-3' },
          makeTextField('map_id', '地图 ID', ch.map_id, { type: 'number', mono: true, min: '0' }),
          makeTextField('x', '坐标 X', ch.x, { type: 'number', mono: true }),
          makeTextField('y', '坐标 Y', ch.y, { type: 'number', mono: true })
        )
      ),
      el(
        'div',
        { className: 'section-block' },
        el('h4', { className: 'section-block-title', text: '生命、法力与经验' }),
        el(
          'div',
          { className: 'form-row-3' },
          makeTextField('hp', '气血 HP', ch.hp, { type: 'number', mono: true, min: '0' }),
          makeTextField('mp', '法力 MP', ch.mp, { type: 'number', mono: true, min: '0' }),
          makeTextField('sp', '怒气 SP', ch.sp, { type: 'number', mono: true, min: '0' })
        ),
        el(
          'div',
          { className: 'form-row-3' },
          makeTextField('exp', '当前经验', ext.exp, { type: 'number', mono: true, min: '0' }),
          makeTextField('cultivation', '修为', ext.cultivation, { type: 'number', mono: true, min: '0' }),
          makeTextField('aura', '灵气', ext.aura, { type: 'number', mono: true, min: '0' })
        )
      ),
      el(
        'div',
        { className: 'section-block' },
        el('h4', { className: 'section-block-title', text: '货币与积分资产' }),
        el(
          'div',
          { className: 'form-row-3' },
          makeTextField('silver_coins', '银两', ch.silver_coins, { type: 'number', mono: true, min: '0' }),
          makeTextField('reserve_coins', '储备金', ch.reserve_coins, { type: 'number', mono: true, min: '0' }),
          makeTextField('immortal_crystals', '仙晶（上限 2147483647）', ch.immortal_crystals, {
            type: 'number',
            mono: true,
            min: '0',
            max: '2147483647',
          })
        ),
        el(
          'div',
          { className: 'form-row-3' },
          makeTextField('storage_silver', '仓库银两', ext.storage_silver, { type: 'number', mono: true, min: '0' }),
          makeTextField('tong_bao', '通宝', ext.tong_bao, { type: 'number', mono: true, min: '0' }),
          makeTextField('recharge_points', '充值积分', ext.recharge_points, { type: 'number', mono: true, min: '0' })
        )
      )
    );

    if (editable) {
      const saveBtn = el('button', { type: 'submit', className: 'btn btn-primary', text: `保存基础与货币修改（基于 Rev #${ch.revision}）` });
      form.appendChild(el('div', { className: 'toolbar-actions' }, saveBtn));

      form.addEventListener('submit', async (evt) => {
        evt.preventDefault();
        const intFields = [
          ['level', ch.level],
          ['reincarnation', ch.reincarnation],
          ['status', ch.status],
          ['map_id', ch.map_id],
          ['x', ch.x],
          ['y', ch.y],
          ['hp', ch.hp],
          ['mp', ch.mp],
          ['sp', ch.sp],
          ['silver_coins', ch.silver_coins],
          ['reserve_coins', ch.reserve_coins],
          ['immortal_crystals', ch.immortal_crystals],
          ['exp', ext.exp || 0],
          ['storage_silver', ext.storage_silver || 0],
          ['tong_bao', ext.tong_bao || 0],
          ['recharge_points', ext.recharge_points || 0],
          ['cultivation', ext.cultivation || 0],
          ['aura', ext.aura || 0],
        ];
        const strFields = [
          ['name', ch.name || ''],
          ['title', ext.title || ''],
          ['realm_badge', ext.realm_badge || ''],
        ];

        const nonNegativeKeys = new Set([
          'reincarnation',
          'status',
          'map_id',
          'hp',
          'mp',
          'sp',
          'silver_coins',
          'reserve_coins',
          'immortal_crystals',
          'exp',
          'storage_silver',
          'tong_bao',
          'recharge_points',
          'cultivation',
          'aura',
        ]);

        const patch = { revision: ch.revision };
        let changedCount = 0;

        for (const [key, origVal] of intFields) {
          const parsed = parseOptionalInt(inputs[key].value);
          if (parsed === null || Number.isNaN(parsed)) {
            showToast(`字段 ${key} 必须填写有效整数`, 'warning');
            return;
          }
          if (key === 'level' && (parsed < 1 || parsed > 127)) {
            showToast('角色等级必须在 1 至 127 之间', 'warning');
            return;
          }
          if (nonNegativeKeys.has(key) && parsed < 0) {
            showToast(`字段 ${key} 不能为负数`, 'warning');
            return;
          }
          if (key === 'immortal_crystals' && parsed > 2147483647) {
            showToast('仙晶数值不能超过 2147483647', 'warning');
            return;
          }
          if (parsed !== Number(origVal ?? 0)) {
            patch[key] = parsed;
            changedCount++;
          }
        }

        for (const [key, origVal] of strFields) {
          const val = inputs[key].value.trim();
          if (key === 'name' && val === '') {
            showToast('角色名称不能为空', 'warning');
            return;
          }
          if (val !== String(origVal ?? '')) {
            patch[key] = val;
            changedCount++;
          }
        }

        if (changedCount === 0) {
          showToast('未检测到字段变更', 'info');
          return;
        }

        saveBtn.disabled = true;
        try {
          const res = await apiFetch(`/api/characters/${ch.char_id}`, {
            method: 'PATCH',
            body: patch,
          });
          state.drawer.data.character = res.character || state.drawer.data.character;
          state.drawer.data.extended = res.extended || state.drawer.data.extended;
          state.drawer.rawJsonStale = true;
          showToast(`已保存 ${changedCount} 项角色变更，当前版本 Rev #${state.drawer.data.character.revision}`, 'success');
          renderDrawerHeader();
          renderDrawerBody();
          loadActiveView();
        } catch (err) {
          if (err.status === 409) {
            showToast('乐观锁冲突：角色存档已被其他进程更新，请点击右上角“重载最新存档”后再修改', 'warning', 6500);
          } else {
            showToast(err.message || '保存角色变更失败', 'error');
          }
        } finally {
          saveBtn.disabled = false;
        }
      });
    }

    body.replaceChildren(form);
  }

  const QUALITY_NAMES = {
    1: '凡品',
    2: '良品',
    3: '上品',
    4: '精品',
    5: '仙品',
  };

  const APPEND_STAT_NAMES = {
    speed: '速度',
    phys_atk: '攻击',
    mag_atk: '法攻',
    phys_def: '物防',
    mag_def: '法防',
    max_hp: '生命',
    max_mp: '法力',
    hit: '命中',
    dodge: '闪避',
  };

  const equipMetaCache = new Map();

  async function fetchEquipMeta(templateId) {
    const key = Number(templateId);
    if (equipMetaCache.has(key)) {
      return equipMetaCache.get(key);
    }
    const meta = await apiFetch(`/api/catalog/equipment/${encodeURIComponent(key)}`);
    equipMetaCache.set(key, meta);
    return meta;
  }

  function formatEquipSummary(item) {
    if (!item || (item.type !== 'equip' && !item.quality && !item.socket_count && !item.append_level)) {
      return '-';
    }
    const parts = [];
    if (item.quality) {
      parts.push(QUALITY_NAMES[item.quality] || `Q${item.quality}`);
    }
    if (item.required_level) {
      parts.push(`${item.required_level}级`);
    }
    if (item.is_wing && item.wing_layer) {
      parts.push(`${item.wing_layer}层`);
    }
    if (item.is_identified && Array.isArray(item.qualifications) && item.qualifications.length > 0) {
      const q0 = item.qualifications[0];
      parts.push(`资质:${q0.tier_name}${q0.percent}%`);
    }
    if (item.append_level > 0) {
      const aName = APPEND_STAT_NAMES[item.append_stat_key] || item.append_stat_key || '追加';
      parts.push(`${aName}+${item.append_level}`);
    }
    if (item.socket_count > 0 || item.is_wing) {
      parts.push(`孔${item.socket_count || 0}${item.inlaid_count ? `(嵌${item.inlaid_count})` : ''}`);
    }
    if (item.bonus_points) {
      const bp = item.bonus_points;
      const bList = [];
      if (bp.strength) bList.push(`力${bp.strength}`);
      if (bp.defense) bList.push(`防${bp.defense}`);
      if (bp.vitality) bList.push(`体${bp.vitality}`);
      if (bp.intellect) bList.push(`智${bp.intellect}`);
      if (bp.agility) bList.push(`敏${bp.agility}`);
      if (bList.length > 0) {
        parts.push(bList.join('/'));
      }
    }
    if (item.creator_name) {
      parts.push(`铸:${item.creator_name}`);
    }
    return parts.length > 0 ? parts.join(' · ') : '-';
  }

  function createEquipConfigEditor({ templateId, initialItem = null, includeBind = false }) {
    const root = el('div', { className: 'equip-editor' });
    let currentMeta = null;
    let currentTemplateId = Number(templateId);
    let activeControls = null;
    let loadingToken = 0;

    function captureDraft() {
      if (!activeControls) {
        const bp = (initialItem && initialItem.bonus_points) || {};
        const firstQual = initialItem && Array.isArray(initialItem.qualifications) && initialItem.qualifications.length > 0
          ? initialItem.qualifications[0]
          : null;
        return {
          quality: initialItem && initialItem.quality ? initialItem.quality : null,
          wing_layer: initialItem && initialItem.wing_layer ? initialItem.wing_layer : 1,
          is_identified: Boolean(initialItem && initialItem.is_identified),
          qual_tier: firstQual ? firstQual.tier_name : '精良',
          qual_percent: firstQual ? firstQual.percent : '',
          append_stat_key: (initialItem && initialItem.append_stat_key) || '',
          append_level: initialItem && initialItem.append_level ? initialItem.append_level : 0,
          socket_count: initialItem && initialItem.socket_count !== undefined ? initialItem.socket_count : 0,
          bonus: {
            strength: bp.strength || 0,
            defense: bp.defense || 0,
            vitality: bp.vitality || 0,
            intellect: bp.intellect || 0,
            agility: bp.agility || 0,
          },
          creator_name: (initialItem && initialItem.creator_name) || '',
          bind: Boolean(initialItem && initialItem.is_bind),
        };
      }
      return {
        quality: Number(activeControls.qualitySel.value),
        wing_layer: activeControls.wingLayerInput ? Number(activeControls.wingLayerInput.value || 1) : 0,
        is_identified: activeControls.qualEnabled ? activeControls.qualEnabled.checked : false,
        qual_tier: activeControls.qualTierSel ? activeControls.qualTierSel.value : '精良',
        qual_percent: activeControls.qualPctInput ? activeControls.qualPctInput.value : '',
        append_stat_key: activeControls.appendStatSel ? activeControls.appendStatSel.value : '',
        append_level: activeControls.appendLevelInput ? Number(activeControls.appendLevelInput.value || 0) : 0,
        socket_count: activeControls.socketInput ? Number(activeControls.socketInput.value || 0) : 0,
        bonus: {
          strength: Number(activeControls.bonusInputs.strength.value || 0),
          defense: Number(activeControls.bonusInputs.defense.value || 0),
          vitality: Number(activeControls.bonusInputs.vitality.value || 0),
          intellect: Number(activeControls.bonusInputs.intellect.value || 0),
          agility: Number(activeControls.bonusInputs.agility.value || 0),
        },
        creator_name: activeControls.creatorInput.value,
        bind: activeControls.bindCheckbox ? activeControls.bindCheckbox.checked : false,
      };
    }

    function renderMetaForm(meta, draft) {
      currentMeta = meta;
      currentTemplateId = meta.template_id;

      const summaryParts = [
        `${meta.part_name || '装备'}`,
        `Lv.${meta.required_level}`,
        `品质 1-${meta.max_quality}`,
        `追加 0-${meta.max_append_level}`,
        `开孔 0-${meta.max_sockets}`,
      ];
      if (meta.is_wing) {
        summaryParts.push(`层数 ${meta.min_wing_layer}-${meta.max_wing_layer}`);
      }
      if (meta.bonus_single_cap > 0) {
        summaryParts.push(`五维 ≤${meta.bonus_max_lines}条/单≤${meta.bonus_single_cap}/合≤${meta.bonus_total_cap}`);
      } else {
        summaryParts.push('五维不可附加');
      }

      const head = el(
        'div',
        { className: 'equip-editor-head' },
        el('span', { className: 'equip-editor-title', text: `${meta.name} (#${meta.template_id})` }),
        el('span', { className: 'equip-meta-summary', text: summaryParts.join(' · ') })
      );

      const levelSel = el('select', { className: 'select' });
      const variants = Array.isArray(meta.level_variants) ? meta.level_variants : [];
      if (variants.length > 0) {
        for (const v of variants) {
          levelSel.appendChild(
            el('option', {
              value: v.template_id,
              text: `${v.required_level}级 · ${v.name} (#${v.template_id})`,
              selected: v.template_id === meta.template_id,
            })
          );
        }
      } else {
        levelSel.appendChild(el('option', { value: meta.template_id, text: `${meta.required_level}级 · ${meta.name}`, selected: true }));
      }
      levelSel.disabled = variants.length <= 1;
      levelSel.addEventListener('change', () => {
        const nextId = Number(levelSel.value);
        if (nextId && nextId !== currentTemplateId) {
          loadTemplate(nextId, captureDraft());
        }
      });

      const defaultQ = draft.quality !== null && draft.quality !== undefined ? draft.quality : meta.default_quality;
      const qualitySel = el('select', { className: 'select' });
      for (let q = 1; q <= meta.max_quality; q++) {
        qualitySel.appendChild(
          el('option', { value: q, text: `${q} · ${QUALITY_NAMES[q] || q}`, selected: Number(defaultQ) === q })
        );
      }

      const minSock = meta.is_wing ? meta.max_sockets : (initialItem && initialItem.inlaid_count ? initialItem.inlaid_count : 0);
      const initSock = meta.is_wing ? meta.max_sockets : Math.max(minSock, Math.min(meta.max_sockets, Number(draft.socket_count || 0)));
      const socketInput = el('input', {
        type: 'number',
        className: 'input mono',
        min: String(minSock),
        max: String(meta.max_sockets),
        value: String(initSock),
        disabled: meta.is_wing,
      });

      const topRow = el(
        'div',
        { className: 'form-row-3' },
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '等级模板' }), levelSel),
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: `品质 (1-${meta.max_quality})` }), qualitySel),
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: meta.is_wing ? `开孔 (固定 ${meta.max_sockets})` : `开孔 (${minSock}-${meta.max_sockets})` }), socketInput)
      );

      let wingLayerInput = null;
      const extraRows = [];
      if (meta.is_wing) {
        wingLayerInput = el('input', {
          type: 'number',
          className: 'input mono',
          min: String(meta.min_wing_layer),
          max: String(meta.max_wing_layer),
          value: String(Math.max(meta.min_wing_layer, Math.min(meta.max_wing_layer, Number(draft.wing_layer || meta.min_wing_layer)))),
        });
        extraRows.push(
          el(
            'div',
            { className: 'form-row-2' },
            el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: `羽翼层数 (${meta.min_wing_layer}-${meta.max_wing_layer})` }), wingLayerInput),
            el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '资质说明' }), el('div', { className: 'field-hint', text: '羽翼不支持资质鉴定' }))
          )
        );
      }

      let qualEnabled = null;
      let qualTierSel = null;
      let qualPctInput = null;
      if (meta.can_appraise && Array.isArray(meta.qual_tiers) && meta.qual_tiers.length > 0) {
        qualEnabled = el('input', { type: 'checkbox', checked: Boolean(draft.is_identified) });
        qualTierSel = el('select', { className: 'select' });
        for (const t of meta.qual_tiers) {
          qualTierSel.appendChild(
            el('option', {
              value: t.name,
              text: `${t.name} (${t.min}%-${t.max}%)`,
              selected: draft.qual_tier === t.name,
            })
          );
        }
        const findTier = (name) => meta.qual_tiers.find((t) => t.name === name) || meta.qual_tiers[0];
        const initTier = findTier(qualTierSel.value);
        qualPctInput = el('input', {
          type: 'number',
          className: 'input mono',
          min: String(initTier.min),
          max: String(initTier.max),
          value: draft.qual_percent !== '' && draft.qual_percent !== undefined ? String(draft.qual_percent) : String(initTier.min),
          placeholder: `${initTier.min}-${initTier.max}`,
        });
        const syncQualDisabled = () => {
          const on = qualEnabled.checked;
          qualTierSel.disabled = !on;
          qualPctInput.disabled = !on;
        };
        qualEnabled.addEventListener('change', syncQualDisabled);
        qualTierSel.addEventListener('change', () => {
          const t = findTier(qualTierSel.value);
          qualPctInput.min = String(t.min);
          qualPctInput.max = String(t.max);
          qualPctInput.placeholder = `${t.min}-${t.max}`;
          const cur = Number(qualPctInput.value);
          if (Number.isNaN(cur) || cur < t.min || cur > t.max) {
            qualPctInput.value = String(t.max);
          }
        });
        syncQualDisabled();

        extraRows.push(
          el(
            'div',
            { className: 'form-row-3' },
            el('div', { className: 'field-group checkbox-align' }, el('label', { className: 'checkbox-label' }, qualEnabled, el('span', { text: '已鉴定资质' }))),
            el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '资质档位' }), qualTierSel),
            el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '资质百分比 (%)' }), qualPctInput)
          )
        );
      }

      let appendStatSel = null;
      let appendLevelInput = null;
      if (meta.can_append && Array.isArray(meta.append_stats) && meta.append_stats.length > 0) {
        appendStatSel = el('select', { className: 'select' }, el('option', { value: '', text: '无追加' }));
        for (const st of meta.append_stats) {
          appendStatSel.appendChild(
            el('option', {
              value: st.key,
              text: `${st.name} (+${st.value_per_level}/级)`,
              selected: draft.append_stat_key === st.key,
            })
          );
        }
        appendLevelInput = el('input', {
          type: 'number',
          className: 'input mono',
          min: '0',
          max: String(meta.max_append_level),
          value: String(Math.max(0, Math.min(meta.max_append_level, Number(draft.append_level || 0)))),
        });
        extraRows.push(
          el(
            'div',
            { className: 'form-row-2' },
            el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '追加属性' }), appendStatSel),
            el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: `追加等级 (0-${meta.max_append_level})` }), appendLevelInput)
          )
        );
      }

      const bonusFields = [
        { key: 'strength', label: '力量' },
        { key: 'defense', label: '防御' },
        { key: 'vitality', label: '体力' },
        { key: 'intellect', label: '智力' },
        { key: 'agility', label: '敏捷' },
      ];
      const bonusInputs = {};
      const bonusDisabled = meta.bonus_single_cap <= 0 || meta.bonus_total_cap <= 0;
      const bonusGrid = el(
        'div',
        { className: 'equip-bonus-grid' },
        ...bonusFields.map((bf) => {
          const inp = el('input', {
            type: 'number',
            className: 'input mono',
            min: '0',
            max: String(Math.max(0, meta.bonus_single_cap)),
            value: String(bonusDisabled ? 0 : Number((draft.bonus && draft.bonus[bf.key]) || 0)),
            disabled: bonusDisabled,
          });
          bonusInputs[bf.key] = inp;
          return el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: bf.label }), inp);
        })
      );

      const bonusLabel = bonusDisabled
        ? '附加五维 (当前等级装备不支持)'
        : `附加五维 (最多 ${meta.bonus_max_lines} 条，单项 ≤${meta.bonus_single_cap}，合计 ≤${meta.bonus_total_cap})`;
      extraRows.push(el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: bonusLabel }), bonusGrid));

      const creatorInput = el('input', {
        type: 'text',
        className: 'input',
        maxLength: '24',
        value: draft.creator_name || '',
        placeholder: '可选，最多 24 字符',
      });
      let bindCheckbox = null;
      if (includeBind) {
        bindCheckbox = el('input', { type: 'checkbox', checked: Boolean(draft.bind) });
        extraRows.push(
          el(
            'div',
            { className: 'form-row-2' },
            el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '打造者' }), creatorInput),
            el('div', { className: 'field-group checkbox-align' }, el('label', { className: 'checkbox-label' }, bindCheckbox, el('span', { text: '绑定物品' })))
          )
        );
      } else {
        extraRows.push(el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '打造者' }), creatorInput));
      }

      activeControls = {
        qualitySel,
        wingLayerInput,
        qualEnabled,
        qualTierSel,
        qualPctInput,
        appendStatSel,
        appendLevelInput,
        socketInput,
        bonusInputs,
        creatorInput,
        bindCheckbox,
      };
      root.replaceChildren(head, topRow, ...extraRows);
    }

    async function loadTemplate(targetId, draft) {
      const token = ++loadingToken;
      root.replaceChildren(el('div', { className: 'field-hint', text: `正在加载装备 #${targetId} 上限配置...` }));
      try {
        const meta = await fetchEquipMeta(targetId);
        if (token !== loadingToken) {
          return;
        }
        renderMetaForm(meta, draft);
      } catch (err) {
        if (token !== loadingToken) {
          return;
        }
        currentMeta = null;
        activeControls = null;
        root.replaceChildren(el('div', { className: 'alert alert-danger', text: err.message || '加载装备元数据失败' }));
      }
    }

    loadTemplate(currentTemplateId, captureDraft());

    return {
      root,
      getResult() {
        if (!currentMeta || !activeControls) {
          return { error: '装备属性配置尚未加载完成' };
        }
        const meta = currentMeta;
        const quality = Number(activeControls.qualitySel.value);
        if (Number.isNaN(quality) || quality < 1 || quality > meta.max_quality) {
          return { error: `品质必须在 1-${meta.max_quality} 之间` };
        }

        const socketCount = Number(activeControls.socketInput.value);
        const minSock = meta.is_wing ? meta.max_sockets : (initialItem && initialItem.inlaid_count ? initialItem.inlaid_count : 0);
        if (Number.isNaN(socketCount) || socketCount < minSock || socketCount > meta.max_sockets) {
          return { error: `开孔数必须在 ${minSock}-${meta.max_sockets} 之间` };
        }

        const spec = {
          template_id: meta.template_id,
          quality,
          socket_count: socketCount,
          creator_name: activeControls.creatorInput.value.trim(),
        };

        if (activeControls.bindCheckbox) {
          spec.bind = activeControls.bindCheckbox.checked;
        }

        if (meta.is_wing && activeControls.wingLayerInput) {
          const wl = Number(activeControls.wingLayerInput.value);
          if (Number.isNaN(wl) || wl < meta.min_wing_layer || wl > meta.max_wing_layer) {
            return { error: `羽翼层数必须在 ${meta.min_wing_layer}-${meta.max_wing_layer} 之间` };
          }
          spec.wing_layer = wl;
        }

        if (meta.can_appraise && activeControls.qualEnabled) {
          if (activeControls.qualEnabled.checked) {
            const tierName = activeControls.qualTierSel.value;
            const tier = meta.qual_tiers.find((t) => t.name === tierName);
            const pct = Number(activeControls.qualPctInput.value);
            if (!tier || Number.isNaN(pct) || pct < tier.min || pct > tier.max) {
              return { error: `资质「${tierName}」百分比必须在 ${tier ? tier.min : 5}%-${tier ? tier.max : 20}% 之间` };
            }
            spec.is_identified = true;
            spec.qual_tier = tierName;
            spec.qual_percent = pct;
          } else {
            spec.is_identified = false;
          }
        }

        if (meta.can_append && activeControls.appendLevelInput && activeControls.appendStatSel) {
          const appendLevel = Number(activeControls.appendLevelInput.value);
          const appendKey = activeControls.appendStatSel.value;
          if (Number.isNaN(appendLevel) || appendLevel < 0 || appendLevel > meta.max_append_level) {
            return { error: `追加等级必须在 0-${meta.max_append_level} 之间` };
          }
          if (appendLevel > 0 && !appendKey) {
            return { error: '设置追加等级时请选择追加属性' };
          }
          spec.append_level = appendLevel;
          spec.append_stat_key = appendLevel > 0 ? appendKey : '';
        }

        const bp = {
          strength: Number(activeControls.bonusInputs.strength.value || 0),
          defense: Number(activeControls.bonusInputs.defense.value || 0),
          vitality: Number(activeControls.bonusInputs.vitality.value || 0),
          intellect: Number(activeControls.bonusInputs.intellect.value || 0),
          agility: Number(activeControls.bonusInputs.agility.value || 0),
        };
        const vals = Object.values(bp);
        let nonZero = 0;
        let sum = 0;
        for (const v of vals) {
          if (Number.isNaN(v) || v < 0) {
            return { error: '附加五维属性不能为负数' };
          }
          if (v > 0) {
            if (meta.bonus_single_cap <= 0) {
              return { error: '当前等级装备不支持附加五维属性' };
            }
            if (v > meta.bonus_single_cap) {
              return { error: `单项附加五维不能超过 ${meta.bonus_single_cap}` };
            }
            nonZero++;
            sum += v;
          }
        }
        if (nonZero > meta.bonus_max_lines) {
          return { error: `附加五维最多允许 ${meta.bonus_max_lines} 条非零属性` };
        }
        if (sum > meta.bonus_total_cap) {
          return { error: `附加五维合计 (${sum}) 不能超过上限 ${meta.bonus_total_cap}` };
        }
        spec.bonus_points = bp;

        return { templateId: meta.template_id, spec };
      },
    };
  }

  function renderCharInventoryTab(body) {
    const ch = state.drawer.data.character;
    const ext = state.drawer.data.extended || {};
    const editable = canOperate();

    const containers = [
      { key: 'bag', apiContainer: 'bag', label: '随身背包', items: ext.bag_items || [], removable: true },
      { key: 'material', apiContainer: 'material', label: '材料背包', items: ext.material_items || [], removable: true },
      { key: 'equip', apiContainer: 'equipment', label: '已穿装备', items: ext.equip_items || [], removable: false },
      { key: 'storage', apiContainer: 'storage', label: '仓库', items: ext.storage_items || [], removable: true },
    ];

    const active = containers.find((c) => c.key === state.drawer.containerTab) || containers[0];

    const subTabs = el(
      'div',
      { className: 'sub-tabs' },
      ...containers.map((c) =>
        el('button', {
          type: 'button',
          className: `sub-tab-btn${c.key === active.key ? ' is-active' : ''}`,
          text: `${c.label} (${c.items.length})`,
          onClick: () => {
            state.drawer.containerTab = c.key;
            renderCharInventoryTab(body);
          },
        })
      )
    );

    const tbody = el('tbody');
    if (active.items.length === 0) {
      renderEmptyRow(tbody, 7, `${active.label} 当前为空`);
    } else {
      tbody.replaceChildren(
        ...active.items.map((item) => {
          const actions = [];
          const isEquipItem = item.type === 'equip' || active.key === 'equip';
          if (editable && isEquipItem && active.apiContainer !== 'material') {
            actions.push(
              el('button', {
                type: 'button',
                className: 'btn btn-secondary btn-xs',
                text: '编辑',
                onClick: () => openEditEquipModal(ch, active.apiContainer, item),
              })
            );
          }
          if (editable && active.removable) {
            actions.push(
              el('button', {
                type: 'button',
                className: 'btn btn-ghost-danger btn-xs',
                text: '移除',
                onClick: () => handleRemoveCharItem(ch, active.apiContainer, item),
              })
            );
          }
          return el(
            'tr',
            null,
            el('td', { className: 'mono', text: item.slot }),
            el(
              'td',
              null,
              el('div', { text: item.name || `物品 #${item.template_id}` }),
              el('div', { className: 'mono text-muted', text: `模板 #${item.template_id} · 实例 #${item.instance_id || 0}` })
            ),
            el('td', { className: 'mono', text: item.type || '-' }),
            el('td', { className: 'mono', text: `${item.count || 1} / ${item.max_stack || 1}` }),
            el('td', { className: 'equip-attr-summary', text: formatEquipSummary(item) }),
            el(
              'td',
              null,
              el('span', {
                className: item.is_bind ? 'badge badge-warning' : 'badge badge-neutral',
                text: item.is_bind ? '绑定' : '未绑定',
              })
            ),
            el('td', { className: 'col-actions' }, el('div', { className: 'action-group' }, ...actions))
          );
        })
      );
    }

    const listBlock = el(
      'div',
      { className: 'section-block' },
      el('h4', { className: 'section-block-title', text: '容器物品清单' }),
      subTabs,
      el(
        'div',
        { className: 'table-wrap' },
        el(
          'table',
          { className: 'data-table' },
          el(
            'thead',
            null,
            el(
              'tr',
              null,
              el('th', { text: '槽位' }),
              el('th', { text: '物品名称 / ID' }),
              el('th', { text: '类型' }),
              el('th', { text: '数量' }),
              el('th', { text: '属性摘要' }),
              el('th', { text: '绑定' }),
              el('th', { className: 'col-actions', text: '操作' })
            )
          ),
          tbody
        )
      )
    );

    const nodes = [listBlock];

    if (editable) {
      const targetContainerSel = el(
        'select',
        { className: 'select' },
        el('option', { value: 'bag', text: '随身背包 (bag)', selected: active.key === 'bag' || active.key === 'equip' }),
        el('option', { value: 'material', text: '材料背包 (material)', selected: active.key === 'material' }),
        el('option', { value: 'storage', text: '仓库 (storage)', selected: active.key === 'storage' })
      );
      const countInput = el('input', { type: 'number', className: 'input mono', min: '1', value: '1' });
      const bindCheckbox = el('input', { type: 'checkbox' });
      const selectedBar = el('div', { className: 'selected-item-bar hidden' });
      const equipEditorHost = el('div', { className: 'hidden' });
      let grantEquipEditor = null;
      const grantBtn = el('button', { type: 'button', className: 'btn btn-primary', text: '发放物品至所选容器', disabled: true });

      const picker = createCatalogPicker({
        onSelect: (item) => {
          state.drawer.selectedGrantItem = item;
          selectedBar.classList.remove('hidden');
          selectedBar.replaceChildren(
            el('span', { text: `已选物品：${item.name} (#${item.template_id} · ${item.category})` }),
            el('span', { className: 'mono', text: `叠加上限 ${item.max_stack || 1}` })
          );
          if (item.category === 'material') {
            targetContainerSel.value = 'material';
          } else if (targetContainerSel.value === 'material') {
            targetContainerSel.value = 'bag';
          }
          if (item.category === 'equip') {
            countInput.value = '1';
            grantEquipEditor = createEquipConfigEditor({ templateId: item.template_id });
            equipEditorHost.classList.remove('hidden');
            equipEditorHost.replaceChildren(grantEquipEditor.root);
          } else {
            grantEquipEditor = null;
            equipEditorHost.classList.add('hidden');
            equipEditorHost.replaceChildren();
          }
          grantBtn.disabled = false;
        },
      });

      grantBtn.addEventListener('click', async () => {
        const picked = state.drawer.selectedGrantItem;
        if (!picked) {
          showToast('请先从配置目录选择要发放的物品', 'warning');
          return;
        }
        const count = parseOptionalInt(countInput.value);
        if (!count || Number.isNaN(count) || count < 1) {
          showToast('发放数量必须为正整数', 'warning');
          return;
        }
        let templateId = picked.template_id;
        let equipSpec = null;
        if (picked.category === 'equip' && grantEquipEditor) {
          const result = grantEquipEditor.getResult();
          if (result.error) {
            showToast(result.error, 'warning');
            return;
          }
          templateId = result.templateId;
          equipSpec = result.spec;
        }
        grantBtn.disabled = true;
        try {
          const bodyPayload = {
            revision: ch.revision,
            action: 'grant',
            container: targetContainerSel.value,
            category: picked.category,
            template_id: templateId,
            count,
            bind: bindCheckbox.checked,
          };
          if (equipSpec) {
            bodyPayload.equip_spec = equipSpec;
          }
          const res = await apiFetch(`/api/characters/${ch.char_id}/items`, {
            method: 'POST',
            body: bodyPayload,
          });
          state.drawer.data.character.revision = res.revision;
          state.drawer.data.extended = res.extended || state.drawer.data.extended;
          state.drawer.rawJsonStale = true;
          state.drawer.containerTab = targetContainerSel.value;
          state.drawer.selectedGrantItem = null;
          showToast(`已发放 ${picked.name} x${count}，当前 Rev #${res.revision}`, 'success');
          renderDrawerHeader();
          renderCharInventoryTab(body);
          loadActiveView();
        } catch (err) {
          if (err.status === 409) {
            showToast('乐观锁冲突：请先重载最新角色存档后再发放物品', 'warning', 6000);
          } else {
            showToast(err.message || '发放物品失败', 'error');
          }
          grantBtn.disabled = false;
        }
      });

      const grantBlock = el(
        'div',
        { className: 'section-block' },
        el('h4', { className: 'section-block-title', text: '发放物品' }),
        picker.root,
        selectedBar,
        equipEditorHost,
        el(
          'div',
          { className: 'form-row-3' },
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '目标容器' }), targetContainerSel),
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '发放数量' }), countInput),
          el(
            'div',
            { className: 'field-group checkbox-align' },
            el('label', { className: 'checkbox-label' }, bindCheckbox, el('span', { text: '绑定物品' }))
          )
        ),
        el('div', { className: 'toolbar-actions' }, grantBtn)
      );
      nodes.push(grantBlock);
      picker.reload();
    }

    body.replaceChildren(...nodes);
  }

  function openEditEquipModal(ch, container, item) {
    const editor = createEquipConfigEditor({
      templateId: item.template_id,
      initialItem: item,
      includeBind: true,
    });
    const cancelBtn = el('button', { type: 'button', className: 'btn btn-ghost', text: '取消', onClick: closeModal });
    const saveBtn = el('button', { type: 'button', className: 'btn btn-primary', text: '保存修改' });
    saveBtn.addEventListener('click', async () => {
      const result = editor.getResult();
      if (result.error) {
        showToast(result.error, 'warning');
        return;
      }
      saveBtn.disabled = true;
      try {
        const res = await apiFetch(`/api/characters/${ch.char_id}/items`, {
          method: 'POST',
          body: {
            revision: ch.revision,
            action: 'edit',
            container,
            slot: item.slot,
            equip_spec: result.spec,
          },
        });
        state.drawer.data.character.revision = res.revision;
        state.drawer.data.extended = res.extended || state.drawer.data.extended;
        state.drawer.rawJsonStale = true;
        closeModal();
        showToast(`已更新装备属性，当前 Rev #${res.revision}`, 'success');
        renderDrawerHeader();
        renderDrawerBody();
        loadActiveView();
      } catch (err) {
        showToast(err.message || '保存装备属性失败', 'error');
        saveBtn.disabled = false;
      }
    });
    openModal({
      title: `编辑装备 · 槽位 ${item.slot} (${item.name})`,
      bodyNodes: [editor.root],
      footerNodes: [cancelBtn, saveBtn],
    });
    $('modal-dialog').classList.add('modal-wide');
  }

  function handleRemoveCharItem(ch, container, item) {
    openConfirmModal({
      title: '确认移除角色物品',
      message: `将从角色「${ch.name}」的 ${container} 槽位 ${item.slot} 中移除「${item.name || item.template_id}」x${item.count || 1}，确认继续？`,
      confirmLabel: '确认移除',
      danger: true,
      onConfirm: async () => {
        const res = await apiFetch(`/api/characters/${ch.char_id}/items`, {
          method: 'POST',
          body: {
            revision: ch.revision,
            action: 'remove',
            container,
            slot: item.slot,
          },
        });
        state.drawer.data.character.revision = res.revision;
        state.drawer.data.extended = res.extended || state.drawer.data.extended;
        state.drawer.rawJsonStale = true;
        showToast(`已移除槽位 ${item.slot} 物品，当前 Rev #${res.revision}`, 'success');
        renderDrawerHeader();
        renderDrawerBody();
        loadActiveView();
      },
    });
  }

  function renderCharTransferTab(body) {
    const ch = state.drawer.data.character;
    const editable = canOperate();

    const toAccountInput = el('input', {
      type: 'number',
      className: 'input mono',
      min: '1',
      placeholder: '请输入目标账号 ID',
      disabled: !editable,
    });
    const slotSel = el(
      'select',
      { className: 'select', disabled: !editable },
      el('option', { value: '0', text: '槽位 0' }),
      el('option', { value: '1', text: '槽位 1' }),
      el('option', { value: '2', text: '槽位 2' })
    );
    const noteInput = el('input', {
      type: 'text',
      className: 'input',
      placeholder: '填写工单编号或转移原因备注',
      disabled: !editable,
    });

    const form = el(
      'form',
      { className: 'section-block' },
      el('h4', { className: 'section-block-title', text: '角色跨账号转移' }),
      el('div', {
        className: 'alert alert-info',
        text: `当前归属：账号 ${ch.username || '-'} (#${ch.account_id}) · 槽位 ${ch.slot_index}。转移操作将写入不可删除的转移流水表。`,
      }),
      el(
        'div',
        { className: 'form-row-2' },
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '目标账号 ID' }), toAccountInput),
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '目标槽位 (0-2)' }), slotSel)
      ),
      el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '转移备注' }), noteInput)
    );

    if (editable) {
      const submitBtn = el('button', { type: 'submit', className: 'btn btn-primary', text: '执行跨账号转移' });
      form.appendChild(el('div', { className: 'toolbar-actions' }, submitBtn));
      form.addEventListener('submit', (evt) => {
        evt.preventDefault();
        const toAccountId = parseOptionalInt(toAccountInput.value);
        const targetSlot = Number(slotSel.value);
        const note = noteInput.value.trim();

        if (!toAccountId || Number.isNaN(toAccountId) || toAccountId < 1) {
          showToast('请输入合法的目标账号 ID', 'warning');
          return;
        }
        openConfirmModal({
          title: '确认执行角色跨账号转移',
          message: `确定将角色「${ch.name} (#${ch.char_id})」从账号 #${ch.account_id}（槽位 ${ch.slot_index}）转移至账号 #${toAccountId}（槽位 ${targetSlot}）？`,
          confirmLabel: '确认转移',
          danger: true,
          onConfirm: async () => {
            await apiFetch(`/api/characters/${ch.char_id}/transfer`, {
              method: 'POST',
              body: { to_account_id: toAccountId, target_slot: targetSlot, note },
            });
            showToast(`角色「${ch.name}」已成功转移至账号 #${toAccountId}`, 'success');
            await reloadCharacterDrawer();
            loadActiveView();
          },
        });
      });
    } else {
      form.appendChild(el('p', { className: 'text-muted', text: '当前账号为只读角色，无法执行转移操作。' }));
    }

    body.replaceChildren(form);
  }

  function renderCharRawJsonTab(body) {
    const ch = state.drawer.data.character;
    const rawStr = state.drawer.data.raw_json || '{}';
    const canEditRaw = isSuperAdmin();

    let pretty = rawStr;
    try {
      pretty = JSON.stringify(JSON.parse(rawStr), null, 2);
    } catch (_) {
      pretty = rawStr;
    }

    const editor = el('textarea', {
      className: 'textarea textarea-code',
      readOnly: !canEditRaw,
      spellcheck: false,
    });
    editor.value = pretty;

    const formatBtn = el('button', {
      type: 'button',
      className: 'btn btn-secondary btn-sm',
      text: '校验并格式化 JSON',
      onClick: () => {
        try {
          editor.value = JSON.stringify(JSON.parse(editor.value), null, 2);
          showToast('JSON 语法合法并已格式化', 'success');
        } catch (err) {
          showToast(`JSON 语法错误：${err.message}`, 'error');
        }
      },
    });

    const resetBtn = el('button', {
      type: 'button',
      className: 'btn btn-ghost btn-sm',
      text: '恢复已加载快照',
      onClick: () => {
        editor.value = pretty;
      },
    });

    const actions = [formatBtn];
    if (canEditRaw) {
      actions.push(resetBtn);
      actions.push(
        el('button', {
          type: 'button',
          className: 'btn btn-danger btn-sm',
          text: `保存原始 JSON（Rev #${ch.revision}）`,
          onClick: () => {
            let parsed;
            try {
              parsed = JSON.parse(editor.value);
            } catch (err) {
              showToast(`无法保存：JSON 格式不合法（${err.message}）`, 'error');
              return;
            }
            const compact = JSON.stringify(parsed);
            openConfirmModal({
              title: '确认覆盖角色原始 JSON 存档',
              message: '服务端将通过 app.NewPlayerFromRecord 反序列化校验并回填不可篡改的主键与槽位字段，确认写入数据库？',
              confirmLabel: '确认保存 JSON',
              danger: true,
              onConfirm: async () => {
                const res = await apiFetch(`/api/characters/${ch.char_id}/raw-json`, {
                  method: 'POST',
                  body: { revision: ch.revision, raw_json: compact },
                });
                showToast(`原始 JSON 已校验并保存，当前 Rev #${res.revision}`, 'success');
                await reloadCharacterDrawer();
                loadActiveView();
              },
            });
          },
        })
      );
    }

    const block = el(
      'div',
      { className: 'section-block' },
      el('h4', { className: 'section-block-title', text: '角色扩展存档 JSON（data 字段）' }),
      el('div', {
        className: canEditRaw ? 'alert alert-warning' : 'alert alert-info',
        text: canEditRaw
          ? '超级管理员受控编辑模式：保存前服务端会强制通过角色存档反序列化校验，并锁定 char_id / account_id / slot_index 不可篡改。'
          : '只读检视模式：仅超级管理员（superadmin）可修改并保存角色原始 JSON 存档。',
      }),
      el('div', { className: 'toolbar-actions' }, ...actions),
      editor
    );

    body.replaceChildren(block);
  }

  function handleDrawerDeleteChar() {
    const ch = state.drawer.data && state.drawer.data.character;
    if (!ch || !isSuperAdmin()) {
      return;
    }
    openTypedConfirmModal({
      title: `永久删除角色：${ch.name}`,
      warningText: `高危操作：将永久删除角色 #${ch.char_id}（所属账号 #${ch.account_id}），操作不可逆！`,
      expectedValue: ch.name,
      inputLabel: '二次确认角色名',
      confirmLabel: '永久删除角色',
      onConfirm: async (confirmName) => {
        await apiFetch(`/api/characters/${ch.char_id}`, {
          method: 'DELETE',
          body: { confirm_name: confirmName },
        });
        showToast(`角色「${ch.name}」已永久删除`, 'success');
        closeCharacterDrawer();
        loadActiveView();
      },
    });
  }

  let mailCatalogPicker = null;
  let mailEquipEditor = null;

  function initMailCatalogWidget() {
    const host = $('mail-catalog-picker');
    const equipHost = $('mail-attach-equip-editor');
    mailCatalogPicker = createCatalogPicker({
      onSelect: (item) => {
        state.mails.selectedAttachment = item;
        const bar = $('mail-attach-selected');
        bar.classList.remove('hidden');
        bar.replaceChildren(
          el('span', { text: `已选附件：${item.name} (#${item.template_id} · ${item.category})` }),
          el('span', { className: 'mono', text: `上限 ${item.max_stack || 1}` })
        );
        $('mail-attach-options').classList.remove('hidden');
        $('mail-clear-attach').classList.remove('hidden');
        if (item.category === 'equip') {
          $('mail-attach-count').value = '1';
          mailEquipEditor = createEquipConfigEditor({ templateId: item.template_id });
          equipHost.classList.remove('hidden');
          equipHost.replaceChildren(mailEquipEditor.root);
        } else {
          mailEquipEditor = null;
          equipHost.classList.add('hidden');
          equipHost.replaceChildren();
        }
      },
    });
    host.replaceChildren(mailCatalogPicker.root);

    $('mail-clear-attach').addEventListener('click', clearMailAttachmentSelection);
  }

  function clearMailAttachmentSelection() {
    state.mails.selectedAttachment = null;
    mailEquipEditor = null;
    $('mail-attach-selected').classList.add('hidden');
    $('mail-attach-selected').replaceChildren();
    $('mail-attach-options').classList.add('hidden');
    $('mail-attach-equip-editor').classList.add('hidden');
    $('mail-attach-equip-editor').replaceChildren();
    $('mail-clear-attach').classList.add('hidden');
    $('mail-attach-count').value = '1';
    $('mail-attach-bind').checked = false;
    if (mailCatalogPicker) {
      mailCatalogPicker.clearSelection();
    }
  }

  async function handleSendGmMail(evt) {
    evt.preventDefault();
    if (!canOperate()) {
      return;
    }

    const receiverIdRaw = $('mail-receiver-id').value.trim();
    const receiverName = $('mail-receiver-name').value.trim();
    const senderName = $('mail-sender-name').value.trim() || '系统GM';
    const title = $('mail-title').value.trim();
    const content = $('mail-content').value.trim();
    const silver = parseOptionalInt($('mail-silver').value);

    const receiverCharId = parseOptionalInt(receiverIdRaw);
    if (receiverIdRaw !== '' && (Number.isNaN(receiverCharId) || receiverCharId < 1)) {
      showToast('收件角色 ID 必须为正整数', 'warning');
      return;
    }
    if (!receiverCharId && !receiverName) {
      showToast('请填写收件角色 ID 或收件角色名', 'warning');
      return;
    }
    if (!title) {
      showToast('邮件标题不能为空', 'warning');
      return;
    }
    if (silver === null || Number.isNaN(silver) || silver < 0) {
      showToast('附带银两必须为非负整数', 'warning');
      return;
    }

    const payload = {
      receiver_char_id: receiverCharId || 0,
      receiver_name: receiverName,
      sender_name: senderName,
      title,
      content,
      silver_coins: silver,
    };

    if (state.mails.selectedAttachment) {
      const count = parseOptionalInt($('mail-attach-count').value);
      if (!count || Number.isNaN(count) || count < 1) {
        showToast('附件物品数量必须为正整数', 'warning');
        return;
      }
      let templateId = state.mails.selectedAttachment.template_id;
      let equipSpec = null;
      if (state.mails.selectedAttachment.category === 'equip' && mailEquipEditor) {
        const result = mailEquipEditor.getResult();
        if (result.error) {
          showToast(result.error, 'warning');
          return;
        }
        templateId = result.templateId;
        equipSpec = result.spec;
      }
      payload.attachment = {
        category: state.mails.selectedAttachment.category,
        template_id: templateId,
        count,
        bind: $('mail-attach-bind').checked,
      };
      if (equipSpec) {
        payload.attachment.equip_spec = equipSpec;
      }
    }

    const btn = $('mail-send-btn');
    btn.disabled = true;
    try {
      await apiFetch('/api/mails/send', { method: 'POST', body: payload });
      showToast('系统邮件发送成功', 'success');
      $('mail-title').value = '';
      $('mail-content').value = '';
      $('mail-silver').value = '0';
      clearMailAttachmentSelection();
      state.mails.page = 1;
      loadMails();
    } catch (err) {
      showToast(err.message || '发送邮件失败', 'error');
    } finally {
      btn.disabled = false;
    }
  }

  async function loadMails() {
    const tbody = $('mails-table-body');
    const params = new URLSearchParams({
      page: String(state.mails.page),
      page_size: String(state.mails.pageSize),
      unclaimed_only: String($('mails-unclaimed-only').checked),
    });

    const receiverId = $('mails-receiver-id').value.trim();
    const keyword = $('mails-keyword').value.trim();
    if (receiverId) {
      params.set('receiver_char_id', receiverId);
    }
    if (keyword) {
      params.set('keyword', keyword);
    }

    try {
      const res = await apiFetch(`/api/mails?${params.toString()}`);
      const items = res.items || [];
      state.mails.total = res.total || 0;

      if (items.length === 0) {
        renderEmptyRow(tbody, 8, '未查询到符合条件的邮件记录');
      } else {
        tbody.replaceChildren(
          ...items.map((m) => {
            const hasAssets = (m.silver_coins || 0) > 0 || (m.attachment_type || 0) > 0;
            const assetSummary = [];
            if ((m.silver_coins || 0) > 0) {
              assetSummary.push(el('span', { className: 'mono text-gold', text: `${formatNumber(m.silver_coins)} 银两` }));
            }
            if ((m.attachment_type || 0) > 0) {
              assetSummary.push(
                el('span', {
                  className: 'badge badge-info',
                  text: `${m.attachment_name || '物品'} x${m.attachment_count || 1}`,
                })
              );
            }
            if (assetSummary.length === 0) {
              assetSummary.push(el('span', { className: 'text-muted', text: '无附件' }));
            }

            const statusBadges = [
              el('span', {
                className: m.is_read ? 'badge badge-neutral' : 'badge badge-info',
                text: m.is_read ? '已读' : '未读',
              }),
            ];
            if (hasAssets) {
              statusBadges.push(
                el('span', {
                  className: m.is_claimed ? 'badge badge-success' : 'badge badge-warning',
                  text: m.is_claimed ? '已领取' : '待领取',
                })
              );
            }

            const actions = [
              el('button', {
                type: 'button',
                className: 'btn btn-ghost btn-xs',
                text: '正文',
                onClick: () => openMailDetailModal(m),
              }),
            ];
            if (canOperate()) {
              actions.push(
                el('button', {
                  type: 'button',
                  className: 'btn btn-ghost-danger btn-xs',
                  text: '删除',
                  onClick: () => openDeleteMailModal(m, hasAssets && !m.is_claimed),
                })
              );
            }

            return el(
              'tr',
              null,
              el('td', { className: 'mono', text: m.mail_id }),
              el('td', { className: 'mono', text: `${m.receiver_name || '-'} (#${m.receiver_char_id})` }),
              el('td', { text: m.sender_name || '-' }),
              el('td', { text: m.title || '-' }),
              el('td', null, el('div', { className: 'pill-strip' }, ...assetSummary)),
              el('td', null, el('div', { className: 'pill-strip' }, ...statusBadges)),
              el('td', { className: 'mono text-muted', text: formatTime(m.created_at) }),
              el('td', { className: 'col-actions' }, el('div', { className: 'action-group' }, ...actions))
            );
          })
        );
      }

      renderPagination($('mails-pagination'), state.mails.page, state.mails.pageSize, state.mails.total, (p) => {
        state.mails.page = p;
        loadMails();
      });
    } catch (err) {
      showToast(err.message || '邮件列表加载失败', 'error');
    }
  }

  function openMailDetailModal(mail) {
    const closeBtn = el('button', { type: 'button', className: 'btn btn-secondary', text: '关闭', onClick: closeModal });
    openModal({
      title: `邮件 #${mail.mail_id}：${mail.title || '(无标题)'}`,
      bodyNodes: [
        el(
          'div',
          { className: 'kv-grid' },
          el('div', { className: 'kv-item' }, el('div', { className: 'kv-label', text: '发件人' }), el('div', { className: 'kv-value', text: `${mail.sender_name || '-'} (#${mail.sender_char_id || 0})` })),
          el('div', { className: 'kv-item' }, el('div', { className: 'kv-label', text: '收件角色' }), el('div', { className: 'kv-value', text: `${mail.receiver_name || '-'} (#${mail.receiver_char_id})` })),
          el('div', { className: 'kv-item' }, el('div', { className: 'kv-label', text: '附带银两' }), el('div', { className: 'kv-value mono text-gold', text: formatNumber(mail.silver_coins || 0) })),
          el('div', { className: 'kv-item' }, el('div', { className: 'kv-label', text: '物品附件' }), el('div', { className: 'kv-value', text: mail.attachment_type ? `${mail.attachment_name} x${mail.attachment_count}` : '无' }))
        ),
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '邮件正文' }), el('pre', { className: 'detail-pre', text: mail.content || '（空正文）' })),
      ],
      footerNodes: [closeBtn],
    });
  }

  function openDeleteMailModal(mail, hasUnclaimed) {
    const forceCheckbox = el('input', { type: 'checkbox' });
    const cancelBtn = el('button', { type: 'button', className: 'btn btn-ghost', text: '取消', onClick: closeModal });
    const confirmBtn = el('button', {
      type: 'button',
      className: 'btn btn-danger',
      text: '确认删除邮件',
      onClick: async () => {
        confirmBtn.disabled = true;
        try {
          const force = hasUnclaimed && forceCheckbox.checked ? 'true' : 'false';
          await apiFetch(`/api/mails/${mail.mail_id}?force=${force}`, { method: 'DELETE' });
          showToast(`邮件 #${mail.mail_id} 已删除`, 'success');
          closeModal();
          loadMails();
        } catch (err) {
          showToast(err.message || '删除邮件失败', 'error');
          confirmBtn.disabled = false;
        }
      },
    });

    const bodyNodes = [
      el('p', {
        className: 'alert-body',
        text: `确定删除收件人「${mail.receiver_name || mail.receiver_char_id}」的邮件「${mail.title || mail.mail_id}」？`,
      }),
    ];
    if (hasUnclaimed) {
      bodyNodes.push(
        el('div', { className: 'alert alert-warning', text: '该邮件含未领取附件，确认销毁请勾选强制删除。' }),
        el('label', { className: 'checkbox-label' }, forceCheckbox, el('span', { text: '强制删除未领取附件的邮件 (force=true)' }))
      );
    }

    openModal({
      title: `删除邮件 #${mail.mail_id}`,
      bodyNodes,
      footerNodes: [cancelBtn, confirmBtn],
    });
  }

  async function loadTransfers() {
    const tbody = $('transfers-table-body');
    const params = new URLSearchParams({
      page: String(state.transfers.page),
      page_size: String(state.transfers.pageSize),
    });

    const charId = $('transfers-char-id').value.trim();
    const accId = $('transfers-account-id').value.trim();
    if (charId) {
      params.set('char_id', charId);
    }
    if (accId) {
      params.set('account_id', accId);
    }

    try {
      const res = await apiFetch(`/api/transfers?${params.toString()}`);
      const items = res.items || [];
      state.transfers.total = res.total || 0;

      if (items.length === 0) {
        renderEmptyRow(tbody, 6, '暂无角色转移记录');
      } else {
        tbody.replaceChildren(
          ...items.map((t) =>
            el(
              'tr',
              null,
              el('td', { className: 'mono', text: t.transfer_id }),
              el(
                'td',
                null,
                el('button', {
                  type: 'button',
                  className: 'btn btn-ghost btn-xs mono',
                  text: `#${t.char_id}`,
                  onClick: () => openCharacterDrawer(t.char_id),
                })
              ),
              el('td', { className: 'mono', text: `账号 #${t.from_account_id} · 槽位 ${t.from_slot}` }),
              el('td', { className: 'mono text-accent', text: `账号 #${t.to_account_id} · 槽位 ${t.to_slot}` }),
              el('td', { className: 'mono text-muted', text: formatTime(t.transferred_at) }),
              el('td', { text: t.note || '-' })
            )
          )
        );
      }

      renderPagination($('transfers-pagination'), state.transfers.page, state.transfers.pageSize, state.transfers.total, (p) => {
        state.transfers.page = p;
        loadTransfers();
      });
    } catch (err) {
      showToast(err.message || '转移记录加载失败', 'error');
    }
  }

  function renderAuditSelfInfo() {
    const admin = state.admin;
    if (!admin) {
      return;
    }
    const pairs = [
      ['管理员用户名', admin.username || '-'],
      ['角色权限', (ROLE_META[admin.role] && ROLE_META[admin.role].label) || admin.role || '-'],
      ['TOTP 2FA 状态', admin.totp_enabled ? '已开启' : '未开启（可通过服务器 CLI 开启）'],
      ['最近登录时间', formatTime(admin.last_login_at)],
      ['最近登录来源 IP', admin.last_login_ip || '-'],
      ['当前会话有效期', formatTime(state.expiresAt)],
    ];
    $('audit-self-info').replaceChildren(
      ...pairs.map(([k, v]) =>
        el('div', { className: 'kv-item' }, el('div', { className: 'kv-label', text: k }), el('div', { className: 'kv-value mono', text: v }))
      )
    );
  }

  async function loadAuditLogs() {
    renderAuditSelfInfo();
    const tbody = $('audit-table-body');
    const params = new URLSearchParams({
      page: String(state.audit.page),
      page_size: String(state.audit.pageSize),
    });

    const action = $('audit-action').value.trim();
    const adminUsername = $('audit-username').value.trim();
    if (action) {
      params.set('action', action);
    }
    if (adminUsername) {
      params.set('admin_username', adminUsername);
    }

    try {
      const res = await apiFetch(`/api/audit-logs?${params.toString()}`);
      renderChainBanner($('audit-chain-banner'), Boolean(res.chain_valid), res.chain_error);

      const items = res.items || [];
      state.audit.total = res.total || 0;

      if (items.length === 0) {
        renderEmptyRow(tbody, 8, '暂无符合筛选条件的审计日志');
      } else {
        tbody.replaceChildren(
          ...items.map((log) =>
            el(
              'tr',
              null,
              el('td', { className: 'mono', text: log.log_id }),
              el('td', { className: 'mono', text: formatTime(log.created_at) }),
              el('td', { className: 'mono', text: log.admin_username || '-' }),
              el('td', { className: 'mono text-muted', text: log.client_ip || '-' }),
              el('td', null, el('span', { className: 'badge badge-info mono', text: log.action || '-' })),
              el('td', { className: 'mono', text: log.target_type ? `${log.target_type}:${log.target_id || '-'}` : '-' }),
              el('td', { className: 'mono text-muted', title: log.entry_hash || '', text: shortHash(log.entry_hash) }),
              el(
                'td',
                { className: 'col-actions' },
                el('button', {
                  type: 'button',
                  className: 'btn btn-ghost btn-xs',
                  text: '详情',
                  onClick: () => openAuditDetailModal(log),
                })
              )
            )
          )
        );
      }

      renderPagination($('audit-pagination'), state.audit.page, state.audit.pageSize, state.audit.total, (p) => {
        state.audit.page = p;
        loadAuditLogs();
      });
    } catch (err) {
      showToast(err.message || '审计日志加载失败', 'error');
    }
  }

  function openAuditDetailModal(log) {
    let formattedDetail = log.detail_json || '{}';
    try {
      formattedDetail = JSON.stringify(JSON.parse(formattedDetail), null, 2);
    } catch (_) {
      // 保留原始文本
    }
    const closeBtn = el('button', { type: 'button', className: 'btn btn-secondary', text: '关闭', onClick: closeModal });
    openModal({
      title: `审计日志 #${log.log_id} · ${log.action}`,
      bodyNodes: [
        el(
          'div',
          { className: 'kv-grid' },
          el('div', { className: 'kv-item' }, el('div', { className: 'kv-label', text: '操作人' }), el('div', { className: 'kv-value mono', text: `${log.admin_username || '-'} (#${log.admin_id || 0})` })),
          el('div', { className: 'kv-item' }, el('div', { className: 'kv-label', text: '来源 IP' }), el('div', { className: 'kv-value mono', text: log.client_ip || '-' })),
          el('div', { className: 'kv-item' }, el('div', { className: 'kv-label', text: '目标对象' }), el('div', { className: 'kv-value mono', text: log.target_type ? `${log.target_type}:${log.target_id || '-'}` : '-' })),
          el('div', { className: 'kv-item' }, el('div', { className: 'kv-label', text: '记录时间' }), el('div', { className: 'kv-value mono', text: formatTime(log.created_at) }))
        ),
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: 'SHA-256 链节点哈希' }), el('code', { className: 'code-block', text: log.entry_hash || '-' })),
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '操作明细 JSON' }), el('pre', { className: 'detail-pre', text: formattedDetail })),
      ],
      footerNodes: [closeBtn],
    });
  }

  function bindGlobalEvents() {
    $('login-form').addEventListener('submit', handleLoginSubmit);
    $('btn-logout').addEventListener('click', handleLogout);
    $('btn-audit-logout').addEventListener('click', handleLogout);
    $('btn-change-password').addEventListener('click', openChangePasswordModal);
    $('btn-audit-change-pwd').addEventListener('click', openChangePasswordModal);
    $('btn-global-refresh').addEventListener('click', loadActiveView);
    $('btn-trigger-backup').addEventListener('click', handleTriggerBackup);
    $('btn-goto-audit').addEventListener('click', () => switchView('audit', { updateHash: true }));
    $('btn-create-account').addEventListener('click', openCreateAccountModal);

    $('sidebar-nav').addEventListener('click', (evt) => {
      const btn = evt.target.closest('.nav-item');
      if (!btn || !btn.dataset.view) {
        return;
      }
      switchView(btn.dataset.view, { updateHash: true });
    });

    $('btn-sidebar-open').addEventListener('click', () => {
      $('sidebar').classList.add('is-open');
      $('sidebar-backdrop').classList.remove('hidden');
    });
    $('btn-sidebar-close').addEventListener('click', closeMobileSidebar);
    $('sidebar-backdrop').addEventListener('click', closeMobileSidebar);

    window.addEventListener('hashchange', () => {
      if (!state.admin) {
        return;
      }
      const next = resolveViewFromHash();
      if (next !== state.activeView) {
        switchView(next, { updateHash: false });
      }
    });

    $('accounts-filter-form').addEventListener('submit', (evt) => {
      evt.preventDefault();
      state.accounts.page = 1;
      loadAccounts();
    });
    $('accounts-reset-btn').addEventListener('click', () => {
      $('accounts-keyword').value = '';
      $('accounts-status').value = '';
      state.accounts.page = 1;
      loadAccounts();
    });

    $('chars-filter-form').addEventListener('submit', (evt) => {
      evt.preventDefault();
      state.characters.page = 1;
      loadCharacters();
    });
    $('chars-reset-btn').addEventListener('click', () => {
      $('chars-keyword').value = '';
      $('chars-status').value = '';
      $('chars-sect').value = '';
      $('chars-min-level').value = '';
      $('chars-max-level').value = '';
      state.characters.page = 1;
      loadCharacters();
    });

    $('gm-mail-form').addEventListener('submit', handleSendGmMail);
    $('mails-filter-form').addEventListener('submit', (evt) => {
      evt.preventDefault();
      state.mails.page = 1;
      loadMails();
    });
    $('mails-reset-btn').addEventListener('click', () => {
      $('mails-receiver-id').value = '';
      $('mails-keyword').value = '';
      $('mails-unclaimed-only').checked = false;
      state.mails.page = 1;
      loadMails();
    });

    $('transfers-filter-form').addEventListener('submit', (evt) => {
      evt.preventDefault();
      state.transfers.page = 1;
      loadTransfers();
    });
    $('transfers-reset-btn').addEventListener('click', () => {
      $('transfers-char-id').value = '';
      $('transfers-account-id').value = '';
      state.transfers.page = 1;
      loadTransfers();
    });

    $('audit-filter-form').addEventListener('submit', (evt) => {
      evt.preventDefault();
      state.audit.page = 1;
      loadAuditLogs();
    });
    $('audit-reset-btn').addEventListener('click', () => {
      $('audit-action').value = '';
      $('audit-username').value = '';
      state.audit.page = 1;
      loadAuditLogs();
    });

    $('drawer-tabs').addEventListener('click', (evt) => {
      const btn = evt.target.closest('.tab-btn');
      if (!btn || !btn.dataset.tab) {
        return;
      }
      state.drawer.tab = btn.dataset.tab;
      syncDrawerTabButtons();
      if (state.drawer.tab === 'rawjson' && state.drawer.rawJsonStale) {
        reloadCharacterDrawer();
        return;
      }
      renderDrawerBody();
    });
    $('btn-drawer-reload').addEventListener('click', reloadCharacterDrawer);
    $('btn-drawer-close').addEventListener('click', closeCharacterDrawer);
    $('char-drawer-backdrop').addEventListener('click', closeCharacterDrawer);
    $('btn-drawer-delete-char').addEventListener('click', handleDrawerDeleteChar);

    $('btn-modal-close').addEventListener('click', closeModal);
    $('modal-backdrop').addEventListener('click', (evt) => {
      if (evt.target === $('modal-backdrop')) {
        closeModal();
      }
    });

    document.addEventListener('keydown', (evt) => {
      if (evt.key !== 'Escape') {
        return;
      }
      if (!$('modal-backdrop').classList.contains('hidden')) {
        closeModal();
      } else if (state.drawer.open) {
        closeCharacterDrawer();
      }
    });
  }

  document.addEventListener('DOMContentLoaded', boot);
})();
