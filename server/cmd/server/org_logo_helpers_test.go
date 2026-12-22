package main

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

func organizationLogoRequest(t *testing.T, filename, contentType string, data []byte) *http.Request {
	t.Helper()
	_ = contentType

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("logo", filename)
	if err != nil {
		t.Fatalf("CreateFormFile error: %v", err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatalf("part.Write error: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("writer.Close error: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/my/organization/users", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if err := req.ParseMultipartForm(int64(body.Len())); err != nil {
		t.Fatalf("ParseMultipartForm error: %v", err)
	}
	return req
}

func TestReadOrganizationLogoUpload(t *testing.T) {
	server := &Server{}

	t.Run("accepts png upload", func(t *testing.T) {
		req := organizationLogoRequest(t, "logo.png", "", []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
		upload, errMsg := server.readOrganizationLogoUpload(req)
		if errMsg != "" {
			t.Fatalf("errMsg = %q", errMsg)
		}
		if upload == nil || upload.Filename != "logo.png" || upload.ContentType != "image/png" {
			t.Fatalf("upload = %#v", upload)
		}
	})

	t.Run("rejects unsupported file type", func(t *testing.T) {
		req := organizationLogoRequest(t, "logo.txt", "text/plain", []byte("plain text"))
		upload, errMsg := server.readOrganizationLogoUpload(req)
		if upload != nil {
			t.Fatalf("upload = %#v, want nil", upload)
		}
		if errMsg != adminErrorLogoType {
			t.Fatalf("errMsg = %q", errMsg)
		}
	})
}
