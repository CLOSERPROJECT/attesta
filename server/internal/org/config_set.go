package org

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed fixtures/chains fixtures/feragame-config.yaml
var embeddedFixtures embed.FS

const (
	chainsDir       = "fixtures/chains"
	chainsOrgsFile  = "orgs.yaml"
	chainsDemoFile  = "demo.yaml"
	feragameFixture = "fixtures/feragame-config.yaml"
	// chainFileSep joins org and stream key in a Config file stem.
	chainFileSep = "--"
)

// SeedOrg is one org of the set as the demo identity seed creates it.
type SeedOrg struct {
	Slug string `yaml:"slug"`
	Name string `yaml:"name"`
}

// ConfigSet is every Org Config the seed puts, one per (org, stream).
type ConfigSet struct {
	Configs []OrgConfig
	// Files maps each Config to its source path, for error messages.
	Files map[Scope]string
	// Orgs is orgs.yaml: the orgs the demo identity seed creates.
	Orgs []SeedOrg
	// Builtin marks Configs whose org the demo fixture already provides
	// (Feragame), so orgs.yaml need not list them.
	Builtin map[Scope]bool
	// Demos are the chains' demo.yaml scripts, in file order.
	Demos []ChainDemo
}

// EmbeddedConfigSet is the Feragame fixture plus fixtures/chains/**.
func EmbeddedConfigSet() (ConfigSet, error) {
	chains, err := fs.Sub(embeddedFixtures, chainsDir)
	if err != nil {
		return ConfigSet{}, err
	}
	set, err := LoadOrgConfigSet(chains)
	if err != nil {
		return ConfigSet{}, err
	}
	raw, err := embeddedFixtures.ReadFile(feragameFixture)
	if err != nil {
		return ConfigSet{}, err
	}
	cfg, err := ParseOrgConfigYAML(raw)
	if err != nil {
		return ConfigSet{}, fmt.Errorf("%s: %w", feragameFixture, err)
	}
	scope, err := ScopeFromConfig(cfg)
	if err != nil {
		return ConfigSet{}, fmt.Errorf("%s: %w", feragameFixture, err)
	}
	if prior, dup := set.Files[scope]; dup {
		return ConfigSet{}, fmt.Errorf("%s and %s both define %s/%s", prior, feragameFixture, scope.Org, scope.Stream)
	}
	set.Configs = append(set.Configs, cfg)
	set.Files[scope] = feragameFixture
	set.Builtin = map[Scope]bool{scope: true}
	return set, nil
}

// LoadOrgConfigSet parses every Config file under fsys (orgs.yaml and the
// demo.yaml scripts are not Configs). Each file is one Org stream whose stem is <org>--<stream.key> and
// equals its `id`; a duplicate (org, stream) names both files.
func LoadOrgConfigSet(fsys fs.FS) (ConfigSet, error) {
	set := ConfigSet{Files: map[Scope]string{}}
	var problems []string
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		base := path.Base(p)
		if path.Ext(base) != ".yaml" {
			return nil
		}
		raw, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		if base == chainsDemoFile {
			demo, err := parseChainDemo(p, raw)
			if err != nil {
				problems = append(problems, err.Error())
				return nil
			}
			set.Demos = append(set.Demos, demo)
			return nil
		}
		if p == chainsOrgsFile {
			set.Orgs, err = parseSeedOrgs(raw)
			if err != nil {
				return fmt.Errorf("%s: %w", p, err)
			}
			return nil
		}
		cfg, err := ParseOrgConfigYAML(raw)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", p, err))
			return nil
		}
		scope, err := ScopeFromConfig(cfg)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", p, err))
			return nil
		}
		stem := strings.TrimSuffix(base, ".yaml")
		if want := scope.Org + chainFileSep + scope.Stream; stem != want || cfg.ID != want {
			problems = append(problems, fmt.Sprintf("%s: file stem and id must both be %q (stem %q, id %q)", p, want, stem, cfg.ID))
			return nil
		}
		if prior, dup := set.Files[scope]; dup {
			problems = append(problems, fmt.Sprintf("%s and %s both define %s/%s", prior, p, scope.Org, scope.Stream))
			return nil
		}
		set.Configs = append(set.Configs, cfg)
		set.Files[scope] = p
		return nil
	})
	if err != nil {
		return ConfigSet{}, err
	}
	if len(problems) > 0 {
		return ConfigSet{}, errors.New(strings.Join(problems, "; "))
	}
	sort.Slice(set.Configs, func(i, j int) bool {
		return set.Files[configScope(set.Configs[i])] < set.Files[configScope(set.Configs[j])]
	})
	return set, nil
}

func configScope(cfg OrgConfig) Scope {
	return Scope{Org: cfg.Org, Stream: cfg.Stream.Key}
}

func parseSeedOrgs(raw []byte) ([]SeedOrg, error) {
	var doc struct {
		Orgs []SeedOrg `yaml:"orgs"`
	}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return doc.Orgs, nil
}

var seedOrgSlugRE = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// ValidateChainSet is the set-level lint: what a single Config cannot know about
// its siblings (ADR-0025). It collects every problem rather than stopping at one,
// because a converter fixes them in one pass.
func ValidateChainSet(set ConfigSet) error {
	var problems []string
	add := func(scope Scope, format string, args ...any) {
		problems = append(problems, fmt.Sprintf("%s (%s/%s): %s", set.Files[scope], scope.Org, scope.Stream, fmt.Sprintf(format, args...)))
	}

	listed := map[string]bool{}
	for _, o := range set.Orgs {
		switch {
		case !seedOrgSlugRE.MatchString(o.Slug):
			problems = append(problems, fmt.Sprintf("orgs.yaml: slug %q is not a slug", o.Slug))
		case strings.TrimSpace(o.Name) == "":
			problems = append(problems, fmt.Sprintf("orgs.yaml: org %q needs a name", o.Slug))
		case listed[o.Slug]:
			problems = append(problems, fmt.Sprintf("orgs.yaml: org %q is listed twice", o.Slug))
		}
		listed[o.Slug] = true
	}

	byScope := map[Scope]OrgConfig{}
	for _, cfg := range set.Configs {
		byScope[configScope(cfg)] = cfg
	}

	gtinOwner := map[string]Scope{}
	for _, cfg := range set.Configs {
		scope := configScope(cfg)
		if !listed[scope.Org] && !set.Builtin[scope] {
			add(scope, "org %q is missing from orgs.yaml", scope.Org)
		}
		if err := LintTaskKeys(cfg); err != nil {
			add(scope, "%v", err)
		}
		if cfg.DPP != nil {
			if gtin, literal := literalGTIN(cfg.DPP.Identity.GTIN); literal {
				if err := checkGTIN(gtin); err != nil {
					add(scope, "dpp.identity.gtin: %v", err)
				} else {
					key := fmt.Sprintf("%014s", gtin)
					if other, taken := gtinOwner[key]; taken {
						add(scope, "dpp.identity.gtin %s is already used by %s/%s", gtin, other.Org, other.Stream)
					}
					gtinOwner[key] = scope
				}
			}
		}
		for _, kind := range cfg.Domain.sortedKinds() {
			spec := cfg.Domain.Entities[kind]
			for _, field := range sortedKeys(spec.Inputs) {
				for _, src := range spec.Inputs[field].From {
					where := fmt.Sprintf("domain.entities.%s.inputs.%s", kind, field)
					up, ok := byScope[Scope{Org: src.Org, Stream: src.Stream}]
					switch {
					case !ok:
						add(scope, "%s.from %s: no such Org stream in the set", where, src)
					case up.DPP == nil:
						add(scope, "%s.from %s: that stream issues no Passports (no dpp block)", where, src)
					case src.Kind != "" && src.Kind != up.DPP.Subject.Entity:
						add(scope, "%s.from %s: that stream's Passports are of kind %q", where, src, up.DPP.Subject.Entity)
					}
				}
			}
		}
	}

	if _, err := set.orgRoles(); err != nil {
		problems = append(problems, err.Error())
	}
	if len(problems) == 0 {
		return nil
	}
	slices.Sort(problems)
	return errors.New(strings.Join(problems, "\n"))
}

// literalGTIN returns the digits of an authored GTIN that is a constant: a
// quoted JSONata string literal or bare digits. Anything else is an expression
// and cannot be checked before runtime.
func literalGTIN(v any) (string, bool) {
	s, ok := v.(string)
	if !ok {
		return "", false
	}
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' && !strings.Contains(s[1:len(s)-1], `"`) {
		s = s[1 : len(s)-1]
	}
	if s == "" || strings.Trim(s, "0123456789") != "" {
		return "", false
	}
	return s, true
}

func checkGTIN(gtin string) error {
	switch len(gtin) {
	case 8, 12, 13, 14:
	default:
		return fmt.Errorf("%q must have 8, 12, 13 or 14 digits", gtin)
	}
	body, check := gtin[:len(gtin)-1], gtin[len(gtin)-1]-'0'
	if want := gs1CheckDigit(body); want != int(check) {
		return fmt.Errorf("%q has check digit %d, expected %d", gtin, check, want)
	}
	return nil
}

// gs1CheckDigit weights the body digits 3,1,3,... from the right.
func gs1CheckDigit(body string) int {
	sum := 0
	for i := 0; i < len(body); i++ {
		d := int(body[len(body)-1-i] - '0')
		if i%2 == 0 {
			d *= 3
		}
		sum += d
	}
	return (10 - sum%10) % 10
}

// OrgRoles is the union of role definitions across the Configs of org slug.
func (set ConfigSet) OrgRoles(slug string) []RoleDef {
	roles, _ := set.orgRoles()
	return roles[slug]
}

// orgRoles unions role definitions per org; one slug authored with two names or
// palettes is an error, because the org has a single role list.
func (set ConfigSet) orgRoles() (map[string][]RoleDef, error) {
	out := map[string][]RoleDef{}
	var problems []string
	for _, cfg := range set.Configs {
		defs := slices.Clone(cfg.RoleDefs)
		for _, slug := range cfg.Roles {
			if !slices.ContainsFunc(defs, func(d RoleDef) bool { return d.Slug == slug }) {
				defs = append(defs, RoleDef{Slug: slug, Name: slug})
			}
		}
		for _, def := range defs {
			i := slices.IndexFunc(out[cfg.Org], func(d RoleDef) bool { return d.Slug == def.Slug })
			if i < 0 {
				out[cfg.Org] = append(out[cfg.Org], def)
				continue
			}
			prior := out[cfg.Org][i]
			// A role named only by its slug (no authored `roles` row) defers to the authored one.
			if prior.Name == prior.Slug && prior.Palette == "" {
				out[cfg.Org][i] = def
				continue
			}
			if def.Name != def.Slug && def.Name != prior.Name || def.Palette != "" && def.Palette != prior.Palette {
				problems = append(problems, fmt.Sprintf("org %s: role %q is %+v in one Config and %+v in another", cfg.Org, def.Slug, prior, def))
			}
		}
	}
	if len(problems) > 0 {
		return out, errors.New(strings.Join(problems, "; "))
	}
	return out, nil
}
