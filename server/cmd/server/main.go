package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/account"
	"github.com/CLOSERPROJECT/attesta/server/internal/admin"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/demo"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/onboarding"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/organization"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/public"
	"github.com/CLOSERPROJECT/attesta/server/internal/router"
	"github.com/CLOSERPROJECT/attesta/server/internal/stages"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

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
	// The keys that prepare wrote down win over stale ones in the environment.
	if err := identity.LoadKeys(); err != nil {
		return err
	}
	set := settingsFromEnv()
	db, err := openDatabase(ctx)
	if err != nil {
		return err
	}
	site, err := page.Load(set.site, areaTemplateFuncs()...)
	if err != nil {
		return err
	}

	people := identity.New(set.appwrite, http.DefaultClient)
	members := affiliation.New(people, affiliation.NewMongoStore(db), set.mailer, now, set.platformAdmins)
	records := orgRecordsIn(db)
	calculated := streams.NewCatalog(records.configs, streams.NewMongoRecords(db))
	categories := taxonomy.New(taxonomy.NewMongoStore(db), page.Languages, calculated.UsedSubCategories)

	if err := categories.Bootstrap(ctx, "config"); err != nil {
		return err
	}
	if err := identity.EnsurePlatformAdmin(ctx, people); err != nil {
		return err
	}
	makeIndexes(ctx, db)

	handler := router.New(assemble(parts{
		settings:   set,
		site:       site,
		people:     people,
		members:    members,
		categories: categories,
		records:    records,
		streams:    calculated,
		consoles:   access.NewCerbos(set.cerbos, http.DefaultClient, now),
		tasks:      org.NewCerbosAuthorizer(set.cerbos, http.DefaultClient, now),
		effects:    taskEffects(set.orgHTTP),
		now:        now,
	})...)

	listener, err := net.Listen("tcp", set.address)
	if err != nil {
		return err
	}
	go removeUnusedFiles(ctx, records)
	log.Printf("server listening on %s", set.address)
	return http.Serve(listener, logRequests(handler))
}

// parts is what the server is made of.
type parts struct {
	settings   settings
	site       *page.Site               // draws every page
	people     identity.Store           // accounts, Organizations and roles, in Appwrite
	members    *affiliation.Affiliation // who joins, invites, founds and leaves an Organization
	categories *taxonomy.Taxonomy
	records    orgRecords        // the Stages of every Organization and the work done in them
	streams    *streams.Catalog  // what the public sees, calculated from the Stages
	consoles   access.Authorizer // may this visitor open the console?
	tasks      org.Authorizer    // may this member do the Task?
	effects    org.HttpPort      // calls that a Task makes, for example to print labels
	now        func() time.Time  // in UTC
}

// assemble builds the pages of every area and puts them behind their addresses. serve and
// the tests both go through it, so that the tests try the server that runs.
func assemble(p parts) []router.Route {
	guards := access.New(p.people, p.members, p.consoles, p.now)
	stageRecords := stages.Records{Configs: p.records.configs, Domains: p.records.domains, Passports: p.records.passports}
	accountPages := account.New(p.site, p.people, p.members, guards, p.settings.turnstile, p.now)
	stagePages := stages.New(p.site, stageRecords, p.categories, p.people, p.members, guards, p.now)

	// Every page has the account menu, and marks what waits for the visitor.
	p.site.Greet(accountPages, stagePages)

	return routeTable(guards, pages{
		site:         p.site,
		public:       public.New(p.site, p.streams, p.records.passports, p.categories, p.people, guards),
		account:      accountPages,
		stages:       stagePages,
		organization: organization.New(p.site, p.people, p.members, guards, p.now),
		onboarding:   onboarding.New(p.site, p.people, p.members),
		admin:        admin.New(p.site, p.people, p.members, p.categories, p.streams, stagePages),
		app:          appSPA(p.settings.appDevServer, p.settings.appFolder),
		orgAPI:       orgAPI(p.records, guards, p.tasks, p.effects, p.settings),
	})
}
