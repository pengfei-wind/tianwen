package admin

import (
	"bytes"
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

//go:embed web/*
var webAssetsFS embed.FS

// 显式指定前端常见静态资源 MIME 类型，避免 Windows 注册表缺失导致 nosniff 拦截
var webContentTypes = map[string]string{
	".html": "text/html; charset=utf-8",
	".css":  "text/css; charset=utf-8",
	".js":   "application/javascript; charset=utf-8",
	".json": "application/json; charset=utf-8",
	".svg":  "image/svg+xml",
	".png":  "image/png",
	".ico":  "image/x-icon",
}

// WebStaticHandler 返回内嵌前端 SPA 的静态资源处理器，支持可选的部署路径前缀
func WebStaticHandler(pathPrefix string) http.Handler {
	subFS, err := fs.Sub(webAssetsFS, "web")
	if err != nil {
		panic("admin web assets missing: " + err.Error())
	}

	prefix := normalizeWebPathPrefix(pathPrefix)
	bootTime := time.Now().UTC()

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		reqPath := r.URL.Path
		var relPath string

		if prefix != "" {
			if reqPath == prefix {
				target := prefix + "/"
				if r.URL.RawQuery != "" {
					target += "?" + r.URL.RawQuery
				}
				http.Redirect(w, r, target, http.StatusFound)
				return
			}
			if !strings.HasPrefix(reqPath, prefix+"/") {
				http.NotFound(w, r)
				return
			}
			relPath = strings.TrimPrefix(reqPath, prefix+"/")
		} else {
			relPath = strings.TrimPrefix(reqPath, "/")
		}

		if relPath == "api" || strings.HasPrefix(relPath, "api/") {
			http.NotFound(w, r)
			return
		}

		if relPath == "" {
			serveEmbeddedFile(w, r, subFS, "index.html", bootTime)
			return
		}

		cleaned := strings.TrimPrefix(path.Clean("/"+relPath), "/")
		if cleaned == "" || cleaned == "." {
			serveEmbeddedFile(w, r, subFS, "index.html", bootTime)
			return
		}

		if serveEmbeddedFile(w, r, subFS, cleaned, bootTime) {
			return
		}

		// 明确带扩展名的资源不存在时直接返回 404，其余路径回退到 SPA 入口页
		if strings.Contains(path.Base(cleaned), ".") {
			http.NotFound(w, r)
			return
		}
		serveEmbeddedFile(w, r, subFS, "index.html", bootTime)
	})
}

func normalizeWebPathPrefix(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "/" {
		return ""
	}
	if !strings.HasPrefix(trimmed, "/") {
		trimmed = "/" + trimmed
	}
	trimmed = strings.TrimRight(trimmed, "/")
	if trimmed == "" {
		return ""
	}
	return trimmed
}

func serveEmbeddedFile(w http.ResponseWriter, r *http.Request, root fs.FS, name string, modTime time.Time) bool {
	info, err := fs.Stat(root, name)
	if err != nil || info.IsDir() {
		return false
	}

	data, err := fs.ReadFile(root, name)
	if err != nil {
		return false
	}

	if ct, ok := webContentTypes[strings.ToLower(path.Ext(name))]; ok {
		w.Header().Set("Content-Type", ct)
	}
	if w.Header().Get("X-Content-Type-Options") == "" {
		w.Header().Set("X-Content-Type-Options", "nosniff")
	}
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "no-store")
	}

	http.ServeContent(w, r, path.Base(name), modTime, bytes.NewReader(data))
	return true
}
