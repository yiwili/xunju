package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
)

const sourceMaxBytes = 2 << 20

// A search needs at most three requests. This also bounds overlapping watches
// and manual searches without introducing a background polling loop.
var sourceSlots = make(chan struct{}, 6)

type sourceRequest struct {
	mode, endpoint, key string
	sites               []sourceSite
	body                []byte
	skip, problem       string
}

type sourceReply struct {
	body    []byte
	problem string
}

func (h *Housing) configSource(mode string, sites []sourceSite, f sourceQuery) sourceRequest {
	r := sourceRequest{mode: mode, sites: sites}
	cfg, key, err := h.credential(mode)
	if err != nil {
		r.problem = "无法读取来源凭据，请在设置中更新"
		return r
	}
	if !B(cfg["enabled"]) {
		r.skip = "限域检索未启用，可前往原站搜索或导入授权页面。"
		if mode == "feed" {
			r.skip = "未启用授权订阅，请先在设置中填写来源。"
		}
		return r
	}
	r.endpoint, err = Endpoint(S(cfg["url"]))
	if err != nil {
		r.problem = "请在设置中检查来源地址"
		return r
	}
	u, _ := url.Parse(r.endpoint)
	if key != "" && CheckSecret(key) != nil || mode == "search" && key == "" && !isLoopbackHost(u.Hostname()) {
		r.problem = "请在设置中填写可用的来源密钥"
		return r
	}
	r.key = key
	if mode == "search" {
		domains := make([]string, 0, len(sites))
		for _, s := range sites {
			domains = append(domains, s.domain)
		}
		// Budget and numeric constraints are local filters. No notes, addresses,
		// coordinates, home records or identifiers go into this request.
		r.body, _ = json.Marshal(M{
			"query": f.words(), "topic": "general", "search_depth": "basic", "max_results": 20,
			"include_domains": domains, "include_domains_mode": "restrict",
			"include_images": false, "include_answer": false, "include_raw_content": false,
			"include_published_date": true,
		})
	}
	return r
}

func (r sourceRequest) fetch(ctx context.Context, base *http.Client) sourceReply {
	if r.skip != "" || r.problem != "" {
		return sourceReply{problem: r.problem}
	}
	const timeout = "来源请求已取消或超时，请稍后重试"
	select {
	case sourceSlots <- struct{}{}:
		defer func() { <-sourceSlots }()
	case <-ctx.Done():
		return sourceReply{problem: timeout}
	}
	if ctx.Err() != nil {
		return sourceReply{problem: timeout}
	}
	method := http.MethodGet
	if len(r.body) > 0 {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, r.endpoint, bytes.NewReader(r.body))
	if err != nil {
		return sourceReply{problem: "来源地址无效"}
	}
	req.Header.Set("Accept", "application/json, application/feed+json, application/atom+xml, application/rss+xml, application/xml, text/xml")
	if len(r.body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if r.key != "" {
		req.Header.Set("Authorization", "Bearer "+r.key)
	}
	// Pick the transport and timeout explicitly. Never inherit a cookie jar
	// or allow redirects, including to a sibling path on the same host.
	client := http.Client{Timeout: base.Timeout, Transport: base.Transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		var networkErr net.Error
		if ctx.Err() != nil || errors.As(err, &networkErr) && networkErr.Timeout() {
			return sourceReply{problem: timeout}
		}
		return sourceReply{problem: "无法连接来源，请检查网络和服务设置"}
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return sourceReply{problem: "来源要求跳转，已停止。请核实并配置最终地址。"}
	case resp.StatusCode == 401 || resp.StatusCode == 403:
		return sourceReply{problem: "来源拒绝访问，请核实授权"}
	case resp.StatusCode == 429:
		return sourceReply{problem: "来源暂时限流，请稍后再试"}
	case resp.StatusCode != http.StatusOK:
		return sourceReply{problem: fmt.Sprintf("来源返回 HTTP %d，请稍后再试", resp.StatusCode)}
	}
	if resp.ContentLength > sourceMaxBytes {
		return sourceReply{problem: "来源响应超过 2 MiB，请缩小订阅范围"}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, sourceMaxBytes+1))
	if err != nil {
		if ctx.Err() != nil {
			return sourceReply{problem: timeout}
		}
		return sourceReply{problem: "来源响应未完整接收"}
	}
	if len(body) > sourceMaxBytes {
		return sourceReply{problem: "来源响应超过 2 MiB，请缩小订阅范围"}
	}
	return sourceReply{body: bytes.TrimSpace(bytes.TrimPrefix(body, []byte{0xef, 0xbb, 0xbf}))}
}

func sourceHost(host, domain string) bool {
	host = strings.ToLower(host)
	return domain != "" && (host == domain || strings.HasSuffix(host, "."+domain))
}

func (r sourceRequest) siteFor(link string) string {
	if r.mode == "feed" {
		return r.mode
	}
	u, err := url.Parse(link)
	if err != nil || u.Hostname() == "" || u.Path == "" || u.Path == "/" || u.Port() != "" && u.Port() != "443" {
		return ""
	}
	for _, s := range r.sites {
		if !sourceHost(u.Hostname(), s.domain) {
			continue
		}
		if s.id == "v2ex" && !strings.HasPrefix(u.Path, "/t/") {
			return ""
		}
		// Exclude common navigation and login results, even when the search
		// provider reports a correct domain. A line of text is only a lead.
		switch strings.TrimRight(strings.ToLower(u.Path), "/") {
		case "/zufang", "/chuzu", "/fangyuan", "/z", "/login", "/signin", "/search", "/search_result", "/group/search", "/weibo":
			return ""
		}
		return s.id
	}
	return ""
}

func (response sourceReply) collect(req sourceRequest, f sourceQuery, reports map[string]M, bySite map[string][]M) {
	setAll := func(status, msg string) {
		for _, s := range req.sites {
			reports[s.id] = sourceReport(s.id, status, msg, 0)
		}
	}
	if req.skip != "" {
		setAll("direct", req.skip)
		return
	}
	if response.problem != "" {
		setAll("error", response.problem)
		return
	}
	rows, err := sourceDecode(response.body, req.mode)
	if err != nil {
		setAll("error", Message(err))
		return
	}
	name := map[string]string{"search": "已检索公开摘要", "feed": "已读取授权订阅", "v2ex": "已读取 V2EX 租房节点"}[req.mode]
	usable := 0
	var secret []byte
	if len(req.key) >= 6 {
		encoded, _ := json.Marshal(req.key)
		secret = encoded[1 : len(encoded)-1]
	}
	for _, raw := range rows {
		if len(secret) > 0 {
			// A misconfigured echo endpoint must not turn its own bearer into
			// a listing, a media URL or a preview.
			encoded, _ := json.Marshal(raw)
			if bytes.Contains(encoded, secret) {
				continue
			}
		}
		link := sourceLink(sourceFirst(raw, "url", "link", "external_url"), false)
		id := req.siteFor(link)
		if id == "" {
			continue
		}
		row := sourceListing(raw, id, link, req.mode == "search")
		if row == nil {
			continue
		}
		usable++
		if f.matches(row, req.mode == "search") {
			bySite[id] = append(bySite[id], row)
		}
	}
	if len(rows) > 0 && usable == 0 {
		setAll("error", "来源没有可核实的标题与原帖链接或编号，请检查返回格式和域名")
		return
	}
	setAll("ok", name)
}
