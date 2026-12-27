package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const maxMedia = 80 << 20

var acceptedMedia = map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true, "image/gif": true, "video/mp4": true, "video/webm": true}

func (h *Housing) Upload(r io.Reader) (M, error) {
	if h.Dir == "" || h.Dir == ":memory:" {
		return nil, E(400, "上传本机媒体需要使用磁盘目录")
	}
	sample := make([]byte, 512)
	n, err := io.ReadFull(r, sample)
	if err != nil && err != io.ErrUnexpectedEOF {
		return nil, E(400, "文件为空或不完整")
	}
	sample = sample[:n]
	mime := http.DetectContentType(sample)
	if !acceptedMedia[mime] {
		return nil, E(415, "请选择 JPG、PNG、GIF、WebP、MP4 或 WebM 文件")
	}
	dir := filepath.Join(h.Dir, "media")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, E(500, "无法创建媒体目录")
	}
	f, err := os.CreateTemp(dir, ".incoming-")
	if err != nil {
		return nil, E(500, "无法接收媒体")
	}
	name := f.Name()
	defer os.Remove(name)
	defer f.Close()
	digest := sha256.New()
	size, err := io.Copy(io.MultiWriter(f, digest), io.LimitReader(io.MultiReader(bytes.NewReader(sample), r), maxMedia+1))
	if err != nil {
		return nil, E(400, "媒体传输中断")
	}
	if size > maxMedia {
		return nil, E(413, "单个文件最大 80 MiB")
	}
	if err = f.Close(); err != nil {
		return nil, E(500, "写入媒体失败")
	}
	id := hex.EncodeToString(digest.Sum(nil))[:32]
	h.mediaMu.Lock()
	defer h.mediaMu.Unlock()
	target := filepath.Join(dir, id)
	if _, err := os.Lstat(target); os.IsNotExist(err) {
		if err = os.Rename(name, target); err != nil {
			return nil, E(500, "保存媒体失败")
		}
	} else if err != nil {
		return nil, E(500, "媒体目录不可访问")
	}
	item := M{"id": id, "url": "local:" + id, "kind": strings.Split(mime, "/")[0], "mime": mime, "size": size}
	h.DB.Put("media", id, item)
	if _, _, err = h.Media(id); err != nil {
		return nil, err
	}
	return item, nil
}
func (h *Housing) Media(id string) (string, string, error) {
	missing := E(404, "媒体文件不存在或不可用")
	if !localMediaID.MatchString(id) {
		return "", "", missing
	}
	info := h.DB.Get("media", id)
	mime := S(info["mime"])
	if info["id"] != id || !acceptedMedia[mime] {
		return "", "", missing
	}
	file := filepath.Join(h.Dir, "media", id)
	st, err := os.Lstat(file)
	if err != nil || !st.Mode().IsRegular() || st.Size() != I64(info["size"]) || st.Size() > maxMedia {
		return "", "", missing
	}
	return file, mime, nil
}
