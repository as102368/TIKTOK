const proxyWorkspace = {
  tab: 'subscriptions', id: '', node: '', query: '', region: '', order: 'provider', page: 0,
  targets: new Set(), cached: new Map(), probes: new Map(), runtime: null, lastConnection: null, busy: false,
};

const proxyRegions = [
  ['日本', /日本|东京|大阪|🇯🇵|\bJP\b|Japan|Tokyo|Osaka/i],
  ['美国', /美国|洛杉矶|纽约|西雅图|🇺🇸|\bUS\b|\bUSA\b|Los Angeles|Seattle|New York/i],
  ['新加坡', /新加坡|🇸🇬|\bSG\b|Singapore/i],
  ['英国', /英国|伦敦|曼彻斯特|🇬🇧|\bUK\b|\bGB\b|London|Manchester/i],
  ['香港', /香港|🇭🇰|\bHK\b|Hong Kong/i],
  ['台湾', /台湾|台北|🇹🇼|\bTW\b|Taiwan|Taipei/i],
  ['韩国', /韩国|首尔|🇰🇷|\bKR\b|Korea|Seoul/i],
  ['澳大利亚', /澳大利亚|悉尼|🇦🇺|\bAU\b|Australia|Sydney/i],
];

function proxyRegion(name) {
  return proxyRegions.find(([, pattern]) => pattern.test(name))?.[0] || '其他地区';
}

function proxyData() {
  const subscriptions = state.subscriptions || [];
  const accounts = state.accounts || [];
  const accountIDs = new Set(accounts.map(account => account.ID));
  for (const id of proxyWorkspace.targets) {
    if (!accountIDs.has(id)) proxyWorkspace.targets.delete(id);
  }
  if (!subscriptions.some(sub => sub.ID === proxyWorkspace.id)) {
    proxySetSelection(subscriptions[0]?.ID || '');
  }
  const sub = subscriptions.find(item => item.ID === proxyWorkspace.id);
  const cached = proxyWorkspace.cached.get(sub?.ID);
  const loaded = Boolean(cached && cached.revision === sub?.Updated);
  const nodes = loaded ? cached.nodes : [];
  if (!nodes.some(node => node.Name === proxyWorkspace.node)) proxyWorkspace.node = '';
  const probes = (loaded ? proxyWorkspace.probes.get(sub.ID) : null) || new Map();
  return { subscriptions, accounts, sub, nodes, probes, loaded };
}

function proxyMetrics(data) {
  const { subscriptions, nodes, probes } = data;
  const delays = nodes.map(node => probes.get(node.Name)).filter(probe => probe && !probe.Error && probe.Delay > 0).map(probe => probe.Delay);
  const mean = delays.length ? Math.round(delays.reduce((sum, delay) => sum + delay, 0) / delays.length) : '—';
  const info = [
    ['订阅数量', subscriptions.length, 'layers', 'rose'], ['当前订阅节点', data.sub && !data.loaded ? '—' : nodes.length, 'link', 'cyan'],
    ['测速可用节点', probes.size ? delays.length : '—', 'check', 'green'], ['已测平均延迟', mean === '—' ? mean : `${mean} ms`, 'activity', 'rose'],
  ];
  return `<div class="cards proxy-metrics">${info.map(([label, count, symbol, color]) => `<section class="card proxy-metric"><span class="proxy-metric-icon ${color}">${icon(symbol)}</span><div><span>${label}</span><strong>${count}</strong></div></section>`).join('')}</div>`;
}

function proxySourceList(data) {
  const { subscriptions, sub } = data;
  return `<aside class="panel proxy-sources"><div class="panel-header"><h2>订阅源 <span>(${subscriptions.length})</span></h2><button class="btn primary" data-action="proxyAdd">${icon('plus')} 新增</button></div>
    ${subscriptions.length ? `<div class="proxy-source-list">${subscriptions.map(item => {
      const cached = proxyWorkspace.cached.get(item.ID);
      const active = item.ID === sub?.ID;
      const count = cached?.revision === item.Updated ? cached.nodes.length : null;
      return `<button class="proxy-source ${active ? 'active' : ''}" data-action="proxySelect" data-id="${esc(item.ID)}" aria-pressed="${active}"><i>${icon('link')}</i><span><b>${esc(item.Name)}</b><small>${esc(String(item.Updated || '').split('/')[0] || '尚未更新')}</small><small>${count === null ? '等待加载节点' : `${count} 个节点`}</small></span></button>`;
    }).join('')}</div>` : '<p class="proxy-empty">粘贴 HTTPS 链接导入订阅，或先配置 Mihomo 内核。</p>'}</aside>`;
}

function proxySubscriptionForm(sub) {
  const hasSub = Boolean(sub);
  return `<section class="panel proxy-link"><div class="panel-header"><h2>${icon('link')} ${hasSub ? '订阅链接' : '导入订阅'}</h2>${hasSub ? `<button class="btn proxy-outline-danger" data-action="proxyRemove" data-id="${esc(sub.ID)}">删除订阅</button>` : ''}</div><form class="proxy-link-form" data-submit="proxySave" data-id="${esc(sub?.ID || '')}"><input class="field proxy-name" name="name" aria-label="订阅名称" placeholder="订阅名称" value="${esc(sub?.Name || '')}" required maxlength="120"><input class="field proxy-url" type="text" name="url" spellcheck="false" autocomplete="off" aria-label="HTTPS 订阅链接" value="${esc(sub?.URL || '')}" placeholder="${hasSub ? 'HTTPS Clash / Mihomo 订阅链接' : '粘贴 HTTPS Clash / Mihomo 订阅链接'}" ${hasSub ? '' : 'required'}><button class="btn ${hasSub ? 'accent' : 'primary'}" type="submit">${icon(hasSub ? 'refresh' : 'download')} ${hasSub ? '更新订阅' : '导入订阅'}</button></form>${!state.coreConfigured ? '<div class="proxy-setup"><span>导入和测速需要 Mihomo。</span><button type="button" class="btn proxy-small" data-action="proxyChooseCore">选择内核文件</button></div>' : ''}</section>`;
}

function proxyGroupList(data) {
  const counts = new Map();
  for (const node of data.nodes) {
    const region = proxyRegion(node.Name);
    counts.set(region, (counts.get(region) || 0) + 1);
  }
  return `<aside class="panel proxy-groups"><div class="panel-header"><h2>节点组</h2></div><button class="proxy-group ${!proxyWorkspace.region ? 'active' : ''}" data-action="proxyRegion" data-region=""><span>全部节点</span><b>${data.nodes.length}</b></button>${Array.from(counts, ([name, count]) => `<button class="proxy-group ${proxyWorkspace.region === name ? 'active' : ''}" data-action="proxyRegion" data-region="${esc(name)}"><span>${esc(name)}</span><b>${count}</b></button>`).join('')}<small>地区按节点名称识别</small></aside>`;
}

function proxyFiltered(data) {
  const query = proxyWorkspace.query.trim().toLocaleLowerCase();
  const view = data.nodes.filter(node => (!proxyWorkspace.region || proxyRegion(node.Name) === proxyWorkspace.region)
    && (!query || `${node.Name} ${node.Type} ${proxyRegion(node.Name)}`.toLocaleLowerCase().includes(query)));
  if (proxyWorkspace.order === 'delay') {
    view.sort((a, b) => (data.probes.get(a.Name)?.Delay || Infinity) - (data.probes.get(b.Name)?.Delay || Infinity));
  }
  return view;
}

function proxyRows(data) {
  const filtered = proxyFiltered(data);
  const pageSize = 20;
  const maxPage = Math.max(0, Math.ceil(filtered.length / pageSize) - 1);
  proxyWorkspace.page = Math.min(proxyWorkspace.page, maxPage);
  const current = filtered.slice(proxyWorkspace.page * pageSize, (proxyWorkspace.page + 1) * pageSize);
  const bindings = new Map();
  for (const account of data.accounts) {
    if (account.SubID === data.sub?.ID) bindings.set(account.Node, (bindings.get(account.Node) || 0) + 1);
  }
  const contents = current.map(node => {
    const probe = data.probes.get(node.Name);
    const delay = probe?.Delay;
    const selected = proxyWorkspace.node === node.Name;
    const className = delay > 0 ? (delay < 125 ? 'good' : delay < 250 ? 'warn' : 'slow') : 'unknown';
    return `<tr class="${selected ? 'selected' : ''}"><td><button class="proxy-node-name" data-action="proxyPickNode" data-node="${esc(node.Name)}" aria-pressed="${selected}"><span class="proxy-radio" aria-hidden="true"></span>${esc(node.Name)}</button></td><td>${esc(proxyRegion(node.Name))}</td><td><span class="proxy-delay ${className}">${delay > 0 ? `${delay} ms` : '—'}</span></td><td>${probe && !probe.Error && probe.Speed > 0 ? `${probe.Speed.toFixed(2)} MB/s` : '—'}</td><td>${esc(node.Type)}</td><td><span title="${esc(probe?.Error || (probe ? `TikTok HTTP ${probe.HTTPStatus} · ${probe.Bytes} 字节` : ''))}" class="proxy-node-state ${probe ? (probe.Error ? 'slow' : 'good') : 'unknown'}">${probe ? (probe.Error || 'TikTok 可访问') : '未测速'}</span></td><td>${bindings.get(node.Name) || 0}</td><td><button class="btn proxy-small" data-action="proxyTestNode" data-node="${esc(node.Name)}" ${proxyWorkspace.busy ? 'disabled' : ''}>测速</button></td></tr>`;
  }).join('');
  const emptyText = data.nodes.length ? '无匹配节点。' : (data.sub ? '点击加载节点，读取此订阅的节点。' : '添加或选择订阅后可查看节点。');
  return `<div class="proxy-table-scroll"><table class="table proxy-table"><thead><tr><th>节点名称</th><th>地区</th><th><button class="proxy-node-sort" data-action="proxySort">延迟 ${proxyWorkspace.order === 'delay' ? '↑' : '↕'}</button></th><th>TikTok 速率</th><th>协议</th><th>状态</th><th>绑定数</th><th>操作</th></tr></thead><tbody>${contents || `<tr><td colspan="8" class="proxy-empty">${emptyText}</td></tr>`}</tbody></table></div><div class="proxy-pager"><span>${filtered.length} 个节点${filtered.length ? ` · 第 ${proxyWorkspace.page + 1} / ${maxPage + 1} 页` : ''}</span><div><button class="btn proxy-small" data-action="proxyPage" data-step="-1" ${proxyWorkspace.page === 0 ? 'disabled' : ''} aria-label="上一页">‹</button><button class="btn proxy-small" data-action="proxyPage" data-step="1" ${proxyWorkspace.page === maxPage ? 'disabled' : ''} aria-label="下一页">›</button></div></div>`;
}

function proxyNodeTable(data) {
  const test = proxyWorkspace.tab === 'latency';
  const selected = data.nodes.find(node => node.Name === proxyWorkspace.node);
  const disabled = !data.sub || proxyWorkspace.busy ? 'disabled' : '';
  return `<section class="panel proxy-node-panel"><div class="panel-header proxy-node-toolbar"><h2>${test ? 'TikTok 测速' : '节点列表'}</h2><input class="field" data-input="proxySearch" aria-label="搜索节点" placeholder="搜索节点名称、地区、协议…" value="${esc(proxyWorkspace.query)}"><button class="btn" data-action="proxyLoad" ${disabled}>${icon('refresh')} 加载节点</button></div>
    ${test ? `<div class="proxy-test-tools"><span>经每个节点访问 TikTok 首页，测量首响应延迟和响应正文下载速率（每节点最多 512 KB）。</span><button class="btn accent" data-action="proxyTestGroup" ${data.nodes.length && !proxyWorkspace.busy ? '' : 'disabled'}>测速前 16 个匹配节点</button></div>` : ''}
    <div id="proxy-results" aria-live="polite">${proxyRows(data)}</div>
    ${selected ? `<div class="proxy-current"><span class="proxy-radio selected"></span><span>已选节点 <b>${esc(selected.Name)}</b></span><span>${data.probes.get(selected.Name)?.Delay > 0 ? `${data.probes.get(selected.Name).Delay} ms` : esc(selected.Type)}</span><button class="btn accent" data-action="proxyBindPrompt" ${proxyWorkspace.targets.size && !proxyWorkspace.busy ? '' : 'disabled'}>${icon('link')} 绑定所选账号</button></div>` : ''}</section>`;
}

function proxyAccountPanel(data, full = false) {
  const { accounts, subscriptions } = data;
  const status = new Map((proxyWorkspace.runtime?.Accounts || []).map(account => [account.ID, account]));
  return `<aside class="panel proxy-account-panel"><div class="panel-header"><h2>${icon('users')} ${full ? '账号内核状态' : '账号代理绑定'}</h2>${full ? `<button class="btn" data-action="proxyStatus" ${proxyWorkspace.busy ? 'disabled' : ''}>刷新状态</button>` : ''}</div><div class="proxy-account-note">${icon('shield')} 绑定失败时保持原配置</div>
    ${accounts.length ? `<div class="proxy-account-list">${accounts.map(account => {
      const info = status.get(account.ID);
      const text = account.SubID ? (info?.Running ? '已运行' : info?.Stale ? '等待重新启动' : '待连接') : '未绑定订阅';
      const detail = account.Node ? `${subscriptions.find(sub => sub.ID === account.SubID)?.Name || '订阅'} · ${account.Node}` : '使用账号原有网络设置';
      return `<div class="proxy-account-row">${full ? '' : `<input type="checkbox" aria-label="选择 ${esc(account.Name)}" data-change="proxyTarget" data-id="${esc(account.ID)}" ${proxyWorkspace.targets.has(account.ID) ? 'checked' : ''}>`}<span class="proxy-account-icon">${icon('users')}</span><div><b>${esc(account.Name)}</b><small title="${esc(detail)}">${esc(detail)}</small></div><span class="proxy-status-dot ${info?.Running ? 'running' : ''}" title="${text}" aria-label="${text}"></span>${full ? `<button class="btn proxy-small" data-action="proxyConnect" data-id="${esc(account.ID)}" ${proxyWorkspace.busy ? 'disabled' : ''}>测试连接</button>` : ''}</div>`;
    }).join('')}</div>` : '<p class="proxy-empty">添加账号后，可为不同账号选择独立代理节点。</p>'}
    ${full ? '' : `<div class="proxy-binding-actions"><button class="btn accent" data-action="proxyBindPrompt" ${proxyWorkspace.node && proxyWorkspace.targets.size && !proxyWorkspace.busy ? '' : 'disabled'}>${icon('link')} 批量绑定 / 调整节点</button><button class="btn" data-action="proxyUnbindPrompt" ${proxyWorkspace.targets.size && !proxyWorkspace.busy ? '' : 'disabled'}>解除所选账号绑定</button></div>`}</aside>`;
}

function proxyCorePanel(data) {
  const executable = proxyWorkspace.runtime?.Executable;
  const configured = proxyWorkspace.runtime?.Configured ?? state.coreConfigured;
  const label = configured ? (proxyWorkspace.runtime?.Available === false ? '找不到所选文件' : '已配置') : '等待配置';
  const check = proxyWorkspace.lastConnection;
  return `<div class="proxy-core-grid"><section class="panel proxy-core"><div class="panel-header"><h2>${icon('settings')} Mihomo 内核</h2><span class="proxy-delay ${configured && proxyWorkspace.runtime?.Available ? 'good' : 'unknown'}">${label}</span></div><p>选择官方 Windows 可执行文件。每个绑定订阅节点的账号分别启动内核，只监听本机。</p><div class="proxy-core-path">${esc(executable || '尚未选择内核文件')}</div><button class="btn primary" data-action="proxyChooseCore" ${proxyWorkspace.busy ? 'disabled' : ''}>${icon('folder')} 选择 Mihomo 文件</button>${check ? `<div class="proxy-core-check"><b>${esc(check.name)}</b><p>${esc(check.message)}</p></div>` : ''}</section>${proxyAccountPanel(data, true)}</div>`;
}

function proxyRender() {
  const data = proxyData();
  const tabs = [['subscriptions', '订阅管理', 'link'], ['nodes', '节点列表', 'layers'], ['latency', 'TikTok 测速', 'activity'], ['core', '内核状态', 'settings']];
  return `<div class="matrix-proxy">${heading('代理与订阅', '管理订阅、检测节点延迟，并为各账号配置独立网络。', 'layers')}
    <nav class="proxy-tabs" aria-label="代理与订阅视图">${tabs.map(([id, title, symbol]) => `<button class="btn ${id === proxyWorkspace.tab ? 'active' : ''}" data-action="proxyTab" data-tab="${id}" aria-pressed="${id === proxyWorkspace.tab}">${icon(symbol)} ${title}</button>`).join('')}</nav>
    <div class="panel proxy-mode-panel"><div class="toolbar"><div><b>代理模式</b><small style="display:block">全局使用账号选定节点；规则模式按订阅规则分流。</small></div><div class="segmented">${[['global','全局代理'],['rule','规则代理'],['direct','直连']].map(([mode,label]) => `<button class="btn ${state.proxyMode===mode?'active':''}" data-action="proxySetMode" data-mode="${mode}" aria-pressed="${state.proxyMode===mode}">${label}</button>`).join('')}</div><button class="btn accent" data-action="proxyOpenFull" ${state.fullClashAvailable?'':'disabled'}>打开 Clash Verge 完整管理器 ↗</button></div><p style="padding:0 13px 10px;color:var(--muted)">系统代理、TUN、可视化规则、连接日志、配置增强和 WebDAV 备份可在官方完整客户端窗口中管理。</p></div>
    ${proxyMetrics(data)}<div class="proxy-operation" role="status">${proxyWorkspace.busy ? '正在处理代理操作…' : ''}</div>
    ${proxyWorkspace.tab === 'core' ? proxyCorePanel(data) : `<div class="proxy-layout">${proxySourceList(data)}<div class="proxy-main-column">${proxyWorkspace.tab === 'subscriptions' ? proxySubscriptionForm(data.sub) : ''}<div class="proxy-node-layout">${proxyGroupList(data)}${proxyNodeTable(data)}</div></div>${proxyAccountPanel(data)}</div>`}</div>`;
}

function proxyRedraw() {
  if (document.querySelector('.matrix-proxy')) renderPage();
}

function proxyShowBusy() {
  const operation = document.querySelector('.matrix-proxy .proxy-operation');
  if (operation) operation.textContent = proxyWorkspace.busy ? '正在处理代理操作…' : '';
  if (proxyWorkspace.busy) {
    document.querySelectorAll('form[data-submit="proxySave"]').forEach(form => {
      let status = form.querySelector('.proxy-import-status');
      if (!status) { status = document.createElement('div'); status.className = 'proxy-import-status'; status.setAttribute('role','status'); form.append(status); }
      status.classList.remove('error');
      status.textContent = '正在处理，请等待下载和内核验证完成…';
    });
  }
}

async function proxyOperation(action, payload, apply, updateStore = false) {
  if (proxyWorkspace.busy) return;
  proxyWorkspace.busy = true;
  proxyShowBusy();
  let redraw = false;
  await new Promise(resolve => setTimeout(resolve, 30));
  try {
    const result = await api(action, payload);
    if (updateStore) await refresh();
    apply?.(result);
    redraw = true;
  } catch (error) {
    document.querySelectorAll('form[data-submit="proxySave"] .proxy-import-status').forEach(status => {
      status.classList.add('error');
      status.textContent = error.message || String(error);
    });
    toast(error.message || String(error), true);
  } finally {
    proxyWorkspace.busy = false;
    if (redraw) proxyRedraw();
    else proxyShowBusy();
  }
}

async function proxySave(form) {
  const runtime = await api('proxy.status');
  proxyWorkspace.runtime = runtime;
  if (!runtime.Available) {
    let status = form.querySelector('.proxy-import-status');
    if (!status) { status = document.createElement('div'); status.className = 'proxy-import-status'; status.setAttribute('role','status'); form.append(status); }
    status.classList.add('error');
    status.textContent = '需要先配置 Mihomo 内核。请选择已下载并解压的 Windows Mihomo .exe，然后重新点击导入并验证。';
    if (!form.querySelector('[data-action="proxyChooseCore"]')) {
      const choose = document.createElement('button');
      choose.type = 'button'; choose.className = 'btn accent'; choose.dataset.action = 'proxyChooseCore'; choose.textContent = '选择 Mihomo 内核文件';
      status.after(choose);
    }
    return;
  }
  const { name, url } = Object.fromEntries(new FormData(form));
  const id = form.dataset.id;
  return proxyOperation('proxy.save', { id, name, url }, result => {
    proxyWorkspace.id = result.ID;
    proxyWorkspace.node = '';
    proxyWorkspace.page = 0;
    proxyWorkspace.probes.delete(result.ID);
    const sub = (state.subscriptions || []).find(item => item.ID === result.ID);
    proxyWorkspace.cached.set(result.ID, { nodes: result.Nodes || [], revision: sub?.Updated });
    closeModal();
    toast(`已验证并保存 ${result.Nodes?.length || 0} 个节点`);
  }, true);
}

function proxyPrompt(title, description, action) {
  showModal(title, `<p>${esc(description)}</p><div class="proxy-modal-actions"><button class="btn" data-action="proxyCancel">取消</button><button class="btn primary" data-action="${action}">确认</button></div>`);
}

function proxySetSelection(id) {
  proxyWorkspace.id = id;
  proxyWorkspace.node = '';
  proxyWorkspace.query = '';
  proxyWorkspace.region = '';
  proxyWorkspace.page = 0;
}

function proxyTest(names) {
  const sub = proxyData().sub;
  if (!sub || !names.length) return;
  return proxyOperation('proxy.test', { id: sub.ID, names }, result => {
    const probes = proxyWorkspace.probes.get(sub.ID) || new Map();
    for (const probe of result) probes.set(probe.Name, probe);
    proxyWorkspace.probes.set(sub.ID, probes);
    toast(`完成 ${result.length} 个节点 TikTok 测速，${result.filter(probe => !probe.Error).length} 个可访问`);
  });
}

actions.proxyCancel = closeModal;
actions.proxySave = proxySave;
actions.proxyTab = element => {
  proxyWorkspace.tab = element.dataset.tab;
  renderPage();
  if (proxyWorkspace.tab === 'core') actions.proxyStatus();
};
actions.proxySelect = element => { proxySetSelection(element.dataset.id); renderPage(); };
actions.proxyAdd = () => showModal('添加订阅', `<form class="proxy-modal-form" data-submit="proxySave" data-id=""><label>订阅名称<input class="field" name="name" required maxlength="120"></label><label>HTTPS 订阅链接<input class="field" name="url" type="text" spellcheck="false" autocomplete="off" required></label><div class="proxy-modal-actions"><button type="button" class="btn" data-action="proxyCancel">取消</button><button class="btn primary" type="submit">导入并验证</button></div></form>`);
actions.proxyRemove = element => {
  proxyWorkspace.deleteID = element.dataset.id;
  proxyPrompt('删除订阅', '确定删除所选订阅及本地缓存节点？', 'proxyRemoveConfirm');
};
actions.proxyRemoveConfirm = () => proxyOperation('proxy.delete', { id: proxyWorkspace.deleteID }, () => {
  proxyWorkspace.cached.delete(proxyWorkspace.deleteID);
  proxyWorkspace.probes.delete(proxyWorkspace.deleteID);
  proxySetSelection('');
  closeModal();
  toast('订阅已删除');
}, true);
actions.proxyLoad = () => {
  const sub = proxyData().sub;
  if (!sub) return;
  return proxyOperation('proxy.nodes', { id: sub.ID }, result => {
    proxyWorkspace.cached.set(sub.ID, { nodes: result, revision: sub.Updated });
    toast(`已加载 ${result.length} 个节点`);
  });
};
actions.proxyRegion = element => { proxyWorkspace.region = element.dataset.region; proxyWorkspace.page = 0; renderPage(); };
actions.proxyPickNode = element => { proxyWorkspace.node = element.dataset.node; renderPage(); };
actions.proxySearch = element => {
  proxyWorkspace.query = element.value;
  proxyWorkspace.page = 0;
  const results = document.getElementById('proxy-results');
  if (results) results.innerHTML = proxyRows(proxyData());
};
actions.proxySort = () => { proxyWorkspace.order = proxyWorkspace.order === 'delay' ? 'provider' : 'delay'; proxyWorkspace.page = 0; renderPage(); };
actions.proxyPage = element => { proxyWorkspace.page = Math.max(0, proxyWorkspace.page + Number(element.dataset.step)); renderPage(); };
actions.proxyTestNode = element => proxyTest([element.dataset.node]);
actions.proxyTestGroup = () => proxyTest(proxyFiltered(proxyData()).slice(0, 16).map(node => node.Name));
actions.proxyTarget = element => {
  if (element.checked) proxyWorkspace.targets.add(element.dataset.id);
  else proxyWorkspace.targets.delete(element.dataset.id);
  renderPage();
  for (const input of document.querySelectorAll('.matrix-proxy input[data-id]')) {
    if (input.dataset.id === element.dataset.id) input.focus();
  }
};
actions.proxyBindPrompt = () => {
  if (proxyWorkspace.node && proxyWorkspace.targets.size) {
    proxyPrompt('绑定代理节点', `将 ${proxyWorkspace.targets.size} 个选中账号绑定到「${proxyWorkspace.node}」。请先关闭这些账号的独立浏览器窗口。`, 'proxyBind');
  }
};
actions.proxyUnbindPrompt = () => {
  if (proxyWorkspace.targets.size) proxyPrompt('解除代理绑定', '解除后将恢复账号原有手工代理设置。未配置手工代理的账号会恢复直连。', 'proxyUnbind');
};
function proxyBind(unbind) {
  const { sub, accounts } = proxyData();
  const known = new Set(accounts.map(account => account.ID));
  const accountIDs = [...proxyWorkspace.targets].filter(id => known.has(id));
  return proxyOperation(unbind ? 'proxy.unbind' : 'proxy.bind', { id: sub?.ID, node: proxyWorkspace.node, accountIDs }, () => {
    proxyWorkspace.runtime = null;
    closeModal();
    toast(unbind ? '已解除选中账号的订阅节点绑定' : '已保存选中账号的节点绑定');
  }, true);
}
actions.proxyBind = () => proxyBind(false);
actions.proxyUnbind = () => proxyBind(true);
actions.proxyStatus = () => proxyOperation('proxy.status', {}, result => { proxyWorkspace.runtime = result; });
actions.proxyChooseCore = () => proxyOperation('proxy.core', {}, chosen => {
  if (chosen) {
    proxyWorkspace.runtime = null;
    proxyWorkspace.cached.clear();
    proxyWorkspace.probes.clear();
    proxyWorkspace.node = '';
    document.querySelectorAll('form[data-submit="proxySave"] .proxy-import-status').forEach(status => {
      status.classList.remove('error');
      status.textContent = 'Mihomo 内核已配置，可以重新点击导入并验证。';
    });
    toast('Mihomo 内核已配置');
  }
  setTimeout(() => actions.proxyStatus(), 0);
}, true);
actions.proxyConnect = element => {
  const id = element.dataset.id;
  const account = (state.accounts || []).find(item => item.ID === id);
  return proxyOperation('proxy.connect', { id }, result => {
    const details = result.Code === 407 ? '代理认证失败' : [403, 429].includes(result.Code) ? 'TikTok 请求受限' : result.Code >= 500 ? 'TikTok 服务异常' : 'TikTok API 已响应';
    const message = `${details} · HTTP ${result.Code} · ${result.Delay} ms · ${result.Proxy ? '账号代理' : '账号设为直连'}`;
    proxyWorkspace.lastConnection = { name: account?.Name || '', message };
    setTimeout(() => actions.proxyStatus(), 0);
    toast(message, result.Code === 407 || result.Code >= 500);
  }, true);
};

register('proxy', proxyRender, () => { void actions.proxyStatus(); });

window.addEventListener('matrix-probe-progress', event => {
 const {subID,probe}=event.detail;
 const probes=proxyWorkspace.probes.get(subID)||new Map();
 probes.set(probe.Name,probe);
 proxyWorkspace.probes.set(subID,probes);
 proxyRedraw();
 const operation=document.querySelector('.matrix-proxy .proxy-operation');
 if(operation) operation.textContent=`正在测试 TikTok：${probe.Name} · ${probe.Error||'完成'}`;
});
actions.proxySetMode=element=>proxyOperation('proxy.mode',{Mode:element.dataset.mode},()=>{toast('代理模式已更新');},true);
actions.proxyOpenFull=()=>proxyOperation('proxy.full',{},()=>{toast('已打开官方 Clash Verge 完整管理器');});