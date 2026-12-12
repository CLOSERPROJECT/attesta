# Factory / shop-floor mobile UI — literature notes

> **Research notes, not product law.** This file synthesizes HCI/HFE literature and standards for mobile data-capture UIs used by people working in factories (phones/tablets for checklists, measurements, quality/process reporting, shop-floor logging). It is not an ADR, Org Config rule, or Attesta product requirement. Living product vocabulary remains in the glossaries and ADRs. Local PDF copies for quote/page checks may live in `factory-mobile-ui-sources/` on a developer machine (gitignored; not part of the repo).

**Scope:** Design principles, worker and environment conditions, and a deep dive on information density and scrolling vs paging for industrial mobile field capture. Grounded in primary sources: peer-reviewed HCI/HFE, ISO/ANSI/ISA/MIL/OSHA/NIST/FAA guidance, and established industrial HMI handbooks. Consumer mobile, survey, and healthcare studies appear where they are the strongest evidence available; transfer to the shop floor is flagged each time. Blog and vendor “shop-floor UX” posts were used only as discovery leads.

**How to read this note**

- *Evidence key:* *empirical* = human-subjects or field study; *standard/guideline* = normative or consensus guidance; *handbook/industry* = practitioner synthesis with engineering pedigree; *theory* = cognitive-engineering model with design implications; *opinion/unverified* = not treated as evidence.
- *Verification:* §9 says which claims were checked against the source text (with page or clause), which rest on previews or secondary compilations, and which citations are still incomplete. Verified quotes are collected in Appendix A.

---

## 1. Executive summary

**Who and what**

- Capture is a **secondary, interrupted task**. The physical job is primary, so the UI must be short-cycle (scan → act → confirm) and resumable, not an office form (Altmann & Trafton; Kolbeinsson et al.; Endsley).
- **Gloves, standing, one hand, vibration, noise, and glare** are design inputs, not edge cases (MIL-STD-1472H; Doherty; Ray et al.; OSHA/NIOSH; ISO 9241-303; EN 894-2).

**Perception and motor**

- Use **industrial touch sizing**, not consumer HIG: about 15 × 15 mm bare and 20 × 20 mm gloved, with ≥3–5 mm gaps (MIL-STD-1472H via Dodd et al.; Ray et al.). Heavy gloves produced nearly six times as many accidental presses (Doherty).
- **WCAG 2.2 target size is a web floor, not an industrial target.** SC 2.5.8 (AA) asks for 24 × 24 CSS px and SC 2.5.5 (AAA) for 44 × 44 CSS px. On phones, which map roughly 160 CSS px to the inch, that is about 4 mm and 7 mm. Both sit well below the MIL 15 and 20 mm tiers. Treat WCAG as a compliance checker and size real controls from MIL-STD-1472H.
- **Never rely on audio alone** under plant noise or hearing protection. Pair critical alerts with visual and haptic cues (OSHA 1910.95/1910.165; NIOSH).
- **Do not rely on web haptics either.** The Web Vibration API is unsupported on iOS Safari (MDN; Can I use, to be re-checked), and walking greatly cuts vibrotactile detection, worst at a pocketed phone (Karuei et al.). Visual confirmation must be sufficient on its own.
- Engineer for **glare and contrast**: adjustable luminance, matt surfaces, ≥1:3 contrast and preferably 1:6 (ISO 9241-303; EN 894-2 via ISSA).

**Cognition**

- Apply **High Performance HMI / ISA-101 discipline**: muted normal states, bright color only for abnormality, and color never the only cue (Hollifield & Perez; ISA-101 salience clauses).
- **Support recovery after interruption** with a blatant “you were here / next step” cue and a summary of what changed. Subtle cues were no better than no cue at all (Trafton et al.), and assisted recovery took about 10 s instead of 28 s (Sasangohar et al.).
- **Match interruption policy to priority**. In simulated assembly, immediate interruptions cost less than lab studies predicted; use scheduled delivery for low-priority messages and mediated delivery only at known breakpoints (Kolbeinsson et al.).
- Design for **late-shift attention**: fewer competing items, central placement, and confirmation of critical fields (Chellappa et al.; Chandrakumar et al.).
- **Speak the plant’s language**: native language, no unexplained acronyms, icons, and less text (Villani et al.; Abrahão et al.).

**Information density and scrolling**

- **Density should come from the task, not be maximized.** Each viewport should hold everything needed for the current task step. If that does not fit, split the work into step-sized subsets that each fit entirely (ISO 9241-125 §5.1.2; ISO 9241-110 §5.1.3).
- **No study directly compares scrolling with paging for industrial handheld capture.** The nearest evidence points both ways. Scrolling was about twice as fast for a short linear mobile survey (Mavletova & Couper), but pure scrolling lost on overview, memorability, and SUS for long forms (Harms et al.). FAA HFDS prescribes paging for logically grouped data forms.
- **Larger targets reduce density, which means more scrolling.** Under gloves, a touch read as the start of a scroll suppresses the tap (Ray et al.). Budget for fewer controls per screen and compensate with steps or section navigation instead of shrinking targets.
- **Show integrated meaning, not raw data**: a value next to its limit and unit, with progressive exposure of detail (Endsley; Hollifield & Perez; Wickens’ proximity-compatibility principle).
- **ISA101 WG3 (mobile) is still unpublished.** The ISA-TR101.01-2022 Foreword (p. 7) lists it among reports still being created, and no published WG3 report was found as of 2026-12. There is no normative ISA guidance on handheld density or scrolling.

**Data quality**

- **Prefer scanning to typing, and constrained choices to free text.** Free text and ambiguous categories produce “un-useful” maintenance data (Sexton et al.; INL). Build error robustness into the capture path: constrained values, inline validation, local correction, and confirmation of high-consequence submits (ISO 9241-110; Rockwell/ISA-101 data-entry recommendations).
- **Offline and sync-status evidence is qualitative.** Health data-collection field studies show offline storage prevents loss, but a deferred sync becomes a chore, sync can fail silently on hidden preconditions, and capture reverts to paper when connectivity fails without a fallback (Zaidi; Kagiri; Davis). No controlled study of sync-status UX was found.

---

## 2. Context of use

### Who

Shop-floor and field workers whose primary job is physical production, assembly, inspection, maintenance, or quality assurance. They use devices while standing, walking between stations, holding parts, wearing PPE, or with one hand free. Field studies with real plant workers show device choice and UI shape are inseparable from ergonomics and acceptance. Examples: automotive QA with 67 workers (Borisov et al., 2018), nuclear field pilots (INL, 2012), and a furniture-plant literacy case with 15 participants (Abrahão et al., 2026).

### Devices

Phones, rugged tablets, fixed tablet stations, and occasionally AR/HUDs. In Borisov et al.’s car-plant field experiment (six devices, 67 workers), the **smartphone** with a redesigned UI rated best overall. The tablet performed as well as the smartphone, smartphone ergonomics rated better (with a wrist strap recommended), and data glasses failed on health grade, weight, and size. Smaller studies of AR inspection prefer mounted tablets over head-mounted displays, but their citations are incomplete: one likely match is Tobisková et al. (2023; *N* = 6, snippet level only) and the other is unresolved (§9). Consumer phone HIG target sizes are **not** industrial defaults.

### Tasks

Typical capture loops: identity (worker, job, or part via scan), checklist steps, numeric measurements, pass/fail judgments, photos and notes, process status logging, and exception reporting. Success means speed without leaving the station, accuracy under interruption, and data that stays analytically useful (Sexton et al.).

### Environment

Variable lighting and glare, noise at or above hearing-conservation thresholds, vibration, dust and oil, gloves of many thicknesses, intermittent connectivity (§4, “Connectivity, save state, and trust”), and social pressure not to slow the line. ANSI/ISA-101.01-2015 explicitly **excluded handhelds**: “No PDA’s, smart phones, hand held devices or machine interfaces included in this version of the standard” (Bickerton, 2017). ISA101 later chartered WG3 (HMI for mobile devices) and WG4 (machine HMIs). The ISA-TR101.01-2022 Foreword (p. 7) still lists WG3 (“HMI for Mobile Platforms”) among reports being created, and no published WG3 report was found as of 2026-12 (§8).

---

## 3. Perceptual and physical conditions

### Vision and lighting

- **Luminance must track ambient light.** ISO 9241-303 requires recognizable luminance at the design illuminance, adjustability across environments, and no disturbing glare. Office-range examples are not high-bay or outdoor defaults (*standard*).
- **Identification contrast** of at least 1:3, preferably 1:6. Also matt surfaces, positive polarity in lit environments, and reflection control through shielding or orientation (EN 894-2 as summarized by ISSA; *standard*, secondary summary).
- **Bright-light washout.** Indoor panels (about 300–400 nits) wash out under strong ambient light; “sunlight readable” displays start around 700–800 nits (an *Information Display* article of uncertain date and author: search summaries point to a 1997 piece rather than 2016, so treat the figures as dated, and vendor guidance now quotes higher numbers; *opinion/unverified*, §9).
- **Polarity and ambient light.** Positive-polarity (dark text on light) legibility advantages appear mainly in dim light and for small type, and shrink or vanish in bright ambient light (Dobres et al., 2017; Piepenbrock et al., 2014; Buchner & Baumgartner, 2007 found the advantage independent of ambient light in office-range conditions). All tested conditions were dark, office, or “daylight-like”, not direct sun on a phone, and no full-sun polarity study was found (*empirical*, lab, abstract level). Large type reduces the dark-mode penalty. Larger text was also more legible at a glance, and crowded arrays took longer to process (Dobres et al., 2018).
- **Luminance and background.** Good-visibility luminance rises with the display’s peak white, so there is no single figure per illuminance (Kim et al., 2018; young observers, lab, up to 20,000 lx). Observers preferred a grey background to pure white or black, but only up to 1,000 lx (Liu & Luo, 2021; *n* = 20). This agrees with the ISA-101 neutral-background clause below. A web app cannot raise device brightness, so contrast and type size are the levers (*empirical*, abstract level).
- **WCAG baseline.** SC 1.4.3 requires “a contrast ratio of at least 4.5:1” for text (*standard*). It is measured differently from the ISO 9241-303 and EN 894-2 ratios above and says nothing about direct sun.
- **Character size scales with distance and vibration**, for example character height ≈ viewing distance / 155 (ISSA rule of thumb). Standing arm’s-length use plus motion argues for larger type than office apps.
- **Measured phone viewing distance** is about 36–40 cm for consumers’ own phones (Bababekova et al., 2011: 36.2 cm for texts, range 17.5–58.0 cm; Naipal et al., 2025: 37.13 cm, presbyopes about 40 cm). Handheld distance for gloved, standing plant operators has not been measured, so size type for the farthest plausible distance (*empirical*, non-factory, abstract level).
- **PPE optics.** “Goggles, masks and visors have potential to hinder device usability by reducing the visual field… Tinted lenses may impede colour vision or detection of colour changes” (Doherty, p. 2). “Some headwear was found to hinder colour change detection” (p. 1) (*empirical*).
- **Peripheral vision detects motion better than color.** “People do not detect color change well in peripheral vision, but movement, such as flashing, is readily detected” (Hollifield & Perez, PDF p. 10). This is why alarm indicators flash until acknowledged and then hold steady (*handbook*).

### Hearing and noise

- OSHA triggers hearing conservation at **85 dBA TWA** (29 CFR 1910.95). NIOSH warns against over-attenuation that blocks speech and warnings (*standard*).
- Alarms must be perceivable above ambient noise. For hearing-impaired workers, OSHA accepts strobes and tactile alerts (1910.165 discussion in OSHA SHIB). **Implication:** critical confirmations need visual and often haptic channels, not speaker-only beeps.
- **Haptics have limits too.** In Karuei et al. (2011; 16 participants, noise-cancelling headphones, bare-skin tactors), wrists and spine were the most detectable sites, thighs (where a pocketed phone sits) were as poor as feet, and walking greatly decreased detection. They did not test clothing or gloves, so attenuation by coveralls is unknown (*empirical*, lab). General design background is in the MacLean (2008) and Jones & Sarter (2008) reviews (not closely read). Hoggan et al. (2008) is reported, via secondary summary only, to show that tactile feedback aids touchscreen text entry in a seated, bare-hand setting.
- **Web vibration is Android-only in practice.** MDN marks the Vibration API “Limited availability” and says `navigator.vibrate()` does nothing where unsupported. Per a fetch summary of Can I use, Safari on iOS lacks support (some version details looked odd; re-check in a browser). If operators use iPhones or iPads, haptics cannot be a confirmation channel (*standard/guideline*, living documentation).

### Motor control, gloves, posture

- **Glove type dominates.** “Heavy gloves impaired performance on both response times and the tracking task. Light gloves did not impede task performance” (Doherty, p. 1). Arctic mittens, combat gloves, and NBC gloves “led to nearly six times as many accidental button presses” as other PPE (p. 4) (*empirical*, military PPE).
- **Touch target sizing.**
  - MIL-STD-1472H, as compiled by Dodd et al. (2022): targets **15 × 15 mm minimum** (up to 38 × 38), keyboards preferably **16 × 16 mm**, separation **≥3 mm** (≥5 mm for first-contact actuation), and **+5 mm per dimension** for cotton FR anti-flash gloves, so about **20 × 20 mm** gloved (*standard*, via secondary compilation).
  - Ray et al. (2016, *n* = 6): consumer-sized **8.5 × 8.5 mm** targets with 0.4 mm gaps vs MIL **15 × 15** bare and **20 × 20** gloved with 3 mm gaps. MIL sizing gave **zero adjacent-activation errors**, at the cost of lower information density (§5.4) (*empirical*, small *n*).
  - Avsar et al. (2015; helicopter search-and-rescue crews; abstract only) report that larger targets cancel most of the effects of vibration and placement, with 15 mm sufficient for non-safety-critical use. A full-text figure of about 20 mm for safety-critical use was relayed but not verified (*empirical*).
  - Cockburn et al. (2017; motion-platform lab) found performance degrades and workload rises with vibration, drag-based selections highly error-prone, and a short post-selection timeout (about 200 ms in the body text) removing accidental lift-off errors (*empirical*, seated, bare hand, cockpit-scale).
  - **Web baseline.** WCAG 2.2 SC 2.5.8 (AA): “The size of the target for pointer inputs is at least 24 by 24 CSS pixels, except when:” (exceptions include Spacing, Inline, and Essential). SC 2.5.5 (AAA) asks for 44 × 44 CSS px. At the 96 dpi desktop reference these are about 6.4 mm and 11.6 mm, but phones map roughly 160 CSS px to the inch, so on a handset they come to about 4 mm and 7 mm. Either way they sit below the MIL tiers, so WCAG is a compliance floor, not an ergonomics target (*standard*). Apple’s guideline is in points and WCAG’s in CSS px, so do not equate them without conversion.
- **Cold hands.** Colder temperature lowers tapping throughput and accuracy on smartphones (Goncalves et al., 2016; abstract). The paper’s introduction reports that touchscreen gloves are often not adopted because of low conductivity and discomfort, so bare cold-hand use is a realistic outdoor condition alongside gloved use (*empirical*, cold-chamber lab; this is not a glove study).
- **One hand and thumb reach.** Target size and location predict error for one-handed thumb use (Parhi et al., 2006). Keep primary actions in reach and avoid pinch or multi-finger gestures for gloved use (*empirical*, consumer transfer).
- **Vibration** greatly reduces information acquisition (EN 894-2 / ISSA). Discrete stepped controls beat continuous sliders on shaking platforms.
- **Device mass and mounting.** BAuA materials say total device weight matters more as workers change location more often (search-summary level only; §9). An earlier version of this note cited a “≤1 kg” handheld limit to BAuA. No source for that figure was found, so it was removed. Borisov et al. recommend a wrist strap for the smartphone.

### Visual discipline (salience, not decoration)

- ANSI/ISA-101.01-2015 **3.1.32 Salience**: “Distinctiveness, prominence, obviousness, or conspicuousness of a graphic symbol or other part of a display, for the purpose of quickly drawing operator attention.” **5.1.4:** as the process deviates, provide signals “with appropriate salience for the situation.” **5.2.1.3:** the background should be “an unsaturated or neutral color (e.g., light gray)… to ensure the salience of the information displayed” (as presented in Bickerton, 2017).
- Hollifield & Perez: “Color, by itself, is never used as the sole differentiator of an important condition or status” and “Bright colors are primarily used to bring or draw attention to abnormal situations, not normal ones” (PDF p. 10). They also recommend gray backgrounds to minimize glare and no animation except alarm behavior (PDF p. 7).

---

## 4. Cognitive and psychological conditions

### Attention and situation awareness

Endsley defines situation awareness (SA) as “the perception of the elements in the environment within a volume of time and space, the comprehension of their meaning, and the projection of their status in the near future” (*Human Factors* 37, p. 36). Attention and working memory are the bottlenecks; mental models and goal-directed processing compensate (abstract). Design that dumps raw data overloads perception (Level 1) and fails comprehension and projection (Levels 2–3). SA-oriented design principles (Endsley 1995 automation paper, PDF p. 5; restated in Endsley 1999):

1. Present higher-level SA needs (comprehension, projection) directly, not low-level data.
2. Organize displays by goal, co-locating the information each goal needs.
3. Support global SA: an overview across goals at all times, with detail for the current goal.
4. Make critical cues salient to trigger goal switching.
5. Remove extraneous information “while carefully ensuring that such information is not needed for broader SA needs” (1999).
6. Support parallel processing, such as multimodal displays in data-rich settings.

Endsley (1999) notes SA-oriented design was applied to “flexible manufacturing cells.”

ANSI/ISA-101.01-2015 **5.1** (mandatory): “The HMI design shall support the users’ primary tasks of process monitoring and control,” considering that it (a) is an effective tool for safe and efficient control, (b) supports early detection, diagnosis, and response to abnormal situations, (c) helps prioritize response to multiple simultaneous upsets, and (d) makes display failures immediately apparent (Bickerton, 2017).

### Dual task and multiple resources

Wickens (2008) describes a four-dimensional model in which tasks interfere more when they share resources (*theory* + *empirical*):

- **Stages:** perception/cognition vs response.
- **Codes:** spatial vs verbal.
- **Modalities:** auditory vs visual.
- **Visual channels:** focal vision (“object recognition… reading text”) vs ambient vision (orientation, motion).

Logging while assembling or walking is this regime. The physical task loads visual-spatial and manual resources, and a dense, text-heavy UI competes with it on focal vision. Offload secondary cues to less-contested channels, such as haptics, when they do not need to be integrated with the task.

### Interruption and recovery

- **Goal activation** (Altmann & Trafton, 2002, p. 40): “a suspended (pending) goal can only be retrieved with help from priming from some associated cue… the cue… must be available both when the goal is suspended… and when the goal is resumed.” Design: a blatant resume cue that persists across the interruption.
- **Environmental cues** (Trafton et al., 2005, p. 1): with a red-arrow cue, “participants in the blatant condition resumed their task faster… a subtle environmental cue was no better than no cue at all.” A preserved cursor or scroll offset counts as a subtle cue.
- **SA recovery principles** (St. John & Smallman, 2006): (1) automatic rather than unaided change detection; (2) unobtrusive rather than obtrusive notification; (3) overview and prioritization rather than unstructured messages; (4) “Access on demand vs. debilitating clutter from immediate availability” (PDF p. 8).
- **Assisted recovery** (Sasangohar et al., 2014, p. 8): with an interactive event timeline, participants recovered faster “when provided assistance (M = 9.77 s…) than when no assistance was provided (M = 28.04 s…)” in a UAV team-supervision simulation. The transferable principle is a “what changed on this job while I was away” view.
- **Assembly interruptions** (Kolbeinsson et al., 2017): McFarlane’s four coordination methods are immediate, negotiated, mediated, and scheduled. In a simulated assembly line, the costs of interruptions delivered without consideration were smaller than earlier lab work suggested (abstract). The recommendations map method to priority: immediate for high priority, scheduled for low priority, mediated only with verified breakpoints (*empirical*, one simulated line).
- **Fragmented attention in the field** (Oulasvirta et al., 2005, *n* = 28): attention spans of over 16 s in the lab fell to “bursts of just a few seconds” in difficult mobile situations. Each screen should be completable in a few seconds of attention (*empirical*, urban pedestrians, not a plant).
- **Similar interruptions cost more** (Pankok et al., 2017, *n* = 18, simulated assembly): return-to-task time was longer after a similar-task interruption (abstract only). Avoid interrupting a form with a similar-looking form or event.
- **Fine breakpoints miss notifications** (Kolbeinsson, Lindblom, & Thorvald, 2017, simulated assembly; abstract only). This refines “mediated only at known breakpoints”: breakpoints must be coarse, such as between jobs or steps, and pushed events should persist visibly.
- **Encode state before the break** (Almangush et al., 2025, *N* = 32, tablet, aircraft-mechanic scenario; abstract only). Resumption was faster only when participants did not need to consult the aid at the resume point, and consulting it gave resumption comparable to no aid. A “where you were” marker persisted during the work matters more than a lookup tool afterwards (the INTERACT chapter itself was not opened).

### Working memory and data-entry psychology

Sexton, Hodkiewicz, & Brundage (NIST) define un-useful data as “mistake-prone, inconsistent, or incomplete data, recorded in a way that is not sufficiently structured for use in analytics” (p. 2). They trace it to slips, lapses, and mistakes, modified by performance-shaping factors. Controlled vocabularies help but do not remove interpretation errors. Mitigations: reduce ambiguous categories, support diagnosis before coding, and make the right classification easy.

ISO 9241-110:2020 covers this as **use error robustness** plus **suitability for the user’s tasks**. Relevant clauses:

- §5.1.3.2: “avoid imposing steps on the user that are derived from the technology rather than from the needs of the task.”
- §5.1.4.1: “offer defaults, where appropriate,” including context-based defaults.

Rockwell’s summary of ISA-101 data-entry recommendations (PROCES-WP016A):

- “Numeric entry should provide Engineering Units (EU), flexible decimals, and input limits.”
- When a format is required, the system “should enforce the proper format and should reject the value entry and alert the operator.”
- “Interaction feedback should be provided for button and command entries.”
- “Consideration should be given to error avoidance techniques and confirmation steps for important items.”

### Fatigue, stress, shift work

- **Circadian misalignment** (Chellappa et al., 2019, *n* = 9 chronic shift workers): “increases cognitive vulnerability on sustained attention, information processing and visual-motor performance, particularly after more than 10 hours of scheduled wakefulness” (p. 1) (*empirical*, small *n*).
- **Simulated shiftwork** (Chandrakumar et al., 2020, *N* = 19, 7-day lab protocol): “slower reaction times and higher omissions of peripheral (compared to central) stimuli, with lowered alertness; suggesting narrowed visuospatial attention” (p. 1).
- **Petrochemical control-room shift work** (Kazemi et al., 2016): performance declined by the end of day and night shifts (not re-verified, §9).
- **Coal-mine VDT operators** (Wang et al., 2022): sustained attention degraded with prolonged work, with shifts around 45 and 90 minutes (not re-verified, §9).

**UI implication (inferred, not stated by these papers):** late-shift capture should assume slower precision and missed peripheral cues. Keep critical items central, reduce competing items, and confirm critical fields.

### Literacy, language, trust

- **Native language and plant terms** (Villani et al., 2020, p. 3): “dialogs should be in the users’ native language… This also applies to nonverbal elements, such as icons. Multi-letter acronyms and other abbreviations only work when all users understand their meaning.” Also: “analog representations of data help reducing cognitive load, since it relieves the user of doing the math” (*methodology*; the paper defers experimental validation to future work).
- **Low-literacy redesign** (Abrahão et al., 2026; 15 participants at Kit’s Paraná): minimal text dependency, fewer menu layers, larger targets, and “reduced information density” improved perceived clarity after habituation. The authors note limitations: custom Likert questionnaires, no objective metrics, and familiarity effects (*empirical*, perception only).
- **Second-language procedures** (Peres et al., 2019; *n* = 54 engineering students, 27 L2 English readers, Second Life simulation, time pressure): L2 readers performed worse, specifically L2 females, with no difference in fluency or hazard comprehension, and the authors attribute this to time pressure rather than proficiency (*empirical*, students, abstract only).
- **Pictograms.** Tool-plus-object pictograms were reported as better understood in a Japanese-participant comprehension experiment (Yamazaki & Taki, 2010; snippet level, not read in full; the comparison condition was not re-verified). Questionnaires in the earlier 2008 version also covered Portuguese speakers, but the comprehension experiment itself used Japanese participants only, so there is no cross-language result.
- **Standard safety pictograms were misread** by migrant farmworkers in Italy, and comprehension varied by education, farm experience, and nationality (Vigoroso et al., 2020, *n* = 29: no participant interpreted all four pictograms in accordance with the definitions; Bagagiolo et al., 2019, *n* = 37: 68.8% correct for Romanian, 35.4% Indian, 32.4% Pakistani; abstract only). Test icons with the actual workforce and put labels beside them. Hare et al. (2013; 50 migrant construction workers; snippet only) contribute the method: test each icon against a pass threshold (85% there), revise, retest. Arici et al. (2019, scoping review of 34 studies) confirms the workforce premise only.
- **Step-by-step digital instructions** let lower-educated assemblers match higher-educated paper users on completion time (de Vries et al., 2026; *n* = 80 vocational students, projected guidance, abstract; equivalence tested only for time). This is about education, not language, and not a phone UI.
- **Legal precedent.** Italian D.Lgs. 81/2008 art. 36 c. 4 requires that safety information to immigrant workers follow a check of their comprehension of the language used (text read on a secondary site; it governs safety information and training, not application UIs). ISO 24495-1:2023 (plain language) is a pointer for UI copy; it was not read.
- **Trust and adoption.** INL guidance stresses making the right action easy, such as barcode verification of component identity, rather than adding more job aids. Workers abandon fussy tools (reported in deployment narratives; *opinion*).

### Connectivity, save state, and trust

No peer-reviewed study was found that experimentally compares sync-status designs or measures trust in them. The evidence is qualitative field work from health data collection, one software-engineering taxonomy, and two web standards.

- **Deferred sync becomes a chore.** In the Hayat app (Zaidi et al., 2020; 8 focus groups, Pakistan and Afghanistan), “the offline feature prevented data from being lost”, but deferred sync was resented as an additional task needing later attention (*empirical*, qualitative, full text).
- **Trust is the absence of loss.** Perceived reliability, with nothing lost, fed trust and professionalism (Kachimanga et al., 2024; CHWs *n* = 69 in focus groups, Malawi; full text). Inadequate data bundles and poor network remained barriers.
- **Hidden preconditions fail silently.** Offline entry then later sync was valued, but “persistent challenges with data synchronisation” were reported, in one account a failed sync when the phone had borrowed airtime (Kagiri et al., 2026; 22 interviews, Kenya; full text). The Attesta analogue is an expired session or token while drafts sit on the device (inferred).
- **Capture reverts to the old medium.** Some surveyors found “intermittent internet outages” frustrating enough that they “started writing on paper” on a competing online form (Davis et al., 2025; 33 surveyors, 266 participants, full text). After the field test 76% preferred the offline-capable one-question-per-screen form to paper, up from 60%. The preprint reports the internet unavailable about 25% of survey time (fetch-extract).
- **Local-first is feasible.** A fully disconnected platform with Bluetooth transfer was still running more than 4 years later (Kenny et al., 2020; 317 CHWs; abstract only). This is an architecture feasibility claim, not a UX measurement.
- **Status messages are often wrong.** Messages giving users incorrect connectivity information were the most common category in 304 connectivity-issue instances across 50 open-source Android apps (Escobar-Velásquez et al., 2022; abstract only; not human-subjects). It supports testing for status lies as a defect class.
- **Checklist and standard.** An expert-consensus checklist (Mugisha et al., 2019; 35 developer raters; fetch-extract) retains persistence on page change, visible buttons, back navigation without data loss, and a “where am I” cue. WCAG 2.2 SC 2.2.6 (AAA, advisory) asks that “Users are warned of the duration of any user inactivity that could cause data loss”, and exempts cases where data is preserved for more than 20 hours, so local draft persistence is the design answer.

**UI implication (inferred):** show what is stored locally, what is pending sync, and why a sync failed (including expired sessions), without making the operator chase the queue. A failed submit must not push an operator back to paper.

### Error cost

High-consequence mis-entry (wrong batch, skipped critical check, misidentified asset) calls for scan-based identity, constrained values, and confirmation of significant actions (ISO 9241-110; ISA-101 via Rockwell; INL). Routine low-consequence logs should avoid confirmation fatigue.

**Scanning and its fallback.** Scanning cuts identity and transcription errors only to the extent it is used. In bar-code medication administration, non-timing errors fell from 11.5% to 6.8% (Poon et al., 2010; abstract only), yet about 20% of administrations skipped the scan step per a commentary relayed in the search extract. Field study of the same class of systems found 15 workaround types, with overrides for 4.2% of patients charted and causes including “unreadable medication barcodes (crinkled, smudged, torn, missing…)” and malfunctioning scanners (Koppel et al., 2008; 307,698 administrations; abstract and discussion; co-author list unverified, §9). A scan-only gate with no manual fallback invites workarounds. Keep a manual fallback with a reason code. In a lab test of QR scanning (Focardi et al., 2019; 149 students, 596 scans), 25.6% of non-aborted scans decoded a wrong valid code and median successful scan time was about 5 s; dense payloads raised misreads, so keep payloads to a short ID and validate server-side (*empirical*, lab, seated). A Census Bureau test (2024; *n* = 20) found 100% success at 12.4 s time on task including opening the survey, which is weak evidence for gloves or glare. Camera-scanning versus manual-entry error rates in warehouses appear only in vendor material (*opinion/unverified*).

---

## 5. Information density and scrolling

### 5.1 Definitions

| Term | Working definition |
| --- | --- |
| **Information density** | How much task-relevant (and irrelevant) content is packed into a display region: characters or pixels filled, number of entities, or perceptual clutter. Density can be efficient or cluttering depending on structure and task. |
| **Clutter** | Surplus or poorly organized visual entities that impede search, discrimination, or salience (Wickens “numerosity”; Rosenholtz Feature Congestion and Subband Entropy; Moacdieh & Sarter). |
| **Progressive disclosure** | Primary, task-now content first; secondary detail on demand (Hollifield & Perez hierarchy; ISA-101 display levels; ISO 9241-143 expandable and multi-page forms). |
| **Scrolling** | Continuous movement of content through a viewport. The form keeps one identity but loses simultaneous overview of off-screen fields. |
| **Paging / stepped screens** | Discrete screens (one question, step, or section per view) navigated with Next/Back, tabs, or page turns. |
| **Wizard** | A prescribed multi-step flow with limited free navigation. Stronger guidance, higher interaction cost, weaker overview. |
| **Viewport content limit** | What must be visible without scrolling to complete the current sub-task safely (ISO 9241-125 §5.1.2). |

### 5.2 Density in industrial HMI practice

- **Raw data is not information.** Typical schematic HMIs “provide large amounts of raw data and almost no real information. They provide inadequate situation awareness to the operator” (Hollifield & Perez, PDF p. 2). In a power-plant graphic, 90% of screen space depicted 3-D equipment while the information operators used was about 10% (PDF p. 3). “Information is data in context made useful.”
- **Embed normal ranges.** Analog indicators show a value relative to normal, abnormal, and alarm ranges “at a glance,” so “the knowledge of what is normal is embedded into the HMI itself” (Hollifield & Perez). An EPRI power-plant simulation and an ASM Consortium ethylene-plant test found High Performance graphics improved abnormal-situation detection and handling (*handbook* report of tests).
- **Hierarchy.** “A proper hierarchy of display content providing for the progressive exposure of detailed information as needed” (PDF p. 7). Displays built from stacked schematics are “flat… like a computer hard disk with one folder for all the files” (PDF p. 16).
- **ISA-101 display hierarchy** (§6.3, paraphrased by Rockwell PROCES-WP016A): “Because of human cognitive limits, a maximum of four levels of displays is recommended.”
  - Level 1: overview of the whole span of control.
  - Level 2: task-based primary displays.
  - Level 3: system detail and diagnostics.
  - Level 4: diagnostic or procedural pop-ups.
  - Committee slides add, for Level 1: “Assimilate Quickly… Easy Access to More Detail.”
- **Density as a named human-factors limit.** Rockwell’s ISA-101 summary: design “must take into account human cognitive and sensory limitations with respect to time, contrast, color, information density, visual dynamics, and sound recognition to provide information clearly and avoid cognitive overload.” It also recommends “Grouping graphical objects for similar concepts or adjacent steps together (rather than representing the geographic layout of the plant).”
- **What happens when needed information is split.** Rockwell on Texas City (2005): one screen showed material in, another material out, and operators “could not see on a single screen the information that was required: the material balance in the column along with the expected range of values.” On Milford Haven (1994): operators had to act on **275 alarms in 11 minutes**.
- **Mobile time budget.** Rockwell *Designing for Mobility*: “Mobile = seconds; Tablet = minutes; Desktop = minutes to hours.” If a busy display is rendered on a small device, “create special screens for smaller devices to summarize… leave the ‘busy’ screens as a secondary option” (*handbook*).
- **Literacy.** Abrahão et al. contrast a legacy screen that “suffered from dense visual information” (p. 5) with a redesign featuring “Reduced information density, plain-language labels, and domain-aligned iconography” (Table III, p. 6).

### 5.3 Density standards and metrics

**ISO 9241-110:2020** (interaction principles; preview text):

- §5.1.3.1: “The interactive system should provide the user with the controls and task-related information needed for each step of the task.” NOTE: “The user needs related to the task determine the required quality, quantity and type of information to be presented.”
- §5.1.3.3: “avoid offering functionality to the user and presenting information that interferes with completing current tasks.” NOTE: “The presentation of inappropriate information can lead to decreased task performance and unnecessary mental workload.” Example: a street traffic display shows nothing when there is no traffic information, “instead of stating ‘No traffic information available’ which distracts the driver.”

**ISO 9241-125:2017** (visual presentation; text consulted by the research pass, not re-checked):

- §5.1.2: “All of the information required to perform a given task should be displayed in the input/output area. If this is not possible… structured into subsets corresponding to task steps that each can be completely displayed (separately)… Splitting of information should not negatively affect task performance.” This is the closest normative “how much at once” rule for handheld capture.
- §5.1.4: density “should be such that the information is not perceived as being ‘cluttered’ by the user and does not lead to a degradation of task performance.” Lines, buttons, and icons also add perceived density.
- When content overflows, indicate “the relative position and proportion… (e.g. a scroll bar, slider, or ‘page x of y’).” §6.4.37 recommends scrolling by large units when content greatly exceeds the window.

**ISO 9241-143:2012** (forms; sample text):

- §4.2.5: “forms should limit the density of the textual information displayed.” NOTE: the limit of **40% overall density** is inherited from ISO 9241-12:1998. Treat it as a historical heuristic, not a phone KPI.
- §4.2.6: reduce complexity with expandable forms, additional dialogues, or multi-page dialogues, “e.g. tabbed dialogues, scrollable dialogues.” ISO allows both.

**ISO 9241-112** (presentation principles: detectability, freedom from distraction, discriminability, interpretability, conciseness, consistency). Free abstracts give no numeric fill limit.

**Quantitative clutter metrics**

| Metric | Measures | Evidence | Shop-floor transfer |
| --- | --- | --- | --- |
| ISO ~40% character density | Filled form space | *Standard* (9241-143 citing 9241-12) | “Leave whitespace,” not a phone KPI |
| Tullis density bands | Black pixels / available pixels (sparse <3%, dense >10%) | *Historical* GUI work | Directional only on modern UIs |
| Tullis local density | Active pixels within ~5° of visual angle | *Theory/empirical* | One glance covers a small region at standing distance |
| Numerosity (Wickens) | Entity count; search time grows with *N* | *Theory* + lab | Every checklist item, badge, and chip counts |
| Feature Congestion (Rosenholtz et al., 2007) | Local variance in color, orientation, contrast | *Empirical* (*Journal of Vision*) | Predicts search cost; not a fields-per-screen recipe |
| Subband Entropy (Rosenholtz et al., 2007) | Bits to encode visual information | *Empirical* | Closest thing to “bits”; “bits per degree” is not an HFE design quota |

Moacdieh & Sarter (eye-tracking): high vs low clutter raised search time from about 18.5 s to about 41.8 s and errors from about 0.06 to about 1.86 per image (Moacdieh & Sarter, 2012, HFES 56th Annual Meeting; 22 participants; full text checked; Waldo-style stimuli, not forms).

### 5.4 Scrolling vs paging: empirical evidence

**No study directly compares scrolling with paging for gloved, standing, interrupted factory capture.** The near-misses:

| Study | Setting | Finding | Transfer |
| --- | --- | --- | --- |
| Mavletova & Couper (2014), *N* ≈ 2,110 | Mobile web survey, 17 questions; one question per page vs two scrolling pages | Scrolling: **~4.5 vs ~9.1 min**, fewer technical problems (18.9% vs 25.8%), higher satisfaction; breakoff and item nonresponse n.s. | Short, linear, voluntary, personal phones |
| Harms et al. (2015), *N* = 24 | Long smartphone forms: scrolling vs tabs vs menu vs collapsible fieldsets | Time and errors n.s.; scrolling **worst** on memorability, SUS (~66 vs ~79–83), overview, and preference; “avoid Scrolling… for long, form-based UIs” | Long multi-section forms |
| Iftikhar et al. (2021), 20 clinicians | Single page vs 7-tab multipage vs conversational referral form | Single page best: SUS 76 vs 67 vs 57; fewest use errors (21 vs 35 vs 83); fastest | Experts familiar with the paper form |
| Breuninger (2020, TUM dissertation) | Touch HMI for time- and safety-critical tasks | Paging was not uniformly better for lists; inertia causes overshoot; “tabs are the most suitable choice for critical tasks” for horizontal navigation | Industrial-adjacent widgets, not full report forms |
| Ray et al. (2016), *n* = 6 | Military mobile, gloved and bare | MIL sizing lowers density and so increases scrolling; a touch read as scroll initiation inhibits button activation, “the more common cause” of misses | Directly relevant to gloves |
| Fukaya et al. (2011), i-USEr | Reading text on phones, scrolling vs paging | Earlier-note finding: narrative comprehension slightly better with paging; procedural task time and errors no different (not re-verified; reference only) | Reference now confirmed; finding unchecked (§9) |
| Davis et al. (2025; arXiv 2023), 33 surveyors, 266 surveys | Outdoor standing field capture in Metro Manila, one question per screen, offline-capable | 76% preferred mobile form to paper after field test; layout not manipulated, so no scroll comparison | Shows one-per-screen is workable in field capture; descriptive only |
| Mavletova & Couper (2016), abstract only | Mobile web survey, 5 / 15 / 30 items per page | Authors say little evidence exists on the optimal number of items per page; the authors’ 2014 slide figures (not the paper) show 30 per page faster but with more nonresponse and measurement error | Supports a “group related fields per screen” middle option; provisional |
| Kulp et al. (2019), 94 resuscitations (47 paper, 47 digital) | Tablet trauma checklist with a tab per section and progress circles on the tabs | Progress circles were added “without the need for scrolling to those sections”; the paper also lists a scroll-down item as a known design problem; paper vs digital was compared, not tabs vs scrolling | Medical team; supports section tabs plus progress indicators for multi-section capture |

**Guidance and standards**

- **FAA HFDS §8.2.8.7:** “Paging, instead of panning or scrolling, shall be used for a user search of logically grouped information such as data forms.” Inexperienced users “tend to perform better with using a paging method.”
- **FAA handheld guidance (2005):** small screens force more scrolling and lose a document’s landmarks. PDAs are “most useful for accessing short lists of data, menus, and checklists, and for allowing limited mobile data entry.”
- **GOV.UK Service Manual:** “Start with one thing per page… User research will tell you when you can merge pages together,” for example internal services for users “who need to repeat and switch between tasks quickly.”
- **NN/g:** wizards suit novice or infrequent processes and annoy experts; progressive disclosure should rarely exceed two levels (*handbook*).
- **SINTEF mobile guidelines:** minimize scrolling; horizontal scrolling is worse than vertical because same-line context is lost (*guideline*).
- **ISA:** ISA-TR101.02-2019 (usability and performance) exists. The ISA-TR101.01-2022 Foreword still lists WG3 (mobile) as in preparation, and no published WG3 report was found as of 2026-12, so there are no normative ISA clauses on handheld scrolling.
- **Mugisha et al. (2019):** an expert-consensus checklist for mobile data-capture forms (15 novice and 20 expert developer raters, 125 candidate items cut to 30; fetch-extract). It retains persistence on page change, persistent buttons, back without data loss, and a “where am I” cue. Items on pagination and fewer than 10 touchables per view were dropped, so it endorses no paging or scrolling rule (*handbook/industry*).
- **Field-capture reports** such as Davis et al. default to one question per screen without testing it against scrolling.

### 5.5 Theory: why scrolling costs

- **Proximity-compatibility principle** (Wickens): information that must be integrated, such as measurement, limit, and unit, should be close together. Scrolling separates related items in time, raises information-access effort, and forces working-memory holds (Wickens & Carswell, 1995; Vincow & Wickens, 1993; reference only, content not read; *theory*).
- **Scan–clutter trade-off:** packing everything into view reduces scanning but adds clutter; separating items reduces clutter but adds access effort.
- **Scroll motor cost:** scroll time grows with distance and shrinks with target size (Hinckley et al., 2002; Zhao et al., 2014). Flick inertia adds overshoot (Breuninger).
- **Resumption:** a scroll offset is a subtle cue, and subtle cues were no better than none (Trafton et al.). A visible step ID plus a “resume here” marker is a blatant cue. Cane et al. (2012) found a location cue “did aid task resumption substantially” in reading.

### 5.6 Conditions that change the trade-off

| Condition | Effect on density | Scroll vs step | Sources |
| --- | --- | --- | --- |
| Gloves / thick PPE | Larger targets → fewer fields per screen | Accidental scroll suppresses taps; prefer discrete page actions to flicks | Ray; MIL-STD-1472H; Doherty; Breuninger |
| One hand / thumb | Reach limits layout | Primary action must stay reachable without scrolling | Parhi; FAA handheld |
| Interruption / line stoppage | Resume cue must stay visible | Scroll position is a weak cue; step ID + “resume here”, encoded before the break | Altmann & Trafton; Trafton; Cane; Almangush |
| Standing / walking / vibration | Larger type, more whitespace; larger targets cancel most vibration effects | Fine continuous scrolling is harder; use discrete steps or large-unit jumps; avoid drag gestures and debounce taps | EN 894-2; ISO 9241-125; Avsar; Cockburn |
| Fatigue / late shift | Narrowed peripheral attention → central, fewer items | Fewer navigation decisions; nothing critical below the fold | Chandrakumar; Chellappa |
| Literacy / second language | Less text, icons, fewer layers | Plain-language steps beat dense ERP scrolling | Abrahão; Villani; GOV.UK |
| Task familiarity | Experts want overview | Experts: single page or section overview; novices: one decision per screen | Iftikhar; GOV.UK; NN/g; FAA HFDS |
| Form length and linearity | Short linear forms tolerate density if uncluttered | Short: scrolling ≈ paging (scrolling faster). Long or non-linear edits: need overview | Mavletova; Harms |
| Connectivity | — | Many page loads amplify lag on plant Wi-Fi; offline capture and a persisted draft per step (internet down about 25% of survey time in the Davis preprint) | Mavletova (technical problems with paging); Davis; Mugisha |
| Safety-critical selection | Mute everything that is not an alarm | Avoid inertia overshoot; tabs or explicit Next between critical states | Breuninger; Hollifield & Perez |

---

## 6. Design principles (synthesized)

These are research-derived implications, not Attesta requirements.

| # | Principle | What to do | Backing | Evidence |
| --- | --- | --- | --- | --- |
| 1 | Task-suitable, not tech-suitable | Structure the UI around the physical job step (identity → action → measure → confirm), not admin schemas or internal data models | ISO 9241-110 §5.1.3.2; ISA-101 task analysis; Endsley goal-directed task analysis | Standard + theory |
| 2 | One step per viewport | Each screen holds everything the current step needs; split into fully displayable step subsets if it doesn’t fit | ISO 9241-125 §5.1.2; ISO 9241-110 §5.1.3.1 | Standard |
| 3 | Glove- and vibration-tolerant targets | ≥15 mm bare, ≥20 mm gloved; ≥3–5 mm gaps; no precision gestures; no drag or slider controls on moving platforms; debounce taps; accept fewer controls per screen. WCAG 2.5.8 / 2.5.5 (24 / 44 CSS px) are lower web floors, not targets | MIL-STD-1472H; Ray; Doherty; Avsar (15 mm, ~20 mm unverified); Cockburn | Standard + empirical |
| 4 | Scan first, type last | Barcode, NFC, or RFID for people, jobs, and parts; constrained picks; engineering units and limits on numeric fields. Scan-only steps need a manual fallback with a reason code, because unscannable labels drive workarounds. Keep QR payloads to a short ID and validate server-side | INL; Sexton; ISA-101 via Rockwell; Koppel (guard-rail); Poon (benefit); Focardi (payload) | Guideline + analytic + empirical (hospital and lab, non-factory) |
| 5 | Short resumable loops | One primary next action; persist progress per step; blatant “step k of n / resume here”, encoded during the work rather than looked up afterwards | Altmann & Trafton; Trafton; Kolbeinsson; ISO 9241-125; Oulasvirta (short attention bursts); Almangush (abstract only) | Theory + empirical |
| 6 | Integrated values, not raw dumps | Value, limit, and unit co-visible; analog or contextual indicators; “what changed” after absence | Hollifield & Perez; Wickens proximity compatibility; Villani; St. John & Smallman; Sasangohar | Handbook + theory + empirical |
| 7 | Salience reserved for abnormality | Muted normal states; alarm colors only for alarms; redundant coding with color, shape, and text; flash only until acknowledged | Hollifield & Perez; ISA-101 3.1.32, 5.1.4, 5.2.1.3 | Handbook + standard |
| 8 | Glare-aware presentation | Adjustable luminance; matt or anti-reflective surfaces; ≥1:3 (prefer 1:6) contrast; large type for standing distance; consider a user-selectable light/dark theme and do not assume dark mode reduces glare | ISO 9241-303; EN 894-2 / ISSA; Dobres 2017; Piepenbrock 2014 (lab; no full-sun study) | Standard + empirical (lab) |
| 9 | Multimodal alerts | Visual plus haptic for critical events; audio only as an addition. Visual confirmation must suffice alone: the Web Vibration API is unsupported on iOS Safari, so haptics are an Android-only enhancement, and a pocketed phone buzz is unreliable while walking | OSHA; NIOSH; Wickens; Karuei; MDN / Can I use (re-check) | Standard + theory + empirical |
| 10 | Error robustness | Block illegal values; inline validation; edit a field without redoing the entry; confirm high-impact submits only | ISO 9241-110; ISA-101 via Rockwell; Sexton | Standard + analytic |
| 11 | Scroll only where it is cheap | Short familiar sections may scroll if primary actions stay visible or sticky and headers orient; long or multi-section capture needs tabs, a section menu, or collapsibles | Mavletova (2014; 2016, abstract only); Harms; Iftikhar; FAA HFDS; Davis (non-comparative field context); Kulp (tabs plus progress circles) | Empirical (non-factory) + standard |
| 12 | Progressive disclosure, at most two levels on a phone | Overview → task → detail; don’t clone console density onto a handheld | ISA-101 §6.3; Hollifield & Perez; Rockwell mobility; NN/g | Standard + handbook |
| 13 | Show place in the whole | Scrollbar proportion or “step x of y” | ISO 9241-125 | Standard |
| 14 | Language and literacy inclusion | Native language; plant terms; no unexplained acronyms; icons validated with workers against a pass threshold (Hare method); less text | Villani; Abrahão; Vigoroso; Bagagiolo; Peres (L2 females, time pressure; students) | Methodology + empirical |
| 15 | Interruption policy by priority | Immediate for safety-critical messages; scheduled for low priority; mediated only at known, coarse breakpoints, with pushed events persisting visibly; avoid interrupting with a similar-looking task | Kolbeinsson (2017); Kolbeinsson, Lindblom & Thorvald (2017, fine breakpoints); Pankok | Empirical (assembly simulation; abstract only for the latter two) |
| 16 | Match structure to expertise | Denser overview for veterans; one decision per screen for new or second-language workers; consider role or mode-based disclosure | Iftikhar; GOV.UK; Villani | Empirical + guideline |
| 17 | Honest degraded mode | Clear connectivity and save state; never silently drop capture. Show what is stored locally, what is pending sync, and why a sync failed (including expired sessions) | ISO 9241-110 self-descriptiveness; INL; Zaidi; Kachimanga; Kagiri; Davis; Escobar-Velásquez (status-lie defect class); WCAG 2.2.6 | Standard + guideline + empirical (qualitative, health data collection) |
| 18 | Ergonomic device fit | Mount for long tasks; keep handhelds light with straps; test with real PPE over a full shift | Borisov; FAA handheld; BAuA (general weight guidance only; no numeric limit found) | Guideline + empirical |

### Consumer HIG vs industrial targets

Apple’s ~44 × 44 pt (~8.5 mm) guideline is a consumer minimum, and WCAG 2.2’s 24 CSS px (AA) and 44 CSS px (AAA) are web compliance floors. MIL-STD-1472 roughly doubles the linear size for gloved use. Rockwell *Designing for Mobility* cites ~44 × 44 px as an “industry standard,” which is misleading for gloved shop-floor work.

---

## 7. Anti-patterns

**Layout and density**

- **Office ERP forms on a phone:** dozens of fields, multi-column layouts, tiny dropdowns, submit below a long scroll (ISO 9241-110; Harms).
- **Cloning ISA-101 console Level 2/3 density onto handhelds.** ISA-101:2015 excluded handhelds; Rockwell recommends special abbreviated mobile screens.
- **Splitting values that must be compared** across screens or scroll distance (Texas City example; Wickens proximity compatibility).
- **Dense target grids** that trade MIL spacing for “more on screen,” then blame workers for mis-taps (Ray).

**Navigation**

- **Pure scrolling for long multi-section forms** without tabs, a menu, or collapsibles (Harms).
- **Infinite scroll for structured logging.** It destroys landmarks, resume position, and the sense of “done.” No supporting industrial evidence exists.
- **A pure wizard for expert, high-frequency capture** with no overview or edit path (NN/g; Iftikhar).
- **Primary or confirm actions reachable only after scrolling.**
- **Flick or inertia as the only way between safety-critical states** (Breuninger).
- **Horizontal scrolling of form fields** (SINTEF).
- **Gesture-centric UI** such as pinch-zoom to read critical values, or swipe-only navigation, under gloves or oil.
- **Drag or slider controls on a vibrating or moving surface** (Cockburn).

**Signals and interruptions**

- **Color-only status and “Christmas-tree” graphics:** alarm colors reused for decoration or normal states (Hollifield & Perez; ISA-101).
- **Audio-only confirmations** at ≥85 dBA or with hearing protection (OSHA/NIOSH).
- **Random low-value notifications during assembly** with no scheduling or breakpoints (Kolbeinsson).
- **Wiping step context on navigation**, so recovery depends on remembering a scroll offset (Altmann & Trafton; Trafton).
- **Interrupting a form with a similar-looking form or pushed event** (Pankok), or pushing at fine breakpoints where notifications are missed (Kolbeinsson, Lindblom & Thorvald).

**Data and language**

- **Free text as the only route to structured analytics** (Sexton).
- **Foreign-language procedures under time pressure** as the only instruction channel.
- **Another laminated job aid** instead of embedding verification in the capture tool (INL).
- **Scan-only gates with no manual fallback** (Koppel).
- **Dense QR payloads that encode the whole record** (Focardi).
- **Dark-mode default with small type for outdoor use** (Piepenbrock; inference, not a direct finding).

**Connectivity**

- **Silent sync dependence on hidden preconditions** such as an expired session or token (Kagiri).
- **Status text that disagrees with real connectivity** (Escobar-Velásquez).
- **No fallback when submit fails**, so operators revert to paper (Davis).

---

## 8. Gaps and open questions

- **Scroll vs page vs stepped wizard** has no direct experiment for gloved, standing, interrupted factory capture with production KPIs (errors, rework, takt). Survey, healthcare, and military results transfer imperfectly: different PPE, noise, dual-task load, and consequence severity. No post-2015 industrial, logistics, or bedside head-to-head was found in the second pass either (field-capture reports such as Davis et al. use one question per screen without a comparison).
- **Shop-floor phone/tablet capture trials** are thinner than control-room and cockpit literature. Many manufacturing UX claims live in vendor blogs.
- **ISA-101 mobile (WG3) technical report:** the ISA-TR101.01-2022 Foreword (p. 7) lists it as in preparation, and the isa.org ISA101 standards page (2026-12) lists only ANSI/ISA-101.01-2015, ISA-TR101.01-2022, and ISA-TR101.02-2019. The 2019 announcement of its scope was seen only as a snippet. Absence from a store listing is not proof that no draft exists (committee work is closed to non-members), and the naming drifts (“Mobile Platforms” vs “Mobile Devices”). Recheck with ISA (standards@isa.org) before treating the gap as settled.
- **Density numbers are dated or qualitative.** The 40% rule comes from ISO 9241-12:1998, ISO 9241-125 says only “not cluttered,” and “bits per degree” is not an HFE quota.
- **Glove × capacitive touch × oil contaminants:** no peer-reviewed glove × capacitive-touch study was found. Vibration-based sizing evidence exists (Avsar; Cockburn) and cold-hand tapping evidence (Goncalves), but hardware claims are mostly vendor notes. One possibly relevant ACM paper (reported as *n* = 60, glove vs non-glove with vibrotactile feedback) could not be opened and is not verified (§9).
- **Literacy-inclusive industrial UI** evidence is small-*N* and perception-only (Abrahão), and Villani’s adaptive HMI methodology lacks experimental validation.
- **Haptic alerts:** no data on clothing or glove attenuation of handheld or wrist haptics (Karuei et al. tested bare skin only), and the Web Vibration API is absent on iOS Safari.
- **Scroll-position memory × plant interruption frequency** is under-studied compared with aviation and command-and-control resumption research.
- **Small samples** limit effect sizes and external validity: Ray (*n* = 6), Chellappa (*n* = 9), Harms (*N* = 24), Kolbeinsson (one simulated line), Peres (54 students), Almangush (32), Pankok (18), Tobisková (*N* = 6, snippet only).
- **Paywalled full texts** (ISO 9241-110/112/125/143, ISO 24495-1, ISA-101, MIL-STD-1472H) were read only through previews, samples, or secondary compilations, or not at all.
- **Sync-status UX:** no controlled study of sync-status wording, placement, or timing. All offline evidence is qualitative health data collection with long outages, not minutes of plant Wi-Fi loss.
- **Outdoor legibility:** no study of polarity or type size in direct sun on a phone. Polarity studies cover dark, office, and daylight-like light, and luminance studies reach 20,000 lx but use young observers in the lab.
- **Viewing distance:** no measured phone or tablet viewing distance for gloved or standing plant operators. Measurements are of consumers’ own phones (about 36–40 cm).
- **Multilingual and low-literacy data capture:** no peer-reviewed test of icon, plain-language, or multilingual capture UIs for EU manufacturing operators. Evidence is safety-sign comprehension (agriculture, construction) and instruction-format experiments with students.
- **Camera scanning in warehouse or yard conditions** (glare, distance, gloves): speed and error rates are published only in vendor material. The nearest peer-reviewed data are lab QR scanning (Focardi, 149 students) and hospital bar-code workarounds (Koppel).

---

## 9. Verification status

**Checked against the source text with page or clause** (quotes in Appendix A):

- Altmann & Trafton (2002)
- Borisov et al. (2018)
- Chandrakumar et al. (2020)
- Chellappa et al. (2019)
- Doherty (PPE)
- Endsley (1995 *Human Factors*; 1995 automation paper; 1999)
- Hollifield & Perez (2012)
- Kolbeinsson et al. (2017)
- Sasangohar et al. (2014)
- Sexton et al. (NIST)
- St. John & Smallman (2006)
- Trafton et al. (2005)
- Villani et al. (2020)
- Wickens (2008)
- Abrahão et al. (2026)
- ISA101 committee slides (Bickerton, 2017)
- ANSI/ISA-101.01-2015 preview (table of contents)
- ISO 9241-110 preview text
- Rockwell PROCES-WP016A (web text; PDF blocked)
- Second pass, full text: Moacdieh & Sarter (2012; numbers match the note), Kulp et al. (2019), Cockburn et al. (2017), Karuei et al. (2011), Focardi et al. (2019), Zaidi et al. (2020), Kachimanga et al. (2024), Kagiri et al. (2026), Davis et al. (2025), ISA-TR101.01-2022 Foreword (preview PDF, p. 7), WCAG 2.2 SC 2.5.8, 2.5.5 (W3C Understanding pages), 2.2.6, and 1.4.3

**Abstract, introduction, or discussion read** (quotes are from those parts only; the body was not checked): Oulasvirta et al. (2005), Goncalves et al. (2016), Koppel et al. (2008; abstract and discussion via PMC), U.S. Census Bureau (2024), de Vries et al. (2026; abstract via Crossref and publisher page).

**Quoted by the density/scrolling research pass, not re-checked against a local copy:** ISO 9241-125 and 9241-143 sample text, FAA HFDS §8.2.8.7 and the FAA handheld report, Mavletova & Couper (2014), Harms et al., Iftikhar et al., Breuninger, Ray et al., Rosenholtz et al., Cane et al., GOV.UK, NN/g, SINTEF, and Rockwell *Designing for Mobility*.

**Fetch-extract, not re-checked against a local copy:** Mugisha et al. (2019), the Davis et al. arXiv preprint (one question per screen; internet down about 25% of the time), and the MDN and Can I use Vibration API statements (some version numbers looked odd; re-check in a browser).

**Abstract or metadata only:** Avsar et al. (2015; 403 on the full text), Mavletova & Couper (2016), Jones & Sarter (2008), Hoggan et al. (2008), Poon et al. (2010), MacLean (2008; front matter only), Kenny et al. (2020), Escobar-Velásquez et al. (2022), Pankok et al. (2017), Kolbeinsson, Lindblom, & Thorvald (2017), Almangush et al. (2025; the INTERACT chapter was not opened), Peres et al. (2019), Vigoroso et al. (2020), Bagagiolo et al. (2019), Dobres et al. (2017, 2018), Piepenbrock et al. (2014), Buchner & Baumgartner (2007), Kim et al. (2018), Liu & Luo (2021), Bababekova et al. (2011), Naipal et al. (2025).

**Snippet or secondary only:** Yamazaki & Taki (2010), Hare et al. (2013), Tobisková et al. (2023), Arici et al. (2019; reference and abstract-level claim only), D.Lgs. 81/2008 art. 36 (secondary website), ISO 24495-1 (ISO.org 403; clauses not read), the 2019 ISA announcement of WG3 scope (automation.com 403), MIL-STD-1472H (via Dodd et al.), EN 894-2 (via ISSA), ISO 9241-303, OSHA/NIOSH pages, BAuA pages (search summary; the page text returned 403), INL (2012), Kazemi et al. (2016) and Wang et al. (2022). The last two downloads failed (403 or HTML). References only, content not read: Fukaya et al. (2011), Vincow & Wickens (1993), Wickens & Carswell (1995, 2012), Zhao et al. (2014).

**Citations closed in the second pass** (reference confirmed; findings not re-verified unless listed above):

- Manufacturing pictogram study is Yamazaki & Taki (2010), with an earlier 2008 conference version
- Native-language procedure study is Peres et al. (2019)
- IUSER 2011 reading study is Fukaya et al. (2011)
- Digital trauma checklist: Kulp et al. (2019) was read in full; Sarcevic et al. (2016) is the other candidate, and which one the earlier note meant is unknown
- Vincow & Wickens (1993)
- Wickens & Carswell proximity-compatibility chapters (1995, 2012)
- Zhao et al. scrolling model (2014)
- Moacdieh & Sarter (2012, HFES 56th Annual Meeting; a 2015 *Human Factors* review is a possible alternative reference)

**Incomplete citations (find the full reference before relying on them):**

- AR inspection studies: *Procedia CIRP* 2023 is probably Tobisková et al. (2023; snippet only, not confirmed to be the intended item); Gupta et al. has no match
- ISCIE 2024 tablet procedure study (no match; the closest 2024 items are on paper vs digitised process-plant procedures, unconfirmed)
- *Information Display* outdoor-display article: search summaries point to a 1997 article (“Challenges for Outdoor Digital Displays”), so the “2016” date is probably wrong; author unverified, and the archive’s TLS certificate was expired and not bypassed
- BAuA dossier: no document stating a handheld weight limit was found; a possible source is a 2020 Uni Halle *Leitfaden* behind a bot wall, not read
- MacLean (2008) volume and pages; Karuei et al. (2011) DOI and pages; Goncalves et al. (2016) volume and issue
- Davis et al. (2025) journal label: the URL is xmed.jmir.org but Crossref lists no journal
- WCAG 2.2 date: the Understanding pages were read; the W3C TR page fetch was truncated before SC 2.5.8
- ACM paper “Evaluating Vibrotactile Feedback: Usability and User Experience in Glove vs. Non-Glove Conditions” (existence unverified; the page returned 403). Open it manually before citing
- Reif et al. (2010) warehouse AR picking error rates (record only)
- Öquist & Lundin (2007) paging/scrolling eye-movement lead (snippet only; not entered in the bibliography)
- Koppel et al. (2008) co-author list (Wetterneck, Telles, Karsh) comes from recollection and the search record, not an opened page. Confirm against the JAMIA page before publishing

**Corrections made while merging:**

- The shift-work spatial-attention paper is Chandrakumar et al. (2020), not “Clay et al.”
- The literacy case is Abrahão et al. (2026), FedCSIS / ACSIS Vol. 48, DOI 10.15439/2026F3200, not 2025.
- The PAS whitepaper (Hollifield & Perez, 2012) is cited separately from the 2008 handbook.
- Rockwell PROCES-WP016A (HMI for DCS) is cited separately from FTALK-WP012 (*Designing for Mobility*).
- Villani et al. is labeled methodology, not empirical.
- The *Information Display* outdoor-display article is probably from 1997, not 2016, and its author is unverified.
- The “≤1 kg” BAuA handheld limit was removed from §3: no source was found.
- The second-language procedure effect is limited to L2 females under time pressure and attributed to time pressure rather than proficiency (Peres et al., 2019; students).
- The pictogram study used Japanese participants for its comprehension experiment, so “understood better across language groups” was removed.
- The “IUSER 2011” item is Fukaya et al. (2011), and Moacdieh & Sarter is 2012 (HFES 56th Annual Meeting).
- The ISA-101 WG3 wording now cites the ISA-TR101.01-2022 Foreword (p. 7) as the dated evidence.

---

## 10. Bibliography

### Standards and official guidance

American National Standards Institute / International Society of Automation. (2015). *ANSI/ISA-101.01-2015: Human machine interfaces for process automation systems*. ISA. Preview: https://webstore.ansi.org/preview-pages/ISA/preview_ANSI+ISA+101.01-2015.pdf

International Society of Automation. (2019/2022). *ISA-TR101.02-2019: HMI usability and performance*; *ISA-TR101.01-2022: HMI philosophy* (Foreword, p. 7, lists WG3 as in preparation; preview: https://www.isa.org/documents/d/isa-public/tr101-01-preview). https://www.isa.org/standards-and-publications/isa-standards/isa-101-standards

European Committee for Standardization. (2008). *EN 894-2:1997+A1:2008: Safety of machinery — Ergonomics requirements for the design of displays and control actuators — Part 2: Displays*. CEN.

Federal Aviation Administration. (n.d.). *Human Factors Design Standard (HFDS)*, Chapter 8 — Computer-human interface. https://hf.tc.faa.gov/hfds/

Federal Aviation Administration / WJH Technical Center. (2005). *Human factors guidance for the use of handheld portable and wearable computing devices*. https://hf.tc.faa.gov/publications/2005-human-factors-guidance-for-the-use-of-handheld/full_text.pdf

GOV.UK. (n.d.). *Structuring forms* (Service Manual). https://www.gov.uk/service-manual/design/form-structure; *Question pages* (Design System). https://design-system.service.gov.uk/patterns/question-pages/

International Organization for Standardization. (1998). *ISO 9241-12:1998: Presentation of information* (historical; superseded).

International Organization for Standardization. (2011). *ISO 9241-303:2011: Requirements for electronic visual displays*.

International Organization for Standardization. (2012). *ISO 9241-143:2012: Forms*. https://www.iso.org/standard/53590.html

International Organization for Standardization. (2017). *ISO 9241-125:2017: Guidance on visual presentation of information*.

International Organization for Standardization. (2017). *ISO 9241-112:2017: Principles for the presentation of information*.

International Organization for Standardization. (2020). *ISO 9241-110:2020: Interaction principles* (confirmed 2025). https://www.iso.org/standard/75258.html

International Organization for Standardization. (2023). *ISO 24495-1:2023: Plain language, Part 1: Governing principles and guidelines*. (Not read; ISO.org returned 403.)

MDN Web Docs. (n.d.). *Vibration API*. https://developer.mozilla.org/en-US/docs/Web/API/Vibration_API; Can I use. (n.d.). *Vibration API*. https://caniuse.com/vibration

National Institute for Occupational Safety and Health. (n.d.). *Provide hearing protection*. https://www.cdc.gov/niosh/noise/prevent/ppe.html

Occupational Safety and Health Administration. (n.d.). *29 CFR 1910.95 — Occupational noise exposure*. https://www.osha.gov/laws-regs/regulations/standardnumber/1910/1910.95

Occupational Safety and Health Administration. (2005). *Hearing conservation for the hearing-impaired worker* (SHIB; 1910.165 alerting). https://www.osha.gov/

Repubblica Italiana. (2008). *Decreto Legislativo 9 aprile 2008, n. 81*, art. 36, comma 4 (Informazione ai lavoratori). (Read via a secondary site; check Normattiva.)

U.S. Census Bureau. (2024). *Usability of Quick Response (QR) code as a method to access a survey using a smartphone* (Survey Methodology #2024-05). https://www2.census.gov/library/working-papers/2024/adrm/cbsm/rsm2024-05.pdf

U.S. Department of Defense. (2020). *MIL-STD-1472H: Human engineering* (touch parameters via Dodd et al., 2022).

World Wide Web Consortium. (2024). *Web Content Accessibility Guidelines (WCAG) 2.2* (W3C Recommendation, 12 December 2024), SC 1.4.3, 2.2.6, 2.5.5 Target Size (Enhanced), and 2.5.8 Target Size (Minimum). https://www.w3.org/TR/WCAG22/ (Understanding pages: https://www.w3.org/WAI/WCAG22/Understanding/target-size-minimum.html; https://www.w3.org/WAI/WCAG22/Understanding/target-size-enhanced.html)

### Handbooks, agency reports, industry

Bickerton, D. (2017). *ISA101: What it is and why it is needed — overview and current activities* [Slides]. ISA New Orleans Section. https://neworleansisa.org/wp-content/uploads/2017/08/isa-new-orleans-sept-2017-meeting-isa101-presentation.pdf

Bundesanstalt für Arbeitsschutz und Arbeitsmedizin (BAuA). (n.d.). Mobile digital work tools / interface design materials (general guidance on device weight; no numeric limit found). https://www.baua.de/

Dodd, S., Lubold, N., Bui, B., & Finseth, T. (2022). *Touch user interfaces in air traffic control: Final guidelines report with recommended updates for the FAA HFDS*. https://rosap.ntl.bts.gov/view/dot/61043/dot_61043_DS1.pdf

Hollifield, B., Oliver, D., Nimmo, I., & Habibi, E. (2008). *The high performance HMI handbook*. PAS / 360 Digital Books.

Hollifield, B., & Perez, H. (2012). *High performance graphics to maximize operator effectiveness* (v2.0). PAS. https://www.isa.org/getmedia/06130a38-f7af-4b35-8c9c-2c34f25c1977/The-High-Performance-HMI-Overview-v2-01.pdf

Idaho National Laboratory. (2012). *Guidance for deployment of mobile technologies for nuclear power plant field workers* (INL/EXT-12-27094). https://lwrs.inl.gov/

ISSA Section Machine and System Safety. (n.d.). *Visual displays*. https://www.safe-machines-at-work.org/human-factors/work-equipment-design-issues/visual-displays

MacLean, K. E. (2008). Haptic interaction design for everyday interfaces. In *Reviews of Human Factors and Ergonomics* (Ch. 5). https://www.cs.ubc.ca/labs/spin/sites/default/files/local_pdfs/HapticInteractionDesignforEverydayInterfaces.pdf

Mugisha, A., Nankabirwa, V., Tylleskär, T., & Babic, A. (2019). A usability design checklist for mobile electronic data capturing forms: The validation process. *BMC Medical Informatics and Decision Making, 19*, 4. https://doi.org/10.1186/s12911-018-0718-3

National Institute of Standards and Technology. (2014). *Human engineering design criteria standards Part 1* (NIST IR 7889). https://nvlpubs.nist.gov/nistpubs/ir/2014/NIST.IR.7889.pdf

Nielsen Norman Group. (n.d.). *Progressive disclosure*; *Wizards*; *Scrolling and attention*. https://www.nngroup.com/

Rockwell Automation. (2016). *Human machine interfaces for distributed control systems* (PROCES-WP016A-EN-E). https://literature.rockwellautomation.com/idc/groups/literature/documents/wp/proces-wp016_-en-p.pdf

Rockwell Automation. (n.d.). *Designing for mobility* (FTALK-WP012). https://literature.rockwellautomation.com/idc/groups/literature/documents/wp/ftalk-wp012_-en-p.pdf

SINTEF. (n.d.). *Design guidelines for mobile applications*. https://www.sintef.no/

### Peer-reviewed and primary research

Abrahão, F. D., Durães, L., & Silva, A. P. F. (2026). Designing industrial interfaces for digitally and functionally illiterate users: A case study in a manufacturing environment. *Position Papers of FedCSIS 2026*, ACSIS Vol. 48, pp. 1–8. https://doi.org/10.15439/2026F3200

Almangush, R. M., Raza, M., Sampangi, R. V., & Reilly, D. (2025). Rewind and recover: A comparative study of resumption aids for 3D model tasks. In *Human-Computer Interaction, INTERACT 2025* (LNCS, pp. 595–616). Springer. https://doi.org/10.1007/978-3-032-04999-5_34

Altmann, E. M., & Trafton, J. G. (2002). Memory for goals: An activation-based model. *Cognitive Science, 26*(1), 39–83. https://gregtrafton.com/papers/s15516709cog2601_2.pdf

Arici, C., Ronda-Pérez, E., Tamhid, T., Absekava, K., & Porru, S. (2019). Occupational health and safety of immigrant workers in Italy and Spain: A scoping review. *International Journal of Environmental Research and Public Health, 16*(22), 4416. https://doi.org/10.3390/ijerph16224416

Avsar, H., Fischer, J., & Rodden, T. (2015). Target size guidelines for interactive displays on the flight deck. In *Proc. IEEE/AIAA 34th Digital Avionics Systems Conference (DASC)*. https://doi.org/10.1109/DASC.2015.7311400

Bababekova, Y., Rosenfield, M., Hue, J. E., & Huang, R. R. (2011). Font size and viewing distance of handheld smart phones. *Optometry and Vision Science, 88*(7), 795–797. https://doi.org/10.1097/OPX.0b013e3182198792

Bagagiolo, G., Vigoroso, L., Caffaro, F., Cremasco, M. M., & Cavallo, E. (2019). Conveying safety messages on agricultural machinery: The comprehension of safety pictorials in a group of migrant farmworkers in Italy. *International Journal of Environmental Research and Public Health, 16*(21), 4180. https://doi.org/10.3390/ijerph16214180

Borisov, N., Weyers, B., & Kluge, A. (2018). Designing a human machine interface for quality assurance in car manufacturing: An attempt to address the “functionality versus user experience contradiction” in professional production environments. *Advances in Human-Computer Interaction, 2018*, 9502692. https://doi.org/10.1155/2018/9502692

Breuninger, J. (2020). *Suitability of touch gestures and virtual physics in touch screen user interfaces for critical tasks* [Doctoral dissertation, Technische Universität München]. https://mediatum.ub.tum.de/doc/1449625/1449625.pdf

Buchner, A., & Baumgartner, N. (2007). Text–background polarity affects performance irrespective of ambient illumination and colour contrast. *Ergonomics, 50*(7), 1036–1063. https://doi.org/10.1080/00140130701306413

Cane, J. E., Cauchard, F., & Weger, U. W. (2012). The time-course of recovery from interruption during reading. *Quarterly Journal of Experimental Psychology*. https://doi.org/10.1080/17470218.2012.656666

Chandrakumar, D., Dorrian, J., Banks, S., Keage, H. A. D., Coussens, S., Gupta, C., Centofanti, S. A., Stepien, J. M., & Loetscher, T. (2020). The relationship between alertness and spatial attention under simulated shiftwork. *Scientific Reports*. https://doi.org/10.1038/s41598-020-71800-6

Chellappa, S. L., Morris, C. J., & Scheer, F. A. J. L. (2019). Effects of circadian misalignment on cognition in chronic shift workers. *Scientific Reports*. https://pmc.ncbi.nlm.nih.gov/articles/PMC6346005/

Cockburn, A., Gutwin, C., Palanque, P., Deleris, Y., Trask, C., Coveney, A., Yung, M., & MacLean, K. (2017). Turbulent touch: Touchscreen input for cockpit displays. In *CHI ’17*. https://doi.org/10.1145/3025453.3025584

Davis, A., Chen, A., Chen, M., & Davis, J. (2025). Use of mobile forms in low-resource areas for population health surveys: Interview and field test study. *JMIR* (e53715; venue label to confirm). https://doi.org/10.2196/53715 (preprint: *Viability of mobile forms for population health surveys in low resource areas*, arXiv:2310.07888, 2023; published version: https://xmed.jmir.org/2025/1/e53715)

de Vries, A. W., van Oosterhout, J., de Vries, A., de Geit, E., & Koen, J. (2026). Make complex assembly work more accessible through projection-based work instructions. *Journal of Manufacturing Technology Management, 37*(9), 125–146. https://doi.org/10.1108/JMTM-10-2025-1056

Dobres, J., Chahine, N., & Reimer, B. (2017). Effects of ambient illumination, contrast polarity, and letter size on text legibility under glance-like reading. *Applied Ergonomics, 60*, 68–73. https://doi.org/10.1016/j.apergo.2016.11.001

Dobres, J., Wolfe, B., Chahine, N., & Reimer, B. (2018). The effects of visual crowding, text size, and positional uncertainty on text legibility at a glance. *Applied Ergonomics, 70*, 240–246. https://doi.org/10.1016/j.apergo.2018.03.007

Doherty, V. (n.d.). Usability of interaction devices whilst wearing personal protective equipment. *Contemporary Ergonomics* (CIEHF). https://publications.ergonomics.org.uk/uploads/Usability-of-interaction-devices-whilst-wearing-personal-protective-equipment.pdf

Endsley, M. R. (1995). Toward a theory of situation awareness in dynamic systems. *Human Factors, 37*(1), 32–64. https://doi.org/10.1518/001872095779049543

Endsley, M. R. (1995). Towards a new paradigm for automation: Designing for situation awareness. Reprint: https://maritimesafetyinnovationlab.org/wp-content/uploads/2020/09/Towards-a-New-Paradigm-for-Automation-Designing-for-Situation-Awareness-Endsley-1995.pdf

Endsley, M. R. (1999). Situation awareness and human error: Designing to support human performance. Reprint via TU Delft mirror.

Escobar-Velásquez, C., Mazuera-Rozo, A., Bedoya, C., Osorio-Riaño, M., Linares-Vásquez, M., & Bavota, G. (2022). Studying eventual connectivity issues in Android apps. *Empirical Software Engineering, 27*(1). https://doi.org/10.1007/s10664-021-10020-6

Focardi, R., Luccio, F. L., & Wahsheh, H. A. M. (2019). Usable security for QR code. *Journal of Information Security and Applications, 48*, 102369. https://doi.org/10.1016/j.jisa.2019.102369

Fukaya, T., Ono, S., Minakuchi, M., Nakashima, S., Hayashi, M., & Ando, H. (2011). Reading text on a smart phone: Scrolling vs. paging: Toward designing effective electronic manuals. In *2011 International Conference on User Science and Engineering (i-USEr)* (pp. 59–63). IEEE. https://doi.org/10.1109/iuser.2011.6150537

Goncalves, J., Sarsenbayeva, Z., van Berkel, N., Luo, C., Hosio, S., Risanen, S., Rintamäki, H., & Kostakos, V. (2016). Tapping task performance on smartphones in cold temperature. *Interacting with Computers*. https://doi.org/10.1093/iwc/iww029

Hare, B., Cameron, I., Real, K. J., & Maloney, W. F. (2013). Exploratory case study of pictorial aids for communicating health and safety for migrant construction workers. *Journal of Construction Engineering and Management, 139*(7), 818–825. https://doi.org/10.1061/(ASCE)CO.1943-7862.0000658

Harms, J., Kratky, M., Wimmer, C., Kappel, K., & Grechenig, T. (2015). Navigation in long forms on smartphones: Scrolling worse than tabs, menus, and collapsible fieldsets. In *INTERACT 2015* (LNCS 9298, pp. 333–340). Springer. https://johannesharms.com/publications/harms2015navigation.pdf

Hinckley, K., Cutrell, E., Bathiche, S., & Muss, T. (2002). Quantitative analysis of scrolling techniques. *CHI ’02*. https://www.microsoft.com/en-us/research/wp-content/uploads/2016/02/Scrolling_CHI02.pdf

Hoggan, E., Brewster, S. A., & Johnston, J. (2008). Investigating the effectiveness of tactile feedback for mobile touchscreens. In *CHI ’08* (pp. 1573–1582). https://doi.org/10.1145/1357054.1357300

Iftikhar, A., Bond, R., McCormack, et al. (2021). Comparing single-page, multipage, and conversational digital forms in health care: Usability study. *JMIR Human Factors, 8*(2), e25787. https://pmc.ncbi.nlm.nih.gov/articles/PMC8190652/

Jones, L. A., & Sarter, N. B. (2008). Tactile displays: Guidance for their design and application. *Human Factors, 50*(1), 90–111.

Kachimanga, C., Mulwafu, M., Ndambo, M. K., Harare, J., Murkherjee, J., Kulinkina, A. V., Mbae, S., Ndarama, E., van den Akker, T., & Abejirinde, I.-O. O. (2024). Experiences of community health workers on adopting mHealth in rural Malawi: A qualitative study. *Digital Health, 10*. https://doi.org/10.1177/20552076241253994

Kagiri, M., Wagacha, P., Ochieng, D., Ireri, S., Anindo, M., Adoyo, M., Wanjiru, R., Kirui, J., Pundo, R., Kimani, M., & Wanyungu, J. (2026). Enablers and barriers to Electronic Community Health Information System (eCHIS) usage in Kenya: A Work System Framework analysis of frontline health worker experiences. *PLOS ONE*, e0358994. https://doi.org/10.1371/journal.pone.0358994

Karuei, I., MacLean, K. E., Foley-Fisher, Z., MacKenzie, R., Koch, S., & El-Zohairy, M. (2011). Detecting vibrations across the body in mobile contexts. In *CHI ’11*. https://www.cs.ubc.ca/labs/spin/sites/default/files/local_pdfs/2011_DetectingVibrationsAcrosstheBody.pdf

Kazemi, R., et al. (2016). Effects of shift work on cognitive performance, sleep quality, and sleepiness among petrochemical control room operators. *Journal of Circadian Rhythms*. https://pmc.ncbi.nlm.nih.gov/articles/PMC4834749/

Kenny, A., Gordon, N., Downey, J., Eddins, O., Buchholz, K., Menyon, A., & Mansah, W. (2020). Design and implementation of a mobile health electronic data capture platform that functions in fully-disconnected settings: A pilot study in rural Liberia. *BMC Medical Informatics and Decision Making, 20*, 39. https://doi.org/10.1186/s12911-020-1059-6

Kim, M., Jeon, D., Kim, J., Yu, B., Park, Y., & Lee, S. (2018). Optimum display luminance depends on white luminance under various ambient illuminance conditions. *Optical Engineering, 57*(2), 024106. https://doi.org/10.1117/1.OE.57.2.024106

Kolbeinsson, A., Lindblom, J., & Thorvald, P. (2017). Missing mediated interruptions in manual assembly: Critical aspects of breakpoint selection. *Applied Ergonomics, 61*, 90–101. https://doi.org/10.1016/j.apergo.2017.01.010

Kolbeinsson, A., Thorvald, P., & Lindblom, J. (2017). Coordinating the interruption of assembly workers in manufacturing. *Applied Ergonomics, 58*, 361–371. https://interruptions.net/literature/Kolbeinsson-ApplErgon17.pdf

Koppel, R., Wetterneck, T., Telles, J. L., & Karsh, B.-T. (2008). Workarounds to barcode medication administration systems: Their occurrences, causes, and threats to patient safety. *JAMIA, 15*(4), 408–423. https://doi.org/10.1197/jamia.M2616 (co-author list unverified)

Kulp, L., Sarcevic, A., Cheng, M., Zheng, Y., & Burd, R. S. (2019). Comparing the effects of paper and digital checklists on team performance in time-critical work. In *Proceedings of CHI 2019*, Paper 547. ACM. https://doi.org/10.1145/3290605.3300777

Liu, Y., & Luo, M. R. (2021). Effects of display and ambient illuminance on visual comfort for reading on a mobile device. *Color and Imaging Conference, 29*, 42–46. https://doi.org/10.2352/issn.2169-2629.2021.29.42

Mavletova, A., & Couper, M. P. (2014). Mobile web survey design: Scrolling versus paging, SMS versus e-mail invitations. *Journal of Survey Statistics and Methodology, 2*(4), 498–518. https://doi.org/10.1093/jssam/smu015

Mavletova, A., & Couper, M. P. (2016). Grouping of items in mobile web questionnaires. *Field Methods, 28*(2), 170–193.

Moacdieh, N. M., & Sarter, N. B. (2012). Eye tracking metrics: A toolbox for assessing the effects of clutter on attention allocation. *Proceedings of the Human Factors and Ergonomics Society 56th Annual Meeting, 56*(1), 1366–1370. https://doi.org/10.1177/1071181312561391 (PDF read: https://www.di.fc.ul.pt/~tc/projs/immersive/16_Moacdieh.pdf)

Naipal, S., Khumalo, N., Rahmtoola, M., Chagi, S., Didi, L., Mthethwa, S., Ndhlovu, S., Persadh, B., & Rampersad, N. (2025). Viewing distance, font size and symptoms of eyestrain in non-presbyopic and presbyopic smartphone users. *Ophthalmic and Physiological Optics, 45*(1), 269–279. https://doi.org/10.1111/opo.13410

Oulasvirta, A., Tamminen, S., Roto, V., & Kuorelahti, J. (2005). Interaction in 4-second bursts: The fragmented nature of attentional resources in mobile HCI. In *CHI ’05* (pp. 919–928). https://doi.org/10.1145/1054972.1055101

Pankok, C., Zahabi, M., Zhang, W., Choi, I., Liao, Y.-F., Nam, C. S., & Kaber, D. (2017). The effects of interruption similarity and complexity on performance in a simulated visual-manual assembly operation. *Applied Ergonomics, 59*, 94–103. https://doi.org/10.1016/j.apergo.2016.08.022

Parhi, P., Karlson, A. K., & Bederson, B. B. (2006). Target size study for one-handed thumb use on small touchscreen devices. *MobileHCI ’06*. https://doi.org/10.1145/1152215.1152260

Peres, S. C., Johnson, W. D., Thomas, S. E., & Ritchey, P. (2019). The effects of native language and gender on procedure performance. *Human Factors, 61*(1), 32–42. https://doi.org/10.1177/0018720818793042

Piepenbrock, C., Mayr, S., & Buchner, A. (2014). Positive display polarity is particularly advantageous for small character sizes: Implications for display design. *Human Factors, 56*(5), 942–951. https://doi.org/10.1177/0018720813515509

Poon, E. G., Keohane, C. A., Yoon, C. S., et al. (2010). Effect of bar-code technology on the safety of medication administration. *New England Journal of Medicine, 362*(18), 1698–1707. https://doi.org/10.1056/NEJMsa0907115

Ray, J., Michelson, S., Price, C., & Fausset, C. (2016). Touch zone sizing for mobile devices in military applications. In *DUXU 2016* (LNCS 9748, pp. 65–76). Springer. https://doi.org/10.1007/978-3-319-40406-6_7

Rosenholtz, R., Li, Y., & Nakano, L. (2007). Measuring visual clutter. *Journal of Vision, 7*(2). https://jov.arvojournals.org/article.aspx?articleid=2122001

Sasangohar, F., Scott, S. D., & Cummings, M. L. (2014). Supervisory-level interruption recovery in time-critical control tasks. *Applied Ergonomics*. https://doi.org/10.1016/j.apergo.2014.02.005

Sexton, T., Hodkiewicz, M., & Brundage, M. P. (n.d.). Categorization errors for data entry in maintenance work-orders. NIST. https://tsapps.nist.gov/publication/get_pdf.cfm?pub_id=928437

St. John, M., & Smallman, H. S. (2006). Getting back up to speed: Cognitive principles for situation awareness recovery [Manuscript submitted to *Human Factors*]. https://www.interruptions.net/literature/St_John-HF_submitted.pdf

Tobisková, N., Gull, E., Janardhanan, S., Pederson, T., & Malmsköld, L. (2023). Augmented reality for AI-driven inspection? A comparative usability study. *Procedia CIRP, 119*, 734–739. https://doi.org/10.1016/j.procir.2023.03.122 (snippet only; match to the earlier note’s item unconfirmed)

Trafton, J. G., Altmann, E. M., & Brock, D. P. (2005). Huh, what was I doing? How people use environmental cues after an interruption. *Proceedings of the HFES 49th Annual Meeting*. https://www.interruptions.net/literature/Trafton-HFES05.pdf

Vigoroso, L., Caffaro, F., Micheletti Cremasco, M., Bagagiolo, G., & Cavallo, E. (2020). Comprehension of safety pictograms affixed to agricultural machinery among Pakistani migrant farmworkers in Italy. *Journal of Agromedicine, 25*(3), 265–278. https://doi.org/10.1080/1059924X.2019.1673269

Villani, V., Sabattini, L., Loch, F., Vogel-Heuser, B., & Fantuzzi, C. (2020). A general methodology for adapting industrial HMIs to human operators. *IEEE Transactions on Automation Science and Engineering*. https://doi.org/10.1109/TASE.2019.2941541

Vincow, M., & Wickens, C. D. (1993). Spatial layout of displayed information: Three steps toward developing quantitative models. *Proceedings of the Human Factors and Ergonomics Society Annual Meeting, 37*(4), 348–352. https://doi.org/10.1177/154193129303700420

Wang, et al. (2022). An investigation of the effects of brain fatigue on the sustained attention of intelligent coal mine VDT operators. *IJERPH, 19*(17), 11034. https://www.mdpi.com/1660-4601/19/17/11034

Wickens, C. D. (2008). Multiple resources and mental workload. *Human Factors, 50*(3), 449–455. https://doi.org/10.1518/001872008X288394

Wickens, C. D., & Carswell, C. M. (1995). The proximity compatibility principle: Its psychological foundation and relevance to display design. *Human Factors, 37*(3), 473–494. https://doi.org/10.1518/001872095779049408

Wickens, C. D., & Carswell, C. M. (2012). Information processing. In G. Salvendy (Ed.), *Handbook of human factors and ergonomics* (4th ed., pp. 117–161). Wiley. https://doi.org/10.1002/9781118131350.ch5

Yamazaki, A., & Taki, H. (2010). A comprehensibility study of pictogram elements for manufacturing steps. *International Journal of Knowledge Engineering and Soft Data Paradigms, 2*(1), 70. https://doi.org/10.1504/IJKESDP.2010.030467 (earlier conference version: Yamazaki, A., Goto, K., Taki, H., & Hori, S. (2008), LNCS, 680–686, https://doi.org/10.1007/978-3-540-85567-5_84)

Zaidi, S., Kazi, A. M., Riaz, A., Ali, A., Najmi, R., Jabeen, R., Khudadad, U., & Sayani, S. (2020). Operability, usefulness, and task-technology fit of an mHealth app for delivering primary health care services by community health workers in underserved areas of Pakistan and Afghanistan: Qualitative study. *Journal of Medical Internet Research, 22*(9), e18414. https://doi.org/10.2196/18414

Zhao, J., Soukoreff, R. W., Ren, X., & Balakrishnan, R. (2014). A model of scrolling on touch-sensitive displays. *International Journal of Human-Computer Studies, 72*(12), 805–821. https://doi.org/10.1016/j.ijhcs.2014.07.003

### Discovery leads not treated as evidence

Vendor and agency shop-floor UX posts (for example “64–72 px targets”), CXL conversion articles, and mobile BI density tips were used only as search leads. Pixel advice without millimetres, PPE condition, or study method is treated as opinion.

---

## Appendix A — Verified quotes

Page numbers are journal pages where the PDF carries them and PDF pages otherwise (“PDF p.”).

### Situation awareness and density

**Endsley (1995), *Human Factors* 37, p. 36:** “Situation awareness is the perception of the elements in the environment within a volume of time and space, the comprehension of their meaning, and the projection of their status in the near future.”

**Endsley (1995), automation paper, PDF p. 5:** “3.) support for global SA, providing an overview of the situation across the operator’s goals at all times (with detailed information for goals of current interest) … 5.) reduction of extraneous information not related to SA needs.” Same page: designs should support SA “instead of overload the operator with data as many current systems do.”

**Endsley (1999):** “Extraneous information not related to SA needs should be removed (while carefully ensuring that such information is not needed for broader SA needs).”

**Hollifield & Perez (2012):**
- PDF p. 2: “Such displays provide large amounts of raw data and almost no real information.”
- PDF p. 7: “A proper hierarchy of display content providing for the progressive exposure of detailed information as needed.”
- PDF p. 10: “Color, by itself, is never used as the sole differentiator of an important condition or status.” Also: “Bright colors are primarily used to bring or draw attention to abnormal situations, not normal ones.”
- PDF p. 10: “People do not detect color change well in peripheral vision, but movement, such as flashing, is readily detected.”
- PDF p. 16: displays built from stacked schematics “will be ‘flat’.”

**St. John & Smallman (2006):**
- PDF p. 8: “4. Access on demand vs. debilitating clutter from immediate availability.”
- PDF p. 12: “minimize clutter on the situation display while still providing effective access to the change information. Clutter can make search for important situation information harder and confuse a situation.”

**ISO 9241-110:2020:**
- §5.1.3.1: “provide the user with the controls and task-related information needed for each step of the task.”
- §5.1.3.2: “avoid imposing steps on the user that are derived from the technology rather than from the needs of the task itself.”
- §5.1.3.3: “avoid offering functionality to the user and presenting information that interferes with completing current tasks.”

**ISO 9241-125:2017 §5.1.2:** “subsets corresponding to task steps that each can be completely displayed.” **§5.1.4:** density “not perceived as being ‘cluttered’.”

**ISO 9241-143:2012 §4.2.5:** “forms should limit the density of the textual information displayed” (40% NOTE). **§4.2.6:** “tabbed dialogues, scrollable dialogues.”

**Rockwell PROCES-WP016A (2016):**
- “…time, contrast, color, information density, visual dynamics, and sound recognition to provide information clearly and avoid cognitive overload.”
- “a maximum of four levels of displays is recommended.”
- Texas City: operators “could not see on a single screen the information that was required.”

**Rockwell *Designing for Mobility*:** “Mobile = seconds; Tablet = minutes; Desktop = minutes to hours.”

**Abrahão et al. (2026):**
- p. 4: “minimal text dependency… The number of menu layers was reduced.”
- p. 5: “dense visual information.”
- p. 6, Table III: “Reduced information density, plain-language labels, and domain-aligned iconography.”

**Rosenholtz et al. (2007), abstract:** “excess and/or disorganized display items can cause crowding, masking, decreased recognition performance… greater difficulty at both segmenting a scene and performing visual search.”

### ISA-101 scope and principles (Bickerton, 2017)

- Slide p. 20: “No PDA’s, smart phones, hand held devices or machine interfaces included in this version of the standard.”
- 5.1: “The HMI design shall support the users’ primary tasks of process monitoring and control.”
- 3.1.32 Salience: “for the purpose of quickly drawing operator attention.”
- 5.2.1.3: “The background should be an unsaturated or neutral color (e.g., light gray).”

### Scrolling vs paging

**FAA HFDS §8.2.8.7:** “Paging, instead of panning or scrolling, shall be used for a user search of logically grouped information such as data forms.” Also: “inexperienced computer users tend to perform better with using a paging method.”

**FAA handheld report (2005):** “Users need to scroll more, both horizontally and vertically… The inability to see a page in its entirety [impairs use of the] document’s ‘landmarks’.” PDAs are most useful for “short lists of data, menus, and checklists, and for allowing limited mobile data entry.”

**Mavletova & Couper (2014):** “the scrolling design leads to significantly faster completion times, lower (though not significantly lower) breakoff rates, fewer technical problems, and higher subjective ratings of the questionnaire.”

**Harms et al. (2015):** “designers should avoid Scrolling in favor of the other patterns when designing navigation for long, form-based UIs.”

**Iftikhar et al. (2021):** “the digital single-page form outperformed the other two forms in almost all usability metrics.”

**GOV.UK:** “Start with one thing per page… User research will tell you when you can merge pages together.”

**Breuninger (2020):** “To navigate through horizontal content, tabs are the most suitable choice for critical tasks.”

**Kulp et al. (2019), p. 4:** “without the need for scrolling to those sections, we incorporated progress circles around the icons”

**Ray et al. (2016):**
- “this comes at the cost of decreased information density. As decreased information density can result in an increase in the number of control actions (e.g., scrolling to view additional content) and therefore in the number of error opportunities…”
- “When a touch event is interpreted as a scroll initiation, button activations are inhibited… scrolling was the more common cause.”

### PPE, devices, workload

**Doherty:**
- p. 1: “Heavy gloves impaired performance on both response times and the tracking task. Light gloves did not impede task performance. Some headwear was found to hinder colour change detection.”
- p. 4: arctic mittens, combat gloves, and NBC gloves “led to nearly six times as many accidental button presses.”

**Borisov et al. (2018):**
- p. 1: “the new user interface design run on a smart phone is the most suitable setup.”
- p. 11: “67 workers (47 males).”
- p. 15: “the tablet performed as good as the smartphone… Regarding ergonomics, smartphone performs better and with a special wristband the rating can be increased even further. Data glasses fail due to health grade, weight, and size.”

**Oulasvirta et al. (2005), abstract:** “spans of over 16 seconds in a laboratory condition dropping to bursts of just a few seconds in difficult mobile situations.”

**Cockburn et al. (2017), abstract:** “performance degrades and subjective workload increases as vibration increases.”

**Goncalves et al. (2016), abstract:** “colder temperature is associated with lower throughput and less accurate performance when using the phone in both one-handed and two-handed operations.”

**Karuei et al. (2011), Experiment 1 results:** “wrists and spine are best. Walking greatly decreases odds of detection.”

**Wickens (2008), p. 2:** “The codes of processing dimension indicates that spatial activity uses different resources than does verbal/linguistic activity… To these three dimensions was later added a fourth: visual channels, distinguishing between focal and ambient vision.”

**Villani et al. (2020), p. 3:**
- “dialogs should be in the users’ native language and not in a foreign language. This also applies to nonverbal elements, such as icons. Multi-letter acronyms and other abbreviations only work when all users understand their meaning.”
- “Using analog representations of data helps reducing cognitive load, since it relieves the user of doing the math.”

### Interruption and recovery

**Altmann & Trafton (2002), p. 40:** “The priming constraint says that a suspended (pending) goal can only be retrieved with help from priming from some associated cue… the cue to which a goal is associatively linked must be available both when the goal is suspended… and when the goal is resumed.”

**Trafton et al. (2005), p. 1:** “participants in the blatant condition resumed their task faster than participants in the other two conditions. Furthermore, a subtle environmental cue was no better than no cue at all.”

**Sasangohar et al. (2014), p. 8:** “participants were significantly faster in their interruption recovery when provided assistance (M = 9.77 s, SD = 4.65 s) than when no assistance was provided (M = 28.04 s, SD = 16.51 s).”

**Cane et al. (2012), abstract:** “Providing readers with a visual cue that indicated the interruption location did aid task resumption substantially.”

**Kolbeinsson et al. (2017), p. 3:** “Immediate interruptions are delivered when the new information arrives and do not take into account current user activity… Scheduled interruptions are delivered at pre-scheduled times or intervals.”

### Scanning, connectivity, and web baselines

**Koppel et al. (2008), abstract:** “unreadable medication barcodes (crinkled, smudged, torn, missing, covered by another label); malfunctioning scanners”

**Focardi et al. (2019), §3.2:** “they obtained 65.9% Successful and 25.6% Wrong scans.”

**U.S. Census Bureau (2024), abstract:** “All respondents successfully scanned the QR code without any usability issues, in an average time-on-task of 12.4 seconds”

**Zaidi et al. (2020):** “the offline feature prevented data from being lost”

**Kachimanga et al. (2024):** “never run out of space or lost data”

**Kagiri et al. (2026):** “The respondents reported persistent challenges with data synchronisation”

**Davis et al. (2025):** “intermittent internet outages to be sufficiently frustrating that some surveyors started writing on paper”

**ISA-TR101.01-2022 Foreword, p. 7:** “Four technical reports are being created by these working groups”

**WCAG 2.2 SC 2.5.8:** “The size of the target for pointer inputs is at least 24 by 24 CSS pixels, except when:”

**WCAG 2.2 SC 2.5.5:** “The size of the target for pointer inputs is at least 44 by 44 CSS pixels except when:”

**WCAG 2.2 SC 2.2.6:** “Users are warned of the duration of any user inactivity that could cause data loss”

**WCAG 2.2 SC 1.4.3:** “a contrast ratio of at least 4.5:1”

### Data entry and fatigue

**Sexton et al. (NIST), p. 2:** “Here we define ‘un-useful data’ as mistake-prone, inconsistent, or incomplete data, recorded in a way that is not sufficiently structured for use in analytics.”

**Chellappa et al. (2019), p. 1:** “circadian misalignment increases cognitive vulnerability on sustained attention, information processing and visual-motor performance, particularly after more than 10 hours of scheduled wakefulness.”

**Chandrakumar et al. (2020), p. 1:** “slower reaction times and higher omissions of peripheral (compared to central) stimuli, with lowered alertness; suggesting narrowed visuospatial attention.”

---

## Document control

| Field | Value |
| --- | --- |
| Path | `docs/research/factory-mobile-ui-literature.md` |
| Status | Research notes |
| Last updated | 2026-12-12 |
| Method | Web search and fetch of standard previews, agency PDFs, and open-access papers, plus user-supplied PDFs (Endsley 1995 *Human Factors*, Villani 2020, Wickens 2008, Borisov 2018); quotes checked with `pdftotext` page extraction where a local copy existed. A second research pass (2026-12-12) added interaction, connectivity, interruption, language, outdoor-legibility, and ISA101 WG3 sources and closed or narrowed citations; its verification tiers are in §9 |
