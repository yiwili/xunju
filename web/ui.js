export const $ = (query, root = document) => root.querySelector(query);
export const $$ = (query, root = document) => [...root.querySelectorAll(query)];
export const esc = (s) =>
  String(s ?? '').replace(
    /[&<>"']/g,
    (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]
  );
const paths = {
  search: 'M20.8 20.8 16.4 16.4 M18.4 10.8a7.6 7.6 0 1 1-15.2 0 7.6 7.6 0 1 1 15.2 0',
  pin: 'M19.5 10C19.5 15.2 12 22 12 22S4.5 15.2 4.5 10a7.5 7.5 0 0 1 15 0ZM14.6 10a2.6 2.6 0 1 1-5.2 0 2.6 2.6 0 0 1 5.2 0',
  heart:
    'M20.4 5.7c-2.1-2.1-5.6-2.1-7.7 0L12 6.4l-.7-.7a5.44 5.44 0 0 0-7.7 7.7L12 21.1l8.4-7.7a5.44 5.44 0 0 0 0-7.7Z',
  bell: 'M5.5 10a6.5 6.5 0 1 1 13 0c0 4 2 5.5 2 7.5h-17c0-2 2-3.5 2-7.5M10 21h4M12 2v1',
  post: 'M12 4H5a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2h13a2 2 0 0 0 2-2v-7M18 2l4 4L12 16l-5 1 1-5L18 2ZM15 5l4 4',
  chat: 'M4 4h16a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H9l-5 4v-4a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2ZM7 11h.1m4.9 0h.1m4.9 0h.1',
  set: 'M3 6h5m5 0h8M3 12h10m5 0h3M3 18h3m5 0h10M9 4h3v4H9zM14 10h3v4h-3zM7 16h3v4H7z',
  lock: 'M5 10h14v11H5zM8 10V7a4 4 0 0 1 8 0v3m-4 4v3',
  cross: 'M5 5l14 14M19 5 5 19',
  plus: 'M4 12h16M12 4v16',
  minus: 'M4 12h16',
  check: 'm4 12 5 5L20 6',
  right: 'm9 5 7 7-7 7',
  down: 'm5 9 7 7 7-7',
  left: 'm15 5-7 7 7 7',
  ai: 'm11 3 2.5 7 7 2.5-7 2.5L11 22l-2.5-7-7-2.5 7-2.5L11 3ZM19 2v5m-2.5-2.5h5',
  route:
    'M8 6a2.5 2.5 0 1 1-5 0 2.5 2.5 0 1 1 5 0Zm8 12a2.5 2.5 0 1 0 5 0 2.5 2.5 0 1 0-5 0ZM8 6h9a3 3 0 1 1 0 6H7a3 3 0 1 0 0 6h9',
  map: 'm3 5 6-2 6 2 6-2v16l-6 2-6-2-6 2V5Zm6-2v16m6-14v16',
  list: 'M9 6h12M9 12h12M9 18h12M3 6h1M3 12h1M3 18h1',
  home: 'M2.5 11 12 3l9.5 8M5 9v11h14V9M10 20v-6h4v6',
  clock: 'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0ZM12 7v5l3 2',
  compare: 'M3 4h7v16H3zM14 4h7v16h-7z',
  focus: 'M19 12a7 7 0 1 1-14 0 7 7 0 1 1 14 0ZM12 2v5m0 10v5M2 12h5m10 0h5M12 12h.01',
  copy: 'M8 8h12v13H8zM4 16H3V3h12v1',
  send: 'M2 9 22 2l-7 20-4-9-9-4Zm9 4L22 2',
  external: 'M13 3h8v8M21 3 10 14M10 4H4v16h16v-6',
  world: 'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0ZM2 12h20M12 2c-5 5-5 15 0 20 5-5 5-15 0-20',
  photo: 'M3 4h18v16H3zM3 16l5-5 5 5 3-3 5 5M17 9a1.5 1.5 0 1 1-3 0 1.5 1.5 0 1 1 3 0',
  upload: 'M12 16V3M6 9l6-6 6 6M3 15v6h18v-6',
  refresh: 'M20 11a8 8 0 1 0-1 5M20 4v7h-7',
  filter: 'M3 5h18l-7 8v6l-4 2v-8Z',
  trash: 'M4 6h16M9 6V3h6v3M6 6l1 15h10l1-15M10 10v7m4-7v7',
  walk: 'M15 4a1.5 1.5 0 1 1-3 0 1.5 1.5 0 1 1 3 0M6 13l1-4 5-1 3 4 4 1m-7-5-2 6 4 3 1 5m-5-8-2 4-4 3',
  subway: 'M8 3h8q3 0 3 3v9q0 3-3 3H8q-3 0-3-3V6q0-3 3-3ZM5 11h14M12 4v7M9 14h.1M15 14h.1M8 18l-3 3m11-3 3 3',
};
export function icon(name, size = 18) {
  return paths[name]
    ? `<svg class="ico" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linejoin="round" stroke-linecap="round" aria-hidden="true"><path d="${paths[name]}"/></svg>`
    : '';
}
export function btn(action, label = '', ic = '', style = '', id = '', extra = '') {
  return `<button type="button" class="btn ${style}" data-a="${action}" data-id="${esc(id)}" ${label ? 'aria-label="' + esc(label) + '"' : ''} ${extra}>${icon(ic)}${label ? `<span>${esc(label)}</span>` : ''}</button>`;
}
export function ib(a, label, ic, id = '', style = '') {
  return btn(a, '', ic, 'icon ' + style, id, `title="${esc(label)}" aria-label="${esc(label)}"`);
}
export const badge = (s, t = '') => `<span class="badge ${t}">${esc(s)}</span>`;
export function field(name, label, value = '', placeholder = '', opts = '') {
  return `<label class="field"><span>${esc(label)}</span><input name="${name}" placeholder="${esc(placeholder)}" value="${esc(value)}" ${opts}></label>`;
}
export function area(name, label, value = '', placeholder = '', opts = '') {
  return `<label class="field full"><span>${esc(label)}</span><textarea name="${name}" rows="4" placeholder="${esc(placeholder)}" ${opts}>${esc(value)}</textarea></label>`;
}
export function options(items, current = '') {
  return items
    .map((x) => {
      const [id, name] = Array.isArray(x) ? x : [x, x];
      return `<option value="${esc(id)}" ${String(id) === String(current) ? 'selected' : ''}>${esc(name)}</option>`;
    })
    .join('');
}
export const select = (n, label, items, current = '') =>
  `<label class="field"><span>${esc(label)}</span><select name="${n}">${options(items, current)}</select></label>`;
export const check = (n, label, value = false, id = 'on', extra = '') =>
  `<label class="check"><input type="checkbox" name="${n}" ${value ? 'checked' : ''} value="${esc(id)}" ${extra}>${esc(label)}</label>`;
export const grid = (html, n = 2) => `<div class="grid g${n}">${html}</div>`;
export const note = (s, t = '') => `<p class="note ${t}">${esc(s)}</p>`;
export const empty = (ic, title, copy, actions = '') =>
  `<div class="empty">${icon(ic, 32)}<h3>${esc(title)}</h3><p>${esc(copy)}</p><div class="buttons center">${actions}</div></div>`;
export const link = (url, label, cls = 'link') =>
  /^https?:\/\//i.test(url || '')
    ? `<a href="${esc(url)}" target="_blank" rel="noreferrer noopener" class="${cls}">${esc(label)} ${icon('external', 15)}</a>`
    : '';
export const section = (title, body, extra = '') =>
  `<section class="panel"><div class="title"><h2>${esc(title)}</h2>${extra}</div>${body}</section>`;
export const formData = (form) => {
  const data = Object.fromEntries(new FormData(form));
  for (const el of $$('input[type=checkbox]', form)) {
    if (el.value === 'on') data[el.name] = el.checked;
  }
  return data;
};
export const time = (t) =>
  t
    ? new Date(t).toLocaleString('zh-CN', {
        hour12: false,
        month: 'numeric',
        day: 'numeric',
        hour: '2-digit',
        minute: '2-digit',
      })
    : '—';
export const money = (v) => (v ? Number(v).toLocaleString('zh-CN', { maximumFractionDigits: 2 }) : '待核实');
export const modes = [
  ['transit', '公交地铁'],
  ['walking', '步行'],
  ['bicycling', '骑行'],
  ['driving', '驾车'],
];
export const kinds = ['整租', '合租', '转租'];
export const stages = ['待看', '已联系', '已看房', '已排除', '已租'];
export const S = {
  session: sessionStorage.getItem('xj-session') || '',
  state: null,
  page: 'homes',
  demo: false,
  view: 'split',
  criteria: {},
  selected: new Set(),
  result: { items: [] },
  sources: [],
  focus: '',
  routes: false,
};
export const sourceName = (k) =>
  S.state?.sources.find((x) => x.id === k)?.label ||
  { manual: '手动录入', browser: '网页导入', demo: '示例' }[k] ||
  '外部来源';
export const heading = (title, desc, tools = '') =>
  `<div class="head"><div><h1>${esc(title)}</h1>${desc ? `<p>${esc(desc)}</p>` : ''}</div><div class="buttons">${tools}</div></div>`;
export const modal = $('#modal');
let timer, toastTop;
export function toast(message, error = false) {
  clearTimeout(timer);
  const t = $('#toast');
  t.textContent = message;
  t.className = error ? 'bad' : '';
  t.hidden = false;
  if (modal.open) {
    toastTop = $('#dialog-message');
    if (toastTop) {
      toastTop.textContent = message;
      toastTop.className = 'notice ' + (error ? 'error' : '');
      toastTop.hidden = false;
      t.hidden = true;
    }
  }
  timer = setTimeout(() => {
    t.hidden = true;
    if (toastTop && !error) toastTop.hidden = true;
  }, 4100);
}
export const handlers = {},
  forms = {};
export function show(title, body, submit = '', form = '', wide = false) {
  $('#toast').hidden = true;
  modal.className = wide === true ? 'wide' : wide || '';
  modal.innerHTML = `<form id="active" data-form="${form}" autocomplete="off"><div class="modal-title"><h2 id="dialog-title">${esc(title)}</h2>${ib('close', '关闭', 'cross')}</div><div class="modal-body">${body}</div>
 <div class="notice" id="dialog-message" hidden role="status"></div>${submit ? `<div class="modal-actions">${btn('close', '取消')}<button type="submit" class="btn primary">${esc(submit)}</button></div>` : ''}</form>`;
  if (!modal.open) modal.showModal();
  $('.modal-body', modal).scrollTop = 0;
  document.body.classList.add('has-modal');
}
export function close() {
  modal.close();
  modal.replaceChildren();
  document.body.classList.remove('has-modal');
}
modal.addEventListener('cancel', (e) => {
  e.preventDefault();
  close();
});
handlers.close = close;
export async function request(path, data, binary = false) {
  const res = await fetch(path, {
    method: data ? 'POST' : 'GET',
    headers: {
      ...(S.session ? { Authorization: 'Bearer ' + S.session } : {}),
      ...(data && !binary ? { 'Content-Type': 'application/json' } : {}),
    },
    body: data ? (binary ? data : JSON.stringify(data)) : undefined,
  });
  if (res.status === 401 && path !== '/api/login') {
    lock();
  }
  if (res.ok && path.startsWith('/api/media/')) return res.blob();
  const result = await res.json();
  if (!res.ok) throw Error(result.error || '操作未完成');
  return result;
}
export const action = (type, data = {}) => request('/api/action', { ...data, type });
export const refresh = async () => (S.state = await request('/api/state'));
export const run = (...args) => S.render(...args);
export function lock() {
  close();
  sessionStorage.removeItem('xj-session');
  S.session = '';
  S.state = null;
  S.selected.clear();
  S.result = { items: [] };
  S.criteria = {};
  S.sources = [];
  for (const el of ['#main', '#header', '#tray']) $(el).replaceChildren();
  $('#shell').hidden = true;
  $('#lock').hidden = false;
  $('#pin').value = '';
  $('#pin').focus();
}
export async function copy(text) {
  await navigator.clipboard.writeText(text);
  toast('已复制');
}
export function aiNote(out) {
  return (
    note(
      out.mode === 'model' ? '由已配置模型辅助核对，保存前请检查原文。' : out.reason || '本次由本机规则生成。',
      out.mode === 'model' ? 'ok' : ''
    ) + (out.warning ? note(out.warning, 'warm') : '')
  );
}
export const remember = (enabled = false) =>
  S.state.remember
    ? check('remember', '使用当前 Windows 用户加密保存凭据', enabled)
    : note('凭据仅保留到服务关闭。');
export const localOnly = () => check('localOnly', '仅使用本机规则，不调用已配置的模型', false);
export function dispatch() {
  const protect = async (el, work) => {
    if (el.disabled || el.dataset.busy) return;
    el.dataset.busy = '1';
    el.setAttribute('aria-busy', 'true');
    try {
      await work();
    } catch (e) {
      toast(e.message || '请求失败', true);
    } finally {
      delete el.dataset.busy;
      el.removeAttribute('aria-busy');
    }
  };
  document.addEventListener('click', (e) => {
    const el = e.target.closest('[data-a]');
    if (!el) return;
    const fn = handlers[el.dataset.a];
    if (!fn) return;
    e.preventDefault();
    protect(el, () => fn(el.dataset.id, el, e));
  });
  document.addEventListener('submit', (e) => {
    const f = e.target;
    const key = f.dataset.form || f.id;
    const fn = forms[key];
    if (!fn) return;
    e.preventDefault();
    protect(e.submitter || f, () => fn(formData(f), f, e.submitter));
  });
}
