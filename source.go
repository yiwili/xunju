package main

import (
	"context"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type sourceSite struct {
	id, label, kind, description, domain string
}

var sourceSites = []sourceSite{
	{"beike", "贝壳找房", "housing", "城市租房频道，可按区域或小区找房", "ke.com"},
	{"lianjia", "链家", "housing", "城市租房频道，整租与合租", "lianjia.com"},
	{"anjuke", "安居客", "housing", "城市房源与小区搜索", "anjuke.com"},
	{"58", "58 同城", "housing", "同城出租房与个人房源", "58.com"},
	{"ziroom", "自如", "housing", "长租公寓、合租与整租", "ziroom.com"},
	{"xiaohongshu", "小红书", "social", "搜索租房与转租笔记，部分内容需要登录", "xiaohongshu.com"},
	{"douban", "豆瓣小组", "social", "按关键词搜索租房小组讨论", "douban.com"},
	{"weibo", "微博", "social", "搜索用户公开发布的租房信息", "weibo.com"},
	{"v2ex", "V2EX", "social", "勾选并联网后直接读取租房节点的公开订阅，无需密钥", "v2ex.com"},
	{"feed", "授权订阅源", "feed", "读取已配置的 JSON、RSS 或 Atom，条件仅在本机匹配", ""},
}

func SourceCatalog() []M {
	out := make([]M, 0, len(sourceSites))
	for _, s := range sourceSites {
		out = append(out, M{"id": s.id, "label": s.label, "kind": s.kind, "description": s.description})
	}
	return out
}

// Only construct city hosts from known codes. Unsupported cities get the
// platform's city selector, never a guessed host or a different default city.
var sourceCity = map[string]string{
	"北京": "bj", "上海": "sh", "深圳": "sz", "广州": "gz", "杭州": "hz", "成都": "cd",
	"南京": "nj", "武汉": "wh", "天津": "tj", "重庆": "cq", "西安": "xa", "苏州": "su",
	"长沙": "cs", "宁波": "nb", "青岛": "qd", "厦门": "xm", "郑州": "zz", "合肥": "hf",
	"济南": "jn", "福州": "fz", "无锡": "wx", "大连": "dl", "沈阳": "sy", "南昌": "nc",
	"昆明": "km", "南宁": "nn", "温州": "wz", "石家庄": "sjz", "太原": "ty", "常州": "cz",
}

type sourceQuery struct {
	city, district, q, kind     string
	low, high, minArea, maxArea float64
	rooms                       int
	sites                       []sourceSite
	online                      bool
}

var sourceContact = regexp.MustCompile(`(?i)(?:微信(?:号)?|微[信心]|[VＶ][信X]|wechat|weixin|扣扣|QQ)\s*(?:[：:=号]\s*)?[a-z0-9_.-]{4,}`)
var sourceCoordinates = regexp.MustCompile(`-?\d{1,3}\.\d{4,}\s*[,，/ ]\s*-?\d{1,3}\.\d{4,}`)
var sourceURLInText = regexp.MustCompile(`(?i)(?:https?|ftp)://[^\s<>"'，。；、]+`)
var sourceKeyInText = regexp.MustCompile(`(?i)tvly-[a-z0-9_-]{8,}|(?:api[_-]?key|authorization|xsec_token|access_token|password|sessionid|cookie)\s*[:=]\s*[^\s,，。；;]+`)

func sourceRedact(v any, n int) string {
	s := sourceURLInText.ReplaceAllString(Clean(v, n*2), "[链接]")
	s = sourceKeyInText.ReplaceAllString(s, "[密钥]")
	s = sourceCoordinates.ReplaceAllString(s, "[位置]")
	return Redact(sourceContact.ReplaceAllString(s, "[联系信息]"), n)
}

func sourceInputs(in M) (sourceQuery, error) {
	f := sourceQuery{}
	if v, ok := in["online"]; ok {
		if _, valid := v.(bool); !valid {
			return f, E(400, "联网选项必须是布尔值")
		}
	}
	for k, out := range map[string]*string{"city": &f.city, "district": &f.district, "q": &f.q, "kind": &f.kind} {
		if in[k] == nil {
			continue
		}
		s, ok := in[k].(string)
		n := 52
		if k == "q" {
			n = 120
		}
		if !ok || utf8.RuneCountInString(s) > n {
			return f, E(400, "城市、区域或搜索词格式无效或过长")
		}
		*out = Clean(s, n)
		if sourceRedact(*out, n) != *out {
			return f, E(400, "请从搜索条件中去掉联系方式、密钥、网址和精确坐标")
		}
	}
	f.city = strings.TrimSuffix(f.city, "市")
	if f.kind == "不限" {
		f.kind = ""
	}
	if f.kind != "" && !housingKinds[f.kind] {
		return f, E(400, "请选择整租、合租或转租")
	}
	var err error
	if f.low, err = typedNumber(in["minRent"], 1000000, false); err != nil {
		return f, err
	}
	if f.high, err = typedNumber(in["maxRent"], 1000000, false); err != nil {
		return f, err
	}
	if f.minArea, err = typedNumber(in["minArea"], 10000, false); err != nil {
		return f, err
	}
	if f.maxArea, err = typedNumber(in["maxArea"], 10000, false); err != nil {
		return f, err
	}
	if f.maxArea > 0 && f.minArea > f.maxArea {
		return f, E(400, "最小面积不能超过最大面积")
	}
	rooms, err := typedNumber(in["rooms"], 80, true)
	if err != nil {
		return f, err
	}
	f.rooms = int(rooms)
	if f.high > 0 && f.high < f.low {
		return f, E(400, "最低租金不能超过最高租金")
	}
	switch in["sources"].(type) {
	case nil, []any, []string:
	default:
		return f, E(400, "请选择来源列表")
	}
	selected := List(in["sources"])
	if len(selected) > len(sourceSites) {
		return f, E(400, "来源数量超出限制")
	}
	want := map[string]bool{}
	for _, v := range selected {
		id, ok := v.(string)
		if !ok || id == "" {
			return f, E(400, "来源编号无效")
		}
		want[id] = true
	}
	for _, site := range sourceSites {
		if len(selected) == 0 || want[site.id] {
			f.sites = append(f.sites, site)
			delete(want, site.id)
		}
	}
	if len(want) > 0 {
		return f, E(400, "请从可用房源平台中选择来源")
	}
	// An unset or empty selector must never opt in to any network request.
	f.online = B(in["online"]) && len(selected) > 0
	return f, nil
}

func (f sourceQuery) words() string {
	words := []string{f.city, f.district, f.q, "租房", f.kind}
	if f.rooms > 0 {
		words = append(words, strconv.Itoa(f.rooms)+"室")
	}
	return Clean(strings.Join(words, " "), 260)
}

func (f sourceQuery) link(s sourceSite) M {
	code := sourceCity[f.city]
	if s.id == "ziroom" && !strings.Contains(" bj sh sz gz hz cd nj wh tj ", " "+code+" ") {
		code = ""
	}
	kw := f.q
	if kw == "" {
		kw = f.district
	}
	label := s.label
	link := ""
	if s.kind == "housing" && code == "" {
		label += " · 选择城市"
		link = "https://www." + s.domain + "/" + map[string]string{
			"beike": "city/", "lianjia": "city/", "anjuke": "sy-city.html", "58": "changecity.html",
		}[s.id]
	} else {
		search := url.QueryEscape(f.words())
		if s.kind == "housing" {
			label += " · " + f.city
		}
		switch s.id {
		case "beike", "lianjia":
			suffix := ".zu.ke.com"
			if s.id == "lianjia" {
				suffix = ".lianjia.com"
			}
			link = "https://" + code + suffix + "/zufang/"
			if kw != "" {
				link += "rs" + url.PathEscape(kw) + "/"
			}
		case "anjuke":
			link = "https://" + code + ".zu.anjuke.com/fangyuan/"
			if kw != "" {
				link += "?kw=" + url.QueryEscape(kw)
			}
		case "58":
			link = "https://" + code + ".zf.58.com/"
			if kw != "" {
				link = "https://" + code + ".58.com/chuzu/?key=" + url.QueryEscape(kw)
			}
		case "ziroom":
			link = "https://" + code + ".ziroom.com/z/"
			if kw != "" {
				link += "?q=" + url.QueryEscape(kw)
			}
		case "xiaohongshu":
			link = "https://www.xiaohongshu.com/search_result?keyword=" + search
		case "douban":
			link = "https://www.douban.com/group/search?cat=1013&q=" + search
		case "weibo":
			link = "https://s.weibo.com/weibo?q=" + search
		case "v2ex":
			label += " · 租房节点"
			link = "https://v2ex.com/go/rent"
		}
	}
	if link == "" {
		return nil
	}
	return M{"source": s.id, "label": label, "url": link}
}

func sourceReport(id, status, message string, n int) M {
	return M{"source": id, "status": status, "message": message, "count": n}
}

// Discover only assembles candidates. The caller controls persistence, which
// keeps previews and subscription checks independent of user edits.
func (h *Housing) Discover(ctx context.Context, in M) (M, error) {
	f, err := sourceInputs(in)
	if err != nil {
		return nil, err
	}
	links, reports, items := []M{}, []M{}, []M{}
	result := map[string]M{}
	var search []sourceSite
	var requests []sourceRequest
	for _, s := range f.sites {
		if link := f.link(s); link != nil {
			links = append(links, link)
		}
		msg := "仅提供原站入口。选择来源并开启联网后可检索。"
		if s.id == "feed" {
			msg = "选择并开启联网后，读取已配置的授权订阅。"
		}
		result[s.id] = sourceReport(s.id, "direct", msg, 0)
		if !f.online {
			continue
		}
		switch s.id {
		case "v2ex":
			requests = append(requests, sourceRequest{mode: s.id, sites: []sourceSite{s}, endpoint: "https://v2ex.com/feed/rent.json"})
		case "feed":
			requests = append(requests, h.configSource(s.id, []sourceSite{s}, f))
		default:
			search = append(search, s)
		}
	}
	if len(search) > 0 {
		requests = append(requests, h.configSource("search", search, f))
	}
	if len(requests) > 0 {
		child, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		stop := context.AfterFunc(h.Ctx, cancel)
		defer stop()
		if h.Ctx.Err() != nil {
			cancel()
		}
		responses := make([]sourceReply, len(requests))
		var pending sync.WaitGroup
		for i, request := range requests {
			pending.Go(func() { responses[i] = request.fetch(child, h.Client) })
		}
		pending.Wait()
		bySite := map[string][]M{}
		for i, request := range requests {
			responses[i].collect(request, f, result, bySite)
		}
		// Public search is limited to twenty results. Keep space for these and
		// the public node when an authorized feed has hundreds of entries.
		seen := map[string]bool{}
		for _, site := range f.sites {
			report := result[site.id]
			if report["status"] != "ok" {
				continue
			}
			count := 0
			for _, row := range bySite[site.id] {
				key := housingIdentity(row)
				if seen[key] || len(items) >= 100 {
					continue
				}
				seen[key] = true
				items = append(items, row)
				count++
			}
			report["count"] = count
			message := S(report["message"])
			if count == 0 {
				message += "，没有符合条件的线索"
			}
			if count < len(bySite[site.id]) {
				message += "（已去重或达到条数上限）"
			}
			report["message"] = message
		}
	}
	for _, s := range f.sites {
		reports = append(reports, result[s.id])
	}
	return M{"links": links, "reports": reports, "items": items}, nil
}
