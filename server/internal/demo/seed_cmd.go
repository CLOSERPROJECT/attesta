// Package demo fills a stack with the demo fixtures: organizations, people, taxonomy,
// Org Configs, demo work and the names of the public streams. It backs the prepare and
// seed commands; the server never calls it.
package demo

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

var seedUsage = fmt.Sprintf(`Usage: ./attesta seed [flags]

Demo fixture seed (identity + taxonomy + org + stream names by default).

Flags:
  --replace              Rewrite even when the empty-only marker org exists;
                         org Domain (+ passports) is wiped and rebuilt, and
                         the names of the public streams are written again.
  --feragame-config      Active Config for the fixture stream + wipe that
                         stream's Domain (+ passports) to empty.
                         No Appwrite. Always runs.
  --feragame-domain      Active Config + wipe and stage demo Domain on
                         the fixture stream (see --days). No Appwrite.
                         Always runs.
  --feragame-identity    Feragame Appwrite hard reset + Active Config + wipe
                         Domain to empty. Demo users land on /my. Skips
                         orgs 1–3. Always runs.
  --feragame-full        Feragame Appwrite hard reset + Active Config + wipe
                         and stage demo Domain. Skips orgs 1–3.
                         Always runs.
  --keep-domain          With --feragame-config or --feragame-identity only:
                         put Active Config for the stream and leave that
                         stream's Domain (+ passports) untouched. Rejected
                         with domain/full.
  --days N               Plant days of activity to stage (default %d), ending
                         on --to. 0 stages the small two-truck matrix instead
                         (--to/--rng ignored). Use --days 30 for a full month.
                         Valid with --feragame-domain, --feragame-full or
                         --replace.
  --to YYYY-MM-DD        Last plant day (Europe/Rome) to stage (default: today).
  --rng N                Seed of the simulated plan (default fixed, so equal
                         flags stage equal activity).
  --file PATH            Taxonomy seed file (default: config/categories.yaml).
  --help, -h             Show this help.

Feragame target flags are mutually exclusive. Domain wipe is the default for
Feragame paths unless --keep-domain is set on config/identity. Every seed that
runs SeedDemo also seeds the whole Org Config set (the Feragame fixture plus
fixtures/chains/): each Config becomes its stream's Active Config, and streams
of those orgs that left the set are dropped (Active Config, configs, Domain,
Passports). Orgs outside the set are never touched. The Feragame target flags
leave the other streams' Domains alone; --replace rewrites every stream's
Domain (+ Passports) to empty. The default seed also creates each fixtures/chains
org in Appwrite with a demo org admin <slug>@demo.attesta.test (password = email)
holding every role the org's Configs name. A chain's demo.yaml (a Commit script) is
then replayed through the normal Commit path when every stream it touches has no
Domain records or Passports; --replace or a new stack replays, a plain re-seed
that keeps Domain does not.

The default seed then names and publishes the demo streams of config/streams.yaml,
but only while no stream has a name; --replace first removes the names given at
/admin/streams. The Feragame target flags leave them alone.

A seed that stages Domain (empty-only, --replace, --feragame-domain,
--feragame-full) stages planned plant days (default %d).
--days 0 (only with --feragame-domain, --feragame-full or --replace) stages
the two-truck matrix.

Passports are signed with the test key that the server uses: PASSPORT_SIGNING_KEY, or
else the .env.signing of this checkout. The seed prints the name of the key, which
begins with the address of the server. A live key never signs demo Passports.

Examples:
  ./attesta seed
  ./attesta seed --replace
  ./attesta seed --feragame-config
  ./attesta seed --feragame-config --keep-domain
  ./attesta seed --feragame-domain
  ./attesta seed --feragame-domain --days 7
  ./attesta seed --feragame-domain --to 2026-11-30
  ./attesta seed --feragame-domain --days 0
  ./attesta seed --feragame-identity
  ./attesta seed --feragame-full

Local checkout: mise run seed -- <flags> (same flags after --).
`, org.DefaultSeedDays, org.DefaultSeedDays)

// Seed writes the demo fixtures. args are the flags of the seed command.
func Seed(ctx context.Context, args []string) error {
	if seedHelpFromArgs(args) {
		fmt.Print(seedUsage)
		return nil
	}
	target, err := seedTargetFromArgs(args)
	if err != nil {
		return err
	}
	keepDomain, err := seedKeepDomainFromArgs(args, target)
	if err != nil {
		return err
	}
	return runSeedSession(ctx, args, seedReplaceFromArgs(args), target, keepDomain, nil)
}

func seedReplaceFromArgs(args []string) bool {
	for _, arg := range args {
		if arg == "--replace" {
			return true
		}
	}
	return false
}

func seedHelpFromArgs(args []string) bool {
	for _, arg := range args {
		if arg == "--help" || arg == "-h" {
			return true
		}
	}
	return false
}

func seedKeepDomainFromArgs(args []string, target org.SeedTarget) (bool, error) {
	keep := false
	for _, arg := range args {
		if strings.TrimSpace(arg) == "--keep-domain" {
			keep = true
			break
		}
	}
	if !keep {
		return false, nil
	}
	switch target {
	case org.SeedTargetFeragameConfig, org.SeedTargetFeragameIdentity:
		return true, nil
	default:
		return false, fmt.Errorf("seed: --keep-domain is only valid with --feragame-config or --feragame-identity")
	}
}

// seedStagingFromArgs keeps "--days 0 means the matrix" here: it is CLI flag law,
// not staging law. Prepare passes nil args and gets the default window.
// Targets that never stage get the zero value, which SeedDemo ignores for them.
func seedStagingFromArgs(args []string, target org.SeedTarget, replace bool, now time.Time) (org.SeedStaging, error) {
	days, to, rng := org.DefaultSeedDays, now, org.DefaultSeedRNG
	given := false
	var toRaw, rngRaw string
	var hasTo, hasRNG bool
	for i := 0; i < len(args); i++ {
		name, value, hasValue := strings.Cut(strings.TrimSpace(args[i]), "=")
		switch name {
		case "--days", "--to", "--rng":
		default:
			continue
		}
		given = true
		if !hasValue {
			if i+1 >= len(args) {
				return org.SeedStaging{}, fmt.Errorf("seed: %s needs a value", name)
			}
			i++
			value = strings.TrimSpace(args[i])
		}
		switch name {
		case "--days":
			var err error
			days, err = strconv.Atoi(value)
			if err == nil && days < 0 {
				err = fmt.Errorf("must not be negative")
			}
			if err != nil {
				return org.SeedStaging{}, fmt.Errorf("seed: %s %q: %w", name, value, err)
			}
		case "--to":
			toRaw, hasTo = value, true
		case "--rng":
			rngRaw, hasRNG = value, true
		}
	}
	// --days 0 stages the matrix, so --to/--rng are accepted unparsed.
	if days > 0 {
		var err error
		if hasTo {
			if to, err = time.Parse(time.DateOnly, toRaw); err != nil {
				return org.SeedStaging{}, fmt.Errorf("seed: --to %q: %w", toRaw, err)
			}
		}
		if hasRNG {
			if rng, err = strconv.ParseUint(rngRaw, 10, 64); err != nil {
				return org.SeedStaging{}, fmt.Errorf("seed: --rng %q: %w", rngRaw, err)
			}
		}
	}
	explicit := target == org.SeedTargetFeragameDomain || target == org.SeedTargetFeragameFull ||
		(target == org.SeedTargetBoth && replace)
	if given && !explicit {
		return org.SeedStaging{}, fmt.Errorf("seed: --days/--to/--rng require --feragame-domain, --feragame-full or --replace")
	}
	if !explicit && target != org.SeedTargetBoth {
		return org.SeedStaging{}, nil
	}
	if days == 0 {
		return org.MatrixSeedStaging(), nil
	}
	return org.PlannedSeedStaging(days, to, rng)
}

func seedTargetFromArgs(args []string) (org.SeedTarget, error) {
	var found []org.SeedTarget
	for _, arg := range args {
		switch strings.TrimSpace(arg) {
		case "--feragame-config":
			found = append(found, org.SeedTargetFeragameConfig)
		case "--feragame-domain":
			found = append(found, org.SeedTargetFeragameDomain)
		case "--feragame-identity":
			found = append(found, org.SeedTargetFeragameIdentity)
		case "--feragame-full":
			found = append(found, org.SeedTargetFeragameFull)
		}
	}
	if len(found) > 1 {
		return org.SeedTargetBoth, fmt.Errorf("seed: Feragame target flags are mutually exclusive")
	}
	if len(found) == 1 {
		return found[0], nil
	}
	return org.SeedTargetBoth, nil
}
