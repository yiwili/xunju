package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testHouseApp(t *testing.T) *Housing {
	t.Helper()
	h, e := NewHousing(":memory:")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(h.Close)
	return h
}
func mustFind(t *testing.T, h *Housing, filters M, want int) []M {
	t.Helper()
	res, e := h.Search(filters)
	if e != nil {
		t.Fatal(e)
	}
	if Int(res["total"]) != want {
		t.Fatalf("matches %v want %d", res["total"], want)
	}
	return Maps(res["items"])
}
func residence(index int) M {
	return M{"title": "合成测试房 " + S(index), "source": "feed", "sourceId": "item-" + S(index),
		"city": "杭州", "district": "西湖区", "address": "某地铁站", "kind": "整租", "description": "南北通透", "rent": 2000 + index, "rooms": 2, "area": 67.5,
		"point": M{"lng": 120.123654, "lat": 30.27129, "crs": "wgs84", "cityCode": "0571"}, "tags": []string{"近地铁", "朝南"}}
}

func TestResidenceSeedFilterAndHistory(t *testing.T) {
	h := testHouseApp(t)
	mustFind(t, h, M{}, 0)
	samples := mustFind(t, h, M{"demo": true, "maxRent": 3700}, 4)
	if samples[0]["trip"] == nil || !B(Obj(samples[0]["trip"])["estimated"]) {
		t.Fatal("demo commute")
	}
	if _, e := h.SaveListing(samples[0]); Status(e) != 404 {
		t.Fatal("editable example")
	}
	a := residence(1)
	a["url"] = "https://example.org/unit/1?utm_campaign=x&z=2&token=secret#here"
	a["media"] = []M{{"kind": "image", "url": "https://example.org/signed?token=secret"}}
	if _, e := h.SaveListing(a); Status(e) != 400 {
		t.Fatal("accepted private media")
	}
	a["media"] = []M{{"kind": "image", "url": "https://images.example.org/p.png"}}
	m, e := h.SaveListing(a)
	if e != nil {
		t.Fatal(e)
	}
	if m["url"] != "https://example.org/unit/1?z=2" {
		t.Fatal("link normalization")
	}
	id := S(m["id"])
	if _, e = h.listingAction(M{"type": "listing.mark", "id": id, "stage": "已联系", "favorite": true, "notes": "看房记录"}); e != nil {
		t.Fatal(e)
	}
	if _, e = h.SaveListing(m); Status(e) != 409 {
		t.Fatal("stale edit")
	}
	b := M{"title": "external", "url": m["url"], "rent": 1780, "favorite": false, "notes": "overwrite", "stage": "已排除"}
	result, e := h.importRows([]M{b, b, {"title": ""}}, 30)
	if e != nil || Int(result["skipped"]) != 2 || Int(result["added"]) != 0 {
		t.Fatal("duplicate")
	}
	row := mustFind(t, h, M{"q": "南北  合成", "tags": []string{"朝南"}, "city": "杭州市", "district": "西湖", "kind": "整租", "minRent": 1700, "maxRent": 1800, "rooms": 2, "maxArea": 68, "minArea": 67, "favorites": true, "stage": "已联系"}, 1)[0]
	if row["notes"] != "看房记录" || row["title"] != a["title"] || len(Maps(row["history"])) != 2 || len(Maps(row["media"])) != 1 {
		t.Fatal("private details discarded")
	}
	_, _ = h.listingAction(M{"type": "listing.mark", "id": id, "stage": "已排除"})
	mustFind(t, h, M{}, 0)
	mustFind(t, h, M{"stage": "已排除"}, 1)
	if _, e = h.listingAction(M{"type": "listing.remove", "id": id}); Status(e) != 400 {
		t.Fatal("confirmation")
	}
	if _, e = h.listingAction(M{"type": "listing.remove", "id": id, "confirmed": true}); e != nil {
		t.Fatal(e)
	}
	for _, v := range []any{-1, "1-2000", "1500元", true, M{}, 1e10} {
		m := residence(3)
		m["rent"] = v
		if _, e := h.SaveListing(m); e == nil {
			t.Fatal("accepted invalid rent")
		}
	}
	for _, f := range []M{{"minRent": 4000, "maxRent": 3000}, {"rooms": 2.7}, {"maxMinutes": "abc"}, {"radius": 1}} {
		if _, e := h.Search(f); Status(e) != 400 {
			t.Fatal("invalid input")
		}
	}
}
func TestHomeSearchTransactions(t *testing.T) {
	h := testHouseApp(t)
	var wg sync.WaitGroup
	var errs atomic.Int32
	for i := 0; i < 36; i++ {
		wg.Go(func() {
			if _, e := h.SaveListing(residence(i % 12)); e != nil {
				errs.Add(1)
			}
			if _, e := h.Search(M{"sort": "rent", "limit": 6}); e != nil {
				errs.Add(1)
			}
		})
	}
	wg.Wait()
	if errs.Load() != 0 {
		t.Fatal("parallel access")
	}
	rows := mustFind(t, h, M{"sort": "rent", "limit": 5, "page": 2}, 12)
	if len(rows) != 5 || Int(rows[0]["rent"]) != 2005 {
		t.Fatal("order or pagination")
	}
	mustFind(t, h, M{"q": "%' OR 1=1 --"}, 0)
	mustFind(t, h, M{"sources": []string{"beike"}}, 0)
	_, e := h.SaveListing(M{"title": "缺少价格"})
	if e != nil {
		t.Fatal(e)
	}
	mustFind(t, h, M{"maxRent": 3000}, 12)
}
func TestHouseCoordinatesCacheAndMaps(t *testing.T) {
	h := testHouseApp(t)
	for _, p := range []M{{"lat": "n", "lng": 0, "crs": "gcj02"}, {"lat": 91, "lng": 0, "crs": "wgs84"}, {"lat": 0, "lng": -181, "crs": "wgs84"}, {"lat": 0, "lng": 1, "crs": "bd09"}} {
		if _, err := normalPoint(p); err == nil {
			t.Fatal("coordinates")
		}
	}
	if d := pathDistance(M{"lat": 0, "lng": 0}, M{"lat": 0, "lng": 1}); math.Abs(d-111.195) > 0.03 {
		t.Fatal("haversine")
	}
	record, e := h.SaveListing(residence(1))
	if e != nil {
		t.Fatal(e)
	}
	dest := M{"type": "geo.save", "name": "通勤站点", "mode": "transit", "point": M{"lng": 120.16, "lat": 30.27, "cityCode": "0571", "crs": "gcj02"}}
	tcfg, e := h.geoAction(t.Context(), dest)
	if e != nil {
		t.Fatal(e)
	}
	mustFind(t, h, M{"maxMinutes": 80}, 0)
	if h.Listing(S(record["id"]))["trip"] != nil {
		t.Fatal("mixed CRS estimate")
	}
	var calls atomic.Int32
	maps := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		q := r.URL.Query()
		if q.Get("key") != "map-demo" {
			t.Error("missing server-side key")
		}
		switch r.URL.Path {
		case "/v3/assistant/coordinate/convert":
			if q.Get("coordsys") != "gps" {
				t.Error("unsupported conversion")
			}
			fmt.Fprint(w, `{"status":"1","locations":"120.128000,30.267000"}`)
		case "/v5/direction/transit/integrated":
			if q.Get("city1") != "0571" || q.Get("city2") != "0571" || q.Get("show_fields") != "cost" || q.Get("origin") != "120.128000,30.267000" {
				t.Error("invalid route")
			}
			fmt.Fprint(w, `{"status":"1","route":{"transits":[{"cost":{"duration":"1261"},"distance":"5280"}]}}`)
		case "/v5/direction/walking", "/v5/direction/bicycling", "/v5/direction/driving":
			fmt.Fprint(w, `{"status":"1","route":{"paths":[{"cost":{"duration":1234},"distance":5120}]}}`)
		case "/v5/place/text":
			fmt.Fprint(w, `{"status":"1","pois":[{"name":"终点A","location":"120.25,30.222","citycode":"0571","cityname":"杭州"}]}`)
		case "/v3/staticmap":
			if q.Get("size") != "640*480" {
				t.Error("map size")
			}
			_, _ = w.Write([]byte("\x89PNG\r\n\x1a\nsample"))
		default:
			w.WriteHeader(400)
		}
	}))
	defer maps.Close()
	h.DB.Put("config", "amap", M{"url": maps.URL, "revision": ID()})
	_ = h.Secrets.Put("amap", "map-demo", false)
	in := M{"type": "geo.plan", "ids": []string{S(record["id"])}, "online": true}
	for i := 0; i < 2; i++ {
		result, err := h.geoAction(t.Context(), in)
		if err != nil {
			t.Fatal(err)
		}
		r := Maps(result["reports"])[0]
		m := Obj(r["trip"])
		if B(r["cached"]) != (i == 1) || Int(m["minutes"]) != 22 || B(m["estimated"]) || Num(m["distance"]) != 5.28 {
			t.Fatal("amap response")
		}
	}
	if calls.Load() != 2 {
		t.Fatal("not cached")
	}
	mustFind(t, h, M{"maxMinutes": 22, "sort": "commute"}, 1)
	mustFind(t, h, M{"maxMinutes": 21}, 0)
	for _, mode := range []string{"walking", "bicycling", "driving"} {
		if _, err := h.geoAction(t.Context(), M{"type": "geo.select", "mode": mode}); err != nil {
			t.Fatal(err)
		}
		result, err := h.geoAction(t.Context(), in)
		if err != nil || Int(Obj(Maps(result["reports"])[0]["trip"])["minutes"]) != 21 {
			t.Fatal(mode)
		}
	}
	p, err := h.geoAction(t.Context(), M{"type": "geo.search", "q": "终点A", "online": true})
	if err != nil || len(Maps(p["items"])) != 1 {
		t.Fatal("poi")
	}
	img, err := h.geoAction(t.Context(), M{"type": "geo.background", "width": 640, "height": 480, "zoom": 12, "point": tcfg["point"]})
	if err != nil || !strings.HasPrefix(S(img["image"]), "data:image/png;base64,") {
		t.Fatal("map image")
	}
	if _, err := h.geoAction(t.Context(), M{"type": "geo.remove", "id": tcfg["id"]}); err != nil {
		t.Fatal(err)
	}
	if h.tripSettings(false)["point"] != nil {
		t.Fatal("destination not removed")
	}
}
func houseHTTP(handler http.Handler, method, path, key, body string, headers map[string]string) (int, M, http.Header) {
	req := httptest.NewRequest(method, "http://127.0.0.1:17867"+path, strings.NewReader(body))
	if method == "POST" {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	for k, v := range headers {
		if k == "host" {
			req.Host = v
		} else {
			req.Header.Set(k, v)
		}
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	var out M
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out, w.Header()
}
func TestHousingAuthScopesAndMedia(t *testing.T) {
	dir := t.TempDir()
	h, e := NewHousing(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer h.Close()
	serve := h.Handler("127.0.0.1:17867")
	ext := "chrome-extension://" + strings.Repeat("a", 32)
	for _, x := range []struct {
		p, method, body, head, value string
		status                       int
	}{
		{"/health", "GET", "", "host", "other", 403}, {"/", "GET", "", "", "", 200},
		{"/api/state", "GET", "", "", "", 401}, {"/api/login", "POST", `[]`, "", "", 400},
		{"/api/login", "POST", `{}`, "Content-Type", "text/plain", 415}, {"/api/action", "POST", "{}", "Origin", ext, 403},
		{"/api/clip", "OPTIONS", "", "Origin", ext, 204}, {"/api/clip", "POST", "{}", "Origin", ext, 403},
		{"/api/clip", "POST", strings.Repeat(" ", 1<<20+1), "Origin", ext, 413},
		{"/api/state", "GET", "", "Origin", "https://example.org", 403}, {"/data/xunju.sqlite", "GET", "", "", "", 401},
	} {
		hd := map[string]string{}
		if x.head != "" {
			hd[x.head] = x.value
		}
		code, _, resp := houseHTTP(serve, x.method, x.p, "", x.body, hd)
		if code != x.status {
			t.Fatalf("status %d for %s", code, x.p)
		}
		if x.method == "OPTIONS" && resp.Get("Access-Control-Allow-Origin") != ext {
			t.Fatal("CORS")
		}
	}
	_, login, _ := houseHTTP(serve, "POST", "/api/login", "", `{"pin":"`+h.auth.pin+`"}`, nil)
	token := S(login["session"])
	if token == "" {
		t.Fatal("login")
	}
	handle := func(command string) M {
		c, data, _ := houseHTTP(serve, "POST", "/api/action", token, `{"type":"`+command+`"}`, nil)
		if c != 200 {
			t.Fatalf("%s %d", command, c)
		}
		return data
	}
	clip := S(handle("integration.clip")["code"])
	sample := `{"items":[{"title":"演示甲","rent":4580,"notes":"manual","favorite":true,"media":[{"kind":"image","url":"local:fake"}]}]}`
	code, out, _ := houseHTTP(serve, "POST", "/api/clip", clip, sample, map[string]string{"Origin": ext})
	if code != 200 || Int(out["added"]) != 1 || out["items"] != nil {
		t.Fatal("clip")
	}
	if c, _, _ := houseHTTP(serve, "GET", "/api/state", clip, "", nil); c != 401 {
		t.Fatal("clip got state")
	}
	m := mustFind(t, h, M{}, 1)[0]
	if B(m["favorite"]) || S(m["notes"]) != "" || len(Maps(m["media"])) > 0 {
		t.Fatal("mutable fields")
	}
	handle("integration.clipRevoke")
	if c, _, _ := houseHTTP(serve, "POST", "/api/clip", clip, sample, nil); c != 403 {
		t.Fatal("clip not revoked")
	}
	pair := S(handle("integration.code")["code"])
	use := func() (int, M) {
		c, r, _ := houseHTTP(serve, "POST", "/v1/bot/pair", "", `{"code":"`+pair+`"}`, nil)
		return c, r
	}
	c, r := use()
	if c != 200 {
		t.Fatal("pair failed")
	}
	if again, _ := use(); again != 403 {
		t.Fatal("reused")
	}
	query := S(r["token"])
	c, r, _ = houseHTTP(serve, "GET", "/v1/bot/query?tool=house_search", query, "", nil)
	if c != 200 || !strings.Contains(S(r["房源"]), "4580") || strings.Contains(S(r["房源"]), "演示甲") {
		t.Fatal("safe summary")
	}
	if c, _, _ := houseHTTP(serve, "GET", "/api/state", query, "", nil); c != 401 {
		t.Fatal("query took over console")
	}
	if c, _, _ := houseHTTP(serve, "GET", "/v1/bot/query?tool=post.send", query, "", nil); c != 404 {
		t.Fatal("unexpected command")
	}
	handle("integration.revoke")
	if c, _, _ := houseHTTP(serve, "GET", "/v1/bot/query?tool=house_search", query, "", nil); c != 403 {
		t.Fatal("revoked")
	}
	if _, _, err := h.Media("../../xunju.sqlite"); Status(err) != 404 {
		t.Fatal("filename access")
	}
	c, _, _ = houseHTTP(serve, "POST", "/api/media", token, "<script>bad</script>", nil)
	if c != 415 {
		t.Fatal("executable media")
	}
	photo, err := os.ReadFile("web/photos/18470967.jpg")
	if err != nil {
		t.Fatal(err)
	}
	c, file, _ := houseHTTP(serve, "POST", "/api/media", token, string(photo), nil)
	if c != 200 || file["mime"] != "image/jpeg" {
		t.Fatal("upload")
	}
	path := "/api/media/" + S(file["id"])
	if c, _, _ := houseHTTP(serve, "GET", path, query, "", nil); c != 401 {
		t.Fatal("leaked media")
	}
	if c, _, resp := houseHTTP(serve, "GET", path, token, "", map[string]string{"Range": "bytes=0-15"}); c != 206 || resp.Get("Content-Length") != "16" {
		t.Fatal("partial playback")
	}
	if c, _, _ := houseHTTP(serve, "POST", "/api/logout", token, "{}", nil); c != 200 {
		t.Fatal("logout")
	}
	if c, _, _ := houseHTTP(serve, "GET", path, token, "", nil); c != 401 {
		t.Fatal("session still active")
	}
}
func TestHouseConfigBoundaries(t *testing.T) {
	h := testHouseApp(t)
	for _, uri := range []string{"http://example.org/feed", "https://username@host/feed", "file:///test", "https://demo/feed?token=private", "https://bad/#hash"} {
		if _, e := h.configure(M{"name": "feed", "label": "demo", "url": uri}); Status(e) != 400 {
			t.Fatal("endpoint")
		}
	}
	save := func(url, key string) {
		_, err := h.configure(M{"name": "feed", "url": url, "enabled": true, "label": "current", "key": key})
		if err != nil {
			t.Fatal(err)
		}
	}
	save("https://example.org/1", "only-demo-credential")
	save("https://example.org/1", "")
	if !h.Secrets.Has("feed") {
		t.Fatal("same URL credential lost")
	}
	data, _ := json.Marshal(h.State())
	if bytes.Contains(data, []byte("only-demo-credential")) {
		t.Fatal("credential leaked")
	}
	save("https://example.org/2", "")
	if h.Secrets.Has("feed") {
		t.Fatal("credential forwarded to different target")
	}
}
func TestHouseWatchReceiptAndRestart(t *testing.T) {
	var posted atomic.Int32
	svc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer local-test" {
			t.Error("wrong project")
		}
		if r.Method == "POST" {
			data, _ := io.ReadAll(r.Body)
			if bytes.Contains(data, []byte("地铁站")) || bytes.Contains(data, []byte("合成测试房")) {
				t.Error("sensitive content")
			}
			n := posted.Add(1)
			if n == 2 {
				w.WriteHeader(502)
				return
			}
			w.WriteHeader(202)
			fmt.Fprintf(w, `{"id":"receipt%d","status":"queued"}`, n)
		} else {
			fmt.Fprint(w, `{"id":"receipt1","status":"sent"}`)
		}
	}))
	defer svc.Close()
	dir := t.TempDir()
	h, e := NewHousing(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer h.Close()
	h.hubURL = svc.URL
	h.DB.Put("config", "notify", M{"peer": "bot-hub", "enabled": true, "url": svc.URL, "revision": "1"})
	_ = h.Secrets.Put("notify", "local-test", false)
	_, _ = h.SaveListing(residence(1))
	w, e := h.watchAction(t.Context(), M{"type": "watch.save", "name": "条件", "filters": M{"city": "杭州"}, "notify": true, "active": false})
	if e != nil {
		t.Fatal(e)
	}
	id := S(w["id"])
	run := func() M {
		m, e := h.runWatch(context.Background(), id, false)
		if e != nil {
			t.Fatal(e)
		}
		return m
	}
	run()
	if posted.Load() != 0 {
		t.Fatal("baseline")
	}
	_, _ = h.SaveListing(residence(2))
	w = run()
	if posted.Load() != 1 {
		t.Fatal("new home")
	}
	receipt, e := h.receipt(t.Context(), S(w["receipt"]))
	if e != nil || receipt["status"] != "sent" {
		t.Fatal("receipt reconcile")
	}
	update := residence(2)
	update["rent"] = 1800
	_, _ = h.SaveListing(update)
	w = run()
	run()
	if posted.Load() != 2 || h.DB.Get("receipts", S(w["receipt"]))["status"] != "unknown" {
		t.Fatal("unknown retried")
	}
	h.Close()
	h, e = NewHousing(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer h.Close()
	if h.Secrets.Has("notify") {
		t.Fatal("in-memory key persisted")
	}
	run()
	mustFind(t, h, M{}, 2)
	mustFind(t, h, M{"demo": true}, 8)
	if posted.Load() != 2 {
		t.Fatal("replayed after restart")
	}
}

func TestHomeSearchScale(t *testing.T) {
	if os.Getenv("XUNJU_PERF") == "" {
		t.Skip("opt-in synthetic benchmark")
	}
	h := testHouseApp(t)
	const count = 50000
	begin := time.Now()
	if err := h.DB.Atomic(func(s *Store) error {
		for i := 0; i < count; i++ {
			row := residence(i)
			row["rent"] = 1800 + i%6200
			row["id"] = S(i)
			row["stage"] = "待看"
			row["updated"] = Ms()
			if i%2 == 1 {
				row["city"] = "上海"
				row["district"] = "黄浦区"
			}
			row["point"] = M{"lng": 120.12 + float64(i%130)/1000, "lat": 30.22 + float64(i%100)/1000, "crs": "wgs84"}
			if e := writeHouse(s, row, S(i)); e != nil {
				return e
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	t.Logf("synthetic rows %d load %d ms", count, time.Since(begin).Milliseconds())
	_, err := h.geoAction(t.Context(), M{"type": "geo.save", "name": "合成终点", "point": localPlaces[0]})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		f    M
	}{
		{"recent", M{}}, {"city+rent+text", M{"city": "杭州", "maxRent": 3600, "q": "近地铁", "sort": "rent"}}, {"commute", M{"city": "杭州", "maxMinutes": 45, "sort": "commute"}}} {
		runTimes := []int{}
		hits := 0
		for i := 0; i < 15; i++ {
			begin = time.Now()
			res, err := h.Search(test.f)
			if err != nil {
				t.Fatal(err)
			}
			elapsed := time.Since(begin)
			hits = Int(res["total"])
			if hits < 24 || len(Maps(res["items"])) != 24 {
				t.Fatal("page mismatch")
			}
			runTimes = append(runTimes, int(elapsed.Microseconds()))
		}
		slices.Sort(runTimes)
		t.Logf("%s matches=%d page=24 n=15 median=%.2fms max=%.2fms", test.name, hits, float64(runTimes[7])/1000, float64(runTimes[14])/1000)
	}
}
func TestSourceIdentityReferenceAndComparison(t *testing.T) {
	h := testHouseApp(t)
	a := residence(1)
	a["url"] = "https://example.org/old"
	old, err := h.save(a, true)
	if err != nil {
		t.Fatal(err)
	}
	a["url"] = "https://example.org/moved"
	latest, err := h.save(a, true)
	if err != nil || latest["id"] != old["id"] || !slices.Contains(Texts(latest["related"]), "https://example.org/old") {
		t.Fatal("new link doubled source")
	}
	b := Clone(a)
	b["source"] = "beike"
	b["url"] = "https://example.net/another"
	if _, e := h.save(b, true); e != nil {
		t.Fatal(e)
	}
	data, e := h.listingAction(M{"type": "listing.get", "id": old["id"]})
	if e != nil || len(Maps(data["possible"])) != 1 {
		t.Fatal("missing similar row")
	}
	mustFind(t, h, M{}, 2)
	mustFind(t, h, M{"q": old["reference"]}, 1)
	r, e := h.chatQuery("house_search", "西湖区，整租两室 2500以内")
	if e != nil || Int(r["数量"]) != 2 || !strings.Contains(S(r["房源"]), S(old["reference"])) {
		t.Fatal("Chinese room expression")
	}
}
