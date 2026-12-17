# Worklist `expanded` is act-now only; nest Collapsible open is SPA Timeline presentation

Admin first-load hid forMyRole leaves under collapsed nests when DTO `expanded` stayed act-now (todo/active). Widening server `expanded` from forMyRole or projected children would still leave Show-all sticky chrome on the client and overload Worklist projection with presentation.

**Decision:** Worklist/Timeline DTO `expanded` stays the act-now nest hint (todo/active via `timelineNestExpanded`). Do not stamp `expanded` from forMyRole or projected children. Nest Collapsible open—first paint when projected children, Show-all sticky chrome—is SPA **Timeline presentation** / nest-open policy, not server Worklist law.

**Considered options:** Widen server `expanded` to fix admin first-load visibility — rejected: still needs the client Show-all seam; blurs [ADR-0005](0005-org-worklist-server-projection.md)’s Worklist-vs-SPA boundary for presentation chrome.

**Amends [ADR-0005](0005-org-worklist-server-projection.md):** Worklist may ship act-now nest hints (`expanded`); nest Collapsible open stays Timeline presentation.
