# Org Domain storage: measurements and read paths

> **Evidence, not product law.** This note backs [ADR-0019](../adr/0019-org-domain-record-storage.md) and answers the measurement asked for in [#293](https://github.com/CLOSERPROJECT/attesta/issues/293). File references are to `server/internal/org/` unless prefixed `cmd/`. They describe the code as of December 2026.

## Measurements

The benchmark builds two template trucks with the real `TaskCommitter` against the Feragame fixture: one finished, one in progress. It then clones them N times with ids rewritten, 5% of the clones in progress. A finished truck has 3 lots of 30 pallets, 4 container registrations per lot, and 119 Submissions. Sizes are the BSON of `domainToMongoDoc`. Decode is `bson.Unmarshal` plus `domainFromMongoDoc`. Machine: Apple M1 Pro. The benchmark (`BenchmarkDomainBSON`) was written alongside stream-list card work and is not committed yet.

| Trucks | Document | Share of 16 MB | Decode | Allocated |
| --- | --- | --- | --- | --- |
| 1 | 74 KB | 0.4% | | |
| 100 | 7.1 MB | 42% | 73 ms | 45 MB |
| 1,000 | 72 MB | 429% | 793 ms | 448 MB |
| 5,000 | 364 MB | 2,170% | 5.1 s | 2.3 GB |

The limit is reached at about 230 trucks.

Where the bytes go, at 100 trucks:

- **Submissions: 5.74 MB (81%).** For one truck:

  | Task | Count | Bytes |
  | --- | --- | --- |
  | weigh | 90 | 35 KB |
  | markProgress | 3 | 9 KB |
  | register | 3 | 7 KB |
  | containerReg | 12 | 4 KB |
  | everything else | | 3 KB |

- **Entities: 1.33 MB (19%).**

  | Kind | Count | Bytes |
  | --- | --- | --- |
  | pallet | 9,000 | 1.25 MB |
  | lot | 300 | 68 KB |
  | truck | 100 | 8 KB |
  | container | 12 | 1 KB |

  Containers do not grow with trucks: they are plant-scoped and carried over between lots.
- **Job instances: 34 KB.**

Today every Commit `$set`s the whole `entities`, `submissions` and `jobInstances` fields (`store_mongo.go`, `domainWriteUpdate`). At 100 trucks, persisting one ~400-byte weigh Submission rewrites 7.1 MB.

## Who reads the whole Domain

Config expressions bind the whole Domain. `domainBindingsWith` (`transform.go`) puts every entity kind and every Submission into `$domain`, unfiltered. Job instances are not in `$domain`, but Go reads all of them directly (`starts_when.go`, `stream_projection.go`, `stream_membership.go`). Only `$instance.id` and `$stream.id` narrow anything, and only when an expression uses them.

The same binding is used by:

- `readyWhen` and `doneWhen`
- blocked reasons
- reads, rows and `each`
- transforms and instance id and label expressions
- initial form data
- passport snapshots
- HTTP effects
- QR rules

Feragame relies on the cross-instance reach:

- **Plant-wide:** truck ids count all trucks. Lot progressives count all lots of a client and day. Carry-over containers are matched by material with no lot filter. QR rules look entities up across instances.
- **Instance-local, but still scans:** pallets of this lot; one open lot per truck (it was plant-wide until #365). These scan a whole kind, filtered by `$instance.id` or `$stream.id`.

Which records an expression needs is therefore not statically known.

Readers and what triggers them:

| Reader | Trigger | Reads |
| --- | --- | --- |
| `requireStreamAndInstance` / `ensureStreamInstance` (`http.go`) | Every instance-scoped `/api/org` route | Whole Domain, used only to check that the anchor Job instance exists. Each route then reads it again. |
| Load (`load.go`, `domainSnapshot`) | `GET /api/org/domain` | Revision, then the Domain, then the instance Worklist. Filtering to the instance happens during evaluation. |
| Task form bundle (`form_bundle.go`, `buildFormBindings`) | `GET /api/org/task-form` | Whole Domain. Its `bindings` field ships every entity and Submission to the browser. |
| `ListStreamInstances` (`stream_projection.go`) | Timeline, `/my` stream home (`cmd/server`), stream catalog cards, admin instance page | Walks the anchor Job instances and runs a full Worklist projection for each. `each` membership is a JSONata `where` over a whole entity kind. Nothing stored says which stream instance a record belongs to. |
| Commit (`commit.go`) | `POST /api/org/commit` | The instance check, then a membership read (when the request names both a stream instance and a Job instance), then `Update`, which re-reads and re-evaluates the gates on each of up to 5 attempts. That is three whole-Domain decodes per Commit. |
| Recap, passports, QR resolve | Their routes | Recap filters Submissions by Task address. Passports scan Job instances. QR runs an unfiltered Worklist. |
| Change feed (`events_http.go`) | SSE | Revision only, with a Mongo projection. |
| Seeds | CLI / prepare | `Put(EmptyDomain())`, and `DeleteExceptStream`. |

## Write path

`Commit` takes these steps:

1. Read the Config.
2. Call `Domains.Update(fn)`, where `fn` does the following:
   - Re-evaluates authorization, `sequenceOk` and `readyWhen` on the given Domain.
   - Runs `applyConfigCommit`, which runs the transform and then `Mutate`. `Mutate` deep-clones the Domain, applies mint and patch ops (a patch merges facts, and a null unsets one), appends exactly one Submission whose `entitiesTouched` lists every op, and appends one Job instance on `startingNew`. Nothing is deleted.
3. After the Domain write, issue passports, run HTTP effects and write links. None of these roll the Domain back.
4. Notify the change feed last, via a `defer`.

The revision is +1 per `Put` or `Update`. `Update` retries on a revision mismatch and returns `ErrDomainConflict` after 5 attempts. Documents written before revisions existed decode as revision 0.

## Mongo key encoding

`encodeMongoKey` rewrites `.` to `_`, and `decodeMongoKey` rewrites every `_` back to `.`. It applies to:

- entity kind names
- entity ids
- top-level entity fact keys
- top-level Submission fact keys

Nested keys and values are untouched. Pallet ids (`<lot>.<n>`) appear both as entity ids and as top-level fact keys of weigh and markProgress Submissions. No key in the Feragame fixture contains `_` today, but nothing prevents one, and it would be corrupted on the round trip.

## Deployment

Every deployment runs a standalone `mongo:7.0` (`deployment/docker-compose.coolify.yaml`, `deployment/docker-compose.local-override.yaml`). CI starts no Mongo. Standalone Mongo has no multi-document transactions, no retryable writes and no change streams.
