package streams

import (
	"slices"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

type scopeSet = map[org.Scope]bool

// sources lists, for each stage, the stages it takes Passports from.
type sources map[org.Scope][]org.Scope

func sourcesOf(links []org.PassportLink) sources {
	out := sources{}
	for _, l := range links {
		out[l.To] = append(out[l.To], l.From)
	}
	return out
}

// walkBack is start and every stage upstream of it, reached only through stages
// that enter accepts.
func (from sources) walkBack(start []org.Scope, enter func(org.Scope) bool) scopeSet {
	seen := scopeSet{}
	queue := slices.Clone(start)
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		if seen[next] || !enter(next) {
			continue
		}
		seen[next] = true
		queue = append(queue, from[next]...)
	}
	return seen
}

func anyStage(org.Scope) bool { return true }

// Upstream is, for each stage of among, itself and every stage it depends on, also
// through stages outside among.
func Upstream(links []org.PassportLink, among []org.Scope) map[org.Scope]scopeSet {
	from := sourcesOf(links)
	out := make(map[org.Scope]scopeSet, len(among))
	for _, s := range among {
		out[s] = from.walkBack([]org.Scope{s}, anyStage)
	}
	return out
}

// ends groups the stages of among that no other of them depends on, also through
// stages outside among. Stages that depend on each other are one end together,
// so a loop does not lose its end. Order follows among.
func ends(links []org.PassportLink, among []org.Scope) [][]org.Scope {
	up := Upstream(links, among)
	var out [][]org.Scope
	grouped := scopeSet{}
	for _, s := range among {
		if grouped[s] {
			continue
		}
		loop, taken := []org.Scope{}, false
		for _, other := range among {
			switch {
			case up[other][s] && up[s][other]:
				loop = append(loop, other)
				grouped[other] = true
			case up[other][s]:
				taken = true
			}
		}
		if !taken {
			out = append(out, loop)
		}
	}
	return out
}
