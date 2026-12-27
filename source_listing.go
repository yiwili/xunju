package main

import (
	"net"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/text/unicode/norm"
)

var sourcePrivateParam = regexp.MustCompile(`(?i)(?:^|[_-])(?:auth|authorization|accesskey|ticket|token|session|cookie|jwt|oauth|secret|sig|signature|securitytoken|auth_key|x-amz|x-oss|x-goog|x-cos|ossaccesskeyid|key-pair-id|policy|expires)(?:$|[_-])`)
var sourceNumericHost = regexp.MustCompile(`(?i)(?:^|\.)(?:[0-9]+|0x[0-9a-f]+)$`)

func sourceLink(raw string, media bool) string {
	s := publicLink(raw, media)
	if s == "" || secretWords.MatchString(s) {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if !strings.Contains(host, ".") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".internal") {
		return ""
	}
	if ip := net.ParseIP(host); ip != nil && (!ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback()) || ip == nil && sourceNumericHost.MatchString(host) {
		return ""
	}
	if secretWords.MatchString(u.Path) || sourceKeyInText.MatchString(u.Path) {
		return ""
	}
	query := u.Query()
	for k, values := range query {
		val := strings.Join(values, " ")
		if sourcePrivateParam.MatchString(k) || secretWords.MatchString(val) || sourceKeyInText.MatchString(val) {
			if media {
				return ""
			}
			query.Del(k)
		}
	}
	u.RawQuery = query.Encode()
	return u.String()
}

type sourceMedia struct {
	base  *url.URL
	seen  map[string]bool
	items []M
}

func (m *sourceMedia) add(kind, raw, caption string) {
	if len(m.items) >= 24 || raw == "" || len(raw) > 2048 {
		return
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return
	}
	if !u.IsAbs() && m.base != nil {
		u = m.base.ResolveReference(u)
	}
	link := sourceLink(u.String(), true)
	if link == "" || m.seen[link] {
		return
	}
	kind = strings.ToLower(strings.SplitN(kind, "/", 2)[0])
	if kind == "" {
		switch strings.ToLower(path.Ext(u.Path)) {
		case ".jpg", ".jpeg", ".png", ".webp", ".avif", ".gif":
			kind = "image"
		case ".mp4", ".webm", ".mov", ".m4v":
			kind = "video"
		}
	}
	if kind != "image" && kind != "video" {
		return
	}
	m.seen[link] = true
	m.items = append(m.items, M{"kind": kind, "url": link, "caption": sourceRedact(caption, 70)})
}

func (m *sourceMedia) fields(row M) {
	for _, k := range []string{"image", "video", "media", "attachments", "images", "videos"} {
		v := List(row[k])
		if len(v) == 0 && row[k] != nil {
			v = []any{row[k]}
		}
		for _, one := range v {
			kind := strings.TrimSuffix(k, "s")
			if kind != "image" && kind != "video" {
				kind = ""
			}
			if p := Obj(one); p != nil {
				if t := sourceFirst(p, "kind", "mime_type", "type"); t != "" {
					kind = t
				}
				m.add(kind, sourceFirst(p, "url", "src"), sourceFirst(p, "caption", "title", "alt"))
			} else {
				m.add(kind, S(one), "")
			}
			if len(m.items) >= 24 {
				return
			}
		}
	}
}

// Parse HTML as inert tokens; never load the page or dereference any embedded
// address. Only media inside the current item's markup is considered.
func sourceText(raw string, media *sourceMedia, n int) string {
	if !strings.ContainsAny(raw, "<&") {
		return sourceRedact(raw, n)
	}
	tokenizer := html.NewTokenizer(strings.NewReader(raw))
	var out strings.Builder
	var hidden string
	video := false
	for {
		typ := tokenizer.Next()
		if typ == html.ErrorToken {
			break
		}
		if typ == html.TextToken {
			if hidden == "" && out.Len() < n*8 {
				out.Write(tokenizer.Text())
				out.WriteByte(' ')
			}
			continue
		}
		if typ != html.StartTagToken && typ != html.SelfClosingTagToken && typ != html.EndTagToken {
			continue
		}
		t := tokenizer.Token()
		if hidden != "" {
			if typ == html.EndTagToken && t.Data == hidden {
				hidden = ""
			}
			continue
		}
		if typ == html.EndTagToken {
			if t.Data == "video" {
				video = false
			}
			continue
		}
		switch t.Data {
		case "script", "style", "template", "form", "noscript", "iframe", "svg", "object", "textarea":
			if typ != html.SelfClosingTagToken {
				hidden = t.Data
			}
			continue
		case "video":
			video = typ != html.SelfClosingTagToken
		}
		if media == nil || !(t.Data == "img" || t.Data == "video" || t.Data == "source" && video) {
			continue
		}
		var src, alt string
		small := false
		for _, attr := range t.Attr {
			switch attr.Key {
			case "src":
				src = attr.Val
			case "alt":
				alt = attr.Val
			case "width", "height":
				if x, err := strconv.Atoi(attr.Val); err == nil && x < 40 {
					small = true
				}
			}
		}
		if small {
			continue
		}
		if t.Data == "img" {
			media.add("image", src, alt)
		} else {
			media.add("video", src, alt)
		}
	}
	return sourceRedact(out.String(), n)
}

func sourcePublished(s string) int64 {
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		if n > 0 && n < 10000000000 {
			n *= 1000
		}
		if n > 0 && n <= Ms()+300000 {
			return n
		}
		return 0
	}
	for _, layout := range []string{time.RFC3339, time.RFC1123Z, time.RFC1123, time.RFC822Z, time.RFC822, time.DateTime, time.DateOnly, "2006-01-02 15:04"} {
		if d, err := time.ParseInLocation(layout, s, chinaClock); err == nil && d.UnixMilli() > 0 && d.UnixMilli() <= Ms()+300000 {
			return d.UnixMilli()
		}
	}
	return 0
}

var sourceMonthly = regexp.MustCompile(`(?:^|[^\d.\-~至到])(?:[¥￥]\s*)?(\d{1,3}(?:,\d{3})+|\d{2,7})(?:\.0{1,2})?\s*元?\s*(?:[/／]\s*(?:个)?月|每月|一个月)`)
var sourceRentLabel = regexp.MustCompile(`(?:月租(?:金)?|每月租金|租金每月)\s*(?:为|是|[:：])?\s*[¥￥]?\s*(\d{1,3}(?:,\d{3})+|\d{2,7})(?:\s*元)?(?:$|[^\d/到至~\-])`)
var sourceOtherCharge = regexp.MustCompile(`(?:押金|定金|物业费|管理费|停车费|服务费|中介费|水电费|网费)\s*[:：]?\s*[¥￥]?\s*[\d,]+(?:\.\d+)?\s*元?\s*(?:/\s*月|每月|一个月)?`)
var sourceRentRange = regexp.MustCompile(`\d{2,7}\s*(?:元)?\s*[-—~至到]\s*[¥￥]?\s*\d{2,7}\s*元?\s*(?:/\s*月|每月|一个月)`)
var sourceArea = regexp.MustCompile(`(?i)(?:^|[^\d.\-~至到])(\d{1,5}(?:\.\d{1,2})?)\s*(?:㎡|平方米|平米|m²|m2|平(?:$|[，。/ ；]))`)
var sourceRooms = regexp.MustCompile(`(?:^|[^\d])((\d{1,2}|[一二两三四五六七八九十])\s*(?:室|居室?|房)(?:\s*[\d一二两三四五六七八九十]+\s*厅)?(?:\s*[\d一二两三四五六七八九十]+\s*卫)?)`)
var sourceDigit = strings.NewReplacer("一", "1", "二", "2", "两", "2", "三", "3", "四", "4", "五", "5", "六", "6", "七", "7", "八", "8", "九", "9", "十", "10")

func sourceUniqueNumber(text string, limit float64, patterns ...*regexp.Regexp) float64 {
	var one float64
	for _, pattern := range patterns {
		for _, m := range pattern.FindAllStringSubmatch(text, -1) {
			n := Num(strings.ReplaceAll(m[1], ",", ""))
			if n <= 0 || n > limit || one > 0 && one != n {
				return 0
			}
			one = n
		}
	}
	return one
}

func sourceInfer(row M, body string) {
	text := norm.NFKC.String(body)
	if Num(row["rent"]) == 0 && !sourceRentRange.MatchString(text) {
		basis := sourceOtherCharge.ReplaceAllString(text, " ")
		if n := sourceUniqueNumber(basis, 1000000, sourceMonthly, sourceRentLabel); n > 0 {
			row["rent"] = n
		}
	}
	if Num(row["area"]) == 0 {
		if n := sourceUniqueNumber(text, 10000, sourceArea); n > 0 {
			row["area"] = n
		}
	}
	if m := sourceRooms.FindStringSubmatch(text); m != nil {
		rooms := Int(sourceDigit.Replace(m[2]))
		if rooms > 0 && rooms <= 80 && (Int(row["rooms"]) == 0 || Int(row["rooms"]) == rooms) {
			row["rooms"] = rooms
			if S(row["layout"]) == "" {
				row["layout"] = Clean(m[1], 30)
			}
		}
	}
	if S(row["kind"]) == "不限" {
		for _, k := range []string{"转租", "整租", "合租"} {
			if strings.Contains(text, k) && !strings.Contains(text, "不"+k) && !strings.Contains(text, "非"+k) {
				row["kind"] = k
				break
			}
		}
	}
}

// Allowlist source fields. Never accept IDs assigned by our DB, private
// notes, follow-up state, local file handles or a caller-selected source.
func sourceListing(raw M, source, link string, summary bool) M {
	identifier := sourceFirst(raw, "sourceId", "id", "guid")
	if link == "" && (summary || identifier == "" || sourceFirst(raw, "url", "link", "external_url") != "") {
		return nil
	}
	if identifier == "" || summary || len(identifier) > 180 || strings.ContainsAny(identifier, "/?#@\\") || sourceRedact(identifier, 180) != identifier {
		if link != "" {
			identifier = Hash(link)
		} else {
			identifier = Hash(identifier)
		}
	}
	title := sourceText(sourceFirst(raw, "title", "name"), nil, 140)
	media := sourceMedia{seen: map[string]bool{}, items: []M{}}
	if link != "" {
		media.base, _ = url.Parse(link)
	}
	row := M{"source": source, "sourceId": identifier, "url": link, "kind": "不限", "tags": []string{}}
	var description string
	if summary {
		// Tavily's images belong to the query, not to individual results.
		description = sourceText(S(raw["content"]), nil, 4000)
	} else {
		media.fields(raw)
		description = sourceText(sourceFirst(raw, "content_html", "description", "content_text", "content", "summary"), &media, 4000)
		for k, n := range map[string]int{"city": 40, "district": 52, "address": 160, "layout": 30} {
			if value := sourceText(S(raw[k]), nil, n); value != "" {
				row[k] = value
			}
		}
		if housingKinds[S(raw["kind"])] {
			row["kind"] = S(raw["kind"])
		}
		for k, cap := range map[string]float64{"rent": 1000000, "area": 10000, "rooms": 80} {
			if v, err := typedNumber(raw[k], cap, k == "rooms"); err == nil && v > 0 {
				if k == "rooms" {
					row[k] = int(v)
				} else {
					row[k] = v
				}
			}
		}
		if p := Obj(raw["point"]); p != nil {
			if point, err := normalPoint(p); err == nil {
				point["name"] = sourceRedact(point["name"], 80)
				point["city"] = sourceRedact(point["city"], 40)
				row["point"] = point
			}
		}
		var tags []string
		for _, tag := range sanitizeTags(raw["tags"]) {
			tags = append(tags, sourceRedact(tag, 22))
		}
		if len(tags) != 0 {
			row["tags"] = tags
		}
	}
	if title == "" && !summary {
		title = Clean(description, 70)
	}
	if title == "" {
		return nil
	}
	row["title"], row["description"], row["media"] = title, description, media.items
	if when := sourcePublished(sourceFirst(raw, "published", "published_date", "date_published", "pubDate")); when > 0 {
		row["published"] = when
	}
	sourceInfer(row, strings.Join([]string{S(row["layout"]), title, description}, " "))
	return row
}

func (f sourceQuery) matches(row M, summary bool) bool {
	rent := Num(row["rent"])
	if (f.low > 0 || f.high > 0) && rent <= 0 || rent < f.low || f.high > 0 && rent > f.high ||
		f.rooms > 0 && Int(row["rooms"]) != f.rooms || f.minArea > Num(row["area"]) ||
		f.maxArea > 0 && (Num(row["area"]) <= 0 || Num(row["area"]) > f.maxArea) || f.kind != "" && f.kind != S(row["kind"]) {
		return false
	}
	text := keyText(strings.Join([]string{S(row["title"]), S(row["description"]), S(row["city"]), S(row["district"]), S(row["address"]), S(row["layout"]), S(row["kind"]), strings.Join(Texts(row["tags"]), " ")}, " "))
	if f.city != "" {
		city := strings.TrimSuffix(S(row["city"]), "市")
		if city != "" && keyText(city) != keyText(f.city) {
			return false
		}
		if city == "" {
			u, _ := url.Parse(S(row["url"]))
			fromHost := summary && sourceCity[f.city] != "" && strings.HasPrefix(u.Hostname(), sourceCity[f.city]+".")
			if !strings.Contains(text, keyText(f.city)) && !fromHost {
				return false
			}
			row["city"] = f.city
		}
	}
	if f.district != "" {
		if !strings.Contains(text, keyText(f.district)) {
			return false
		}
		if S(row["district"]) == "" && strings.HasSuffix(f.district, "区") {
			row["district"] = f.district
		}
	}
	if !summary {
		for _, word := range strings.Fields(keyText(f.q)) {
			if !strings.Contains(text, word) {
				return false
			}
		}
	}
	return true
}
