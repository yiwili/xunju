import {
  S,
  $,
  $$,
  btn,
  ib,
  icon,
  esc,
  badge,
  field,
  check,
  grid,
  select,
  area,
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
  refresh,
  time,
  remember,
  aiNote,
  localOnly,
} from './ui.js';
import { uploadBox, editMedia, gallery, openMedia } from './media.js';

const via = { mastodon: 'Mastodon', wordpress: 'WordPress', webhook: '授权发布接口' };
const manual = { xiaohongshu: '小红书', douban: '豆瓣小组', weibo: '微博', qqzone: 'QQ 空间', v2ex: 'V2EX' };
const resultNames = {
  sending: '提交中',
  sent: '平台已确认',
  failed: '提交失败',
  unknown: '结果未知',
  denied: '未授权',
  manual: '待手动发布',
};
const publications = () => S.state.publication;
const draft = (id) => publications().drafts.find((row) => row.id === id);
function drafts() {
  const rows = publications().drafts;
  return rows.length
    ? rows
        .map(
          (
            d
          ) => `<div class="item-row draft"><div class="grow"><h3>${esc(d.title)}</h3><p>${esc(d.text.slice(0, 100))}</p><small>第 ${d.revision} 版 · ${time(d.updated)} · ${d.media.length} 件媒体</small></div>
 <div class="buttons">${btn('preview', '预览发布', 'send', 'primary', d.id)}${ib('draft', '编辑草稿', 'post', d.id)}${ib('del-draft', '删除草稿', 'trash', d.id)}</div></div>`
        )
        .join('')
    : empty(
        'post',
        '还没有草稿',
        '起草求租或转租信息，确认内容后再选择发布渠道。',
        btn('draft', '写一篇', 'plus', 'outline') + btn('ai-draft', 'AI 起草', 'ai', 'soft')
      );
}
function channels() {
  const rows = publications().channels;
  return (
    (rows.length
      ? rows
          .map(
            (
              x
            ) => `<div class="item-row"><div><b>${esc(x.label)}</b><small>${esc(via[x.provider])} · ${x.hasKey ? '已配置' : '需要凭据'}</small></div>
 <div class="buttons">${ib('channel', '编辑渠道', 'set', x.id)}${ib('disconnect', '断开渠道', 'trash', x.id)}</div></div>`
          )
          .join('')
      : '<p>连接 Mastodon、WordPress 或自建发布接口后，可一次提交到多个授权渠道。</p>') +
    `<div class="handoff-list"><h3>在原站发布</h3><div class="checks">${Object.values(manual)
      .map((x) => badge(x))
      .join('')}</div><p>预览中可复制文案，再到原站确认发布和添加图片或视频。</p></div>`
  );
}
function deliveries(rows) {
  return rows.length
    ? rows
        .map(
          (
            x
          ) => `<div class="item-row"><div><b>${esc(x.title)} · ${esc(x.label)}</b><small>第 ${x.revision} 版 · ${time(x.created)}　${esc(x.message)}</small></div>
 <div class="buttons">${badge(resultNames[x.status] || '请核对', x.status === 'sent' ? 'soft' : x.status === 'manual' ? '' : 'amber')}${link(x.url, x.status === 'manual' ? '打开原站' : '查看结果')}</div></div>`
        )
        .join('')
    : empty('send', '暂无发布记录', '平台回执与手动入口会分别记录。');
}
export function publishPage() {
  const p = publications();
  return (
    heading(
      '发帖工作台',
      '先保存草稿，核对发布范围、文字和媒体后再提交。',
      btn('ai-draft', 'AI 起草', 'ai', 'outline') + btn('draft', '新建草稿', 'plus', 'primary')
    ) +
    `<div class="post-grid">${section('我的草稿', drafts(), badge(p.drafts.length + ' 篇'))}${section('发布渠道', channels(), btn('channel', '添加', 'plus', 'soft'))}</div>` +
    section(
      '提交记录',
      deliveries([...p.deliveries, ...p.handoffs].sort((a, b) => b.created - a.created)),
      btn('reload', '刷新', 'refresh', 'plain')
    )
  );
}
handlers.channel = (id) => {
  const row = publications().channels.find((x) => x.id === id) || {};
  show(
    id ? '编辑发布渠道' : '添加发布渠道',
    `<div class="form-stack">
 ${select('provider', '授权方式', Object.entries(via), row.provider)}
 ${field('label', '渠道名称', row.label, '例如我的博客', 'required maxlength="32"')}
 ${field('url', '站点根地址或发布接口', row.url, 'https://…', 'type="url" required maxlength="400"')}
 <div id="wordpress">${field('username', 'WordPress 用户名', row.username, '用于应用密码验证')}</div>
 ${field('key', '访问令牌或应用密码', '', row.hasKey ? '沿用相同服务的凭据' : '只在本机填写', 'type="password" autocomplete="new-password"')}
 ${remember(row.remember)}<div id="channel-tip"></div></div>`,
    '保存渠道',
    'channel'
  );
  const p = $('#active [name=provider]');
  p.onchange = () => {
    const wp = p.value === 'wordpress';
    $('#wordpress').hidden = !wp;
    $('#wordpress input').disabled = !wp;
    $('#channel-tip').innerHTML = note(
      wp
        ? '填写站点根地址、用户名与应用密码。经确认后文章将公开发布。'
        : p.value === 'mastodon'
          ? '填写实例根地址和具有写状态与媒体权限的令牌。发布使用实例默认可见范围。'
          : '填写完整 HTTPS 接口和 Bearer 令牌。本机回环可用 HTTP，协议见 PUBLISH.md。',
      'warm'
    );
  };
  p.onchange();
  forms.channel = async (v) => {
    await action('post.channel', { ...v, id: row.id });
    close();
    await S.reload();
    toast('渠道已保存');
  };
};
handlers.disconnect = async (id) => {
  if (confirm('断开这一发布渠道并清除本机凭据？')) {
    await action('post.disconnect', { id });
    await S.reload();
  }
};
handlers['del-draft'] = async (id) => {
  if (confirm('删除草稿？已发布的文章不会被删除。')) {
    await action('post.remove', { id });
    await S.reload();
  }
};
function editor(d = {}, ai) {
  show(
    d.id ? '编辑草稿' : '新建草稿',
    `<div class="form-stack">${ai ? aiNote(ai) : ''}
 ${field('title', '标题', d.title, '写清城市、区域与租赁方式', 'required maxlength="120"')}
 ${area('text', '正文', d.text, '请核对租金、租期、费用和可公开的联系方式', 'required maxlength="12000"')}
 ${uploadBox(false)}${note('只上传有权发布的个人素材。保存只会更新本机草稿。')}</div>`,
    '保存草稿',
    'draft',
    true
  );
  const media = editMedia(d.media, 9);
  forms.draft = async (v) => {
    await action('post.save', { ...v, id: d.id, revision: d.revision, media: media() });
    close();
    await S.reload();
    toast('已保存草稿');
  };
}
handlers.draft = (id) => editor(draft(id));
handlers['ai-draft'] = async () => {
  const res = await action('search', { limit: 60 });
  show(
    'AI 起草帖子',
    `<div class="form-stack">
 ${select('intent', '发帖目的', ['求租', '转租'])}
 ${select('listing', '可选的真实房源', [['', '不关联房源'], ...res.items.map((x) => [x.id, x.title])])}
 ${area('text', '需求或授权信息', '', '例如杭州西湖区，整租两室，月租 4000 以内，通勤 40 分钟。', 'maxlength="3000"')}
 ${localOnly()}${note('智能助理只使用可核对的条件。示例、私人备注和联系方式不会自动填入公开文案。')}</div>`,
    '生成可编辑草稿',
    'ai-draft'
  );
};
forms['ai-draft'] = async (v) => {
  const out = await action('ai.draft', {
    text: v.text,
    ids: v.listing ? [v.listing] : [],
    intent: v.intent,
    localOnly: v.localOnly,
  });
  editor(out, out);
};
handlers.preview = (id) => {
  const d = draft(id),
    p = publications();
  const auto = p.channels
    .map((c) => {
      const prev = p.deliveries.find((t) => t.draftId === id && t.channelId === c.id && t.revision === d.revision);
      return `<div class="item-row"><div>${check('targets', c.label + ' · ' + via[c.provider], false, c.id, !c.hasKey || prev ? 'disabled' : '')}<small>${esc(c.url)}</small></div>${prev ? badge(resultNames[prev.status]) : !c.hasKey ? badge('缺少凭据', 'amber') : ''}</div>`;
    })
    .join('');
  show(
    '预览发布 · 第 ' + d.revision + ' 版',
    `<div class="form-stack">
 <section class="post-preview"><h2>${esc(d.title)}</h2><p class="copytext">${esc(d.text)}</p>${gallery(d)}</section>
 <div class="title"><h3>手动发布</h3>${btn('copy-draft', '复制文案', 'copy', 'outline')}</div>
 <div class="checks">${Object.entries(manual)
   .map(([k, label]) => btn('handoff', label, 'external', 'plain', k))
   .join('')}</div><div id="handoff"></div>
 <h3>一键提交到授权渠道</h3>
 ${auto || note('尚未添加可自动提交的渠道。可以先在上面选择原站，或关闭预览后添加授权。')}
 ${auto ? note('WordPress 公开发布，Mastodon 使用实例默认范围。相同版本和渠道只提交一次。结果未知时请先到原站核对。', 'warm') + check('confirmed', '我已核对文字、媒体、发布权限和所有选中渠道', false, 'on', 'required') : ''}</div>`,
    auto ? '发布到所选渠道' : '',
    'send',
    true
  );
  openMedia(d);
  handlers['copy-draft'] = () => copy(d.title + '\n\n' + d.text);
  handlers.handoff = async (platform) => {
    const out = await action('post.handoff', { id, revision: d.revision, platform });
    let copied = false;
    try {
      await navigator.clipboard.writeText(out.text);
      copied = true;
    } catch {}
    $('#handoff').innerHTML =
      note((copied ? '文案已复制。' : '请先点击复制文案。') + '需到原站粘贴、上传附件并确认发布。') +
      link(out.url, '打开' + out.label, 'btn primary');
    await S.reload();
  };
  forms.send = async (v, f) => {
    const targets = new FormData(f).getAll('targets');
    if (!targets.length) throw Error('先选择至少一个可用的授权渠道。');
    const out = await action('post.send', {
      id,
      revision: d.revision,
      channelIds: targets,
      confirmed: v.confirmed === true,
    });
    await S.reload();
    show('提交结果', deliveries(out.deliveries) + note('请核对平台回执。结果未知时不会自动重发。'));
  };
};
