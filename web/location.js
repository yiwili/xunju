import { S, $, $$, btn, ib, icon, esc, money, action, handlers, toast, link } from './ui.js';

const scale = (z) => 256 * 2 ** z;
const clamp = (v, l, h) => Math.min(h, Math.max(l, v));
function merc(p, z) {
  const lat = (clamp(p.lat, -85, 85) * Math.PI) / 180;
  return [((+p.lng + 180) / 360) * scale(z), (0.5 - Math.asinh(Math.tan(lat)) / Math.PI / 2) * scale(z)];
}
function point(x, y, z, crs) {
  return {
    lng: +clamp((x / scale(z)) * 360 - 180, -180, 180).toFixed(6),
    lat: +((Math.atan(Math.sinh(Math.PI * (1 - (2 * y) / scale(z)))) * 180) / Math.PI).toFixed(6),
    crs,
  };
}
export function amap(p, label) {
  const url = new URL('https://uri.amap.com/marker');
  url.search = new URLSearchParams({
    position: coordPair(p),
    name: label || p.name || '定位点',
    coordinate: p.crs === 'wgs84' ? 'wgs84' : 'gaode',
    src: 'xunju',
  });
  return url.href;
}
export function direction(p, t) {
  if (!p || !t.point || p.crs !== t.point.crs) return '';
  const url = new URL('https://uri.amap.com/navigation');
  url.search = new URLSearchParams({
    from: coordPair(p) + ',房源',
    to: coordPair(t.point) + ',目的地',
    coordinate: p.crs === 'wgs84' ? 'wgs84' : 'gaode',
    mode: { walking: 'walk', driving: 'car', transit: 'bus', bicycling: 'ride' }[t.mode],
    src: 'xunju',
  });
  return link(url.href, '高德核对路线');
}
const coordPair = (p) => [p.lng, p.lat].join(',');
const homePoint = { lng: 120.16, lat: 30.254, crs: 'wgs84' };
export const trip = () => (S.demo ? S.state.demoTrip : S.state.trip);
let current = null,
  active = null;
export function mapPanel() {
  return `<aside id="map-panel" class="map-panel" aria-label="位置分布"><div class="map-frame" id="map-frame" tabindex="0" aria-label="位置示意图，使用方向键移动地图"><div id="layer"></div>
 <div class="map-head"><div class="map-info" id="map-info"></div><div class="map-btns">${ib('map-layer', '切换在线底图', 'map')}${ib('map-fit', '显示全部位置', 'focus')}</div></div>
 <div class="zoom">${ib('zoom', '放大', 'plus', '1')}${ib('zoom', '缩小', 'minus', '-1')}</div>
 <div id="scale"></div><div id="attribution"></div></div>
 <div class="map-foot"><div class="map-copy"><span class="area-icon">${icon('route', 21)}</span><div><strong>${esc(trip().name || '设置通勤地点')}</strong><small>${esc(trip().label)} · ${S.demo ? '示例距离估算' : trip().point ? '可按通勤时间筛选' : '开启通勤计算与排序'}</small></div></div>${btn('commute', S.demo ? '出行方式' : '通勤设置', '', 'soft')}</div></aside>`;
}
// An illustration for the eight fictional locations only. Real rows start
// with an unadorned coordinate grid and can opt into an online base layer.
function illustration(xy, w, h) {
  const [x, y] = xy({ lat: 30.32, lng: 120.07 }),
    [r, b] = xy({ lat: 30.18, lng: 120.26 });
  const roads = [
    'M0 100 235 140 512 136 640 110 880 165 1000 154',
    'M0 206 338 233 488 251 696 220 855 230 1020 218',
    'M-30 303 238 297 438 330 660 281 810 300 1070 242',
    'M74 0 114 300 40 530',
    'M196 -10 195 218 242 296 211 507 70 840',
    'M354 -5 380 273 428 318 471 454 430 593 362 850',
    'M482 0 477 280 500 398 523 640 501 900',
    'M585 -10 582 152 543 257 559 471 630 720',
    'M712 -20 698 147 738 364 801 545 836 855',
    'M913 -10 851 200 923 443 971 840',
    'M0 532 313 546 439 598 535 595 658 572 776 489 1025 406',
    'M439 466 602 442 835 370 1000 343',
    'M0 800 640 721 769 632 1010 544',
    'M454 842 673 790 919 629 1010 644',
  ];
  const river = 'M-500 1540 Q240 1250 352 920 C422 615 602 676 743 498 S873 358 1060 233 Q1200 154 1650 -600';
  return `<svg class="city-art" viewBox="${(-1000 * x) / (r - x)} ${(-840 * y) / (b - y)} ${(1000 * w) / (r - x)} ${(840 * h) / (b - y)}" preserveAspectRatio="none" aria-hidden="true">
 <defs><pattern id="blocks" width="102" height="86" patternUnits="userSpaceOnUse" patternTransform="rotate(-8)">
  <rect width="102" height="86" fill="#f5f4ec"/><path fill="none" stroke="white" stroke-width="3.5" d="M0 2H102M2 0v86M26 2v50H2m25-24h73M60 28v57m20-33h22M2 70h58"/>
  <path fill="none" stroke="#eaece4" stroke-width="6" d="M9 9h10v35H9Zm24 26h20v24H33Zm35 2h23m-23 8h10m-42 32h11M69 65h22v12H68Z"/>
 </pattern></defs>
 <rect x="-2000" y="-2100" width="5000" height="5000" fill="url(#blocks)"/>
 <g fill="#cde5cd"><path d="M-20 437Q89 347 160 359T265 405L352 543Q420 556 350 740L-8 788Z"/>
 <path d="M-10 118Q114 146 89 219L152 254 98 316 10 287Z"/>
 <path d="M247 323 316 287 355 312 430 325 414 349 335 361 310 385 255 351Z"/>
 <path d="M640 191 690 167 718 174 708 208 626 223Z M530 89l61-12 15 45-85 18ZM550 396l76-30 20 30-52 31-34 4Z M760 100l67-19 19 60-57 10ZM580 726l86-10-8 55-78 19Z"/>
 <path d="M683 487q15-33 46-33l59-68 102-71-17 30-103 75-46 65-95 81Z"/></g>
 <g stroke="#fff" stroke-linecap="round" stroke-width="7" fill="none">${roads.map((d) => `<path d="${d}"/>`).join('')}</g>
 <path d="M445 -25 Q435 87 474 134 T493 202 L485 267 Q490 298 535 310 T584 394 L674 492" fill="none" stroke="#b4dce5" stroke-width="9"/>
 <path d="${river}" fill="none" stroke="#c3e2d3" stroke-width="92"/>
 <path d="${river}" fill="none" stroke="#abdce8" stroke-width="70"/>
 <path d="M320 374C374 344 444 379 427 426S472 493 411 531Q366 560 332 538C285 536 281 496 286 477Q204 406 320 374Z" fill="#afe0ea"/>
 <path d="M262 420 Q326 397 412 397M315 370Q351 480 337 541" fill="none" stroke="#eff6de" stroke-width="4"/>
 <path d="m357 492q5-20 22-17 14 15-11 29Z" fill="#cce3c6"/>
 <g stroke-linecap="round" stroke-linejoin="round" fill="none">
 <path d="M0 176 245 185 450 216 705 162 1000 183M582-10 579 220 616 378 727 567 824 744 910 851M210 0 277 178 353 267 450 325 469 515 566 719" stroke="#fff" stroke-width="14"/>
 <path d="M0 176 245 185 450 216 705 162 1000 183M582-10 579 220 616 378 727 567 824 744 910 851M210 0 277 178 353 267 450 325 469 515 566 719" stroke="#fae1af" stroke-width="6"/>
 <path d="M426 562 516 577 654 726M699 378 875 536M538 456 714 639" stroke="#fff" stroke-width="9"/>
 </g>
 <g font-size="22" fill="#929e92" text-anchor="middle" letter-spacing="4" font-weight="500"><text x="259" y="249">西湖区</text><text x="550" y="210">拱墅区</text><text x="587" y="481">上城区</text><text x="652" y="779">滨江区</text><text x="370" y="446" fill="#5095a4">西 湖</text><text x="710" y="532" transform="rotate(-42 710 532)" fill="#4a96ac">钱塘江</text></g></svg>`;
}

function drawer(frame, rows, crs, picker) {
  const w = frame.clientWidth,
    h = frame.clientHeight;
  if (!w || !h) return;
  const dest = trip().point?.crs === crs ? trip().point : null;
  const pts = rows.map((m) => m.point);
  if (dest) pts.push(dest);
  if (picker?.selected) pts.push(picker.selected);
  let z = 16,
    center;
  if (pts.length > 1) {
    for (; z > 2; z--) {
      const xs = pts.map((p) => merc(p, z)[0]),
        ys = pts.map((p) => merc(p, z)[1]);
      const l = Math.min(...xs),
        t = Math.min(...ys),
        r = Math.max(...xs),
        b = Math.max(...ys);
      center = point((l + r) / 2, (t + b) / 2, z, crs);
      if (r - l < w - 120 && b - t < h - 170) break;
    }
  } else {
    center = pts[0] || { ...homePoint, crs };
    z = pts.length ? 14 : 12;
  }
  if (S.demo && !picker && pts.length > 1) {
    const xs = pts.map((p) => merc(p, 0)[0]),
      ys = pts.map((p) => merc(p, 0)[1]);
    z = clamp(
      Math.log2(
        Math.min(
          (w - 101) / Math.max(0.00001, Math.max(...xs) - Math.min(...xs)),
          (h - 129) / Math.max(0.00001, Math.max(...ys) - Math.min(...ys))
        )
      ),
      9,
      14
    );
    center = point(
      (Math.max(...xs) + Math.min(...xs)) / 2,
      (Math.max(...ys) + Math.min(...ys)) / 2 - 10 / scale(z),
      0,
      crs
    );
  }
  const layer = $('#layer', frame);
  let online = false,
    serial = 0,
    zoom = z,
    origin = center,
    dragged = false;
  if (picker?.selected) {
    origin = picker.selected;
    zoom = 15;
  }
  function xy(p) {
    const [x, y] = merc(p, zoom),
      [cx, cy] = merc(origin, zoom);
    return [x - cx + w / 2, y - cy + h / 2];
  }
  function invert(x, y) {
    const [cx, cy] = merc(origin, zoom);
    return point(cx + x - w / 2, cy + y - h / 2, zoom, crs);
  }
  function base() {
    if (!online) return S.demo && !picker ? illustration(xy, w, h) : '';
    if (crs === 'gcj02') {
      const tick = serial;
      action('geo.background', { point: origin, zoom, width: w, height: h })
        .then((out) => {
          if (serial === tick && layer.isConnected) {
            const img = new Image();
            img.src = out.image;
            img.className = 'amap-layer';
            img.alt = '高德地图';
            layer.prepend(img);
          }
        })
        .catch((e) => {
          if (serial === tick && layer.isConnected) {
            online = false;
            paint();
            toast(e.message, true);
          }
        });
      return '';
    }
    const [cx, cy] = merc(origin, zoom),
      x0 = cx - w / 2,
      y0 = cy - h / 2;
    const tiles = [];
    for (let x = Math.floor(x0 / 256); x * 256 < x0 + w; x++) {
      for (let y = Math.floor(y0 / 256); y * 256 < y0 + h; y++) {
        if (x < 0 || y < 0 || x >= 2 ** zoom || y >= 2 ** zoom) continue;
        tiles.push(
          `<img class="tile" alt="" draggable="false" referrerpolicy="origin" src="https://tile.openstreetmap.org/${zoom}/${x}/${y}.png" style="left:${Math.round(x * 256 - x0)}px;top:${Math.round(y * 256 - y0)}px">`
        );
      }
    }
    return tiles.join('');
  }
  function paint() {
    serial++;
    const pos = (p) => {
      const [x, y] = xy(p);
      return `left:${x}px;top:${y}px`;
    };
    const chosen = rows.find((m) => m.id === S.focus);
    let path = '';
    if (chosen && dest) {
      const a = xy(chosen.point),
        b = xy(dest);
      path = `<svg class="trace" viewBox="0 0 ${w} ${h}"><line x1="${a[0]}" y1="${a[1]}" x2="${b[0]}" y2="${b[1]}" vector-effect="non-scaling-stroke" stroke="#357b65" stroke-width="2" stroke-dasharray="5 5"/></svg>`;
    }
    let radius = '';
    if (dest && +S.criteria.radius > 0 && !picker) {
      const diameter =
        (+S.criteria.radius * 2 * scale(zoom)) / (40075.0167 * Math.cos((dest.lat * Math.PI) / 180));
      radius = `<div class="map-radius" style="${pos(dest)};width:${diameter}px;height:${diameter}px"></div>`;
    }
    const used = dest && !picker ? [[xy(dest)[0], xy(dest)[1] + 15]] : [];
    const markers = rows
      .map((m) => {
        let [x, y] = xy(m.point);
        const p0 = [x, y];
        if (x < -60 || y < -40 || x > w + 60 || y > h + 50) return '';
        const collision = () => used.some((a) => Math.abs(a[0] - x) < 65 && Math.abs(a[1] - y) < 36);
        if (collision()) {
          const candidates = [-38, 38, -76, 76, -114, 114, -152, 152];
          for (const dy of candidates) {
            const next = p0[1] + dy;
            if (next < 46 || next > h - 24) continue;
            y = next;
            if (!collision()) break;
          }
        }
        used.push([x, y]);
        return (
          `<button type="button" class="map-pin ${S.focus === m.id ? 'active' : ''}" data-a="point" data-id="${esc(m.id)}" title="${esc(m.title)}" style="left:${x}px;top:${y}px">${m.rent ? '¥' + m.rent : '待定'}</button>` +
          (p0[1] !== y
            ? `<i class="pin-tail" style="left:${x}px;top:${Math.min(y, p0[1])}px;height:${Math.abs(y - p0[1])}px"></i>`
            : '')
        );
      })
      .join('');
    layer.innerHTML =
      base() +
      '<div class="map-overlay">' +
      radius +
      path +
      (dest && !picker
        ? `<div class="destination" style="${pos(dest)}" title="${esc(trip().name)}">${icon('pin', 17)}</div>`
        : '') +
      markers +
      (picker?.selected
        ? `<span class="pick-icon" style="${pos(picker.selected)}">${icon('pin', 29)}</span>`
        : '') +
      '</div>';
    const info = $('#map-info', frame);
    info.textContent =
      (online ? (crs === 'gcj02' ? '高德地图' : 'OpenStreetMap') : '位置示意') +
      ' · ' +
      (picker ? '单击选点' : rows.length + ' 套');
    $('#attribution', frame).innerHTML =
      online && crs === 'wgs84'
        ? '<a href="https://www.openstreetmap.org/copyright" target="_blank" rel="noreferrer">© OpenStreetMap contributors</a>'
        : online
          ? ''
          : S.demo && !picker
            ? '杭州示意 · 非导航'
            : crs === 'wgs84'
              ? 'WGS84'
              : 'GCJ-02';
    const km = (40075.0167 * Math.cos((origin.lat * Math.PI) / 180)) / scale(zoom);
    const size =
      [0.01, 0.02, 0.05, 0.1, 0.2, 0.5, 1, 2, 5, 10, 20, 50, 100, 200, 500, 1000]
        .filter((x) => x < km * 80)
        .pop() || 0.01;
    $('#scale', frame).innerHTML =
      `<span style="width:${Math.round(size / km)}px">${size < 1 ? size * 1000 + ' m' : size + ' km'}</span>`;
  }
  const change = (val) => {
    zoom = clamp(zoom + +val, 2, 17);
    paint();
  };
  const toggle = () => {
    if (!online && crs === 'gcj02' && !S.state.configs.amap.hasKey) {
      toast('高德底图需先配置 Web 服务密钥。', true);
      return;
    }
    if (
      !online &&
      !confirm(
        crs === 'gcj02'
          ? '向高德请求当前中心点的地图？会使用你的 Web 服务额度。'
          : '从 OpenStreetMap 获取当前视野的地图瓦片？服务会收到所查看的区域。'
      )
    )
      return;
    online = !online;
    if (online) zoom = Math.round(zoom);
    paint();
  };
  frame.querySelector('[data-a="map-layer"]').onclick = toggle;
  frame.querySelector('[data-a="map-fit"]').onclick = () => {
    zoom = online ? Math.round(z) : z;
    origin = center;
    paint();
  };
  $$('[data-a="zoom"]', frame).forEach((b) => (b.onclick = () => change(b.dataset.id)));
  let drag;
  frame.onpointerdown = (e) => {
    if (e.target.closest('button,a') || e.button !== 0) return;
    drag = [e.clientX, e.clientY];
    dragged = false;
    frame.setPointerCapture(e.pointerId);
  };
  frame.onpointermove = (e) => {
    if (!drag) return;
    const dx = e.clientX - drag[0],
      dy = e.clientY - drag[1];
    if (Math.hypot(dx, dy) > 5) dragged = true;
    if (dragged) layer.style.transform = `translate(${dx}px,${dy}px)`;
  };
  frame.onpointercancel = () => {
    drag = null;
    layer.style.transform = '';
  };
  frame.onpointerup = (e) => {
    if (!drag) return;
    if (dragged) {
      origin = invert(w / 2 + drag[0] - e.clientX, h / 2 + drag[1] - e.clientY);
      layer.style.transform = '';
      paint();
    } else if (picker) {
      const rect = frame.getBoundingClientRect();
      picker.selected = invert(e.clientX - rect.left, e.clientY - rect.top);
      picker.onPick(picker.selected);
      paint();
    }
    drag = null;
  };
  frame.onkeydown = (e) => {
    if (e.target !== frame) return;
    if (['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'].includes(e.key)) {
      e.preventDefault();
      origin = invert(
        w / 2 + (e.key === 'ArrowLeft' ? -70 : e.key === 'ArrowRight' ? 70 : 0),
        h / 2 + (e.key === 'ArrowUp' ? -70 : e.key === 'ArrowDown' ? 70 : 0)
      );
      paint();
    }
    if (e.key === '+' || e.key === '-') {
      e.preventDefault();
      change(e.key === '+' ? 1 : -1);
    }
  };
  layer.addEventListener(
    'error',
    (e) => {
      if (e.target.classList.contains('tile') && online) {
        online = false;
        paint();
        toast('在线地图加载失败，已切换到位置示意。', true);
      }
    },
    true
  );
  paint();
  return {
    paint: () => {
      if (!online) {
        paint();
        return;
      }
      $$('.map-pin', frame).forEach((b) => b.classList.toggle('active', b.dataset.id === S.focus));
      const sel = rows.find((m) => m.id === S.focus);
      if (sel && dest) {
        const [x, y] = xy(sel.point);
        const line = $('.trace line', frame);
        line?.setAttribute('x1', x);
        line?.setAttribute('y1', y);
      }
    },
    focus: (p) => {
      origin = p;
      zoom = Math.max(zoom, 14);
      paint();
    },
  };
}
export function mountMap() {
  current?.disconnect();
  current = null;
  active = null;
  const frame = $('#main #map-frame');
  if (!frame) return;
  const all = S.result.items.filter((x) => x.point);
  const crs = S.crs || trip().point?.crs || all[0]?.point.crs || 'wgs84';
  const rows = all.filter((x) => x.point.crs === crs);
  const start = () => {
    active = drawer(frame, rows, crs);
    if (active && S.zoomOn) {
      active.focus(S.zoomOn);
      S.zoomOn = null;
    }
  };
  if (S.result.items.length > rows.length) {
    const other = all.length - rows.length;
    const info = document.createElement('div');
    info.className = 'map-missing';
    info.innerHTML =
      esc(S.result.items.length - all.length + ' 套缺少位置') +
      (other
        ? btn('switch-crs', '切换到另外 ' + other + ' 套', '', 'linkbtn', crs === 'gcj02' ? 'wgs84' : 'gcj02')
        : '');
    frame.after(info);
  }
  current = new ResizeObserver(start);
  current.observe(frame);
}
handlers['switch-crs'] = async (id) => {
  S.crs = id;
  S.render();
};
export function highlight(id) {
  S.focus = id;
  active?.paint();
}
export function setupPicker(root, initial, callback) {
  const part = document.createElement('div');
  part.innerHTML = mapPanel();
  const frame = $('#map-frame', part);
  frame.classList.add('picker');
  root.replaceChildren(frame);
  const data = { selected: initial?.lng !== undefined ? initial : null, onPick: callback };
  if (!data.selected && trip().point?.crs === initial?.crs) data.selected = trip().point;
  drawer(frame, [], initial?.crs || 'wgs84', data);
}
