package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const swaggerUIPage = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Attesta API Docs</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
  <style>
    html, body { margin: 0; padding: 0; }
    #swagger-ui { min-height: 100vh; }
  </style>
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    window.ui = SwaggerUIBundle({
      url: '/docs/openapi3.json',
      dom_id: '#swagger-ui',
      deepLinking: true
    });
  </script>
</body>
</html>`

func apiDocs(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/docs":
		http.Redirect(w, r, "/docs/", http.StatusMovedPermanently)
		return
	case "/docs/":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, swaggerUIPage)
		return
	case "/docs/openapi3.json":
		serveOpenAPIFile(w, r, "openapi3.json", "application/json; charset=utf-8")
		return
	case "/docs/openapi3.yaml":
		serveOpenAPIFile(w, r, "openapi3.yaml", "application/yaml; charset=utf-8")
		return
	default:
		http.NotFound(w, r)
	}
}

func openAPIDocCandidates(filename string) []string {
	return []string{
		filepath.Join("gen", "http", filename),
		filepath.Join("..", "gen", "http", filename),
		filepath.Join("..", "..", "gen", "http", filename),
	}
}

func openAPIRequestOrigin(r *http.Request) string {
	if r == nil {
		return ""
	}
	proto := firstForwardedHeaderValue(r.Header.Get("X-Forwarded-Proto"))
	if proto == "" {
		proto = forwardedHeaderParam(r.Header.Get("Forwarded"), "proto")
	}
	if proto == "" {
		if r.TLS != nil {
			proto = "https"
		} else {
			proto = "http"
		}
	}
	host := firstForwardedHeaderValue(r.Header.Get("X-Forwarded-Host"))
	if host == "" {
		host = forwardedHeaderParam(r.Header.Get("Forwarded"), "host")
	}
	if host == "" {
		host = r.Host
	}
	proto = strings.ToLower(strings.TrimSpace(proto))
	host = strings.TrimSpace(host)
	if proto == "" || host == "" {
		return ""
	}
	if proto != "http" && proto != "https" {
		proto = "https"
	}
	return proto + "://" + host
}

func firstForwardedHeaderValue(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if idx := strings.Index(value, ","); idx >= 0 {
		value = value[:idx]
	}
	return strings.TrimSpace(value)
}

func forwardedHeaderParam(value, key string) string {
	value = firstForwardedHeaderValue(value)
	if value == "" || key == "" {
		return ""
	}
	for _, part := range strings.Split(value, ";") {
		name, raw, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(name), key) {
			continue
		}
		return strings.Trim(strings.TrimSpace(raw), `"`)
	}
	return ""
}

func rewriteOpenAPIServers(data []byte, filename, origin string) ([]byte, error) {
	origin = strings.TrimRight(strings.TrimSpace(origin), "/")
	if origin == "" {
		return data, nil
	}
	server := []map[string]string{{"url": origin}}
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".json":
		var doc map[string]interface{}
		if err := json.Unmarshal(data, &doc); err != nil {
			return nil, err
		}
		doc["servers"] = server
		return json.MarshalIndent(doc, "", "  ")
	case ".yaml", ".yml":
		var doc map[string]interface{}
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return nil, err
		}
		doc["servers"] = server
		return yaml.Marshal(doc)
	default:
		return data, nil
	}
}

func serveOpenAPIFile(w http.ResponseWriter, r *http.Request, filename, contentType string) {
	var foundPath string
	for _, candidate := range openAPIDocCandidates(filename) {
		if _, err := os.Stat(candidate); err == nil {
			foundPath = candidate
			break
		}
	}
	if foundPath == "" {
		http.Error(w, "OpenAPI spec not found. Run `mise run server:generate`.", http.StatusNotFound)
		return
	}
	data, err := os.ReadFile(foundPath)
	if err != nil {
		http.Error(w, "failed to read OpenAPI spec", http.StatusInternalServerError)
		return
	}
	data, err = rewriteOpenAPIServers(data, filename, openAPIRequestOrigin(r))
	if err != nil {
		http.Error(w, "failed to render OpenAPI spec", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", contentType)
	_, _ = w.Write(data)
}
