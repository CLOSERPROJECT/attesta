# Chain 010: pid-eaa-onboarding

## Source

- Legacy Formata Stream `6a03254cad5a32b1a615e741` ("PID/EAA provider onboarding"), English, 7 steps, 5 orgs, 1 active instance in the 2026-11-19 export. Category `workflow-and-operations` / `approval-workflow`. Legacy `dpp.enabled: false`.
- Opaque values the export scrub flagged were not copied. None of the converted files carries a value from the export other than org slugs and names, role slugs and names, titles and enum lists.

**What this chain is.** This is not a product flow. It models a **multi-party approval workflow with Passports**: an EU digital-identity provider (PID or attestation provider) is registered, gets an access certificate, gets a registration certificate, and is published in a Trusted List. The "unit" of each segment is a request or an attestation record (application, register entry, certificate request, certificate, Trusted List entry), and each org's segment issues a Passport for that record. The next org takes that Passport as its input. A Passport here is an approval or issuance record, not a product passport.

## Segments

| # | Org | Stream key | Legacy steps | Anchor kind (= Passport kind) | Inputs from | Passport (GTIN) |
| --- | --- | --- | --- | --- | --- | --- |
| 01 | pid-eaa-provider | `pid-eaa-onboarding-application` | 1 (1.1) | `application` | none (chain head) | Registration application (`09506000010014`) |
| 02 | provider-registration-authority | `pid-eaa-onboarding-registration` | 2 (2.1, 2.2, 2.3) | `registration` | `application` ← 01 | Provider register entry (`09506000010021`), lot = registry entry ID |
| 03 | pid-eaa-provider | `pid-eaa-onboarding-access-cert-request` | 3 (3.1) | `accessCertificateRequest` | `registration` ← 02 | Access certificate request (`09506000010038`) |
| 04 | access-certificate-authority | `pid-eaa-onboarding-access-cert` | 4 (4.1, 4.2) | `accessCertificate` | `request` ← 03 | Access certificate (`09506000010045`), lot = certificate serial |
| 05 | pid-eaa-provider | `pid-eaa-onboarding-reg-cert-request` | 5 (5.1) | `registrationCertificateRequest` | `registration` ← 02 and `accessCertificate` ← 04 | Registration certificate request (`09506000010052`) |
| 06 | provider-registration-certificates | `pid-eaa-onboarding-reg-cert` | 6 (6.1, 6.2) | `registrationCertificate` | `request` ← 05 | Registration certificate (`09506000010069`), lot = certificate ID |
| 07 | trusted-list-provider | `pid-eaa-onboarding-trusted-list` | 7 (7.1, 7.2) | `trustedListEntry` | `registrationCertificate` ← 06 | Trusted List entry (`09506000010076`) |

Every input is single (`many: false`) with `min: 1`. Each stream ends with a `lock` Task (`onSubmit.passport: {}`).

Chain tree, traced upstream from the terminal Passport (07). It is a DAG, not a line: the register entry (02) is reached twice, once directly from 05 and once through the access certificate path.

```
07 trustedListEntry (trusted-list-provider)
└── 06 registrationCertificate (provider-registration-certificates)
    └── 05 registrationCertificateRequest (pid-eaa-provider)
        ├── 02 registration (provider-registration-authority)
        │   └── 01 application (pid-eaa-provider)
        └── 04 accessCertificate (access-certificate-authority)
            └── 03 accessCertificateRequest (pid-eaa-provider)
                └── 02 registration (provider-registration-authority)
                    └── 01 application (pid-eaa-provider)
```

## Hard calls

| # | Decision | Options weighed | Why |
| --- | --- | --- | --- |
| HC1 | **Fit judgement: Passports model this approval workflow acceptably, with three real gaps.** Converted anyway as seven streams. | Out of scope (triage issue 10 suggested this); one stream per org with no Passports; Passports as approval records | It fits where it matters: each hand-off is a signed-off record from one party that the next party must cite, the cross-org hand-off is explicit and checked server-side (only issued Passports bind), and the upstream trace from the Trusted List entry reconstructs the whole onboarding audit trail. It fits badly in three places. (1) **Rejection was a dead end** until Configs could end an instance early: each rejecting Task now declares `onSubmit.close`, so a rejection closes the instance with its reason and no Passport (see HC2). (2) **No loop-back.** "Request clarification" and "request changes" outcomes were loop-backs in the real process. Here they leave the instance stuck. The applicant must start a new request in its own stream, and nothing links the retry to the first attempt. (3) **Vocabulary.** "Digital Product Passport" is the platform's label on the Commit link, the public page and the credential (`productName`, GTIN, `/01/…` Digital Link). For a certificate or register entry, that is a misnomer, and the GTINs are placeholders that identify no product. A generic "attestation record" output, or Org streams without a product identity, would fit better. That is a platform question, not a conversion one. |
| HC2 | A Passport is issued **only on a positive outcome** (registration `decision = accepted` and published; CA and RC `reviewOutcome = approve` and issued; Trusted List `publicationStatus = published`). A rejection closes the instance (`onSubmit.close`: registration `decide`, CA and RC `review`, Trusted List `publish`) with a required reason. | Issue a Passport for every decision, rejected ones included, carrying the outcome in the snapshot | The platform lists every issued Passport of a source as bindable, with no status filter (ARCHITECTURE §4). A rejection Passport would let the next authority bind a rejected registration. Gating makes "issued" mean "approved", so the server-side input check enforces the approval chain. The platform does not reserve the rejected request's input Passport, so a new instance may take it again. `request_changes` and `request_clarification` still leave the instance open (HC1 gap 2). |
| HC3 | The provider's three visits (legacy steps 1, 3, 5) are **three separate streams** in one org, one Passport kind each. | One `pid-eaa-provider` stream with three Jobs (digest's alternative) | Locked rule: one Passport kind per stream, and a second visit by the same org is a separate stream fed by a Passport (ARCHITECTURE §7.4 step 2). It also matches reality: each visit waits on another org's issuance, so one stream instance would sit idle across two foreign approvals. |
| HC4 | Segment 05 takes **two inputs of different kinds from two orgs** (register entry from 02, access certificate from 04). | Only the access certificate (the register entry is reachable through 04 → 03 → 02) | The legacy step 5 asks for the registry URI (register entry) and follows the issued access certificate (digest hand-off: "issued access cert + registry id → registration cert request"). Citing both makes the dependency explicit and shows a multi-kind input (Example C). |
| HC5 | Legacy 5.1 `registryUri` (free text) is **dropped and replaced by the `registration` input**. The snapshot reports `registryUri` from the register entry Passport's `apiUrl` (machine-readable API URL). | Keep the free-text URI beside the input | Rule §7.4.5: explicit hand-off ids become the input field. The register Passport carries the URL the authority published, so a typed copy could only drift. Mapping to `apiUrl` rather than `registryUrl` is a judgement: rc-wrp+jwt payloads reference the machine-readable register. |
| HC6 | Anchor ids are **numbered** (`APP-n`, `REG-n`, `ACR-n`, `AC-n`, `RCR-n`, `RC-n`, `TL-n`, plant-wide counters). Domain identifiers (registry entry ID, certificate serial, certificate ID) are facts, used as the Passport `lot` where they exist. | Mint the anchor from the domain identifier | Those identifiers are only assigned in a later Task (2.3, 4.2, 6.2), after the instance exists. `serial = $subjectId` keeps the GS1 identity unique even if two authorities reuse a serial. |
| HC7 | Inputs bind to the **upstream authority's output**, not the provider's previous request: 03 cites the register entry (02), not the application (01). | Chain each provider visit to its own previous request | The authority's issued record is what the next step depends on, and the application alone proves nothing. |
| HC8 | One `pid-eaa-provider` org stands for **every applicant**, as in the legacy export. The input picker lists every issued register entry of the authority, not only "mine". | Model one org per provider | The legacy export has one placeholder provider org. In production each provider would be its own org, and the picker's source list would still show all providers' entries (Passports are public, ARCHITECTURE [Q1]). A per-applicant filter would need a platform feature. |
| HC9 | **Enrichments.** `notificationSent` `yes`/`no` enum → boolean `providerNotified`. Dates (`decisionDate`, `publishedAt`, `issuedAt`, `validUntil`, TL `publishedAt`) → `format: date` with `default: $today` on "happened now" dates, which loses the legacy "Publication timestamp" time of day. URLs and endpoints → `format: uri`. `contactEmail` → `format: email`. Multi-selects get `minItems: 1` where legacy marked them required. Required text gets `minLength: 1`. `jwtType` (single-value enum) defaults to `rc-wrp+jwt`. | Keep legacy free-text strings | They are typed values in the domain. Ajv runs with `strict: false` and no format plugin, so `uri`/`email`/`date` mainly drive widgets (date picker) and documentation. They are not enforced (see UI evaluation). |
| HC10 | The Trusted List `publish` Task is `submit: many` with `doneWhen: publicationStatus = "published"`. | `submit: once` like legacy | A `pending` publication would otherwise be final and block the Passport forever. A `rejected` publication closes the instance with a `rejectionReason`. |
| HC11 | Every provider stream has a **separate `lock` Task after the submit Task**, so the provider signs off twice in a row. | Put `onSubmit.passport` on the submit Task itself | Locked rule: every stream issues its Passport through a final `lock` Task. This is noted as friction for pass 2. |
| HC12 | `timezone: Europe/Brussels` (EU trust framework). No `history` block or `measures`. | `Europe/Rome`; a count measure | The legacy export has no zone. History needs measures, and nothing here is numeric. The Passport list and trace are the record of past work. |
| HC13 | Legacy enum **values** keep their spelling, including `_` (`clarification_needed`, `QEAA_Provider`) and the two different provider-type vocabularies: "PID Provider" in 1.1, 3.1 and 7.1, `PID_Provider` in 5.1. | Unify to one catalog | They are values, not fact keys, so the Mongo key rule does not apply. The 5.1 tokens mirror registration-certificate entitlement identifiers, so unifying them would change meaning. |

## Reuse

No reuse. Chain 010 is the only admin/identity chain. None of its segments matches another family's Config. Within the chain, the three provider streams share an org and role but differ in fields and Passport kind, so they are not duplicates.

## Dropped or stubbed fields

| Legacy field (step) | Became | Note |
| --- | --- | --- |
| `entitlementEvidence` (1.1, native file) | `entitlementEvidence` (`format: file`) | File field |
| `decisionRecord` (2.2, native file) | `decisionRecord` (`format: file`) | File field |
| `csrFile` (3.1, native file) | `csrFile` (`format: file`) | File field |
| `certificateFile` (4.2, native file) | `certificateFile` (`format: file`) | File field |
| `requestPackage` (5.1, native file) | `requestPackage` (`format: file`) | File field |
| `registrationCertificate` (6.2, native file) | `certificateFile` (`format: file`) | File field; renamed so it does not collide with the entity kind name |
| `registryUri` (5.1, text) | dropped; replaced by input `registration` | HC5 |
| `notificationSent` (2.2, yes/no enum) | `providerNotified` (boolean) | HC9 |
| Legacy `dpp` block (disabled, no GTIN) | discarded | each segment declares its own `dpp` |
| Legacy `inputKey`s | not carried | Task ids are `apply`, `review`, `decide`, `publish`, `submit`, `issue`, `notify`, `lock` |

## Orgs

| slug | display name |
| --- | --- |
| pid-eaa-provider | PID/EAA Provider |
| provider-registration-authority | Provider Registration Authority |
| access-certificate-authority | Access Certificate Authority |
| provider-registration-certificates | Provider Registration Certificates |
| trusted-list-provider | Trusted List Provider |

## UI evaluation

Pass 2 on a local seed (Italian chrome, demo admin of each org). Seed replay creates the demo instance (stream page, Past instances tab), the first Task form loads for the demo user, and the last Passport page renders (identity, snapshot, Inputs tree, "Used in" only when signed in as the issuing org; signed out it is absent). Every Task schema was linted statically for missing titles and unlabeled enums.

**Works.** Showcase. Six streams across six orgs form the onboarding chain; Passports chain application -> register entry -> access certificate request/certificate -> registration certificate request -> certificate -> Trusted List entry. Deepest Passport (TL-1) lists the DAG; register entry reachable twice. Review Tasks render as radio tiles.

**Issues.**
- rough: review enums were raw snake_case (`request_changes`, `clarification_needed`, `not_applicable`, `recommend_acceptance`) (fixed with `enumNames` on 6 fields); field order alphabetical (fixed, 12 Tasks).
- rough: `entitlements[]` options remain raw (`QEAA_Provider`, `Non_Q_EAA_Provider`), array item enum labels not applied.
- nit: `passed`/`failed`, `approve`/`reject` stay lowercase keys.

**Platform bugs (not fixed here).**
- Platform: scalar array rows are labeled `<title>-<n>` (e.g. "URL-1").

**Fixed.** Config-level items marked (fixed) above, as fixups of this family's convert commit.

## Demo

`demo.yaml` replays one happy-path onboarding of "Aurora Identity Services B.V." (English), approving outcomes throughout, because a Passport is only issued on a positive outcome (HC2). A second provider, "Borealis Attestations AB", is rejected at the registration decision, so its registration closes without a register entry Passport. The happy path issues one Passport per stream, each through its `lock` Task: application, register entry, access certificate request, access certificate, registration certificate request (binds the register entry and the access certificate, two kinds), registration certificate and Trusted List entry. File fields take generated sample files; link fields use `https://example.org/...`.

Expected upstream trace from the Trusted List entry (depth 6, DAG: the register entry is reached by two paths and expanded once, at its shallowest occurrence; the second occurrence is a `Seen` node):

```
trustedListEntry
└── registrationCertificate
    └── registrationCertificateRequest
        ├── registration
        │   └── application
        └── accessCertificate
            └── accessCertificateRequest
                └── registration (seen)
```
