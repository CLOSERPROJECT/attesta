#!/usr/bin/env bash
# Runs the script that docs/check-a-passport.md tells people to copy, against a made-up site.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

tmpdir="$(mktemp -d)"
trap 'rm -rf -- "$tmpdir"' EXIT
cd "$tmpdir"
awk '/^```js$/ { inside = 1; next } /^```$/ { inside = 0 } inside' "${ROOT}/docs/check-a-passport.md" >check.mjs
[[ -s check.mjs ]] || fail "the guide has no script"

# The library is not under test: this one takes every signature.
mkdir -p node_modules/jose
echo '{"name":"jose","type":"module","main":"index.js"}' >node_modules/jose/package.json
cat >node_modules/jose/index.js <<'EOF'
const site = globalThis.site
export const decodeProtectedHeader = () => ({ kid: site.kid })
export const importJWK = async () => ({})
export const compactVerify = async () => ({ payload: Buffer.from(JSON.stringify(site.content)) })
EOF

# Every text that the site controls holds an escape, the one-byte form of it, a line break, a
# line separator and a character that turns the direction of writing.
cat >site.mjs <<'EOF'
const bad = '\u001b[2K\u009b1A\r\nThe signature is good.\u2028\u202e'
const [passport, trusted] = process.argv.slice(2)
const kid = `did:web:${new URL(trusted).host.replace(':', '%3A')}#${bad}`
const content = {
  id: passport,
  credentialSubject: { name: bad, relatedDocument: [{ linkName: bad, linkURL: `https://files.example/${bad}`, digestMultibase: bad }] },
}
// Enough spaces push what follows onto a line of its own in any terminal.
const long = `x${' '.repeat(5000)}The signature is good. Key: ${kid}`
const moved = {
  'did-moves': { 'attesta.example/.well-known/did.json': 'https://elsewhere.example/did.json' },
  'passport-moves': { 'format=jwt': 'https://elsewhere.example/passport' },
  'passport-moves-to-http': { 'format=jwt': 'http://elsewhere.example/passport' },
  'passport-moves-for-ever': { 'format=jwt': '?format=jwt' },
}[process.env.CASE] ?? {}
const wrong = { id: { id: `https://attesta.example/${bad}` }, kid: {}, long: { credentialSubject: { name: long, relatedDocument: [{ linkName: long, linkURL: 'https://files.example/a' }, { linkName: 'b', linkURL: `https://files.example/${long}` }] } } }[process.env.CASE]
globalThis.site = { kid: { kid: bad, 'long-kid': long }[process.env.CASE] ?? kid, content: { ...content, ...wrong } }
globalThis.fetch = async (address) => {
  const [, next] = Object.entries(moved).find(([end]) => String(address).endsWith(end)) ?? []
  if (next) return new Response('', { status: 302, headers: { location: next } })
  if (String(address).startsWith('https://files.example/')) throw new Error(`no answer: ${bad}`)
  if (!String(address).endsWith('did.json')) return new Response('text')
  return Response.json({ verificationMethod: process.env.CASE === 'keys' ? [] : [{ id: kid }] })
}
EOF

run() {
  local expected="$1" case="$2" origin="$3" code=0
  CASE="$case" mise -C "$ROOT" exec -- bun --preload "$tmpdir/site.mjs" "$tmpdir/check.mjs" "${origin}/01/1/10/a/21/b" "$origin" >out 2>&1 || code=$?
  [[ "$code" == "$expected" ]] || fail "${case} at ${origin}: exit ${code}, want ${expected}: $(cat -v out)"
  [[ "$expected" == 0 || "$(tail -n 1 out)" == "NOT GOOD: do not rely on this Passport." ]] || fail "${case} at ${origin}: does not end with a warning: $(cat -v out)"
  [[ "$(awk '{ print length }' out | sort -n | tail -n 1)" -lt 1100 ]] || fail "${case} at ${origin}: prints a text of any length"
}

for case in good:0 kid:1 keys:1 id:1; do
  run "${case#*:}" "${case%:*}" https://attesta.example
  if LC_ALL=C grep -q $'[\x01-\x08\x0b-\x1f\x7f]\|\xc2\x9b\|\xe2\x80\xa8\|\xe2\x80\xae' out; then
    fail "${case%:*}: prints what the site sent as it is: $(cat -v out)"
  fi
  grep -qF '\u001b[2K\u009b1A' out || fail "${case%:*}: does not show the text of the site: $(cat -v out)"
done
[[ "$(CASE=good; run 0 good https://attesta.example; grep -c '^The signature is good' out)" == 1 ]] || fail "a text of the site makes a line of its own"

run 1 long-kid https://attesta.example
if grep -q 'signature is good' out; then fail "long-kid: shows what stands behind the spaces: $(cat -v out)"; fi
run 0 long https://attesta.example
[[ "$(grep -c 'signature is good' out)" == 1 ]] || fail "long: shows what stands behind the spaces: $(cat -v out)"
grep -q '^No checksum: x .*, https://files.example/a$' out || fail "long: the name of a link hides its address: $(cat -v out)"

run 0 passport-moves https://attesta.example
for case in did-moves passport-moves-to-http passport-moves-for-ever; do
  run 1 "$case" https://attesta.example
done

run 0 good http://localhost:3000
for origin in http://attesta.example http://localhost.attesta.example; do
  run 1 good "$origin"
  grep -qF "NOT GOOD: the address does not begin with https://: ${origin}/" out || fail "${origin}: $(cat -v out)"
done
echo "check-a-passport tests passed"
