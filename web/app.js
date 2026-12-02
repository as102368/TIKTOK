'use strict';

let state = {accounts:[], videos:[], subscriptions:[], library:{}, analytics:{}, settings:{}, network:{}};
const actions = Object.create(null);
const registry = new Map();
const screens = [
  ['dashboard','home','仪表盘'], ['accounts','users','账号中心'], ['publish','send','发布中心'],
  ['library','image','素材库'], ['proxy','layers','代理与订阅'], ['analytics','chart','数据分析'],
  ['settings','settings','设置'],
];
const nativeGlyphs = {
  home:'\uE80F', users:'\uE716', user:'\uE77B', account:'\uE77B', send:'\uE724', image:'\uEB9F',
  layers:'\uE81E', bag:'\uE719', settings:'\uE713', search:'\uE721', bell:'\uEA8F',
  calendar:'\uE787', check:'\uE73E', plus:'\uE710', network:'\uE701', refresh:'\uE72C', link:'\uE71B',
  filter:'\uE71C', qr:'\uED14', upload:'\uE898', download:'\uE896', trash:'\uE74D', edit:'\uE70F',
  play:'\uE768', video:'\uE714', more:'\uE712', list:'\uE8FD', folder:'\uE838',
};
const symbols = {
  home:'⌂', users:'♧', user:'♙', account:'♙', send:'➤', image:'▧', layers:'▱', bag:'♧',
  chart:'▥', activity:'⌁', settings:'⚙', search:'⌕', bell:'♢', calendar:'▦', check:'✓', plus:'＋',
  arrow:'›', right:'›', left:'‹', link:'↗', external:'↗', network:'⌁', globe:'◎', refresh:'⟳',
  filter:'≡', clock:'◷', qr:'▣', cookies:'◌', upload:'↑', download:'↓', trash:'×', edit:'✎',
  play:'▷', video:'▷', folder:'▰', grid:'▦', list:'☰', more:'···', clipboard:'⎘', copy:'⎘',
  warning:'!', shield:'♢', file:'▤', menu:'≡', info:'ⓘ', minus:'−', bolt:'ϟ',
};
let currentPage = 'dashboard';
let sequence = 0;
const pending = new Map();
const capability = document.querySelector('meta[name=matrix-capability]').content;
const page = () => document.getElementById('page');
const escapeHtml = value => String(value ?? '').replace(/[&<>"']/g, char => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[char]));
const esc = escapeHtml;
const icon = name => `<span class="icon${nativeGlyphs[name]?' native-icon':''}" aria-hidden="true">${nativeGlyphs[name]||symbols[name]||'◇'}</span>`;
const number = value => typeof value === 'number' ? value.toLocaleString('zh-CN') : (value ?? '—');
function register(name, renderer, onEnter) { registry.set(name, {renderer, onEnter}); }

function api(action, payload = {}) {
  if (!window.chrome?.webview) return Promise.reject(new Error('请通过 TikTok Matrix 桌面客户端打开工作台'));
  const id = ++sequence;
  return new Promise((resolve, reject) => {
    pending.set(id, {resolve,reject});
    try { window.chrome.webview.postMessage(JSON.stringify({id, capability, action, payload})); }
    catch (error) { pending.delete(id); reject(error); }
  });
}
window.__matrixReply = (id, value, reason) => {
  const request = pending.get(id);
  if (!request) return;
  pending.delete(id);
  if (reason) request.reject(new Error(reason));
  else request.resolve(value);
};

function runHandler(handler, element, event, button = element?.matches('button') ? element : null) {
  if (typeof handler !== 'function') return;
  try {
    const result = handler(element, event);
    if (!result || typeof result.then !== 'function') return;
    if (button) button.disabled = true;
    Promise.resolve(result).catch(error => toast(error?.message || error, true)).finally(() => {
      if (button?.isConnected) button.disabled = false;
    });
  } catch (error) { toast(error?.message || error, true); }
}

function dateTime(value) {
  const time = value ? new Date(value) : null;
  return time && !Number.isNaN(time.valueOf()) ? new Intl.DateTimeFormat('zh-CN',{dateStyle:'medium',timeStyle:'short'}).format(time) : '—';
}
function dateKey(date = new Date()) {
  const p = n => String(n).padStart(2,'0');
  return `${date.getFullYear()}-${p(date.getMonth()+1)}-${p(date.getDate())}`;
}
function todayFor(account) {
  const offset = /^([+-])(\d\d):(\d\d)$/.exec(account?.Offset || '');
  if (!offset) return dateKey();
  return new Date(Date.now() + (offset[1] === '-' ? -1 : 1) * (+offset[2]*60 + +offset[3]) * 60000).toISOString().slice(0,10);
}
function heading(title, description, symbol) {
  return `<header class="page-heading"><div><span class="page-glyph">${icon(symbol)}</span><div class="heading-copy"><h1>${esc(title)}</h1><p>${esc(description)}</p></div></div><time>${icon('calendar')} ${esc(new Intl.DateTimeFormat('zh-CN',{dateStyle:'full'}).format(new Date()))}</time></header>`;
}
function metricCards(items) {
  return `<div class="cards">${items.map(([name,value,symbol,color='rose',note='']) =>
    `<section class="card metric-card ${color}"><span class="metric-icon">${icon(symbol)}</span><div class="metric-copy"><span>${esc(name)}</span><strong>${esc(number(value))}</strong>${note ? `<small>${esc(note)}</small>` : ''}</div></section>`).join('')}</div>`;
}
function empty(title, description = '', symbol = 'layers') {
  return `<div class="empty">${icon(symbol)}<b>${esc(title)}</b>${description ? `<p>${esc(description)}</p>` : ''}</div>`;
}
function sessionState(a) {
  if (a?.LoginVerifiedAt) return ['已登录','green','登录会话已保存 · '+dateTime(a.LoginVerifiedAt)];
  if (!a?.HasProfile) return ['未创建会话','',''];
  if (!a.SessionConfirmedAt) return ['本地资料已保存','cyan','请在官方页面核实登录'];
  const age = Math.floor((Date.now() - Date.parse(a.SessionConfirmedAt))/86400000);
  if (age >= (state.settings?.ReviewDays || 7)) return ['待复核','amber','上次确认 '+dateTime(a.SessionConfirmedAt)];
  return ['已人工确认','green','上次确认 '+dateTime(a.SessionConfirmedAt)];
}
function accountKind() { return 'TikTok 账号'; }
function scheduledToday() { return state.videos.filter(v => v.Account && v.Schedule?.slice(0,10) === todayFor(state.accounts.find(a => a.ID === v.Account))); }
function accountTaskCount(id) {
  const tasks = scheduledToday().filter(v=>v.Account===id);
  return [tasks.filter(v=>v.Status==='人工确认已发布').length,tasks.length];
}
function locationLabel(a) { return a.Node || (a.HasManualProxy ? '手工代理' : '直连'); }
function fileName(v) { return (v?.Path || '').split(/[\\/]/).pop(); }

function renderNav() {
  document.getElementById('navigation').innerHTML = screens.map(([key,symbol,label]) => `<button class="nav-entry ${key===currentPage?'active':''}" data-nav="${key}" title="${label}" ${key===currentPage?'aria-current="page"':''}>${icon(symbol)}<span class="nav-label">${label}</span></button>`).join('');
}
function renderPage(resetScroll = false) {
  const target = page(), info = registry.get(currentPage);
  const previous = target.scrollTop;
  const active = document.activeElement;
  const editing = target.contains(active) && active.id && active.matches('input[type=search],input[type=text]');
  const selection = editing ? [active.id, active.selectionStart, active.selectionEnd] : null;
  target.innerHTML = info ? info.renderer() : empty('页面不可用');
  target.scrollTop = resetScroll ? 0 : previous;
  if (selection && !resetScroll) {
    const next = document.getElementById(selection[0]);
    if (next) { next.focus({preventScroll:true}); if (selection[1] !== null) next.setSelectionRange(...selection.slice(1)); }
  }
  requestAnimationFrame(drawWorkspaceCharts);
  renderNoticeCount();
}
function goTo(name) {
  if (!registry.has(name)) return;
  const changed = currentPage !== name;
  currentPage = name;
  renderNav();
  renderPage(changed);
  if (changed) runHandler(registry.get(name).onEnter);
}
async function refresh() {
  const value = await api('snapshot');
  Object.assign(state, value);
  for (const key of ['accounts','videos','subscriptions']) state[key] ||= [];
  state.library ||= {};
  renderPage();
}
function toast(message, error = false) {
  if (!message) return;
  const item = document.createElement('div');
  item.className = 'toast' + (error ? ' error' : '');
  item.textContent = String(message);
  const modal = document.getElementById('modal');
  let target = document.getElementById('toasts');
  if (modal.open) {
    target = modal.querySelector('.modal-feedback');
    if (!target) {
      target = document.createElement('div');
      target.className = 'modal-feedback';
      target.setAttribute('role', 'status');
      modal.append(target);
    }
    target.replaceChildren();
  }
  target.append(item);
  setTimeout(()=>item.remove(),4200);
}
function showModal(title, bodyHTML, wide = false) {
  const modal = document.getElementById('modal');
  modal.querySelector('.modal-feedback')?.remove();
  document.getElementById('modal-title').textContent = title;
  document.getElementById('modal-body').innerHTML = bodyHTML;
  modal.classList.toggle('wide',wide);
  if (!modal.open) modal.showModal();
}
function closeModal() { document.getElementById('modal').close(); }
actions.closeModal = closeModal;
actions.reloadWorkspace = async () => {
  await refresh();
  document.getElementById('sync-status').textContent = '刚刚读取';
  toast('已刷新本地工作区');
};

function notices() {
  const scheduled = scheduledToday().filter(v=>v.Status!=='人工确认已发布');
  const review = state.accounts.filter(a=>sessionState(a)[0]==='待复核');
  return {scheduled,review};
}
function renderNoticeCount() {
  const {scheduled, review} = notices();
  const notification = document.getElementById('notification-count');
  const count = scheduled.length + review.length;
  notification.textContent = count>99?'99+':count;
  notification.hidden = !count;
}
actions.openNotices = () => {
  const {scheduled,review} = notices();
  const rows = [...review.map(a=>[a.Name,'会话待复核','accounts',a.ID]), ...scheduled.map(v=>[v.Title||fileName(v),v.Schedule,'publish',''])];
  showModal('工作区通知', rows.length ? '<div class="notice-list">'+rows.map(([title,note,destination,id]) => `<button class="search-result" data-action="noticeOpen" data-destination="${destination}" data-id="${esc(id)}"><span>${esc(title)}</span><small>${esc(note)}</small></button>`).join('')+'</div>' : empty('暂无待处理通知','当前检查本地排期和会话复核日期','bell'));
};
actions.noticeOpen = element => {
  closeModal();
  if (element.dataset.destination==='accounts') focusAccount(element.dataset.id);
  else goTo(element.dataset.destination);
};
function drawWorkspaceCharts() {
  page().querySelectorAll('canvas[data-series]').forEach(canvas => {
    try { drawWorkspaceChart(canvas, JSON.parse(canvas.dataset.series)); } catch (error) { console.warn(error); }
  });
}
function drawWorkspaceChart(canvas, chart) {
  const width = canvas.clientWidth, height = canvas.clientHeight;
  if (width < 20 || height < 20) return;
  const scale = window.devicePixelRatio || 1;
  canvas.width = Math.round(width*scale);
  canvas.height = Math.round(height*scale);
  const ctx = canvas.getContext('2d');
  ctx.scale(scale,scale);
  const left=42,right=width-18,top=16,bottom=height-28;
  const max = Math.max(4,...chart.lines.flatMap(l=>l.values));
  const tick = Math.max(1,Math.ceil(max/4));
  ctx.font='11px Segoe UI';
  for (let i=0;i<=4;i++) {
    const y = bottom - (bottom-top)*i/4;
    ctx.strokeStyle='#35404e';
    ctx.setLineDash(i?[3,4]:[]);
    ctx.beginPath();ctx.moveTo(left,y);ctx.lineTo(right,y);ctx.stroke();
    ctx.fillStyle='#a9b5c5';ctx.textAlign='right';ctx.fillText(number(tick*i),left-8,y+4);
  }
  ctx.setLineDash([]);
  const x = i => left + (right-left)*i/Math.max(1,chart.labels.length-1);
  const y = value => bottom - (bottom-top)*value/(tick*4);
  ctx.fillStyle='#a9b5c5';ctx.textAlign='center';
  chart.labels.forEach((label,i)=>{ if (chart.labels.length<=8 || i%Math.ceil(chart.labels.length/7)===0 || i===chart.labels.length-1) ctx.fillText(label,x(i),height-8); });
  chart.lines.forEach(line => {
    if (!line.values.length || line.values.every(v=>v===0)) return;
    const fill = ctx.createLinearGradient(0,top,0,bottom);
    fill.addColorStop(0,line.color+'66');fill.addColorStop(1,line.color+'03');
    ctx.beginPath();ctx.moveTo(x(0),bottom);
    line.values.forEach((value,i)=>ctx.lineTo(x(i),y(value)));
    ctx.lineTo(x(line.values.length-1),bottom);ctx.closePath();ctx.fillStyle=fill;ctx.fill();
    ctx.beginPath();line.values.forEach((value,i)=>i?ctx.lineTo(x(i),y(value)):ctx.moveTo(x(i),y(value)));
    ctx.strokeStyle=line.color;ctx.lineWidth=2;ctx.stroke();
    line.values.forEach((value,i)=>{ctx.beginPath();ctx.arc(x(i),y(value),chart.labels.length<=14?3:2,0,Math.PI*2);ctx.fillStyle=line.color;ctx.fill();});
  });
}

function globalSearch() {
  const input = document.getElementById('global-search');
  const area = document.getElementById('search-results');
  const q = input.value.trim().toLowerCase();
  area.hidden = !q;
  if (!q) return;
  const ah = state.accounts.filter(a=>[a.Name,a.Username,a.UID].some(s=>(s||'').toLowerCase().includes(q))).slice(0,7);
  const vh = state.videos.filter(v=>[v.Title,v.Tags,fileName(v)].some(s=>(s||'').toLowerCase().includes(q))).slice(0,7);
  area.innerHTML = [
    ...ah.map(a=>`<button class="search-result" data-action="globalAccount" data-id="${esc(a.ID)}"><span>${esc(a.Name)}</span><small>账号</small></button>`),
    ...vh.map(v=>`<button class="search-result" data-action="globalVideo" data-id="${esc(v.ID)}"><span>${esc(v.Title||fileName(v))}</span><small>素材</small></button>`)
  ].join('') || '<p>没有匹配的账号或素材</p>';
}
function hideSearch() { document.getElementById('search-results').hidden = true; }
actions.globalAccount = el => {hideSearch(); focusAccount(el.dataset.id);};
actions.globalVideo = el => {
  hideSearch();
  goTo('library');
  runHandler(actions.pubPreview,el);
};
document.addEventListener('click', event => {
  const element = event.target.closest('[data-action],[data-nav]');
  if (!event.target.closest('.search-area')) hideSearch();
  if (!element) return;
  if (element.dataset.nav) {event.preventDefault();goTo(element.dataset.nav);return;}
  if (element.matches('button:disabled')) return;
  runHandler(actions[element.dataset.action], element, event);
});
for (const type of ['input','change']) document.addEventListener(type,event => {
  const element=event.target;
  if (type==='input' && event.isComposing) return;
  if (element.id==='global-search') globalSearch();
  if (element.dataset?.[type]) runHandler(actions[element.dataset[type]],element,event);
});
document.addEventListener('submit',event=>{
  event.preventDefault();
  runHandler(actions[event.target.dataset.submit],event.target,event,event.submitter);
});
document.addEventListener('keydown',event=>{
  if ((event.ctrlKey||event.metaKey) && event.key.toLowerCase()==='k') {
    event.preventDefault();document.getElementById('global-search').focus();
  } else if (event.key==='Escape') hideSearch();
  else if (event.key==='Enter' && event.target.id==='global-search') document.querySelector('#search-results:not([hidden]) button')?.click();
});
for (const type of ['dragover','drop']) document.addEventListener(type,event=>event.preventDefault());
document.addEventListener('DOMContentLoaded',async ()=>{
  document.getElementById('search-icon').innerHTML=icon('search');
  document.getElementById('notification-icon').innerHTML=icon('bell');
  renderNav();
  try { await refresh(); }
  catch (error) { page().innerHTML=empty('无法读取本地工作区',error?.message||String(error),'warning'); }
});
document.getElementById('modal').addEventListener('close',event=>{
  if (!event.currentTarget.open) document.getElementById('modal-body').replaceChildren();
});
