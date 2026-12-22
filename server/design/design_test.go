package design

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The server answers 404 on these, so /docs must not offer them.
var removedAddresses = []string{
	"/api/catalog", "formata", "org-{", "/events", "/substep", "/content", "/downloads",
	"/files.zip", "/notarized.json", "/merkle.json", "/attachment",
}

func TestDesignDescribesNoRemovedAddress(t *testing.T) {
	src, err := os.ReadFile("design.go")
	if err != nil {
		t.Fatal(err)
	}
	routes := regexp.MustCompile(`(?:GET|POST|PUT|PATCH|DELETE)\("([^"]*)"\)`).FindAllStringSubmatch(string(src), -1)
	if len(routes) == 0 {
		t.Fatal("found no addresses; the pattern is probably broken")
	}
	for _, route := range routes {
		for _, removed := range removedAddresses {
			if strings.Contains(route[1], removed) {
				t.Errorf("design describes removed address %q", route[1])
			}
		}
	}
}
