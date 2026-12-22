# Master plan: Org stream page as Act now and History, on bounded Domain storage

Status: shipped (2026-12-15); the next iteration (entity refs, named measures, lot cards, History views) is [ADR-0022](../adr/0022-org-entity-refs-and-measures.md). Scope: Org-backed stream pages on `/my` and Platform Admin, the `org` package's evaluation and storage, and the Mongo deployment. Formata streams keep today's page.

## 1. Why

The Org stream page lists every Org stream instance as a card with a duplicated id, a full-width progress bar and a created date. It tells an operator neither what to do next nor what a truck or lot produced.

It is also unaffordable as history grows. `BenchmarkListStreamInstances` (`server/internal/org/stream_list_bench_test.go`) on a synthetic Feragame history (3 lots, 30 pallets per lot per truck):

| Trucks | Page build | Allocated |
| --- | --- | --- |
| 5 | 0.8 s | 418 MB |
| 10 | 4.9 s | 2.3 GB |
| 20 | 26 s | 13.8 GB |

Time grows about N^2.5. Every expression evaluation rebuilds the whole `$domain` bag and JSON-round-trips every Submission (`domainBindingsWith`, `transform.go`), and the list projects a full Worklist for every truck ever recorded. Separately, the Domain is one Mongo document at about 71 KB per truck, so it hits Mongo's 16 MB document limit at about 230 trucks ([ADR-0019](../adr/0019-org-domain-record-storage.md), [research note](../research/org-domain-storage.md)).

Product direction: the stream page splits into the present and the past. The present shows only what the viewer's roles must act on now, per Org stream instance. The past shows rich recap cards about entities, the same data at different zoom levels: lot, truck, day, range of days.

## 2. Target

### 2.1 Page

- **Act now** (it: Adesso). One card per open Org stream instance that has at least one Task in status `todo` for the viewer, plus Jobs the viewer can start. Each card lists those Tasks with a deep link into the `/app` task. Cards sort by how long their oldest `todo` Task has waited. Nothing else appears: no progress bars, no done instances.
- **History** (it: Storico). Recap cards over closed entities, with a zoom control: lot, truck, day, range. The measures are the same at every zoom level; only the grouping changes. A card shows key figures, the recovered-material split, and for a range a per-day bar strip.
- Clicking a History card zooms in one level: range → day → truck → lot. A truck opens its `/app` timeline. A lot opens its Passport (Digital Link) when issued, else its truck's timeline.
- A lot appears in History as soon as it closes, even while its truck is still in Act now. History is about entities; Act now is about instances.
- A lot's day is the day it was minted (truck intake, FIR registration), in the plant's time zone. That date never moves.
- Platform Admin has no Config roles. Admin's Act now shows every open instance's ready Tasks read-only, without action links.

### 2.2 Config shapes (indicative; the ADRs and PRs lock the final keys)

```yaml
timezone: Europe/Rome                     # plant day boundaries for $today, numbering and History days

domain:
  entities:
    truck:
      fields: [...]
      number: {bucket: "$day", id: "$yymmdd & '-' & $n"}
    lot:
      fields: [client, clientProgressive, ...]
      number:
        bucket: "client & '/' & $day"
        field: clientProgressive
        id: "client & '-' & $yymmdd & '-' & $n"
    container:
      number: {id: "'C-' & $n"}           # no bucket: one plant-wide counter
      openWhile: 'incomplete = true'      # carried past its truck's close (ADR-0020)

stream:
  instance:
    job: intake                           # closes in the Commit that finishes it (ADR-0020)
  history:
    entity: lot
    closedWhen: '$.locked = true'
    measures:                             # sums and counts only, so every zoom adds up
      - {label: Netto, expr: '$.netWeight', unit: kg}
      - {label: Bancali, expr: '$count($pallets)'}
      - {label: Recuperato, expr: '$containers.weight', by: '$containers.material', unit: kg}
    ratios:                               # computed after grouping, never averaged
      - {label: Resa, of: Recuperato, over: Netto}
    zoom:
      - {key: lot, title: "'Lotto ' & $id"}
      - {key: truck, groupBy: '$.truckId'}
      - {key: day, groupBy: '$day'}
      - {key: range}
```

### 2.3 Platform law this plan introduces

- **Open Domain.** Evaluation binds only the records of open Org stream instances plus plant-scoped records. Closed instances leave `$domain`; History and Passports read them by query. Precondition: record storage (ADR-0019).
- **Entity numbering.** Ids and progressives come from per-bucket counters declared on the entity kind, assigned at Commit in the same Domain write, never reused. A `mint` of a numbered kind cannot carry its own `id`.
- **No Submissions in expressions.** `$domain.submissions` is removed from Config bindings ([ADR-0008](../adr/0008-org-task-submit-cardinality.md)'s advice becomes law). Go projections (recap, timeline, path availability) keep reading Submissions by address.
- **Entity creation time.** The platform stamps each minted entity with its Commit time. It is platform metadata, not a fact and not Config-evaluated, so it fits ADR-0018 and ADR-0019.
- **Plant time zone.** `$today`, `$day` and History days use the Config's `timezone`. Today `$today` is UTC (`commit.go:202`) and is unbound outside transforms.

Glossary: "Recap" is taken (Task recap, [ADR-0016](../adr/0016-org-task-recap-entities.md)) and "Live Domain" is an avoided term, so the new nouns are **Act now**, **History**, **Open Domain** and **Entity number**. They enter `docs/org/GLOSSARY.md` with their ADRs.

## 3. Architecture

| Layer | Today | Target |
| --- | --- | --- |
| Storage | One Mongo document per Org stream | Records per entity, Submission, Job instance and counter, in transactions on a one-node replica set (ADR-0019) |
| Read for evaluation | Whole Domain | Open Domain |
| Read for History | n/a | Indexed query over closed entities by kind, creation day and range |
| Bindings | Rebuilt and JSON-cloned per expression | Built once per projection, shared read-only, no Submissions |
| Ids | Count-based expressions in transforms | Entity numbers |
| Stream page | Worklist per instance ever, then paginate | Act now over open instances; History aggregated in Go from queried entities |

Seams: `DomainStore` (`store.go`) gains open-Domain and query reads in Phase 3; until then `Get` keeps returning the whole Domain. History aggregation is Go over Config expressions (dumb executor): measures are evaluated per entity, then summed per group. Nothing in Go names a Feragame kind.

## 4. Phases and PRs

Each PR leaves `master` buildable and its tests green. Phase order follows the dependency chain; PRs marked *parallel* can land any time after their stated dependency.

### Phase 0: decisions

- **PR 0.1** `docs: plan the Org stream page on bounded Domain storage`. This plan, ADR-0019 (proposed), its research note, and the benchmark. Already on `claude/org-stream-card-customize-132ab9`.
- **PR 0.2** `docs(adr): Open Domain and entity numbering`. ADR-0020 Open Domain (closed instances leave `$domain`; no Submissions in expressions; entity creation time; History reads by query). ADR-0021 entity numbering (counters per bucket on the entity kind; plant time zone). Glossary entries. Accept ADR-0019. Settles the open questions in §6.

### Phase 1: record storage (ADR-0019)

Attesta is not in production, so this phase breaks persistence outright: no guard release, no migration, no rollback export. Existing Domains are dropped and reseeded from the fixtures.

- **PR 1.1** `build(deploy): run Mongo as a one-node replica set`. `mongod --replSet` plus an idempotent `rs.initiate()` healthcheck in `deployment/docker-compose.coolify.yaml` and the local override; `MONGODB_URI` in compose, `.env.example`, `scripts/checkout.sh:358` and `scripts/lib/host-env.sh` (host-side URIs need `directConnection=true`, since the member host is the container name); script tests (`scripts/test/checkout_test.sh`, `host-env_test.sh`); `DOCKER.md`, `README.md`, `QUICKSTART.md`. Add a replica-set Mongo service to `.github/workflows/tests.yml` so Mongo integration tests stop skipping in CI. Done when the current app runs unchanged on the replica set locally and in CI.
- **PR 1.2** `feat(org)!: store the Domain as records in transactions`. Replaces the one-document `MongoDomainStore` and drops the `org_domains` collection. Head (revision), entity, Submission and Job instance records; `Update` writes only what the appended Submission's `entitiesTouched` and any new Job instance name, and moves the head r → r+1 in one transaction; `Get` assembles in a snapshot read; ids stored verbatim, top-level fact keys keep `.`→`_`. Entity records carry their creation time (the minting Commit's timestamp), outside facts, readable by Go projections. Store contract tests shared by the memory and Mongo stores. Seeds (`seed.go`, `demo_commits.go`, `cmd/seed-loaded-extracted`) write through the new store; `QUICKSTART.md` says to wipe and reseed.

### Phase 2: evaluation

- **PR 2.1** `perf(org): build Domain bindings once per projection`. *Parallel, any time.* Build the `$domain` bag once per projection or request and share it read-only; drop the JSON round-trip clone; compute `each` membership once per stream projection instead of once per Job instance. The benchmark is the acceptance check: the 20-truck list build must drop from 26 s to well under a second, and growth must be about linear.
- **PR 2.2** `feat(org)!: evaluate days in the plant time zone`. Required top-level `timezone` in Org Config (ADR-0021), validated; `$today` bound in every binding (transforms, chrome, `readyWhen`, form bundle, boot preview) in that zone; `app/src/lib/org/form/schema-defaults.ts` follows it. Fixes the unbound `$today` in Feragame's `progressiveNumber` chrome.
- **PR 2.3** `feat(org)!: number entities from Config-declared counters`. `domain.entities.<kind>.number` (`bucket`, `field`, `id`), parsed into a typed entity-kind struct (today `OrgConfig.Domain` is `map[string]any`); counters as records written in the Commit transaction; `$day` and `$yymmdd` from the Commit time in the plant zone; `$next.<kind>` preview binding for chrome; validation (no `id` on a numbered mint, `field` declared, bucket and id read only the entity, `$day`, `$yymmdd`, `$n`). Feragame fixture: truck (daily), lot (client and day), container (plant-wide); delete the three duplicated prefix counts. Update `intake_register_progressive_test.go`, `commit_http_test.go`, `transform_bind_test.go`, `services/org-http/artifacts_test.go`, and any test asserting truck ids, which now restart daily.
- **PR 2.4** `refactor(org)!: remove Submissions from expression bindings`. *Parallel after 0.2.* Move `parked-loaded-extracted.yaml:45` (`$domain.submissions[taskId="weigh"]`) onto entity facts; drop Submissions from `domainBindingsWith` and the duplicate in `buildFormBindings`; validation rejects `$domain.submissions`; the Task form bundle stops shipping Submissions ([ADR-0005](../adr/0005-org-worklist-server-projection.md)); check the SPA's use of bundle bindings.
- **PR 2.5** `feat(org): bind only the Open Domain`. Depends on 1.2 and 2.4. Per [ADR-0020](../adr/0020-org-open-domain.md): the Commit that finishes an instance stamps its Job instances, Submissions and minted entities closed in the same write; entity kinds may declare `openWhile` (Feragame containers); `DomainStore` reads for the Open Domain and for closed-entity queries; Worklist, Load, Commit and QR resolve bind the Open Domain; Passports and QR lookups of closed entities go through the query read. Extend the benchmark: 1,000 trucks with 20 open must build the page in under 200 ms of server time.

### Phase 3: projections

- **PR 3.1** `feat(org): project Act now for an operator`. Per open instance, `todo` Tasks (`CollectActionableTaskRefs`, `worklist.go:400`) and startable Jobs, with waiting time from the instance's latest Submission; a no-roles variant for Platform Admin. Replaces `ListStreamInstances` as the page source.
- **PR 3.2** `feat(org): project History from Config`. `stream.history` parsing and validation; per-entity measure evaluation; Go grouping by zoom (`lot`, `groupBy` expressions, day, range); ratios after grouping; closed-entity query by creation-day range. Feragame fixture `history` block.

### Phase 4: stream page

- **PR 4.1** `feat(stream): show Act now and History on Org stream pages`. Org-only template branch, because `stream.html` and the instance card are shared with Formata (`buildWorkflowHomeViewWith`); keep `#stream-dashboard-results` and its live attributes so `web/src/main.js` refresh on `domain-revision` keeps working; Act now cards with deep links (`timeline_view.go` task paths); History with an htmx zoom control (`zoom`, `from`, `to` query params) and drill-down links; it/en messages; CSS per [`docs/css.md`](../css.md); djLint. Rewrite `org_my_streams_test.go` and the Org cases of `stream_instance_card_test.go`.
- **PR 4.2** `feat(admin): show Act now and History on Platform Admin Org streams`. Read-only Act now, admin hrefs (`adminOrgStreamInstancePath`); update `admin_org_streams_test.go`.
- **PR 4.3** `refactor(stream): remove the Org instance card list`. Drop Org use of the status filter rail, sort and pagination and their unused messages. Formata is untouched.

### Dependencies

```
0.1 → 0.2 → 1.1 → 1.2
2.1 (any time)
0.2 → 2.2 → 2.3 ← 1.2
0.2 → 2.4
1.2 + 2.4 → 2.5 → 3.1, 3.2 → 4.1 → 4.2 → 4.3
```

## 5. Decisions and deviations

- **No migration.** Attesta is not in production; persistence and Config shapes break freely, and Domains are wiped and reseeded. PRs that break them are marked `!`.
- **Storage first, as asked.** PR 2.1 is independent and removes the N² cost on today's storage; landing it early buys time while Phase 1 rolls out.
- **Ids are fixed at mint.** Correcting a lot's client does not renumber it; ids are printed on labels and FIRs.
- **Truck ids restart daily** (`261102-1`, `-2`, …). Today they carry the date but count every truck ever.
- **One numbering scheme per entity kind.** A transform-level override can come later if a plant needs one.
- **History measures must add up.** Only sums and counts; ratios are computed per group.
- **Formata keeps its page.** Org pages branch on `isOrgKind()`. History: the Formata runtime and that branch were removed later ([ADR-0028](../adr/0028-remove-the-formata-runtime.md)).
- **Change streams stay out of scope.** ADR-0015's in-process change feed is unchanged, even though the replica set makes change streams possible.

## 6. Settled in PR 0.2

[ADR-0020](../adr/0020-org-open-domain.md) and [ADR-0021](../adr/0021-org-entity-numbering.md) settle the earlier open questions:

- **Closing.** An instance closes in the Commit that finishes it, by the rule `/my` already uses. There is no close op and no `closedWhen` on the instance, because a Feragame truck has no fixed last Task.
- **Carried entities.** Kinds such as containers declare `openWhile` and stay in the Open Domain past their instance's close.
- **Lots and the Open Domain.** Lots close with their truck, so the truck's rules keep seeing them. History shows a lot from its own `closedWhen`, with or without a Passport.
- **Number buckets.** Past buckets are kept.
- **Time zone.** `timezone` is required.

Still open, for the PR that meets them:

- The shape of `$next.<kind>`, if chrome is evaluated in the SPA (PR 2.3).
- Closing records written outside every stream instance.
