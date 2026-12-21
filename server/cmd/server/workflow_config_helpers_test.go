package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

type failingListFormataStore struct {
	*MemoryStore
	err error
}

func (s *failingListFormataStore) ListFormataBuilderStreams(_ context.Context) ([]FormataBuilderStream, error) {
	return nil, s.err
}

// installPackIntoFormata copies Stream YAML from configDir into Formata when
// Formata is empty. Use this instead of relying on a runtime disk catalog.
func installPackIntoFormata(t *testing.T, store Store, configDir string) {
	t.Helper()
	if err := ensureEmptyFormataBuilderStreams(t.Context(), store, configDir, time.Now); err != nil {
		t.Fatalf("installPackIntoFormata: %v", err)
	}
}

func newServerWithPackCatalog(t *testing.T, configDir string) (*Server, *MemoryStore) {
	t.Helper()
	store := NewMemoryStore()
	installPackIntoFormata(t, store, configDir)
	return &Server{store: store, configDir: configDir}, store
}

func catalogKeyByWorkflowName(catalog map[string]RuntimeConfig, name string) (string, RuntimeConfig, bool) {
	for key, cfg := range catalog {
		if cfg.Workflow.Name == name {
			return key, cfg, true
		}
	}
	return "", RuntimeConfig{}, false
}

// mustPackCatalogKey installs the pack into Formata and returns the runtime
// catalog key for the named Stream.
func mustPackCatalogKey(t *testing.T, store Store, configDir, workflowName string) string {
	t.Helper()
	installPackIntoFormata(t, store, configDir)
	catalog, err := loadWorkflowCatalog(t.Context(), store)
	if err != nil {
		t.Fatalf("loadWorkflowCatalog: %v", err)
	}
	key, _, ok := catalogKeyByWorkflowName(catalog, workflowName)
	if !ok {
		t.Fatalf("catalog missing workflow %q", workflowName)
	}
	return key
}

func writeWorkflowConfig(t *testing.T, path, name, inputType string, description ...string) {
	t.Helper()
	writeWorkflowConfigWithCategories(t, path, name, inputType, "", "", description...)
}

const (
	publicHomeTestCategorySlug    = "supply-chain"
	publicHomeTestSubCategorySlug = "procurement"
)

func writePublicHomeWorkflowConfig(t *testing.T, path, name, inputType string, description ...string) {
	t.Helper()
	writeWorkflowConfigWithCategories(t, path, name, inputType, publicHomeTestCategorySlug, publicHomeTestSubCategorySlug, description...)
}

func writeWorkflowConfigWithCategories(t *testing.T, path, name, inputType, categorySlug, subCategorySlug string, description ...string) {
	t.Helper()
	normalizedInputType := strings.TrimSpace(inputType)
	switch strings.ToLower(normalizedInputType) {
	case "string", "text", "number", "file":
		normalizedInputType = "formata"
	}
	schema := ""
	if strings.EqualFold(normalizedInputType, "formata") {
		schema = "          schema:\n" +
			"            type: object\n"
	}
	categoryLines := ""
	if strings.TrimSpace(categorySlug) != "" && strings.TrimSpace(subCategorySlug) != "" {
		categoryLines = "  categorySlug: \"" + categorySlug + "\"\n" +
			"  subCategorySlug: \"" + subCategorySlug + "\"\n"
	}
	content := "workflow:\n" +
		"  name: \"" + name + "\"\n" +
		categoryLines +
		func() string {
			if len(description) == 0 || strings.TrimSpace(description[0]) == "" {
				return ""
			}
			return "  description: \"" + description[0] + "\"\n"
		}() +
		"  steps:\n" +
		"    - id: \"1\"\n" +
		"      title: \"Step 1\"\n" +
		"      order: 1\n" +
		"      organization: \"org1\"\n" +
		"      substeps:\n" +
		"        - id: \"1.1\"\n" +
		"          title: \"Input\"\n" +
		"          order: 1\n" +
		"          roles: [\"dep1\"]\n" +
		"          inputKey: \"value\"\n" +
		"          inputType: \"" + normalizedInputType + "\"\n" +
		schema +
		"organizations:\n" +
		"  - slug: \"org1\"\n" +
		"    name: \"Organization 1\"\n" +
		"roles:\n" +
		"  - orgSlug: \"org1\"\n" +
		"    slug: \"dep1\"\n" +
		"    name: \"Department 1\"\n" +
		"users:\n" +
		"  - id: \"u1\"\n" +
		"    name: \"User 1\"\n" +
		"    departmentId: \"dep1\"\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp config %s: %v", path, err)
	}
}

func writePublicHomeWorkflowConfigWithDPP(t *testing.T, path, dppBlock string) {
	t.Helper()
	content := "workflow:\n" +
		"  name: \"Workflow\"\n" +
		"  categorySlug: \"" + publicHomeTestCategorySlug + "\"\n" +
		"  subCategorySlug: \"" + publicHomeTestSubCategorySlug + "\"\n" +
		"  steps:\n" +
		"    - id: \"1\"\n" +
		"      title: \"Step 1\"\n" +
		"      order: 1\n" +
		"      organization: \"org1\"\n" +
		"      substeps:\n" +
		"        - id: \"1.1\"\n" +
		"          title: \"Input\"\n" +
		"          order: 1\n" +
		"          roles: [\"dep1\"]\n" +
		"          inputKey: \"value\"\n" +
		"          inputType: \"formata\"\n" +
		"          schema:\n" +
		"            type: object\n" +
		"organizations:\n" +
		"  - slug: \"org1\"\n" +
		"    name: \"Organization 1\"\n" +
		"roles:\n" +
		"  - orgSlug: \"org1\"\n" +
		"    slug: \"dep1\"\n" +
		"    name: \"Department 1\"\n" +
		"users:\n" +
		"  - id: \"u1\"\n" +
		"    name: \"User 1\"\n" +
		"    departmentId: \"dep1\"\n" +
		"dpp:\n" + dppBlock
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp config %s: %v", path, err)
	}
}

func writeWorkflowConfigWithDPP(t *testing.T, path, dppBlock string) {
	t.Helper()
	content := "workflow:\n" +
		"  name: \"Workflow\"\n" +
		"  steps:\n" +
		"    - id: \"1\"\n" +
		"      title: \"Step 1\"\n" +
		"      order: 1\n" +
		"      organization: \"org1\"\n" +
		"      substeps:\n" +
		"        - id: \"1.1\"\n" +
		"          title: \"Input\"\n" +
		"          order: 1\n" +
		"          roles: [\"dep1\"]\n" +
		"          inputKey: \"value\"\n" +
		"          inputType: \"formata\"\n" +
		"          schema:\n" +
		"            type: object\n" +
		"organizations:\n" +
		"  - slug: \"org1\"\n" +
		"    name: \"Organization 1\"\n" +
		"roles:\n" +
		"  - orgSlug: \"org1\"\n" +
		"    slug: \"dep1\"\n" +
		"    name: \"Department 1\"\n" +
		"users:\n" +
		"  - id: \"u1\"\n" +
		"    name: \"User 1\"\n" +
		"    departmentId: \"dep1\"\n" +
		"dpp:\n" + dppBlock
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp config %s: %v", path, err)
	}
}

func minimalCategorizedWorkflowYAML(categoryLines string) string {
	return `
workflow:
  name: "Workflow"
` + categoryLines + `  steps:
    - id: "1"
      title: "Step 1"
      order: 1
      organization: "org1"
      substeps:
        - id: "1.1"
          title: "Input"
          order: 1
          roles: ["dep1"]
          inputKey: "value"
          inputType: "formata"
          schema:
            type: object
organizations:
  - slug: "org1"
    name: "Organization 1"
roles:
  - orgSlug: "org1"
    slug: "dep1"
    name: "Department 1"
`
}

func workflowStreamYAML(name string) string {
	return "workflow:\n" +
		"  name: \"" + name + "\"\n" +
		"  description: \"demo\"\n" +
		"  steps:\n" +
		"    - id: \"1\"\n" +
		"      title: \"Step 1\"\n" +
		"      order: 1\n" +
		"      organization: \"org1\"\n" +
		"      substeps:\n" +
		"        - id: \"1.1\"\n" +
		"          title: \"Input\"\n" +
		"          order: 1\n" +
		"          roles: [\"dep1\"]\n" +
		"          inputKey: \"value\"\n" +
		"          inputType: \"formata\"\n" +
		"          schema:\n" +
		"            type: object\n" +
		"organizations:\n" +
		"  - slug: \"org1\"\n" +
		"    name: \"Org\"\n" +
		"roles:\n" +
		"  - orgSlug: \"org1\"\n" +
		"    slug: \"dep1\"\n" +
		"    name: \"Dep\"\n" +
		"users:\n" +
		"  - id: \"u1\"\n" +
		"    name: \"User 1\"\n" +
		"    departmentId: \"dep1\"\n"
}

func writeOrg2FirstThenOrg1WorkflowConfig(t *testing.T, path string) {
	t.Helper()
	content := `workflow:
  name: "Org2-first workflow"
  steps:
    - id: "1"
      title: "Step 1"
      order: 1
      organization: "org2"
      substeps:
        - id: "1.1"
          title: "Org 2 input"
          order: 1
          roles: ["dep2"]
          inputKey: "value"
          inputType: "formata"
          schema:
            type: object
    - id: "2"
      title: "Step 2"
      order: 2
      organization: "org1"
      substeps:
        - id: "2.1"
          title: "Org 1 input"
          order: 1
          roles: ["dep1"]
          inputKey: "value"
          inputType: "formata"
          schema:
            type: object
organizations:
  - slug: "org1"
    name: "Organization 1"
  - slug: "org2"
    name: "Organization 2"
roles:
  - orgSlug: "org1"
    slug: "dep1"
    name: "Department 1"
  - orgSlug: "org2"
    slug: "dep2"
    name: "Department 2"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write org2-first config: %v", err)
	}
}

func writeTwoOrgWorkflowConfig(t *testing.T, path string) {
	t.Helper()
	content := `workflow:
  name: "Two-org workflow"
  steps:
    - id: "1"
      title: "Step 1"
      order: 1
      organization: "org1"
      substeps:
        - id: "1.1"
          title: "Org 1 input"
          order: 1
          roles: ["dep1"]
          inputKey: "value"
          inputType: "formata"
          schema:
            type: object
    - id: "2"
      title: "Step 2"
      order: 2
      organization: "org2"
      substeps:
        - id: "2.1"
          title: "Org 2 input"
          order: 1
          roles: ["dep2"]
          inputKey: "value"
          inputType: "formata"
          schema:
            type: object
organizations:
  - slug: "org1"
    name: "Organization 1"
  - slug: "org2"
    name: "Organization 2"
roles:
  - orgSlug: "org1"
    slug: "dep1"
    name: "Department 1"
  - orgSlug: "org2"
    slug: "dep2"
    name: "Department 2"
users:
  - id: "u1"
    name: "User 1"
    departmentId: "dep1"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write two-org config: %v", err)
	}
}
