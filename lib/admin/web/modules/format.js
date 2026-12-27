// 纯前端常量表、安全 DOM 构造与数据格式化模块（供 app.js 以 ES Module 导入）

export const SECT_NAMES = {
  1: '无双',
  2: '影舞',
  3: '碧云',
  4: '蜀山',
  5: '昆仑',
  6: '蓬莱',
  7: '星魂',
  8: '天玄',
};

export const SECT_DESCRIPTIONS = {
  1: '物理 · 长枪',
  2: '物理 · 匕首',
  3: '物理 · 长弓',
  4: '物理 · 长剑',
  5: '法术 · 法杖',
  6: '法术 · 仙环',
  7: '法术 · 招魂幡',
  8: '法术 · 短杖',
};

export const RACE_NAMES = {
  1: '人族',
  2: '妖族',
  3: '海族',
  4: '羽族',
};

export const RACE_DESCRIPTIONS = {
  1: '体质与物防均衡',
  2: '物攻与气血成长最高',
  3: '双防成长最高',
  4: '法攻成长最高',
};

export const ACCOUNT_STATUS = {
  0: { label: '正常', cls: 'badge-success' },
  1: { label: '禁言', cls: 'badge-warning' },
  2: { label: '封禁', cls: 'badge-danger' },
};

export const CHAR_STATUS = {
  0: { label: '正常', cls: 'badge-success' },
  1: { label: '冻结', cls: 'badge-warning' },
  2: { label: '在售', cls: 'badge-info' },
};

export const ROLE_META = {
  readonly: { label: '只读只查', cls: 'badge-neutral' },
  operator: { label: '运维操作员', cls: 'badge-info' },
  superadmin: { label: '超级管理员', cls: 'badge-gold' },
};

export const CATEGORY_META = {
  equip: { label: '装备', cls: 'badge-gold' },
  fabao: { label: '成品法宝', cls: 'badge-gold' },
  fabao_material: { label: '法宝材料', cls: 'badge-success' },
  feather: { label: '成品羽毛', cls: 'badge-info' },
  consumable: { label: '消耗品', cls: 'badge-info' },
  material: { label: '材料', cls: 'badge-success' },
};

export const VIEW_META = {
  dashboard: { title: '概览', subtitle: 'sqlite · overview' },
  accounts: { title: '账号', subtitle: 'table: accounts' },
  characters: { title: '角色', subtitle: 'table: characters' },
  mails: { title: '邮件 / 发物', subtitle: 'table: mails' },
  transfers: { title: '转移记录', subtitle: 'table: character_transfers' },
  audit: { title: '审计与安全', subtitle: 'table: admin_audit_logs' },
};

export function $(id) {
  return document.getElementById(id);
}

export function appendChildSafe(parent, child) {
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

export function el(tag, props, ...children) {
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

export function formatNumber(n) {
  if (n === undefined || n === null || Number.isNaN(Number(n))) {
    return '0';
  }
  return Number(n).toLocaleString('zh-CN');
}

export function formatBytes(bytes) {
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

export function formatTime(raw) {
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

export function shortHash(hash) {
  if (!hash) {
    return '-';
  }
  const s = String(hash);
  if (s.length <= 16) {
    return s;
  }
  return `${s.slice(0, 10)}...${s.slice(-6)}`;
}

export function statusBadge(map, code) {
  const info = map[code] || { label: `未知(${code})`, cls: 'badge-neutral' };
  return el('span', { className: `badge ${info.cls}`, text: info.label });
}

export function categoryBadge(cat) {
  const info = CATEGORY_META[cat] || { label: cat || '未知', cls: 'badge-neutral' };
  return el('span', { className: `badge ${info.cls}`, text: info.label });
}

export function sectRaceLabel(sectCode, raceCode, gender) {
  const sect = SECT_NAMES[sectCode] || `门派${sectCode}`;
  const race = RACE_NAMES[raceCode] || `种族${raceCode}`;
  const sex = gender === 0 ? '女' : gender === 1 ? '男' : '';
  return sex ? `${sect} · ${race}(${sex})` : `${sect} · ${race}`;
}

export function parseOptionalInt(raw) {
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

export function mohunQualityMultiplier(q) {
  switch (Number(q)) {
    case 5: return 1.0;
    case 4: return 0.5;
    case 3: return 0.25;
    case 2: return 0.125;
    default: return 0.0625;
  }
}

export function formatMohunStatValue(statName, rawVal, isPercent) {
  if (!statName) {
    return '-';
  }
  if (isPercent) {
    return `${statName} +${(Number(rawVal || 0) / 100).toFixed(2)}%`;
  }
  return `${statName} +${Number(rawVal || 0)}`;
}

export function computeMohunPreview(kindDef, quality, level) {
  if (!kindDef) {
    return '空槽';
  }
  if (kindDef.kind_id === 100) {
    return '经验 +500';
  }
  const lvl = Math.max(1, Math.min(10, Number(level || 1)));
  const raw = Math.round(Number(kindDef.immortal_max_val || 0) * mohunQualityMultiplier(quality) * lvl / 10);
  return formatMohunStatValue(kindDef.stat_name, raw, Boolean(kindDef.is_percent));
}

export function wuhunTierName(level) {
  const lv = Number(level || 0);
  if (lv >= 100) return '仙品';
  if (lv >= 79) return '精品';
  if (lv >= 59) return '上品';
  if (lv >= 39) return '良品';
  return '凡品';
}

export function wuhunTierBadgeClass(level) {
  const lv = Number(level || 0);
  if (lv >= 100) return 'badge-gold';
  if (lv >= 79) return 'badge-warning';
  if (lv >= 59) return 'badge-info';
  if (lv >= 39) return 'badge-success';
  return 'badge-neutral';
}

export function formatFeatherStats(stats) {
  if (!stats) {
    return '';
  }
  const list = [];
  if (stats.phys_atk) list.push(`攻+${stats.phys_atk}`);
  if (stats.mag_atk) list.push(`法+${stats.mag_atk}`);
  if (stats.phys_def) list.push(`防+${stats.phys_def}`);
  if (stats.mag_def) list.push(`抗+${stats.mag_def}`);
  if (stats.max_hp) list.push(`血+${stats.max_hp}`);
  return list.join('/');
}

export function formatFabaoStats(stats) {
  if (!stats) {
    return '';
  }
  const fmtPct = (bp) => {
    const val = Number(bp || 0) / 100;
    return `${Number.isInteger(val) ? val : val.toFixed(1)}%`;
  };
  const list = [];
  if (stats.max_hp) list.push(`血+${stats.max_hp}`);
  if (stats.max_hp_percent) list.push(`血%+${fmtPct(stats.max_hp_percent)}`);
  if (stats.phys_penetrate) list.push(`破防+${fmtPct(stats.phys_penetrate)}`);
  if (stats.mag_penetrate) list.push(`法破+${fmtPct(stats.mag_penetrate)}`);
  if (stats.defense_enhance) list.push(`防强+${fmtPct(stats.defense_enhance)}`);
  if (stats.mag_def_enhance) list.push(`抗强+${fmtPct(stats.mag_def_enhance)}`);
  if (stats.phys_damage_bonus) list.push(`物伤+${fmtPct(stats.phys_damage_bonus)}`);
  if (stats.mag_damage_bonus) list.push(`法伤+${fmtPct(stats.mag_damage_bonus)}`);
  if (stats.phys_damage_reduce) list.push(`物免+${fmtPct(stats.phys_damage_reduce)}`);
  if (stats.mag_damage_reduce) list.push(`法免+${fmtPct(stats.mag_damage_reduce)}`);
  return list.join('/');
}
