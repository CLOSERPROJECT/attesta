package org

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestUpcomingOnStartedLotHasHrefAndMayHydrate(t *testing.T) {
	c, domains, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID, loadID, _ := commitIntakeThroughLotsClosed(t, c)
	_ = commitFirstWeigh(t, c, loadID)

	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	domain, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	op := OperatorIdentity{UserID: "log", Org: "feragame", Roles: []string{"logistic", "line", "administration"}}
	view := BuildOrgTimelineView(cfg, domain, op, "pv-recovery", mustTimelineInstance(t, truckID))

	var upcoming []TimelineSubstepDTO
	for _, step := range view.Steps {
		for _, sub := range step.Substeps {
			if sub.Status == string(TaskStatusUpcoming) {
				upcoming = append(upcoming, sub)
			}
		}
		for _, row := range step.Rows {
			for _, sub := range row.Substeps {
				if sub.Status == string(TaskStatusUpcoming) {
					upcoming = append(upcoming, sub)
				}
			}
		}
	}
	if len(upcoming) == 0 {
		t.Fatal("expected at least one upcoming substep after startLot")
	}

	hydrated := 0
	for _, sub := range upcoming {
		if strings.TrimSpace(sub.Href) == "" {
			t.Fatalf("upcoming %s on started instance missing href (got empty)", sub.SubstepID)
		}
		jobID, taskID, ok := strings.Cut(sub.SubstepID, ".")
		if !ok {
			t.Fatalf("bad substep id %q", sub.SubstepID)
		}
		ji := loadID
		if jobID == "intake" {
			ji = truckID
		}
		bundle, err := loader.LoadTaskBundleForStreamInstance(t.Context(), FeragameScope(), op, jobID, taskID, ji, truckID)
		if err != nil {
			t.Fatalf("upcoming %s href=%q hydrate: %v", sub.SubstepID, sub.Href, err)
		}
		if bundle == nil || bundle.TaskID != taskID {
			t.Fatalf("upcoming %s bundle = %#v", sub.SubstepID, bundle)
		}
		hydrated++
	}
	if hydrated == 0 {
		t.Fatal("expected to hydrate at least one upcoming form")
	}
}

func TestProvisionalUpcomingNonStartHasSeededHrefAndMayHydrate(t *testing.T) {
	cfg := OrgConfig{
		Stream: &StreamConfig{
			Key: "pv-recovery",
			Steps: []StreamStep{
				{Job: "lot_processing", Each: &StreamEach{Kind: "lot"}},
			},
		},
		Jobs: OrderedObject{
			Keys: []string{"lot_processing"},
			Values: map[string]any{
				"lot_processing": Job{
					Title:      "Lavorazione",
					InstanceID: "$.lotId",
					Tasks: []TaskConfig{
						{"id": "startLot", "title": "Apri lotto", "roles": []any{"logistic"}},
						{"id": "weigh", "title": "Pesa", "submit": "many", "roles": []any{"logistic"}},
					},
				},
			},
		},
	}
	domain := EmptyDomain()
	timeline := StreamTimeline{Steps: []StreamTimelineStep{{
		JobID: "lot_processing", Title: "Lavorazione",
		Rows: []StreamTimelineRow{{
			ID: "L-wait", Label: "Lotto L-wait",
			Tasks: []StreamTimelineTask{
				{ID: "startLot", Title: "Apri lotto", State: TaskStatusTodo},
				{ID: "weigh", Title: "Pesa", State: TaskStatusUpcoming},
			},
		}},
	}}}
	hrefs := TimelineHrefPolicyFromFocus("pv-recovery", mustTimelineInstance(t, "T1"))
	steps := BuildOrgTimelineSteps(cfg, domain, timeline, hrefs, "", []string{"logistic"})
	weigh := steps[0].Rows[0].Substeps[1]
	if weigh.Status != string(TaskStatusUpcoming) {
		t.Fatalf("status = %q", weigh.Status)
	}
	wantHref := "/app/pv-recovery/i/T1/lot_processing/new/weigh?seed.lotId=L-wait"
	if weigh.Href != wantHref {
		t.Fatalf("provisional non-start href = %q, want %q", weigh.Href, wantHref)
	}

	wl := Worklist{Jobs: []WorklistJob{{
		JobID:    "lot_processing",
		CanStart: true,
		TaskIDs:  []string{"startLot", "weigh"},
		Tasks: []WorklistTask{
			{ID: "startLot", Roles: []string{"logistic"}},
			{ID: "weigh", Roles: []string{"logistic"}},
		},
	}}}
	ref := ActionableTaskRef{JobID: "lot_processing", TaskID: "weigh", JobInstanceID: "new", StreamInstanceID: "T1"}
	if !ViewerMayMountTask(cfg, wl, ref, []string{"logistic"}) {
		t.Fatal("role-eligible provisional non-start must mount")
	}
	if !ViewerMayMountTask(cfg, wl, ref, []string{"line"}) {
		t.Fatal("wrong role must mount provisional non-start")
	}

	bundle, err := BuildTaskFormBundle(cfg, domain, ActionableTaskRef{
		JobID: "lot_processing", TaskID: "weigh", JobInstanceID: "",
		StreamInstanceID: "T1",
	}, "")
	if err != nil {
		t.Fatalf("hydrate provisional weigh: %v", err)
	}
	if bundle == nil || bundle.TaskID != "weigh" {
		t.Fatalf("bundle = %#v", bundle)
	}
}

func TestProvisionalUpcomingNonStartHydrateViaLoader(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID, loadID, _ := commitIntakeThroughLotsClosed(t, c)
	_ = loadID

	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	op := OperatorIdentity{UserID: "log", Org: "feragame", Roles: []string{"logistic", "line", "administration"}}
	domain, err := c.Domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	view := BuildOrgTimelineView(cfg, domain, op, "pv-recovery", mustTimelineInstance(t, truckID))

	var provisionalLocked []TimelineSubstepDTO
	for _, step := range view.Steps {
		for _, row := range step.Rows {
			if orgJobInstanceExists(domain, "lot_processing", row.ID) {
				continue
			}
			for _, sub := range row.Substeps {
				if sub.Status == string(TaskStatusUpcoming) && strings.TrimSpace(sub.Href) != "" {
					provisionalLocked = append(provisionalLocked, sub)
				}
			}
		}
	}
	if len(provisionalLocked) == 0 {
		t.Fatal("expected provisional upcoming non-start with href before startLot")
	}

	for _, sub := range provisionalLocked {
		jobID, taskID, ok := strings.Cut(sub.SubstepID, ".")
		if !ok {
			t.Fatalf("bad substep id %q", sub.SubstepID)
		}
		if taskID == "startLot" {
			continue
		}
		bundle, err := loader.LoadTaskBundleForStreamInstance(
			t.Context(), FeragameScope(), op, jobID, taskID, "new", truckID,
		)
		if err != nil {
			t.Fatalf("provisional upcoming %s href=%q hydrate: %v", sub.SubstepID, sub.Href, err)
		}
		if bundle == nil || bundle.TaskID != taskID {
			t.Fatalf("provisional upcoming %s bundle = %#v", sub.SubstepID, bundle)
		}
	}
}

func TestProvisionalWeighBundleOmitsEmptyEnum(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := BuildTaskFormBundle(cfg, EmptyDomain(), ActionableTaskRef{
		JobID: "lot_processing", TaskID: "weigh", JobInstanceID: "",
		StreamInstanceID: "T1",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	props, _ := bundle.Schema["properties"].(map[string]any)
	pallet, _ := props["palletId"].(map[string]any)
	if pallet == nil {
		t.Fatal("palletId property missing")
	}
	if _, has := pallet["enum"]; has {
		t.Fatalf("empty enumReads must omit enum (Ajv rejects []), got %#v", pallet["enum"])
	}
	raw, err := json.Marshal(bundle.Schema)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"enum":[]`) || strings.Contains(string(raw), `"enum":null`) {
		t.Fatalf("marshaled schema must not contain empty/null enum: %s", raw)
	}
	if strings.Contains(string(raw), noChoicesKeyword) {
		t.Fatalf("the form got a Commit's own keyword: %s", raw)
	}
}
