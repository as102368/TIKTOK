(() => {
  const selected = new Set();
  const filters = {
    publish: { status: 'all', account: '', page: 1 },
    library: { status: 'all', account: '', page: 1, query: '', group: '', format: '', duration: '', orientation: '', date: '', layout: 'table' }
  };
  const calendar = { date: new Date(), period: 'week', selectedDate: '' };
  const statusNames = { pending: '待发布', submitted: '已提交', published: '已发布', failed: '发布失败', draft: '待排期', unassigned: '未分配' };
  const pageSize = 12;
  let previewID = '';

  function mediaFile(v) { return (v.Path || '').split(/[\\/]/).pop(); }
  function videos() { return Array.isArray(state.videos) ? state.videos : []; }
  function media(id) { return state.library?.[id] || {}; }
  function byID(id) { return videos().find(v => v.ID === id); }
  function accounts() { return Array.isArray(state.accounts) ? state.accounts : []; }
  function nameFor(id) { return accounts().find(a => a.ID === id)?.Name || '未分配'; }
  function field(value) { return escapeHtml(value ?? ''); }
  function kind(v) {
    if (v.Status === '人工确认已发布') return 'published';
    if (v.Status === '人工确认已提交') return 'submitted';
    if (v.Status?.includes('失败')) return 'failed';
    if (!v.Account) return 'unassigned';
    return v.Schedule ? 'pending' : 'draft';
  }
  function dayKey(d) { return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; }
  function withDays(d, increment) { const next = new Date(d); next.setDate(next.getDate() + increment); return next; }
  function weekStart(d) { return withDays(d, -(d.getDay() + 6) % 7); }
  function dateOnly(text) { return String(text || '').slice(0, 10); }
  function scheduledEpoch(v) {
    if (!v.Schedule) return Infinity;
    const offset = accounts().find(a => a.ID === v.Account)?.Offset;
    const zone = /^[+-]\d{2}:\d{2}$/.test(offset || '') ? offset : '';
    const time = Date.parse(v.Schedule.replace(' ', 'T') + zone);
    return Number.isFinite(time) ? time : Infinity;
  }
  function updatedDay(id) {
    const date = new Date(media(id).UpdatedAt || '');
    return Number.isNaN(date.valueOf()) ? '' : dayKey(date);
  }
  function detailSize(bytes) { return bytes > 0 ? `${(bytes / 1048576).toFixed(1)} MB` : '—'; }
  function clipLength(seconds) {
    if (!(seconds > 0)) return '—';
    const total = Math.floor(seconds);
    const item = value => String(value).padStart(2, '0');
    const parts = [item(Math.floor(total / 60) % 60), item(total % 60)];
    if (total >= 3600) parts.unshift(String(Math.floor(total / 3600)));
    return parts.join(':');
  }
  function button(label, action, mode = '', more = '', symbol = '') {
    return `<button class="btn ${mode}" type="button" data-action="${action}" ${more}>${symbol ? icon(symbol) : ''}${field(label)}</button>`;
  }
  function linkAction(title, action, id, glyph) {
    return `<button class="pub-icon-button" type="button" title="${field(title)}" aria-label="${field(title)}" data-action="${action}" data-id="${field(id)}">${glyph}</button>`;
  }
  function chip(v) { return `<span class="badge pub-status ${kind(v)}"><i></i>${statusNames[kind(v)]}</span>`; }
  function accountOptions(value = '', empty = '未分配') {
    return `<option value="">${field(empty)}</option>` + accounts().map(a => `<option value="${field(a.ID)}" ${a.ID === value ? 'selected' : ''}>${field(a.Name)}${a.Offset ? ` · UTC${field(a.Offset)}` : ''}</option>`).join('');
  }
  function options(choices, current) { return choices.map(([value, label]) => `<option value="${field(value)}" ${value === current ? 'selected' : ''}>${field(label)}</option>`).join(''); }
  function tags(v) {
    const visible = (v.Tags || '').split(/\s+/).filter(Boolean);
    return visible.slice(0, 2).map(tag => `<span class="pub-tag">${field(tag.replace(/^#/, ''))}</span>`).join('') + (visible.length > 2 ? `<span class="pub-tag">+${visible.length - 2}</span>` : '');
  }
  function mediaURL(v) {
    return state.mediaBase && /\.(mp4|m4v|webm|mov|mkv)$/i.test(mediaFile(v)) ? state.mediaBase + encodeURIComponent(v.ID) : '';
  }
  function thumb(v) {
    const url = mediaURL(v);
    return `<span class="pub-thumb" aria-hidden="true">${url ? `<video src="${field(url)}#t=0.15" preload="metadata" muted></video>` : '▸'}<small>${clipLength(media(v.ID).Duration)}</small></span>`;
  }
  function visibleList(view) {
    const f = filters[view];
    const query = f.query?.trim().toLowerCase();
    return videos().filter(v => {
      const m = media(v.ID);
      if (f.account && v.Account !== f.account) return false;
      if (f.status !== 'all' && kind(v) !== f.status) return false;
      if (view === 'publish') return !calendar.selectedDate || dateOnly(v.Schedule) === calendar.selectedDate;
      if (query && ![v.Title, mediaFile(v), v.Tags, m.Group].some(value => String(value || '').toLowerCase().includes(query))) return false;
      if (f.group && m.Group !== f.group) return false;
      if (f.format && !mediaFile(v).toLowerCase().endsWith(f.format)) return false;
      if (f.duration === 'short' && !(m.Duration > 0 && m.Duration < 60)) return false;
      if (f.duration === 'long' && !(m.Duration >= 60)) return false;
      if (f.orientation === 'vertical' && !(m.Width > 0 && m.Height > m.Width)) return false;
      if (f.orientation === 'horizontal' && !(m.Height > 0 && m.Width >= m.Height)) return false;
      if (f.date && updatedDay(v.ID) < dayKey(withDays(new Date(), -Number(f.date) + 1))) return false;
      return true;
    }).sort((a, b) => view === 'publish' ? scheduledEpoch(a) - scheduledEpoch(b) : (media(b.ID).UpdatedAt || '').localeCompare(media(a.ID).UpdatedAt || ''));
  }
  function pageItems(view, list) {
    const max = Math.max(1, Math.ceil(list.length / pageSize));
    filters[view].page = Math.min(filters[view].page, max);
    return list.slice((filters[view].page - 1) * pageSize, filters[view].page * pageSize);
  }
  function pageBar(view, count) {
    const page = filters[view].page;
    const total = Math.max(1, Math.ceil(count / pageSize));
    return `<div class="pub-pagination"><span>共 ${count} 条</span><div>
      ${button('‹', 'pubPage', '', `data-view="${view}" data-step="-1" aria-label="上一页" ${page === 1 ? 'disabled' : ''}`)}
      <span class="pub-page-position">${page} / ${total}</span>
      ${button('›', 'pubPage', '', `data-view="${view}" data-step="1" aria-label="下一页" ${page === total ? 'disabled' : ''}`)}
    </div></div>`;
  }
  function metric(label, count, glyph, tone) {
    return `<div class="card pub-metric ${tone}"><span class="pub-metric-icon">${glyph}</span><div><div>${label}</div><strong>${count}</strong></div></div>`;
  }
  function statusTabs(view, spec) {
    return `<div class="pub-tabs" aria-label="按状态筛选">${spec.map(key => {
      const count = key === 'all' ? videos().length : videos().filter(v => kind(v) === key).length;
      return `<button type="button" class="pub-tab ${filters[view].status === key ? 'active' : ''}" aria-pressed="${filters[view].status === key}" data-action="pubStatusTab" data-view="${view}" data-key="${key}">${key === 'all' ? '全部' : statusNames[key]}<small>${count}</small></button>`;
    }).join('')}</div>`;
  }
  function mediaTable(view, list, items) {
    if (!items.length) return `<div class="pub-empty"><span>▧</span><strong>${videos().length ? '没有符合条件的视频' : '还没有视频'}</strong><p>${videos().length ? '调整筛选条件，或从本机导入视频。' : '点击「导入视频」，把本机素材加入工作台。'}</p></div>`;
    const library = view === 'library';
    return `<div class="pub-table-scroll"><table class="table pub-table"><thead><tr>
      <th><input type="checkbox" aria-label="选择本页" data-change="pubSelectPage" data-view="${view}" ${items.every(v => selected.has(v.ID)) ? 'checked' : ''}></th>
      <th>缩略图</th><th>${library ? '文件名称' : '视频标题'}</th>
      ${library ? '<th>时长 / 分辨率</th><th>大小</th>' : '<th>账号</th><th>发布时间</th>'}
      <th>状态</th><th>${library ? '更新时间' : '标签'}</th><th>操作</th></tr></thead><tbody>${items.map(v => {
        const m = media(v.ID);
        return `<tr class="${selected.has(v.ID) ? 'is-selected' : ''}">
          <td><input type="checkbox" aria-label="选择 ${field(mediaFile(v))}" data-change="pubSelectOne" data-id="${field(v.ID)}" ${selected.has(v.ID) ? 'checked' : ''}></td>
          <td>${thumb(v)}</td><td class="pub-title-cell"><button class="pub-row-title" type="button" data-action="pubPreview" data-id="${field(v.ID)}" title="${field(library ? mediaFile(v) : v.Title || mediaFile(v))}">${field(library ? mediaFile(v) : v.Title || mediaFile(v))}</button>
          <small>${field(library ? m.Group || '未分组' : mediaFile(v))}</small></td>
          ${library ? `<td>${clipLength(m.Duration)}<small>${m.Width ? `${m.Width} × ${m.Height}` : '—'}</small></td><td>${detailSize(m.FileSize)}</td>` : `<td>${field(nameFor(v.Account))}</td><td>${field(v.Schedule || '—')}</td>`}
          <td>${chip(v)}</td><td>${library ? field(updatedDay(v.ID) || '—') : tags(v)}</td>
          <td class="pub-row-actions">${linkAction('预览', 'pubPreview', v.ID, '▷')}${linkAction('编辑文案', 'pubSingleEdit', v.ID, '✎')}${linkAction('更多操作', 'pubRowActions', v.ID, '⋯')}</td></tr>`;
      }).join('')}</tbody></table></div>${pageBar(view, list.length)}`;
  }
  function mediaGrid(list, items) {
    if (!items.length) return mediaTable('library', list, items);
    return `<div class="pub-grid">${items.map(v => `<article class="${selected.has(v.ID) ? 'is-selected' : ''}">
      <div class="pub-grid-thumb">${thumb(v)}<input type="checkbox" aria-label="选择 ${field(mediaFile(v))}" data-id="${field(v.ID)}" data-change="pubSelectOne" ${selected.has(v.ID) ? 'checked' : ''}></div>
      <button class="pub-row-title" type="button" data-action="pubPreview" data-id="${field(v.ID)}">${field(mediaFile(v))}</button><div>${chip(v)}<small>${detailSize(media(v.ID).FileSize)}</small></div>
    </article>`).join('')}</div>${pageBar('library', list.length)}`;
  }
  function calendarView() {
    const today = dayKey(new Date());
    const date = calendar.date;
    const first = new Date(date.getFullYear(), date.getMonth(), 1);
    const gridStart = weekStart(first);
    const monthDays = new Date(date.getFullYear(), date.getMonth() + 1, 0).getDate();
    const datesWithTasks = new Map();
    for (const v of videos()) {
      if (!v.Schedule) continue;
      const key = dateOnly(v.Schedule);
      datesWithTasks.set(key, (datesWithTasks.get(key) || 0) + 1);
    }
    const mini = Array.from({ length: Math.ceil(((first.getDay() + 6) % 7 + monthDays) / 7) * 7 }, (_, i) => {
      const d = withDays(gridStart, i);
      const key = dayKey(d);
      const count = datesWithTasks.get(key) || 0;
      return `<button type="button" class="${d.getMonth() !== date.getMonth() ? 'other-month ' : ''}${calendar.selectedDate === key || (!calendar.selectedDate && key === today) ? 'active' : ''}${count ? ' has-tasks' : ''}" data-action="pubSelectDate" data-date="${key}" aria-label="${key} · ${count} 项">${d.getDate()}</button>`;
    }).join('');
    const dates = calendar.period === 'day' ? [date] : Array.from({ length: calendar.period === 'week' ? 7 : monthDays }, (_, i) => withDays(calendar.period === 'week' ? weekStart(date) : first, i));
    const cards = dates.map(d => {
      const key = dayKey(d);
      const count = datesWithTasks.get(key) || 0;
      return `<button type="button" class="pub-date-card ${calendar.selectedDate === key || key === today ? 'active' : ''}" data-action="pubSelectDate" data-date="${key}"><span>${d.getMonth()+1}/${d.getDate()} ${new Intl.DateTimeFormat('zh-CN', {weekday:'short'}).format(d)}</span><strong>${count}<small> 项</small></strong><i style="--task-fill:${Math.min(100, count * 16)}%"></i></button>`;
    }).join('');
    return `<section class="panel pub-calendar">
      <div class="pub-mini-calendar"><div class="pub-calendar-nav">${button('‹', 'pubMonth', '', 'data-step="-1" aria-label="上个月"')}<strong>${date.getFullYear()}年${date.getMonth()+1}月</strong>${button('›', 'pubMonth', '', 'data-step="1" aria-label="下个月"')}</div>
      <div class="pub-mini-days">${[...'一二三四五六日'].map(n => `<small>${n}</small>`).join('')}${mini}</div></div>
      <div class="pub-calendar-content"><div class="panel-header"><div><strong>发布排期</strong><small>按账号当地时间</small></div><div class="pub-period">
        ${calendar.selectedDate ? button('清除日期', 'pubClearDate') : ''}
        ${[['day','日'],['week','周'],['month','月']].map(([key, name]) => button(name, 'pubPeriod', calendar.period === key ? 'primary' : '', `data-period="${key}"`)).join('')}</div></div>
      <div class="pub-date-cards ${calendar.period}">${cards}</div></div></section>`;
  }
  function queue() {
    const today = dayKey(new Date());
    const entries = videos().filter(v => Number.isFinite(scheduledEpoch(v)) && v.Account && ['pending', 'failed'].includes(kind(v))).sort((a,b) => scheduledEpoch(a) - scheduledEpoch(b));
    return `<aside class="panel pub-queue"><div class="panel-header"><div><strong>发布队列</strong><small>本地排期 · 按时间排序</small></div><span class="badge">${entries.length} 项</span></div>
      ${entries.length ? `<div class="pub-queue-items">${entries.slice(0, filters.publish.moreQueue ? 100 : 7).map(v => `<article><i></i><div class="pub-queue-time">${field(v.Schedule.slice(11))} <small>${dateOnly(v.Schedule) === today ? '今天' : field(dateOnly(v.Schedule))}</small></div><div class="pub-queue-row">${thumb(v)}<div><button class="pub-row-title" type="button" data-id="${field(v.ID)}" data-action="pubPreview">${field(v.Title || mediaFile(v))}</button><small>${field(nameFor(v.Account))}</small></div>${chip(v)}</div></article>`).join('')}</div>` : '<div class="pub-empty"><span>◷</span><strong>暂无排期</strong><p>添加视频并设置时间后，任务会显示在这里。</p></div>'}
      ${entries.length > 7 ? `<div class="pub-queue-more">${button(filters.publish.moreQueue ? '收起队列' : '展开更多', 'pubMoreQueue')}</div>` : ''}</aside>`;
  }
  function publishPage() {
    const today = dayKey(new Date());
    const monday = dayKey(weekStart(new Date()));
    const sunday = dayKey(withDays(weekStart(new Date()), 6));
    const list = visibleList('publish');
    const items = pageItems('publish', list);
    return `<section class="pub-view">
      ${heading('发布中心', '批量准备文案、设置排期和管理发布进度。', 'send')}
      <div class="cards pub-metrics">
        ${metric('今日已发布', videos().filter(v => { const at = new Date(media(v.ID).PublishedAt || ''); return v.Status === '人工确认已发布' && !Number.isNaN(at.valueOf()) && dayKey(at) === today; }).length, '▷', 'red')}
        ${metric('本周排期', videos().filter(v => dateOnly(v.Schedule) >= monday && dateOnly(v.Schedule) <= sunday).length, '▦', 'cyan')}
        ${metric('失败待处理', videos().filter(v => kind(v) === 'failed').length, '!', 'red')}
        ${metric('待排期', videos().filter(v => ['draft','unassigned'].includes(kind(v))).length, '▤', 'violet')}
      </div>
      <div class="pub-publish-split"><div class="pub-main-column">
        ${statusTabs('publish', ['all', 'pending', 'submitted', 'published', 'failed'])}
        ${calendarView()}
        <div class="toolbar pub-toolbar">
          ${button('＋ 批量导入视频', 'pubImportDialog', 'primary')}
          ${button('批量编辑文案', 'pubBulkEdit')}
          ${button('批量设置时间', 'pubSchedule')}
          ${button('批量分配账号', 'pubAssign')}
          ${button('导出计划', 'pubExportPublish')}
          <select class="field" data-change="pubFilter" data-view="publish" data-key="account" aria-label="筛选账号">${accountOptions(filters.publish.account, '全部账号')}</select>
          ${selected.size ? `<span class="pub-selected-count">已选择 ${selected.size} 项</span>` : ''}
        </div>
        <section class="panel pub-table-wrap">${mediaTable('publish', list, items)}</section>
      </div>${queue()}</div>
    </section>`;
  }
  function selectedSummary() {
    const entries = [...selected].map(byID).filter(Boolean);
    const duration = entries.reduce((total, v) => total + (media(v.ID).Duration || 0), 0);
    const size = entries.reduce((total, v) => total + (media(v.ID).FileSize || 0), 0);
    return `已选 ${entries.length} 项 <span>总时长 ${clipLength(duration)}</span><span>总大小 ${detailSize(size)}</span>`;
  }
  function libraryFilter() {
    const f = filters.library;
    const groups = [...new Set(videos().map(v => media(v.ID).Group).filter(Boolean))].sort();
    const filtersHTML = [
      ['group', '全部分组', ['', ...groups].map(v => [v, v || '全部分组'])],
      ['format', '全部格式', [['','全部格式'], ['.mp4','MP4'], ['.mov','MOV'], ['.webm','WebM'], ['.m4v','M4V'], ['.mkv','MKV'], ['.avi','AVI']]],
      ['duration', '全部时长', [['','全部时长'], ['short','不足 1 分钟'], ['long','1 分钟及以上']]],
      ['orientation', '全部分辨率', [['','全部分辨率'], ['vertical','竖屏'], ['horizontal','横屏或方形']]],
      ['date', '更新时间', [['','更新时间'], ['7','近 7 天'], ['30','近 30 天']]]
    ].map(([key, title, choices]) => `<select class="field" data-change="pubFilter" data-view="library" data-key="${key}" aria-label="${title}">${options(choices, f[key])}</select>`).join('');
    return `<div class="toolbar pub-library-filter"><input id="pub-media-search" type="text" inputmode="search" class="field" data-input="pubFilter" data-view="library" data-key="query" value="${field(f.query)}" placeholder="搜索文件、分组或标签" aria-label="搜索素材">
      ${filtersHTML}${button('重置', 'pubResetLibrary')}</div>`;
  }
  function editingFields(v) {
    const m = v ? media(v.ID) : {};
    return `<label>标题<input class="field" name="title" maxlength="100" placeholder="输入标题" value="${field(v?.Title)}"></label>
      <label>文案<textarea class="field" name="caption" rows="3" maxlength="2000" placeholder="输入发布文案">${field(v?.Caption)}</textarea></label>
      <label>话题标签<input class="field" name="tags" placeholder="#好物推荐 #生活分享" value="${field(v?.Tags)}"></label>
      <label>分组<input class="field" name="group" maxlength="50" placeholder="输入自定义分组" value="${field(m.Group)}"></label>
      <label>备注<textarea class="field" name="notes" rows="2" maxlength="500" placeholder="记录素材来源或发布要求">${field(m.Notes)}</textarea></label>`;
  }
  function videoPreview(v, compact = false) {
    if (!v) return `<div class="pub-empty"><span>▷</span><strong>选中素材预览</strong><p>点击左侧素材名称或预览按钮。</p></div>`;
    const m = media(v.ID);
    const src = mediaURL(v);
    return `<div class="pub-preview ${compact ? 'compact' : ''}">
      ${src ? `<video data-track-metadata="${field(v.ID)}" controls preload="metadata" src="${field(src)}"></video><div class="pub-preview-disabled" hidden>无法加载预览，可尝试系统播放器。</div>` : '<div class="pub-preview-disabled">内置预览暂不可用</div>'}
      <dl><dt>文件名称</dt><dd>${field(mediaFile(v))}</dd><dt>时长</dt><dd>${clipLength(m.Duration)}</dd><dt>分辨率</dt><dd>${m.Width ? `${m.Width} × ${m.Height}` : '—'}</dd><dt>文件大小</dt><dd>${detailSize(m.FileSize)}</dd>
      <dt>发布账号</dt><dd>${field(nameFor(v.Account))}</dd><dt>素材分组</dt><dd>${field(m.Group || '—')}</dd></dl>
      ${button('用系统播放器打开', 'pubOpenFile', '', `data-id="${field(v.ID)}"`)}</div>`;
  }
  function libraryPage() {
    const list = visibleList('library');
    const items = pageItems('library', list);
    const v = byID(previewID) || (selected.size === 1 ? byID([...selected][0]) : null);
    return `<section class="pub-view">
      ${heading('素材库 / 文案编辑', '管理本机视频、批量编辑标题与发布信息。', 'image')}
      <div class="pub-library-split"><div class="pub-main-column">
        <section class="panel pub-library-list"><div class="panel-header"><strong>素材筛选与管理</strong><div class="pub-period">
          ${button('▦', 'pubLayout', filters.library.layout === 'grid' ? 'primary' : '', 'data-layout="grid" aria-label="卡片视图"')}
          ${button('☰', 'pubLayout', filters.library.layout === 'table' ? 'primary' : '', 'data-layout="table" aria-label="列表视图"')}</div></div>
          ${statusTabs('library', ['all','unassigned','pending','published'])}
          ${libraryFilter()}
          <div class="toolbar pub-toolbar pub-library-toolbar"><span class="pub-selected-count">${selectedSummary()}</span>
            ${button('＋ 导入视频', 'pubImportLibrary', 'primary')}
            ${button('设置排期', 'pubSchedule')}
            ${button('分配账号', 'pubAssign')}
            ${button('移动分组', 'pubGroup')}
            ${button('删除', 'pubDelete')}</div>
          ${filters.library.layout === 'table' ? mediaTable('library', list, items) : mediaGrid(list, items)}
        </section>
      </div><div class="pub-main-column">
        <section class="panel pub-editor">
          <div class="panel-header"><strong>批量文案编辑</strong><span class="badge">${selected.size} 项已选</span></div>
          <div class="pub-editor-split">
            <form class="pub-form" data-submit="pubEditSubmit" data-mode="fields"><h3>基础信息</h3><p>留空的字段保留原值。</p>${editingFields()}<button class="btn primary" type="submit">应用到所选素材</button></form>
            <div class="pub-preview-panel"><h3>选中素材预览</h3>${videoPreview(v, true)}</div>
          </div>
        </section>
        <section class="panel pub-tools"><div class="panel-header"><strong>批量编辑工具</strong></div><div class="pub-tools-grid">
          ${button('前缀 / 后缀', 'pubTool', '', 'data-mode="wrap"')}
          ${button('关键词替换', 'pubTool', '', 'data-mode="replace"')}
          ${button('AI 改写', 'pubAI', 'accent')}
          ${button('批量插入标签', 'pubTool', '', 'data-mode="tags"')}
        </div></section>
        <section class="panel pub-tools"><div class="panel-header"><strong>CSV 导入 / 导出</strong></div><div class="pub-tools-grid csv">
          ${button('CSV 导入', 'pubCSV', 'accent', 'data-mode="import"')}
          ${button('CSV 导出', 'pubCSV', '', 'data-mode="export"')}
          ${button('下载模板', 'pubCSV', '', 'data-mode="template"')}
          ${button('查看导入记录', 'pubCSVHistory')}
        </div><p>按素材 ID 或完整文件路径匹配，批量更新文案信息。</p></section>
      </div></div>
    </section>`;
  }

  function listIDs(view) { return visibleList(view).map(v => v.ID); }
  function selectedIDs() {
    const ids = [...selected].filter(byID);
    if (!ids.length) toast('请先选择视频', true);
    return ids;
  }
  async function run(action, payload, message, { update = true, close = true } = {}) {
    try {
      const result = await api('publish.' + action, payload);
      if (result?.cancelled) return null;
      if (close) closeModal();
      if (update) await refresh();
      if (message) toast(typeof message === 'function' ? message(result) : message);
      return result ?? true;
    } catch (err) {
      toast(err?.message || String(err), true);
      return null;
    }
  }
  function modalForm(action, body, buttonLabel, settings = '') {
    return `<form class="pub-form" data-submit="${action}" ${settings}>${body}<div class="pub-form-footer">${button('取消', 'pubCloseModal')}<button class="btn primary" type="submit">${buttonLabel}</button></div></form>`;
  }
  function showEdit(v = null) {
    if (!v && !selectedIDs().length) return;
    showModal(v ? '编辑素材文案' : '批量编辑文案', modalForm('pubEditSubmit',
      (v ? '' : '<p>填写要修改的字段，留空保留原值。</p>') + editingFields(v), '保存文案',
      `data-mode="fields" ${v ? `data-id="${field(v.ID)}"` : ''}`));
  }
  function scheduleDialog(ids) {
    if (!ids.length) return;
    const start = calendar.selectedDate || dayKey(new Date());
    showModal('批量设置时间', modalForm('pubScheduleSubmit',
      `<p>为 ${ids.length} 个视频设置账号当地时间。到达计划时间时，在发布队列中进入官方后台发布。</p>
       <label>开始时间<input class="field" type="datetime-local" name="start" required value="${start}T09:00"></label>
       <label>间隔（分钟）<input class="field" type="number" name="interval" min="1" max="10080" required value="30"></label>`, '确认排期', `data-ids="${field(ids.join(','))}"`));
  }
  function rowOptions(v) {
    showModal(v.Title || mediaFile(v), `<div class="pub-modal-actions">
      ${button('打开官方发布入口', 'pubUpload', 'primary', `data-id="${field(v.ID)}"`)}
      ${button('复制文案和标签', 'pubCopy', '', `data-id="${field(v.ID)}"`)}
      ${button('设置排期', 'pubSingleSchedule', '', `data-id="${field(v.ID)}"`)}
      ${[['submitted','标记已提交'],['published','标记已发布'],['failed','记录发布失败'],['reset','重置任务状态']].map(([mark, name]) => button(name, 'pubMark', '', `data-id="${field(v.ID)}" data-status="${mark}"`)).join('')}
      <p>官方发布入口会复用该账号的浏览器会话。发布结果由操作人员确认。</p>
    </div>`);
  }
  function formValues(form) { return Object.fromEntries(new FormData(form)); }
  function formIDs(form) { return form.dataset.ids?.split(',').filter(Boolean) || (form.dataset.id ? [form.dataset.id] : selectedIDs()); }

  actions.pubStatusTab = el => { const f = filters[el.dataset.view]; f.status = el.dataset.key; f.page = 1; renderPage(); };
  actions.pubFilter = el => { const f = filters[el.dataset.view]; f[el.dataset.key] = el.value; f.page = 1; renderPage(); };
  actions.pubResetLibrary = () => { Object.assign(filters.library, {query:'', group:'', format:'', duration:'', orientation:'', date:'', status:'all', page:1}); renderPage(); };
  actions.pubPage = el => { const f = filters[el.dataset.view]; f.page += Number(el.dataset.step); renderPage(); };
  actions.pubLayout = el => { filters.library.layout = el.dataset.layout; renderPage(); };
  actions.pubSelectOne = el => {
    if (el.checked) { selected.add(el.dataset.id); previewID = el.dataset.id; } else { selected.delete(el.dataset.id); }
    renderPage();
  };
  actions.pubSelectPage = el => {
    const view = el.dataset.view;
    for (const v of pageItems(view, visibleList(view))) {
      if (el.checked) selected.add(v.ID); else selected.delete(v.ID);
    }
    renderPage();
  };
  actions.pubSelectDate = el => {
    const date = el.dataset.date;
    calendar.selectedDate = calendar.selectedDate === date ? '' : date;
    calendar.date = new Date(date + 'T12:00');
    filters.publish.page = 1;
    renderPage();
  };
  actions.pubMonth = el => { calendar.date = new Date(calendar.date.getFullYear(), calendar.date.getMonth() + Number(el.dataset.step), 1); renderPage(); };
  actions.pubPeriod = el => { calendar.period = el.dataset.period; renderPage(); };
  actions.pubClearDate = () => { calendar.selectedDate = ''; filters.publish.page = 1; renderPage(); };
  actions.pubMoreQueue = () => { filters.publish.moreQueue = !filters.publish.moreQueue; renderPage(); };
  actions.pubCloseModal = closeModal;
  actions.pubImportDialog = () => showModal('批量导入视频', modalForm('pubImportSubmit',
    `<label>分配账号<select class="field" name="account">${accountOptions('', '放入素材库，暂不分配')}</select></label>`, '选择本地视频'));
  actions.pubImportSubmit = form => run('import', formValues(form), r => `已导入 ${r.count} 个视频`);
  actions.pubImportLibrary = () => run('import', {}, r => `已导入 ${r.count} 个视频`);
  actions.pubPreview = el => { const v = byID(el.dataset.id); if (v) { previewID = v.ID; showModal(v.Title || mediaFile(v), videoPreview(v)); } };
  actions.pubOpenFile = el => run('open', { IDs: [el.dataset.id] }, '', { update:false, close:false });
  actions.pubRowActions = el => { const v = byID(el.dataset.id); if (v) rowOptions(v); };
  actions.pubSingleEdit = el => { const v = byID(el.dataset.id); if (v) showEdit(v); };
  actions.pubBulkEdit = () => showEdit();
  actions.pubUpload = el => run('upload', { IDs: [el.dataset.id] }, '已打开官方页面并复制文案，请选择原始视频', { update:false });
  actions.pubCopy = el => run('copy', { IDs: [el.dataset.id] }, '文案和标签已复制', { update:false, close:false });
  actions.pubSingleSchedule = el => scheduleDialog([el.dataset.id]);
  actions.pubSchedule = () => scheduleDialog(selectedIDs());
  actions.pubScheduleSubmit = form => {
    const values = formValues(form);
    return run('schedule', { IDs: formIDs(form), Start: values.start, Interval: Number(values.interval) }, '本地排期已保存');
  };
  actions.pubAssign = () => {
    const ids = selectedIDs();
    if (!ids.length) return;
    showModal('批量分配账号', modalForm('pubAssignSubmit',
      `<p>更换账号会清除原账号的本地排期。</p><label>目标账号<select class="field" name="account">${accountOptions()}</select></label>`,
      '保存账号分配', `data-ids="${field(ids.join(','))}"`));
  };
  actions.pubAssignSubmit = form => run('assign', { IDs: formIDs(form), Account: formValues(form).account }, '账号分配已更新');
  actions.pubMark = el => {
    const status = el.dataset.status;
    showModal('确认任务状态', modalForm('pubMarkSubmit', '<p>该操作记录你在官方页面看到的结果。</p>', '确认',
      `data-id="${field(el.dataset.id)}" data-status="${field(status)}"`));
  };
  actions.pubMarkSubmit = form => run('status', { IDs: formIDs(form), Status: form.dataset.status }, '本地任务状态已更新');
  actions.pubEditSubmit = form => {
    const IDs = formIDs(form);
    if (!IDs.length) return;
    const values = formValues(form);
    return run('edit', { IDs, ...values, Mode: form.dataset.mode, Single: !!form.dataset.id, IncludeCaption: values.includeCaption === 'on' }, '文案已保存');
  };
  actions.pubTool = el => {
    if (!selectedIDs().length) return;
    const mode = el.dataset.mode;
    const forms = {
      wrap: ['前缀 / 后缀', '<label>前缀<input class="field" name="prefix" maxlength="50"></label><label>后缀<input class="field" name="suffix" maxlength="50"></label><label class="pub-inline"><input type="checkbox" name="includeCaption" checked>同时应用到文案</label>'],
      replace: ['关键词替换', '<label>查找<input class="field" name="find" required></label><label>替换为<input class="field" name="replace"></label>'],
      tags: ['批量插入标签', '<label>话题标签<input class="field" name="tags" placeholder="#好物推荐 #生活分享" required></label>']
    };
    const [title, fields] = forms[mode];
    const preview = '<div class="pub-tool-preview" hidden aria-live="polite"></div>';
    showModal(title, modalForm('pubEditSubmit', fields + button('预览效果', 'pubPreviewTool') + preview, '应用到所选素材', `data-mode="${mode}"`));
  };
  actions.pubPreviewTool = el => {
    const form = el.closest('form');
    const v = byID(formIDs(form)[0]);
    if (!v) return;
    const values = formValues(form);
    const preview = form.querySelector('.pub-tool-preview');
    const caption = v.Caption || '';
    const title = v.Title || '';
    if (form.dataset.mode === 'wrap') {
      const wrap = text => (values.prefix || '') + text + (values.suffix || '');
      preview.textContent = wrap(title) + '\n' + (values.includeCaption ? wrap(caption) : caption);
    } else if (form.dataset.mode === 'replace') {
      if (!values.find) return toast('请先输入要查找的文字', true);
      preview.textContent = title.replaceAll(values.find, () => values.replace) + '\n' + caption.replaceAll(values.find, () => values.replace);
    } else {
      const result = new Map();
      for (const entry of ((v.Tags || '') + ' ' + values.tags).split(/[\s,，]+/)) {
        const tag = entry.replace(/^#+/, '');
        if (tag && !result.has(tag.toLowerCase())) result.set(tag.toLowerCase(), '#' + tag);
      }
      preview.textContent = [...result.values()].join(' ');
    }
    preview.hidden = false;
  };
  actions.pubGroup = () => {
    if (!selectedIDs().length) return;
    showModal('移动分组', modalForm('pubEditSubmit', '<label>分组名称<input class="field" name="group" maxlength="50" required></label>', '保存分组', 'data-mode="fields"'));
  };
  actions.pubDelete = () => {
    const ids = selectedIDs();
    if (!ids.length) return;
    showModal('移除素材记录', modalForm('pubDeleteSubmit', `<p>确认移除 ${ids.length} 条素材和对应的本地排期。原始文件将继续留在本机。</p>`, '确认移除', `data-ids="${field(ids.join(','))}"`));
  };
  actions.pubDeleteSubmit = async form => {
    const ids = formIDs(form);
    if (await run('delete', { IDs: ids }, '已移除本地素材记录')) {
      ids.forEach(id => selected.delete(id));
      if (ids.includes(previewID)) previewID = '';
      renderPage();
    }
  };
  actions.pubExportPublish = () => {
    const ids = selected.size ? selectedIDs() : listIDs('publish');
    if (!ids.length) return toast('当前没有可导出的任务', true);
    return run('csv', { Mode: 'export', IDs: ids }, r => `已导出 ${r.count} 条任务`, { update:false });
  };
  actions.pubCSV = el => {
    const Mode = el.dataset.mode;
    const IDs = Mode === 'export' ? (selected.size ? selectedIDs() : listIDs('library')) : [];
    if (Mode === 'export' && !IDs.length) return toast('当前没有可导出的素材', true);
    return run('csv', { Mode, IDs }, r => Mode === 'template' ? 'CSV 模板已保存' : `已${Mode === 'import' ? '更新' : '导出'} ${r.count} 条素材`, { update:Mode === 'import' });
  };
  actions.pubCSVHistory = () => {
    const records = (state.libraryImports || []).slice().reverse();
    showModal('CSV 导入记录', records.length ? `<div class="pub-table-scroll">
      <table class="table"><thead><tr><th>导入文件</th><th>时间</th><th>更新素材</th></tr></thead>
      <tbody>${records.map(row => `<tr><td>${field(row.Name)}</td><td>${dateTime(row.At)}</td><td>${row.Count}</td></tr>`).join('')}</tbody></table></div>` :
      '<div class="pub-empty"><strong>暂无导入记录</strong><p>成功导入 CSV 后会在这里显示。</p></div>');
  };
  actions.pubAI = () => {
    const ids = selectedIDs();
    if (!ids.length) return;
    const v = byID(ids[0]);
    showModal('AI 改写文案', modalForm('pubAISubmit',
      `<p>点击「生成预览」会将原文和改写要求发给 OpenAI。确认后才会修改所选素材。</p>
      <label>原文<textarea class="field" name="caption" required rows="4" maxlength="2000">${field(v.Caption)}</textarea></label>
      <label>改写要求<input class="field" maxlength="500" name="instruction" placeholder="例如：更口语化，保留商品卖点"></label>
      <label>API Key<input class="field" type="password" autocomplete="off" name="key" placeholder="单次使用，也可设置 OPENAI_API_KEY"></label>
      <label>模型<input class="field" name="model" value="gpt-5-mini"></label>`, '生成预览', `data-ids="${field(ids.join(','))}"`));
  };
  actions.pubAISubmit = async form => {
    const ids = formIDs(form);
    const submit = form.querySelector('[type="submit"]');
    submit.disabled = true;
    const result = await run('rewrite', formValues(form), '', { update:false, close:false });
    submit.disabled = false;
    if (!result) return;
    showModal('改写预览', modalForm('pubAISave',
      `<p>将统一应用到 ${ids.length} 个素材，可在保存前继续编辑。</p>
        <label>改写文案<textarea class="field" name="caption" rows="7" maxlength="2000" required>${field(result.caption)}</textarea></label>`, '应用改写', `data-ids="${field(ids.join(','))}"`));
  };
  actions.pubAISave = form => run('edit', { IDs: formIDs(form), Mode:'ai', Caption: formValues(form).caption }, '改写文案已应用');
  document.addEventListener('loadedmetadata', event => {
    const player = event.target;
    const id = player.dataset?.trackMetadata;
    if (!id || !Number.isFinite(player.duration) || !player.videoWidth || !byID(id)) return;
    const { Duration, Width, Height } = media(id);
    if (Duration === player.duration && Width === player.videoWidth && Height === player.videoHeight) return;
    const details = { Duration: player.duration, Width: player.videoWidth, Height: player.videoHeight };
    api('publish.metadata', { IDs:[id], ...details }).then(() => {
      state.library ||= {};
      state.library[id] = { ...media(id), ...details };
      const preview = player.closest('.pub-preview');
      const values = preview?.querySelectorAll('dd');
      if (values?.length >= 3) {
        values[1].textContent = clipLength(details.Duration);
        values[2].textContent = `${details.Width} × ${details.Height}`;
      }
    }).catch(err => toast(err?.message || String(err), true));
  }, true);
  document.addEventListener('error', event => {
    const player = event.target;
    if (!player.dataset?.trackMetadata) return;
    player.hidden = true;
    const fallback = player.nextElementSibling;
    if (fallback?.classList.contains('pub-preview-disabled')) fallback.hidden = false;
  }, true);
  register('publish', publishPage);
  register('library', libraryPage);
})();
