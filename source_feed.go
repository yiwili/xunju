package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"strings"
	"unicode/utf8"
)

const sourceMaxRows = 500

func sourceFirst(raw M, keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(S(raw[k])); v != "" {
			return v
		}
	}
	return ""
}

func sourceDecode(body []byte, mode string) ([]M, error) {
	formatErr := E(502, "请提供有效的 UTF-8 JSON、RSS 2.0 或 Atom 订阅")
	if mode == "search" {
		formatErr = E(502, "限域检索没有返回有效的 JSON 结果集")
	}
	if len(body) == 0 || !utf8.Valid(body) {
		return nil, formatErr
	}
	if mode == "feed" && body[0] == '<' {
		return sourceXML(body)
	}
	var payload any
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if dec.Decode(&payload) != nil || dec.Decode(new(any)) != io.EOF {
		return nil, formatErr
	}
	value := payload
	if mode == "search" {
		value = Obj(payload)["results"]
	} else if obj := Obj(payload); obj != nil {
		for _, key := range []string{"items", "listings", "data"} {
			if _, ok := obj[key].([]any); ok {
				value = obj[key]
				break
			}
		}
	}
	values, ok := value.([]any)
	if !ok {
		return nil, formatErr
	}
	if mode == "search" && len(values) > 20 {
		values = values[:20]
	}
	if len(values) > sourceMaxRows {
		return nil, E(502, "每次最多处理 500 条订阅数据，请缩小来源范围")
	}
	rows := Maps(values)
	if len(values) > 0 && len(rows) == 0 {
		return nil, formatErr
	}
	return rows, nil
}

type sourceXMLPart struct {
	URL    string `xml:"url,attr"`
	Href   string `xml:"href,attr"`
	Src    string `xml:"src,attr"`
	Rel    string `xml:"rel,attr"`
	Type   string `xml:"type,attr"`
	Medium string `xml:"medium,attr"`
	Value  string `xml:",chardata"`
	Inner  string `xml:",innerxml"`
}

func (p sourceXMLPart) text() string {
	if p.Type == "xhtml" || p.Type == "application/xhtml+xml" {
		return p.Inner
	}
	return p.Value
}

func (p sourceXMLPart) address() string {
	if p.URL != "" {
		return p.URL
	}
	if p.Href != "" {
		return p.Href
	}
	return p.Src
}

type sourceXMLEntry struct {
	Title       string          `xml:"title"`
	ID          string          `xml:"id"`
	GUID        string          `xml:"guid"`
	Links       []sourceXMLPart `xml:"link"`
	Published   string          `xml:"published"`
	PubDate     string          `xml:"pubDate"`
	Description sourceXMLPart   `xml:"description"`
	Summary     sourceXMLPart   `xml:"summary"`
	Encoded     sourceXMLPart   `xml:"encoded"`
	Content     []sourceXMLPart `xml:"content"`
	Enclosures  []sourceXMLPart `xml:"enclosure"`
	Thumbnails  []sourceXMLPart `xml:"thumbnail"`
	Groups      []struct {
		Content    []sourceXMLPart `xml:"content"`
		Thumbnails []sourceXMLPart `xml:"thumbnail"`
	} `xml:"group"`
	Categories []struct {
		Name string `xml:",chardata"`
		Term string `xml:"term,attr"`
	} `xml:"category"`
}

func (x sourceXMLEntry) row() M {
	row := M{"title": x.Title, "id": x.ID, "guid": x.GUID, "published": x.Published, "pubDate": x.PubDate,
		"description": x.Description.text(), "summary": x.Summary.text(), "content_html": x.Encoded.text()}
	for _, p := range x.Links {
		if p.Rel == "enclosure" {
			x.Enclosures = append(x.Enclosures, p)
			continue
		}
		if (p.Rel == "" || p.Rel == "alternate") && (p.Type == "" || p.Type == "text/html" || p.Type == "application/xhtml+xml") {
			link := p.Href
			if link == "" {
				link = strings.TrimSpace(p.Value)
			}
			if link != "" && row["url"] == nil {
				row["url"] = link
			}
		}
	}
	if row["url"] == nil && strings.HasPrefix(x.GUID, "https://") {
		row["url"] = x.GUID
	}
	for _, g := range x.Groups {
		x.Content = append(x.Content, g.Content...)
		x.Thumbnails = append(x.Thumbnails, g.Thumbnails...)
	}
	for _, p := range x.Content {
		if p.address() != "" {
			x.Enclosures = append(x.Enclosures, p)
			continue
		}
		if text := p.text(); text != "" {
			row["content_html"] = text
		}
	}
	var media []M
	for _, p := range x.Enclosures {
		media = append(media, M{"url": p.address(), "kind": p.Medium, "mime_type": p.Type})
	}
	for _, p := range x.Thumbnails {
		media = append(media, M{"url": p.address(), "kind": "image"})
	}
	var tags []string
	for _, c := range x.Categories {
		if c.Term != "" {
			tags = append(tags, c.Term)
		} else {
			tags = append(tags, c.Name)
		}
	}
	row["media"] = media
	row["tags"] = tags
	return row
}

func sourceXML(body []byte) ([]M, error) {
	dec := xml.NewDecoder(bytes.NewReader(body))
	formatErr := E(502, "订阅格式无效，仅支持 UTF-8 RSS 2.0 或 Atom")
	var root string
	var stack []string
	rows := []M{}
	for {
		t, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, formatErr
		}
		switch e := t.(type) {
		case xml.Directive:
			return nil, formatErr
		case xml.StartElement:
			if len(stack) == 0 {
				if root != "" || (e.Name.Local != "rss" && e.Name.Local != "feed") {
					return nil, formatErr
				}
				root = e.Name.Local
			}
			rss := root == "rss" && len(stack) == 2 && stack[1] == "channel" && e.Name.Local == "item"
			atom := root == "feed" && len(stack) == 1 && e.Name.Local == "entry"
			if rss || atom {
				if len(rows) >= sourceMaxRows {
					return nil, E(502, "每次最多处理 500 条订阅数据，请缩小来源范围")
				}
				var entry sourceXMLEntry
				if dec.DecodeElement(&entry, &e) != nil {
					return nil, formatErr
				}
				rows = append(rows, entry.row())
			} else {
				if len(stack) > 50 {
					return nil, formatErr
				}
				stack = append(stack, e.Name.Local)
			}
		case xml.EndElement:
			if len(stack) == 0 {
				return nil, formatErr
			}
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) == 0 && len(bytes.TrimSpace(e)) > 0 {
				return nil, formatErr
			}
		}
	}
	if len(stack) != 0 || root == "" {
		return nil, formatErr
	}
	return rows, nil
}
