package main

import "testing"

func TestAppOrgPresentBoardModeKeepsTaskAndPreview(t *testing.T) {
	m := appOrgPresentBoardMode("pv-recovery")
	if m.Observer {
		t.Fatal("app mode must not force observer projection")
	}
	if m.Paths.TaskHref == nil || m.Paths.PreviewHref == nil || m.Paths.DetailHref == nil {
		t.Fatal("app mode must expose detail, task, and preview hrefs")
	}
}

func TestAdminOrgPresentBoardModeCouplesObserverAndReadOnlyPaths(t *testing.T) {
	m := adminOrgPresentBoardMode("feragame", "pv-recovery")
	if !m.Observer {
		t.Fatal("admin mode must force observer projection")
	}
	if m.Paths.TaskHref != nil || m.Paths.PreviewHref != nil {
		t.Fatal("admin mode must omit task and preview hrefs")
	}
	if m.Paths.DetailHref == nil {
		t.Fatal("admin mode still needs instance detail hrefs")
	}
}
