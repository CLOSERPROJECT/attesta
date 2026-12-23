# Attesta signs each Passport when it is issued

**Status:** accepted

A Passport never changes in Attesta, but nobody outside could check that. Its JSON was built again on each request, so a reader had to trust the server and its database. Someone who has only the address of a Passport must be able to check it with a program that Attesta did not write.

**Decision:** Attesta signs the Passport in the Commit that issues it, stores the signed text on the Passport record, and serves exactly that text. The public key is in a DID document at Attesta's own web address.

- **Only what the Passport says in public is signed.** That is its identity, its facts, what the Config states for UNTP, its files with their SHA-256, its inputs, the Config version and the time of issue. Attesta never adds who did the work, their role, a Submission, an original file name or the raw **Passport snapshot**. It cannot recognise a person's name that somebody typed into a fact, so the operator sees the facts before issuing. A signature cannot be taken back, while a field can always be added to later Passports.
- **Attesta signs, not the Organization.** The key is Attesta's, so the issuer is Attesta. The Organization is named inside.
- **The signed text is never built again.** The page checks it each time and draws the Passport from it, and only if it belongs to the address that was opened. So a changed database row cannot stand under the word "Signed". The JSON for reading has the same content without the proof.
- **Signing belongs to the Commit.** If signing fails, the Commit is refused and nothing is stored.
- **A signed input is checked before a Passport is made from it.** At issue Attesta checks the signature of each signed input, that the signed text is that of the input's address, and that its record says all that the signed text says: identity, name, description, Organization, Stage, kind, subject id, Config version, time of issue to the second, facts, files and whether they are public, inputs, and what the Config states for UNTP. If one of these does not hold, the Commit is refused, names the input and says to ask the administrator. A former key is enough for this check. If the key is missing from the list, Passports that it signed cannot be used as inputs until it is added; after a theft it is never added, so that is for good. Without any key nothing is checked and the new Passport is unsigned.
- **That check covers what it names and no more.** What is not in the signed text cannot be compared. That is above all the raw Passport snapshot of an input, which Configs read as `$inputs`, and also the heading of its facts, the ids of its stored files, and of its own inputs all but name, address and digest. An input without a signature is accepted as unsigned. The demo seed checks no input.
- **The addresses in the text come from the configured public origin,** never from the request. Without a public origin nothing can be signed.
- **The format is a W3C Verifiable Credential as a signed token** (VC-JOSE-COSE, `application/vc+jwt`) with ES256. UNTP asks for this format, and common libraries can check it. The signature covers bytes, so a checker needs neither to reorder JSON nor to load the UNTP context.
- **The issuer is a `did:web`,** and each signature names the key that made it.
- **With no key set, Passports are issued unsigned** and the page says so. They stay unsigned, because a Passport is signed only when it is issued. A key that is set but cannot be used stops the server at start.
- **A key is a test key unless the deployment says that it is live.** The mark is in the name of the key inside the signature, so it cannot be removed later. A Passport signed with a test key proves nothing, and the page says that too.

## What a signature proves

It proves that the holder of Attesta's key signed this text and that nobody has changed it since.

It does not prove that the facts are true, that the Organization signed them, or that the Passport is still good today. The time of issue is the time of Attesta's clock, and nobody outside confirms it.

A forged Passport can name a DID of its own and pass the check of the signature. So a checker must also see that the DID belongs to the address they trust.

## Keys

The private key and the list of former public keys are settings of the deployment. They are not in the database, because someone who can write there must not be able to add a key of their own. The price is that a person has to do the steps below.

| What happens | What a person does | Passports already issued |
| --- | --- | --- |
| The key is changed | Sets the new key, adds the old public key to the former keys in the same step, and destroys the old private key | Can still be checked. If the old public key is forgotten, the page says that the signature could not be checked, until the key is added |
| The private key is lost | The same, with a saved copy of the public key | The same. If no copy of the public key is left, they can no longer be checked |
| The private key is stolen | Sets a new key and does **not** list the old one | None that the old key signed can be checked any more, genuine ones included |
| Attesta moves to another address | Keeps the old address serving its own DID document and leading old Digital Links to the new address. Adds the old public key to the former keys under its old name, also when the key itself stays the same | Can be checked for as long as the old address does this |

- **A former key is trusted for any date.** That is why the old private key must be destroyed, and why a stolen key cannot stay in the list: the thief can write any time of issue, and nothing in the text tells a genuine Passport from a forged one.
- **A genuine Passport that lost its proof to a stolen key does not get a new one.** Signing old Passports again needs a new decision.
- **The old address must serve the old document itself.** Sending the visitor on to the new address does not work, because the document there names another DID and checkers refuse it. Attesta publishes only the document of its current address, so the old one is kept as a file and served by whoever runs the old address.
- **Whoever controls the web address can speak as the issuer.** An old address must not be given up while Passports name it.

## Not in the signed text

- **The version of the access rules** ([#12](https://github.com/CLOSERPROJECT/attesta/issues/12)). Attesta asks Cerbos whether a person may do a Task and gets an answer, but not which version of the rules gave it. A version typed into a setting, or the version of the server, would say more than Attesta knows. The Config version is signed, and the Config holds the roles that each Task allows. #12 stays open until Cerbos can report its version.
- **A way to look up withdrawal.** UNTP also asks for a list of withdrawn credentials. Attesta cannot withdraw a Passport, so there is nothing to list. Withdrawal comes first, with its own decision.

**Considered options:** (1) Sign the whole Passport snapshot — rejected: it holds values that nobody meant to publish, and that could not be undone. (2) Sign when somebody asks for the Passport — rejected: the text would change with the code and with the address of the request. (3) A proof inside the JSON (Data Integrity) — rejected: fewer programs can check it. (4) A plain list of keys, alone or beside the DID document — rejected: UNTP asks for a DID, and two lists could disagree. (5) A key and a DID for each Organization — rejected for now: Attesta would hold those keys too, and it would look as if the Organization had signed. (6) Former keys in the database — rejected for the reason above. (7) Refuse to issue without a key — rejected: work would stop, and an honest "not signed" misleads nobody.

## Locked

- A Passport is signed once, in the Commit that issues it. The stored text is served unchanged.
- Nothing is signed that the Passport does not say in public.
- The issuer is Attesta, found through its web address.
- No key, former keys included, is ever read from the database.
- The page never calls a Passport signed without checking it, and it says when a key is a test key.

## May change without a new ADR

New fields for later Passports, another algorithm for later keys, a second format beside this one, keeping the keys in a key service, and the words on the page.

**Amends** [ADR-0007](0007-org-dpp-production.md) (issuing also signs), [ADR-0025](0025-org-passport-chains.md) (the digests of inputs in the credential, point 3 of [#532](https://github.com/CLOSERPROJECT/attesta/issues/532), whose other points stay open) and [ADR-0028](0028-remove-the-formata-runtime.md) (what stands in for the removed exports).
