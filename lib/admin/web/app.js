import {
  SECT_NAMES,
  SECT_DESCRIPTIONS,
  RACE_NAMES,
  RACE_DESCRIPTIONS,
  ACCOUNT_STATUS,
  CHAR_STATUS,
  ROLE_META,
  CATEGORY_META,
  VIEW_META,
  $,
  el,
  appendChildSafe,
  formatNumber,
  formatBytes,
  formatTime,
  shortHash,
  statusBadge,
  categoryBadge,
  sectRaceLabel,
  parseOptionalInt,
  mohunQualityMultiplier,
  formatMohunStatValue,
  computeMohunPreview,
  wuhunTierName,
  wuhunTierBadgeClass,
  formatFeatherStats,
  formatFabaoStats,
} from './modules/format.js';

(() => {
  'use strict';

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

  function canOperate() {
    return Boolean(state.admin && (state.admin.role === 'operator' || state.admin.role === 'superadmin'));
  }

  function isSuperAdmin() {
    return Boolean(state.admin && state.admin.role === 'superadmin');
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
      el('option', { value: 'fabao', text: '成品法宝' }),
      el('option', { value: 'fabao_material', text: '法宝材料' }),
      el('option', { value: 'feather', text: '成品羽毛' }),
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

    const broadcastForm = $('dashboard-broadcast-form');
    if (broadcastForm) {
      broadcastForm.classList.toggle('hidden', !canOperate());
    }
    const addTaskBtn = $('btn-add-announcement-task');
    if (addTaskBtn) {
      addTaskBtn.classList.toggle('hidden', !canOperate());
    }
    const kickAllBtn = $('btn-kick-all-online');
    if (kickAllBtn) {
      kickAllBtn.classList.toggle('hidden', !isSuperAdmin());
    }
    const maintRow = $('ops-maintenance-row');
    if (maintRow) {
      maintRow.classList.toggle('hidden', !canOperate());
    }
    const fubenRow = $('ops-fuben-row');
    if (fubenRow) {
      fubenRow.classList.toggle('hidden', !canOperate());
    }
    const purgeRow = $('ops-purge-row');
    if (purgeRow) {
      purgeRow.classList.toggle('hidden', !isSuperAdmin());
    }
    const unbindRow = $('ops-unbind-row');
    if (unbindRow) {
      unbindRow.classList.toggle('hidden', !isSuperAdmin());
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
      const onlineCount = Number(data.online_count || 0);
      const onlinePlayers = Array.isArray(data.online_players) ? data.online_players : [];
      const announcementTasks = Array.isArray(data.announcement_tasks) ? data.announcement_tasks : [];
      renderAnnouncementTasksTable(announcementTasks);
      renderServerOpsPanel(data.maintenance || {}, data.fuben_reset || {});
      const onlineRatio = stats.accounts_total > 0
        ? ((onlineCount / Number(stats.accounts_total)) * 100).toFixed(1)
        : '0.0';

      if (security.backup_enabled !== undefined) {
        state.backupEnabled = Boolean(security.backup_enabled);
        applyRoleVisibility();
      }

      renderChainBanner($('dashboard-chain-banner'), Boolean(data.audit_chain_valid), data.audit_chain_error);

      const cards = [
        createStatCard(
          '当前在线玩家',
          formatNumber(onlineCount),
          [
            '实时在线会话',
            `占总账号 ${onlineRatio}%`,
          ],
          el('span', { className: `badge ${onlineCount > 0 ? 'badge-success' : 'badge-neutral'}`, text: 'ONLINE' })
        ),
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

      const onlineBadge = $('dashboard-online-count-badge');
      if (onlineBadge) {
        onlineBadge.className = `badge ${onlineCount > 0 ? 'badge-success' : 'badge-neutral'} mono`;
        onlineBadge.textContent = `${onlineCount} 人在线`;
      }
      const onlineTbody = $('dashboard-online-players');
      if (onlineTbody) {
        if (onlinePlayers.length === 0) {
          renderEmptyRow(onlineTbody, 6, '当前无在线玩家');
        } else {
          onlineTbody.replaceChildren(
            ...onlinePlayers.map((p) => {
              const mapLabel = p.map_name
                ? `${p.map_name} (#${p.map_id}) (${p.x || 0},${p.y || 0})`
                : `地图 #${p.map_id} (${p.x || 0},${p.y || 0})`;
              return el(
                'tr',
                null,
                el(
                  'td',
                  null,
                  el(
                    'div',
                    { className: 'online-status-cell' },
                    el('span', { className: 'mono', text: `${p.username || '-'} (#${p.account_id})` }),
                    Number(p.vip_level || 0) > 0 ? formatVipBadge(p.vip_level) : null
                  )
                ),
                el('td', { className: 'mono', text: `${p.char_name || '-'} (#${p.char_id})` }),
                el('td', { className: 'mono', text: `Lv.${p.level || 0} (${p.reincarnation || 0}转) · ${sectRaceLabel(p.sect_code, p.race_code, p.gender)}` }),
                el('td', { className: 'mono', text: mapLabel }),
                el('td', { className: 'mono text-muted', text: p.remote_addr || '-' }),
                el(
                  'td',
                  { className: 'col-actions' },
                  el(
                    'div',
                    { className: 'toolbar-actions' },
                    el('button', {
                      type: 'button',
                      className: 'btn btn-secondary btn-xs',
                      text: '维护角色',
                      onClick: () => openCharacterDrawer(p.char_id),
                    }),
                    canOperate()
                      ? el('button', {
                          type: 'button',
                          className: 'btn btn-ghost-danger btn-xs',
                          text: '踢下线',
                          onClick: () => openKickPlayerModal(p),
                        })
                      : null
                  )
                )
              );
            })
          );
        }
      }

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
    const onlineFilter = $('accounts-online').value;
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
    if (onlineFilter !== '') {
      params.set('online', onlineFilter);
    }

    try {
      const res = await apiFetch(`/api/accounts?${params.toString()}`);
      const items = res.items || [];
      state.accounts.total = res.total || 0;

      if (items.length === 0) {
        renderEmptyRow(tbody, 10, '未查询到符合条件的游戏账号');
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
              el('td', null, formatVipBadge(acc.vip_level)),
              el('td', null, statusBadge(ACCOUNT_STATUS, acc.status)),
              el(
                'td',
                null,
                acc.is_online
                  ? el(
                      'div',
                      { className: 'online-status-cell' },
                      el('span', { className: 'badge badge-success', text: '在线' }),
                      acc.online_char_name && acc.online_char_id
                        ? el('button', {
                            type: 'button',
                            className: 'btn-link-inline mono',
                            text: acc.online_char_name,
                            onClick: () => openCharacterDrawer(acc.online_char_id),
                          })
                        : null
                    )
                  : el('span', { className: 'badge badge-neutral', text: '离线' })
              ),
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
            const slotContainer = el('td', { colSpan: 10 }, el('span', { className: 'text-muted', text: '正在加载角色槽位...' }));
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
            el(
              'div',
              { className: 'online-status-cell' },
              ch.is_online ? el('span', { className: 'badge badge-success', text: '在线' }) : null,
              statusBadge(CHAR_STATUS, ch.status)
            )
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

  function formatVipBadge(level) {
    const lv = Math.max(0, Math.min(9, Number(level || 0)));
    if (lv <= 0) {
      return el('span', { className: 'badge badge-neutral mono', text: '无' });
    }
    return el('span', { className: 'badge badge-gold mono', text: `V${lv}` });
  }

  function createVipSelect(initialVal) {
    const clamped = Math.max(0, Math.min(9, Number(initialVal || 0)));
    const sel = el('select', { className: 'select mono' });
    sel.appendChild(el('option', { value: '0', text: '0 · 无 VIP', selected: clamped === 0 }));
    for (let lv = 1; lv <= 9; lv++) {
      sel.appendChild(el('option', { value: String(lv), text: `${lv} · V${lv}`, selected: clamped === lv }));
    }
    return sel;
  }

  function openCreateAccountModal() {
    const userInput = el('input', { type: 'text', className: 'input', placeholder: '请输入游戏登录用户名' });
    const pwdInput = el('input', { type: 'password', className: 'input', placeholder: '请输入初始登录密码' });
    const vipSel = createVipSelect(1);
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
        const vip = Number(vipSel.value);
        const status = Number(statusSel.value);
        if (!username || !password) {
          showToast('用户名和初始密码不能为空', 'warning');
          return;
        }
        if (Number.isNaN(vip) || vip < 0 || vip > 9) {
          showToast('VIP 等级必须在 0-9（无 VIP 至 V9）之间', 'warning');
          return;
        }
        saveBtn.disabled = true;
        try {
          await apiFetch('/api/accounts', {
            method: 'POST',
            body: { username, password, vip_level: vip, status },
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
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: 'VIP 等级 (V1-V9)' }), vipSel),
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '初始状态' }), statusSel)
        ),
      ],
      footerNodes: [cancelBtn, saveBtn],
    });
    userInput.focus();
  }

  function openEditAccountModal(acc) {
    const vipSel = createVipSelect(acc.vip_level);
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
        const vip = Number(vipSel.value);
        if (Number.isNaN(vip) || vip < 0 || vip > 9) {
          showToast('VIP 等级必须在 0-9（无 VIP 至 V9）之间', 'warning');
          return;
        }
        saveBtn.disabled = true;
        try {
          await apiFetch(`/api/accounts/${acc.account_id}`, {
            method: 'PATCH',
            body: { vip_level: vip, status: Number(statusSel.value) },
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
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: 'VIP 等级 (V1-V9)' }), vipSel),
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
    const race = $('chars-race').value;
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
    if (race !== '') {
      params.set('race_code', race);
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
      case 'cultivation':
        renderCharCultivationTab(body);
        break;
      case 'inventory':
        renderCharInventoryTab(body);
        break;
      case 'souls':
        renderCharSoulsTab(body);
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

    const overviewBlock = el(
      'div',
      { className: 'section-block' },
      el('h4', { className: 'section-block-title', text: '扩展快照概览（只读）' }),
      el('div', { className: 'pill-strip' }, ...summaryPills.map((t) => el('span', { className: 'info-pill mono', text: t })))
    );

    const curRaceName = RACE_NAMES[ch.race_code] || `种族${ch.race_code}`;
    const curRaceDesc = RACE_DESCRIPTIONS[ch.race_code] || '';
    const curSectName = SECT_NAMES[ch.sect_code] || `门派${ch.sect_code}`;
    const curGenderText = ch.gender === 0 ? '女' : '男';

    const raceSelect = el(
      'select',
      { className: 'select', disabled: !editable },
      ...[1, 2, 3, 4].map((code) =>
        el('option', {
          value: String(code),
          text: `${RACE_NAMES[code]} (${code}) · ${RACE_DESCRIPTIONS[code]}`,
          selected: Number(ch.race_code) === code,
        })
      )
    );

    const raceConvertActions = editable
      ? el(
          'div',
          { className: 'toolbar-actions' },
          el('button', {
            type: 'button',
            className: 'btn btn-primary btn-sm',
            text: '执行转换种族',
            onClick: () => {
              const targetRace = Number(raceSelect.value);
              if (targetRace === Number(ch.race_code)) {
                showToast('角色当前已是该种族，请选择其他目标种族', 'warning');
                return;
              }
              const targetName = RACE_NAMES[targetRace] || `种族${targetRace}`;
              openConfirmModal({
                title: '确认转换角色种族',
                message: `确定将角色「${ch.name} (#${ch.char_id})」从「${curRaceName}」转换为「${targetName}」？转换后将同步更新复合门派编号、外观模型头像并按新种族成长系数重算属性；若角色当前在线，将被强制下线并需重新登录生效。`,
                confirmLabel: '确认转换',
                danger: false,
                onConfirm: async () => {
                  try {
                    const res = await apiFetch(`/api/characters/${ch.char_id}/race`, {
                      method: 'POST',
                      body: { revision: ch.revision, race_code: targetRace },
                    });
                    state.drawer.data.character = res.character || state.drawer.data.character;
                    state.drawer.data.extended = res.extended || state.drawer.data.extended;
                    state.drawer.rawJsonStale = true;
                    showToast(
                      `已将角色种族从「${curRaceName}」转换为「${targetName}」，当前版本 Rev #${state.drawer.data.character.revision}`,
                      'success'
                    );
                    renderDrawerHeader();
                    renderDrawerBody();
                    loadActiveView();
                  } catch (err) {
                    if (err.status === 409) {
                      showToast('乐观锁冲突：角色存档已被其他进程更新，请点击右上角“重载最新存档”后再转换', 'warning', 6500);
                    } else {
                      showToast(err.message || '转换种族失败', 'error');
                    }
                    throw err;
                  }
                },
              });
            },
          })
        )
      : el('p', { className: 'text-muted', text: '当前账号为只读权限，无法执行种族转换。' });

    const curSectDesc = SECT_DESCRIPTIONS[ch.sect_code] || '';
    const equippedWeapon = (ext.equip_items || []).find((it) => Number(it.slot) === 13);
    const equippedWeaponText = equippedWeapon
      ? `${equippedWeapon.name} (Lv.${equippedWeapon.required_level || 0})`
      : '无';

    const sectSelect = el(
      'select',
      { className: 'select', disabled: !editable },
      ...[1, 2, 3, 4, 5, 6, 7, 8].map((code) =>
        el('option', {
          value: String(code),
          text: `${SECT_NAMES[code]} (${code}) · ${SECT_DESCRIPTIONS[code]}`,
          selected: Number(ch.sect_code) === code,
        })
      )
    );

    const weaponScopeSelect = el(
      'select',
      { className: 'select', disabled: !editable },
      el('option', { value: 'equipped_and_bag', text: '已装备武器 + 背包原门派武器（推荐）', selected: true }),
      el('option', { value: 'equipped', text: '仅转换已装备武器' }),
      el('option', { value: 'all', text: '已装备 + 背包 + 仓库原门派武器' }),
      el('option', { value: 'none', text: '仅转门派，不转换武器' })
    );

    const sectConvertActions = editable
      ? el(
          'div',
          { className: 'toolbar-actions' },
          el('button', {
            type: 'button',
            className: 'btn btn-primary btn-sm',
            text: '执行转换门派',
            onClick: () => {
              const targetSect = Number(sectSelect.value);
              const weaponScope = weaponScopeSelect.value;
              if (targetSect === Number(ch.sect_code)) {
                showToast('角色当前已是该门派，请选择其他目标门派', 'warning');
                return;
              }
              const targetName = SECT_NAMES[targetSect] || `门派${targetSect}`;
              const scopeLabel = weaponScopeSelect.options[weaponScopeSelect.selectedIndex]?.text || weaponScope;
              openConfirmModal({
                title: '确认转换角色门派',
                message: `确定将角色「${ch.name} (#${ch.char_id})」从「${curSectName}」转换为「${targetName}」？武器处理范围：${scopeLabel}。转换后将同步门派技能、清理失效技能快捷栏并按目标门派转换武器（保留品质、灵石、附加五维与打造者，跨物理/法术自动映射攻系资质、追加与必中/法怒特效）；若角色当前在线，将被强制下线并需重新登录生效。`,
                confirmLabel: '确认转换',
                danger: false,
                onConfirm: async () => {
                  try {
                    const res = await apiFetch(`/api/characters/${ch.char_id}/sect`, {
                      method: 'POST',
                      body: { revision: ch.revision, sect_code: targetSect, weapon_scope: weaponScope },
                    });
                    state.drawer.data.character = res.character || state.drawer.data.character;
                    state.drawer.data.extended = res.extended || state.drawer.data.extended;
                    state.drawer.rawJsonStale = true;
                    const converted = Array.isArray(res.converted_weapons) ? res.converted_weapons : [];
                    const weaponSummary =
                      converted.length > 0
                        ? `，已转换 ${converted.length} 件武器（${converted.map((w) => `${w.old_name}→${w.new_name}`).join('、')}）`
                        : '';
                    showToast(
                      `已将角色门派从「${curSectName}」转换为「${targetName}」${weaponSummary}，当前版本 Rev #${state.drawer.data.character.revision}`,
                      'success',
                      6500
                    );
                    renderDrawerHeader();
                    renderDrawerBody();
                    loadActiveView();
                  } catch (err) {
                    if (err.status === 409) {
                      showToast('乐观锁冲突：角色存档已被其他进程更新，请点击右上角“重载最新存档”后再转换', 'warning', 6500);
                    } else {
                      showToast(err.message || '转换门派失败', 'error');
                    }
                    throw err;
                  }
                },
              });
            },
          })
        )
      : el('p', { className: 'text-muted', text: '当前账号为只读权限，无法执行门派转换。' });

    const sectConvertBlock = el(
      'div',
      { className: 'section-block' },
      el('h4', { className: 'section-block-title', text: '门派转换' }),
      el('div', {
        className: 'alert alert-info',
        text: `当前门派：${curSectName}${curSectDesc ? ` (${curSectDesc})` : ''} · SectID ${ch.sect_id} · 当前装备武器：${equippedWeaponText}。转换时会同步门派技能、清理失效快捷栏，并按所选范围将武器一并转为目标门派同级武器；在线角色将自动下线，重登即生效。`,
      }),
      el(
        'div',
        { className: 'form-row-2' },
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '目标门派' }), sectSelect),
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '武器转换范围' }), weaponScopeSelect)
      ),
      sectConvertActions
    );

    const raceConvertBlock = el(
      'div',
      { className: 'section-block' },
      el('h4', { className: 'section-block-title', text: '种族转换' }),
      el('div', {
        className: 'alert alert-info',
        text: `当前身份：${curSectName} · ${curRaceName}(${curGenderText}) · SectID ${ch.sect_id} · 模型 ${ch.sprite_id}${curRaceDesc ? ` · ${curRaceDesc}` : ''}。转换后会同步门派种族编号、外观模型头像并按新种族成长系数重算战斗属性；在线角色将自动下线，重登即生效。`,
      }),
      el(
        'div',
        { className: 'form-row-2' },
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '目标种族' }), raceSelect),
        el('div', { className: 'field-group checkbox-align' }, raceConvertActions)
      )
    );

    const genderSelect = el(
      'select',
      { className: 'select', disabled: !editable },
      el('option', { value: '1', text: '男 (1)', selected: Number(ch.gender) === 1 }),
      el('option', { value: '0', text: '女 (0)', selected: Number(ch.gender) === 0 })
    );

    const genderConvertActions = editable
      ? el(
          'div',
          { className: 'toolbar-actions' },
          el('button', {
            type: 'button',
            className: 'btn btn-primary btn-sm',
            text: '执行转换性别',
            onClick: () => {
              const targetGender = Number(genderSelect.value);
              if (targetGender === Number(ch.gender)) {
                showToast('角色当前已是该性别，请选择其他目标性别', 'warning');
                return;
              }
              const targetText = targetGender === 0 ? '女' : '男';
              openConfirmModal({
                title: '确认转换角色性别',
                message: `确定将角色「${ch.name} (#${ch.char_id})」从「${curGenderText}」转换为「${targetText}」？转换后将同步更新对应种族性别的外观模型与头像，已穿戴的不兼容性别限定装备/时装将自动卸下至背包或仓库；若角色当前在线，将被强制下线并需重新登录生效。`,
                confirmLabel: '确认转换',
                danger: false,
                onConfirm: async () => {
                  try {
                    const res = await apiFetch(`/api/characters/${ch.char_id}/gender`, {
                      method: 'POST',
                      body: { revision: ch.revision, gender: targetGender },
                    });
                    state.drawer.data.character = res.character || state.drawer.data.character;
                    state.drawer.data.extended = res.extended || state.drawer.data.extended;
                    state.drawer.rawJsonStale = true;
                    const unequipped = Array.isArray(res.unequipped_items) ? res.unequipped_items : [];
                    const unequipText =
                      unequipped.length > 0
                        ? `，已自动卸下 ${unequipped.length} 件不兼容装备/时装（${unequipped
                            .map((it) => it.name || `#${it.template_id}`)
                            .join('、')}）`
                        : '';
                    showToast(
                      `已将角色性别从「${curGenderText}」转换为「${targetText}」${unequipText}，当前版本 Rev #${state.drawer.data.character.revision}`,
                      'success',
                      6500
                    );
                    renderDrawerHeader();
                    renderDrawerBody();
                    loadActiveView();
                  } catch (err) {
                    if (err.status === 409) {
                      showToast('乐观锁冲突：角色存档已被其他进程更新，请点击右上角“重载最新存档”后再转换', 'warning', 6500);
                    } else {
                      showToast(err.message || '转换性别失败', 'error');
                    }
                    throw err;
                  }
                },
              });
            },
          })
        )
      : el('p', { className: 'text-muted', text: '当前账号为只读权限，无法执行性别转换。' });

    const genderConvertBlock = el(
      'div',
      { className: 'section-block' },
      el('h4', { className: 'section-block-title', text: '性别转换' }),
      el('div', {
        className: 'alert alert-info',
        text: `当前性别：${curGenderText} · 种族：${curRaceName} · 模型 ${ch.sprite_id}。转换后会同步更新对应种族性别的外观模型与头像，并将不兼容的性别限定装备/时装自动卸下至背包或仓库；在线角色将自动下线，重登即生效。`,
      }),
      el(
        'div',
        { className: 'form-row-2' },
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '目标性别' }), genderSelect),
        el('div', { className: 'field-group checkbox-align' }, genderConvertActions)
      )
    );

    const form = el(
      'form',
      { className: 'form-stack' },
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
        ),
        editable
          ? el(
              'div',
              { className: 'toolbar-actions' },
              el('button', {
                type: 'button',
                className: 'btn btn-secondary btn-xs',
                text: '回长安',
                onClick: () => {
                  inputs.map_id.value = '2';
                  inputs.x.value = '41';
                  inputs.y.value = '40';
                },
              })
            )
          : null
      ),
      el(
        'div',
        { className: 'section-block' },
        el('h4', { className: 'section-block-title', text: '潜能与修炼' }),
        el(
          'div',
          { className: 'form-row-2' },
          makeTextField(
            'potential_points',
            '潜能点',
            ext.potential_points ?? 0,
            { type: 'number', mono: true, min: '0', max: String(ext.max_potential_points ?? ch.level) }
          ),
          makeTextField(
            'unassigned_points',
            '自由属性点',
            ext.unassigned_points ?? 0,
            { type: 'number', mono: true, min: '0', max: '32767' }
          )
        ),
        el(
          'div',
          { className: 'form-row-2' },
          makeTextField('cult_attack_level', '攻击修炼', ext.cult_attack_level ?? 0, { type: 'number', mono: true, min: '0', max: '25' }),
          makeTextField('cult_defense_level', '防御修炼', ext.cult_defense_level ?? 0, { type: 'number', mono: true, min: '0', max: '25' })
        ),
        el(
          'div',
          { className: 'form-row-2' },
          makeTextField('cult_mag_def_level', '法防修炼', ext.cult_mag_def_level ?? 0, { type: 'number', mono: true, min: '0', max: '25' }),
          makeTextField('cult_seal_res_level', '抗封修炼', ext.cult_seal_res_level ?? 0, { type: 'number', mono: true, min: '0', max: '25' })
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
      ),
      el(
        'div',
        { className: 'section-block' },
        el('h4', { className: 'section-block-title', text: '精力、荣誉与帮派' }),
        el(
          'div',
          { className: 'form-row-3' },
          makeTextField('stamina', `体力 (上限 ${ext.max_stamina ?? 100})`, ext.stamina ?? 0, { type: 'number', mono: true, min: '0', max: '32767' }),
          makeTextField('vitality_energy', `活力 (上限 ${ext.max_vitality_energy ?? 100})`, ext.vitality_energy ?? 0, { type: 'number', mono: true, min: '0', max: '32767' }),
          makeTextField('guild_name', '帮派名称', ext.guild_name || '', { maxLength: '24' })
        ),
        el(
          'div',
          { className: 'form-row-2' },
          makeTextField('sect_contribution', '门贡', ext.sect_contribution ?? 0, { type: 'number', mono: true, min: '0' }),
          makeTextField('guild_contribution', '帮贡', ext.guild_contribution ?? 0, { type: 'number', mono: true, min: '0' })
        ),
        el(
          'div',
          { className: 'form-row-3' },
          makeTextField('popularity', '人气(功德)', ext.popularity ?? 0, { type: 'number', mono: true, min: '0' }),
          makeTextField('chivalry_points', '侠义值', ext.chivalry_points ?? 0, { type: 'number', mono: true, min: '0' }),
          makeTextField('arena_points', '擂台积分', ext.arena_points ?? 0, { type: 'number', mono: true, min: '0' })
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
          ['potential_points', ext.potential_points || 0],
          ['unassigned_points', ext.unassigned_points || 0],
          ['cult_attack_level', ext.cult_attack_level || 0],
          ['cult_defense_level', ext.cult_defense_level || 0],
          ['cult_mag_def_level', ext.cult_mag_def_level || 0],
          ['cult_seal_res_level', ext.cult_seal_res_level || 0],
          ['stamina', ext.stamina || 0],
          ['vitality_energy', ext.vitality_energy || 0],
          ['sect_contribution', ext.sect_contribution || 0],
          ['guild_contribution', ext.guild_contribution || 0],
          ['popularity', ext.popularity || 0],
          ['chivalry_points', ext.chivalry_points || 0],
          ['arena_points', ext.arena_points || 0],
        ];
        const strFields = [
          ['name', ch.name || ''],
          ['title', ext.title || ''],
          ['realm_badge', ext.realm_badge || ''],
          ['guild_name', ext.guild_name || ''],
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
          'potential_points',
          'unassigned_points',
          'cult_attack_level',
          'cult_defense_level',
          'cult_mag_def_level',
          'cult_seal_res_level',
          'stamina',
          'vitality_energy',
          'sect_contribution',
          'guild_contribution',
          'popularity',
          'chivalry_points',
          'arena_points',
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
          if (key === 'potential_points') {
            const effLevel = parseOptionalInt(inputs.level.value) || Number(ch.level || 1);
            if (parsed > effLevel) {
              showToast(`当前 ${effLevel} 级潜能点不能超过上限 ${effLevel}`, 'warning');
              return;
            }
          }
          if (
            (key === 'cult_attack_level' ||
              key === 'cult_defense_level' ||
              key === 'cult_mag_def_level' ||
              key === 'cult_seal_res_level') &&
            parsed > 25
          ) {
            showToast('修炼等级必须在 0 至 25 之间', 'warning');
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

    body.replaceChildren(
      el('div', { className: 'form-stack' }, overviewBlock, sectConvertBlock, raceConvertBlock, genderConvertBlock, form)
    );
  }

  function renderCharCultivationTab(body) {
    const ch = state.drawer.data.character;
    const ext = state.drawer.data.extended || {};
    const editable = canOperate();
    const tongxiuList = Array.isArray(ext.tongxiu_skills) ? ext.tongxiu_skills : [];
    const sectSkillList = Array.isArray(ext.sect_skills) ? ext.sect_skills : [];

    const summaryBlock = el(
      'div',
      { className: 'section-block' },
      el('h4', { className: 'section-block-title', text: '修炼与实力概览' }),
      el(
        'div',
        { className: 'kv-grid' },
        el('div', { className: 'kv-item' }, el('span', { className: 'kv-key', text: '普通修炼实力' }), el('span', { className: 'kv-val mono', text: String(ext.normal_cultivation_power ?? 0) })),
        el('div', { className: 'kv-item' }, el('span', { className: 'kv-key', text: '综合实力' }), el('span', { className: 'kv-val mono', text: String(ext.power_grand_total ?? 0) })),
        el('div', { className: 'kv-item' }, el('span', { className: 'kv-key', text: '当前等级' }), el('span', { className: 'kv-val mono', text: `Lv.${ch.level}` })),
        el('div', { className: 'kv-item' }, el('span', { className: 'kv-key', text: '体力 / 活力上限' }), el('span', { className: 'kv-val mono', text: `${ext.max_stamina ?? 100} / ${ext.max_vitality_energy ?? 100}` }))
      )
    );

    const cultInputs = {};
    const tongxiuInputs = {};
    const sectSkillInputs = {};

    const makeNumField = (labelText, value, maxVal, hintText) => {
      const inp = el('input', {
        type: 'number',
        className: 'input mono',
        min: '0',
        max: String(maxVal),
        value: String(value ?? 0),
        disabled: !editable,
      });
      const lbl = hintText
        ? el('label', { className: 'field-label', text: `${labelText} (${hintText})` })
        : el('label', { className: 'field-label', text: `${labelText} (0-${maxVal})` });
      return { inp, node: el('div', { className: 'field-group' }, lbl, inp) };
    };

    const form = el('form', { className: 'form-stack', noValidate: true });

    const baseCultFields = [
      ['cult_attack_level', '攻击修炼', ext.cult_attack_level ?? 0],
      ['cult_defense_level', '防御修炼', ext.cult_defense_level ?? 0],
      ['cult_mag_def_level', '法防修炼', ext.cult_mag_def_level ?? 0],
      ['cult_seal_res_level', '抗封修炼', ext.cult_seal_res_level ?? 0],
    ];
    const petCultFields = [
      ['pet_cult_attack_level', '宠物攻法', ext.pet_cult_attack_level ?? 0],
      ['pet_cult_defense_level', '宠物物防', ext.pet_cult_defense_level ?? 0],
      ['pet_cult_mag_def_level', '宠物法防', ext.pet_cult_mag_def_level ?? 0],
      ['pet_cult_seal_res_level', '宠物抗封', ext.pet_cult_seal_res_level ?? 0],
    ];

    const baseCultGrid = el('div', { className: 'form-row-2' });
    for (const [k, label, val] of baseCultFields) {
      const f = makeNumField(label, val, 25);
      cultInputs[k] = f.inp;
      baseCultGrid.appendChild(f.node);
    }
    const petCultGrid = el('div', { className: 'form-row-2' });
    for (const [k, label, val] of petCultFields) {
      const f = makeNumField(label, val, 25);
      cultInputs[k] = f.inp;
      petCultGrid.appendChild(f.node);
    }
    form.appendChild(
      el(
        'div',
        { className: 'section-block' },
        el('h4', { className: 'section-block-title', text: '基础修炼与宠物修炼 (0-25)' }),
        baseCultGrid,
        petCultGrid
      )
    );

    const buildTongXiuSection = (title, items) => {
      if (items.length === 0) return null;
      const grid = el('div', { className: 'form-row-2' });
      for (const sk of items) {
        const f = makeNumField(sk.name, sk.level, sk.max_level, `上限${sk.max_level}/当前可学${sk.effective_cap}`);
        f.node.title = sk.effect_desc || '';
        tongxiuInputs[sk.name] = { inp: f.inp, meta: sk };
        grid.appendChild(f.node);
      }
      return el('div', { className: 'section-block' }, el('h4', { className: 'section-block-title', text: title }), grid);
    };

    const normalTX = tongxiuList.filter((s) => s.category === 'tongxiu');
    const equipTX = tongxiuList.filter((s) => s.category === 'equip_pct');
    const lifeTX = tongxiuList.filter((s) => s.category === 'life');

    if (editable) {
      const quickBar = el(
        'div',
        { className: 'toolbar-actions' },
        el('button', {
          type: 'button',
          className: 'btn btn-secondary btn-xs',
          text: '通修按当前等级上限',
          onClick: () => {
            for (const entry of Object.values(tongxiuInputs)) {
              entry.inp.value = String(entry.meta.effective_cap ?? 0);
            }
          },
        }),
        el('button', {
          type: 'button',
          className: 'btn btn-secondary btn-xs',
          text: '通修与生活一键满级',
          onClick: () => {
            for (const entry of Object.values(tongxiuInputs)) {
              entry.inp.value = String(entry.meta.max_level ?? 0);
            }
          },
        }),
        el('button', {
          type: 'button',
          className: 'btn btn-ghost btn-xs',
          text: '清空全部通修',
          onClick: () => {
            for (const entry of Object.values(tongxiuInputs)) {
              entry.inp.value = '0';
            }
          },
        }),
        el('button', {
          type: 'button',
          className: 'btn btn-secondary btn-xs',
          text: '本门技能一键满级',
          onClick: () => {
            for (const entry of Object.values(sectSkillInputs)) {
              entry.inp.value = String(entry.meta.max_level ?? 0);
            }
          },
        })
      );
      form.appendChild(quickBar);
    }

    const normalSec = buildTongXiuSection('普通通修 (0-150，每5级+1实力)', normalTX);
    const equipSec = buildTongXiuSection('装备强化通修 (0-12，每级+1实力)', equipTX);
    const lifeSec = buildTongXiuSection('生活修炼 (健身/养生 0-120，不加实力)', lifeTX);
    if (normalSec) form.appendChild(normalSec);
    if (equipSec) form.appendChild(equipSec);
    if (lifeSec) form.appendChild(lifeSec);

    if (sectSkillList.length > 0) {
      const mjGrid = el('div', { className: 'form-row-2' });
      const mxGrid = el('div', { className: 'form-row-2' });
      for (const sk of sectSkillList) {
        const f = makeNumField(sk.name, sk.level, sk.max_level);
        sectSkillInputs[sk.name] = { inp: f.inp, meta: sk };
        if (sk.tab === 'menxiu') {
          mxGrid.appendChild(f.node);
        } else {
          mjGrid.appendChild(f.node);
        }
      }
      form.appendChild(
        el(
          'div',
          { className: 'section-block' },
          el('h4', { className: 'section-block-title', text: '本门派技能（门技 / 门修）' }),
          mjGrid.children.length > 0 ? el('div', { className: 'field-hint', text: '门技' }) : null,
          mjGrid.children.length > 0 ? mjGrid : null,
          mxGrid.children.length > 0 ? el('div', { className: 'field-hint', text: '门修' }) : null,
          mxGrid.children.length > 0 ? mxGrid : null
        )
      );
    }

    if (editable) {
      const saveBtn = el('button', { type: 'submit', className: 'btn btn-primary', text: `保存修炼与技能修改（基于 Rev #${ch.revision}）` });
      form.appendChild(el('div', { className: 'toolbar-actions' }, saveBtn));

      form.addEventListener('submit', async (evt) => {
        evt.preventDefault();
        const payload = { revision: ch.revision };
        let changedCount = 0;

        for (const [k, , origVal] of [...baseCultFields, ...petCultFields]) {
          const parsed = parseOptionalInt(cultInputs[k].value);
          if (parsed === null || Number.isNaN(parsed) || parsed < 0 || parsed > 25) {
            showToast(`${k} 必须在 0 至 25 之间`, 'warning');
            return;
          }
          if (parsed !== Number(origVal ?? 0)) {
            payload[k] = parsed;
            changedCount++;
          }
        }

        const tongxiuPatch = {};
        for (const [name, entry] of Object.entries(tongxiuInputs)) {
          const parsed = parseOptionalInt(entry.inp.value);
          if (parsed === null || Number.isNaN(parsed) || parsed < 0 || parsed > Number(entry.meta.max_level)) {
            showToast(`${name} 等级必须在 0 至 ${entry.meta.max_level} 之间`, 'warning');
            return;
          }
          if (parsed !== Number(entry.meta.level ?? 0)) {
            tongxiuPatch[name] = parsed;
            changedCount++;
          }
        }
        if (Object.keys(tongxiuPatch).length > 0) {
          payload.tongxiu_levels = tongxiuPatch;
        }

        const sectPatch = {};
        for (const [name, entry] of Object.entries(sectSkillInputs)) {
          const parsed = parseOptionalInt(entry.inp.value);
          if (parsed === null || Number.isNaN(parsed) || parsed < 0 || parsed > Number(entry.meta.max_level)) {
            showToast(`${name} 等级必须在 0 至 ${entry.meta.max_level} 之间`, 'warning');
            return;
          }
          if (parsed !== Number(entry.meta.level ?? 0)) {
            sectPatch[name] = parsed;
            changedCount++;
          }
        }
        if (Object.keys(sectPatch).length > 0) {
          payload.sect_skill_levels = sectPatch;
        }

        if (changedCount === 0) {
          showToast('未检测到修炼或技能变更', 'info');
          return;
        }

        saveBtn.disabled = true;
        try {
          const res = await apiFetch(`/api/characters/${ch.char_id}/cultivation`, {
            method: 'POST',
            body: payload,
          });
          state.drawer.data.character = res.character || state.drawer.data.character;
          state.drawer.data.extended = res.extended || state.drawer.data.extended;
          state.drawer.rawJsonStale = true;
          showToast(`已保存 ${changedCount} 项修炼/技能变更，当前 Rev #${state.drawer.data.character.revision}`, 'success');
          renderDrawerHeader();
          renderDrawerBody();
          loadActiveView();
        } catch (err) {
          if (err.status === 409) {
            showToast('乐观锁冲突：角色存档已被更新，请点击右上角“重载最新存档”后再修改', 'warning', 6500);
          } else {
            showToast(err.message || '保存修炼与技能失败', 'error');
          }
        } finally {
          saveBtn.disabled = false;
        }
      });
    }

    body.replaceChildren(el('div', { className: 'form-stack' }, summaryBlock, form));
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

  const FEATHER_TIER_NAMES = {
    1: '初级',
    2: '中级',
    3: '高级',
    4: '仙级',
    5: '神级',
  };

  let featherMetaCache = null;

  async function fetchFeatherMeta() {
    if (featherMetaCache) {
      return featherMetaCache;
    }
    const meta = await apiFetch('/api/catalog/feathers');
    featherMetaCache = meta;
    return meta;
  }

  let fabaoMetaCache = null;

  async function fetchFabaoMeta() {
    if (fabaoMetaCache) {
      return fabaoMetaCache;
    }
    const meta = await apiFetch('/api/catalog/fabaos');
    fabaoMetaCache = meta;
    return meta;
  }

  let gemMetaCache = null;

  async function fetchGemMeta() {
    if (gemMetaCache) {
      return gemMetaCache;
    }
    const meta = await apiFetch('/api/catalog/gems');
    gemMetaCache = meta;
    return meta;
  }

  let soulMetaCache = null;

  async function fetchSoulMeta() {
    if (soulMetaCache) {
      return soulMetaCache;
    }
    const meta = await apiFetch('/api/catalog/souls');
    soulMetaCache = meta;
    return meta;
  }

  function formatEquipSummary(item) {
    if (!item) {
      return '-';
    }
    if (item.is_fabao) {
      const parts = [];
      if (item.quality) {
        parts.push(QUALITY_NAMES[item.quality] || `Q${item.quality}`);
      }
      if (item.fabao_tier) {
        parts.push(`${item.fabao_tier}阶/${item.required_level || 0}级`);
      } else if (item.required_level) {
        parts.push(`${item.required_level}级`);
      }
      if (item.fabao_append_level > 0) {
        parts.push(`追加+${item.fabao_append_level}`);
      }
      if (item.fabao_skill_name) {
        parts.push(`特技:${item.fabao_skill_name}`);
      }
      if (item.socket_count > 0) {
        parts.push(`孔${item.socket_count}${item.inlaid_count ? `(嵌${item.inlaid_count})` : ''}`);
      }
      if (Array.isArray(item.inlaid_gems) && item.inlaid_gems.length > 0) {
        parts.push(`石[${item.inlaid_gems.map((g) => `${g.slot_index}:${g.name || g.template_id}`).join(',')}]`);
      }
      if (Array.isArray(item.fabao_effect_texts) && item.fabao_effect_texts.length > 0) {
        parts.push(`祭宝[${item.fabao_effect_texts.join('、')}]`);
      }
      if (Array.isArray(item.fabao_random_texts) && item.fabao_random_texts.length > 0) {
        parts.push(`随机[${item.fabao_random_texts.join('、')}]`);
      }
      const statText = formatFabaoStats(item.fabao_stats);
      if (statText) {
        parts.push(statText);
      }
      if (item.creator_name) {
        parts.push(`铸:${item.creator_name}`);
      }
      return parts.length > 0 ? parts.join(' · ') : '-';
    }
    if (item.is_feather) {
      const fParts = [];
      if (item.feather_tier) {
        fParts.push(FEATHER_TIER_NAMES[item.feather_tier] || `T${item.feather_tier}`);
      }
      if (item.quality) {
        fParts.push(QUALITY_NAMES[item.quality] || `Q${item.quality}`);
      }
      if (Array.isArray(item.qualifications) && item.qualifications.length > 0) {
        const q0 = item.qualifications[0];
        fParts.push(`资质:${q0.tier_name}${q0.percent}%`);
      }
      const attrText = formatFeatherStats(item.feather_stats);
      if (attrText) {
        fParts.push(attrText);
      }
      if (item.creator_name) {
        fParts.push(`铸:${item.creator_name}`);
      }
      return fParts.length > 0 ? fParts.join(' · ') : '-';
    }
    if (item.is_costume) {
      const cParts = ['时装', '仙品'];
      if (item.bonus_points) {
        const bp = item.bonus_points;
        const bList = [];
        if (bp.strength) bList.push(`力${bp.strength}`);
        if (bp.defense) bList.push(`防${bp.defense}`);
        if (bp.vitality) bList.push(`体${bp.vitality}`);
        if (bp.intellect) bList.push(`智${bp.intellect}`);
        if (bp.agility) bList.push(`敏${bp.agility}`);
        if (bList.length > 0) {
          cParts.push(bList.join('/'));
        }
      }
      if (item.creator_name) {
        cParts.push(`铸:${item.creator_name}`);
      }
      return cParts.join(' · ');
    }
    if (item.type !== 'equip' && !item.quality && !item.socket_count && !item.append_level) {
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
      const allSame = item.qualifications.every((q) => q.tier_name === q0.tier_name && Number(q.percent) === Number(q0.percent));
      if (allSame) {
        parts.push(`资质:${q0.tier_name}${q0.percent}%`);
      } else {
        const qList = item.qualifications.map((q) => `${q.stat_name || q.stat_key}${q.tier_name}${q.percent}%`);
        parts.push(`资质:${qList.join('/')}`);
      }
    }
    if (item.append_level > 0) {
      const aName = APPEND_STAT_NAMES[item.append_stat_key] || item.append_stat_key || '追加';
      parts.push(`${aName}+${item.append_level}`);
    }
    if (Array.isArray(item.special_effect_names) && item.special_effect_names.length > 0) {
      parts.push(`特效: ${item.special_effect_names.join('、')}`);
    }
    if (item.socket_count > 0 || item.is_wing) {
      parts.push(`孔${item.socket_count || 0}${item.inlaid_count ? `(嵌${item.inlaid_count})` : ''}`);
    }
    if (item.is_wing && Array.isArray(item.inlaid_feathers) && item.inlaid_feathers.length > 0) {
      const fNames = item.inlaid_feathers.map((f) => {
        const shortName = (f.name || '').replace(/之羽$/, '');
        return `${f.slot_index}:${shortName || f.template_id}`;
      });
      parts.push(`羽[${fNames.join(',')}]`);
    } else if (!item.is_wing && Array.isArray(item.inlaid_gems) && item.inlaid_gems.length > 0) {
      const gNames = item.inlaid_gems.map((g) => `${g.slot_index}:${g.name || g.template_id}`);
      parts.push(`石[${gNames.join(',')}]`);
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

  function createFeatherConfigEditor({ templateId, initialItem = null, includeBind = false }) {
    const root = el('div', { className: 'equip-editor' });
    let currentMeta = null;
    let controls = null;

    function buildForm(meta) {
      currentMeta = meta;
      const firstQual = initialItem && Array.isArray(initialItem.qualifications) && initialItem.qualifications.length > 0
        ? initialItem.qualifications[0]
        : null;
      const initTplId = Number((initialItem && initialItem.template_id) || templateId);
      const initTier = Number((initialItem && initialItem.feather_tier) || 5);
      const initQual = Number((initialItem && initialItem.quality) || 5);
      const initQualTier = firstQual ? firstQual.tier_name : '完美';
      const initQualPct = firstQual ? firstQual.percent : 20;

      const tplSel = el('select', { className: 'select' });
      for (const tpl of meta.templates || []) {
        tplSel.appendChild(
          el('option', {
            value: tpl.template_id,
            text: `${tpl.name} (${formatFeatherStats(tpl.base_stats)})`,
            selected: tpl.template_id === initTplId,
          })
        );
      }

      const tierSel = el('select', { className: 'select' });
      for (const t of meta.tiers || []) {
        tierSel.appendChild(
          el('option', {
            value: t.tier,
            text: `${t.tier} · ${t.name} (${t.scale_pct}%)`,
            selected: t.tier === initTier,
          })
        );
      }

      const qualSel = el('select', { className: 'select' });
      for (const q of meta.qualities || []) {
        qualSel.appendChild(
          el('option', {
            value: q.quality,
            text: `${q.quality} · ${q.name} (${q.pct}%)`,
            selected: q.quality === initQual,
          })
        );
      }

      const qTierSel = el('select', { className: 'select' });
      for (const qt of meta.qual_tiers || []) {
        qTierSel.appendChild(
          el('option', {
            value: qt.name,
            text: `${qt.name} (${qt.min}%-${qt.max}%)`,
            selected: qt.name === initQualTier,
          })
        );
      }
      const findTier = (name) => (meta.qual_tiers || []).find((qt) => qt.name === name) || { min: 5, max: 20 };
      const initQT = findTier(qTierSel.value);
      const qPctInput = el('input', {
        type: 'number',
        className: 'input mono',
        min: String(initQT.min),
        max: String(initQT.max),
        value: String(Math.max(initQT.min, Math.min(initQT.max, Number(initQualPct || initQT.max)))),
      });
      qTierSel.addEventListener('change', () => {
        const qt = findTier(qTierSel.value);
        qPctInput.min = String(qt.min);
        qPctInput.max = String(qt.max);
        const cur = Number(qPctInput.value);
        if (Number.isNaN(cur) || cur < qt.min || cur > qt.max) {
          qPctInput.value = String(qt.max);
        }
      });

      const creatorInput = el('input', {
        type: 'text',
        className: 'input',
        maxLength: '24',
        value: (initialItem && initialItem.creator_name) || '',
        placeholder: '可选，最多 24 字符',
      });

      const head = el(
        'div',
        { className: 'equip-editor-head' },
        el('span', { className: 'equip-editor-title', text: '成品羽毛属性配置' }),
        el('span', { className: 'equip-meta-summary', text: '成色 1-5 · 品质 2-5 · 资质 5%-20%' })
      );

      const rows = [
        head,
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '羽毛种类' }), tplSel),
        el(
          'div',
          { className: 'form-row-2' },
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '成色 (1-5)' }), tierSel),
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '品质 (2-5)' }), qualSel)
        ),
        el(
          'div',
          { className: 'form-row-2' },
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '资质档位' }), qTierSel),
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '资质百分比 (%)' }), qPctInput)
        ),
      ];

      let bindCheckbox = null;
      if (includeBind) {
        bindCheckbox = el('input', { type: 'checkbox', checked: Boolean(initialItem && initialItem.is_bind) });
        rows.push(
          el(
            'div',
            { className: 'form-row-2' },
            el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '打造者' }), creatorInput),
            el('div', { className: 'field-group checkbox-align' }, el('label', { className: 'checkbox-label' }, bindCheckbox, el('span', { text: '绑定物品' })))
          )
        );
      } else {
        rows.push(el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '打造者' }), creatorInput));
      }

      controls = { tplSel, tierSel, qualSel, qTierSel, qPctInput, creatorInput, bindCheckbox };
      root.replaceChildren(...rows);
    }

    root.replaceChildren(el('div', { className: 'field-hint', text: '正在加载羽毛配置...' }));
    fetchFeatherMeta()
      .then(buildForm)
      .catch((err) => {
        root.replaceChildren(el('div', { className: 'alert alert-danger', text: err.message || '加载羽毛配置失败' }));
      });

    return {
      root,
      getResult() {
        if (!currentMeta || !controls) {
          return { error: '羽毛配置尚未加载完成' };
        }
        const tplId = Number(controls.tplSel.value);
        const tier = Number(controls.tierSel.value);
        const qual = Number(controls.qualSel.value);
        const qTier = controls.qTierSel.value;
        const qt = (currentMeta.qual_tiers || []).find((x) => x.name === qTier);
        const qPct = Number(controls.qPctInput.value);
        if (Number.isNaN(tier) || tier < 1 || tier > 5) {
          return { error: '羽毛成色必须在 1-5 之间' };
        }
        if (Number.isNaN(qual) || qual < 2 || qual > 5) {
          return { error: '成品羽毛品质必须在 2-5 之间' };
        }
        if (!qt || Number.isNaN(qPct) || qPct < qt.min || qPct > qt.max) {
          return { error: `资质「${qTier}」百分比必须在 ${qt ? qt.min : 5}%-${qt ? qt.max : 20}% 之间` };
        }
        const spec = {
          template_id: tplId,
          feather_tier: tier,
          quality: qual,
          qual_tier: qTier,
          qual_percent: qPct,
          creator_name: controls.creatorInput.value.trim(),
        };
        if (controls.bindCheckbox) {
          spec.bind = controls.bindCheckbox.checked;
        }
        return { templateId: tplId, spec };
      },
    };
  }

  function createFabaoConfigEditor({ templateId, initialItem = null, includeBind = false }) {
    const root = el('div', { className: 'equip-editor' });
    let currentMeta = null;
    let controls = null;

    function resolveInitialTemplateId(meta) {
      const list = meta.templates || [];
      if (list.length === 0) {
        return Number(templateId || 0);
      }
      const wantName = initialItem && initialItem.name ? String(initialItem.name) : '';
      if (wantName) {
        const byName = list.find((t) => t.name === wantName);
        if (byName) {
          return byName.template_id;
        }
      }
      const rawId = Number((initialItem && initialItem.template_id) || templateId || 0);
      const exact = list.find((t) => Number(t.template_id) === rawId);
      if (exact) {
        return exact.template_id;
      }
      const unsigned = rawId < 0 ? rawId + 4294967296 : rawId;
      if (unsigned >= 2700000000 && unsigned <= 2799999999) {
        const kindIdx = Math.floor((unsigned % 1000000) / 100000);
        const byKind = list.find((t) => Number(t.kind_index) === kindIdx);
        if (byKind) {
          return byKind.template_id;
        }
      }
      return list[0].template_id;
    }

    function buildForm(meta, gemMeta) {
      currentMeta = meta;
      const initTplId = resolveInitialTemplateId(meta);
      const initTpl = (meta.templates || []).find((t) => Number(t.template_id) === initTplId) || null;
      const initQuality = Number((initialItem && initialItem.quality) || 5);
      const initTier = Number((initialItem && initialItem.fabao_tier) || 20);
      const initAppend = Number((initialItem && initialItem.fabao_append_level) || 0);
      const initSkillId = Number((initialItem && initialItem.fabao_skill_id) || (initTpl && initTpl.default_skill_id) || 0);
      const initSocketCount = Number((initialItem && initialItem.socket_count) || 0);

      const tplSel = el('select', { className: 'select' });
      for (const tpl of meta.templates || []) {
        tplSel.appendChild(
          el('option', {
            value: tpl.template_id,
            text: tpl.name,
            selected: Number(tpl.template_id) === initTplId,
          })
        );
      }

      const tierSel = el('select', { className: 'select' });
      for (const tr of meta.tiers || []) {
        tierSel.appendChild(
          el('option', {
            value: tr.tier,
            text: `${tr.tier}阶 · ${tr.required_level}级 (仙品血${tr.base_max_hp})`,
            selected: Number(tr.tier) === initTier,
          })
        );
      }

      const qualSel = el('select', { className: 'select' });
      for (const q of meta.qualities || []) {
        qualSel.appendChild(
          el('option', {
            value: q.quality,
            text: `${q.quality} · ${q.name}`,
            selected: Number(q.quality) === initQuality,
          })
        );
      }

      const appendInput = el('input', {
        type: 'number',
        className: 'input mono',
        min: '0',
        max: String(meta.max_append_level || 120),
        value: String(initAppend),
      });

      const skillSel = el('select', { className: 'select' });
      for (const sk of meta.skills || []) {
        skillSel.appendChild(
          el('option', {
            value: sk.skill_id,
            text: `${sk.name} — ${sk.description}`,
            selected: Number(sk.skill_id) === initSkillId,
          })
        );
      }

      const socketSel = el('select', { className: 'select' });
      const maxSockets = Number(meta.max_sockets || 6);
      for (let i = 0; i <= maxSockets; i += 1) {
        socketSel.appendChild(
          el('option', { value: i, text: `${i} 孔`, selected: i === initSocketCount })
        );
      }

      const existingGemBySlot = {};
      if (initialItem && Array.isArray(initialItem.inlaid_gems)) {
        for (const g of initialItem.inlaid_gems) {
          existingGemBySlot[Number(g.slot_index)] = Number(g.template_id);
        }
      }
      const gemRows = [];
      const gemHost = el('div', { className: 'form-stack' });
      const gemTpls = (gemMeta && gemMeta.templates) || [];
      for (let slotIdx = 1; slotIdx <= maxSockets; slotIdx += 1) {
        const gSel = el('select', { className: 'select' }, el('option', { value: '0', text: '空槽' }));
        for (const g of gemTpls) {
          gSel.appendChild(
            el('option', {
              value: g.template_id,
              text: `${g.name} (${g.stat_name}+${g.value})`,
              selected: existingGemBySlot[slotIdx] === Number(g.template_id),
            })
          );
        }
        const rowNode = el(
          'div',
          { className: 'form-row-2' },
          el('span', { className: 'field-hint', text: `凹槽 ${slotIdx} 灵石` }),
          gSel
        );
        gemRows.push({ slotIndex: slotIdx, sel: gSel, rowNode });
        gemHost.appendChild(rowNode);
      }
      const syncGemVisibility = () => {
        const sc = Number(socketSel.value || 0);
        for (const row of gemRows) {
          row.rowNode.classList.toggle('hidden', row.slotIndex > sc);
          if (row.slotIndex > sc) {
            row.sel.value = '0';
          }
        }
      };
      socketSel.addEventListener('change', syncGemVisibility);
      syncGemVisibility();

      const effectRows = [];
      const effectsListHost = el('div', { className: 'form-stack' });
      const maxEffects = Number(meta.max_effects || 4);
      const effectKindMap = {};
      for (const ek of meta.effect_kinds || []) {
        effectKindMap[ek.kind] = ek;
      }

      const addEffectBtn = el('button', { type: 'button', className: 'btn btn-secondary btn-xs', text: '+ 添加祭宝特效' });
      const syncAddEffectBtn = () => {
        addEffectBtn.disabled = effectRows.length >= maxEffects;
      };
      const addEffectRow = (entry = null) => {
        if (effectRows.length >= maxEffects) {
          return;
        }
        const kindSel = el('select', { className: 'select' });
        const initKind = (entry && entry.kind) || ((meta.effect_kinds && meta.effect_kinds[0] && meta.effect_kinds[0].kind) || '');
        for (const ek of meta.effect_kinds || []) {
          kindSel.appendChild(el('option', { value: ek.kind, text: ek.label, selected: ek.kind === initKind }));
        }
        const sectSel = el('select', { className: 'select' });
        const initSect = Number((entry && entry.target_sect) || 1);
        for (const sc of meta.sects || []) {
          sectSel.appendChild(el('option', { value: sc.sect_code, text: sc.name, selected: Number(sc.sect_code) === initSect }));
        }
        const pctInput = el('input', {
          type: 'number',
          className: 'input mono',
          min: '1',
          max: '50',
          step: '0.5',
          value: String(entry && entry.value_bp ? Number(entry.value_bp) / 100 : 3),
        });
        const updateSectVisible = () => {
          const def = effectKindMap[kindSel.value];
          const needs = Boolean(def && def.needs_sect);
          sectSel.disabled = !needs;
          sectSel.classList.toggle('hidden', !needs);
        };
        kindSel.addEventListener('change', updateSectVisible);
        updateSectVisible();
        const rec = { kindSel, sectSel, pctInput, node: null };
        const rmBtn = el('button', {
          type: 'button',
          className: 'btn btn-ghost-danger btn-xs',
          text: '删除',
          onClick: () => {
            const idx = effectRows.indexOf(rec);
            if (idx >= 0) {
              effectRows.splice(idx, 1);
            }
            rec.node.remove();
            syncAddEffectBtn();
          },
        });
        rec.node = el('div', { className: 'form-row-4' }, kindSel, sectSel, pctInput, rmBtn);
        effectRows.push(rec);
        effectsListHost.appendChild(rec.node);
        syncAddEffectBtn();
      };
      addEffectBtn.addEventListener('click', () => addEffectRow(null));
      if (initialItem && Array.isArray(initialItem.fabao_effects)) {
        for (const eff of initialItem.fabao_effects) {
          addEffectRow(eff);
        }
      }

      const randomRows = [];
      const randomListHost = el('div', { className: 'form-stack' });
      const maxRandom = Number(meta.max_random_effects || 2);
      const addRandomBtn = el('button', { type: 'button', className: 'btn btn-secondary btn-xs', text: '+ 添加随机特效' });
      const syncAddRandomBtn = () => {
        addRandomBtn.disabled = randomRows.length >= maxRandom;
      };
      const addRandomRow = (entry = null) => {
        if (randomRows.length >= maxRandom) {
          return;
        }
        const kindSel = el('select', { className: 'select' });
        const initKind = (entry && entry.kind) || ((meta.random_effect_kinds && meta.random_effect_kinds[0] && meta.random_effect_kinds[0].kind) || '');
        for (const rk of meta.random_effect_kinds || []) {
          kindSel.appendChild(el('option', { value: rk.kind, text: rk.label, selected: rk.kind === initKind }));
        }
        const pctInput = el('input', {
          type: 'number',
          className: 'input mono',
          min: '1',
          max: '50',
          step: '0.5',
          value: String(entry && entry.value_bp ? Number(entry.value_bp) / 100 : 5),
        });
        const rec = { kindSel, pctInput, node: null };
        const rmBtn = el('button', {
          type: 'button',
          className: 'btn btn-ghost-danger btn-xs',
          text: '删除',
          onClick: () => {
            const idx = randomRows.indexOf(rec);
            if (idx >= 0) {
              randomRows.splice(idx, 1);
            }
            rec.node.remove();
            syncAddRandomBtn();
          },
        });
        rec.node = el('div', { className: 'form-row-3' }, kindSel, pctInput, rmBtn);
        randomRows.push(rec);
        randomListHost.appendChild(rec.node);
        syncAddRandomBtn();
      };
      addRandomBtn.addEventListener('click', () => addRandomRow(null));
      if (initialItem && Array.isArray(initialItem.fabao_random_effects)) {
        for (const eff of initialItem.fabao_random_effects) {
          addRandomRow(eff);
        }
      }

      const creatorInput = el('input', {
        type: 'text',
        className: 'input',
        maxLength: '24',
        value: (initialItem && initialItem.creator_name) || '',
        placeholder: '可选，最多 24 字符',
      });

      const head = el(
        'div',
        { className: 'equip-editor-head' },
        el('span', { className: 'equip-editor-title', text: '成品法宝参数配置' }),
        el('span', { className: 'equip-meta-summary', text: `1-25阶 · 品质1-5 · 追加0-${meta.max_append_level || 120} · 开孔0-${maxSockets}` })
      );

      const rows = [
        head,
        el(
          'div',
          { className: 'form-row-2' },
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '法宝种类' }), tplSel),
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '阶数与等级' }), tierSel)
        ),
        el(
          'div',
          { className: 'form-row-3' },
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '品质 (1-5)' }), qualSel),
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: `追加等级 (0-${meta.max_append_level || 120})` }), appendInput),
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '凹槽开孔数' }), socketSel)
        ),
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '祭宝特技' }), skillSel),
        gemHost,
        el(
          'div',
          { className: 'field-group' },
          el(
            'div',
            { className: 'toolbar-between' },
            el('label', { className: 'field-label', text: `祭宝特效 (最多 ${maxEffects} 条，留空保持当前/清空)` }),
            addEffectBtn
          ),
          effectsListHost
        ),
        el(
          'div',
          { className: 'field-group' },
          el(
            'div',
            { className: 'toolbar-between' },
            el('label', { className: 'field-label', text: `随机特效 (最多 ${maxRandom} 条，单位 %)` }),
            addRandomBtn
          ),
          randomListHost
        ),
      ];

      let bindCheckbox = null;
      if (includeBind) {
        bindCheckbox = el('input', { type: 'checkbox', checked: Boolean(initialItem && initialItem.is_bind) });
        rows.push(
          el(
            'div',
            { className: 'form-row-2' },
            el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '打造者' }), creatorInput),
            el('div', { className: 'field-group checkbox-align' }, el('label', { className: 'checkbox-label' }, bindCheckbox, el('span', { text: '绑定物品' })))
          )
        );
      } else {
        rows.push(el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '打造者' }), creatorInput));
      }

      controls = {
        tplSel,
        tierSel,
        qualSel,
        appendInput,
        skillSel,
        socketSel,
        gemRows,
        effectRows,
        effectKindMap,
        randomRows,
        creatorInput,
        bindCheckbox,
      };
      root.replaceChildren(...rows);
    }

    root.replaceChildren(el('div', { className: 'field-hint', text: '正在加载法宝配置...' }));
    Promise.all([fetchFabaoMeta(), fetchGemMeta()])
      .then(([fMeta, gMeta]) => buildForm(fMeta, gMeta))
      .catch((err) => {
        root.replaceChildren(el('div', { className: 'alert alert-danger', text: err.message || '加载法宝配置失败' }));
      });

    return {
      root,
      getResult() {
        if (!currentMeta || !controls) {
          return { error: '法宝配置尚未加载完成' };
        }
        const tplId = Number(controls.tplSel.value);
        const tier = Number(controls.tierSel.value);
        const quality = Number(controls.qualSel.value);
        const appendLevel = Number(controls.appendInput.value);
        const maxAppend = Number(currentMeta.max_append_level || 120);
        const skillId = Number(controls.skillSel.value);
        const socketCount = Number(controls.socketSel.value);
        if (Number.isNaN(tier) || tier < 1 || tier > 25) {
          return { error: '法宝阶数必须在 1 至 25 之间' };
        }
        if (Number.isNaN(quality) || quality < 1 || quality > 5) {
          return { error: '法宝品质必须在 1 至 5 之间' };
        }
        if (Number.isNaN(appendLevel) || !Number.isInteger(appendLevel) || appendLevel < 0 || appendLevel > maxAppend) {
          return { error: `法宝追加等级必须在 0 至 ${maxAppend} 的整数之间` };
        }
        const effects = [];
        for (let i = 0; i < controls.effectRows.length; i += 1) {
          const row = controls.effectRows[i];
          const kind = row.kindSel.value;
          const pct = Number(row.pctInput.value);
          if (Number.isNaN(pct) || pct < 1 || pct > 50) {
            return { error: `第 ${i + 1} 条祭宝特效百分比必须在 1% 至 50% 之间` };
          }
          const def = controls.effectKindMap[kind];
          effects.push({
            kind,
            target_sect: def && def.needs_sect ? Number(row.sectSel.value || 1) : 0,
            value_bp: Math.round(pct * 100),
          });
        }
        const randomEffects = [];
        for (let i = 0; i < controls.randomRows.length; i += 1) {
          const row = controls.randomRows[i];
          const pct = Number(row.pctInput.value);
          if (Number.isNaN(pct) || pct < 1 || pct > 50) {
            return { error: `第 ${i + 1} 条随机特效百分比必须在 1% 至 50% 之间` };
          }
          randomEffects.push({
            kind: row.kindSel.value,
            value_bp: Math.round(pct * 100),
          });
        }
        const inlaidGems = [];
        for (const row of controls.gemRows) {
          if (row.slotIndex <= socketCount) {
            const gid = Number(row.sel.value || 0);
            if (gid !== 0) {
              inlaidGems.push({ slot_index: row.slotIndex, template_id: gid });
            }
          }
        }
        const spec = {
          template_id: tplId,
          tier,
          quality,
          append_level: appendLevel,
          skill_id: skillId,
          socket_count: socketCount,
          inlaid_gems: inlaidGems,
          creator_name: controls.creatorInput.value.trim(),
        };
        if (initialItem || effects.length > 0) {
          spec.effects = effects;
        }
        if (initialItem || randomEffects.length > 0) {
          spec.random_effects = randomEffects;
        }
        if (controls.bindCheckbox) {
          spec.bind = controls.bindCheckbox.checked;
        }
        return { templateId: tplId, spec };
      },
    };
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
        const initQuals = initialItem && Array.isArray(initialItem.qualifications) ? initialItem.qualifications : [];
        const firstQual = initQuals.length > 0 ? initQuals[0] : null;
        const qualMap = {};
        for (const q of initQuals) {
          if (q && q.stat_key) {
            qualMap[q.stat_key] = {
              stat_key: q.stat_key,
              stat_name: q.stat_name || q.stat_key,
              enabled: true,
              tier_name: q.tier_name || '精良',
              percent: Number(q.percent || 5),
            };
          }
        }
        return {
          quality: initialItem && initialItem.quality ? initialItem.quality : null,
          wing_layer: initialItem && initialItem.wing_layer ? initialItem.wing_layer : 1,
          is_identified: Boolean(initialItem && initialItem.is_identified),
          qual_tier: firstQual ? firstQual.tier_name : '精良',
          qual_percent: firstQual ? firstQual.percent : '',
          qualifications: qualMap,
          append_stat_key: (initialItem && initialItem.append_stat_key) || '',
          append_level: initialItem && initialItem.append_level ? initialItem.append_level : 0,
          socket_count: initialItem && initialItem.socket_count !== undefined ? initialItem.socket_count : 0,
          special_effects: initialItem && Array.isArray(initialItem.special_effects)
            ? initialItem.special_effects.map((id) => Number(id)).filter((id) => !Number.isNaN(id) && id > 0)
            : [],
          bonus: {
            strength: bp.strength || 0,
            defense: bp.defense || 0,
            vitality: bp.vitality || 0,
            intellect: bp.intellect || 0,
            agility: bp.agility || 0,
          },
          inlaid_gems: initialItem && Array.isArray(initialItem.inlaid_gems)
            ? initialItem.inlaid_gems.map((g) => ({
                slot_index: Number(g.slot_index),
                template_id: Number(g.template_id || 0),
                stat_key: g.stat_key || '',
                level: Number(g.level || 1),
              }))
            : null,
          creator_name: (initialItem && initialItem.creator_name) || '',
          bind: Boolean(initialItem && initialItem.is_bind),
        };
      }
      const nextQualMap = {};
      if (Array.isArray(activeControls.qualRows)) {
        for (const qr of activeControls.qualRows) {
          nextQualMap[qr.statKey] = {
            stat_key: qr.statKey,
            stat_name: qr.statName,
            enabled: qr.enabledCheckbox.checked,
            tier_name: qr.tierSel.value,
            percent: Number(qr.pctInput.value || 5),
          };
        }
      }
      const nextGems = Array.isArray(activeControls.gemRows)
        ? activeControls.gemRows
            .filter((gr) => gr.familySel.value !== '')
            .map((gr) => ({
              slot_index: gr.slotIndex,
              stat_key: gr.familySel.value,
              level: Number(gr.levelSel.value || 1),
            }))
        : null;
      return {
        quality: Number(activeControls.qualitySel.value),
        wing_layer: activeControls.wingLayerInput ? Number(activeControls.wingLayerInput.value || 1) : 0,
        is_identified: activeControls.qualEnabled ? activeControls.qualEnabled.checked : false,
        qual_tier: activeControls.qualQuickTierSel ? activeControls.qualQuickTierSel.value : '精良',
        qual_percent: activeControls.qualQuickPctInput ? activeControls.qualQuickPctInput.value : '',
        qualifications: nextQualMap,
        append_stat_key: activeControls.appendStatSel ? activeControls.appendStatSel.value : '',
        append_level: activeControls.appendLevelInput ? Number(activeControls.appendLevelInput.value || 0) : 0,
        socket_count: activeControls.socketInput ? Number(activeControls.socketInput.value || 0) : 0,
        special_effects: Array.isArray(activeControls.specialEffectCheckboxes)
          ? activeControls.specialEffectCheckboxes
              .filter((entry) => entry.checkbox.checked)
              .map((entry) => entry.id)
          : [],
        bonus: {
          strength: Number(activeControls.bonusInputs.strength.value || 0),
          defense: Number(activeControls.bonusInputs.defense.value || 0),
          vitality: Number(activeControls.bonusInputs.vitality.value || 0),
          intellect: Number(activeControls.bonusInputs.intellect.value || 0),
          agility: Number(activeControls.bonusInputs.agility.value || 0),
        },
        wing_feathers: activeControls.wingFeatherRows
          ? activeControls.wingFeatherRows.map((row) => ({
              slot_index: row.slotIndex,
              template_id: Number(row.tplSel.value || 0),
              feather_tier: Number(row.tierSel.value || 5),
              quality: Number(row.qualSel.value || 5),
              qual_tier: row.qTierSel.value,
              qual_percent: Number(row.qPctInput.value || 20),
            }))
          : null,
        inlaid_gems: nextGems,
        creator_name: activeControls.creatorInput.value,
        bind: activeControls.bindCheckbox ? activeControls.bindCheckbox.checked : false,
      };
    }

    function renderMetaForm(meta, draft, featherMeta, gemMeta) {
      currentMeta = meta;
      currentTemplateId = meta.template_id;

      const summaryParts = meta.is_costume
        ? [`时装`, `${meta.required_sect || '通用'}`, `固定仙品`, `五维 ≤${meta.bonus_max_lines}条/单≤${meta.bonus_single_cap}/合≤${meta.bonus_total_cap}`]
        : [
            `${meta.part_name || '装备'}`,
            `Lv.${meta.required_level}`,
            `品质 1-${meta.max_quality}`,
            `追加 0-${meta.max_append_level}`,
            `开孔 0-${meta.max_sockets}`,
          ];
      const eligibleEffects = Array.isArray(meta.eligible_special_effects) ? meta.eligible_special_effects : [];
      const maxEffects = Number(meta.max_special_effects || 2);
      if (meta.is_wing) {
        summaryParts.push(`层数 ${meta.min_wing_layer}-${meta.max_wing_layer}`);
      }
      if (!meta.is_costume) {
        if (eligibleEffects.length > 0) {
          summaryParts.push(`特效 ≤${maxEffects}`);
        }
        if (meta.bonus_single_cap > 0) {
          summaryParts.push(`五维 ≤${meta.bonus_max_lines}条/单≤${meta.bonus_single_cap}/合≤${meta.bonus_total_cap}`);
        } else {
          summaryParts.push('五维不可附加');
        }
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
          const optText = meta.is_costume
            ? `${v.name} (#${v.template_id})`
            : `${v.required_level}级 · ${v.name} (#${v.template_id})`;
          levelSel.appendChild(
            el('option', {
              value: v.template_id,
              text: optText,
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

      const minSock = meta.is_wing ? meta.max_sockets : 0;
      const initSock = meta.is_wing ? meta.max_sockets : (meta.is_costume ? 0 : Math.max(minSock, Math.min(meta.max_sockets, Number(draft.socket_count || 0))));
      const socketInput = el('input', {
        type: 'number',
        className: 'input mono',
        min: String(minSock),
        max: String(meta.max_sockets),
        value: String(initSock),
        disabled: meta.is_wing || meta.is_costume,
      });

      const topRow = meta.is_costume
        ? el(
            'div',
            { className: 'form-row-2' },
            el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '时装外观' }), levelSel),
            el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '品质说明' }), el('div', { className: 'field-hint', text: '时装固定为仙品，仅支持外观切换、附加五维、署名与绑定' }))
          )
        : el(
            'div',
            { className: 'form-row-3' },
            el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '等级模板' }), levelSel),
            el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: `品质 (1-${meta.max_quality})` }), qualitySel),
            el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: meta.is_wing ? `开孔 (固定 ${meta.max_sockets})` : `开孔 (0-${meta.max_sockets})` }), socketInput)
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
      let qualQuickTierSel = null;
      let qualQuickPctInput = null;
      let qualRows = null;
      if (meta.can_appraise && Array.isArray(meta.qual_tiers) && meta.qual_tiers.length > 0 && Array.isArray(meta.qual_stats) && meta.qual_stats.length > 0) {
        const findTier = (name) => meta.qual_tiers.find((t) => t.name === name) || meta.qual_tiers[0];
        const draftQualMap = draft.qualifications || {};
        const hasExistingQuals = Object.keys(draftQualMap).length > 0;

        qualEnabled = el('input', { type: 'checkbox', checked: Boolean(draft.is_identified) });
        qualQuickTierSel = el('select', { className: 'select' });
        for (const t of meta.qual_tiers) {
          qualQuickTierSel.appendChild(
            el('option', {
              value: t.name,
              text: `${t.name} (${t.min}%-${t.max}%)`,
              selected: draft.qual_tier === t.name,
            })
          );
        }
        const initQuickTier = findTier(qualQuickTierSel.value);
        qualQuickPctInput = el('input', {
          type: 'number',
          className: 'input mono',
          min: String(initQuickTier.min),
          max: String(initQuickTier.max),
          value: draft.qual_percent !== '' && draft.qual_percent !== undefined ? String(draft.qual_percent) : String(initQuickTier.max),
          placeholder: `${initQuickTier.min}-${initQuickTier.max}`,
        });
        qualQuickTierSel.addEventListener('change', () => {
          const t = findTier(qualQuickTierSel.value);
          qualQuickPctInput.min = String(t.min);
          qualQuickPctInput.max = String(t.max);
          const cur = Number(qualQuickPctInput.value);
          if (Number.isNaN(cur) || cur < t.min || cur > t.max) {
            qualQuickPctInput.value = String(t.max);
          }
        });

        const applyAllBtn = el('button', {
          type: 'button',
          className: 'btn btn-secondary btn-xs',
          text: '应用到全部词条',
        });

        qualRows = [];
        const qualListEl = el('div', { className: 'equip-qual-list' });
        for (const st of meta.qual_stats) {
          const saved = draftQualMap[st.key];
          const rowChecked = saved ? Boolean(saved.enabled) : !hasExistingQuals || !draft.is_identified;
          const rowTierName = saved ? saved.tier_name : (draft.qual_tier || initQuickTier.name);
          const rowTier = findTier(rowTierName);
          const rowPctVal = saved && saved.percent !== undefined
            ? Number(saved.percent)
            : (draft.qual_percent !== '' && draft.qual_percent !== undefined ? Number(draft.qual_percent) : rowTier.max);

          const enabledCheckbox = el('input', { type: 'checkbox', checked: rowChecked });
          const tierSel = el('select', { className: 'select' });
          for (const t of meta.qual_tiers) {
            tierSel.appendChild(
              el('option', {
                value: t.name,
                text: `${t.name} (${t.min}%-${t.max}%)`,
                selected: rowTier.name === t.name,
              })
            );
          }
          const pctInput = el('input', {
            type: 'number',
            className: 'input mono',
            min: String(rowTier.min),
            max: String(rowTier.max),
            value: String(Math.max(rowTier.min, Math.min(rowTier.max, Number.isNaN(rowPctVal) ? rowTier.max : rowPctVal))),
          });

          const syncRow = () => {
            const active = qualEnabled.checked && enabledCheckbox.checked;
            enabledCheckbox.disabled = !qualEnabled.checked;
            tierSel.disabled = !active;
            pctInput.disabled = !active;
          };
          enabledCheckbox.addEventListener('change', syncRow);
          tierSel.addEventListener('change', () => {
            const t = findTier(tierSel.value);
            pctInput.min = String(t.min);
            pctInput.max = String(t.max);
            const cur = Number(pctInput.value);
            if (Number.isNaN(cur) || cur < t.min || cur > t.max) {
              pctInput.value = String(t.max);
            }
          });

          qualRows.push({
            statKey: st.key,
            statName: st.name,
            enabledCheckbox,
            tierSel,
            pctInput,
            syncRow,
          });
          qualListEl.appendChild(
            el(
              'div',
              { className: 'equip-qual-row' },
              el('label', { className: 'checkbox-label' }, enabledCheckbox, el('span', { text: st.name })),
              tierSel,
              pctInput
            )
          );
        }

        const syncQualDisabled = () => {
          const on = qualEnabled.checked;
          qualQuickTierSel.disabled = !on;
          qualQuickPctInput.disabled = !on;
          applyAllBtn.disabled = !on;
          for (const qr of qualRows) {
            qr.syncRow();
          }
        };
        applyAllBtn.addEventListener('click', () => {
          const t = findTier(qualQuickTierSel.value);
          const pct = Math.max(t.min, Math.min(t.max, Number(qualQuickPctInput.value || t.max)));
          qualQuickPctInput.value = String(pct);
          for (const qr of qualRows) {
            qr.enabledCheckbox.checked = true;
            qr.tierSel.value = t.name;
            qr.pctInput.min = String(t.min);
            qr.pctInput.max = String(t.max);
            qr.pctInput.value = String(pct);
            qr.syncRow();
          }
        });
        qualEnabled.addEventListener('change', syncQualDisabled);
        syncQualDisabled();

        extraRows.push(
          el(
            'div',
            { className: 'equip-qual-box' },
            el(
              'div',
              { className: 'equip-qual-head' },
              el('label', { className: 'checkbox-label' }, qualEnabled, el('span', { text: '已鉴定资质（可逐条独立控制）' })),
              el('div', { className: 'equip-qual-quick' }, qualQuickTierSel, qualQuickPctInput, applyAllBtn)
            ),
            qualListEl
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

      let specialEffectCheckboxes = null;
      if (eligibleEffects.length > 0) {
        const draftSelected = new Set();
        for (const rawId of Array.isArray(draft.special_effects) ? draft.special_effects : []) {
          const numId = Number(rawId);
          if (eligibleEffects.some((ef) => Number(ef.id) === numId)) {
            draftSelected.add(numId);
            if (draftSelected.size >= maxEffects) {
              break;
            }
          }
        }

        const countBadge = el('span', { className: 'equip-meta-summary', text: `已选 ${draftSelected.size}/${maxEffects}` });
        const clearEffectBtn = el('button', { type: 'button', className: 'btn btn-ghost btn-xs', text: '清空' });
        specialEffectCheckboxes = [];
        const effectListEl = el('div', { className: 'equip-effect-list' });

        const syncEffectControls = () => {
          const checkedCount = specialEffectCheckboxes.filter((entry) => entry.checkbox.checked).length;
          countBadge.textContent = `已选 ${checkedCount}/${maxEffects}`;
          for (const entry of specialEffectCheckboxes) {
            const locked = !entry.checkbox.checked && checkedCount >= maxEffects;
            entry.checkbox.disabled = locked;
            entry.rowEl.classList.toggle('is-locked', locked);
          }
        };

        for (const ef of eligibleEffects) {
          const efId = Number(ef.id);
          const cb = el('input', { type: 'checkbox', checked: draftSelected.has(efId) });
          const badgeCls = ef.category === '专用' ? 'badge badge-info' : 'badge badge-neutral';
          const rowEl = el(
            'label',
            { className: 'equip-effect-item' },
            el(
              'div',
              { className: 'equip-effect-item-head' },
              cb,
              el('span', { className: 'equip-effect-name', text: ef.name }),
              el('span', { className: badgeCls, text: ef.category || '通用' })
            ),
            el('div', { className: 'equip-effect-desc', text: ef.description || '' })
          );
          cb.addEventListener('change', () => {
            const checkedCount = specialEffectCheckboxes.filter((entry) => entry.checkbox.checked).length;
            if (cb.checked && checkedCount > maxEffects) {
              cb.checked = false;
              showToast(`装备特效最多选择 ${maxEffects} 项`, 'warning');
            }
            syncEffectControls();
          });
          specialEffectCheckboxes.push({ id: efId, name: ef.name, checkbox: cb, rowEl });
          effectListEl.appendChild(rowEl);
        }

        clearEffectBtn.addEventListener('click', () => {
          for (const entry of specialEffectCheckboxes) {
            entry.checkbox.checked = false;
          }
          syncEffectControls();
        });
        syncEffectControls();

        extraRows.push(
          el(
            'div',
            { className: 'equip-effect-box' },
            el(
              'div',
              { className: 'equip-effect-head' },
              el('span', { className: 'field-label', text: `装备特效 (最多选择 ${maxEffects} 项)` }),
              el('div', { className: 'equip-effect-actions' }, countBadge, clearEffectBtn)
            ),
            effectListEl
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

      let wingFeatherRows = null;
      if (meta.is_wing && featherMeta) {
        const initList = Array.isArray(draft.wing_feathers)
          ? draft.wing_feathers
          : (initialItem && Array.isArray(initialItem.inlaid_feathers) ? initialItem.inlaid_feathers : []);
        const initBySlot = new Map();
        for (const f of initList) {
          if (f && f.slot_index >= 1 && f.slot_index <= (featherMeta.max_slots || 6)) {
            initBySlot.set(Number(f.slot_index), f);
          }
        }
        const findFeatherQualTier = (name) => (featherMeta.qual_tiers || []).find((qt) => qt.name === name) || { min: 5, max: 20 };
        wingFeatherRows = [];
        const listEl = el('div', { className: 'wing-feather-list' });
        for (let slot = 1; slot <= (featherMeta.max_slots || 6); slot++) {
          const existing = initBySlot.get(slot);
          const firstQual = existing && Array.isArray(existing.qualifications) && existing.qualifications.length > 0
            ? existing.qualifications[0]
            : null;
          const initTpl = existing ? Number(existing.template_id || 0) : 0;
          const initTier = existing && existing.feather_tier ? Number(existing.feather_tier) : 5;
          const initQual = existing && existing.quality ? Number(existing.quality) : 5;
          const initQTier = existing && existing.qual_tier
            ? existing.qual_tier
            : (firstQual ? firstQual.tier_name : '完美');
          const initQPct = existing && existing.qual_percent !== undefined
            ? Number(existing.qual_percent)
            : (firstQual ? Number(firstQual.percent) : 20);

          const tplSel = el('select', { className: 'select' }, el('option', { value: '0', text: '空槽', selected: initTpl === 0 }));
          for (const ft of featherMeta.templates || []) {
            tplSel.appendChild(el('option', { value: ft.template_id, text: ft.name, selected: initTpl === ft.template_id }));
          }
          const tierSel = el('select', { className: 'select' });
          for (const t of featherMeta.tiers || []) {
            tierSel.appendChild(el('option', { value: t.tier, text: `${t.name}`, selected: initTier === t.tier }));
          }
          const qualSel = el('select', { className: 'select' });
          for (const q of featherMeta.qualities || []) {
            qualSel.appendChild(el('option', { value: q.quality, text: q.name, selected: initQual === q.quality }));
          }
          const qTierSel = el('select', { className: 'select' });
          for (const qt of featherMeta.qual_tiers || []) {
            qTierSel.appendChild(el('option', { value: qt.name, text: `${qt.name}`, selected: initQTier === qt.name }));
          }
          const qMeta = findFeatherQualTier(qTierSel.value);
          const qPctInput = el('input', {
            type: 'number',
            className: 'input mono',
            min: String(qMeta.min),
            max: String(qMeta.max),
            value: String(Math.max(qMeta.min, Math.min(qMeta.max, initQPct || qMeta.max))),
          });

          const syncRowDisabled = () => {
            const empty = Number(tplSel.value) === 0;
            tierSel.disabled = empty;
            qualSel.disabled = empty;
            qTierSel.disabled = empty;
            qPctInput.disabled = empty;
          };
          tplSel.addEventListener('change', syncRowDisabled);
          qTierSel.addEventListener('change', () => {
            const qt = findFeatherQualTier(qTierSel.value);
            qPctInput.min = String(qt.min);
            qPctInput.max = String(qt.max);
            const cur = Number(qPctInput.value);
            if (Number.isNaN(cur) || cur < qt.min || cur > qt.max) {
              qPctInput.value = String(qt.max);
            }
          });
          syncRowDisabled();

          wingFeatherRows.push({ slotIndex: slot, tplSel, tierSel, qualSel, qTierSel, qPctInput });
          listEl.appendChild(
            el(
              'div',
              { className: 'wing-feather-row' },
              el('span', { className: 'wing-feather-slot-label', text: `孔 ${slot}` }),
              tplSel,
              tierSel,
              qualSel,
              qTierSel,
              qPctInput
            )
          );
        }
        extraRows.push(
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '羽翼羽毛槽位 (1-6，选空槽可卸除)' }), listEl)
        );
      }

      let gemRows = null;
      if (!meta.is_wing && !meta.is_costume && gemMeta && Array.isArray(gemMeta.templates) && gemMeta.templates.length > 0) {
        const families = [];
        const familyMap = new Map();
        for (const tpl of gemMeta.templates) {
          if (!familyMap.has(tpl.stat_key)) {
            const fam = { stat_key: tpl.stat_key, stat_name: tpl.stat_name, byLevel: new Map() };
            familyMap.set(tpl.stat_key, fam);
            families.push(fam);
          }
          familyMap.get(tpl.stat_key).byLevel.set(Number(tpl.level), tpl);
        }

        const initGemList = Array.isArray(draft.inlaid_gems)
          ? draft.inlaid_gems
          : (initialItem && Array.isArray(initialItem.inlaid_gems) ? initialItem.inlaid_gems : []);
        const initGemBySlot = new Map();
        for (const g of initGemList) {
          if (g && g.slot_index >= 1 && g.slot_index <= (gemMeta.max_sockets || 6)) {
            initGemBySlot.set(Number(g.slot_index), g);
          }
        }

        const fillFamilySel = el('select', { className: 'select' });
        for (const fam of families) {
          fillFamilySel.appendChild(el('option', { value: fam.stat_key, text: `${fam.stat_name}石` }));
        }
        const fillLevelSel = el('select', { className: 'select' });
        for (let lv = 1; lv <= (gemMeta.max_level || 9); lv++) {
          fillLevelSel.appendChild(el('option', { value: lv, text: `${lv}等`, selected: lv === (gemMeta.max_level || 9) }));
        }
        const fillBtn = el('button', { type: 'button', className: 'btn btn-secondary btn-xs', text: '填充已开孔' });
        const clearBtn = el('button', { type: 'button', className: 'btn btn-ghost btn-xs', text: '清空' });

        gemRows = [];
        const gemListEl = el('div', { className: 'equip-gem-list' });
        const refreshGemLevelOptions = (famKey, levelSel, preferLevel) => {
          const fam = familyMap.get(famKey);
          levelSel.replaceChildren();
          const maxLv = gemMeta.max_level || 9;
          for (let lv = 1; lv <= maxLv; lv++) {
            const tpl = fam ? fam.byLevel.get(lv) : null;
            levelSel.appendChild(
              el('option', {
                value: lv,
                text: tpl ? `${lv}等 (${tpl.stat_name}+${tpl.value})` : `${lv}等`,
                selected: Number(preferLevel || maxLv) === lv,
              })
            );
          }
        };

        for (let slot = 1; slot <= (gemMeta.max_sockets || 6); slot++) {
          const existing = initGemBySlot.get(slot);
          let initStatKey = existing ? (existing.stat_key || '') : '';
          let initLv = existing && existing.level ? Number(existing.level) : (gemMeta.max_level || 9);
          if (!initStatKey && existing && existing.template_id) {
            const hit = gemMeta.templates.find((t) => Number(t.template_id) === Number(existing.template_id));
            if (hit) {
              initStatKey = hit.stat_key;
              initLv = Number(hit.level);
            }
          }

          const slotLabel = el('span', { className: 'wing-feather-slot-label', text: `孔 ${slot}` });
          const familySel = el('select', { className: 'select' }, el('option', { value: '', text: '空槽', selected: initStatKey === '' }));
          for (const fam of families) {
            familySel.appendChild(el('option', { value: fam.stat_key, text: `${fam.stat_name}石`, selected: initStatKey === fam.stat_key }));
          }
          const levelSel = el('select', { className: 'select' });
          refreshGemLevelOptions(initStatKey || (families[0] ? families[0].stat_key : ''), levelSel, initLv);

          const rowEl = el('div', { className: 'equip-gem-row' }, slotLabel, familySel, levelSel);
          const syncRow = () => {
            const openCount = Math.max(0, Math.min(gemMeta.max_sockets || 6, Number(socketInput.value || 0)));
            const unlocked = slot <= openCount;
            rowEl.classList.toggle('is-locked', !unlocked);
            slotLabel.textContent = unlocked ? `孔 ${slot}` : `孔 ${slot} (闭)`;
            familySel.disabled = !unlocked;
            levelSel.disabled = !unlocked || familySel.value === '';
          };
          familySel.addEventListener('change', () => {
            if (familySel.value !== '') {
              refreshGemLevelOptions(familySel.value, levelSel, Number(levelSel.value || (gemMeta.max_level || 9)));
            }
            syncRow();
          });
          gemRows.push({ slotIndex: slot, familySel, levelSel, syncRow, refreshGemLevelOptions });
          gemListEl.appendChild(rowEl);
        }

        const syncAllGemRows = () => {
          for (const gr of gemRows) {
            gr.syncRow();
          }
        };
        socketInput.addEventListener('input', syncAllGemRows);
        socketInput.addEventListener('change', syncAllGemRows);
        fillBtn.addEventListener('click', () => {
          const openCount = Math.max(0, Math.min(gemMeta.max_sockets || 6, Number(socketInput.value || 0)));
          if (openCount <= 0) {
            showToast('请先将开孔数设为 1-6', 'warning');
            return;
          }
          const fk = fillFamilySel.value;
          const lv = Number(fillLevelSel.value || (gemMeta.max_level || 9));
          for (const gr of gemRows) {
            if (gr.slotIndex <= openCount) {
              gr.familySel.value = fk;
              gr.refreshGemLevelOptions(fk, gr.levelSel, lv);
            }
            gr.syncRow();
          }
        });
        clearBtn.addEventListener('click', () => {
          for (const gr of gemRows) {
            gr.familySel.value = '';
            gr.syncRow();
          }
        });
        syncAllGemRows();

        extraRows.push(
          el(
            'div',
            { className: 'equip-gem-box' },
            el(
              'div',
              { className: 'equip-gem-head' },
              el('span', { className: 'field-label', text: '凹槽宝石镶嵌 (1-6，修改开孔数自动联动)' }),
              el('div', { className: 'equip-gem-quick' }, fillFamilySel, fillLevelSel, fillBtn, clearBtn)
            ),
            gemListEl
          )
        );
      }

      activeControls = {
        qualitySel,
        wingLayerInput,
        qualEnabled,
        qualQuickTierSel,
        qualQuickPctInput,
        qualRows,
        appendStatSel,
        appendLevelInput,
        socketInput,
        specialEffectCheckboxes,
        bonusInputs,
        wingFeatherRows,
        gemRows,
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
        let featherMeta = null;
        let gemMeta = null;
        if (meta.is_wing) {
          featherMeta = await fetchFeatherMeta();
        } else if (!meta.is_costume) {
          gemMeta = await fetchGemMeta();
        }
        if (token !== loadingToken) {
          return;
        }
        renderMetaForm(meta, draft, featherMeta, gemMeta);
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
        if (meta.is_costume) {
          const bp = {
            strength: Number(activeControls.bonusInputs.strength.value || 0),
            defense: Number(activeControls.bonusInputs.defense.value || 0),
            vitality: Number(activeControls.bonusInputs.vitality.value || 0),
            intellect: Number(activeControls.bonusInputs.intellect.value || 0),
            agility: Number(activeControls.bonusInputs.agility.value || 0),
          };
          let nonZero = 0;
          let sum = 0;
          for (const v of Object.values(bp)) {
            if (Number.isNaN(v) || v < 0) {
              return { error: '时装附加五维属性不能为负数' };
            }
            if (v > 0) {
              if (v > meta.bonus_single_cap) {
                return { error: `时装单项附加五维不能超过 ${meta.bonus_single_cap}` };
              }
              nonZero++;
              sum += v;
            }
          }
          if (nonZero > meta.bonus_max_lines) {
            return { error: `时装附加五维最多允许 ${meta.bonus_max_lines} 条非零属性` };
          }
          if (sum > meta.bonus_total_cap) {
            return { error: `时装附加五维合计 (${sum}) 不能超过上限 ${meta.bonus_total_cap}` };
          }
          const cSpec = {
            template_id: meta.template_id,
            bonus_points: bp,
            creator_name: activeControls.creatorInput.value.trim(),
          };
          if (activeControls.bindCheckbox) {
            cSpec.bind = activeControls.bindCheckbox.checked;
          }
          return { templateId: meta.template_id, spec: cSpec };
        }
        const quality = Number(activeControls.qualitySel.value);
        if (Number.isNaN(quality) || quality < 1 || quality > meta.max_quality) {
          return { error: `品质必须在 1-${meta.max_quality} 之间` };
        }

        const socketCount = Number(activeControls.socketInput.value);
        const minSock = meta.is_wing ? meta.max_sockets : 0;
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
            const entries = [];
            for (const qr of activeControls.qualRows || []) {
              if (!qr.enabledCheckbox.checked) {
                continue;
              }
              const tierName = qr.tierSel.value;
              const tier = meta.qual_tiers.find((t) => t.name === tierName);
              const pct = Number(qr.pctInput.value);
              if (!tier || Number.isNaN(pct) || pct < tier.min || pct > tier.max) {
                return { error: `词条「${qr.statName}」资质「${tierName}」百分比必须在 ${tier ? tier.min : 5}%-${tier ? tier.max : 20}% 之间` };
              }
              entries.push({
                stat_key: qr.statKey,
                stat_name: qr.statName,
                tier_name: tierName,
                percent: pct,
              });
            }
            if (entries.length === 0) {
              return { error: '已开启资质鉴定时至少勾选 1 条资质词条' };
            }
            spec.is_identified = true;
            spec.qualifications = entries;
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

        if (Array.isArray(meta.eligible_special_effects) && meta.eligible_special_effects.length > 0 && Array.isArray(activeControls.specialEffectCheckboxes)) {
          const maxEffects = Number(meta.max_special_effects || 2);
          const selectedEffects = activeControls.specialEffectCheckboxes
            .filter((entry) => entry.checkbox.checked)
            .map((entry) => entry.id);
          if (selectedEffects.length > maxEffects) {
            return { error: `装备特效最多选择 ${maxEffects} 项` };
          }
          spec.special_effects = selectedEffects;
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

        if (meta.is_wing && activeControls.wingFeatherRows && featherMetaCache) {
          const wingFeathers = [];
          for (const row of activeControls.wingFeatherRows) {
            const tplId = Number(row.tplSel.value || 0);
            if (!tplId) {
              continue;
            }
            const tier = Number(row.tierSel.value);
            const qual = Number(row.qualSel.value);
            const qTier = row.qTierSel.value;
            const qt = (featherMetaCache.qual_tiers || []).find((x) => x.name === qTier);
            const qPct = Number(row.qPctInput.value);
            if (Number.isNaN(tier) || tier < 1 || tier > 5) {
              return { error: `孔 ${row.slotIndex} 羽毛成色必须在 1-5 之间` };
            }
            if (Number.isNaN(qual) || qual < 2 || qual > 5) {
              return { error: `孔 ${row.slotIndex} 羽毛品质必须在 2-5 之间` };
            }
            if (!qt || Number.isNaN(qPct) || qPct < qt.min || qPct > qt.max) {
              return { error: `孔 ${row.slotIndex} 资质「${qTier}」百分比必须在 ${qt ? qt.min : 5}%-${qt ? qt.max : 20}% 之间` };
            }
            wingFeathers.push({
              slot_index: row.slotIndex,
              template_id: tplId,
              feather_tier: tier,
              quality: qual,
              qual_tier: qTier,
              qual_percent: qPct,
            });
          }
          spec.wing_feathers = wingFeathers;
        }

        if (!meta.is_wing && activeControls.gemRows && gemMetaCache) {
          const inlaidGems = [];
          for (const gr of activeControls.gemRows) {
            if (gr.slotIndex > socketCount) {
              continue;
            }
            const fk = gr.familySel.value;
            if (!fk) {
              continue;
            }
            const lv = Number(gr.levelSel.value || 1);
            const hit = (gemMetaCache.templates || []).find((t) => t.stat_key === fk && Number(t.level) === lv);
            if (!hit) {
              return { error: `孔 ${gr.slotIndex} 未找到对应的 ${lv} 等灵石模板` };
            }
            inlaidGems.push({
              slot_index: gr.slotIndex,
              template_id: hit.template_id,
            });
          }
          spec.inlaid_gems = inlaidGems;
        }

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
      { key: 'fabao', apiContainer: 'fabao', label: '已佩法宝', items: ext.fabao_items || [], removable: true },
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
          const isFabaoItem = Boolean(item.is_fabao) || active.key === 'fabao';
          const isFeatherItem = Boolean(item.is_feather);
          if (editable && isFabaoItem && active.apiContainer !== 'material') {
            actions.push(
              el('button', {
                type: 'button',
                className: 'btn btn-secondary btn-xs',
                text: '编辑',
                onClick: () => openEditFabaoModal(ch, active.apiContainer, item),
              })
            );
          } else if (editable && isEquipItem && active.apiContainer !== 'material') {
            actions.push(
              el('button', {
                type: 'button',
                className: 'btn btn-secondary btn-xs',
                text: '编辑',
                onClick: () => openEditEquipModal(ch, active.apiContainer, item),
              })
            );
          } else if (editable && isFeatherItem && active.apiContainer !== 'material') {
            actions.push(
              el('button', {
                type: 'button',
                className: 'btn btn-secondary btn-xs',
                text: '编辑',
                onClick: () => openEditFeatherModal(ch, active.apiContainer, item),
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

    const listBlockChildren = [
      el('h4', { className: 'section-block-title', text: '容器物品清单' }),
      subTabs,
    ];
    if (active.key === 'fabao' && editable) {
      const displaySel = el(
        'select',
        { className: 'select' },
        el('option', { value: '-1', text: '隐藏环绕法宝', selected: Number(ext.fabao_display_slot ?? -1) === -1 })
      );
      for (const fItem of active.items) {
        displaySel.appendChild(
          el('option', {
            value: String(Number(fItem.slot) - 1),
            text: `栏位 ${fItem.slot} · ${fItem.name}`,
            selected: Number(ext.fabao_display_slot ?? -1) === Number(fItem.slot) - 1,
          })
        );
      }
      const saveDisplayBtn = el('button', {
        type: 'button',
        className: 'btn btn-secondary btn-sm',
        text: '保存环绕展示',
        onClick: async () => {
          saveDisplayBtn.disabled = true;
          try {
            const res = await apiFetch(`/api/characters/${ch.char_id}/items`, {
              method: 'POST',
              body: {
                revision: ch.revision,
                action: 'set_display_slot',
                container: 'fabao',
                display_slot: Number(displaySel.value),
              },
            });
            state.drawer.data.character.revision = res.revision;
            state.drawer.data.extended = res.extended || state.drawer.data.extended;
            state.drawer.rawJsonStale = true;
            showToast(`已更新法宝环绕展示槽位，当前 Rev #${res.revision}`, 'success');
            renderDrawerHeader();
            renderCharInventoryTab(body);
          } catch (err) {
            if (err.status === 409) {
              await reloadCharacterDrawer();
              showToast('乐观锁冲突：已刷新最新存档，请重试设置环绕展示', 'warning', 6000);
            } else {
              showToast(err.message || '设置法宝环绕展示失败', 'error');
            }
          } finally {
            saveDisplayBtn.disabled = false;
          }
        },
      });
      listBlockChildren.push(
        el(
          'div',
          { className: 'filter-bar' },
          el('span', { className: 'field-hint', text: '地图环绕法宝：' }),
          displaySel,
          saveDisplayBtn
        )
      );
    }
    listBlockChildren.push(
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
    const listBlock = el('div', { className: 'section-block' }, ...listBlockChildren);

    const nodes = [listBlock];

    if (editable) {
      const targetContainerSel = el(
        'select',
        { className: 'select' },
        el('option', { value: 'bag', text: '随身背包 (bag)', selected: active.key === 'bag' || active.key === 'equip' }),
        el('option', { value: 'material', text: '材料背包 (material)', selected: active.key === 'material' }),
        el('option', { value: 'fabao', text: '已佩法宝 (fabao)', selected: active.key === 'fabao' }),
        el('option', { value: 'storage', text: '仓库 (storage)', selected: active.key === 'storage' })
      );
      const countInput = el('input', { type: 'number', className: 'input mono', min: '1', value: '1' });
      const bindCheckbox = el('input', { type: 'checkbox' });
      const selectedBar = el('div', { className: 'selected-item-bar hidden' });
      const equipEditorHost = el('div', { className: 'hidden' });
      let grantEquipEditor = null;
      let grantFeatherEditor = null;
      let grantFabaoEditor = null;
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
          } else if (item.category === 'fabao') {
            if (targetContainerSel.value === 'material') {
              targetContainerSel.value = 'bag';
            }
          } else if (targetContainerSel.value === 'material' || targetContainerSel.value === 'fabao') {
            targetContainerSel.value = 'bag';
          }
          if (item.category === 'fabao') {
            countInput.value = '1';
            grantEquipEditor = null;
            grantFeatherEditor = null;
            grantFabaoEditor = createFabaoConfigEditor({ templateId: item.template_id });
            equipEditorHost.classList.remove('hidden');
            equipEditorHost.replaceChildren(grantFabaoEditor.root);
          } else if (item.category === 'equip') {
            countInput.value = '1';
            grantFeatherEditor = null;
            grantFabaoEditor = null;
            grantEquipEditor = createEquipConfigEditor({ templateId: item.template_id });
            equipEditorHost.classList.remove('hidden');
            equipEditorHost.replaceChildren(grantEquipEditor.root);
          } else if (item.category === 'feather') {
            countInput.value = '1';
            grantEquipEditor = null;
            grantFabaoEditor = null;
            grantFeatherEditor = createFeatherConfigEditor({ templateId: item.template_id });
            equipEditorHost.classList.remove('hidden');
            equipEditorHost.replaceChildren(grantFeatherEditor.root);
          } else {
            grantEquipEditor = null;
            grantFeatherEditor = null;
            grantFabaoEditor = null;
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
        let featherSpec = null;
        let fabaoSpec = null;
        if (picked.category === 'fabao' && grantFabaoEditor) {
          const result = grantFabaoEditor.getResult();
          if (result.error) {
            showToast(result.error, 'warning');
            return;
          }
          templateId = result.templateId;
          fabaoSpec = result.spec;
        } else if (picked.category === 'equip' && grantEquipEditor) {
          const result = grantEquipEditor.getResult();
          if (result.error) {
            showToast(result.error, 'warning');
            return;
          }
          templateId = result.templateId;
          equipSpec = result.spec;
        } else if (picked.category === 'feather' && grantFeatherEditor) {
          const result = grantFeatherEditor.getResult();
          if (result.error) {
            showToast(result.error, 'warning');
            return;
          }
          templateId = result.templateId;
          featherSpec = result.spec;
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
          if (featherSpec) {
            bodyPayload.feather_spec = featherSpec;
          }
          if (fabaoSpec) {
            bodyPayload.fabao_spec = fabaoSpec;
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
            await reloadCharacterDrawer();
            const nextRev = state.drawer.data && state.drawer.data.character ? state.drawer.data.character.revision : null;
            showToast(
              nextRev
                ? `乐观锁冲突：已自动同步最新存档版本 Rev #${nextRev}，请确认后重试发放物品`
                : '乐观锁冲突：已刷新最新角色存档，请重试发放物品',
              'warning',
              6000
            );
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

  function findDrawerInventoryItem(container, slot) {
    const ext = state.drawer.data && state.drawer.data.extended;
    if (!ext) {
      return null;
    }
    const listMap = {
      bag: ext.bag_items,
      material: ext.material_items,
      equipment: ext.equip_items,
      fabao: ext.fabao_items,
      storage: ext.storage_items,
    };
    const items = listMap[container];
    if (!Array.isArray(items)) {
      return null;
    }
    return items.find((it) => it && Number(it.slot) === Number(slot)) || null;
  }

  function openEditEquipModal(ch, container, item) {
    let currentRevision = ch.revision;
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
            revision: currentRevision,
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
        if (err.status === 409) {
          await reloadCharacterDrawer();
          const nextRev = state.drawer.data && state.drawer.data.character ? state.drawer.data.character.revision : null;
          const refreshed = findDrawerInventoryItem(container, item.slot);
          if (nextRev && refreshed && Number(refreshed.instance_id) === Number(item.instance_id) && Number(refreshed.template_id) === Number(item.template_id)) {
            currentRevision = nextRev;
            showToast(`角色存档版本已变更为 Rev #${nextRev}（已自动同步最新版本号），请确认后再次点击“保存修改”`, 'warning', 6000);
            saveBtn.disabled = false;
            return;
          }
          closeModal();
          showToast('角色存档已变更且该槽位物品已变化，已自动刷新最新存档，请重新打开编辑', 'warning', 6000);
          return;
        }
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

  function openEditFabaoModal(ch, container, item) {
    let currentRevision = ch.revision;
    const editor = createFabaoConfigEditor({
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
            revision: currentRevision,
            action: 'edit',
            container,
            slot: item.slot,
            fabao_spec: result.spec,
          },
        });
        state.drawer.data.character.revision = res.revision;
        state.drawer.data.extended = res.extended || state.drawer.data.extended;
        state.drawer.rawJsonStale = true;
        closeModal();
        showToast(`已更新法宝参数，当前 Rev #${res.revision}`, 'success');
        renderDrawerHeader();
        renderDrawerBody();
        loadActiveView();
      } catch (err) {
        if (err.status === 409) {
          await reloadCharacterDrawer();
          const nextRev = state.drawer.data && state.drawer.data.character ? state.drawer.data.character.revision : null;
          const refreshed = findDrawerInventoryItem(container, item.slot);
          if (nextRev && refreshed && Number(refreshed.instance_id) === Number(item.instance_id) && Number(refreshed.template_id) === Number(item.template_id)) {
            currentRevision = nextRev;
            showToast(`角色存档版本已变更为 Rev #${nextRev}（已自动同步最新版本号），请确认后再次点击“保存修改”`, 'warning', 6000);
            saveBtn.disabled = false;
            return;
          }
          closeModal();
          showToast('角色存档已变更且该槽位法宝已变化，已自动刷新最新存档，请重新打开编辑', 'warning', 6000);
          return;
        }
        showToast(err.message || '保存法宝参数失败', 'error');
        saveBtn.disabled = false;
      }
    });
    openModal({
      title: `编辑法宝 · ${container === 'fabao' ? '栏位' : '槽位'} ${item.slot} (${item.name})`,
      bodyNodes: [editor.root],
      footerNodes: [cancelBtn, saveBtn],
    });
    $('modal-dialog').classList.add('modal-wide');
  }

  function openEditFeatherModal(ch, container, item) {
    let currentRevision = ch.revision;
    const editor = createFeatherConfigEditor({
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
            revision: currentRevision,
            action: 'edit',
            container,
            slot: item.slot,
            feather_spec: result.spec,
          },
        });
        state.drawer.data.character.revision = res.revision;
        state.drawer.data.extended = res.extended || state.drawer.data.extended;
        state.drawer.rawJsonStale = true;
        closeModal();
        showToast(`已更新成品羽毛属性，当前 Rev #${res.revision}`, 'success');
        renderDrawerHeader();
        renderDrawerBody();
        loadActiveView();
      } catch (err) {
        if (err.status === 409) {
          await reloadCharacterDrawer();
          const nextRev = state.drawer.data && state.drawer.data.character ? state.drawer.data.character.revision : null;
          const refreshed = findDrawerInventoryItem(container, item.slot);
          if (nextRev && refreshed && Number(refreshed.instance_id) === Number(item.instance_id) && Number(refreshed.template_id) === Number(item.template_id)) {
            currentRevision = nextRev;
            showToast(`角色存档版本已变更为 Rev #${nextRev}（已自动同步最新版本号），请确认后再次点击“保存修改”`, 'warning', 6000);
            saveBtn.disabled = false;
            return;
          }
          closeModal();
          showToast('角色存档已变更且该槽位物品已变化，已自动刷新最新存档，请重新打开编辑', 'warning', 6000);
          return;
        }
        showToast(err.message || '保存羽毛属性失败', 'error');
        saveBtn.disabled = false;
      }
    });
    openModal({
      title: `编辑羽毛 · 槽位 ${item.slot} (${item.name})`,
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
        try {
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
        } catch (err) {
          if (err.status === 409) {
            await reloadCharacterDrawer();
            const nextRev = state.drawer.data && state.drawer.data.character ? state.drawer.data.character.revision : null;
            showToast(
              nextRev
                ? `乐观锁冲突：已自动同步最新存档版本 Rev #${nextRev}，请重新确认后移除物品`
                : '乐观锁冲突：已刷新最新角色存档，请重试移除物品',
              'warning',
              6000
            );
            return;
          }
          throw err;
        }
      },
    });
  }

  function openEditMohunBagModal(ch, container, orb, soulMeta) {
    const isExpPill = Number(orb.kind_id) === Number(soulMeta.mohun.exp_pill_kind_id);
    const kindSel = el('select', { className: 'select' });
    for (const k of soulMeta.mohun.kinds || []) {
      kindSel.appendChild(el('option', { value: k.kind_id, text: `${k.name} (${k.stat_name}${k.is_percent ? '%' : ''})`, selected: Number(orb.kind_id) === k.kind_id }));
    }
    kindSel.appendChild(el('option', { value: soulMeta.mohun.exp_pill_kind_id, text: '魔魂经验丹 (+500经验)', selected: isExpPill }));

    const qualSel = el('select', { className: 'select' });
    for (let q = 1; q <= 5; q++) {
      qualSel.appendChild(el('option', { value: q, text: `${q} · ${QUALITY_NAMES[q] || q}`, selected: Number(orb.quality || 5) === q }));
    }
    const lvInput = el('input', {
      type: 'number',
      className: 'input mono',
      min: '1',
      max: String(soulMeta.mohun.max_level || 10),
      value: String(Math.max(1, Math.min(soulMeta.mohun.max_level || 10, Number(orb.level || 1)))),
    });
    const preview = el('div', { className: 'field-hint mono' });
    const kindById = new Map((soulMeta.mohun.kinds || []).map((k) => [Number(k.kind_id), k]));
    const syncState = () => {
      const kId = Number(kindSel.value);
      const pill = kId === Number(soulMeta.mohun.exp_pill_kind_id);
      qualSel.disabled = pill;
      lvInput.disabled = pill;
      preview.textContent = pill
        ? '魔魂经验丹：卖出固定获得 500 经验'
        : `当前属性预览：${computeMohunPreview(kindById.get(kId), qualSel.value, lvInput.value)}`;
    };
    kindSel.addEventListener('change', syncState);
    qualSel.addEventListener('change', syncState);
    lvInput.addEventListener('input', syncState);
    syncState();

    const bodyNode = el(
      'div',
      { className: 'form-stack' },
      el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '魔魂类型' }), kindSel),
      el(
        'div',
        { className: 'form-row-2' },
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '品质 (1-5)' }), qualSel),
        el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: `等级 (1-${soulMeta.mohun.max_level || 10})` }), lvInput)
      ),
      preview
    );
    const cancelBtn = el('button', { type: 'button', className: 'btn btn-ghost', text: '取消', onClick: closeModal });
    const saveBtn = el('button', { type: 'button', className: 'btn btn-primary', text: '保存修改' });
    saveBtn.addEventListener('click', async () => {
      const kId = Number(kindSel.value);
      const pill = kId === Number(soulMeta.mohun.exp_pill_kind_id);
      const lv = pill ? 1 : Number(lvInput.value);
      const q = pill ? 3 : Number(qualSel.value);
      if (!pill && (Number.isNaN(lv) || lv < 1 || lv > (soulMeta.mohun.max_level || 10))) {
        showToast(`魔魂等级必须在 1-${soulMeta.mohun.max_level || 10} 之间`, 'warning');
        return;
      }
      saveBtn.disabled = true;
      try {
        const res = await apiFetch(`/api/characters/${ch.char_id}/mohun`, {
          method: 'POST',
          body: {
            revision: ch.revision,
            action: 'edit_bag',
            container,
            instance_id: orb.instance_id,
            kind_id: kId,
            quality: q,
            level: lv,
          },
        });
        state.drawer.data.character = res.character;
        state.drawer.data.extended = res.extended;
        state.drawer.rawJsonStale = true;
        closeModal();
        showToast(`已更新魔魂 #${orb.instance_id}`, 'success');
        renderDrawerHeader();
        renderDrawerBody();
      } catch (err) {
        showToast(err.message || '保存魔魂失败', 'error');
      } finally {
        saveBtn.disabled = false;
      }
    });

    openModal({
      title: `编辑魔魂 #${orb.instance_id}`,
      bodyNodes: [bodyNode],
      footerNodes: [cancelBtn, saveBtn],
    });
  }

  function renderCharSoulsTab(body) {
    const ch = state.drawer.data.character;
    const ext = state.drawer.data.extended || {};
    const editable = canOperate();
    body.replaceChildren(el('div', { className: 'field-hint', text: '正在加载武魂与魔魂配置...' }));

    fetchSoulMeta()
      .then((soulMeta) => {
        if (!state.drawer.open || state.drawer.tab !== 'souls') {
          return;
        }
        const wuhun = ext.wuhun || { name: '无', stage: 0, star: 0, set_bonus_pct: 0, max_level: soulMeta.wuhun.max_level || 125, slots: [] };
        const mohun = ext.mohun || { fragments: 0, hunt_fragments: 0, exp_pool: 0, expand_count: 0, bag_capacity: 8, bag_used_slots: 0, equipped: [], pet_equipped: [], bag: [], hunt_bag: [] };
        const kindById = new Map((soulMeta.mohun.kinds || []).map((k) => [Number(k.kind_id), k]));

        const wMax = soulMeta.wuhun.max_level || 125;
        const wInputs = [];
        const wBadges = [];
        const wGrid = el('div', { className: 'wuhun-grid' });
        const slotByIdx = new Map((wuhun.slots || []).map((s) => [Number(s.slot_index), s]));
        for (const def of soulMeta.wuhun.slots || []) {
          const cur = slotByIdx.get(Number(def.slot_index));
          const lv = cur ? Number(cur.level || 0) : 0;
          const badge = el('span', { className: `badge ${wuhunTierBadgeClass(lv)}`, text: wuhunTierName(lv) });
          const inp = el('input', {
            type: 'number',
            className: 'input mono',
            min: '0',
            max: String(wMax),
            value: String(lv),
            disabled: !editable,
          });
          inp.addEventListener('input', () => {
            const v = Math.max(0, Math.min(wMax, Number(inp.value || 0)));
            badge.className = `badge ${wuhunTierBadgeClass(v)}`;
            badge.textContent = wuhunTierName(v);
          });
          wInputs.push(inp);
          wBadges.push(badge);
          wGrid.appendChild(
            el(
              'div',
              { className: 'wuhun-cell' },
              el('div', { className: 'wuhun-cell-head' }, el('span', { text: `${def.star_name} · ${def.part_name}` }), badge),
              el('div', { className: 'wuhun-cell-sub', text: `槽位 ${def.slot_index} (0-${wMax})` }),
              inp
            )
          );
        }

        const wFillInput = el('input', { type: 'number', className: 'input mono', min: '0', max: String(wMax), value: '40', disabled: !editable });
        const wFillBtn = el('button', {
          type: 'button',
          className: 'btn btn-secondary btn-xs',
          text: '填充全部 13 槽',
          disabled: !editable,
          onClick: () => {
            const v = Math.max(0, Math.min(wMax, Number(wFillInput.value || 0)));
            wFillInput.value = String(v);
            wInputs.forEach((inp, i) => {
              inp.value = String(v);
              wBadges[i].className = `badge ${wuhunTierBadgeClass(v)}`;
              wBadges[i].textContent = wuhunTierName(v);
            });
          },
        });
        const wZeroBtn = el('button', {
          type: 'button',
          className: 'btn btn-ghost btn-xs',
          text: '全部清零',
          disabled: !editable,
          onClick: () => {
            wInputs.forEach((inp, i) => {
              inp.value = '0';
              wBadges[i].className = `badge ${wuhunTierBadgeClass(0)}`;
              wBadges[i].textContent = wuhunTierName(0);
            });
          },
        });
        const wSaveBtn = el('button', {
          type: 'button',
          className: 'btn btn-primary btn-sm',
          text: '保存武魂修改',
          disabled: !editable,
        });
        wSaveBtn.addEventListener('click', async () => {
          const levels = [];
          for (let i = 0; i < wInputs.length; i++) {
            const v = Number(wInputs[i].value);
            if (Number.isNaN(v) || v < 0 || v > wMax) {
              showToast(`武魂槽位 ${i} 等级必须在 0-${wMax} 之间`, 'warning');
              return;
            }
            levels.push(v);
          }
          wSaveBtn.disabled = true;
          try {
            const res = await apiFetch(`/api/characters/${ch.char_id}/wuhun`, {
              method: 'POST',
              body: { revision: ch.revision, slot_levels: levels },
            });
            state.drawer.data.character = res.character;
            state.drawer.data.extended = res.extended;
            state.drawer.rawJsonStale = true;
            showToast(`武魂已保存，当前 Rev #${res.character.revision}`, 'success');
            renderDrawerHeader();
            renderDrawerBody();
          } catch (err) {
            showToast(err.message || '保存武魂失败', 'error');
          } finally {
            wSaveBtn.disabled = false;
          }
        });

        const wuhunCard = el(
          'div',
          { className: 'drawer-section' },
          el(
            'div',
            { className: 'card-header' },
            el('h4', { className: 'drawer-section-title', text: '武魂（十三星宿）' }),
            el('div', { className: 'soul-section-bar' }, wFillInput, wFillBtn, wZeroBtn, wSaveBtn)
          ),
          el(
            'div',
            { className: 'pills-row' },
            el('span', { className: 'info-pill mono', text: `套装档位 ${wuhun.stage || 0}` }),
            el('span', { className: 'info-pill mono', text: `套装加成 +${Number(wuhun.set_bonus_pct || 0).toFixed(1)}%` }),
            el('span', { className: 'info-pill mono', text: `最高槽位 Lv.${wuhun.star || 0}` })
          ),
          wGrid
        );

        const fragInput = el('input', { type: 'number', className: 'input mono', min: '0', max: '999999', value: String(mohun.fragments || 0), disabled: !editable });
        const huntFragInput = el('input', { type: 'number', className: 'input mono', min: '0', max: '999999', value: String(mohun.hunt_fragments || 0), disabled: !editable });
        const expPoolInput = el('input', { type: 'number', className: 'input mono', min: '0', max: '999999999', value: String(mohun.exp_pool || 0), disabled: !editable });
        const expandSel = el(
          'select',
          { className: 'select', disabled: !editable },
          el('option', { value: '0', text: '0 次 (8 格)', selected: Number(mohun.expand_count || 0) === 0 }),
          el('option', { value: '1', text: '1 次 (16 格)', selected: Number(mohun.expand_count || 0) === 1 }),
          el('option', { value: '2', text: '2 次 (24 格)', selected: Number(mohun.expand_count || 0) === 2 })
        );

        function buildMohunSlotEditor(initialSlots) {
          const bySlot = new Map((initialSlots || []).map((s) => [Number(s.slot_index), s.orb || {}]));
          const rows = [];
          const listEl = el('div', { className: 'mohun-slot-list' });
          const maxSlots = soulMeta.mohun.equip_slots || 6;
          const maxLv = soulMeta.mohun.max_level || 10;

          for (let i = 0; i < maxSlots; i++) {
            const orb = bySlot.get(i) || {};
            const initKind = Number(orb.kind_id || 0);
            const initQual = Number(orb.quality || 5);
            const initLv = Math.max(1, Math.min(maxLv, Number(orb.level || 1)));

            const kindSel = el('select', { className: 'select', disabled: !editable }, el('option', { value: '0', text: '空槽', selected: initKind === 0 }));
            for (const k of soulMeta.mohun.kinds || []) {
              kindSel.appendChild(el('option', { value: k.kind_id, text: k.name, selected: initKind === k.kind_id }));
            }
            const qualSel = el('select', { className: 'select', disabled: !editable });
            for (let q = 1; q <= 5; q++) {
              qualSel.appendChild(el('option', { value: q, text: `${q} · ${QUALITY_NAMES[q] || q}`, selected: initQual === q }));
            }
            const lvInput = el('input', { type: 'number', className: 'input mono', min: '1', max: String(maxLv), value: String(initLv), disabled: !editable });
            const previewEl = el('span', { className: 'mohun-stat-preview' });

            const syncRow = () => {
              const kId = Number(kindSel.value || 0);
              const empty = kId === 0;
              qualSel.disabled = !editable || empty;
              lvInput.disabled = !editable || empty;
              previewEl.textContent = empty ? '空槽' : computeMohunPreview(kindById.get(kId), qualSel.value, lvInput.value);
            };
            kindSel.addEventListener('change', syncRow);
            qualSel.addEventListener('change', syncRow);
            lvInput.addEventListener('input', syncRow);
            syncRow();

            rows.push({ slotIndex: i, kindSel, qualSel, lvInput });
            listEl.appendChild(
              el(
                'div',
                { className: 'mohun-slot-row' },
                el('span', { className: 'wing-feather-slot-label', text: `槽 ${i + 1}` }),
                kindSel,
                qualSel,
                lvInput,
                previewEl
              )
            );
          }

          return {
            listEl,
            collect(label) {
              const seen = new Set();
              const out = [];
              for (const r of rows) {
                const kId = Number(r.kindSel.value || 0);
                if (kId === 0) {
                  continue;
                }
                if (seen.has(kId)) {
                  const k = kindById.get(kId);
                  return { error: `${label}不可重复佩戴同类型魔魂「${k ? k.name : kId}」` };
                }
                seen.add(kId);
                const q = Number(r.qualSel.value);
                const lv = Number(r.lvInput.value);
                if (Number.isNaN(lv) || lv < 1 || lv > maxLv) {
                  return { error: `${label}槽 ${r.slotIndex + 1} 等级必须在 1-${maxLv} 之间` };
                }
                out.push({ slot_index: r.slotIndex, kind_id: kId, quality: q, level: lv });
              }
              return { slots: out };
            },
          };
        }

        const playerEditor = buildMohunSlotEditor(mohun.equipped);
        const petEditor = buildMohunSlotEditor(mohun.pet_equipped);

        const mSaveBtn = el('button', {
          type: 'button',
          className: 'btn btn-primary btn-sm',
          text: '保存魔魂状态与佩戴',
          disabled: !editable,
        });
        mSaveBtn.addEventListener('click', async () => {
          const pRes = playerEditor.collect('人物魔魂');
          if (pRes.error) {
            showToast(pRes.error, 'warning');
            return;
          }
          const petRes = petEditor.collect('宠物魔魂');
          if (petRes.error) {
            showToast(petRes.error, 'warning');
            return;
          }
          mSaveBtn.disabled = true;
          try {
            const res = await apiFetch(`/api/characters/${ch.char_id}/mohun`, {
              method: 'POST',
              body: {
                revision: ch.revision,
                action: 'update_state',
                fragments: Number(fragInput.value || 0),
                hunt_fragments: Number(huntFragInput.value || 0),
                exp_pool: Number(expPoolInput.value || 0),
                expand_count: Number(expandSel.value || 0),
                equipped: pRes.slots,
                pet_equipped: petRes.slots,
              },
            });
            state.drawer.data.character = res.character;
            state.drawer.data.extended = res.extended;
            state.drawer.rawJsonStale = true;
            showToast(`魔魂状态已保存，当前 Rev #${res.character.revision}`, 'success');
            renderDrawerHeader();
            renderDrawerBody();
          } catch (err) {
            showToast(err.message || '保存魔魂失败', 'error');
          } finally {
            mSaveBtn.disabled = false;
          }
        });

        let activeBagContainer = 'bag';
        const bagTableBody = el('tbody');
        const renderBagTable = () => {
          const list = activeBagContainer === 'hunt_bag' ? (mohun.hunt_bag || []) : (mohun.bag || []);
          if (list.length === 0) {
            renderEmptyRow(bagTableBody, 6, activeBagContainer === 'hunt_bag' ? '猎魔临时背包为空' : '魔魂背包为空');
            return;
          }
          bagTableBody.replaceChildren(
            ...list.map((orb) => {
              const acts = [];
              if (editable) {
                acts.push(
                  el('button', {
                    type: 'button',
                    className: 'btn btn-secondary btn-xs',
                    text: '编辑',
                    onClick: () => openEditMohunBagModal(ch, activeBagContainer, orb, soulMeta),
                  }),
                  el('button', {
                    type: 'button',
                    className: 'btn btn-ghost-danger btn-xs',
                    text: '删除',
                    onClick: () =>
                      openConfirmModal({
                        title: '确认删除魔魂',
                        message: `确定移除魔魂「${orb.name} (#${orb.instance_id})」？`,
                        confirmLabel: '确认删除',
                        danger: true,
                        onConfirm: async () => {
                          const res = await apiFetch(`/api/characters/${ch.char_id}/mohun`, {
                            method: 'POST',
                            body: {
                              revision: ch.revision,
                              action: 'remove_bag',
                              container: activeBagContainer,
                              instance_id: orb.instance_id,
                            },
                          });
                          state.drawer.data.character = res.character;
                          state.drawer.data.extended = res.extended;
                          state.drawer.rawJsonStale = true;
                          showToast(`已移除魔魂 #${orb.instance_id}`, 'success');
                          renderDrawerHeader();
                          renderDrawerBody();
                        },
                      }),
                  })
                );
              }
              return el(
                'tr',
                null,
                el('td', { className: 'mono', text: String(orb.instance_id || '-') }),
                el('td', { text: orb.name || `类型 ${orb.kind_id}` }),
                el('td', { text: QUALITY_NAMES[orb.quality] || String(orb.quality || '-') }),
                el('td', { className: 'mono', text: `Lv.${orb.level || 1}` }),
                el('td', { className: 'mono', text: orb.is_exp_pill ? '经验 +500' : formatMohunStatValue(orb.stat_name, orb.stat_value, orb.is_percent) }),
                el('td', { className: 'col-actions' }, acts.length > 0 ? el('div', { className: 'row-actions' }, ...acts) : el('span', { className: 'text-muted', text: '只读' }))
              );
            })
          );
        };

        const bagTabBtn = el('button', { type: 'button', className: 'sub-tab-btn is-active', text: `魔魂背包 (${(mohun.bag || []).length})` });
        const huntTabBtn = el('button', { type: 'button', className: 'sub-tab-btn', text: `猎魔临时背包 (${(mohun.hunt_bag || []).length})` });
        bagTabBtn.addEventListener('click', () => {
          activeBagContainer = 'bag';
          bagTabBtn.classList.add('is-active');
          huntTabBtn.classList.remove('is-active');
          renderBagTable();
        });
        huntTabBtn.addEventListener('click', () => {
          activeBagContainer = 'hunt_bag';
          huntTabBtn.classList.add('is-active');
          bagTabBtn.classList.remove('is-active');
          renderBagTable();
        });
        renderBagTable();

        const grantKindSel = el('select', { className: 'select', disabled: !editable });
        for (const k of soulMeta.mohun.kinds || []) {
          grantKindSel.appendChild(el('option', { value: k.kind_id, text: `${k.name} (${k.stat_name}${k.is_percent ? '%' : ''})` }));
        }
        grantKindSel.appendChild(el('option', { value: soulMeta.mohun.exp_pill_kind_id, text: '魔魂经验丹 (+500经验)' }));
        const grantQualSel = el('select', { className: 'select', disabled: !editable });
        for (let q = 1; q <= 5; q++) {
          grantQualSel.appendChild(el('option', { value: q, text: `${q} · ${QUALITY_NAMES[q] || q}`, selected: q === 5 }));
        }
        const grantLvInput = el('input', { type: 'number', className: 'input mono', min: '1', max: String(soulMeta.mohun.max_level || 10), value: '10', disabled: !editable });
        const grantCntInput = el('input', { type: 'number', className: 'input mono', min: '1', max: '24', value: '1', disabled: !editable });
        grantKindSel.addEventListener('change', () => {
          const isPill = Number(grantKindSel.value) === Number(soulMeta.mohun.exp_pill_kind_id);
          grantQualSel.disabled = !editable || isPill;
          grantLvInput.disabled = !editable || isPill;
        });
        const grantBtn = el('button', {
          type: 'button',
          className: 'btn btn-secondary btn-sm',
          text: '发放魔魂',
          disabled: !editable,
        });
        grantBtn.addEventListener('click', async () => {
          const kId = Number(grantKindSel.value);
          const isPill = kId === Number(soulMeta.mohun.exp_pill_kind_id);
          grantBtn.disabled = true;
          try {
            const res = await apiFetch(`/api/characters/${ch.char_id}/mohun`, {
              method: 'POST',
              body: {
                revision: ch.revision,
                action: 'grant_bag',
                kind_id: kId,
                quality: isPill ? 3 : Number(grantQualSel.value),
                level: isPill ? 1 : Number(grantLvInput.value),
                count: Number(grantCntInput.value || 1),
              },
            });
            state.drawer.data.character = res.character;
            state.drawer.data.extended = res.extended;
            state.drawer.rawJsonStale = true;
            showToast('已发放到魔魂背包', 'success');
            renderDrawerHeader();
            renderDrawerBody();
          } catch (err) {
            showToast(err.message || '发放魔魂失败', 'error');
          } finally {
            grantBtn.disabled = false;
          }
        });

        const mohunCard = el(
          'div',
          { className: 'drawer-section' },
          el(
            'div',
            { className: 'card-header' },
            el('h4', { className: 'drawer-section-title', text: '魔魂系统' }),
            el('div', { className: 'soul-section-bar' }, el('span', { className: 'info-pill mono', text: `背包 ${mohun.bag_used_slots || 0}/${mohun.bag_capacity || 8}` }), mSaveBtn)
          ),
          el(
            'div',
            { className: 'form-row-2' },
            el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '魔魂碎片 (0-999999)' }), fragInput),
            el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '猎魔碎片 (0-999999)' }), huntFragInput)
          ),
          el(
            'div',
            { className: 'form-row-2' },
            el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '魔魂经验池' }), expPoolInput),
            el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '背包扩容次数 (0-2)' }), expandSel)
          ),
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '人物已佩戴魔魂 (6 槽，同类型不可重复)' }), playerEditor.listEl),
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '宠物已佩戴魔魂 (6 槽，同类型不可重复)' }), petEditor.listEl),
          el(
            'div',
            { className: 'field-group' },
            el('div', { className: 'sub-tabs' }, bagTabBtn, huntTabBtn),
            el(
              'div',
              { className: 'table-wrap' },
              el(
                'table',
                { className: 'data-table' },
                el('thead', null, el('tr', null, el('th', { text: '实例 ID' }), el('th', { text: '名称' }), el('th', { text: '品质' }), el('th', { text: '等级' }), el('th', { text: '属性' }), el('th', { className: 'col-actions', text: '操作' }))),
                bagTableBody
              )
            )
          ),
          editable
            ? el(
                'div',
                { className: 'soul-grant-row' },
                el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '发放到魔魂背包' }), grantKindSel),
                el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '品质' }), grantQualSel),
                el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '等级' }), grantLvInput),
                el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '数量' }), grantCntInput),
                grantBtn
              )
            : null
        );

        body.replaceChildren(wuhunCard, mohunCard);
      })
      .catch((err) => {
        body.replaceChildren(el('div', { className: 'alert alert-danger', text: err.message || '加载武魂与魔魂配置失败' }));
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
  let mailFeatherEditor = null;
  let mailFabaoEditor = null;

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
        if (item.category === 'fabao') {
          $('mail-attach-count').value = '1';
          mailEquipEditor = null;
          mailFeatherEditor = null;
          mailFabaoEditor = createFabaoConfigEditor({ templateId: item.template_id });
          equipHost.classList.remove('hidden');
          equipHost.replaceChildren(mailFabaoEditor.root);
        } else if (item.category === 'equip') {
          $('mail-attach-count').value = '1';
          mailFeatherEditor = null;
          mailFabaoEditor = null;
          mailEquipEditor = createEquipConfigEditor({ templateId: item.template_id });
          equipHost.classList.remove('hidden');
          equipHost.replaceChildren(mailEquipEditor.root);
        } else if (item.category === 'feather') {
          $('mail-attach-count').value = '1';
          mailEquipEditor = null;
          mailFabaoEditor = null;
          mailFeatherEditor = createFeatherConfigEditor({ templateId: item.template_id });
          equipHost.classList.remove('hidden');
          equipHost.replaceChildren(mailFeatherEditor.root);
        } else {
          mailEquipEditor = null;
          mailFeatherEditor = null;
          mailFabaoEditor = null;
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
    mailFeatherEditor = null;
    mailFabaoEditor = null;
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

  function syncMailTargetScopeUI() {
    const scopeEl = $('mail-target-scope');
    if (!scopeEl) {
      return;
    }
    const scope = scopeEl.value || 'single';
    const isBatch = scope === 'all' || scope === 'online';
    const singleGroup = $('mail-single-receiver-group');
    const minLevelGroup = $('mail-min-level-group');
    if (singleGroup) {
      singleGroup.classList.toggle('hidden', isBatch);
    }
    if (minLevelGroup) {
      minLevelGroup.classList.toggle('hidden', !isBatch);
    }
    if (isBatch) {
      $('mail-receiver-id').value = '';
      $('mail-receiver-name').value = '';
    }
    const btn = $('mail-send-btn');
    if (btn) {
      if (scope === 'all') {
        btn.textContent = '群发全服';
      } else if (scope === 'online') {
        btn.textContent = '群发在线';
      } else {
        btn.textContent = '发送系统邮件';
      }
    }
  }

  async function handleSendSystemBroadcast(evt) {
    evt.preventDefault();
    if (!canOperate()) {
      return;
    }
    const msgEl = $('broadcast-message');
    const modeEl = $('broadcast-mode');
    const message = (msgEl.value || '').trim();
    const mode = modeEl.value || 'trumpet';
    if (!message) {
      showToast('请输入公告内容', 'warning');
      return;
    }
    const btn = $('btn-send-broadcast');
    btn.disabled = true;
    try {
      const res = await apiFetch('/api/system/broadcast', {
        method: 'POST',
        body: { message, mode },
      });
      showToast(`已发送 (${res.online_notified || 0})`, 'success');
      msgEl.value = '';
    } catch (err) {
      showToast(err.message || '发送失败', 'error');
    } finally {
      btn.disabled = false;
    }
  }

  const ANNOUNCEMENT_MODE_LABELS = {
    trumpet: '千里传音',
    marquee: '顶部滚动',
    both: '传音+飘字',
    floating: '屏幕飘字',
    system: '聊天栏',
  };

  function formatAnnouncementTrigger(task) {
    switch (task.trigger_type) {
      case 'daily':
        return `每天 ${task.schedule_time || '-'}`;
      case 'once':
        return `单次 ${task.schedule_time || '-'}`;
      case 'interval':
        return `每 ${task.interval_minutes || 0} 分钟`;
      case 'login':
        return '玩家登录';
      default:
        return task.trigger_type || '-';
    }
  }

  function renderAnnouncementTasksTable(tasks) {
    const tbody = $('dashboard-announcement-tasks');
    if (!tbody) {
      return;
    }
    if (!Array.isArray(tasks) || tasks.length === 0) {
      renderEmptyRow(tbody, 6, '暂无定时任务');
      return;
    }
    tbody.replaceChildren(
      ...tasks.map((task) => {
        const actions = [];
        if (canOperate()) {
          actions.push(
            el('button', {
              type: 'button',
              className: 'btn btn-secondary btn-xs',
              text: task.enabled ? '停用' : '启用',
              onClick: async () => {
                try {
                  await apiFetch(`/api/system/announcements/${task.task_id}`, {
                    method: 'PUT',
                    body: {
                      name: task.name || '',
                      trigger_type: task.trigger_type,
                      schedule_time: task.schedule_time || '',
                      interval_minutes: Number(task.interval_minutes || 0),
                      mode: task.mode || 'trumpet',
                      message: task.message || '',
                      enabled: !task.enabled,
                    },
                  });
                  showToast(task.enabled ? '已停用' : '已启用', 'success');
                  loadDashboard();
                } catch (err) {
                  showToast(err.message || '操作失败', 'error');
                }
              },
            }),
            el('button', {
              type: 'button',
              className: 'btn btn-secondary btn-xs',
              text: '编辑',
              onClick: () => openAnnouncementTaskModal(task),
            }),
            el('button', {
              type: 'button',
              className: 'btn btn-secondary btn-xs',
              text: '立即发',
              onClick: async () => {
                try {
                  const res = await apiFetch(`/api/system/announcements/${task.task_id}/run`, {
                    method: 'POST',
                    body: {},
                  });
                  showToast(`已发送 (${res.online_notified || 0})`, 'success');
                } catch (err) {
                  showToast(err.message || '发送失败', 'error');
                }
              },
            }),
            el('button', {
              type: 'button',
              className: 'btn btn-ghost-danger btn-xs',
              text: '删除',
              onClick: () => {
                openConfirmModal({
                  title: '删除定时任务',
                  message: `确认删除任务「${formatAnnouncementTrigger(task)}」？`,
                  confirmLabel: '删除',
                  danger: true,
                  onConfirm: async () => {
                    await apiFetch(`/api/system/announcements/${task.task_id}`, { method: 'DELETE' });
                    showToast('已删除', 'success');
                    loadDashboard();
                  },
                });
              },
            })
          );
        }
        return el(
          'tr',
          null,
          el('td', { className: 'mono', text: formatAnnouncementTrigger(task) }),
          el('td', { text: ANNOUNCEMENT_MODE_LABELS[task.mode] || task.mode || '-' }),
          el('td', { text: task.message || '-' }),
          el(
            'td',
            null,
            el('span', {
              className: `badge ${task.enabled ? 'badge-success' : 'badge-neutral'}`,
              text: task.enabled ? '启用' : '停用',
            })
          ),
          el('td', { className: 'mono text-muted', text: formatTime(task.last_triggered_at) }),
          el('td', { className: 'col-actions' }, el('div', { className: 'toolbar-actions' }, ...actions))
        );
      })
    );
  }

  function openAnnouncementTaskModal(existingTask) {
    const isEdit = Boolean(existingTask && existingTask.task_id);
    const triggerSel = el(
      'select',
      { className: 'select' },
      el('option', { value: 'daily', text: '每天定时' }),
      el('option', { value: 'interval', text: '间隔循环' }),
      el('option', { value: 'once', text: '单次定时' }),
      el('option', { value: 'login', text: '玩家登录' })
    );
    triggerSel.value = (existingTask && existingTask.trigger_type) || 'daily';

    const dailyInput = el('input', { type: 'time', className: 'input mono' });
    dailyInput.value = existingTask && existingTask.trigger_type === 'daily'
      ? (existingTask.schedule_time || '20:00')
      : '20:00';

    const onceInput = el('input', { type: 'datetime-local', className: 'input mono' });
    if (existingTask && existingTask.trigger_type === 'once' && existingTask.schedule_time) {
      onceInput.value = String(existingTask.schedule_time).replace(' ', 'T');
    }

    const intervalInput = el('input', {
      type: 'number',
      className: 'input mono',
      min: '1',
      max: '1440',
      value: existingTask && existingTask.trigger_type === 'interval'
        ? String(existingTask.interval_minutes || 30)
        : '30',
    });

    const modeSel = el(
      'select',
      { className: 'select' },
      el('option', { value: 'trumpet', text: '千里传音' }),
      el('option', { value: 'marquee', text: '顶部滚动' }),
      el('option', { value: 'both', text: '传音 + 飘字' }),
      el('option', { value: 'floating', text: '屏幕飘字' }),
      el('option', { value: 'system', text: '聊天栏' })
    );
    modeSel.value = (existingTask && existingTask.mode) || 'trumpet';

    const msgInput = el('input', {
      type: 'text',
      className: 'input',
      maxLength: 200,
      placeholder: '公告内容',
      value: (existingTask && existingTask.message) || '',
    });

    const enabledChk = el('input', { type: 'checkbox' });
    enabledChk.checked = existingTask ? Boolean(existingTask.enabled) : true;

    const dailyGroup = el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '每天时间' }), dailyInput);
    const onceGroup = el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '执行时间' }), onceInput);
    const intervalGroup = el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '间隔分钟 (1-1440)' }), intervalInput);

    function syncTriggerFields() {
      const tt = triggerSel.value;
      dailyGroup.classList.toggle('hidden', tt !== 'daily');
      onceGroup.classList.toggle('hidden', tt !== 'once');
      intervalGroup.classList.toggle('hidden', tt !== 'interval');
    }
    triggerSel.addEventListener('change', syncTriggerFields);
    syncTriggerFields();

    const cancelBtn = el('button', { type: 'button', className: 'btn btn-secondary', text: '取消', onClick: closeModal });
    const saveBtn = el('button', {
      type: 'button',
      className: 'btn btn-primary',
      text: '保存',
      onClick: async () => {
        const triggerType = triggerSel.value;
        const message = (msgInput.value || '').trim();
        if (!message) {
          showToast('请输入公告内容', 'warning');
          msgInput.focus();
          return;
        }
        let scheduleTime = '';
        let intervalMinutes = 0;
        if (triggerType === 'daily') {
          scheduleTime = (dailyInput.value || '').trim();
          if (!scheduleTime) {
            showToast('请选择每天触发时间', 'warning');
            dailyInput.focus();
            return;
          }
        } else if (triggerType === 'once') {
          scheduleTime = (onceInput.value || '').trim().replace('T', ' ');
          if (!scheduleTime) {
            showToast('请选择执行时间', 'warning');
            onceInput.focus();
            return;
          }
        } else if (triggerType === 'interval') {
          intervalMinutes = Number(intervalInput.value);
          if (!Number.isInteger(intervalMinutes) || intervalMinutes < 1 || intervalMinutes > 1440) {
            showToast('间隔分钟须在 1 到 1440 之间', 'warning');
            intervalInput.focus();
            return;
          }
        }

        saveBtn.disabled = true;
        try {
          const payload = {
            name: (existingTask && existingTask.name) || '',
            trigger_type: triggerType,
            schedule_time: scheduleTime,
            interval_minutes: intervalMinutes,
            mode: modeSel.value || 'trumpet',
            message,
            enabled: Boolean(enabledChk.checked),
          };
          if (isEdit) {
            await apiFetch(`/api/system/announcements/${existingTask.task_id}`, {
              method: 'PUT',
              body: payload,
            });
          } else {
            await apiFetch('/api/system/announcements', {
              method: 'POST',
              body: payload,
            });
          }
          closeModal();
          showToast(isEdit ? '已更新' : '已创建', 'success');
          loadDashboard();
        } catch (err) {
          showToast(err.message || '保存失败', 'error');
        } finally {
          saveBtn.disabled = false;
        }
      },
    });

    openModal({
      title: isEdit ? '编辑定时任务' : '新增定时任务',
      bodyNodes: [
        el('div', { className: 'form-stack' },
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '触发类型' }), triggerSel),
          dailyGroup,
          onceGroup,
          intervalGroup,
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '发送方式' }), modeSel),
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '公告内容' }), msgInput),
          el('label', { className: 'checkbox-label' }, enabledChk, el('span', { text: '启用任务' }))
        ),
      ],
      footerNodes: [cancelBtn, saveBtn],
    });
    msgInput.focus();
  }

  function openKickPlayerModal(playerSnap) {
    const reasonInput = el('input', {
      type: 'text',
      className: 'input',
      maxLength: 120,
      placeholder: '提示信息（可选）',
    });
    const cancelBtn = el('button', { type: 'button', className: 'btn btn-secondary', text: '取消', onClick: closeModal });
    const submitBtn = el('button', {
      type: 'button',
      className: 'btn btn-danger',
      text: '踢下线',
      onClick: async () => {
        submitBtn.disabled = true;
        try {
          const res = await apiFetch('/api/online/kick', {
            method: 'POST',
            body: { account_id: Number(playerSnap.account_id), reason: reasonInput.value.trim() },
          });
          closeModal();
          showToast(res.kicked ? '已踢下线' : '未在线', res.kicked ? 'success' : 'info');
          if (state.drawer.open && state.drawer.charId) {
            await reloadCharacterDrawer();
          }
          loadDashboard();
        } catch (err) {
          showToast(err.message || '操作失败', 'error');
        } finally {
          submitBtn.disabled = false;
        }
      },
    });
    openModal({
      title: '踢下线',
      bodyNodes: [
        el('div', { className: 'form-stack' },
          el('p', {
            className: 'alert-body mono',
            text: `${playerSnap.username || '-'} (#${playerSnap.account_id}) · ${playerSnap.char_name || '-'}`,
          }),
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '原因' }), reasonInput)
        ),
      ],
      footerNodes: [cancelBtn, submitBtn],
    });
    reasonInput.focus();
  }

  function openKickAllOnlineModal() {
    const confirmInput = el('input', {
      type: 'text',
      className: 'input mono',
      placeholder: 'KICK_ALL',
    });
    const reasonInput = el('input', {
      type: 'text',
      className: 'input',
      maxLength: 120,
      placeholder: '提示信息（可选）',
    });
    const cancelBtn = el('button', { type: 'button', className: 'btn btn-secondary', text: '取消', onClick: closeModal });
    const confirmBtn = el('button', {
      type: 'button',
      className: 'btn btn-danger',
      text: '确认',
      onClick: async () => {
        const confirmVal = confirmInput.value.trim();
        if (confirmVal !== 'KICK_ALL') {
          showToast('请输入确认口令 KICK_ALL', 'warning');
          confirmInput.focus();
          return;
        }
        confirmBtn.disabled = true;
        try {
          const res = await apiFetch('/api/online/kick-all', {
            method: 'POST',
            body: { confirm: confirmVal, reason: reasonInput.value.trim() },
          });
          closeModal();
          showToast(`已踢出 ${res.kicked_count || 0} 人`, 'success');
          if (state.drawer.open && state.drawer.charId) {
            await reloadCharacterDrawer();
          }
          loadDashboard();
        } catch (err) {
          showToast(err.message || '操作失败', 'error');
        } finally {
          confirmBtn.disabled = false;
        }
      },
    });
    openModal({
      title: '全部踢出',
      bodyNodes: [
        el('div', { className: 'form-stack' },
          el('p', { className: 'alert-body', text: '将断开所有在线连接。' }),
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '原因' }), reasonInput),
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '确认口令' }), confirmInput)
        ),
      ],
      footerNodes: [cancelBtn, confirmBtn],
    });
    confirmInput.focus();
  }

  function renderServerOpsPanel(maintenance, fubenReset) {
    state.maintenance = maintenance || { enabled: false, message: '' };
    const badge = $('dashboard-maintenance-badge');
    const toggleBtn = $('btn-toggle-maintenance');
    const msgInput = $('ops-maintenance-message');
    if (badge) {
      const enabled = Boolean(state.maintenance.enabled);
      badge.className = `badge ${enabled ? 'badge-danger' : 'badge-success'}`;
      badge.textContent = enabled ? '维护中（禁止进入）' : '运行中';
    }
    if (msgInput && document.activeElement !== msgInput) {
      msgInput.value = state.maintenance.message || '服务器正在维护中，请稍后再试。';
    }
    if (toggleBtn) {
      const enabled = Boolean(state.maintenance.enabled);
      toggleBtn.className = enabled ? 'btn btn-primary' : 'btn btn-danger';
      toggleBtn.textContent = enabled ? '关闭维护（恢复开服）' : '开启维护（踢出全员）';
    }

    const fubenBadge = $('dashboard-fuben-reset-badge');
    if (fubenBadge) {
      const boundarySec = Number((fubenReset && fubenReset.effective_boundary) || 0);
      fubenBadge.textContent = boundarySec > 0 ? `副本重置基准: ${formatTime(boundarySec * 1000)}` : '副本重置基准: 今日零点';
    }
    syncPurgeModeInput();
    syncUnbindModeInput();
  }

  function syncPurgeModeInput() {
    const modeEl = $('ops-purge-mode');
    const valEl = $('ops-purge-value');
    if (!modeEl || !valEl) {
      return;
    }
    const mode = modeEl.value;
    if (mode === 'all_fabao') {
      valEl.disabled = true;
      valEl.value = '';
      valEl.placeholder = '将清理全服所有角色的法宝（背包/身上/仓库/邮件/回购）';
    } else if (mode === 'template_id') {
      valEl.disabled = false;
      valEl.placeholder = '输入物品模板 ID（支持负数原型 ID）';
    } else {
      valEl.disabled = false;
      valEl.placeholder = '输入物品名称（如：昊天塔）';
    }
  }

  function syncUnbindModeInput() {
    const modeEl = $('ops-unbind-mode');
    const valEl = $('ops-unbind-value');
    if (!modeEl || !valEl) {
      return;
    }
    const mode = modeEl.value;
    if (mode === 'all_fabao') {
      valEl.disabled = true;
      valEl.value = '';
      valEl.placeholder = '将解除全服所有角色已绑定法宝的绑定状态';
    } else if (mode === 'template_id') {
      valEl.disabled = false;
      valEl.placeholder = '输入物品模板 ID（支持负数原型 ID）';
    } else {
      valEl.disabled = false;
      valEl.placeholder = '输入物品名称（如：昊天塔、法宝打磨石）';
    }
  }

  async function handleToggleMaintenance() {
    if (!canOperate()) {
      return;
    }
    const currentlyEnabled = Boolean(state.maintenance && state.maintenance.enabled);
    const nextEnabled = !currentlyEnabled;
    const msgInput = $('ops-maintenance-message');
    const msg = (msgInput ? msgInput.value : '').trim();

    if (nextEnabled) {
      const cancelBtn = el('button', { type: 'button', className: 'btn btn-secondary', text: '取消', onClick: closeModal });
      const confirmBtn = el('button', {
        type: 'button',
        className: 'btn btn-danger',
        text: '确认开启维护',
        onClick: async () => {
          confirmBtn.disabled = true;
          try {
            const res = await apiFetch('/api/system/maintenance', {
              method: 'PUT',
              body: { enabled: true, message: msg },
            });
            closeModal();
            showToast(`已开启维护模式，踢出在线玩家 ${res.kicked_count || 0} 人`, 'success');
            loadDashboard();
          } catch (err) {
            showToast(err.message || '开启维护失败', 'error');
          } finally {
            confirmBtn.disabled = false;
          }
        },
      });
      openModal({
        title: '开启服务器维护',
        bodyNodes: [
          el('p', { className: 'alert-body', text: '开启维护后将立即踢出所有在线玩家并禁止任何人进入游戏，直到手动关闭维护。' }),
        ],
        footerNodes: [cancelBtn, confirmBtn],
      });
      return;
    }

    const btn = $('btn-toggle-maintenance');
    if (btn) btn.disabled = true;
    try {
      await apiFetch('/api/system/maintenance', {
        method: 'PUT',
        body: { enabled: false, message: msg },
      });
      showToast('已关闭维护模式，玩家可正常进入游戏', 'success');
      loadDashboard();
    } catch (err) {
      showToast(err.message || '关闭维护失败', 'error');
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  async function handleFubenResetClick() {
    if (!canOperate()) {
      return;
    }
    const charEl = $('ops-fuben-char-id');
    const rawCharId = charEl ? charEl.value.trim() : '';
    const charId = rawCharId ? Number(rawCharId) : 0;
    if (rawCharId && (!Number.isInteger(charId) || charId <= 0)) {
      showToast('角色 ID 必须为正整数', 'warning');
      return;
    }
    const btn = $('btn-fuben-reset-now');
    if (btn) btn.disabled = true;
    try {
      const body = charId > 0 ? { char_id: charId } : {};
      const res = await apiFetch('/api/system/fuben-reset', { method: 'POST', body });
      if (charId > 0) {
        showToast(`已重置角色 #${charId} 的今日副本进入次数`, 'success');
        if (charEl) charEl.value = '';
      } else {
        showToast(`已重置全服副本进入时间（同步清空在线 ${res.cleared_online || 0} 人）`, 'success');
      }
      loadDashboard();
    } catch (err) {
      showToast(err.message || '重置副本失败', 'error');
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  function buildPurgePayload(dryRun, confirmCode) {
    const mode = $('ops-purge-mode') ? $('ops-purge-mode').value : 'all_fabao';
    const rawVal = $('ops-purge-value') ? $('ops-purge-value').value.trim() : '';
    const payload = { mode, dry_run: dryRun };
    if (confirmCode) {
      payload.confirm = confirmCode;
    }
    if (mode === 'name') {
      if (!rawVal) {
        throw new Error('请输入要删除的物品名称');
      }
      payload.item_name = rawVal;
    } else if (mode === 'template_id') {
      const tid = Number(rawVal);
      if (!rawVal || !Number.isInteger(tid) || tid === 0) {
        throw new Error('请输入有效的非零物品模板 ID');
      }
      payload.template_id = tid;
    }
    return payload;
  }

  function renderPurgeResultBox(result) {
    const box = $('ops-purge-result');
    if (!box || !result) {
      return;
    }
    const b = result.breakdown || {};
    const prefix = result.dry_run ? '[预览]' : '[已删除]';
    const sample = Array.isArray(result.sample_characters) && result.sample_characters.length > 0
      ? ` | 涉及角色示例: ${result.sample_characters.join(', ')}`
      : '';
    box.textContent =
      `${prefix} 扫描 ${result.scanned_characters || 0} 角色，命中 ${result.affected_characters || 0} 角色` +
      `（在线 ${result.affected_online || 0}，踢出 ${result.kicked_online || 0}），` +
      `共 ${result.total_items_removed || 0} 件` +
      `（背包 ${b.bag || 0} / 材料 ${b.material_bag || 0} / 装备 ${b.equipment || 0} / 法宝 ${b.fabao || 0} / 仓库 ${b.storage || 0} / 精魄 ${b.essence_slot || 0} / 回购 ${b.buyback || 0} / 邮件 ${result.mails_cleared || 0}）` +
      sample;
    box.classList.remove('hidden');
  }

  async function handleGlobalItemPurgePreview() {
    if (!isSuperAdmin()) {
      return;
    }
    let payload;
    try {
      payload = buildPurgePayload(true, '');
    } catch (err) {
      showToast(err.message, 'warning');
      return;
    }
    const btn = $('btn-purge-preview');
    if (btn) btn.disabled = true;
    try {
      const res = await apiFetch('/api/system/items/purge', { method: 'POST', body: payload });
      renderPurgeResultBox(res.result);
      showToast(`预览完成：命中 ${res.result ? res.result.total_items_removed : 0} 件物品`, 'info');
    } catch (err) {
      showToast(err.message || '预览失败', 'error');
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  function openGlobalItemPurgeModal() {
    if (!isSuperAdmin()) {
      return;
    }
    let previewPayload;
    try {
      previewPayload = buildPurgePayload(false, 'DELETE_ALL_ITEMS');
    } catch (err) {
      showToast(err.message, 'warning');
      return;
    }
    const targetDesc = previewPayload.mode === 'all_fabao'
      ? '全服所有法宝（背包/装备/法宝栏/仓库/回购/邮件）'
      : previewPayload.mode === 'name'
        ? `全服所有名称为【${previewPayload.item_name}】的物品`
        : `全服所有模板 ID 为 ${previewPayload.template_id} 的物品`;
    const confirmInput = el('input', {
      type: 'text',
      className: 'input mono',
      placeholder: 'DELETE_ALL_ITEMS',
    });
    const cancelBtn = el('button', { type: 'button', className: 'btn btn-secondary', text: '取消', onClick: closeModal });
    const confirmBtn = el('button', {
      type: 'button',
      className: 'btn btn-danger',
      text: '确认彻底删除',
      onClick: async () => {
        const confirmVal = confirmInput.value.trim();
        if (confirmVal !== 'DELETE_ALL_ITEMS') {
          showToast('请输入确认口令 DELETE_ALL_ITEMS', 'warning');
          confirmInput.focus();
          return;
        }
        confirmBtn.disabled = true;
        try {
          const payload = buildPurgePayload(false, confirmVal);
          const res = await apiFetch('/api/system/items/purge', { method: 'POST', body: payload });
          closeModal();
          renderPurgeResultBox(res.result);
          showToast(`清理完成：共删除 ${res.result ? res.result.total_items_removed : 0} 件物品`, 'success');
          loadDashboard();
        } catch (err) {
          showToast(err.message || '全服删除失败', 'error');
        } finally {
          confirmBtn.disabled = false;
        }
      },
    });
    openModal({
      title: '全服彻底删除物品',
      bodyNodes: [
        el('div', { className: 'form-stack' },
          el('p', { className: 'alert-body', text: `即将彻底清除：${targetDesc}。命中该物品的在线玩家会被先存档踢下线再清理，删除后不可恢复。` }),
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '请输入确认口令 DELETE_ALL_ITEMS' }), confirmInput)
        ),
      ],
      footerNodes: [cancelBtn, confirmBtn],
    });
    confirmInput.focus();
  }

  function buildUnbindPayload(dryRun, confirmCode) {
    const mode = $('ops-unbind-mode') ? $('ops-unbind-mode').value : 'name';
    const rawVal = $('ops-unbind-value') ? $('ops-unbind-value').value.trim() : '';
    const includeMails = Boolean($('ops-unbind-include-mails') && $('ops-unbind-include-mails').checked);
    const payload = { mode, include_mails: includeMails, dry_run: dryRun };
    if (confirmCode) {
      payload.confirm = confirmCode;
    }
    if (mode === 'name') {
      if (!rawVal) {
        throw new Error('请输入要解绑的物品名称');
      }
      payload.item_name = rawVal;
    } else if (mode === 'template_id') {
      const tid = Number(rawVal);
      if (!rawVal || !Number.isInteger(tid) || tid === 0) {
        throw new Error('请输入有效的非零物品模板 ID');
      }
      payload.template_id = tid;
    }
    return payload;
  }

  function renderUnbindResultBox(result) {
    const box = $('ops-unbind-result');
    if (!box || !result) {
      return;
    }
    const b = result.breakdown || {};
    const prefix = result.dry_run ? '[预览]' : '[已解绑]';
    const sample = Array.isArray(result.sample_characters) && result.sample_characters.length > 0
      ? ` | 涉及角色示例: ${result.sample_characters.join(', ')}`
      : '';
    box.textContent =
      `${prefix} 扫描 ${result.scanned_characters || 0} 角色，命中 ${result.affected_characters || 0} 角色` +
      `（在线 ${result.affected_online || 0}，踢出 ${result.kicked_online || 0}），` +
      `共解绑 ${result.total_items_unbound || 0} 件` +
      `（背包 ${b.bag || 0} / 材料 ${b.material_bag || 0} / 装备 ${b.equipment || 0} / 法宝 ${b.fabao || 0} / 仓库 ${b.storage || 0} / 精魄 ${b.essence_slot || 0} / 回购 ${b.buyback || 0} / 邮件 ${result.mails_unbound || 0}）` +
      sample;
    box.classList.remove('hidden');
  }

  async function handleGlobalItemUnbindPreview() {
    if (!isSuperAdmin()) {
      return;
    }
    let payload;
    try {
      payload = buildUnbindPayload(true, '');
    } catch (err) {
      showToast(err.message, 'warning');
      return;
    }
    const btn = $('btn-unbind-preview');
    if (btn) btn.disabled = true;
    try {
      const res = await apiFetch('/api/system/items/unbind', { method: 'POST', body: payload });
      renderUnbindResultBox(res.result);
      showToast(`预览完成：命中 ${res.result ? res.result.total_items_unbound : 0} 件已绑定物品`, 'info');
    } catch (err) {
      showToast(err.message || '预览失败', 'error');
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  function openGlobalItemUnbindModal() {
    if (!isSuperAdmin()) {
      return;
    }
    let previewPayload;
    try {
      previewPayload = buildUnbindPayload(false, 'UNBIND_ALL_ITEMS');
    } catch (err) {
      showToast(err.message, 'warning');
      return;
    }
    const mailSuffix = previewPayload.include_mails ? '（含未领邮件附件）' : '（不含未领邮件附件）';
    const targetDesc = previewPayload.mode === 'all_fabao'
      ? `全服所有已绑定法宝${mailSuffix}`
      : previewPayload.mode === 'name'
        ? `全服所有名称为【${previewPayload.item_name}】的已绑定物品${mailSuffix}`
        : `全服所有模板 ID 为 ${previewPayload.template_id} 的已绑定物品${mailSuffix}`;
    const confirmInput = el('input', {
      type: 'text',
      className: 'input mono',
      placeholder: 'UNBIND_ALL_ITEMS',
    });
    const cancelBtn = el('button', { type: 'button', className: 'btn btn-secondary', text: '取消', onClick: closeModal });
    const confirmBtn = el('button', {
      type: 'button',
      className: 'btn btn-primary',
      text: '确认批量解绑',
      onClick: async () => {
        const confirmVal = confirmInput.value.trim();
        if (confirmVal !== 'UNBIND_ALL_ITEMS') {
          showToast('请输入确认口令 UNBIND_ALL_ITEMS', 'warning');
          confirmInput.focus();
          return;
        }
        confirmBtn.disabled = true;
        try {
          const payload = buildUnbindPayload(false, confirmVal);
          const res = await apiFetch('/api/system/items/unbind', { method: 'POST', body: payload });
          closeModal();
          renderUnbindResultBox(res.result);
          showToast(`解绑完成：共解绑 ${res.result ? res.result.total_items_unbound : 0} 件物品`, 'success');
          loadDashboard();
        } catch (err) {
          showToast(err.message || '全服解绑失败', 'error');
        } finally {
          confirmBtn.disabled = false;
        }
      },
    });
    openModal({
      title: '全服批量解除物品绑定',
      bodyNodes: [
        el('div', { className: 'form-stack' },
          el('p', { className: 'alert-body', text: `即将解除绑定：${targetDesc}。命中该物品的在线玩家会被先存档踢下线再解绑。` }),
          el('div', { className: 'field-group' }, el('label', { className: 'field-label', text: '请输入确认口令 UNBIND_ALL_ITEMS' }), confirmInput)
        ),
      ],
      footerNodes: [cancelBtn, confirmBtn],
    });
    confirmInput.focus();
  }

  async function handleSendGmMail(evt) {
    evt.preventDefault();
    if (!canOperate()) {
      return;
    }

    const scopeEl = $('mail-target-scope');
    const targetScope = scopeEl ? scopeEl.value || 'single' : 'single';
    const isBatch = targetScope === 'all' || targetScope === 'online';
    const minLevelRaw = $('mail-min-level') ? $('mail-min-level').value.trim() : '';
    const receiverIdRaw = $('mail-receiver-id').value.trim();
    const receiverName = $('mail-receiver-name').value.trim();
    const senderName = $('mail-sender-name').value.trim() || '系统';
    const title = $('mail-title').value.trim();
    const content = $('mail-content').value.trim();
    const silver = parseOptionalInt($('mail-silver').value);

    let minLevel = null;
    if (isBatch && minLevelRaw !== '') {
      minLevel = parseOptionalInt(minLevelRaw);
      if (Number.isNaN(minLevel) || minLevel < 1 || minLevel > 125) {
        showToast('最低等级筛选必须在 1 至 125 之间', 'warning');
        return;
      }
    }

    const receiverCharId = parseOptionalInt(receiverIdRaw);
    if (!isBatch) {
      if (receiverIdRaw !== '' && (Number.isNaN(receiverCharId) || receiverCharId < 1)) {
        showToast('收件角色 ID 必须为正整数', 'warning');
        return;
      }
      if (!receiverCharId && !receiverName) {
        showToast('请填写收件角色 ID 或收件角色名', 'warning');
        return;
      }
    }
    if (!title) {
      showToast('邮件标题不能为空', 'warning');
      return;
    }
    if (silver === null || Number.isNaN(silver) || silver < 0) {
      showToast('附带银两必须为非负整数', 'warning');
      return;
    }

    if (isBatch) {
      const scopeLabel = targetScope === 'all' ? '全服' : '在线';
      const levelTip = minLevel !== null ? ` (Lv>=${minLevel})` : '';
      if (!window.confirm(`确认向${scopeLabel}${levelTip}发送《${title}》？`)) {
        return;
      }
    }

    const payload = {
      target_scope: targetScope,
      receiver_char_id: isBatch ? 0 : receiverCharId || 0,
      receiver_name: isBatch ? '' : receiverName,
      sender_name: senderName,
      title,
      content,
      silver_coins: silver,
    };
    if (isBatch && minLevel !== null) {
      payload.min_level = minLevel;
    }

    if (state.mails.selectedAttachment) {
      const count = parseOptionalInt($('mail-attach-count').value);
      if (!count || Number.isNaN(count) || count < 1) {
        showToast('附件物品数量必须为正整数', 'warning');
        return;
      }
      let templateId = state.mails.selectedAttachment.template_id;
      let equipSpec = null;
      let featherSpec = null;
      let fabaoSpec = null;
      if (state.mails.selectedAttachment.category === 'fabao' && mailFabaoEditor) {
        const result = mailFabaoEditor.getResult();
        if (result.error) {
          showToast(result.error, 'warning');
          return;
        }
        templateId = result.templateId;
        fabaoSpec = result.spec;
      } else if (state.mails.selectedAttachment.category === 'equip' && mailEquipEditor) {
        const result = mailEquipEditor.getResult();
        if (result.error) {
          showToast(result.error, 'warning');
          return;
        }
        templateId = result.templateId;
        equipSpec = result.spec;
      } else if (state.mails.selectedAttachment.category === 'feather' && mailFeatherEditor) {
        const result = mailFeatherEditor.getResult();
        if (result.error) {
          showToast(result.error, 'warning');
          return;
        }
        templateId = result.templateId;
        featherSpec = result.spec;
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
      if (featherSpec) {
        payload.attachment.feather_spec = featherSpec;
      }
      if (fabaoSpec) {
        payload.attachment.fabao_spec = fabaoSpec;
      }
    }

    const btn = $('mail-send-btn');
    btn.disabled = true;
    try {
      const res = await apiFetch('/api/mails/send', { method: 'POST', body: payload });
      if (isBatch) {
        showToast(`已发送 ${res.sent_count || 0} 封`, 'success');
      } else {
        showToast('系统邮件发送成功', 'success');
      }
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
      $('accounts-online').value = '';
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
      $('chars-race').value = '';
      $('chars-min-level').value = '';
      $('chars-max-level').value = '';
      state.characters.page = 1;
      loadCharacters();
    });

    $('gm-mail-form').addEventListener('submit', handleSendGmMail);
    if ($('mail-target-scope')) {
      $('mail-target-scope').addEventListener('change', syncMailTargetScopeUI);
      syncMailTargetScopeUI();
    }
    if ($('dashboard-broadcast-form')) {
      $('dashboard-broadcast-form').addEventListener('submit', handleSendSystemBroadcast);
    }
    if ($('btn-add-announcement-task')) {
      $('btn-add-announcement-task').addEventListener('click', () => openAnnouncementTaskModal(null));
    }
    if ($('btn-kick-all-online')) {
      $('btn-kick-all-online').addEventListener('click', openKickAllOnlineModal);
    }
    if ($('btn-toggle-maintenance')) {
      $('btn-toggle-maintenance').addEventListener('click', handleToggleMaintenance);
    }
    if ($('btn-fuben-reset-now')) {
      $('btn-fuben-reset-now').addEventListener('click', handleFubenResetClick);
    }
    if ($('ops-purge-mode')) {
      $('ops-purge-mode').addEventListener('change', syncPurgeModeInput);
      syncPurgeModeInput();
    }
    if ($('btn-purge-preview')) {
      $('btn-purge-preview').addEventListener('click', handleGlobalItemPurgePreview);
    }
    if ($('btn-purge-execute')) {
      $('btn-purge-execute').addEventListener('click', openGlobalItemPurgeModal);
    }
    if ($('ops-unbind-mode')) {
      $('ops-unbind-mode').addEventListener('change', syncUnbindModeInput);
      syncUnbindModeInput();
    }
    if ($('btn-unbind-preview')) {
      $('btn-unbind-preview').addEventListener('click', handleGlobalItemUnbindPreview);
    }
    if ($('btn-unbind-execute')) {
      $('btn-unbind-execute').addEventListener('click', openGlobalItemUnbindModal);
    }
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
