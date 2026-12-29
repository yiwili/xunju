package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestExternalNotificationNeverReusesLegacyCredentials(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1); w.WriteHeader(500) }))
	defer srv.Close()
	h, err := newHousing(":memory:", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	legacy := Token("sjp")
	if err := h.Secrets.Put("notify", legacy, false); err != nil {
		t.Fatal(err)
	}
	for _, cfg := range []M{
		{"url": "http://127.0.0.1:17866", "enabled": true},
		{"url": srv.URL, "enabled": true},
		{"url": "http://127.0.0.1:17870", "peer": "bot-hub", "enabled": true},
	} {
		h.DB.Put("config", "notify", cfg)
		public := Obj(h.configs()["notify"])
		if B(public["enabled"]) || B(public["hasKey"]) || !B(public["legacy"]) || public["url"] != srv.URL {
			t.Fatal("legacy relay shown as ready")
		}
		if _, err := h.configure(M{"name": "notify", "enabled": true}); Status(err) != 400 {
			t.Fatal("empty key reused")
		}
		if _, err := h.relay(t.Context(), M{}, "", ""); Status(err) != 409 {
			t.Fatal("untrusted service used")
		}
	}
	if hits.Load() != 0 {
		t.Fatal("legacy credential forwarded")
	}
	h.DB.Put("peers", "shijia", M{"digest": Hash("legacy")})
	if B(h.integrationState()["paired"]) {
		t.Fatal("old client retained read permission")
	}
	if _, err := h.configure(M{"name": "notify", "key": Token("sjp"), "enabled": true, "url": "https://example.invalid"}); err != nil {
		t.Fatal(err)
	}
	cfg := h.Config("notify")
	if cfg["url"] != srv.URL || cfg["peer"] != "bot-hub" || !B(cfg["enabled"]) {
		t.Fatal("unexpected endpoint")
	}
	raw, _ := json.Marshal(h.configs())
	if strings.Contains(string(raw), legacy) {
		t.Fatal("credential leaked")
	}
	if _, err := h.relay(t.Context(), M{}, "", "old-subscription"); Status(err) != 409 || hits.Load() != 0 {
		t.Fatal("rebinding changed a watch silently")
	}
}
