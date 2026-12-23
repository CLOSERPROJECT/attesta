# How to check a Passport

Attesta signs a Passport when it is issued. This guide shows how to check the signature yourself, without trusting the page that shows the Passport. The check runs on your computer, with a public library that Attesta did not write.

You need two things:

- **The web address of the Passport.** It is the address behind the QR code and looks like `https://attesta.example/01/09506000005034/10/GA-2026-014/21/NT-1`.
- **The web address of the Attesta that you trust,** for example `https://attesta.example`. Attesta can run at more than one address. Do not simply copy the start of the Passport's address: get it from somebody you trust, or from a contract. Anyone can print a QR code that leads to an address of their own, with keys of their own, and there every check would pass.

## Run the check

You need [Node](https://nodejs.org) 22 or later. Make an empty folder, open a terminal in it, and install the library [`jose`](https://github.com/panva/jose):

```bash
npm install --ignore-scripts jose@6.3.1
```

Save this as `check.mjs` in the same folder:

```js
import { createHash } from 'node:crypto'
import { compactVerify, decodeProtectedHeader, importJWK } from 'jose'

// Texts from other sites can hold codes that move the cursor or hide a line of the terminal, or
// be so long that they push the answer of this script out of sight.
function plain(text) {
  const visible = String(text).replace(/[\p{Cc}\p{Cf}\p{Zl}\p{Zp}]/gu, (found) =>
    found.split('').map((unit) => `\\u${unit.charCodeAt(0).toString(16).padStart(4, '0')}`).join(''))
  return visible.length > 300 ? `${visible.slice(0, 300)}… (cut, ${visible.length} characters)` : visible
}

// Over http anybody on the way could send something else.
function safe(url) {
  if (url.protocol !== 'https:' && url.hostname !== 'localhost') throw new Error(`the address does not begin with https://: ${url}`)
  return url
}

async function get(address, moves = 5) {
  const answer = await fetch(address, { redirect: 'manual' })
  const body = Buffer.from(await answer.arrayBuffer())
  const next = answer.headers.get('location')
  if (answer.status >= 300 && answer.status < 400 && next) {
    if (moves === 0) throw new Error(`redirected once too often, to ${next}`)
    return get(safe(new URL(next, address)), moves - 1)
  }
  if (!answer.ok) throw new Error(`${address} answered ${answer.status}`)
  return body
}

async function check(passport, trusted) {
  safe(trusted)
  const signed = String(await get(new URL('?format=jwt', passport)))

  // The signed text names its key. The key must belong to the address you trust.
  const { kid } = decodeProtectedHeader(signed)
  const did = `did:web:${trusted.host.replace(':', '%3A')}`
  if (!String(kid).startsWith(`${did}#`)) throw new Error(`the key is not one of ${did}: ${kid}`)

  // The public keys come from that address, never from the Passport or from where a redirect leads.
  const keys = JSON.parse(await get(new URL('/.well-known/did.json', trusted), 0))
  const key = keys.verificationMethod.find(({ id }) => id === kid)
  if (!key) throw new Error(`${trusted.host} does not list the key ${kid}`)
  const { payload } = await compactVerify(signed, await importJWK(key.publicKeyJwk, 'ES256'), { algorithms: ['ES256'] })

  // A good signature can still be that of another Passport.
  const content = JSON.parse(Buffer.from(payload))
  const expected = trusted.origin + passport.pathname
  if (content.id !== expected) throw new Error(`the signed text is not that of ${expected}, but of ${content.id}`)

  for (const line of JSON.stringify(content, null, 2).split('\n')) console.log(plain(line))
  console.log(`\nThe signature is good. Key: ${plain(kid)}`)
  if (kid.startsWith(`${did}#test-`)) console.log('BUT THIS IS A TEST KEY: it proves nothing.')

  for (const { linkName, linkURL, digestMultibase } of content.credentialSubject.relatedDocument ?? []) {
    console.log(`${await compare(linkURL, digestMultibase)}: ${plain(linkName)}, ${plain(linkURL)}`)
  }
}

// The checksum is "u" and then, in base64url, the bytes 18 and 32 and the SHA-256.
async function compare(address, checksum) {
  if (!checksum) return 'No checksum'
  try {
    const sha256 = createHash('sha256').update(await get(address)).digest()
    return `u${Buffer.from([18, 32, ...sha256]).toString('base64url')}` === checksum ? 'Unchanged' : 'CHANGED'
  } catch (problem) {
    return `Not checked (${plain(problem.message)})`
  }
}

try {
  await check(new URL(process.argv[2]), new URL(process.argv[3]))
} catch (problem) {
  console.error(`NOT GOOD: ${plain(problem.message)}`)
  console.error('NOT GOOD: do not rely on this Passport.')
  process.exitCode = 1
}
```

Run it with the two addresses, in quotes. The second one must begin with `https://`, or the script refuses it. Only an Attesta on your own computer, at `http://localhost`, is let through:

```bash
node check.mjs "https://attesta.example/01/09506000005034/10/GA-2026-014/21/NT-1" "https://attesta.example"
```

## A good answer

The script prints what was signed, and then what it found. Shortened, it looks like this:

```text
{
  "id": "https://attesta.example/01/09506000005034/10/GA-2026-014/21/NT-1",
  "issuer": { "id": "did:web:attesta.example", "name": "Attesta", … },
  "validFrom": "2026-12-19T15:45:00Z",
  "credentialSubject": { "name": "…", "characteristics": { "facts": [ … ] }, … },
  …
}

The signature is good. Key: did:web:attesta.example#OBTDjB5fDxAF…
Unchanged: Recycled gallium, https://attesta.example/01/…?format=jwt
Unchanged: Evidence file, https://attesta.example/01/…/file/c4f58a2a…
```

Read the facts here, not on the page: this is the text that the signature covers. A character that could steer your terminal, or change the direction of writing, is printed as its code, such as `\u001b`. This does not catch every invisible character, and some letters look like others. A line longer than 300 characters is cut, and the script says so. To read all of it, write a larger number than 300 in the script. The last lines are the [files and other Passports](#files-and-other-passports) that this Passport names.

**A test key proves nothing.** If the script says `BUT THIS IS A TEST KEY`, the Passport was made to try Attesta out. Do not rely on it, even though the signature is good. The mark `test-` stands in the name of the key, inside the signed text, so nobody can take it away later.

## A bad answer

Every bad answer begins with `NOT GOOD` and ends with the line `NOT GOOD: do not rely on this Passport.` Look at that last line, whatever stands above it and whatever the page of the Passport looks like.

| After `NOT GOOD` | What it means |
| --- | --- |
| `the address does not begin with https://: …` | The second address, or one that the script was sent on to, is not safe. If it is the second address, use the one that begins with `https://` |
| `redirected once too often, to …` | The address of the keys must answer by itself, so the script does not follow it anywhere else. Any other address may send the script on five times |
| `signature verification failed` | The text or its signature was changed, or another key made the signature |
| `the key is not one of …` | Somebody else signed it, or Attesta signed it [under an older address](#if-attesta-has-moved) |
| `… does not list the key …` | Attesta does not know this key, or no longer stands behind it, for example because it was stolen |
| `the signed text is not that of …` | The signature is genuine, but it belongs to another Passport |
| `… answered 404` | For the address with `format=jwt`: there is no such Passport, or it is not signed. For `did.json`: this address publishes no keys |
| `fetch failed` | An address could not be reached. This says nothing about the Passport: try again later |

Any other message also means that the Passport was not checked. You can test the script itself: a Passport checked against an address that is not its own must fail.

## Files and other Passports

A Passport can name files, and the Passports of what it was made from. The signature covers their SHA-256, a checksum that changes when a single byte changes. The script opens each address and compares:

- `Unchanged`: you get exactly the file or signed text that was there when this Passport was issued.
- `CHANGED`: you get something else. Do not rely on it. The Passport itself is still good.
- `Not checked`: the address did not answer, or sent the script on to one that is not safe. Attesta can stop showing a file.
- `No checksum`: the other Passport was not signed when this one was issued, so nothing can be compared.

`Unchanged` does not check the signature of the other Passport. Run the script again with its address, without `?format=jwt`.

You can compare a file without the script. The checksum is in the signed text under `characteristics`, `files`, `sha256`. A file with `"public": false` has no link, but if its owner gives it to you, you can check it in the same way:

```bash
shasum -a 256 file.pdf        # macOS; on Linux: sha256sum file.pdf
Get-FileHash file.pdf         # Windows PowerShell, SHA-256 unless told otherwise
```

For another Passport the checksum is the `digestMultibase` beside its `linkURL`. Save the text without opening it in an editor, get its SHA-256, and compare it with the checksum written the usual way:

```bash
curl -fsS -o input.jwt "https://attesta.example/01/…?format=jwt"
shasum -a 256 input.jwt
node -p "Buffer.from('uEi…'.slice(1), 'base64url').subarray(2).toString('hex')"
```

In Windows PowerShell:

```powershell
curl.exe -fsS -o input.jwt "https://attesta.example/01/…?format=jwt"
Get-FileHash input.jwt
node -p "Buffer.from('uEi…'.slice(1), 'base64url').subarray(2).toString('hex')"
```

`Get-FileHash` writes capital letters and `node` small ones. That makes no difference.

## What the signature proves

It proves that whoever holds Attesta's key signed this text, and that nobody has changed it since.

It does **not** prove:

- **that the facts are true.** Attesta signs what an Organization recorded;
- **that the Organization signed.** Only Attesta did. The Organization is named in the text;
- **when it was issued.** The time comes from Attesta's own clock, and nobody outside confirms it;
- **that the Passport is still good today.** There is no list of withdrawn Passports;
- **anything that the page looks up later,** such as where the product was used afterwards. The page says so there;
- **that the thing in your hand is the one in the Passport.** A QR code can be copied.

## With another program

Any library for signed tokens (JWS) that knows ES256 can do this, in any language. These are the steps:

1. Get the Passport's address with `?format=jwt` at the end. The answer is a compact JWS of type `vc+jwt`: a W3C Verifiable Credential, signed as VC-JOSE-COSE describes.
2. Read `kid` in its header. The part before `#` must be `did:web:` and the host that you trust. A port is written `%3A3000`, not `:3000`.
3. Get `/.well-known/did.json` from that host over `https`, and follow no redirect. This is what resolving a `did:web` means. Take the entry of `verificationMethod` whose `id` is the whole `kid`.
4. Check the signature with its `publicKeyJwk`. Accept only ES256, whatever the header says.
5. Compare `id` in the text with the address of the Passport.
6. If the part of `kid` after `#` begins with `test-`, the Passport proves nothing.

The text also names a JSON-LD context of UNTP that could not be loaded in December 2026. The signature does not need it, but a program that insists on loading it will fail.

## If Attesta has moved

The page says that Attesta had another web address when it signed. The signed text still names the old one, so give the old address as the second address, if you know that it was Attesta's. The first address can be the old or the new one. This works for as long as the old address publishes its keys.
