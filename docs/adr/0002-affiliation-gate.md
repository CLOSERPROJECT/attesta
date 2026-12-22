# Affiliation gate

Anyone can register, and joining or creating an Organization needs someone's approval, so an account can exist for a while without an Organization. All work happens inside one Organization, so such an account must not reach any of it.

**Decision:** A verified user without an **Affiliation** gets the public pages and Onboarding: join an Organization, ask for a new one, or accept an Invitation. They cannot open a Stage of any Organization, and they cannot start or complete work. A user with an Affiliation sees the Stages of their own Organization only, and their Organization roles decide what they may do there. Affiliation and roles live in Identity. An Org Config names roles, but it never says who holds them.

Platform Admin has no Affiliation. It views the Stages of every Organization under `/admin` ([ADR-0017](0017-platform-admin-org-stream-seam.md)) and holds no roles, so it cannot do the work.

**Amended by [ADR-0028](0028-remove-the-formata-runtime.md):** the rule about who may author streams in the app is gone, because the app no longer has a stream editor. An editor for Org Configs would need its own decision about who may use it and about drafts.
