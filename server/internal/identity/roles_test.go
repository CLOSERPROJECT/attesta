package identity

import (
	"errors"
	"slices"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/palette"
)

func TestResolveRolePalette(t *testing.T) {
	t.Run("palette set", func(t *testing.T) {
		got := Role{
			Slug:    "chemist",
			Name:    "Chemist",
			Palette: "emerald",
		}.PaletteKey()
		if got != "emerald" {
			t.Fatalf("palette set = %q, want emerald", got)
		}
	})

	t.Run("legacy color only", func(t *testing.T) {
		got := Role{
			Slug:  "chemist",
			Name:  "Chemist",
			Color: "var(--role-blue-bg)",
		}.PaletteKey()
		if got != "blue" {
			t.Fatalf("legacy color = %q, want blue", got)
		}
	})

	t.Run("unknown values", func(t *testing.T) {
		got := Role{
			Slug: "unknown",
			Name: "Unknown Role",
		}.PaletteKey()
		if got != "fallback" {
			t.Fatalf("unknown values = %q, want fallback", got)
		}
	})

	t.Run("invalid palette falls back to legacy", func(t *testing.T) {
		got := Role{
			Slug:    "chemist",
			Name:    "Chemist",
			Palette: "not-a-real-palette",
			Color:   "var(--role-blue-bg)",
		}.PaletteKey()
		if got != "blue" {
			t.Fatalf("invalid palette with legacy = %q, want blue", got)
		}
	})
}

func TestDefaultRolePaletteFromInput(t *testing.T) {
	if got := DefaultPalette(""); got != "red" {
		t.Fatalf("empty input palette = %q, want %q", got, "red")
	}

	paletteA := DefaultPalette("  Chief   Quality Officer ")
	paletteB := DefaultPalette("chief quality officer")
	if paletteA != paletteB {
		t.Fatalf("expected normalized input to produce same palette, got %q vs %q", paletteA, paletteB)
	}

	paletteSet := map[string]bool{}
	for _, key := range palette.Keys {
		paletteSet[key] = true
	}
	got := DefaultPalette("line leader")
	if !paletteSet[got] {
		t.Fatalf("derived palette %q is not part of configured palettes", got)
	}
}

func TestResolveRolePalettePaletteOnlyFixtures(t *testing.T) {
	cases := []struct {
		name    string
		role    Role
		palette string
	}{
		{
			name:    "palette only blue",
			role:    Role{Slug: "chemist", Name: "Chemist", Palette: "blue"},
			palette: "blue",
		},
		{
			name:    "palette only emerald",
			role:    Role{Slug: "chemist", Name: "Chemist", Palette: "emerald"},
			palette: "emerald",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.role.PaletteKey(); got != tc.palette {
				t.Fatalf("PaletteKey() = %q, want %q", got, tc.palette)
			}
		})
	}
}

func TestPickableRolesLeaveOutOrgAdmin(t *testing.T) {
	stored := []Role{{Slug: "org-admin"}, {Slug: "viewer"}, {Slug: " org_admin "}, {Slug: "org-administrator"}}
	got := PickableRoles(stored)
	if want := []Role{{Slug: "viewer"}, {Slug: "org-administrator"}}; !slices.Equal(got, want) {
		t.Fatalf("PickableRoles = %#v, want %#v", got, want)
	}
	if stored[0].Slug != "org-admin" || len(stored) != 4 {
		t.Fatalf("the stored roles changed: %#v", stored)
	}
}

func TestIsDuplicateSlug(t *testing.T) {
	if IsDuplicateSlug(nil) {
		t.Fatal("nil error should not be duplicate slug")
	}
	if !IsDuplicateSlug(errors.New("slug already exists")) {
		t.Fatal("expected slug already exists to match")
	}
	if !IsDuplicateSlug(errors.New("duplicate key")) {
		t.Fatal("expected duplicate key to match")
	}
	if IsDuplicateSlug(errors.New("boom")) {
		t.Fatal("unexpected duplicate slug match")
	}
}
