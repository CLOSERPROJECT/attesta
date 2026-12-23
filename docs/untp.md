# UNTP (UN Transparency Protocol) implementation

Attesta serves a UNTP pilot surface for the **Passports** that Org Tasks issue ([ADR-0007](adr/0007-org-dpp-production.md)). UNTP is a protocol, not a platform: each supply chain actor publishes verifiable product data behind identifiers it already controls. The GS1 Digital Link (`/01/{gtin}/10/{lot}/21/{serial}`) doubles as the UNTP Identity Resolver URL (ISO/IEC 18975 structured path, no query parameters).

The credential and the linkset pass the JSON schemas of **UNTP 0.8.0**. `server/internal/untp/untptest` holds copies of both schemas, and `TestEmbeddedDemoPassportsFollowUNTP` checks the credential of every demo Passport against them without a network. Passing a schema is not conformance with the whole protocol: see what is [not implemented](#untp-components-not-implemented). Consult the [UNTP architecture specification](https://untp.unece.org/docs/specification/Architecture) before changing interoperable payloads.

## Endpoints

All endpoints live under the Digital Link of an issued Passport:

| Request | Response |
| --- | --- |
| `GET /01/{gtin}/10/{lot}/21/{serial}` | HTML Passport page (default link, works for any human scanner) |
| `GET /01/{gtin}/10/{lot}/21/{serial}?format=json` or `Accept: application/json` | UNTP **Digital Product Passport** credential (W3C VC 2.0 envelope, `DigitalProductPassport` type) |
| `GET /01/{gtin}/10/{lot}/21/{serial}?linkType=linkset` (or `all`, or `Accept: application/linkset+json`) | Full **Identity Resolver linkset** (RFC 9264, `application/linkset+json`) |
| `GET /01/{gtin}/10/{lot}/21/{serial}?linkType=dpp\|pip` | Linkset filtered to one relation (GS1 resolver convention, UNTP IDR-07) |
| `GET /01/{gtin}/10/{lot}/21/{serial}/chain` | The Passports it was made from, or used in, as JSON. Attesta's own format, not UNTP: see [Passport trace](architecture.md#passport-trace) |

An unknown `linkType` or an unknown GTIN/lot/serial returns 404.

## UNTP components → Attesta mapping

| UNTP component | Attesta implementation |
| --- | --- |
| **DPP** (Digital Product Passport) | The credential subject is a `Product` identified by the Digital Link URI at item granularity: `batchNumber` = lot, `itemNumber` = serial, `idScheme` = GS1 Digital Link. Name, description, lot and serial come from the `dpp.identity` section of the Org Config, frozen when the Passport is issued. `relatedDocument` carries one link of type `dpp` per upstream input Passport ([ADR-0025](adr/0025-org-passport-chains.md)), and one per public file, with its SHA-256 as `digestMultibase`. `characteristics` carries the Organization, the Stage, the entity kind, the subject id, the Config version, the Passport's facts (the labelled values frozen at issue, never the raw snapshot), all its files (label, type, size, SHA-256, public or not) and the GS1 element string `(01)…(10)…(21)…`. |
| **IDR** (Identity Resolver) | The Digital Link path resolves to an RFC 9264 linkset with `dpp` (credential JSON) and `pip` (HTML page) relations. `linkType` filtering follows the GS1 resolver convention; the bare URL returns the default link (HTML). |
| **VCP** (VC profile) | Credentials use the W3C VC 2.0 envelope: `@context` is W3C credentials/v2 plus the UNTP 0.8.0 context, `type` is `DigitalProductPassport` and `VerifiableCredential`, `issuer` is Attesta under the address of the deployment, and `validFrom` is the time of issue. The issuer has no DID while credentials are unsigned, because nobody could resolve it. **Issued unsigned**, see below. |
| **Rendering** ("any maturity") | The HTML Passport page is the human rendering; a "UNTP & machine links" section lists the linkset and credential URLs. |

## What Attesta does not know

UNTP requires a product category, a facility and a country of production. No Task records them, so a Config can state them under [`dpp.untp`](agents/org-config-authoring.md#what-untp-asks-for-dppuntp). They are frozen when the Passport is issued. A part that is missing is never guessed, and the Organization is never named as the factory:

| Field | Value when nobody stated it |
| --- | --- |
| `productCategory` | One entry with code `not-stated`, name "Not stated", and a scheme `{digital link}#category-scheme-not-stated` |
| `producedAtFacility` | id `{digital link}#facility-not-stated`, name "Not stated" |
| `countryOfProduction` | code `ZZ`, which ISO 3166 gives to no country, name "Not stated" |
| `name` of a product without a name | "Not stated" |

A stated country has a code and no `countryName`: the code says it all.

The address of the UNTP 0.8.0 context, <https://vocabulary.uncefact.org/untp/0.8.0/context/>, answered 403 in December 2026. The schema requires it all the same. A program that must load the context cannot process the credential until UNTP publishes it. The JSON schema check does not load it.

## UNTP components not implemented

- **VC proofs**: credentials are not signed (no W3C VC `proof` block), so Attesta offers no proof that a Passport was not changed. Signing is the main gap before production.
- **DTE** (Digital Traceability Events): no events are published, and the linkset has no `dte` relation.
- **DIA** (Digital Identity Anchor): the issuer is identified by the address of the deployment, not by a DID linked to a register.
- **DCC** (Conformity Credential): no `dcc` linkset relation is emitted.
- **DFR** (Digital Facility Record): there is no facility registry.
- **DAC** (Decentralised Access Control): a Passport is public to anyone with the link. A file is never one of its facts. The files that the Config makes public open for anyone at `{digital link}/file/{sha256}`, and the credential links them as `relatedDocument`. The page and the credential name the others with their SHA-256 and do not open them ([ADR-0027](adr/0027-org-task-form-files.md)).
- **DPP claims, material provenance, dimensions**: not emitted; all are optional in the UNTP schema.

## Absolute URLs

Credentials and linksets must carry absolute URIs. They start with `PUBLIC_BASE_URL`, whatever host a request names (`Site.Origin`). Set it on every deployment. Without it they follow the request (`r.Host` + scheme from `X-Forwarded-Proto` / TLS / `COOKIE_SECURE`); then set `X-Forwarded-Proto: https` behind a proxy.

## Code

- `server/internal/untp/`: Digital Link paths, credential and linkset formats. `untptest/` below it holds the schemas and says where they are from.
- `server/internal/org/dpp_credential.go`: maps a Passport record to the credential. The same record, origin and issuer always give the same bytes.
- `server/internal/org/passport_untp.go`: `dpp.untp`.
- `server/internal/public/passport.go`: `Passport` finds the Passport and picks the format (`linkType` → linkset, `Accept: application/linkset+json` → linkset, `?format=json` / `Accept: application/json` → credential, else HTML).
- `server/internal/org/passport_file_http.go`: which file of a Passport opens for anyone.
- `server/internal/public/passport_chain.go`: `/chain`, and who may see what a Passport is used in.
- `server/templates/pages/org_dpp.html` + `web/src/styles/pages/dpp.css`: the page.
