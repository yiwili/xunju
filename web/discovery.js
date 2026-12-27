import {
  S,
  $,
  $$,
  handlers,
  forms,
  icon,
  btn,
  ib,
  grid,
  select,
  field,
  area,
  check,
  badge,
  esc,
  note,
  link,
  money,
  show,
  close,
  action,
  refresh,
  toast,
  sourceName,
  time,
  localOnly,
  kinds,
  formData,
} from './ui.js';

const ids = ['beike', 'lianjia', 'anjuke', '58', 'ziroom', 'xiaohongshu', 'douban', 'weibo', 'v2ex', 'feed'];
const dataFrom = (f) =>
  Object.fromEntries(
    ['q', 'city', 'district', 'minRent', 'maxRent', 'rooms', 'kind', 'minArea', 'maxArea']
      .filter((k) => f[k] !== undefined && f[k] !== '' && f[k] !== '不限')
      .map((k) => [k, f[k]])
  );
export function siteChecks(chosen) {
  const cfg = S.state.configs;
  return `<div class="site-choices">${S.state.sources
    .map((s) => {
      const ready = s.id === 'v2ex' || (s.id === 'feed' ? cfg.feed.enabled : cfg.search.enabled);
      return `<label title="${esc(s.description)}"><input type="checkbox" value="${esc(s.id)}" name="sites" ${chosen.includes(s.id) ? 'checked' : ''}><span>${esc(s.label)}<small>${s.id === 'feed' ? (ready ? '授权订阅' : '未配置') : s.id === 'v2ex' ? '公开订阅' : ready ? '聚合 + 原站' : '原站入口'}</small></span></label>`;
    })
    .join('')}</div>`;
}
const chosenSites = () => $$('input[name="sites"]:checked', $('#active')).map((x) => x.value);
function original(links) {
  return links.length
    ? `<h3>在原站继续查找</h3><div class="checks">${links.map((row) => link(row.url, row.label || sourceName(row.source), 'site-link')).join('')}</div>`
    : '';
}
function drawPreview(rows, reports = [], links = [], network = false) {
  const panel = $('#discovered');
  panel.innerHTML = `${reports.length ? `<div class="reports">${reports.map((row) => `<div>${badge(sourceName(row.source), row.status === 'ok' ? 'soft' : row.status === 'error' ? 'amber' : '')}<small>${esc(row.message)}${row.status === 'ok' ? ' · ' + row.count + ' 条' : ''}</small></div>`).join('')}</div>` : ''}
 ${
   rows.length
     ? `<div class="title"><h3>待导入 · ${rows.length} 条</h3>${btn('select-all', '全选 / 取消', '', 'linkbtn')}</div>
 <div class="candidates">${rows
   .map(
     (m, i) => `<div class="candidate">
 <label><input type="checkbox" name="review" value="${i}" checked><span><b>${esc(m.title || '待补充标题')}</b>
 <small>${esc([sourceName(m.source), m.city, m.district, m.kind !== '不限' ? m.kind : null, m.area ? m.area + '㎡' : '', m.rent ? money(m.rent) + ' 元/月' : '价格待核实', m.published ? time(m.published) : ''].filter(Boolean).join(' · '))}</small></span></label>
 <details><summary>核对原文和媒体 ${m.media?.length || 0}</summary><p class="copytext">${esc(m.description || '没有摘要')}</p>
 <div class="buttons">${link(m.url, '原帖')}${(m.media || []).map((x, n) => link(x.url, (x.kind === 'video' ? '视频 ' : '图片 ') + (n + 1))).join('')}</div></details></div>`
   )
   .join('')}</div>
 <div class="buttons">${btn('import-selection', '导入所选房源', 'check', 'primary')}</div>`
     : network
       ? note('没有可直接导入的匹配。可在原站搜索，再用网页扩展选取可见房源。')
       : ''
 }
 ${original(links)}`;
  handlers['select-all'] = () => {
    const boxes = $$('input[name="review"]', panel);
    const on = boxes.some((b) => !b.checked);
    boxes.forEach((b) => (b.checked = on));
  };
  handlers['import-selection'] = async () => {
    const items = $$('input[name="review"]:checked', panel).map((x) => rows[Number(x.value)]);
    if (!items.length) throw Error('请勾选需要导入的房源。');
    const result = await action('listing.import', { items });
    if (!result.count) throw Error('没有有效房源，请检查标题、租金或地址。');
    await S.openSpace(false);
    toast(`新增 ${result.added} 套，更新 ${result.count - result.added} 套，跳过 ${result.skipped} 条。`);
  };
  if (network) panel.scrollIntoView({ block: 'start' });
}
handlers.discover = async (_id, _el, _ev, provided) => {
  const f = dataFrom(provided || S.current());
  const cfg = S.state.configs;
  const chosen = S.sources.length ? S.sources : ids.filter((id) => id !== 'feed' || cfg.feed.enabled);
  show(
    '跨平台检索',
    `
 ${grid(field('city', '城市', f.city, '全国', 'maxlength="40"') + field('district', '区县', f.district, '不限') + field('q', '小区、商圈或关键词', f.q, '例如近地铁', 'maxlength="120"') + select('kind', '租赁方式', [['', '不限'], ...kinds], f.kind) + field('minRent', '最低月租 · 元', f.minRent, '不限', 'type="number" min="0"') + field('maxRent', '最高月租 · 元', f.maxRent, '不限', 'type="number" min="0"') + field('minArea', '最小面积 · ㎡', f.minArea, '不限', 'type="number" min="0" step="any"') + field('maxArea', '最大面积 · ㎡', f.maxArea, '不限', 'type="number" min="0" step="any"') + field('rooms', '户型 · 室', f.rooms, '不限', 'type="number" min="0" max="80"'))}
 <div class="title"><h3>选择检索来源</h3>${btn('sites-all', '全选 / 取消', '', 'linkbtn')}</div>
 ${siteChecks(chosen)}
 ${note('原站入口在浏览器中打开。V2EX 可直接读取公开订阅。启用聚合检索后，关键词和条件将交给搜索服务。选中结果后才会写入本机。')}
 <div class="buttons">${btn('links', '生成原站入口', 'external', 'outline')}${btn('clip-help', '网页导入', 'upload', 'plain')}${btn('go', '配置来源', 'set', 'plain', 'settings')}</div>
 <div id="discovered"></div>`,
    '联网检索',
    'discover',
    true
  );
  await handlers.links();
};
handlers['sites-all'] = () => {
  const boxes = $$('input[name="sites"]'),
    toggle = boxes.some((b) => !b.checked);
  boxes.forEach((b) => (b.checked = toggle));
};
async function search(v, online) {
  const sources = chosenSites();
  if (!sources.length) throw Error('请选择至少一个来源。');
  S.sources = sources;
  const panel = $('#discovered');
  panel.innerHTML = note(online ? '正在请求已启用来源…' : '正在准备原站入口…');
  const result = await action('discover', { ...dataFrom(v), sources, online });
  if (panel.isConnected) drawPreview(result.items, online ? result.reports : [], result.links, online);
}
handlers.links = () => search(formData($('#active')), false);
forms.discover = (v) => search(v, true);
handlers.paste = () =>
  show(
    '导入授权房源',
    area(
      'json',
      '粘贴 JSON 数组或包含 items 的对象',
      '',
      '例如 [{"title":"地铁附近一室","rent":2900,"city":"杭州"}]',
      'required'
    ) +
      note('一次最多 100 条。不会导入其他人的备注、收藏和进度。') +
      '<div id="discovered"></div>',
    '预览房源',
    'json',
    true
  );
forms.json = (v) => {
  let obj;
  try {
    obj = JSON.parse(v.json);
  } catch {
    throw Error('JSON 格式有误，请检查括号和引号。');
  }
  const rows = Array.isArray(obj) ? obj : obj?.items;
  if (
    !Array.isArray(rows) ||
    rows.length < 1 ||
    rows.length > 100 ||
    rows.some((x) => !x || typeof x.title !== 'string' || (x.media !== undefined && !Array.isArray(x.media)))
  )
    throw Error('请粘贴 1 到 100 条包含标题的房源。');
  drawPreview(rows.map((x) => ({ ...x, media: (x.media || []).filter((o) => typeof o?.url === 'string') })));
};
handlers['clip-help'] = () =>
  show(
    '从网页导入',
    `<ol class="steps"><li>打开 Chrome 或 Edge 扩展管理页，开启开发者模式，选择「加载已解压的扩展程序」，选中寻居目录中的 <code>browser</code> 文件夹。</li><li>在下方生成一小时有效的导入令牌。只在自己的浏览器扩展中粘贴。</li><li>登录需要查看的原站，打开列表或详情，点击扩展图标。先预览、核对并勾选房源，再导入本机。</li></ol>
 ${btn('clip', '生成临时导入令牌', 'lock', 'primary')} <div id="clip-result"></div>`
  );
