import {
  S,
  $,
  $$,
  esc,
  icon,
  btn,
  ib,
  field,
  select,
  action,
  request,
  toast,
  handlers,
  show,
  close,
} from './ui.js';

const temp = new Map();
function cleanup() {
  for (const [el, src] of temp)
    if (!el.isConnected) {
      URL.revokeObjectURL(src);
      temp.delete(el);
    }
}
new MutationObserver(cleanup).observe(document.body, { childList: true, subtree: true });
const fallback = (label) => `<span class="placeholder">${icon('photo', 32)}<small>${esc(label)}</small></span>`;
function asset(m, control = false) {
  if (!m) return fallback('暂无图片');
  const video = m.kind === 'video';
  const remote = m.url.startsWith('https://');
  if (remote && !control) return fallback(video ? '查看原帖视频' : '查看原帖图片');
  const attr = remote ? 'data-remote' : m.url.startsWith('local:') ? 'data-local' : 'data-photo';
  if (attr === 'data-photo' && !/^\/photos\/\d+\.jpg$/.test(m.url)) return fallback('媒体地址无效');
  const el = video ? 'video' : 'img';
  const attrs = video
    ? 'controls preload="metadata" playsinline'
    : `alt="${esc(m.caption || '房源图片')}" loading="lazy"`;
  return `<${el} ${attrs} ${attr}="${esc(m.url)}" referrerpolicy="no-referrer" draggable="false">${video ? '</video>' : ''}`;
}
export const cover = (item, small = false) => {
  const media = item.media || [],
    first = media.find((m) => m.kind === 'image') || media[0];
  return `<div class="cover ${small ? 'small' : ''}">${asset(first)}
 ${!small && media.length > 1 ? `<span class="media-count">${icon('photo', 14)} ${media.length}</span>` : ''}${media.some((x) => x.kind === 'video') ? '<span class="film">视频</span>' : ''}</div>`;
};
export function mountMedia(root = document) {
  for (const el of $$('[data-local],[data-photo],[data-remote]', root)) {
    if (el.dataset.bound) continue;
    el.dataset.bound = 'true';
    const fail = () => {
      if (!el.isConnected) return;
      const box = document.createElement('div');
      box.className = 'failed';
      box.innerHTML = fallback('媒体无法加载，请核对原帖');
      el.replaceWith(box);
    };
    el.addEventListener('error', fail, { once: true });
    if (el.dataset.local) {
      const id = el.dataset.local.slice(6);
      request('/api/media/' + id)
        .then((blob) => {
          if (!el.isConnected) return;
          const url = URL.createObjectURL(blob);
          temp.set(el, url);
          el.src = url;
        })
        .catch(fail);
    } else el.src = el.dataset.photo || el.dataset.remote;
  }
}
export function gallery(m) {
  const items = m.media || [];
  if (!items.length) return '';
  return `<div class="gallery"><div id="hero"></div>${items.length > 1 ? `<div class="gallery-tabs">${items.map((o, i) => btn('gallery', (o.kind === 'video' ? '视频 ' : '图片 ') + (i + 1), '', 'plain', i)).join('')}</div>` : ''}</div>`;
}
export function openMedia(m) {
  let active = 0;
  const display = (i, remote = false) => {
    active = Number(i);
    const media = m.media[active],
      hero = $('#hero');
    if (!hero || !media) return;
    hero.innerHTML =
      !remote && media.url.startsWith('https://')
        ? `<div class="media-request">${icon('world', 28)}<p>来自 ${esc(new URL(media.url).hostname)}</p>${btn('remote', '加载原帖' + (media.kind === 'video' ? '视频' : '图片'), 'external', 'outline')}<small>浏览器将连接上方媒体网站</small></div>`
        : asset(media, true);
    $$('.gallery-tabs button').forEach((b, j) => b.classList.toggle('on', active === j));
    mountMedia(hero);
  };
  handlers.gallery = (i) => display(i);
  handlers.remote = () => display(active, true);
  display(0);
}
export function uploadBox(remote = true) {
  return `<section class="upload full"><div class="title"><h3>图片与视频</h3><label class="btn soft file-picker">${icon('upload', 16)}上传文件<input type="file" multiple accept="image/jpeg,image/png,image/gif,image/webp,video/mp4,video/webm" id="files"></label></div>
 <p class="hint">单件不超过 80 MiB，支持 JPG、PNG、GIF、WebP、MP4 与 WebM。文件保存在本机。</p>
 <div id="media-draft"></div>
 ${remote ? `<div class="media-fields"><select id="media-kind" aria-label="类型"><option value="image">图片</option><option value="video">视频</option></select><input id="media-link" type="url" aria-label="原帖媒体链接" placeholder="原帖对应的 https:// 媒体直链">${btn('add-link', '添加', '', 'outline')}</div>` : ''}
 </section>`;
}
export function editMedia(current = [], max = 24) {
  let files = current.map((m) => ({ ...m }));
  const holder = $('#media-draft'),
    picker = $('#files'),
    form = holder.closest('form');
  const append = (m) => {
    if (files.length >= max) throw Error('最多支持 ' + max + ' 件媒体');
    if (!files.some((x) => x.url === m.url)) files.push(m);
    draw();
  };
  const draw = () => {
    holder.innerHTML = files
      .map(
        (m, i) =>
          `<div class="file-row">${icon(m.kind === 'image' ? 'photo' : 'map')}<span>${m.kind === 'video' ? '视频' : '图片'} ${i + 1} · ${m.url.startsWith('local:') ? '本机文件' : esc(m.url)}</span>${ib('remove-file', '移除这项', 'cross', i)}</div>`
      )
      .join('');
  };
  handlers['remove-file'] = (id) => {
    files.splice(Number(id), 1);
    draw();
  };
  handlers['add-link'] = () => {
    const url = $('#media-link');
    if (!/^https:\/\/[^/]+\/.+/.test(url.value) || !url.validity.valid) throw Error('请使用 HTTPS 媒体直链');
    append({ kind: $('#media-kind').value, url: url.value });
    url.value = '';
  };
  picker.onchange = async () => {
    if (!picker.files.length) return;
    const submit = $('button[type=submit]', form);
    picker.disabled = true;
    submit.disabled = true;
    try {
      for (const file of picker.files) {
        if (!holder.isConnected) break;
        if (files.length >= max) throw Error('已达到上限，请先移除其他媒体');
        if (file.size > 80 * 1024 * 1024) throw Error('单个文件最大 80 MiB');
        toast('正在上传到本机…');
        append(await request('/api/media', file, true));
      }
      if (holder.isConnected) toast('文件已保存在本机');
    } catch (e) {
      if (holder.isConnected) toast(e.message, true);
    } finally {
      picker.value = '';
      picker.disabled = false;
      submit.disabled = false;
    }
  };
  draw();
  return () => files.map(({ url, kind, caption }) => ({ url, kind, caption }));
}
