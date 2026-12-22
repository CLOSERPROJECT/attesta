package page

import (
	"cmp"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/slug"
)

// RoleOption is a role to pick, or one that somebody has or asks for.
type RoleOption struct {
	Slug     string
	Name     string
	Palette  string
	Selected bool
}

func roleOption(role identity.Role) RoleOption {
	return RoleOption{Slug: strings.TrimSpace(role.Slug), Name: strings.TrimSpace(role.Name), Palette: role.PaletteKey()}
}

// RoleOptions are the roles to pick from.
func RoleOptions(roles []identity.Role) []RoleOption {
	roles = identity.PickableRoles(roles)
	options := make([]RoleOption, 0, len(roles))
	for _, role := range roles {
		options = append(options, roleOption(role))
	}
	return options
}

// RoleOptionsFor are the roles that somebody has or asks for. One that the Organization no
// longer has shows its slug.
func RoleOptionsFor(slugs []string, roles []identity.Role) []RoleOption {
	bySlug := make(map[string]RoleOption, len(roles))
	for _, role := range roles {
		bySlug[slug.From(role.Slug)] = roleOption(role)
	}
	options := make([]RoleOption, 0, len(slugs))
	for _, asked := range slug.Unique(slugs) {
		option, known := bySlug[asked]
		switch {
		case known:
			option.Name = cmp.Or(option.Name, option.Slug)
		case identity.IsOrgAdminSlug(asked):
			option = RoleOption{Slug: asked, Name: "Org Admin"}
		default:
			option = RoleOption{Slug: asked, Name: asked}
		}
		options = append(options, option)
	}
	return options
}
