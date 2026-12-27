// End-to-end checks for two independent executables. Only freshly spawned
// in-memory services and synthetic, loopback OneBot peers are used.
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { stat } from 'node:fs/promises';
import { request } from 'node:http';
import { createRequire } from 'node:module';
import { createServer } from 'node:net';
import { isAbsolute, join } from 'node:path';
import { setTimeout as wait } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

const host = '127.0.0.1';
const xjRoot = fileURLToPath(new URL('../', import.meta.url));
const { SHIJIA_ROOT: root, SHIJIA_EXE: shijia, XJ_EXE: xunju } = process.env;
const ports = [17866, 17867];
const reservations = [],
  children = [],
  peers = [];
const counts = {
  services: 0,
  peers: 0,
  pairings: 0,
  queries: 0,
  blocked: 0,
  notices: 0,
  newHomes: 0,
  priceDrops: 0,
  receipts: 0,
  replays: 0,
  cancelled: 0,
  unconfirmed: 0,
  redactionChecks: 0,
};
let stage = '检查本机安装',
  socketFailure = false,
  stopping = false,
  failedAt = 0;
let WebSocketServer;

// Do not expose thrown request data, child stdout, tokens, PINs or chat text
// to CI or to an exception reporter. Only controlled stage names are logged.
function check(ok) {
  if (!ok || socketFailure) {
    const err = Error();
    if (!failedAt) failedAt = Number(/bridge\.mjs:(\d+):/.exec(err.stack.split('\n')[2])?.[1]) || 0;
    throw err;
  }
}
function safeReply(text) {
  check(typeof text === 'string' && text.length > 0);
  check(
    !/原帖指纹|私人备注|私有门牌|私人描述|个人终点|房源编号标记|example\.(?:org|invalid)|https?:|30\.1234|120\.1234|30\.1357|120\.1357|(?:xj[apqc]|sj[ap])_[\w-]+|\b1[3-9]\d{9}\b/i.test(
      text,
    ),
  );
  counts.redactionChecks++;
}
async function eventually(probe, ms = 8000) {
  const end = Date.now() + ms;
  while (Date.now() < end) {
    if (socketFailure || stopping) throw Error();
    const result = await probe();
    if (result) return result;
    await wait(15);
  }
  throw Error();
}

// Detect contention by binding, never by probing an existing application.
// Reserve both ports before starting either program.
async function reserve(port) {
  const server = createServer((socket) => socket.destroy());
  server.listen({ host, port, exclusive: true });
  await once(server, 'listening');
  reservations.push(server);
  return server;
}
async function release(server) {
  if (server.listening) await new Promise((resolve) => server.close(resolve));
}
function terminateOwnProcesses() {
  for (const child of children) {
    if (child.exitCode === null && child.signalCode === null && !child.killed) child.kill();
  }
}
process.once('exit', terminateOwnProcesses);
for (const signal of ['SIGINT', 'SIGTERM'])
  process.once(signal, () => {
    stopping = true;
    terminateOwnProcesses();
  });

async function launch(exe, cwd, port, reserved, extra = []) {
  await release(reserved);
  const child = spawn(exe, [...extra, '--port', String(port), '--data-dir', ':memory:'], {
    cwd,
    windowsHide: true,
    stdio: ['ignore', 'pipe', 'pipe'],
  });
  children.push(child);
  let output = '',
    failed = false;
  child.once('error', () => {
    failed = true;
  });
  child.stderr.resume();
  child.stdout.setEncoding('utf8');
  const append = (part) => {
    if (output.length < 4096) output += part;
  };
  child.stdout.on('data', append);
  const live = () => !failed && child.exitCode === null && child.signalCode === null && !child.killed;
  const pin = await eventually(() => {
    check(live());
    if (!output.includes('http://' + host + ':' + port)) return null;
    return /控制码\s+(\d{8})(?!\d)/u.exec(output)?.[1];
  }, 12000);
  child.stdout.off('data', append);
  child.stdout.resume();
  output = '';
  let session = '';
  async function call(path, body, expected = 200, token = session) {
    check(live() && path.startsWith('/') && !path.startsWith('//'));
    const data = body === undefined ? null : Buffer.from(JSON.stringify(body));
    const headers = {};
    if (data) {
      headers['Content-Type'] = 'application/json';
      headers['Content-Length'] = data.length;
    }
    if (token) headers.Authorization = 'Bearer ' + token;
    const result = await new Promise((resolve, reject) => {
      const req = request(
        {
          host,
          port,
          path,
          method: data ? 'POST' : 'GET',
          headers,
          agent: false,
          signal: AbortSignal.timeout(15000),
        },
        (res) => {
          const chunks = [];
          let size = 0;
          res.on('error', reject);
          res.on('data', (chunk) => {
            size += chunk.length;
            if (size > 8 * 1024 * 1024) res.destroy(Error());
            else chunks.push(chunk);
          });
          res.on('end', () => {
            try {
              resolve({ body: JSON.parse(Buffer.concat(chunks).toString('utf8')), code: res.statusCode });
            } catch {
              reject(Error());
            }
          });
        },
      );
      req.on('error', reject);
      req.end(data);
    });
    check(result.code === expected);
    if (expected >= 400) counts.blocked++;
    return result.body;
  }
  const login = await call('/api/login', { pin });
  session = login.session;
  check(typeof session === 'string' && session.startsWith(port === 17866 ? 'sja_' : 'xja_'));
  counts.services++;
  return {
    call,
    live,
    state: () => call('/api/state'),
    action: (type, fields = {}, expected) => call('/api/action', { type, ...fields }, expected),
  };
}

async function connectPeer(sj, platform) {
  const group = platform === 'qq';
  const account = group ? 78910001 : 67810001;
  const sender = group ? 78920002 : 67820002;
  const target = group ? 78930003 : sender;
  const server = new WebSocketServer({ host, port: 0 });
  peers.push(server);
  await once(server, 'listening');
  let socket,
    seq = 100,
    failAck = false;
  const sent = [];
  server.on('connection', (client) => {
    socket = client;
    client.on('error', () => {
      if (!stopping) socketFailure = true;
    });
    client.on('message', (raw) => {
      try {
        const { action, params, echo } = JSON.parse(raw.toString());
        let data;
        if (action === 'get_login_info') data = { user_id: account, nickname: '本机演练', online: true };
        else if (action === 'get_friend_list') data = [{ user_id: sender }];
        else if (action === 'get_group_list' && group) data = [{ group_id: target }];
        else {
          check(action === (group ? 'send_group_msg' : 'send_private_msg'));
          check(
            params[group ? 'group_id' : 'user_id'] === target &&
              params[group ? 'user_id' : 'group_id'] === undefined,
          );
          check(params.auto_escape === true);
          safeReply(params.message);
          sent.push(params.message);
          data = failAck ? {} : { message_id: ++seq };
          failAck = false;
        }
        client.send(JSON.stringify({ status: 'ok', retcode: 0, echo, data }));
      } catch {
        socketFailure = true;
        client.terminate();
      }
    });
  });
  function push(text, { mention = group, id = ++seq, room = target, from = sender } = {}) {
    socket.send(
      JSON.stringify({
        post_type: 'message',
        message_type: group ? 'group' : 'private',
        self_id: account,
        user_id: from,
        group_id: group ? room : undefined,
        group_name: group ? '本机演练群' : undefined,
        message_id: id,
        sender: { user_id: from, nickname: '演练成员' },
        message: [
          ...(mention ? [{ type: 'at', data: { qq: account } }] : []),
          { type: 'text', data: { text } },
        ],
      }),
    );
    return id;
  }
  async function ask(text) {
    const index = sent.length;
    push(text);
    const response = await eventually(() => sent[index]);
    check(sent.length === index + 1);
    return response;
  }
  const section = group ? 'qq' : 'bot';
  await sj.action('bot.start', {
    platform,
    driver: group ? 'napcat' : 'onebot',
    onebotUrl: 'ws://' + host + ':' + server.address().port + '/',
  });
  check((await sj.state())[section].status === 'online');
  const pair = await sj.action('bot.code', {
    platform,
    kind: group ? 'group' : 'private',
    ai: false,
    external: true,
    share: false,
  });
  if (group) push(pair.command, { mention: false });
  check((await ask(pair.command)).includes('已绑定'));
  const binding = (await sj.state())[section].bindings[0];
  check(binding?.active && !binding.ai && !binding.control && binding.external && !binding.alerts);
  if (group) {
    push('/找房', { mention: false });
    push('/收藏', { room: target + 1 });
    await eventually(async () => (await sj.action('bot.report', { platform, days: 1 })).group.ignored === 1);
    check(sent.length === 1);
    counts.blocked += 2;
  }
  counts.peers++;
  return {
    platform,
    id: binding.id,
    sent,
    ask,
    failNext: () => {
      failAck = true;
    },
  };
}

function listing(index, rent) {
  return {
    source: 'manual',
    sourceId: '房源编号标记' + index,
    title: '原帖指纹' + index,
    city: '杭州市',
    district: index === 2 ? '余杭区' : '滨江区',
    kind: index === 2 ? '合租' : '整租',
    rent,
    area: 41 + index,
    rooms: 2,
    address: '私有门牌' + index,
    description: '私人描述 带有虚构邮箱 nonperson@example.invalid',
    url: 'https://example.org/homes/fixture-' + index,
    point: { lat: 30.123451 + index / 1e6, lng: 120.123451 + index / 1e6, crs: 'wgs84' },
  };
}
async function exerciseQueries(sj, xj, wx, qq) {
  stage = '建立本机房源与通勤数据';
  await xj.action('geo.save', {
    name: '个人终点',
    mode: 'walking',
    point: { lat: 30.13571, lng: 120.13572, crs: 'wgs84' },
  });
  const home = await xj.action('listing.save', { listing: listing(1, 3210) });
  const marked = await xj.action('listing.mark', {
    id: home.id,
    favorite: true,
    notes: '私人备注 仅本机可见',
  });
  check(marked.favorite && marked.notes.includes('私人备注'));
  await xj.action('listing.save', { listing: listing(2, 4550) });
  const pair = async (group) => {
    const invitation = await xj.action('bot.code');
    check(invitation.code?.startsWith('xjp_'));
    await sj.action('home.pair', { code: invitation.code, group, allowAI: false });
    await sj.action('home.pair', { code: invitation.code, group, allowAI: false }, 403);
    const linked = (await sj.state()).homeConnection;
    check(linked.paired && !linked.allowAI && linked.group === group && (await xj.state()).bots.paired);
    counts.pairings++;
  };
  stage = '配对与一次性连接码';
  await sj.action('home.check', {}, 403);
  await pair(false);
  const direct = await sj.action('home.check', { query: '杭州 4000以内' });
  safeReply(JSON.stringify(direct));
  check(direct['数量'] === '1' && direct['房源']?.includes('3210元/月'));
  await sj.action('home.check', { query: 'https://example.invalid/forbidden' }, 400);
  await xj.action('bot.notifyTest', { confirmed: true }, 409);
  check((await qq.ask('/找房')).includes('无权'));
  counts.blocked++;
  async function query(peer) {
    const search = await peer.ask('/找房 杭州 4000以内');
    check(search.includes('3210元/月') && !search.includes('4550元/月'));
    const favorites = await peer.ask('/收藏');
    check(favorites.includes('3210元/月') && !favorites.includes('4550元/月'));
    const travel = await peer.ask('/通勤');
    check(
      travel.includes('估算') &&
        travel.includes('分钟') &&
        travel.includes('3210元/月') &&
        travel.includes('4550元/月'),
    );
    counts.queries += 3;
  }
  stage = '微信私聊读房源收藏和通勤';
  await query(wx);
  stage = '撤销只读授权后重新配对';
  await xj.action('bot.revoke');
  await sj.action('home.check', {}, 403);
  check(!/3210元|4550元/.test(await wx.ask('/找房')));
  counts.blocked++;
  await sj.action('home.remove');
  await pair(true);
  stage = '群聊授权和私有字段过滤';
  await query(qq);
  await sj.action('bot.update', { platform: 'qq', id: qq.id, external: false });
  check((await qq.ask('/收藏')).includes('无权'));
  counts.blocked++;
  await sj.action('bot.update', { platform: 'qq', id: qq.id, external: true });
  check((await qq.ask('/收藏')).includes('3210元/月'));
  counts.queries++;
  await sj.action('home.remove');
  check(!(await xj.state()).bots.paired && !(await sj.state()).homeConnection.paired);
  await sj.action('home.check', {}, 403);
}

async function exerciseNotifications(sj, xj, wx, qq) {
  async function authorize(peer) {
    await sj.action(
      'project.create',
      {
        platform: peer.platform === 'wechat' ? 'qq' : 'wechat',
        bindingId: peer.id,
        label: '平台不匹配',
      },
      404,
    );
    const project = await sj.action('project.create', {
      platform: peer.platform,
      bindingId: peer.id,
      label: '寻居本机演练',
    });
    check(project.token?.startsWith('sjp_'));
    // A notification token cannot be used for console access or housing queries.
    await sj.call('/api/state', undefined, 401, project.token);
    await xj.call('/v1/bot/query?tool=house_search', undefined, 403, project.token);
    await xj.action('config.save', { name: 'notify', enabled: true, key: project.token, remember: false });
    const state = await xj.state();
    check(state.configs.notify.hasKey && !state.configs.notify.remember);
    check(
      !JSON.stringify(state).includes(project.token) &&
        !JSON.stringify(await sj.state()).includes(project.token),
    );
    return project;
  }
  async function verify(peer, project, event, index, expected, final = 'sent') {
    check(typeof event === 'string' && event.length > 0);
    const text = await eventually(() => peer.sent[index]);
    check(text.includes(expected));
    const receipt = await eventually(async () => {
      const r = await xj.action('bot.receipt', { id: event });
      return r.status === final ? r : null;
    });
    check(receipt.event === event && !!receipt.id);
    const path = '/v1/notifications/' + receipt.id;
    const status = await sj.call(path, undefined, 200, project.token);
    check(status.status === final && status.platform === peer.platform && status.text === undefined);
    const again = await sj.call(
      '/v1/notifications',
      { eventId: event, title: '重复请求', text: '不应再次投递' },
      202,
      project.token,
    );
    check(again.id === receipt.id && again.repeat === true && again.status === final);
    check(peer.sent.length === index + 1);
    counts.receipts++;
    counts.replays++;
    if (final === 'sent') counts.notices++;
    else if (final === 'unknown') counts.unconfirmed++;
    return receipt;
  }
  async function testNotice(peer, project, uncertain = false) {
    const index = peer.sent.length;
    if (uncertain) peer.failNext();
    const receipt = await xj.action('bot.notifyTest', { confirmed: true });
    return verify(peer, project, receipt.event, index, '寻居通知测试', uncertain ? 'unknown' : 'sent');
  }
  async function watch(peer, project, seq, startPrice, newPrice) {
    const record = await xj.action('watch.save', {
      name: '本机订阅',
      filters: { city: '杭州市' },
      active: false,
      online: false,
      notify: true,
    });
    const baseline = await xj.action('watch.run', { id: record.id });
    check(baseline.count >= 2 && !baseline.receipt);
    const index = peer.sent.length;
    const entry = await xj.action('listing.save', { listing: listing(seq, startPrice) });
    check(entry.new === true);
    const first = await xj.action('watch.run', { id: record.id });
    check(first.message.includes('新增 1 套') && first.message.includes('降价 0 套'));
    await verify(peer, project, first.receipt, index, '发现新房源');
    check(peer.sent[index].includes(startPrice + '元/月'));
    counts.newHomes++;
    const unchanged = await xj.action('watch.run', { id: record.id });
    check(unchanged.message.includes('新增 0 套') && unchanged.message.includes('降价 0 套'));
    const edited = await xj.action('listing.save', { listing: { ...entry, rent: newPrice } });
    check(edited.id === entry.id && !edited.new);
    const cheaper = await xj.action('watch.run', { id: record.id });
    check(cheaper.message.includes('新增 0 套') && cheaper.message.includes('降价 1 套'));
    await verify(peer, project, cheaper.receipt, index + 1, '房源降价');
    check(peer.sent[index + 1].includes(newPrice + '元/月'));
    counts.priceDrops++;
    const repeated = await xj.action('watch.run', { id: record.id });
    check(repeated.message.includes('降价 0 套') && peer.sent.length === index + 2);
    return record.id;
  }
  stage = '微信定向授权和回执';
  const beforeWX = wx.sent.length,
    beforeQQ = qq.sent.length;
  const wp = await authorize(wx);
  await xj.action('bot.notifyTest', { confirmed: false }, 400);
  const sent = await testNotice(wx, wp);
  stage = '微信新房和降价订阅去重';
  const oldWatch = await watch(wx, wp, 3, 3780, 3480);
  check(qq.sent.length === beforeQQ);
  stage = 'QQ 授权隔离与旧订阅防转投';
  const qp = await authorize(qq);
  await sj.call('/v1/notifications/' + sent.id, undefined, 404, qp.token);
  await xj.action('bot.receipt', { id: sent.event }, 409);
  await xj.action('listing.save', { listing: listing(4, 3980) });
  const old = await xj.action('watch.run', { id: oldWatch });
  const denied = (await xj.state()).bots.receipts.find((r) => r.event === old.receipt);
  check(denied?.status === 'denied' && qq.sent.length === beforeQQ);
  counts.blocked++;
  await sj.action('project.remove', { id: wp.id, platform: 'wechat' });
  await sj.call('/v1/notifications/' + sent.id, undefined, 401, wp.token);
  stage = 'QQ 群提醒、订阅和未确认处理';
  await testNotice(qq, qp);
  await watch(qq, qp, 5, 3880, 3670);
  await testNotice(qq, qp, true);
  check(wx.sent.length === beforeWX + 3 && qq.sent.length === beforeQQ + 4);
  check(!(await xj.state()).bots.paired);
  stage = '断线队列和项目撤权';
  await sj.action('bot.stop', { platform: 'qq' });
  const pending = await xj.action('bot.notifyTest', { confirmed: true });
  check(pending.status === 'queued');
  const concurrent = await Promise.all(
    Array.from({ length: 4 }, () =>
      sj.call(
        '/v1/notifications',
        { eventId: pending.event, title: '重复请求', text: '不应再次入队' },
        202,
        qp.token,
      ),
    ),
  );
  check(concurrent.every((r) => r.id === pending.id && r.repeat === true && r.status === 'queued'));
  check((await sj.state()).notifications.pendingByPlatform.qq === 1);
  counts.replays += concurrent.length;
  await sj.action('project.remove', { platform: 'qq', id: qp.id });
  const queue = (await sj.state()).notifications.queue;
  check(queue.some((r) => r.id === pending.id && r.status === 'cancelled'));
  counts.cancelled++;
  await xj.action('bot.notifyTest', { confirmed: true }, 409);
  await sj.call('/v1/notifications', { eventId: 'revoked', title: '撤权', text: '不应提交' }, 401, qp.token);
  await xj.action('config.save', { name: 'notify', clear: true });
  await xj.action('bot.notifyTest', { confirmed: true }, 409);
  check(wx.sent.length === beforeWX + 3 && qq.sent.length === beforeQQ + 4);
  for (const peer of [wx, qq]) {
    const report = await sj.action('bot.report', { platform: peer.platform, days: 1 });
    check(report.totals.notifications === 3 && report.totals.aiAttempts === 0);
    check(report.totals.unknown === (peer === qq ? 1 : 0));
  }
}

async function main() {
  check([root, shijia, xunju].every((s) => s && isAbsolute(s)));
  check((await stat(shijia)).isFile() && (await stat(xunju)).isFile());
  WebSocketServer = createRequire(join(root, 'packages/wechat/package.json'))('ws').WebSocketServer;
  let sj;
  try {
    stage = '检查端口，若已占用则不连接';
    for (const port of ports) await reserve(port);
    stage = '启动独立内存服务';
    sj = await launch(shijia, root, ports[0], reservations[0], ['--root', root]);
    const xj = await launch(xunju, xjRoot, ports[1], reservations[1]);
    const state = await sj.state();
    check(!state.homeConnection.paired && state.bot.status === 'offline' && state.qq.status === 'offline');
    check(!(await xj.state()).bots.paired);
    stage = '微信和 QQ 本机 WebSocket 连接';
    const wx = await connectPeer(sj, 'wechat');
    const qq = await connectPeer(sj, 'qq');
    await exerciseQueries(sj, xj, wx, qq);
    await exerciseNotifications(sj, xj, wx, qq);
    check(!socketFailure);
  } finally {
    if (sj?.live())
      for (const platform of ['wechat', 'qq']) {
        try {
          await sj.action('bot.stop', { platform });
        } catch {}
      }
    stopping = true;
    for (const server of peers) {
      for (const ws of server.clients) ws.terminate();
      server.close();
    }
    for (const server of reservations) await release(server);
    const exits = children
      .filter((child) => child.exitCode === null && child.signalCode === null && child.pid)
      .map((child) => once(child, 'exit').catch(() => {}));
    terminateOwnProcesses();
    await Promise.all(exits);
  }
  console.log(JSON.stringify(counts));
}

main().catch(() => {
  console.error(
    '双服务联调未通过，检查步骤「' + stage + '」。' + (failedAt ? '请核对脚本第 ' + failedAt + ' 行。' : ''),
  );
  process.exitCode = 1;
});
