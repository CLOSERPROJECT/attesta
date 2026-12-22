package identity

import (
	"hash/fnv"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/palette"
)

func DefaultRolePaletteFromInput(raw string) string {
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
	return DefaultRolePaletteFromInput(fallbackName)
}

func ResolveRolePalette(role Role) string {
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
