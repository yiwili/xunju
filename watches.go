package main

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// A new watch takes a baseline of current matches. Refreshes never re-send
// it. A distinct event is created only when a home appears or gets cheaper.
func (h *Housing) watchMatches(f M) ([]M, error) {
	out := []M{}
	f = Clone(f)
	f["limit"] = 60
	for i := 1; i <= 50; i++ {
		f["page"] = i
		page, err := h.Search(f)
		if err != nil {
			return nil, err
		}
		if Int(page["total"]) > 3000 {
			return nil, E(400, "此订阅匹配超过 3000 套，请缩小筛选范围")
		}
		out = append(out, Maps(page["items"])...)
		if len(out) >= Int(page["total"]) || len(Maps(page["items"])) == 0 {
			break
		}
	}
	return out, nil
}
func (h *Housing) watchAction(ctx context.Context, in M) (M, error) {
	id := S(in["id"])
	if S(in["type"]) == "watch.run" {
		return h.runWatch(ctx, id, false)
	}
	h.watchMu.Lock()
	defer h.watchMu.Unlock()
	if S(in["type"]) == "watch.save" {
		if len(h.DB.All("watches", 25)) >= 25 {
			return nil, E(400, "最多保存 25 组条件")
		}
		name, err := Field(in["name"], "订阅名称", 48)
		if err != nil {
			return nil, err
		}
		f := M{}
		input := Obj(in["filters"])
		for _, k := range []string{"q", "city", "district", "minRent", "maxRent", "minArea", "maxArea", "kind", "rooms", "maxMinutes", "radius", "stage", "tags", "sources", "favorite", "sort"} {
			if input[k] != nil {
				f[k] = input[k]
			}
		}
		f["sources"] = Texts(input["sources"])
		f["tags"] = sanitizeTags(input["tags"])
		if len(Texts(f["sources"])) > 16 || len(S(f["q"])) > 480 || len(S(f["city"])) > 120 || len(S(f["district"])) > 160 {
			return nil, E(400, "请缩短订阅条件")
		}
		if B(in["online"]) && len(Texts(f["sources"])) == 0 {
			return nil, E(400, "联网刷新需要至少选择一个来源")
		}
		if B(in["notify"]) && (!B(h.Config("notify")["enabled"]) || !h.Secrets.Has("notify")) {
			return nil, E(400, "请先在接入页启用机器人中心通知")
		}
		interval := Int(in["interval"])
		if interval == 0 {
			interval = 60
		}
		if interval < 30 || interval > 1440 {
			return nil, E(400, "间隔应在 30 到 1440 分钟之间")
		}
		id = ID()
		rows, err := h.watchMatches(f)
		if err != nil {
			return nil, err
		}
		prices := M{}
		for _, item := range rows {
			prices[S(item["id"])] = Num(item["rent"])
		}
		watch := M{"id": id, "name": name, "filters": f, "active": B(in["active"]), "online": B(in["online"]), "notify": B(in["notify"]),
			"notifyRevision": h.Config("notify")["revision"], "created": Ms(), "interval": interval, "next": Ms() + int64(interval)*60000, "count": len(rows), "revision": ID(), "message": "已记录当前匹配，首次只提醒新增或降价"}
		err = h.DB.Atomic(func(tx *Store) error { tx.Put("watchPrices", id, prices); tx.Put("watches", id, watch); return nil })
		return watch, err
	}
	w := h.DB.Get("watches", id)
	if w == nil {
		return nil, E(404, "订阅不存在")
	}
	switch in["type"] {
	case "watch.remove":
		if c := h.watchCancel[id]; c != nil {
			c()
		}
		h.DB.Del("watchPrices", id)
		h.DB.Del("watches", id)
		return M{"removed": true}, nil
	case "watch.toggle":
		if c := h.watchCancel[id]; c != nil {
			c()
		}
		w["active"] = B(in["active"])
		w["revision"] = ID()
		w["next"] = Ms() + I64(w["interval"])*60000
		h.DB.Put("watches", id, w)
		return w, nil
	}
	return nil, E(404, "未知订阅操作")
}
func (h *Housing) runWatch(parent context.Context, id string, scheduled bool) (M, error) {
	h.watchMu.Lock()
	w := h.DB.Get("watches", id)
	if w == nil || scheduled && (!B(w["active"]) || I64(w["next"]) > Ms()) {
		h.watchMu.Unlock()
		return nil, E(404, "本次订阅已暂停或移除")
	}
	if h.watchCancel[id] != nil {
		h.watchMu.Unlock()
		return nil, E(409, "本次订阅正在运行")
	}
	ctx, cancel := context.WithTimeout(parent, 75*time.Second)
	h.watchCancel[id] = cancel
	w["next"] = Ms() + I64(w["interval"])*60000
	h.DB.Put("watches", id, w)
	h.watchMu.Unlock()
	defer func() { cancel(); h.watchMu.Lock(); delete(h.watchCancel, id); h.watchMu.Unlock() }()
	f := Obj(w["filters"])
	details := []string{}
	if B(w["online"]) {
		input := Clone(f)
		input["online"] = true
		input["saveResults"] = true
		result, e := h.discover(ctx, input)
		if e != nil {
			details = append(details, Message(e))
		} else {
			reports := Maps(result["reports"])
			ok := 0
			for _, r := range reports {
				if r["status"] == "ok" {
					ok++
				}
			}
			details = append(details, fmt.Sprintf("联网成功 %d/%d 个来源，本轮入库 %d 条", ok, len(reports), Int(result["saved"])))
		}
	}
	if ctx.Err() != nil {
		return nil, E(409, "刷新已中断")
	}
	rows, err := h.watchMatches(f)
	if err != nil {
		details = append(details, Message(err))
	}
	prices := h.DB.Get("watchPrices", id)
	if prices == nil {
		prices = M{}
	}
	changed, drop, alerts := 0, 0, []string{}
	for _, r := range rows {
		rid, price := S(r["id"]), Num(r["rent"])
		prev, known := prices[rid]
		cheaper := known && price > 0 && Num(prev) > price
		if !known || cheaper {
			if cheaper {
				drop++
			} else {
				changed++
			}
			if len(alerts) < 4 {
				alerts = append(alerts, watchText(r, cheaper))
			}
		}
		if price > 0 || !known {
			prices[rid] = price
		}
	}
	details = append(details, fmt.Sprintf("匹配 %d 套，新增 %d 套，降价 %d 套", len(rows), changed, drop))
	h.watchMu.Lock()
	if h.DB.Get("watches", id)["revision"] != w["revision"] || ctx.Err() != nil {
		h.watchMu.Unlock()
		return nil, E(409, "订阅已变更")
	}
	w["count"] = len(rows)
	w["last"] = Ms()
	w["message"] = strings.Join(details, "。")
	err = h.DB.Atomic(func(tx *Store) error { tx.Put("watchPrices", id, prices); tx.Put("watches", id, w); return nil })
	h.watchMu.Unlock()
	if err != nil {
		return nil, err
	}
	if B(w["notify"]) && len(alerts) > 0 && ctx.Err() == nil {
		msg := strings.Join(alerts, "　")
		title := fmt.Sprintf("寻居更新 · 新增 %d 套，降价 %d 套", changed, drop)
		result, e := h.notify(ctx, ID(), title, msg, S(w["notifyRevision"]))
		h.watchMu.Lock()
		if h.DB.Get("watches", id)["revision"] == w["revision"] {
			if e != nil {
				w["message"] = S(w["message"]) + "。" + Message(e)
			}
			w["receipt"] = result["event"]
			h.DB.Put("watches", id, w)
		}
		h.watchMu.Unlock()
	}
	return w, nil
}
func (h *Housing) watchTick() {
	defer func() { _ = recover() }()
	for _, w := range h.DB.All("watches") {
		if h.Ctx.Err() != nil {
			return
		}
		if B(w["active"]) && I64(w["next"]) <= Ms() {
			_, _ = h.runWatch(h.Ctx, S(w["id"]), true)
		}
	}
}
func (h *Housing) startWatches() {
	h.wg.Go(func() {
		timer := time.NewTicker(30 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-h.Ctx.Done():
				return
			case <-timer.C:
				h.watchTick()
			}
		}
	})
}
