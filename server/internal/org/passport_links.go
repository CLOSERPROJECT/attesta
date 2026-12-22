package org

// PassportLink says that To declares a Passport input which From can supply.
type PassportLink struct{ From, To Scope }

// BrokenPassportReason is why no Passport can ever fill a declared source.
type BrokenPassportReason string

const (
	SourceMissing           BrokenPassportReason = "missing"
	SourceIssuesNoPassports BrokenPassportReason = "no-passports"
	SourceIssuesOtherKind   BrokenPassportReason = "other-kind"
)

// BrokenPassportLink is one declared source, on input Field of entity Kind of To,
// that ADR-0025 lets a Config name although nothing can come from it.
type BrokenPassportLink struct {
	Source PassportSource
	To     Scope
	Kind   string
	Field  string
	Reason BrokenPassportReason
	// IssuedKind is set only for SourceIssuesOtherKind.
	IssuedKind string
}

// PassportLinks reads the Passport inputs the Configs declare. Links hold each
// (From, To) once however many inputs repeat it, and include a Config that takes
// its own Passports. Both results follow the order of configs.
func PassportLinks(configs []OrgConfig) ([]PassportLink, []BrokenPassportLink) {
	byScope := map[Scope]OrgConfig{}
	for _, cfg := range configs {
		byScope[configScope(cfg)] = cfg
	}
	var links []PassportLink
	var broken []BrokenPassportLink
	seen := map[PassportLink]bool{}
	for _, cfg := range configs {
		to := configScope(cfg)
		for _, kind := range cfg.Domain.sortedKinds() {
			inputs := cfg.Domain.Entities[kind].Inputs
			for _, field := range sortedKeys(inputs) {
				for _, src := range inputs[field].From {
					from := Scope{Org: src.Org, Stream: src.Stream}
					up, found := byScope[from]
					miss := BrokenPassportLink{Source: src, To: to, Kind: kind, Field: field}
					switch {
					case !found:
						miss.Reason = SourceMissing
					case up.DPP == nil:
						miss.Reason = SourceIssuesNoPassports
					case src.Kind != "" && src.Kind != up.DPP.Subject.Entity:
						miss.Reason, miss.IssuedKind = SourceIssuesOtherKind, up.DPP.Subject.Entity
					default:
						if link := (PassportLink{From: from, To: to}); !seen[link] {
							seen[link] = true
							links = append(links, link)
						}
						continue
					}
					broken = append(broken, miss)
				}
			}
		}
	}
	return links, broken
}
