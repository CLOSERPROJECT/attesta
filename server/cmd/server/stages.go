package main

import (
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

type stagePages struct {
	site        *page.Site
	records     stageRecords
	categories  *taxonomy.Taxonomy
	people      identity.Store
	affiliation *affiliation.Affiliation
	guards      access.Guards
	now         func() time.Time
}

type stageRecords struct {
	Configs   org.ConfigStore
	Domains   org.DomainStore
	Passports org.PassportReader
}

func newStagePages(site *page.Site, records stageRecords, categories *taxonomy.Taxonomy, people identity.Store, affiliation *affiliation.Affiliation, guards access.Guards, now func() time.Time) stagePages {
	return stagePages{site: site, records: records, categories: categories, people: people, affiliation: affiliation, guards: guards, now: now}
}
