package main

import (
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/slug"
)

func canonifySlug(input string) string {
	return slug.From(input)
}

func canonifyOptionalSlug(input string) string {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return ""
	}
	return canonifySlug(trimmed)
}
