import { readVisiblePage } from './extract.js'

const $ = selector => document.querySelector(selector)
const getCards = () => Array.from($('#rows').children)
const endpoint = 'http://127.0.0.1:17867/api/clip'
let records = []
let busy = false
let generation = 0

function status(message = '', failure = false) {
  $('#status').hidden = !message
  $('#status').textContent = message
  $('#status').classList.toggle('error', failure)
}

function update() {
  const cards = getCards()
  const count = cards.filter(card => card.querySelector('.pick').checked).length
  $('#consent').hidden = !!cards.length
  for (const id of ['#review', '#copy', '#send']) $(id).hidden = !cards.length
  $('#scan').disabled = busy || !$('#allowed').checked
  $('#allowed').disabled = busy
  $('#all').checked = !!cards.length && count === cards.length
  $('#all').indeterminate = count > 0 && count < cards.length
  $('#totals').textContent = '已选 ' + count + ' / ' + cards.length + ' 条'
  $('#copy').disabled = $('#send').disabled = busy || count === 0
  $('#cancel').disabled = busy && !!cards.length
  $('#review').inert = busy
}

function expand(card, open) {
  card.querySelector('.toggle').setAttribute('aria-expanded', String(open))
  card.querySelector('.details').hidden = !open
}

function preview(row, i) {
  const card = $('#item').content.firstElementChild.cloneNode(true)
  const pick = card.querySelector('.pick')
  const details = card.querySelector('.details')
  const toggle = card.querySelector('.toggle')
  pick.setAttribute('aria-label', '选择第 ' + (i + 1) + ' 条')
  details.id = 'details-' + i
  toggle.setAttribute('aria-controls', details.id)
  toggle.addEventListener('click', () => expand(card, details.hidden))
  pick.addEventListener('change', update)
  for (const input of card.querySelectorAll('[name]')) input.value = row[input.name] ?? ''
  for (const media of row.media) {
    const label = document.createElement('label')
    const input = document.createElement('input')
    input.type = 'checkbox'
    input.checked = true
    label.append(input, document.createTextNode((media.kind === 'video' ? '视频 · ' : '图片 · ') + media.url))
    card.querySelector('.media').append(label)
  }
  const refresh = () => {
    card.querySelector('.summary').textContent = card.querySelector('[name=title]').value || '请补充标题'
    const rent = card.querySelector('[name=rent]').value
    const media = card.querySelectorAll('.media input:checked').length
    card.querySelector('.meta').textContent = [rent ? '¥' + rent + ' / 月' : '租金待核实', media + ' 项媒体',
      row.published ? new Date(row.published).toLocaleDateString('zh-CN') : '', details.hidden ? '展开核对 ▾' : '收起 ▴'].filter(Boolean).join(' · ')
  }
  toggle.addEventListener('click', refresh)
  details.addEventListener('input', refresh)
  refresh()
  return card
}

function reset() {
  generation++
  busy = false
  $('#token').value = ''
  $('#allowed').checked = false
  $('#rows').replaceChildren()
  records = []
  status()
  update()
}

$('#allowed').addEventListener('change', update)
$('#all').addEventListener('change', () => {
  for (const card of getCards()) card.querySelector('.pick').checked = $('#all').checked
  update()
})
$('#cancel').addEventListener('click', () => {
  reset()
  window.close()
})
$('#scan').addEventListener('click', async () => {
  if (busy || !$('#allowed').checked || records.length) return
  const current = ++generation
  busy = true
  update()
  status('正在读取经授权的当前页面…')
  try {
    const [tab] = await chrome.tabs.query({ active: true, currentWindow: true })
    if (current !== generation || !$('#allowed').checked) return
    const [{ result }] = await chrome.scripting.executeScript({
      target: { tabId: tab.id, allFrames: false }, func: readVisiblePage, world: 'ISOLATED'
    })
    if (current !== generation || !$('#allowed').checked) return
    if (result?.error) return status(result.error, true)
    if (!result?.rows?.length) return status('未找到可导入的房源。', true)
    records = result.rows
    $('#rows').replaceChildren(...records.map(preview))
    const notes = []
    if (result.skipped) notes.push('跳过 ' + result.skipped + ' 条重复或不明确的链接')
    if (result.limited) notes.push('仅预览前 30 条可识别房源')
    status(notes.join('，'))
  } catch {
    status('未能读取当前标签页。请在有权查看的房源网页重新打开扩展。', true)
  } finally {
    busy = false
    update()
  }
})

function selection() {
  const items = []
  const links = new Set()
  for (const [i, card] of getCards().entries()) {
    if (!card.querySelector('.pick').checked) continue
    const row = { ...records[i] }
    for (const input of card.querySelectorAll('[name]')) {
      const val = input.value.trim()
      let valid = input.validity.valid && (!input.required || !!val)
      if (input.name === 'url' && valid) {
        try {
          const u = new URL(val)
          valid = /^https?:$/.test(u.protocol) && !u.username && !u.password && !u.hash && u.origin === new URL(row.url).origin &&
            ![...u.searchParams.keys()].some(k => /token|auth|session|cookie|secret|password|api.?key|sign|ticket/i.test(k)) && !links.has(u.href)
          links.add(u.href)
        } catch { valid = false }
      }
      if (!valid) {
        expand(card, true)
        input.focus()
        status('请检查第 ' + (i + 1) + ' 条的必填项和数值。原帖须保留原站域名，不能重复或携带凭据。', true)
        return
      }
      if (val) row[input.name] = input.type === 'number' ? Number(val) : val
      else delete row[input.name]
    }
    const media = card.querySelectorAll('.media input')
    row.media = row.media.filter((_, n) => media[n].checked)
    items.push(row)
  }
  const body = JSON.stringify({ items })
  if (!items.length || items.length > 30 || new TextEncoder().encode(body).length > 1048576) {
    status('请选择 1 至 30 条房源，内容合计不能超过 1 MiB。', true)
    return
  }
  return { body, count: items.length }
}

$('#copy').addEventListener('click', async () => {
  if (busy) return
  const data = selection()
  if (!data) return
  try {
    await navigator.clipboard.writeText(data.body)
    status('已复制 ' + data.count + ' 条房源。令牌不会被复制。')
  } catch {
    status('复制失败，请检查浏览器的剪贴板权限。', true)
  }
})

$('#send').addEventListener('click', async () => {
  if (busy || !$('#allowed').checked) return
  const data = selection()
  if (!data) return
  const token = $('#token').value.trim()
  if (!/^xjc_[A-Za-z0-9_-]{43}$/.test(token)) {
    $('#token').focus()
    return status('请先粘贴寻居控制台生成的导入令牌。', true)
  }
  $('#token').value = ''
  busy = true
  update()
  status('正在导入本机寻居，请保持窗口打开…')
  try {
    const response = await fetch(endpoint, {
      method: 'POST', redirect: 'error', credentials: 'omit', cache: 'no-store', referrerPolicy: 'no-referrer',
      headers: { 'Content-Type': 'application/json', Authorization: 'Bearer ' + token },
      body: data.body, signal: AbortSignal.timeout(15000)
    })
    if (response.status === 401 || response.status === 403) return status('令牌无效、已过期或已撤销。请重新生成后再导入。', true)
    if (response.status === 413) return status('内容过大，请减少所选房源数量。', true)
    if (response.status === 400) return status('本机拒绝了这批内容，请核对字段后再试。', true)
    if (!response.ok) throw new Error()
    const { count, skipped } = await response.json()
    if (![count, skipped].every(n => Number.isInteger(n) && n >= 0) || count + skipped !== data.count) throw new Error()
    reset()
    status('已导入 ' + count + ' 条，跳过 ' + skipped + ' 条。请打开寻居核对。', count === 0)
  } catch {
    status('没有收到有效回执。请先确认寻居已运行并核对房源列表，避免重复导入。', true)
  } finally {
    busy = false
    update()
  }
})
update()
