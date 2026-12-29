import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { createServer } from 'node:http';
import assert from 'node:assert/strict';
import { setTimeout as wait } from 'node:timers/promises';
import { mkdir, mkdtemp, readFile, rm, realpath } from 'node:fs/promises';
import { resolve, join, dirname, basename } from 'node:path';
import { tmpdir } from 'node:os';
import { chromium } from 'playwright-core';

const edge = process.argv.includes('edge'),
  mode = edge ? 'edge' : 'chrome';
const qa = resolve(process.env.XJ_QA || 'dist/checks');
await mkdir(qa, { recursive: true });
const db = await mkdtemp(join(tmpdir(), 'xunju-check-'));
const processApp = spawn(resolve(process.env.XJ_EXE || 'dist/xunju.exe'), ['--data-dir', db, '--port', '0'], {
  windowsHide: true,
  stdio: ['ignore', 'pipe', 'pipe'],
});
let banner = '',
  failed = false;
processApp.stdout.setEncoding('utf8');
processApp.stdout.on('data', (data) => (banner += data));
processApp.stderr.resume();
processApp.on('error', () => (failed = true));
const until = Date.now() + 12000;
const closedApp = new Promise((ok) => processApp.once('close', ok));
let browser,
  page,
  server,
  step = '启动',
  issues = [];
const counts = {};
const summary = (name) => {
  step = name;
  counts[name] = true;
};
try {
  while (!failed && !/控制码\s+(\d{8})/.test(banner) && Date.now() < until) await wait(20);
  const base = banner.match(/http:\/\/127\.0\.0\.1:\d+/)?.[0],
    pin = banner.match(/控制码\s+(\d{8})/)?.[1];
  if (!base || !pin) throw Error('No isolated application');
  banner = '';
  const path =
    process.env.BROWSER_EXE ||
    (edge
      ? 'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe'
      : 'C:/Program Files/Google/Chrome/Application/chrome.exe');
  browser = await chromium.launch({
    executablePath: path,
    headless: true,
    args: ['--disable-background-networking', '--disable-sync', '--no-first-run'],
  });
  page = await browser.newPage({ viewport: { width: 1440, height: 984 }, locale: 'zh-CN' });
  page.setDefaultTimeout(4200);
  page.on('pageerror', (e) => issues.push(e.message));
  page.on('console', (msg) => {
    if (msg.type() === 'error' && !msg.text().includes('401')) issues.push(msg.text().slice(0, 120));
  });
  page.on('dialog', (d) => d.accept());
  await page.route('**/*', (r) =>
    r
      .request()
      .url()
      .startsWith(base + '/')
      ? r.continue()
      : r.abort()
  );
  const find = (s) => page.locator(s);
  const button = (a, id) =>
    find('button[data-a="' + a + '"]' + (id === undefined ? '' : '[data-id="' + id + '"]')).first();
  const click = (a, id) => button(a, id).click();
  const input = (name) => find('#active [name="' + name + '"]').first();
  const fill = (name, text) => input(name).fill(text);
  const submit = async () => find('#active button[type=submit]').click();
  const disappear = () => find('#modal').waitFor({ state: 'hidden' });
  const nav = (id) => find('nav [data-page="' + id + '"]').click();
  const shot = async (key) => {
    await page.waitForTimeout(180);
    await page.screenshot({ path: join(qa, mode + '-' + key + '.png'), animations: 'disabled' });
  };
  async function fit(name) {
    const a = await page.evaluate(() => [
      innerWidth,
      document.documentElement.scrollWidth,
      ...Array.from(
        document.querySelectorAll(
          '.modal-body,.card,.map-foot,.panel,.head-inner,.setting,.card-bot,.item-row,.quick-row,.demo-alert'
        )
      )
        .filter((el) => el.clientWidth && el.scrollWidth > el.clientWidth + 2)
        .map((el) => el.className + ' ' + (el.scrollWidth - el.clientWidth)),
    ]);
    assert.ok(a[1] <= a[0] + 1 && a.length === 2, name + ' ' + JSON.stringify(a));
  }
  await page.goto(base);
  await find('#pin').waitFor();
  await shot('login');
  await find('#pin').fill(pin);
  await find('#login button').click();
  await find('.card').first().waitFor();
  assert.equal(await find('.card').count(), 8);
  await fit('home');
  await shot('home');
  summary('解锁与示例');
  for (const width of [1366, 1080, 900, 768, 560, 414, 390, 360, 320]) {
    await page.setViewportSize({ width, height: width === 1366 ? 768 : 860 });
    await fit('homes ' + width);
    if ([1366, 390, 320].includes(width)) await shot('home-' + width);
  }
  summary('宽度');
  await page.setViewportSize({ width: 1440, height: 984 });
  await button('view', 'split').click();
  await find('#map-frame').waitFor();
  await click('detail');
  await find('#hero').waitFor();
  await shot('detail');
  await click('close');
  await disappear();
  summary('地图和详情');
  if (!process.argv.includes('--short')) {
    const until = async (test) => {
      const end = Date.now() + 5500;
      while (!(await test())) {
        if (Date.now() > end) throw Error('Condition not met');
        await wait(40);
      }
    };
    const cards = (n) => until(async () => (await find('.card').count()) === n);
    const formBtn = (id) =>
      find('#active [data-a="' + id + '"]')
        .first()
        .click();
    const change = async (name, value) => {
      const sel = find('.quick select[name="' + name + '"]');
      await sel.selectOption(value);
      await until(async () => (await sel.inputValue()) === value);
    };
    const u = await page.evaluate(() => sessionStorage.getItem('xj-session'));
    const call = async (type, data = {}) => {
      const resp = await fetch(base + '/api/action', {
        method: 'POST',
        headers: { authorization: 'Bearer ' + u, 'content-type': 'application/json' },
        body: JSON.stringify({ ...data, type }),
      });
      if (!resp.ok) throw Error('Unexpected status ' + type + ' ' + resp.status);
      return resp.json();
    };
    const stats = async () =>
      (await fetch(base + '/api/state', { headers: { authorization: 'Bearer ' + u } })).json();
    await click('point', 'example-03');
    await find('.detail-heading').getByText(/滨江/).waitFor();
    await fill('notes', '尚未保存');
    await formBtn('star');
    await find('#active .loved').waitFor();
    assert.equal(await input('notes').inputValue(), '尚未保存');
    await fill('notes', '只用于本机演练');
    await input('stage').selectOption('已联系');
    await submit();
    await disappear();
    await nav('saved');
    await cards(1);
    await nav('homes');
    await cards(8);
    await change('price', '0-2000');
    await cards(1);
    await click('reset');
    await cards(8);
    await click('filters');
    await fill('district', '西湖');
    await fill('maxRent', '3600');
    await submit();
    await disappear();
    await cards(2);
    await click('reset');
    await cards(8);
    await change('maxMinutes', '15');
    await until(async () => (await find('.card').count()) < 8);
    await click('reset');
    await cards(8);
    await change('sort', 'rent');
    await until(async () => (await find('.card').first().innerText()).includes('1,950'));
    await click('choose', 'example-01');
    await click('choose', 'example-02');
    await click('compare');
    await click('analyze');
    await find('#analysis li').first().waitFor();
    await shot('compare');
    await click('close');
    await disappear();
    await click('clear');
    summary('联动、收藏、筛选与房源对比');

    await click('intent');
    await fill('text', '杭州西湖区整租，预算4000元以内，二室');
    await input('localOnly').check();
    await submit();
    await button('apply-ai').waitFor();
    await click('apply-ai');
    await disappear();
    await click('reset');
    await cards(8);
    await click('space', 'real');
    await cards(0);
    await click('new');
    await click('extract');
    await fill('text', '杭州西湖区某小区，整租，月租3600元，两室一厅，66㎡，近地铁。');
    await input('localOnly').check();
    await submit();
    await click('review-room');
    assert.equal(await input('rent').inputValue(), '3600');
    assert.equal(await input('area').inputValue(), '66');
    await fill('title', '试用住宅一号');
    await fill('url', 'https://example.org/unit/1?utm_source=test');
    await fill('placeQ', '黄龙');
    await click('places');
    await click('use-point', '0');
    await until(async () => !!(await input('lng').inputValue()));
    await find('#files').setInputFiles(resolve('web/photos/4208390.jpg'));
    await find('.file-row').first().waitFor();
    // A deterministic silent clip built from twelve browser-encoded VP8 frames.
    // Explicit timestamps keep this fixture independent of background tab throttling.
    const pictures = await page.evaluate(() => {
      const c = document.createElement('canvas');
      c.width = 320;
      c.height = 240;
      const context = c.getContext('2d');
      return Array.from({ length: 12 }, (_, i) => {
        context.fillStyle = '#174734';
        context.fillRect(0, 0, 320, 240);
        context.fillStyle = 'white';
        context.fillRect(8 + i * 13, 42, 62, 96);
        return c.toDataURL('image/webp', 0.8).split(',')[1];
      });
    });
    const video = testFilm(pictures);
    assert(video.length > 150);
    await find('#files').setInputFiles({ name: 'test.webm', mimeType: 'video/webm', buffer: Buffer.from(video) });
    await until(async () => (await find('.file-row').count()) === 2);
    await submit();
    await disappear();
    await cards(1);
    await until(() =>
      find('.card img')
        .first()
        .evaluate((img) => img.naturalWidth > 0)
    );
    const first = (await call('search')).items[0];
    assert(first.point);
    assert(first.media[0].url.startsWith('local:'));
    assert.equal(first.url, 'https://example.org/unit/1');
    await click('detail');
    await click('gallery', '1');
    await find('#hero video').waitFor();
    const decoded = await find('#hero video').evaluate(async (v) => {
      v.muted = true;
      await v.play();
      const end = Date.now() + 5000;
      while (v.currentTime < 0.15 && Date.now() < end) await new Promise((ok) => setTimeout(ok, 40));
      return [v.videoWidth, v.videoHeight, v.currentTime > 0];
    });
    assert.deepEqual(decoded, [320, 240, true]);
    summary('WebM 实际解码播放');
    await click('edit');
    await fill('rent', '3280');
    await submit();
    await disappear();
    await cards(1);
    await until(async () => (await find('.card').first().innerText()).includes('3,280'));
    assert.equal((await call('listing.get', { id: first.id })).history.length, 2);
    summary('提取、图片上传、编辑和价格变化');
    await click('commute');
    await click('add-dest');
    await fill('placeQ', '武林广场');
    await click('places');
    await click('use-point', '0');
    await until(async () => !!(await input('lng').inputValue()));
    await click('pick');
    await find('#point-map .picker').click({ position: { x: 180, y: 160 } });
    assert(await input('lat').inputValue());
    await click('places');
    await click('use-point', '0');
    await input('mode').selectOption('driving');
    await submit();
    await disappear();
    await until(async () => (await find('.card').first().innerText()).includes('约'));
    const goal = (await stats()).trip;
    assert(goal.point);
    assert.equal(goal.mode, 'driving');
    await click('new');
    await click('manual');
    await fill('title', '城东测试房');
    await fill('city', '杭州');
    await fill('rent', '3200');
    await fill('lng', '120.20');
    await fill('lat', '30.28');
    await fill('address', '演示地点');
    await fill('room' + 's', '2');
    await submit();
    await disappear();
    await cards(2);
    await click('new');
    await click('paste');
    await fill(
      'json',
      JSON.stringify({ items: [{ title: '另一套测试房', rent: 2900, url: 'https://example.org/unit/4' }] })
    );
    await submit();
    await click('import-selection');
    await disappear();
    await cards(3);
    await click('save-watch');
    await fill('name', '测试订阅');
    await submit();
    await disappear();
    await nav('watch');
    await button('run-watch').waitFor();
    await click('run-watch');
    await until(async () => (await find('main#main').innerText()).includes('新增 0 套'));
    await click('toggle-watch');
    await find('.watch .badge').filter({ hasText: '自动刷新' }).waitFor();
    await click('toggle-watch');
    await find('.watch .badge').filter({ hasText: '手动刷新' }).waitFor();
    await shot('watches');
    summary('终点、地图选点、订阅与导入');
    const newClip = await call('listing.import', {
      items: [{ title: '扩展模拟新房', rent: 2499, source: 'browser', url: 'https://example.org/clip-test' }],
    });
    await nav('homes');
    await cards(4);
    await find('#search [name="q"]').fill('不要覆盖正在输入的内容');
    await call('listing.remove', { id: newClip.items[0].id, confirmed: true });
    await page.evaluate(() => window.dispatchEvent(new Event('focus')));
    await wait(200);
    assert.equal(await find('#search [name="q"]').inputValue(), '不要覆盖正在输入的内容');
    await find('#search [name="q"]').fill('');
    await page.evaluate(() => {
      document.activeElement.blur();
      window.dispatchEvent(new Event('focus'));
    });
    await cards(3);
    summary('变更感知与未保存输入保护');

    const fixtureCalls = { feed: 0, post: 0, route: 0, chat: 0 };
    server = createServer(async (req, res) => {
      const url = new URL(req.url, 'http://127.0.0.1');
      const data = [];
      for await (const chunk of req) data.push(chunk);
      const send = (out) => {
        res.setHeader('content-type', 'application/json');
        res.end(JSON.stringify(out));
      };
      if (url.pathname === '/feed') {
        fixtureCalls.feed++;
        send({
          items: [
            {
              id: 'five',
              title: '杭州城南两室整租',
              city: '杭州',
              area: 70,
              rent: 3800,
              url: 'https://example.org/listing/5',
              description: '整租，月租3800元',
              media: [{ kind: 'image', url: 'https://example.org/pic.jpg' }],
            },
          ],
        });
      } else if (url.pathname.startsWith('/route/v1/driving/')) {
        fixtureCalls.route++;
        send({ code: 'Ok', routes: [{ distance: 14362, duration: 1310 }] });
      } else if (url.pathname === '/v1/chat/completions') {
        fixtureCalls.chat++;
        send({ choices: [{ message: { role: 'assistant', content: '连接正常' } }] });
      } else if (url.pathname === '/post') {
        fixtureCalls.post++;
        if (
          req.headers.authorization !== 'Bearer local-ui-auth-sample' ||
          !req.headers['content-type'].startsWith('multipart/form-data') ||
          !Buffer.concat(data).includes('media_1')
        ) {
          res.statusCode = 401;
          send({ ok: false });
          return;
        }
        send({ ok: true, id: 'demo-local-post', url: 'https://example.org/post/5' });
      } else {
        res.statusCode = 404;
        send({ ok: false });
      }
    });
    server.listen(0, '127.0.0.1');
    await once(server, 'listening');
    const origin = 'http://127.0.0.1:' + server.address().port;
    await nav('integration');
    await button('pair').waitFor();
    await shot('integration');
    await click('pair');
    assert((await find('#token-value').inputValue()).startsWith('xjp_'));
    await click('close');
    await disappear();
    await click('revoke', 'peer');
    await click('clip-help');
    await click('clip');
    await find('#token-value').waitFor();
    assert((await find('#token-value').inputValue()).startsWith('xjc_'));
    await click('close');
    await disappear();
    await click('revoke', 'clip');
    await until(async () => !(await stats()).integration.clipUntil);
    summary('配对与撤权');
    await find('a[href="#settings"]').first().click();
    for (const [k, url] of [
      ['feed', origin + '/feed'],
      ['route', origin],
      ['ai', origin + '/v1/chat/completions'],
    ]) {
      await click('config', k);
      await fill('url', url);
      if (k === 'feed') await fill('label', '内存订阅');
      await submit();
      await disappear();
    }
    await click('ai-test');
    await find('.modal-body').getByText('模型连通').waitFor();
    await click('close');
    await disappear();
    assert.equal(fixtureCalls.chat, 1);
    await shot('settings');
    await nav('homes');
    await cards(3);
    await click('detail', first.id);
    await click('plan');
    await find('#road-info').getByText(/OSRM/).waitFor();
    assert.equal(fixtureCalls.route, 1);
    await click('plan');
    await find('#road-info').getByText(/缓存/).waitFor();
    assert.equal(fixtureCalls.route, 1);
    await click('close');
    await disappear();
    await click('discover');
    await find('.site-link').first().waitFor();
    await shot('discover');
    await click('sites-all');
    await find('input[name="sites"][value="feed"]').check();
    assert.equal(await find('input[name="sites"]:checked').count(), 1);
    await submit();
    await button('import-selection').waitFor();
    assert.equal(fixtureCalls.feed, 1);
    await click('import-selection');
    await disappear();
    await cards(4);
    await click('detail', (await call('search', { q: '城南' })).items[0].id);
    await find('.detail-heading').getByText(/城南/).waitFor();
    await click('close');
    await disappear();
    summary('模型、授权订阅、路网、缓存');
    await nav('post');
    await click('channel');
    await input('provider').selectOption('webhook');
    await fill('url', origin + '/post');
    await fill('label', '本机模拟提交');
    await fill('key', 'local-ui-auth-sample');
    await submit();
    await disappear();
    await click('ai-draft');
    await fill('text', '杭州西湖区求租两室整租，月租 4300 元以内。');
    await input('localOnly').check();
    await submit();
    await input('title').waitFor();
    assert((await input('text').inputValue()).length > 8);
    await fill('title', '仅用于内存演练的求租信息');
    await find('#files').setInputFiles(resolve('web/photos/18470967.jpg'));
    await find('.file-row').waitFor();
    await submit();
    await disappear();
    await click('preview');
    assert.equal(fixtureCalls.post, 0);
    await find('input[name="targets"]').first().check();
    await submit();
    assert.equal(fixtureCalls.post, 0);
    await input('confirmed').check();
    await submit();
    await find('#modal').getByText('平台已确认').waitFor();
    assert.equal(fixtureCalls.post, 1);
    await click('close');
    await disappear();
    await click('preview');
    assert(await input('targets').isDisabled());
    await click('handoff', 'douban');
    await find('#handoff a').waitFor();
    assert.equal(fixtureCalls.post, 1);
    await click('close');
    await disappear();
    await find('#main').getByText('待手动发布').waitFor();
    await shot('posts');
    summary('草稿、预览、确认、一键提交、手工分流');
    for (const width of [1180, 880, 560, 390, 320]) {
      await page.setViewportSize({ width, height: 842 });
      for (const tab of ['post', 'integration', 'watch', 'homes', 'saved']) {
        await nav(tab);
        await page.waitForTimeout(95);
        await fit(tab + ' ' + width);
        if (tab === 'homes') {
          await click('new');
          await click('manual');
          await fit('edit ' + width);
          await click('close');
          await disappear();
          await click('discover');
          await button('links').waitFor();
          await fit('discover ' + width);
          await click('close');
          await disappear();
        }
      }
      await find('a[href="#settings"]').first().click();
      await button('config', 'feed').waitFor();
      await fit('services ' + width);
    }
    await click('lock');
    await find('#login').waitFor();
    assert.equal(await find('#pin').inputValue(), '');
    assert.equal(await page.evaluate(() => sessionStorage.getItem('xj-session')), null);
    summary('多宽度与锁定');
  }
  assert.deepEqual(issues, []);
  console.log(mode, Object.keys(counts).length, 'groups passed', Object.keys(counts).join('、'));
} catch (e) {
  console.log('after', step, issues);
  if (page) {
    const notice = await page
      .locator('#dialog-message:visible,#toast:visible,#login-message:visible')
      .allTextContents()
      .catch(() => []);
    console.log('notice', notice);
    if (
      !(await page
        .locator('#token-value')
        .count()
        .catch(() => 1))
    )
      await page.screenshot({ path: join(qa, mode + '-debug.png') }).catch(() => {});
  }
  throw e;
} finally {
  await browser?.close();
  if (server) server.close();
  processApp.kill();
  await closedApp;
  const target = await realpath(db);
  if (dirname(target) === (await realpath(tmpdir())) && /^xunju-check-[a-z0-9]{6}$/i.test(basename(target)))
    await rm(target, { recursive: true, force: true });
}
function testFilm(pictures) {
  const num = (value, n = 1) => {
    const b = Buffer.alloc(n);
    b.writeUIntBE(value, 0, n);
    return b;
  };
  const part = (id, ...fragments) => {
    const body = Buffer.concat(fragments.map((s) => (typeof s === 'string' ? Buffer.from(s) : s)));
    return Buffer.concat([Buffer.from(id, 'hex'), num(0x10000000 + body.length, 4), body]);
  };
  const header = part(
    '1a45dfa3',
    part('4286', num(1)),
    part('42f7', num(1)),
    part('42f2', num(4)),
    part('42f3', num(8)),
    part('4282', 'webm'),
    part('4287', num(2)),
    part('4285', num(2))
  );
  const duration = Buffer.alloc(8);
  duration.writeDoubleBE(pictures.length * 100);
  const info = part(
    '1549a966',
    part('2ad7b1', num(1000000, 3)),
    part('4d80', 'xunju'),
    part('5741', 'xunju'),
    part('4489', duration)
  );
  const tracks = part(
    '1654ae6b',
    part(
      'ae',
      part('d7', num(1)),
      part('73c5', num(1)),
      part('83', num(1)),
      part('86', 'V_VP8'),
      part('e0', part('b0', num(320, 2)), part('ba', num(240)))
    )
  );
  const blocks = pictures.map((base64, i) => {
    const image = Buffer.from(base64, 'base64');
    const pos = image.indexOf('VP8 ');
    assert(pos >= 12);
    return part(
      'a3',
      num(129),
      num(i * 100, 2),
      num(128),
      image.subarray(pos + 8, pos + 8 + image.readUInt32LE(pos + 4))
    );
  });
  return Buffer.concat([header, part('18538067', info, tracks, part('1f43b675', part('e7', num(0)), ...blocks))]);
}
