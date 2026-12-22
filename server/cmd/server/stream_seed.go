package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"gopkg.in/yaml.v3"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

type streamSeedEntry struct {
	Final       string         `yaml:"final"`
	Material    string         `yaml:"material"`
	Category    string         `yaml:"category"`
	Published   bool           `yaml:"published"`
	Name        localized.Text `yaml:"name"`
	Description localized.Text `yaml:"description"`
}

func (e streamSeedEntry) subCategory() streams.SubCategory {
	category, slug, _ := strings.Cut(e.Category, "/")
	return streams.SubCategory{Category: category, Slug: slug}
}

func (e streamSeedEntry) ends(s streams.Stream) bool {
	return s.Material == e.Material && slices.ContainsFunc(s.Finals, func(f org.Scope) bool { return f.Org+"/"+f.Stream == e.Final })
}

func loadStreamSeedFile(path string) ([]streamSeedEntry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var file struct {
		Streams []streamSeedEntry `yaml:"streams"`
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return file.Streams, nil
}

// seedStreams names the demo Streams. Every entry is checked before the first write:
// a half-written set would count as already seeded the next time.
func seedStreams(ctx context.Context, deps SeedDeps) error {
	if deps.StreamRecords == nil || deps.OrgConfigs == nil {
		return nil
	}
	catalog := streams.NewCatalog(deps.OrgConfigs, deps.StreamRecords)
	if deps.Replace {
		if err := catalog.Clear(ctx); err != nil {
			return err
		}
	}
	overview, err := catalog.Overview(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(overview.Reviews, func(r streams.Review) bool { return r.State != streams.New }) {
		return nil
	}
	configDir := strings.TrimSpace(deps.ConfigDir)
	if configDir == "" {
		configDir = workflowConfigDir()
	}
	entries, err := loadStreamSeedFile(filepath.Join(configDir, "streams.yaml"))
	if err != nil {
		return err
	}
	tree, err := taxonomy.New(deps.Store, page.Languages, nil).Tree(ctx, localized.Primary)
	if err != nil {
		return err
	}
	keys := make([]string, len(entries))
	for i, e := range entries {
		if keys[i], err = checkStreamSeedEntry(e, overview, tree); err != nil {
			return err
		}
		if slices.Contains(keys[:i], keys[i]) {
			return fmt.Errorf("%s: named twice", e.Final)
		}
	}
	for i, e := range entries {
		if err := seedStream(ctx, catalog, keys[i], e); err != nil {
			return fmt.Errorf("%s: %w", e.Final, err)
		}
	}
	return nil
}

func checkStreamSeedEntry(e streamSeedEntry, overview streams.Overview, tree []taxonomy.CategoryNode) (string, error) {
	for _, locale := range page.Languages {
		if e.Name.Clean()[locale] == "" || e.Description.Clean()[locale] == "" {
			return "", fmt.Errorf("%s: name and description are needed in %q", e.Final, locale)
		}
	}
	if at := e.subCategory(); !taxonomyHasPath(tree, at.Category, at.Slug) {
		return "", fmt.Errorf("%s: unknown category %q", e.Final, e.Category)
	}
	for _, r := range overview.Reviews {
		for _, s := range r.Streams {
			if e.ends(s) {
				return s.Key(), nil
			}
		}
	}
	return "", fmt.Errorf("no calculated stream ends at %q with material %q", e.Final, e.Material)
}

func seedStream(ctx context.Context, catalog *streams.Catalog, key string, e streamSeedEntry) error {
	record, err := catalog.SaveText(ctx, key, 0, streams.Text{Names: e.Name, Descriptions: e.Description, SubCategory: e.subCategory()})
	if err != nil || !e.Published {
		return err
	}
	overview, err := catalog.Overview(ctx)
	if err != nil {
		return err
	}
	review, err := overview.Find(record.ID)
	if err != nil {
		return err
	}
	_, err = catalog.Publish(ctx, record.ID, review.Seen())
	return err
}
