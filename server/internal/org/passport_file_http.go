package org

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
)

// PassportFiles opens to anyone the files that Passports make public (ADR-0027).
type PassportFiles struct {
	Files     FileStore
	Passports PassportReader
}

// Address is where a public file opens, below the Digital Link of a Passport that names it.
func (f PassportFile) Address(digitalLink string) string {
	return digitalLink + "/file/" + f.SHA256
}

// downloadName keeps the original file name out of a public answer: names of people sit in it.
func (f PassportFile) downloadName() string {
	return strings.NewReplacer("/", "-", `\`, "-").Replace(f.Label) + extensionByType[f.Type]
}

// Serve sends the file of a Passport that has this SHA-256. For a file that nobody may open here
// it returns ErrNotFound, whatever the reason, and writes nothing after any error.
func (p PassportFiles) Serve(w http.ResponseWriter, r *http.Request, rec DPPRecord, sha256 string) error {
	// Two files of a Passport can have the same content, and only one of them be public.
	for _, file := range rec.Files {
		if !file.Public || file.SHA256 != sha256 {
			continue
		}
		upload, err := p.open(r.Context(), rec, file)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		upload.Name = file.downloadName()
		// Not kept by caches: a file that had to be deleted must be gone at once.
		return serveFile(w, r, p.Files, upload, "no-store")
	}
	return ErrNotFound
}

func (p PassportFiles) open(ctx context.Context, rec DPPRecord, file PassportFile) (Upload, error) {
	upload, err := p.Files.Get(ctx, file.FileID)
	if err != nil {
		return Upload{}, err
	}
	if upload.SHA256 != file.SHA256 {
		return Upload{}, ErrNotFound
	}
	return upload, p.madePublicByItsOwner(ctx, rec, upload)
}

// madePublicByItsOwner follows the file through the inputs of rec, back to a Passport of the
// Stage that took it. Each Passport on the way must make it public itself.
func (p PassportFiles) madePublicByItsOwner(ctx context.Context, rec DPPRecord, upload Upload) error {
	seen := map[PassportKey]bool{}
	for next := []DPPRecord{rec}; len(next) > 0; next = next[1:] {
		rec := next[0]
		if !slices.ContainsFunc(rec.Files, func(f PassportFile) bool { return f.Public && f.FileID == upload.ID }) {
			continue
		}
		if upload.scope() == (Scope{Org: rec.Org, Stream: rec.Stream}) {
			return nil
		}
		for _, input := range rec.Inputs {
			key := PassportKey{input.Org, input.Stream, input.SubjectID}
			if seen[key] {
				continue
			}
			seen[key] = true
			source, err := p.Passports.Get(ctx, Scope{Org: input.Org, Stream: input.Stream}, input.SubjectID)
			if errors.Is(err, ErrNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			next = append(next, source)
		}
	}
	return ErrNotFound
}
