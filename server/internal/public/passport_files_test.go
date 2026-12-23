package public

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

// filesBench has the uploads and Passports of several Organizations, and asks as a stranger.
type filesBench struct {
	*testing.T
	server *testArea
}

func newFilesBench(t *testing.T) filesBench {
	t.Helper()
	server := &testArea{store: taxonomy.NewMemoryStore(), site: pagetest.Site(t)}
	server.ensureOrgStores()
	return filesBench{t, server}
}

// upload stores a file as a Task of the Organization took it.
func (b filesBench) upload(organization, name, mimeType, content string) org.PassportFile {
	b.Helper()
	saved, err := b.server.orgFiles.Save(b.Context(), org.Upload{
		Org: organization, Stream: "make", JobID: "job", JobInstanceID: "1", TaskID: "task", Field: "file",
		UserID: "olga", Name: name, Type: mimeType, UploadedAt: time.Now(),
	}, strings.NewReader(content), 1<<20, nil)
	if err != nil {
		b.Fatal(err)
	}
	return org.PassportFile{Label: "Report", Type: saved.Type, Size: saved.Size, SHA256: saved.SHA256, FileID: saved.ID}
}

func public(file org.PassportFile) org.PassportFile {
	file.Public = true
	return file
}

func (b filesBench) passport(organization, id string, inputs []org.DPPRecord, files ...org.PassportFile) org.DPPRecord {
	b.Helper()
	rec := org.DPPRecord{
		Org: organization, Stream: "make", SubjectID: id, GTIN: "09506000134352", Lot: organization, Serial: id,
		IssuedAt: "2026-12-01T10:00:00Z", DigitalLink: untp.URL("09506000134352", organization, id), Files: files,
	}
	for _, in := range inputs {
		rec.Inputs = append(rec.Inputs, org.PassportInput{Org: in.Org, Stream: in.Stream, SubjectID: in.SubjectID, DigitalLink: in.DigitalLink})
	}
	if err := b.server.orgDPPs.Create(b.Context(), rec); err != nil {
		b.Fatal(err)
	}
	return rec
}

func (b filesBench) ask(method, address string) *httptest.ResponseRecorder {
	rr := httptest.NewRecorder()
	b.server.ServeHTTP(rr, httptest.NewRequest(method, address, nil))
	return rr
}

func (b filesBench) opens(address, content string) *httptest.ResponseRecorder {
	b.Helper()
	rr := b.ask(http.MethodGet, address)
	if rr.Code != http.StatusOK || rr.Body.String() != content {
		b.Fatalf("GET %s = %d %q, want %q", address, rr.Code, rr.Body, content)
	}
	return rr
}

// refuses wants exactly the answer of an address that never existed.
func (b filesBench) refuses(address string) {
	b.Helper()
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		got, want := b.ask(method, address), b.ask(method, "/01/09506000134352/10/none/21/none/file/x")
		if want.Code != http.StatusNotFound || got.Code != want.Code || got.Body.String() != want.Body.String() || fmt.Sprint(got.Header()) != fmt.Sprint(want.Header()) {
			b.Errorf("%s %s = %d %q %v, want %d %q %v", method, address, got.Code, got.Body, got.Header(), want.Code, want.Body, want.Header())
		}
	}
}

func TestAnyoneOpensAPublicFileOfAPassport(t *testing.T) {
	b := newFilesBench(t)
	file := public(b.upload("a", "Mario Rossi.pdf", "application/pdf", "%PDF content"))
	file.Label = `Analisi "qualità" 1/2`
	rec := b.passport("a", "1", nil, file)
	address := rec.DigitalLink + "/file/" + file.SHA256

	got := b.opens(address, "%PDF content").Header()
	for name, want := range map[string]string{
		"Content-Type":                 "application/pdf",
		"Content-Length":               strconv.Itoa(len("%PDF content")),
		"Cache-Control":                "no-store",
		"X-Content-Type-Options":       "nosniff",
		"Cross-Origin-Resource-Policy": "same-origin",
		"Set-Cookie":                   "",
	} {
		if got.Get(name) != want {
			t.Errorf("%s = %q, want %q", name, got.Get(name), want)
		}
	}
	if !strings.Contains(got.Get("Content-Security-Policy"), "default-src 'none'") {
		t.Errorf("Content-Security-Policy = %q", got.Get("Content-Security-Policy"))
	}
	disposition, params, err := mime.ParseMediaType(got.Get("Content-Disposition"))
	if err != nil || disposition != "inline" || params["filename"] != "Analisi qualità 1-2.pdf" {
		t.Errorf("Content-Disposition = %q (%v)", got.Get("Content-Disposition"), err)
	}
	if strings.Contains(fmt.Sprint(got), "Rossi") || strings.Contains(fmt.Sprint(got), file.FileID) {
		t.Errorf("the headers tell the file name or the file id: %v", got)
	}

	head := b.ask(http.MethodHead, address)
	if head.Code != http.StatusOK || head.Body.Len() != 0 || fmt.Sprint(head.Header()) != fmt.Sprint(got) {
		t.Errorf("HEAD = %d %q %v, want the headers of GET %v", head.Code, head.Body, head.Header(), got)
	}
	if post := b.ask(http.MethodPost, address); post.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST = %d, want 405", post.Code)
	}
}

func TestPublicFileThatCouldActIsDownloaded(t *testing.T) {
	b := newFilesBench(t)
	for mimeType, name := range map[string]string{"text/html": "Report.html", "image/svg+xml": "Report.svg"} {
		file := public(b.upload("a", "x", mimeType, "<script>alert('"+mimeType+"')</script>"))
		rec := b.passport("a", name, nil, file)
		got := b.ask(http.MethodGet, file.Address(rec.DigitalLink))
		if got.Code != http.StatusOK || got.Header().Get("Content-Type") != "application/octet-stream" || got.Header().Get("Content-Disposition") != "attachment; filename="+name {
			t.Errorf("%s = %d %v, want a download", mimeType, got.Code, got.Header())
		}
	}
}

func TestStrangerOpensNoOtherFile(t *testing.T) {
	b := newFilesBench(t)
	named := public(b.upload("a", "named.pdf", "application/pdf", "named"))
	kept := b.upload("a", "kept.pdf", "application/pdf", "kept")
	unnamed := b.upload("a", "unnamed.pdf", "application/pdf", "not in the Passport")
	theirs := b.upload("b", "theirs.pdf", "application/pdf", "theirs")
	deleted := public(b.upload("a", "deleted.pdf", "application/pdf", "deleted"))
	foreign := public(b.upload("b", "foreign.pdf", "application/pdf", "foreign"))
	changed := public(b.upload("a", "changed.pdf", "application/pdf", "changed"))
	claimed := strings.Repeat("0", 64)
	changed.SHA256 = claimed
	rec := b.passport("a", "1", nil, named, kept, deleted, foreign, changed)
	another := b.passport("a", "2", nil, public(b.upload("a", "other.pdf", "application/pdf", "other")))
	if err := b.server.orgFiles.Delete(t.Context(), deleted.FileID); err != nil {
		t.Fatal(err)
	}

	below := rec.DigitalLink + "/file/"
	b.opens(below+named.SHA256, "named")
	for name, asked := range map[string]string{
		"in the Passport and not public":                     kept.SHA256,
		"of the same Stage and not in the Passport":          unnamed.SHA256,
		"of another Organization":                            theirs.SHA256,
		"of another Organization, in the record of this one": foreign.SHA256,
		"of another Passport":                                another.Files[0].SHA256,
		"deleted":                                            deleted.SHA256,
		"with other content than the Passport says":          claimed,
		"by its id":                   named.FileID,
		"in capitals":                 strings.ToUpper(named.SHA256),
		"by the start of its SHA-256": named.SHA256[:32],
		"by nothing":                  "",
		"by a wildcard":               "*",
		"with a slash at the end":     named.SHA256 + "/",
		"with more below it":          named.SHA256 + "/x",
		"with an escaped slash":       "x%2F" + named.SHA256,
		"by an escaped letter":        fmt.Sprintf("%%%x%s", named.SHA256[0], named.SHA256[1:]),
	} {
		t.Run(name, func(t *testing.T) {
			filesBench{t, b.server}.refuses(below + asked)
		})
	}
	b.refuses(rec.DigitalLink + "/file%2F" + named.SHA256)
	b.refuses(rec.DigitalLink + "/files/" + named.SHA256)
	b.refuses(rec.DigitalLink + "0/file/" + named.SHA256)
}

// The same bytes in two places: only the place that is public counts.
func TestSameContentIsPublicOnlyWhereAPassportSaysSo(t *testing.T) {
	const content = "the same bytes"
	b := newFilesBench(t)
	mine, theirs := b.upload("a", "mine.pdf", "application/pdf", content), b.upload("b", "theirs.pdf", "application/pdf", content)
	twin := b.upload("a", "twin.pdf", "application/pdf", content)
	gone := b.upload("a", "gone.pdf", "application/pdf", content)
	if err := b.server.orgFiles.Delete(t.Context(), gone.FileID); err != nil {
		t.Fatal(err)
	}

	b.opens(theirs.Address(b.passport("b", "public", nil, public(theirs)).DigitalLink), content)
	b.refuses(mine.Address(b.passport("a", "kept", nil, mine).DigitalLink))
	b.refuses(mine.Address(b.passport("a", "none", nil).DigitalLink))

	twin.Label, mine.Label = "Twin", "Mine"
	got := b.opens(mine.Address(b.passport("a", "both", nil, mine, public(gone), public(twin)).DigitalLink), content)
	if name := got.Header().Get("Content-Disposition"); name != "inline; filename=Twin.pdf" {
		t.Errorf("Content-Disposition = %q, want the public one of the two", name)
	}
}

func TestFileOfAnInputOpensWhenItsOwnerMadeItPublic(t *testing.T) {
	b := newFilesBench(t)
	file, kept := b.upload("a", "a.pdf", "application/pdf", "open"), b.upload("a", "b.pdf", "application/pdf", "kept")
	other := b.passport("a", "other", nil)
	made := b.passport("a", "made", nil, public(file), kept)
	used := b.passport("b", "used", []org.DPPRecord{other, made}, public(file), public(kept))
	sold := b.passport("c", "sold", []org.DPPRecord{used, made}, public(file), public(kept))
	closed := b.passport("b", "closed", []org.DPPRecord{made}, file)
	beyond := b.passport("c", "beyond", []org.DPPRecord{closed}, public(file))
	for _, rec := range []org.DPPRecord{made, used, sold} {
		b.opens(file.Address(rec.DigitalLink), "open")
		b.refuses(kept.Address(rec.DigitalLink))
	}
	b.refuses(file.Address(closed.DigitalLink))
	b.refuses(file.Address(beyond.DigitalLink))

	// Without the Passport that made it public nothing proves that it is.
	lost := org.DPPRecord{Org: "a", Stream: "make", SubjectID: "lost", DigitalLink: "/01/x"}
	b.refuses(file.Address(b.passport("d", "orphan", []org.DPPRecord{lost}, public(file)).DigitalLink))
	b.refuses(file.Address(b.passport("d", "stranger", []org.DPPRecord{other}, public(file)).DigitalLink))
}

// A Stage that was seeded again can hold a Passport that is, by name, its own input.
func TestFileSearchEndsWhenPassportsNameEachOther(t *testing.T) {
	b := newFilesBench(t)
	file := public(b.upload("a", "a.pdf", "application/pdf", "content"))
	first := org.DPPRecord{Org: "b", Stream: "make", SubjectID: "first"}
	second := b.passport("c", "second", []org.DPPRecord{first}, file)
	rec := b.passport("b", "first", []org.DPPRecord{second}, file)
	b.refuses(file.Address(rec.DigitalLink))
}

type brokenFiles struct{ org.FileStore }

func (brokenFiles) Get(context.Context, string) (org.Upload, error) {
	return org.Upload{}, errors.New("secret detail")
}

type brokenPassports struct{ org.DPPStore }

func (brokenPassports) Get(context.Context, org.Scope, string) (org.DPPRecord, error) {
	return org.DPPRecord{}, errors.New("secret detail")
}

func TestPublicFileWhileAStoreIsDown(t *testing.T) {
	for name, breakDown := range map[string]func(*testArea){
		"files":     func(a *testArea) { a.orgFiles = brokenFiles{a.orgFiles} },
		"passports": func(a *testArea) { a.orgDPPs = brokenPassports{a.orgDPPs} },
	} {
		t.Run(name, func(t *testing.T) {
			b := newFilesBench(t)
			file := public(b.upload("a", "a.pdf", "application/pdf", "content"))
			rec := b.passport("b", "1", []org.DPPRecord{b.passport("a", "1", nil, file)}, file)
			breakDown(b.server)
			logs := capturePublicLog(t)
			got := b.ask(http.MethodGet, file.Address(rec.DigitalLink))
			if got.Code != http.StatusInternalServerError || strings.Contains(got.Body.String(), "secret") {
				t.Errorf("answer = %d %q, want a plain 500", got.Code, got.Body)
			}
			if !strings.Contains(logs.String(), "secret detail") {
				t.Errorf("the log does not name the cause: %q", logs)
			}
		})
	}
}

func TestPassportPageListsItsFiles(t *testing.T) {
	b := newFilesBench(t)
	opened, kept := public(b.upload("a", "Mario Rossi.pdf", "application/pdf", strings.Repeat("x", 1500))), b.upload("a", "Anna Bianchi.png", "image/png", "photo")
	opened.Label, kept.Label = "Certificate", "Photo"
	opened.Size = 1572864
	link := b.passport("a", "1/2", nil, opened, kept).DigitalLink
	for locale, words := range map[string][]string{
		"en": {"<h2>Files</h2>", "Kept by the Organization.", "application/pdf · 1.5 MB", "image/png · 1 KB"},
		"it": {"<h2>File</h2>", "Conservato dall&#39;organizzazione.", "application/pdf · 1,5 MB", "image/png · 1 KB"},
	} {
		req := httptest.NewRequest(http.MethodGet, link, nil)
		req.Header.Set("Accept-Language", locale)
		rr := httptest.NewRecorder()
		b.server.ServeHTTP(rr, req)
		body := rr.Body.String()
		for _, want := range append(words, `href="`+link+"/file/"+opened.SHA256+`">Certificate</a>`, ">Photo</span>", "SHA-256 "+opened.SHA256, "SHA-256 "+kept.SHA256) {
			if !strings.Contains(body, want) {
				t.Errorf("%s: the page lacks %q", locale, want)
			}
		}
		for _, secret := range []string{"Rossi", "Bianchi", opened.FileID, kept.FileID, "/file/" + kept.SHA256} {
			if strings.Contains(body, secret) {
				t.Errorf("%s: the page tells %q", locale, secret)
			}
		}
	}
	if body := b.ask(http.MethodGet, b.passport("a", "2", nil).DigitalLink).Body.String(); strings.Contains(body, "dpp-files") {
		t.Error("a Passport without files has a list of files")
	}
}

func TestPassportJSONNamesItsFilesAndLinksThePublicOnes(t *testing.T) {
	b := newFilesBench(t)
	opened, kept := public(b.upload("a", "Mario Rossi.pdf", "application/pdf", "opened")), b.upload("a", "kept.pdf", "application/pdf", "kept")
	rec := b.passport("a", "1", nil, opened, kept)
	body := b.ask(http.MethodGet, rec.DigitalLink+"?format=json").Body.String()
	var cred struct {
		CredentialSubject struct {
			RelatedDocument []untp.Link
			Characteristics struct{ Files []org.PassportFile }
		}
	}
	if err := json.Unmarshal([]byte(body), &cred); err != nil {
		t.Fatal(err)
	}
	links := cred.CredentialSubject.RelatedDocument
	want := untp.Link{LinkURL: "http://example.com" + opened.Address(rec.DigitalLink), LinkName: "Report", MediaType: "application/pdf", DigestMultibase: untp.SHA256Multibase(opened.SHA256)}
	if !slices.Equal(links, []untp.Link{want}) {
		t.Errorf("links %+v, want only %+v", links, want)
	}
	named := []org.PassportFile{opened, kept}
	named[0].FileID, named[1].FileID = "", ""
	if got := cred.CredentialSubject.Characteristics.Files; !slices.Equal(got, named) {
		t.Errorf("files %+v, want %+v", got, named)
	}
	for _, secret := range []string{"Rossi", "kept.pdf", opened.FileID, kept.FileID, "/file/" + kept.SHA256} {
		if strings.Contains(body, secret) {
			t.Errorf("the JSON tells %q", secret)
		}
	}
	b.opens(links[0].LinkURL, "opened")
}
