# Org streams chain through the issued Passports they take as inputs

**Status:** accepted

Value chains cross Org streams and Organizations: a batch collected by one org is analysed by a second and processed by a third. Org streams are isolated ([ADR-0014](0014-org-config-as-stream.md)) and a Passport freezes only its own subject's facts ([ADR-0007](0007-org-dpp-production.md)), so today nothing says that one Passport was made from another, and a legacy Formata Stream spanning several orgs has no Org equivalent.

**Decision:** a downstream Org stream takes **issued** upstream Passports as declared inputs, and the issued Passport records which ones it took.

- **Declared on the entity kind.** `domain.entities.<kind>.inputs.<field>` names the allowed sources as `org/stream[/kind]`, whether the field holds one Passport or many, and optional `min` and `max`. It sits beside the refs of [ADR-0022](0022-org-entity-refs-and-measures.md), so one fact is declared in one place. A Task form shows the field with a platform picker declared by a Task key `inputFields`.
- **Value.** A host-free Digital Link path of an issued Passport. Scans and QR codes yield it, it is the Passport's public identity, and it does not depend on the deployment's origin.
- **Issued only.** Unissued upstream work cannot be bound. An issued Passport is immutable, so resolutions can be cached and a chain cannot cycle.
- **Checked on Commit.** Every changed input field is validated server-side (shape, canonical form, `max`, that the Passport exists and matches a declared source). `min` is enforced when the Passport is issued, because a field is usually filled over several Tasks. A Config that is missing an upstream stream is not an error when it is loaded, since Configs load in any order. A set-level chain lint (tests and seed) checks that every declared source names a stream that issues Passports.
- **Frozen at issue.** The downstream Passport stores, per input, the upstream link, identity and a digest of the upstream record, never a copy of its snapshot. That digest is for Attesta's own record and is not the one in the credential. No new collection holds the chain: the edges live on the Passport record and are indexed both ways. The Passport also records its **kind**, the subject entity kind, so a source path can name it.
- **`$inputs`.** The bound inputs, with their upstream snapshots, are readable in the Passport's identity and snapshot expressions and in the Lock preview, which must still evaluate what freezes. They are not bound in transforms, `readyWhen`, derived facts or other chrome.
- **Trace both ways.** The upstream tree follows the frozen inputs and is public, like the Passports it traverses. "Used in", the downstream direction, is shown only to signed-in members of the upstream Passport's Organization and to Platform Admin.
- **Credential.** The UNTP credential carries one `relatedDocument` of type `dpp` per input. For a signed input it links the signed text and carries the SHA-256 of exactly that text, so an outsider can follow the chain and see that no Passport in it was replaced. An unsigned input is linked without a digest, because its JSON is built on each request and has no fixed bytes. The digest says which text was taken, not that its signature is good: a checker checks each Passport on its own ([ADR-0030](0030-signed-passports.md)).
- **Reuse is allowed.** One upstream Passport may feed any number of downstream units. Quantities are Config facts beside the reference, and the platform neither enforces nor reserves them. The picker lists every issued Passport of the declared sources, and a pasted or scanned Digital Link resolves to one. It shows how many downstream Passports already name each.

A stream issues one Passport kind for now. The kind slot in the source path is reserved so several kinds per stream need no syntax change.

**Considered options:** (1) A root `inputs:` block or Job-level inputs — rejected: the bound data is an entity fact, and Job instances hold none. (2) Bind in-progress upstream work or external id strings — rejected: hand-offs are Passports, and unissued work is mutable. (3) An internal `org/stream/subject` key or an absolute URL as the value — rejected: scans yield Digital Links, and absolute URLs tie records to a host. (4) Copy upstream snapshots into the downstream record — rejected: upstream records are immutable and stored already, and UNTP composes documents rather than nesting them. (5) A separate edge collection — rejected: a second store with its own consistency story, redundant with the frozen inputs. (6) Failing Config load or Put on a missing upstream stream — rejected: it couples one stream's Commit to other streams' Configs. (7) A picker as an `enum` injected into the form — rejected: lists are open-ended and the server must enforce validity anyway.

## Locked

- Inputs are declared on entity kinds and bind issued Passports by Digital Link path.
- The Passport freezes link, identity and digest of each input, and the chain is read from those edges.
- The digest of an input in the credential covers the exact signed text behind its link.
- `$inputs` exists only in Passport expressions and their preview.
- The upstream tree is public. "Used in" is not.
- Config never has to be able to see another stream's live Domain.

## May change without a new ADR

Key spelling, the picker's behavior and paging, how the digest of the upstream record is built, trace depth and node caps, how the page renders the trees, and the lint's checks.

## May change with a new decision

Exclusivity or consumption accounting, several Passport kinds per stream, and an EPCIS `TransformationEvent` for Passports with inputs.

**Amends** [ADR-0007](0007-org-dpp-production.md), [ADR-0014](0014-org-config-as-stream.md) and [ADR-0022](0022-org-entity-refs-and-measures.md) as noted there.

**Amended by** [ADR-0026](0026-calculated-streams.md): the linked Org streams together are a **Stream**, each one is a **Stage**, and the Platform Admin publishes the whole. A set-level lint and that calculation read the same links. [ADR-0030](0030-signed-passports.md): Passports are signed, and the credential carries the digests of its signed inputs.
