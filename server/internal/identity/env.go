package identity

import (
	"os"

	"github.com/CLOSERPROJECT/attesta/server/internal/slug"
)

func canonifySlug(input string) string { return slug.From(input) }

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
