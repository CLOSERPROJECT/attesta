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
		return serve(ctx) // also with arguments that name no command
	}
}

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
	env, err := settingsFromEnv()
	if err != nil {
		return err
	}
	if env.signing.CanSign() {
		log.Printf("Passports are signed with %s", env.signing.Name())
	} else {
		log.Print("no PASSPORT_SIGNING_KEY: Passports are issued without a signature")
	}
	db, err := openDatabase(ctx)
	if err != nil {
		return err
	}
	site, err := page.Load(env.site, areaTemplateFuncs()...)
	if err != nil {
		return err
	}

	people := identity.New(env.appwrite, http.DefaultClient)
	members := affiliation.New(people, affiliation.NewMongoStore(db), env.mailer, now, env.platformAdmins)
	records := orgRecordsIn(db)
	catalog := streams.NewCatalog(records.configs, streams.NewMongoRecords(db))
	categories := taxonomy.New(taxonomy.NewMongoStore(db), page.Languages, catalog.UsedSubCategories)

	// Without any categories yet, it takes them from server/config.
	if err := categories.Bootstrap(ctx, "config"); err != nil {
		return err
	}
	if err := identity.EnsurePlatformAdmin(ctx, people); err != nil {
		return err
	}
	makeIndexes(ctx, db)

	handler := router.New(assemble(parts{
		settings:       env,
		site:           site,
		people:         people,
		members:        members,
		categories:     categories,
		records:        records,
		catalog:        catalog,
		mayOpenConsole: access.NewCerbos(env.cerbos, http.DefaultClient, now),
		mayDoTask:      org.NewCerbosAuthorizer(env.cerbos, http.DefaultClient, now),
		effects:        taskEffects(env.orgHTTP),
		now:            now,
	})...)

	listener, err := net.Listen("tcp", env.address)
	if err != nil {
		return err
	}
	go removeUnusedFiles(ctx, records)
	log.Printf("server listening on %s", env.address)
	return http.Serve(listener, logRequests(handler))
}

// parts is what the server is made of.
type parts struct {
	settings       settings
	site           *page.Site               // draws every page
	people         identity.Store           // accounts, Organizations and roles, in Appwrite
	members        *affiliation.Affiliation // who joins, invites, founds and leaves an Organization
	categories     *taxonomy.Taxonomy       // of Streams and Stages
	records        orgRecords               // the Stages of every Organization and the work done in them
	catalog        *streams.Catalog         // the Streams that the Stages form, and which of them are public
	mayOpenConsole access.Authorizer        // asks Cerbos about a visitor
	mayDoTask      org.Authorizer           // asks Cerbos about a member
	effects        org.HttpPort             // calls that a Task makes, for example to print labels
	now            func() time.Time         // in UTC
}

// assemble builds the pages of every area and puts them behind their addresses. serve and
// the tests both go through it, so that the tests try the server that runs.
func assemble(p parts) []router.Route {
	guards := access.New(p.people, p.members, p.mayOpenConsole, p.now)
	stageRecords := stages.Records{Configs: p.records.configs, Domains: p.records.domains, Passports: p.records.passports}
	accountPages := account.New(p.site, p.people, p.members, guards, p.settings.turnstile, p.now)
	stagePages := stages.New(p.site, stageRecords, p.categories, p.people, p.members, guards, p.now)

	// Every page has the account menu, and marks what waits for the visitor.
	p.site.Greet(accountPages, stagePages)

	return routeTable(guards, pages{
		site:         p.site,
		public:       public.New(p.site, p.catalog, p.records.passports, p.records.files, p.categories, p.people, p.settings.signing, guards),
		account:      accountPages,
		stages:       stagePages,
		organization: organization.New(p.site, p.people, p.members, guards, p.now),
		onboarding:   onboarding.New(p.site, p.people, p.members),
		admin:        admin.New(p.site, p.people, p.members, p.categories, p.catalog, stagePages),
		app:          appSPA(p.settings.appDevServer, p.settings.appFolder),
		orgAPI:       orgAPI(p.records, guards, p.mayDoTask, p.effects, p.settings),
	})
}
