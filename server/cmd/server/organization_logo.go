package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func (s organizationPages) Logo(w http.ResponseWriter, r *http.Request, admin access.OrgAdmin) {
	fileID := strings.Trim(r.PathValue("file"), "/")
	if fileID == "" {
		http.NotFound(w, r)
		return
	}
	org, err := s.people.GetOrganizationBySlug(r.Context(), admin.User.OrgSlug)
	if err != nil || org == nil {
		page.LogError(r, err, "failed to load organization %s logo metadata", admin.User.OrgSlug)
		http.NotFound(w, r)
		return
	}
	if strings.TrimSpace(org.LogoFileID) != fileID {
		http.NotFound(w, r)
		return
	}
	s.writeLogo(w, r, fileID, "failed to load organization logo %s", fileID)
}

func (s organizationPages) PublicLogo(w http.ResponseWriter, r *http.Request) {
	orgSlug := strings.Trim(r.PathValue("slug"), "/")
	if orgSlug == "" {
		http.NotFound(w, r)
		return
	}
	org, err := s.people.GetOrganizationBySlug(r.Context(), orgSlug)
	if err != nil || org == nil || strings.TrimSpace(org.LogoFileID) == "" {
		if !errors.Is(err, identity.ErrNotFound) {
			page.LogError(r, err, "failed to load organization %s logo metadata", orgSlug)
		}
		http.NotFound(w, r)
		return
	}
	s.writeLogo(w, r, strings.TrimSpace(org.LogoFileID), "failed to load organization %s logo", orgSlug)
}

// AnyLogo shows the Platform Admin the logo of whatever Organization.
func (s organizationPages) AnyLogo(w http.ResponseWriter, r *http.Request, _ access.PlatformAdmin) {
	fileID := strings.Trim(r.PathValue("file"), "/")
	if fileID == "" {
		http.NotFound(w, r)
		return
	}
	s.writeLogo(w, r, fileID, "failed to load organization logo %s for platform admin", fileID)
}

// writeLogo answers 404 without a logo. message is for the log, when the reason is not that it does not exist.
func (s organizationPages) writeLogo(w http.ResponseWriter, r *http.Request, fileID, message string, args ...any) {
	logo, err := s.people.GetOrganizationLogo(r.Context(), fileID)
	if err != nil {
		if !errors.Is(err, identity.ErrNotFound) {
			page.LogError(r, err, message, args...)
		}
		http.NotFound(w, r)
		return
	}
	contentType := strings.TrimSpace(logo.ContentType)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", sanitizeAttachmentFilename(logo.Filename)))
	_, _ = w.Write(logo.Data)
}

func sanitizeAttachmentFilename(filename string) string {
	filename = strings.TrimSpace(filename)
	if filename == "" {
		return "attachment"
	}
	replacer := strings.NewReplacer(
		"\x00", "",
		"\r", "_",
		"\n", "_",
		"\\", "_",
		"/", "_",
		"\"", "",
	)
	filename = replacer.Replace(filename)
	if filename == "" {
		return "attachment"
	}
	return filename
}

// LogoForm is what a posted form says about a logo. The other fields are in the request.
type LogoForm struct {
	Multipart bool
	Logo      *identity.File // nil when the form brings none
	// LogoError is the message key for a logo that cannot be taken. It is no error of
	// ReadLogoForm, because a form may have more pressing faults, or an intent without logo.
	LogoError string
}

var ErrLogoTooLarge = errors.New("form with a logo is too large")

// ReadLogoForm parses the form of r. One with files may have ORG_LOGO_MAX_BYTES in all,
// and gives ErrLogoTooLarge beyond that.
func ReadLogoForm(w http.ResponseWriter, r *http.Request) (LogoForm, error) {
	contentType := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if !strings.HasPrefix(contentType, "multipart/form-data") {
		return LogoForm{}, r.ParseForm()
	}
	form := LogoForm{Multipart: true}
	r.Body = http.MaxBytesReader(w, r.Body, logoFormMaxBytes())
	err := r.ParseMultipartForm(1 << 20)
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) || errors.Is(err, multipart.ErrMessageTooLarge) {
		return form, ErrLogoTooLarge
	}
	if err != nil {
		return form, err
	}
	form.Logo, form.LogoError = readLogo(r)
	return form, nil
}

const (
	adminErrorLogoUploadSingle = "admin_error_logo_upload_single"
	adminErrorLogoEmpty        = "admin_error_logo_empty"
	adminErrorLogoInvalid      = "admin_error_logo_invalid"
	adminErrorLogoType         = "admin_error_logo_type"
)

// readLogo gives a message key for a logo that cannot be taken.
func readLogo(r *http.Request) (*identity.File, string) {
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
	return &identity.File{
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

func logoFormMaxBytes() int64 {
	const defaultMaxBytes = int64(5 * 1024 * 1024)
	raw := strings.TrimSpace(os.Getenv("ORG_LOGO_MAX_BYTES"))
	if raw == "" {
		return defaultMaxBytes
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return defaultMaxBytes
	}
	return value
}
