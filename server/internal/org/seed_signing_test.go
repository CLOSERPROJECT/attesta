package org

import (
	"encoding/json"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/signing/signingtest"
)

func TestSeededPassportsAreSigned(t *testing.T) {
	keys := signingtest.Keys(t, signingOrigin)
	staging, err := PlannedSeedStaging(5, seedDemoClockDay, DefaultSeedRNG)
	if err != nil {
		t.Fatal(err)
	}
	set, err := EmbeddedConfigSet()
	if err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]SeedTarget{"default": SeedTargetBoth, "Feragame": SeedTargetFeragameDomain} {
		passports := NewMemoryDPPStore()
		if _, err := SeedDemo(t.Context(), NewMemoryDomainStore(), NewMemoryConfigStore(), SeedOptions{
			DPPs: passports, Files: NewMemoryFileStore(), Staging: staging, ConfigSet: &set, Target: target,
			Signer: keys, PublicOrigin: signingOrigin,
		}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		streams := map[string]int{}
		for _, cfg := range set.Configs {
			scope := configScope(cfg)
			page, err := passports.List(t.Context(), PassportQuery{Sources: []PassportSource{{Org: scope.Org, Stream: scope.Stream}}, Limit: 100})
			if err != nil {
				t.Fatal(err)
			}
			for _, item := range page.Items {
				rec, err := passports.Get(t.Context(), scope, item.SubjectID)
				if err != nil {
					t.Fatal(err)
				}
				var credential struct {
					ID string `json:"id"`
				}
				if err := json.Unmarshal([]byte(signedPayload(t, keys, rec)), &credential); err != nil {
					t.Fatal(err)
				}
				if credential.ID != signingOrigin+rec.DigitalLink {
					t.Errorf("%s: signed for %s, want %s%s", name, credential.ID, signingOrigin, rec.DigitalLink)
				}
				streams[scope.Org]++
			}
		}
		if streams[FeragameScope().Org] == 0 || len(streams) < 2 {
			t.Errorf("%s: Passports by Organization: %v, want Feragame and the chains", name, streams)
		}
	}
}
