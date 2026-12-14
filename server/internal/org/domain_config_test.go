package org

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestOrgConfigDomainJSONShape(t *testing.T) {
	t.Parallel()
	in := `{"id":"x","timezone":"UTC","domain":{"entities":{"lot":{"fields":["a","b"]},"truck":{}}},"jobs":{}}`
	var cfg OrgConfig
	if err := json.Unmarshal([]byte(in), &cfg); err != nil {
		t.Fatal(err)
	}
	if got := cfg.Domain.Entities["lot"].Fields; len(got) != 2 || got[1] != "b" {
		t.Fatalf("lot fields = %#v", got)
	}
	out, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"domain":{"entities":{"lot":{"fields":["a","b"]},"truck":{}}}`) {
		t.Fatalf("domain JSON = %s", out)
	}
	out, err = json.Marshal(OrgConfig{ID: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), `"domain"`) {
		t.Fatalf("empty domain must be omitted: %s", out)
	}
}
