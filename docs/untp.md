# UNTP (UN Transparency Protocol) implementation

Attesta serves a UNTP pilot surface for the **Passports** that Org Tasks issue ([ADR-0007](adr/0007-org-dpp-production.md)). UNTP is a protocol, not a platform: each supply chain actor publishes verifiable product data behind identifiers it already controls. The GS1 Digital Link (`/01/{gtin}/10/{lot}/21/{serial}`) doubles as the UNTP Identity Resolver URL (ISO/IEC 18975 structured path, no query parameters).

The credential and the linkset pass the JSON schemas of **UNTP 0.8.0**. `server/internal/untp/untptest` holds copies of both schemas, and `TestEmbeddedDemoPassportsFollowUNTP` checks the credential of every demo Passport against them without a network. Passing a schema is not conformance with the whole protocol: see what is [not implemented](#untp-components-not-implemented). Consult the [UNTP architecture specification](https://untp.unece.org/docs/specification/Architecture) before changing interoperable payloads.

## Endpoints

All endpoints live under the Digital Link of an issued Passport:

| Request | Response |
| --- | --- |
| `GET /01/{gtin}/10/{lot}/21/{serial}` | HTML Passport page (default link, works for any human scanner) |
| `GET /01/{gtin}/10/{lot}/21/{serial}?format=jwt` or `Accept: application/vc+jwt` | The **signed** UNTP Digital Product Passport credential, exactly as it was stored at issue (`application/vc+jwt`). When the Passport is not signed, `?format=jwt` is 404, and `Accept` gives the next format that it names, or 404 if it names no other |
| `GET /01/{gtin}/10/{lot}/21/{serial}?format=json` or `Accept: application/json` | The same credential for reading, without the proof (W3C VC 2.0 envelope, `DigitalProductPassport` type). For a signed Passport it is the signed content, once the signature has been checked, and 500 when that check fails. For an unsigned one it is built on request |
| `GET /01/{gtin}/10/{lot}/21/{serial}?linkType=linkset` (or `all`, or `Accept: application/linkset+json`) | Full **Identity Resolver linkset** (RFC 9264, `application/linkset+json`) |
| `GET /01/{gtin}/10/{lot}/21/{serial}?linkType=dpp\|pip` | Linkset filtered to one relation (GS1 resolver convention, UNTP IDR-07) |
| `GET /01/{gtin}/10/{lot}/21/{serial}/chain` | The Passports it was made from, or used in, as JSON. For a signed Passport it is 500 when the check of its own signature fails, like the page. Attesta's own format, not UNTP: see [Passport trace](architecture.md#passport-trace) |

An unknown `linkType` or an unknown GTIN/lot/serial returns 404. `?format=jwt` wins over `Accept`. The credential, signed or not, and the linkset may be read by scripts of other sites (`Access-Control-Allow-Origin: *`), because they are the same for everybody. The page and `/chain` may not.

## UNTP components → Attesta mapping

| UNTP component | Attesta implementation |
| --- | --- |
| **DPP** (Digital Product Passport) | The credential subject is a `Product` identified by the Digital Link URI at item granularity: `batchNumber` = lot, `itemNumber` = serial, `idScheme` = GS1 Digital Link. Name, description, lot and serial come from the `dpp.identity` section of the Org Config, frozen when the Passport is issued. `relatedDocument` carries one link of type `dpp` per upstream input Passport ([ADR-0025](adr/0025-org-passport-chains.md)): to the signed text with its SHA-256 as `digestMultibase` if that input is signed, else to its Digital Link without a digest. It also carries one per public file, with its SHA-256 as `digestMultibase`. `characteristics` carries the Organization, the Stage, the entity kind, the subject id, the Config version, the Passport's facts (the labelled values frozen at issue, never the raw snapshot), all its files (label, type, size, SHA-256, public or not) and the GS1 element string `(01)…(10)…(21)…`. |
| **IDR** (Identity Resolver) | The Digital Link path resolves to an RFC 9264 linkset with `dpp` (the signed credential, or the JSON of an unsigned one) and `pip` (HTML page) relations. `linkType` filtering follows the GS1 resolver convention; the bare URL returns the default link (HTML). |
| **VCP** (VC profile) | Credentials use the W3C VC 2.0 envelope: `@context` is W3C credentials/v2 plus the UNTP 0.8.0 context, `type` is `DigitalProductPassport` and `VerifiableCredential`, `issuer` is Attesta, and `validFrom` is the time of issue. With a [signing key](../DOCKER.md#passport-signing-keys) the credential is signed when the Passport is issued, as VC-JOSE-COSE with ES256, and the issuer is a `did:web` whose keys are at `/.well-known/did.json` ([ADR-0030](adr/0030-signed-passports.md)). [How to check a Passport](check-a-passport.md) is for people outside Attesta. Without a key it stays unsigned, and the issuer is the address of the deployment, because nobody could resolve a DID. |
| **Rendering** ("any maturity") | The HTML Passport page is the human rendering. It first says whether the signature holds, and it is drawn from the signed text. If the check fails it shows no content and answers 500. What the signature does not cover (the deeper chain, "Used in") says so. A "UNTP & machine links" section lists the linkset and credential URLs. |

## What Attesta does not know

UNTP requires a product category, a facility and a country of production. No Task records them, so a Config can state them under [`dpp.untp`](agents/org-config-authoring.md#what-untp-asks-for-dppuntp). They are frozen when the Passport is issued. A part that is missing is never guessed, and the Organization is never named as the factory:

| Field | Value when nobody stated it |
| --- | --- |
| `productCategory` | One entry with code `not-stated`, name "Not stated", and a scheme `{digital link}#category-scheme-not-stated` |
| `producedAtFacility` | id `{digital link}#facility-not-stated`, name "Not stated" |
| `countryOfProduction` | code `ZZ`, which ISO 3166 gives to no country, name "Not stated" |
| `name` of a product without a name | "Not stated" |

A stated country has a code and no `countryName`: the code says it all.

The address of the UNTP 0.8.0 context, <https://vocabulary.uncefact.org/untp/0.8.0/context/>, answered 403 in December 2026. The schema requires it all the same. A program that must load the context cannot process the credential until UNTP publishes it. Neither the check of the JSON schema nor that of the signature loads it.

## UNTP components not implemented

- **Withdrawal** (`credentialStatus`): UNTP asks for a list where a reader can see that a credential was withdrawn. Attesta cannot withdraw a Passport, so there is no list, and the credential has no `credentialStatus`. A good signature does not say that the Passport is still good today ([ADR-0030](adr/0030-signed-passports.md)).
- **DTE** (Digital Traceability Events): no events are published, and the linkset has no `dte` relation.
- **DIA** (Digital Identity Anchor): the issuer is identified by the address of the deployment or by its `did:web`. Neither is linked to a register, so a reader must know from elsewhere which address is Attesta's.
- **DCC** (Conformity Credential): no `dcc` linkset relation is emitted.
- **DFR** (Digital Facility Record): there is no facility registry.
- **DAC** (Decentralised Access Control): a Passport is public to anyone with the link. A file is never one of its facts. The files that the Config makes public open for anyone at `{digital link}/file/{sha256}`, and the credential links them as `relatedDocument`. The page and the credential name the others with their SHA-256 and do not open them ([ADR-0027](adr/0027-org-task-form-files.md)).
- **DPP claims, material provenance, dimensions**: not emitted; all are optional in the UNTP schema.

## Absolute URLs

Credentials and linksets must carry absolute URIs. They start with `PUBLIC_BASE_URL`, whatever host a request names (`Site.Origin`). Set it on every deployment. Without it they follow the request (`r.Host` + scheme from `X-Forwarded-Proto` / TLS / `COOKIE_SECURE`); then set `X-Forwarded-Proto: https` behind a proxy. What is signed never takes an address from a request: with a signing key and no `PUBLIC_BASE_URL` the server does not start. A signed Passport keeps the addresses it was signed with, so a [move to another address](../DOCKER.md#move-to-another-address) needs a few steps.

## Code

- `server/internal/untp/`: Digital Link paths, credential and linkset formats. `untptest/` below it holds the schemas and says where they are from.
- `server/internal/org/dpp_credential.go`: maps a Passport record to the credential, and a signed credential back to what the page shows. The same record, origin and issuer always give the same bytes.
- `server/internal/org/passport_signing.go`: signs that credential, as the last step before a Commit stores the Passport. `server/internal/signing/` holds the keys.
- `server/internal/org/passport_untp.go`: `dpp.untp`.
- `server/internal/public/passport.go`: `Passport` finds the Passport and picks the format (`linkType` → linkset, `?format=jwt` / `Accept: application/vc+jwt` → signed credential, `Accept: application/linkset+json` → linkset, `?format=json` / `Accept: application/json` → credential, else HTML).
- `server/internal/public/passport_signed.go`: serves the signed text, and checks it before it gives the JSON or the page.
- `server/internal/org/passport_file_http.go`: which file of a Passport opens for anyone.
- `server/internal/public/passport_chain.go`: `/chain`, and who may see what a Passport is used in.
- `server/templates/pages/org_dpp.html` + `web/src/styles/pages/dpp.css`: the page.
