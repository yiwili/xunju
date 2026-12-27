package main

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	publishChannels   = "post-channels"
	publishDrafts     = "post-drafts"
	publishDeliveries = "post-deliveries"
	publishHandoffs   = "post-handoffs"
)

var publishManual = map[string]struct{ label, url string }{
	"xiaohongshu": {"小红书创作服务平台", "https://creator.xiaohongshu.com/publish/publish"},
	"douban":      {"豆瓣小组", "https://www.douban.com/group/"},
	"weibo":       {"微博", "https://weibo.com/"},
	"qqzone":      {"QQ 空间", "https://qzone.qq.com/"},
	"v2ex":        {"V2EX 租房", "https://www.v2ex.com/new/rent"},
}
var publishLocalID = regexp.MustCompile("^[a-f0-9]{32}$")

func publishVault(id string) string { return "post-channel:" + id }
func (h *Housing) publicChannel(row M) M {
	id := S(row["id"])
	key := publishVault(id)
	out := M{"hasKey": h.Secrets.Has(key), "remember": h.Secrets.Saved(key)}
	for _, k := range []string{"id", "label", "provider", "url", "username", "created", "updated"} {
		if v, ok := row[k]; ok {
			out[k] = v
		}
	}
	return out
}
func publicDraft(row M) M {
	out := Clone(row)
	delete(out, "contentHash")
	return out
}

func (h *Housing) PublicationState() M {
	h.publishMu.Lock()
	defer h.publishMu.Unlock()
	channels := h.DB.All(publishChannels)
	for i, row := range channels {
		channels[i] = h.publicChannel(row)
	}
	drafts := h.DB.All(publishDrafts)
	for i, row := range drafts {
		drafts[i] = publicDraft(row)
	}
	return M{"channels": channels, "drafts": drafts, "deliveries": h.DB.All(publishDeliveries, 150), "handoffs": h.DB.All(publishHandoffs, 60)}
}

func (h *Housing) Publication(ctx context.Context, in M) (M, error) {
	if ctx.Err() != nil || h.Ctx.Err() != nil {
		return nil, E(409, "操作已取消")
	}
	switch S(in["type"]) {
	case "post.channel":
		return h.publishChannel(in)
	case "post.disconnect":
		return h.disconnectChannel(S(in["id"]))
	case "post.save":
		return h.saveDraft(in)
	case "post.remove":
		return h.removeDraft(S(in["id"]))
	case "post.send":
		return h.sendDraft(ctx, in)
	case "post.handoff":
		return h.handoffDraft(in)
	default:
		return nil, E(404, "没有此发布操作")
	}
}

func (h *Housing) publishChannel(in M) (M, error) {
	provider := S(in["provider"])
	if !slices.Contains([]string{"wordpress", "mastodon", "webhook"}, provider) {
		return nil, E(400, "请选择支持授权发布的渠道")
	}
	label, err := Field(in["label"], "渠道名称", 60)
	if err != nil {
		return nil, err
	}
	endpoint, err := Endpoint(S(in["url"]))
	if err != nil {
		return nil, err
	}
	u, _ := url.Parse(endpoint)
	if port := u.Port(); port != "" {
		if p, e := strconv.Atoi(port); e != nil || p < 1 || p > 65535 {
			return nil, E(400, "请检查发布地址的端口")
		}
	}
	if provider == "mastodon" && u.Path != "/" {
		return nil, E(400, "请填写 Mastodon 站点根地址")
	}
	if provider != "webhook" {
		endpoint = strings.TrimRight(endpoint, "/")
	}
	username := ""
	if provider == "wordpress" {
		username, err = Field(in["username"], "WordPress 用户名", 100)
		if err != nil {
			return nil, err
		}
		if strings.Contains(username, ":") {
			return nil, E(400, "用户名不能包含冒号")
		}
	}
	if _, exists := in["remember"]; exists {
		if _, ok := in["remember"].(bool); !ok {
			return nil, E(400, "请选择是否在本机记住凭据")
		}
	}
	raw, hasKey := in["key"].(string)
	if in["key"] != nil && !hasKey {
		return nil, E(400, "请填写正确的发布凭据")
	}
	secret := strings.TrimSpace(raw)
	if provider == "wordpress" {
		secret = strings.ReplaceAll(secret, " ", "")
	}
	h.publishMu.Lock()
	defer h.publishMu.Unlock()
	id, now := S(in["id"]), Ms()
	created := now
	replaced := ""
	if id != "" {
		old := h.DB.Get(publishChannels, id)
		if old == nil {
			return nil, E(404, "未找到该授权渠道")
		}
		same := old["provider"] == provider && old["url"] == endpoint && S(old["username"]) == username
		if same {
			created = I64(old["created"])
			if secret == "" {
				secret, err = h.Secrets.Get(publishVault(id))
				if err != nil {
					return nil, err
				}
			}
		} else {
			// A stale preview with the old channel ID cannot submit to the
			// replacement site or application account.
			replaced, id = id, ID()
		}
	} else {
		if len(h.DB.All(publishChannels)) >= 40 {
			return nil, E(400, "已添加 40 个发布渠道，请先移除不用的渠道")
		}
		id = ID()
	}
	if secret == "" {
		return nil, E(400, "请填写该渠道的访问令牌或应用密码")
	}
	if err = CheckSecret(secret); err != nil {
		return nil, err
	}
	if len(secret) >= 8 && (strings.Contains(endpoint, secret) || strings.Contains(label, secret) || strings.Contains(username, secret)) {
		return nil, E(400, "请将凭据单独填写，避免出现在地址或渠道名称中")
	}
	if err = h.Secrets.Put(publishVault(id), secret, B(in["remember"])); err != nil {
		return nil, err
	}
	row := M{"id": id, "label": label, "provider": provider, "url": endpoint, "created": created, "updated": now, "generation": ID()}
	if username != "" {
		row["username"] = username
	}
	if replaced != "" {
		if err = h.Secrets.Put(publishVault(replaced), "", false); err != nil {
			return nil, err
		}
		h.DB.Del(publishChannels, replaced)
	}
	h.DB.Put(publishChannels, id, row)
	h.DB.Note("post", "已更新发布渠道")
	return h.publicChannel(row), nil
}

func (h *Housing) disconnectChannel(id string) (M, error) {
	h.publishMu.Lock()
	defer h.publishMu.Unlock()
	if h.DB.Get(publishChannels, id) == nil {
		return nil, E(404, "未找到该授权渠道")
	}
	if err := h.Secrets.Put(publishVault(id), "", false); err != nil {
		return nil, err
	}
	h.DB.Del(publishChannels, id)
	h.DB.Note("post", "已移除本机渠道及其凭据")
	return M{"id": id}, nil
}

func (h *Housing) draftMedia(value any) ([]M, error) {
	if value == nil {
		return []M{}, nil
	}
	switch value.(type) {
	case []any, []M:
	default:
		return nil, E(400, "请按列表提交已上传素材")
	}
	rows := Maps(value)
	if len(rows) != len(List(value)) || len(rows) > 9 {
		return nil, E(400, "请最多选择 9 件本机已上传的素材")
	}
	seen := map[string]bool{}
	media := make([]M, 0, len(rows))
	for _, row := range rows {
		raw := S(row["url"])
		id, local := strings.CutPrefix(raw, "local:")
		if !local || !publishLocalID.MatchString(id) || B(row["demo"]) || row["source"] == "demo" {
			return nil, E(400, "只能发布本人上传的本机图片或视频，请移除示例及外部链接")
		}
		if seen[id] {
			return nil, E(400, "请勿重复选择同一份素材")
		}
		seen[id] = true
		_, mime, err := h.Media(id)
		if err != nil {
			return nil, E(400, "所选素材不存在，请重新上传")
		}
		kind, _, _ := strings.Cut(mime, "/")
		if publishMIME[mime] == "" || S(row["kind"]) != kind {
			return nil, E(400, "素材类型与已上传文件不符")
		}
		entry := M{"kind": kind, "url": raw}
		if val := S(row["caption"]); val != "" {
			caption, e := Field(val, "素材说明", 1000)
			if e != nil {
				return nil, e
			}
			entry["caption"] = caption
		}
		media = append(media, entry)
	}
	return media, nil
}
func publishRevision(input any, current int) bool {
	switch input.(type) {
	case int, int64, float64, json.Number:
	default:
		return false
	}
	return current > 0 && Num(input) == float64(current)
}
func (h *Housing) saveDraft(in M) (M, error) {
	if B(in["demo"]) || S(in["source"]) == "demo" {
		return nil, E(400, "示例内容不能用于发布")
	}
	title, err := Field(in["title"], "标题", 120)
	if err != nil {
		return nil, err
	}
	text, ok := in["text"].(string)
	text = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"))
	if !ok || text == "" || !utf8.ValidString(text) || utf8.RuneCountInString(text) > 12000 ||
		strings.IndexFunc(text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) >= 0 {
		return nil, E(400, "正文应填写 1 至 12000 个有效字符")
	}
	media, err := h.draftMedia(in["media"])
	if err != nil {
		return nil, err
	}
	encoded, _ := json.Marshal([]any{title, text, media})
	digest := Hash(string(encoded))
	h.publishMu.Lock()
	defer h.publishMu.Unlock()
	id, now := S(in["id"]), Ms()
	created, revision := now, 1
	if id != "" {
		old := h.DB.Get(publishDrafts, id)
		if old == nil {
			return nil, E(404, "未找到草稿")
		}
		previous := Int(old["revision"])
		if rev, ok := in["revision"]; ok && !publishRevision(rev, previous) {
			return nil, E(409, "草稿已更新，请重新打开后编辑")
		}
		if old["contentHash"] == digest {
			return publicDraft(old), nil
		}
		revision, created = previous+1, I64(old["created"])
	} else {
		if len(h.DB.All(publishDrafts)) >= 200 {
			return nil, E(400, "已保存 200 篇草稿，请先清理不用的草稿")
		}
		id = ID()
	}
	row := M{"id": id, "title": title, "text": text, "media": media, "revision": revision, "created": created, "updated": now, "contentHash": digest}
	h.DB.Put(publishDrafts, id, row)
	return publicDraft(row), nil
}

func (h *Housing) removeDraft(id string) (M, error) {
	h.publishMu.Lock()
	defer h.publishMu.Unlock()
	if h.DB.Get(publishDrafts, id) == nil {
		return nil, E(404, "未找到草稿")
	}
	h.DB.Del(publishDrafts, id)
	return M{"id": id}, nil
}

func (h *Housing) handoffDraft(in M) (M, error) {
	platform := S(in["platform"])
	site, ok := publishManual[platform]
	if !ok {
		return nil, E(400, "请选择支持手工发布的平台")
	}
	h.publishMu.Lock()
	defer h.publishMu.Unlock()
	draft := h.DB.Get(publishDrafts, S(in["id"]))
	if draft == nil {
		return nil, E(404, "未找到草稿")
	}
	if revision, provided := in["revision"]; provided && !publishRevision(revision, Int(draft["revision"])) {
		return nil, E(409, "草稿已变更，请重新预览")
	}
	id := ID()
	row := M{"id": id, "platform": platform, "label": site.label, "url": site.url, "title": draft["title"], "draftId": draft["id"], "revision": draft["revision"], "created": Ms(), "status": "manual"}
	h.DB.Put(publishHandoffs, id, row)
	h.DB.Trim(publishHandoffs, 60)
	// Only return the copyable text to the local caller. Do not append the
	// contents to a third-party URL or mark a manual handoff as sent.
	row["text"] = S(draft["title"]) + "\n\n" + S(draft["text"])
	row["media"] = draft["media"]
	return row, nil
}
