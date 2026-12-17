package org

import (
	"testing"
)

// Living All Roles on a truck board must stamp forMyRole on logistic/line Tasks
// (Show-all off still shows them; Show-all is for other-role viewers).
func TestAllRolesTruckTimelineForMyRoleIncludesLogisticAndLine(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	cfg, err := SeedDemo(t.Context(), domains, configs, SeedOptions{WipeDomain: true})
	if err != nil {
		t.Fatal(err)
	}
	domain, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}

	summaries := ListStreamInstances(cfg, domain, FixtureAllRolesOp())
	if len(summaries) == 0 {
		t.Fatal("no open truck instances")
	}
	focus, err := TimelineInstance(summaries[0].ID)
	if err != nil {
		t.Fatal(err)
	}

	view := BuildOrgTimelineView(cfg, domain, FixtureAllRolesOp(), "pv-recovery", focus)
	adminOnly := BuildOrgTimelineView(cfg, domain, OperatorIdentity{
		UserID: "admin-only", Org: "feragame", Roles: []string{"administration"},
	}, "pv-recovery", focus)

	type hit struct {
		id, role string
		mine     bool
	}
	collect := func(v TimelineView) []hit {
		var out []hit
		for _, step := range v.Steps {
			subs := append([]TimelineSubstepDTO{}, step.Substeps...)
			for _, row := range step.Rows {
				subs = append(subs, row.Substeps...)
			}
			for _, sub := range subs {
				role := ""
				if len(sub.RoleBadges) > 0 {
					role = sub.RoleBadges[0].ID
				}
				out = append(out, hit{id: sub.SubstepID, role: role, mine: sub.ForMyRole})
			}
		}
		return out
	}

	allHits := collect(view)
	sawLogistic, sawLine := false, false
	for _, h := range allHits {
		switch h.role {
		case "logistic":
			sawLogistic = true
			if !h.mine {
				t.Fatalf("all-roles viewer: %s forMyRole=false, want true", h.id)
			}
		case "line":
			sawLine = true
			if !h.mine {
				t.Fatalf("all-roles viewer: %s forMyRole=false, want true", h.id)
			}
		}
	}
	if !sawLogistic || !sawLine {
		t.Fatalf("all-roles truck timeline missing logistic/line cards (logistic=%v line=%v)", sawLogistic, sawLine)
	}

	sawOther := false
	for _, h := range collect(adminOnly) {
		if h.role == "logistic" || h.role == "line" {
			sawOther = true
			if h.mine {
				t.Fatalf("admin-only viewer: %s role=%s forMyRole=true, want false", h.id, h.role)
			}
		}
	}
	if !sawOther {
		t.Fatal("admin-only truck timeline missing logistic/line cards to compare forMyRole")
	}
}
