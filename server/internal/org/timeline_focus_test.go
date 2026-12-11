package org

import "testing"

func TestTimelineBoot(t *testing.T) {
	f := TimelineBoot()
	if !f.IsBoot() {
		t.Fatal("Boot should IsBoot")
	}
	if id, ok := f.InstanceID(); ok || id != "" {
		t.Fatalf("Boot InstanceID = (%q, %v)", id, ok)
	}
}

func TestTimelineInstance(t *testing.T) {
	f, err := TimelineInstance("T1")
	if err != nil {
		t.Fatalf("TimelineInstance: %v", err)
	}
	if f.IsBoot() {
		t.Fatal("Instance should not IsBoot")
	}
	id, ok := f.InstanceID()
	if !ok || id != "T1" {
		t.Fatalf("InstanceID = (%q, %v)", id, ok)
	}

	if _, err := TimelineInstance(""); err == nil {
		t.Fatal("blank TimelineInstance should err")
	}
	if _, err := TimelineInstance("  "); err == nil {
		t.Fatal("whitespace TimelineInstance should err")
	}
}

func TestResolveTimelineFocus(t *testing.T) {
	boot, err := ResolveTimelineFocus("")
	if err != nil {
		t.Fatalf("blank: %v", err)
	}
	if !boot.IsBoot() {
		t.Fatal("blank should resolve Boot")
	}

	bootWS, err := ResolveTimelineFocus("  ")
	if err != nil {
		t.Fatalf("whitespace: %v", err)
	}
	if !bootWS.IsBoot() {
		t.Fatal("whitespace should resolve Boot")
	}

	inst, err := ResolveTimelineFocus(" truck-a ")
	if err != nil {
		t.Fatalf("instance: %v", err)
	}
	id, ok := inst.InstanceID()
	if !ok || id != "truck-a" {
		t.Fatalf("resolved InstanceID = (%q, %v)", id, ok)
	}
	if inst.IsBoot() {
		t.Fatal("non-blank should not IsBoot")
	}
}

func TestTimelineBootPreview(t *testing.T) {
	f := TimelineBootPreview()
	if !f.IsBoot() || !f.IsBootPreview() {
		t.Fatal("BootPreview should IsBoot + IsBootPreview")
	}
	if TimelineBoot().IsBootPreview() {
		t.Fatal("Play Boot must not IsBootPreview")
	}
}

func TestResolveTimelineFocusWithPreview(t *testing.T) {
	preview, err := ResolveTimelineFocusWithPreview("", "1")
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if !preview.IsBootPreview() {
		t.Fatal("preview=1 blank instance → BootPreview")
	}

	play, err := ResolveTimelineFocusWithPreview("", "")
	if err != nil {
		t.Fatalf("play: %v", err)
	}
	if play.IsBootPreview() || !play.IsBoot() {
		t.Fatal("blank preview → Play Boot")
	}

	for _, raw := range []string{"true", "yes", "TRUE", "0", "preview"} {
		got, err := ResolveTimelineFocusWithPreview("", raw)
		if err != nil {
			t.Fatalf("%q: %v", raw, err)
		}
		if got.IsBootPreview() {
			t.Fatalf("%q must not BootPreview (contract is preview=1 only)", raw)
		}
	}

	inst, err := ResolveTimelineFocusWithPreview("T1", "1")
	if err != nil {
		t.Fatalf("instance+preview: %v", err)
	}
	id, ok := inst.InstanceID()
	if !ok || id != "T1" || inst.IsBootPreview() {
		t.Fatalf("instance wins over preview: %#v id=%q", inst, id)
	}
}
