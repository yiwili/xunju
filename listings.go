package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"golang.org/x/text/unicode/norm"
	"math"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

const listingSchema = `CREATE TABLE IF NOT EXISTS homes(
 id TEXT PRIMARY KEY, source TEXT NOT NULL, identity TEXT NOT NULL UNIQUE,
 city TEXT NOT NULL, district TEXT NOT NULL, rent REAL NOT NULL, area REAL NOT NULL, rooms INTEGER NOT NULL, kind TEXT NOT NULL,
 stage TEXT NOT NULL,favorite INTEGER NOT NULL, demo INTEGER NOT NULL, updated INTEGER NOT NULL, keywords TEXT NOT NULL,
 lat REAL, lng REAL, crs TEXT, body TEXT NOT NULL);
 CREATE INDEX IF NOT EXISTS home_time ON homes(demo,updated DESC,id,stage);
 CREATE INDEX IF NOT EXISTS home_active ON homes(demo,updated DESC,id) WHERE stage<>'已排除';
 CREATE INDEX IF NOT EXISTS home_rent ON homes(demo,city,rent);
 CREATE INDEX IF NOT EXISTS home_star ON homes(demo,favorite,updated DESC);
 CREATE INDEX IF NOT EXISTS home_place ON homes(demo,city,district);
 CREATE INDEX IF NOT EXISTS home_source ON homes(demo,source);
 CREATE INDEX IF NOT EXISTS original_post ON homes(source,json_extract(body,'$.sourceId')) WHERE demo=0;`

var housingKinds = map[string]bool{"整租": true, "合租": true, "转租": true, "不限": true}
var housingStages = map[string]bool{"待看": true, "已联系": true, "已看房": true, "已排除": true, "已租": true}
var sourceLabel = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,40}$`)
var localMediaID = regexp.MustCompile(`^[a-f0-9]{32}$`)
var authParam = regexp.MustCompile(`(?i)^(token|authorization|api[_-]?key|cookie|session|password|secret|access_token|auth|sign|signature|xsec_token|x-amz-.+)$`)

func keyText(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(norm.NFKC.String(s)), " "))
}
func bit(b bool) int {
	if b {
		return 1
	}
	return 0
}

// The post URL is retained for a human visit. Tracking and session parameters
// are never stored. Raw media URLs with authentication are refused entirely.
func publicLink(value string, media bool) string {
	s := strings.TrimSpace(value)
	if len(s) > 2048 || strings.ContainsAny(s, "\\\r\n") {
		return ""
	}
	u, e := url.Parse(s)
	if e != nil || u.User != nil || u.Hostname() == "" || !(u.Scheme == "https" || (!media && u.Scheme == "http")) || isLoopbackHost(u.Hostname()) {
		return ""
	}
	q, e := url.ParseQuery(u.RawQuery)
	if e != nil {
		return ""
	}
	for k := range q {
		if authParam.MatchString(k) {
			if media {
				return ""
			}
			q.Del(k)
		}
		if !media && (strings.HasPrefix(strings.ToLower(k), "utm_") || k == "spm" || k == "from" || k == "ref" || k == "source") {
			q.Del(k)
		}
	}
	u.Host = strings.ToLower(u.Host)
	u.RawQuery = q.Encode()
	u.Fragment = ""
	u.ForceQuery = false
	return u.String()
}
func sanitizeTags(value any) []string {
	var tags []string
	if v, ok := value.(string); ok {
		tags = strings.FieldsFunc(v, func(r rune) bool { return strings.ContainsRune("，,、;； \t\n", r) })
	} else {
		tags = Texts(value)
	}
	out := []string{}
	seen := map[string]bool{}
	for _, tag := range tags {
		tag = Redact(tag, 22)
		if tag != "" && !seen[tag] {
			out = append(out, tag)
			seen[tag] = true
		}
		if len(out) >= 18 {
			break
		}
	}
	return out
}
func (h *Housing) normalizeMedia(items []M, allowLocal bool) []M {
	out := []M{}
	seen := map[string]bool{}
	for _, r := range items {
		kind, raw := S(r["kind"]), S(r["url"])
		if kind != "image" && kind != "video" {
			continue
		}
		target := publicLink(raw, true)
		if allowLocal && strings.HasPrefix(raw, "local:") {
			id := strings.TrimPrefix(raw, "local:")
			if _, mime, err := h.Media(id); err == nil && strings.HasPrefix(mime, kind+"/") {
				target = raw
			}
		}
		if target == "" || seen[target] {
			continue
		}
		seen[target] = true
		out = append(out, M{"kind": kind, "url": target, "caption": Redact(r["caption"], 70)})
		if len(out) == 24 {
			break
		}
	}
	return out
}
func housingIdentity(m M) string {
	if link := S(m["url"]); link != "" {
		return "url:" + Hash(link)
	}
	if x := S(m["sourceId"]); x != "" {
		return "id:" + Hash(S(m["source"])+"\n"+x)
	}
	return "manual:" + ID()
}
func listingReference(m M) string { return strings.ToUpper(Hash(S(m["id"]))[:9]) }
func writeHouse(db *Store, m M, key string) error {
	m["reference"] = listingReference(m)
	encoded, err := json.Marshal(m)
	if err != nil {
		return E(400, "房源字段无效")
	}
	p := Obj(m["point"])
	words := []string{S(m["reference"]), S(m["title"]), S(m["city"]), S(m["district"]), S(m["address"]), S(m["layout"]), S(m["description"]), S(m["kind"]), strings.Join(Texts(m["tags"]), " ")}
	_, err = db.q.Exec(`INSERT INTO homes(id,source,identity,city,district,rent,area,rooms,kind,stage,favorite,demo,updated,keywords,lat,lng,crs,body)
 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET source=excluded.source,identity=excluded.identity,city=excluded.city,
 district=excluded.district,rent=excluded.rent,area=excluded.area,rooms=excluded.rooms,kind=excluded.kind,stage=excluded.stage,
 favorite=excluded.favorite,updated=excluded.updated,keywords=excluded.keywords,lat=excluded.lat,lng=excluded.lng,crs=excluded.crs,body=excluded.body`,
		m["id"], m["source"], key, S(m["city"]), S(m["district"]), Num(m["rent"]), Num(m["area"]), Int(m["rooms"]), S(m["kind"]),
		m["stage"], bit(B(m["favorite"])), bit(B(m["demo"])), m["updated"], keyText(strings.Join(words, " ")), p["lat"], p["lng"], p["crs"], string(encoded))
	if err != nil {
		return E(409, "此链接已存在或本机存储不可用，请检查原记录")
	}
	db.rev.Add(1)
	return nil
}
func readHouse(s *Store, byIdentity bool, id string) (M, string) {
	attr := "id"
	if byIdentity {
		attr = "identity"
	}
	var raw, key string
	err := s.q.QueryRow("SELECT body,identity FROM homes WHERE "+attr+"=?", id).Scan(&raw, &key)
	if err == sql.ErrNoRows {
		return nil, ""
	}
	mustDB(err)
	var row M
	mustDB(json.Unmarshal([]byte(raw), &row))
	return row, key
}
func (h *Housing) Listing(id string) M {
	row, _ := readHouse(h.DB, false, id)
	if row != nil {
		h.attachTrip(row, h.tripSettings(B(row["demo"])))
	}
	return row
}
func typedNumber(raw any, maxValue float64, integral bool) (float64, error) {
	if raw == nil || raw == "" {
		return 0, nil
	}
	s := strings.TrimSpace(S(raw))
	v := Num(s)
	if v < 0 || v > maxValue || integral && math.Trunc(v) != v || v == 0 && s != "0" && s != "0.0" && s != "0.00" {
		return 0, E(400, "租金、室数或面积超出范围")
	}
	return v, nil
}
func (h *Housing) SaveListing(in M) (M, error) { return h.save(in, false) }
func (h *Housing) save(in M, imported bool) (M, error) {
	h.editMu.Lock()
	defer h.editMu.Unlock()
	row := M{}
	id := S(in["id"])
	source := Clean(in["source"], 40)
	if B(in["demo"]) || source == "demo" || strings.HasPrefix(id, "example-") {
		return nil, E(404, "示例不能导入或改成真实房源")
	}
	if !sourceLabel.MatchString(source) {
		source = "manual"
	}
	if imported {
		id = ""
		if source == "manual" {
			source = "browser"
		}
	}
	title := Redact(in["title"], 140)
	if title == "" {
		return nil, E(400, "房源标题不能为空")
	}
	for _, key := range []string{"city", "district", "address", "description", "layout", "kind", "sourceId", "url"} {
		row[key] = S(in[key])
	}
	row["source"] = source
	row["title"] = title
	row["tags"] = sanitizeTags(in["tags"])
	row["city"] = Clean(in["city"], 40)
	row["district"] = Clean(in["district"], 52)
	row["address"] = Redact(in["address"], 160)
	row["layout"] = Clean(in["layout"], 30)
	row["description"] = Redact(in["description"], 4000)
	if !housingKinds[S(row["kind"])] {
		row["kind"] = "不限"
	}
	row["url"] = publicLink(S(in["url"]), false)
	if S(in["url"]) != "" && row["url"] == "" {
		return nil, E(400, "请使用原帖的公开网页链接")
	}
	row["sourceId"] = Clean(in["sourceId"], 180)
	if imported && row["url"] == "" && row["sourceId"] == "" {
		row["sourceId"] = Hash(title + "|" + S(row["city"]) + "|" + S(row["address"]) + "|" + S(row["description"]))
	}
	if at := I64(in["published"]); at > 0 && at <= Ms()+300000 {
		row["published"] = at
	}
	for key, limit := range map[string]float64{"rent": 1000000, "rooms": 80, "area": 10000} {
		n, err := typedNumber(in[key], limit, key == "rooms")
		if err != nil {
			return nil, err
		}
		if n > 0 {
			row[key] = n
		}
	}
	if p := Obj(in["point"]); p != nil {
		point, err := normalPoint(p)
		if err != nil {
			return nil, err
		}
		row["point"] = point
	}
	media := h.normalizeMedia(Maps(in["media"]), !imported)
	if !imported && len(media) != len(Maps(in["media"])) {
		return nil, E(400, "媒体有重复、需要授权、格式不支持或超过 24 项")
	}
	row["media"] = media
	identity := housingIdentity(row)
	var existing M
	if id != "" {
		old, key := readHouse(h.DB, false, id)
		if old == nil || B(old["demo"]) {
			return nil, E(404, "未找到可编辑的真实房源")
		}
		existing = old
		if old["url"] == row["url"] && old["sourceId"] == row["sourceId"] {
			identity = key
		}
		if version := S(in["revision"]); version != "" && old["revision"] != version {
			return nil, E(409, "这套房已更新，请重新打开")
		}
	} else {
		existing, _ = readHouse(h.DB, true, identity)
		if sourceID := S(row["sourceId"]); sourceID != "" {
			matches := h.DB.rows("SELECT body FROM homes WHERE demo=0 AND source=? AND json_extract(body,'$.sourceId')=? ORDER BY updated DESC LIMIT 2", row["source"], sourceID)
			if len(matches) > 1 || len(matches) == 1 && existing != nil && matches[0]["id"] != existing["id"] {
				return nil, E(409, "原帖编号与已保存的链接冲突，请核对后再导入")
			}
			if len(matches) == 1 && existing == nil {
				existing = matches[0]
				if S(row["url"]) == "" {
					row["url"] = existing["url"]
					identity = housingIdentity(row)
				}
			}
		}
	}
	if existing != nil {
		for _, k := range []string{"id", "created", "favorite", "stage", "notes", "history", "related", "followAt"} {
			row[k] = existing[k]
		}
		if imported {
			if oldURL := S(existing["url"]); oldURL != "" && oldURL != row["url"] {
				links := []string{oldURL}
				for _, u := range Texts(existing["related"]) {
					if len(links) < 8 && u != oldURL && u != row["url"] {
						links = append(links, u)
					}
				}
				row["related"] = links
			}
			if row["url"] == existing["url"] && existing["source"] != row["source"] {
				row["source"] = existing["source"]
				row["sourceId"] = existing["sourceId"]
			}
			// Preserve corrections to address, details and photos on sparse result refreshes.
			for _, k := range []string{"area", "rooms", "layout", "district", "city", "address", "point", "published", "rent", "description", "sourceId"} {
				if row[k] == nil || row[k] == "" || B(existing["manualEdit"]) && k != "rent" && k != "published" {
					row[k] = existing[k]
				}
			}
			if len(media) == 0 || B(existing["manualEdit"]) {
				row["media"] = existing["media"]
			}
			if len(Texts(row["tags"])) == 0 || B(existing["manualEdit"]) {
				row["tags"] = existing["tags"]
			}
			if row["kind"] == "不限" || B(existing["manualEdit"]) {
				row["kind"] = existing["kind"]
			}
			if B(existing["manualEdit"]) {
				row["manualEdit"] = true
				row["title"] = existing["title"]
			}
		} else {
			row["manualEdit"] = true
		}
	} else {
		row["id"] = ID()
		row["favorite"] = false
		row["stage"] = "待看"
		row["notes"] = ""
		row["created"] = Ms()
	}
	if !imported {
		row["manualEdit"] = true
	}
	if !imported && in["related"] != nil {
		links := []string{}
		seen := map[string]bool{S(row["url"]): true}
		for _, s := range Texts(in["related"]) {
			u := publicLink(s, false)
			if u != "" && !seen[u] && len(links) < 8 {
				links = append(links, u)
				seen[u] = true
			}
		}
		row["related"] = links
	}
	if price := Num(row["rent"]); price > 0 && price != Num(existing["rent"]) {
		history := append([]M{{"price": price, "at": Ms()}}, Maps(existing["history"])...)
		row["history"] = history[:min(30, len(history))]
	}
	row["updated"] = Ms()
	row["revision"] = ID()
	if err := writeHouse(h.DB, row, identity); err != nil {
		return nil, err
	}
	row["new"] = existing == nil
	return row, nil
}
func (h *Housing) importRows(rows []M, limit int) (M, error) {
	if len(rows) == 0 || len(rows) > limit {
		return nil, E(400, fmt.Sprintf("请一次选择 1 至 %d 条房源", limit))
	}
	results := []M{}
	seen := map[string]bool{}
	added := 0
	for _, item := range rows {
		key := publicLink(S(item["url"]), false)
		if key != "" && seen[key] {
			continue
		}
		seen[key] = true
		row, err := h.save(item, true)
		if err != nil {
			continue
		}
		if B(row["new"]) {
			added++
		}
		results = append(results, row)
	}
	return M{"count": len(results), "added": added, "skipped": len(rows) - len(results), "items": results}, nil
}
func (h *Housing) listingAction(in M) (M, error) {
	id := S(in["id"])
	switch in["type"] {
	case "listing.save":
		return h.SaveListing(Obj(in["listing"]))
	case "listing.import":
		return h.importRows(Maps(in["items"]), 100)
	case "listing.get":
		m := h.Listing(id)
		if m == nil {
			return nil, E(404, "该房源已移除")
		}
		m["possible"] = h.possibleMatches(m)
		return m, nil
	}
	h.editMu.Lock()
	defer h.editMu.Unlock()
	m, key := readHouse(h.DB, false, id)
	if m == nil {
		return nil, E(404, "没有这套房")
	}
	switch in["type"] {
	case "listing.remove":
		if !B(in["confirmed"]) || B(m["demo"]) {
			return nil, E(400, "请先确认删除真实房源")
		}
		h.DB.exec("DELETE FROM homes WHERE id=?", id)
		return M{"removed": true}, nil
	case "listing.mark":
		if val, ok := in["favorite"]; ok {
			if _, valid := val.(bool); !valid {
				return nil, E(400, "收藏设置无效")
			}
			m["favorite"] = B(val)
		}
		if st := S(in["stage"]); st != "" {
			if !housingStages[st] {
				return nil, E(400, "无效的跟进阶段")
			}
			m["stage"] = st
		}
		if s, ok := in["notes"].(string); ok {
			if utf8.RuneCountInString(s) > 1200 {
				return nil, E(400, "备注最多 1200 字")
			}
			m["notes"] = strings.TrimSpace(s)
		}
		if _, ok := in["followAt"]; ok {
			m["followAt"] = I64(in["followAt"])
		}
		m["revision"] = ID()
		if err := writeHouse(h.DB, m, key); err != nil {
			return nil, err
		}
		return m, nil
	default:
		return nil, E(404, "未知的房源操作")
	}
}
func (h *Housing) discover(ctx context.Context, in M) (M, error) {
	data, err := h.Discover(ctx, in)
	if err != nil {
		return nil, err
	}
	if B(in["online"]) && B(in["saveResults"]) {
		rows := Maps(data["items"])
		if len(rows) > 0 {
			result, err := h.importRows(rows[:min(len(rows), 100)], 100)
			if err != nil {
				return nil, err
			}
			data["saved"] = result["count"]
			data["added"] = result["added"]
			data["skipped"] = result["skipped"]
			data["items"] = result["items"]
		}
	}
	return data, nil
}

// Matching rent alone is insufficient evidence. Similar cross-platform posts
// are left independent until the user checks both originals.
func (h *Housing) possibleMatches(m M) []M {
	rows := []M{}
	if B(m["demo"]) || S(m["city"]) == "" || Num(m["area"]) <= 0 || Num(m["rent"]) <= 0 {
		return rows
	}
	candidates := h.DB.rows("SELECT body FROM homes WHERE demo=0 AND city=? AND rent=? AND area=? AND id<>? AND source<>? AND stage<>'已排除' ORDER BY updated DESC LIMIT 30", m["city"], m["rent"], m["area"], m["id"], m["source"])
	for _, r := range candidates {
		if Int(m["rooms"]) > 0 && Int(r["rooms"]) > 0 && Int(m["rooms"]) != Int(r["rooms"]) {
			continue
		}
		addr := keyText(S(m["address"]))
		if (len([]rune(addr)) < 3 || addr != keyText(S(r["address"]))) && keyText(S(m["title"])) != keyText(S(r["title"])) {
			continue
		}
		rows = append(rows, M{"id": r["id"], "source": r["source"], "title": r["title"], "url": r["url"]})
		if len(rows) >= 4 {
			break
		}
	}
	return rows
}
