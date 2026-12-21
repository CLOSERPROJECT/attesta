# Chain 016: gallium-loops-demo

## Source

Legacy Stream `6a4ba9d3887c4ed15fd6f6db` ("Demo LOOPS", 6 steps, 6 orgs, 2 active instances in production; not migrated). Family gallium-dalp (015, 016, 017).

## Orgs

| slug | display name |
| --- | --- |
| organization-1 | Organization 1 |

(Already declared by chain 017; the other five orgs by chain 015.)

## Segments

No Config files in this folder: the chain is fully reused.

| # | Org | Stream | Legacy steps | Reused from |
| --- | --- | --- | --- | --- |
| 01 | organization-1 | gallium-ewaste-collection | 1 (1.1) | chain 017 `organization-1--gallium-ewaste-collection` |
| 02 to 06 | due2lab, critical, dockweiler, ifw, atlant-3d | gallium-v2-analysis, -recovery, -tmga, -precursor, -device | 2 to 6 | chain 015 |

Chain tree: identical to chain 017's.

## Hard calls

| # | Decision | Options | Why |
| --- | --- | --- | --- |
| 1 | Chain 016 holds only this CONVERSION.md. | Re-author a second copy | A diff of f6db against c195 shows only: Stream name ("Demo LOOPS" vs the e-waste name), role styling metadata (`color`/`border` CSS variables in f6db, bare `palette` in c195), property order, and c195 carrying category slugs (f6db has none). Schema, required flags, orgs and roles are the same, so under §7.4 step 3 the content is the same. |
| 2 | The 2 active production instances of f6db are not carried over (no migration of legacy Stream instances). | | Out of scope per ARCHITECTURE §9. |
| 3 | Role palettes: f6db's `var(--role-<name>-bg)` map to the bare names `violet`, `yellow`, `emerald`, `blue`, `lime`, `orange`, `teal`, `green`, `rose`, `pink`, which equal c195's palettes. | | Confirms the reuse is exact. |
| 4 | Because chain 016 has no streams of its own, it has no GTIN block use (no stream index issued). Chain number 016 stays reserved. | | GTIN rule per ARCHITECTURE §7.2 only applies to files. |

## Reuse

Everything: collection from chain 017, steps 2 to 6 from chain 015. Indium-wording fixes are those documented in chain 015 (hard call 2).

## Dropped or stubbed fields

None of its own; see chains 015 and 017.

## UI evaluation



**Works.** No Org streams in this folder (documentation of dropped loops only); nothing to evaluate.

**Issues.**
- none

**Fixed.** Config-level items marked (fixed) above, as fixups of this family's convert commit.

