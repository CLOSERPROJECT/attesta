package org

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

const makerConfig = `
id: lab-a--make
org: lab-a
timezone: UTC
roles: [{slug: operator, name: Operator, palette: blue}]
stream: {key: make, title: Make, instance: {job: batch, entity: batch}, steps: [{job: batch}]}
domain:
    entities:
        batch: {fields: [report, photos, side, contract, note, locked]}
dpp:
    subject: {entity: batch}
    identity: {gtin: '"09506000134352"', lot: $subjectId, serial: $subjectId}
    files: [photos, docs.report, forged, note, docs]
    snapshot:
        expr: |-
            (
              $b := $lookup($domain.batch, $subjectId);
              {
                "docs": {"report": $b.report},
                "photos": $b.photos,
                "photo": $b.side,
                "contract": $b.contract,
                "again": $b.report,
                "note": $b.note,
                "forged": {"fileId": $b.note, "name": "x.pdf", "type": "application/pdf", "size": 1, "sha256": "00"}
              }
            )
steps:
    batch:
        repeatable: true
        title: Batch
        instanceId: $batch.id
        label: $batch.id
        substeps:
            - id: open
              roles: [operator]
              title: Open
              schema: {type: object, required: [code], properties: {code: {type: string}}}
              onSubmit: {transform: [{op: mint, entity: batch, as: batch, id: $.code, set: {locked: 'false'}}]}
            - id: fill
              roles: [operator]
              title: Fill
              schema:
                  type: object
                  properties:
                      report: {type: string, format: file, title: Test report}
                      photos: {type: array, title: Photo, items: {type: string, format: file}}
                      side: {type: string, format: file, title: Photo}
                      contract: {type: string, format: file}
                      note: {type: string}
              onSubmit:
                  transform:
                      - {op: patch, entity: batch, id: $instance.id, set: {report: $.report, photos: $.photos, side: $.side, contract: $.contract, note: $.note}}
            - id: lock
              roles: [operator]
              title: Lock
              schema: {type: object, properties: {}}
              onSubmit: {transform: [{op: patch, entity: batch, id: $instance.id, set: {locked: 'true'}}], passport: true}
`

const userConfig = `
id: lab-b--use
org: lab-b
timezone: UTC
roles: [{slug: operator, name: Operator, palette: blue}]
stream: {key: use, title: Use, instance: {job: item, entity: item}, steps: [{job: item}]}
domain:
    entities:
        item: {fields: [note, locked], inputs: {source: {from: lab-a/make}}}
dpp:
    subject: {entity: item}
    identity: {gtin: '"09506000134369"', lot: $subjectId, serial: $subjectId}
    files: [report, contract, forged]
    snapshot:
        expr: |-
            (
              $b := $lookup($domain.item, $subjectId);
              $in := $inputs[0].snapshot;
              {"report": $in.docs.report, "contract": $in.contract, "forged": {"fileId": $b.note}}
            )
steps:
    item:
        repeatable: true
        title: Item
        instanceId: $item.id
        label: $item.id
        substeps:
            - id: open
              roles: [operator]
              title: Open
              inputFields: {source: item.source}
              schema: {type: object, required: [code], properties: {code: {type: string}, source: {type: string}, note: {type: string}}}
              onSubmit: {transform: [{op: mint, entity: item, as: item, id: $.code, set: {source: $.source, note: $.note}}]}
            - id: lock
              roles: [operator]
              title: Lock
              schema: {type: object, properties: {}}
              onSubmit: {transform: [{op: patch, entity: item, id: $instance.id, set: {locked: 'true'}}], passport: true}
`

type passportFilesHarness struct {
	t         *testing.T
	committer *TaskCommitter
}

func newPassportFilesHarness(t *testing.T, domains DomainStore, passports DPPStore, files FileStore) *passportFilesHarness {
	t.Helper()
	configs := NewMemoryConfigStore()
	for _, text := range []string{makerConfig, userConfig} {
		cfg, err := ParseOrgConfigYAML([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		if err := configs.Put(t.Context(), configScope(cfg), "1", cfg); err != nil {
			t.Fatal(err)
		}
		if err := configs.SetActiveVersion(t.Context(), configScope(cfg), "1"); err != nil {
			t.Fatal(err)
		}
	}
	return &passportFilesHarness{t: t, committer: &TaskCommitter{
		Domains: domains, Configs: configs, DPPs: passports, Files: files,
		Authorizer: roleAuthorizer{}, Now: func() time.Time { return fileClock },
	}}
}

func memoryPassportFilesHarness(t *testing.T) *passportFilesHarness {
	return newPassportFilesHarness(t, NewMemoryDomainStore(), NewMemoryDPPStore(), NewMemoryFileStore())
}

var (
	makerScope = Scope{Org: "lab-a", Stream: "make"}
	userScope  = Scope{Org: "lab-b", Stream: "use"}
)

func (h *passportFilesHarness) op(scope Scope) OperatorIdentity {
	return OperatorIdentity{UserID: "olga", Org: scope.Org, Roles: []string{"operator"}}
}

func (h *passportFilesHarness) commit(scope Scope, task, instance string, value map[string]any) {
	h.t.Helper()
	req := CommitRequest{TaskPath: task, JobInstanceID: instance, StreamInstanceID: instance, Value: value}
	if instance == "" {
		req.Mint = startingNewMint()
	}
	if _, err := h.committer.Commit(h.t.Context(), scope, h.op(scope), req); err != nil {
		h.t.Fatalf("%s %s: %v", task, instance, err)
	}
}

func (h *passportFilesHarness) upload(batch, field, name string) map[string]any {
	h.t.Helper()
	saved, err := h.committer.Files.Save(h.t.Context(), Upload{
		Org: "lab-a", Stream: "make", JobID: "batch", JobInstanceID: batch, TaskID: "fill",
		Field: field, UserID: "olga", Name: name, Type: mimePDF, UploadedAt: fileClock,
	}, strings.NewReader("content of "+name), fileTestLimit, nil)
	if err != nil {
		h.t.Fatal(err)
	}
	return map[string]any{fileIDKey: saved.ID}
}

// fill opens a batch and completes its fill Task.
func (h *passportFilesHarness) fill(batch string, value map[string]any) {
	h.t.Helper()
	h.commit(makerScope, "batch/open", "", map[string]any{"code": batch})
	h.commit(makerScope, "batch/fill", batch, value)
}

func (h *passportFilesHarness) preview(scope Scope, job, id string) map[string]any {
	h.t.Helper()
	loader := &DomainLoader{Domains: h.committer.Domains, Configs: h.committer.Configs, DPPs: h.committer.DPPs, Files: h.committer.Files}
	bundle, err := loader.LoadTaskBundleForStreamInstance(h.t.Context(), scope, h.op(scope), job, "lock", id, id)
	if err != nil {
		h.t.Fatal(err)
	}
	display, _ := bundle.Bindings["chromeDisplay"].(map[string]any)
	snap, _ := display[DPPSnapshotChromeID].(map[string]any)
	return snap
}

func (h *passportFilesHarness) lock(scope Scope, job, id string) DPPRecord {
	h.t.Helper()
	h.commit(scope, job+"/lock", id, map[string]any{})
	rec, err := h.committer.DPPs.Get(h.t.Context(), scope, id)
	if err != nil {
		h.t.Fatal(err)
	}
	return rec
}

// wantFiles checks which files a Passport names, public ones with a "+".
func wantFiles(t *testing.T, rec DPPRecord, want ...string) {
	t.Helper()
	var got []string
	for _, file := range rec.Files {
		label := file.Label
		if file.Public {
			label = "+" + label
		}
		got = append(got, label)
	}
	if !slices.Equal(got, want) {
		t.Errorf("files %q, want %q", got, want)
	}
}

func TestPassportNamesItsFiles(t *testing.T) {
	t.Run("memory", func(t *testing.T) { testPassportNamesItsFiles(t, memoryPassportFilesHarness(t)) })
	t.Run("mongo", func(t *testing.T) {
		if os.Getenv("MONGODB_URI") == "" {
			t.Skip("MONGODB_URI not set")
		}
		db := contractMongoDB(t)
		domains := NewMongoDomainStore(db)
		if err := domains.ensureIndexes(t.Context()); err != nil {
			t.Fatal(err)
		}
		testPassportNamesItsFiles(t, newPassportFilesHarness(t, domains, NewMongoDPPStore(db), NewMongoFileStore(db)))
	})
}

func testPassportNamesItsFiles(t *testing.T, h *passportFilesHarness) {
	report := h.upload("B1", "report", "Mario Rossi.pdf")
	h.fill("B1", map[string]any{
		"report":   report,
		"photos":   []any{h.upload("B1", "photos", "1.png"), h.upload("B1", "photos", "2.png")},
		"side":     h.upload("B1", "side", "3.png"),
		"contract": h.upload("B1", "contract", "contract.pdf"),
		"note":     "just text",
	})
	preview := h.preview(makerScope, "batch", "B1")
	made := h.lock(makerScope, "batch", "B1")
	wantFiles(t, made, "+Photo 1", "+Photo 2", "+Test report", "Contract", "Photo 3")
	if got := preview["publicFiles"]; !reflect.DeepEqual(got, []string{"Photo 1", "Photo 2", "Test report"}) {
		t.Errorf("preview names %#v", got)
	}
	if got := preview["keptFiles"]; !reflect.DeepEqual(got, []string{"Contract", "Photo 3"}) {
		t.Errorf("preview keeps %#v", got)
	}

	upload, err := h.committer.Files.Get(t.Context(), report[fileIDKey].(string))
	if err != nil {
		t.Fatal(err)
	}
	want := PassportFile{Label: "Test report", Type: mimePDF, Size: upload.Size, SHA256: upload.SHA256, Public: true, FileID: upload.ID}
	if made.Files[2] != want {
		t.Errorf("file %+v, want %+v", made.Files[2], want)
	}
	public, err := json.Marshal(made.Files)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(public), "Rossi") || strings.Contains(string(public), upload.ID) {
		t.Errorf("the files tell a file name or a file id: %s", public)
	}

	// What the first Organization kept stays kept, although the second one names it.
	h.commit(userScope, "item/open", "", map[string]any{"code": "I1", "source": made.DigitalLink, "note": "text"})
	used := h.lock(userScope, "item", "I1")
	wantFiles(t, used, "+Test report", "Contract")
	if used.Files[0] != want {
		t.Errorf("file of an input %+v, want %+v", used.Files[0], want)
	}

	open := PassportFiles{Files: h.committer.Files, Passports: h.committer.DPPs}
	for _, rec := range []DPPRecord{made, used} {
		answer := httptest.NewRecorder()
		if err := open.Serve(answer, httptest.NewRequest(http.MethodGet, "/", nil), rec, want.SHA256); err != nil || answer.Body.String() != "content of Mario Rossi.pdf" {
			t.Errorf("%s: the public file = %q, %v", rec.Org, answer.Body, err)
		}
		kept := rec.Files[slices.IndexFunc(rec.Files, func(f PassportFile) bool { return f.Label == "Contract" })]
		if err := open.Serve(answer, httptest.NewRequest(http.MethodGet, "/", nil), rec, kept.SHA256); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: the file that is kept = %v, want ErrNotFound", rec.Org, err)
		}
	}
}

func TestDownloadNameOfAPublicFile(t *testing.T) {
	for want, file := range map[string]PassportFile{
		"Analysis 1-2.xlsx": {Label: "Analysis 1/2", Type: zipTypeByExtension[".xlsx"]},
		"Data.csv":          {Label: "Data", Type: "text/csv"},
		"Raw":               {Label: "Raw", Type: mimeBinary},
	} {
		if got := file.downloadName(); got != want {
			t.Errorf("name %q, want %q", got, want)
		}
	}
	for mimeType := range extensionByType {
		if !reportedTypes[mimeType] {
			t.Errorf("no upload has the type %q", mimeType)
		}
	}
}

func TestPassportWithoutItsOptionalFiles(t *testing.T) {
	h := memoryPassportFilesHarness(t)
	h.fill("B1", map[string]any{})
	if _, says := h.preview(makerScope, "batch", "B1")["publicFiles"]; says {
		t.Error("the preview speaks of public files, and there are none")
	}
	wantFiles(t, h.lock(makerScope, "batch", "B1"))
}

func TestPassportTakesNoForgedFile(t *testing.T) {
	h := memoryPassportFilesHarness(t)
	theirs := h.upload("B1", "report", "theirs.pdf")
	h.fill("B1", map[string]any{"report": theirs})
	unused := h.upload("B1", "report", "never submitted.pdf")
	id := func(file map[string]any) string { return file[fileIDKey].(string) }

	for name, typed := range map[string]string{
		"text":                       "certificate",
		"an id of nothing":           strings.Repeat("0", 32),
		"a file of another instance": id(theirs),
		"a file nobody submitted":    id(unused),
	} {
		t.Run(name, func(t *testing.T) {
			batch := strings.ReplaceAll(name, " ", "-")
			h.fill(batch, map[string]any{"note": typed})
			if _, says := h.preview(makerScope, "batch", batch)["publicFiles"]; says {
				t.Error("the preview shows the forged file")
			}
			rec := h.lock(makerScope, "batch", batch)
			wantFiles(t, rec)

			h.commit(userScope, "item/open", "", map[string]any{"code": batch, "source": rec.DigitalLink, "note": typed})
			wantFiles(t, h.lock(userScope, "item", batch))
		})
	}
}

// A key that is data must not pass for a path of dpp.files, nor bring an e-mail address to the log.
func TestSnapshotFilesAtKeysThatAreData(t *testing.T) {
	file := func(id string) map[string]any { return map[string]any{fileIDKey: id} }
	got := findSnapshotFiles(map[string]any{
		"docs":        map[string]any{"report": file("named"), "a.b": file("inside")},
		"docs.report": file("looks named"),
		"people":      map[string]any{"ada@example": file("handle"), "ada@example.org": file("address")},
	}, []string{"docs.report", "people.ada@example.org"})
	want := []snapshotFile{
		{id: "named", at: "docs.report", public: true},
		{id: "inside", at: "docs.*"}, {id: "looks named", at: "*"},
		{id: "handle", at: "people.ada@example"}, {id: "address", at: "people.*"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("files %+v\nwant  %+v", got, want)
	}
}

// The work names uploads by id, and an id says nothing about whose upload it is.
func TestPassportTakesNoFileOfAnotherStage(t *testing.T) {
	cfg, err := ParseOrgConfigYAML([]byte(makerConfig))
	if err != nil {
		t.Fatal(err)
	}
	store := NewMemoryFileStore()
	domain := EmptyDomain()
	for scope, named := range map[Scope]bool{
		makerScope: true, {Org: "lab-a", Stream: "use"}: false, {Org: "lab-b", Stream: "make"}: false,
	} {
		saved, err := store.Save(t.Context(), Upload{Org: scope.Org, Stream: scope.Stream, JobID: "batch", JobInstanceID: "B1", TaskID: "fill", Field: "report", Name: "a.pdf", Type: mimePDF, UploadedAt: fileClock}, strings.NewReader("x"), fileTestLimit, nil)
		if err != nil {
			t.Fatal(err)
		}
		domain.Submissions = []Submission{{JobID: "batch", JobInstanceID: "B1", Files: []string{saved.ID}}}
		source := passportFileSource{files: store, cfg: cfg, ev: newExprDomain(domain, nil, ""), job: jobKey{"batch", "B1"}}
		files, leftOut, err := source.named(t.Context(), map[string]any{"docs": map[string]any{"report": map[string]any{fileIDKey: saved.ID}}})
		if err != nil {
			t.Fatal(err)
		}
		if (len(files) == 1) != named || (len(leftOut) == 0) != named {
			t.Errorf("upload of %+v: files %+v, left out %q", scope, files, leftOut)
		}
	}
}

func TestFilesLeftOutOfAPassportAreLogged(t *testing.T) {
	h := memoryPassportFilesHarness(t)
	h.fill("B1", map[string]any{"note": "typed-by-hand"})
	lines := captureLog(t)
	h.lock(makerScope, "batch", "B1")
	if got := lines.String(); !strings.Contains(got, `lab-a/make "B1": left out "forged: `+leftOutNoFile+`"`) || strings.Contains(got, "typed-by-hand") {
		t.Errorf("log: %s", got)
	}
}

func TestLabelOfAPassportFileIsTheTitleAsWritten(t *testing.T) {
	for field, want := range map[string]string{
		"testReport: {type: string, format: file, title: pH_report}":                      "pH_report",
		"testReport: {type: string, format: file, title: testReport}":                     "testReport",
		"testReport: {type: array, title: raw data, items: {type: string, format: file}}": "raw data",
		"testReport: {type: string, format: file}":                                        "Test report",
		"testReport: {type: string, format: file, title: ' '}":                            "Test report",
	} {
		cfg, err := ParseOrgConfigYAML([]byte(strings.Replace(makerConfig, "report: {type: string, format: file, title: Test report}", field, 1)))
		if err != nil {
			t.Fatal(err)
		}
		if got := (passportFileSource{cfg: cfg}).label(Upload{JobID: "batch", TaskID: "fill", Field: "testReport"}); got != want {
			t.Errorf("%s: label %q, want %q", field, got, want)
		}
	}
}

func TestTellApart(t *testing.T) {
	files := []PassportFile{{Label: "Photo"}, {Label: "Photo 1"}, {Label: "Photo"}, {Label: "Report"}}
	tellApart(files)
	var got []string
	for _, file := range files {
		got = append(got, file.Label)
	}
	if want := []string{"Photo 2", "Photo 1", "Photo 3", "Report"}; !slices.Equal(got, want) {
		t.Errorf("labels %q, want %q", got, want)
	}
}

func TestPassportFilePathsAreChecked(t *testing.T) {
	for _, bad := range []string{`[""]`, `[" report"]`, `[docs..report]`, `[.report]`, `["photos[0]"]`, `[$.report]`, `[docs.*]`, `[report, report]`} {
		_, err := ParseOrgConfigYAML([]byte(strings.Replace(makerConfig, "[photos, docs.report, forged, note, docs]", bad, 1)))
		if err == nil || !strings.Contains(err.Error(), "passport.files") {
			t.Errorf("files: %s = %v, want a refusal that names passport.files", bad, err)
		}
	}
}

// A new optional key must not give a new version to every stored Config.
func TestConfigWithoutPassportFilesKeepsItsVersion(t *testing.T) {
	for _, files := range [][]string{nil, {}} {
		raw, err := json.Marshal(DPPConfig{Files: files})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "files") {
			t.Errorf("a Config that names no files is written as %s", raw)
		}
	}
}

func TestEmbeddedDemoPassportsNameTheirFiles(t *testing.T) {
	set, dpps := seedEmbeddedChains(t)
	want := map[string][]string{
		"gallium-notarization-intake": {"+Gallium certification", "Evidence file"},
		"gallium-notarization-qa":     {"+Evidence file"},
		"indium-monolith":             {"+Certificate of analysis", "+Advanced indium precursor data sheet", "Indium waste analysis results", "Quality report of product", "Indium recovery results report"},
	}
	for _, cfg := range set.Configs {
		page, err := dpps.List(t.Context(), PassportQuery{Sources: []PassportSource{{Org: cfg.Org, Stream: cfg.Stream.Key}}, Limit: maxPassportPageLimit})
		if err != nil {
			t.Fatal(err)
		}
		labels, named := want[cfg.Stream.Key]
		if named && len(page.Items) == 0 {
			t.Errorf("%s: no Passport", cfg.Stream.Key)
		}
		for _, rec := range page.Items {
			if named {
				wantFiles(t, rec, labels...)
			} else if slices.ContainsFunc(rec.Files, func(f PassportFile) bool { return f.Public }) {
				t.Errorf("%s: public files %+v, and the Config names none", cfg.Stream.Key, rec.Files)
			}
		}
	}
}

// Work that belongs to no Org stream instance has only its own files.
func TestPassportOfUnboundWorkTakesItsOwnFilesOnly(t *testing.T) {
	domain := EmptyDomain()
	domain.Submissions = []Submission{
		{JobID: "batch", JobInstanceID: "B1", Files: []string{"mine"}},
		{JobID: "batch", JobInstanceID: "B2", Files: []string{"theirs"}},
	}
	source := passportFileSource{ev: newExprDomain(domain, nil, ""), job: jobKey{"batch", "B1"}}
	if got := source.taken(); !slices.Equal(got, []string{"mine"}) {
		t.Errorf("taken %q, want only the file of B1", got)
	}
}
