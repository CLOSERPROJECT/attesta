package main

import (
	"context"
	"fmt"
	"github.com/CLOSERPROJECT/attesta/server/internal/mongoenv"
	"log"
	"path/filepath"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type seedSession struct {
	Store          Store
	Identity       IdentityStore
	Cleanup        func()
	ConfigDir      string
	CategoriesPath string
}

func workflowConfigDir() string {
	return "config"
}

// Empty means Seed should default to ConfigDir/categories.yaml.
func categoriesSeedPathFromArgs(args []string) string {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--file" && i+1 < len(args) {
			return strings.TrimSpace(args[i+1])
		}
		if strings.HasPrefix(arg, "--file=") {
			return strings.TrimSpace(strings.TrimPrefix(arg, "--file="))
		}
	}
	return ""
}

func resolveCategoriesSeedPath(explicit, configDir string) string {
	if path := strings.TrimSpace(explicit); path != "" {
		return path
	}
	dir := strings.TrimSpace(configDir)
	if dir == "" {
		dir = "config"
	}
	return filepath.Join(dir, "categories.yaml")
}

// On identity open failure, store cleanup runs before return.
func openSeedSession(
	ctx context.Context,
	args []string,
	configDir string,
	openStore func(context.Context) (Store, func(), error),
	openIdentity func() (IdentityStore, error),
) (seedSession, error) {
	if openStore == nil {
		return seedSession{}, fmt.Errorf("seed: store opener is required")
	}
	if strings.TrimSpace(configDir) == "" {
		configDir = workflowConfigDir()
	}
	store, cleanup, err := openStore(ctx)
	if err != nil {
		return seedSession{}, err
	}
	sess := seedSession{
		Store:          store,
		Cleanup:        cleanup,
		ConfigDir:      configDir,
		CategoriesPath: categoriesSeedPathFromArgs(args),
	}
	if openIdentity == nil {
		return sess, nil
	}
	identity, err := openIdentity()
	if err != nil {
		if cleanup != nil {
			cleanup()
		}
		return seedSession{}, err
	}
	sess.Identity = identity
	return sess, nil
}

func withSeedSession(
	ctx context.Context,
	args []string,
	configDir string,
	openStore func(context.Context) (Store, func(), error),
	openIdentity func() (IdentityStore, error),
	fn func(seedSession) error,
) error {
	sess, err := openSeedSession(ctx, args, configDir, openStore, openIdentity)
	if err != nil {
		return err
	}
	if sess.Cleanup != nil {
		defer sess.Cleanup()
	}
	return fn(sess)
}

// creds nil → ambient identity (standalone seed applies the runtime env file);
// non-nil → prepare→seed by value (skip file apply; main is the Server restart adapter).
// Feragame config/domain skip Appwrite open; identity/full open Appwrite. Mongo
// still opens for org stores; Formata writes are skipped inside Seed.
func runSeedSession(ctx context.Context, args []string, replace bool, orgScope org.SeedScope, keepDomain bool, creds *appwriteRuntimeCredentials) error {
	plan, matrix, err := seedPlanFromArgs(args, orgScope, replace, time.Now())
	if err != nil {
		return err
	}
	needIdentity := !seedScopeFeragame(orgScope) || seedScopeFeragameNeedsIdentity(orgScope)
	if needIdentity && creds == nil {
		if err := applyAppwriteRuntimeEnvFile(resolveAppwriteRuntimeEnvFile()); err != nil {
			return err
		}
	}
	var openIdentity func() (IdentityStore, error)
	if needIdentity {
		openIdentity = func() (IdentityStore, error) {
			opts := appwriteIdentityFromEnvOptions{RequireAll: true}
			if creds == nil {
				return appwriteIdentityFromEnv(opts)
			}
			return appwriteIdentityFromCredentials(*creds, opts)
		}
	}
	return withSeedSession(ctx, args, workflowConfigDir(), openMongoTaxonomyStore, openIdentity, func(sess seedSession) error {
		deps := SeedDeps{
			Identity:       sess.Identity,
			Store:          sess.Store,
			ConfigDir:      sess.ConfigDir,
			CategoriesPath: sess.CategoriesPath,
			Replace:        replace,
			OrgScope:       orgScope,
			KeepDomain:     keepDomain,
			Plan:           plan,
			Matrix:         matrix,
		}
		// Mongo CLI seed must rewrite Active Org Config (e.g. tasks array shape).
		if ms, ok := sess.Store.(*MongoStore); ok && ms != nil && ms.db != nil {
			deps.OrgDomains = org.NewMongoDomainStore(ms.db)
			deps.OrgConfigs = org.NewMongoConfigStore(ms.db)
			dpps := org.NewMongoDPPStore(ms.db)
			if err := dpps.EnsureIndexes(ctx); err != nil {
				return err
			}
			deps.OrgDPPs = dpps
		}
		if err := Seed(ctx, deps); err != nil {
			return err
		}
		summary := seedPlanSummary(plan, matrix)
		switch orgScope {
		case org.SeedScopeFeragameConfig:
			if keepDomain {
				log.Printf("seed: Feragame config ready (Active Config; Domain kept)")
			} else {
				log.Printf("seed: Feragame config ready (Active Config + empty Domain)")
			}
		case org.SeedScopeFeragameDomain:
			log.Printf("seed: Feragame domain ready (Active Config + staged Domain, %s)", summary)
		case org.SeedScopeFeragameIdentity:
			if keepDomain {
				log.Printf("seed: Feragame identity ready (Appwrite + Active Config; Domain kept)")
			} else {
				log.Printf("seed: Feragame identity ready (Appwrite + Active Config + empty Domain)")
			}
		case org.SeedScopeFeragameFull:
			log.Printf("seed: Feragame full ready (Appwrite + Active Config + staged Domain, %s)", summary)
		default:
			if replace {
				log.Printf("seed: replaced demo fixture")
			} else {
				log.Printf("seed: demo fixture ready (empty-only)")
			}
		}
		return nil
	})
}

func seedPlanSummary(plan *org.FeragameSeedPlanParams, matrix bool) string {
	if matrix {
		return "matrix"
	}
	if plan == nil {
		return "no plan"
	}
	return fmt.Sprintf("%s..%s", plan.From.Format(time.DateOnly), plan.To.Format(time.DateOnly))
}

func openMongoStore(ctx context.Context) (Store, string, func(), error) {
	mongoURI := mongoenv.URI()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(mongoURI))
	if err != nil {
		return nil, "", nil, fmt.Errorf("mongo connect: %w", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		_ = client.Disconnect(ctx)
		return nil, "", nil, fmt.Errorf("mongo ping: %w", err)
	}
	dbName := envOr("MONGODB_DATABASE", "closer_demo")
	store := NewMongoStore(client.Database(dbName))
	cleanup := func() { _ = client.Disconnect(ctx) }
	return store, workflowConfigDir(), cleanup, nil
}

// ConfigDir is resolved separately via workflowConfigDir; openers only need Store + cleanup.
func openMongoTaxonomyStore(ctx context.Context) (Store, func(), error) {
	store, _, cleanup, err := openMongoStore(ctx)
	return store, cleanup, err
}
