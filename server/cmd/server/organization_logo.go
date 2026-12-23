package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

type organizationLogoUpload struct {
	Filename    string
	ContentType string
	Data        []byte
}

const (
	adminErrorLogoUploadSingle = "admin_error_logo_upload_single"
	adminErrorLogoEmpty        = "admin_error_logo_empty"
	adminErrorLogoInvalid      = "admin_error_logo_invalid"
	adminErrorLogoType         = "admin_error_logo_type"
)

func (s *Server) readOrganizationLogoUpload(r *http.Request) (*organizationLogoUpload, string) {
	if r.MultipartForm == nil {
		return nil, ""
	}
	files := r.MultipartForm.File["logo"]
	if len(files) == 0 {
		return nil, ""
	}
	if len(files) != 1 {
		return nil, adminErrorLogoUploadSingle
	}
	part := files[0]
	if part.Size <= 0 {
		return nil, adminErrorLogoEmpty
	}
	file, err := part.Open()
	if err != nil {
		return nil, adminErrorLogoInvalid
	}
	defer file.Close()

	contentType := strings.TrimSpace(part.Header.Get("Content-Type"))
	header := make([]byte, 512)
	count, readErr := io.ReadFull(file, header)
	switch {
	case readErr == nil:
	case errors.Is(readErr, io.EOF), errors.Is(readErr, io.ErrUnexpectedEOF):
	default:
		return nil, adminErrorLogoInvalid
	}
	sniffed := bytes.TrimSpace(header[:count])
	if len(sniffed) > 0 {
		detected := strings.TrimSpace(http.DetectContentType(sniffed))
		if detected != "" && detected != "application/octet-stream" {
			contentType = detected
		}
	}
	if contentType == "" || contentType == "application/octet-stream" {
		contentType = detectAttachmentContentType(part.Filename)
	}
	if !isAllowedOrganizationLogo(contentType, part.Filename) {
		return nil, adminErrorLogoType
	}
	data, err := io.ReadAll(io.MultiReader(bytes.NewReader(header[:count]), file))
	if err != nil {
		return nil, adminErrorLogoInvalid
	}
	return &organizationLogoUpload{
		Filename:    strings.TrimSpace(part.Filename),
		ContentType: contentType,
		Data:        data,
	}, ""
}

func isAllowedOrganizationLogo(contentType, filename string) bool {
	normalizedContentType := strings.ToLower(strings.TrimSpace(contentType))
	if idx := strings.Index(normalizedContentType, ";"); idx >= 0 {
		normalizedContentType = strings.TrimSpace(normalizedContentType[:idx])
	}
	switch normalizedContentType {
	case "image/png", "image/jpeg", "image/webp", "image/svg+xml":
		return true
	}
	switch strings.ToLower(strings.TrimSpace(filepath.Ext(filename))) {
	case ".png", ".jpg", ".jpeg", ".webp", ".svg":
		return true
	}
	return false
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

func (s organizationPages) Logo(w http.ResponseWriter, r *http.Request, admin access.OrgAdmin) {
	logoID := strings.Trim(r.PathValue("file"), "/")
	if logoID == "" {
		http.NotFound(w, r)
		return
	}
	if s.identity == nil {
		http.NotFound(w, r)
		return
	}
	org, err := s.identity.GetOrganizationBySlug(r.Context(), admin.User.OrgSlug)
	if err != nil || org == nil {
		if err != nil {
			page.LogError(r, err, "failed to load organization %s logo metadata", admin.User.OrgSlug)
		}
		http.NotFound(w, r)
		return
	}
	if strings.TrimSpace(org.LogoFileID) == "" || strings.TrimSpace(org.LogoFileID) != logoID {
		http.NotFound(w, r)
		return
	}
	logo, err := s.identity.GetOrganizationLogo(r.Context(), logoID)
	if err != nil {
		if !errors.Is(err, identity.ErrNotFound) {
			page.LogError(r, err, "failed to load organization logo %s", logoID)
		}
		http.NotFound(w, r)
		return
	}
	contentType := strings.TrimSpace(logo.ContentType)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	filename := sanitizeAttachmentFilename(logo.Filename)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", filename))
	_, _ = w.Write(logo.Data)
}

func (s organizationPages) PublicLogo(w http.ResponseWriter, r *http.Request) {
	orgSlug := strings.Trim(r.PathValue("slug"), "/")
	if orgSlug == "" || s.identity == nil {
		http.NotFound(w, r)
		return
	}
	org, err := s.identity.GetOrganizationBySlug(r.Context(), orgSlug)
	if err != nil || org == nil || strings.TrimSpace(org.LogoFileID) == "" {
		if err != nil && !errors.Is(err, identity.ErrNotFound) {
			page.LogError(r, err, "failed to load organization %s logo metadata", orgSlug)
		}
		http.NotFound(w, r)
		return
	}
	logo, err := s.identity.GetOrganizationLogo(r.Context(), strings.TrimSpace(org.LogoFileID))
	if err != nil {
		if !errors.Is(err, identity.ErrNotFound) {
			page.LogError(r, err, "failed to load organization %s logo", orgSlug)
		}
		http.NotFound(w, r)
		return
	}
	contentType := strings.TrimSpace(logo.ContentType)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	filename := sanitizeAttachmentFilename(logo.Filename)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", filename))
	_, _ = w.Write(logo.Data)
}
