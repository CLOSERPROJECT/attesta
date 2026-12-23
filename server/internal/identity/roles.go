package identity

import (
	"hash/fnv"
	"slices"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/palette"
)

func DefaultPalette(raw string) string {
	normalized := strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(raw)), " "))
	if normalized == "" || len(palette.Keys) == 0 {
		return "red"
	}
	hasher := fnv.New32a()
	_, _ = hasher.Write([]byte(normalized))
	return palette.Keys[int(hasher.Sum32()%uint32(len(palette.Keys)))]
}

func rolePaletteKeyFromStyle(color, fallbackName string) string {
	trimmedColor := strings.TrimSpace(color)
	for _, key := range palette.Keys {
		if trimmedColor == "var(--role-"+key+"-bg)" {
			return key
		}
	}
	return DefaultPalette(fallbackName)
}

// PaletteKey is the colour a role is shown in. Roles stored before palettes
// hold only a CSS colour.
func (role Role) PaletteKey() string {
	if key := canonifySlug(role.Palette); key != "" {
		if palette.Valid(key) || key == palette.Fallback {
			return key
		}
	}
	if color := strings.TrimSpace(role.Color); color != "" {
		return rolePaletteKeyFromStyle(color, role.Name)
	}
	return palette.Fallback
}

func IsOrgAdminSlug(slug string) bool {
	slug = strings.TrimSpace(slug)
	return slug == "org-admin" || slug == "org_admin"
}

func PickableRoles(roles []Role) []Role {
	return slices.DeleteFunc(slices.Clone(roles), func(role Role) bool { return IsOrgAdminSlug(role.Slug) })
}

// IsDuplicateSlug reports whether a change of an Organization failed because its name or a
// role's gives a slug that is taken.
func IsDuplicateSlug(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return slices.ContainsFunc([]string{"slug already exists", "role already exists", "duplicate key"}, func(reason string) bool {
		return strings.Contains(message, reason)
	})
}
