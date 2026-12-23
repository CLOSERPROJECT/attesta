package main

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func (s adminPages) Logo(w http.ResponseWriter, r *http.Request, _ access.PlatformAdmin) {
	logoID := strings.Trim(r.PathValue("file"), "/")
	if logoID == "" || s.identity == nil {
		http.NotFound(w, r)
		return
	}
	logo, err := s.identity.GetOrganizationLogo(r.Context(), logoID)
	if err != nil {
		if !errors.Is(err, identity.ErrNotFound) {
			page.LogError(r, err, "failed to load organization logo %s for platform admin", logoID)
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
