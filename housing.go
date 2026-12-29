package main

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type Housing struct {
	hubURL                                                       string
	DB                                                           *Store
	Secrets                                                      *Vault
	Client                                                       *http.Client
	Ctx                                                          context.Context
	Dir                                                          string
	cancel                                                       context.CancelFunc
	auth                                                         *consoleAuth
	mediaMu, geoMu, publishMu, pairMu, editMu, configMu, watchMu sync.Mutex
	routeMu                                                      sync.RWMutex
	routes                                                       map[string]M
	watchCancel                                                  map[string]context.CancelFunc
	pairCode, clipCode                                           string
	pairUntil, clipUntil                                         int64
	wg                                                           sync.WaitGroup
	once                                                         sync.Once
}

func NewHousing(dir string) (*Housing, error) {
	return newHousing(dir, S(defaults["notify"]["url"]))
}
func newHousing(dir, hubURL string) (*Housing, error) {
	db, err := NewStore(dir)
	if err != nil {
		return nil, err
	}
	if _, err = db.q.Exec(listingSchema); err != nil {
		db.Close()
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	h := &Housing{hubURL: hubURL, DB: db, Secrets: NewVault(db), Dir: dir, Ctx: ctx, cancel: cancel, auth: newConsoleAuth(), routes: map[string]M{},
		Client: &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	for _, r := range db.All("routes", 2000) {
		if I64(r["expires"]) > Ms() {
			h.routes[S(r["id"])] = r
		}
	}
	if err = h.ensureExamples(); err != nil {
		cancel()
		db.Close()
		return nil, err
	}
	h.recoverPublications()
	h.watchCancel = map[string]context.CancelFunc{}
	h.startWatches()
	return h, nil
}
func (h *Housing) credential(name string) (M, string, error) {
	h.configMu.Lock()
	defer h.configMu.Unlock()
	c := h.Config(name)
	if name == "notify" && B(c["legacy"]) {
		return c, "", E(409, "通知地址已变更，请重新配置")
	}
	key, err := h.Secrets.Get(name)
	return c, key, err
}
func (h *Housing) Close() {
	h.once.Do(func() {
		h.publishMu.Lock()
		h.cancel()
		h.publishMu.Unlock()
		h.wg.Wait()
		h.Client.CloseIdleConnections()
		_ = h.DB.Close()
	})
}

var defaults = map[string]M{
	"ai":     {"model": "qwen-plus", "url": "https://dashscope.aliyuncs.com/compatible-mode/v1/chat/completions"},
	"amap":   {"url": "https://restapi.amap.com"},
	"search": {"enabled": false, "url": "https://api.tavily.com/search"},
	"feed":   {"enabled": false, "url": "", "label": "授权房源数据"},
	"route":  {"url": "", "enabled": false},
	"notify": {"url": "http://127.0.0.1:17870", "enabled": false},
}

func (h *Housing) Config(name string) M {
	c := Clone(defaults[name])
	if name == "notify" {
		c["url"] = h.hubURL
	}
	if c == nil {
		c = M{}
	}
	saved := h.DB.Get("config", name)
	for k, v := range saved {
		c[k] = v
	}
	if name == "notify" && saved != nil && (c["url"] != h.hubURL || c["peer"] != "bot-hub") {
		c["enabled"], c["legacy"] = false, true
	}
	return c
}
func (h *Housing) configs() M {
	out := M{}
	for name := range defaults {
		c := h.Config(name)
		c["remember"] = h.Secrets.Saved(name)
		c["hasKey"] = h.Secrets.Has(name)
		if name == "notify" && B(c["legacy"]) {
			c["url"], c["hasKey"], c["remember"] = h.hubURL, false, false
		}
		out[name] = c
	}
	return out
}
func (h *Housing) configure(in M) (M, error) {
	h.configMu.Lock()
	defer h.configMu.Unlock()
	name := S(in["name"])
	if defaults[name] == nil {
		return nil, E(400, "请选择服务")
	}
	old := h.Config(name)
	cfg := Clone(defaults[name])
	if name == "notify" {
		cfg["url"], cfg["peer"] = h.hubURL, "bot-hub"
	}
	if B(in["clear"]) {
		if err := h.Secrets.Put(name, "", false); err != nil {
			return nil, err
		}
		h.DB.Del("config", name)
		return M{"cleared": true}, nil
	}
	endpoint := strings.TrimSpace(S(in["url"]))
	if name == "amap" || name == "notify" {
		endpoint = S(cfg["url"])
	}
	var err error
	endpoint, err = Endpoint(endpoint)
	if err != nil {
		return nil, err
	}
	u, _ := url.Parse(endpoint)
	local := isLoopbackHost(u.Hostname())
	// No credential can be silently carried across origins or endpoint paths.
	if name == "route" || name == "amap" || name == "notify" {
		endpoint = strings.TrimRight(endpoint, "/")
	}
	cfg["url"] = endpoint
	key := strings.TrimSpace(S(in["key"]))
	if key != "" {
		if err := CheckSecret(key); err != nil {
			return nil, err
		}
	} else if old["url"] == endpoint && !B(old["legacy"]) && !B(in["forget"]) {
		key, err = h.Secrets.Get(name)
		if err != nil {
			return nil, err
		}
	}
	if name == "ai" {
		if !strings.HasSuffix(u.Path, "/chat/completions") {
			return nil, E(400, "聊天地址应以 /chat/completions 结尾")
		}
		model, err := Field(in["model"], "模型名称", 128)
		if err != nil {
			return nil, err
		}
		cfg["model"] = model
	}
	if (name == "amap" || (name == "ai" || name == "search") && !local) && key == "" {
		return nil, E(400, "请在本机填写该服务的密钥")
	}
	if name == "notify" && (!strings.HasPrefix(key, "sjp_") || len(key) < 35) {
		return nil, E(400, "请在机器人中心的接口中心生成专用通知令牌")
	}
	if name == "feed" {
		label, err := Field(in["label"], "来源名称", 32)
		if err != nil {
			return nil, err
		}
		cfg["label"] = label
	}
	if _, ok := cfg["enabled"]; ok {
		cfg["enabled"] = B(in["enabled"])
	}
	if err := h.Secrets.Put(name, key, B(in["remember"])); err != nil {
		return nil, err
	}
	cfg["revision"] = ID()
	h.DB.Put("config", name, cfg)
	return M{"saved": true}, nil
}
func (h *Housing) counts() M {
	var count, saved, located, demo int
	mustDB(h.DB.q.QueryRow(`SELECT count(*) FILTER(WHERE demo=0), count(*) FILTER(WHERE favorite=1 AND demo=0),count(*) FILTER(WHERE lat IS NOT NULL AND demo=0),count(*) FILTER(WHERE demo=1) FROM homes`).Scan(&count, &saved, &located, &demo))
	return M{"total": count, "favorites": saved, "located": located, "examples": demo}
}
func (h *Housing) State() M {
	return M{"revision": h.DB.Revision(), "version": Version, "counts": h.counts(), "configs": h.configs(), "sources": SourceCatalog(), "destinations": h.DB.All("destinations"),
		"trip": h.tripSettings(false), "demoTrip": h.tripSettings(true), "integration": h.integrationState(), "publication": h.PublicationState(), "watches": h.DB.All("watches"),
		"remember": canRemember, "recent": h.DB.All("logs", 10), "now": Ms()}
}
func (h *Housing) Action(ctx context.Context, in M) (any, error) {
	cmd := S(in["type"])
	switch {
	case cmd == "config.save":
		return h.configure(in)
	case cmd == "search":
		return h.Search(in)
	case cmd == "discover":
		return h.discover(ctx, in)
	case strings.HasPrefix(cmd, "listing."):
		return h.listingAction(in)
	case strings.HasPrefix(cmd, "geo."):
		return h.geoAction(ctx, in)
	case strings.HasPrefix(cmd, "ai."):
		return h.Assist(ctx, in)
	case strings.HasPrefix(cmd, "post."):
		return h.Publication(ctx, in)
	case strings.HasPrefix(cmd, "integration."):
		return h.integrationAction(ctx, in)
	case strings.HasPrefix(cmd, "watch."):
		return h.watchAction(ctx, in)
	}
	return nil, E(404, "没有此操作")
}
