package org

import (
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/publicorigin"
)

// OrgAppBaseURL is the Living SPA stream entry: public origin + "/app/{stream}".
// Empty when origin or stream is unset. Bound as $qrEndpoint for onSubmit.http
// so cold scans land in the right stream. Callers supply origin (cmd/server
// uses publicorigin.FromEnv); org does not read process env.
func OrgAppBaseURL(origin, stream string) string {
	base := publicorigin.Normalize(origin)
	stream = strings.TrimSpace(stream)
	if base == "" || stream == "" {
		return ""
	}
	return base + AppOrgStreamEntryPath(stream)
}

// SubmitBindingsForStream builds ops JSONata vars for onSubmit.http (e.g. $qrEndpoint).
// Nil when nothing to inject.
func SubmitBindingsForStream(origin, stream string) ExprBindings {
	if ep := OrgAppBaseURL(origin, stream); ep != "" {
		return ExprBindings{"qrEndpoint": ep}
	}
	return nil
}
