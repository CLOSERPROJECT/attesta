# UNTP (UN Transparency Protocol) implementation

Attesta serves a UNTP pilot surface for the **Passports** that Org Tasks issue ([ADR-0007](adr/0007-org-dpp-production.md)). UNTP is a protocol, not a platform: each supply chain actor publishes verifiable product data behind identifiers it already controls. The GS1 Digital Link (`/01/{gtin}/10/{lot}/21/{serial}`) doubles as the UNTP Identity Resolver URL (ISO/IEC 18975 structured path, no query parameters).

The implementation follows the protocol concepts and wire formats named below; its compatibility is defined by the code and tests, not by a claimed UNTP release version. Consult the [UNTP architecture specification](https://untp.unece.org/docs/specification/Architecture) before changing interoperable payloads.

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
| **DPP** (Digital Product Passport) | The credential subject is a `Product` identified by the Digital Link URI at item granularity: `batchNumber` = lot, `itemNumber` = serial, `idScheme` = GS1 Digital Link. Name, description, lot and serial come from the `dpp.identity` section of the Org Config, frozen when the Passport is issued. `relatedDocument` carries one link of type `dpp` per upstream input Passport ([ADR-0025](adr/0025-org-passport-chains.md)). `characteristics` carries the Organization, the subject id, the Config version, the Passport's facts (the labelled values frozen at issue, never the raw snapshot) and the GS1 element string `(01)…(10)…(21)…`. |
| **IDR** (Identity Resolver) | The Digital Link path resolves to an RFC 9264 linkset with `dpp` (credential JSON) and `pip` (HTML page) relations. `linkType` filtering follows the GS1 resolver convention; the bare URL returns the default link (HTML). |
| **VCP** (VC profile) | Credentials use the W3C VC 2.0 envelope: `@context` is W3C credentials/v2 plus the UNTP vocabulary, `type` is `DigitalProductPassport` and `VerifiableCredential`, `issuer` is the address of the deployment with the Organization slug as name, and `validFrom` is the time of issue. **Issued unsigned**, see below. |
| **Rendering** ("any maturity") | The HTML Passport page is the human rendering; a "UNTP & machine links" section lists the linkset and credential URLs. |

## UNTP components not implemented

- **VC proofs**: credentials are not signed (no W3C VC `proof` block), so Attesta offers no proof that a Passport was not changed. Signing is the main gap before production.
- **DTE** (Digital Traceability Events): no events are published, and the linkset has no `dte` relation.
- **DIA** (Digital Identity Anchor): issuers are identified by deployment origin URL and Organization slug, not by a DID linked to a register.
- **DCC** (Conformity Credential): no `dcc` linkset relation is emitted.
- **DFR** (Digital Facility Record): there is no facility registry.
- **DAC** (Decentralised Access Control): a Passport is public to anyone with the link. A file is never one of its facts. The files that the Config makes public open for anyone at `{digital link}/file/{sha256}`, and the credential links them as `relatedDocument`. The page lists the others with their SHA-256 and does not open them; the credential leaves them out ([ADR-0027](adr/0027-org-task-form-files.md)).
- **DPP claims, material provenance, dimensions, classification**: not emitted; all are optional in the UNTP schema.

## Absolute URLs

Credentials and linksets must carry absolute URIs. They are derived per request via `page.RequestOrigin` (`r.Host` + scheme from `X-Forwarded-Proto` / TLS / `COOKIE_SECURE`). Behind a proxy, set `X-Forwarded-Proto: https`.

## Code

- `server/internal/untp/`: Digital Link paths, credential and linkset formats.
- `server/internal/org/dpp_credential.go`: maps a Passport record to the credential.
- `server/internal/public/passport.go`: `Passport` finds the Passport and picks the format (`linkType` → linkset, `Accept: application/linkset+json` → linkset, `?format=json` / `Accept: application/json` → credential, else HTML).
- `server/internal/org/passport_file_http.go`: which file of a Passport opens for anyone.
- `server/internal/public/passport_chain.go`: `/chain`, and who may see what a Passport is used in.
- `server/templates/pages/org_dpp.html` + `web/src/styles/pages/dpp.css`: the page.
