package org

import (
	"reflect"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestPrintFiles(t *testing.T) {
	file := func(name string, size float64) map[string]any {
		return map[string]any{"fileId": "secret-id", "name": name, "type": "image/png", "size": size, "sha256": "abc"}
	}
	snapshot := map[string]any{
		"note":   "x",
		"photo":  file("a.png", 10),
		"panels": primitive.A{primitive.M{"id": "P", "reports": []any{file("b.pdf", 1.25*(1<<20)), file("c.pdf", 25<<20)}}},
	}
	want := map[string]any{
		"note":   "x",
		"photo":  "a.png (1 KB, SHA-256 abc)",
		"panels": []any{map[string]any{"id": "P", "reports": []any{"b.pdf (1.3 MB, SHA-256 abc)", "c.pdf (25 MB, SHA-256 abc)"}}},
	}
	if got := PrintFiles(snapshot); !reflect.DeepEqual(got, want) {
		t.Errorf("PrintFiles = %v, want %v", got, want)
	}
	if _, kept := snapshot["photo"].(map[string]any); !kept {
		t.Error("PrintFiles changed the record it printed")
	}
}

func TestAMeasureSplitByAFileNamesIt(t *testing.T) {
	if got := measureKeyOf(map[string]any{"fileId": "f", "name": "a.png"}); got != "a.png" {
		t.Errorf("measureKeyOf = %q", got)
	}
}
