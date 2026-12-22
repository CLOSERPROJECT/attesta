# jsonata-go gotchas (Org Config expr)

Org Config runs chrome / transform / QR / HttpPort bodies through [`jsonata-go`](https://github.com/blues/jsonata-go). Same surface as JSONata in spirit; these footguns are engine-specific. Prefer fixing exprs in Config over special-casing Go/SPA.

## Quirks

- **No `/* */` inside expr** — the engine treats that as regex, not a comment.
- **`$max` / `$min` take one array** — write `$max([$a, $b])`, not two args.
- **`$map` on empty → `null`** — not `[]`. Gate first, e.g. `$count($ids) = 0 ? [] : $map($ids, ...)`.
- **Empty maps** — same pattern with `$count($keys(...)) = 0` before mapping.
- **One-element `$each` unwraps to a bare object** — if a consumer expects an array (e.g. sidecar label entries), wrap: `[$each(...)]`.
- **`$each` / `$sift` over maps is unordered** — jsonata-go walks Go map keys; do not rely on insertion or progressive id order. Prefer `$sort($keys(...), …)` then `$map` (see Feragame labels body). Lexical `$sort` alone puts `.10` before `.2`; use a numeric comparator on the suffix after the last `.`.
- **`x ~> $f(y)` works once per evaluation** — the engine adds `x` to the call's arguments for good, so inside a filter or a `$map` function the second pass gets it twice and fails. Write `$f(x, y)` there, or `x ~> $f` when `f` takes only `x`.
- **`$exists` after `$lookup`** — can be true for missing keys; sift or check the field you care about.
- **Safe sums** — null/empty arrays need an explicit `$reduce` (or equivalent) helper; do not assume `$sum` alone is enough.
- **`$error("…")`** — jsonata-go built-in that throws; use in transform `bind` to abort Commit (maps to HTTP 400 `config-rule` with the message). Prefer for Config-authored cross-field / Domain guards when SPA Ajv `$data` alone is not enough. Pair with a hidden derived + `$data` schema bound for client UX — see **Dynamic numeric bounds (A+B pattern)** in [`org-config-authoring.md`](org-config-authoring.md).

When an expr “works in a playground” but fails in Org, check this list before changing executor code.
