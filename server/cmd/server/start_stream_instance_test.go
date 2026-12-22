package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestStartStreamInstanceTemplatePostsToTheStartAddress(t *testing.T) {
	tmpl := parseTestTemplates(t)
	for name, tc := range map[string]struct {
		cardTrigger bool
		wantClass   string
	}{
		"card":   {cardTrigger: true, wantClass: `class="btn btn-primary btn-lg public-stream-card-start"`},
		"header": {cardTrigger: false, wantClass: `class="btn btn-primary"`},
	} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			view := StartStreamInstanceView{StartAction: "/my/streams/wf-a/instance/start", CardTrigger: tc.cardTrigger}
			if err := tmpl.ExecuteTemplate(&out, "start_stream_instance", view); err != nil {
				t.Fatalf("render: %v", err)
			}
			body := out.String()
			for _, want := range []string{
				tc.wantClass,
				`method="post"`,
				`action="/my/streams/wf-a/instance/start"`,
				`data-start-stream-direct`,
				testCatalogT(t, "stream_chrome_start"),
			} {
				if !strings.Contains(body, want) {
					t.Fatalf("missing %q in %s", want, body)
				}
			}
		})
	}
}
