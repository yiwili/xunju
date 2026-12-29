import {
  S,
  $,
  btn,
  ib,
  icon,
  esc,
  badge,
  field,
  check,
  select,
  link,
  empty,
  note,
  section,
  heading,
  forms,
  handlers,
  action,
  show,
  close,
  toast,
  copy,
  time,
  remember,
} from './ui.js';
import { siteChecks } from './discovery.js';
const names = {
  search: ['聚合搜索 · Tavily', '按选中的房产与社交平台域名检索。启用后，搜索关键词会交给该服务。', 'world'],
  feed: ['授权房源订阅', '支持 JSON、RSS 和 Atom。仅从你设置的地址读取，筛选在本机进行。', 'list'],
  ai: ['AI 助理', '连接兼容 Chat Completions 的模型。可用自建回环地址，未连接时可使用本机规则与文案模板。', 'ai'],
  amap: ['高德地图', '使用 Web 服务密钥检索地点、转换坐标和查询路线。点击联网查询时才会使用服务额度。', 'map'],
  route: ['自建 OSRM', '可选的驾车路网服务。起终点都使用 WGS84 时优先使用，其他方式仍使用高德。', 'route'],
  notify: ['机器人中心通知', '向机器人中心中预先绑定的会话发送新房和降价提醒。只连接在本机运行的服务。', 'bell'],
};
function configured(name) {
  const s = S.state.configs[name];
  if ('enabled' in s) return !!s.enabled && (name !== 'notify' || s.hasKey);
  return !!s.hasKey || (name === 'ai' && !!s.revision && s.url.startsWith('http://127.0.0.1'));
}
function setting(name) {
  const [title, desc, ic] = names[name],
    s = S.state.configs[name],
    active = configured(name);
  return `<div class="setting"><div class="area-icon">${icon(ic, 21)}</div><div class="grow"><div class="buttons"><h3>${title}</h3>${badge(active ? '已配置' : name === 'ai' ? '本机模式' : '未启用', active ? 'soft' : '')}</div>
 <p>${desc}</p><div class="buttons">${btn('config', s.revision ? '编辑配置' : '设置', 'set', 'outline', name)}
 ${name === 'ai' ? btn('ai-test', '测试模型', '', 'plain') : ''}${s.revision ? btn('clear-config', '清除配置', '', 'danger', name) : ''}</div></div></div>`;
}
export function configPage() {
  return (
    heading('服务设置', '配置仅在本机生效。密钥默认随应用退出失效，可选择由 Windows 当前用户加密保存。') +
    `<div class="service-grid">${Object.keys(names).map(setting).join('')}</div>` +
    section(
      '关于寻居',
      `<div class="item-row"><div><strong>寻居 v${esc(S.state.version)} · Go / SQLite</strong><small>真实房源 ${S.state.counts.total} 套 · 已定位 ${S.state.counts.located} 套 · 收藏 ${S.state.counts.favorites} 套</small></div>${btn('clip-help', '连接导入扩展', 'world', 'outline')}</div>` +
        note(
          '按 Ctrl+C 退出本机服务。备份前先关闭程序，完整保留 data 目录，包括媒体和数据库。示例照片的来源见安装目录 CREDITS.md。'
        )
    )
  );
}
handlers.config = (name) => {
  const s = S.state.configs[name],
    fixed = ['amap', 'notify'].includes(name);
  show(
    names[name][0],
    `<div class="form-stack">
 ${note(names[name][1])}
 ${name === 'feed' ? field('label', '显示名称', s.label, '授权房源', 'required maxlength="32"') : ''}
 ${fixed ? '' : field('url', name === 'ai' ? '完整聊天接口地址' : name === 'route' ? '路网服务根地址' : '完整接口地址', s.url, 'https://…', 'type="url" required maxlength="400"')}
 ${name === 'ai' ? field('model', '模型名称', s.model, '例如 qwen-plus', 'required maxlength="128"') : ''}
 ${field('key', name === 'notify' ? '机器人中心项目令牌' : name === 'amap' ? '高德 Web 服务 Key' : name === 'feed' || name === 'route' ? 'Bearer 令牌 · 可选' : 'API Key', '', s.hasKey ? '留空保留原密钥，更换地址需重新输入' : name === 'notify' ? '在机器人中心接口中心生成 sjp_ 开头的令牌' : '在本机输入', 'type="password" autocomplete="new-password" maxlength="2048"')}
 ${s.hasKey && ['feed', 'route', 'ai', 'search'].includes(name) ? check('forget', '移除已保存的密钥') : ''}
 ${remember(s.remember)}
 ${'enabled' in s ? check('enabled', '启用该服务', s.revision ? s.enabled : true) : ''}
 ${name === 'notify' ? note('保存新配置后，旧订阅不会自动切换目标。请重新创建需要通知的订阅。', 'warm') : ''}
 </div>`,
    '保存配置',
    'config'
  );
  forms.config = async (v) => {
    await action('config.save', { ...v, name });
    close();
    await S.reload();
    toast('已保存本机配置');
  };
};
handlers['clear-config'] = async (name) => {
  if (!confirm('清除「' + names[name][0] + '」的地址和凭据？')) return;
  await action('config.save', { name, clear: true });
  await S.reload();
  toast('已清除');
};
handlers['ai-test'] = async () => {
  const out = await action('ai.test');
  show(
    '模型测试',
    badge(out.mode === 'model' ? '模型连通' : '本机规则', out.mode === 'model' ? 'soft' : 'amber') +
      note(out.text) +
      (out.reason ? note(out.reason, 'warm') : '')
  );
};
function tokenBox(result, title) {
  return `<div class="token"><b>${esc(title)}</b><input type="password" id="token-value" readonly aria-label="临时连接码" value="${esc(result.code)}"><div class="buttons">${btn('copy-token', '复制', 'copy', 'primary')}${btn('reveal-token', '显示 / 隐藏', '', 'plain')}<small>有效至 ${time(result.expires)}</small></div></div>`;
}
handlers['copy-token'] = async () => copy($('#token-value').value);
handlers['reveal-token'] = () => {
  const t = $('#token-value');
  t.type = t.type === 'password' ? 'text' : 'password';
};
handlers.pair = async () => {
  const result = await action('integration.code');
  show(
    '配对机器人中心',
    tokenBox(result, '一次性连接码') +
      note('复制到机器人中心的「接口中心 → 连接寻居」。有效期 5 分钟，仅用于只读查询。重新配对成功会撤销旧连接。')
  );
  await S.reload();
};
handlers.clip = async () => {
  const result = await action('integration.clip'),
    box = tokenBox(result, '一小时内有效的导入令牌');
  if ($('#clip-result')) $('#clip-result').innerHTML = box;
  else show('授权浏览器扩展', box + note('仅允许导入。请粘贴到自己的寻居扩展中，勿发到聊天。'));
  await S.reload();
};
handlers.revoke = async (kind) => {
  if (!confirm(kind === 'clip' ? '立即撤销网页导入权限？' : '断开机器人中心的只读查询授权和未使用的连接码？')) return;
  await action(kind === 'clip' ? 'integration.clipRevoke' : 'integration.revoke');
  await S.reload();
  toast('已撤销');
};
const status = {
  queued: '排队中',
  sending: '提交中',
  sent: '网关已确认',
  unknown: '结果未知',
  cancelled: '已取消',
  denied: '未受理',
  expired: '已过期',
};
function receipts(rows) {
  return rows.length
    ? rows
        .map(
          (r) =>
            `<div class="item-row"><div><b>${esc(r.title)}</b><small>${time(r.at)} ${esc(r.message)}</small></div><div class="buttons">${badge(status[r.status] || '待核对', r.status === 'sent' ? 'soft' : 'amber')}${r.id ? btn('receipt', '核对状态', '', 'outline', r.event) : ''}</div></div>`
        )
        .join('')
    : empty('bell', '暂无投递记录', '开启订阅提醒，或发送一条测试通知。');
}
handlers.receipt = async (id) => {
  await action('integration.receipt', { id });
  await S.reload();
  toast('已读取机器人中心回执');
};
handlers.notify = async () => {
  if (!confirm('此次会向机器人中心项目令牌绑定的真实会话发送一条测试提醒。请核对目标后确认。')) return;
  try {
    const result = await action('integration.notifyTest', { confirmed: true });
    toast(status[result.status] || '待核对');
  } finally {
    await S.reload();
  }
};
export function integrationPage() {
  const b = S.state.integration;
  const pair = section(
    '微信与 QQ 查房',
    `<ol class="steps"><li>启动机器人中心，在「接入对比」选择微信或 QQ，连接并绑定自己的会话。</li><li>在这里生成连接码。到机器人中心的「接口中心」选择「连接寻居」，粘贴连接码。</li><li>在会话权限里允许接口查询。群聊和 AI 自动调用还需要单独开启。</li></ol>
 <div class="commands"><code>/找房 西湖区 4000以内</code><code>/通勤 30分钟</code><code>/收藏 两室</code></div>
 <div class="buttons">${btn('pair', b.paired ? '重新生成连接码' : '生成连接码', 'lock', 'primary')}${b.paired || b.pairUntil > Date.now() ? btn('revoke', '撤销授权', '', 'danger', 'peer') : ''}</div>
 ${note('只返回本机真实房源摘要。聊天不能发布、修改或读取笔记与详细坐标。')}`,
    badge(b.paired ? '已配对' : '待连接', b.paired ? 'soft' : '')
  );
  const relay = section(
    '新房与降价提醒',
    `<ol class="steps"><li>在机器人中心「接口中心」创建通知项目，并选择已绑定的会话。</li><li>复制通知令牌，点击下方「配置通知」。</li><li>找房页保存筛选条件时，勾选向机器人中心发送提醒。每次刷新只发一条摘要。</li></ol><div class="buttons">${btn('config', '配置通知', 'bell', 'outline', 'notify')}${configured('notify') ? btn('notify', '发送测试提醒', 'send', 'soft') : ''}</div>
 ${note('收到入队响应只代表机器人中心受理。网关确认后，请在手机上核对消息。')}`,
    badge(configured('notify') ? '已配置' : '未启用', configured('notify') ? 'soft' : '')
  );
  return (
    heading(
      '外部接入',
      '将查房与定向提醒分开授权，可以只启用其中一项。',
      link(S.state.configs.notify.url + '/#api', '打开机器人中心接口中心', 'btn outline')
    ) +
    (S.state.configs.notify.legacy ? note('原通知地址或版本已变更，之前的令牌已停用。请用机器人中心创建的新令牌重新配置通知和订阅。', 'warm') : '') +
    `<div class="two-cols">${pair}${relay}</div>` +
    section(
      '网页导入',
      `<div class="item-row"><div><b>Chrome / Edge 扩展</b><small>${b.clipUntil > Date.now() ? '令牌有效至 ' + time(b.clipUntil) : '授权仅用于保存你在网页上选择的房源'}</small></div><div class="buttons">${btn('clip-help', '安装与授权', 'world', 'outline')}${b.clipUntil > Date.now() ? btn('revoke', '撤销令牌', '', 'danger', 'clip') : ''}</div></div>`
    ) +
    section('最近通知', receipts(b.receipts), btn('reload', '刷新', 'refresh', 'plain'))
  );
}
handlers['save-watch'] = () => {
  const f = S.current();
  const chosen = (f.sources?.length ? f.sources : S.sources).filter((id) =>
    S.state.sources.some((s) => s.id === id)
  );
  const title = [f.city, f.district, f.q, f.kind, f.maxRent ? f.maxRent + '元以内' : '']
    .filter(Boolean)
    .join(' · ')
    .slice(0, 45);
  show(
    '保存找房条件',
    `<div class="form-stack">
 ${field('name', '名称', title || '我的找房条件', '', 'required maxlength="48"')}
 ${note('只针对自己的房源。保存时记录当前匹配，后续刷新按新增和降价计算。')}
 ${siteChecks(chosen)}
 ${check('online', '刷新时联网检索并保存所选来源的结果')}
 ${check('active', '服务运行期间自动刷新')}
 ${select(
   'interval',
   '自动刷新间隔',
   [
     [30, '30 分钟'],
     [60, '1 小时'],
     [180, '3 小时'],
     [720, '12 小时'],
     [1440, '每天'],
   ],
   60
 )}
 ${check('notify', '通过机器人中心发送新房与降价提醒', false, 'on', configured('notify') ? '' : 'disabled')}
 ${configured('notify') ? '' : note('如需消息提醒，请先在外部接入页配置机器人中心通知。')}
 ${note('只提供原站入口的平台无法自动刷新。启用第三方检索后可能产生服务费用。', 'warm')}
 </div>`,
    '保存条件',
    'watch',
    true
  );
  forms.watch = async (v, form) => {
    const sources = new FormData(form).getAll('sites');
    const filters = { ...f, sources, favorite: S.page === 'saved' };
    await action('watch.save', { ...v, interval: Number(v.interval), filters });
    close();
    await S.reload();
    toast('已保存，可在订阅页查看');
  };
};
export function watchPage() {
  const rows = S.state.watches;
  const header = heading(
    '找房订阅',
    '本机服务运行期间按间隔检查，停机期间不会刷新。',
    btn('go', '去找房', 'search', 'primary', 'homes')
  );
  return (
    header +
    section(
      '已保存条件',
      rows.length
        ? rows
            .map(
              (
                w
              ) => `<div class="item-row watch"><div class="grow"><div class="buttons"><h3>${esc(w.name)}</h3>${badge(w.active ? '自动刷新' : '手动刷新', w.active ? 'soft' : '')}${w.notify ? badge('会话提醒', 'soft') : ''}</div>
 <small>${esc(w.online ? '联网 · ' + w.filters.sources.join(' / ') : '仅本机')} · ${w.interval} 分钟 · ${w.active ? '下次 ' + time(w.next) : '上次 ' + time(w.last)}</small><p>${esc(w.message)}</p></div>
 <div class="buttons">${btn('apply-watch', '查看结果', '', 'soft', w.id)}${btn('run-watch', '刷新', 'refresh', 'outline', w.id)}${btn('toggle-watch', w.active ? '暂停' : '开启自动', '', 'plain', w.id)}${ib('del-watch', '移除条件', 'trash', w.id)}</div></div>`
            )
            .join('')
        : empty('bell', '还没有订阅', '在找房页设置预算或通勤要求，然后点击「保存条件」。')
    ) +
    section('通知状态', receipts(S.state.integration.receipts), btn('go', '外部接入', 'chat', 'plain', 'integration'))
  );
}
const watch = (id) => S.state.watches.find((x) => x.id === id);
handlers['apply-watch'] = (id) => {
  const f = watch(id).filters;
  return S.openSpace(false, f, f.favorite ? 'saved' : 'homes');
};
handlers['run-watch'] = async (id) => {
  const w = watch(id);
  if ((w.online || w.notify) && !confirm('刷新将按订阅设置联网保存房源或发送提醒，是否继续？')) return;
  await action('watch.run', { id });
  await S.reload();
  toast('已刷新订阅');
};
handlers['toggle-watch'] = async (id) => {
  await action('watch.toggle', { id, active: !watch(id).active });
  await S.reload();
};
handlers['del-watch'] = async (id) => {
  if (!confirm('移除这组条件并停止刷新？房源将保留。')) return;
  await action('watch.remove', { id });
  await S.reload();
};
