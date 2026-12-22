# Streams are calculated from Passport inputs, then named by the Platform Admin

**Status:** accepted

[ADR-0025](0025-org-passport-chains.md) lets one Organization's Config take the Passports another one issues, so the whole flow already exists as a set of links between Configs, but nothing shows it. No Organization can describe the whole: each one knows only its own part.

**Decision:** Attesta calculates each **Stream** from the Passport inputs that Active Configs declare. Each Config is one **Stage** of it. The Platform Admin names, describes, categorizes and publishes the calculated Streams, and the public sees only published ones.

- **The calculation is never stored, the admin's text is.** A Stream record holds the name, description, sub-category and status, and the map the admin last confirmed. The confirmed map is how a record finds its Stream again after Configs change.
- **Grouping, for now:** one Stream per final product and material. Start from each Stage whose Passports no other Stage takes, and walk back through the declared inputs. If that final Stage lists several `stream.materials`, there is one Stream per material, and upstream Stages that list only other materials are left out. A Stage that lists none fits every material.
- **Loops:** Stages that take each other's Passports count as one group, so a loop still has an end.
- **Broken sources:** an input that names a missing Stage, or one that issues no such Passports, is left off the map and shown to the admin. ADR-0025 still allows it when a Config is loaded.
- **An Organization appears on the public home and on a public Stream page only after the admin confirms it.** Publishing asks the admin to confirm that every Organization shown has agreed. A Stage of a new Organization stays hidden until the same confirmation. Listing finished products also makes public Passports easier to find, and the confirmation says so. The Passport of a finished product already names every Organization upstream ([ADR-0025](0025-org-passport-chains.md)), also one whose Stage is still hidden here, and the admin is told.

When Configs change:

| Change | Result |
| --- | --- |
| New Stream | Listed for the admin, hidden from the public until named and published |
| Grows, same Organizations | Keeps its name and stays public, also when a Stage is added after the final product |
| Grows with a new Organization | Keeps its name and stays public; the new Stage is hidden until the admin confirms |
| Splits or merges | Waits for the admin. The public page keeps the last confirmed map |
| Loses a Stage | The Stage leaves the public page and the admin is told |
| Loses its final product and now ends at a Stage that was never confirmed | Could be another product. The public page shows only the confirmed Stages that still exist, and no finished products, until the admin confirms |
| Disappears | Hidden. The admin's text is kept, and the admin is told if it was published |

A Stage whose Config is gone leaves the public page in every case.

**Considered options:** (1) An authored document that lists the Stages of a Stream — rejected: it repeats what the Configs already declare and drifts from them. (2) A Stream name inside each Config — rejected: no Organization owns the whole, and two could disagree. (3) Publishing calculated Streams without a person — rejected: Organizations would appear in public without having agreed. (4) Storing the calculated Streams — rejected: a stored copy goes stale, and Configs also change from outside the server, for example when seeding.

## Known limits

- A product that is both sold as it is and used by a later Stage gets no Stream of its own.
- A Stage that lists materials and is taken only by Stages that list other materials ends in no Stream. A published Stream that ended there is hidden, and the admin is told.
- Streams that differ only by material and share their last Stage show the same finished products, because a Passport does not say which material it is about.

## Locked

- Streams come from declared Passport inputs, not from a separate document.
- The admin's text is stored apart from the calculation.
- No Organization is shown on the public home or on a public Stream page before a Platform Admin confirms it. Passport pages follow [ADR-0025](0025-org-passport-chains.md).

## May change without a new ADR

The grouping rule (it lives in one function), the material names, how a record is matched to its Stream, the page layouts and what a card shows.

**Amends** [ADR-0025](0025-org-passport-chains.md), which left the public label of the whole chain open, and [ADR-0017](0017-platform-admin-org-stream-seam.md): `/admin/streams` lists the calculated Streams, and the catalog of Stages is at `/admin/stages`.
