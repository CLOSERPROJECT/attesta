package main

import (
	"context"
	"encoding/json"
	"errors"

	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"

	"strconv"
	"strings"

	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/publicorigin"
	"github.com/CLOSERPROJECT/attesta/server/internal/slug"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"

	"go.mongodb.org/mongo-driver/mongo"
	"gopkg.in/yaml.v3"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
	"github.com/CLOSERPROJECT/attesta/server/internal/mongoenv"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"

	"github.com/CLOSERPROJECT/attesta/server/internal/account"

	"github.com/CLOSERPROJECT/attesta/server/internal/demo"
)

type Server struct {
	db            *mongo.Database // nil keeps the Org records in memory
	store         taxonomy.Store
	identity      identity.Store
	affiliation   *affiliation.Affiliation
	site          *page.Site
	authorizer    access.Authorizer
	now           func() time.Time
	appDevServer  string
	turnstile     account.Turnstile
	orgDomains    org.DomainStore
	orgConfigs    org.ConfigStore
	orgLinks      org.LinkStore
	orgDPPs       org.DPPStore
	orgFiles      org.FileStore
	orgChanges    *org.DomainChangeHub
	orgAuthorizer org.Authorizer
	orgHttpPort   org.HttpPort
	streams       *streams.Catalog
}

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, args []string) error {
	switch command(args) {
	case "prepare":
		return demo.Prepare(ctx, args[1:])
	case "seed":
		return demo.Seed(ctx, args[1:])
	default:
		return serve(ctx)
	}
}

// command is the first argument; with any other one, or none, the server starts.
func command(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return strings.TrimSpace(args[0])
}

func serve(ctx context.Context) error {
	db, _, err := mongoenv.Open(ctx)
	if err != nil {
		return err
	}

	// Prepare writes APPWRITE_* under ATTESTA_ROOT_DIR; file wins over stale injected keys.
	if err := identity.LoadKeys(); err != nil {
		return err
	}

	turnstile := account.TurnstileFromEnv()
	site, err := page.Load(page.Settings{
		Files:            os.DirFS("."),
		Assets:           "../web/dist",
		BuildVersion:     applicationVersion(),
		ViteDevServer:    strings.TrimRight(strings.TrimSpace(os.Getenv("VITE_DEV_SERVER")), "/"),
		TurnstileSiteKey: turnstile.SiteKey(),
		PublicOrigin:     publicorigin.FromEnv(),
	}, areaTemplateFuncs()...)
	if err != nil {
		return err
	}

	people := identity.New(identity.ConfigFromEnv(), http.DefaultClient)
	server := &Server{
		db:           db,
		store:        taxonomy.NewMongoStore(db),
		identity:     people,
		affiliation:  affiliation.New(people, affiliation.NewMongoStore(db), mail.FromEnv(), time.Now, platformAdminEmails()),
		site:         site,
		authorizer:   access.NewCerbos(envOr("CERBOS_URL", "http://localhost:3592"), http.DefaultClient, time.Now),
		now:          time.Now,
		appDevServer: strings.TrimRight(strings.TrimSpace(os.Getenv("APP_DEV_SERVER")), "/"),
		turnstile:    turnstile,
	}
	if err := server.categories().Bootstrap(ctx, workflowConfigDir()); err != nil {
		return err
	}
	if err := identity.EnsurePlatformAdmin(ctx, server.identity); err != nil {
		return err
	}

	site.Greet(server.greeting())
	mux := server.newMux()

	addr := listenAddrFromEnv()
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	go server.cleanUpOrgFiles(ctx)
	log.Printf("server listening on %s", addr)
	return http.Serve(listener, logRequests(mux))
}

func workflowConfigDir() string {
	return "config"
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func platformAdminEmails() []string {
	if email, _, ok := identity.PlatformAdmin(); ok {
		return []string{email}
	}
	return nil
}

func listenAddrFromEnv() string {
	addr := strings.TrimSpace(os.Getenv("ADDR"))
	if addr != "" {
		return addr
	}
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "3000"
	}
	if strings.HasPrefix(port, ":") {
		return port
	}
	return ":" + port
}

func organizationLogoMaxBytes() int64 {
	const defaultMaxBytes = int64(5 * 1024 * 1024)
	raw := strings.TrimSpace(os.Getenv("ORG_LOGO_MAX_BYTES"))
	if raw == "" {
		return defaultMaxBytes
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return defaultMaxBytes
	}
	return value
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}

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

func isDuplicateSlugError(err error) bool {
	if err == nil {
		return false
	}
	if mongo.IsDuplicateKeyError(err) {
		return true
	}
	message := strings.ToLower(strings.TrimSpace(err.Error()))
	return strings.Contains(message, "slug already exists") ||
		strings.Contains(message, "role already exists") ||
		strings.Contains(message, "duplicate key")
}

func requestedRoleSlugs(form url.Values) []string {
	roles := slug.Unique(form["roles"])
	if len(roles) > 0 {
		return roles
	}
	legacyRole := strings.TrimSpace(form.Get("role"))
	if legacyRole == "" {
		return []string{}
	}
	return slug.Unique([]string{legacyRole})
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func orgAdminPostRedirect(r *http.Request, fallback string) string {
	next := strings.TrimSpace(r.FormValue("next"))
	if next == page.HomePath || next == page.HomePath+"/" {
		return page.HomePath
	}
	return fallback
}

func isRequestTooLarge(err error) bool {
	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "request body too large") || strings.Contains(msg, "message too large")
}

func sanitizeAttachmentFilename(filename string) string {
	filename = strings.TrimSpace(filename)
	if filename == "" {
		return "attachment"
	}
	replacer := strings.NewReplacer(
		"\x00", "",
		"\r", "_",
		"\n", "_",
		"\\", "_",
		"/", "_",
		"\"", "",
	)
	filename = replacer.Replace(filename)
	if filename == "" {
		return "attachment"
	}
	return filename
}

func (s *Server) nowUTC() time.Time {
	if s.now == nil {
		return time.Now().UTC()
	}
	return s.now().UTC()
}
