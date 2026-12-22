# Chain 002 `indium-v1`

## Source

Legacy Stream `69b299c8077d885f85644b56` ("Indium recycling audit", 5 steps, 5 orgs, 4 active instances). Its byte-identical copy `6a6cbcb73c9e9e30c4bcc194` (c194) is ignored.

## Segments

| Org | Stream key | Legacy steps | Anchor kind | Inputs from | Passport |
| --- | --- | --- | --- | --- | --- |
| closing-the-loop | reused: `indium-v2-collection` | 1 | `batch` | none | reused |
| due2lab | reused: `indium-v2-analysis` | 2 | `sample` | closing-the-loop/indium-v2-collection/batch | reused |
| critical | reused: `indium-v2-recovery` | 3 | `recovery` | due2lab/indium-v2-analysis/sample | reused |
| dockweiler | reused: `indium-v2-tmin` | 4 | `canister` | critical/indium-v2-recovery/recovery | reused |
| ifw | reused: `indium-v2-precursor` | 5 | `precursor` | dockweiler/indium-v2-tmin/canister (many) | reused |

This chain folder holds no Config YAML on purpose: the v1 chain is exactly the first five links of chain 003 (`indium-v2`).

## Orgs

Same five orgs as chain 003 (closing-the-loop, due2lab, critical, dockweiler, ifw); no new org.

## Hard calls

- **Reuse of all five segments (checklist step 3).** Compared per org against the v2 export: same orgs, same roles (identical role slugs and palettes), same step and substep ids, same titles and `inputKey`s. The only differences are field names and shapes: v1 uses Formata Composer defaults ("String field", "File field", "Multi choice field") where v2 has named fields. So v1 is a placeholder-field draft of v2, and converting it would produce the same Config with worse names. Options: (a) write five v1 streams with generic fields (faithful, five near-duplicate Configs and five more GTIN blocks that tell the reader nothing); (b) reuse v2 (chosen). v1 instances do not need a path because the platform is not in production for them.
- **Specific v1-only content lost.** 1.2 "Multi choice field" (L1/L2) and 1.3 "Choice field" (L1-L4) are Composer sample enums with no domain meaning; v2 also drops them. 1.4 had a file plus a free string where v2 has a list of fractions, which the v2 conversion turns into weighted rows. Every other v1 field maps one-to-one to a v2 field (each generic "File field" is the v2 file named after its substep).
- **Chain end.** v1 stops at ifw (no atlant-3d step), so a v1 run corresponds to a chain 003 trace that has not reached `indium-v2-device`.

## Reuse

All five segments reuse the chain 003 streams listed above (same org, same roles, same fields once placeholder names are resolved). Nothing was written in this folder besides this file.

## Dropped or stubbed fields

The generic fields listed under "Specific v1-only content lost". File fields are the ones of the v2 streams (see chain 003).

## UI evaluation



**Works.** No Org streams in this folder (dropped legacy stream); nothing to evaluate.

**Issues.**
- none

**Fixed.** Config-level items marked (fixed) above, as fixups of this family's convert commit.

