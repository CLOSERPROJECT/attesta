# Conversion: port-arrival (legacy e73f)

## Source

Legacy Stream `6a02fa45ad5a32b1a615e73f`, "Terminalista Arrivo da Nave" (Italian). One org (`organization-1`), one step ("Bolla di arrivo"), one substep ("Verifica ordine", role `supervisor`). The legacy DPP block is copied from 4b57 and is nonsense; it is discarded.

## Segments

| Org | Stream key | Legacy steps | Anchor kind | Inputs from | Passport |
| --- | --- | --- | --- | --- | --- |
| organization-1 | port-arrival | 1 (1.1) | arrival | none (single stream) | lock Task `lock` on `arrival` |

GTIN: `09506000009018` (chain 009, stream 01).

## Orgs

organization-1 | Organization 1

## Hard calls

1. **Anchor id added.** The legacy step has no identifier field. Added `arrivalId` (Numero di arrivo) as the mint id for the `arrival` entity, so the Job instance id has a source.
2. **Range field becomes two dates.** `arrivalWindowStart` and `arrivalWindowEnd` (`format: date`) instead of an object. No fixture uses the date-range widget.
3. **QR code stays a text field.** `qrCode` is a plain string. Scanning is a top-bar feature through `qr.rules`, not a form field. The field is still required, as in the legacy.
4. **Multi choice becomes a multi-select enum.** `checks` is an array with `uniqueItems`, values kept as legacy Italian (`Trovato`, `Firmato`, `Intatto`).
5. **Single job, two tasks.** `verify` (legacy 1.1) and the closing `lock` Task that issues the Passport.
6. **DPP rebuilt.** Identity uses `lot` = `$subjectId`, `serial` = `$subjectId`, product name "Controllo arrivo da nave". The snapshot names the arrival, checks, window, QR and bolla link.

## Reuse

None. This is the only stream in the chain.

## Dropped or stubbed fields

- `placeholder` (legacy 1.1): dropped.
- `File field` (legacy 1.1): stubbed as `bollaUrl`, `{type: string, format: uri}` (Q3).
- Legacy DPP block (copied from 4b57): discarded.

## Demo

`demo.yaml` verifies arrival `ARR-2026-0042` (all three bolla checks, window 4-6 May) and issues one `arrival` Passport. No upstream:

    organization-1/port-arrival  ARR-2026-0042

## UI evaluation

Pass 2 on a local seed (Italian chrome, demo admin of each org). Seed replay creates the demo instance (stream page, Past instances tab), the first Task form loads for the demo user, and the last Passport page renders (identity, snapshot, Inputs tree, "Used in" only when signed in as the issuing org; signed out it is absent). Every Task schema was linted statically for missing titles and unlabeled enums.

**Works.** Single stream (organization-1, Italian): demo ARR-2026-0042 closed with Passport; checks multi-select labels are plain Italian.

**Issues.**
- rough: field order alphabetical (fixed, 1 Task); `checks[]` item had no title (fixed).

**Platform bugs (not fixed here).**
- Platform: scalar array rows are labeled `<title>-<n>` (e.g. "URL-1"), and nested object rows in arrays still render in alphabetical order (no `order` on `items`).
- Platform: the `/my` card for an Org stream shows "nessuna esecuzione" and "0 ruoli" even with closed demo instances and roles in the Config.

**Fixed.** Config-level items marked (fixed) above, as fixups of this family's convert commit.

