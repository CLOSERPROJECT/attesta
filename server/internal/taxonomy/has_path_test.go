package taxonomy

import "testing"

func TestHasPath(t *testing.T) {
	tree := []CategoryNode{{Slug: "supply", SubCategories: []SubCategoryNode{{Slug: "buy"}}}}
	for _, tc := range []struct {
		category, sub string
		want          bool
	}{
		{" supply ", " buy ", true},
		{"supply", "sell", false},
		{"other", "buy", false},
		{"supply", "", false},
		{"", "buy", false},
	} {
		if got := HasPath(tree, tc.category, tc.sub); got != tc.want {
			t.Errorf("HasPath(%q, %q) = %v", tc.category, tc.sub, got)
		}
	}
}
