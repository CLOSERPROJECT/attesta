# Master plan: remove Formata, publish calculated streams, and make the server readable

Status: accepted (2026-12-21), delivered as the seven stacked pull requests in section 5. Checked against `master` at `9db1c84f` and the 46 issues and 5 pull requests open that day. Scope: `server/cmd/server`, `server/internal/org`, the public pages, Platform Admin, and the parts of `/app` a work package names.

> **Progress:** pull requests 1 to 4 of section 5 are built, so Formata is gone ([ADR-0028](../adr/0028-remove-the-formata-runtime.md)) and Org is the only stream runtime. The text below describes the code before that.

## 1. Why

Attesta runs two stream runtimes. **Formata** (the legacy one) and **Org** (`server/internal/org` and `/app`) share routes, types and templates in `server/cmd/server`, which is why that package is hard to read. The Org runtime now covers streams across several Organizations through Passport inputs ([ADR-0025](../adr/0025-org-passport-chains.md)), and the 20 legacy stream definitions have been converted ([#537](https://github.com/CLOSERPROJECT/attesta/pull/537)). Formata can go.

Three things follow from that:

1. The public home and `/streams/{key}` list only Formata streams, so they need a new source: streams **calculated** from the connections between Org Configs.
2. A few capabilities that only Formata has are worth rebuilding in Org.
3. With one runtime left, the top level of the server can become something a person reads from top to bottom, with the detail one level down.

A trial deletion on a throwaway copy measured the first step: **9,140 of 27,294 non-test lines leave `cmd/server`**, and `main.go` goes from 8,605 to 4,713. The copy built after every stage. Its tests were not repaired.

## 2. Target

- **One runtime.** No `isOrgKind()` branches, no Formata catalog, no Builder, no submodule.
- **Streams are calculated, then named.** Each Organization describes only its own part. Attesta works out the whole, and the Platform Admin names, describes, categorizes and publishes it.
- **An accountable record.** A Submission says in which role someone acted, a refusal says why, and a Passport can be verified by someone outside Attesta.
- **Forms can store files.** A Task form can have a file field, like any other field.
- **A readable top level.** One route table lists every URL, its guard and its handler. `Commit` reads as a list of named steps.

### Words

| Word | Meaning from now on | Today |
| --- | --- | --- |
| **Stream** | The whole flow, calculated from connected Configs | "Passport chain" |
| **Stage** | One Organization's part: one Org Config with its own Domain | "Org stream" |

This plan uses the new words. WP0 changes the glossary and WP2 the UI copy. Code symbols, the Config key `stream:` and `Org stream instance` keep their names until WP5.

## 3. Decisions already made

Agreed with the owner on 2026-12-19 and 2026-12-21:

- Formata is removed, not isolated. The data on the deployed instance is fake, so there is no export, no migration, and no need to keep old `/01/...` links alive.
- **Dropped for good:** substep override, `files.zip`, `notarized.json`, `merkle.json`, `/events` on Digital Links, the Builder, and Stream deletion.
- **Rebuilt in Org:** file fields in forms, closing rejected work, the acting role, a readable Passport page, the role check, clear refusals, and signed Passports.
- **How streams are grouped, for now:** one stream per final product and material (section 4). The rule is expected to change, so it lives in one function.
- Attesta proposes a stream and the Platform Admin confirms it. Until organizations can edit their own Configs, the admin also checks that every Organization shown has agreed to appear.
- The public stream page shows the map from Configs and the finished products from issued Passports.
- `/my/streams/org-{key}` loses its `org-` prefix. It only told the two runtimes apart. Old links break, which is accepted.
- Attesta signs Passports and names the issuing Organization in them. A test key is used until a real one is set on the deployed instance.
- Uploaded files go in MongoDB GridFS, which Attesta already uses, behind a small interface.
- Work recorded so far can be thrown away, so no change here needs a migration or a rush to land first.
- The marketing copy on the home page was never checked. It is not a requirement, and rewriting it is separate, later work.

## 4. How streams are calculated

**The rule.** Start from each stage whose Passports no other stage takes, and walk back through the declared inputs. If that final stage lists several materials, make one stream per material, skipping any upstream stage that lists only other materials. A stage that lists none fits every material.

```yaml
stream:
  materials: [gallium, indium]   # optional; what the stream is about, not everything it outputs
```

On today's 45 Configs this gives 16 streams: 7 chains and 9 single stages. No Config needs a `materials` line for that.

Cases the function must handle, each with a test:

- **A loop.** Two Configs may name each other as sources. Treat the loop as one stage group, so it still has an end and does not disappear.
- **A missing source.** A Config may name a stage that does not exist, which ADR-0025 allows. Leave it off the map and show it to the admin.
- **A silent typo.** Unknown keys in the `stream` section are dropped without an error today, so a misspelled `materials` would do nothing. The section must reject unknown keys first.

**What happens when Configs change.** The admin's text is stored; the calculation is not.

| Change | Result |
| --- | --- |
| New stream | Listed for the admin, hidden from the public until named and published |
| Grows, same Organizations | Keeps its name and stays public, including when a stage is added after the final product |
| Grows with a new Organization | Keeps its name and stays public, but the new stage is hidden until the admin confirms |
| Splits or merges | Waits for the admin. The public page keeps the last confirmed version |
| Loses a stage | The stage disappears from the public page and the admin is told |
| Disappears | Hidden. The admin's text is kept |

**Known limit.** A product that is both sold as it is and used by a later stage gets no stream of its own under this rule.

## 5. Work packages

### Delivery

Seven stacked pull requests, built one after the other and merged together at the end. Each has one tracking issue. The numbered steps in the packages below become commits, not separate pull requests.

| PR | Title | Steps, in order |
| --- | --- | --- |
| 1 | Org stands on its own | 0.3, 1.1 to 1.5, #476, 3.1, 3.2, 3.4 |
| 2 | Calculated streams | 0.2, 2.1 to 2.6, 3.3 |
| 3 | Files in forms | 7.1 to 7.4 |
| 4 | Delete Formata | 0.1, 4.1 to 4.5 |
| 5 | Accountable Commit | 6.1 to 6.8 |
| 6 | Readable server | 5.1 to 5.6 |
| 7 | Verifiable Passports | 8.1 to 8.5 |

Every pull request must build, pass tests, hold the 90% coverage gate and be tried in a browser on a freshly seeded instance. Decisions taken along the way are recorded as comments on the pull request. Sizes are S, M or L.

### How the packages depend on each other

```text
WP0 Decisions ──┬─► WP2 Calculated streams ──┐
                ├─► WP3 /my and admin on Org ─┼─► WP4 Delete Formata ─► WP5 Readable server
                │                             │
WP1 Org safe on its own ──────────────────────┘
WP6 Accountable Commit      starts any time
WP7 Files in forms          starts any time; easier before 4.3
WP8 Verifiable Passports    8.1 any time; signing after WP7
```

### WP0. Decisions and groundwork

| Step | What | Size |
| --- | --- | --- |
| 0.1 | `docs(adr): remove the Formata runtime`. Lists what is dropped and what moves to Org. Supersedes ADR-0001; amends ADR-0014 and ADR-0017 (platform admin). Check whether the affiliation gate in ADR-0002 is still current law before superseding it. | S |
| 0.2 | `docs(adr): calculate streams from Passport inputs`. Section 4 as platform law, with the grouping rule marked as changeable. Amends ADR-0025. Includes the glossary change for Stream and Stage. | S |
| 0.3 | `test(server): move shared test helpers out of Formata test files`. In the trial, 118 test files stopped compiling, many only because of shared helpers. Moving four of them made 57 of 64 selected Org tests pass again. | M |
| 0.4 | Tidy the tracker as listed in section 6. | S |

**Done when** both ADRs are accepted and Org tests no longer depend on Formata test files.

### WP1. Make Org safe as the only runtime

These bugs exist today. They matter more once there is nothing else to fall back on.

| Step | What | Issue | Size |
| --- | --- | --- | --- |
| 1.1 | Fix the data race when expressions are evaluated in parallel | [#475](https://github.com/CLOSERPROJECT/attesta/issues/475) | M |
| 1.2 | Stop live updates from replacing a form someone is filling in | [#421](https://github.com/CLOSERPROJECT/attesta/issues/421) (F8) | M |
| 1.3 | Stop blocked Task panels from loading forever | [#528](https://github.com/CLOSERPROJECT/attesta/issues/528) | S |
| 1.4 | Close the QR start-gate and recap paging gaps | [#519](https://github.com/CLOSERPROJECT/attesta/issues/519) | S |
| 1.5 | Keep the authored field order in Task forms | [#526](https://github.com/CLOSERPROJECT/attesta/issues/526) | M |

[#476](https://github.com/CLOSERPROJECT/attesta/issues/476) (slow `readyWhen`) touches the same code as 1.1. Do it right after, but it does not block WP4.

**Done when** 1.1 to 1.4 are merged. 1.5 can follow.

### WP2. Calculated streams and the public pages

| Step | What | Size |
| --- | --- | --- |
| 2.1 | `feat(org): declare stream materials`. Reject unknown keys in the `stream` section, then add `materials`. | S |
| 2.2 | `feat(streams): calculate streams from Org Configs`. A new package, `server/internal/streams`, with one pure function from Active Configs to streams. Take the edge walk out of `ValidateChainSet` (`config_set.go`) so there is one copy. Add a way to list Active Configs across all Organizations; today `ListStreams` covers one. | M |
| 2.3 | `feat(streams): keep the admin's stream records`. Store name, description, category, status and the confirmed stages. Compare them with the calculation using the table in section 4. Names and descriptions hold Italian and English from the start, in the shape [#407](https://github.com/CLOSERPROJECT/attesta/issues/407) settled. | M |
| 2.4 | `feat(admin): name and publish streams`. A Platform Admin page showing the map, the Organizations involved and anything waiting for review. Publishing asks the admin to confirm those Organizations agreed. | L |
| 2.5 | `feat(public): show calculated streams`. The home and `/streams/{key}` read published streams. The stream page shows the map and the finished products. Includes the stream count per sub-category ([#199](https://github.com/CLOSERPROJECT/attesta/issues/199)). The demo seed names and publishes a few streams, so a fresh instance does not start with an empty home. | L |
| 2.6 | `feat(taxonomy)!: store category names in Italian and English` ([#407](https://github.com/CLOSERPROJECT/attesta/issues/407)). | M |

Results are cached by the set of active Config versions. Seeding runs in a separate process, so the server cannot rely only on being told that a Config changed.

Listing finished products makes issued Passports easier to find. They are public today, but only to someone who has the link. The publish confirmation in 2.4 should say so.

**Done when** a freshly seeded instance lists its streams to the Platform Admin, and publishing one makes it appear on the public home without any Formata data.

### WP3. Move `/my` and admin off the Formata catalog

| Step | What | Size |
| --- | --- | --- |
| 3.1 | `feat(my): fill "Your turn" and "Upcoming" from Org`. Use `org.PresentActNow` across the viewer's stages: its Now group feeds the first, its Later group the second. This is part of [#421](https://github.com/CLOSERPROJECT/attesta/issues/421) (F1). | M |
| 3.2 | `fix(my): count closed instances and roles on cards` ([#527](https://github.com/CLOSERPROJECT/attesta/issues/527)). | S |
| 3.3 | `fix(taxonomy): count Org stages as category use`. Today a sub-category used by an Org stage can be deleted. Check Org Configs and the stream records, so it needs 2.3 (`taxonomy_admin.go`, `taxonomy_subcategory_delete.go`). | S |
| 3.4 | `refactor(my): list stages without the Formata catalog`. `/my` discovery and `/admin/stages` read Org directly. Today an empty Formata catalog makes the admin page fail. | M |

**Done when** `/my`, `/admin/stages` and `/admin/categories` work on an instance with no Formata streams.

### WP4. Delete Formata

The order below built at every step in the trial. Line counts are non-test lines in `cmd/server`.

| Step | What | Lines | Needs |
| --- | --- | --- | --- |
| 4.1 | `feat(stream)!: remove the Formata Builder`. Builder, `formata-arch` submodule and its setup steps, clone, edit and delete, "create stream" buttons, `/api/catalog`, and the `formata_builder`, `stream` and `catalog` Cerbos policies. | 1,033 | WP0 |
| 4.2 | `feat(seed)!: stop seeding Formata streams`. Template pack, generated catalog and instances, and the boot step that recreates them. **Keep demo organizations 1 to 3**: converted stages belong to them. | 677 | 2.5, 3.4 |
| 4.3 | `feat(stream)!: remove the Formata runtime`. Start, complete, override, terminate, attachments, process pages, exports, `/events` and the Formata Digital Link branch. One step, because removing only the write side leaves forms that return 404. | 5,369 | 4.1, 4.2, WP1, WP3 |
| 4.4 | `refactor(server): remove what Formata leaves behind`. 25 `Store` methods, dead types and `Server` fields, the `substep` Cerbos policy, the unused collections, and the `org-` prefix in `/my/streams/org-{key}`. | 2,061 | 4.3 |
| 4.5 | `chore(web): remove Formata templates, styles and scripts`. Also locale keys, the legacy services in `server/design/design.go`, and the README, QUICKSTART, architecture and UNTP docs. | not measured | 4.3 |

Watch for:

- **`substep_shell.html` includes `substep_body`,** and Org pages still use the shell. Remove the include in the same PR as the template.
- **`process.html` stays.** It renders the admin page for an Org instance. Its downloads panel already links to pages that return 404, so remove that panel in 4.3.
- **`Store` methods need removing by hand.** The dead-code tool does not flag interface methods.
- **The attachment code is worth reading before it goes.** WP7 reuses its size cap and SHA-256 tracker. If 7.2 has not landed by 4.3, take them from git history.
- **Coverage.** Deleting this much code and its tests can move the 90% gate either way. Check it on each PR.
- **`/api/catalog`.** The Builder is its only known caller. Confirm nobody outside the repository uses it.

**Done when** a search for `isOrgKind`, `FormataBuilderStream` and `workflowCatalog` finds nothing, and the deployed instance starts on a freshly seeded database.

### WP5. A readable server

This is [#249](https://github.com/CLOSERPROJECT/attesta/issues/249), restated: its first phase splits a `main.go` that is about to lose almost half its lines, so it waits for WP4. Behaviour and URLs do not change.

| Step | What | Size |
| --- | --- | --- |
| 5.1 | `test(server): pin every route and its guard`. One table test over method, path and who may enter, written before anything moves. | M |
| 5.2 | `refactor(server): declare all routes in one table`. Replaces the hand-written routers that split paths and rewrite `r.URL.Path`. | L |
| 5.3 | `refactor(server): extract identity` (about 1,170 lines of auth and session code in `main.go`, plus the Appwrite client), then affiliation, which is already shaped as a module. | L |
| 5.4 | `refactor(server): extract taxonomy`, with its own store interface. | M |
| 5.5 | `refactor(server): move the admin consoles out of main.go` (about 1,780 lines). | L |
| 5.6 | `refactor(server): retire the workflow and process names` ([#235](https://github.com/CLOSERPROJECT/attesta/issues/235)). Collapse `RuntimeConfig` and `WorkflowDef`, which by then only wrap an Org Config, and bring the code in line with Stream and Stage. | M |

The table should read like this:

```go
public(  "GET  /streams/{key}",                    streams.Page)
verified("GET  /my/streams/{key}",                 stages.Page)
verified("POST /my/streams/{key}/instance/start",  stages.Start)
platform("GET  /admin/streams",                    admin.Streams)
```

**Done when** `main.go` holds only startup and wiring, and the route table answers "what does this server expose, and to whom?" without opening another file.

### WP6. An accountable Commit

Features and refactor go together here, because both change the same 212-line function (`TaskCommitter.Commit`). It builds on the decisions already settled in [#369](https://github.com/CLOSERPROJECT/attesta/issues/369) and does not reopen them.

| Step | What | Size |
| --- | --- | --- |
| 6.1 | `feat(org): record the role someone acted in`. Add it to the Submission, choose automatically when only one role matches, and ask in `/app` when several do. | M |
| 6.2 | `fix(org): reject unknown roles in a Config`. Today a misspelled role on a Task silently becomes a new role. When a Config has a `roles:` list, Task roles must come from it. | S |
| 6.3 | `refactor(org): load the Active Config in one place`. The lookup is copied 8 times. Validate when a Config is stored, not on every Commit, and refuse to overwrite an existing version. | M |
| 6.4 | `refactor(org): one module decides whether a Task may run` (#369 B1). | M |
| 6.5 | `feat(org): say why a Commit was refused`. Wrong role, wrong order and not ready all return "forbidden" today. Give each its own reason, in the user's language. Needs 6.4. | S |
| 6.6 | `refactor(org): make Commit read as named steps`. Resolve, authorize, apply, store, then effects. Passport, HTTP calls and links move into one effects module (#369 B3). | M |
| 6.7 | `feat(org): check submissions against the Task's schema` ([#525](https://github.com/CLOSERPROJECT/attesta/issues/525)). | M |
| 6.8 | `feat(org): close rejected work without a Passport` ([#524](https://github.com/CLOSERPROJECT/attesta/issues/524)). A closing outcome declared in Config, with a reason. Fold closing into the single Commit pass first ([#520](https://github.com/CLOSERPROJECT/attesta/issues/520), first item). | L |

6.1 changes the same record as [#291](https://github.com/CLOSERPROJECT/attesta/issues/291) (raw payload, Config version, client id). Agree the final shape of a Submission once, even if the rest of #291 lands later.

**Done when** `Commit` fits on one screen, and every refusal and every Submission explains itself.

### WP7. Files in forms

The goal is simple: a Task form can store files. What a file is for (a photo, a certificate, a delivery note) is up to the Config. Today the converted Configs ask for a link instead, because Org has nowhere to put a file.

| Step | What | Size |
| --- | --- | --- |
| 7.1 | `docs(adr): store files from Task forms`. Where files live, how a Submission refers to them, and who may open them. | S |
| 7.2 | `feat(org): store and serve uploaded files`. Files upload separately, because a Commit body is limited to 1 MiB. Store the size, type and SHA-256 with each file. Remove uploads that never became part of a Submission. | M |
| 7.3 | `feat(org): add a file field to Task forms` ([#529](https://github.com/CLOSERPROJECT/attesta/issues/529)). Declared in the Config like any other field: one file or several, required or not, accepted types. Works with a phone camera, shows progress, and says clearly when a file is too large ([#136](https://github.com/CLOSERPROJECT/attesta/issues/136)). The Task recap links to the files. | L |
| 7.4 | `feat(fixtures): turn link placeholders back into file fields` in the converted Configs. | M |

Security rules for 7.2: check that a file belongs to the instance and that the viewer may see it, decide the content type on the server, never show uploaded SVG or HTML inline, and send `nosniff`. The Formata code did not do the last two.

A file is private to the Organization unless the Config puts it in the Passport.

**Done when** an operator can take a photo in a Task form on a phone, submit it, and open it again from the recap.

### WP8. Verifiable Passports

| Step | What | Size |
| --- | --- | --- |
| 8.1 | `feat(org): show a readable Passport` with the facts and their labels instead of raw JSON. Never show email addresses. Takes the Passport labels from [#531](https://github.com/CLOSERPROJECT/attesta/issues/531). | M |
| 8.2 | `feat(org): publish files in a Passport` when the Config includes them, with their SHA-256. Needs WP7. | M |
| 8.3 | `feat(untp): follow the UNTP v0.8.0 schema`. Redo [PR #197](https://github.com/CLOSERPROJECT/attesta/pull/197) on the Org side only. | M |
| 8.4 | `docs(adr): sign Passports with Attesta's key`. Where the key lives, how an outsider checks a signature, and what happens when the key changes. | S |
| 8.5 | `feat(org): sign Passports when they are issued`. Store the signed bytes. Today the credential is rebuilt on each request, and its links and issuer depend on the address used. Build it from the configured public origin instead. | L |

8.2 comes before 8.5 so that a signature also covers the files a Passport names.

**Done when** someone outside Attesta can check a Passport's signature.

## 6. What happens to each open issue

**Close now**

| Issue | Why |
| --- | --- |
| [#135](https://github.com/CLOSERPROJECT/attesta/issues/135) | Receiving and accepting goods is a Task that a Config can declare |
| [#48](https://github.com/CLOSERPROJECT/attesta/issues/48) | Settled. The last admin cannot leave or lose the role |
| [#66](https://github.com/CLOSERPROJECT/attesta/issues/66) | No description to act on |
| [#292](https://github.com/CLOSERPROJECT/attesta/issues/292) | Fixed. Domain writes check the revision and retry |
| [#39](https://github.com/CLOSERPROJECT/attesta/issues/39) | Fixed. Only members with the right role can start an Org stage |

**Close with WP4**

| Issue or PR | Why |
| --- | --- |
| [#234](https://github.com/CLOSERPROJECT/attesta/issues/234), [#134](https://github.com/CLOSERPROJECT/attesta/issues/134) | About Formata notarization. 8.4 takes over the intent |
| [PR #121](https://github.com/CLOSERPROJECT/attesta/pull/121) | The same flow already exists as converted Org Configs |
| [PR #132](https://github.com/CLOSERPROJECT/attesta/pull/132), [PR #91](https://github.com/CLOSERPROJECT/attesta/pull/91) | Mostly describe what is being removed. Ask the author first; parts of the manual may be reusable |

**Part of this plan**

| Work package | Issues |
| --- | --- |
| WP1 | #475, #476, #519, #526, #528, #421 (F8) |
| WP2 | #199, #407 |
| WP3 | #527, #421 (F1) |
| WP5 | #249, #235 |
| WP6 | #369 (B1, B3), #524, #525, #520 (closing), #291 (record shape) |
| WP7 | #529, #136 |
| WP8 | #531 (Passport labels), #532 (signing question), PR #197 |

**Rewrite for Org, outside this plan**

| Issue | What is left of it |
| --- | --- |
| [#12](https://github.com/CLOSERPROJECT/attesta/issues/12) | Record the policy version in a signed Passport. Raise it in 8.4 |
| [#16](https://github.com/CLOSERPROJECT/attesta/issues/16), [#201](https://github.com/CLOSERPROJECT/attesta/issues/201) | Access to `/api/org` for other systems. Passport inputs already cover derived Passports |
| [#106](https://github.com/CLOSERPROJECT/attesta/issues/106) | A confirmation Task before the next stage starts |
| [#193](https://github.com/CLOSERPROJECT/attesta/issues/193) | Whatever WP5 does not cover |

**Separate work, unchanged:** #41, #95, #98, #108, #288, #409, the rest of #421, #474, #477, #478, #521, #522, #523, #530, #532 (all but signing), #533, the rest of #369 and #520, and [PR #410](https://github.com/CLOSERPROJECT/attesta/pull/410).

**New issues:** one per pull request in section 5, listing its steps.

## 7. After this plan

These were part of the same discussion but do not help the removal, so they wait:

- **A more readable Org Config:** named facts, rules separated from forms, and declared checks instead of errors inside transforms.
- **Goa for `/api/org`,** with generated types for `/app`. The route table comes first.
- **Splitting `internal/org` into packages,** starting with about 2,600 lines of seed code. The cost is in the tests: more than half of its 122 test files use seed or fixture helpers.
- **Editing Configs in the app.** It will need validation before publishing, versions that are never overwritten (6.3 starts this), and a difference between wording changes and breaking ones. It also needs an "accept this connection" step between Organizations.
- **Rewriting the home page copy,** which claims "tamper-evident" records and a "cryptographic registry". Neither is true today.

## 8. What has not been checked

- The trial proves that the server builds, not that it behaves correctly. No browser or database test was run on it.
- The 118 test files that stopped compiling have not been sorted into "delete" and "repair".
- Template, style, script and locale leftovers come from searches. Some class names and keys are built at runtime, so check each before deleting it.
- Issue verdicts come from reading the code. Bugs were not reproduced.
