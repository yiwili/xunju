package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Map images are fetched only on demand, with the provider key on the server.
// Never relay error JSON or arbitrary remote content into the image renderer.
func (h *Housing) mapImage(ctx context.Context, in M) (M, error) {
	c, k, e := h.credential("amap")
	if e != nil {
		return nil, e
	}
	if k == "" {
		return nil, E(400, "请配置高德 Web 服务密钥，再加载地图")
	}
	center, err := normalPoint(Obj(in["point"]))
	if err != nil {
		return nil, err
	}
	z, w, ht := Int(in["zoom"]), Int(in["width"]), Int(in["height"])
	if center["crs"] != "gcj02" || z < 1 || z > 17 || w < 100 || w > 1024 || ht < 100 || ht > 1024 {
		return nil, E(400, "静态地图需要高德 GCJ-02 坐标和有效的显示范围")
	}
	q := url.Values{"key": {k}, "location": {coords(center)}, "size": {fmt.Sprintf("%d*%d", w, ht)}, "zoom": {S(z)}}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(S(c["url"]), "/")+"/v3/staticmap?"+q.Encode(), nil)
	if err != nil {
		return nil, E(400, "静态地图配置有误")
	}
	res, err := h.Client.Do(req)
	if err != nil {
		return nil, E(502, "地图暂时不可用")
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20+1))
	mime := http.DetectContentType(data)
	if res.StatusCode != 200 || err != nil || len(data) > 4<<20 || !acceptedMedia[mime] || !strings.HasPrefix(mime, "image/") {
		return nil, E(502, "高德图片不可用，请核对密钥和配额")
	}
	return M{"image": "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)}, nil
}
