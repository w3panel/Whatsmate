package frontend

import (
	"embed"
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/valyala/fasthttp"
	"github.com/valyala/fasthttp/fasthttpadaptor"
)

// mimeTypes maps file extensions to MIME types
var mimeTypes = map[string]string{
	".js":    "application/javascript",
	".mjs":   "application/javascript",
	".css":   "text/css",
	".html":  "text/html",
	".json":  "application/json",
	".png":   "image/png",
	".jpg":   "image/jpeg",
	".jpeg":  "image/jpeg",
	".gif":   "image/gif",
	".svg":   "image/svg+xml",
	".ico":   "image/x-icon",
	".woff":  "font/woff",
	".woff2": "font/woff2",
	".ttf":   "font/ttf",
	".eot":   "application/vnd.ms-fontobject",
}

//go:embed all:dist
var distFS embed.FS

// cachedIndexHTML stores the modified index.html with injected base path
var cachedIndexHTML []byte

// Branding is injected into index.html as window.__BRANDING__ and served via /api/branding.
type Branding struct {
	Name             string `json:"name"`
	Tagline          string `json:"tagline,omitempty"`
	LogoURL          string `json:"logo_url"`
	FaviconURL       string `json:"favicon_url,omitempty"`
	PrimaryColor     string `json:"primary_color,omitempty"`
	PrimaryDarkColor string `json:"primary_dark_color,omitempty"`
	WebsiteURL       string `json:"website_url,omitempty"`
	HidePoweredBy    bool   `json:"hide_powered_by,omitempty"`
}

func isSafeAssetURL(raw string) bool {
	u := strings.TrimSpace(raw)
	if u == "" {
		return false
	}
	lower := strings.ToLower(u)
	return strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(u, "/")
}

func replaceTagContent(doc, openTag, closeTag, newInner string) string {
	start := strings.Index(doc, openTag)
	if start == -1 {
		return doc
	}
	innerStart := start + len(openTag)
	end := strings.Index(doc[innerStart:], closeTag)
	if end == -1 {
		return doc
	}
	return doc[:innerStart] + newInner + doc[innerStart+end:]
}

func injectHTMLBranding(indexHTML, basePath string, branding Branding) (string, error) {
	if strings.TrimSpace(branding.Name) == "" {
		branding.Name = "WhatsMate"
	}

	// Inject base tag right after <head> so it's processed before any relative URLs
	// Base tag ensures relative URLs (./assets/...) resolve from basePath, not current page path
	baseHref := basePath + "/"
	if basePath == "" {
		baseHref = "/"
	}
	baseTag := fmt.Sprintf(`<head><base href="%s">`, html.EscapeString(baseHref))
	modifiedHTML := strings.Replace(indexHTML, "<head>", baseTag, 1)

	// Update document <title> and meta description for the configured brand.
	modifiedHTML = replaceTagContent(modifiedHTML, "<title>", "</title>", html.EscapeString(branding.Name))
	if tagline := strings.TrimSpace(branding.Tagline); tagline != "" {
		desc := html.EscapeString(branding.Name + " - " + tagline)
		if idx := strings.Index(modifiedHTML, `<meta name="description"`); idx != -1 {
			if end := strings.Index(modifiedHTML[idx:], ">"); end != -1 {
				modifiedHTML = modifiedHTML[:idx] + fmt.Sprintf(`<meta name="description" content="%s"`, desc) + modifiedHTML[idx+end:]
			}
		}
	}
	if isSafeAssetURL(branding.FaviconURL) {
		fav := html.EscapeString(strings.TrimSpace(branding.FaviconURL))
		if idx := strings.Index(modifiedHTML, `<link rel="icon"`); idx != -1 {
			if end := strings.Index(modifiedHTML[idx:], ">"); end != -1 {
				modifiedHTML = modifiedHTML[:idx] + fmt.Sprintf(`<link rel="icon" href="%s"`, fav) + modifiedHTML[idx+end:]
			}
		}
	}

	// Inject base path and branding before </head>. json.Marshal escapes <, > and &,
	// so config values cannot break out of the script tag.
	brandingJSON, err := json.Marshal(branding)
	if err != nil {
		return "", err
	}
	basePathJSON, err := json.Marshal(basePath)
	if err != nil {
		return "", err
	}
	headScript := fmt.Sprintf(`<script>window.__BASE_PATH__ = %s; window.__BRANDING__ = %s;</script></head>`, basePathJSON, brandingJSON)
	return strings.Replace(modifiedHTML, "</head>", headScript, 1), nil
}

// Handler returns a fasthttp handler that serves the embedded frontend files
// basePath should be empty string for root deployment or "/subpath" for subdirectory
// If frontend is not embedded, returns a handler that shows a helpful message
func Handler(basePath string, branding Branding) fasthttp.RequestHandler {
	// Normalize base path
	basePath = strings.TrimSuffix(basePath, "/")

	// Get the dist subdirectory
	distSubFS, err := fs.Sub(distFS, "dist")
	if err != nil {
		return notEmbeddedHandler("Frontend not embedded: " + err.Error())
	}

	// Read and modify index.html to inject base path
	indexContent, err := fs.ReadFile(distSubFS, "index.html")
	if err != nil {
		return notEmbeddedHandler("Frontend not embedded: index.html not found. Run 'make build-prod' to embed frontend.")
	}

	injectedHTML, err := injectHTMLBranding(string(indexContent), basePath, branding)
	if err != nil {
		return notEmbeddedHandler("Failed to encode branding: " + err.Error())
	}
	cachedIndexHTML = []byte(injectedHTML)

	// Create file server
	fileServer := http.FileServer(http.FS(distSubFS))

	// Wrap with SPA fallback and proper MIME types
	spaHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path

		// Try to serve the file
		if path != "/" && !strings.HasPrefix(path, "/api") {
			// Check if file exists
			filePath := strings.TrimPrefix(path, "/")
			file, err := distSubFS.Open(filePath)
			if err == nil {
				defer func() { _ = file.Close() }()

				// Get file info for size
				stat, err := file.Stat()
				if err != nil {
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}

				// Skip directories
				if stat.IsDir() {
					fileServer.ServeHTTP(w, r)
					return
				}

				// Set correct Content-Type based on file extension
				ext := strings.ToLower(filepath.Ext(filePath))
				if mimeType, ok := mimeTypes[ext]; ok {
					w.Header().Set("Content-Type", mimeType)
				} else {
					w.Header().Set("Content-Type", "application/octet-stream")
				}

				// Check Accept-Encoding and serve pre-compressed if available
				acceptEncoding := r.Header.Get("Accept-Encoding")
				var content []byte
				var contentEncoding string

				// Try Brotli first (better compression)
				if strings.Contains(acceptEncoding, "br") {
					if brContent, err := fs.ReadFile(distSubFS, filePath+".br"); err == nil {
						content = brContent
						contentEncoding = "br"
					}
				}

				// Fall back to gzip
				if content == nil && strings.Contains(acceptEncoding, "gzip") {
					if gzContent, err := fs.ReadFile(distSubFS, filePath+".gz"); err == nil {
						content = gzContent
						contentEncoding = "gzip"
					}
				}

				// Fall back to uncompressed
				if content == nil {
					content, err = fs.ReadFile(distSubFS, filePath)
					if err != nil {
						http.Error(w, "Internal Server Error", http.StatusInternalServerError)
						return
					}
				}

				if contentEncoding != "" {
					w.Header().Set("Content-Encoding", contentEncoding)
				}
				w.Header().Set("Content-Length", fmt.Sprintf("%d", len(content)))
				_, _ = w.Write(content)
				return
			}
		}

		// For root or non-existent files (SPA routes), serve modified index.html
		if path == "/" || (!strings.HasPrefix(path, "/api") && !strings.Contains(path, ".")) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(cachedIndexHTML)
			return
		}

		// Serve the actual file
		fileServer.ServeHTTP(w, r)
	})

	// Convert to fasthttp handler
	return fasthttpadaptor.NewFastHTTPHandler(spaHandler)
}

// IsEmbedded returns true if the frontend dist folder is embedded
func IsEmbedded() bool {
	entries, err := distFS.ReadDir("dist")
	if err != nil {
		return false
	}
	return len(entries) > 0
}

// notEmbeddedHandler returns a handler that displays a message when frontend is not embedded
func notEmbeddedHandler(message string) fasthttp.RequestHandler {
	return func(ctx *fasthttp.RequestCtx) {
		ctx.SetContentType("text/plain; charset=utf-8")
		ctx.SetStatusCode(fasthttp.StatusNotFound)
		_, _ = ctx.WriteString(message)
	}
}
