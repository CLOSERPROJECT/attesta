# Glossary Map

Attesta has three vocabularies. Every vocabulary file is named `GLOSSARY.md`; this map is `GLOSSARY-MAP.md`. How to edit an entry: [`docs/agents/glossary.md`](docs/agents/glossary.md).

- [Root glossary](./GLOSSARY.md), people and membership on every surface: Organization, Affiliation, standing (Org admin / Member), Organization roles, Registration, verification, Invitation / Join / creation requests.
- [Org](./docs/org/GLOSSARY.md), the product on `/my`, `/app`, `/admin` and the public pages: Org Config, Domain, **Stream** / **Stage**, **Org stream instance**, Jobs/Tasks, Operator home, Worklist, Commit, Passport. The Org ADRs (0005 onward) use these nouns.
- [Feragame](./docs/feragame/GLOSSARY.md), the plant nouns of the first Org Config demo: Lot session, Jobs `intake` / `lot_processing`. They are **payload**, not platform Decisions. Fixture checklist: [`docs/agents/feragame-fixture-authoring.md`](docs/agents/feragame-fixture-authoring.md).

## Relationships

- **Stage → Stream:** every **Stage** (in the Org engine: Org stream) belongs to a calculated **Stream**. Passport inputs link Stages into one Stream; a Stage with no links is a Stream of its own. Known exception: a Stage left out by the materials rule belongs to none. The Platform Admin publishes Streams ([ADR-0026](docs/adr/0026-calculated-streams.md)).
- **`/my` → `/app`:** `/my` lists the Organization's Stages and the instances of each; `/app` works one Org stream instance ([ADR-0014](docs/adr/0014-org-config-as-stream.md)).
- **Feragame → Org:** Feragame is one Organization’s Config + Domain shape evaluated by the dumb executor. Plant entity names and open/close laws belong in the Feragame glossary / fixture, not in Attesta ADRs.
- **Membership → Org:** Organization / Affiliation / Organization roles gate who may act; **Config role** slugs should align with **Organization role** slugs where Cerbos checks membership.
- **Role catalog vs Role catalog:** the Organization Role catalog lives in root [`GLOSSARY.md`](GLOSSARY.md); the Config Role catalog lives in [`docs/org/GLOSSARY.md`](docs/org/GLOSSARY.md). Do not conflate them.
