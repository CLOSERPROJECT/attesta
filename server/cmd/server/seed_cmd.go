package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

const seedDefaultDays = 3

const seedUsage = `Usage: ./attesta seed [flags]

Demo fixture seed (identity + taxonomy + catalog + org by default).

Flags:
  --replace              Rewrite even when the empty-only marker org exists;
                         org Domain (+ passports) is wiped and rebuilt.
  --feragame-config      Active Config for the fixture stream + wipe that
                         stream's Domain (+ passports) to empty.
                         No Appwrite. Skips Formata. Always runs.
  --feragame-domain      Active Config + wipe and stage demo Domain on
                         the fixture stream (see --days). No Appwrite.
                         Skips Formata. Always runs.
  --feragame-identity    Feragame Appwrite hard reset + Active Config + wipe
                         Domain to empty. Demo users land on /my. Skips
                         Formata / orgs 1–3. Always runs.
  --feragame-full        Feragame Appwrite hard reset + Active Config + wipe
                         and stage demo Domain. Skips Formata / orgs 1–3.
                         Always runs.
  --keep-domain          With --feragame-config or --feragame-identity only:
                         put Active Config for the stream and leave that
                         stream's Domain (+ passports) untouched. Rejected
                         with domain/full.
  --days N               Plant days of activity to stage (default 3), ending
                         on --to. 0 stages the small two-truck matrix instead
                         (--to/--rng ignored). Use --days 30 for a full month.
                         Valid with --feragame-domain, --feragame-full or
                         --replace.
  --to YYYY-MM-DD        Last plant day (Europe/Rome) to stage (default: today).
  --rng N                Seed of the simulated plan (default fixed, so equal
                         flags stage equal activity).
  --file PATH            Taxonomy seed file (default: config/categories.yaml).
  --help, -h             Show this help.

Feragame scope flags are mutually exclusive. Domain wipe is the default for
Feragame paths unless --keep-domain is set on config/identity. Every seed that
runs SeedDemo also seeds the whole Org Config set (the Feragame fixture plus
fixtures/chains/): each Config becomes its stream's Active Config, and streams
of those orgs that left the set are dropped (Active Config, configs, Domain,
Passports). Orgs outside the set are never touched. The Feragame scope flags
leave the other streams' Domains alone; --replace rewrites every stream's
Domain (+ Passports) to empty. The default seed also creates each fixtures/chains
org in Appwrite with a demo org admin <slug>@demo.attesta.test (password = email)
holding every role the org's Configs name. A chain's demo.yaml (a Commit script) is
then replayed through the normal Commit path when every stream it touches has no
Domain records or Passports; --replace or a new stack replays, a plain re-seed
that keeps Domain does not.

A seed that stages Domain (empty-only, --replace, --feragame-domain,
--feragame-full) stages planned plant days via FeragameSeedPlan (default 3).
--days 0 (only with --feragame-domain, --feragame-full or --replace) stages
the two-truck matrix.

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
`

func runSeedCommand(ctx context.Context, args []string) error {
	if seedHelpFromArgs(args) {
		fmt.Print(seedUsage)
		return nil
	}
	scope, err := seedOrgScopeFromArgs(args)
	if err != nil {
		return err
	}
	keepDomain, err := seedKeepDomainFromArgs(args, scope)
	if err != nil {
		return err
	}
	return runSeedSession(ctx, args, seedReplaceFromArgs(args), scope, keepDomain, nil)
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

func seedKeepDomainFromArgs(args []string, scope org.SeedScope) (bool, error) {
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
	switch scope {
	case org.SeedScopeFeragameConfig, org.SeedScopeFeragameIdentity:
		return true, nil
	default:
		return false, fmt.Errorf("seed: --keep-domain is only valid with --feragame-config or --feragame-identity")
	}
}

// seedPlanFromArgs is the Domain plan a seed run stages: seedDefaultDays by
// default, matrix=true for --days 0, and nil/false when nothing is staged
// (config/identity scopes). Prepare passes nil args and gets the short default.
func seedPlanFromArgs(args []string, scope org.SeedScope, replace bool, now time.Time) (*org.FeragameSeedPlanParams, bool, error) {
	days, to, rng := seedDefaultDays, now, org.DefaultSeedRNG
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
				return nil, false, fmt.Errorf("seed: %s needs a value", name)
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
				return nil, false, fmt.Errorf("seed: %s %q: %w", name, value, err)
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
				return nil, false, fmt.Errorf("seed: --to %q: %w", toRaw, err)
			}
		}
		if hasRNG {
			if rng, err = strconv.ParseUint(rngRaw, 10, 64); err != nil {
				return nil, false, fmt.Errorf("seed: --rng %q: %w", rngRaw, err)
			}
		}
	}
	explicit := scope == org.SeedScopeFeragameDomain || scope == org.SeedScopeFeragameFull ||
		(scope == org.SeedScopeBoth && replace)
	if given && !explicit {
		return nil, false, fmt.Errorf("seed: --days/--to/--rng require --feragame-domain, --feragame-full or --replace")
	}
	if !explicit && scope != org.SeedScopeBoth {
		return nil, false, nil
	}
	if days == 0 {
		return nil, true, nil
	}
	plan, err := org.FeragameSeedPlan(days, to, rng)
	return plan, false, err
}

func seedOrgScopeFromArgs(args []string) (org.SeedScope, error) {
	var found []org.SeedScope
	for _, arg := range args {
		switch strings.TrimSpace(arg) {
		case "--feragame-config":
			found = append(found, org.SeedScopeFeragameConfig)
		case "--feragame-domain":
			found = append(found, org.SeedScopeFeragameDomain)
		case "--feragame-identity":
			found = append(found, org.SeedScopeFeragameIdentity)
		case "--feragame-full":
			found = append(found, org.SeedScopeFeragameFull)
		}
	}
	if len(found) > 1 {
		return org.SeedScopeBoth, fmt.Errorf("seed: Feragame scope flags are mutually exclusive")
	}
	if len(found) == 1 {
		return found[0], nil
	}
	return org.SeedScopeBoth, nil
}
