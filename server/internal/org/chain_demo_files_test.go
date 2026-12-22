package org

import (
	"bytes"
	"context"
	"image"
	"io"
	"slices"
	"strings"
	"testing"
)

func fileDemoSet(t *testing.T) ConfigSet {
	t.Helper()
	const collect = "c/lab-a--chain-collect.yaml"
	return replayTestSet(t, func(files map[string]string) {
		for old, repl := range map[string]string{
			"weightKg: {type: number}\n": "weightKg: {type: number}\n" +
				"                      photos: {type: array, items: {type: string, format: file, accept: [image/*]}}\n" +
				"                      rows: {type: array, items: {type: object, properties: {report: {type: string, format: file}}}}\n",
			"set: {weightKg: $.weightKg}": "set: {weightKg: $.weightKg, photos: $.photos, rows: $.rows}",
		} {
			files[collect] = strings.Replace(files[collect], old, repl, 1)
		}
		files["c/demo.yaml"] = strings.Replace(files["c/demo.yaml"], "weightKg: 12}",
			"weightKg: 12, photos: [{file: a.jpg}, {file: b.jpg}], rows: [{report: {file: r.pdf}}]}", 1)
	})
}

func TestReplayUploadsTheFilesADemoNames(t *testing.T) {
	ctx := context.Background()
	set := fileDemoSet(t)
	configs, domains, dpps, files := NewMemoryConfigStore(), NewMemoryDomainStore(), NewMemoryDPPStore(), NewMemoryFileStore()
	if err := SeedConfigSet(ctx, domains, configs, dpps, set, ConfigSetSeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := ReplayChainDemos(ctx, domains, configs, dpps, files, set); err != nil {
		t.Fatal(err)
	}
	scope := Scope{Org: "lab-a", Stream: "chain-collect"}
	access := &FileAccess{Configs: configs, Domains: domains, Files: files}
	contents := map[string][]byte{}
	for _, id := range submittedFiles(t, domains, configs, scope, "B-1") {
		upload, err := access.shownFile(ctx, scope.Org, scope.Stream, "B-1", id)
		if err != nil {
			t.Fatalf("file %s: %v", id, err)
		}
		r, err := files.Open(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		contents[upload.Name], err = io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(contents) != 3 || !bytes.HasPrefix(contents["r.pdf"], []byte("%PDF-")) {
		t.Fatalf("files = %v", sortedKeys(contents))
	}
	if _, format, err := image.Decode(bytes.NewReader(contents["a.jpg"])); err != nil || format != "jpeg" {
		t.Fatalf("a.jpg: %s, %v", format, err)
	}
	if bytes.Equal(contents["a.jpg"], contents["b.jpg"]) {
		t.Fatal("two names gave the same sample")
	}
}

func submittedFiles(t *testing.T, domains OpenDomainStore, configs ConfigStore, scope Scope, instanceID string) []string {
	t.Helper()
	cfg, err := LoadActiveConfig(context.Background(), configs, scope)
	if err != nil {
		t.Fatal(err)
	}
	domain, err := ReadStreamInstanceDomain(context.Background(), domains, cfg, scope, instanceID)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, sub := range domain.Submissions {
		ids = append(ids, sub.Files...)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

func TestReplayWithoutAFileStoreNamesTheStepAndFile(t *testing.T) {
	ctx := context.Background()
	set := fileDemoSet(t)
	configs, domains, dpps := NewMemoryConfigStore(), NewMemoryDomainStore(), NewMemoryDPPStore()
	if err := SeedConfigSet(ctx, domains, configs, dpps, set, ConfigSetSeedOptions{}); err != nil {
		t.Fatal(err)
	}
	err := ReplayChainDemos(ctx, domains, configs, dpps, nil, set)
	if err == nil || !strings.Contains(err.Error(), "step 1") || !strings.Contains(err.Error(), "no file store") {
		t.Fatalf("err = %v", err)
	}
}

func TestDemoSamplesHaveTheTypeOfTheirName(t *testing.T) {
	for name, want := range map[string]string{
		"a.pdf": "application/pdf", "a.png": "image/png", "a.jpg": "image/jpeg", "a.zip": "application/zip",
		"a.csv": "text/csv", "a.json": "application/json", "a.txt": "text/plain", "a.pem": "text/plain", "a.jwt": "text/plain",
	} {
		content, err := demoSample(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := detectFileType(content, name); got != want {
			t.Errorf("%s: type %s, want %s", name, got, want)
		}
	}
	if _, err := demoSample("a.dwg"); err == nil || !strings.Contains(err.Error(), "a.dwg") {
		t.Fatalf("unknown extension: %v", err)
	}
}
