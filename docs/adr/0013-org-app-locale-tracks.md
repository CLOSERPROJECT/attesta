# `/app` locale is three copy tracks; SPA Paraglide, plant Config pass-through, English engine v1

Operator-facing text must not collapse into one catalog: generic chrome, plant-authored copy, and platform engine errors have different owners and change rates.

**Decision:** `/app` copy is three tracks. (1) **SPA shell chrome** (home, nav, scan, shells, status tags, form chrome, …) is Paraglide—hardcoded EN/IT helpers migrate here; plant-specific Config Italian does not. (2) **Plant product copy** (Worklist, task form bundles, QR resolve messages) is Org Config YAML, server-projected pass-through; plants localize by authoring Config, not by duplicating titles into Paraglide. (3) **Platform engine / HTTP fallbacks** stay English in v1; the SPA may frame them but must not translate server bodies client-side. An error that carries a stable code, or that its status alone explains, gets `/app` copy instead; a plain text body stays in English. The locale comes from the cookie, then the browser language, then English; a language control sets the cookie, and there are no URL-prefix locales. Config role slugs on the wire are identifiers, not product copy.

**Considered options:** Single Paraglide catalog including schema titles; URL-prefix locale in v1; localize Go engine messages in the SPA i18n project; dual-locale Config fields as a prerequisite for Italian `/app`. Rejected for dumb-executor coupling, `/app` mount constraints, and keeping platform vs plant copy ownership clear.

**Amended by:** [ADR-0017](0017-server-rendered-locale.md) (English base locale and browser-language fallback, shared with server-rendered pages).
