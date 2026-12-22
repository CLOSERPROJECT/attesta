package streams

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/mongoenv"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestMemoryRecords(t *testing.T) {
	runRecordsContract(t, NewMemoryRecords())
}

func TestMongoRecords(t *testing.T) {
	runRecordsContract(t, mongoRecords(t))
}

func mongoRecords(t *testing.T) *MongoRecords {
	t.Helper()
	if os.Getenv("MONGODB_URI") == "" {
		t.Skip("MONGODB_URI not set")
	}
	client, err := mongo.Connect(t.Context(), options.Client().ApplyURI(mongoenv.URI()).SetServerSelectionTimeout(5*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	db := client.Database(fmt.Sprintf("attesta_streams_%d", time.Now().UnixNano()))
	t.Cleanup(func() {
		_ = db.Drop(context.Background())
		_ = client.Disconnect(context.Background())
	})
	records := NewMongoRecords(db)
	if err := records.EnsureIndexes(t.Context()); err != nil {
		t.Fatal(err)
	}
	return records
}

func runRecordsContract(t *testing.T, records Records) {
	ctx := t.Context()
	list := func() []Record {
		t.Helper()
		out, err := records.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := list(); len(got) != 0 {
		t.Fatalf("empty store lists %+v", got)
	}

	second := Record{
		ID: "2", Slug: "glass", Status: Published,
		Text: Text{
			Names: localized.Text{"en": "Glass", "it": "Vetro"}, Descriptions: localized.Text{"en": "About glass"},
			SubCategory: SubCategory{Category: "materials", Slug: "glass"},
		},
		Confirmed: Map{
			Stages: []org.Scope{scope("a"), scope("b")}, Links: []org.PassportLink{{From: scope("a"), To: scope("b")}}, Material: "sand",
		},
		UpdatedAt: time.Date(2026, 12, 22, 10, 0, 0, 5e6, time.UTC),
	}
	saved, err := records.Save(ctx, second)
	if err != nil {
		t.Fatal(err)
	}
	second.Revision = 1
	if !reflect.DeepEqual(saved, second) {
		t.Errorf("saved = %+v, want %+v", saved, second)
	}
	if _, err := records.Save(ctx, Record{ID: "1", Slug: "steel"}); err != nil {
		t.Fatal(err)
	}
	if got := list(); len(got) != 2 || got[0].ID != "1" || !reflect.DeepEqual(got[1], second) {
		t.Errorf("list = %+v, want record 1, then %+v", got, second)
	}

	second = list()[1]
	saved.Names["en"] = "Edited after saving"
	list()[1].Names["en"] = "Edited after reading"
	if got := list()[1].Names["en"]; got != "Glass" {
		t.Errorf("stored name = %q: it changed without a save", got)
	}

	for name, stale := range map[string]Record{
		"slug of another record, new":  {ID: "3", Slug: "glass"},
		"slug of another record":       {ID: "1", Slug: "glass", Revision: 1},
		"record that exists, as new":   {ID: "2", Slug: "other"},
		"older revision":               {ID: "2", Slug: "glass", Revision: 7},
		"record that is not there yet": {ID: "3", Slug: "other", Revision: 1},
	} {
		if _, err := records.Save(ctx, stale); !errors.Is(err, ErrRecordChanged) {
			t.Errorf("%s: err = %v, want ErrRecordChanged", name, err)
		}
	}
	if got := list(); len(got) != 2 || !reflect.DeepEqual(got[1], second) {
		t.Errorf("a refused save wrote something: %+v", got)
	}

	second.Status, second.Confirmed = Draft, Map{}
	if saved, err = records.Save(ctx, second); err != nil || saved.Revision != 2 {
		t.Fatalf("saved = %+v, %v, want revision 2", saved, err)
	}
	if got := list()[1]; !reflect.DeepEqual(got, saved) {
		t.Errorf("stored = %+v, want %+v", got, saved)
	}

	if err := records.Clear(ctx); err != nil {
		t.Fatal(err)
	}
	if got := list(); len(got) != 0 {
		t.Errorf("cleared store lists %+v", got)
	}
	second.ID, second.Revision = "9", 0
	if _, err := records.Save(ctx, second); err != nil {
		t.Errorf("a slug is still taken after Clear: %v", err)
	}
}

func TestMongoRecordsReportFailures(t *testing.T) {
	records := mongoRecords(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, listErr := records.List(ctx)
	_, saveErr := records.Save(ctx, Record{ID: "1"})
	for name, err := range map[string]error{"list": listErr, "save": saveErr, "indexes": records.EnsureIndexes(ctx)} {
		if err == nil || errors.Is(err, ErrRecordChanged) {
			t.Errorf("%s: err = %v, want the failure of the database", name, err)
		}
	}
}
