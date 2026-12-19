package org

import (
	"reflect"
	"testing"
)

func TestTaskChromePaintNilWithoutServerRules(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := BuildTaskFormBundle(cfg, EmptyDomain(), ActionableTaskRef{JobID: "intake", TaskID: "register"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Chrome) == 0 {
		t.Fatal("register must carry readonly chrome")
	}
	for _, c := range bundle.Chrome {
		if c.Kind != chromeKindReadonly {
			t.Fatalf("chrome %q kind = %q, want only readonly", c.ID, c.Kind)
		}
	}
	if _, has := bundle.Bindings["chromeDisplay"]; has {
		t.Fatalf("chromeDisplay present without server-painted rules: %#v", bundle.Bindings["chromeDisplay"])
	}
	tc := taskChrome{cfg: cfg, rules: bundle.Chrome}
	if got, err := tc.paint(chromeSubject{bindings: map[string]any{}}); err != nil || got != nil {
		t.Fatalf("paint = %#v err=%v, want nil", got, err)
	}
}

func TestNumberingForTaskDraftMatchesBundle(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	domain := EmptyDomain()
	setCounter(&domain, "lot", "CO/2026-10-29", 2)
	bundle, err := BuildTaskFormBundle(cfg, domain, ActionableTaskRef{JobID: "intake", TaskID: "register"}, "")
	if err != nil {
		t.Fatal(err)
	}
	day, _ := bundle.Bindings["today"].(string)
	got, err := NumberingForTaskDraft(cfg, domain, "intake", "register", bundle.InitialData, day)
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Numbering == nil || !reflect.DeepEqual(got, bundle.Numbering) {
		t.Fatalf("NumberingForTaskDraft = %#v, bundle.Numbering = %#v", got, bundle.Numbering)
	}
}
