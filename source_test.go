package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type sourceRoundTrip func(*http.Request) (*http.Response, error)

func (f sourceRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func sourceTestHousing(t *testing.T) *Housing {
	t.Helper()
	h, err := NewHousing(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	// Real-network access is opt-in only in TestSourcePublicV2EX.
	h.Client.Transport = sourceRoundTrip(func(r *http.Request) (*http.Response, error) {
		if !isLoopbackHost(r.URL.Hostname()) {
			t.Error("unexpected external request")
			return nil, context.Canceled
		}
		return http.DefaultTransport.RoundTrip(r)
	})
	return h
}
func sourceTestDiscover(t *testing.T, h *Housing, in M) M {
	t.Helper()
	result, err := h.Discover(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	return result
}
func sourceTestReport(t *testing.T, data M, id, status string, n int) {
	t.Helper()
	for _, r := range Maps(data["reports"]) {
		if r["source"] == id {
			if r["status"] != status || Int(r["count"]) != n || S(r["message"]) == "" {
				t.Fatalf("unexpected source report %v", r)
			}
			return
		}
	}
	t.Fatalf("missing report %s", id)
}
func sourceTestConfig(t *testing.T, h *Housing, service, address, key string) {
	t.Helper()
	h.DB.Put("config", service, M{"url": address, "enabled": true})
	if err := h.Secrets.Put(service, key, false); err != nil {
		t.Fatal(err)
	}
}

func TestSourcePublicV2EX(t *testing.T) {
	if os.Getenv("XUNJU_CHECK_PUBLIC") != "1" {
		t.Skip("set XUNJU_CHECK_PUBLIC=1 to check only the anonymous public V2EX rental feed")
	}
	h := sourceTestHousing(t)
	h.Client.Transport = sourceRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://v2ex.com/feed/rent.json" || r.Method != "GET" || len(r.Header.Values("Authorization")) != 0 || len(r.Cookies()) != 0 {
			t.Error("unexpected request")
			return nil, context.Canceled
		}
		return http.DefaultTransport.RoundTrip(r)
	})
	result := sourceTestDiscover(t, h, M{"sources": []string{"v2ex"}, "online": true})
	n, dated, bodies := 0, 0, 0
	for _, r := range Maps(result["items"]) {
		if r["source"] != "v2ex" || r["title"] == "" || !strings.Contains(S(r["url"]), "v2ex.com/t/") {
			t.Fatal("unexpected public item schema")
		}
		n++
		if S(r["description"]) != "" {
			bodies++
		}
		if I64(r["published"]) > 0 {
			dated++
		}
	}
	sourceTestReport(t, result, "v2ex", "ok", n)
	if n == 0 {
		t.Fatal("empty public feed")
	}
	t.Logf("anonymous public feed: %d linked entries, %d descriptions, %d dates", n, bodies, dated)
}

func TestSourceV2EXAnonymousAndLocalFiltering(t *testing.T) {
	h := sourceTestHousing(t)
	sourceTestConfig(t, h, "search", "https://unused.test/search", "unrelated-key")
	sourceTestConfig(t, h, "feed", "https://unused.test/feed", "another-key")
	var calls atomic.Int32
	h.Client.Transport = sourceRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		if r.Method != "GET" || r.URL.String() != "https://v2ex.com/feed/rent.json" || r.Header.Get("Authorization") != "" || len(r.Cookies()) > 0 || r.ContentLength > 0 {
			t.Error("public source was sent extra data")
		}
		data := `{"items":[
			{"url":"https://v2ex.com/t/1","title":"杭州 转租 一室一厅","content_html":"公园旁，月租2700元，42㎡"},
			{"url":"https://v2ex.com/t/2","title":"杭州 转租 一室一厅","content_html":"公园旁，月租2800元，80㎡"},
			{"url":"https://v2ex.com/t/3","title":"其他城市 转租 一室一厅","content_html":"公园旁，月租2900元，42㎡"},
			{"url":"https://v2ex.com/go/rent","title":"杭州 转租 一室一厅","content_html":"公园旁，月租2600元，42㎡"},
			{"url":"https://v2ex.com.fake.test/t/4","title":"杭州 转租 一室一厅","content_html":"公园旁，月租2600元，42㎡"}
		]}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data)), Header: http.Header{}}, nil
	})
	got := sourceTestDiscover(t, h, M{"sources": []string{"v2ex"}, "online": true, "city": "杭州", "q": "公园", "kind": "转租", "minArea": 30, "maxArea": 52, "rooms": 1})
	sourceTestReport(t, got, "v2ex", "ok", 1)
	if rows := Maps(got["items"]); len(rows) != 1 || rows[0]["url"] != "https://v2ex.com/t/1" || calls.Load() != 1 {
		t.Fatal("public source filter mismatch")
	}
}

func TestSourceUnknownRentAndPrivacy(t *testing.T) {
	for _, sample := range []struct {
		text string
		rent float64
	}{
		{"押金3600元，租期一年，停车费200元/月", 0},
		{"按日短租 340元/天，年费36000元", 0},
		{"2400 - 2900 元/月，价格根据房间浮动", 0},
		{"月租3200元，另一间2800元/月", 0},
		{"月租 3260 元。另收物业费 120 元/月", 3260},
		{"全角数字，３，６００元／月", 3600},
		{"5000元/月 5000元/月", 5000},
	} {
		row := sourceListing(M{"id": "one", "title": sample.text}, "feed", "", false)
		if Num(row["rent"]) != sample.rent || sample.rent == 0 && row["rent"] != nil {
			t.Errorf("ambiguous rent: %s %+v", sample.text, row["rent"])
		}
	}
	for _, bad := range []string{
		"data:text/plain,hello", "file:///test.png", "local:abc", "https://127.1/private.jpg", "https://127.0.0.1/thumb.jpg",
		"https://localhost./file", "https://home.local/img.jpg", "https://user:pass@photos.test/a",
		"https://photos.test/room?X-Amz-Signature=test", "https://photos.test/policy?auth_key=test", "https://photos.test/path?x-oss-signature=fake",
	} {
		if sourceLink(bad, true) != "" {
			t.Errorf("accepted non-public media link %q", bad)
		}
	}
	for _, bad := range []string{"微信号:fake_user", "tvly-fake-credential", "cookie=fake_data", "api_key=fake_key", "xsec_token=fake", "https://site.test/post?auth=test"} {
		if got := sourceRedact(bad, 120); got == bad || strings.Contains(got, "fake") {
			t.Errorf("failed to redact %q", bad)
		}
	}
}

func TestSourceInputAndOutputBounds(t *testing.T) {
	for _, raw := range []string{
		`<html><body>sign in</body></html>`, `<rss><channel><item></channel></rss>`, `<!DOCTYPE rss><rss/>`,
		`{"data":{},"items":null}`, `[] {}`, `[null,true]`, `{"items":[` + strings.Repeat(`{},`, 500) + `{}]}`,
	} {
		if _, err := sourceDecode([]byte(raw), "feed"); err == nil {
			t.Fatalf("accepted malformed or excessive data: %.24s", raw)
		}
	}
	h := sourceTestHousing(t)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var items []M
		for i := 0; i < 250; i++ {
			// The first hundred are the same canonical URL. Keep later unique entries.
			items = append(items, M{"title": "测试房源", "url": fmt.Sprintf("https://source.test/item/%d?utm_id=%d", max(0, i-99), i)})
		}
		_ = json.NewEncoder(w).Encode(items)
	}))
	defer s.Close()
	sourceTestConfig(t, h, "feed", s.URL, "")
	got := sourceTestDiscover(t, h, M{"online": true, "sources": []string{"feed"}})
	sourceTestReport(t, got, "feed", "ok", 100)
	if n := len(Maps(got["items"])); n != 100 {
		t.Fatalf("want 100 unique items; got %d", n)
	}
}

func TestSourceCatalogOfflineAndOptIn(t *testing.T) {
	h := sourceTestHousing(t)
	var calls atomic.Int32
	h.Client.Transport = sourceRoundTrip(func(*http.Request) (*http.Response, error) { calls.Add(1); return nil, context.Canceled })
	catalog := SourceCatalog()
	if len(catalog) != 10 {
		t.Fatal(catalog)
	}
	catalog[0]["id"] = "tamper"
	if SourceCatalog()[0]["id"] != "beike" {
		t.Fatal("mutated catalog")
	}
	f := M{"city": "杭州市", "district": "西湖区", "q": "地铁 & 阳台"}
	for _, online := range []bool{false, true} {
		f["online"] = online
		got := sourceTestDiscover(t, h, f)
		if len(Maps(got["items"])) != 0 || len(Maps(got["links"])) != 9 || len(Maps(got["reports"])) != 10 {
			t.Fatal(got)
		}
		for _, s := range SourceCatalog() {
			sourceTestReport(t, got, S(s["id"]), "direct", 0)
		}
		for _, l := range Maps(got["links"]) {
			u, err := url.Parse(S(l["url"]))
			if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" {
				t.Fatal(l)
			}
			if l["source"] == "beike" && (u.Host != "hz.zu.ke.com" || !strings.Contains(u.Path, "地铁 & 阳台")) {
				t.Fatal(l)
			}
			if l["source"] == "douban" && !strings.Contains(u.Query().Get("q"), "杭州 西湖区 地铁 & 阳台 租房") {
				t.Fatal(l)
			}
		}
	}
	for _, in := range []M{
		{"sources": []any{"feed", "v2ex", "beike"}, "online": false},
		{"online": true, "sources": []string{}},
		{"online": true, "sources": []string{"feed", "weibo", "weibo"}},
	} {
		got := sourceTestDiscover(t, h, in)
		for _, r := range Maps(got["reports"]) {
			if r["status"] != "direct" {
				t.Fatal(r)
			}
		}
	}
	g := sourceTestDiscover(t, h, M{"city": "测试城", "sources": []string{"lianjia", "ziroom"}})
	for _, l := range Maps(g["links"]) {
		if !strings.Contains(S(l["label"]), "选择城市") {
			t.Fatal(l)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("network request without consent")
	}
}

func TestSourceFeedStructuredJSONAndIsolation(t *testing.T) {
	h := sourceTestHousing(t)
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "GET" || r.URL.String() != "/catalog" || r.Header.Get("Authorization") != "Bearer test-source" || len(r.Cookies()) != 0 || r.ContentLength > 0 {
			t.Error("feed request disclosed search conditions or wrong credential")
		}
		_ = json.NewEncoder(w).Encode(M{"items": []M{
			{"id": "original", "url": "https://provider.test/post/42/?token=secret&ref=x", "title": "滨江 两室一厅", "city": "杭州市", "district": "滨江区", "address": "地铁附近",
				"rent": "3280", "area": 68, "kind": "整租", "tags": []string{"电梯", "电梯", "采光好"},
				"content_html": "<p>样板房</p><script>danger()</script><img src='/photos/42.jpg' alt='客厅'><video><source src='https://cdn.test/42.mp4'></video><img src='https://cdn.test/pixel.gif' width='1'><form>hidden input</form>",
				"image":        "https://provider.test/photos/42.jpg", "attachments": []M{{"url": "https://cdn.test/room.png", "mime_type": "image/png"}},
				"point": M{"lat": 30.3, "lng": 120.1, "crs": "wgs84"}, "published": 1700000000,
				"media":    []M{{"kind": "image", "url": "local:abcd"}, {"kind": "video", "url": "https://cdn.test/p.mp4?access_token=secret"}, {"kind": "image", "url": "https://127.0.0.1/private.png"}},
				"favorite": true, "notes": "private", "source": "manual", "stage": "已租", "demo": true},
			{"title": "滨江 合租", "id": "other", "rent": 1200, "city": "杭州", "point": M{"lat": 32, "lng": 120}},
			{"title": "滨江 两室一厅", "id": "third", "city": "其他城市", "rent": 3100, "kind": "整租", "address": "地铁"},
			{"title": "test-source", "id": "echo"},
		}})
	}))
	defer s.Close()
	sourceTestConfig(t, h, "feed", s.URL+"/catalog", "test-source")
	f := M{"online": true, "sources": []string{"feed"}, "city": "杭州", "district": "滨江", "q": "地铁", "kind": "整租", "rooms": 2, "minRent": 2700}
	got := sourceTestDiscover(t, h, f)
	sourceTestReport(t, got, "feed", "ok", 1)
	row := Maps(got["items"])[0]
	if row["source"] != "feed" || row["sourceId"] != "original" || row["url"] != "https://provider.test/post/42/" || len(Maps(row["media"])) != 3 || len(Texts(row["tags"])) != 2 || row["description"] != "样板房" || Num(row["rent"]) != 3280 || Obj(row["point"])["crs"] != "wgs84" || I64(row["published"]) != 1700000000000 {
		t.Fatal(row)
	}
	for _, k := range []string{"id", "favorite", "notes", "stage", "demo", "trip"} {
		if _, ok := row[k]; ok {
			t.Fatalf("private field %s was accepted", k)
		}
	}
	plain := sourceTestDiscover(t, h, M{"online": true, "sources": []string{"feed"}})
	sourceTestReport(t, plain, "feed", "ok", 3)
	if Maps(plain["items"])[1]["point"] != nil || calls.Load() != 2 {
		t.Fatal("invalid point or request count")
	}
	f["saveResults"] = true
	saved, err := h.discover(t.Context(), f)
	if err != nil || Int(saved["added"]) != 1 || Int(saved["saved"]) != 1 {
		t.Fatal(err, saved)
	}
	saved, err = h.discover(t.Context(), f)
	if err != nil || Int(saved["added"]) != 0 || Int(h.counts()["total"]) != 1 {
		t.Fatal("repeat created a duplicate")
	}
}

func TestSourceFeedFormats(t *testing.T) {
	cases := []struct {
		name, body, link string
		media            int
	}{
		{"rss", `<?xml version="1.0"?><rss version="2.0" xmlns:content="urn:content" xmlns:media="urn:media"><channel><title>Source</title><image><url>https://cdn.test/logo.png</url></image>
		<item><title>转租 2室1厅</title><guid>one</guid><link>https://site.test/r/1</link><pubDate>Mon, 02 Jan 2006 15:04:05 +0800</pubDate><description>摘要</description>
		<content:encoded><![CDATA[<p>明亮 52㎡，2600元/月</p><img src="/one.jpg">]]></content:encoded>
		<enclosure url="https://cdn.test/video" type="video/mp4"/><media:group><media:thumbnail url="https://cdn.test/photo.png"/></media:group></item>
		<item><title>其他房源</title><link>https://site.test/r/2</link><enclosure url="https://cdn.test/two.jpg" type="image/jpeg"/></item>
		</channel></rss>`, "https://site.test/r/1", 3},
		{"atom", `<feed xmlns="http://www.w3.org/2005/Atom"><title>Source</title><entry><id>urn:1</id><title>转租 两室一厅</title>
		<link rel="self" href="https://site.test/private"/><link rel="alternate" href="https://site.test/r/3"/><link rel="enclosure" href="https://cdn.test/movie.mp4" type="video/mp4"/>
		<published>2023-08-04T15:00:00+08:00</published><content type="xhtml"><div xmlns="http://www.w3.org/1999/xhtml"><p>明亮 52平米，2600元/月</p><img src="https://cdn.test/three.webp"/></div></content></entry></feed>`, "https://site.test/r/3", 2},
		{"json-feed", `{"items":[{"id":"post4","title":"转租 2室1厅","url":"https://site.test/r/4","content_text":"明亮 52平方米，2600元/月","date_published":"2024-01-09T12:17:30Z","attachments":[{"url":"https://cdn.test/four.mp4","mime_type":"video/mp4"}]}]}`, "https://site.test/r/4", 1},
		{"array", `[{"title":"转租 两室一厅","url":"https://site.test/r/5","description":"明亮 52m²，月租2600元","published":"2024-05-01","image":"https://cdn.test/five.png"}]`, "https://site.test/r/5", 1},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			h := sourceTestHousing(t)
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, tt.body) }))
			defer s.Close()
			sourceTestConfig(t, h, "feed", s.URL, "")
			got := sourceTestDiscover(t, h, M{"online": true, "sources": []string{"feed"}, "q": "明亮"})
			sourceTestReport(t, got, "feed", "ok", 1)
			row := Maps(got["items"])[0]
			if Num(row["rent"]) != 2600 || Num(row["area"]) != 52 || Int(row["rooms"]) != 2 || row["kind"] != "转租" || row["url"] != tt.link || I64(row["published"]) == 0 || len(Maps(row["media"])) != tt.media {
				t.Fatal(row)
			}
			for _, media := range Maps(row["media"]) {
				if strings.Contains(S(media["url"]), "two.jpg") || strings.Contains(S(media["url"]), "logo.png") {
					t.Error("incorrectly associated media")
				}
			}
		})
	}
}

func TestSourceRedirectionPartialFailureAndLimits(t *testing.T) {
	h := sourceTestHousing(t)
	var redirected atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed":
			http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
		case "/elsewhere":
			redirected.Add(1)
		case "/ok":
			fmt.Fprint(w, `{"results":[{"url":"https://www.douban.com/group/topic/1/","title":"测试房源"}]}`)
		case "/long":
			fmt.Fprint(w, strings.Repeat("x", sourceMaxBytes+1))
		case "/malformed":
			fmt.Fprint(w, "<html>login</html>")
		case "/error":
			http.Error(w, "test-secret-in-body", http.StatusForbidden)
		case "/slow":
			<-r.Context().Done()
		}
	}))
	defer s.Close()
	sourceTestConfig(t, h, "feed", s.URL+"/feed", "feed-secret")
	sourceTestConfig(t, h, "search", s.URL+"/ok", "search-secret")
	h.Client.CheckRedirect = nil
	got := sourceTestDiscover(t, h, M{"online": true, "sources": []string{"feed", "douban"}})
	sourceTestReport(t, got, "feed", "error", 0)
	sourceTestReport(t, got, "douban", "ok", 1)
	if redirected.Load() != 0 {
		t.Error("followed redirect")
	}
	for _, target := range []string{s.URL + "/long", s.URL + "/malformed", s.URL + "/error", s.URL + "/feed?token=x", "http://external.test/feed"} {
		sourceTestConfig(t, h, "feed", target, "feed-secret")
		got = sourceTestDiscover(t, h, M{"online": true, "sources": []string{"feed"}})
		sourceTestReport(t, got, "feed", "error", 0)
		encoded, _ := json.Marshal(got)
		if strings.Contains(string(encoded), "secret") || strings.Contains(string(encoded), target) {
			t.Error("sensitive error text")
		}
	}
	sourceTestConfig(t, h, "feed", s.URL+"/slow", "")
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	got, err := h.Discover(ctx, M{"online": true, "sources": []string{"feed", "douban"}})
	if err != nil {
		t.Fatal(err)
	}
	sourceTestReport(t, got, "feed", "error", 0)
	sourceTestReport(t, got, "douban", "ok", 1)
}

func TestSourceInvalidCriteria(t *testing.T) {
	h := sourceTestHousing(t)
	for _, f := range []M{
		{"online": "true"}, {"sources": "beike"}, {"sources": []any{M{}}}, {"sources": []string{"other"}},
		{"q": "https://unsafe.test/private"}, {"q": "微信号：sample_id"}, {"q": "30.12345,120.12345"},
		{"kind": "错误"}, {"rooms": 1.1}, {"maxRent": -3}, {"minRent": 200, "maxRent": 100}, {"q": strings.Repeat("词", 121)},
	} {
		if _, err := h.Discover(t.Context(), f); Status(err) != 400 {
			t.Fatalf("invalid filter accepted: %v", f)
		}
	}
}

func TestSourceTavilyScopedAndNormalized(t *testing.T) {
	h := sourceTestHousing(t)
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "POST" || r.URL.String() != "/tavily" || r.Header.Get("Authorization") != "Bearer test-key" || len(r.Cookies()) > 0 || r.Header.Get("Content-Type") != "application/json" {
			t.Error("bad search request")
		}
		var req M
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			t.Error("missing query")
		}
		if req["query"] != "杭州 西湖区 地铁 租房 整租 2室" || !reflect.DeepEqual(Texts(req["include_domains"]), []string{"ke.com", "douban.com"}) ||
			req["include_domains_mode"] != "restrict" || req["include_images"] != false || Int(req["max_results"]) != 20 || req["api_key"] != nil || req["point"] != nil || req["notes"] != nil {
			t.Errorf("bad query %v", req)
		}
		_ = json.NewEncoder(w).Encode(M{"images": []string{"https://cdn.test/cover.jpg"}, "results": []M{
			{"title": "西湖区 整租·地铁房 2室1厅", "url": "https://hz.zu.ke.com/zufang/H1.html?utm_source=z#fragment", "content": "<p>61.5㎡，3,200元/月</p><img src='https://cdn.test/misleading.jpg'>", "published_date": "2025-03-05", "image": "https://cdn.test/not-a-post.jpg"},
			{"title": "杭州西湖区 整租 地铁 2室", "url": "https://www.douban.com/group/topic/200/", "content": "面积 45 平方米，每月租金 2600 元"},
			{"title": "杭州西湖区 整租 地铁 2室", "url": "https://hz.zu.ke.com/zufang/H1.html", "content": "61㎡，3200元/月"},
			{"title": "杭州西湖区 整租 地铁 2室", "url": "https://hz.zu.ke.com/zufang/H2.html", "content": "61㎡，6900元/月"},
			{"title": "杭州西湖区 整租 地铁 2室", "url": "https://ke.com.fake.test/x", "content": "61㎡，2900元/月"},
			{"title": "杭州西湖区 整租 地铁 2室", "url": "https://notke.com/x", "content": "61㎡，2900元/月"},
			{"title": "杭州西湖区 整租 地铁 2室", "url": "https://www.weibo.com/x", "content": "61㎡，2900元/月"},
		}})
	}))
	defer s.Close()
	sourceTestConfig(t, h, "search", s.URL+"/tavily", "test-key")
	f := M{"online": true, "sources": []string{"douban", "beike"}, "city": "杭州", "q": "地铁", "kind": "整租", "district": "西湖区", "rooms": 2, "maxRent": 4000, "minArea": 40, "notes": "only-local", "point": M{"private": true}}
	got := sourceTestDiscover(t, h, f)
	sourceTestReport(t, got, "beike", "ok", 1)
	sourceTestReport(t, got, "douban", "ok", 1)
	rows := Maps(got["items"])
	if calls.Load() != 1 || len(rows) != 2 || Num(rows[0]["rent"]) != 3200 || Num(rows[0]["area"]) != 61.5 || rows[0]["url"] != "https://hz.zu.ke.com/zufang/H1.html" || I64(rows[0]["published"]) <= 0 || Num(rows[1]["rent"]) != 2600 {
		t.Fatal(rows)
	}
	if len(Maps(rows[0]["media"])) != 0 || Int(h.counts()["total"]) != 0 {
		t.Fatal("unrelated images or silent persistence")
	}
}
