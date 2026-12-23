package main

import (
	"context"

	"log"
	"net"
	"net/http"
	"os"

	"strings"

	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/publicorigin"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"

	"go.mongodb.org/mongo-driver/mongo"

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

func (s *Server) nowUTC() time.Time {
	if s.now == nil {
		return time.Now().UTC()
	}
	return s.now().UTC()
}
