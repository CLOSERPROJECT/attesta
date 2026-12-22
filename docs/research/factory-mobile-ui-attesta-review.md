# Factory mobile UI: ten findings, compared with Attesta

> 2026-12-22: this note describes the app before the Formata runtime was removed.

> **Review notes, not product law.** This doc compares the shop-floor HCI evidence in [`factory-mobile-ui-literature.md`](factory-mobile-ui-literature.md) (“the note”; § numbers refer to it) with what the `/app` Org SPA does today. Recommendations are candidates for issues or ADRs, not decisions. Product nouns follow [`GLOSSARY-MAP.md`](../../GLOSSARY-MAP.md) and [`docs/org/GLOSSARY.md`](../org/GLOSSARY.md).

**Evidence base for the Attesta side.**

- An information-architecture read of the code: router, board, Task form, drafts, live feed, scan, styles, and the Feragame fixture.
- 96 screenshots of the seeded Feragame Org stream, taken 2026-12-12:
  - phone 390 × 844 in light and dark themes
  - tablet 820 × 1180 in light theme
  - signed in as the three Config roles
- A DOM audit of target sizes, gaps, font sizes, contrast, and where Submit sits relative to the fold.

Eleven of the 96 screenshots are kept in [`factory-mobile-ui-screens/`](factory-mobile-ui-screens/) and linked where they are cited. Besides the cited ones, the folder holds the phone view scrolled to Submit, a deep board on phone, and the tablet and dark-theme versions of the Codici FIR form.

---

## Introduction: the principles and how they land in Attesta

The note’s core claim is that **data entry on the shop floor is a secondary task**. The physical job comes first:

- unloading a truck
- weighing a pallet
- dismantling panels

The phone gets a few seconds of attention at a time, often with gloves, in noise or glare, and with interruptions. Oulasvirta et al. measured attention in difficult mobile situations falling to bursts of a few seconds (§4). Six principles follow from that:

1. **Fit the step, not the schema.** Each screen holds what the current step needs, and nothing else (ISO 9241-110 §5.1.3, ISO 9241-125 §5.1.2).
2. **Size for the hand you have.** Touch targets should be about 15 mm bare-handed and 20 mm gloved, with 3–5 mm gaps (MIL-STD-1472H). WCAG’s 24 and 44 CSS px are only a web floor (§3).
3. **Make resumption cheap.** Show a plain “you were here” cue. Never change data underneath someone who is mid-entry (Altmann & Trafton; Trafton et al.; §4).
4. **Show meaning, not raw data.** Put each value next to its unit and limit. Use bright colour only for problems, and never colour alone (Hollifield & Perez; ISA-101; §3, §5.2).
5. **Be robust and honest.** Prevent bad input, say what was saved and what failed, and confirm only the commits that carry real consequences (ISO 9241-110; Rockwell ISA-101 summary; §4 *Connectivity, save state, and trust*).
6. **Speak the plant’s language.** That means one language per screen, no jargon, and icons tested with the actual workforce (Villani; Vigoroso; Peres; §4).

**Why this matters for Attesta.** Operators hold Config roles in a plant Organization and complete Tasks on an Org stream instance. In Feragame, the roles map to likely places of work:

- **Administration** registers trucks and FIR codes, probably at the weighbridge office.
- **Logistic** opens lots, weighs pallets and registers containers in the yard.
- **Line** marks dismantling progress.

The logistic and line roles are exactly the gloved, interrupted, standing users the evidence describes. These role-to-place assumptions are not validated; see *Limits*.

**One constraint shapes every recommendation.** Org Go and `/app` are *dumb executors* of Org Config (AGENTS.md invariants). So a recommendation here lands in one of four places:

- **(a)** a generic SPA behaviour or widget
- **(b)** a generic Org Config capability, such as a field unit or a Task confirmation
- **(c)** a CSS token
- **(d)** authoring guidance in [`docs/agents/org-config-authoring.md`](../agents/org-config-authoring.md)

It never lands as a Feragame-named branch in an executor. Each finding below says where it lands.

---

## Information architecture at a glance

```
/login ─▶ /my ─▶ /my/streams/pv-recovery/ ─▶ /app/pv-recovery/i/<instance>
 (Go)     (Go)        (Go, instance cards)          (SPA board)
                                                       └─ Job (step) ─▶ lot row ─▶ Task ─▶ inline form (?task=)
```

- **Depth.** Three page transitions after sign-in, then up to three accordion levels, before the first field. The board opens a Task by itself only when exactly one is actionable for the viewer (`board-timeline-model.svelte.ts`, `applyLoadPolicy`).
- **Entry points.** The `/my` “Your turn” band lists only Formata streams, not Org streams (`server/cmd/server/attention_your_turn.go`). An Operator therefore can’t jump from home to their next Task. The QR scan is the only shortcut, and only Pesa bancale has a QR rule (`lot-pallet-weigh` in the fixture).
- **Task forms.** Each Feragame Task is one scrolling form with no sections. Field counts are 0–9, and Codici FIR (9 fields, 3 of them readonly) is the longest. Submit sits at the end and is not sticky. Many-submit Tasks “stay” and show a Done (N) recap; once-Tasks “advance” to the next Task.
- **Phone vs tablet.** At 820 px the two-column form layout fits a whole Task with Submit in view ([tablet-light-12a](factory-mobile-ui-screens/tablet-light-12a-task-pesa-bancale-logistic-truckA-viewport-top.png)). On a 390 px phone the same Task runs 1.2–2.9 screens.

---

## The ten findings

Verdicts are: **meets**, **partial** or **gap**. Where a recommendation lands is tagged (a) to (d), as defined in the introduction.

### 1. The path to the work is long, and the shortcuts are thin. Verdict: gap

- **Evidence.** Mobile work is measured in seconds (Rockwell *Designing for Mobility*). The note recommends at most two levels of disclosure on a phone (§6 #12, ISA-101 §6.3). Scanning should come before typing (§6 #4).
- **Attesta today.**
  - Reaching a field takes login, then three page transitions, then up to three accordion taps (see the IA sketch).
  - Org streams are missing from “Your turn”.
  - The Scan button lives in a nav bar that is not sticky, so after scrolling an Operator must return to the top to scan.
  - QR resolve covers one Task.
  - The board header shows the internal instance id (`261102-2`) rather than the truck the operator sees ([phone-light-09a](factory-mobile-ui-screens/phone-light-09a-task-codici-fir-admin-truckB-viewport-top.png)).
- **Recommendation.**
  - Put Org Worklist items in “Your turn”, deep-linking to `?task=`. (a)
  - On phone, keep Scan reachable at all times, for example as a bottom action. (a)
  - Encourage QR rules for every Task whose identity is physical, such as a truck plate, lot label or container. (d)
  - Show the instance’s human label first. (a)

### 2. On phones, the form does not fit the step. Verdict: partial

- **Evidence.** Everything a step needs should fit in the viewport, or be split into step-sized subsets (ISO 9241-125 §5.1.2). Pure scrolling lost on overview and SUS for long forms (Harms et al.), although short linear forms scroll fine (Mavletova & Couper). The primary action should not need a scroll (§7).
- **Attesta today.**
  - On phone, Submit is below the fold on every multi-field Task: Codici FIR 2.85 screens, Pesa bancale 2.41, Registrazione contenitori 2.11 (DOM audit).
  - Before the first field, the nav bar, toolbar and three dimmed ancestor headers fill roughly the top 70% of the first screen ([phone-light-12a](factory-mobile-ui-screens/phone-light-12a-task-pesa-bancale-logistic-truckA-viewport-top.png)).
  - After a many-submit Commit, the “New” button is half hidden under the sticky Task header, and the rest of the screen is a list of greyed “Next” rows ([phone-light-15-post-commit](factory-mobile-ui-screens/phone-light-15-post-commit-task-codici-fir.png)).
  - Tablet meets the standard.
- **Recommendation.**
  - While a Task is open on a phone, collapse its ancestors into a one-line breadcrumb. (a)
  - Pin a Submit bar to the bottom of the viewport. (a)
  - For long Tasks, add an optional Config field-group capability, rendered as sections with “k of n” on phones and as today on tablets. (b)
  - Keep short Tasks such as Segna avanzamento and Apri lotto as they are; they already fit ([phone-light-06a](factory-mobile-ui-screens/phone-light-06a-task-markprogress-line-truckA-viewport-top.png)).

### 3. Touch targets are consumer-sized, and many are below that. Verdict: gap

- **Evidence.** Targets should be at least 15 × 15 mm bare-handed and 20 × 20 mm gloved, with 3–5 mm gaps (MIL-STD-1472H). MIL-sized targets eliminated adjacent mis-taps (Ray et al.). Heavy gloves caused about six times as many accidental presses (Doherty). Larger targets also cancel most vibration effects (Avsar et al.; §3).
- **Attesta today.** On a phone, 1 CSS px is about 0.16 mm.

  | Control | Size | Approx. on phone |
  | --- | --- | --- |
  | Default buttons and inputs | 36 px | 5.7 mm |
  | Toolbar buttons | 32 px | |
  | “Show all” checkbox | 16 px | |
  | Derived-field override/restore | 12 px text buttons with zero padding | |
  | Compact recap links | 20 px | |
  | Accordion headers and radio tiles | 44 px | about 7 mm, the largest controls |

  - No board or form target reaches 15 mm (about 94 px).
  - Several screens have gaps of 4 px or less.
- **Recommendation.**
  - Add a “field” density for `/app` below 768 px. (c)
  - Primary actions (Submit, Scan, New, radio tiles, select triggers) should reach about 15 mm: 96 px tall, or full width at 56–64 px as a compromise. (c)
  - Secondary controls should be at least 48 px, with gaps of at least 8 px. (c)
  - Replace text-button overrides with real buttons. (a)
  - Accept fewer controls per screen; finding 2 absorbs the cost.

### 4. Values arrive without units or limits. Verdict: gap

- **Evidence.** Show each value next to its unit and limit, so the operator doesn’t have to remember them (Wickens’ proximity-compatibility principle; Hollifield & Perez “embed normal”). Numeric entry should carry engineering units, flexible decimals and input limits (Rockwell ISA-101 summary; §5.2, §6 #6).
- **Attesta today.**
  - Units appear only where an author typed them into a title. “Peso medio pannello (kg)” sits directly beside a unit-less “Peso” ([phone-light-12a](factory-mobile-ui-screens/phone-light-12a-task-pesa-bancale-logistic-truckA-viewport-top.png)).
  - “Peso lordo camion”, “Peso camion dopo scarico” and readonly “Peso camion (prima): 700” carry no unit ([phone-light-09a](factory-mobile-ui-screens/phone-light-09a-task-codici-fir-admin-truckB-viewport-top.png)).
  - Data-report rows show bare numbers, except the Δ row.
  - The fixture has no `maximum` anywhere, only `exclusiveMinimum: 0`, so a typo like `70000` for `700` passes.
  - No numeric field sets `inputmode`.
- **Recommendation.**
  - Add a generic field `unit` UI option, rendered as an input suffix (the shadcn input-group addon exists) and carried into readonly and data-report values. (b)
  - Show the allowed range as a hint. (a)
  - Make units and a plausible `maximum` an authoring rule for every measured quantity. (d)
  - Set `inputmode="decimal"` on number fields. (a)

### 5. Validation errors are English, short-lived, and far from the field. Verdict: gap

- **Evidence.** Input errors should be easy to recover from: block illegal values, validate inline, and let the user fix one field without redoing the entry. When a format is required, the system should reject the value and alert the operator (ISO 9241-110; Rockwell ISA-101; §6 #10).
- **Attesta today.**
  - Submitting an empty Italian form produces the browser’s own English bubble, “Please fill out this field.”, which disappears on the next touch ([phone-light-09c](factory-mobile-ui-screens/phone-light-09c-task-codici-fir-admin-truckB-empty-submit-error.png)). This is native constraint validation; the form has no `novalidate`.
  - The Ajv path, when it is reached, writes one `path: message; …` string under the form.
  - Server Commit errors (`Commit denied: <body>`, with an English body) render at the top of the board, often off-screen from the form (`org-board.svelte`).
  - Nothing moves focus or scrolls to the first invalid field.
- **Recommendation.**
  - Turn off native validation. (a)
  - Show localized Ajv messages inline beside each field. (a)
  - Scroll to and focus the first invalid field. (a)
  - Render Commit errors inside the Task, next to Submit, with a retry. (a)

### 6. High-consequence Commits have no confirmation, and one has an invisible label. Verdict: gap

- **Evidence.** Use error-avoidance techniques and confirmation steps for important items, but avoid confirmation fatigue on routine logs (Rockwell ISA-101; ISO 9241-110; §4 *Error cost*).
- **Attesta today.**
  - *Verifica dati e DPP* (`lock`) issues the passport behind a required acknowledgement checkbox. `checkbox-only-field.svelte` renders that checkbox with `showTitle={false} useLabel={false}`, so “Confermo i dati del DPP” exists only as an `aria-label` and hover title. A sighted operator sees an unlabelled box.
  - *Chiudi lotto* and *Controllo camion vs lotti* seal state with a bare Submit.
  - None of the three can be undone.
- **Recommendation.**
  - Give checkbox-only fields a visible label. (a)
  - Add a generic Task-level `confirm` capability in Config that shows a summary of what will be sealed before Commit. (b)
  - Use it only on irreversible Tasks, never on many-submit logging. (d)

### 7. The app doesn’t say what happened: no Commit feedback, no connection state. Verdict: gap

- **Evidence.**
  - Interaction feedback should be provided for button and command entries (Rockwell ISA-101).
  - In plant noise, visual feedback must suffice on its own. Audio is unreliable (OSHA/NIOSH), and the Web Vibration API does nothing on iOS Safari (§3).
  - In the field studies, offline storage prevented loss, sync failed silently on hidden preconditions, and capture fell back to paper when connectivity failed (Zaidi; Kagiri; Davis; §4 *Connectivity*).
- **Attesta today.**
  - A successful Commit shows no message. The form silently becomes a recap or the next Task.
  - A successful scan closes the dialog with no confirmation.
  - Toasts are a single 5-second `text-sm` slot used only for QR errors.
  - There is no online or offline indicator and no “saved” state.
  - When the SSE feed is down, nothing shows.
  - A failed Commit or form load has no retry button.
- **Recommendation.**
  - After each Commit, show a persistent confirmation inside the Task, for example “Saved 10:42 · bancale DA-261102-1.2”. (a)
  - Add a small connection and save-state indicator in the sticky header. (a)
  - Use `navigator.vibrate` only as an Android extra. (a)
  - Treat offline queueing as a later, ADR-level decision. ADR-0009 drafts already cover local persistence.

### 8. Resumption cues are weak, and live updates can change a form mid-entry. Verdict: partial

- **Evidence.** A blatant resume cue beat a subtle one, and a subtle cue was no better than none (Trafton et al.). The cue should be set during the work, not looked up afterwards (Almangush et al.). Never change data underneath someone who is mid-entry (§4, §6 #5).
- **Attesta today.**
  - **Good:** dirty drafts persist locally (ADR-0009), and `?task=` reopens the Task.
  - **Weak cue:** the only marker is an 11 px “Bozza / Draft” chip, with no timestamp and no indication of the field.
  - **ADR mismatch:**
    - ADR-0015 says an open form “is never swapped under the operator: it shows a notice”.
    - But the board revalidates with `hold: () => false` (`board-session.svelte.ts:182`). A foreign revision therefore swaps open form bundles in place, readonly and computed values change under the operator, and the “Another operator updated this task” notice is unreachable.
    - The Operator’s own many-submit Commit also remounts every other cached form in scope.
- **Recommendation.**
  - Hold open or dirty forms as ADR-0015 describes. (a) This is a seam fix, not a new feature.
  - When a draft exists, show a banner at the top of the Task, for example “Bozza delle 10:42 · riprendi / scarta”. (a)

### 9. Visual hierarchy: colour, contrast and legibility work against salience. Verdict: partial

- **Evidence.** Use muted normal states and bright colour only for problems, never colour alone (Hollifield & Perez; ISA-101 §5.2.1.3). Aim for at least 1:3 contrast, preferably 1:6, and type sized for arm’s length in glare (EN 894-2; ISO 9241-303; §3).
- **Attesta today.**
  - **Good:**
    - Status chips always carry text.
    - The Δ weight row pairs its colour with an icon.
    - The open Task header is the one strong colour.
  - **Against salience:**
    - Role badges use saturated Config palettes. The Line role is solid orange-red in the nav ([phone-light-06a](factory-mobile-ui-screens/phone-light-06a-task-markprogress-line-truckA-viewport-top.png)), which reads as an alarm.
    - Status chips are 11 px. “Next” and “Done” chip text is `#7a847c`, about 3.9:1 on white (below WCAG’s 4.5:1), and fainter still on dimmed rows.
    - Ancestor headers are dimmed to 35% opacity.
    - Placeholders are light grey on light-grey field fill and are hard to tell from values ([phone-light-09a](factory-mobile-ui-screens/phone-light-09a-task-codici-fir-admin-truckB-viewport-top.png)). The derived “Pannelli” field looks like an empty input.
    - Task titles truncate on phone: “Registrazione …”, “Segna avanzame…”, “Verifica …” ([phone-light-15](factory-mobile-ui-screens/phone-light-15-post-commit-task-codici-fir.png)).
- **Recommendation.**
  - Render roles in muted or outline style, and keep red, orange and amber out of the role palette. (c)(d)
  - Make status text at least 12–14 px with at least 4.5:1 contrast. (c)
  - Wrap Task titles instead of truncating them. (a)
  - Make placeholders clearly lighter than values, or drop them where a label already says the same. (c)

### 10. Language is mixed on one screen, with developer jargon. Verdict: partial

- **Evidence.**
  - Use the users’ native language, avoid unexplained abbreviations, and validate icons with the actual workforce (Villani et al.; Vigoroso et al.).
  - Second-language readers did worse under time pressure (Peres et al.).
  - Italian law ties safety information for migrant workers to a check that they understand the language (D.Lgs. 81/2008 art. 36; §4).
- **Attesta today.**
  - Config copy is shown verbatim in Italian, while the SPA chrome follows browser locale. With an English browser, one screen mixes “Cliente / Numero FIR” with “Show all / Collapse all / Done (1) / Discard / Submit / Active / Next” ([phone-light-09a](factory-mobile-ui-screens/phone-light-09a-task-codici-fir-admin-truckB-viewport-top.png)).
  - Platform errors, native validation and several fallbacks are English only.
  - The scan field asks to “Paste entityId or URL” ([phone-light-08](factory-mobile-ui-screens/phone-light-08-scan-dialog-viewport.png)).
  - The SPA catalog hard-codes the Feragame noun “truck” (`scan_switched_instance`), which also breaks the dumb-executor rule.
- **Recommendation.**
  - Let Org Config declare the plant locale, so the chrome follows the plant rather than the device, with a user override. (b)
  - Localize platform errors. (a)
  - Replace jargon with plant words: “Scansiona o digita il codice”. (a)
  - Move entity nouns out of the SPA catalog and into Config. (a)(b)

---

## What Attesta needs next (candidate issues, in priority order)

1. **Bugs and seam fixes:**
   - Honour ADR-0015’s hold for open or dirty forms (finding 8).
   - Give the checkbox-only ack a visible label (finding 6).
   - Turn off native validation and focus the first error (finding 5).
   - Move the “truck” noun out of the SPA catalog (finding 10).
2. **Phone layout quick wins:**
   - Sticky Submit bar and compact ancestor breadcrumb (finding 2).
   - Field-density tokens for targets, gaps and status text (findings 3 and 9).
   - Persistent Commit confirmation (finding 7).
   - Always-reachable Scan (finding 1).
3. **Generic Config capabilities** (each needs an authoring-doc update):
   - field `unit` and range hints (finding 4)
   - Task `confirm` (finding 6)
   - field groups for long Tasks (finding 2)
   - plant locale (finding 10)
4. **Larger product work:**
   - Org Worklist in “Your turn” (finding 1).
   - Connection and save-state indicator, then an ADR on offline queueing (finding 7).
5. **Field validation.** Test findings 2, 3 and 7 with Feragame operators wearing their real gloves, in the yard, over a shift. The literature has no factory scroll-vs-step study (§8), so Attesta’s own measurements are the evidence: time per Task, mis-taps and abandoned drafts.

## Limits

- **Data.**
  - All screens come from the Feragame demo seed, not production data.
  - Screens not captured: a blocked Task with a `blockedReason` (none existed in the seed), the live camera path, and tablet dark mode.
  - One demo Commit was made to capture the post-Commit state.
- **Audit.**
  - Contrast readings of 1.0 on open Task headers are false positives from the audit walk and are not cited.
  - The mm figures assume about 0.16 mm per CSS px on phones.
- **Role-to-place mapping.** The mapping in the introduction is inferred from Task names, not observed.
- **Evidence transfer.** Most evidence comes from outside factories: military, survey, healthcare and lab studies. The note flags transfer for each source, and its §8 lists the open gaps.
