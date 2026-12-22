package identity

import (
	"os"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/slug"
)

const defaultEndpoint = "http://appwrite/v1"

// Config names an Appwrite project and the key that may administer it.
type Config struct {
	Endpoint  string
	ProjectID string
	APIKey    string
}

// ConfigFromEnv reads APPWRITE_ENDPOINT, APPWRITE_PROJECT_ID and
// APPWRITE_API_KEY as they are, so that Missing can name the unset ones.
func ConfigFromEnv() Config {
	return Config{
		Endpoint:  os.Getenv("APPWRITE_ENDPOINT"),
		ProjectID: os.Getenv("APPWRITE_PROJECT_ID"),
		APIKey:    os.Getenv("APPWRITE_API_KEY"),
	}
}

func (c Config) EndpointOrDefault() string {
	if endpoint := strings.TrimSpace(c.Endpoint); endpoint != "" {
		return endpoint
	}
	return defaultEndpoint
}

// Missing lists the environment variables whose value is blank.
func (c Config) Missing() []string {
	var missing []string
	if strings.TrimSpace(c.Endpoint) == "" {
		missing = append(missing, "APPWRITE_ENDPOINT")
	}
	if strings.TrimSpace(c.ProjectID) == "" {
		missing = append(missing, "APPWRITE_PROJECT_ID")
	}
	if strings.TrimSpace(c.APIKey) == "" {
		missing = append(missing, "APPWRITE_API_KEY")
	}
	return missing
}

func canonifySlug(input string) string { return slug.From(input) }

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func orgAssetsBucket() string {
	bucket := strings.ToLower(strings.TrimSpace(envOr("APPWRITE_ORG_ASSETS_BUCKET", "org-assets")))
	if bucket == "" {
		return "org-assets"
	}
	return bucket
}
