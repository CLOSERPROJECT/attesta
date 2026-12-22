# What a Submission records

**Status:** accepted

A Submission said who did a Task and when, but not in which role, nor under which Config. A person can hold several roles that may do the same Task, and a Config changes over time, so neither can be worked out later. [#291](https://github.com/CLOSERPROJECT/attesta/issues/291) also asks for what the person sent, before the server prepares it. The shape is decided here once, so that history is not stored in a new form each time one of these is added.

**Decision:** A Submission is written whole by the Commit that makes it and never changes. Every Commit stores one, seeds and demos included.

| Field | What it says | Stored |
| --- | --- | --- |
| Job, Task, Job instance | What was done | yes |
| `userId`, `userName` | Who did it | yes |
| `role` | The one role the person acted in, as the server checked it | yes |
| `configVersion` | The Config version the Commit was checked and applied under | yes |
| `timestamp` | When the server received it | yes |
| `facts` | The values after preparation, which the transform used | yes |
| `entitiesTouched`, `files` | Which entities it created or changed, and which uploads it took | yes |
| `payload` | The values as the person sent them, before preparation | reserved for #291 |
| `clientId` | An id the client makes for one act, so that sending it again stores nothing new | reserved for #291 |
| `occurredAt` | When the work was done, as the client says | reserved for #291 |

**The role**

- **It is one role, never a list.** The roles that match are those the person holds and the Task allows. With one match the server takes it. With several, the Commit must name one, and is refused with the list if it does not. The server does not pick for the person, because the record would then say something nobody said.
- **It is never taken on trust.** The server refuses a named role that does not match. Cerbos gets the role as an attribute of its own and allows the Commit only if the person holds it and the Task allows it.
- **It is asked last.** Someone who cannot do the work at all, because it is done, not ready or closed, is told that instead of being asked to choose.
- **Skipping the gates does not skip the role.** A chain demo passes the same gates as a person. The staged Feragame plant day does not, so it can write history that no gate would let through. Both must still name a person who holds a role the Task allows. Without one the Commit is refused, because there would be nothing true to record.

**The Config version** is enough to find the Config again, because a stored version is never overwritten.

**Closing is not part of a Submission.** It is a stamp on the Org stream instance, as in [ADR-0020](0020-org-open-domain.md). The store copies the stamp to the records the instance owns only to filter them. A closing gets no Submission of its own, because the Commit that causes it already has one.

## What #291 still has to do

- Store `payload` beside `facts`. It is for people and for later reconstruction: expressions never read it. It makes Submissions larger, so measure that.
- Have `/app` send `clientId`, and answer a repeated Commit with what is already stored. The id must be unique in the Org stream and tied to the person who sent it. This also settles the case where the database's confirmation is lost and the person sends the form again.
- Have `/app` send `occurredAt`. It is a claim by the client: no rule, order or numbering may depend on it. There is no third time, because a Commit is received and recorded in the same step.

## Locked

- What each field means, and that `role` is one checked role.
- A Submission without a role or a Config version is never written by a Commit.
- `timestamp` is the server's time, also after `occurredAt` exists.

**May change without a new ADR:** field names, storage types, and how a client asks for the role.

**Considered options:** (1) Record every role the person held — rejected: it does not say in which one they acted. (2) Take the first match when several fit — rejected for people, for the reason above. A demo script that names no role does this, and there the script is the only source. (3) Work the role out later from the Config and the member list — rejected: both change. (4) Store the reserved fields now, empty — rejected: an empty field cannot be told apart from one nobody filled in. (5) Give a closing a Submission of its own — rejected: it is not a Task that someone completed.

**Amends** [ADR-0019](0019-org-domain-record-storage.md), which says how Submissions are stored.
