# Worklist standing is server law; nest Collapsible open state is SPA Timeline presentation

Admin first-load hid forMyRole leaves under collapsed nests when DTO `expanded` stayed act-now (todo/active). Widening server `expanded` would still leave Show-all sticky chrome on the client and overload Worklist projection with presentation.

**Decision:** the line runs between **standing** and **open state**.

- **Standing is server Worklist law:** Task status, Now / Later / For you, `canStart`, Provisional starts, member chips and their status rollup, `orgActionable`, and the DTO `expanded` act-now hint (true only for todo/active nests). The server never stamps `expanded` beyond that hint: not from forMyRole, not from projected children, not for done or preview boards.
- **Open state is SPA Timeline presentation:** which nest Collapsible is open at first paint and after Show-all toggles. That includes the done stream instance board and the boot preview, which open every nest. The server-rendered admin Org instance page is a presentation adapter too and opens a done board itself. Nothing but the act-now hint reads DTO `expanded`.

Placement of the stream page itself (tabs, History chrome) is [ADR-0024](0024-org-stream-page-assembly-in-cmd.md).

**Considered options:** Widen server `expanded` to fix admin first-load visibility, or to open done and preview boards, rejected: still needs the client Show-all seam, and blurs [ADR-0005](0005-org-worklist-server-projection.md)'s Worklist-vs-SPA boundary for presentation chrome.

**Amends [ADR-0005](0005-org-worklist-server-projection.md):** Worklist may ship act-now nest hints (`expanded`); nest Collapsible open stays Timeline presentation.
