# Server-rendered pages share `/app`'s locale policy but own their catalog

**Status:** proposed

The Go-template pages (public site, auth, onboarding, `/my`, admin consoles) need Italian and English like `/app`. A visitor who switches language in one surface must not land in the other in a different language.

**Decision:** Server-rendered pages follow the same locale policy as `/app` ([ADR-0013](0013-org-app-locale-tracks.md)). That means the same `PARAGLIDE_LOCALE` cookie, the same locale set, Italian as the base locale, and no Accept-Language or URL-prefix locales. A test keeps this in sync with `app/project.inlang` and `app/vite.config.ts`. The server owns a separate catalog in `server/messages/{locale}.json`, written in the same inlang message format as `app/messages`. Keys are not shared across the two catalogs. Each locale gets its own template set, cloned at startup, so partials that receive only part of the page data still translate without the locale threading through view data. Codes carried in redirect URLs (toasts, confirmations) resolve only when they are catalog keys. The language switch is a plain `GET /locale` that returns to a same-origin page.

**Locked:** cookie name and lifetime, locale set and base locale shared with `/app`, and the server owning its catalog. **May change without a new ADR:** key names, catalog contents, and how templates are bound per locale.

**Considered options:**
- Reading `app/messages` from Go. Rejected: it couples SPA copy churn to server pages, mixes two owners in one file, and makes key collisions likely.
- A Go i18n library such as go-i18n. Rejected: it adds a dependency and a second catalog format next to `/app`'s.
- Passing the locale through view data. Rejected: `{{ template "x" .Sub }}` partials lose it.
- Accept-Language. Rejected for the same shared-device reasons as ADR-0013.
