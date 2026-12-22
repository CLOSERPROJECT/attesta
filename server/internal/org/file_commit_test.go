package org

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func fileRef(id any) map[string]any { return map[string]any{"fileId": id} }

func wantCommitError(t *testing.T, err error, code RefusalCode, message string) {
	t.Helper()
	var ce *Refusal
	status := http.StatusBadRequest
	if code == CodeFileTaken || code == CodeDataChanged {
		status = http.StatusConflict
	}
	if !errors.As(err, &ce) || ce.Code != code || ce.status != status || !strings.Contains(ce.Message, message) {
		t.Fatalf("err = %v, want %s (%d) with %q", err, code, status, message)
	}
}

func (h *fileHarness) submissions() []Submission {
	h.t.Helper()
	d, err := h.domains.GetOpen(h.t.Context(), fileScope)
	if err != nil {
		h.t.Fatal(err)
	}
	return d.Submissions
}

// eachFileHarness runs a test on both kinds of stores; Mongo only when one is up.
func eachFileHarness(t *testing.T, run func(t *testing.T, h *fileHarness)) {
	t.Run("memory", func(t *testing.T) { run(t, newFileHarness(t)) })
	t.Run("mongo", func(t *testing.T) {
		db := fileStoreTestDB(t)
		run(t, newFileHarnessOn(t, NewMongoDomainStore(db), NewMongoFileStore(db)))
	})
}

func TestCommitTakesItsFiles(t *testing.T) {
	eachFileHarness(t, func(t *testing.T, h *fileHarness) {
		job := h.open("J1")
		photo := h.upload(fileInspect, "inspect", job, "photo", "p.png", pngHead)
		plan := h.upload(fileInspect, "inspect", job, "site.plan", "plan.pdf", pdfHead)
		heat := h.upload(fileInspect, "inspect", job, "panels[].thermography", "h.jpg", jpegHead)
		report := h.upload(fileInspect, "inspect", job, "panels[].reports", "r.pdf", pdfHead)
		sent := map[string]any{
			// Only the id counts.
			"photo":  map[string]any{"fileId": photo["fileId"], "name": "evil.html", "type": "text/html", "size": 1.0, "sha256": "0", "extra": true},
			"site":   map[string]any{"plan": fileRef(plan["fileId"])},
			"panels": []any{map[string]any{"panelId": "P1", "thermography": fileRef(heat["fileId"]), "reports": []any{fileRef(report["fileId"])}}},
			"note":   "ok",
		}
		before, _ := json.Marshal(sent)
		if _, err := h.commit(fileInspect, "inspect", job, sent); err != nil {
			t.Fatal(err)
		}
		if after, _ := json.Marshal(sent); !bytes.Equal(before, after) {
			t.Fatalf("the request was changed: %s", after)
		}
		d, err := h.domains.GetOpen(t.Context(), fileScope)
		if err != nil {
			t.Fatal(err)
		}
		sub := d.Submissions[len(d.Submissions)-1]
		wantFacts := map[string]any{
			"photo": photo, "site": map[string]any{"plan": plan}, "note": "ok",
			"panels": []any{map[string]any{"panelId": "P1", "thermography": heat, "reports": []any{report}}},
		}
		if !reflect.DeepEqual(sub.Facts, wantFacts) {
			t.Errorf("facts = %v, want %v", sub.Facts, wantFacts)
		}
		if want := []string{heat["fileId"].(string), report["fileId"].(string), photo["fileId"].(string), plan["fileId"].(string)}; len(sub.Files) != len(want) || !sameIDs(sub.Files, want) {
			t.Errorf("files = %v, want %v", sub.Files, want)
		}
		if got := d.Entities["panel"][job+".P1"]["thermography"]; !reflect.DeepEqual(got, heat) {
			t.Errorf("the entity holds %v", got)
		}
	})
}

func sameIDs(a, b []string) bool {
	seen := map[string]bool{}
	for _, id := range a {
		seen[id] = true
	}
	for _, id := range b {
		if !seen[id] {
			return false
		}
	}
	return len(seen) == len(b)
}

func TestCommitRefusesAFileItMayNotTake(t *testing.T) {
	h := newFileHarness(t)
	job := h.open("J1")
	photo := func() map[string]any { return h.upload(fileInspect, "inspect", job, "photo", "p.png", pngHead) }
	mine := photo()
	approvePhoto := h.upload(fileInspect, "approve", job, "photo", "p.png", pngHead)
	report := h.upload(fileInspect, "inspect", job, "reports", "r.pdf", pdfHead)
	report2 := h.upload(fileInspect, "inspect", job, "reports", "r.pdf", pdfHead)
	report3 := h.upload(fileInspect, "inspect", job, "reports", "r.pdf", pdfHead)

	save := func(edit func(u *Upload)) map[string]any {
		u, err := h.files.Get(t.Context(), mine["fileId"].(string))
		if err != nil {
			t.Fatal(err)
		}
		edit(&u)
		u, err = h.files.Save(t.Context(), u, strings.NewReader("x"), 1<<20, nil)
		if err != nil {
			t.Fatal(err)
		}
		return fileRef(u.ID)
	}
	const gone, missing = "Photo: this file is no longer available. Upload it again.", "Photo: a file is required."
	for _, tc := range []struct {
		name  string
		value map[string]any
		code  RefusalCode
		want  string
	}{
		{"someone else's", map[string]any{"photo": save(func(u *Upload) { u.UserID = "eve" })}, CodeFileUnavailable, gone},
		{"of another Organization", map[string]any{"photo": save(func(u *Upload) { u.Org = "globex" })}, CodeFileUnavailable, gone},
		{"of another stream", map[string]any{"photo": save(func(u *Upload) { u.Stream = "other" })}, CodeFileUnavailable, gone},
		{"of another Job", map[string]any{"photo": save(func(u *Upload) { u.JobID = "other" })}, CodeFileUnavailable, gone},
		{"for another Job instance", map[string]any{"photo": h.upload(fileInspect, "inspect", h.open("J2"), "photo", "p.png", pngHead)}, CodeFileUnavailable, gone},
		{"for a start", map[string]any{"photo": save(func(u *Upload) { u.JobInstanceID = "" })}, CodeFileUnavailable, gone},
		{"for another Task", map[string]any{"photo": approvePhoto}, CodeFileUnavailable, gone},
		{"for another field", map[string]any{"photo": report}, CodeFileUnavailable, gone},
		{"unknown", map[string]any{"photo": fileRef(strings.Repeat("0", 32))}, CodeFileUnavailable, gone},
		{"not an id", map[string]any{"photo": fileRef("../x")}, CodeFileUnavailable, gone},
		{"expired", map[string]any{"photo": save(func(u *Upload) { u.UploadedAt = fileClock.Add(-uploadUsableFor - time.Second) })}, CodeFileExpired, "more than 3 days ago"},
		{"someone else's expired", map[string]any{"photo": save(func(u *Upload) { u.UserID, u.UploadedAt = "eve", fileClock.AddDate(0, 0, -9) })}, CodeFileUnavailable, gone},
		{"of a type the field no longer takes", map[string]any{"photo": save(func(u *Upload) { u.Type = "text/csv" })}, CodeWrongType, "this type of file is not accepted"},
		{"missing", map[string]any{}, CodeFileRequired, missing},
		{"null", map[string]any{"photo": nil}, CodeFileRequired, missing},
		{"a link", map[string]any{"photo": "https://example.com/p.png"}, CodeFileNotUploaded, "this is not an uploaded file"},
		{"an id that is no text", map[string]any{"photo": fileRef(7)}, CodeFileNotUploaded, "this is not an uploaded file"},
		{"a list", map[string]any{"photo": []any{mine}}, CodeFileNotUploaded, "this is not an uploaded file"},
		{"too few", map[string]any{"photo": mine, "reports": []any{}}, CodeFileTooFew, "Reports: too few files, at least 1 needed."},
		{"too many", map[string]any{"photo": mine, "reports": []any{report, report2, report3}}, CodeFileTooMany, "Reports: too many files, at most 2 allowed."},
		{"twice in one form", map[string]any{"photo": mine, "reports": []any{report, report}}, CodeFileDuplicate, "Reports: the same file is in the form twice."},
		{"not a list of files", map[string]any{"photo": mine, "reports": report}, CodeInvalidValue, "Reports: must be a list of files."},
		{"required inside an object", map[string]any{"photo": mine, "site": map[string]any{}}, CodeFileRequired, "Plan: a file is required."},
		{"required in a row", map[string]any{"photo": mine, "panels": []any{map[string]any{"panelId": "P1"}}}, CodeFileRequired, "Thermography (row 1): a file is required."},
		{"rows that are no list", map[string]any{"photo": mine, "panels": "x"}, CodeInvalidValue, "panels: must be a list."},
		{"a row that is no object", map[string]any{"photo": mine, "panels": []any{"x"}}, CodeInvalidValue, "panels: every row must be an object."},
		{"an object that is text", map[string]any{"photo": mine, "site": "x"}, CodeInvalidValue, "site: must be an object."},
		{"forged in a text field", map[string]any{"photo": mine, "note": fileRef(mine["fileId"])}, CodeFileNotAllowed, "note: a file can only be sent in a file field."},
		{"forged in an undeclared field", map[string]any{"photo": mine, "x": []any{map[string]any{"y": fileRef("f")}}}, CodeFileNotAllowed, "x[].y: a file can only be sent in a file field."},
		{"forged beside a file field", map[string]any{"photo": mine, "site": map[string]any{"fileId": "f"}}, CodeFileNotAllowed, "site: a file can only be sent in a file field."},
		{"forged at the top", map[string]any{"photo": mine, "fileId": "f"}, CodeFileNotAllowed, "form: a file can only be sent in a file field."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := h.commit(fileInspect, "inspect", job, tc.value)
			wantCommitError(t, err, tc.code, tc.want)
		})
	}
	if n := len(h.submissions()); n != 2 {
		t.Fatalf("%d Submissions after refused Commits", n)
	}
	h.committer.MaxFileBytes = 2
	_, err := h.commit(fileInspect, "inspect", job, map[string]any{"photo": mine})
	wantCommitError(t, err, CodeTooLarge, "too large")
	h.committer.MaxFileBytes = fileTestLimit

	// None of the refusals took the good file, and 3 days are still in time.
	h.now = fileClock.Add(uploadUsableFor)
	if _, err := h.commit(fileInspect, "inspect", job, map[string]any{"photo": mine, "reports": nil}); err != nil {
		t.Fatal(err)
	}
}

func TestARequiredListOfFilesMayNotBeEmpty(t *testing.T) {
	h := newFileHarness(t)
	cfg := fileFieldsConfig(t)
	job, _ := AsJob(cfg.Jobs.Values["job"])
	task, _ := TaskByID(job.Tasks, "approve")
	task["schema"] = map[string]any{"type": "object", "required": []any{"reports"}, "properties": map[string]any{
		"reports": map[string]any{"type": "array", "title": "Reports", "items": map[string]any{"type": "string", "format": "file"}},
		"extra":   map[string]any{"type": "array", "items": map[string]any{"type": "string", "format": "file"}},
	}}
	mustPutActiveVersion(t, h.committer.Configs, fileScope, "2", cfg)
	instance := h.open("J1")
	for _, empty := range []map[string]any{{}, {"reports": nil}, {"reports": []any{}}} {
		_, err := h.commit(fileInspect, "approve", instance, empty)
		wantCommitError(t, err, CodeFileRequired, "Reports: a file is required.")
	}
	report := h.upload(fileInspect, "approve", instance, "reports", "r.pdf", pdfHead)
	if _, err := h.commit(fileInspect, "approve", instance, map[string]any{"reports": []any{report}, "extra": []any{}}); err != nil {
		t.Fatal(err)
	}
}

func TestAForgedReferenceIsRefusedInATaskWithoutFileFields(t *testing.T) {
	h := newFileHarness(t)
	job := h.open("J1")
	_, err := h.commit(fileOperator, "use", job, map[string]any{"toolId": fileRef("f")})
	wantCommitError(t, err, CodeFileNotAllowed, "toolId: a file can only be sent")
}

func TestAFileIsTakenByOneSubmission(t *testing.T) {
	eachFileHarness(t, func(t *testing.T, h *fileHarness) {
		cover := h.upload(fileOperator, "open", "", "cover", "c.png", pngHead)
		if _, err := h.commit(fileOperator, "open", "", map[string]any{"code": "J1", "cover": cover}); err != nil {
			t.Fatal(err)
		}
		_, err := h.commit(fileOperator, "open", "", map[string]any{"code": "J2", "cover": cover})
		wantCommitError(t, err, CodeFileTaken, "already part of another submission")
	})
}

// visitConfig adds a Job that is not the anchor: its first Task starts it, with a photo.
func visitConfig(t *testing.T) OrgConfig {
	t.Helper()
	raw, err := os.ReadFile("testdata/file-fields.yaml")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(raw), "        - job: job\n", "        - job: job\n        - {job: visit, each: visit}\n", 1)
	text = strings.Replace(text, "        panel:\n", "        visit: {refs: {jobId: job}, fields: [photo, left]}\n        panel:\n", 1)
	cfg, err := ParseOrgConfigYAML([]byte(text + `
    visit:
        repeatable: true
        title: Visit
        startLabel: Start visit
        seedField: code
        instanceId: $visit.id
        label: $visit.id
        substeps:
            - id: arrive
              roles: [inspector]
              schema:
                  type: object
                  required: [code]
                  properties:
                      code: {type: string}
                      jobId: {type: string}
                      photo: {type: string, format: file}
              onSubmit:
                  transform:
                      - {op: mint, entity: visit, as: visit, id: $.code, set: {jobId: $.jobId, photo: $.photo}}
            - id: leave
              roles: [inspector]
              schema: {type: object, properties: {}}
              onSubmit:
                  transform:
                      - {op: patch, entity: visit, id: $instance.id, set: {left: 'true'}}
`))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestTheFirstTaskOfAnotherJobTakesItsFile(t *testing.T) {
	h := newFileHarness(t)
	mustPutActiveVersion(t, h.committer.Configs, fileScope, "2", visitConfig(t))
	job := h.open("J1")
	path := strings.Replace(uploadPath("arrive", job, "photo"), "jobId=job", "jobId=visit", 1)
	start := strings.Replace(path, "&jobInstanceId="+job, "", 1)
	upload := func(path string) map[string]any {
		t.Helper()
		rec := h.post(fileInspect, path, filePart{"p.png", "", pngHead})
		var value map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &value); err != nil || rec.Code != http.StatusCreated {
			t.Fatalf("upload = %d %s", rec.Code, rec.Body)
		}
		return value
	}
	commit := func(code string, photo map[string]any) error {
		_, err := h.committer.Commit(t.Context(), fileScope, fileInspect, CommitRequest{
			TaskPath: "visit/arrive", StreamInstanceID: job, Mint: startingNewMint(), Value: map[string]any{"code": code, "jobId": job, "photo": photo},
		})
		return err
	}
	if err := commit("V1", upload(start)); err != nil {
		t.Fatal(err)
	}
	forV1 := upload(strings.Replace(path, "jobInstanceId="+job, "jobInstanceId=V1", 1))
	wantCommitError(t, commit("V2", forV1), CodeFileUnavailable, "no longer available")
}

func TestOfTwoConcurrentCommitsOneTakesTheFile(t *testing.T) {
	eachFileHarness(t, func(t *testing.T, h *fileHarness) {
		cover := h.upload(fileOperator, "open", "", "cover", "c.png", pngHead)
		done := make(chan error)
		for _, code := range []string{"J1", "J2"} {
			go func() {
				_, err := h.commit(fileOperator, "open", "", map[string]any{"code": code, "cover": cover})
				done <- err
			}()
		}
		a, b := <-done, <-done
		if a == nil {
			a, b = b, a
		}
		if b != nil {
			t.Fatalf("both failed: %v, %v", a, b)
		}
		wantCommitError(t, a, CodeFileTaken, "")
	})
}

type conflictOnceStore struct {
	DomainStore
	failed bool
}

func (s *conflictOnceStore) Update(ctx context.Context, scope Scope, fn func(context.Context, Domain) (Domain, error), alongside ...StoreAlongside) (Domain, int64, error) {
	if s.failed {
		return s.DomainStore.Update(ctx, scope, fn, alongside...)
	}
	s.failed = true
	open, err := s.GetOpen(ctx, scope)
	if err != nil {
		return Domain{}, 0, err
	}
	if _, err := fn(ctx, open); err != nil {
		return Domain{}, 0, err
	}
	return Domain{}, 0, ErrDomainConflict
}

func TestAFailedCommitTakesNothing(t *testing.T) {
	h := newFileHarness(t)
	job := h.open("J1")
	photo := h.upload(fileInspect, "inspect", job, "photo", "p.png", pngHead)
	value := map[string]any{"photo": photo}
	h.committer.Domains = &conflictOnceStore{DomainStore: h.domains}
	_, err := h.commit(fileInspect, "inspect", job, value)
	wantCommitError(t, err, CodeDataChanged, "retry")
	if _, err := h.commit(fileInspect, "inspect", job, value); err != nil {
		t.Fatalf("the same request again = %v", err)
	}
}

func TestACommitRunAgainAfterAConflictStillTakesItsFile(t *testing.T) {
	h := newFileHarnessOn(t, retryingDomainStore{NewMemoryDomainStore()}, NewMemoryFileStore())
	job := h.open("J1")
	photo := h.upload(fileInspect, "inspect", job, "photo", "p.png", pngHead)
	if _, err := h.commit(fileInspect, "inspect", job, map[string]any{"photo": photo}); err != nil {
		t.Fatal(err)
	}
}

func TestCommitWithoutAFileStore(t *testing.T) {
	h := newFileHarness(t)
	job := h.open("J1")
	photo := h.upload(fileInspect, "inspect", job, "photo", "p.png", pngHead)
	h.committer.Files = nil
	if _, err := h.commit(fileInspect, "inspect", job, map[string]any{"photo": photo}); err == nil || !strings.Contains(err.Error(), "no file store is configured") {
		t.Fatalf("err = %v", err)
	}
	if _, err := h.commit(fileOperator, "tool", job, map[string]any{"toolId": "T1"}); err != nil {
		t.Fatalf("a Commit without files = %v", err)
	}
	h.committer.Files = failingFileStore{h.files}
	if _, err := h.commit(fileInspect, "inspect", job, map[string]any{"photo": photo}); !errors.Is(err, errFileStoreDown) {
		t.Fatalf("err = %v", err)
	}
}

func (h *fileHarness) fetch(op OperatorIdentity, method, stream, instance string, id any) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	path := filesPath + "/" + id.(string) + "?stream=" + stream + "&instance=" + instance
	h.api(op).ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestOpenServesAFileWhereItIsShown(t *testing.T) {
	eachFileHarness(t, func(t *testing.T, h *fileHarness) {
		owner, user, stranger := h.open("J1"), h.open("J2"), h.open("J3")
		photo := h.upload(fileOperator, "tool", owner, "photo", "Termò.png", pngHead)
		id := photo["fileId"]
		wantMissing := func(when string, op OperatorIdentity, stream, instance string) {
			t.Helper()
			if rec := h.fetch(op, http.MethodGet, stream, instance, id); rec.Code != http.StatusNotFound || strings.TrimSpace(rec.Body.String()) != "file not found" {
				t.Errorf("%s = %d %q", when, rec.Code, rec.Body)
			}
		}
		wantServed := func(when, instance string) {
			t.Helper()
			if rec := h.fetch(fileInspect, http.MethodGet, "file-fields", instance, id); rec.Code != http.StatusOK || rec.Body.String() != pngHead {
				t.Errorf("%s = %d %q", when, rec.Code, rec.Body)
			}
		}
		wantMissing("a pending upload, for its author", fileOperator, "file-fields", owner)

		if _, err := h.commit(fileOperator, "tool", owner, map[string]any{"toolId": "T1", "photo": photo}); err != nil {
			t.Fatal(err)
		}
		wantServed("the instance that took it", owner)
		wantMissing("an instance that has not touched the tool", fileInspect, "file-fields", user)
		if _, err := h.commit(fileOperator, "tool", user, map[string]any{"toolId": "T2"}); err != nil {
			t.Fatal(err)
		}
		if _, err := h.commit(fileOperator, "use", user, map[string]any{"toolId": "T1"}); err != nil {
			t.Fatal(err)
		}
		wantServed("an instance that touched the entity", user)

		wantMissing("another instance", fileInspect, "file-fields", stranger)
		wantMissing("an unknown instance", fileInspect, "file-fields", "nope")
		wantMissing("no instance", fileInspect, "file-fields", "")
		wantMissing("another stream", fileInspect, "other", owner)
		wantMissing("an unknown stream", fileInspect, "nope", owner)
		wantMissing("another Organization", OperatorIdentity{UserID: "gina", Org: "globex", Roles: []string{"inspector"}}, "file-fields", owner)
		wantMissing("no Organization", OperatorIdentity{UserID: "x"}, "file-fields", owner)
		for _, bad := range []string{"nope", strings.Repeat("0", 32), strings.ToUpper(id.(string)) + "x"} {
			if rec := h.fetch(fileInspect, http.MethodGet, "file-fields", owner, bad); rec.Code != http.StatusNotFound {
				t.Errorf("id %q = %d", bad, rec.Code)
			}
		}

		inspection := h.upload(fileInspect, "inspect", owner, "photo", "i.png", pngHead)
		if _, err := h.commit(fileInspect, "inspect", owner, map[string]any{"photo": inspection}); err != nil {
			t.Fatal(err)
		}
		if _, err := h.commit(fileInspect, "approve", owner, map[string]any{}); err != nil {
			t.Fatal(err)
		}
		if _, err := h.commit(fileOperator, "use", owner, map[string]any{"toolId": "T1"}); err != nil {
			t.Fatal(err)
		}
		open, err := h.domains.GetOpen(t.Context(), fileScope)
		if err != nil || hasJobInstance(open, "job", owner) {
			t.Fatalf("the instance should be closed now (%v)", err)
		}
		wantServed("the closed instance that took it", owner)
		wantServed("the open instance that touched the entity", user)
		wantMissing("another instance after closing", fileInspect, "file-fields", stranger)
	})
}

func TestAFileOfAnotherScopeIsNotServedEvenWhenShown(t *testing.T) {
	h := newFileHarness(t)
	job := h.open("J1")
	foreign, err := h.files.Save(t.Context(), Upload{Org: "globex", Stream: "file-fields", UploadedAt: fileClock}, strings.NewReader("secret"), 100, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.domains.Update(t.Context(), fileScope, func(_ context.Context, d Domain) (Domain, error) {
		d.Submissions = append(d.Submissions, Submission{JobID: "job", TaskID: "approve", JobInstanceID: job, Files: []string{foreign.ID}})
		return d, nil
	}); err != nil {
		t.Fatal(err)
	}
	if rec := h.fetch(fileInspect, http.MethodGet, "file-fields", job, foreign.ID); rec.Code != http.StatusNotFound {
		t.Fatalf("a foreign file = %d %q", rec.Code, rec.Body)
	}
}

func TestOpenHeaders(t *testing.T) {
	h := newFileHarness(t)
	job := h.open("J1")
	svg := h.upload(fileInspect, "approve", job, "photo", "logo.svg", `<svg onload="alert(1)"/>`)
	if _, err := h.commit(fileInspect, "inspect", job, map[string]any{"photo": h.upload(fileInspect, "inspect", job, "photo", "p.png", pngHead)}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.commit(fileInspect, "approve", job, map[string]any{"photo": svg}); err != nil {
		t.Fatal(err)
	}
	get, head := h.fetch(fileInspect, http.MethodGet, "file-fields", job, svg["fileId"]), h.fetch(fileInspect, http.MethodHead, "file-fields", job, svg["fileId"])
	if get.Code != http.StatusOK || head.Code != http.StatusOK || head.Body.Len() != 0 || get.Body.Len() == 0 {
		t.Fatalf("GET %d with %d bytes, HEAD %d with %d", get.Code, get.Body.Len(), head.Code, head.Body.Len())
	}
	if !reflect.DeepEqual(get.Header(), head.Header()) {
		t.Errorf("HEAD %v differs from GET %v", head.Header(), get.Header())
	}
	if ct, cd := get.Header().Get("Content-Type"), get.Header().Get("Content-Disposition"); ct != mimeBinary || !strings.HasPrefix(cd, "attachment") || get.Header().Get("Content-Length") != "24" || get.Header().Get("Cache-Control") != "private, no-store" {
		t.Errorf("headers = %v", get.Header())
	}
	if rec := h.fetch(fileInspect, http.MethodDelete, "file-fields", job, svg["fileId"]); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("DELETE = %d", rec.Code)
	}
	h.access.Files = failingFileStore{h.files}
	if rec := h.fetch(fileInspect, http.MethodGet, "file-fields", job, svg["fileId"]); rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "down") {
		t.Errorf("a failing store = %d %q", rec.Code, rec.Body)
	}
	h.access.Files = nil
	if rec := h.fetch(fileInspect, http.MethodGet, "file-fields", job, svg["fileId"]); rec.Code != http.StatusInternalServerError {
		t.Errorf("no store = %d", rec.Code)
	}
}
