package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

func (h *Housing) integrationState() M {
	h.pairMu.Lock()
	defer h.pairMu.Unlock()
	link := h.DB.Get("peers", "bot-hub")
	return M{"paired": link != nil, "pairedAt": link["created"], "pairUntil": h.pairUntil, "clipUntil": h.clipUntil, "receipts": h.DB.All("receipts", 15)}
}
func (h *Housing) integrationAction(ctx context.Context, in M) (M, error) {
	if in["type"] == "integration.notifyTest" {
		if !B(in["confirmed"]) {
			return nil, E(400, "发送测试消息需要确认目标会话")
		}
		return h.notify(ctx, ID(), "寻居通知测试", "本条用于确认你选择的房源提醒会话。", "")
	}
	if in["type"] == "integration.receipt" {
		return h.receipt(ctx, S(in["id"]))
	}
	h.pairMu.Lock()
	defer h.pairMu.Unlock()
	switch in["type"] {
	case "integration.code":
		code := Token("xjp")
		h.pairCode = Hash(code)
		h.pairUntil = Ms() + 300000
		return M{"code": code, "expires": h.pairUntil}, nil
	case "integration.revoke":
		h.pairCode = ""
		h.pairUntil = 0
		h.DB.Del("peers", "bot-hub")
	case "integration.clip":
		code := Token("xjc")
		h.clipCode = Hash(code)
		h.clipUntil = Ms() + 3600000
		return M{"code": code, "expires": h.clipUntil}, nil
	case "integration.clipRevoke":
		h.clipCode = ""
		h.clipUntil = 0
	default:
		return nil, E(404, "未知接入操作")
	}
	return M{"revoked": true}, nil
}
func (h *Housing) clip(token string, in M) (M, error) {
	h.pairMu.Lock()
	defer h.pairMu.Unlock()
	if h.clipUntil <= Ms() || !Equal(Hash(token), h.clipCode) {
		return nil, E(403, "导入凭据无效或已过期")
	}
	items := List(in["items"])
	if len(items) > 30 || len(items) != len(Maps(in["items"])) {
		return nil, E(400, "请选择 1 到 30 条有效房源")
	}
	result, e := h.importRows(Maps(in["items"]), 30)
	if e != nil {
		return nil, e
	}
	delete(result, "items")
	return result, nil
}
func (h *Housing) peer(r *http.Request, in M) (M, error) {
	h.pairMu.Lock()
	defer h.pairMu.Unlock()
	path := r.URL.Path
	if path == "/v1/bot/pair" && r.Method == "POST" {
		if h.pairUntil <= Ms() || !Equal(Hash(S(in["code"])), h.pairCode) {
			return nil, E(403, "连接码过期或无效")
		}
		token := Token("xjq")
		h.DB.Put("peers", "bot-hub", M{"digest": Hash(token), "created": Ms()})
		h.pairCode = ""
		h.pairUntil = 0
		return M{"token": token}, nil
	}
	if !Equal(Hash(authToken(r)), S(h.DB.Get("peers", "bot-hub")["digest"])) {
		return nil, E(403, "未授权")
	}
	if path == "/v1/bot/revoke" && r.Method == "POST" {
		h.DB.Del("peers", "bot-hub")
		return M{"revoked": true}, nil
	}
	if path != "/v1/bot/query" || r.Method != "GET" {
		return nil, E(404, "无此只读命令")
	}
	return h.chatQuery(r.URL.Query().Get("tool"), r.URL.Query().Get("query"))
}

var withinBudget = regexp.MustCompile(`(?:预算|不超过|低于|最多|<=|≤)\s*(\d{2,6})\s*元?(?:以内|以下)?|(\d{2,6})\s*元?(?:以内|以下)`)
var withinTime = regexp.MustCompile(`(?:通勤)?\s*(\d{1,3})\s*分钟(?:以内|以下)?`)
var requestedRooms = regexp.MustCompile(`([一二两三四五六七八九1-9])\s*(?:居室|室|居)(?:[一二两三四1-4]厅)?`)
var districtOnly = regexp.MustCompile(`^[\p{Han}]{2,11}(?:区|县|市|州|旗)$`)
var cityOnly = regexp.MustCompile(`^[\p{Han}]{2,7}市?$`)

func safeSummary(m M) string {
	location := ""
	if s := S(m["city"]); cityOnly.MatchString(s) {
		location = s
	}
	if s := S(m["district"]); districtOnly.MatchString(s) {
		location += s
	}
	if location == "" {
		location = "区域待核实"
	}
	ref := listingReference(m)
	parts := []string{ref + " " + location}
	if kind := S(m["kind"]); housingKinds[kind] && kind != "不限" {
		parts = append(parts, kind)
	}
	if n := Int(m["rooms"]); n > 0 {
		parts = append(parts, S(n)+"室")
	}
	if n := Num(m["area"]); n > 0 {
		parts = append(parts, S(n)+"㎡")
	}
	if n := Num(m["rent"]); n > 0 {
		parts = append(parts, S(n)+"元/月")
	} else {
		parts = append(parts, "价格待核实")
	}
	if trip := Obj(m["trip"]); trip != nil {
		method := S(trip["label"])
		if B(trip["estimated"]) {
			method += "估算"
		} else {
			method += "路线"
		}
		parts = append(parts, method+S(trip["minutes"])+"分钟")
	}
	return strings.Join(parts, " · ")
}
func (h *Housing) chatQuery(tool, q string) (M, error) {
	label := map[string]string{"house_search": "房源", "house_commute": "通勤", "house_favorites": "收藏"}[tool]
	if label == "" {
		return nil, E(404, "无此查询")
	}
	if utf8.RuneCountInString(q) > 140 || strings.ContainsAny(q, "@:/\\") || Redact(q, 140) != Clean(q, 140) {
		return nil, E(400, "请使用小区、户型或预算进行检索")
	}
	f := M{"limit": 5, "favorite": tool == "house_favorites"}
	if tool == "house_commute" {
		if h.tripSettings(false)["point"] == nil {
			return M{"提示": "请先在寻居设置通勤目的地"}, nil
		}
		f["sort"] = "commute"
		f["located"] = true
	}
	q = keyText(strings.NewReplacer("，", " ", ",", " ", "、", " ").Replace(q))
	if match := requestedRooms.FindStringSubmatch(q); len(match) > 0 {
		rooms := Int(match[1])
		if rooms == 0 {
			rooms = map[string]int{"一": 1, "二": 2, "两": 2, "三": 3, "四": 4, "五": 5, "六": 6, "七": 7, "八": 8, "九": 9}[match[1]]
		}
		f["rooms"] = rooms
		q = requestedRooms.ReplaceAllString(q, " ")
	}
	if match := withinBudget.FindStringSubmatch(q); len(match) > 0 {
		f["maxRent"] = Int(match[1] + match[2])
		q = withinBudget.ReplaceAllString(q, " ")
	}
	if match := withinTime.FindStringSubmatch(q); len(match) > 0 {
		f["maxMinutes"] = Int(match[1])
		q = withinTime.ReplaceAllString(q, " ")
	}
	for _, name := range []string{"整租", "合租", "转租"} {
		if strings.Contains(q, name) {
			f["kind"] = name
			q = strings.ReplaceAll(q, name, " ")
			break
		}
	}
	f["q"] = strings.TrimSpace(q)
	page, err := h.Search(f)
	if err != nil {
		return M{"提示": Message(err)}, nil
	}
	lines := []string{}
	for _, m := range Maps(page["items"]) {
		s := safeSummary(m)
		if tool == "house_commute" && m["trip"] == nil {
			s += " · 路线待查"
		}
		lines = append(lines, s)
	}
	out := M{"数量": S(page["total"])}
	if len(lines) == 0 {
		out["提示"] = "本机房源中没有符合条件的记录，示例不会出现在聊天里。"
	} else {
		out[label] = strings.Join(lines, "\n")
		if Int(page["total"]) > len(lines) {
			out["提示"] = "显示前 5 套，详情请在寻居查看。"
		}
	}
	return out, nil
}

var receiptPattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,80}$`)

func (h *Housing) relay(ctx context.Context, event M, id, expected string) (M, error) {
	cfg, key, err := h.credential("notify")
	if err != nil {
		return nil, err
	}
	if cfg["peer"] != "bot-hub" || cfg["url"] != h.hubURL || !B(cfg["enabled"]) || key == "" || expected != "" && expected != S(cfg["revision"]) {
		return nil, E(409, "通知尚未启用或会话配置已变更")
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	uri := S(cfg["url"]) + "/v1/notifications"
	var body io.Reader
	method := "GET"
	status := 200
	if event != nil {
		b, _ := json.Marshal(event)
		body = bytes.NewReader(b)
		method = "POST"
		status = 202
	} else {
		if !receiptPattern.MatchString(id) {
			return nil, E(400, "无效回执")
		}
		uri += "/" + id
	}
	req, err := http.NewRequestWithContext(ctx, method, uri, body)
	if err != nil {
		return nil, E(400, "机器人中心地址无效")
	}
	req.Header.Set("Authorization", "Bearer "+key)
	if method == "POST" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := h.Client.Do(req)
	if err != nil {
		return nil, E(502, "未收到机器人中心回执，请检查本机服务或在机器人中心确认状态")
	}
	defer res.Body.Close()
	if res.StatusCode != status {
		if res.StatusCode >= 400 && res.StatusCode < 500 {
			return nil, E(409, "机器人中心未受理，请检查授权、目标会话、静音和频率")
		}
		return nil, E(502, "机器人中心响应异常，请核对回执")
	}
	var raw M
	b, e := io.ReadAll(io.LimitReader(res.Body, 8193))
	if e != nil || len(b) > 8192 || json.Unmarshal(b, &raw) != nil || !receiptPattern.MatchString(S(raw["id"])) || id != "" && id != S(raw["id"]) {
		return nil, E(502, "机器人中心回执不完整")
	}
	switch S(raw["status"]) {
	case "sent", "queued", "sending", "unknown", "cancelled", "expired":
	default:
		return nil, E(502, "未知通知状态")
	}
	return M{"id": raw["id"], "status": raw["status"], "at": Ms(), "revision": cfg["revision"]}, nil
}
func (h *Housing) notify(ctx context.Context, eventID, title, text, revision string) (M, error) {
	if previous := h.DB.Get("receipts", eventID); previous != nil {
		return previous, nil
	}
	pending := M{"event": eventID, "at": Ms(), "title": title, "status": "unknown"}
	h.DB.Put("receipts", eventID, pending)
	result, e := h.relay(ctx, M{"eventId": eventID, "title": title, "text": text}, "", revision)
	if e != nil {
		if Status(e) < 500 {
			pending["status"] = "denied"
		}
		pending["message"] = Message(e)
		h.DB.Put("receipts", eventID, pending)
		return pending, e
	}
	result["title"] = title
	result["event"] = eventID
	h.DB.Put("receipts", eventID, result)
	h.DB.Trim("receipts", 3000)
	return result, nil
}
func (h *Housing) receipt(ctx context.Context, eventID string) (M, error) {
	row := h.DB.Get("receipts", eventID)
	if row == nil || row["id"] == nil {
		return nil, E(400, "没有可核对的远程编号")
	}
	result, err := h.relay(ctx, nil, S(row["id"]), S(row["revision"]))
	if err != nil {
		return nil, err
	}
	row["status"] = result["status"]
	row["checked"] = Ms()
	h.DB.Put("receipts", eventID, row)
	return row, nil
}

func watchText(m M, drop bool) string {
	action := "发现新房源"
	if drop {
		action = "房源降价"
	}
	return fmt.Sprintf("%s · %s", action, safeSummary(m))
}
