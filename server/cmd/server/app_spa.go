package main

import (
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
)

const appMountPath = "/app"

// appSPA serves the built files in folder, or asks devServer for them when there is one.
func appSPA(devServer, folder string) func(http.ResponseWriter, *http.Request, access.Verified) {
	return func(w http.ResponseWriter, r *http.Request, _ access.Verified) {
		if devServer != "" {
			proxyAppDev(w, r, devServer)
			return
		}
		serveAppStatic(w, r, folder)
	}
}

func proxyAppDev(w http.ResponseWriter, r *http.Request, devServer string) {
	target, err := url.Parse(devServer)
	if err != nil {
		http.Error(w, "invalid APP_DEV_SERVER", http.StatusBadGateway)
		return
	}
	proxy := &httputil.ReverseProxy{}
	proxy.Rewrite = func(req *httputil.ProxyRequest) {
		req.SetURL(target)
		req.Out.Host = target.Host
		if origin := req.In.Header.Get("Origin"); origin != "" {
			req.Out.Header.Set("Origin", origin)
		}
	}
	proxy.ErrorHandler = func(rw http.ResponseWriter, _ *http.Request, err error) {
		http.Error(rw, "app dev server unavailable: "+err.Error(), http.StatusBadGateway)
	}
	proxy.ServeHTTP(w, r)
}

func serveAppStatic(w http.ResponseWriter, r *http.Request, folder string) {
	relativePath := strings.TrimPrefix(strings.TrimSpace(r.URL.Path), appMountPath)
	relativePath = strings.TrimPrefix(relativePath, "/")
	if relativePath == "" {
		relativePath = "index.html"
	}
	cleaned := strings.TrimPrefix(path.Clean("/"+relativePath), "/")
	if cleaned == "" || cleaned == "." {
		cleaned = "index.html"
	}

	data, contentType, err := readAppBuildAsset(folder, cleaned)
	if err != nil && path.Ext(cleaned) == "" {
		data, contentType, err = readAppBuildAsset(folder, "index.html")
	}
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "failed to load app", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(data)
}

func readAppBuildAsset(root, relativePath string) ([]byte, string, error) {
	full := filepath.Join(root, filepath.FromSlash(relativePath))
	cleanRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, "", err
	}
	cleanFull, err := filepath.Abs(full)
	if err != nil {
		return nil, "", err
	}
	rel, err := filepath.Rel(cleanRoot, cleanFull)
	if err != nil || strings.HasPrefix(rel, "..") {
		return nil, "", fs.ErrNotExist
	}
	data, err := os.ReadFile(cleanFull)
	if err != nil {
		return nil, "", err
	}
	contentType := mime.TypeByExtension(path.Ext(relativePath))
	if contentType == "" {
		contentType = "application/octet-stream"
		if path.Ext(relativePath) == "" || strings.EqualFold(path.Ext(relativePath), ".html") {
			contentType = "text/html; charset=utf-8"
		}
	}
	return data, contentType, nil
}
