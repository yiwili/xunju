import {
  S,
  $,
  $$,
  esc,
  icon,
  btn,
  ib,
  badge,
  check,
  select,
  options,
  field,
  area,
  grid,
  empty,
  formData,
  money,
  modal,
  sourceName,
  aiNote,
  localOnly,
  show,
  close,
  lock,
  toast,
  action,
  refresh,
  request,
  handlers,
  forms,
  dispatch,
  kinds,
  stages,
} from './ui.js';
import { mapPanel, mountMap, highlight, trip } from './location.js';
import { listingCard, mountMedia, openDetail } from './rooms.js';
import { watchPage, integrationPage, configPage } from './settings.js';
import { publishPage } from './publish.js';
import './discovery.js';

const nav = [
  ['homes', '找房', 'search'],
  ['saved', '收藏', 'heart'],
  ['watch', '订阅', 'bell'],
  ['post', '发布', 'post'],
  ['integration', '外部接入', 'chat'],
];
const views = { watch: watchPage, integration: integrationPage, settings: configPage, post: publishPage };
const mobile = matchMedia('(max-width: 880px)');
const initials = () => (mobile.matches ? 'list' : 'split');
S.view = initials();
function header() {
  $('#header').innerHTML = `<div class="wrap head-inner">
 <a href="#homes" class="brand" title="寻居首页"><img src="/mark.svg" alt="" width="37" height="37">寻居</a>
 <nav aria-label="主要功能">${nav.map(([id, name, i]) => `<a href="#${id}" data-page="${id}" ${S.page === id ? 'aria-current="page"' : ''}>${icon(i, 17)}<span>${name}</span></a>`).join('')}</nav>
 <div class="head-tools"><span class="local-line"><i></i>本机运行</span>${ib('reload', '刷新数据', 'refresh')}<a href="#settings" title="服务设置" aria-label="服务设置" class="btn icon ${S.page === 'settings' ? 'on' : ''}">${icon('set', 20)}</a>${ib('lock', '锁定工作台', 'lock')}${btn('new', '添加房源', 'plus', 'primary')}</div>
 </div>`;
}
const rentItems = [
  ['', '月租不限'],
  ['0-2000', '≤ 2,000 元'],
  ['2000-3000', '2,000 – 3,000'],
  ['3000-4000', '3,000 – 4,000'],
  ['4000-6000', '4,000 – 6,000'],
  ['6000-0', '6,000 元以上'],
];
const roomOptions = [
  ['', '户型不限'],
  ['1', '一室'],
  ['2', '两室'],
  ['3', '三室'],
  ['4', '四室'],
];
const minItems = [
  ['', '通勤不限'],
  ['15', '15 分钟内'],
  ['30', '30 分钟内'],
  ['45', '45 分钟内'],
  ['60', '60 分钟内'],
];
function filterSelect(key, list, value, other = '') {
  const items = [...list];
  if (value && !list.some(([v]) => v === String(value))) items.push([value, other || value]);
  return `<label class="quick ${value ? 'chosen' : ''}"><select aria-label="${esc(items[0][1])}" name="${key}">${options(items, value)}</select>${icon('down', 14)}</label>`;
}
function searchBox() {
  const f = S.criteria;
  const price = f.minRent || f.maxRent ? `${+f.minRent || 0}-${+f.maxRent || 0}` : '';
  const selected = [
    f.district,
    f.minArea && f.minArea + '㎡起',
    f.maxArea && f.maxArea + '㎡内',
    f.stage,
    f.radius && f.radius + ' km',
    (f.tags || []).join(' · '),
    ...(f.sources || []).map(sourceName),
  ].filter(Boolean);
  return `<section class="search-block">
 <form id="search" class="search-bar" role="search">
  <div class="search-shell">
    <label class="city">${icon('pin', 19)}<input aria-label="城市" name="city" list="cities" maxlength="32" value="${esc(f.city)}" placeholder="全国"></label>
    <datalist id="cities">${options(['杭州', '上海', '北京', '深圳', '广州', '南京', '苏州', '成都', '武汉', '宁波', '西安'])}</datalist>
    <label class="phrase">${icon('search', 20)}<input type="search" aria-label="房源关键词" name="q" maxlength="120" placeholder="搜索小区、地铁站、商圈或关键词" value="${esc(f.q)}"></label>
    ${btn('intent', 'AI 识别', 'ai', 'ai-btn')}
    <button class="btn primary search-go" type="submit">搜索</button>
  </div>
  ${btn('discover', '跨平台检索', 'world', 'outline world')}
 </form>
 <div class="quick-row"><div class="quick-all">
  ${filterSelect('kind', [['', '租赁方式'], ...kinds.map((x) => [x, x])], f.kind)}
  ${filterSelect('price', rentItems, price, `${f.minRent || 0} – ${f.maxRent || '不限'}`)}
  ${filterSelect('rooms', roomOptions, f.rooms)}
  ${filterSelect('maxMinutes', minItems, f.maxMinutes, f.maxMinutes + ' 分钟内')}
  ${btn('filters', selected.length ? '更多 · ' + selected.length : '更多筛选', 'filter', 'plain ' + (selected.length ? 'on' : ''))}
  ${Object.values(f).some((v) => !!v && (!(v instanceof Array) || v.length)) ? btn('reset', '清空', '', 'subtle reset') : ''}
  </div>
  <div class="quick-side">${btn('commute', trip().point ? trip().name : '通勤目的地', 'route', 'slim')}${btn('save-watch', '保存条件', 'bell', 'slim')}</div>
 </div>
 ${selected.length ? `<div class="filter-tags">${selected.map((x) => badge(x, 'soft')).join('')}</div>` : ''}
 </section>`;
}
function resultView() {
  const { items, total, page, limit } = S.result;
  const count = S.state.counts;
  const chooser = `<div class="source-tabs"><button data-a="space" data-id="real" class="${!S.demo ? 'active' : ''}">${S.page === 'saved' ? '我的收藏' : '本机房源'} <b>${S.demo ? (S.page === 'saved' ? count.favorites : count.total) : total}</b></button><button data-a="space" data-id="demo" class="${S.demo ? 'active' : ''}">示例房源 <b>${S.demo ? total : count.examples}</b></button></div>`;
  const sorts = [
    ['', '最近更新'],
    ['rent', '租金从低到高'],
    ['priceDesc', '租金从高到低'],
    ['area', '面积从大到小'],
    ['commute', '通勤最短'],
    ['distance', '距离最近'],
  ];
  const toolbar = `<div class="result-top">${chooser}<div class="spacer"></div>${filterSelect('sort', sorts, S.criteria.sort)}<div class="seg" aria-label="显示模式">
   ${btn('view', '列表', 'list', S.view === 'list' ? 'active' : '', 'list')}
   ${btn('view', '地图', 'map', S.view === 'split' ? 'active' : '', 'split')}
  </div></div>`;
  const tips =
    S.page === 'saved'
      ? empty(
          'heart',
          '还没有符合条件的收藏',
          '在房源卡片上点击爱心，再回到这里查看。',
          btn('go', '去找房', 'search', 'primary', 'homes')
        )
      : empty(
          'home',
          count.total || S.demo ? '没有匹配的房源' : '开始找房',
          '可用原站搜索、公开订阅和已授权来源，也可以手动添加房源。',
          btn('discover', '跨平台检索', 'world', 'primary') +
            btn('new', '手动添加', 'plus', 'outline') +
            btn('reset', '清空条件', '', 'plain')
        );
  const cards = items.length ? items.map(listingCard).join('') : tips;
  const pages = Math.ceil(total / limit);
  return `${searchBox()}${toolbar}
 <div class="results ${S.view}"><div class="results-list">
 ${S.demo ? `<div class="demo-alert"><span>示例仅供体验，房源和价格均为虚构。</span>${btn('discover', '检索真实房源', 'world', 'linkbtn')}</div>` : ''}
 <div class="cards">${cards}</div>
 ${pages > 1 ? `<div class="buttons center pager">${btn('page', '上一页', 'left', 'outline', page - 1, page === 1 ? 'disabled' : '')}<span>${page} / ${pages}</span>${btn('page', '下一页', 'right', 'outline', page + 1, page === pages ? 'disabled' : '')}</div>` : ''}
 </div>${S.view === 'split' ? mapPanel() : ''}</div>`;
}
function tray() {
  const total = S.selected.size;
  $('#tray').innerHTML = total
    ? `<div class="compare-bar"><span>已选 <b>${total}</b> / 4 套</span>${btn('clear', '清空', '', 'text-light')}${btn('compare', '对比房源', 'compare', 'light')}</div>`
    : '';
}
let drawSeq = 0;
async function render({ scroll = false } = {}) {
  if (!S.session || !S.state) return;
  const id = ++drawSeq;
  const main = $('#main');
  let html;
  if (views[S.page]) html = views[S.page]();
  else {
    const find = () =>
      action('search', { ...S.criteria, page: S.number || 1, demo: S.demo, favorite: S.page === 'saved' });
    let data;
    try {
      data = await find();
    } catch (e) {
      if (!e.message.includes('通勤目的地')) throw e;
      delete S.criteria.maxMinutes;
      delete S.criteria.radius;
      delete S.criteria.sort;
      data = await find();
      toast(e.message, true);
    }
    if (id !== drawSeq || !S.session) return;
    if (!data.items.length && data.total && S.number > 1) {
      S.number = 1;
      return render();
    }
    S.result = data;
    if (!data.items.some((m) => m.id === S.focus)) S.focus = data.items.find((x) => x.point)?.id || '';
    html = resultView();
  }
  header();
  main.innerHTML = html;
  tray();
  mountMap();
  mountMedia(main);
  $$('.card').forEach((el) =>
    el.addEventListener('mouseenter', () => {
      if (el.dataset.key && el.dataset.key !== S.focus) highlight(el.dataset.key);
    })
  );
  if (scroll) window.scrollTo({ top: 0, behavior: 'instant' });
}
S.render = render;
S.reload = async (opts) => {
  await refresh();
  await render(opts);
};
S.openSpace = async (demo = false, f = {}, page = 'homes') => {
  close();
  S.demo = demo;
  S.criteria = { ...f };
  S.number = 1;
  S.selected.clear();
  S.crs = '';
  S.page = page;
  history.replaceState(null, '', '#' + page);
  await S.reload({ scroll: true });
};
function inputs() {
  const f = $('#search');
  if (!f) return {};
  const out = formData(f);
  return { city: out.city.trim(), q: out.q.trim() };
}
S.current = () => ({ ...S.criteria, ...inputs() });
forms.search = async () => {
  S.criteria = S.current();
  S.number = 1;
  await render();
};
handlers.space = async (id) => {
  if (S.demo !== (id === 'demo')) await S.openSpace(id === 'demo', {}, S.page);
};
handlers.view = async (id) => {
  S.view = id;
  await render();
};
handlers.reset = async () => {
  S.criteria = {};
  S.number = 1;
  S.crs = '';
  await render();
};
handlers.reload = async () => {
  await S.reload();
  toast('已刷新');
};
handlers.lock = async () => {
  try {
    await request('/api/logout', {});
  } finally {
    lock();
  }
};
handlers.page = async (n) => {
  S.number = Number(n);
  await render({ scroll: true });
};
handlers.go = (id) => (location.hash = id);
handlers.focus = async (id) => {
  const item = S.result.items.find((x) => x.id === id);
  S.focus = id;
  S.crs = item?.point?.crs;
  S.zoomOn = item?.point;
  S.view = 'split';
  await render();
  $('#map-panel')?.scrollIntoView({ block: 'nearest' });
};
handlers.point = async (id) => {
  highlight(id);
  await openDetail(id);
};
handlers.choose = async (id, el) => {
  if (S.selected.has(id)) S.selected.delete(id);
  else if (S.selected.size === 4) throw Error('最多对比 4 套，请先移除一套。');
  else S.selected.add(id);
  el.classList.toggle('chosen', S.selected.has(id));
  el.setAttribute('aria-pressed', S.selected.has(id));
  el.querySelector('span').textContent = S.selected.has(id) ? '已选' : '对比';
  el.setAttribute('aria-label', el.querySelector('span').textContent);
  tray();
};
handlers.clear = () => {
  S.selected.clear();
  return render();
};
handlers.filters = () => {
  const f = S.current();
  const text = (n, label, max = 1000000) =>
    field(n, label, f[n] || '', '不限', `type="number" min="0" max="${max}" step="any"`);
  const extra = [...S.state.sources, { id: 'manual', label: '手动录入' }, { id: 'browser', label: '网页导入' }];
  show(
    '筛选房源',
    grid(
      field('city', '城市', f.city, '全国') +
        field('district', '区县', f.district, '不限') +
        text('minRent', '最低月租 · 元') +
        text('maxRent', '最高月租 · 元') +
        text('minArea', '最小面积 · ㎡', 10000) +
        text('maxArea', '最大面积 · ㎡', 10000) +
        select('kind', '租赁方式', [['', '不限'], ...kinds], f.kind) +
        text('rooms', '房间数', 80) +
        text('maxMinutes', '通勤上限 · 分钟', 1440) +
        text('radius', '目的地半径 · km', 20000) +
        select('stage', '看房进度', [['', '默认隐藏已排除'], '全部', ...stages], f.stage) +
        field('tags', '标签', (f.tags || []).join(' '), '多个标签用空格隔开')
    ) +
      (!S.demo
        ? `<h3>来源</h3><div class="checks">${extra.map((x) => check('sources', x.label, f.sources?.includes(x.id), x.id)).join('')}</div>`
        : ''),
    '应用筛选',
    'filters'
  );
};
forms.filters = async (v, f) => {
  const values = {
    ...S.current(),
    ...v,
    sources: new FormData(f).getAll('sources'),
    tags: v.tags.split(/[\s,，]+/).filter(Boolean),
  };
  await action('search', { ...values, demo: S.demo, limit: 1 });
  S.criteria = values;
  S.number = 1;
  close();
  await render();
};
handlers.intent = () => {
  show(
    'AI 识别找房条件',
    area(
      'text',
      '描述你的需求',
      inputs().q,
      '例如在杭州西湖区找整租，两室，月租 4500 以内，通勤不超过 40 分钟',
      'required maxlength="2000"'
    ) +
      localOnly() +
      '<div id="ai-out"></div>',
    '识别条件',
    'intent'
  );
};
forms.intent = async (v) => {
  const out = await action('ai.filters', v);
  const f = out.filters;
  const pretty = {
    q: '关键词',
    city: '城市',
    district: '区县',
    minRent: '最低月租',
    maxRent: '最高月租',
    kind: '租赁方式',
    minArea: '最小面积',
    rooms: '室数',
    maxMinutes: '通勤上限',
    tags: '标签',
  };
  const values = Object.entries(f).filter(([k, v]) => pretty[k] && String(v));
  $('#ai-out').innerHTML =
    aiNote(out) +
    (values.length
      ? `<div class="checks">${values.map(([k, v]) => badge(pretty[k] + ' ' + v, 'soft')).join('')}</div><div class="buttons">${btn('apply-ai', '应用到本机搜索', 'check', 'primary')}${btn('web-ai', '跨平台检索', 'world', 'outline')}</div>`
      : '<p>请补充可识别的条件，如预算或城市。</p>');
  handlers['apply-ai'] = async () => {
    S.criteria = { ...f };
    S.number = 1;
    close();
    await render();
  };
  handlers['web-ai'] = () => handlers.discover('', null, null, f);
};
$('#main').addEventListener('change', async (e) => {
  const el = e.target;
  if (!el.matches('.quick select')) return;
  const k = el.name,
    v = el.value;
  const f = S.current();
  if (k === 'price') {
    const [a, b] = v.split('-');
    f.minRent = +a || '';
    f.maxRent = +b || '';
  } else f[k] = v;
  if ((f.maxMinutes || ['commute', 'distance'].includes(f.sort)) && !trip().point) {
    el.value = '';
    handlers.commute();
    return;
  }
  const previous = S.criteria;
  S.criteria = f;
  S.number = 1;
  try {
    await render();
  } catch (e) {
    S.criteria = previous;
    toast(e.message, true);
  }
});
async function navigate() {
  if (!S.session) return;
  const id = location.hash.slice(1);
  S.page = nav.some((x) => x[0] === id) || id === 'settings' ? id : 'homes';
  S.number = 1;
  if (!['saved', 'homes'].includes(S.page)) S.selected.clear();
  close();
  await S.reload({ scroll: true });
}
async function init() {
  await refresh();
  S.demo = !S.state.counts.total;
  $('#lock').hidden = true;
  $('#shell').hidden = false;
  $('#pin').value = '';
  await navigate();
}
forms.login = async (v) => {
  const error = $('#login-message');
  error.textContent = '';
  try {
    const auth = await request('/api/login', { pin: v.pin });
    S.session = auth.session;
    sessionStorage.setItem('xj-session', auth.session);
    await init();
  } catch (e) {
    error.textContent = e.message;
    $('#pin').select();
  }
};
dispatch();
addEventListener('hashchange', () => navigate().catch((e) => toast(e.message, true)));
mobile.addEventListener('change', () => {
  S.view = initials();
  render().catch((e) => toast(e.message, true));
});
// A clip or a saved search can finish while the tab is in the background.
// Read the revision without renewing an idle login or replacing unsaved input.
let polling = false;
async function updates() {
  const safe = () =>
    S.session &&
    S.state &&
    !document.hidden &&
    !modal.open &&
    !$('#main :focus') &&
    (!$('#search') || ['q', 'city'].every((k) => $('#search').elements[k].value === (S.criteria[k] || '')));
  if (!safe() || polling) return;
  polling = true;
  try {
    const change = await request('/api/revision');
    if (!safe() || change.revision === S.state.revision) return;
    const first = !S.state.counts.total && S.demo;
    await refresh();
    if (!safe()) return;
    if (
      first &&
      S.state.counts.total &&
      S.page === 'homes' &&
      !S.selected.size &&
      !Object.values(S.criteria).some(Boolean)
    ) {
      S.demo = false;
      S.focus = '';
      S.crs = '';
      S.number = 1;
    }
    await render();
  } catch {
  } finally {
    polling = false;
  }
}
addEventListener('focus', updates);
document.addEventListener('visibilitychange', updates);
setInterval(updates, 18000);
if (S.session) {
  init().catch(() => lock());
} else lock();
