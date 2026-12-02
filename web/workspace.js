'use strict';

let accountID = '';
let accountType = '';
let accountStatus = '';
let accountQuery = '';
let accountPage = 0;
let dashboardDays = 7;
let analyticsID = '';
let analyticsDays = 30;
const accountsPerPage = 10;

function accountMatches(a, type = accountType, status = accountStatus) {
  if (type && a.Kind !== type && a.Kind !== '两者') return false;
  if (status && sessionState(a)[0] !== status) return false;
  const filter = accountQuery.trim().toLowerCase();
  return !filter || [a.Name,a.Username,a.UID,a.Region].some(text=>(text||'').toLowerCase().includes(filter));
}
function focusAccount(id) {
  accountID = id;
  accountType = accountStatus = accountQuery = '';
  accountPage = Math.max(0,Math.floor(state.accounts.findIndex(a=>a.ID===id)/accountsPerPage));
  goTo('accounts');
}
function segment(items, selected, action) {
  return `<div class="segmented">${items.map(([value,label])=>`<button class="btn ${value===selected?'active':''}" data-action="${action}" data-value="${esc(value)}" aria-pressed="${value===selected}">${esc(label)}</button>`).join('')}</div>`;
}
function rowButton(text, action, id, symbol, style = '') {
  return `<button class="btn ${style}" data-action="${action}" data-id="${esc(id)}" title="${esc(text)}" aria-label="${esc(text)}">${icon(symbol)}${style.includes('icon-button')?'':' '+esc(text)}</button>`;
}
function avatar(a) {
  const initials = [...a.Name].slice(0,2).join('');
  if (/^https:\/\//.test(a.Avatar||'')) return '<img class="account-avatar" src="'+esc(a.Avatar)+'" alt="" referrerpolicy="no-referrer">';
  return `<span class="account-avatar ${''}" aria-hidden="true">${esc(initials)}</span>`;
}
function accountRows(accounts, compact = false) {
  if (!accounts.length) return empty('暂无符合条件的账号','可添加账号，或调整类型、状态和搜索条件','users');
  return `<div class="table-wrap"><table class="table account-table"><thead><tr><th>账号昵称</th><th>账号类型</th><th>会话状态</th><th>代理节点</th>${compact?'<th>今日任务</th>':'<th>最近确认</th>'}<th>操作</th></tr></thead><tbody>${accounts.map(a=>{
    const [label,tone,note] = sessionState(a);
    const [done,total] = accountTaskCount(a.ID);
    const pct = total ? Math.round(100*done/total) : 0;
    const accountAction = compact?'dashSelectAccount':'selectAccount';
    return `<tr class="${!compact&&a.ID===accountID?'selected':''}"><td><button class="account-link" data-action="${accountAction}" data-id="${esc(a.ID)}">${avatar(a)}<span><b>${esc(a.Name)}</b><small>${esc(a.Username?'@'+a.Username:(a.UID?'UID '+a.UID:''))}</small></span></button></td>
      <td><span class="badge ${'cyan'}">${icon('play')} ${accountKind(a)}</span></td>
      <td><span class="badge ${tone}" title="${esc(note)}">${esc(label)}</span></td>
      <td><span class="account-node" title="${esc(locationLabel(a))}">${esc(locationLabel(a))}</span></td>
      <td>${compact?`<div class="task-amount"><span>${done} / ${total}</span><progress value="${pct}" max="100"></progress></div>`:esc(dateTime(a.SessionConfirmedAt))}</td>
      <td><div class="row-actions">
        ${rowButton('打开后台','accountOpen',a.ID,'external','icon-button')}
        ${rowButton('查看数据','accountAnalytics',a.ID,'chart','icon-button')}
        ${rowButton(compact?'账号详情':'编辑账号',compact?'dashSelectAccount':'accountEdit',a.ID,compact?'more':'edit','icon-button')}
      </div></td></tr>`;
  }).join('')}</tbody></table></div>`;
}

function accountSummaryCards() {
  const accounts=state.accounts;
  return [
    ['全部账号',accounts.length,'users','rose'],
    ['TikTok 账号',accounts.length,'play','cyan'],
    ['本地会话',accounts.filter(a=>a.HasProfile).length,'qr','cyan'],
    ['会话已确认',accounts.filter(a=>['已登录','已人工确认'].includes(sessionState(a)[0])).length,'check','cyan'],
    ['会话待复核',accounts.filter(a=>sessionState(a)[0]==='待复核').length,'clock','violet']
  ];
}
function accountInfo(a) {
  if (!a) return `<aside class="panel account-detail"><div class="panel-header"><h2>账号详情</h2></div>${empty('选择一个账号','扫码登录、会话和代理操作会显示在这里','user')}</aside>`;
  const [session,tone,note]=sessionState(a), [done,total]=accountTaskCount(a.ID);
  const found = state.analytics?.[a.ID];
  const rows=[
    ['UID',a.UID||'—'],['粉丝',a.StatsRead?number(a.Followers):'—'],['关注',a.StatsRead?number(a.Following):'—'],['获赞',a.StatsRead?number(a.Likes):'—'],['作品',a.StatsRead?number(a.Works):'—'],['账号类型',accountKind(a)],['国家 / 地区',a.Region||'—'],
    ['绑定代理',locationLabel(a)],['本地会话',a.HasProfile?'资料已保存':'未创建'],['最近人工确认',dateTime(a.SessionConfirmedAt)],
    ['账号时区','UTC'+a.Offset],['今日任务',`${done} / ${total}`],['已读取作品',found?.Videos?.length ?? '—']
  ];
  return `<aside class="panel account-detail"><div class="panel-header"><h2>账号详情</h2>${rowButton('编辑账号','accountEdit',a.ID,'edit','icon-button')}</div>
    <div class="detail-identity">${avatar(a)}<div><b>${esc(a.Name)}</b><small>${esc(a.Username?'@'+a.Username:'')}</small></div><span class="badge ${tone}" title="${esc(note)}">${esc(session)}</span></div>
    <dl>${rows.map(([label,text])=>`<div><dt>${esc(label)}</dt><dd title="${esc(text)}">${esc(text)}</dd></div>`).join('')}</dl>
    <div class="detail-actions">${rowButton('二维码登录','accountQR',a.ID,'qr','primary')}${rowButton('复核会话','accountReview',a.ID,'refresh','accent')}${rowButton('打开后台','accountOpen',a.ID,'external')}${rowButton('解除绑定','accountRemove',a.ID,'link','danger')}</div>
  </aside>`;
}
function accountFilters() {
  return `<div class="panel account-filters"><div class="toolbar">
    ${segment([['','全部账号']],accountType,'filterAccountType')}
    <div class="account-filter-tools"><input id="account-query" class="field" type="search" placeholder="搜索昵称、用户名或 UID…" aria-label="搜索账号" data-input="filterAccountQuery" value="${esc(accountQuery)}">
      <select class="field" data-change="filterAccountStatus" aria-label="会话状态">${['','未创建会话','本地资料已保存','已登录','已人工确认','待复核'].map(x=>`<option value="${x}" ${x===accountStatus?'selected':''}>${x||'全部状态'}</option>`).join('')}</select>
      <button class="btn primary" data-action="accountAdd">${icon('plus')} 添加账号</button></div>
  </div></div>`;
}
register('accounts',()=>{
  const accounts = state.accounts.filter(a=>accountMatches(a));
  const pageCount = Math.max(1,Math.ceil(accounts.length/accountsPerPage));
  accountPage = Math.max(0,Math.min(accountPage,pageCount-1));
  if (!accounts.some(a=>a.ID===accountID)) accountID=accounts[0]?.ID||'';
  const selected = accounts.find(a=>a.ID===accountID);
  return heading('账号中心','管理账号资料、官方登录会话和代理绑定','users')+metricCards(accountSummaryCards())+accountFilters()
    + `<div class="split account-layout"><section class="panel"><div class="panel-header"><h2>${icon('users')} 账号列表 <small>共 ${accounts.length} 个</small></h2></div>${accountRows(accounts.slice(accountPage*accountsPerPage,(accountPage+1)*accountsPerPage))}
      <footer class="account-pagination"><small>每页 ${accountsPerPage} 条</small><button class="btn icon-button" data-action="accountPage" data-step="-1" aria-label="上一页" ${accountPage===0?'disabled':''}>‹</button><span>${accountPage+1} / ${pageCount}</span><button class="btn icon-button" data-action="accountPage" data-step="1" aria-label="下一页" ${accountPage+1>=pageCount?'disabled':''}>›</button></footer></section>
    ${accountInfo(selected)}</div>`;
});
actions.filterAccountType = el => {accountType=el.dataset.value;accountPage=0;renderPage();};
actions.filterAccountStatus = el => {accountStatus=el.value;accountPage=0;renderPage();};
actions.filterAccountQuery = el => {accountQuery=el.value;accountPage=0;renderPage();};
actions.accountPage = el => {accountPage+=Number(el.dataset.step);renderPage();};
actions.selectAccount = el => {accountID=el.dataset.id;renderPage();};
actions.dashSelectAccount = el => focusAccount(el.dataset.id);
actions.accountAdd = async () => {
 toast('正在加载 TikTok 官方二维码…');
 const id = await api('account.addQR');
 await refresh();focusAccount(id);
 toast('请在打开的扫码窗口用手机 TikTok 确认登录');
};
actions.accountEdit = el => editAccount(state.accounts.find(a=>a.ID===el.dataset.id));
function editAccount(a) {
  if (!a) return;
  const value = key=>esc(a[key]);
  showModal(a.ID?'编辑账号':'添加账号',`<form class="modal-form" data-submit="saveAccount"><input type="hidden" name="ID" value="${value('ID')}">
    <label>账号备注 <input class="field" name="Name" maxlength="80" required autofocus value="${value('Name')}" placeholder="例如 TikTok 账号"></label>
    <div class="form-columns"><label>TikTok 用户名<input class="field" name="Username" maxlength="80" value="${value('Username')}" placeholder="@username"></label><label>账号 UID<input class="field" name="UID" maxlength="100" value="${value('UID')}" placeholder="选填"></label></div>
    <div class="form-columns"><input type="hidden" name="Kind" value="内容"><label>国家 / 地区<input class="field" name="Region" maxlength="80" value="${value('Region')}" placeholder="选填"></label></div>
    <div class="form-columns"><label>发布时区（UTC 偏移）<input class="field" name="Offset" required maxlength="6" value="${esc(a.Offset||'+08:00')}"></label><label>手工代理<input class="field" type="password" name="Proxy" autocomplete="off" placeholder="${a.HasManualProxy?'已设置，留空保留':'http://主机:端口'}"></label></div>
    ${a.HasManualProxy?'<label class="inline-label"><input type="checkbox" name="ClearProxy"> 清除已保存的手工代理</label>':''}
    <div class="modal-actions"><button class="btn primary" type="submit">保存账号</button></div></form>`);
}
actions.saveAccount = async form => {
  const values=Object.fromEntries(new FormData(form));
  if (!values.Proxy&&!values.ClearProxy) delete values.Proxy;
  if (values.ClearProxy) values.Proxy='';
  const id=await api('account.save',values);
  closeModal();
  await refresh();
  focusAccount(id);
  toast('账号资料已保存');
};
actions.accountRemove = el => {
  const a=state.accounts.find(a=>a.ID===el.dataset.id);
  if (!a) return;
  showModal('解除账号绑定',`<form class="modal-form" data-submit="removeAccount"><input type="hidden" name="ID" value="${esc(a.ID)}"><p>确认移除「${esc(a.Name)}」的本地账号和作品分析记录。素材会保留并转为未分配，浏览器资料会留在本机。</p><div class="modal-actions"><button class="btn primary" type="submit">确认解除</button></div></form>`);
};
actions.removeAccount = async form => {
  await api('account.remove',Object.fromEntries(new FormData(form)));
  closeModal();await refresh();toast('已解除账号绑定');
};
function entryFor() {return 'studio';}
actions.accountOpen = async el => {
  const a=state.accounts.find(a=>a.ID===el.dataset.id);
  if (!a) return;
  await api('account.open',{ID:a.ID,Destination:el.dataset.destination||entryFor(a)});
  toast('已打开 '+a.Name+' 的官方后台');
};
function qrDialog(a, stage = '') {
  if (!a) return;
  const target=stage==='review'?'打开后台并复核':'打开官方二维码';
  showModal('二维码登录 · '+a.Name,`<div class="qr-layout">
    <section class="panel qr-note"><div class="panel-header"><h2>${icon('info')} 登录会话说明</h2></div>
      <div><b>${icon('qr')} 官方二维码</b><p>使用手机上的 TikTok 扫描官方页面显示的二维码。</p></div>
      <div><b>${icon('cookies')} 保存 Cookies</b><p>浏览器在本机保存平台签发的 Cookie。</p></div>
      <div><b>${icon('layers')} 账号独立隔离</b><p>每个账号使用独立的资料目录和对应的代理设置。</p></div>
      <div><b>${icon('clock')} 会话复核</b><p>可定期提醒复核。实际登录状态与有效期由 TikTok 决定。</p></div>
    </section><section class="panel qr-official"><div class="qr-frame"><span>${icon('qr')}</span><b>${stage==='opened'?'请在官方窗口扫码确认':'TikTok 官方登录'}</b>
      <small>${stage==='opened'?'扫码并确认实际账号后，返回这里记录结果。':'二维码会在所选账号的浏览器窗口中显示。'}</small>
      ${rowButton(target,stage==='review'?'reviewBrowser':'launchQR',a.ID,stage==='review'?'external':'qr','primary')}
    </div>
    <ol class="qr-steps"><li>打开 TikTok App</li><li>扫描官方二维码</li><li>在手机上确认登录</li></ol>
    <div class="modal-actions">${a.SessionConfirmedAt?rowButton('取消确认','invalidateSession',a.ID,'clock'):''}${rowButton('登录已确认','confirmSession',a.ID,'check','accent')}</div></section></div>`,true);
}
actions.accountQR = el => qrDialog(state.accounts.find(a=>a.ID===el.dataset.id));
actions.accountReview = el => qrDialog(state.accounts.find(a=>a.ID===el.dataset.id),'review');
actions.launchQR = async el => {
  await api('account.qr',{ID:el.dataset.id});
  await refresh();
  qrDialog(state.accounts.find(a=>a.ID===el.dataset.id),'opened');
};
actions.reviewBrowser = async el => {
  await actions.accountOpen(el);
  qrDialog(state.accounts.find(a=>a.ID===el.dataset.id),'opened');
};
actions.confirmSession = async el => {
  await api('account.confirm',{ID:el.dataset.id});
  closeModal();await refresh();toast('已记录人工确认。登录有效期由 TikTok 决定');
};
actions.invalidateSession = async el => {
  await api('account.invalidate',{ID:el.dataset.id});
  closeModal();await refresh();toast('已清除本地登录确认');
};
function recentDates(days) {
  return Array.from({length:days},(_,i)=>{
    const d=new Date();d.setDate(d.getDate()-days+1+i);return dateKey(d);
  });
}
function linePanel(title, dates, lineInfo, noDataText, actionsMarkup = '') {
  const lines=lineInfo.map(([name,color,values])=>({name,color,values}));
  const hasData=lines.some(line=>line.values.some(value=>value>0));
  return `<section class="panel workspace-chart"><div class="panel-header"><h2>${icon('chart')} ${esc(title)}</h2>${actionsMarkup}</div><div class="chart-body"><div class="chart-key">${lines.map(line=>`<span><i style="background:${line.color}"></i>${esc(line.name)}</span>`).join('')}</div><canvas role="img" aria-label="${esc(title)}" data-series="${esc(JSON.stringify({labels:dates.map(x=>x.slice(5)),lines}))}"></canvas>${!hasData?`<span class="chart-empty">${esc(noDataText)}</span>`:''}</div></section>`;
}
function dashboard() {
  const cards=accountSummaryCards();
  const accounts=state.accounts, today=scheduledToday(), network=state.network||{};
  const confirmed=accounts.filter(a=>['已登录','已人工确认'].includes(sessionState(a)[0])).length;
  const withProfile=accounts.filter(a=>a.HasProfile).length;
  const dates=recentDates(dashboardDays);
  const published=state.videos.filter(v=>v.Status==='人工确认已发布'&&state.library[v.ID]?.PublishedAt);
  const byDay=(day)=>published.filter(v=>{
    const a=accounts.find(a=>a.ID===v.Account);
    return dateKey(new Date(state.library[v.ID].PublishedAt))===day;
  }).length;
  const lines=[['TikTok 发布','#42e9ef',dates.map(d=>byDay(d))]];
  const networkText=network.Status?`HTTP ${network.Status} · ${network.Delay} ms`:network.CheckedAt?'连接检测失败':'尚未检测';
  return heading('欢迎使用 TikTok Matrix','集中管理 TikTok 账号、素材、排期','home')
    +metricCards([['总账号数',cards[0][1],'users','rose'],cards[1],cards[2],['今日待发布',today.filter(v=>!['人工确认已发布','人工确认已提交'].includes(v.Status)).length,'calendar','violet']])
    +`<div class="split dashboard-insights">${linePanel('最近发布趋势',dates,lines,'暂无带日期的发布确认记录',segment([[7,'7 天'],[14,'14 天'],[30,'30 天']],dashboardDays,'dashboardDays'))}
      <div class="dashboard-side"><section class="panel network-panel"><div class="panel-header"><h2>${icon('network')} 网络状态 / 代理状态</h2><button class="btn subtle" data-nav="proxy">查看详情 ›</button></div>
        <div class="network-block"><span>官方 API 连通性</span><b title="${esc(dateTime(network.CheckedAt))}">${esc(networkText)}</b></div><div class="network-block"><span>绑定订阅代理</span><b>${accounts.filter(a=>a.SubID).length} / ${accounts.length} 个账号</b></div>
        <div class="network-actions"><button class="btn" data-action="dashboardCheckNetwork" ${!accounts.length?'disabled':''}>${icon('activity')} 检测账号网络</button></div></section>
        <div class="dashboard-sessions"><button class="panel dashboard-tile qr-tile" data-nav="accounts"><span class="metric-icon">${icon('qr')}</span><span><strong>二维码登录</strong><small>${confirmed} 个已人工确认</small></span></button>
          <button class="panel dashboard-tile cookie-tile" data-nav="accounts"><span class="metric-icon">${icon('cookies')}</span><span><strong>Cookie 会话</strong><small>${withProfile} 个本地资料</small></span></button></div></div></div>
      <section class="panel dashboard-accounts"><div class="panel-header"><h2>${icon('users')} 账号列表 <small>共 ${accounts.length} 个</small></h2><div class="row-actions"><button class="btn" data-nav="accounts">账号中心 ›</button><button class="btn primary" data-action="accountAdd">${icon('plus')} 添加账号</button></div></div>${accountRows(accounts.slice(0,6),true)}</section>`;
}
register('dashboard',dashboard);
actions.dashboardDays = el => {dashboardDays=Number(el.dataset.value);renderPage();};
actions.dashboardCheckNetwork = () => showModal('检测账号网络',`<form class="modal-form" data-submit="dashboardNetworkSubmit"><label>使用账号的代理连接 TikTok 官方 API<select class="field" name="ID" required>${state.accounts.map(a=>`<option value="${esc(a.ID)}" ${a.ID===accountID?'selected':''}>${esc(a.Name)}</option>`).join('')}</select></label><small>HTTP 401 表示已连接官方 API，当前检测未使用授权令牌。</small><div class="modal-actions"><button class="btn primary" type="submit">开始检测</button></div></form>`);
actions.dashboardNetworkSubmit = async form => {
  try { const result=await api('account.network',Object.fromEntries(new FormData(form)));toast(`API 返回 HTTP ${result.Status} · ${result.Delay} ms`); }
  finally {closeModal();await refresh();}
};
actions.accountAnalytics = el => {analyticsID=el.dataset.id;goTo('analytics');};
register('analytics',()=>{
  if (!state.accounts.some(a=>a.ID===analyticsID)) analyticsID=state.accounts[0]?.ID||'';
  const a=state.accounts.find(x=>x.ID===analyticsID);
  const data=state.analytics?.[analyticsID], works=data?.Videos||[];
  const sums=['view_count','like_count','comment_count','share_count'].map(key=>works.reduce((n,w)=>n+Number(w[key]||0),0));
  const dates=recentDates(analyticsDays);
  const values=dates.map(date=>works.reduce((n,w)=>n+(dateKey(new Date(w.create_time*1000))===date?w.view_count||0:0),0));
  return heading('数据分析','查看授权账号的公开作品与互动数据','chart')+`<section class="panel analytics-tools"><div class="toolbar"><label>选择账号 <select class="field" data-change="analysisAccount" aria-label="选择账号">${state.accounts.map(x=>`<option value="${esc(x.ID)}" ${x.ID===analyticsID?'selected':''}>${esc(x.Name)}</option>`).join('')||'<option>暂无账号</option>'}</select></label><small>${data?'最近同步 '+dateTime(data.SyncedAt)+(data.Truncated?' · 显示最近最多 200 条作品':''):'请使用对应账号的官方授权令牌'}</small>
  <div class="row-actions"><button class="btn accent" data-action="analyticsExport" ${!data?'disabled':''}>${icon('download')} 导出 CSV</button><button class="btn primary" data-action="analyticsConnect" ${!a?'disabled':''}>${icon('refresh')} 读取官方数据</button></div></div></section>
  ${metricCards([['已读取作品',data?works.length:'—','video','rose'],['总播放',data?sums[0]:'—','play','cyan'],['获赞',data?sums[1]:'—','check','rose'],['评论 + 分享',data?sums[2]+sums[3]:'—','activity','violet']])}
  ${linePanel('按作品发布日期分布',dates,[['累计播放量','#42e9ef',values]],'暂无区间内的公开作品',segment([[7,'7 天'],[14,'14 天'],[30,'30 天']],analyticsDays,'analyticsDays'))}
  <section class="panel dashboard-accounts"><div class="panel-header"><h2>公开作品</h2></div>${works.length?`<div class="table-wrap"><table class="table"><thead><tr><th>标题</th><th>发布日期</th><th>播放</th><th>点赞</th><th>评论</th><th>分享</th></tr></thead><tbody>${works.slice(0,100).map(w=>`<tr><td>${esc(w.title||w.id)}</td><td>${esc(dateTime(w.create_time*1000))}</td><td>${number(w.view_count)}</td><td>${number(w.like_count)}</td><td>${number(w.comment_count)}</td><td>${number(w.share_count)}</td></tr>`).join('')}</tbody></table></div>`:empty('暂无授权作品','选中对应账号并读取官方数据','video')}</section>`;
});
actions.analysisAccount = el => {analyticsID=el.value;renderPage();};
actions.analyticsDays = el => {analyticsDays=Number(el.dataset.value);renderPage();};
actions.analyticsConnect = () => showModal('读取官方作品数据',`<form class="modal-form" data-submit="analyticsSubmit"><input type="hidden" name="ID" value="${esc(analyticsID)}"><p class="callout">请使用同一账号授权获得的 TikTok Access Token，需包含 user.info.basic 和 video.list 权限。令牌仅用于本次请求。</p><label>Access Token<input class="field" name="Token" type="password" autocomplete="off" required autofocus></label><div class="modal-actions"><button class="btn primary" type="submit">读取作品</button></div></form>`);
actions.analyticsSubmit = async form => {
  const input=Object.fromEntries(new FormData(form));
  form.elements.Token.value='';
  await api('analytics.read',input);
  closeModal();await refresh();toast('公开作品已更新');
};
actions.analyticsExport = async () => {
  const count=await api('analytics.export',{ID:analyticsID});
  if (count) toast(`已导出 ${count} 条公开作品`);
};
register('settings',()=>heading('设置','配置工作区提醒和桌面应用','settings')+`<div class="split settings-grid"><section class="panel"><div class="panel-header"><h2>会话提醒</h2></div><form class="modal-form settings-form" data-submit="settingsSave">
  <label>人工确认后的复核间隔（天）<input class="field" type="number" name="ReviewDays" min="1" max="365" required value="${state.settings?.ReviewDays||7}"></label><p class="muted">工作台根据上次人工确认日期发出本地提醒。会话真正的到期时间由 TikTok 决定。</p><div class="modal-actions"><button class="btn primary" type="submit">保存设置</button></div></form></section>
  <section class="panel"><div class="panel-header"><h2>应用信息</h2></div><div class="settings-form"><p><b>TikTok Matrix V4.3</b> · Windows 客户端</p><p class="muted">账号、素材和配置保存在 %APPDATA%\\TikTokMatrix。官方页面使用各账号的独立浏览器资料。</p><div class="row-actions"><button class="btn" data-nav="proxy">${icon('settings')} 代理与内核设置</button><button class="btn" data-nav="accounts">${icon('users')} 账号管理</button></div></div></section></div>`);
actions.settingsSave = async form => {
  await api('settings.save',{ReviewDays:Number(new FormData(form).get('ReviewDays'))});
  await refresh();toast('设置已保存');
};
window.addEventListener('resize',()=>requestAnimationFrame(drawWorkspaceCharts));
