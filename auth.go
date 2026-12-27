package main

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

type consoleAuth struct {
	mu       sync.Mutex
	sessions map[string]int64
	failures []int64
	pin      string
}

func newConsoleAuth() *consoleAuth { return &consoleAuth{sessions: map[string]int64{}, pin: newPIN()} }
func (c *consoleAuth) login(input any) (M, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := Ms()
	for len(c.failures) > 0 && now-c.failures[0] >= 60000 {
		c.failures = c.failures[1:]
	}
	if len(c.failures) >= 6 {
		return nil, E(429, "尝试次数过多，请一分钟后再试")
	}
	pin, ok := input.(string)
	if !ok || !Equal(pin, c.pin) {
		c.failures = append(c.failures, now)
		return nil, E(401, "控制码不正确，请查看启动窗口")
	}
	c.failures = nil
	var oldest string
	oldestAt := now + 1
	for k, t := range c.sessions {
		if t < oldestAt {
			oldest = k
			oldestAt = t
		}
	}
	if len(c.sessions) >= 12 {
		delete(c.sessions, oldest)
	}
	session := Token("xja")
	c.sessions[Hash(session)] = now
	return M{"session": session}, nil
}
func (c *consoleAuth) user(key string) (string, error) {
	return c.check(key, true)
}
func (c *consoleAuth) check(key string, touch bool) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	client := Hash(key)
	now := Ms()
	if !strings.HasPrefix(key, "xja_") || now-c.sessions[client] >= int64(12*time.Hour/time.Millisecond) {
		delete(c.sessions, client)
		return "", E(401, "控制台尚未解锁或已过期")
	}
	if touch {
		c.sessions[client] = now
	}
	return client, nil
}
func (c *consoleAuth) revoke(client string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.sessions, client)
}

var extensionPattern = regexp.MustCompile(`^chrome-extension://[a-p]{32}$`)

func jsonBody(r *http.Request, limit int64) (M, error) {
	if r.Method != "POST" {
		return M{}, nil
	}
	if strings.ToLower(strings.TrimSpace(strings.SplitN(r.Header.Get("Content-Type"), ";", 2)[0])) != "application/json" {
		return nil, E(415, "需要 JSON 请求")
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, E(413, "请求内容过大或不完整")
	}
	var in M
	if json.Unmarshal(data, &in) != nil || in == nil {
		return nil, E(400, "请提交 JSON 对象")
	}
	return in, nil
}
func outputJSON(w http.ResponseWriter, status int, data any) {
	if data == nil {
		data = M{}
	}
	buf, err := json.Marshal(data)
	if err != nil {
		status = 500
		buf = []byte(`{"error":"服务响应不可用"}`)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf)
}
func authToken(r *http.Request) string {
	v := r.Header.Get("Authorization")
	if !strings.HasPrefix(v, "Bearer ") || len(v) > 160 {
		return ""
	}
	return v[7:]
}
func authorizeRequest(w http.ResponseWriter, r *http.Request, host string, extension bool) error {
	if r.Host != host {
		return E(403, "请使用本机地址")
	}
	origin := r.Header.Get("Origin")
	site := r.Header.Get("Sec-Fetch-Site")
	if extension && extensionPattern.MatchString(origin) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST")
		return nil
	}
	if origin != "" && origin != "http://"+host || site == "cross-site" || site == "same-site" {
		return E(403, "来源无权访问")
	}
	return nil
}
