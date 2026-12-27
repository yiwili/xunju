import assert from 'node:assert/strict'
import { readVisiblePage } from '../browser/extract.js'

// Synthetic, reduced DOM examples. This exercises the recognizers and identity
// rules without using real accounts or assuming any live site's layout.
const examples = [
  ['beike', 'hz.zu.ke.com', '/zufang/A1.html', '<div class="content__list--item"><p class="content__list--item--title"><a href="$url">整租甲</a></p><span class="content__list--item-price"><em>2800</em>元/月</span></div>'],
  ['lianjia', 'hz.lianjia.com', '/zufang/B1.html', '<div class="content__list--item"><p class="content__list--item--title"><a href="$url">整租乙</a></p><span>月租 2800 元，物业费 120 元/月</span></div>'],
  ['anjuke', 'hz.zu.anjuke.com', '/fangyuan/1', '<div class="zu-itemmod"><h3><a href="$url">合租丙</a></h3><p class="price">2800元</p></div>'],
  ['58', 'hz.58.com', '/chuzu/1.shtml', '<ul><li class="house-cell"><h2><a href="$url">测试整租</a></h2><p>2,800元/月</p></li></ul>'],
  ['ziroom', 'hz.ziroom.com', '/z/vr/1.html', '<div class="Z_list-item"><h5 class="Z_name"><a href="$url">测试公寓</a></h5><p class="Z_price">¥2800</p></div>'],
  ['xiaohongshu', 'www.xiaohongshu.com', '/explore/1', '<section class="note-item"><a class="cover" href="$url?xsec_token=fake"></a><span class="title">限时转租</span><p>月租金 2,800 元</p></section>'],
  ['douban', 'www.douban.com', '/group/topic/1/', '<table class="topic-list"><tr><td class="title"><a href="$url">求合租，2800 元/月</a></td><td><a href="/people/example">作者</a></td></tr></table>'],
  ['weibo', 's.weibo.com', 'https://weibo.com/1/post', '<div class="card-wrap" mid="1"><a href="/profile">作者</a><p class="txt">朝南单间转租，月租 2800 元</p><p class="from"><a href="$url">发布时间</a></p></div>'],
  ['v2ex', 'v2ex.com', '/t/1', '<div class="cell"><span class="item_title"><a href="$url#reply2">转租 · 2800元/月</a></span><a href="/member/example">作者</a></div>'],
  ['browser', 'apartments.test', '/listing/1', '<article><h2><a href="$url">授权页面上的公寓</a></h2><span>２，８００元／月</span></article>']
]

export async function testSourcePages(page) {
  const cases = [
    ...examples.map(([id, host, link, body]) => ({ id, host, link, body, rent: 2800 })),
    ...['押金 3600 元，停车费 220 元/月', '2400 - 3200 元/月', '月租 2600 元，另一个房间 1800 元/月'].map(text => ({
      id: 'browser', host: 'apartments.test', link: '/listing/2', body: '<article><h2><a href="$url">待核实</a></h2><p>' + text + '</p></article>'
    }))
  ]
  for (const [n, entry] of cases.entries()) {
    const url = 'https://' + entry.host + '/synthetic-page/' + n
    await page.route(url, route => route.fulfill({
      contentType: 'text/html; charset=utf-8', body: '<title>合成房源</title>' + entry.body.replaceAll('$url', entry.link)
    }), { times: 1 })
    await page.goto(url)
    const result = await page.evaluate(readVisiblePage)
    assert.equal(result.rows?.length, 1, 'ambiguous listing in ' + entry.id + ' example ' + n)
    const [row] = result.rows
    assert.equal(row.url, new URL(entry.link, url).href)
    assert.equal(row.source, entry.id)
    assert.equal(row.rent, entry.rent, 'rent mismatch in ' + entry.id + ' example ' + n)
  }
}
