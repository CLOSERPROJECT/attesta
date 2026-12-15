package org

// exprDomain is a Domain as expressions see it. Build one per projection call and
// never keep it: the bag is a snapshot, so a Domain changed afterwards needs a new one.
type exprDomain struct {
	Domain
	catalogs map[string]any
	bag      map[string]any
}

func newExprDomain(d Domain, catalogs map[string]any) *exprDomain {
	return &exprDomain{Domain: d, catalogs: catalogs}
}

// bindings returns a fresh top-level map on every call: callers add $instance.label,
// $today, $value and aliases. The shared $domain bag below it must stay untouched.
func (e *exprDomain) bindings(jobInstanceID string, stream *streamBinding) ExprBindings {
	if e.bag == nil {
		e.bag = domainBag(e.Domain)
	}
	b := ExprBindings{
		"domain":   e.bag,
		"catalogs": catalogsBag(e.catalogs),
	}
	if jobInstanceID != "" {
		b["instance"] = map[string]any{"id": jobInstanceID}
	}
	bindStream(b, stream)
	return b
}

func domainBag(d Domain) map[string]any {
	entityMaps := d.EntityMaps()
	bag := make(map[string]any, len(entityMaps)+1)
	for kind, m := range entityMaps {
		bag[kind] = entityMapToAny(m)
	}
	// JSON field names (jobId, taskId, …) so readyWhen can filter like form bindings.
	subs := make([]any, len(d.Submissions))
	for i, s := range d.Submissions {
		subs[i] = deepCloneJSON(s)
	}
	bag["submissions"] = subs
	return bag
}
