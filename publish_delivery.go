package main

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// Bound open files and network submissions across simultaneous requests,
// including requests from multiple console tabs.
var publishSlots = make(chan struct{}, 3)

type publicationJob struct {
	h                   *Housing
	draft, channel, row M
	secret              string
	index               int
}
type publishOutcome struct {
	status, message, remoteID, link string
}

func publishError(status, message string) publishOutcome {
	return publishOutcome{status: status, message: message}
}

// Called at startup only. A previous process may have died after the remote
// service accepted the content but before its receipt was saved.
func (h *Housing) recoverPublications() {
	h.publishMu.Lock()
	defer h.publishMu.Unlock()
	unfinished := h.DB.rows("SELECT body FROM objects WHERE bucket=? AND json_extract(body,'$.status')='sending'", publishDeliveries)
	for _, row := range unfinished {
		row["status"], row["message"], row["updated"] = "unknown", "上次发送被中断，请到目标平台核对，未自动重发。", Ms()
		h.DB.Put(publishDeliveries, S(row["id"]), row)
	}
}

func publishID(draft M, channelID string) string {
	return Hash(fmt.Sprintf("%s/%d/%s", S(draft["id"]), Int(draft["revision"]), channelID))
}
func (h *Housing) reservePublications(in M) ([]M, []publicationJob, error) {
	if !B(in["confirmed"]) {
		return nil, nil, E(400, "请预览并确认将向所选渠道实际发布")
	}
	ids := Texts(in["channelIds"])
	if len(ids) < 1 || len(ids) > 8 || len(ids) != len(List(in["channelIds"])) {
		return nil, nil, E(400, "请明确选择 1 至 8 个发布渠道")
	}
	h.publishMu.Lock()
	defer h.publishMu.Unlock()
	if h.Ctx.Err() != nil {
		return nil, nil, E(409, "服务正在关闭，未发布")
	}
	draft := h.DB.Get(publishDrafts, S(in["id"]))
	if draft == nil {
		return nil, nil, E(404, "未找到待发布草稿")
	}
	if !publishRevision(in["revision"], Int(draft["revision"])) {
		return nil, nil, E(409, "草稿已变更，请重新预览并确认当前版本")
	}
	if B(draft["demo"]) {
		return nil, nil, E(400, "示例内容不能用于发布")
	}
	results := make([]M, len(ids))
	jobs := make([]publicationJob, 0, len(ids))
	seen := map[string]bool{}
	destinations := map[string]bool{}
	for i, id := range ids {
		if id == "" || seen[id] {
			return nil, nil, E(400, "渠道选择包含无效或重复的目标")
		}
		seen[id] = true
		key := publishID(draft, id)
		if old := h.DB.Get(publishDeliveries, key); old != nil {
			results[i] = old
			continue
		}
		ch := h.DB.Get(publishChannels, id)
		if ch == nil {
			return nil, nil, E(409, "所选渠道已经移除或变更，请重新选择")
		}
		secret, err := h.Secrets.Get(publishVault(id))
		now := Ms()
		row := M{"id": key, "draftId": draft["id"], "revision": draft["revision"], "title": draft["title"], "channelId": id,
			"label": ch["label"], "provider": ch["provider"], "created": now, "updated": now, "status": "sending", "message": "等待平台确认"}
		if err != nil || secret == "" {
			row["status"], row["message"] = "denied", "本机没有可用的渠道凭据，未提交。请重新授权。"
		} else {
			// Catch a duplicated channel pointing to the same account
			// within a single confirmation. The key is never persisted.
			destination := Hash(S(ch["provider"]) + "\x00" + S(ch["url"]) + "\x00" + S(ch["username"]) + "\x00" + secret)
			if destinations[destination] {
				return nil, nil, E(400, "所选渠道包含重复账号和地址，请只保留一项")
			}
			destinations[destination] = true
		}
		jobs = append(jobs, publicationJob{h: h, draft: draft, channel: ch, row: row, secret: secret, index: i})
		results[i] = row
	}
	// Commit all reservations before any endpoint can receive bytes. Never
	// expire these deduplication records when trimming the visible history.
	err := h.DB.Atomic(func(tx *Store) error {
		for i := range jobs {
			job := &jobs[i]
			id := S(job.row["id"])
			if prior := tx.Get(publishDeliveries, id); prior != nil {
				results[job.index] = prior
				job.row = nil
			} else {
				tx.Put(publishDeliveries, id, job.row)
			}
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	h.wg.Add(1)
	return results, jobs, nil
}

func (h *Housing) sendDraft(ctx context.Context, in M) (M, error) {
	results, jobs, err := h.reservePublications(in)
	if err != nil {
		return nil, err
	}
	defer h.wg.Done()
	ctx, cancel := context.WithTimeout(ctx, 55*time.Second)
	stop := context.AfterFunc(h.Ctx, cancel)
	defer stop()
	defer cancel()
	var wg sync.WaitGroup
	for _, job := range jobs {
		if job.row["status"] != "sending" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[job.index] = job.execute(ctx)
		}()
	}
	wg.Wait()
	return M{"deliveries": results}, nil
}

// The last authorization check is repeated after uploads and before posting.
// No publication lock is held across HTTP, file reads or polling delays.
func (j *publicationJob) active() bool {
	j.h.publishMu.Lock()
	defer j.h.publishMu.Unlock()
	channel := j.h.DB.Get(publishChannels, S(j.channel["id"]))
	draft := j.h.DB.Get(publishDrafts, S(j.draft["id"]))
	return channel != nil && draft != nil && S(channel["generation"]) == S(j.channel["generation"]) &&
		Int(draft["revision"]) == Int(j.draft["revision"]) && S(draft["contentHash"]) == S(j.draft["contentHash"])
}
func (j *publicationJob) execute(ctx context.Context) (row M) {
	row = Clone(j.row)
	defer func() {
		// Never report a delivery as successful without a durable receipt.
		// If local storage failed, recovery will also see the reservation.
		if recover() != nil {
			row = Clone(j.row)
			row["status"], row["message"], row["updated"] = "unknown", "未能保存或确认发布回执，请先核对目标平台，未自动重发。", Ms()
		}
	}()
	outcome := j.submit(ctx)
	row["status"], row["message"], row["updated"] = outcome.status, outcome.message, Ms()
	if outcome.remoteID != "" {
		row["remoteId"] = outcome.remoteID
	}
	if outcome.link != "" {
		row["url"] = outcome.link
	}
	j.h.publishMu.Lock()
	defer j.h.publishMu.Unlock()
	j.h.DB.Put(publishDeliveries, S(row["id"]), row)
	return row
}
func (j *publicationJob) submit(ctx context.Context) (result publishOutcome) {
	defer func() {
		if recover() != nil {
			result = publishUnconfirmed()
		}
	}()
	select {
	case publishSlots <- struct{}{}:
		defer func() { <-publishSlots }()
	case <-ctx.Done():
		return publishError("failed", "等待发布时已取消，未提交。")
	}
	if !j.active() {
		return publishError("denied", "渠道授权或草稿已改变，未提交。")
	}
	files, err := j.openMedia(ctx)
	if err != nil {
		return publishError("failed", Message(err))
	}
	defer closePublicationFiles(files)
	switch j.channel["provider"] {
	case "mastodon":
		return j.mastodon(ctx, files)
	case "wordpress":
		return j.wordpress(ctx, files)
	case "webhook":
		return j.webhook(ctx, files)
	}
	return publishError("failed", "无法识别此发布渠道，未提交。")
}
