# 房源来源与授权页面导入

## 第一次找房

1. 在本机运行寻居，解锁工作台，打开「跨平台检索」。填写城市、区域或商圈。暂时留空的条件不会参与筛选。
2. 点击「生成原站入口」可预览原站链接。这个步骤只在本机生成地址。点开某条链接后，浏览器才会访问对应平台。
3. 想先体验无需密钥的真实结果，可以只选 **V2EX**，暂时清空城市、预算和户型，再点击「联网检索」。寻居读取[租房节点](https://v2ex.com/go/rent)提供的[公开 JSON 订阅](https://v2ex.com/feed/rent.json)。近期条目可能包含求租、经验帖或已失效信息，节点没有新内容时结果也可能为空。
4. 展开「核对原文和媒体」，检查原帖日期、价格、图片和视频。取消不需要的条目后点击「导入所选房源」。检索预览不会直接加入房源库。已开启的订阅按各自配置运行。

## 哪些平台能直接获取内容

| 类型 | 来源与内部编号 | 可用方式 |
| --- | --- | --- |
| 房产 | [贝壳](https://www.ke.com/city/) `beike`、[链家](https://www.lianjia.com/city/) `lianjia`、[安居客](https://www.anjuke.com/sy-city.html) `anjuke`、[58 同城](https://www.58.com/changecity.html) `58`、[自如](https://www.ziroom.com/) `ziroom` | 租房频道、原站关键词入口、可选限域搜索、授权页面导入 |
| 社交 | [小红书](https://www.xiaohongshu.com/) `xiaohongshu`、[豆瓣小组](https://www.douban.com/group/) `douban`、[微博](https://s.weibo.com/) `weibo` | 原站搜索、可选限域搜索、授权页面导入 |
| 公开节点 | [V2EX 租房](https://v2ex.com/go/rent) `v2ex` | 明确选择并联网时匿名读取公开 JSON 订阅，本机筛选。也可前往原站查看 |
| 自定义源 | 授权订阅 `feed` | 从用户配置的唯一地址读取 JSON、RSS 2.0 或 Atom |
| 其他授权网页 | 网页导入 `browser` | 在当前页面主动操作扩展，或粘贴 JSON |

已知城市使用对应租房频道，未覆盖的城市提供选城入口。不同站点对关键词、预算、户型的支持不同，打开后请核对所在城市和筛选条件。站点可能要求登录、验证、使用客户端或调整页面布局。寻居不会代为登录、自动跳过验证或请求受限站点的内部接口。

报告中的 `direct` 表示仅能跳转或该服务未启用，`ok` 表示已取得可解析的结果，`error` 表示来源失败。匹配数为零时，建议先移除预算、面积和室数等条件，再检查原帖是否给出了相应信息。私人订阅与公开节点按城市、区县和分词后的关键词在本机匹配。月租、面积、室数和租赁方式按已知值筛选，缺少必要数字的条目无法满足对应数值条件。

## 启用限域搜索

在「配置来源」中填写 [Tavily Search](https://docs.tavily.com/documentation/api-reference/endpoint/search) 的 `https://api.tavily.com/search` 或兼容端点。密钥放在单独的密钥输入框，确认费用和使用权限后再启用。配置启用后，每次联网搜索把勾选的房产站和前三个社交站合并为一次 `basic` 请求，最多接收 20 条公开摘要。结果按实际原帖域名二次核对，搜索服务返回的整组配图不会关联到任何一套房。

这个请求会发送城市、区域、关键词、租赁方式、室数和选中的域名。预算和面积留在本机。不要在搜索框填写私人地址、联系方式、精确坐标或密钥。部分站点的内容无法被搜索服务索引，可通过原站入口和授权页面导入补充。

## 接入已获授权的订阅

在设置中填写来源名和最终地址，并按需单独填写令牌。远程地址使用 HTTPS，`127.0.0.1`、`localhost` 或 `[::1]` 可以使用 HTTP。地址不得包含账号、密码、查询串或片段。只向所配置的精确地址发送 GET 和可选的 `Authorization: Bearer` 请求头。不会附加检索词、转发 Cookie、自动跟随跳转、下载媒体或访问结果中的链接。

可用格式包括 [JSON Feed 1.1](https://www.jsonfeed.org/version/1.1/)、[RSS 2.0](https://www.rssboard.org/rss-specification) 和 [Atom](https://www.rfc-editor.org/rfc/rfc4287)。自定义 JSON 可返回对象数组，或以 `items`、`listings`、`data` 包装对象数组。以下为一条虚构的格式示例，域名不可访问。

```json
{
  "items": [
    {
      "id": "example-01",
      "title": "公园附近两室一厅",
      "url": "https://housing.example/listing/01",
      "city": "杭州",
      "district": "西湖区",
      "address": "公园附近",
      "description": "整租，朝南，附带阳台",
      "rent": 3200,
      "area": 58.5,
      "rooms": 2,
      "layout": "2室1厅",
      "kind": "整租",
      "tags": ["朝南", "阳台"],
      "published": "2026-04-03T11:00:00+08:00",
      "media": [
        {"kind": "image", "url": "https://images.example/01.jpg", "caption": "客厅"},
        {"kind": "video", "url": "https://images.example/01.mp4"}
      ]
    }
  ]
}
```

- 建议每条提供原帖链接和标题。无链接的授权订阅条目必须有稳定编号。原帖 URL 清理跟踪参数后参与去重。编号可用 `id`、`sourceId` 或 RSS 的 `guid`。
- 月租使用元/月，面积使用平方米，房间数取整数。缺失时请省略。时间接受带时区的 ISO 日期、RSS 日期、Unix 秒或毫秒。若提供 `point`，需包含 `lat`、`lng` 和明确的 `crs`，支持 `wgs84` 与 `gcj02`。
- 图片和视频须对应单个条目并使用公开 HTTPS 链接。可使用 `media`、`attachments`、`image`、`video`、RSS 或 Atom 附件，也可嵌在条目内容的 `img` 和 `video` 中。相对路径基于该条原帖地址展开，每条最多保留 24 项。带鉴权参数的媒体、浏览器临时地址和本地文件不导入。
- 平台返回的脚本与表单不会执行。外部条目不能写入收藏、笔记、进度或本机文件引用。只有明确提供或可解析的信息才会预填，发布前或联系房东前仍须核对原帖。
- 使用 UTF-8，每次响应最多 2 MiB 和 500 条订阅记录。一次检索去重后最多返回 100 条，联网部分总超时 15 秒。某一路失败时会保留其他来源的匹配。

## Chrome 和 Edge 网页导入

1. 在 Chrome 打开 `chrome://extensions`，在 Edge 打开 `edge://extensions`。开启开发者模式，选择「加载已解压的扩展程序」，定位到寻居的 `browser` 目录。
2. 在寻居点击「跨平台检索 → 网页导入 → 生成临时导入令牌」。令牌一小时内有效，可提前撤销。生成新令牌会替换旧令牌。先复制令牌，再回到已获授权的原站列表或详情页。
3. 点击浏览器工具栏的寻居图标，确认有权读取和保存资料，点击「读取当前页面」。扩展使用 [activeTab](https://developer.chrome.com/docs/extensions/develop/concepts/activeTab) 和 [scripting](https://developer.chrome.com/docs/extensions/reference/api/scripting) 读取当前标签页顶层文档的可见内容。不会读登录凭据、自动翻页、在后台运行或定时扫描。
4. 展开各条目校正标题、租金、户型、位置和文字，取消不相关的媒体。预览只列出媒体链接，避免提前向外部站点加载文件。核对是否仍有电话号码、微信号或私人地址。
5. 粘贴令牌，点击「导入寻居」。扩展只向 `http://127.0.0.1:17867/api/clip` 发送所选条目，单次最多 30 条、1 MiB。令牌仅随请求头发送，扩展不持久化。若未收到回执，请先在寻居检查是否已入库，再决定是否重试。
6. 也可以直接「复制所选 JSON」，回到「导入授权房源」粘贴并预览。复制内容不含导入令牌。点击「取消」可在发送前清空本次预览。

登录验证页、隐藏区域、同一容器内无法区分的多个原帖、没有明确原帖归属的图片和重复项目会被停止或跳过。如果列表未识别，请打开单条详情再试，或者手动录入。动态加载、跨框架内容、视频流和部分站点的懒加载图片可能无法识别。网页结构变动时需要重新核对。

## 复验

在寻居目录运行以下检查。默认 Go 测试只用本机服务、模拟响应和内存库。浏览器检查需已安装项目开发依赖及支持 DevTools 扩展接口的 Chrome 或 Edge，运行前确保端口 17867 空闲。脚本会编译并仅启动自己的内存模式服务，使用全新临时浏览器资料，拦截外站请求，不会改写系统剪贴板。

```powershell
go test -count=1 -run '^TestSource' ./...
node checks/import.mjs
```

默认自动检测 Windows 的标准浏览器安装目录。可将 `XUNJU_BROWSER` 设置为指定浏览器可执行文件路径。浏览器测试覆盖九个平台及通用网页的合成样例、金额歧义和实际扩展弹窗与本机服务之间的授权、撤销、校正、复制和导入。合成样例无法证明线上每种页面布局都能解析。

如需单独验证官方公开节点，可明确开启以下检查。只向上述 V2EX 固定订阅地址匿名发起一次请求，不输出原帖正文或账号，不保留房源数据。

```powershell
$env:XUNJU_CHECK_PUBLIC = '1'
try { go test -count=1 -v -run '^TestSourcePublicV2EX$' ./... }
finally { Remove-Item -LiteralPath Env:\XUNJU_CHECK_PUBLIC }
```
