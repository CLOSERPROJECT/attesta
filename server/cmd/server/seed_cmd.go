package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

const seedDefaultDays = 30

const seedUsage = `Usage: attesta seed [flags]

Demo fixture seed (identity + taxonomy + catalog + org by default).

Flags:
  --replace              Rewrite even when the empty-only marker org exists;
                         org Domain (+ passports) is wiped and rebuilt.
  --feragame-config      Active Config for the fixture stream + wipe that
                         stream's Domain (+ passports) to empty.
                         No Appwrite. Skips Formata. Always runs.
  --feragame-domain      Active Config + wipe and stage demo Domain on
                         the fixture stream (a month, see --days). No
                         Appwrite. Skips Formata. Always runs.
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
  --days N               Plant days of activity to stage (default 30), ending
                         on --to. 0 stages the small two-truck matrix instead.
                         Valid with --feragame-domain, --feragame-full or
                         --replace.
  --to YYYY-MM-DD        Last plant day (Europe/Rome) to stage (default: today).
  --rng N                Seed of the simulated month (default fixed, so equal
                         flags stage equal activity).
  --file PATH            Taxonomy seed file (default: config/categories.yaml).
  --help, -h             Show this help.

Feragame scope flags are mutually exclusive. Domain wipe is the default for
Feragame paths unless --keep-domain is set on config/identity. Every seed that
runs SeedDemo also drops retired stream keys under the Feragame fixture org
(Active Config, configs, Domain) so renamed-fixture orphans do not linger.

A seed that stages Domain (empty-only, --replace, --feragame-domain,
--feragame-full) stages a month of activity. --days 0 (only with
--feragame-domain, --feragame-full or --replace) stages the two-truck matrix.

Examples:
  mise run seed
  mise run seed -- --replace
  mise run seed -- --feragame-config
  mise run seed -- --feragame-config --keep-domain
  mise run seed -- --feragame-domain
  mise run seed -- --feragame-domain --days 7
  mise run seed -- --feragame-domain --to 2026-11-30
  mise run seed -- --feragame-domain --days 0
  mise run seed -- --feragame-identity
  mise run seed -- --feragame-full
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

// seedPlanFromArgs is the Domain plan a seed run stages: the month by default,
// nil (two-truck matrix) for --days 0 or when nothing is staged. Prepare passes
// nil args and gets the default.
func seedPlanFromArgs(args []string, scope org.SeedScope, replace bool, now time.Time) (*org.FeragameSeedPlanParams, error) {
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
				return nil, fmt.Errorf("seed: %s needs a value", name)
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
				return nil, fmt.Errorf("seed: %s %q: %w", name, value, err)
			}
		case "--to":
			toRaw, hasTo = value, true
		case "--rng":
			rngRaw, hasRNG = value, true
		}
	}
	// --days 0 stages no month, so --to/--rng are accepted unparsed.
	if days > 0 {
		var err error
		if hasTo {
			if to, err = time.Parse(time.DateOnly, toRaw); err != nil {
				return nil, fmt.Errorf("seed: --to %q: %w", toRaw, err)
			}
		}
		if hasRNG {
			if rng, err = strconv.ParseUint(rngRaw, 10, 64); err != nil {
				return nil, fmt.Errorf("seed: --rng %q: %w", rngRaw, err)
			}
		}
	}
	explicit := scope == org.SeedScopeFeragameDomain || scope == org.SeedScopeFeragameFull ||
		(scope == org.SeedScopeBoth && replace)
	if given && !explicit {
		return nil, fmt.Errorf("seed: --days/--to/--rng require --feragame-domain, --feragame-full or --replace")
	}
	if !explicit && scope != org.SeedScopeBoth {
		return nil, nil
	}
	return org.FeragameSeedPlan(days, to, rng)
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
