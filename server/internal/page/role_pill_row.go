package page

import "strings"

func RolePills(options []RoleOption, size string) RolePillRow {
	pills := make([]RolePill, 0, len(options))
	for _, opt := range options {
		label := strings.TrimSpace(opt.Name)
		if label == "" {
			label = strings.TrimSpace(opt.Slug)
		}
		if label == "" {
			continue
		}
		pills = append(pills, RolePill{
			Label:   label,
			Palette: strings.TrimSpace(opt.Palette),
		})
	}
	return RolePillRow{Pills: pills, Size: strings.TrimSpace(size)}
}

func SelectedRolePills(options []RoleOption, size string) RolePillRow {
	selected := make([]RoleOption, 0, len(options))
	for _, opt := range options {
		if opt.Selected {
			selected = append(selected, opt)
		}
	}
	return RolePills(selected, size)
}
