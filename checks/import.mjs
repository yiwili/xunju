// Requires Node 22+, playwright-core and Chrome/Edge with the CDP Extensions
// domain. All source pages are synthetic. No account or real clipboard is used.
import assert from 'node:assert/strict'
import { spawn, execFileSync } from 'node:child_process'
import { once } from 'node:events'
import { existsSync } from 'node:fs'
import { mkdtemp, rmdir, unlink, mkdir, readFile, writeFile, rm } from 'node:fs/promises'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { setTimeout as delay } from 'node:timers/promises'
import { chromium } from 'playwright-core'
import { testSourcePages } from './import-pages.mjs'

const root = fileURLToPath(new URL('../', import.meta.url))
let endpoint, extension
const fixtureURL = 'https://hz.zu.ke.com/fixture/'
const browsers = process.env.XUNJU_BROWSER ? [process.env.XUNJU_BROWSER] : [
  'C:/Program Files/Google/Chrome/Application/chrome.exe',
  'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe'
].filter(existsSync)
assert.ok(browsers.length, 'Set XUNJU_BROWSER to a local Chrome or Edge executable')

async function until(probe, message, timeout = 6000) {
  const end = Date.now() + timeout
  do {
    const value = await probe()
    if (value) return value
    await delay(35)
  } while (Date.now() < end)
  throw new Error(message)
}

async function withService(run) {
  const dir = await mkdtemp(path.join(os.tmpdir(), 'xunju-import-'))
  const exe = path.join(dir, process.platform === 'win32' ? 'test-service.exe' : 'test-service')
  let child
  try {
    execFileSync('go', ['build', '-o', exe, '.'], { cwd: root, windowsHide: true })
    child = spawn(exe, ['--data-dir=:memory:', '--port=0'], { cwd: dir, windowsHide: true, stdio: ['ignore', 'pipe', 'ignore'] })
    let output = ''
    child.stdout.setEncoding('utf8')
    child.stdout.on('data', text => { output += text })
    const pin = await until(() => {
      if (child.exitCode !== null) throw new Error('Cannot start a new in-memory app. ')
      return output.match(/控制码\s+(\d{8})/)?.[1]
    }, 'App startup timed out')
    endpoint = output.match(/http:\/\/127\.0\.0\.1:\d+/)?.[0]
    assert.ok(endpoint)
    output = ''
    extension = path.join(dir, 'test-extension')
    await mkdir(extension)
    for (const name of ['manifest.json','popup.js','popup.html','popup.css','extract.js']) {
      const content = await readFile(path.join(root, 'browser', name),'utf8')
      await writeFile(path.join(extension,name),content.replaceAll('http://127.0.0.1:17867',endpoint))
    }
    async function post(route, data, auth) {
      if (child.exitCode !== null) throw new Error('Test service exited')
      const headers = { 'Content-Type': 'application/json' }
      if (auth) headers.Authorization = 'Bearer ' + auth
      const r = await fetch(endpoint + route, { method: 'POST', redirect: 'error', headers, body: JSON.stringify(data), signal: AbortSignal.timeout(6000) })
      assert.equal(r.status, 200, 'Local test service rejected ' + route)
      return r.json()
    }
    const { session } = await post('/api/login', { pin })
    const action = (type, data = {}) => post('/api/action', { type, ...data }, session)
    await run(action)
  } finally {
    if (child && child.exitCode === null) {
      const done = once(child, 'exit')
      child.kill()
      await done
    }
    if (existsSync(exe)) await unlink(exe)
    if(extension && path.dirname(extension)===dir && path.basename(extension)==='test-extension') await rm(extension,{recursive:true,force:true})
    await rmdir(dir)
  }
}

// Toolbar popups are extension targets, separate from normal Playwright pages.
// CDP invokes the real toolbar action and grants activeTab for the fixture only.
async function popupSession(cdp, targetId) {
  const { sessionId } = await cdp.send('Target.attachToTarget', { targetId, flatten: false })
  let seq = 0
  const send = (method, params = {}) => new Promise((resolve, reject) => {
    const id = ++seq
    const listener = event => {
      if (event.sessionId !== sessionId) return
      const reply = JSON.parse(event.message)
      if (reply.id !== id) return
      cleanup()
      if (reply.error) reject(new Error(reply.error.message))
      else resolve(reply.result)
    }
    const cleanup = () => {
      clearTimeout(timer)
      cdp.off('Target.receivedMessageFromTarget', listener)
    }
    const timer = setTimeout(() => {
      cleanup()
      reject(new Error('popup protocol timeout ' + method))
    }, 6000)
    cdp.on('Target.receivedMessageFromTarget', listener)
    cdp.send('Target.sendMessageToTarget', {
      sessionId, message: JSON.stringify({ id, method, params })
    }).catch(e => { cleanup(); reject(e) })
  })
  const evaluate = async expression => {
    const { result, exceptionDetails } = await send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true })
    if (exceptionDetails) throw new Error(exceptionDetails.exception?.description || exceptionDetails.text)
    return result.value
  }
  return { send, evaluate }
}

const pageCSS = '<meta charset="utf-8"><style>img,video{width:120px;height:85px} article{padding:8px} .hidden{display:none}</style>'
const fixtures = {
  list: '<title>测试租房</title><main>' +
    '<article data-listing><h2><a href="/zufang/H1.html?spm=test&token=fake">整租 · 测试房甲 2室1厅</a></h2>' +
    '<span data-city>杭州</span><span data-district>西湖区</span><p>近公园，61.5㎡，3,200元/月</p>' +
    '<time datetime="2025-07-08">发布日期</time><img src="/room1.jpg"><video src="/walkthrough.mp4"></video>' +
    '<img src="/signed-room.jpg?signature=fake"><img class="avatar" src="/avatar.png">' +
    '<p class="hidden">hidden-content 8200元/月</p><section aria-hidden="true">aria-secret</section>' +
    '<form>form-secret<input value="hidden-field"></form><p>微信号：sample_id</p></article>' +
    '<article data-listing><h2><a href="/zufang/H2.html">转租 · 测试房乙</a></h2><p>45 平米，月租 2500元</p><img src="/room2.jpg"></article>' +
    '<article hidden><h2><a href="/zufang/H3.html">不可见</a></h2></article>' +
    '<article><a href="/zufang/H4.html"><h2>多房源拼接</h2></a><a href="/zufang/H5.html">第二套</a></article>' +
    '<article><h2><a href="/zufang/H1.html">重复</a></h2></article></main><aside>private sidebar</aside>',
  single: '<title>授权详情</title><main><h1>独立房源 · 两室一厅</h1><p>押金3000元，短租320元/天</p>' +
    '<img src="/cover.jpg"><div aria-hidden="true"><img src="/hidden.jpg"></div><p>可整租</p></main>',
  locked: '<title>安全验证</title><main><h1>受限内容</h1><input type="password"></main>',
  unknown: '<main><a href="/zufang/one.html">第一套</a><a href="/zufang/two.html">第二套</a></main>',
  many: Array.from({ length: 34 }, (_, i) => '<article><h2><a href="/zufang/m' + i + '.html">房源 ' + i + '</a></h2></article>').join('')
}

async function checkBrowser(executablePath, action) {
  const context = await chromium.launchPersistentContext('', {
    executablePath, headless: true, ignoreDefaultArgs: ['--disable-extensions'],
    args: ['--enable-unsafe-extension-debugging', '--disable-background-networking', '--disable-component-update', '--disable-sync',
      '--no-first-run', '--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1', '--no-proxy-server']
  })
  try {
    const browser = context.browser()
    const cdp = await browser.newBrowserCDPSession()
    const { id } = await cdp.send('Extensions.loadUnpacked', { path: extension })
    const page = context.pages()[0]
    await context.route('**/*', async route => {
      const u = route.request().url()
      if (u.startsWith(fixtureURL) && Object.hasOwn(fixtures, u.slice(fixtureURL.length))) {
        return route.fulfill({ contentType: 'text/html; charset=utf-8', body: pageCSS + fixtures[u.slice(fixtureURL.length)] })
      }
      if (u === endpoint + '/api/clip') return route.continue()
      return route.abort()
    })
    await testSourcePages(page)
    const getPopup = async () => (await cdp.send('Target.getTargets')).targetInfos.find(t => t.url === 'chrome-extension://' + id + '/popup.html')
    const open = async fixture => {
      await page.goto(fixtureURL + fixture)
      await page.bringToFront()
      const tabs = (await cdp.send('Target.getTargets', { filter: [{ type: 'tab' }] })).targetInfos
      const { targetId } = tabs.find(t => t.url === fixtureURL + fixture)
      await cdp.send('Extensions.triggerAction', { id, targetId })
      const popup = await until(getPopup, 'Missing real extension popup')
      const { evaluate } = await popupSession(cdp, popup.targetId)
      await until(() => evaluate('document.readyState === "complete"'), 'Popup not ready')
      // Keep clipboard content in this short-lived target, never the system.
      await evaluate('Object.defineProperty(navigator,"clipboard",{value:{writeText:async t=>{window.fixtureCopy=t}}})')
      const select = selector => 'document.querySelector(' + JSON.stringify(selector) + ')'
      const click = selector => evaluate(select(selector) + '.click()')
      const type = (selector, value) => evaluate(select(selector) + '.value=' + JSON.stringify(value) + '; void 0')
      const wait = expression => until(() => evaluate(expression), 'Popup condition failed: ' + expression)
      const close = async () => {
        await click('#cancel').catch(() => {})
        await until(async () => !(await getPopup()), 'Cancel did not close popup')
      }
      assert.equal(await evaluate('document.querySelector("#scan").disabled'), true)
      assert.equal(await evaluate('document.querySelector("#token").value'), '')
      await click('#allowed')
      await click('#scan')
      await wait('!document.querySelector("#scan").disabled')
      return { evaluate, click, type, wait, close }
    }
    const first = await open('list')
    assert.equal(await first.evaluate('document.querySelectorAll("article").length'), 2)
    await first.click('#copy')
    const entries = JSON.parse(await first.evaluate('fixtureCopy')).items
    assert.equal(entries[0].source, 'beike')
    assert.equal(entries[0].rent, 3200)
    assert.equal(entries[0].area, 61.5)
    assert.equal(entries[0].rooms, 2)
    assert.equal(entries[0].city, '杭州')
    assert.equal(entries[0].district, '西湖区')
    assert.equal(entries[0].url, 'https://hz.zu.ke.com/zufang/H1.html')
    assert.equal(entries[0].published, Date.parse('2025-07-08'))
    assert.deepEqual(entries[0].media.map(x => x.kind), ['image', 'video'])
    assert.equal(entries[1].rent, 2500)
    assert.equal(entries[1].media.length, 1)
    assert.match(entries[1].media[0].url, /room2.jpg$/)
    assert.doesNotMatch(JSON.stringify(entries), /hidden-|secret|avatar|sample_id|signature|spm=|token=|private sidebar/)
    await first.click('#all')
    assert.equal(await first.evaluate('document.querySelector("#send").disabled'), true)
    await first.click('article .pick')
    await first.click('article .toggle')
    await first.wait('document.querySelector("#send").getBoundingClientRect().bottom <= innerHeight')
    await first.type('article [name=rent]', '-2')
    await first.click('#copy')
    await first.wait('document.querySelector("#status").textContent.includes("请检查")')
    await first.type('article [name=rent]', '3100')
    await first.click('article .media input')
    await first.click('#send')
    await first.wait('document.querySelector("#status").textContent.includes("请先粘贴")')
    const old = await action('integration.clip')
    await action('integration.clipRevoke')
    await first.type('#token', old.code)
    await first.click('#copy')
    const copy = await first.evaluate('fixtureCopy')
    assert.ok(!copy.includes(old.code))
    const selected = JSON.parse(copy).items
    assert.equal(selected.length, 1)
    assert.equal(selected[0].rent, 3100)
    assert.equal(selected[0].media.length, 1)
    assert.equal(selected[0].media[0].kind, 'video')
    await first.click('#send')
    await first.wait('document.querySelector("#status").textContent.includes("已撤销")')
    assert.equal(await first.evaluate('document.querySelector("#token").value'), '')
    const { code } = await action('integration.clip')
    await first.type('#token', code)
    await first.click('#send')
    await first.wait('document.querySelector("#status").textContent.includes("已导入 1 条")')
    const saved = await action('search', { sources: ['beike'] })
    assert.equal(saved.items.length, 1)
    assert.equal(saved.items[0].rent, 3100)
    assert.equal(saved.items[0].media[0].kind, 'video')
    await action('integration.clipRevoke')
    await first.close()
    const single = await open('single')
    await single.click('#copy')
    const one = JSON.parse(await single.evaluate('fixtureCopy')).items[0]
    assert.equal(one.rent, undefined)
    assert.equal(one.rooms, 2)
    assert.equal(one.media.length, 1)
    await single.close()
    for (const fixture of ['locked', 'unknown']) {
      const blocked = await open(fixture)
      assert.ok(await blocked.evaluate('document.querySelector("#review").hidden && document.querySelector("#status").classList.contains("error")'))
      await blocked.close()
    }
    const many = await open('many')
    assert.equal(await many.evaluate('document.querySelectorAll("article").length'), 30)
    await many.close()
    assert.equal((await action('search', { sources: ['beike'] })).items.length, 1)
    console.log(path.basename(executablePath), browser.version(), 'PASS · 13 synthetic pages, MV3 popup, consent, privacy, selection, edit, media, clipboard, revoke, Go import, cancellation, cap')
  } finally {
    await context.close()
  }
}

await withService(async action => {
  for (const executable of browsers) await checkBrowser(executable, action)
})
