package main

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func publishReceiptID(v any, numeric bool) string {
	switch v.(type) {
	case json.Number:
		id := S(v)
		if publishNumericID.MatchString(id) {
			return id
		}
	case string:
		id := S(v)
		if numeric && !publishNumericID.MatchString(id) {
			return ""
		}
		if !numeric && !publishCallbackID.MatchString(id) {
			return ""
		}
		return id
	}
	return ""
}
func publishUnconfirmed() publishOutcome {
	return publishError("unknown", "平台未确认发布结果，请到平台核对，未自动重发。")
}
func (j *publicationJob) mastodonMedia(ctx context.Context, file publicationFile) (string, publishOutcome) {
	fields := map[string]string{}
	if file.caption != "" {
		fields["description"] = file.caption
	}
	body, err := publishMultipart(fields, []publicationFile{file}, false)
	if err != nil {
		return "", publishError("failed", "未能打包素材，未发布。")
	}
	reply, code, issue := j.request(ctx, http.MethodPost, "/api/v2/media", body, false)
	if issue.status != "" {
		return "", issue
	}
	id := publishReceiptID(reply["id"], true)
	if id == "" || (code != 200 && code != 202) {
		return "", publishUnconfirmed()
	}
	if code == 200 && S(reply["url"]) != "" {
		return id, publishOutcome{}
	}
	// Uploading large files can return 202. Only poll this media ID, on
	// this server. Never follow a URL provided in an attachment response.
	for i := 0; i < 20; i++ {
		select {
		case <-ctx.Done():
			return "", publishError("unknown", "媒体处理未确认，请核对平台素材，未继续发帖。")
		case <-time.After(time.Second):
		}
		result, status, problem := j.request(ctx, http.MethodGet, "/api/v1/media/"+id, publishBody{}, false)
		if problem.status != "" {
			return "", problem
		}
		if status == 206 || status == 202 {
			continue
		}
		if status != 200 || publishReceiptID(result["id"], true) != id {
			return "", publishUnconfirmed()
		}
		if S(result["url"]) != "" {
			return id, publishOutcome{}
		}
	}
	return "", publishError("unknown", "平台仍在处理媒体，请核对素材，未继续发帖。")
}
func (j *publicationJob) mastodon(ctx context.Context, files []publicationFile) publishOutcome {
	values := url.Values{}
	values.Set("status", S(j.draft["title"])+"\n\n"+S(j.draft["text"]))
	for _, file := range files {
		id, issue := j.mastodonMedia(ctx, file)
		if issue.status != "" {
			return issue
		}
		values.Add("media_ids[]", id)
	}
	form := values.Encode()
	body := publishBody{"application/x-www-form-urlencoded", strings.NewReader(form), int64(len(form))}
	data, code, issue := j.request(ctx, http.MethodPost, "/api/v1/statuses", body, true)
	if issue.status != "" {
		return issue
	}
	if (code != 200 && code != 201) || data["error"] != nil || data["scheduled_at"] != nil {
		return publishUnconfirmed()
	}
	return j.receipt(publishReceiptID(data["id"], true), S(data["url"]))
}

func publishPlainText(text string) string {
	// WordPress can interpret shortcodes even when HTML is escaped.
	return strings.NewReplacer("[", "&#91;", "]", "&#93;", "\n", "<br>\n").Replace(html.EscapeString(text))
}
func (j *publicationJob) wordpress(ctx context.Context, files []publicationFile) publishOutcome {
	var content strings.Builder
	content.WriteString("<p>" + publishPlainText(S(j.draft["text"])) + "</p>")
	for _, file := range files {
		form := map[string]string{}
		if file.caption != "" {
			form["caption"] = publishPlainText(file.caption)
			if file.kind == "image" {
				form["alt_text"] = file.caption
			}
		}
		body, err := publishMultipart(form, []publicationFile{file}, false)
		if err != nil {
			return publishError("failed", "未能打包素材，未发布。")
		}
		data, status, issue := j.request(ctx, http.MethodPost, "/wp-json/wp/v2/media", body, false)
		if issue.status != "" {
			return issue
		}
		src := j.safeLink(S(data["source_url"]))
		if (status != 201 && status != 200) || publishReceiptID(data["id"], true) == "" || src == "" {
			return publishError("unknown", "未取得有效的媒体上传回执，请检查媒体库，未继续发布文章。")
		}
		content.WriteString("\n<figure>")
		if file.kind == "image" {
			fmt.Fprintf(&content, "<img src=\"%s\" alt=\"%s\">", html.EscapeString(src), publishPlainText(file.caption))
		} else {
			fmt.Fprintf(&content, "<video controls src=\"%s\"></video>", html.EscapeString(src))
		}
		if file.caption != "" {
			content.WriteString("<figcaption>" + publishPlainText(file.caption) + "</figcaption>")
		}
		content.WriteString("</figure>")
	}
	body := publishJSON(M{"title": publishPlainText(S(j.draft["title"])), "content": content.String(), "status": "publish"})
	data, code, issue := j.request(ctx, http.MethodPost, "/wp-json/wp/v2/posts", body, true)
	if issue.status != "" {
		return issue
	}
	if (code != 200 && code != 201) || data["error"] != nil {
		return publishUnconfirmed()
	}
	switch S(data["status"]) {
	case "publish":
		return j.receipt(publishReceiptID(data["id"], true), S(data["link"]))
	case "draft", "pending", "private", "future":
		return publishError("failed", "WordPress 已收到文章，但未确认公开发布。请先到站点后台检查草稿、审核或定时状态。")
	}
	return publishUnconfirmed()
}

func (j *publicationJob) webhook(ctx context.Context, files []publicationFile) publishOutcome {
	media := make([]M, 0, len(files))
	for i, file := range files {
		media = append(media, M{"kind": file.kind, "mime": file.mime, "field": fmt.Sprintf("media_%d", i+1), "caption": file.caption})
	}
	payload := M{"title": j.draft["title"], "text": j.draft["text"], "revision": j.draft["revision"], "idempotencyKey": j.row["id"], "media": media}
	var body publishBody
	if len(media) == 0 {
		body = publishJSON(payload)
	} else {
		encoded, _ := json.Marshal(payload)
		var err error
		body, err = publishMultipart(map[string]string{"payload": string(encoded)}, files, true)
		if err != nil {
			return publishError("failed", "未能打包素材，未发布。")
		}
	}
	data, code, issue := j.request(ctx, http.MethodPost, "", body, true)
	if issue.status != "" {
		return issue
	}
	status, validStatus := data["status"].(string)
	if _, exists := data["status"]; exists && !validStatus {
		return publishUnconfirmed()
	}
	if status == "denied" {
		return publishError("denied", "接口未授权本次发布。")
	}
	if data["ok"] == false || status == "failed" {
		return publishError("failed", "接口明确返回发布失败。")
	}
	if (code != 200 && code != 201) || !B(data["ok"]) || data["error"] != nil || (status != "" && status != "published" && status != "sent") {
		return publishUnconfirmed()
	}
	return j.receipt(publishReceiptID(data["id"], false), S(data["url"]))
}
