package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"regexp"
	"strings"
)

var publishMIME = map[string]string{
	"image/png": "png", "image/jpeg": "jpg", "image/gif": "gif", "image/webp": "webp", "video/mp4": "mp4", "video/webm": "webm",
}
var publishNumericID = regexp.MustCompile("^[1-9][0-9]{0,39}$")
var publishCallbackID = regexp.MustCompile("^[A-Za-z0-9_-][A-Za-z0-9_.:-]{0,119}$")

type publicationFile struct {
	f                         *os.File
	size                      int64
	mime, name, kind, caption string
}

func closePublicationFiles(files []publicationFile) {
	for _, file := range files {
		_ = file.f.Close()
	}
}
func (j *publicationJob) openMedia(ctx context.Context) ([]publicationFile, error) {
	files := []publicationFile{}
	invalid := func() ([]publicationFile, error) {
		closePublicationFiles(files)
		return nil, E(400, "预览中的素材已变更、丢失或不可用，请重新上传后保存草稿。")
	}
	media := Maps(j.draft["media"])
	if len(media) > 9 || len(media) != len(List(j.draft["media"])) {
		return invalid()
	}
	for i, item := range media {
		id, ok := strings.CutPrefix(S(item["url"]), "local:")
		if !ok || !publishLocalID.MatchString(id) || B(item["demo"]) || ctx.Err() != nil {
			return invalid()
		}
		path, mime, err := j.h.Media(id)
		ext := publishMIME[mime]
		if err != nil || ext == "" || !strings.HasPrefix(mime, S(item["kind"])+"/") {
			return invalid()
		}
		file, err := os.Open(path)
		if err != nil {
			return invalid()
		}
		files = append(files, publicationFile{f: file, name: fmt.Sprintf("media-%d.%s", i+1, ext), mime: mime, kind: S(item["kind"]), caption: S(item["caption"])})
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxMedia {
			return invalid()
		}
		current, err := os.Lstat(path)
		if err != nil || !os.SameFile(info, current) {
			return invalid()
		}
		// Upload IDs are the first 32 hex digits of the original SHA-256.
		// File size and path alone cannot prove that this was the preview.
		hash := sha256.New()
		n, err := io.Copy(hash, io.LimitReader(file, maxMedia+1))
		if err != nil || n != info.Size() || !Equal(hex.EncodeToString(hash.Sum(nil))[:32], id) {
			return invalid()
		}
		files[i].size = n
	}
	return files, nil
}

type publishBody struct {
	mime   string
	reader io.Reader
	size   int64
}

func publishJSON(v M) publishBody {
	data, _ := json.Marshal(v)
	return publishBody{"application/json", bytes.NewReader(data), int64(len(data))}
}

// Build small multipart headers in memory, but stream the actual bytes from
// the already-verified file handles. File names never expose local paths.
func publishMultipart(fields map[string]string, files []publicationFile, numbered bool) (publishBody, error) {
	var headers bytes.Buffer
	writer := multipart.NewWriter(&headers)
	for name, value := range fields {
		if err := writer.WriteField(name, value); err != nil {
			return publishBody{}, err
		}
	}
	var readers []io.Reader
	var size int64
	flush := func() {
		data := bytes.Clone(headers.Bytes())
		readers = append(readers, bytes.NewReader(data))
		size += int64(len(data))
		headers.Reset()
	}
	for i, file := range files {
		name := "file"
		if numbered {
			name = fmt.Sprintf("media_%d", i+1)
		}
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", fmt.Sprintf("form-data; name=\"%s\"; filename=\"%s\"", name, file.name))
		h.Set("Content-Type", file.mime)
		if _, err := writer.CreatePart(h); err != nil {
			return publishBody{}, err
		}
		flush()
		readers = append(readers, io.NewSectionReader(file.f, 0, file.size))
		size += file.size
	}
	if err := writer.Close(); err != nil {
		return publishBody{}, err
	}
	flush()
	return publishBody{writer.FormDataContentType(), io.MultiReader(readers...), size}, nil
}

func (j *publicationJob) request(ctx context.Context, method, suffix string, body publishBody, final bool) (M, int, publishOutcome) {
	fail := func(status, message string) (M, int, publishOutcome) { return nil, 0, publishError(status, message) }
	if ctx.Err() != nil {
		return fail("failed", "本次发布已取消，未继续提交。")
	}
	if !j.active() {
		return fail("denied", "渠道授权或草稿已改变，已停止提交。")
	}
	base := S(j.channel["url"])
	if _, err := Endpoint(base); err != nil {
		return fail("denied", "渠道地址无效，未发送凭据。")
	}
	req, err := http.NewRequestWithContext(ctx, method, base+suffix, body.reader)
	if err != nil {
		return fail("failed", "无法创建发布请求，请检查渠道。")
	}
	req.Header.Set("Accept", "application/json")
	if method == http.MethodPost {
		req.ContentLength = body.size
		req.Header.Set("Content-Type", body.mime)
		if final {
			req.Header.Set("Idempotency-Key", S(j.row["id"]))
		}
		// Disable net/http's automatic replays on a stale pooled connection,
		// including requests carrying an idempotency header.
		req.GetBody = nil
		req.Close = true
	}
	if j.channel["provider"] == "wordpress" {
		req.SetBasicAuth(S(j.channel["username"]), j.secret)
	} else {
		req.Header.Set("Authorization", "Bearer "+j.secret)
	}
	client := *j.h.Client
	client.Jar = nil
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := client.Do(req)
	if err != nil {
		return fail("unknown", "连接中断或等待超时，请先到目标平台核对，未自动重发。")
	}
	defer res.Body.Close()
	code := res.StatusCode
	switch {
	case code == 401 || code == 403:
		return fail("denied", "目标平台拒绝授权，请核对凭据和发布权限。")
	case code >= 300 && code < 400:
		return fail("failed", "目标地址要求跳转，已停止。请填写最终发布地址。")
	case code == 408 || code == 409 || code >= 500:
		return fail("unknown", fmt.Sprintf("平台返回 HTTP %d，请先到平台核对发布记录，未自动重发。", code))
	case code == 429:
		return fail("failed", "目标平台限制了请求频率，本次未重试。")
	case code < 200 || code >= 300:
		return fail("failed", fmt.Sprintf("平台拒绝本次请求（HTTP %d），请检查内容及渠道要求。", code))
	}
	if code == 206 && method == http.MethodGet {
		return nil, code, publishOutcome{}
	}
	const limit = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(raw) > limit {
		return fail("unknown", "未能读取完整平台回执，请到平台核对。")
	}
	var data M
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(&data) != nil || data == nil || dec.Decode(new(any)) != io.EOF {
		return fail("unknown", "平台未返回可核验的回执，请到平台核对。")
	}
	return data, code, publishOutcome{}
}

func (j *publicationJob) safeLink(raw string) string {
	if raw == "" || len(raw) > 1500 || strings.ContainsAny(raw, "?#\\") || strings.Contains(raw, j.secret) || secretWords.MatchString(raw) {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Opaque != "" {
		return ""
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !isLoopbackHost(u.Hostname())) {
		return ""
	}
	if strings.Contains(u.Path, j.secret) {
		return ""
	}
	return u.String()
}
func (j *publicationJob) receipt(id, link string) publishOutcome {
	if !publishCallbackID.MatchString(id) || strings.Contains(id, j.secret) || secretWords.MatchString(id) {
		return publishError("unknown", "平台未提供有效发布编号，请到平台核对。")
	}
	return publishOutcome{status: "sent", message: "已取得平台发布回执。", remoteID: id, link: j.safeLink(link)}
}
