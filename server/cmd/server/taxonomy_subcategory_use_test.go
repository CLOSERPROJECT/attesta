package main

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
)

type subCategoryUseBench struct{ *adminStreamsBench }

// newSubCategoryUseBench has the same sub-category slug in two categories.
func newSubCategoryUseBench(t *testing.T) subCategoryUseBench {
	t.Helper()
	b := subCategoryUseBench{newAdminStreamsBench(t)}
	for _, category := range []string{"energy", "metals"} {
		if _, err := b.store.CreateCategory(t.Context(), Category{Slug: category, Names: english(category), Icon: "weee"}); err != nil {
			t.Fatal(err)
		}
		if _, err := b.store.CreateSubCategory(t.Context(), SubCategory{CategorySlug: category, Slug: "solar", Names: english("Solar"), Icon: "weee"}); err != nil {
			t.Fatal(err)
		}
	}
	b.server.ensureOrgStores()
	return b
}

func (b subCategoryUseBench) stage(name, category, sub string, materials ...string) {
	b.Helper()
	b.putConfig(org.OrgConfig{
		Org:    name,
		Stream: &org.StreamConfig{Key: "s", Title: name, CategorySlug: category, SubCategorySlug: sub, Materials: materials},
		DPP:    &org.DPPConfig{Subject: org.DPPSubjectConfig{Entity: "item"}},
	})
}

// record names a new Stream under the sub-category.
func (b subCategoryUseBench) record(key, category, sub string) streams.Record {
	b.Helper()
	record, err := b.server.streams.SaveText(b.Context(), key, 0, streams.Text{
		Names:       english(key),
		SubCategory: streams.SubCategory{Category: category, Slug: sub},
	})
	if err != nil {
		b.Fatal(err)
	}
	return record
}

// page is /admin/categories, and whether the sub-category offers a delete.
func (b subCategoryUseBench) page(category string) (body string, deletable bool) {
	b.Helper()
	rec := b.do(http.MethodGet, "/admin/categories", platformAdminSessionValue(), nil)
	if rec.Code != http.StatusOK {
		b.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	body = html.UnescapeString(rec.Body.String())
	return body, strings.Contains(body, `<dialog id="delete-sub-`+category+`-solar"`)
}

func (b subCategoryUseBench) delete(category string) string {
	b.Helper()
	rec := b.do(http.MethodPost, "/admin/categories/"+category+"/subcategories", platformAdminSessionValue(),
		url.Values{"intent": {"delete"}, "slug": {"solar"}})
	if rec.Code != http.StatusOK {
		b.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	return html.UnescapeString(rec.Body.String())
}

func (b subCategoryUseBench) kept(category string) bool {
	_, err := b.store.GetSubCategoryBySlug(b.Context(), category, "solar")
	return err == nil
}

// refuses checks that the page and a hand-made POST give the same answer.
func (b subCategoryUseBench) refuses(category, key string) {
	b.Helper()
	for _, locale := range []string{"en", "it"} {
		b.locale = locale
		reason := b.cats[locale].T(key)
		body, deletable := b.page(category)
		describedBy := `aria-describedby="why-sub-` + category + `-solar"`
		shown := `id="why-sub-` + category + `-solar">` + reason + `</p>`
		if deletable || !strings.Contains(body, describedBy) || !strings.Contains(body, shown) {
			b.Errorf("%s: want a disabled delete described by %q, got:\n%s", locale, reason, body)
		}
		if body := b.delete(category); !strings.Contains(body, `platform-admin-taxonomy-panel-error">`+reason+`<`) {
			b.Errorf("%s: POST did not answer %q, got:\n%s", locale, reason, body)
		}
		if !b.kept(category) {
			b.Fatalf("%s: %s/solar was deleted", locale, category)
		}
	}
	b.locale = "en"
}

func (b subCategoryUseBench) deletes(category string) {
	b.Helper()
	if _, deletable := b.page(category); !deletable {
		b.Errorf("%s/solar should offer a delete", category)
	}
	b.delete(category)
	if b.kept(category) {
		b.Errorf("%s/solar was not deleted", category)
	}
}

func wantInUse(t *testing.T, err error, want streams.Use) {
	t.Helper()
	var inUse subCategoryInUseError
	if !errors.Is(err, ErrSubCategoryInUse) || !errors.As(err, &inUse) || inUse.use != want {
		t.Fatalf("err = %v, want in use %+v", err, want)
	}
}

func TestSubCategoryUsedByAStage(t *testing.T) {
	b := newSubCategoryUseBench(t)
	b.stage("a", "energy", "solar")
	b.stage("b", "energy", "solar")
	b.refuses("energy", adminTaxonomyInUseByStage)
	b.deletes("metals")
}

func TestSubCategoryUsedByAnUnplacedStage(t *testing.T) {
	b := newSubCategoryUseBench(t)
	b.putConfig(org.OrgConfig{
		Org:    "final",
		Stream: &org.StreamConfig{Key: "s", Title: "final", Materials: []string{"tin"}},
		DPP:    &org.DPPConfig{Subject: org.DPPSubjectConfig{Entity: "item"}},
		Domain: org.DomainConfig{Entities: map[string]org.EntityKindSpec{"item": {Inputs: map[string]org.PassportInputSpec{
			"a": {From: org.PassportSources{{Org: "other", Stream: "s"}}},
		}}}},
	})
	b.stage("other", "energy", "solar", "zinc")
	overview, err := b.server.streams.Overview(t.Context())
	if err != nil || len(overview.Unplaced) != 1 {
		t.Fatalf("unplaced = %+v, %v; want one", overview.Unplaced, err)
	}
	b.refuses("energy", adminTaxonomyInUseByStage)
}

func TestSubCategoryUsedByAStreamRecord(t *testing.T) {
	for _, state := range []string{"draft", "published", "gone"} {
		t.Run(state, func(t *testing.T) {
			b := newSubCategoryUseBench(t)
			b.stage("a", "", "")
			record := b.record("a--s", "energy", "solar")
			if state != "draft" {
				overview, err := b.server.streams.Overview(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				review, err := overview.Find(record.ID)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := b.server.streams.Publish(t.Context(), record.ID, review.Seen()); err != nil {
					t.Fatal(err)
				}
			}
			if state == "gone" {
				b.remove("a")
			}
			b.refuses("energy", adminTaxonomyInUseByStream)
			b.deletes("metals")
		})
	}
}

func TestSubCategoryUsedByAStageAndAStreamRecord(t *testing.T) {
	b := newSubCategoryUseBench(t)
	b.stage("a", "energy", "solar")
	b.record("a--s", "energy", "solar")
	b.refuses("energy", adminTaxonomyInUseByBoth)
}

func TestSubCategoryUsedByAFormataStream(t *testing.T) {
	b := newSubCategoryUseBench(t)
	if _, err := b.store.SaveFormataBuilderStream(t.Context(), FormataBuilderStream{
		Stream: minimalCategorizedWorkflowYAML("  categorySlug: energy\n  subCategorySlug: solar\n"),
	}); err != nil {
		t.Fatal(err)
	}
	b.refuses("energy", adminTaxonomyInUseByStage)
	b.deletes("metals")
}

func TestUnusedSubCategoryIsDeleted(t *testing.T) {
	b := newSubCategoryUseBench(t)
	b.stage("a", "", "")
	b.deletes("energy")
}

type unlistableConfigs struct{ org.ConfigStore }

func (unlistableConfigs) ListActive(context.Context) ([]org.ActiveConfig, error) {
	return nil, errors.New("configs down")
}

func TestSubCategoryIsKeptWhenItsUseCannotBeChecked(t *testing.T) {
	b := newSubCategoryUseBench(t)
	b.server.streams = streams.NewCatalog(unlistableConfigs{b.server.orgConfigs}, streams.NewMemoryRecords())

	b.refuses("energy", adminTaxonomyUseUnknown)
}
