package main

import (
	"embed"
	"io/fs"
	"net/http"
	"os"
	"regexp"
	"strings"
)

//go:embed web
var ui embed.FS
var staticRoute = regexp.MustCompile(`^/(?:index\.html|[a-z0-9_-]+\.(?:js|css|svg|woff2)|photos/[0-9]+\.jpg)?$`)

func (h *Housing) Handler(host string) http.Handler {
	www, _ := fs.Sub(ui, "web")
	assets := http.FileServer(http.FS(www))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recover() != nil {
				outputJSON(w, 500, M{"error": "本机服务异常，请检查数据目录和磁盘空间"})
			}
		}()
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' blob: data: https:; media-src 'self' blob: https:; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		w.Header().Set("X-Frame-Options", "DENY")
		reject := func(err error) { outputJSON(w, Status(err), M{"error": Message(err)}) }
		path := r.URL.Path
		if err := authorizeRequest(w, r, host, path == "/api/clip"); err != nil {
			reject(err)
			return
		}
		if r.Method == "OPTIONS" && path == "/api/clip" {
			w.WriteHeader(204)
			return
		}
		if r.Method == "GET" && path == "/health" {
			outputJSON(w, 200, M{"ok": true, "service": "xunju", "version": Version})
			return
		}
		if (r.Method == "GET" || r.Method == "HEAD") && staticRoute.MatchString(path) {
			if path != "/" {
				w.Header().Set("Cache-Control", "private, no-cache")
			}
			assets.ServeHTTP(w, r)
			return
		}
		if r.Method != "GET" && r.Method != "POST" {
			reject(E(405, "请求方式不支持"))
			return
		}
		var out any
		var err error
		token := authToken(r)
		limit := int64(1 << 20)
		switch {
		case path == "/api/login" && r.Method == "POST":
			in, e := jsonBody(r, 1024)
			if e != nil {
				reject(e)
				return
			}
			out, err = h.auth.login(in["pin"])
		case path == "/api/clip" && r.Method == "POST":
			in, e := jsonBody(r, limit)
			if e != nil {
				reject(e)
				return
			}
			out, err = h.clip(token, in)
		case strings.HasPrefix(path, "/v1/bot/"):
			in, e := jsonBody(r, 2048)
			if e != nil {
				reject(e)
				return
			}
			out, err = h.peer(r, in)
		default:
			client, e := h.auth.check(token, path != "/api/revision")
			if e != nil {
				reject(e)
				return
			}
			switch {
			case path == "/api/revision" && r.Method == "GET":
				out = M{"revision": h.DB.Revision()}
			case path == "/api/state" && r.Method == "GET":
				out = h.State()
			case path == "/api/logout" && r.Method == "POST":
				h.auth.revoke(client)
				out = M{"ok": true}
			case path == "/api/action" && r.Method == "POST":
				in, e := jsonBody(r, 3*limit)
				if e != nil {
					reject(e)
					return
				}
				out, err = h.Action(r.Context(), in)
			case path == "/api/media" && r.Method == "POST":
				if r.ContentLength > maxMedia {
					reject(E(413, "单个文件最大 80 MiB"))
					return
				}
				out, err = h.Upload(r.Body)
			case strings.HasPrefix(path, "/api/media/") && r.Method == "GET":
				file, typ, e := h.Media(strings.TrimPrefix(path, "/api/media/"))
				if e != nil {
					reject(e)
					return
				}
				f, e := os.Open(file)
				if e != nil {
					reject(E(404, "找不到本机媒体"))
					return
				}
				defer f.Close()
				stat, e := f.Stat()
				if e != nil {
					reject(E(404, "无法读取媒体"))
					return
				}
				w.Header().Set("Content-Type", typ)
				http.ServeContent(w, r, "media", stat.ModTime(), f)
				return
			default:
				err = E(404, "没有此接口")
			}
		}
		if err != nil {
			reject(err)
			return
		}
		outputJSON(w, 200, out)
	})
}
