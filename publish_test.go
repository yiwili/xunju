package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const publishTestSecret = "mock-app-password"

func publicationTestHouse(t *testing.T, dir string) *Housing {
	t.Helper()
	h, err := NewHousing(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	return h
}
func publicationAction(t *testing.T, h *Housing, kind string, in M) M {
	t.Helper()
	in["type"] = "post." + kind
	out, err := h.Publication(t.Context(), in)
	if err != nil {
		t.Fatalf("%s: %v", kind, err)
	}
	return out
}
func publicationTestChannel(t *testing.T, h *Housing, provider, endpoint string) M {
	t.Helper()
	in := M{"label": provider, "provider": provider, "url": endpoint, "key": publishTestSecret}
	if provider == "wordpress" {
		in["username"] = "example-user"
		in["key"] = "mock-app- password"
	}
	return publicationAction(t, h, "channel", in)
}
func publicationConfirmation(draft M, channels ...M) M {
	ids := []string{}
	for _, channel := range channels {
		ids = append(ids, S(channel["id"]))
	}
	return M{"type": "post.send", "id": draft["id"], "revision": draft["revision"], "confirmed": true, "channelIds": ids}
}
func publicationImage(t *testing.T, h *Housing) (M, []byte) {
	t.Helper()
	var file bytes.Buffer
	if err := png.Encode(&file, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	data := file.Bytes()
	entry, err := h.Upload(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	entry["caption"] = "测试素材"
	return entry, data
}
func publicationSingle(t *testing.T, out M) M {
	t.Helper()
	rows := Maps(out["deliveries"])
	if len(rows) != 1 {
		t.Fatal("expected one delivery")
	}
	return rows[0]
}
func publicationStatus(t *testing.T, h *Housing, in M, want string) M {
	t.Helper()
	row := publicationSingle(t, publicationAction(t, h, "send", in))
	if row["status"] != want {
		t.Fatalf("want %s, got %v (%v)", want, row["status"], row["message"])
	}
	return row
}
func publicationRequireError(t *testing.T, h *Housing, in M, status int) {
	t.Helper()
	_, err := h.Publication(t.Context(), in)
	if Status(err) != status {
		t.Fatalf("%v: want %d; got %v", in["type"], status, err)
	}
}
func TestPublicationPreviewValidationManualAndPermissions(t *testing.T) {
	h := publicationTestHouse(t, ":memory:")
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.WriteHeader(204) }))
	defer server.Close()
	for _, endpoint := range []string{"http://example.invalid/", "https://user:pass@example.invalid/", "https://example.invalid/send?key=secret", server.URL + "/#fragment"} {
		publicationRequireError(t, h, M{"type": "post.channel", "label": "测试", "provider": "webhook", "url": endpoint, "key": "unused"}, 400)
	}
	c := publicationTestChannel(t, h, "webhook", server.URL+"/post")
	if !B(c["hasKey"]) || B(c["remember"]) || c["key"] != nil {
		t.Fatal("channel exposed credentials")
	}
	publicationRequireError(t, h, M{"type": "post.channel", "id": c["id"], "provider": "webhook", "label": "改地址", "url": server.URL + "/changed"}, 400)
	publicationRequireError(t, h, M{"type": "post.save", "title": "标题", "text": "未授权", "demo": true}, 400)
	for _, v := range []any{[]M{{"url": "https://example.invalid/sample.png", "kind": "image"}}, []M{{"url": "local:../outside", "kind": "image"}}, []any{"not a file"}, M{"url": "file:///"}} {
		publicationRequireError(t, h, M{"type": "post.save", "title": "标题", "text": "正文", "media": v}, 400)
	}
	draft := publicationAction(t, h, "save", M{"title": "求租", "text": "第一行\n第二行"})
	same := publicationAction(t, h, "save", M{"id": draft["id"], "title": "求租", "text": "第一行\n第二行"})
	if Int(same["revision"]) != 1 {
		t.Fatal("saving identical content changed revision")
	}
	revised := publicationAction(t, h, "save", M{"id": draft["id"], "revision": 1, "title": "求租", "text": "新的正文"})
	if Int(revised["revision"]) != 2 {
		t.Fatal("editing did not advance revision")
	}
	publicationRequireError(t, h, publicationConfirmation(draft, c), 409)
	publicationRequireError(t, h, M{"type": "post.save", "id": draft["id"], "title": "过期", "text": "过期", "revision": 1}, 409)
	publicationRequireError(t, h, publicationConfirmation(revised, c, c), 400)
	for _, bad := range []any{false, "true", 1, nil} {
		in := publicationConfirmation(revised, c)
		in["confirmed"] = bad
		publicationRequireError(t, h, in, 400)
	}
	for _, platform := range []string{"xiaohongshu", "douban", "weibo", "qqzone", "v2ex"} {
		item := publicationAction(t, h, "handoff", M{"id": revised["id"], "platform": platform})
		if item["status"] != "manual" || !strings.HasPrefix(S(item["url"]), "https://") || strings.Contains(S(item["url"]), "?") || item["text"] != "求租\n\n新的正文" {
			t.Fatal("invalid handoff")
		}
	}
	publicationRequireError(t, h, M{"type": "post.handoff", "id": revised["id"], "platform": "invalid"}, 400)
	replacement := publicationAction(t, h, "channel", M{"id": c["id"], "label": "新地址", "url": server.URL + "/other", "provider": "webhook", "key": "another-test-token"})
	if replacement["id"] == c["id"] || h.Secrets.Has(publishVault(S(c["id"]))) {
		t.Fatal("old preview still addresses replacement")
	}
	publicationRequireError(t, h, publicationConfirmation(revised, c), 409)
	publicationAction(t, h, "disconnect", M{"id": replacement["id"]})
	publicationAction(t, h, "remove", M{"id": revised["id"]})
	state := h.PublicationState()
	if requests.Load() != 0 || len(Maps(state["deliveries"])) != 0 || len(Maps(state["channels"])) != 0 || len(Maps(state["drafts"])) != 0 || len(Maps(state["handoffs"])) != 5 {
		t.Fatal("manual actions triggered submission or changed delivery history")
	}
	snapshot, _ := json.Marshal([]any{state, h.DB.All("logs")})
	if strings.Contains(string(snapshot), publishTestSecret) || strings.Contains(string(snapshot), "新的正文") {
		t.Fatal("credentials or copied text persisted in handoff history")
	}
}

func TestPublicationConcurrentIdempotencyAndRestart(t *testing.T) {
	dir := t.TempDir()
	h := publicationTestHouse(t, dir)
	var count atomic.Int32
	entered, release := make(chan struct{}, 1), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		if r.Header.Get("Authorization") != "Bearer "+publishTestSecret || r.Method != "POST" || r.URL.Path != "/api/publish" || r.Header.Get("Cookie") != "" {
			t.Error("invalid webhook request")
		}
		var payload M
		if json.NewDecoder(r.Body).Decode(&payload) != nil || payload["text"] != "正文" || payload["idempotencyKey"] != r.Header.Get("Idempotency-Key") || r.Header.Get("Idempotency-Key") == "" {
			t.Error("missing idempotency key or body")
		}
		select {
		case entered <- struct{}{}:
		default:
		}
		select {
		case <-release:
		case <-r.Context().Done():
			return
		case <-time.After(6 * time.Second):
			return
		}
		fmt.Fprint(w, `{"ok":true,"id":"demo-1","url":"https://example.invalid/p/1"}`)
	}))
	defer server.Close()
	c := publicationTestChannel(t, h, "webhook", server.URL+"/api/publish")
	draft := publicationAction(t, h, "save", M{"title": "求租", "text": "正文"})
	req := publicationConfirmation(draft, c)
	type answer struct {
		out M
		err error
	}
	result := make(chan answer, 1)
	go func() { out, err := h.Publication(t.Context(), Clone(req)); result <- answer{out, err} }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("first request never reached peer")
	}
	for i := 0; i < 5; i++ {
		publicationStatus(t, h, Clone(req), "sending")
	}
	close(release)
	got := <-result
	if got.err != nil {
		t.Fatal(got.err)
	}
	delivered := publicationSingle(t, got.out)
	if delivered["status"] != "sent" || delivered["remoteId"] != "demo-1" {
		t.Fatal("missing receipt")
	}
	publicationStatus(t, h, Clone(req), "sent")
	second := publicationAction(t, h, "save", M{"id": draft["id"], "title": "求租", "text": "改版"})
	pending := publicationConfirmation(second, c)
	// A durable reservation exists, but the process did not save its ACK.
	_, _, err := h.reservePublications(pending)
	if err != nil {
		t.Fatal(err)
	}
	h.wg.Done()
	h.Close()
	next := publicationTestHouse(t, dir)
	publicationStatus(t, next, pending, "unknown")
	third := publicationAction(t, next, "save", M{"id": draft["id"], "title": "求租", "text": "另一个版本"})
	publicationStatus(t, next, publicationConfirmation(third, c), "denied")
	if count.Load() != 1 {
		t.Fatal("duplicated after restart or credential loss")
	}
}

func TestPublicationMediaAndThreeActualProviderProtocols(t *testing.T) {
	h := publicationTestHouse(t, t.TempDir())
	upload, data := publicationImage(t, h)
	var polls, submissions, uploads atomic.Int32
	checkFile := func(r *http.Request, name string) {
		file, header, err := r.FormFile(name)
		if err != nil {
			t.Error("missing media field")
			return
		}
		defer file.Close()
		content, _ := io.ReadAll(file)
		if header.Filename != "media-1.png" || header.Header.Get("Content-Type") != "image/png" || !bytes.Equal(content, data) {
			t.Error("wrong upload filename, MIME or content")
		}
		uploads.Add(1)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if strings.HasPrefix(path, "/blog/") {
			user, pass, ok := r.BasicAuth()
			if !ok || user != "example-user" || pass != publishTestSecret {
				t.Error("WordPress app password missing")
			}
		} else if r.Header.Get("Authorization") != "Bearer "+publishTestSecret {
			t.Error("bearer missing")
		}
		switch path {
		case "/api/v2/media":
			checkFile(r, "file")
			if r.FormValue("description") != "测试素材" {
				t.Error("caption lost")
			}
			w.WriteHeader(202)
			fmt.Fprint(w, `{"id":"91234567890123456789","url":null}`)
		case "/api/v1/media/91234567890123456789":
			if r.Method != "GET" {
				t.Error("expected attachment status query")
			}
			if polls.Add(1) == 1 {
				w.WriteHeader(206)
				return
			}
			fmt.Fprint(w, `{"id":"91234567890123456789","url":"https://example.invalid/1.png"}`)
		case "/api/v1/statuses":
			if polls.Load() != 2 || r.FormValue("media_ids[]") != "91234567890123456789" || !strings.Contains(r.FormValue("status"), "标题\n\n正文") {
				t.Error("Mastodon status submitted before attachment ready")
			}
			submissions.Add(1)
			fmt.Fprint(w, `{"id":"11801234567890123456","url":"https://example.invalid/@local/1"}`)
		case "/blog/wp-json/wp/v2/media":
			checkFile(r, "file")
			w.WriteHeader(201)
			fmt.Fprint(w, `{"id":120,"source_url":"https://example.invalid/photo.png"}`)
		case "/blog/wp-json/wp/v2/posts":
			var doc M
			if json.NewDecoder(r.Body).Decode(&doc) != nil || doc["status"] != "publish" || doc["title"] != "标题" {
				t.Error("wrong WordPress post")
			}
			html := S(doc["content"])
			if strings.Contains(html, "<script>") || strings.Contains(html, "[gallery]") || !strings.Contains(html, "https://example.invalid/photo.png") {
				t.Error("unsafe or missing WordPress markup")
			}
			submissions.Add(1)
			w.WriteHeader(201)
			fmt.Fprint(w, `{"id":190,"status":"publish","link":"https://example.invalid/p/190"}`)
		case "/callback":
			checkFile(r, "media_1")
			payload := r.FormValue("payload")
			if !strings.Contains(payload, "media_1") || strings.Contains(payload, "local:") {
				t.Error("webhook exposed local reference")
			}
			submissions.Add(1)
			fmt.Fprint(w, `{"ok":true,"id":"ticket-1"}`)
		default:
			t.Error("unexpected route")
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	sites := []M{publicationTestChannel(t, h, "mastodon", server.URL), publicationTestChannel(t, h, "wordpress", server.URL+"/blog/"), publicationTestChannel(t, h, "webhook", server.URL+"/callback")}
	draft := publicationAction(t, h, "save", M{"title": "标题", "text": "正文\n<script> [gallery]", "media": []M{upload}})
	req := publicationConfirmation(draft, sites...)
	result := publicationAction(t, h, "send", req)
	deliveries := Maps(result["deliveries"])
	if len(deliveries) != 3 {
		t.Fatal("expected three separate outcomes")
	}
	for i, id := range []string{"11801234567890123456", "190", "ticket-1"} {
		if deliveries[i]["status"] != "sent" || deliveries[i]["remoteId"] != id || deliveries[i]["channelId"] != sites[i]["id"] {
			t.Fatalf("missing receipt for provider %d: %v", i, deliveries[i]["message"])
		}
	}
	publicationAction(t, h, "send", req)
	if uploads.Load() != 3 || submissions.Load() != 3 {
		t.Fatal("retry or incomplete provider delivery")
	}
}

func TestPublicationDeniedFailedAndUnknownAreDistinct(t *testing.T) {
	h := publicationTestHouse(t, ":memory:")
	var count, redirected atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		_, _ = io.Copy(io.Discard, r.Body)
		switch r.URL.Path {
		case "/denied":
			w.WriteHeader(403)
		case "/refused":
			w.WriteHeader(422)
		case "/unavailable":
			w.WriteHeader(503)
		case "/redirect":
			http.Redirect(w, r, "/unexpected", 307)
			return
		case "/unexpected":
			redirected.Add(1)
		case "/empty":
			fmt.Fprint(w, `{"ok":true}`)
			return
		case "/fake":
			fmt.Fprint(w, `{"ok":true,"id":true}`)
			return
		case "/big":
			fmt.Fprint(w, strings.Repeat("x", (1<<20)+128))
			return
		case "/pending":
			w.WriteHeader(202)
			fmt.Fprint(w, `{"ok":true,"id":"later"}`)
			return
		case "/timeout":
			time.Sleep(150 * time.Millisecond)
		}
		fmt.Fprint(w, publishTestSecret)
	}))
	defer server.Close()
	draft := publicationAction(t, h, "save", M{"title": "求租", "text": "仅原文"})
	for _, entry := range []struct{ suffix, expected string }{
		{"denied", "denied"}, {"refused", "failed"}, {"unavailable", "unknown"}, {"redirect", "failed"}, {"empty", "unknown"}, {"fake", "unknown"}, {"big", "unknown"}, {"pending", "unknown"}, {"timeout", "unknown"},
	} {
		if entry.suffix == "timeout" {
			h.Client.Timeout = 50 * time.Millisecond
		}
		c := publicationTestChannel(t, h, "webhook", server.URL+"/"+entry.suffix)
		command := publicationConfirmation(draft, c)
		row := publicationStatus(t, h, command, entry.expected)
		if strings.Contains(S(row["message"]), publishTestSecret) {
			t.Fatal("raw response leaked")
		}
		if publicationStatus(t, h, command, entry.expected)["id"] != row["id"] {
			t.Fatal("duplicate outcome identity changed")
		}
	}
	if count.Load() != 9 || redirected.Load() != 0 {
		t.Fatal("replayed request or followed redirect")
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := h.Publication(cancelled, M{"type": "post.send", "confirmed": true}); Status(err) != 409 {
		t.Fatal("cancelled submission ignored")
	}
}

func TestPublicationRevocationAndMediaIntegrity(t *testing.T) {
	h := publicationTestHouse(t, t.TempDir())
	media, data := publicationImage(t, h)
	var calls atomic.Int32
	arrived, release := make(chan struct{}, 1), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/api/v2/media" {
			t.Error("publication after channel removal")
			return
		}
		_, _ = io.Copy(io.Discard, r.Body)
		arrived <- struct{}{}
		select {
		case <-release:
		case <-time.After(5 * time.Second):
			return
		}
		fmt.Fprint(w, `{"id":"23","url":"https://example.invalid/file.png"}`)
	}))
	defer server.Close()
	channel := publicationTestChannel(t, h, "mastodon", server.URL)
	draft := publicationAction(t, h, "save", M{"title": "可撤销", "text": "仅测试", "media": []M{media}})
	done := make(chan M, 1)
	go func() {
		result, _ := h.Publication(t.Context(), publicationConfirmation(draft, channel))
		done <- result
	}()
	select {
	case <-arrived:
	case <-time.After(3 * time.Second):
		t.Fatal("expected upload")
	}
	publicationAction(t, h, "disconnect", M{"id": channel["id"]})
	close(release)
	if publicationSingle(t, <-done)["status"] != "denied" {
		t.Fatal("revocation ignored")
	}
	path, _, err := h.Media(S(media["id"]))
	if err != nil {
		t.Fatal(err)
	}
	altered := bytes.Clone(data)
	altered[len(altered)-1] ^= 1
	if err := os.WriteFile(path, altered, 0600); err != nil {
		t.Fatal(err)
	}
	next := publicationTestChannel(t, h, "webhook", server.URL+"/callback")
	publicationStatus(t, h, publicationConfirmation(draft, next), "failed")
	if calls.Load() != 1 {
		t.Fatal("tampered file submitted")
	}
}

func TestPublicationVideoAndMixedProviderOutcomes(t *testing.T) {
	h := publicationTestHouse(t, t.TempDir())
	// A synthetic WebM header exercises MIME and binary forwarding.
	contents := append([]byte{0x1a, 0x45, 0xdf, 0xa3}, make([]byte, 1024)...)
	video, err := h.Upload(bytes.NewReader(contents))
	if err != nil {
		t.Fatal(err)
	}
	if video["kind"] != "video" || video["mime"] != "video/webm" {
		t.Fatal("video not recognized")
	}
	for _, bad := range []M{
		{"url": video["url"], "kind": "image"},
		{"url": video["url"], "kind": "video", "demo": true},
	} {
		publicationRequireError(t, h, M{"type": "post.save", "title": "视频", "text": "演练", "media": []M{bad}}, 400)
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		switch r.URL.Path {
		case "/wp-json/wp/v2/media", "/hook", "/unauthorized":
			if r.URL.Path == "/unauthorized" {
				// Drain the binary request so a loopback TCP reset cannot
				// obscure the server's intentionally returned status.
				_, _ = io.Copy(io.Discard, r.Body)
				w.WriteHeader(401)
				return
			}
			part := "file"
			if r.URL.Path == "/hook" {
				part = "media_1"
			}
			f, meta, err := r.FormFile(part)
			if err != nil {
				t.Error("missing video")
				return
			}
			defer f.Close()
			raw, _ := io.ReadAll(f)
			if !bytes.Equal(raw, contents) || meta.Header.Get("Content-Type") != "video/webm" {
				t.Error("video content mismatch")
			}
			if r.URL.Path == "/hook" {
				fmt.Fprint(w, `{"ok":true,"id":"video-ok","url":"https://example.invalid/video?access_token=private"}`)
			} else {
				fmt.Fprint(w, `{"id":123,"source_url":"https://example.invalid/video.webm"}`)
			}
		case "/wp-json/wp/v2/posts":
			var post M
			if json.NewDecoder(r.Body).Decode(&post) != nil || !strings.Contains(S(post["content"]), "<video controls") {
				t.Error("WordPress video not embedded")
			}
			fmt.Fprint(w, `{"status":"pending","id":202}`)
		default:
			t.Error("unintended path")
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	draft := publicationAction(t, h, "save", M{"title": "视频", "text": "文字", "media": []M{video}})
	sites := []M{publicationTestChannel(t, h, "webhook", server.URL+"/hook"), publicationTestChannel(t, h, "wordpress", server.URL), publicationTestChannel(t, h, "webhook", server.URL+"/unauthorized")}
	req := publicationConfirmation(draft, sites...)
	results := Maps(publicationAction(t, h, "send", req)["deliveries"])
	if len(results) != 3 || results[0]["status"] != "sent" || results[0]["url"] != nil || results[1]["status"] != "failed" || results[2]["status"] != "denied" {
		for i, row := range results {
			t.Logf("channel %d result %s, %s", i, S(row["status"]), S(row["message"]))
		}
		t.Fatal("incorrect mixed outcomes or credential-bearing link exposed")
	}
	publicationAction(t, h, "send", req)
	if requests.Load() != 4 {
		t.Fatal("partial failure replayed other submissions")
	}
}
