# Server-rendered pages share `/app`'s locale policy, fall back to the browser and then English, and own their catalog

**Status:** proposed

**Amends:** [ADR-0013](0013-org-app-locale-tracks.md) (the base locale is now English, and the browser language is a fallback)

The Go-template pages (public site, auth, onboarding, `/my`, admin consoles) need Italian and English like `/app`. A visitor who switches language in one surface must not land in the other in a different language.

**Decision:** Server-rendered pages and `/app` resolve the locale the same way:
1. the `PARAGLIDE_LOCALE` cookie, set by an explicit language choice or, when absent, by the locale resolved from the steps below;
2. the in-memory locale of the current page (`/app` only; not persisted);
3. the browser language (`Accept-Language` on the server, `navigator.languages` in `/app`), most preferred supported tag first, full tag before base language;
4. English.

There are no URL-prefix locales. Like Paraglide in `/app`, server-rendered pages write the cookie with the locale they resolved when no valid cookie is present, so the first resolution sticks; the language switcher overrides it. Pages whose language depends on the request, error pages included, vary their cache by cookie and browser language.

The server owns a separate catalog in `server/messages/{locale}.json`, written in the same inlang message format as `app/messages`. A key defined in both catalogs (today only the `stream_status_*` labels) must have the same text in both.

Messages our own code produces are translated. Error text passed through from libraries and external systems stays in English.

Dates follow the page locale. Server pages render a `<time>` element, which the browser formats in the page locale; the text before or without JavaScript is language-neutral (`2026-03-05 13:30 UTC`).

Codes carried in redirect URLs (toasts, confirmations) resolve only when they are catalog keys. The language switch is a plain `GET /locale` that returns to a same-origin page.

**Locked:**
- the cookie name and lifetime shared with `/app`;
- the resolution order, locale set and English base locale shared with `/app`;
- the server owning its catalog.

**May change without a new ADR:** key names, catalog contents, which of our own messages are translated, date styles, and how templates are bound per locale.

**Consequences:**
- On a shared plant device the browser language is the device's, so an Italian plant gets Italian chrome around its Italian Config copy (ADR-0013 track 2) without anyone choosing.
- A visitor whose browser prefers neither Italian nor English gets English.
- Visitors who already have the cookie keep their choice, and a first visit's detected locale is stored, so a later change of browser or device language does not move them until they switch.
- Search engines see the English page; the public site has no per-language URLs.

**Considered options:**
- **Italian default with no browser detection, kept from ADR-0013.** Rejected: most first-time visitors to the public and auth pages are not Italian plant operators, and the device-language argument cuts the other way on plant devices.
- **English default with no browser detection.** Rejected: Italian visitors and plants would all have to find the switch.
- **Reading `app/messages` from Go.** Rejected: it couples SPA copy churn to server pages, mixes two owners in one file, and only about six status labels overlap.
- **A Go i18n library such as go-i18n.** Rejected: it adds a dependency and a second catalog format next to `/app`'s.
- **Passing the locale through view data.** Rejected: `{{ template "x" .Sub }}` partials lose it.
- **URL-prefix locales.** Rejected for the `/app` mount constraints in ADR-0013; worth revisiting for the public site only if Italian search traffic matters.
