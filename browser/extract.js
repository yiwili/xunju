// Self-contained because scripting.executeScript serializes just this
// function into the isolated world of the user-selected top-level tab.
export function readVisiblePage() {
  const noPage = { error: '仅可读取公开网址下、已获授权的房源页面。' }
  const privateHost = host => !host.includes('.') || /(?:^|\.)(?:localhost|local|internal)$|^(?:0\.|127\.|10\.|192\.168\.|172\.(?:1[6-9]|2\d|3[01])\.|169\.254\.)/i.test(host)
  if (!/^https?:$/.test(location.protocol) || privateHost(location.hostname) || location.username || location.password) return noPage
  const domains = { 'ke.com': 'beike', 'lianjia.com': 'lianjia', 'anjuke.com': 'anjuke', '58.com': '58', 'ziroom.com': 'ziroom', 'xiaohongshu.com': 'xiaohongshu', 'douban.com': 'douban', 'weibo.com': 'weibo', 'v2ex.com': 'v2ex' }
  const domain = Object.keys(domains).find(d => location.hostname === d || location.hostname.endsWith('.' + d))
  const source = domains[domain] || 'browser'
  const clean = (s, n) => Array.from(String(s || '').replace(/\s+/g, ' ').trim()
    .replace(/(?:https?|ftp):\/\/[^\s<>"'，。；、]+/gi, '[链接]')
    .replace(/(?:sk-|tvly-|xj\w?_)[\w.-]{8,}|Bearer\s+\S+|(?:api[_-]?key|authorization|xsec_token|access_token|password|sessionid|cookie)\s*[:=]\s*[^\s,，。；;]+/gi, '[密钥]')
    .replace(/(?:\+?86[ -]?)?1[3-9](?:[ -]?\d){9}/g, '[电话]')
    .replace(/[\w.+-]+@[\w.-]+\.[a-z]{2,}/gi, '[邮箱]')
    .replace(/(?:微信(?:号)?|微[信心]|[VＶ][信X]|wechat|weixin|扣扣|QQ)\s*(?:[：:=号]\s*)?[a-z0-9_.-]{4,}/gi, '[联系信息]')
    .replace(/-?\d{1,3}\.\d{4,}\s*[,，/ ]\s*-?\d{1,3}\.\d{4,}/g, '[位置]')).slice(0, n).join('')
  const address = (raw, media = false) => {
    if (!raw || raw.length > 2048 || /[\\\r\n]/.test(raw)) return ''
    try {
      const u = new URL(raw, location.href)
      if (u.username || u.password || privateHost(u.hostname) || (media ? u.protocol !== 'https:' : !/^https?:$/.test(u.protocol))) return ''
      if (!media && u.hostname !== location.hostname && !(domain && (u.hostname === domain || u.hostname.endsWith('.' + domain)))) return ''
      for (const name of [...u.searchParams.keys()]) {
        if (/(?:token|auth|session|secret|api.?key|password|cookie|sign|ticket|x-amz-|x-oss-|x-goog-|x-cos-|ossaccesskeyid|policy|expires|^sig$|^key$)/i.test(name)) {
          if (media) return ''
          u.searchParams.delete(name)
        }
        if (!media && /^(?:utm_.*|spm|from|source|ref|xsec_source)$/i.test(name)) u.searchParams.delete(name)
      }
      u.hash = ''
      return u.href.length <= 2048 && !/(?:sk-|tvly-|xj\w?_)[\w.-]{8,}/i.test(decodeURIComponent(u.href)) ? u.href : ''
    } catch { return '' }
  }
  const exclude = 'script, style, template, noscript, form, nav, footer, aside, input, textarea, select, button, [contenteditable], [hidden], [inert], [aria-hidden="true"], [role="navigation"], [role="dialog"], .comments, .comment-list, .recommend, .recommendations'
  const visible = node => {
    if (!node || node.closest(exclude) || !node.getClientRects().length) return false
    if (node.checkVisibility) return node.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true })
    const style = getComputedStyle(node)
    return style.visibility === 'visible' && Number(style.opacity) > 0
  }
  const first = (root, selector) => Array.from(root.querySelectorAll(selector)).find(visible)
  const textOf = (element, limit = 4000) => {
    if (!element) return ''
    const walk = document.createTreeWalker(element, NodeFilter.SHOW_TEXT)
    let s = '', steps = 0, node
    while ((node = walk.nextNode()) && ++steps <= 800 && s.length < limit * 2) {
      if (node.nodeValue.trim() && visible(node.parentElement)) s += ' ' + node.nodeValue.slice(0, limit)
    }
    return clean(s, limit)
  }
  const gate = document.querySelector('input[type="password"], iframe[src*="captcha"], [class*="captcha"], [id*="captcha"]')
  if (/(?:^|\/)(?:login|passport|security|verify|captcha)(?:\/|$)/i.test(location.pathname) ||
      /登录|验证码|安全验证|访问受限|人机验证|请完成验证/.test(document.title) || (gate?.getClientRects().length && getComputedStyle(gate).visibility === 'visible')) {
    return { error: '当前页面需要登录或验证，已停止。完成后请重新打开房源页。' }
  }
  const cardSelector = [
    '[data-listing]', '[data-house-id]', '.content__list--item', '.zu-itemmod', '.house-cell',
    '.Z_list-item', '.rent-list-item', '.house-item', '.house-list > li', '.listBox > li',
    '.note-item', '.card-wrap[mid]', '.topic-list tr', '.cell:has(.item_title)', 'article'
  ].join(', ')
  const detailLink = /\/(?:zufang\/[^/]+\.html|chuzu\/[^/]+\.shtml|rentroom\/|z\/vr\/|z\/[^/]+\.html|explore\/|discovery\/item\/|group\/topic\/|t\/\d+|detail\/|house\/|listing\/)/i
  const heading = 'h1,h2,h3,h4,h5,[itemprop="name"],[data-title],.content__list--item--title,.house-title,.item_title,.title,.Z_name,.card-wrap .txt'
  const tel = 'a[href^="tel:"],a[href^="mailto:"]'
  const anchorsOf = root => Array.from(root.querySelectorAll('a[href]')).slice(0, 160)
    .filter(a => !a.matches(tel) && visible(a) && !/^(?:#|javascript:)/i.test(a.getAttribute('href')))
    .map(a => ({ a, url: address(a.href), detail: detailLink.test(a.pathname) })).filter(x => x.url)
  let cards = Array.from(document.querySelectorAll(cardSelector)).slice(0, 300)
    .filter(el => visible(el) && !first(el, cardSelector))
  const listing = cards.length > 1 || cards.some(el => el.tagName !== 'ARTICLE')
  if (!cards.length) {
    const main = first(document, 'main,[role="main"],.content__article,.topic-content,.note-content,.house-detail,#Main .box,.detail-content')
    if (main && new Set(anchorsOf(main).filter(x => x.detail).map(x => x.url)).size < 2) cards = [main]
  }
  const pageURL = address(location.href)
  const rows = [], seen = new Set()
  const roomCount = v => Number(v) || ({ 一: 1, 二: 2, 两: 2, 三: 3, 四: 4, 五: 5, 六: 6, 七: 7, 八: 8, 九: 9, 十: 10 }[v] || 0)
  let skipped = 0
  for (const card of cards.slice(0, 100)) {
    if (rows.length === 30) break
    const titleNode = first(card, heading)
    const links = anchorsOf(card)
    const targets = [...new Set(links.filter(x => x.detail).map(x => x.url))]
    if (targets.length > 1) { skipped++; continue }
    const mainLink = links.find(x => x.detail) || links.find(x => source === 'weibo' && x.a.closest('.from,.time')) ||
      links.find(x => titleNode && (titleNode.contains(x.a) || x.a.contains(titleNode))) ||
      links.find(x => x.a.matches('[data-listing-link],.cover,.title')) || (links.length === 1 ? links[0] : null)
    const url = listing ? mainLink?.url : (mainLink?.detail ? mainLink.url : pageURL)
    if (!url || seen.has(url) || (listing && url === pageURL)) { skipped++; continue }
    const title = textOf(titleNode, 140) || textOf(mainLink?.a, 140) || (!listing && textOf(first(document, 'h1'), 140))
    const description = textOf(card)
    if (!title || !description || /验证码|安全验证|访问受限|扫码登录|请先登录|登录后查看/.test(description)) { skipped++; continue }
    const text = description.normalize('NFKC')
    const row = { source, title, url, description, kind: '不限', media: [] }
    const rentText = textOf(first(card, '[data-rent],.content__list--item-price,.price,.rent,.money,.Z_price,[itemprop="price"]'), 60).normalize('NFKC')
    const basis = text.replace(/(?:押金|定金|物业费|管理费|停车费|服务费|中介费|水电费|网费)\s*[:：]?\s*[¥￥]?\s*[\d,]+(?:\.\d+)?\s*元?\s*(?:\/\s*月|每月|一个月)?/g, ' ')
    const prices = new Set([
      ...basis.matchAll(/(?:^|[^\d.\-~至到])(?:[¥￥]\s*)?(\d{1,3}(?:,\d{3})+|\d{2,7})(?:\.0{1,2})?\s*元?\s*(?:\/\s*(?:个)?月|每月|一个月)/g),
      ...basis.matchAll(/(?:月租(?:金)?|每月租金|租金每月)\s*(?:为|是|[:：])?\s*[¥￥]?\s*(\d{1,3}(?:,\d{3})+|\d{2,7})(?![\d./到至~\-])/g),
      ...rentText.matchAll(/^[¥￥]?\s*(\d{2,7})\s*元?$/g)
    ].map(m => Number(m[1].replaceAll(',', ''))))
    const [rent] = prices
    if (prices.size === 1 && rent > 0 && rent <= 1000000 && !/\d{2,7}\s*元?\s*[-—~至到]\s*[¥￥]?\s*\d{2,7}\s*元?\s*(?:\/\s*月|每月|一个月)/.test(text)) row.rent = rent
    const area = Number(text.match(/(?:^|[^\d.\-~至到])(\d{1,5}(?:\.\d{1,2})?)\s*(?:平方米|平米|m2|平(?:$|[，。/ ；]))/i)?.[1])
    if (area > 0 && area <= 10000) row.area = area
    const layout = text.match(/(?:^|[^\d])((\d{1,2}|[一二两三四五六七八九十])\s*(?:室|居室?|房)(?:\s*[\d一二两三四五六七八九十]+\s*厅)?(?:\s*[\d一二两三四五六七八九十]+\s*卫)?)/)
    if (layout && roomCount(layout[2]) > 0 && roomCount(layout[2]) <= 80) {
      row.rooms = roomCount(layout[2])
      row.layout = layout[1]
    }
    row.kind = ['转租', '整租', '合租'].find(k => text.includes(k) && !text.includes('不' + k) && !text.includes('非' + k)) || '不限'
    const when = first(card, 'time[datetime]')
    const published = when && Date.parse(when.dateTime)
    if (published > 0 && published <= Date.now() + 300000) row.published = published
    for (const [key, selector] of [['city', '[data-city],.city-name'], ['district', '[data-district],.district-name'], ['address', '[data-address],.house-address,.location-name']]) {
      const v = textOf(first(card, selector), key === 'address' ? 160 : 40)
      if (v) row[key] = v
    }
    for (const el of card.querySelectorAll('img,video')) {
      if (row.media.length === 24) break
      if (!visible(el) || el.closest('.avatar,.logo,.user-info,.author,[class*="avatar"]')) continue
      const bounds = el.getBoundingClientRect()
      if (bounds.width < 52 || bounds.height < 40) continue
      const kind = el.tagName === 'VIDEO' ? 'video' : 'image'
      const target = address(el.currentSrc || el.getAttribute('src') || el.querySelector('source[src]')?.src, true)
      if (!target || row.media.some(m => m.url === target)) continue
      row.media.push({ kind, url: target })
    }
    seen.add(url)
    rows.push(row)
  }
  if (!rows.length) return { error: '未找到可明确对应原帖的可见房源。请进入单条详情，或在寻居中手动粘贴。' }
  return { rows, skipped, limited: cards.length > 100 || rows.length === 30 }
}
