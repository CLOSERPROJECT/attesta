package main

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/signing"
	"github.com/CLOSERPROJECT/attesta/server/internal/signing/signingtest"
)

func TestLogRequests(t *testing.T) {
	var logs bytes.Buffer
	oldWriter := log.Writer()
	oldFlags := log.Flags()
	oldPrefix := log.Prefix()
	log.SetOutput(&logs)
	log.SetFlags(0)
	log.SetPrefix("")
	t.Cleanup(func() {
		log.SetOutput(oldWriter)
		log.SetFlags(oldFlags)
		log.SetPrefix(oldPrefix)
	})

	handler := logRequests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("ok"))
	}))

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusCreated)
	}
	if rec.Body.String() != "ok" {
		t.Fatalf("body = %q, want %q", rec.Body.String(), "ok")
	}
	line := strings.TrimSpace(logs.String())
	if !strings.Contains(line, "GET /ping") {
		t.Fatalf("log line = %q, want method and path", line)
	}
	if !strings.Contains(line, "/ping ") {
		t.Fatalf("log line = %q, want elapsed duration", line)
	}
}

func TestLogRequestsLetsAHandlerSetADeadline(t *testing.T) {
	server := httptest.NewServer(logRequests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := http.NewResponseController(w).SetReadDeadline(time.Now().Add(time.Minute)); err != nil {
			t.Error("an upload that stalls would hold its place for ever: ", err)
		}
	})))
	defer server.Close()
	res, err := http.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
}

func TestOrgAPIIsMadeOfTheRecordsAndTheSettings(t *testing.T) {
	records, tasks, effects := memoryRecords(), org.DenyAllAuthorizer{}, &org.FakeHttpPort{}
	service := org.NewSidecarHttpPort("http://org-http:8090", "token", nil)
	set := settings{maxFileBytes: 1024, publicOrigin: "https://plant.example", orgHTTP: service, signing: signingtest.Keys(t, "https://plant.example")}
	api := orgAPI(records, access.Guards{}, tasks, effects, set)
	if api.DomainLoader.MaxFileBytes != 1024 || api.TaskCommitter.MaxFileBytes != 1024 || api.Files.MaxBytes != 1024 {
		t.Errorf("limits: %d, %d, %d", api.DomainLoader.MaxFileBytes, api.TaskCommitter.MaxFileBytes, api.Files.MaxBytes)
	}
	if api.DomainLoader.LinkStore != records.links || api.TaskCommitter.LinkStore != records.links {
		t.Errorf("links: %T, %T", api.DomainLoader.LinkStore, api.TaskCommitter.LinkStore)
	}
	if api.DomainLoader.DPPs != records.passports || api.TaskCommitter.DPPs != records.passports || api.DPPs != records.passports {
		t.Errorf("Passports: %T, %T, %T", api.DomainLoader.DPPs, api.TaskCommitter.DPPs, api.DPPs)
	}
	if api.TaskCommitter.Changes != records.changes || api.Changes != records.changes {
		t.Errorf("changes: %p, %p, want %p", api.TaskCommitter.Changes, api.Changes, records.changes)
	}
	if api.TaskCommitter.Files != records.files || api.Files.Files != records.files {
		t.Errorf("files: %T, %T", api.TaskCommitter.Files, api.Files.Files)
	}
	if api.TaskCommitter.Authorizer != tasks || api.Files.Authorizer != tasks {
		t.Errorf("authorizers: %T, %T", api.TaskCommitter.Authorizer, api.Files.Authorizer)
	}
	if api.TaskCommitter.HttpPort != effects || api.TaskCommitter.PublicOrigin != "https://plant.example" || api.Artifacts != service {
		t.Errorf("effects = %T, origin = %q, artifacts = %v", api.TaskCommitter.HttpPort, api.TaskCommitter.PublicOrigin, api.Artifacts)
	}
	if api.TaskCommitter.Signer != set.signing {
		t.Errorf("signer = %v, want the keys of the settings", api.TaskCommitter.Signer)
	}
	if api.TaskCommitter.Signatures != set.signing {
		t.Errorf("signatures = %v, want the keys of the settings", api.TaskCommitter.Signatures)
	}
	set.signing = new(signing.Keys)
	if unsigned := orgAPI(records, access.Guards{}, tasks, effects, set); unsigned.TaskCommitter.Signer != nil || unsigned.TaskCommitter.Signatures != nil {
		t.Error("without a key there is a signer or a checker, so no Passport could be issued")
	}
}

func TestTaskEffectsGoToTheServiceWhenThereIsOne(t *testing.T) {
	service := org.NewSidecarHttpPort("http://org-http:8090", "token", nil)
	if got := taskEffects(service); got != service {
		t.Errorf("with a service: %#v", got)
	}
	if got := taskEffects(nil); got != (org.UnconfiguredHttpPort{}) {
		t.Errorf("without: %#v", got)
	}
}

func TestServerCleansUpUploadsThatNobodyTook(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		records := memoryRecords()
		if _, err := records.files.Save(t.Context(), org.Upload{Org: "acme", Stream: "s", UploadedAt: time.Now().AddDate(0, 0, -5)}, strings.NewReader("x"), 10, nil); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		go removeUnusedFiles(ctx, records)
		synctest.Wait()
		if left, err := records.files.ListUploadedBefore(t.Context(), time.Now(), org.UploadCursor{}, 10); err != nil || len(left) != 0 {
			t.Fatalf("left = %v, %v", left, err)
		}
		cancel()
	})
}

// pagetest.Site stands in for functions that no area brings, so it cannot find this out.
func TestAreasBringEveryTemplateFunction(t *testing.T) {
	if _, err := page.Load(page.Settings{Files: os.DirFS(pagetest.Folder())}, areaTemplateFuncs()...); err != nil {
		t.Fatal(err)
	}
}

func TestTheClockOfTheServerIsInUTC(t *testing.T) {
	if at := now(); at.Location() != time.UTC || time.Since(at).Abs() > time.Minute {
		t.Errorf("now() = %v", at)
	}
}
