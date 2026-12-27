import {
  S,
  $,
  $$,
  icon,
  btn,
  ib,
  esc,
  badge,
  area,
  field,
  select,
  check,
  note,
  grid,
  link,
  kinds,
  stages,
  modes,
  money,
  time,
  forms,
  handlers,
  show,
  close,
  modal,
  action,
  toast,
  run,
  refresh,
  aiNote,
  localOnly,
  sourceName,
} from './ui.js';
import { cover, mountMedia, gallery, openMedia, editMedia, uploadBox } from './media.js';
import { trip, setupPicker, amap, direction } from './location.js';
export { mountMedia };

const size = (m) =>
  [
    m.kind !== '不限' ? m.kind : null,
    m.layout || (m.rooms ? m.rooms + ' 室' : ''),
    m.area ? m.area + ' ㎡' : '',
  ].filter(Boolean);
const description = (m) => [m.city, m.district, m.address].filter(Boolean).join(' · ');
const travel = (m) =>
  m.trip ? (m.trip.estimated ? '约 ' : '') + m.trip.minutes + ' 分钟' : m.point ? '路线待查' : '位置待补';
const price = (m) =>
  m.rent ? `<b><span>¥</span>${money(m.rent)}</b><small> / 月</small>` : '<strong>租金待核实</strong>';
const tagList = (m, max = 18) =>
  (m.tags || [])
    .slice(0, max)
    .map((s, i) => badge(s, i ? '' : 'soft'))
    .join('');
const fav = (m) =>
  ib('star', m.favorite ? '取消收藏' : '收藏', 'heart', m.id, 'heart ' + (m.favorite ? 'loved' : ''));
const planLabel = (m) =>
  m.trip
    ? m.trip.provider + ' · ' + m.trip.label + ' ' + m.trip.minutes + ' 分钟 · ' + m.trip.distance + ' km'
    : m.point
      ? '请核对坐标系与通勤地点'
      : '暂无坐标';
export function listingCard(m) {
  const key = esc(m.id);
  return `<article class="card" data-key="${key}">
 <button type="button" class="image-link" data-a="detail" data-id="${key}" aria-label="查看${esc(m.title)}">${cover(m)}</button>
 <div class="card-data">
 <div class="card-top"><button class="card-title" data-a="detail" data-id="${key}" title="${esc(m.title)}">${esc(m.title)}</button>${fav(m)}</div>
 <div class="spec">${size(m).map(esc).join('<i></i>') || '户型待核实'}${m.stage !== '待看' ? badge(m.stage, 'amber') : ''}</div>
 <div class="location">${m.point ? `<button class="plain-text" data-a="focus" data-id="${key}">${icon('pin', 14)}<span>${esc([m.district, m.address].filter(Boolean).join(' · ') || m.city || '查看位置')}</span></button>` : esc(description(m) || '位置待核实')}
 <span class="trip-mini" title="${esc(planLabel(m))}">${icon('clock', 14)}${esc(travel(m))}</span></div>
 <div class="chips">${tagList(m, 3)}${m.demo ? '' : badge(sourceName(m.source), 'source')}</div>
 <div class="card-bot"><span class="price">${price(m)}</span>${btn('choose', S.selected.has(m.id) ? '已选' : '对比', 'compare', 'compare-choice ' + (S.selected.has(m.id) ? 'chosen' : ''), m.id, 'aria-pressed="' + S.selected.has(m.id) + '"')}</div>
 </div></article>`;
}
handlers.star = async (id, el) => {
  const next = !el.classList.contains('loved');
  await action('listing.mark', { id, favorite: next });
  await S.reload();
  if (modal.open && el.isConnected) {
    el.classList.toggle('loved', next);
    el.title = next ? '取消收藏' : '收藏';
    el.setAttribute('aria-label', el.title);
  }
  toast(next ? '已加入收藏' : '已移出收藏');
};
handlers.detail = (id) => openDetail(id);
export async function openDetail(id) {
  const m = await action('listing.get', { id });
  const p = m.point,
    t = m.demo ? S.state.demoTrip : S.state.trip,
    history = m.history || [];
  const links = (m.related || []).map((url, i) => link(url, '相关帖子 ' + (i + 1))).join('');
  show(
    '房源详情',
    `
 <div class="detail-layout"><div class="detail-body">${gallery(m)}
 <div class="detail-heading"><h2>${esc(m.title)}</h2>${fav(m)}</div>
 <div class="detail-meta">${m.reference ? badge(m.reference) : ''}${badge(sourceName(m.source), m.demo ? 'amber' : 'soft')}<span>${esc(m.published ? '发布于 ' + time(m.published) : '更新于 ' + time(m.updated))}</span>${link(m.url, '原帖')}${links}</div>
 <div class="price">${price(m)}</div>
 <div class="spec">${size(m).map(esc).join('<i></i>')}</div><div class="chips">${tagList(m)}</div>
 <p class="copytext">${esc(m.description || '暂无房源描述')}</p>
 ${m.possible?.length ? `<section class="similar"><h3>可能是同一套房</h3><p>租金、面积和位置描述或标题一致。请核对不同来源的原帖。</p>${m.possible.map((r) => `<div class="buttons">${btn('detail', sourceName(r.source) + ' · ' + r.title.slice(0, 26), 'home', 'linkbtn', r.id)}${link(r.url, '原帖')}</div>`).join('')}</section>` : ''}
 ${history.length > 1 ? `<details><summary>月租变化 · ${history.length} 次</summary>${history.map((x) => `<p>${time(x.at)}　¥${money(x.price)}</p>`).join('')}</details>` : ''}
 </div>
 <aside class="follow">
 <section><h3>位置与通勤</h3><div class="detail-meta">${esc(description(m) || '位置待补充')}</div>
 <p>${esc(t.name ? '到 ' + t.name : '未设置目的地')}</p>
 <div class="plan-label">${esc(planLabel(m))}</div>
 <div class="buttons">${p ? link(amap(p), '高德定位') + direction(p, t) : ''}</div>
 <div class="buttons">${!m.demo && p && t.point ? btn('plan', '查路网时间', 'route', 'soft', id) : ''}${btn('commute', '通勤设置', '', 'outline')}</div>
 <div id="road-info"></div>
 </section>
 <section><h3>看房进度</h3>${select('stage', '状态', stages, m.stage)}${area('notes', '私人笔记', m.notes, '费用明细、约看时间或待确认事项', 'maxlength="1200"')}${field('followAt', '下次跟进', m.followAt ? localDate(m.followAt) : '', '', 'type="datetime-local"')}</section>
 <div class="buttons">${m.demo ? '' : btn('edit', '编辑', 'post', 'outline', id) + btn('remove', '删除', 'trash', 'danger', id)}</div></aside></div>`,
    '保存进度',
    'follow',
    'detail-dialog'
  );
  openMedia(m);
  forms.follow = async (v) => {
    await action('listing.mark', { ...v, id, followAt: v.followAt ? new Date(v.followAt).getTime() : 0 });
    close();
    await run();
    toast('已保存看房进度');
  };
}
function localDate(ts) {
  const t = new Date(ts);
  return new Date(t.getTime() - t.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
}
handlers.remove = async (id) => {
  if (!confirm('确定删除此房源及它的跟进记录？原帖和已上传媒体文件会保留。')) return;
  await action('listing.remove', { id, confirmed: true });
  S.selected.delete(id);
  close();
  await S.reload();
  toast('已删除房源');
};
function pointFields(p = {}, city = '') {
  return `<section class="point-fields full">
 <div class="title"><h3>位置</h3>${btn('pick', '地图选点', 'map', 'soft')}</div>
 <div class="place-query"><input name="placeQ" value="${esc(p.name)}" placeholder="输入公司、地铁站或地标" aria-label="地点检索">${btn('places', '搜索地点', 'search', 'outline')}</div>
 ${check('amap', '同时在高德检索', false, 'on', !S.state.configs.amap.hasKey ? 'disabled' : '')}
 ${S.state.configs.amap.hasKey ? '' : '<span class="hint"> 配置高德密钥后可用。当前搜索本机地标与房源。</span>'}
 <div id="place-list" class="place-list"></div><div id="point-map"></div>
 ${grid(
   field('lng', '经度', p.lng, '120.163700', 'type="number" min="-180" max="180" step="any"') +
     field('lat', '纬度', p.lat, '30.273500', 'type="number" min="-90" max="90" step="any"') +
     select(
       'crs',
       '坐标系',
       [
         ['wgs84', 'WGS84 · GPS'],
         ['gcj02', 'GCJ-02 · 高德'],
       ],
       p.crs
     ) +
     field('cityCode', '城市区号', p.cityCode, '如 0571', 'inputmode="numeric" pattern="[0-9]{3,6}"')
 )}
 <p class="hint">离线估算需要相同坐标系。公交路线需要两端区号。地图点位仅代表你填入的位置。</p></section>`;
}
const value = (name) => $('#active').elements.namedItem(name);
function readPoint(v) {
  return v.lng !== '' || v.lat !== ''
    ? { name: v.placeQ, city: v.city, lat: v.lat, lng: v.lng, cityCode: v.cityCode, crs: v.crs }
    : undefined;
}
function setPoint(p) {
  for (const key of ['lat', 'lng', 'cityCode', 'crs']) if (p[key] !== undefined) value(key).value = p[key];
  if (p.name) {
    value('placeQ').value = p.name;
    if (value('name') && !value('name').value) value('name').value = p.name;
  }
  if (p.city) value('city').value = p.city;
}
handlers.places = async () => {
  const f = $('#active');
  const result = await action('geo.search', {
    q: value('placeQ').value,
    city: value('city').value,
    online: value('amap').checked,
  });
  if (!f.isConnected) return;
  $('#place-list').innerHTML = result.items.length
    ? result.items
        .map((x, i) => btn('use-point', [x.name, x.city, x.origin].filter(Boolean).join(' · '), 'pin', 'plain', i))
        .join('')
    : note('没有匹配的地点。可以直接输入经纬度，或使用高德地点搜索。');
  handlers['use-point'] = (id) => {
    setPoint(result.items[id].point);
    $('#place-list').replaceChildren();
    $('#point-map').replaceChildren();
  };
};
handlers.pick = () => {
  const el = $('#point-map');
  if (el.childElementCount) {
    el.replaceChildren();
    return;
  }
  const p = readPoint(Object.fromEntries(new FormData($('#active'))));
  const initial = p && p.lat !== '' && p.lng !== '' ? p : { crs: value('crs').value };
  setupPicker(el, initial, (p) => setPoint(p));
  el.scrollIntoView({ block: 'nearest' });
};
handlers.new = () =>
  show(
    '添加房源',
    `<div class="add-choices">
 ${btn('manual', '手动填写', 'post', 'outline')}
 ${btn('extract', '从原帖提取', 'ai', 'outline')}
 ${btn('paste', '粘贴 JSON 导入', 'copy', 'outline')}
 ${btn('clip-help', '使用网页扩展', 'world', 'outline')}
 </div>`
  );
handlers.manual = () => editRoom({});
handlers.edit = async (id) => editRoom(await action('listing.get', { id }));
function editRoom(m) {
  const numeric = (n, name, max) =>
    field(n, name, m[n], '待核实', `type="number" min="0" max="${max}" step="${n === 'rooms' ? 1 : 'any'}"`);
  show(
    m.id ? '编辑房源' : '录入房源',
    `<div class="form-stack">
 ${field('title', '标题', m.title, '小区、户型与主要特点', 'required maxlength="140"')}
 ${grid(field('city', '城市', m.city ?? S.criteria.city, '例如杭州', 'maxlength="40"') + field('district', '区县', m.district, '例如西湖区', 'maxlength="52"') + field('address', '位置描述', m.address, '小区、商圈或站点') + select('kind', '租赁方式', ['不限', ...kinds], m.kind) + numeric('rent', '月租 · 元', 1000000) + numeric('area', '面积 · ㎡', 10000) + numeric('rooms', '室数', 80) + field('layout', '户型', m.layout, '2室1厅'))}
 ${field('tags', '标签', (m.tags || []).join(' '), '用空格隔开，例如 近地铁 可短租')}
 ${field('url', '原帖地址', m.url, 'https://…', 'type="url" maxlength="2048"')}
 ${area('related', '同一套房的其他链接', (m.related || []).join('\n'), '每行一个公开链接，最多 8 个')}
 ${area('description', '房源描述', m.description, '补充价格条件、设施或租期', 'maxlength="4000"')}
 ${uploadBox()}${pointFields(m.point)}</div>`,
    '保存房源',
    'room',
    true
  );
  const media = editMedia(m.media);
  forms.room = async (v) => {
    if ($('#media-link').value) throw Error('请先添加媒体链接，或将它清空。');
    if ((v.lng === '') !== (v.lat === '')) throw Error('经度与纬度需要同时填写');
    const listing = {
      ...v,
      source: m.source || 'manual',
      sourceId: m.sourceId,
      published: m.published,
      id: m.id,
      revision: m.revision,
      point: readPoint(v),
      media: media(),
      related: v.related.split(/\s+/).filter(Boolean),
    };
    const result = await action('listing.save', { listing });
    S.focus = result.id;
    await S.openSpace(false);
    toast(m.id ? '房源已更新' : '房源已保存到本机');
  };
}
handlers.extract = () => {
  show(
    '从原帖提取房源',
    area(
      'text',
      '粘贴你有权使用的原帖内容',
      '',
      '例如杭州西湖区整租，月租 3850 元，1室1厅，49㎡，近地铁。',
      'required maxlength="10000"'
    ) +
      localOnly() +
      '<div id="extraction"></div>',
    '提取并预览',
    'extract'
  );
};
forms.extract = async (v) => {
  const data = await action('ai.extract', v),
    m = data.listing;
  $('#extraction').innerHTML =
    aiNote(data) +
    `<div class="review-row"><strong>${esc(m.title || '待补充标题')}</strong><p>${esc([description(m), ...size(m), m.rent ? m.rent + ' 元/月' : '待核实'].filter(Boolean).join(' · '))}</p>${btn('review-room', '编辑后保存', 'post', 'soft')}</div>`;
  handlers['review-room'] = () => editRoom(m);
};
handlers.commute = () => {
  const dest = S.state.destinations || [],
    t = S.state.trip;
  const details = dest
    .map(
      (x) =>
        `<div class="item-row"><div><b>${esc(x.name)}</b> ${t.id === x.id ? badge('使用中', 'soft') : ''}<small>${esc([x.point.city, x.point.name, x.point.crs.toUpperCase()].filter(Boolean).join(' · '))}</small></div><div class="buttons">${t.id !== x.id ? btn('use-dest', '设为终点', '', 'outline', x.id) : ''}${ib('edit-dest', '编辑地点', 'post', x.id)}${ib('delete-dest', '移除地点', 'trash', x.id)}</div></div>`
    )
    .join('');
  show(
    '通勤设置',
    select('mode', '出行方式', modes, t.mode) +
      note(
        '本机估算使用直线距离、绕行系数、平均速度和固定等待时间，不含实时路况。联网规划才会向所选服务提交起终点。'
      ) +
      (S.demo ? note('示例统一使用武林广场作为目的地，新增的地点只用于自己的房源。', 'warm') : '') +
      `<div class="title"><h3>我的通勤地点</h3>${btn('add-dest', '添加地点', 'plus', 'soft')}</div>${details || '<p class="hint">添加一个地点后即可比较通勤时间和附近房源。</p>'}` +
      (!S.demo && t.point && S.result.items.some((m) => m.point)
        ? btn('batch-plan', '联网规划本页前 12 套', 'route', 'outline')
        : '') +
      '<div id="road-info"></div>',
    '保存出行方式',
    'mode'
  );
};
forms.mode = async (v) => {
  await action('geo.select', v);
  S.crs = '';
  close();
  await S.reload();
  toast('已更新通勤方式');
};
handlers['use-dest'] = async (id) => {
  await action('geo.select', { id, mode: value('mode').value });
  S.crs = '';
  close();
  await S.reload();
};
handlers['delete-dest'] = async (id) => {
  if (!confirm('移除此通勤地点？')) return;
  await action('geo.remove', { id });
  await S.reload();
  handlers.commute();
};
function destination(row = {}) {
  show(
    row.id ? '编辑通勤地点' : '添加通勤地点',
    grid(
      field('name', '地点名称', row.name, '例如公司', 'maxlength="48" required') +
        field('city', '检索城市', row.point?.city || S.criteria.city, '可留空')
    ) +
      pointFields(row.point) +
      select('mode', '出行方式', modes, S.state.trip.mode),
    '保存并设为终点',
    'dest',
    true
  );
  forms.dest = async (v) => {
    const p = readPoint(v);
    if (!p || p.lng === '' || p.lat === '') throw Error('请搜索地点、地图选点或填写经纬度。');
    await action('geo.save', { id: row.id, point: p, name: v.name, mode: v.mode });
    S.crs = '';
    close();
    await S.reload();
    toast('通勤目的地已保存');
  };
}
handlers['add-dest'] = () => destination();
handlers['edit-dest'] = (id) => destination(S.state.destinations.find((x) => x.id === id));
async function plan(ids) {
  if (!confirm('将所选房源和目的地坐标提交到已配置的地图服务，可能使用服务额度。继续规划？')) return;
  const result = await action('geo.plan', { ids, online: true });
  await run();
  const el = $('#road-info');
  if (el)
    el.innerHTML = result.reports
      .map((r, i) =>
        note(i + 1 + ' · ' + (r.message || planLabel(r)) + (r.cached ? '（缓存）' : ''), r.message ? 'warm' : 'ok')
      )
      .join('');
  if (ids.length === 1 && $('.plan-label') && result.reports[0].trip)
    $('.plan-label').textContent = planLabel(result.reports[0]);
}
handlers.plan = (id) => plan([id]);
handlers['batch-plan'] = async () => {
  if (value('mode').value !== S.state.trip.mode) throw Error('请先保存变更的出行方式。');
  await plan(
    S.result.items
      .filter((m) => m.point && !m.demo)
      .slice(0, 12)
      .map((m) => m.id)
  );
};
handlers.compare = async () => {
  const ids = [...S.selected];
  const rows = await Promise.all(ids.map((id) => action('listing.get', { id })));
  const columns = [
    ['房源', (m) => `${cover(m, true)}<b>${esc(m.title)}</b>`],
    ['月租', (m) => price(m)],
    ['户型', (m) => esc(size(m).join(' · '))],
    ['位置', (m) => esc(description(m))],
    ['通勤', (m) => esc(planLabel(m))],
    ['标签', (m) => tagList(m)],
    ['来源', (m) => link(m.url, sourceName(m.source)) || esc(sourceName(m.source))],
  ];
  show(
    '房源对比',
    `<div class="table-wrap"><table class="comparison">${columns.map(([label, get]) => `<tr><th>${label}</th>${rows.map((m) => `<td>${get(m)}</td>`).join('')}</tr>`).join('')}</table></div><div class="buttons">${btn('analyze', '分析优劣与待核实事项', 'ai', 'primary')}${localOnly()}</div><div id="analysis"></div>`,
    '',
    '',
    true
  );
  mountMedia(modal);
  handlers.analyze = async () => {
    const out = await action('ai.compare', { ids, localOnly: value('localOnly').checked });
    $('#analysis').innerHTML =
      aiNote(out) +
      `<p class="copytext">${esc(out.text)}</p><ul>${(out.checks || []).map((x) => `<li>${esc(x)}</li>`).join('')}</ul>`;
    $('#analysis').scrollIntoView({ block: 'nearest' });
  };
};
