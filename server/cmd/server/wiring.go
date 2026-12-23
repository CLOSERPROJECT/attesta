package main

import (
	"cmp"
	"context"
	"html/template"
	"log"
	"net/http"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/mongo"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/admin"
	"github.com/CLOSERPROJECT/attesta/server/internal/mongoenv"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/organization"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/signing"
	"github.com/CLOSERPROJECT/attesta/server/internal/stages"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
)

func now() time.Time { return time.Now().UTC() }

// openDatabase stays connected for as long as the server runs.
func openDatabase(ctx context.Context) (*mongo.Database, error) {
	db, _, err := mongoenv.Open(ctx)
	return db, err
}

func areaTemplateFuncs() []template.FuncMap {
	return []template.FuncMap{stages.TemplateFuncs(), organization.TemplateFuncs(), admin.TemplateFuncs()}
}

// orgRecords is all that the Organizations keep.
type orgRecords struct {
	configs   org.ConfigStore // the Config of each Stage
	domains   org.DomainStore // the work done in each Stage
	links     org.LinkStore   // what the calls of a Task gave back
	passports org.DPPStore
	files     org.FileStore
	changes   *org.DomainChangeHub // tells open pages that work was done
}

func orgRecordsIn(db *mongo.Database) orgRecords {
	return orgRecords{
		configs:   org.NewMongoConfigStore(db),
		domains:   org.NewMongoDomainStore(db),
		links:     org.NewMongoLinkStore(db),
		passports: org.NewMongoDPPStore(db),
		files:     org.NewMongoFileStore(db),
		changes:   org.NewDomainChangeHub(),
	}
}

// makeIndexes only logs what fails, so that the server starts all the same.
func makeIndexes(ctx context.Context, db *mongo.Database) {
	for _, store := range []struct {
		area    string
		records interface{ EnsureIndexes(context.Context) error }
	}{
		{"org", org.NewMongoDPPStore(db)},
		{"org", org.NewMongoFileStore(db)},
		{"streams", streams.NewMongoRecords(db)},
	} {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		if err := store.records.EnsureIndexes(ctx); err != nil {
			log.Printf("%s: %v", store.area, err)
		}
		cancel()
	}
}

// removeUnusedFiles runs until ctx ends.
func removeUnusedFiles(ctx context.Context, records orgRecords) {
	org.FileCleanup{Files: records.files, Submissions: records.domains}.Run(ctx, 6*time.Hour)
}

// taskEffects without the service fails each call softly: the Task is done all the same.
func taskEffects(service *org.SidecarHttpPort) org.HttpPort {
	if service == nil {
		return org.UnconfiguredHttpPort{}
	}
	return service
}

// passportSigner is nil when there is no key: keys that cannot sign would refuse every Passport.
func passportSigner(keys *signing.Keys) org.Signer {
	if !keys.CanSign() {
		return nil
	}
	return keys
}

// passportSignatures is nil when there is no key at all: every signed input would be refused.
func passportSignatures(keys *signing.Keys) org.SignatureChecker {
	if !keys.CanCheck() {
		return nil
	}
	return keys
}

func orgAPI(records orgRecords, guards access.Guards, mayDoTask org.Authorizer, effects org.HttpPort, env settings) *org.API {
	return &org.API{
		Locale: page.Language,
		DomainLoader: &org.DomainLoader{
			Domains:      records.domains,
			Configs:      records.configs,
			LinkStore:    records.links,
			DPPs:         records.passports,
			Files:        records.files,
			MaxFileBytes: env.maxFileBytes,
		},
		TaskCommitter: &org.TaskCommitter{
			Domains:      records.domains,
			Configs:      records.configs,
			Authorizer:   mayDoTask,
			HttpPort:     effects,
			LinkStore:    records.links,
			DPPs:         records.passports,
			Changes:      records.changes,
			PublicOrigin: env.publicOrigin,
			Signer:       passportSigner(env.signing),
			Signatures:   passportSignatures(env.signing),
			Files:        records.files,
			MaxFileBytes: env.maxFileBytes,
		},
		Files: &org.FileAccess{
			Files:      records.files,
			Domains:    records.domains,
			Configs:    records.configs,
			Authorizer: mayDoTask,
			MaxBytes:   env.maxFileBytes,
		},
		DPPs:      records.passports,
		Gate:      orgGate(guards),
		Artifacts: env.orgHTTP,
		Changes:   records.changes,
	}
}

func orgGate(guards access.Guards) func(http.ResponseWriter, *http.Request) (org.OperatorIdentity, bool) {
	return func(w http.ResponseWriter, r *http.Request) (org.OperatorIdentity, bool) {
		caller, ok := guards.APICaller(w, r)
		if !ok {
			return org.OperatorIdentity{}, false
		}
		user := caller.User
		userID, email := strings.TrimSpace(user.IdentityUserID), strings.TrimSpace(user.Email)
		return org.OperatorIdentity{
			UserID:      cmp.Or(userID, email),
			DisplayName: cmp.Or(email, userID),
			Org:         operatorOrgSlug(user.IsPlatformAdmin, user.OrgSlug, r.URL.Query().Get("org")),
			Roles:       append([]string(nil), user.RoleSlugs...),
		}, true
	}
}

// operatorOrgSlug takes ?org= from the Platform Admin only. Members work in their own
// Organization, whatever they ask for (ADR-0017).
func operatorOrgSlug(isPlatformAdmin bool, sessionOrg, queryOrg string) string {
	if isPlatformAdmin {
		return strings.TrimSpace(queryOrg)
	}
	return strings.TrimSpace(sessionOrg)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}
