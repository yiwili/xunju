package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var cityCodeFormat = regexp.MustCompile(`^[0-9]{3,6}$`)
var modeNames = map[string]string{"walking": "步行", "bicycling": "骑行", "driving": "驾车", "transit": "公交地铁"}
var localPlaces = []M{
	{"name": "武林广场", "city": "杭州", "lng": 120.1637, "lat": 30.2735, "crs": "wgs84", "cityCode": "0571"},
	{"name": "西湖文化广场", "city": "杭州", "lng": 120.1651, "lat": 30.2817, "crs": "wgs84", "cityCode": "0571"},
	{"name": "黄龙体育中心", "city": "杭州", "lng": 120.1272, "lat": 30.2703, "crs": "wgs84", "cityCode": "0571"},
	{"name": "杭州东站", "city": "杭州", "lng": 120.2082, "lat": 30.2933, "crs": "wgs84", "cityCode": "0571"},
	{"name": "市民中心", "city": "杭州", "lng": 120.2119, "lat": 30.2446, "crs": "wgs84", "cityCode": "0571"},
	{"name": "人民广场", "city": "上海", "lng": 121.4725, "lat": 31.2304, "crs": "wgs84", "cityCode": "021"},
	{"name": "天安门", "city": "北京", "lng": 116.3913, "lat": 39.9074, "crs": "wgs84", "cityCode": "010"},
	{"name": "市民中心", "city": "深圳", "lng": 114.0544, "lat": 22.5433, "crs": "wgs84", "cityCode": "0755"},
	{"name": "广州塔", "city": "广州", "lng": 113.3191, "lat": 23.1086, "crs": "wgs84", "cityCode": "020"},
}

func normalPoint(p M) (M, error) {
	crs := S(p["crs"])
	if crs != "wgs84" && crs != "gcj02" {
		return nil, E(400, "位置需要选择 WGS84 或高德 GCJ-02 坐标")
	}
	out := M{"crs": crs, "name": Redact(p["name"], 80), "city": Clean(p["city"], 40)}
	for key, limit := range map[string]float64{"lat": 90, "lng": 180} {
		v, e := strconv.ParseFloat(strings.TrimSpace(S(p[key])), 64)
		if e != nil || math.IsNaN(v) || math.Abs(v) > limit {
			return nil, E(400, "经纬度缺失或超出有效范围")
		}
		out[key] = math.Round(v*1e6) / 1e6
	}
	if s := S(p["cityCode"]); s != "" {
		if !cityCodeFormat.MatchString(s) {
			return nil, E(400, "城市区号应为 3 到 6 位数字")
		}
		out["cityCode"] = s
	}
	return out, nil
}
func coords(p M) string { return fmt.Sprintf("%.6f,%.6f", Num(p["lng"]), Num(p["lat"])) }
func pathDistance(a, b M) float64 {
	const deg = math.Pi / 180
	la, lb := Num(a["lat"])*deg, Num(b["lat"])*deg
	v := math.Pow(math.Sin((lb-la)/2), 2) + math.Cos(la)*math.Cos(lb)*math.Pow(math.Sin((Num(b["lng"])-Num(a["lng"]))*deg/2), 2)
	return 12742.0176 * math.Asin(math.Sqrt(min(1, max(0, v))))
}
func (h *Housing) tripSettings(demo bool) M {
	cfg := h.DB.Get("travel", "active")
	mode := S(cfg["mode"])
	if modeNames[mode] == "" {
		mode = "transit"
	}
	t := M{"mode": mode, "label": modeNames[mode], "demo": demo}
	if demo {
		t["point"] = Clone(localPlaces[0])
		t["name"] = "武林广场（示例）"
	} else if d := h.DB.Get("destinations", S(cfg["id"])); d != nil {
		t["id"] = d["id"]
		t["name"] = d["name"]
		t["point"] = d["point"]
	}
	// A change to either provider invalidates old estimates and routing responses.
	t["ref"] = S(h.Config("route")["revision"]) + "." + S(h.Config("amap")["revision"])
	return t
}
func tripID(p, t M) string {
	return Hash(coords(p) + "|" + S(p["crs"]) + "|" + coords(Obj(t["point"])) + "|" + S(Obj(t["point"])["crs"]) + "|" + S(t["mode"]) + "|" + S(t["ref"]))
}
func (h *Housing) trip(p, t M) M {
	target := Obj(t["point"])
	if target == nil || p == nil {
		return nil
	}
	mode := S(t["mode"])
	h.routeMu.RLock()
	if len(h.routes) > 0 {
		row := h.routes[tripID(p, t)]
		if row != nil && I64(row["expires"]) > Ms() {
			h.routeMu.RUnlock()
			return Clone(row)
		}
	}
	h.routeMu.RUnlock()
	if p["crs"] != target["crs"] {
		return nil
	}
	direct := pathDistance(p, target)
	// Only a transparent geometric estimate. No streets, timetables or traffic.
	speed, detour, fixed := 22., 1.35, 8.
	switch mode {
	case "walking":
		speed, detour, fixed = 4.5, 1.24, 0
	case "bicycling":
		speed, detour, fixed = 14, 1.28, 2
	case "driving":
		speed, detour, fixed = 28, 1.38, 5
	}
	mins := math.Ceil(direct*detour*60/speed + fixed)
	if direct < 0.02 {
		mins = 0
	}
	return M{"minutes": int(mins), "distance": math.Round(direct*detour*100) / 100, "straight": direct,
		"estimated": true, "provider": "本地估算", "mode": mode, "label": modeNames[mode]}
}
func (h *Housing) attachTrip(item, t M) {
	delete(item, "trip")
	if value := h.trip(Obj(item["point"]), t); value != nil {
		item["trip"] = value
	}
}

func (h *Housing) geoAction(ctx context.Context, in M) (M, error) {
	switch in["type"] {
	case "geo.background":
		return h.mapImage(ctx, in)
	case "geo.search":
		return h.findPlaces(ctx, in)
	case "geo.plan":
		return h.plan(ctx, in)
	}
	h.geoMu.Lock()
	defer h.geoMu.Unlock()
	cfg := h.DB.Get("travel", "active")
	if cfg == nil {
		cfg = M{"mode": "transit"}
	}
	id := S(in["id"])
	if mode := S(in["mode"]); mode != "" {
		if modeNames[mode] == "" {
			return nil, E(400, "不支持该出行方式")
		}
		cfg["mode"] = mode
	}
	switch in["type"] {
	case "geo.save":
		point, err := normalPoint(Obj(in["point"]))
		if err != nil {
			return nil, err
		}
		name, err := Field(in["name"], "地点名称", 48)
		if err != nil {
			return nil, err
		}
		if id == "" {
			if len(h.DB.All("destinations", 20)) >= 20 {
				return nil, E(400, "最多保留 20 个通勤目的地")
			}
			id = ID()
		} else if h.DB.Get("destinations", id) == nil {
			return nil, E(404, "地点已移除")
		}
		h.DB.Put("destinations", id, M{"id": id, "name": name, "point": point, "updated": Ms()})
		cfg["id"] = id
	case "geo.select":
		if id != "" {
			if h.DB.Get("destinations", id) == nil {
				return nil, E(404, "地点不存在")
			}
			cfg["id"] = id
		}
	case "geo.remove":
		if h.DB.Get("destinations", id) == nil {
			return nil, E(404, "地点不存在")
		}
		h.DB.Del("destinations", id)
		if cfg["id"] == id {
			delete(cfg, "id")
			if other := h.DB.All("destinations", 1); len(other) > 0 {
				cfg["id"] = other[0]["id"]
			}
		}
	default:
		return nil, E(404, "未知位置操作")
	}
	h.DB.Put("travel", "active", cfg)
	return h.tripSettings(false), nil
}

func (h *Housing) mapGET(ctx context.Context, base, path, key string, q url.Values, isAMap bool) (M, error) {
	root, err := Endpoint(base)
	if err != nil {
		return nil, err
	}
	if isAMap {
		if key == "" {
			return nil, E(400, "请先配置高德 Web 服务密钥")
		}
		q.Set("key", key)
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(root, "/")+path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, E(400, "地图地址有误")
	}
	if !isAMap && key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	res, err := h.Client.Do(req)
	if err != nil {
		return nil, E(502, "地图服务没有响应，请检查网络和配置")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, E(502, "地图服务拒绝了请求或不可用")
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 2<<20+1))
	var data M
	if err != nil || len(b) > 2<<20 || json.Unmarshal(b, &data) != nil || data == nil {
		return nil, E(502, "地图数据无效或过大")
	}
	if isAMap && S(data["status"]) != "1" {
		return nil, E(502, "高德未返回有效结果，请核对密钥、配额与城市区号")
	}
	return data, nil
}
func (h *Housing) findPlaces(ctx context.Context, in M) (M, error) {
	q, err := Field(in["q"], "检索词", 80)
	if err != nil {
		return nil, err
	}
	city := strings.TrimSuffix(Clean(in["city"], 40), "市")
	items := []M{}
	seen := map[string]bool{}
	add := func(p M, origin string) {
		if p == nil || len(items) >= 30 {
			return
		}
		id := coords(p) + "|" + S(p["crs"])
		if seen[id] {
			return
		}
		seen[id] = true
		items = append(items, M{"name": p["name"], "city": p["city"], "point": p, "origin": origin})
	}
	provider := "本机地点及房源"
	if B(in["online"]) {
		c, key, e := h.credential("amap")
		if e != nil {
			return nil, e
		}
		vals := url.Values{"keywords": {q}, "page_size": {"18"}}
		if city != "" {
			vals.Set("region", city)
			vals.Set("city_limit", "true")
		}
		data, e := h.mapGET(ctx, S(c["url"]), "/v5/place/text", key, vals, true)
		if e != nil {
			return nil, e
		}
		provider = "高德 + 本机"
		for _, item := range Maps(data["pois"]) {
			xy := strings.Split(S(item["location"]), ",")
			if len(xy) != 2 {
				continue
			}
			p, err := normalPoint(M{"name": item["name"], "lng": xy[0], "lat": xy[1], "crs": "gcj02", "cityCode": item["citycode"], "city": item["cityname"]})
			if err == nil {
				add(p, "高德")
			}
		}
	}
	match := func(p M) bool {
		return strings.Contains(keyText(S(p["city"])+S(p["name"])), keyText(q)) && (city == "" || strings.HasPrefix(S(p["city"]), city))
	}
	for _, row := range h.DB.All("destinations") {
		p := Obj(row["point"])
		p["name"] = row["name"]
		if match(p) {
			add(p, "已保存")
		}
	}
	for _, p := range localPlaces {
		if match(p) {
			add(Clone(p), "参考地标 · 约")
		}
	}
	data, _ := h.Search(M{"city": city, "q": q, "located": true, "limit": 15})
	for _, m := range Maps(data["items"]) {
		p := Obj(m["point"])
		p["name"] = m["title"]
		p["city"] = m["city"]
		add(p, "房源")
	}
	return M{"items": items, "provider": provider}, nil
}
func (h *Housing) toGCJ(ctx context.Context, p M, base, key string) (M, error) {
	if p["crs"] == "gcj02" {
		return p, nil
	}
	data, err := h.mapGET(ctx, base, "/v3/assistant/coordinate/convert", key, url.Values{"locations": {coords(p)}, "coordsys": {"gps"}}, true)
	if err != nil {
		return nil, err
	}
	xy := strings.Split(S(data["locations"]), ",")
	if len(xy) != 2 {
		return nil, E(502, "坐标转换失败")
	}
	out := Clone(p)
	out["crs"] = "gcj02"
	out["lng"] = xy[0]
	out["lat"] = xy[1]
	return normalPoint(out)
}
func (h *Housing) road(ctx context.Context, p, t M) (M, error) {
	dest := Obj(t["point"])
	if p == nil || dest == nil {
		return nil, E(400, "需要房源和通勤目的地坐标")
	}
	route, k, err := h.credential("route")
	if err != nil {
		return nil, err
	}
	amap, ak, err := h.credential("amap")
	if err != nil {
		return nil, err
	}
	if S(route["revision"])+"."+S(amap["revision"]) != S(t["ref"]) {
		return nil, E(409, "通勤配置已变更")
	}
	var data M
	mode := S(t["mode"])
	provider := "高德路线"
	var seconds, meters float64
	if B(route["enabled"]) && mode == "driving" && p["crs"] == "wgs84" && dest["crs"] == "wgs84" {
		provider = "OSRM"
		data, err = h.mapGET(ctx, S(route["url"]), "/route/v1/driving/"+coords(p)+";"+coords(dest), k, url.Values{"overview": {"false"}}, false)
		if err != nil {
			return nil, err
		}
		if paths := Maps(data["routes"]); len(paths) > 0 && data["code"] == "Ok" {
			seconds = Num(paths[0]["duration"])
			meters = Num(paths[0]["distance"])
		}
	} else {
		if ak == "" {
			return nil, E(400, "需要高德 Web 服务密钥。自建 OSRM 仅支持两端均为 WGS84 的驾车路线")
		}
		p, err = h.toGCJ(ctx, p, S(amap["url"]), ak)
		if err != nil {
			return nil, err
		}
		dest, err = h.toGCJ(ctx, dest, S(amap["url"]), ak)
		if err != nil {
			return nil, err
		}
		q := url.Values{"origin": {coords(p)}, "destination": {coords(dest)}, "show_fields": {"cost"}}
		path := "/v5/direction/" + mode
		field := "paths"
		if mode == "transit" {
			path += "/integrated"
			field = "transits"
			if S(p["cityCode"]) == "" || S(dest["cityCode"]) == "" {
				return nil, E(400, "公交规划需要在起点和终点填写城市区号，或使用高德地点搜索")
			}
			q.Set("city1", S(p["cityCode"]))
			q.Set("city2", S(dest["cityCode"]))
		}
		data, err = h.mapGET(ctx, S(amap["url"]), path, ak, q, true)
		if err != nil {
			return nil, err
		}
		if paths := Maps(Obj(data["route"])[field]); len(paths) > 0 {
			meters = Num(paths[0]["distance"])
			seconds = Num(Obj(paths[0]["cost"])["duration"])
			if seconds <= 0 {
				seconds = Num(paths[0]["duration"])
			}
		}
	}
	if seconds <= 0 || seconds > 7*86400 || meters <= 0 || meters > 30000000 {
		return nil, E(502, "当前坐标未查到完整路线，已保留原有估算")
	}
	return M{"minutes": int(math.Ceil(seconds / 60)), "distance": math.Round(meters/10) / 100, "straight": pathDistance(p, dest),
		"estimated": false, "mode": mode, "label": modeNames[mode], "provider": provider, "at": Ms(), "expires": Ms() + 1800000}, nil
}

func (h *Housing) plan(ctx context.Context, in M) (M, error) {
	ids := Texts(in["ids"])
	if len(ids) == 0 || len(ids) > 12 {
		return nil, E(400, "请一次选择 1 到 12 套房源")
	}
	t := h.tripSettings(false)
	if t["point"] == nil {
		return nil, E(400, "请先设置通勤地点")
	}
	reports := []M{}
	ctx, cancel := context.WithTimeout(ctx, 50*time.Second)
	defer cancel()
	for _, id := range ids {
		item := h.Listing(id)
		if item == nil || B(item["demo"]) {
			return nil, E(400, "请选择真实房源计算路线")
		}
		p := Obj(item["point"])
		report := M{"id": id}
		if p == nil {
			report["message"] = "该房源缺少坐标"
		} else if !B(in["online"]) {
			report["trip"] = h.trip(p, t)
			if report["trip"] == nil {
				report["message"] = "不同坐标系需要联网转换"
			}
		} else if v := h.trip(p, t); v != nil && !B(v["estimated"]) && !B(in["refresh"]) {
			report["trip"] = v
			report["cached"] = true
		} else if ctx.Err() != nil {
			report["message"] = "请求超时，剩余房源未查询"
		} else {
			v, e := h.road(ctx, p, t)
			if e != nil {
				report["message"] = Message(e)
			} else {
				latest := h.tripSettings(false)
				if tripID(p, latest) != tripID(p, t) {
					return nil, E(409, "目的地或配置已更改，请重算")
				}
				key := tripID(p, t)
				v["id"] = key
				h.DB.Put("routes", key, v)
				h.DB.Trim("routes", 2000)
				h.routeMu.Lock()
				if len(h.routes) >= 2000 {
					for k, val := range h.routes {
						if I64(val["expires"]) <= Ms() || len(h.routes) >= 2000 {
							delete(h.routes, k)
						}
					}
				}
				h.routes[key] = v
				h.routeMu.Unlock()
				report["trip"] = v
			}
		}
		reports = append(reports, report)
	}
	return M{"reports": reports, "to": t["name"]}, nil
}
