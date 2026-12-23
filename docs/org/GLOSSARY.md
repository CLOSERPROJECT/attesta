# Org (`/my` and `/app`)

Each Organization describes its own part of the work as one or more **Stages**, each a versioned **Org Config** with its own accumulating **Domain**. Operators find their Stages on `/my` and work **Org stream instances** (filtered views over Domain) in `/app`. See [ADR-0014](../adr/0014-org-config-as-stream.md). Platform Admin reads the same Stages under `/admin/streams/org/<org>/<stream>/…`, where the path names the Organization. See [ADR-0017](../adr/0017-platform-admin-org-stream-seam.md). **Streams** are calculated from Stages and span Organizations ([ADR-0026](../adr/0026-calculated-streams.md)).

Shared membership: root [`GLOSSARY.md`](../../GLOSSARY.md). Map: [`GLOSSARY-MAP.md`](../../GLOSSARY-MAP.md). Decisions: [`docs/adr/`](../adr/). Config authoring: [`org-config-authoring.md`](../agents/org-config-authoring.md).

## Language

### Org Config and domain

**Org Config**: The versioned authored document for one **Org stream**: role catalog plus keyed Jobs, each with an ordered Task array, plus a `stream` section for `/my` presentation.\
_Avoid_: Workflow; stream template; running the whole config as an instance

**Config version**: One immutable revision of an Org Config.\
_Avoid_: Blueprint executable hash; treating every save as a new org

**Active Config version**: The Config version the Org stream uses for new work and for Load. Pinning policy is separate.\
_Avoid_: Implied “latest file on disk” without an (org, stream) pointer

**Domain**: The Org stream’s accumulating facts: entities with stable ids plus append-only submission history. One Domain per Org stream.\
_Avoid_: One Domain per Org stream instance

**Domain store**: The persistence of one Org stream's Domain as records, one per entity, Submission and Job instance, plus its **Domain revision**. Commit writes are optimistic: concurrent writers retry the Commit's gates against the current **Domain revision** instead of overwriting. See [ADR-0019](../adr/0019-org-domain-record-storage.md).\
_Avoid_: Forms writing entities directly

**Domain revision**: The count of writes to one Org stream's Domain, +1 per write; timelines compare it to know their projections are stale. See [ADR-0015](../adr/0015-org-domain-change-feed.md).\
_Avoid_: version (Config version is a different noun), etag

**Open Domain**: The part of an Org stream's Domain that Config expressions bind: the records of open Org stream instances plus plant-scoped records not yet closed. An instance and the entities it minted leave it in the Commit that **closes** the instance, except those carried by `openWhile`. See [ADR-0020](../adr/0020-org-open-domain.md).\
_Avoid_: Live Domain; active Domain; a Domain per instance; History's closed filter as leaving the Open Domain

**Closed** (Org stream instance): The instance takes no more work and never reopens, because a Commit finished it or ended it early with an **Outcome**. `/app` calls work with an Outcome **Closed early** (it: Chiuso in anticipo). See [ADR-0020](../adr/0020-org-open-domain.md).\
_Avoid_: Reading closed as done; reopening; Archive

**Outcome** (status `ended`): Why somebody ended an Org stream instance: a name declared in `stream.outcomes`, with the person's reason. An instance that closed only because it was finished has none. See [ADR-0020](../adr/0020-org-open-domain.md) and [authoring](../agents/org-config-authoring.md#ending-work-early-onsubmitclose).\
_Avoid_: Task status; a decision that can be taken again (on hold, request changes); rejected Passport

**Entity number**: The progressive the platform assigns at Commit to a minted entity of a numbered kind, from a per-bucket counter declared on the kind; the entity's id is built from it and it is never reused. See [ADR-0021](../adr/0021-org-entity-numbering.md).\
_Avoid_: Count-based id expressions; auto-increment; renumbering on correction; an `id` on a numbered mint

**Ref**: A field a Config declares on an entity kind (`refs: {field: targetKind}`) that holds the id of one entity of the target kind. The platform stores and indexes it, and membership and measures join through it. See [ADR-0022](../adr/0022-org-entity-refs-and-measures.md).\
_Avoid_: Foreign key (as a platform check: nothing verifies the target exists); relation; joining by field-name convention; any fact value that happens to equal an id

**Entity label**: The singular and plural nouns a Config declares on an entity kind (`label: {one, other}`). The stream page uses them for card titles, member counts and progress text. See [ADR-0022](../adr/0022-org-entity-refs-and-measures.md).\
_Avoid_: Plant nouns in platform i18n or executors; titles authored per card or zoom

### Stream and Stage

**Stream** (it: flusso): The whole flow of a final product, across one or more Organizations, calculated from the **Passport inputs** that connect their Configs. The Platform Admin names and publishes it. See [ADR-0026](../adr/0026-calculated-streams.md).\
_Avoid_: Passport chain; one Organization's part (that is a **Stage**); an authored list of Stages

**Stage** (it: fase): One Organization's part of a **Stream**: one Org Config with its own Active Config version and Domain, isolated from the Organization's other Stages. The Org engine (`server/internal/org`), the Config key `stream:`, `/api/org` and the entries below still call it an **Org stream**. See [ADR-0014](../adr/0014-org-config-as-stream.md).\
_Avoid_: Stream (for one Organization's part); step; treating all of an org’s Config as one Stage; sharing entities across Stages

**Final product**: The product of a **Stream**'s last **Stage**: its Passports are taken by no other Stage. A Stream has one, or one for each material.\
_Avoid_: Output (any Stage has outputs); end stage as a Config setting

**Material**: What a **Stage** says its flow is about, listed under `stream.materials`. It splits a **Stream** whose last Stage lists several. See [ADR-0026](../adr/0026-calculated-streams.md).\
_Avoid_: Everything a Stage outputs; Category; a Domain fact

**Stream record**: What the Platform Admin stores about a **Stream**: name, description, sub-category, whether it is published, and the map last confirmed. See [ADR-0026](../adr/0026-calculated-streams.md).\
_Avoid_: A stored copy of the calculation; Org Config

**Public stream card**: The public home's presentation of one published **Stream**. Distinct from the Operator-home discovery card, which presents a **Stage**. See [ADR-0026](../adr/0026-calculated-streams.md).\
_Avoid_: Stage card (the Operator home card), process card, landing stream tile, showcase stream

### Org stream

**Org stream**: The name the Org engine, `/api/org` and older documents use for a **Stage**: one Org Config exposed on `/my`. See [ADR-0014](../adr/0014-org-config-as-stream.md).\
_Avoid_: New prose or UI copy (say **Stage**)

**Org stream instance**: A filtered view over an Org stream’s Domain, anchored on one **anchor Job** instance plus the Job instances its `each` steps select—not a Domain of its own. See [ADR-0014](../adr/0014-org-config-as-stream.md).\
_Avoid_: Domain per instance; process; whole-config execution

**anchor Job**: The Job whose instances define Org stream instances (Play starts that Job’s start Task).\
_Avoid_: Treating every Job as an instance boundary

**each**: Authored on a stream step as a kind (`each: lot`, or `{kind, via}` when the kind has several refs to the anchor kind): the step repeats once per entity of that kind whose ref holds the instance's id, as one timeline row (or group) per match. See [ADR-0022](../adr/0022-org-entity-refs-and-measures.md).\
_Avoid_: submit cardinality `many`; nesting Jobs; an expression selecting members

**blockedReason**: Authored expression that explains why a Task is not ready, shown in the timeline when the Task is blocked.\
_Avoid_: Encoding the gate itself (that stays **readyWhen** / **startsWhen**)

### Jobs and tasks

**Job**: A top-level authored chapter in the Org Config. Groups a Task tree; may be **repeatable** (many Job instances). Jobs are not nested inside Jobs.\
_Avoid_: Step (outside the Config key `steps`); phase; nesting Jobs; treating a Job as a single submit leaf

**Task**: A leaf submit unit under a Job: gated work that yields a **Submission** via **Commit**. Authored **submit cardinality** is `once` (default) or `many`. Names which **Config roles** may complete it.\
_Avoid_: Substep (outside the Config key `substeps`); Form (when meaning this unit); modeling multi-pass work as a Task group; leaf Job; task instance

**submit cardinality**: Authored Task choice of `once` or `many`. **Once:** one successful Submission finishes the Task on that Job instance. **Many:** each Commit appends a Submission; the Task becomes Worklist/stream **done** only when authored **doneWhen** is true. See [ADR-0008](../adr/0008-org-task-submit-cardinality.md).\
_Avoid_: Repeatable Task groups for multi-submit; calling cardinality “repeatable” (that word remains Job-level); treating a many Commit alone as finishing the Task

**doneWhen**: Authored Task gate that makes a `submit: many` leaf Worklist/stream **done** when true (boolean Domain expression, or set-completion form). Mandatory on `many`; forbidden on `once`. See [ADR-0008](../adr/0008-org-task-submit-cardinality.md) and [`done-when-spec.md`](done-when-spec.md).\
_Avoid_: sealed; inferring terminality from readyWhen shape; using doneWhen on once; treating Submission presence alone as many-done

**Task status**: The projected state of a Task on a Job instance, one vocabulary for the Worklist, timeline, `/my` and `/app`: **todo** (ready, the viewer’s Config role may complete it), **active** (ready, another role’s turn), **upcoming** (not ready, no history), **idle** (many, has history, not ready, **doneWhen** false), **done**. On a closed Org stream instance a Task is only **done** or **upcoming**. Projected, never persisted. See [ADR-0018](../adr/0018-org-task-status-vocabulary.md).\
_Avoid_: The retired words under Historical / rejected

**idle**: Task status for a `submit: many` Task with ≥1 Submission that is not ready and whose **doneWhen** is false. Distinct from **upcoming** (not ready, N=0 Submissions) and **done** (once has Submission, or many **doneWhen** true). See [ADR-0008](../adr/0008-org-task-submit-cardinality.md) and [ADR-0018](../adr/0018-org-task-status-vocabulary.md).\
_Avoid_: Calling idle “done” without Config **doneWhen**; conflating idle with upcoming

**forMyRole** (timeline): Server-stamped flag when the viewer’s Config roles intersect the Task’s allowed roles (any status). Default timeline Show-all-off filter; **orgActionable** (true exactly when status is **todo**) remains act-now only.\
_Avoid_: Filtering the default list on orgActionable alone; treating forMyRole as Commit eligibility

**Job instance**: One occurrence of a repeatable Job within the Org stream Domain. Distinct from Domain entities the Config may mint for the same real-world beat.\
_Avoid_: Step instance (legacy experiment name); whole-config execution instance; Node (domain docs); treating the Job instance as a substitute for a Domain entity

**finished** (Job instance): Platform rule—a Job instance is finished when every `submit: once` Task on it is `done` and every `submit: many` Task’s **doneWhen** is true. Drives the timeline, the member rollup on Act now cards and, with an **Outcome**, what leaves the **Open Domain**.\
_Avoid_: Domain-predicate-only finished; ignoring `submit: many` Tasks for finished; a separate Job-level doneWhen expression

**Task path**: Stable address of a Task under a Job (Job key + Task key).\
_Avoid_: Hard one-level child index as the only public address; bare substep id without Job context when paths matter

**startsWhen**: Job-level start gate over Submissions of a named Task. Distinct from Domain readiness (**readyWhen**).\
_Avoid_: Locked (as the gate state word); encoding entity open/closed law; availableWhen; calling startsWhen “unlock”

**readyWhen**: Task-level Domain readiness (boolean expression over Domain), combined with the Task’s role gate. Distinct from **startsWhen** and **doneWhen**; primary gate for Domain entity state.\
_Avoid_: availableWhen; hiding unavailable Tasks; binding operator identity into the expression; overloading startsWhen for Domain facts; calling readyWhen “unlock”; `$domain.submissions` (not bound; Config validation rejects it, ADR-0020)

**Submission**: Record that a Task succeeded on a Job instance: time, actor, **Acting role**, **Config version**, facts snapshot, and entitiesTouched (mint/patch of Domain entities by kind + id); keyed with Task path. See [ADR-0029](../adr/0029-what-a-submission-records.md).\
_Avoid_: Treating entity fields alone as completion; putting the submitter only inside form facts

**Draft**: Working data of an in-progress Task before Submission. Not part of Domain until Commit succeeds.\
_Avoid_: Submission; Domain

**File field** (it: campo file): A Task form field that stores one or more files, declared in the Org Config like any other field. See [ADR-0027](../adr/0027-org-task-form-files.md).\
_Avoid_: Evidence field; attachment; link field

**Upload**: A file sent from a **File field**. A **Submission** takes it, and one that none takes is removed. See [ADR-0027](../adr/0027-org-task-form-files.md).\
_Avoid_: Draft; attachment

### Roles

**Role catalog**: The set of **Config roles** declared on the Org Config. Distinct from the Organization **Role catalog** of membership roles ([`GLOSSARY.md`](../../GLOSSARY.md)).\
_Avoid_: Putting platform-only standing in the catalog; Stream role; conflating with Organization roles

**Config role**: One named role in the Org Config catalog (slug). Tasks list which Config roles may complete them.\
_Avoid_: Stream role; conflating with Org admin standing; Operator (the default membership role name) for every Config role; plant-named role branches in executors

**Acting role** (it: ruolo con cui si agisce): The one **Config role** in which a person completes a Task, checked at Commit and kept on the **Submission**. See [ADR-0029](../adr/0029-what-a-submission-records.md).\
_Avoid_: The roles a person holds; the roles a Task allows; current role (nothing keeps one between Commits)

**Org catalogs** / `$catalogs`: Authored bag on Org Config for stable org knowledge (lookups, enums, labels). Not Domain entities, not the Role catalog, not Chrome.\
_Avoid_: Treating catalogs as Domain kinds; conflating with Role catalog or Chrome display catalog

**Chrome**: Task display catalog (not submit facts). Not **Timeline presentation**.\
_Avoid_: Naming the Worklist or timeline paint “Chrome”

### Passport / DPP

**Passport** (it: Passaporto): The issued Digital Product Passport for one Domain subject. Its public page and its credential say the same, frozen when it was issued, and never read the live Domain. See [ADR-0007](../adr/0007-org-dpp-production.md).\
_Avoid_: SPA-assembled passport payloads; treating one plant’s YAML as the feature itself

**Passport lock**: The operator Task that approves a subject’s gathered facts and issues its **Passport**. Distinct from form seal and from any historical Worklist Unlock status word. See [ADR-0007](../adr/0007-org-dpp-production.md).\
_Avoid_: Auto-issue on Domain predicate alone; conflating Passport Domain `locked` with removed Worklist Unlock status

**Passport snapshot**: Immutable projection of related Domain facts frozen into the Passport record on Commit, for downstream Configs to read. Later Domain edits do not rewrite what the Passport claims. See [ADR-0007](../adr/0007-org-dpp-production.md).\
_Avoid_: What the public reads (that is **Passport facts**); live Domain as the passport body; mutable “current view” credentials; “passport” as just another Domain entity row

**Passport facts**: The labelled values that a **Passport** says to people, made from its **Passport snapshot** when it is issued. Anyone can read them. Authoring: [`org-config-authoring.md`](../agents/org-config-authoring.md#what-people-read-the-facts-of-a-passport).\
_Avoid_: Raw snapshot; Domain facts; claims (UNTP uses that word for something else)

**Signed Passport** (it: Passaporto firmato): A **Passport** with Attesta's signature over what it says in public. The signature proves that the text was not changed since Attesta issued it, not that the facts are true. See [ADR-0030](../adr/0030-signed-passports.md).\
_Avoid_: Signed by the Organization; certified or notarized Passport; **Passport lock** (the Task that issues it); a signature made with a test key as proof

**Passport input**: An issued upstream **Passport** that a downstream subject takes, and the declared source on its entity kind that says which streams may supply it. Only issued Passports can be taken, and the downstream Passport freezes which ones it took. See [ADR-0025](../adr/0025-org-passport-chains.md).\
_Avoid_: Unissued upstream work as an input; a copy of the upstream **Passport snapshot**; a same-stream reference between entities

### Finding Stages

**Operator home** (`/my`): Where an affiliated user lands. It lists Attention items ([`GLOSSARY.md`](../../GLOSSARY.md)), **Upcoming stream instances** and **Stage discovery**. See [ADR-0014](../adr/0014-org-config-as-stream.md).\
_Avoid_: Home (alone; `/` is the public home); dashboard; `/app` as the landing

**Stage discovery**: The part of Operator home that lists the **Stages** of the user's Organization, filtered by **Category** and **Sub-category**.\
_Avoid_: Stream picker; the public list of **Streams** on `/`

**Startable stage**: A **Stage** where the viewer may start a new **Org stream instance**, because they hold a Config role that may complete the start Task of its **anchor Job**. Appearing in Stage discovery does not make a Stage startable.\
_Avoid_: Accessible stage; visible stage

**Upcoming stream instance**: An open **Org stream instance** where the viewer will be needed but cannot act yet: the second group of **Act now**, across their Organization's Stages. A watchlist, not an Attention item.\
_Avoid_: Pending; scheduled; a calendar event

**Platform stage catalog** (`/admin/stages`): The Platform Admin's list of the **Stages** of every Organization. See [ADR-0017](../adr/0017-platform-admin-org-stream-seam.md).\
_Avoid_: Operator home; Stage discovery; `/admin/streams` (the calculated **Streams**)

**Category**: A platform-wide group for browsing **Streams** and **Stages**, managed by the Platform Admin.\
_Avoid_: Topic; tag; theme; **Material**

**Sub-category**: A finer group under exactly one **Category**.\
_Avoid_: Tag; topic; Category (when meaning the finer group)

**Categorization**: The one **Sub-category** a **Stream** or a **Stage** is filed under, if any. A Stage names it in its Config, a Stream in its **Stream record**; a Category alone counts as none.\
_Avoid_: Required category; category-only membership

### Operator surfaces

**Dumb executor**: Platform code only evaluates Org Config; plant business rules live in Config. See [`AGENTS.md`](../../AGENTS.md).\
_Avoid_: Plant- or domain-named branches in executors; exclusivity law outside Org Config

**OperatorIdentity**: The actor context for role gates and Submission actor. Not the Org Config document.\
_Avoid_: Principal; Operator (catalog role label) for this bag

**Commit navigation**: Where the operator goes after a successful Task Commit. Commit `home` means the Org stream instance home. See [ADR-0006](../adr/0006-org-operator-worklist-home.md).\
_Avoid_: Client-side auto-advance; overview as Commit destination; unscoped `/app` as landing

**Advance target eligibility**: Whether a Task Commit may auto-advance into another Task on that Job instance. See [ADR-0006](../adr/0006-org-operator-worklist-home.md).\
_Avoid_: Treating “next Task in Config order” as always correct after Commit

**Commit**: Authoritative accept of a sealed **Task** into Domain. See [ADR-0005](../adr/0005-org-worklist-server-projection.md) and [ADR-0006](../adr/0006-org-operator-worklist-home.md).\
_Avoid_: Folding Drafts into Commit; SPA re-deriving post-Commit destination

**Load**: Bring Worklist and Active Config context into the operator UI for one Org stream instance. Keyed by (org, stream, Org stream instance). See [ADR-0005](../adr/0005-org-worklist-server-projection.md) and [ADR-0014](../adr/0014-org-config-as-stream.md).\
_Avoid_: Whole-config execution id as the load key; org-only Load without stream and instance

**Worklist**: Server projection of act-now Jobs and **Task status** values for one Org stream instance, rendered as the `/app` timeline. Closed instances are found again under **Past instances**. See [ADR-0005](../adr/0005-org-worklist-server-projection.md), [ADR-0006](../adr/0006-org-operator-worklist-home.md), and [ADR-0014](../adr/0014-org-config-as-stream.md).\
_Avoid_: Job surface; Chrome; board; Operator home (the `/my` landing); peer home bands for In progress / Completed; plant-wide Worklist across instances

**Provisional start**: The Worklist's offer to start a Job's first Task before its Job instance exists. For a Job with `seedField` it is bound to one `each` row, and that row's id, the **projection seed**, binds as `$instance.id` for form projection and provisional `readyWhen`, while Commit still opens a new Job instance. Authoring: [`org-config-authoring.md`](../agents/org-config-authoring.md#seed-bound-provisional-start).\
_Avoid_: Provisional Start Scope; seed scope; scope id

**Recap**: Timeline overview table for one Task at a Submission address, narrowed by the active Scope. Config may project Domain entities via `entitiesTouched`, or fall back to one row per Submission. See [ADR-0016](../adr/0016-org-task-recap-entities.md).\
_Avoid_: Stamping createdBy on entities; mint-time field snapshots; SPA re-deriving the table from Domain

**Scope**: Task-level tab selector over a catalog of a many-submit Task. The active key narrows the Recap to matching rows and fills (and hides) the form field it names. Authoring: [`org-config-authoring.md`](../agents/org-config-authoring.md).\
_Avoid_: Recap group; groupBy; filter (a Scope also fills the form); provisional start scope; seed scope (that is the projection seed of a **Provisional start**); the Go `org.Scope` (the (org, stream) persistence key, not this noun)

**branch**: Timeline accordion that groups Tasks: a once Job chapter (`data-nest=step`) or one `each` Job-instance row (`data-nest=row`).\
_Avoid_: “steps and step instances”; calling a Task a branch; git / code branch

**Org stream page**: The page of one **Stage**, on `/my` for operators and under `/admin` for the Platform Admin, with the tabs **Act now**, **History** and **Past instances**. See [ADR-0024](../adr/0024-org-stream-page-assembly-in-cmd.md).\
_Avoid_: Dashboard; the public page of a **Stream**

**Act now** (it: Adesso): The present tab of an Org stream page: the open Org stream instances where the viewer can act on a Task now, then those where a Task of theirs is not ready yet; others are hidden. A card carries the instance's measures, its members with a status rollup and, for a viewer with Config roles, the titles of those Tasks (For you); Platform Admin (RoleBlind) sees every open instance in one list, oldest first, read-only, with no For you; a viewer with no Config roles is not RoleBlind. See [ADR-0022](../adr/0022-org-entity-refs-and-measures.md).\
_Avoid_: Worklist (one instance's projection); Operator home; inbox; wait time; empty Config roles as the open-list observer

**Measure**: A named figure Config declares under `stream.measures`, computed over one root entity and the entities that ref it (sum, count, ratio, an optional split by a catalog-bound fact). Act now cards, History views and Task-form Chrome show the same measure from one evaluator, and the page formats its unit. See [ADR-0022](../adr/0022-org-entity-refs-and-measures.md).\
_Avoid_: Expression over `$domain` (the escape hatch `expr` never binds it); History-only metric; ratio of ratios

**History** (it: Storico): One of the three tabs of an Org stream page (Act now, History, Past instances): entities that Config's History filter calls closed, shown in History views. Its filter is read-side and separate from closing out of the Open Domain. See [ADR-0020](../adr/0020-org-open-domain.md), [ADR-0022](../adr/0022-org-entity-refs-and-measures.md) and [ADR-0024](../adr/0024-org-stream-page-assembly-in-cmd.md).\
_Avoid_: Recap (Task Recap); Archive; done filter; treating History as the closed part of the Domain

**Past instances** (it: Istanze passate): The third tab of an Org stream page: the stream's closed anchor instances, newest first, paged. Open instances are in Act now. See [ADR-0022](../adr/0022-org-entity-refs-and-measures.md) and [ADR-0024](../adr/0024-org-stream-page-assembly-in-cmd.md).\
_Avoid_: Archive; open + closed list

**History view**: One of two Config-labeled ways to read History: **rows** (closed entities newest first, paged, each with its measures) and **totals** (measures summed over a plant-day range chosen with the range picker). History opens on totals; its views list totals first. See [ADR-0022](../adr/0022-org-entity-refs-and-measures.md).\
_Avoid_: Zoom; drill-down; group-by levels; day bars

**Stream timeline**: The read-only tree of Jobs, **each** rows and Tasks of one **Org stream instance** that the Platform Admin sees under `/admin`. Operators see the **Worklist** in `/app` instead.\
_Avoid_: The `/app` timeline; action list

**Timeline presentation**: The UI states the `/app` timeline derives from Worklist data and viewer toggles. Standing (status, Now/Later/For you, starts, chips) is server Worklist law; Collapsible open state, including the done board and the boot preview opening every nest, is SPA presentation. Never authored in Config; DTO `expanded` stays act-now only. See [ADR-0023](../adr/0023-worklist-expanded-act-now.md).\
_Avoid_: chrome (the Task display catalog); board chrome; styling from stream status directly; server-owned nest paint

## Historical / rejected

Do not revive as Org nouns. Living multi-pass work is **submit cardinality** `many` + **readyWhen** + **doneWhen** (see [ADR-0008](../adr/0008-org-task-submit-cardinality.md)). Sibling / Domain prerequisites live in **readyWhen** (and Job **startsWhen** for start)—not Unlock. Finished instances are found again under **Past instances**, not Archive.

**sealed**: Rejected stream/Worklist status for a finished many leaf. Living status reuses **done** when **doneWhen** is true.\
_Avoid_: Reviving sealed beside idle/done/upcoming

**Archive**: Former `/app` surface listing past/completed Job instances into overview. Removed ([ADR-0014](../adr/0014-org-config-as-stream.md)); **Past instances** replaces it.\
_Avoid_: Reviving Archive on `/app`; day→shift→lot Archive hierarchy

**Job instance overview**: Former read-only Job-instance surface reached from Archive. Removed ([ADR-0014](../adr/0014-org-config-as-stream.md)); the instance timeline in `/app` replaces it.\
_Avoid_: Treating overview as the operator timeline

**Unlock order**: Former in-Job sibling-order gate (optional `unlockFrom` predecessor) and Worklist status `locked`. Removed from the platform; Config rejects authored `unlockFrom`.\
_Avoid_: Reintroducing Unlock as platform law; calling readyWhen “unlock”

**child Task**: Former name for a Task under a Task group; replaced by **submit cardinality** `many` + **readyWhen** + **doneWhen**.\
_Avoid_: Reviving child Tasks or group nesting; Subtask; task instance

**Task group**: Former composite node under a Job; removed.\
_Avoid_: Calling a Task group a Task; jobs all the way down

**Spawn** / **Close** / **spawningNew**: Former Task-group affordances and Commit mint kind; removed with groups. See [ADR-0008](../adr/0008-org-task-submit-cardinality.md) and [ADR-0012](../adr/0012-org-commit-mint-intent.md).

**Whole-config execution** (historical name `Config run`): One “run of the config” with its own Domain — replaced by one Domain per Org stream + repeated Job instances / Org stream instances.

**LoadRunPort** / **AuthPort** / **AuthorizerPort** / **HttpPort** / **Task form bundle**: Retired or seam-only names. Living operator nouns are **Load**, **Commit**, **Worklist**, **OperatorIdentity**. Side-effect and projection Decisions: [ADR-0005](../adr/0005-org-worklist-server-projection.md), [ADR-0010](../adr/0010-org-http-side-effects.md).

**actionable** / **available** / **unavailable** (Worklist) and **available** / **pending** / **locked** (Org timeline), and “Next” as the chip for **upcoming**: Retired Task status names, replaced by **todo** / **active** / **upcoming** / **idle** / **done**. See [ADR-0018](../adr/0018-org-task-status-vocabulary.md).\
_Avoid_: Reviving split server/timeline status names; `available` for the other-role state

**Step** / **Substep** / **Step instance**: Former names for Job / Task / Job instance. They live on in the Config keys `steps` and `substeps` and in the code of the **Stream timeline**. Timeline step+row nests are **branch**, not “step / step instance”.

**workflow** / **process**: Names from the removed Formata runtime ([ADR-0028](../adr/0028-remove-the-formata-runtime.md)) for a **Stage** and an **Org stream instance**. Some stored category slugs, marketing text keys and CSS classes still carry them; do not use them in new code or prose.

**Stream dashboard** / **Stream discovery** / **Platform stream catalog**: Former names of the **Org stream page**, **Stage discovery** and the **Platform stage catalog**.

**Passport chain**: Former name for Org streams linked by **Passport inputs**. The whole is a **Stream** and each link is a **Stage** ([ADR-0026](../adr/0026-calculated-streams.md)).
