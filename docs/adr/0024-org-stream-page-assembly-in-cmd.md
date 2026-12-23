# Org stream page assembly lives in the server, outside the Org engine; org projections emit facts

**Status:** accepted

The Org stream page has three tabs and a History view with columns, a legend, view options and a range form. Org Go evaluates Config; presentation belongs to the server around it ([ADR-0014](0014-org-config-as-stream.md), dumb executor).

**Decision:** `server/internal/stages` owns tab selection, the page body, the History page chrome and every view struct. `internal/org` exposes one projection entry per tab (Act now over the Open Domain, History over entity queries, Past instances over closed anchor instances) and layout facts as data, such as the measure plan (label and catalog split per shown measure). It never exposes page, tab or view types, or i18n keys. That package picks the tab, calls exactly one projection and maps the result. Admin and `/my` differ only by paths ([ADR-0017](0017-platform-admin-org-stream-seam.md)).

**Locked:**

- The placement above.
- Three tabs, in the order Act now, History, Past instances ([ADR-0022](0022-org-entity-refs-and-measures.md)).
- Only the selected tab is computed; the tabs are never re-merged into one projection.
- History's read stays a read-side filter ([ADR-0020](0020-org-open-domain.md)).

**May change without a new ADR:** Go names, file split, struct shapes, the layout facts' fields.

## Considered options

1. **An org-level stream page module that owns tab routing.** Rejected. Tabs, hrefs and refresh policy are page mechanics that differ by host (`/my`, admin); org would learn the server's URLs and modes.
2. **History's column plan and legend in org.** Rejected. Column order, legend dedupe and formatting are presentation; putting them in org puts view decisions into the executor. Org emits the facts the plan needs.
