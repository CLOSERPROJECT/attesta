package main

import (
	"mime"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/slug"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type Organization struct {
	ID               primitive.ObjectID
	Slug             string
	Name             string
	LogoAttachmentID string
	CreatedAt        time.Time
}

type Role struct {
	ID        primitive.ObjectID
	OrgID     primitive.ObjectID
	OrgSlug   string
	Slug      string
	Name      string
	Palette   string
	CreatedAt time.Time
}

func detectAttachmentContentType(filename string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == "" {
		return "application/octet-stream"
	}
	mimeType := mime.TypeByExtension(ext)
	if strings.TrimSpace(mimeType) == "" {
		return "application/octet-stream"
	}
	return mimeType
}

const maxIdentityRoleNameLen = 35

var nonIdentityRoleSlugPattern = regexp.MustCompile(`[^a-z0-9]+`)

func canonifyIdentityRoleSlug(input string) string {
	normalized := strings.ToLower(strings.TrimSpace(input))
	normalized = nonIdentityRoleSlugPattern.ReplaceAllString(normalized, "")
	if len(normalized) > maxIdentityRoleNameLen {
		normalized = normalized[:maxIdentityRoleNameLen]
	}
	return normalized
}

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
