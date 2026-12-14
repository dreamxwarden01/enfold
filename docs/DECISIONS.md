# Decision log

Append-only. One entry per decision, newest last. When a decision is reversed, add a new
entry rather than editing the old one — the reasoning that was wrong is worth keeping.

Format: `## YYYY-MM-DD — <decision>` followed by **Why** and, where relevant, **Rejected**.

---

## 2026-08-30 — Vault is a single container file

**Why:** minimal metadata leakage — an observer cannot even count the archives inside. The
alternative (many standalone `.vault` files) would allow sharing one archive by copying a file,
but leaks the archive count and per-archive sizes.

**Cost accepted:** cloud sync re-uploads the whole file unless the sync client does block-level
delta (Dropbox does; OneDrive and Google Drive generally do not for arbitrary files). Requires
atomic superblock updates and free-space management, neither of which a directory-of-files
layout would need.

---

## 2026-08-30 — YubiKey PIV with P-256 ECDH as the KEK

**Why:** an asymmetric KEK means the public key alone is enough to create a new slot, so a
backup YubiKey can be provisioned **while it is not physically present**. A symmetric scheme
(FIDO2 hmac-secret) cannot do this — the key must be plugged in to add a wrap.

Also: `piv-go` is a pure-Go reimplementation with **zero prerequisites on Windows** (the
built-in Microsoft smart-card driver suffices), where `go-libfido2` would need cgo, libcbor and
OpenSSL 3.

**Rejected:** FIDO2 hmac-secret (cannot provision offline; painful to build on Windows).
Challenge-response HMAC-SHA1 (weakest of the three; the secret is host-generated at programming
time, so it is less hardware-bound).

---

## 2026-08-30 — P-256 rather than X25519, despite X25519 being safer

**Why:** iOS Secure Enclave stores only 256-bit EC keys and performs P-256 ECDH. Choosing
X25519 would permanently close the door on using a phone as a hardware key. Deliberate trade:
we accept the point-validation footgun (mitigated by trap #2 in DESIGN.md) to keep that option.

---

## 2026-08-30 — Entangled password, folded in with HMAC rather than Argon2's `secret`

**Why entangled at all:** hardware guarantees are not permanent (YSA-2024-03 / EUCLEAK,
unpatchable). The password makes an extracted `SK_YK` insufficient on its own. The entanglement
specifically prevents an attacker who holds only the container file from starting a password
grind, because `H` is required before Argon2 can even begin.

**Why HMAC instead of Argon2's `secret` (K) parameter:** Go's `x/crypto/argon2` (verified
against v0.55.0) exposes no `secret` and no `AD` parameter, so the pure form is inexpressible
in Go. Independently, `K` and `X` are thinly covered by test vectors across implementations,
which is a bad property for a long-lived format. `HMAC-SHA256(key=H, msg=password)` gives the
identical property with a construction everyone can verify.

---

## 2026-08-30 — Slot invariant defined on independent failure modes, not slot count

**Why:** two YubiKey slots sharing one entangled password satisfy "at least two slots" but die
together when the password is forgotten. The correct predicate is: **there exist two slots whose
required-secret sets are disjoint.** Evaluated on every mutation, not once at creation.

---

## 2026-08-30 — Recovery key stays at 128 bits

**Why:** 128 bits is already unreachable by brute force. Doubling to 256 buys nothing against a
classical attacker (Grover needs ~2^64 *sequential* quantum operations, which no error-corrected
machine will do) while doubling transcription errors on the one artefact a human copies by hand.
The binding constraint is how the key is stored, not its length.

**Also:** because it is full entropy, it needs no Argon2id — HKDF directly is sufficient.

---

## 2026-08-30 — Compress before encrypt; do not compress incompressible data

**Why:** ciphertext is incompressible, so the order is forced. But video/audio/images gain 0–2%
from zstd while losing clean random access, so they are stored raw. Detection is by **sampling**
(compress 64–256 KiB at level 1, store raw above ~0.95 ratio), not by extension.

**Consequence:** v1 does not need the zstd seekable format. The files worth seeking into are
exactly the ones stored uncompressed.

---

## 2026-08-31 — One DEK per file, not per archive

**Why:** in-place editing is a routine operation for this product. Editing a file inside an
archive shifts every subsequent byte, and those chunks cannot be re-encrypted under the same
`(DEK, counter)` — that is nonce reuse, catastrophic for GCM. With one DEK per archive, editing
a 10 KB file inside a 50 GB archive means rewriting 50 GB. With one DEK per file, it means
rewriting 10 KB.

**Cost accepted:** no solid compression across files (mitigated by zstd dictionary training),
and ~60 bytes of index per file.

---

## 2026-08-31 — AES-256-GCM in a STREAM chunked construction, 64 KiB chunks

**Why AES-GCM:** Windows x86-64 always has AES-NI, making it several times faster than
ChaCha20-Poly1305 on multi-GB archives. An algorithm ID in the header keeps ChaCha available
for ARM later.

**Why chunked AEAD and not CTR:** chunked AEAD already provides random access — that is what it
is for. CTR provides random access with **zero authentication**, which would let an attacker
flip bits in a stored file. CBC additionally brings padding oracles and malleability.

**Correcting a premise:** WinRAR's ability to add files mid-archive comes from its per-file
block layout, not from its use of CBC. Cipher mode has no bearing on whether files can be
appended.

---

## 2026-08-31 — Global KWK, cached for the session

**Why:** the product is a manager. Requiring YubiKey + PIN + touch + password for every archive
opened would be unusable.

**Rejected:** per-archive KWK derivation (`HKDF(VMK, "wrap" || archive_id)`), which would scope
the cache to the archive in use. Rejected purely for the UX reason above; it remains available
if the trade is revisited.

**Cost accepted, explicitly:** a cached KWK unwraps every DEK in the vault, so the cache window
exposes the whole vault. Mitigated by a short idle timeout, an absolute cap, aggressive lock
triggers, and making the unlocked state visible in the UI.

**But the VMK is destroyed immediately after use.** This is not cosmetic: an attacker with only
the KWK gets a one-time snapshot, whereas an attacker with the VMK can add their own YubiKey as
a legitimate slot and keep silent permanent access.

---

## 2026-08-31 — No character-class password rules; measure entropy instead

**Why:** Argon2id hardening is additive (~2^25 against these parameters) while entropy is the
base of the exponent. A 1,000-GPU adversary reaches ~2^42 guesses/year; human-chosen passwords
meeting composition rules land at 25–40 bits, i.e. inside reach within hours. Composition rules
also produce predictable patterns and *reject* strong passphrases — NIST SP 800-63B-4 now states
they SHALL NOT be imposed.

**Instead:** estimate real guessing entropy (zxcvbn or equivalent) and show the concrete
consequence in the UI. Ship a diceware generator, **offered but never mandatory** — users may
choose convenience, but not uninformed.

---

## 2026-08-31 — Session timeouts: idle ~10 min AND absolute ~1 h

**Why both:** an absolute cap does nothing for the most common real exposure, which is unlocking
and then walking away. The idle timeout is the one that actually protects that case.

**Lock triggers, in order of how often they fire:** workstation lock / session switch
(`WM_WTSSESSION_CHANGE` — most frequent and most reliable, do not omit), manual lock, idle and
absolute timeouts, sleep/hibernate/S0 (`WM_POWERBROADCAST`, best effort), application exit.

**Auto-lock does not kill already-open archives** — it destroys the KWK and VMK and blocks
opening anything new, so a running stream or in-progress edit survives. Open archives carry
their own idle timeout, or "keep it open" becomes a bypass.

---

## 2026-08-31 — Project named "Enfold"

**Why:** the product is an archive manager first, with security and privacy as its
distinguishing feature, so the name had to carry both "container / packaging" and
"protection". *Enfold* is the verb the product performs — to wrap something up and enclose it
protectively. `fold` also reads as compression, and *the fold* is itself a protected
enclosure. It resonates with **envelope encryption**, which is the formal name for the
KEK → VMK → DEK hierarchy in DESIGN.md §3.

**Consequence:** the name is now inside the HKDF `info` strings (`"Enfold/v1/IK"`). Renaming
the project from here on is a format change, not a cosmetic one.

**Rejected:** Coffer, Keyward, Portcullis, Strongroom (all leaned too far toward "vault" and
lost the archive-manager half); Cloister, Reliquary, Arca.

---

## 2026-08-31 — Recovery key uses the BitLocker encoding verbatim

48 digits, 8 groups of 6, each group divisible by 11 and below 720,896, sixth digit a check
digit (`x6 = (x1 - x2 + x3 - x4 + x5) mod 11`).

**Why:** the per-group checksum is the reason to copy this format. A mistyped group is caught
as it is typed, rather than surfacing as an opaque failure after all 48 digits are entered with
no indication of which group was wrong.

**Rejected:** Crockford Base32 (26 characters, shorter and fewer confusable glyphs) — the
familiarity of the BitLocker layout won.

---

## 2026-08-31 — Revocation requires rotating the VMK, unconditionally

**Why:** deleting a slot record revokes nothing. Anyone holding an earlier copy of that record
can still derive its IK and unwrap the VMK, which is unchanged — so the KWK is unchanged, so
every DEK is still reachable, *including files added after the removal*.

Rotating the VMK re-wraps every DEK at ~60 bytes per file (~6 MB for 100k files, seconds) and
does **not** re-encrypt file data. This is what the `IK -> VMK` indirection is really for: it
does not create isolation by itself, it makes rotation cheap enough to be unconditional.

**Applies to password changes too.** Without rotation, "I changed my password because I think
it leaked" achieves nothing — the old password plus an old container copy still decrypts files
added in the future.

**Does not depend on TRIM.** After rotation, a slot record recovered from unallocated SSD
blocks decrypts to the old VMK, which opens nothing in the current container. Wear levelling
matters only at the third tier (re-encrypting the data itself).

**Explicit non-goal:** revoking data the adversary could already decrypt when they took their
copy. That is not achievable by any design, and the UI must not imply otherwise.

---

## 2026-08-31 — Recovery slot is asymmetric (X25519 keypair derived from the 48-digit key)

Confirmed. The recovery key is a **seed for a keypair**, not a KEK used directly.

**Why:** VMK rotation must re-wrap the new VMK to every surviving slot. YubiKey slots need only
the stored public key, and the entangled password was just typed at unlock — but a symmetric
recovery slot (`IK = HKDF(recovery_key)`) would force the user to fetch the paper out of a
drawer on every rotation.

That friction is a security failure mechanism, not merely an annoyance: a user who finds
rotation painful will delete the slot record instead, which revokes nothing.

Deriving an X25519 keypair from the recovery key and storing only the public half makes every
slot type asymmetric, so rotation never needs a physical credential present and can be made
invisible and unconditional.

**X25519 rather than P-256** because an X25519 private key is any 32 bytes after clamping,
making deterministic derivation from a seed trivial; P-256 needs rejection sampling into
`[1, n-1]`. The recovery slot never touches Secure Enclave, so the constraint that forced P-256
for YubiKey slots does not apply.

---

## 2026-08-31 — Memory hygiene is not a decisive argument for Rust

**Why this was reassessed:** the earlier framing overstated the gap. `memguard` allocates via
direct syscalls outside the Go runtime, so the GC never touches the region; it applies
`VirtualLock`, guard pages and canaries, and keeps secrets **encrypted in memory**, decrypting
only for the moment of use. `zeroize` only guarantees erasure on drop, leaving the key in
cleartext while alive — which is exactly the window hibernation can land in. On that specific
axis Go + memguard is ahead of default Rust + zeroize. Go's GC is also non-moving, including
Green Tea (default in Go 1.26), so explicit zeroing works.

**What Rust does buy** is compile-time prevention of stray copies: `Secret<T>` implements
neither `Debug` nor `Clone`, so accidental logging or cloning fails to compile. In Go,
`string(key)` compiles fine and the copy is unreachable for zeroing.

**Conclusion:** capability is roughly equal; the difference is discipline versus enforcement.
The language choice should be decided on other grounds. See DESIGN.md §14.

---

## 2026-08-31 — Implementation language is Go, UI is Wails v2

**Why:** the memory-hygiene argument that favoured Rust turned out to be much weaker than it
first appeared (see the reassessment above), so the decision fell to the other criteria — and
those all point the same way. `piv-go` needs no prerequisites on Windows, `crypto/ecdh` and
`crypto/hkdf` are in the standard library, and `crypto/ecdh` validates curve points for free,
which removes trap #2 as a source of error. The learning curve is days rather than months,
and the most likely failure mode for a first desktop application is not imperfect memory
hygiene — it is never finishing.

**Verified rather than assumed:** the entire dependency stack builds and runs with
`CGO_ENABLED=0` on windows/amd64, so **no C compiler is needed**. Wails v2 dropped the CGO
requirement on Windows by moving to the pure-Go `wailsapp/go-webview2`. Resolved versions are
recorded in DESIGN.md §14.

**Wails v2, not v3:** v3 was still beta as of 2026-08.

**Consequence to stay aware of:** Go will not stop a stray `string(key)` from leaving an
unreachable copy on the GC heap. `memguard` protects only what is deliberately placed in a
`LockedBuffer`. This is a review discipline now, not a compiler guarantee.

---

## 2026-08-31 — PIV slot 9d

**Why:** 9d is the Key Management slot, the one PIV designates for decryption and key
agreement — which is exactly what this design does with it. Retired slots 82–95 remain
available to hold superseded keys so that old data stays readable after a key rotation.

---

## 2026-08-31 — The phone is a key authority, not a slot

**Correcting a misreading in this log's own earlier entries.** The phone does not act as an
unlock factor for a PC-held keystore. It carries **its own** keystore, with its own VMK and its
own slots, and either syncs with a PC that likewise has its own, or releases the keys for a
single archive to a low-trust machine while VMK and KWK never leave the phone.

**Why this is better:** a stolen or compromised PC never yields the VMK. Even malware running
while the vault is unlocked gets only the DEKs for archives actually opened in that session. This
is the same least-privilege reasoning as the KWK caching decision, but enforced by physical
separation rather than by memory hygiene — a different order of strength.

**Also corrected:** FIDO hybrid transport cannot be repurposed as a general-purpose E2EE channel.
Windows exposes a WebAuthn API returning assertions, not a socket; the tunnel carries CTAP2
messages and is closed to application data. The "zero infrastructure" research finding applies to
passkey-as-slot, which is not this design. What does transfer is the protocol's design principles
— see the no-SAS entry below.

---

## 2026-08-31 — Sync covers metadata and DEKs only; never slots, never the VMK

Each device has its own keystore and its own unlock methods. A PC must have a keystore of its own
before it can sync at all.

**Why:** this is the scoping that makes sync tractable. It removes the one case that genuinely
cannot be merged — two individually-legal slot removals on different replicas that together
violate the ≥2-disjoint-slots invariant. It also removes cross-device VMK coordination entirely,
making revocation a purely local operation.

**Consequence:** the two sides have different KWKs, so sync unwraps each DEK on the sender and
re-wraps on the receiver. **The channel therefore carries bare DEKs**, which is what forces
end-to-end encryption and forward secrecy in the handshake below.

---

## 2026-08-31 — Device classes, with capabilities in the pin record

Ephemeral session devices may open a named archive and append a new file's DEK. Enrolled personal
devices may additionally receive a full sync. Slots never cross the wire for anyone.

**Why capability bits rather than warnings:** a full sync to a public machine should be
*structurally impossible*, not merely discouraged. A warning is for something the user is allowed
to do. Storing capabilities in the pin record also makes the "persistent connection" feature safe
— a remembered ephemeral device skips the QR next time but can never gain `full_sync`.

**Note this reverses DESIGN.md §10 for one mode only.** Per-archive KWK scoping was rejected
there because a local manager should not re-prompt per archive. In the low-trust-PC mode the
prompt is a tap on the phone and the counterparty is untrusted, so narrow scoping is correct. The
two modes get different granularity deliberately.

Appending is also the cleanest sync primitive available: a new file has a fresh `file_id` and can
never conflict.

---

## 2026-08-31 — Identity key: random, wrapped in its own domain, handshake-only

**Not derived from the VMK.** `HKDF(VMK, …)` is tidy but the VMK rotates on every slot removal,
which would change the device's identity and invalidate every peer's pin. Removing one YubiKey
would silently unpair every device.

**Its own wrapping domain, `KWK_identity`, separate from `KWK`.** The low-trust channel's
job is dispensing individual file DEKs. If the identity key were just another DEK, an over-broad
request or an indexing bug could hand it out. Separate domains make that impossible structurally
rather than by remembering to check.

**Authenticates the handshake and never encrypts session traffic.** Static-static ECDH between
identity keys would mean a later compromise of either private key decrypts every recorded past
session — and those sessions carry bare DEKs. Ephemeral keys per session give forward secrecy.

**Unpairing is local**: delete the peer's pinned public key. No coordination, no network, peer
need not be present.

---

## 2026-08-31 — No short authentication string (no emoji/hash comparison)

**Why not:** both handshake branches are already authenticated, so MITM is cryptographically
impossible and a comparison has nothing to catch. A QR read off a screen is an authenticated
out-of-band channel — an attacker cannot alter the screen. A PAKE is by construction secure
against an active MITM holding only a low-entropy secret.

Telegram and Signal need an SAS because their parties are *remote* with no out-of-band channel.
Enfold's two devices are in the same room, which is exactly what permits a real authenticated
channel instead.

**And adding one has a cost: users do not compare.** Bitwarden's login-with-device rests entirely
on a user comparing five words and names that as its defence against a tampered server. The
principle, borrowed from CTAP folding its BLE advertisement into the Noise PSK rather than
checking it: *a compared value is a policy check and humans skip it; a value that is a key input
makes the attack impossible.* Put the entropy in the key derivation, not on the user's eyeballs.

**Show consequences instead of checksums** — "will be able to receive the full keystore" is read;
an emoji row is not.

**Prompts are bidirectional and asymmetric.** Prompt whenever the peer is absent from your own
pin list — a purely local test. The phone's prompt carries the warning, the 5–10 s delay and the
biometric, because the phone is the side releasing secrets and the PC is the untrusted party.
Matching is on the pinned public key; `device_name` is display-only, or an attacker names their
device "My Pixel".

---

## 2026-08-31 — Merge primitive is `(revision, last_writer)`, with union as the default

**Not timestamps.** Clock skew between a phone and a PC is ordinary and users change clocks;
last-write-wins by timestamp is the classic silent-data-loss bug. `modified_at` is retained for
display and final tie-breaking only.

**Not a content hash either.** A hash answers *different*, not *descended from*, and merging needs
the latter.

**Union by default**, because for a keystore nothing is destroyed by keeping everything — the data
extents are independent. Different files added on each side is not a conflict at all. Concurrent
edits to one `file_id` keep both. Deletions propagate as tombstones so a union cannot resurrect
them, and never win silently over a concurrent edit.

**On the user's proposed fields:** `dek_created_at` and `dek_epoch` are both kept, and they answer
the question that was actually being asked — *did the key change* — with a monotonic counter
rather than a hash, since a counter settles it in 4 bytes with no collision analysis.
`content_hash` separately answers whether the content changed and doubles as the corruption check.
Neither is the merge primitive.

---

## 2026-08-31 — Slot region is doubled A/B, 64 KiB each, `slot_count` capped at 32

**Correcting a badly-posed open question.** It had been framed as "how many slots before the index
must move", which was never the issue — the index is relocatable through the superblock pointer
already.

**The real issue is crash-atomicity of slot mutations**, and they are not rare: every VMK rotation
rewrites every slot record with a fresh `epk` and `wrapped_vmk`, and rotation happens on every
slot removal or credential change. In-place overwriting would let a crash leave a corrupt slot
region and an unopenable container.

**Rejected:** allocating the second landing site from the free-space map. That map lives in the
encrypted index and needs the Metadata key, while slot writes happen around unlock and rotation.
Entangling slot writes with index writes and the allocator adds ordering constraints for no gain.

**Chosen:** double the region and let the superblock say which copy is live — the superblock
pattern one level down, requiring no new correctness argument. 64 KiB per copy is generous
(16 worst-case slots ≈ 21 KB) and 128 KiB is rounding error in a gigabyte-scale container.

The cap at 32 is a judgement, not a technical limit: a vault with 32 unlock methods is a
misconfiguration, and each extra slot adds to the cost of reasoning about the invariant.

---

## 2026-08-31 — `content_hash` is over the plaintext

**Another badly-posed question, corrected.** It had been framed as plaintext versus ciphertext with
"only checkable while unlocked" as the trade-off. That was wrong — the hash lives inside the
encrypted index, so both options are readable only while unlocked, and the stated downside does
not distinguish them.

The question that does: **what does each hash answer that the AEAD does not?** A ciphertext hash
answers almost nothing, because every chunk already carries a GCM tag. A plaintext hash answers
three real questions — duplicate detection, whether the *content* changed during sync as distinct
from whether the *key* changed (`dek_epoch`), and whether what came out equals what went in, which
catches bugs in our own compression and chunking rather than attacks.

---

## 2026-08-31 — First-contact transport deferred until after the desktop version

**Why:** picking a relay means hardcoding a hostname into distributed binaries, and that cannot be
changed later without maintaining two of everything. Desktop-only v1 needs no hostname at all, and
LAN mDNS or QR-both-ways would let the phone version ship without one either.

**If a relay ever is needed: hardcode a name, not an endpoint.** One immutable URL under a
controlled domain, serving a signed manifest that names the current relay. Same pattern as the
update channel; it converts "can never be changed" into "change a signed file", for the cost of
one extra request.

**Sync-related format fields are still written from v1** (`device_id`, `revision`, `last_writer`,
tombstones, the peer pin list) — cheap insurance, but explicitly not load-bearing: with no users,
a v1 → v2 migration would be nearly free.

---

## 2026-09-01 — Architecture: one keystore file, many separate archive files

**Supersedes the 2026-08-30 "single container file" entry**, which had been read as putting slots,
index and data in one file. The intent was a single *keystore*; archives are separate.

- **Keystore file** — one per device, default `%LOCALAPPDATA%`. Slots plus an encrypted registry
  of archives and their keys.
- **Archive files** — many, anywhere. Envelope plus encrypted file index plus data.

**Why nothing that unlocks an archive is ever written into it:** encrypted archives are *designed*
to live in relatively untrusted places — public cloud, removable media, someone else's machine.
Putting unlock material into a container whose whole purpose is to be stored somewhere unsafe
dismantles the threat model. It would also make a centralised key manager pointless.

**What an archive does contain:** `archive_id` and `KID` in plaintext, per-file DEKs wrapped under
the archive key, an encrypted file index, and ciphertext. **No asymmetric key material**, so an
archive presents no target for Shor — an earlier note in this log said "zero key material", which
was wrong; the wrapped DEKs are there, they are simply useless without the keystore.

**Accepted cost:** plaintext `archive_id` makes versions of one archive linkable to an observer,
and separate files leak archive count, sizes and on-disk names. The alternative — trial decryption
against every known key on every open — is worse.

**Consequence that must be stated in the UI:** without the keystore, every archive is permanently
unopenable however intact the files are. The recovery key does **not** cover this: it unlocks *a*
keystore, it does not reconstruct one. Keystore backup is a separate mandatory feature, and cheap,
since the keystore is a few MB.

---

## 2026-09-01 — Three key levels, rotating on different schedules

```
VMK → KWK → archive key (one per KID) → per-file DEK → file data
```

The middle level is what makes an archive portable but locked: it carries everything except the
one archive key, which lives only in the keystore.

**The two rotations are unrelated and must not be conflated** — this is the easiest mistake to
make in this design:

| | Changes when | Why |
| --- | --- | --- |
| per-file DEK | every edit of that file | nonce reuse would be catastrophic for GCM |
| archive key / KID | explicit rotation only | withdrawing access someone was granted |

An earlier draft of `FORMAT.md` had editing a file create a new archive version. It does not.
Version count tracks rotations, which are rare, so the retired-key list stays short.

**Archive-key rotation re-wraps the per-file DEKs and rewrites the archive's index; no file data
is re-encrypted.** Its motivating case is the low-trust-PC mode: that machine received the archive
key, and rotating it is how access is withdrawn.

**Retired archive keys are retained** so that copies made before a rotation — a USB backup, a
cloud copy — stay openable. Retention widens the compromise surface, so the count is shown and
pruning is offered.

---

## 2026-09-01 — VMK rotation is user-triggered, not automatic

**Reverses the 2026-08-31 "rotate unconditionally" decision**, on the basis of a sharper analysis
of what rotation actually buys:

| Attacker has | Removal alone | Removal + rotation |
| --- | --- | --- |
| The credential only | ✅ safe — their slot record is deleted, so no IK can be derived from the current keystore | ✅ identical; rotation adds nothing |
| The credential **and** an old keystore copy | past archives lost; future ones lost too if they obtain the keystore again | past archives lost (unrecoverable); **future ones safe** |

So rotation's entire value is: **protecting archives created afterwards, when the old VMK must be
assumed to have leaked.** Removing a credential is not itself a leak — retiring an old YubiKey is
routine — and forcing the ceremony every time is friction that users defeat by simply not removing
stale slots, which is worse than the thing being prevented.

**But the framing decides whether this works.** A technical checkbox ("also rotate the VMK?") gets
skipped because users cannot answer it. Ask the factual question they can:

> Why are you removing this key?
> — I still have it, it was never out of my control → no rotation needed
> — Lost, stolen, or unsure → rotation strongly recommended

**A deferred rotation must stay visible.** `rotation_pending` in the superblock and a persistent UI
notice, or "later" becomes "never".

---

## 2026-09-01 — The registry name is the trusted name

Two names exist for every archive: the one in the encrypted registry, and the filename on disk.
Anyone can change the latter with no key at all.

**Authorisation prompts show the registry name.** Otherwise malware renames `tax-records.efd`
to `photos.efd` and the user approves "open photos" without a second thought. Using the registry
name closes that, at the cost that a prompt can show a stale name after an out-of-band rename —
worth paying, since it is a trusted source overriding an untrusted one.

Renames made through the manager with a local unlocked keystore are absorbed directly. Renames
detected on disk are surfaced after a successful authorised open, never silently absorbed — a
rename is either the user's own doing or a signal.

Archives are matched on `archive_id` / `KID`, **never on filename**.

---

## 2026-09-01 — Post-quantum deferred past 1.0, and full re-encryption retracted

**Retracting the 2026-08-31 claim that a 2.0 migration "must include full re-encryption".** It
buys almost nothing against harvest-now-decrypt-later, because that attack needs only **one**
harvest. Re-encryption protects only the narrow case of an attacker who compromised once before
migration and compromises *again* afterwards, at the cost of rewriting every archive.

**What the new architecture does buy is much better:** the Shor-attackable material — `epk` and
`slot_pubkey` — exists only in the keystore file. Archives are already post-quantum safe on their
own. The problem shrinks from "make everything quantum-resistant" to "protect one small file",
and the phone-authority mode solves even that for free by keeping keys and data on different
devices.

**A low-friction path exists when it is wanted:** FIDO2 `hmac-secret` is symmetric and therefore
Shor-immune, and its ceremony is *identical* to PIV ECDH — insert, PIN, touch. It is reachable
natively on Windows through `webauthn.dll` with no cgo, and unlike synced passkeys, a hardware
key's `CredRandom` never syncs or drifts. The cost is losing offline re-provisioning, which
"bring both keys when enrolling a backup" plus deferred re-wrapping makes tolerable.

Not for 1.0. Recorded so the path and its reasoning exist when it is wanted.

---

## 2026-09-01 — Software slots become hybrid X25519 + ML-KEM-1024; hardware slot stays classical

**The hole this closes was worse than "no post-quantum".** A classical asymmetric slot hands a
quantum attacker the private key straight from the stored public key, which **bypasses the recovery
key and the standalone password entirely** — no grinding. For anyone who had set an entangled
password, the recovery slot was a free back door around it.

**Cost is near zero:** `crypto/mlkem` is in the Go standard library. Verified empirically rather
than read off a spec — seed 64 bytes, encapsulation key 1568, ciphertext 1568, shared key 32, and
**key generation from a seed is deterministic**, which is what makes derive-from-`R` work at all.
ML-KEM-1024 rather than the recommended 768, because 768 is roughly AES-192 while the rest of the
design is 256-bit.

**The hardware slot is deliberately left classical.** The PQ half would have to run on the token
and no shipping YubiKey does ML-KEM — Yubico has a prototype, but it performs post-quantum
*signatures*, not a KEM, and is not commercial.

**Rejected: switching the hardware slot to FIDO2 `hmac-secret`.** It is symmetric and therefore
Shor-immune, with identical ceremony to PIV. But it would buy that by **permanently destroying
offline re-provisioning** — every rotation would need every hardware key physically present — to
route around a hardware gap that is expected to close. ML-KEM is asymmetric, so a future PQ PIV
applet gives post-quantum security *and* keeps the property. Waiting costs one new `slot_type` and
one new `alg_id` later; switching now costs the property forever. Also weighed: `piv-go` is
verified and mature where the Windows hmac-secret path runs through a v0.1.0 library with a known
bug in the exact code the design would depend on.

---

## 2026-09-01 — Rotation default flips to pre-selected; the question asked is factual

**Reverses the 09-01 "user-triggered" default**, on the review's argument that old keystore copies
are likely to exist (exports, second drives, a file that once sat in a synced folder), and on a new
one: without rotation, an attacker with write access to any copy can **splice an old slot region
back** and revive a deleted slot outright.

Still not silently automatic — that friction is what makes users stop removing stale slots at all.
The framing does the work: "also rotate the VMK?" is unanswerable, "why are you removing this key?"
is not, with *lost / stolen / not sure* defaulting to rotation.

Password changes need separate wording, since that question does not fit them.

---

## 2026-09-01 — `vmk_generation` travels inside the wrapped VMK

`wrapped_vmk` encrypts `VMK ‖ u64 generation` — in the plaintext rather than the AAD, so a
successful unwrap *reports* the generation instead of requiring it to be known in advance. AEAD
authenticates plaintext just as firmly.

Two jobs: it makes a spliced-in slot record detectably stale once the VMK has rotated, and it turns
"unlocked with a stale slot" into an accurate *this credential is behind* rather than a false
corruption report. It does **not** help while the VMK is unrotated — the real defence there is to
rotate, which is why the default moved.

---

## 2026-09-01 — Envelope loses `vault_id` and `created_at`

`vault_id` **broke sync**: every device has its own keystore with its own `vault_id`, so a phone
holding a legitimately-synced archive key would have rejected a file it could open. Left unchecked
it would have been pure leakage — linking every archive a person owns, wherever stored, to one
identity and to a specific keystore file, far beyond the per-archive linkability accepted in §2.

`created_at` contributed nothing to key lookup, sat unauthenticated in plaintext, and duplicated
the filesystem's mtime.

**Also corrected:** the stated reason for random KIDs was "prevents ordering archives in time",
which mtime already exposes. The real reason is coordination — archives are created independently
on several devices and a counter would collide.

---

## 2026-09-01 — First-contact QR carries a per-pairing secret, and pairing ends with a mutual confirmation

**The QR-only branch was not mutual authentication.** The key it carried is the keystore's
*long-term* identity public key, which every previously-paired device already holds — so any of
them could open a handshake and be accepted as a new device. A **fresh 128-bit secret per pairing,
mixed in as the Noise PSK**, is what makes the QR mean anything.

**That still leaves the screen-observer residual**, which the PSK cannot close: whoever photographs
the screen has the secret too. CTAP answers this with BLE proximity, which is unavailable here —
Bluetooth permission on a phone is a tracking capability users reasonably refuse, and not every PC
has a radio. So first contact ends with **both screens showing a handshake-derived value and both
users confirming**.

**This is not a reversal of the no-SAS position; it sharpens it.** That argument was about
*frequency*: a comparison on every login becomes routine and stops being read, while one performed
once in a device's lifetime — with the user actively waiting for the phone they just used to scan —
is a different act. Presented as **pick one of three**, not yes/no, because tapping *yes* without
looking is easy and picking correctly from three is not.

Already-pinned peers use **Noise KK**, not IK: both statics are known in advance.

**Full fix, if wanted later:** bidirectional QR, the PC reading the phone's screen with its webcam.
That would remove the comparison step entirely.

---

## 2026-09-01 — Ephemeral session devices hold no identity key at all

**The "remembered public computer skips the QR" idea is withdrawn.** It required that machine to
persist an identity private key — on a shared computer, a plaintext private key any later user can
take, buying them one-tap approval on the owner's phone. Strictly worse than scanning every time.

**And on reflection an ephemeral device needs no identity at all.** An identity key exists so a
peer can recognise you *next time*; with no next time there is nothing to store. Forward secrecy
comes from Noise's ephemeral keys, which never touch the disk anyway. Framing it as "generate one
and throw it away" would still leave a type, a storage path and a lifetime question in the code;
"there is none" leaves nothing.

The phone does not need to strongly authenticate the PC here: it is the party *releasing* secrets,
and the QR on the PC's screen, scanned by hand, already establishes which machine that is. A
non-authoritative familiarity hint — "3rd pairing with a machine calling itself DESKTOP-LIBRARY-04"
— is worth showing, clearly marked as spoofable and granting nothing.

**The middle case resolves itself:** a machine used often but not owned should get its own keystore,
which needs no YubiKey — standalone password plus recovery key already exists as a tier. There are
two kinds of device, not three.

---

## 2026-09-01 — Automatic backup deferred; v1 ships a manual export of registry + recovery slot only

**Withdrawing "keystore backup is a mandatory feature".** Automatic backup raises questions that
cannot be answered offline — when to write, where, and how stale copies reconcile — and coheres
only once an online service owns them. The practical guarantee for v1 is the slot invariant: at
least two independent ways in.

**What to export has a real answer.** Registry-only is not restorable (archive keys are wrapped
under `KWK`, which needs the VMK, which needs a slot). Registry plus all slots is a full keystore
copy — the one artefact that must not get out. So: **registry plus the recovery slot alone.**
Restorable via the recovery key, **post-quantum safe** because the recovery slot is the hybrid one,
and useless to splice since the slot it carries cannot be opened without the recovery key.

An export must be verifiable before it is needed. An untested backup is a belief.

---

## 2026-09-01 — Android needs a three-tier fallback, each tier disclosed

StrongBox ECDH is not a given: `KeyAgreement` arrived with StrongBox version 100 / API 31, and
StrongBox implements only a subset of algorithms, varying by vendor, with key generation permitted
to fail when the hardware lacks support.

**StrongBox → TEE-backed Keystore → pure software**, with the tier stated at enrolment and at every
unlock, and the software tier labelled plainly as basic integrity and relatively weak protection.
Silently degrading while implying hardware backing would be worse than either honest outcome.

`phone-native` on Android is **unverified until tested on real hardware** and must not be scoped
into a release on the assumption that it works.

---

## 2026-09-01 — v1 scope written down in `SCOPE.md`

The design covers sync, phones and post-quantum migration; the code is zero lines. This log's own
assessment is that the likely failure is never shipping. `SCOPE.md` states what v1 ships, what it
explicitly does not, and the three things that must happen before the format is frozen — test
vectors for the non-standard KDF chain, fuzzing both parsers, and one external review.

---

## 2026-09-04 — Device binding: TPM wrapped blob, DPAPI machine scope as the floor

An identity key wrapped only under `KWK_identity` travels with the keystore file. Enrolled devices
bind it to the machine as well, so that **a copied keystore cannot reuse the identity**.

**No attestation.** Attestation proves to a *remote third party* that a key is hardware-held, and
costs an Endorsement Key, an attestation CA and privacy-CA machinery. The counterparty here is the
user's own phone, which the user has already aimed at a specific machine by scanning its screen.
The property needed is only non-exportability, which a plain non-exportable key provides.

**Wrapped blob, never a persistent handle.** `TPM2_Create` under the storage primary, keep
`TPM2B_PRIVATE` plus the public area in the keystore file, `TPM2_Load` transiently. This consumes
**no persistent TPM storage** — which answers the hygiene concern directly: persistent handles are
scarce, and an orphaned key left in some machine's TPM would have no cleanup path. Here the key
material is in our own file and deleting the keystore deletes it.

**DPAPI machine scope, not user scope.** User scope keeps its master key in `%APPDATA%`, inside the
user profile, so a profile backup or a synced user folder carries it along — losing precisely the
protection it was chosen for. Machine scope keeps it in `%WINDIR%\System32`. Its weakness (any
process on the machine can unwrap it) is already covered by per-request approval on the phone.

**Never on the unlock path.** A TPM is lost to a clear, a firmware reset, a board replacement, a
Windows reinstall. If any of those could brick the vault the design would be indefensible. On the
sync path the worst case is *re-pair*.

Verified rather than assumed: `github.com/google/go-tpm` v0.9.8 builds with `CGO_ENABLED=0` and
reached the TPM on the development machine (Intel PTT).

---

## 2026-09-04 — The binding tier is informational; it gates nothing

**Rejected: gating the approval-skip window on TPM/DPAPI/none.** The window is bound to a session
(see below), and a stolen identity cannot inherit a session's grant — so binding strength is simply
irrelevant to it.

Two facts settle where the tier does and does not matter:

| Threat | Unbound | DPAPI | TPM |
| --- | --- | --- | --- |
| Keystore copied elsewhere | ✗ | ✓ | ✓ |
| User storage synced or backed up | ✗ | ✓ | ✓ |
| Full disk image, offline | ✗ | ✗ | ✓ |
| Live malware as the user | ✗ | ✗ | ✗ |

**TPM's only advantage over DPAPI is the offline disk image** — a TPM stops a key being *extracted*,
not *used*, so malware on the machine just asks the TPM to use it. And **DPAPI is always available
on Windows**, so "unbound" never occurs there at all.

Therefore: show the tier once at pairing, record it in the pin record, gate nothing. What the tier
*would* have gated — may this device be remembered — is already decided by whether the machine has
a keystore, and the two lines coincide.

---

## 2026-09-04 — The approval-skip grant belongs to the session, not the device

The design's answer to a stolen device identity. An attacker holding the identity key can open a
**new** session; a new session carries **no grant**, so every request prompts on a phone whose owner
did not initiate it. The identity provides connectivity; authority is something the user granted
inside one session while looking at their phone.

**Resume skips the human, never the cryptography.** A reconnect is a full Noise KK handshake with
the pinned statics *plus* proof of the session's resumption secret — so the secret is not a bearer
token, and an attacker needs both. The fresh handshake also renews forward secrecy on every
reconnect. The resumption secret is memory-only, which converts the attack window from *any time
later* to *concurrently*. Ratchet it on each resume so a captured secret is single-use and a replay
becomes visible as a failure on the legitimate side.

**Never bind a session to an IP address** — IPv6 privacy extensions rotate, CGNAT shifts, phones
move between cellular and Wi-Fi. A session is a cryptographic object.

**A new session revokes any live grant** on that peer and says so on the phone, making an
attacker's connection loud rather than silent.

Windows: 60 minutes enrolled, 15 minutes temporary, **never pre-selected on a temporary session**.
The window ends on expiry, a new session, the session closing (app exit or workstation lock), or
explicit revocation. Deliberately *not* tied to the phone locking — people lock phones constantly,
and a window that died each time would be disabled rather than used carefully.

**The two conveniences must not compose.** A persistent pin is safe alone; an approval-skip window
is bounded alone; together they are an unattended grant that whoever sits down next inherits. On a
temporary session the skip must be chosen inside that session and never restored from a saved
preference — enforced in the protocol, not by a settings toggle.

---

## 2026-09-04 — Correcting the record: process DACLs are not a mitigation

**A previous suggestion in this conversation — harden the process with a restrictive DACL — was
wrong and is withdrawn.** An object's owner implicitly holds `WRITE_DAC`, so a same-user process
rewrites the DACL and proceeds; and `SetWindowsHookEx`-style injection never calls `OpenProcess`
at all. It would have blocked only an attacker who did not know to call `SetSecurityInfo` first.

**Worse than useless: it would have invited a false security argument.** A measure that looks like
protection but is not is more dangerous than its absence, because someone later builds on it.

**Windows provides no user-mode process isolation between programs of the same user, and none can
be constructed.** Real protection of that kind is a kernel driver using `ObRegisterCallbacks` —
what anti-malware does, unavailable to an ordinary application. The only architectural answer is a
separate SID via AppContainer, whose capability-gated file access is incompatible with an archive
manager built around opening files wherever the user points.

**Nothing in the design changes**, because `DESIGN.md` §2 already listed malware-as-the-user under
*does not defend against*. What changed is that the documents now say so explicitly, so the same
wrong turn is not taken again.

---

## 2026-09-04 — v1 targets Windows 10 and later

A substantial number of people still run Windows 10. Consequences: **TPM 2.0 cannot be assumed**
(mandatory only on Windows 11), so device binding treats it as an optional enhancement;
**DPAPI machine scope is the floor and must be implemented and tested**, not left as an unexercised
branch; and the newer WebAuthn APIs are unavailable, ruling out `prf-derived` slots there — which
are reserved and unused in v1 anyway.

---

## 2026-09-04 — Wording: "temporary device session", not "public computer"

Keeping keys off a particular machine is a legitimate preference and has nothing to do with who
else uses it. The UI language describes the *session*, not a judgement about the *computer*.

---

## Open

- **Automatic backup** — deferred; v1 ships manual export of registry + recovery slot only.
- Remaining items in the "Open" sections of `FORMAT.md` and `SYNC.md`.

---

## 2026-09-04 — File extensions: `.efd` for archives, `.eks` for the keystore

`.eks` reads as **E**nfold **K**ey **S**tore. Replaces the earlier `.enfold` / `.enfoldkey`, which
were simply long.

**Neither extension is load-bearing.** Both files start with magic bytes (`ENFOLDA\x01`,
`ENFOLDK\x01`) and identification uses those, never the filename — so a renamed file still opens
and a correctly-named impostor still fails. A collision is a shell annoyance, not a correctness
problem.

**Checked rather than assumed**, since short extensions collide: `.efd` is claimed by Parallels
Desktop and a few obscure formats; `.eks` by Empower, a niche BI product. **`.enf` was evaluated
and rejected as worse** — Finale (Enigma Notation Format), EndNote filters, EnCase Forensic and
Vicon Nexus all use it, and EndNote in particular is common on Windows.

**A considered objection, resolved:** brevity was argued to be worth less than legibility for the
keystore, since it is a single rarely-touched file whose loss is unrecoverable, and someone finding
`keystore.enfoldkey` in an old backup knows immediately what it is. The acronym answers that — the
name is not arbitrary, and it pairs with the product once seen. The asymmetry behind the objection
still holds and is worth keeping in mind: archive extensions are seen constantly and benefit from
being short, while the keystore's costs nothing either way.

---

## 2026-09-04 — KDF chain pinned by test vectors, confirmed by a clean-room implementation

`testdata/kdf-vectors.json` is generated by `tools/kdfvec` from fixed, recognisable inputs and
records every intermediate value, so a future implementation can be diffed stage by stage rather
than only at `IK`.

**Independence was the point.** A second implementation was written from `FORMAT.md` §3 and §3.3
plus `testdata/kdf-inputs.json` alone, with no access to the generator, and matched the reference
on all 63 values. The primitives beneath were separately checked against published vectors — HKDF
against RFC 5869 (including the zero-length-salt case R1 depends on), Argon2 against the reference
implementation's own CLI outputs — in `internal/kdf/primitives_kat_test.go`.

**What the exercise changed in the spec.** The clean-room implementer reported every point at which
it had to guess. It guessed right each time, but a guess is a guess, so those points are now rules:
R13 names which of the two salts `salt'` is built from and where the standalone password slot's
Argon2 parameters come from; R5 now pins X25519 output as the raw u-coordinate, not only P-256;
R12 names the wrapping key. §6.3 gained a note that **ML-KEM decapsulation with the wrong key does
not fail — it returns a different valid-looking key** (implicit rejection), so the AEAD is the
only place that error can ever surface.

**A generator bug worth remembering.** ML-KEM encapsulation is randomised. The first version of
the generator called `Encapsulate()` on every run, so regenerating produced fresh ciphertexts and
silently changed `K_k`, `pre` and `IK` for both hybrid slots — the vectors were not reproducible,
which is the one property a vector file must have. The two ciphertexts are now pinned constants
and everyone, the generator included, decapsulates them. Two consecutive runs are byte-identical.

**Not yet done:** a NIST ACVP known-answer check of `crypto/mlkem` itself, and a Python
implementation for cross-language coverage. Both were in flight and were stopped when their build
activity kept tripping the anti-malware product on the development machine (below).

---

## 2026-09-04 — Anti-malware false positives: a dev workaround, and why it must stay a dev workaround

Kaspersky's cloud heuristics flagged the Go **test binary** as
`VHO:Trojan-Downloader.Win32.Convagent.gen` and deleted it at link time, and Defender did the same
when Kaspersky was paused. Ordinary `go run` binaries from the same toolchain were untouched; the
trigger is the symbol table and DWARF in test binaries — a documented Go false positive.

**Development:** `GOTMPDIR` is pinned to a fixed directory and test binaries are built stripped
(`-ldflags=-s -w`, `scripts/test.ps1`). Stripping avoided the heuristic; a folder exclusion alone
did not, because the cloud verdict overrides it.

**Release: none of that applies, and it must not.** Users cannot be asked to whitelist software.
The answer is Authenticode signing and vendor false-positive submission, now recorded in
`SCOPE.md` as a prerequisite for the first release. The test-binary workaround is not a security
decision and confers no security property; it exists so `go test` runs on one machine.

---

## 2026-09-04 — Correction: stripping does not avoid the false positive; the exclusion never matched

**Two things in the previous entry were wrong.**

**Stripping symbols was observed being flagged.** The one run that survived coincided with
protection being toggled; the anti-malware log afterwards shows stripped test binaries deleted at
link time twice more. `-s -w` stays in `scripts/test.ps1` because it shrinks the trigger surface,
but it is not the fix and must not be described as one.

**The folder exclusion never matched, and the reason is worth knowing beyond this project.** The
Claude desktop app is MSIX-packaged, so every process it spawns — `go.exe` included — has writes
to `%LOCALAPPDATA%` silently redirected to `%LOCALAPPDATA%\Packages\Claude_pzs8sxrjxfjjc\LocalCache\Local\`.
The exclusion was added for the real path; the files were at the redirected one, which the
anti-malware product reported and which was easy to misread as the same directory. `GOTMPDIR` now
lives at `%USERPROFILE%\go\tmp`, outside AppData, where the real path and the visible path are the
same thing. The user spotted the path discrepancy in the log.

**Consequence for the product, not only the toolchain:** the keystore's default location is under
`%LOCALAPPDATA%`. A development build run from a Claude-spawned shell will write it to the
redirected location, invisible to the same binary launched normally. Recorded in `SCOPE.md`.

---

## 2026-09-04 — `GOTMPDIR` is `D:\MyPersonalProjects\go-tmp`

Supersedes the `%USERPROFILE%\go\tmp` location named in the previous entry. Both are outside
AppData and therefore free of the MSIX redirection; the workspace directory was chosen because it
is where the user will look for it, and because `GOTMPDIR` is a machine-wide Go setting, so the
name is deliberately project-neutral rather than `enfold-something`. `/go-tmp/` is also in
`.gitignore` in case it is ever pointed inside a repository.

---

## 2026-09-04 — `crypto/mlkem` ML-KEM-1024 verified against NIST ACVP; pre-freeze item 1 closed

Go 1.26's standard-library ML-KEM-1024 was checked against the NIST ACVP-Server FIPS 203 vectors
(`gen-val/json-files/ML-KEM-keyGen-FIPS203` at commit `15c0f3de`, sha256 `d7a62a2c…`;
`ML-KEM-encapDecap-FIPS203` at `ad33b3d9`, sha256 `a556952c…`; parameter set confirmed
ML-KEM-1024 in every group header):

| Operation | Cases | Result |
| --- | --- | --- |
| keyGen, seed → `ek` (public API) | 25 | pass |
| keyGen, seed → full 3168-byte `dk` incl. secret vector (stdlib internal hook) | 25 | pass |
| decapsulation, valid ciphertext (accept branch) | 5 | pass |
| decapsulation, modified ciphertext (**implicit-rejection branch**, `k = SHAKE256(z ‖ c)`) | 5 | pass — the rejection output was also computed independently in Python |
| encapsulation, derandomised | 25 | pass |
| determinism across two processes; rejection of seed lengths 0/32/63/65/96 | — | pass |
| **negative control**: one hex digit flipped in each KAT file | — | exactly the expected failures, so the comparisons are not vacuous |

**Two things learned.** ACVP ships only the *expanded* 3168-byte `dk` for decapsulation cases,
which the public API cannot load — it takes the 64-byte seed — so full decapsulation coverage
needed a `go test -overlay` into the stdlib package to reach the internal constructor. That route
is too fragile to keep. And the earlier assumption that encapsulation cannot be KAT-checked was
out of date: **Go 1.26 exports `crypto/mlkem/mlkemtest.Encapsulate1024(ek, random)`**, a
derandomised variant, so encapsulation *is* pinned.

**In the repository:** `testdata/mlkem-acvp-subset.json` (2 keyGen + 2 encapsulation cases, with
provenance) and `internal/kdf/mlkem_kat_test.go`, public API only. The full run and the overlay
test live under `D:\MyPersonalProjects\go-tmp\mlkem-kat\` and are reproducible from the notes
there.

**With this, SCOPE.md pre-freeze item 1 is complete on both axes:** every primitive in the chain
(HKDF, Argon2id, ML-KEM-1024; X25519, P-256 ECDH, AES-GCM and HMAC being stdlib primitives with
no project-specific configuration) is checked against a published authority, and the composition
is checked against a clean-room implementation.

---

## 2026-09-04 — UI layer: Wails v3; destroy-on-close-to-tray as the provisional default

**Trigger.** The user's Task Manager, the same day: two Electron chat applications idling at
1,415 MB (10 processes) and 1,000 MB (15 processes). Their constraint: an idle footprint around
100 MB is acceptable if the interface is good enough; 1 GB+ before the program has done anything
is not. That matters more here than for most applications, because this one is designed to sit
in the tray for hours (§10 session cache) — the UI baseline is a standing cost, unlike Argon2id's
512 MB–1 GB, which is transient and returned after unlock.

**A gap in this log.** The 2026-08-31 entry chose Go and named Wails v2 without recording that
Wails renders the UI as HTML in WebView2 — a web UI, which the user had objected to at the very
start of the project ("the most criticised way to build a Windows application"). That objection
was never answered in writing. It is answered below, by measurement rather than argument.

**Measured on the development machine** (Windows 11 26200, Go 1.26, every build
`CGO_ENABLED=0`, WebView2 runtime 152): each candidate as a throwaway shell, launched, left alone,
and the *private working set* summed over the whole descendant process tree — the figure Task
Manager's Memory column shows. Screenshots were reviewed by the user.

| Route | Shell content | Procs | Private WS |
| --- | --- | ---: | ---: |
| `lxn/walk` — native Win32 common controls | TreeView + virtual ListView, 5000 rows + tray icon | 1 | 4.1 MB |
| Gio v0.10.2 — self-drawn, Direct3D 11 | virtual list, 5000 rows | 1 | 75.7 MB |
| Wails v2.15.0, window visible | stock greeting page | 7 | 108.4 MB |
| Wails v2.15.0, window **hidden** 25 s | same | 7 | 106.7 MB |
| Wails v3.0.0-beta.16, window visible | stock greeting page | 7 | 127.3 MB |
| Wails v3.0.0-beta.16, window **closed**, tray only | — | 1 | **6.8 MB** |
| Wails v3.0.0-beta.16, window recreated from the tray | stock page | 7 | 130.2 MB |
| Wails v3.0.0-beta.16, closed again | — | 1 | 9.0 MB |

Two lines decide it. Hiding a Wails v2 window releases nothing — the WebView2 process group
stays resident, and v2 offers no way to destroy it short of quitting. Closing a Wails v3 window
destroys the group entirely and the process idles as a single Go process at WinRAR's size
(WinRAR idles at 5.4 MB on the same machine); recreating the window from the tray took 0.2 s
warm. The v3 probe also confirmed that a zero-window application keeps running with only a tray
icon (`WindowsOptions.DisableQuitOnLastWindowClosed`) and that close → recreate → close works
without incident. Probe sources, logs and the full research digest with sources are under
`D:\MyPersonalProjects\go-tmp\ui-probe\` (`RESULTS.md`, `research-dump.txt`), outside the
repository because they drag in three UI toolkits' dependencies.

**What the research established** (WebView2 claims adversarially verified against the live
sources; the toolkit claims spot-checked against the GitHub API):

- The WebView2 process group — one browser process, at least one renderer, GPU and utility
  processes — is an architectural floor, not a tunable: renderers cannot be shared because every
  WebView2 frame is DevTools-attached, and `--single-process` is "actively unsupported" per
  Microsoft. `TrySuspend` and `MemoryUsageTargetLevel` are best-effort and renderer-only. **Only
  `Close` reaches zero**, at a cold-start cost on re-show. The measurements match this exactly.
- `lxn/walk` upstream has been frozen since 2021-01-12 and has never had a release. The live
  lineage is **`github.com/tailscale/walk`** (+ `tailscale/win`): maintained by Tailscale
  engineers (commits 2026-07-02), used by Tailscale's own Windows client, CGO-free (the cgo
  message loop was deleted), with a virtual-mode `TableView`, `TreeView`, `WM_DROPFILES`,
  `NotifyIcon` with runtime icon changes and per-monitor-v2 DPI. Pseudo-versions only; the API
  has drifted from upstream.
- Gio has no file drop from Explorer (ticket open since 2020), no tray, no tree widget, and is
  system-DPI-aware only. Fyne needs a C compiler on Windows. `windigo` is single-maintainer,
  v0.x with a mid-2025 rewrite, no virtual list and no tray abstraction.
- Wails v3 has been in beta since 2026-08-02 after two and a half years of alpha; betas are cut
  nightly; the project calls the desktop API stable, says teams run it in production, and still
  calls v2 "the current stable release". v3's WebView2 binding is vendored in-tree and pure Go,
  so the whole stack stays `CGO_ENABLED=0` (confirmed with `go version -m` on the probe binary).
  File drop from Explorer, tray icon changes, click handlers and per-monitor DPI are all present.
- Windows 10: the WebView2 Evergreen runtime was rolled out to 1803+ Home/Pro in 2022–2023 and
  is installed by Microsoft 365 Apps since 2021, but Microsoft says "a small number" of Windows
  10 devices still lack it. Edge/WebView2 updates on Windows 10 22H2 are committed until at
  least October 2028 without ESU.

**Decision: Wails v3.** Pin a specific beta tag in `go.mod`; do not track nightly. The
application is a tray-resident process that creates its window on demand. The session cache
(KWK in `memguard`) lives in the Go process and is untouched by any of this; a user reopening
the window within the session timeout does not re-authenticate.

**Provisional, marked pending by the user: destroy on close-to-tray.** The window is destroyed
rather than hidden when it closes, which is what makes the 7–9 MB idle figure real. This stays
if reopening the *real* interface shows no noticeable delay, stutter or state loss; if it does,
the window is hidden instead and ~130 MB resident is accepted — in the user's words, a
trade-off, and the resident figure is not unacceptable. The v3 choice holds either way, since
v2 could not offer the option at all. Listed in SCOPE.md under "Deliberately unresolved".

**Why a web UI is now acceptable, against the original objection.** The objection to "web for
Windows" has three parts. Two are avoided: no bundled browser engine (the system WebView2 is
used; the binary is ~10 MB) and no Electron-class memory (the floor is ~130 MB with a window
open, and 7–9 MB idle in the tray if destroy stays, both measured). The third — controls that
are not native Windows controls — is accepted on purpose: Win32 common controls have no official
dark mode (7-Zip has none; WinRAR gained it only in 7.x), the user is a web developer and can
build and judge the interface directly, and the user's stated tolerance is ~100 MB *if the
interface is good*, which is exactly the trade a web UI makes.

**Rejected.** Wails v2 (cannot release the WebView; single window; no tray). Gio (75 MB, neither
native-looking nor web-flexible, missing file drop and tray). Fyne (CGO). windigo (API churn,
gaps). `lxn/walk` as such (frozen). **`tailscale/walk` is retained as the fallback**: the Go core
does not know which UI sits on top of it, so switching costs only the UI layer, and its 4 MB /
native-controls profile is the right answer if the WebView2 dependency or the ~130 MB open-window
baseline ever becomes unacceptable.

**Risks recorded.** v3 is beta software with nightly tags — mitigated by pinning, a thin UI layer,
and the walk fallback. The WebView2 runtime is a deployment dependency: the installer must check
the `pv` registry value and run Microsoft's ~2 MB bootstrapper when absent (SCOPE.md). Reopening
a destroyed window is a cold start of the WebView2 process group — 0.2 s measured warm with the
stock page; the real interface and a cold disk cache will cost more, which is precisely what the
pending decision above will be judged on.

**A new trap, discovered while looking at this.** WebView2 keeps a disk cache in its user-data
folder. Anything served to the WebView over loopback — the media-preview stream in SCOPE.md —
would be written to disk *decrypted* by the browser engine unless the response forbids it.
Recorded as DESIGN.md trap #13: preview responses carry `Cache-Control: no-store`, and the
WebView2 profile runs with caching disabled or in-private where the framework exposes it. If
destroy-on-close stays, it has a security side effect too: the renderer's copy of whatever
decrypted index data was on screen goes with it.

**Toolchain now installed** on the development machine: `wails3` CLI v3.0.0-beta.16 (also `wails`
v2.15.0 and `rsrc`, used only for the probes), Node 24.13 / npm 11.9.

---

## 2026-09-04 — Three questions before code: device identity, AppContainer, one key in slot 9d

Raised by the user just before implementation was to start. Two were answered from the existing
design plus verification; the third produced measurements on real hardware and a short list of
things to settle before the hardware-slot code is written. Research was run as Sonnet finders
with Opus verifiers (every claim re-fetched; two refuted on citation only); the local checks and
the YubiKey probes are reproducible from `D:\MyPersonalProjects\go-tmp\ui-probe\actest.ps1` and
`D:\MyPersonalProjects\go-tmp\piv-probe\` (`RESULTS.md`, `research2-dump.txt`).

### 1. "Device identity must persist, but we cannot write persistent keys into the TPM"

Already how `SYNC.md` §3.1 works, and confirmed as the same model Windows uses itself. The
identity key is created under the TPM's storage root key and comes back as a wrapped blob that
lives **in our keystore file**; it is loaded transiently to use and consumes no persistent TPM
storage. Windows' Platform Crypto Provider does exactly this (`.PCPKEY` blobs on disk, keys
loaded into the TPM on demand). The identity is persistent; nothing is written into the TPM. What
is lost on TPM clear, reinstall or board swap is the blob's usability, which §3.1 already handles
by re-pairing, never on the unlock path.

Two additions from the discussion: **a TTL on trust, distinct from identity** (recorded in
`SYNC.md` §8 — pin records could expire and be renewed by a re-confirmation from the phone); and
the unverified point that Microsoft documents nowhere whether the TPM 2.0 storage hierarchy is
left with empty authorization for applications. Practical consequence for later: prefer the PCP
KSP through `ncrypt.dll` (Microsoft's supported path, pure syscalls) or test go-tpm directly on
this machine (TPM 2.0 present, "Ready for storage"). Post-v1 either way.

### 2. "AppContainer isolates memory and AppData between apps of the same user"

**No — and the direction of the mistake matters.** Measured on the development machine: an
unelevated PowerShell running as the user opened all 11 running AppContainer processes (WebView2
renderers, SearchHost, ShellExperienceHost, LockApp, …) for `PROCESS_VM_READ` and read their
image headers; the ACL of a Packages isolated-storage folder grants the user `(F)`. Microsoft's
own words, verified: the integrity mechanism restricts lower-integrity subjects only, "preventing
information disclosure is not a goal", and it "is not intended as an application sandbox" —
AppContainer protects the system from the app. So it cannot replace device binding either, and
could not even in principle: device binding defends against the keystore being copied to another
machine, which no in-machine isolation addresses.

What the survey found instead, all verified against Microsoft Learn:

- **VBS enclaves** are the one mechanism Microsoft frames as protecting an app's secrets from a
  higher-privilege attacker on the same machine. Third parties can use them since Windows 11
  26100.2314, but the enclave must be MSVC-built against the enclave CRT and signed through
  Trusted Signing with enclave EKUs. Not reachable from Go. **PPL** is anti-malware-only (ELAM).
- **DPAPI does not isolate apps of the same user** — Microsoft: "all applications running under
  the same user can access any protected data that they know about" — and `LOCAL_MACHINE`
  scope gives "no real protection" on a workstation. `SYNC.md` §3.1's choice of machine scope
  already rests on the phone approving every request, not on DPAPI as a boundary. Also noted:
  the DPAPI prompt-struct flow is deprecated for removal in February 2027; the design never
  used it.
- What AppContainer *is* good for here: **containing our own parser.** An archive is untrusted
  input; a parser compromise inside an AppContainer child process cannot reach the network or
  the user's files. Recorded in `SCOPE.md` as a v2 candidate next to fuzzing.
- A partial mitigation that is real: holding the keys in a **service under a different account**
  would turn "unlocked = everything, forever" into "unlocked = what the attacker can make the
  service do while the session lasts". Deferred; noted in `DESIGN.md` §2.

`DESIGN.md` §2 previously called an AppContainer "the only architectural answer"; that sentence
was wrong and is corrected.

### 3. "Slot 9d holds one key — reuse across keystores? existing key? overwrite?"

**Reuse across keystores is the design, not an exception.** Every keystore stores its own
ephemeral `epk` and derives from ECDH against the same 9d private key; the token needs one key
for any number of keystores, as it does for any number of encrypted e-mails. Costs: `slot_pubkey`
is a cross-keystore linkable identifier; losing the token affects every keystore; rotating the
hardware key means re-enrolling in each.

**Measured on the user's YubiKey (firmware 5.7.4)** with a throwaway probe against slot 9d only;
the user typed every PIN into the probe's own prompt, never into the conversation:

| Fact | Measurement |
| --- | --- |
| Existing-key discovery | GET METADATA (firmware ≥ 5.3) gives algorithm, PIN/touch policy, origin and public key for every slot with no PIN, no touch, no certificate |
| Management key | Not the default: AES-256 (piv-go's 24-byte default was rejected with "expected 32"); the PIN-protected key in the PRINTED object worked |
| Generate P-256 in 9d, PIN once / touch always | 645 ms; attestation certificate available from F9 |
| ECDH on the token vs `crypto/ecdh` | identical in every round; 1.7–2.7 s including the human touch |
| **PIN-once state after our process exits** | **persists** — a later process did two ECDH rounds with no PIN |
| Why it later disappears | **Windows powers the card down 10.03 s after the last disconnect** (`SCardGetStatusChange` shows `UNPOWERED`); a VERIFY followed by idle → state gone at reconnect |
| Explicit `SCardDisconnect(SCARD_RESET_CARD)` | clears the state immediately; piv-go only ever uses `LEAVE_CARD` and `SHARE_EXCLUSIVE` |
| piv-go v2.6.0 | has GET METADATA, AES management keys, PIN-protected management key, attestation, retired slots; **lacks MOVE/DELETE KEY (0xF6)** and any reset |

**Verified from Yubico documentation** (firmware 5.7.4 tech manual, YubiKey SDK manual, ykman
docs): move/delete need 5.7.4 (yubico-piv-tool says 5.7.0 — treat 5.7.4 as the floor); GET
METADATA needs 5.3; retired slots 82–95 exist since 4.0 and accept generation; **PIN and touch
policy are fixed at generation**; defaults PIN 123456 / PUK 12345678 / management key
`0102…08` (3DES ≤ 5.6, AES-192 ≥ 5.7); retries 3/3; a blocked PUK has no unblock and forces a
PIV reset that wipes every slot; 5.7+ has PIN complexity that **rejects 123456 outright on the
Enhanced PIN series** and Unicode PINs counted in code points on an 8-byte wire field; the Bio
Multi-protocol Edition shares one PIN between FIDO2 and PIV with the PUK disabled; the Security
Key series and the Bio FIDO Edition have no PIV; FIPS keys need an 8-character PIN, forbid PIN
policy "never" and (140-3) 3DES management keys, and allow P-256; metadata's `origin` is
self-reported while the F9 attestation is signed; PIV works over NFC with touch inside 15 s;
firmware 5.8 changes nothing in PIV.

**Settled now** (small, and independent of the open policy):

- **Never overwrite an occupied slot by default.** If 9d holds a P-256 key with acceptable
  policies, reuse it and say so; if it holds RSA, P-384, a key with `touch=never`, or a key whose
  public key cannot be read (firmware < 5.3 without a certificate), generate ours in a retired
  slot 82–95 instead. Overwriting is an explicit, named, second-confirmed action on one slot.
- **Never call PIV reset**, and never probe with the default PIN. Show retries before asking.
- **Management key flow:** PIN-protected key first, then ask the user for theirs; if the default
  works, warn. Read the 9b algorithm from metadata (FIPS 140-3 keys refuse 3DES).
- **Rotation of the hardware key cannot depend on MOVE KEY** (piv-go lacks it): the new key goes
  into a fresh slot, keystores are re-wrapped, the old slot stays until the user deletes it with
  ykman. `DESIGN.md`'s earlier "retired slots hold superseded keys" wording is superseded by this.
- **UI order: PIN, then touch.** The token asks for the touch only after the PIN is accepted and
  the user is otherwise left waiting; recorded in `DESIGN.md` §10.

**Open, deliberately** (`SCOPE.md`, "Deliberately unresolved"): the PIN policy and token session
semantics — how long a verification stands, whether every operation needs a touch, whether the
app holds the exclusive connection for the session (which locks every other process out of the
card) or resets on every disconnect (which closes the 10 s window). The user asked for these to be
decided on the unlock UX once it exists, not on paper. Also open: **a `piv_slot` (u8) and
`token_serial` (u32) field in the hardware slot record**, needed if our key may live outside 9d
and useful for matching the inserted token before prompting; proposed, not yet added to
`FORMAT.md`. The format is not frozen, so the cost is the same now or later, as long as it lands
before the hardware-slot code.

**State left on the user's token:** slot 9d now holds the probe's P-256 key (no certificate,
invisible to Windows' smart-card stack). It stays until the user deletes it (`ykman piv keys
delete 9d`, firmware 5.7.4) or the product replaces it.

---

## 2026-09-04 — Decided: least privilege over a service split; dual-signed identity; PIN session deferred

The user's rulings on the three questions above, after the assessment.

**1. No service split. Least privilege.** The only Windows mechanism that isolates one user's
programs from each other is a different account, which for us means the key-holding core running
as a Windows service — and that means asking for administrator rights at install. Rejected: the
application does not ask for rights it does not need, and the same-user limitation is accepted as
Windows' own (`DESIGN.md` §2 now says so). What remains of the idea is free: the core/UI
boundary is message-shaped from the first line of code, with `KWK` and session state on the
core side only, so the option is not foreclosed.

**2. Identity: a device key *and* a keystore-resident key, co-signing.** The proposal to move the
identity out of the keystore into device-local storage as a single key was not adopted. The user's
model: the keystore keeps its own key — never synchronised, allowed into a full *local* backup
alongside the slots, useless off this machine because it is TPM/DPAPI-wrapped — and that key
signs together with the device identity to prove **"this keystore on this computer"**. The
reasoning is that trusting a device identity and then shipping the whole keystore to it is a
persistent, high-trust state, and a second factor bound to the keystore itself is worth its cost.
Trust carries a TTL and a level separate from identity, and expiry means the full pairing
ceremony. Direction only; the details are designed together with the sync feature
(`SYNC.md` §8).

**3. PIN session: the boundary is user participation, not session length.** The user's precise
formulation: a touch per operation *instead of* a PIN per operation is acceptable, and the card's
PIN-verified state need not expire at once — **what must never happen is the card releasing a key
with no user involved, turning it into an oracle for malware.** Touch policy *always* is that
guarantee, and it holds regardless of how long the PIN state lives; the 10 s power-down is
therefore a nuisance that forces re-entering the PIN, not a safety mechanism, and the earlier
"unsustainable" wording overstated it. The concrete scheme — hold the exclusive connection,
reset on release, re-prompt on power-down, or something else — is deferred until the unlock UX
exists (`SCOPE.md`).

**Implementation starts now**, bottom-up as agreed: `internal/format` (keystore and archive
codecs with fuzz targets), then `internal/kdf`, `internal/stream`, PIV, UI last. The hardware
slot record is implemented as specified today; the proposed `piv_slot` / `token_serial` fields
stay an open item and cost the same to add any time before the format is frozen.

---

## 2026-09-04 — `internal/format` landed; what the first review found

The package encodes and decodes both file types per `FORMAT.md`, with a fuzz target per decoder.
Writing it pinned five places the prose left open (`FORMAT.md` §3.4, R14–R18). A three-lens
review — specification conformance, parser robustness under hostile input, Go quality; Opus,
process kept out of the main context — then found what a first draft finds, and the fixes pinned
three more (R19–R21). The ones worth remembering:

- **A byte inside the AAD range that the AAD did not cover.** The decoder discarded `key_source`
  for software slots and the encoder wrote zero, so the AAD — computed from the struct — no
  longer matched the bytes on disk for exactly one byte, and that byte could be changed without
  an authentication failure. The reviewer found it by flipping every byte of a record and asking
  whether the recomputed AAD moved. That probe is now a permanent test, and decoding is
  canonical by rule (R21): every accepted byte is represented, and the fuzz targets assert
  byte-exact round trips.
- **`slot_state = 0` short-circuited every check**, so an unknown type, curve or flag rode in on
  an "empty" record. Empty records must now be entirely zero.
- **Three fuzz targets could never pass their own checksum**, so they only ever exercised the
  reject path. They now let the fuzzer own the body and add the checksum themselves.
- **No upper bounds** on `registry_len`, `index_len` or `freemap_len`, and chunk arithmetic that
  wrapped near 2^64 (R19). **No rules for file names**, so `../x` decoded cleanly (R20).
- Smaller: `ErrTruncated` and `ErrTrailing` were not `ErrInvalid` and carried no offset; the
  superblock pickers returned a bare int and swallowed the damaged copy's error; `pack_id` was
  round-tripped instead of treated as reserved; duplicate KIDs were accepted; a size assertion
  discarded its error.

Nothing found was a wire-layout defect — both the conformance and the quality reviewer checked
every field table against the encoders and found none — which is the part of the format that
would have been expensive to fix later.

---

## 2026-09-04 — `internal/kdf` landed; a reviewer found the missing Argon2 ceiling by detonating it

The package implements every derivation of `FORMAT.md` §3 and §3.3 — hardware slot with and
without the entangled password, both hybrid software slots end to end (seeds, key pairs, offline
wrap, unlock, the §6.3 verifier), the recovery-key digit encoding, the subordinate keys below
the VMK and the archive key, and the AES-256-GCM wraps of the VMK and of 32-byte keys. All 63
pinned values in `testdata/kdf-vectors.json` reproduce, including the 512 MiB Argon2id anchor;
`tools/kdfvec` stays as the independent reference that produced them. Three more rules were
pinned on the way (`FORMAT.md` R22–R24): the AADs for the three key wraps, tolerant recovery-key
input, and Argon2id parameter bounds.

**The incident.** The three-lens review workflow that had worked for `internal/format` was run
again. The cryptographic-misuse reviewer was asked "who bounds `argon2_m` — is a hostile slot
record a denial of service?", and answered by writing a probe that called Argon2id with
`m = 0xFFFFFFFF` KiB — 4 TiB — and running it. It reached 4.8 GB resident before the machine
froze; Claude Code itself died with `0xC0000409`, and the user rebooted. The finding was real:
`format.SlotRecord.Validate` enforced only the lower bounds, so a record could demand any
amount of memory *before* anything was authenticated (the parameters are in the AAD, but the
AAD is checked only after Argon2id has run). Now R24: `m` ≤ 2 GiB, `t` ≤ 32, `p` ≤ 32, checked by
the format layer on read and again by `kdf.Argon2Params.Validate` before any derivation; slots
that do not run Argon2id carry all three as zero.

The reviewers never delivered their reports — the process died under them — but their scratch
work showed what they were testing, and each of those probes became a fix: the VMK wrap took a
caller-supplied nonce, so a rotation that kept the record's old nonce under an unchanged IK
would have been textbook GCM nonce reuse — **wraps now draw their own nonce and return it**;
`salt` and `slot_salt` were both bare `[32]byte`, so R13's confusion was one typo away —
**they are distinct types now**; the exported HKDF and Argon2id could panic on absurd
arguments — **unexported, reachable only through validated paths**; the subordinate-key
derivations took `[]byte` and accepted a 7-byte "VMK" — **fixed-size secrets are arrays now**;
`ParseRecoveryDigits` rejected the en dashes and ideographic spaces a document paste carries —
**any Unicode space or dash is ignored (R23)**; and every output key in the vector file is now
asserted, not most of them.

**The rule that comes out of it**, recorded in the working memory as well as here: an agent that
may execute code is told, in its prompt, never to run a demonstration above 256 MiB or 30 s,
never to fuzz or benchmark, to run test suites with `-short`, and to prove denial-of-service
claims from the code and the library source. The follow-up review of this package ran under
those limits — and found the most important thing in this entry.

**A design gap, one layer before the code that would have had it.** VMK rotation re-wraps the
new VMK into every slot using the public keys *stored in the slot region*, with no credential
present — the property `DECISIONS.md` 2026-08-31 chose asymmetric slots for. The slot region is
checksummed, not authenticated, and a record's AAD is verified only when that slot unlocks the
vault. So an attacker with write access to the keystore file substitutes their own
`slot_pubkey`/`mlkem_ek` into, say, the recovery slot, and the next rotation — pre-selected on
every slot change — hands them the new VMK. Splicing and Argon2 downgrade had been analysed;
public-key substitution had not, by anyone, across two months of design and two reviews.
**Fix (`FORMAT.md` R25, `DESIGN.md` trap 15): the registry plaintext carries a SHA-256 of the
slot region as written**, authenticated by the registry AEAD under the Metadata key, which is
available exactly when a rotation runs. The reader verifies it after every unlock; a mismatch is
reported as slot-region tampering and blocks every rotation, re-wrap and slot mutation. It also
promotes the §6.2 splice from "caught after the next rotation" to "caught at the next unlock".
Smaller findings from the same pass, all fixed: recovery-key parse errors echoed five correct
digits of key material; `HardwarePre` inferred "no password" from a nil slice against R4's
explicit rule, so a skipped prompt could degrade to the token-only derivation — split into
`HardwarePreToken` and `HardwarePreEntangled`; two HKDF outputs left unzeroed; a comment that
claimed the X25519 ephemeral was wiped when `crypto/ecdh` offers no way to; Argon2 bounded in
memory but not work (R24 now caps `m × t`); and P-256 public keys on a slot record were never
checked to be on the curve — they are now, at parse time.

---

## 2026-09-05 — Compression knobs, and two RAR features promoted to 1.1

The user asked what zstd offers against RAR's dials (dictionary size, volumes, speed) and what a
recovery record is actually worth. Checked against the library we will use, not the reference
implementation: `klauspost/compress` v1.19.2, the only CGO-free zstd in Go.

**What we can actually expose.** Four speed presets (Fastest ≈ zstd 1–2, Default ≈ 3, Better ≈
7–8 at 2–3× the CPU, Best), not 22 levels. A match window — what RAR calls "dictionary size" —
from 1 KiB to 512 MiB, power of two, default 4–8 MiB by level; bigger costs memory on both sides
and time on the writer. Real dictionaries for many small files, built by `BuildDict` from
samples the caller picks (the library does not do COVER training). Block-level concurrency
inside a stream. Padding to a multiple of n bytes, which blunts the compressed-size side channel.
And on the decoder, the two limits that matter for untrusted input: `WithDecoderMaxWindow` and
`WithDecoderMaxMemory` — recorded as `DESIGN.md` trap 16, to be applied when the compression
layer is written; nothing decodes zstd yet.

**What does not map.** Solid compression: incompatible with per-file DEKs and in-place editing,
by design; the substitute for many small files is the trained dictionary now and small-file
packs later. Random access inside a compressed file: none, which SCOPE already accepted by
rejecting seekable zstd — video is stored raw, and the STREAM chunks give random access there.

**Volumes → committed for 1.1.** The user's ruling: large archives must be transferable and
backable-up online, so volumes are not optional; 1.0 can ship without them, 1.1 cannot. They
will be an export form — split bytes with per-part headers and hashes, immutable, reassembled by
concatenation — so the live format needs nothing now. `SCOPE.md` carries the plan.

**Recovery record → committed for 1.1, form and default open.** What was verified about RAR:
RAR5's record is Reed–Solomon, sized as a percentage (3% when not specified, at most 100%), and
"N% recovery record can repair up to N% of continuously damaged data" while handling scattered
damage far better than RAR4; repair is an explicit *Repair* command that writes
`fixed.<name>.rar`, never something extraction does on its own; an archive with no record can at
best recover its undamaged files. That matches the user's experience that damaged RARs simply
fail: the record is opt-in and repair is a separate step most people never run. For us the
design falls out cleanly: parity over **ciphertext**, so repair is keyless; damage location is
already exact because every 64 KiB chunk carries a GCM tag; overhead is the chosen fraction; and
it lives beside the archive (sidecar, or per volume) so the live format is untouched. The
library would be `klauspost/reedsolomon`, pure Go with assembly, same author as our zstd.

---

## 2026-09-05 — internal/stream: the STREAM layer, R26, and an EOF that had to be earned

**What landed.** `internal/stream`: `Writer` and `Reader` for §12's chunked AES-256-GCM, built on
`format.ChunkNonce`/`ChunkAAD`, with `PlaintextLen` as the exact inverse of `format.RawStoredSize`.
The Writer buffers one chunk and seals it only once it knows whether more follows, so the blob
never depends on how the caller split its writes, and a plaintext that is a multiple of 64 KiB
ends in a full chunk marked final. The Reader takes an `io.ReaderAt` and the blob's length and
implements `io.ReadSeeker`, which is what `http.ServeContent` needs for the loopback preview
server; a seek costs at most one re-decrypted chunk.

**Length-driven, not trial-driven.** age's reader learns which chunk is final by reading ahead to
EOF and, for a full last chunk, by trying the non-final nonce and then the final one. We have
something age does not: `stored_size` in an index the archive layer has already authenticated.
So the Reader derives the framing from the length, refuses any length that no canonical encoding
produces — including the "full chunk, then an empty final chunk" that age v1.0.0 emitted — and
never opens a chunk under two nonces. The final flag stays as the independent check: a blob cut
at a chunk boundary has a perfectly canonical length and is caught only because its last chunk
was sealed non-final. Pinned as **R26**. The counter bound of 2^32 chunks turns out to be exactly
R19's 2^48 bytes and NIST SP 800-38D's invocation limit — a coincidence worth writing down, not a
design.

**The bug the tests found first.** An empty file is one empty final chunk: 16 bytes of tag and
nothing else. The first Reader never opened it — with nothing to return, `Read` reported EOF
without touching the chunk, so any 16 bytes were an "authentic" empty file. Harmless for
confidentiality, wrong in principle, and a crack in the "everything authenticates" story. The fix
is an invariant, not a special case: **`io.EOF` is only ever returned after the final chunk has
opened**, which also covers a Seek past the end. `TestEOFAuthenticatesFinalChunk` pins it.

**Errors are not sticky in the Reader.** Each Read decides from the position; a chunk that failed
fails again. That lets a salvage tool seek around a damaged chunk, and it is what
`ServeContent`'s sniff-then-rewind needs. The cost lands on the caller: an error after 300 KiB of
authentic plaintext means "discard what you built", written down as `DESIGN.md` trap 17 —
extraction goes through a temporary file and a rename.

**Review.** Three Opus reviewers (spec conformance / hostile input / Go quality and crypto
misuse), 21 findings, one adversarial verifier per finding: 8 confirmed, all minor or nit, 11
refuted. Fixed: §11's `orig_size` row still said the plaintext length tells the reader which
chunk is final — false for compressed files, where the blob covers compressed bytes, and the one
finding that could have misled the archive layer; the §12 bullet "the last chunk is short" and a
`DESIGN.md` bullet from before R26 saying the same; a hostile `io.ReaderAt` returning a negative
count was treated as a full read (fail-closed regardless, since stale bytes cannot authenticate,
but now `ErrTruncated`); the chunk-count formula lived in two places with the Reader's slice
bounds depending on both agreeing; `TestSeek` would have panicked rather than failed on a
past-the-end draw the seed never produced; a fuzz seed built on a zero `testing.T`. Also fixed
from the read-through: `DESIGN.md` §8 still said "big-endian" — `FORMAT.md` §1 has said
little-endian since the byte-order decision, and the code was already right. Verified in GOROOT
while checking a refuted finding: `ServeContent` answers a multi-range request from a goroutine
of its own that can outlive the handler, so the preview layer must not Close the Reader on
handler return; noted on the type for when that layer is written.

**Not built, on purpose.** No unknown-length mode: every blob's length is in the index, and a
reader that trusts the frame to say where it ends is what trap 16 warns about for zstd. No
`ReadAt` on the Reader: the one-chunk cache is not safe for parallel calls, and a preview server
that wants concurrency opens one Reader per request.

---

## 2026-09-05 — internal/compress: the zstd layer, R27, and a window bounded by the record

**What landed.** `internal/compress`: `Params` (four presets, window, dictionary, concurrency,
padding), `Writer` and `Reader` reusable through `Reset`, `Probe` for DESIGN §9's sampling policy,
and `BuildDict`/`DictID`. Library: `klauspost/compress` **v1.20.0**, not the v1.19.2 the docs had
named: the zstd Go sources are identical between the two, only regenerated assembly differs, and
1.19.2 carries three dictionary fixes (BuildDict offsets, zero-literal corpora, a registered
dictionary dropped when decoding past the window) that this layer needs. Verified by diffing the
two module trees, not from release notes. `format.Index` gained the dictionary bound and checks.

**The reader is held to the record (R27).** Before decoding a byte it parses the frame header with
the library's `zstd.Header` and checks it against the index: dictionary ID against `storage`,
declared content size against `orig_size`, window against a limit derived from `orig_size`. It
hands the decoder exactly one frame — a block-header walker finds the end without decompressing —
and afterwards accepts only skippable padding frames. Output must be exactly `orig_size` bytes.
Every limit comes from the index or from a constant; nothing in the frame sizes an allocation.

**Trap 16 was wrong as written, and the fix is better than the doc's intent.** The trap said to set
the library's `WithDecoderMaxMemory` to `orig_size`. The review checked: in streaming mode that
option is a *window* cap, not an output cap, and since every streaming header's window is the
power of two *above* the content, the prescription would reject every frame this program writes —
an implementer following the doc would have shipped green tests and unreadable archives. What
actually bounds the decoder's allocation by the record is a rule the reviewers proposed and the
writer already satisfies: **a frame's window may not exceed the smallest power of two above
`orig_size`** — content cannot reference further back than it is long, and the library's own
header window for a declared size is exactly that. Consequences, all pinned in R27: the writer
always declares the size (there is no unknown-length mode), an empty file is stored raw (its
frame would have nothing to bound its window by), and a 10-byte frame for a 10-byte file costs
the decoder a 1 KiB window rather than the 513 MiB a hostile header could otherwise demand. 512 MiB stays
as the format's ceiling, pinned in the code rather than aliased from the library.

**Probe: median, not mean.** Three samples at start, middle and two thirds, as §9 says — but §9
did not say how to combine them. The mean lets one compressible header vote a file of images into
zstd (0.35, 1.0, 1.0 average to 0.78, "compress"); the median says 1.0, raw, which is the PDF case
§9 was written for. The mirror case — a compressible middle between incompressible thirds — is
stored raw and loses space only. Files up to three samples long are compressed whole.

**Two things the fuzzer and the review found in the library's contract.** `zstd.BuildDict` panics
(a negative slice bound in its history buffer) on any training sample longer than about 146 KiB;
training samples are now truncated to 128 KiB, which the arithmetic shows is always safe, while
the whole sample stays eligible as content. And a dictionary whose content contains a training
sample verbatim yields "0 literals" — the trainer needs bytes that do *not* match — so content is
taken from every other sample and the rest train the tables. A ten-second fuzz run also caught the
frame walker skipping three bytes of padding that sat inside the 17-byte header read-ahead.

**Review.** First round: three Opus reviewers, 36 findings, 15 confirmed (one blocker, the
BuildDict panic; one major, trap 16), 3 refuted, 18 left unverified when the session limit hit.
Those were triaged by hand, and nearly all were real or worth doing: the frame walker, the
size-bound window, goroutine leaks from a parallel encoder on a failed stream (every failure
path now resets the encoder, and `Release` is mandatory for `Concurrency` above 1),
`Window × Concurrency` memory (documented, and bounded at a 32 MiB window), `MaxEncodedSize`
rounded up to the padding, the probe encoder pooled instead of shared, and a run of doc and test
corrections. Second round, on the reworked reader: two reviewers, 17 findings, 7 verified
and all confirmed, none refuted. One blocker among them, and a good one: the library's
`zstd.HeaderMaxSize` is 17 because it counts the spec's 14-byte frame header without the 4-byte
magic, so a read-ahead sized from it could not hold the largest legal header — 18 bytes, a
dictionary ID of 65536 or more together with a content size of 4 GiB or more — and the Reader
would have called a frame its own Writer had produced corrupt. The read-ahead is now sized from
the format, 21 bytes, with the library's constant deliberately not used. The rest: the padding
bound was one step short for paddings under 8 bytes, single-segment frames were held to the
window rule only implicitly, a source that never progresses could spin the reader, and the
one-sample dictionary case could never succeed.

**Not built, on purpose.** No one-shot `Compress`/`Decompress` helpers: a Writer or Reader reset
per file is the same cost with one API. No COVER training: content selection is round-robin over
the heads of every other sample, and a better selector needs no format change because the
dictionary is just bytes in the index.

---

## 2026-09-05 — internal/keystore: unlock, rotation, the commit protocol, and three rules the code forced out of the spec

**What landed.** `internal/keystore`: `Open`/`Create`, `Unlock` with a standalone password, the
recovery key, or a token plus its entangled password, an `Unlocked` that holds the VMK for slot
mutations (`AddSlot`, `RemoveSlot`, `Rotate`, `RewrapStale`, `Export`), and a `Session` with the
three cached keys of DESIGN §10 and a transactional `UpdateRegistry`. A token is an interface of
two methods — its public key and one ECDH — so the PIV layer plugs in later and the tests use a
software P-256 key. Every change lands in one superblock flip: slot region into the inactive
copy, registry into a location the live one does not occupy, sync, inactive superblock at
seq + 1, sync, then the file is trimmed to the live registry's end. A fresh file writes copy A at
seq 1 and copy B at seq 0, since the format reader treats a tie as corruption.

**Three things the spec did not say, or said wrongly, that writing the code exposed.**

*The invariant cannot see passwords.* §6.4 evaluates required-secret sets, and the table in
DESIGN §5 distinguishes "two YubiKeys sharing one entangled password" from two with different
ones — but the file stores no password material, so the code cannot tell the cases apart. It
counts every entangled password as one secret (DESIGN §5, implementation note). Conservative:
two tokens each with its own password still need a recovery slot, which is what the design wants
present anyway.

*`rewrap_stale` cannot be in the AAD.* §8 says a slot a rotation cannot reach is marked
`rewrap_stale` with its `wrapped_vmk` left exactly as it is; R14 says the AAD covers every byte of
the record including `flags`. Both cannot hold: setting the bit re-keys the AAD, and the rotation
that sets it is the one without the slot's secret. The first deferred rotation the tests ran
produced a slot that never opened again. **R29**: the bit is cleared when the AAD is computed —
it is a hint for the UI and bookkeeping behind `rotation_pending`; the authenticated statement of
staleness is the generation inside `wrapped_vmk`, which an unlock checks regardless. Changed in
`internal/format`, with a test that the bit is on the wire but not in the AAD and every other
flag bit is in both.

*"Only the entangled password, which the user just typed" is true for one slot.* DESIGN §5's
promise that rotation needs no credential present holds for the slot that opened the vault and
for every slot without a password. For a second hardware slot with an entangled password it holds
only if that password is the same one — and the file cannot check a password without that
slot's token, so re-wrapping with the typed password would silently *replace* the other slot's
password. The first draft did exactly that, and the test that expected a stale slot got a
re-keyed one. **R30**: `Rotate` re-wraps other entangled slots only with
`RotateOptions{SharedPassword: true}`, otherwise leaves them stale; `RewrapStale` takes the stale
slot's own credential and verifies it against the slot's existing wrap — the previous VMK, which
is what it still holds — before wrapping the current VMK in. DESIGN trap 18 records the
companion bug: a re-wrap that replaced `epk` before discovering it had no password left the slot
unopenable; records are now built in a copy and assigned whole.

**Export is a keystore file (R28).** §15 said what an export carries; nothing said its form.
Making it the same file format with only the recovery slots in the slot region answers the
verifiability requirement for free: opening it with the recovery key *is* the test, and restoring
is opening it and enrolling new slots.

**Also.** `kdf.WrapVMKWithNonce` is exported: the slot AAD covers `wrap_nonce`, so the nonce must
be drawn and placed in the record before the AAD exists, and the wrap-draws-its-own-nonce API of
`internal/kdf` cannot be used for slots. The registry's tag is stored both after the ciphertext
and in the superblock, and a reader requires them to agree.

**Review.** Three Opus reviewers (spec conformance / hostile input and crashes / crypto and Go
quality), 32 findings, 26 verified: 18 confirmed, 8 refuted, 6 nits judged by hand. The blocker
was found by two lenses independently: a registry-only commit recomputed `slot_region_hash` over
the live region as read from disk, so the first routine registry update after a detected
mismatch — adding an archive — authenticated the tampered region and destroyed the evidence, and
the next rotation would have handed the new VMK to the substituted key. The registry now carries
its authenticated hash forward and recomputes it only when the slot region is actually written;
R25 records the converse rule, and the tamper test reopens the file after an update. Two majors
on handle lifetimes: `Unlocked` and `Session` each held their own copy of the registry, so a
commit through one silently reverted the other's; and a `Session` derived before a rotation kept
the old Metadata key and would have sealed the registry under it — unopenable by every slot,
permanently. The registry is now one object per `Keystore`, and every handle is bound to the VMK
generation it was derived at: after a rotation, anything older refuses with `ErrStale`. Also
fixed: a commit failing at or after the superblock write now poisons the handle
(`ErrIndeterminate`, `Keystore.Broken`) instead of leaving memory and disk disagreeing; the
post-commit trim keeps the losing copy's registry addressable, so losing the live superblock
opens the file one commit behind rather than not at all; `registry_off` had no upper bound and
could wrap `ValidateExtents`; the new VMK was not zeroed on `Rotate`'s error paths; `create`
left a file behind on one failure path; `Create` returned an `Unlocked` with no way to reach the
`Keystore`; `recipient_id` is now unique within a region (R21) and `AddSlot` checks it; a
`HardwareSlot` with Argon2 parameters and no password is refused; the fuzz target caps Argon2
memory; and two tests that could not fail now can.

**Not built, on purpose.** No physical-memory checks for Argon2 (DESIGN §6): they belong to the
layer that owns the UI's parameter choice, with an OS query this package should not carry. No
retired-slot semantics beyond ignoring them: nothing in v1 creates one. No automatic clearing of
a spurious `rewrap_stale` bit.

---

## 2026-09-05 — internal/archive: designed under critique first, then built

**Process change.** The archive layer has more design decisions than any layer before it —
allocation with an unknown compressed size, in-place edits, crash atomicity across three
relocatable structures, readers that outlive the writes under them — so the design was written
down and critiqued before a line of code: three independent Opus critiques (crash atomicity and
allocation / the API the app and preview server need / spec conformance and the real APIs of the
packages below), 74 findings, with seven questions the draft asked answered by all three. The
critique reversed or sharpened most of the draft. What follows is the design as built.

**The allocation pool is not the published free map** (`FORMAT.md` R31, `DESIGN.md` trap 20).
The draft freed extents into the map at the commit that released them and let the next
transaction allocate them. All three critics pointed out that the next transaction would then
overwrite exactly what the losing superblock copy still references — its index, its free map,
the data of files just deleted — so the A/B pair would protect against a torn write of the
current commit and nothing else. The keystore had made the same mistake in miniature (the trim
that destroyed the loser's registry). Now: what a commit frees is published as free but
quarantined from allocation for one further commit; reader-held extents are quarantined for the
reader's life; nothing is truncated but a reservation the transaction made itself at the end of
the file. A torn live copy opens one commit behind with every file of that state intact, and the
test proves it by committing on top and then tearing the live copy.

**The free map is appended, and the index goes wherever it fits.** The draft wrote the map into
free space, which is a fixpoint problem — the map must describe the extent it occupies, whose
size depends on the map. Appending it at the end of the file dissolves the problem; the map is
at most 64 MiB and its old extent is reclaimed two commits later.

**Small compressed files are sealed into memory first; large ones reserve at the end.** The draft
reserved `MaxEncodedSize` — a bound slightly *above* the plaintext — out of a first-fit hole for
every compressed file, which the critics showed would fragment the map into tails nothing could
reuse and make an edited file grow the archive without bound. Files up to `InMemoryBelow`
(8 MiB) are now compressed and sealed into memory and placed at their exact size, exact fits
preferred; larger ones reserve the bound at EOF and truncate the unused tail; raw files, whose
stored size is exact, go first-fit.

**Registry first on key rotation** (R33, trap 21). The draft left the order open. It is not
open: an archive re-sealed under a key that exists only in RAM is lost on the next crash; a
registry that holds a key the archive has not adopted yet is harmless, because Open takes every
kid the registry knows and reports which one opened the index. Open never writes; a stale
envelope after an interrupted rotation is a reported condition and `RepairEnvelope` is explicit.

**Also from the critique:** `Create` (there was none), an explicit transaction so that adding a
folder is one index rewrite rather than one per file, `ErrIndeterminate`/`Broken` after the
commit point, a single writer per path (an in-process table plus a Windows byte-range lock at
offset 2^62, where it cannot block reads of real data — the first draft locked byte 0 and could
not read its own envelope), `Compact` as a method that carries tombstones and the dictionary,
keeps `archive_id`, verifies the new file and closes the handle before the rename, an
independent `Reader` per request with a Seek on compressed files that restarts and discards (so
`http.ServeContent` works without a plaintext temp file, trap 6), the writer-side overlap
assertion before every data write (§13), `context.Context` on every long operation, receipts
from every commit for the registry's size and time fields, a `NoCompression` option and the
padding knob for trap 8, a tombstone shape (R32) that drops the dictionary reference and keeps
`dek_epoch` monotone, and a probe policy that uses the dictionary without probing for files
below `DictBelow` — the probe has no dictionary and would call a 90-byte JSON record
incompressible for the frame overhead alone.

**Review.** Three Opus reviewers (spec and design conformance / hostile input and crashes /
atomicity and concurrency), 38 findings, 28 verified: 28 confirmed, 0 refuted, 9 nits judged by
hand. Two blockers were found by all three lenses. First, the transaction path ran without the
Archive's mutex: `Tx.Add` iterated the held-extent map while `OpenReader` wrote it, so the
documented case — a preview server holding a Reader per request while the archive is written —
was a fatal "concurrent map iteration and map write". The lock is now taken around every piece
of bookkeeping (allocation, the overlap assertion, the free/held/pool sets) and never around a
compress-and-seal, so readers stay live through a large add. Second, the dictionary: `plan` and
the cached encoder read the committed index's dictionary rather than the transaction's, so a
transaction that replaced the dictionary and then added a small file wrote a frame naming the
old dictionary's ID under an index carrying the new one — a file nobody could ever open — and a
transaction that cleared it and added a file always failed at Commit. Both now read the working
index, the encoder is keyed on the dictionary it was built with, and Commit drops it when the
dictionary changes. Hostile-input blockers in Open: the quarantine set was built with the
unguarded insert that panics on overlap, so a crafted losing superblock crashed Open, and the
live/loser gap merge was quadratic, so a checksummed free map of interleaved one-byte extents
cost hours of CPU on a 72 MiB file. Loser extents now go through a tolerant union after the
losing index is checked against the file, and the merge is one linear pass; deterministic tests
feed a lying free map (over a live file, past the end, tens of thousands of interleaved extents)
and an overlapping loser extent, because `FuzzOpen` cannot reach either through the checksums.
Also a blocker: on any error `seal` left the shared compressor's stream active, and a parallel
encoder flushes what it had dispatched on the next `Reset` — over whatever extent it was then
pointed at; the stream is now abandoned on every failure while the destination is still the
extent the transaction is giving back. The rest: `Compact` released the lock and the path claim
before the rename (now the OS lock goes before the rename and the in-process claim after, so no
second writer opens the original in the window) and leaked the encoders; `Hash` accepted a short
read and hashed stale buffer bytes; `Archive.Close` did not end open Readers (it does, with
`ErrClosed`); `ExtractTo`'s existence check was a TOCTOU because the final rename replaced
(exclusive placement now, `MoveFileEx` without replace on Windows, link-and-unlink elsewhere);
`Open` sorted the caller's key slice; `ID`/`KID` raced `RotateKey`; an unchanged transaction
committed without truncating a tail a failed store had appended (a failed store now gives its
reservation back at once); and the test that was to prove the quarantine could not fail, and the
crash test's fallback case did not depend on it — both rewritten, and a test now aborts an
in-flight transaction over a freed extent and proves the fallback state still extracts. The
race detector needs cgo; the dev machine had no C compiler at commit time, so the concurrency
test was first run repeatedly without it. A MinGW-w64 GCC (WinLibs 16.1.0, UCRT) was installed
the same day and the module's `-short` suite passes under `-race`, the concurrency test twenty
times over; `scripts/test.ps1 -Race` is the wrapper. Release builds keep `CGO_ENABLED=0`
explicit — a compiler on PATH must never turn cgo on by accident.

**Not built, on purpose.** No idle timeout inside the archive (the app owns timers and closes
the handle; DESIGN §10's per-archive timeout is enforced there). No streaming Add of unknown
size: the caller spools, on an encrypted volume, and says so to the user (trap 6). No dictionary
retraining that rewrites existing files. No cross-process advisory beyond the lock: a folder a
sync client rewrites is out of scope for in-place transactions.

---

## 2026-09-05 — `internal/piv`: the token layer as built

The hardware-token layer: `keystore.Token` over a YubiKey's PIV application, plus enrollment —
finding the key a slot record names, generating one, reading the PIN-protected management key.
Windows-only (`//go:build windows` on every file, and on every importer), on piv-go v2.6.0 with
a PC/SC layer of the package's own for what piv-go cannot do. The design was critiqued before
any code by three Opus critics (security and threat model / PC/SC, YubiKey and piv-go realities
/ API fit and testability), 37 findings, 34 verified adversarially: 24 confirmed, 10 refuted, 3
nits judged by hand. Every critic independently found the same blocker.

**The reuse predicate is exact, and the same one everywhere** (trap 22). The draft admitted any
touch policy "not never", which let a *cached* key — released for 15 s after one touch — through
the one invariant SCOPE.md calls immovable; and it never looked at the PIN policy, so a
*pin=never* key would have been enrolled with the PIN factor silently gone, and a Bio key
enrolled and then refused at every unlock. `KeyInfo.Usable` is now P-256, public key reported,
touch *always*, PIN *once* or *always*; `Generate` accepts only what `Usable` would accept;
`Token` asserts it again. A key that fails is reported with the reason and left where it is.

**Occupancy is a key or a certificate.** GET METADATA alone read a certificate-only slot —
another program's provisioning — as empty, and the "first empty slot" rule would have generated
over it. `Inspect` reads the certificate object too; only "not found" means absent, and an
unparsable certificate is still an object. `GenerateOptions.Slot` has no "pick for me" zero
value, because the one call that can destroy a key names its target: `FirstEmptySlot` picks,
`Generate` takes the slot, and `Overwrite` is only ever about that slot.

**The package owns a PC/SC probe and the reset, not the transport** (trap 24; answers the
draft's open question). piv-go's `Open` leaks an exclusive connection on two failure paths and
its handle is unexported; forking its 300-line PC/SC layer would in truth mean forking the
library, since nothing above it has a seam. Instead every reader is probed first over the
package's own winscard connection — SELECT PIV, GET VERSION, then a disconnect that resets the
card — with typed errors from the real return codes, so the reachable leak (a YubiKey with PIV
disabled, a non-PIV card behind a "yubi" reader, a busy card, an old firmware) is refused before
piv-go connects; only the microsecond race between connect and transaction remains. The reset on
`Close` connects *shared* — the mode that was measured to work, and the one nothing else can
refuse since it transmits nothing — with the context and reader name prepared before piv-go's
own disconnect, so the gap is sub-millisecond; a failed reset reconnects and asks the card with
the retry-free empty VERIFY, and warns only if it is still verified — or, after a `Generate`,
whenever the reset did not happen, since the management-key authentication piv-go leaves on the
card cannot be asked about. A read-only sweep of the readers (enrollment step 1) still resets
each card the probe succeeds on, once, before piv-go connects — that is how a `Card` starts
unverified whatever a program that has since released the card left behind (a card another
program still holds is refused with `ErrBusy`, not reset) — and closes without a second reset,
because nothing was verified through it.

**The ceremony is the package's, not piv-go's.** The PIN is read from the caller's `Prompter`
with the card's own state shown first — the retries, or that they are unreadable because the
card is already verified (a card answers the empty VERIFY with success then, and the draft would
have shown "0 retries"; a blocked PIN is not prompted for at all) — verified by the package,
and piv-go is told the key needs no PIN so it can neither prompt nor verify. Touch goes up after
the VERIFY and before the agreement, numbered: `Prompter.Touch` carries the operation's ordinal,
and a `Token` performs at most `MaxOperations` (8) before refusing, so a run of prompts is
countable and bounded. Status word `6982` is disambiguated after the fact (trap 23). The ECDH
result is piv-go's own buffer so the keystore's zeroing reaches it; the management key read from
the PRINTED object is cloned for the caller and zeroed in piv-go's decoded response.

**R34, one token, one slot** — found on the keystore side by the security critic. `AddSlot`
refused a duplicate token, but the region is only checksummed and `Unlock` walks every slot:
a spliced file naming one token in 32 slots would have run 32 touch prompts before the R25 check
could report tampering. The decoder now refuses a repeated `slot_pubkey` as it refuses a repeated
`recipient_id`, and the keystore's invariant check refuses to produce one, so `Create` is covered
too. With that, at most one slot can ever match a token and one unlock is one ceremony.

**Also from the critique:** `Attest` returns a *verified* statement (piv-go's `Verify` against
the roots it embeds; the F9 certificate object is the one read outside the allowlist, PIN-free
and retry-free) or `ErrAttestation` — never an unchecked certificate; the allowlist is stated as
what it is (key operations target 9d and 82–95 only; the management-key authentication piv-go
runs inside `Generate` names object 9b, and the fake asserts what crosses the interface, the
hardware tests the rest); `Card` has a lifetime (`ErrClosed` after `Close`, idempotent `Close`,
`ResetFailed` sticky) and a concurrency rule (one operation at a time, a second refused with
`ErrInUse` rather than queued, `Close` waits for the one in flight); the ECDH call takes the
already-validated `*ecdh.PublicKey`; `DefaultManagementKey` is a function returning a copy;
`ParseSlot`/`AllSlots` replace an index-based constructor; the firmware floor is 5.3 (GET
METADATA) and is checked in the probe, before piv-go connects; PINs longer than 8 bytes or
empty are refused before any APDU.

**Not built, on purpose.** No `Inspect` outside the allowlist — the overwrite confirmation names
the slot being overwritten and what it holds, and a token inventory can wait for a UI that wants
one. No Bio support. No `piv_slot`/`token_serial` record fields: the slot is found by public key
from metadata without a PIN, and the token by trying each reader, so the fields remain the UX
optimisation they were proposed as and the decision stays open (`Serial` is exposed for a
registry-side note later). The PIN policy and the session semantics stay the user's call: the
package builds both mechanisms — hold the `Card`, or close and reset — and decides neither.
`tools/pivtool` (readers / info / generate / selftest / resetcheck) is the in-repo way to run the PIN-bearing
steps in the user's own terminal; it never overwrites, never tries the factory management key,
and reads the PIN without echo and never from an argument.

**Measured on the user's YubiKey 5.7.4 (USB-A Keychain) on 2026-09-05**, through the finished
package and `tools/pivtool`, every PIN typed in the user's own terminal: the read-only sweep
(probe, exclusive open, PIN state, metadata of all 21 slots, first empty slot, close without
reset) takes 180 ms; a second `Open` on a held card is refused at the probe with `ErrBusy` and an
unknown reader name with `ErrNoReader`, from the real return codes; generation of P-256 in 9d
with PIN once / touch always, using the PIN-protected AES-256 management key, 635 ms; the
attestation of the new key verifies against Yubico's roots and agrees with the metadata and the
serial; two ECDH rounds on the token matched `crypto/ecdh`, the first in 5.0 s including the PIN
and the touch, the second in 1.6 s with the touch alone — PIN once asked once, touch asked every
time, the prompt numbered. `pivtool resetcheck` proves the trap-14 mechanism end to end: a
VERIFY through a Card, `Close`, and the card answers "not verified" to a shared-connection probe
from outside, well inside the 10 s window that would otherwise keep it verified.

**Review.** Three Opus reviewers (conformance to the design, the critique and the docs / PC/SC,
piv-go and YubiKey realities / Go correctness, concurrency, secrets and tests), 18 findings, 15
verified: 11 confirmed, 4 refuted, 3 nits judged by hand. The blocker was found by all three
lenses: `Close` sampled its "something to reset" flag *before* waiting for the operation in
flight, so a Close issued while the PIN dialog stood open — the UI's cancel path — waited for the
PIN to be verified and then released the card without a reset, returned nil, and reported
nothing: the one state the mechanism exists to prevent, behind a successful Close. The flag is
now read after the wait, and a deterministic test holds an operation in its prompt, closes from
another goroutine, waits for the Card to mark itself closed, releases the prompt and checks the
reset happened. A major on the same path: the fallback probe after a failed reset can only ask
about the PIN, while `Generate` leaves the management-key authentication on the card — which no
APDU can ask about — so a failed reset after a Generate now reports `ErrResetFailed` regardless
of what the PIN probe says, and the reset's two halves are split so that the PC/SC context and
the reader name are prepared before piv-go's disconnect, as the entry above already claimed.
Also fixed: a verified state a Card did not create (a probe reset that did not take, another
program's VERIFY) is no longer trusted for a PIN-once key — the PIN is asked once; `Generate`
classified a card pulled during the management-key handshake as "management key refused", the
one message that points a user toward a PIV reset (transport first now); the keystore's R34 check
walked active records while the decoder walks every non-empty one (both non-empty now, in the
invariant and in `AddSlot`); `pivtool` read the typed management key through a string it could
not wipe (bytes end to end now, the PIN's raw bytes wiped too); the shared secret was dropped
unwiped on the one error path that does not return it; and two sentences of this entry said the
opposite of the code about the probe's reset and the read-only sweep. Refuted, with reasons
worth keeping: piv-go's `Metadata` already maps a missing PRINTED object to an empty struct, so
`ErrNoProtectedKey` is reachable; the probe cannot close piv-go's leak on the connect-to-Begin
race and the docs say so. The three lenses agree on what holds: every string the package matches
is verbatim in piv-go v2.6.0; `KeyAuth{PINPolicyNever}` suppresses piv-go's VERIFY and its
metadata fetch inside the one transaction that spans our VERIFY and the agreement; the 258-byte
receive buffer with 61xx chaining, the SCARD_IO_REQUEST, the multi-string parse and the SELECT
APDU are right; no path burns a retry without the user's intent.

---

## 2026-09-05 — Decided: PIN + touch at every unlock, the token released at once

The user's ruling on the token policy `SCOPE.md` had left open: **the first unlock is PIN and
touch, always.** Together with DESIGN §10 that settles the rest, because after the unlock the
token has nothing to do: the VMK is derived once and destroyed, the KWK, DB and Metadata keys
are what a session uses, archive keys come out of the registry under the KWK, and the token is
next needed only at the next unlock — after the idle timeout, the absolute cap, a workstation
lock — or for a slot mutation, which is its own ceremony. So there is no session to hold the
card for: the `piv.Card` is opened for the unlock, `ECDH` runs the ceremony (PIN with the
retries shown, then touch), the VMK is derived, and the Card is closed — which resets the card,
so the PIN-once state does not survive it (trap 14) and every other CCID application has the
token back within a millisecond. The 9d key stays PIN policy *once* (DESIGN §3): *always* would
change nothing the user sees, since one operation follows one VERIFY either way, and *once*
keeps the design's option of a second operation in the same ceremony without a second PIN.
"How long a verification stands" is therefore: as long as the Card, which is as long as the
unlock. The `SCOPE.md` bullet is closed; the invariant in it stands.

**Restated the same day:** closing to the tray destroys the window; it switches to hide only if
the real UI shows delay, stutter or state loss on reopening (the 2026-09-04 ruling, unchanged).

---

## 2026-09-05 — Decided: the keystore is dated, the export rule stands, no token fields, one YubiKey

The user's rulings on the questions the token layer left, plus one addition.

**The keystore export keeps its rule** (2026-09-01, R28: registry plus the recovery slots,
nothing else) — the question had been misread as one about the keystore, and the reasoning
stands unchanged. **But a keystore must carry its own last-modified time**, independent of
filesystem metadata, so that two copies can be told apart: R35, `modified_at` in the
superblock, written on every commit, never decreasing, an export dated by its own creation, and
bound into the registry's AAD so that a doctored date fails to open. It is plaintext on
purpose — the question "which backup is newer" is asked before the recovery key comes out —
and the registry's own timestamp, already there, now carries the same value.

**The recovery record is on by default for volume exports, at 3%**, changeable in settings
(the RAR default; `SCOPE.md` 1.1).

**No `piv_slot` field.** The slot is scanned: 9d first, then the retired slots 82–95, by public
key from metadata with no PIN and no touch, and a token that holds none of the keystore's keys
is reported — which is what `internal/piv` already does (`Find`, `AllSlots`). Nothing is
hard-wired, so a key moved with a newer firmware's MOVE KEY is still found.

**No `token_serial` field, and one YubiKey at a time.** Before the token is inserted the product
cannot know which of several enrolled tokens is coming, so a serial would only help choose
among readers — and Windows and the FIDO stack already refuse to operate with two YubiKeys
inserted, so the UI does the same: with more than one, ask for all but one to be removed. The
lock screen shows the slot's `label`; that was judged enough. The 2026-09-04 proposal is closed,
its registry-side parenthetical included: no serial anywhere in the keystore, registry included;
`piv.Card.Serial` stays a runtime value for the UI.

**Review.** Two Opus reviewers (the design's claims / Go and tests), 8 findings, 4 verified: 2
confirmed, 2 refuted, 4 nits judged by hand. Both lenses found the same latent trap: `commit`
advanced `modified_at` on every transaction but re-sealed the registry only when one was passed,
so a registry-less commit — a shape no caller uses but the code accepted — would have flipped
the superblock onto a ciphertext that no longer authenticates, and no credential would have
opened the file again. Every commit now requires a registry, refused before anything is
written, and a test drives both registry-less shapes. Refuted, with the rule restated: an export
is dated by its own creation and does not inherit the source's monotonic floor (R28, R35 — a
clock set back can date a newer export older, and the registry's own timestamp is there for
the tie); a negative date is refused at decode as any other malformed field. The nits were
wording: "volume exports" in SCOPE, the R35 sentence that claimed a doctored copy cannot lie
when it can only fail to unlock, and this paragraph's own predecessor about the serial.

---

## 2026-09-06 — Decided: the Native look for 1.0; a second look deferred; the UI is a client of the core

**How the direction was chosen.** With no visual direction in hand, four independent mockups of
the same four screens with the same content were built from one brief (`docs/ui/brief.md`):
Native (a first-party Windows 11 application), Instrument (a dark security instrument),
Ledger (a typographic keeper's book) and Workbench (the dense manager in 7-Zip's lineage). The
user liked Native and Workbench and asked whether both could ship as two selectable looks of one
interface. A prototype answered that (`docs/ui/two-looks.html`): one DOM, two token sets, and
seven structural CSS rules — feasible, and cheap to keep. The user then chose to ship **Native
alone in 1.0** as the modern face of the product, and to consider Workbench later as a second
look, on the condition that adding a look does not touch the business logic.

**Why the condition holds, and is now a rule** (DESIGN §14). The core is Go and owns every
decision — sessions and timers, the ceremony's steps, staged changes and their commit, the slot
invariant — behind one service API that Wails binds into the WebView; the frontend renders and
reports. `piv.Prompter` already shows the shape: the UI implements an interface the core calls.
So a second look is a second frontend or a second skin, and the core does not know which is
running.

**Also settled by the mockups.** The ceremony is one panel changing in place — waiting, PIN,
touch — with a small three-step line above it so the user knows a touch follows the PIN; the
mockups' three side-by-side panels are three moments of that one panel. The touch moment is a
full-surface takeover. Settings carry Appearance (Look, Theme). `docs/ui/native.html` is the
reference the app is measured against; the three rejected directions are not kept.

---

## 2026-09-06 — The application layer designed and critiqued; what the critique changed

`APP.md` is the result: the Go core (`internal/app`), the Wails v3 shell and the Svelte 5 +
TypeScript frontend (the user's choice, 2026-09-06). The draft was critiqued before any code by
three Opus critics — security and the session model / Wails v3 beta.16, WebView2 and Win32
realities / architecture, API fit with the built layers and testability — 55 findings, 54
verified adversarially: 48 confirmed, 6 refuted, 1 nit. The confirmed ones rewrote the design in
these places.

**The preview transport outlives the session.** The draft stopped the loopback server at lock,
which killed the in-flight stream DESIGN §10 promises survives a lock, and its per-session
token would have broken every seek. The server now binds once per process (the CSP names its
port), the token is per open archive, and it dies with the last open archive; a live reader is
archive activity, never session activity. The Wails asset server was measured and rejected for
this: on Windows it buffers the entire response before handing it to WebView2 — an 800 MB
preview would be 800 MB of plaintext in the Go heap.

**What a lock does, precisely.** The draft's "registry copy dropped" had no mechanism: the
decrypted registry lives on the keystore handle, so the lock path is now cancel the mutation,
`Session.Lock()`, `Keystore.Close()`, with the lock screen's four plaintext facts cached. A lock
trigger is a state-machine input accepted in every state — in the draft a workstation lock
during a ceremony did nothing, and the vault would have unlocked behind a locked screen; now the
ceremony is cancelled and latched at its publish point. Zeroing is synchronous on the message
thread because Modern Standby freezes desktop processes about two seconds after the display-off
notification, and `PBT_APMSUSPEND` — the draft's only sleep trigger — never fires on those
machines; display-off is the primary trigger now. `WTSRegisterSessionNotification` can fail and
was unchecked; it is checked, retried, substituted by a poll, and surfaced as a warning.

**Save after a lock.** `Tx.Commit` does not consult the keystore, so a Save on an archive that
outlived a lock would have advanced the file and lost the registry receipt. Save and Compact
are gated on `Session.Live()` (a new keystore method), one mutex spans commit → receipt, and a
receipt a hardware trigger still manages to strand is owed in memory and applied at the next
unlock. Every Save also re-hashed the whole file for `last_ciphertext_hash` — 48 GB of reading
for three renames; the registry gains `last_seq` as the keyless identity and `hash_at_seq`, and
the hash is refreshed only by Compact and an explicit Verify.

**Rotation and the Session.** `Unlocked.Rotate` advances the generation and makes every existing
Session refuse with `ErrStale`; the draft never re-derived it, so removing a slot would have left
the vault dead behind a running countdown. The core now derives the next Session from the
rotating `Unlocked` and locks the old one in one critical section. And "registry after the
archive's commit, never before" was stated as a blanket rule, which inverts trap 21 for key
rotation: two rules now, content after, keys before.

**Forget was data loss.** The registry record holds the only wrapped copy of an archive's keys.
"Forget" is gone from 1.0; `Hide` sets a policy bit; the destructive form, if ever wanted, is a
`ForgetKey` that names what it destroys. `RestoreArchiveRecord` from a backup exists instead.

**Two processes.** No single-instance guard and no keystore lock meant two Enfolds would have
clobbered each other's superblock commits: Wails' single-instance guard in the shell (per logon
session), an exclusive OS lock on the keystore (`keystore.ErrBusy`), and an optimistic `seq`
check at the keystore's commit point.

**Secrets and the bridge.** Wails reflects over every exported method of a registered service,
promoted methods included — an embedded `Session` would have put `DBKey()` on the WebView's API.
Bound service types are now structs with unexported fields in their own package, guarded by a
test over their reflected method sets and by committed bindings. Every bound argument is
marshalled and stringified before any log-level check, so the PIN, the passwords, the recovery
digits and the management key travel on the raw message channel; the frontend's "cleared on
submit" claim is replaced by the honest one. Typed errors would have reached the frontend as
`{}`: one `app.Error{Code}` whose `Error()` is the code alone, one `classify`, one
`MarshalError`. WebView2's defaults were wrong for a renderer that is the untrusted side:
context menu on (right-click "Save image as" writes plaintext to Downloads), every permission
granted when no map is set, the Edge PDF viewer's toolbar with Save and Print that cannot be
hidden — context menu off, every permission denied, no PDF viewer in 1.0 (Extract only), a CSP
and a Permissions-Policy header from the asset middleware. And the draft's "the profile runs
with the cache disabled where Wails exposes the option" resolved to nowhere: `no-store` is the
whole defence and trap 13 now says so; inspecting the profile directory is a release gate.

**The rest, briefly.** Settings move to `%LOCALAPPDATA%` and the timeouts into the authenticated
registry with clamps and no way to express "off"; the activity heartbeat is a request the core
grants only when `GetLastInputInfo` agrees; the entangled password is asked before the PIN, not
after the touch, because the credential is assembled before any prompt; prompts have identities
so a double-click cannot spend two retries; `Compact`, `RotateKey`, extraction, adding, folder
projection, renames and drops each got the preconditions and collision rules the built layers
actually impose; the tray has three states; a dirty archive is never silently closed and never
unbounded; the shutdown hook commits dirty archives inside Windows' budget instead of asking;
events are subscribed before the first fetch and carry sequence numbers; the frontend's
dependencies are pinned with a lockfile. Six findings were refuted with reasons recorded in the
run: the session-token blast radius (file ids are random), the "more than a page crosses"
reading of §1, `Options.MarshalError` as the error fix, `x/sys/windows` being unable to build a
message window, wall-clock deadlines (Go's timers already include suspend on Windows), and a
double `PBT_APMSUSPEND`.

**Rulings taken here, for the record.** The VMK lives only for a mutation and slot changes re-run
the ceremony (a grace window would defeat the reason §10 destroys it). The registry gains
`last_seq`, `hash_at_seq`, `idle_minutes`, `absolute_minutes` and two policy bits (`hidden`,
`no_compression`); it does not gain file counts. Svelte 5 + TypeScript. **Open for the user:**
an unelevated BitLocker check — the documented mechanism is admin-only, so either a measured
alternative exists or the SCOPE bullet moves.

## 2026-09-06 — The application layer, built (checkpoint; the review is still running)

**What landed.** `internal/app` (the core of `APP.md`: session state machine, ceremony with
prompt mailboxes, archives with the staged overlay and two clocks, operations, the loopback
preview server, settings, receipts owed and paid), `internal/app/api` (the bound view structs,
guarded by a reflected-method allowlist test and `MarshalError`), `internal/app/pivcards` (the
one importer of `internal/piv`), `internal/brand` (the mark and the tray icons drawn in code),
the Wails shell at the repository root (`main_windows.go`, `tray_windows.go`,
`lockwatch_windows.go`: single instance, three-state tray, the window created on demand, secrets
over the raw message channel, CSP and Permissions-Policy from the asset middleware, the
message-only Win32 window for WTS and power notifications, `GetLastInputInfo` as the activity
corroborator, the ordered shutdown), the Svelte 5 + TypeScript frontend on the Native look with
its generated bindings committed, and the `wails3` build pipeline trimmed to Windows.

**Verified.** The core runs against a fake `Cards`/`Card`, a manual clock and an event
recorder: password and token unlocks, wrong PIN and retries, parked states (busy, no match,
blocked), the prompt deadline, lock triggers during a ceremony, idle and absolute timers, the
heartbeat needing real input, the archive round trip through the projection, the archive
clocks, shutdown committing dirty archives, settings in the registry, enrolment and removal,
vault creation with the one-time recovery URL. The production build was started against a
throwaway data folder (`ENFOLD_DATA_DIR`): the window, the tray and the lock watch come up, the
page renders under the production CSP. Every screen was exercised against a mock backend that
answers the Wails call transport.

**The review, so far.** A five-dimension review (core state, archives and operations, shell and
Win32, frontend, the stage-1 format and keystore changes) with adversarial verification is in
progress. The core-state dimension's findings were real and are fixed in this checkpoint: a lock
trigger in Unlocked left a running slot-change ceremony — the VMK and the PIN-verified card —
alive until its prompt deadline (`LockNow` now latches and cancels the ceremony in every state,
and the lock's close of the handle waits for it); a rotation could install the re-derived
session behind a lock that landed meanwhile (it re-checks the state and zeroes the new keys
otherwise, and a session is never replaced without being zeroed); slot changes committed to
the keystore from their own goroutine while registry receipts were written under the state
mutex (**registry writes now wait for a slot change** — a Save meanwhile owes its receipt, paid
when the ceremony ends — and a slot change does not start while a registry-writing operation
runs); `Save` held the state mutex across the archive commit, so a Modern Standby lock could
not zero the keys in time (the commit runs under the archive's own mutex only); enrolling a
second YubiKey opened the reader while the unlocking key was still held exclusively and parked
at "busy" (the key is released first and the reader set must empty before the next key is
accepted); a cancel during derivation was ignored at the publish point (the cancellation is
checked there, as the latch is). Also fixed: a stale session is locked rather than reported as
"internal", `CreateVault` keeps the configured vault until the new one exists and is refused
in Broken or Busy, an open of another vault closes a Broken handle and forgets its owed
receipts, a reopen waits for a pending lock's close instead of reporting the vault busy, a
parked unlock releases the vault file, a missing or garbage vault file is named as such, the
absolute deadline follows a changed setting and the idle deadline is never extended by a
non-input path, timeouts can be restored to their defaults, an indeterminate or conflicting
slot-change commit enters Broken, only lock contention means "open in another Enfold", and an
export is dated no earlier than the vault it came from. The remaining dimensions' findings are
handled in the next entry.

## 2026-09-06 — The application layer's review, second half

The remaining four dimensions of the review (archives and operations, the shell and its Win32
code, the frontend, the stage-1 format and keystore changes) were triaged from the journal of
the stopped run; every finding a verifier confirmed is fixed here, with the tests that pin it.

**Archives and operations.** A failed or cancelled `Compact` left the archive handle and its
file lock alive (the handle is now closed whatever `archive.Compact` returned, and the clean gate
is re-checked once the operation holds the archive's mutex, so a change staged in between keeps
the archive rather than losing its transaction); closing an archive whose save ended
indeterminate dropped the entry without closing the handle, so a reopen reported it busy; the
figures shown under the state mutex were read from the handle, whose own mutex a running hash
holds for the whole file — `size`, `files` and `free` are cached at every snapshot instead, and
`ListArchives` asks the file system with the mutex released, so a lock trigger never waits on
I/O; replacing a staged add made a second overlay entry (the row could no longer be un-staged),
now one object; a cap or idle callback that was already running when its clock was re-armed or
cleared acted anyway (each clock carries a generation the callback must still match); a file
whose seq disagrees with the registry was logged and adopted, now `archive.copy_mismatch` on the
stat and the list; `RotateKey` adopted the new kid before the archive was rewritten; the
extraction containment check rejected names beginning with two dots; a negative page offset
panicked; preview responses carry `Content-Security-Policy: sandbox`.

**Frontend.** The recovery key of a newly created vault was never shown: the reveal lived in
the lock screen, which unmounts on the Unlocked event that precedes the ceremony's final event.
The reveal is rendered by the root above every route, for any ceremony. Starting a ceremony
while one ran dismissed the visible panel and then failed (`ceremony.in_progress`): a live
ceremony is cancelled and its end awaited first. An unlock made from an open archive left the
locked banner in place (the archive's stat now follows the session). Folder rows carried an
empty file id, so selecting one selected every folder: rows are keyed by kind and path, and
extraction and deletion act on files only. A boot snapshot could overwrite a newer state event
(the sequence rule now admits an equal-seq snapshot and nothing older). The expiring prompt
showed only on the archive's own page, so a dirty archive left elsewhere ran to the cap unseen:
it is asked at the root. The tables were mouse-only; rows take focus, Space selects, Enter
opens, the arrows move.

**Shell.** The poll fallback for workstation locks read `SessionFlags` at the wrong offset of
`WTSINFOEXW` (the union is 8-byte aligned: offset 16, not 12), so it would have locked every
five seconds; a mirror struct fixes the offset and the unknown state counts as no answer. The
quit confirmation could never return: a Windows question dialog is a Yes/No message box and
Wails runs only the callback whose label matches — the buttons are "Yes" and "No" and `Show` is
awaited. Cancelling a native file dialog reached the page as "internal" (the common-file-dialog
wrapper reports cancel as an error): it is "nothing chosen". The tray's click ran on the Wails
main thread while other callers hold the window mutex across main-thread calls, a deadlock: tray
and menu callbacks leave the thread first. The poll fallback exited at once when the watch
window could not be created (it has its own stop signal). A refused secret is reported back as
`secret.refused`; the WebView2 profile is removed at exit, best effort; the MSIX task pointed at a
file that does not exist. Branches for broadcasts a message-only window never receives were
removed and `APP.md` §5 says why.

**Keystore.** The OS-level lock was never exercised by a test — the in-process table refused the
second handle first; a `\\?\`-spelled path bypasses the table so only `LockFileEx` can refuse.

**Refuted, with reasons in the journal.** The reopen-after-lock race (the state event is emitted
after the close) and parked ceremonies holding the file (neither park is reachable there) — both
guarded anyway, since the guards are cheap and the design reads better with them.

**Verified again.** A second workflow (three sweeps over the changed code, every finding above
low verified adversarially; 15 agents) confirmed twelve more, all fixed: a file that fails to
open replaced the configured vault and demoted the state to "none" (the vault's path and facts
now stand unless the open succeeds or the file is busy, and a garbage file is `vault.invalid`);
a failed create from a fresh core landed in Locked over an empty path (a ceremony records the
state it returns to); a rotation's commit opened a window in which any caller saw a stale
session and locked the vault (a stale session during a slot-change ceremony is
`ceremony.in_progress`, not a lock); shutdown during a slot change stranded the receipts it
committed (it waits for the cancelled ceremony first); token enrolment parked with the key to
enrol still held; a Save whose commit failed before the commit point kept showing changes the
archive had already discarded; closing an archive during its compaction blocked for the whole
run; the copy-mismatch flag was never cleared; a compaction whose reopen failed lost its receipt
(recorded before the reopen, at seq 1); an indeterminate key rotation left the archive "open"
on a broken handle; a recovery-key prompt could be dismissed as if it were the reveal; a page
reply could land for the wrong folder. Also from the sweep: an add in which every file is
skipped no longer leaves the archive "dirty with nothing to save"; a dismissed reveal is not
brought back by the ceremony's final event; rows take a roving tab stop; a drop with no target
is refused; secrets are accepted from the main frame only. Left as documented limits: file I/O
of an abort or close under the state mutex, and an extract that overlaps a compaction losing
the rest of its batch.

---

## 2026-09-06 — Volume names, the password before the key, motion

Three rulings from the user after the first look at the built application.

**Volume export names follow RAR, not `.001`.** `<name>.part01.efd`, `part02`, …; a two-digit
ordinal, widened to the digit count of the part total when an export has more than 99 parts
(`part001` … `part120`). The count is known before the first part is written — the export splits
a finished file — so the width never has to change mid-export, and the parts sort in order in a
plain lexical listing, not only in Explorer's natural sort. A bare numeric extension (`.efd.001`)
is what Windows associates with nothing; keeping `.efd` on every part keeps the parts Enfold's.
The user asked for "increment past 99" (`part100`, `part101`); the padded-to-count form gives
exactly that for a large export and additionally keeps the order in tools that sort by string.
`SCOPE.md` carries it; nothing in code yet (volumes are 1.1).

**A chosen secret comes before the key.** Create and enrol for a token with an entangled
password used to run the token flow first — wait for the key, PIN, management key, `Generate` —
and ask for the password after. A cancel at the password step had already generated a key on
the token for nothing; and the user rightly expects to type the password they are adding
*before* the hardware is initialised. Both flows now ask for the password first. The ceremony
state gained `Choose`, set on prompts for a secret the user is choosing now (a new standalone
password, a new entangled password) and never on a prompt for one they hold, so the page labels
the field "choose a password" and the enrol panel — which can ask for a current password and
then a new one — never shows the same words for both. The dialogs stop asking for a "Label"
under a password way in: a token is named ("Name this key"), a password slot is "Password",
and the dialog says the password itself is chosen in the next step — a typed secret never
rides a bound-method argument, so it cannot be a dialog field. The dialogs also send
"Password" as a password slot's name whatever was typed for a key before the kind was switched.
Tests: enrolment and creation with an entangled password both see the password prompt before
any card is opened for the new key, and the new key then unlocks with password + PIN.

The review of this change found what the reorder had moved: the key that unlocked was now held
open across the password prompt — up to the prompt's hour — and a user who pulled it there (as
the dialog's own note invites) would get a "may stay PIN-verified" warning that never clears.
The unlocking key is released before the prompt, and the enrol test asserts it. The same class
— a verified (dirty) card held across a prompt, whose close reports a reset that never happened
if the key is pulled — exists on older prompts where the card is held on purpose: the PIN
re-prompt after a wrong PIN, the entangled-password retry, and the enrolment's PIN and
management-key prompts; the warning that never clears is a follow-up. Releasing early opened
the next hole, found by the verification of the fix: the swap could now happen *during* the
prompt, and a wait for an empty reader set would then stand for the prompt's hour — a swap in
the same port shows the same reader name throughout. The wait is now for the unlocking key to
be out of the reader, probed by content (the card present is opened for its public keys, no
PIN, no touch, once per poll), and the swap step names the key to remove while it is still in.
Tested: the swap during the prompt, and the step's wording while the unlocking key stays.

**Motion.** Every dialog, menu and popover fades in over 140 ms (dialogs also scale from 97%)
and out over 100 ms; a panel that swaps content in place fades the new content in; the lock
screen's cards ease between live and dim; toasts fade. `prefers-reduced-motion` zeroes the
durations — checked when a transition starts, through Svelte's `prefersReducedMotion`, so a
preference changed while the app runs is honoured; the stylesheet's token collapses under the
same media query. Svelte's transitions are used with `|global` on dialogs so the fade plays
however the dialog came to exist; a card body that fades in must sit directly in its `{#key}`
block, since a local intro inside a freshly created `{#if}` never plays. Because a fading-out
dialog stays mounted until its fade ends, it ignores Escape and backdrop clicks from the moment
its outro starts — otherwise a second Escape could dismiss the ceremony behind it, and with it
the one-time recovery-key reveal. There are no menus in the frontend yet; the rule is written so
the first one inherits it.

**One vault per user** was raised here and ruled the same day; the next entry has it.

---

## 2026-09-06 — One vault per user, at a fixed place; importing a vault or a backup; NSIS only

**Ruled by the user:** one keystore per Windows user, at `%LOCALAPPDATA%\Enfold\vault.eks`; a
vault or a backup from elsewhere is imported through the app; copying the file into the folder
by hand is acceptable but not what the app recommends; a backup is told apart from a full vault,
and a backup leads into the setup flow after the recovery key; the installer is NSIS only.

**Why one vault.** Beyond the management confusion the user named — several vaults sharing one
YubiKey — there is a hard reason: the registry is the one index of which archive opens with
which key, so with two vaults on one token the user opens vault A and is told an archive has no
key, and that error cannot be explained. `DECISIONS.md` 2026-09-01 already said "one per device,
default `%LOCALAPPDATA%`"; the create dialog's free file picker had drifted from it.

**Why `%LOCALAPPDATA%`.** Per user, machine-local (no roaming), on the system volume the
BitLocker warning covers, in the folder that already holds the settings, the log and the
WebView2 profile. ProgramData is shared by every user of the machine; a per-user secret does not
belong there. The install folder is read-only for a standard user under Program Files, and it
would tie the vault's place to the executable's.

**Installed or portable: decoupled.** Where the executable lives and where the vault lives are
two questions. The executable is one file that runs from anywhere (WebView2 ships with Windows
10/11); the NSIS installer is a convenience. The vault never sits beside the executable: Program
Files is not writable; a "green" copy on a USB stick would carry the keystore off the
BitLocker-protected volume, which is exactly what FORMAT §16 warns against; and two copies of
the executable would see two vaults, which is the confusion being removed. **MSIX is dropped**:
a packaged app's AppData writes are virtualised to `%LOCALAPPDATA%\Packages\<id>\LocalCache\`,
so the MSIX-installed app and a plain executable would see two different vaults.

**Importing.** `Vault.InspectFile` reads a file's plaintext facts and classifies it: a *backup*
has only recovery slots active (R28's export), a *vault* has at least one other slot.
`Vault.ImportFile` copies the file into place — read raw, never opened as the vault, temp-then-
rename — and opens it. With a vault already there, a copy of the same vault replaces it when it
is newer, or when the current one is Tampered or Broken (R25's one action); anything else is
refused with `vault.exists` unless the page passes `replace` after a confirmation that names what
is replaced. Nothing is destroyed: the replaced file is renamed `vault-<unix>.replaced.eks`
beside the new one and is the user's to delete. The same retirement happens when a vault is
created over an existing one. "Use it where it is" remains as the advanced choice for a vault
kept elsewhere (the `settings.vaultPath` override), and an empty override with a `vault.eks`
already present at start adopts the file — the by-hand copy the user allowed.

**A backup is adopted, not restored.** FORMAT §15 and R28 already say how a backup comes back:
open it, unlock with the recovery key, enrol new slots. That is the setup ceremony (`kind:
setup`): the recovery key first, then the first way in exactly as at creation. Until it
completes the file is a vault with only a recovery slot, which the app never leaves silent:
`VaultStatus.SetupNeeded` is set, `BeginUnlock` is refused with `vault.setup_needed`, and the
lock screen's one action is *Finish setting up*, which reruns the ceremony. A backup opens with
nothing but the recovery key, so the first-run screen says to have it ready. The recovery key
stays valid afterwards; no new one is minted, since the recovery slot is the one the backup
carried. Whether the VMK should be rotated after adoption — the backup sat wherever the user
kept it, protected by the 128-bit recovery key alone — is left as it is: the recovery key is
the design's stated protection for a backup (FORMAT §15), and a rotation is one click away.

**Not done with this:** restoring one archive record from a backup or another vault
(`RestoreArchiveRecord`) stays deferred (APP.md §12); the vault file's own name is fixed, the
display name is the machine-local setting.

**Critiqued before it was built (2026-09-07), and changed.** Three critics over the design as
first written found 66 items; the confirmed ones reshaped it, and APP.md §2.1 carries the result:

- *Prove before replacing.* As drafted, a file's plaintext — `vault_id`, `modified_at`, a slot
  region trimmed to a recovery record, none of it authenticated before an unlock (R25, R35) —
  decided whether the working vault was retired, and "same vault, newer" replaced it with no
  confirmation. Now the file is staged, the ceremony proves it on the staged copy (a vault
  unlocks with its own way in, a backup completes setup), and only then is anything retired or
  installed. Every replacement needs the confirmed `replace`.
- *Never let the place be empty.* Retirement was a rename, so a crash between two renames left no
  `vault.eks` and a first-run screen offering to create over the user's real vault under a name
  the app never mentioned. Retirement is a copy under an `O_EXCL` name with a counter; the staged
  file is renamed over `vault.eks` in one step; the retired copies are counted on the status and
  offered on the first-run screen when nothing is kept.
- *Handles.* A rename cannot pass an open handle (Go opens without `FILE_SHARE_DELETE`), and
  handles exist in Broken and during a lock's asynchronous close; the install closes the handle
  and waits on `lockWG` as `openVaultFile` does, and the import ceremony ends Locked because the
  proving handle must close before the rename — the one cost of the design, paid once per import.
- *Open archives.* An archive open under the previous vault would have saved into the new
  registry, or dropped its receipt; an import or a replacement is refused while any archive is
  open.
- *Adopting an older backup.* It rolls the registry back to the export's date; the confirmation
  says so, and the retired copy keeps the newer records for a later `RestoreArchiveRecord`.
- *Tampered, Broken.* The drafted exemption was unreachable (Tampered is known only after an
  unlock, which the import never does on the current vault) and moot once every replacement is
  confirmed; Broken needs `Reopen` first. Both dropped.
- *`VerifyBackup` is not deferrable.* FORMAT §15 requires a backup to be verifiable before it is
  needed; deferring it made the only test of a backup a destructive one. It is in, on a staged
  copy, and inspection uses a staged copy too, so read-only media and files another process
  holds can be inspected (the draft opened the source read-write and locked it).
- *A recovery-only vault still opens.* Refusing every unlock on a setup-needed vault would have
  locked the user out of their archives; the recovery key still unlocks it, only a token or a
  password is refused, and "finish setting up" is the one action.
- *Missing vault, override, data folder.* A configured vault that cannot be opened is named on
  the first-run screen instead of "no vault yet"; an override set wins over a by-hand copy, which
  is said; `ENFOLD_DATA_DIR` now moves the vault too, and §10 says so.
- Smaller: the display name defaults to the current one for the same vault; the dialog says
  "another vault" only when a vault is kept; `FileInfo` counts slots by kind so a confirmation can
  say what is traded away; `CreateVault` over the vault kept here takes the same `replace` and
  builds the new vault as the incoming file, so a failed create leaves the old vault untouched.

**Reviewed once built (2026-09-07), 66 agents, 27 confirmed findings on about fifteen causes, all
fixed.** The one that mattered most: a create from nothing still wrote the keystore at its final
place before checking the ceremony's latch and cancel, so Cancel or a lock trigger during the
derive — a second of "deriving" with a live button — left a complete `vault.eks` whose recovery
key had never been shown, and the by-hand adoption at start then opened it as the user's vault
with a phantom recovery slot. Every create now builds the incoming file and installs it only after
the check, so a create cut short leaves nothing; the price is that a create ends Locked like an
import. Also: `BeginUnlock` refused the recovery key on a setup-needed vault, against §2.1 and
the lock screen's own button (only a token or a password is refused now); `VerifyBackup` had no
reachable entry — its button lived on the Keys page, hidden while locked, and disabled while
unlocked — so it runs from the lock screen; "use it where it is" bypassed the open-archives rule
(`OpenVaultFile` now refuses too) and its confirmation described a copy that was not made; the
replacement confirmation promised a dated copy of a vault kept elsewhere, which stays where it is
(the status says `KeptElsewhere`, the dialogs say so); a file at the vault's place that could not
be opened made "create a new vault instead" fail with `internal` (it is retired instead); the
replacing create installed even when cancelled; setup was not a mutation ceremony (shutdown did
not wait for its commit); an import's reopen failure after the rename left the override pointing
at the old vault (the settings are written before the reopen); a staged copy had no size bound; a
failed retirement could leave a half copy the status counted; "try again" on the missing-vault
screen renamed the vault; the create dialog's replace tick survived a cancel. Refuted: the shared
staging names (every caller runs under the ceremony gate).

**Verified again (2026-09-07, three agents on the fixes).** The create still lost its recovery key
when the reopen after the rename failed — install returned the error, the caller took "nothing
installed" and never minted the URL, while the file and the settings said otherwise. Install is
now total after the rename (settings first, a failed reopen becomes `MissingPath`, a failed
settings save a warning), so a create always shows its key and an import never fails after it is
in place. Also: `replace` guarded the one place only, so a create pointed at the vault's own file
elsewhere replaced it unconfirmed (any existing destination needs it now, and the dialog says
which); create and import were not waited for by shutdown (they are, as `commits`); a
recovery-key session on a setup-needed vault dead-ended every Keys action, since a mutation asked
for a password the vault could not have (a mutation falls back to the recovery key when no usable
token and no password exists); a verify started from the first-run screen never showed its result
(the outcome lives in the page's store, apart from the ceremony); the import dialog stuck in
in-place mode when the file changed to a backup; a phantom retired copy survived a failed rename;
garbage at the vault's place was retired and offered as a vault; the staging names could be chosen
as the vault's path and then removed by the next import; the copy bound was on the stat, not the
copy; inspections shared one staging name. Tests now cut a create short at its prompt and prove
the create's own recovery key opens the vault it made.

**And once more (2026-09-07, two agents).** A reopen that failed after an install dropped the
vault's path and name, so the screen said "nothing has been changed" over a vault just installed
(the path and name stay; only the facts drop); the tampered warning survived the import that is
its remedy (a fresh open clears it); a destination that could not be looked at was overwritten
instead of refused; imports staged under one shared name outside the ceremony gate (every staged
file has a fresh name now, and nothing of the user's is removed to make room); the Busy branch of
an open kept the previous vault's facts; the Busy exception in "use it where it is" also
disarmed the ceremony guard; install failures read as "internal" (a file in use is `vault.busy`,
with a short rename retry); an export could be written under a staging name and swept at the
next start (refused, as is any export into the data folder); the retired-copy counter sorted as
text. On the page: the create dialog asked to replace the missing file while creating at the
usual place (the destination decides now, in one place); a ceremony that failed without parking
was shown nowhere on the first-run card; the elsewhere wording named the wrong file; the page's
path compare was weaker than the core's (it is the same now, `lib/paths.ts`); "try again" kept a
dead ceremony's error; the strip's wording lagged a frame behind the event (the store derives it
from the events, `lib/outcome.ts`, with tests for both).

---

## 2026-09-07 — Passwords: at least 8; forms show their errors after the field is left; first hardware test

**Ruled by the user.** A chosen password — entangled or standalone — must be at least 8 characters,
BitLocker's rule; there was no minimum, and a one-character entangled password went through.
The core refuses a shorter one at submit (`vault.password_short`) and keeps the prompt; the page
judges it first. An existing password is never measured. An entropy estimate (SCOPE) stays
deferred; the minimum stands in for it.

**A design principle for every form, from the user:** a field with something wrong is marked once
the user leaves it — the underline turns red, and beneath it either the requirement already shown
turns red or a line says what is missing — the mark leaves the moment the value is right and
returns only after the field is left again; pressing the button marks every field that would
refuse, an empty required one with "This field is required."; the marks fade like everything
else. APP.md §6 has it; `lib/validate.ts` judges secrets and names; `SecretInput` and `TextField`
carry the behaviour.

**The first hardware test failed after the PIN, twice**, with "the YubiKey went away" and then
"the Smart Card service is not running" — and the log said nothing, because a coded failure was
not logged and the log was truncated at every start. What could be established from the code:
the second message is Windows stopping the Smart Card service when the last reader leaves (it is
trigger-started), which the waiting states treated as a failure instead of an empty reader set
— fixed, in the waits and in `Readers()`; the first is a PC/SC "removed or reset" answer after
the PIN was verified, inside the enrolment's management-key or generate step — which means the
key in 9d was *not* reused (a usable 9d key skips the PIN), so either the token does not report
the 9d key as usable (P-256, touch always, PIN once or always) or something reset the card
mid-way; piv-go holds the card exclusively, so a reset from another process is not the plain
reading. The log now appends across runs and records every ceremony's end with its code and
underlying error, and an enrolment logs what the token holds (slot, algorithm, policies, usable
or why not) and the slot it generates into. The next run tells.

**Verified (two agents).** The page's new checks had overreached in two places that are the
last resort: a recovery key typed with the dashes a word processor substitutes was refused
before the core, which accepts them, ever saw it; and a PIN shorter than six — an existing
secret, which the rule says is never measured — was refused although the card accepts one to
eight bytes. Both are the core's sets now, tested. A stopped Smart Card service was swallowed
silently for the wait's whole hour (logged once, and said on the screen after ten seconds); the
log rotation threw away the newest window (it is renamed aside instead); the enrolment logged a
second full read of the token; the error lines had no accessible name; a dialog reopened after a
refused press showed the press again; the recovery prompt said its rule twice.

---

## 2026-09-07 — The card is never left idle: what the second hardware test measured

The retest with logging said the same thing every time: `verify pin: transmitting request: the
smart card has been reset`, three times in a create and twice in an unlock, always after the PIN
prompt; once the reader itself vanished (`resource manager has shut down`, then `no YubiKey
reader`). The one create that succeeded had its PIN typed in four seconds; every failure had
stood at the prompt for eight to twenty. The user's read — "sort out when the key is held" — was
the right one.

**Measured on the test key** (`tools/pivtool idle`, `busy`; a YubiKey 5.7.4 with an empty PIV
module): an exclusive winscard connection with no APDU survives 5 s and is reset before 6 s; the
reset clears a verified PIN; a probe every 4 s (or 2 s) keeps it alive for as long as tried;
after this program's own close-with-reset the card reopens in 9 ms, so the "busy" answers seen
are not that reset's doing — Windows' own services taking the card for a moment after an insert
or a re-enumeration remain the likely cause, and an open now retries for two seconds before it
parks. Whether the reset is USB selective suspend or the resource manager's idle policy does not
change the rule and was not chased.

**Ruled.** The card is never held idle across a prompt (APP.md §2.2, DESIGN §11 trap 25): `piv`
releases the operation lock while a prompter waits and repeats an operation once after a reset
it meets, reconnecting to the same card; the ceremony probes a held card every 3 s while any
prompt stands, which keeps the connection alive and notices a pulled key within three seconds;
a key gone at any point in the token flow — the PIN, the touch, the management key — sends the
strip back to *waiting for the key* with a note, never to a failure. A second ceremony on a
card whose prompt stands is still refused; a probe is not. `pivtool idle`, `busy`, and `-slow`
on `selftest` stay in the tree as the way to measure this again on other firmware.

**Verified, and what the review found.** The headline behaviour did not work on the real path:
`piv` flattened the prompter's error under `ErrCancelled` with `%v`, and the adapter flattened
it again, so a key pulled during the PIN ended the ceremony as *cancelled* — the fake token
returned the prompter's error verbatim and the test passed. Both now wrap with `%w: %w`, the
fake wraps like the real one, and the adapter has a test for the chain. Around it: a reconnect
that failed left the Card on a closed handle (now *lost*: `ErrNoCard` from then on, nothing
to disconnect or reset), skipped the trap-24 probe (now probed, a busy card retried), and could
hand back the key `Overwrite` was meant to replace when the reset swallowed the GENERATE (now
compared with what was there); the operation resuming after its prompt could meet the probe
and fail as *busy* (the prober is joined first, and the resume waits for the lock); the
"waited for again" loops spun when a reader stayed listed without its card (a doubling pause);
the slot-change ceremonies' unlock half had no such loop (it does); a reset that leaked
classified as *internal* (now the key gone); a password enrolment held the unlocking key across
its prompt (released first); the enrolment's recover path could warn about a verified state a
pulled key took with it (a raw close); the away note stayed over *Probing* (cleared when the key
is back).

**Proved on the test key.** `pivtool idle -seconds 8 -verify-after` and `-seconds 12`: the PIN
verifies after the idle (it failed before the change). `pivtool selftest -default-pin -slow 8
-rounds 2`, run by the user with the touches: the PIN answered after eight idle seconds,
reconnect, VERIFY, touch, ECDH matching the software computation, twice — the exact sequence
every create and unlock had lost.

---

## 2026-09-07 — One vault means one: rebuild only on damage; the recovery key kept once more, and every showing saved, printed, or confirmed

Three rulings from the aftermath of the second hardware test, one of them a format change.

**No second vault from inside.** With one vault per user (2026-09-06), "Create a new vault…" on
the lock screen invited exactly the mistake that ruling forecloses. Create is a first-run action.
What a vault that exists can be is *rebuilt*, and only when its file cannot be opened — present,
and refused by `keystore.Open` — never when it opens, since a rebuild loses the keys the file
holds. The damaged file is retired beside the new vault as `vault-damaged-<unix>-<n>.eks`, a copy
the app names and never reads again; integrity checks and repair are for later, and that copy is
what they will work on. Absent is not damaged (import or create, as before) and tampered is not
damaged (the file opens; the cure is importing a copy).

**Saved, printed, or written down and confirmed.** The reveal offered one button, "I have written
it down", and took the user's word. Now a text file the core writes — after the user is told what
place to choose (safe, secret, reachable when needed; not the vault's folder, not a synced one),
through the native Save dialog and a bound call that carries a handle and a path, never the
digits; a print through `window.print()` and a stylesheet that prints the digits, the vault's
name and the date and nothing else — the one browser output the page invokes (previews stay
without one, DESIGN trap 13: they are decrypted content, and a recovery key is meant to leave the
machine); and "written down" with a second confirmation, because the first click is a reflex.

**Kept once more, under the VMK.** A recovery key shown once is a recovery key on paper, and the
one-vault ruling makes losing it costlier: there is no second vault to fall back on. So the
registry keeps every recovery key wrapped under `KWK_recovery`, a fifth child of the VMK (FORMAT
R3, R38, §7.6; `registry_version` 2, version 1 read and rewritten). The user's reasoning is the
design: *the session's cached keys cannot open it, so a protector must recover the VMK to
authorise a showing* — `RevealRecoveryKey` is a ceremony like a slot change, YubiKey or password,
never the recovery key. It adds no new principal (whoever opens the record holds the VMK), it
changes nothing about losing the keystore (§15), and the record's life is the slot's. The
design critique named the consequence the first draft glossed over: a VMK exposure — a memory
read, a leaked copy plus one of its ways in — is now a recovery-key exposure that no rotation
revokes, since rotation re-wraps a recovery slot from its public keys; the answer is replacing
every recovery slot, then rotating, and DESIGN §5, trap 11, FORMAT R28 and §15 say so now. A
slot made before the rule has no record and cannot be shown again until an unlock through it
hands the keystore the key (which writes the record) or the slot is replaced; the Keys page
says which. Two more things the critique fixed: the reveal holds the handle like a slot change
while the VMK is recovered (`keystore.Unlock` writes the handle's registry pointer; a save
racing it could lose its receipt), and the core — not the page — refuses a create while a vault
is kept (`vault.kept`), so the one-vault rule lives where every rule lives.

**Not done here.** Integrity checks on a damaged copy; an entropy estimate for a chosen
password; a "replace this recovery key" action in one step (add, show, remove, rotate
offered); a Rotate dialog that offers to replace the recovery keys on the removal path.

---

## 2026-09-07 — Third hardware test: a key proves itself before it is enrolled; wrong secrets stay in place; the recovery key's eight cells

The user created a vault with a YubiKey whose 9d already held an Enfold key from an earlier
try, and saw: insert the key, and the recovery key appears. No PIN, no touch. The log agrees —
"token holds 9d … reusing the key in 9d" — the enrolment reused the usable key and went on.
Correct by the letter (the vault needs only the public key) and wrong by any other measure: a
key in the reader was enrolled by being there, and the vault would have depended on a key
nobody had shown to work.

**Ruled.** Enrolling a key — reused or generated, at creation or later — ends with the key
proving itself: PIN and touch, over an agreement with an ephemeral key checked against the
public key that is about to be stored (`token.proof` refuses a mismatch). The PIN is not asked
twice when the management key's VERIFY still stands. A label left empty is the key's serial
number, so two keys never look alike. A wrong PIN is said, not only counted; a wrong password
or mistyped recovery digits are asked for again in place, with the reason — the ceremony is
not the thing that failed. The recovery key is typed into eight plain cells that check each
group's checksum as it is finished, take a paste whole, and keep the digits when the core says
they did not open the vault. The printed sheet has no page margin, so the browser prints no
header or footer of its own.

---

## 2026-09-07 — After the third test: a create ends in the vault; the show button only on a recovery slot; two questions answered

**A create ends Unlocked.** The user created a vault, proved the key, was shown the recovery
key — and was then asked to unlock. The 2026-09-06 ruling that "every create ends Locked" was
the price of building the keystore as an incoming file and installing it after the latch check
(the handle had to be closed for the rename); it was never a wish. Now the installed file is
opened with the recovery key just made and the session published, so the user is in with the
key's dialog over the vault; a lock trigger that landed meanwhile, or a file that will not open,
leaves it Locked with the key still shown. Imports keep ending Locked: the credential spent on
proving a file is not reused to publish a session.

**The Keys page shows "Show recovery key…" only while a recovery slot is selected**, rather
than disabled beside a YubiKey or a password.

**Why rotation is offline for every slot but an entangled one — the user's question.** The
asymmetric design holds: every slot stores a public key, and a rotation re-wraps the new VMK
to it with a fresh ephemeral key — no YubiKey needs to be present, no recovery key typed, no
password known. The one exception is a hardware slot with an *entangled* password: its wrap
key is derived from the ECDH secret *and* the password (`HardwarePreEntangled`), and the
password is stored nowhere — that is what entangling is for — so the re-wrap needs the
password. The slot that unlocked supplies it; any other entangled slot is left *stale* until
its password is given (`RewrapStale`), and the file cannot check a password without that
slot's token (there is no verifier for an entangled password, on purpose: a verifier would let
the password be attacked without the token), so the check that keeps a typo from silently
breaking the slot needs the token in the reader. `RotateOptions.SharedPassword` re-wraps every
entangled slot with the typed password, unverified, when the user says the password is shared.
A hardware slot without an entangled password, a standalone password and a recovery key all
rotate offline.

**Why the old create could reuse a key in 9d without any ceremony — the user's question.**
The same asymmetry: enrolling a key needs only its *public* key, which `GET METADATA` gives
without a PIN, and the keystore wraps the VMK to it with an ephemeral ECDH — the private key
on the token is used only at unlock. Nothing cryptographic required the key's cooperation to
enrol it, so nothing asked for it. The proof of possession added on 2026-09-07 is a rule, not a
requirement of the math: the vault must never depend on a key that was not shown to work, and
a key must never be enrolled without the hand that holds it.

---

## 2026-09-07 — Fourth test's details: a cancel during the touch, Remove greyed by the invariant, the rotate dialog's words, the dialog's ring

The user cancelled while the key waited for a touch and the ceremony sat at "touch your
YubiKey" until the touch came. Two things were wrong. The card call cannot be interrupted —
that was known and documented — but when the key gave up on its own the retry loop asked for
the touch *again*, without looking at the cancellation, so the cancel was never honoured. Every
retry loop now checks the cancellation before asking the card again, the state says
`Cancelling` from the click until the card answers, and the panel says so instead of showing a
button that did nothing. A cancelled ceremony leaves the page at once: no "Cancelled." to close.

Remove is greyed while the invariant would refuse it (`SlotView.Removable`, from
`keystore.Removable` on the plaintext facts), so nobody runs an unlock only to be told no. The
rotate dialog said a key not present would be re-wrapped later; the truth (the 2026-09-07 entry
above): every way in is re-wrapped here and now, and only a hardware key with an entangled
password other than the one that unlocked waits for its password. The dialog box took the
theme's focus ring when focus moved into it — a black frame, and one every dialog showed at a
Shift press; the box is not a control and wears none now, while its buttons and fields keep
theirs.

---

## 2026-09-07 — Measured: a PIV touch wait cannot be cut short from the host

The user cancelled Windows' own FIDO prompt mid-touch and the key's light stopped at once, and
asked whether PIV could do the same — and, if no command interrupts the wait, whether a power or
session reset could. Measured on the test key (`tools/pivtool touchabort`, YubiKey 5.7.4), with
the GENERAL AUTHENTICATE blocked on a touch nobody gave: `SCardCancel` on piv-go's context —
accepted, no effect, the transmit returned with the key's own 6982 at 14.3 s; `SCardDisconnect`
with `SCARD_RESET_CARD` from another thread — the resource manager queued it behind the
transmit, and both returned at 14.3 s; piv-go's own `Close` (disconnect and release) — the
same. FIDO's instant cancel is `CTAPHID_CANCEL`, a message of the HID transport; CCID carries an
APDU and waits for its answer, and PC/SC gives the caller nothing to send meanwhile. A USB-level
power cycle would need the device to be disabled and re-enabled through PnP, which is an
administrator's action and against the least-privilege ruling. Yubico's own SDK says the same
of its touch notification: "this call is informative only, there is no cancelling", and an
operation nobody touches for "times out" — the .NET SDK's KeyCollector guide
(docs.yubico.com/yesdk, *The KeyCollector's touch notification*, read 2026-09-07); Microsoft's
`SCardCancel` page limits it to "requests that require waiting for external action by the smart
card or user", which in practice is `SCardGetStatusChange`.

**Ruled.** The cancel is honoured when the card answers, and the page stops making the user
stand still for it: the touch step says *touch the key, or pull it out, to end the wait now;
left alone it gives up in about 15 seconds*. Both end the call at once — a touch completes the
operation, whose result the cancelled ceremony discards; a pull fails it — and the cancel then
wins over the "insert it again" note. `pivtool touchabort` and `Card.Interrupt` stay in the tree
as the way to measure this again on other firmware.

---

## 2026-09-07 — The pending touch outlives its ceremony; a pulled key's Win32 codes

The 14:42 build made a cancelled touch step say "touch the key, or pull it out, to end the wait
now". The user's answer: do not make anyone stand still at all. Cancel should take effect on
the page at once, and the backend should keep watching the call it cannot interrupt; and since
the person who typed the PIN seconds ago is the same person, the next request should be able
to use the touch the key is still waiting for. Their first sketch split it by the clock —
reuse under seven seconds, otherwise wait for the key to give up and start over — and then
simplified it: reuse the pending touch for as long as the key has not given up, continue it
once when it does, never more; a cancel merely sends the pending touch to the background, where
it ends the moment the key gives up. Two more rulings came with it: a normal unlock is bounded
too — one continuation after the key's own timeout, then an error, never an open-ended wait —
and every step must survive the key being pulled, including the case the fourth test hit: a
PIN typed, the key pulled, the PIN submitted, Windows half a beat behind, and the app showing
"something went wrong".

**Ruled.** The card call runs on its own goroutine, the *attempt*, owning the card, the token,
the handle it opened and its purpose (the kind, the file and the slot). A cancel disowns it and
ends the ceremony for the page immediately; the attempt stands as the pending touch. An unlock
from Locked that begins meanwhile adopts the pending touch of an unlock — the panel opens at
Touch, the key still blinking — and an attempt with an owner asks once more when the key gives
up (the PIN is still verified on the exclusive connection, so the light is back at once) and
never a third time; an attempt without an owner ends when the key answers, releasing what it
holds. The clock plays no part: "still pending" is a fact the code observes, "seven seconds"
would be a guess about the key's timer. Ceremonies that cannot adopt wait for the pending touch
with a note, and so does exit. The `Cancelling` state and its copy are gone. Rounds are counted
per attempt, so an adopted touch with two seconds left gets its one continuation and the total
wait for anyone is at most two of the key's own timeouts.

**Critiqued** (four Opus lenses, each finding refuted or confirmed by a second agent), and
three rulings changed before a line was written. *Only an unlock adopts.* The first draft let
any ceremony of the same vault adopt — "the touch authorises deriving the VMK; what is done
with it is the ceremony's kind" — and the security lens showed the escalation on an Unlocked
vault: cancel *Add a key*, and within the key's window one press of the blinking key shows the
recovery key to whoever is at the keyboard, where today the reveal costs its own PIN. An
unlock adopted by an unlock changes nothing but the wait; what remains — a cancelled unlock
finished by whoever is at the keyboard within two of the key's timeouts — is accepted, and
every lock trigger closes it. *A pending touch holds what its ceremony held.* Every guard that
serialised the one keystore handle keyed on the live ceremony, which the immediate cancel
clears while the attempt is still inside `keystore.Unlock` on that handle: registry writes,
the owed receipts a cancel pays at its end, `Reopen`, the next slot change all had to be told
to wait for the pending touch too — and the unlock's own file lock had to stop turning into
"the vault is open in another Enfold". *The two-round end is a finish, not a park*: the Keys
dialog's Close on a failed step forgets the ceremony on the page while a park keeps it in the
core, and a parked slot change refuses every save receipt until the process restarts. Smaller:
piv-go prints the facility's codes by text, never by number, so the piv-go table needed six
rows of text and the numeric parse serves only what piv-go cannot name; the "outside the
facility" rule is scoped to calls that address a card, since `ERROR_BROKEN_PIPE` from the
context means a remote session without redirection; a key whose PIN policy is *always* asks
for its PIN at the continuation, as its policy means; and `pendingTouch` has a line on the
lock screen only — elsewhere the next ceremony's own note says it.

**Verified** (four Opus lenses over the commit, each finding refuted or confirmed by a second
agent; the ownership, security and piv lenses found the handover race-free, the release
exactly-once and the tables right). Three things fixed after it. *The exit missed a touch it
had itself cancelled:* the shutdown waited for a ceremony's goroutine only when it held the
handle or was installing, but an unlock's card call becomes the pending touch only when the
cancelled ceremony disowns it, so a quit while the key blinked returned before there was
anything to wait for — measured 25 of 25 runs — and the card was left PIN-verified after all;
the exit now waits for any live ceremony's end first (microseconds, since a cancel is
immediate), then for the pending touch. *The adopted panel said "deriving":* the unlock's
Deriving step was set after the adoption as for any credential, and the adopted attempt, already
inside its card call, fires no touch prompt again, so the page showed a static ring where the
docs promise the touch; the Deriving step is skipped for an adopted attempt. *A backup import
whose enrolment proof was cancelled at its touch leaked the staged copy and its exclusive
handle:* the proof's attempt was built by hand without the ceremony's cleanup and holds no
handle, so nobody closed the copy or removed it; the ceremony's cleanup now rides on every
attempt it starts, run only when the attempt ends unowned, and the import closes the handle a
proof's attempt does not hold. Smaller: the lock screen's quiet line had taken the global
`.pending` banner class; §6 said a create waits where it is in fact answered with
`token.pending`.

The "something went wrong" was three return codes the log caught in the pull's half-beat:
`ERROR_GEN_FAILURE` from piv-go's VERIFY, `ERROR_BAD_COMMAND` from the package's own preflight,
and `SCARD_E_NO_SERVICE` when the release tried to reset a card whose reader had taken the
service down. Win32 codes come first, the `SCARD_` ones after; neither layer mapped the former
(DESIGN trap 26). Now every return code outside the `SCARD_` facility is the key gone, the
facility's own "not talking" codes likewise, and a reset that fails because the card is not
there is not a failed reset: a card without power holds no verified state.

---

## 2026-09-07 — The same VMK adopts: the user's ruling over the critique's

The first hands-on test of the pending touch was on the Keys page: cancel *Show recovery key*
at the touch, click it again — and the panel said "insert your YubiKey" with the note that the
key was still answering the cancelled request, then asked for the PIN. That was the critique's
ruling at work (the entry above: only an unlock adopts), and it was not what the user wanted:
"reuse" meant the normal flow with the PIN skipped, since the connection is still verified, and
one timeout's retry. Asked whether the escalation the critique named — cancel *Add a key*, and
whoever is at the keyboard presses the blinking key under *Show recovery key* — was the reason,
the user ruled that the boundary that matters is the process: so long as the PIN-verified,
touch-waiting state cannot be taken over by another program, the rest is acceptable. It cannot:
the connection is exclusive for as long as the touch is pending, and its release resets the
card. The exit waits for it (the entry above), so the process does not end under it.

**Ruled.** Any ceremony that agrees on this vault's VMK through one of its hardware slots
adopts the pending touch of any other such ceremony: an unlock from Locked, or the unlock half
of a slot change, an export or a reveal on the open vault. The panel opens at the Touch step;
the one continuation stays with the attempt. An import's, a verification's and a proof's
agreement are never adopted and never adopt. What remains — a cancelled touch finished for
another purpose on the same vault, within the key's window, by whoever is at the keyboard —
is written into APP.md §2.2 as the user's ruling, with the reasons: the vault is already
Unlocked or was seconds ago, the PIN was that person's, and every lock trigger closes the
window.

Smaller, from the same test: the strip said "two YubiKeys are inserted" for any number above
one; it says "more than one" now and does not count.

---

## 2026-09-07 — Takeover audit: nothing reaches a held card; the release gap was real and is closed

The user asked for an audit of the one thing the pending touch must never allow: another
process taking over a YubiKey that Enfold holds PIN-verified — during the PIN prompt's
keep-alive, inside the touch wait, as a pending touch — and getting a shared secret with one
touch. Two halves: an Opus workflow over the code and the PC/SC documentation (read-only), and
measurements on the test key with two new `pivtool` commands — `hold`, which holds the key the
way the app does and releases it one of four ways, and `probe`, which is the other process:
can it connect, in which share mode, and is the card verified for it (SELECT, GET SERIAL, the
retry-free empty VERIFY; nothing else).

**Measured** (YubiKey 5.7.4). While held — idle-verified with probes every 3 s, or inside the
touch wait — every `SCardConnect` from the other process answers `SCARD_E_SHARING_VIOLATION`,
shared, exclusive and direct alike. Killed while idle-verified, the card is unverified for the
next process within milliseconds; killed inside the touch wait, it stays "in use" until the
GENERAL AUTHENTICATE runs out (about 11 s more), then unverified: Windows resets a dead client's
card. **The release was the hole.** `Card.Close` was piv-go's leave-card disconnect followed by
a fresh shared connection that reset the card, and between the two the card is powered,
verified and unowned: a process spinning on `SCardConnect(EXCLUSIVE)` won that gap in one run
of five and held a PIN-verified card, while Enfold's reset failed with a sharing violation and
warned "still verified" — true, and too late. A control run with piv-go's close alone showed the
probe seeing `verified=true` at once, so the probe does see what it claims to.

**Ruled and shipped.** The reset goes on the exclusive handle itself:
`SCardDisconnect(SCARD_RESET_CARD)` on piv-go's own handle, reached by reflection (the
experiment's `Interrupt` already did it), so there is no moment in which the card is verified
and unowned; the two-step release stays as the fallback when the handle cannot be reached or
reset, and its warning stays with it. Measured after the change: fourteen runs of fourteen, the
spinning process connected only after the reset and found the card unverified — eight idle
releases, one across a touch wait's own end (the pending touch's release), six in the
experiment before it shipped. DESIGN §11 trap 27 carries the numbers; APP.md §2.2's claim that
the pending touch never crosses a process now cites them instead of asserting them.

**Audited** (three Opus lenses over the code and Microsoft's and Yubico's documentation, each
finding refuted or confirmed by a second agent). The holds were found sound end to end: the
exclusive connection and the transaction piv-go never ends refuse every share mode; nothing
without a handle can reset the card; the PIV applet has no path from the HID interfaces; the
keep-alive never lets go of the connection; the one reconnect follows a reset that already
cleared the PIN and preflights with another; `Open` resets, `dirty` is marked before the VERIFY,
a verified state this Card did not create is never trusted, and the exit waits. Five things
changed after it. *The long way's reset connection was the one connect never retried, and it
was shared:* a sharing violation at that instant ended the attempt with a warning, and a
program that won the gap in shared mode was co-resident while the card was reset; it connects
exclusive now, retries for two seconds, asks the card, then resets — measured, it recovers from
a momentary intruder and warns of a persistent one. *No service was taken as no power:* the
verdict now comes only after two seconds of retries, with the one unmeasured case (an
administrator's restart with the key in) written down. *The reflection could degrade in
silence:* `TestPivGoHandleLayout` pins piv-go's field layout in `-short`, and a release that
fell back is logged. *A reset declared from a return code:* on the exclusive handle the code is
trustworthy and the seventeen runs are its confirmation; the long way asks the card first. *A
recovered panic could leak the held card* — every flow closes its card before returning, so
only a panic leaves one — and a ceremony's end now releases whatever it still holds, a disowned
attempt having taken its card out of the ceremony's hands first.

---

## 2026-09-07 — Motion: one vocabulary, a full stop at the unlock, the native picker styled

The user asked for the app to move: the unlock, the lock, the pages, the rail's hover, press
and selection, the menus' drop and their fade, and link-style buttons that darken on hover.
The ruling is one vocabulary rather than a set of effects — tap 90, hover 120 in and 160 out,
leave 100, fast 140, move 220, settle 320 — with three rules: enter eases out and leave eases
in, nothing travels more than 12 px, one thing at a time. The unlock gets the one deliberate
pause in the app: the check stays 320 ms before the scene changes, so the ceremony ends with a
full stop instead of a cut. The menus asked for a decision: the system's own select popup
cannot be animated, but Chromium 135 made the picker a styleable in-page element behind
`appearance: base-select`, and the runtime here is 152 — so the `<select>` stays native with
its keyboard and its accessibility, and the list falls 4 px and fades in whole, which is what
the user asked for over a sliding reveal. The hover colour of a link-style button had been the
accent's *hover* shade, which is brighter; it is a darker ink now, the way a link is expected
to answer. `prefers-reduced-motion` zeroes everything, the settle included. APP.md §6, Motion.

---

## 2026-09-07 — The save bar, the settings page's shape, and what a toast is for

The settings page saved every control on change, squeezed its labels to a word a line when the
window narrowed, and kept its right column at a fixed width whatever the window did. The user
asked for a page that survives being narrowed, and for a save bar — edits staged and named,
saved together — designed after the one in their other project's admin pages (the per-user and
per-role permission lists), which an Opus agent read and summarised so that only its principles
crossed into this one: dirty is derived by diffing, never stored, so an edit put back by hand
un-dirties itself; the bar lives in flow at the foot of the scroll pane and sticks there, so it
can never cover the last row for good nor the rail; it names the changes rather than counting
them, folding what does not fit into "+N more…"; only editable fields count; validation is
delta-aware — a new problem blocks Save, an old one is shown; invalid explains itself in the bar
and at the field, never by a greyed button alone; busy is a label swap; success and failure are
not the bar's to announce; Discard is instant and unconfirmed.

**Ruled and shipped** (`SaveBar`, `store.settingsDraft`, APP.md §6 "The save bar" and
"Responsive"). The bar rises 8 px and fades in, sinks and fades out, frosted at 88% over a blur,
12 px above the pane's end with 12 px of the columns' own padding above it — the first draft
had the columns shrinking to the pane (`flex: 1; min-height: 0`), which put the in-flow bar
after a squeezed box and sent it to the middle of the page on scroll; the columns grow and
never shrink now. A *Vault* card with an editable name gives the invalid state a real case (an
empty name; spaces at the ends are allowed while typing, never a change on their own, and
stripped when saved). The page's two columns merge under 840 px of body and a row stacks under
470 px of card, by container query, so the window's minimum of 880 × 560 always holds every
control. Ctrl+S saves. The draft survives a visit to another page.

Three smaller rulings from the same session. *The recovery-record slider*: its label says the
number alone, close beside it, and the row's line says the rest ("Recommended: 3%; 0% is off.
Applies to exports made from now on."); a tick at the recommended value and an instant tooltip
were built and then removed — the label is the value, and a lone tick reads as a stray mark.
0% is accepted now: SCOPE calls the record optional, and the core had refused anything under 1.
The setting is stored but consumed by nothing yet — the record is a planned parity sidecar
beside exports, never a field of the envelope. *No "Settings saved." toast*: the bar leaving is
the confirmation. *Toasts*, for whatever comes next: only for what the page cannot say in
place, at the top of the window and centred on it — not on the content layer — dropping in a
few pixels as they fade and rising as they leave; the bottom-right ones of today move when next
touched.

---

## 2026-09-07 — Quit goes out of sight before it waits for the key

The retest: the pending touch works, and quitting from the tray while the key blinked froze
the whole window for the key's timeout — the exit's wait for the pending touch ran inside the
shutdown hook, with the window up. Killing the process instead left the key unreachable for
every program for the same fifteen seconds, which is not ours to fix: the card is executing
the GENERAL AUTHENTICATE, and the resource manager holds the dead client's connection until
it answers (trap 27's measurement). Ruled: Quit hides the window and the tray first, then
resolves, then waits unseen (`AwaitPendingTouch`), then ends — the process lingers invisibly
for at most the key's timeout, releasing and resetting the card itself. Logoff does not wait:
Windows resets the card at cleanup, measured, and gives a process only seconds anyway.

---

## 2026-09-07 — Revision 2: one entangled password for the vault, secrets under the VMK, the inspector, the recovery key's ID

With a test vault holding nothing, the user reopened the contracts while reopening is free.
Six rulings, one of them against the user's first proposal and one reshaped.

*The Archives page becomes the vault's inspector* — it already lists registry records, so it
grows rename, description, the full path with a foreign-platform reading, created time, KID and a
details modal — and gets the destructive pair the 2026-09-06 entry had deferred: *Forget key*
as a soft delete with thirty days' retention, and *Delete archive*, which removes the file only
after reading its envelope's `archive_id`. Confirmation is the archive's name typed; no
ceremony, since nothing cryptographic needs the VMK and the brakes are elsewhere. The raw
archive-key reveal the user sketched was declined: nothing consumes a bare key, and the sharing
feature's manual form is a one-record keystore export.

*The entangled password is one per vault* (the user's judgement: it is a password people keep,
and several of them add nothing against the threat it exists for). The chain is split so its
Argon2id key stands alone and is kept under the VMK — the user's idea — which makes changing it,
switching it, enrolling a key and rotating the VMK offline, and deletes the stale-rewrap
machinery. *Secrets get a section*: recovery escrow, the password's key and the retired VMKs,
under one `KWK_secrets`. *VMK history* replaces the user's per-backup wrapped VMK: a backup is
this vault at some generation, and knowing every generation's VMK opens every backup of one's own
without the sheet. *Merge records* with a selectable list joins *Import*. *Rotation keeps no
copy*: the user's new-file-then-rename with the old file retained was declined — the A/B flip is
already that, and a retained copy re-opens the removed slot; the dialog asks for a backup
instead. *The recovery key gets an ID* like BitLocker's, on paper and at the prompt.

Written into FORMAT.md Revision 2, APP.md §13 and DESIGN traps 28–30, to be critiqued and
then implemented; nothing is kept compatible with the vault that exists today.

**Critiqued 2026-09-07** — five Opus lenses (cryptography, keystore format, app flows,
documentary consistency, implementability against the code), 59 findings, 46 confirmed by two
independent verifiers each, 12 after merging, folded into FORMAT, APP and DESIGN in place; §18
keeps the rationale. What the critique changed:

- **§8's rotation was never amended.** The secrets section is under `KWK_secrets = HKDF(VMK)`, so
  a rotation must decrypt it under the retiring VMK, keep `K_P` for step 4 and re-encrypt every
  kept record under the new key — or the entangled key and the whole history are unreadable
  after one rotation and the offline promise dies with them. Steps 3 and 4 say so; the history
  record is keyed by the generation the retired VMK held; generation 1 is the first.
- **R38's orphan rule would have pruned `K_P` and the history** at any slot write (the shipped
  `pruneEscrows` keys purely on `recipient_id`). The rule is now kind 1's alone.
- **An export carries kinds 1 and 3, never `K_P`.** `K_P` survives every rotation, so an export
  that carried it would hand the vault's second factor to whoever leaks the export, for good;
  the history is the vault's memory of itself and a rebuilt vault keeps it — the synthesis had
  proposed leaving the history out too, and it was kept, since nothing in it opens more than the
  export's own recovery key does. An export's header says `entangle` 0 and adopting it chooses
  the entanglement afresh.
- **The header got its bytes**: 32, the layout in §6, R24's bounds only while `entangle` is 1,
  the salt redrawn at every change, authenticated by the derivation and by R25 — never by a
  record's AAD, which would have made the switch need the standalone password typed.
- **"Security is unchanged" was false**, and is replaced by what the design trades: `K_P` no
  longer depends on `H`, so the Argon2id grind can be run before the token's curve is broken —
  the same work, earlier — and a VMK holder reads `K_P` and keeps it across rotations. This
  overturns the 2026-08-30 property that `H` gates the Argon2id step, knowingly, for the offline
  operations; the answer to a VMK exposure is now three steps, the middle one a password change.
- **The slot invariant reads the header**: with the password on, every hardware slot's set
  contains it, and turning the password on in a vault of hardware keys alone is refused until a
  recovery key exists.
- **The retirements are complete**: R7, R29, R30, the deferred rotation, `rewrap_stale`,
  `rotation_pending` (reserved, written zero, ignored), the *Diagnosis* of §6.2 (a generation
  mismatch is tampering now, never "this key is behind"), `Keys.RewrapStale`, `SlotView.Stale`,
  `Escrowed`, `vault.no_escrow`, `EscrowOpenedKey`, `BeginEnroll`'s `entangle`; the record
  fields stay on the wire as zero so the record size and the AAD span do not move.
- **The secrets section is byte-exact**: a 53-byte AAD, the generation little-endian in `id`,
  zero tails checked, records sorted by kind then id, exactly one `entangled_key` iff the header
  says on.
- **The API carries the switch**: `VaultStatus.Entangled`, `Keys.EntangledState`, and the
  `Details`, `CheckFiles`, `InspectRecords` / `MergeRecords` / `DiscardRecords` methods the
  inspector and the merge needed and the first draft had not listed.
- **Merge** proves a file by trial against the current VMK and the history (the superblock's
  generation orders, never decides), needs a ceremony for this vault's VMK, asks the recovery key
  for a later-generation backup, keeps local values where the two differ and says so, and never
  takes the copy-describing fields.
- **Forget and delete** have four outcomes, of which only a proven match or a proven absence
  touches the record; an unreadable file never drops a key. The purge runs once, at the end of an
  unlock, on the write's own `modified_at`, so no Save on one archive destroys another's keys.
- **`last_path` is never auto-probed off local fixed volumes**, and `lastExportAt` is
  `{vaultId, at}` in the settings file, a convenience that gates nothing.

One finding was left as ruled: the critique argued the old entangled password should be asked
before a change or a switch-off, since a recovery-sheet holder can otherwise clear it and the
check is now one Argon2id run; it stays unasked, because whoever holds the VMK can enrol a way
in of their own already, so the check is friction and not a guard. The alternative is written
into APP.md §13 should the ruling be revisited.

## 2026-09-08 — Revision 2 implemented: kdf → format → keystore → app → frontend, the contract, the second clean-room check

The critiqued docs (ea0bc71) were implemented in one pass, layer by layer, without the user in
the loop: five Opus readers mapped what each layer had to change; one synthesis wrote a
cross-layer contract (exact Go and TS signatures, the order of work, per-layer acceptance tests,
the removals, sixteen open questions with rulings); two checks — one against the docs, one
against the code — found six blockers and ten majors in that contract before any code was
written (the merge had no way to re-wrap an incoming archive key; the forgotten-record write
guard blocked Restore; the rotation step omitted the identity re-wrap; the entangle mutations
took no R25 freeze; an export from an entangled vault would not have opened; `BeginEnroll`'s
real signature; `Keystore.size` already existed; `EncodeSlotRegion` and `Create`'s `u.kp`), all
folded into a binding amendments file. Then ten implementers in sequence (kdf and format in
parallel), each followed — at keystore, app and frontend — by an adversarial reviewer and a
fixer: 72 files, +8 197 / −2 053, every layer green under `-short`, `-race` for keystore and
app, `tsc`, `svelte-check` and the production build; `wails3 build` produces the exe.

What the reviews changed after the fact, worth knowing when reading the code:

- `AddSlot` no longer wraps from the handle's cached `K_P`: it re-reads the kind-2 record under
  the live registry (`entangleKey`), because a change on another `Unlocked` over the same file
  replaces the record without moving the generation. `Rotate` lost its entry guard for the same
  reason (step 3 recovers `K_P` from the section anyway). `AddFirstWayIn` refuses a vault whose
  header already carries an entanglement.
- A token unlock now sets `CeremonyState.Method` on every mutation ceremony, not only at the
  lock screen; the presence probe is bounded to one in flight (a global slot, reaped when the
  abandoned probe answers); a `DeleteArchive` claims its record under the mutex before the file
  work (`archive.busy` for anyone else); a merge whose incoming version KID this vault already
  holds under another archive drops that version rather than aborting; registry writes that
  change nothing no longer commit, so an unlock or a repeated Forget never restamps
  `modified_at` (R35).
- The Forget/Delete dialog works from a snapshot of the row (a forgotten record leaves the list
  the instant the write lands); both actions close an open archive first, asking about unsaved
  changes; the inspector's draft carries its baseline and re-stages when the record changes
  under it; the lock screen names the tampering cause.

Deviations from the contract the implementers recorded and that stand: the purge is its own
registry write beside the receipts' (the two fail differently), skipped when nothing would drop;
`archive.name_invalid` was minted (the only name code was a file's); a Delete of a record with no
`last_path` answers `archive.file_unreachable`; a record forgotten in the *other* vault merges as
an ordinary row (only this vault's forgotten records are unticked); `SetEntangled(true)` on a
vault already on behaves as a change; `HistoryGenerations` sorts numerically (section order is
by little-endian bytes); `ForeignRegistry.Tampered` is logged, not yet shown in the merge dialog
(no view type carries it — a 1.1 item); the rotate dialog's pre-selected backup performs the
export and then the rotation in one press. Two doc lists were widened by the code and are
recorded here as amendments: `CeremonyState` gained `Method` and `RecoveryID`, `FileInfo` gained
`RecoverySlots` and `Generation`, `VaultStatus` gained `TamperedReason`; APP §6's lock-screen
list lost `SwapKey`; `Keys.Export` of APP §3 is the shipped `Keys.ExportBackup`; FORMAT §6's
"the app's settings" became "the app's defaults" (no Argon2 knob exists). The merge's trial order
is APP §13's literal one — the current VMK first, then the history descending — over the
contract's "the file's generation first". A pre-existing form quirk was found and left: when one
prompt directly follows another, the new field shows "This field is required." before anything
is typed (`SecretInput`'s blur handling; not R2's).

**The second clean-room check** (SCOPE "Before the format is frozen" item 1, reopened by R2):
`tools/kdfvec` was rewritten for the new chain and the vectors regenerated; a test pins that
every unchanged subtree — the hybrid slots, the subordinate keys, the archive keys, the wrapped
VMK — is byte-identical to the pre-R2 file, so the regeneration touched only what R2 claimed. A
second implementer, given FORMAT §1, §3, §3.3 and §7.6 and `kdf-inputs.json` alone, re-derived
the changed subtree in its own Go module: **39 of 39 values identical**, including the 512 MiB
anchor. Its eight recorded ambiguities produced two sentences and one vector fix: (1) no
sentence said how a P-256 private scalar's bytes map onto the integer — §1's blanket
little-endian rule pointed one way, `crypto/ecdh` the other, and a wrong choice still yields 32
plausible bytes; R5 now says big-endian, as `NewPrivateKey` takes it. (2) `entangle_salt`'s width
was stated only in §6, which the implementer was not allowed to read; §3.1 now says 16 bytes.
(3) The vector file sealed its three secrets records under one key with one pinned nonce — the
exact GCM nonce reuse R22 forbids, modelled in the reference file; each record now has its own
pinned nonce and the vector test refuses a file where two coincide. The other five were
conventions of the vector file (which scalar is the slot's, the bare 65-byte public key, which
password the kind-2 record holds, what "retired generation" the single-generation file pins) and
one implementation constraint (NFC without `x/text`), all resolved by the inputs' own note.

Not yet done: the hardware test on the test key (the existing test vault is a registry-v2 file
with the old header and will be refused; it is recreated), and the user's pass over the new
screens.

## 2026-09-08 — After the first look at Revision 2: password and PIN on one card, the touch cached five minutes, a compression method per archive, the create flow

The user's first pass over the built Revision 2 changed three things on sight.

*Password and PIN on one card.* The lock screen asked the vault's password on card 2, then the
PIN, with a button reading "Unlock with YubiKey — the vault's password first" (truncated at the
width it was given). Ruled: one card, two fields, one *Continue*; the PIN goes first and is
verified at the card (`Card.VerifyPIN`, a VERIFY with no touch) before the password is used, so
a wrong PIN marks only the PIN field and moves nothing else — the password stays in its field as
an ordinary editable masked input and goes out, in whatever state it is in then, only once the
PIN is right; a wrong password, known only after the touch, empties and marks its field and asks
no PIN again; the button says *Unlock with YubiKey* whatever the switch. The user's own
refinement: "verify the PIN first; if it is wrong nothing needs to go further, the UI does not
jump, the password just stays there." The
security question was raised and settled by the user's own reading: the password already lives
in the core's attempt for the whole unlock and `H` beside it, so a PIN held a second longer in
the page moves no boundary; the core's prompt contract is untouched and the PIN still crosses
the raw channel once.

*The touch cached, with a clock.* A wrong entangled password can only be known after the touch:
`K_P` is under the VMK, and a verifier for it is deliberately absent (it would be an offline
oracle for the password, the one thing R2's trade did not give away). So a wrong password cost
a second touch. Ruled: the attempt caches the touch's `H` per `epk` in the token wrapper it
hands the keystore, releases the card, and re-derives on the retry — no PIN, no touch — for
**five minutes from the touch**, whatever happens in between; the deadline zeroes the cache and
ends the ceremony at the lock screen's first step. The user's own framing of what the clock is
for: not a defence against reading memory (five minutes is a window nothing stops) but a bound
on how long a hardware-verified state can be used without the password. No keystore change:
the token the keystore calls is the app's, and memoising `ECDH(epk)` there is where the cache
belongs.

*A compression method per archive.* "Store files raw (for already-compressed media)" was a
checkbox whose label described the default — already-compressed media is detected by sampling
and stored raw by itself, per file (DESIGN §9) — while the bit itself was trap 8's "every file
raw". Ruled: a five-segment method control (Store · Fast · Normal · Better · Best, Normal
preselected) in the create dialog, the level carried in the record's policy bits 3–5 so that
every writer of the archive compresses the same way (the level was a writer property until now,
recorded nowhere). What the compression layer offers, checked: four presets (the pure-Go zstd's,
not 22 levels), a match window from 1 KiB to 512 MiB that stays automatic by preset and is not
recorded (DESIGN trap 16 caps the reader at what this program writes), and the small-file
dictionary whose threshold the Settings page already carries. The window may become an advanced
per-archive choice later; not now.

*The create flow.* Name and File side by side let the path be chosen before the name and fell
back to `archive.efd`. Ruled: name and method first, then *Create* opens the native Save dialog
with `<name>.efd` prefilled in the folder last used; a chosen path where a file already exists is
refused in place — the archive layer creates with `O_EXCL`, and Enfold never overwrites a file it
did not make, whatever the dialog's own replace prompt said — and the user is asked for another
name.

Hardware: the user recreated the test vault on the test key with the entangled password on; the
unlock chain (password, PIN, touch, adoption) runs on the real key.

**Landed the same evening** (one Go implementer, one frontend implementer, one reviewer: four
minors, applied). Facts the code fixed that the ruling left open: the ceremony's own VERIFY sets a
one-shot *fresh verify* in `internal/piv` that the next agreement spends — a key whose PIN policy
is *always* consumes the card's verified state on one operation, so "skip the VERIFY when
verified by us" alone would have looped on a second agreement; `Card.VerifyPIN` answers
`Verified: true` with no retry count (a verified card answers the empty VERIFY with success, the
rule `PINStatus` already states); a matched key the design refuses is refused straight after
probing, before any PIN is typed; the deadline reaches the page on `VaultStatus.Note`, since the
ceremony is gone by then; the clock is armed only when the attempt carries a password; the
enrolment's proof of a *new* key keeps its in-`ECDH` PIN (it is not a way in and asks no
password). On the page the card's body is keyed on what it shows, not on the step, so the
password field survives the PIN prompt's departure and the password prompt's arrival; the
auto-send judges the field first (an empty password is marked, not sent). `Shell.SaveFile` gained
a directory argument (Wails' `SetDirectory`). A test-runner flake was found and is not the code's:
about one `go test -short ./internal/app/` in four ends with a `TempDir` cleanup error under
`%LOCALAPPDATA%\Temp` — the on-access scanner holding a freshly written file — and is clean with
`TMP` pointed at the excluded folder.

## 2026-09-08 — The archive index is a tree: directories are records, files hang off them by id

The user, seeing *Create folder* specified as a page-side fiction, asked whether the index was
"the object key of an object store" — it was: every file record carried a full path and folders
were the prefixes, so an empty folder could not exist, a folder's modified time was lost, a
folder rename rewrote every record under it, and a created folder vanished at save unless a file
landed in it. The user ruled that a standalone folder must exist on its own, indexed without
reference to any key. Two shapes were weighed: explicit directory records beside path-keyed files
(RAR's and zip's: a directory entry per folder, files still by path), which keeps two sources of
truth and still rewrites every file on a folder rename; and a real tree, files and directories
hanging off a parent by id, the path a derived thing. **The tree was chosen**: one record per
directory (`dir_id`, `state`, `parent_id`, one-element `name`, `modified_at`, `revision`,
`last_writer`), `parent_id` on every file record, the root implicit at id zero, R20 reduced to
one path element with the 4096-byte bound moved to the joined path, and R39 stating the tree's
invariants — live parents only, sibling names unique under simple case folding (the platforms
this project extracts to would fold `A.txt` and `a.txt` onto one file), no cycles, depth at most
255, a deletion tombstoning the subtree in one write, nothing ever derived from a prefix.
`index_version` becomes 2 and 1 is refused: only test archives exist. What it buys beyond the
user's ask: a file or folder move is one record (`Move` ships, closing the deferred "folder move
as one operation"), folder times round-trip through extraction, and a future file-level merge
sees a rename as one field change. Compression, the STREAM layer, the free map and the keystore
are untouched: the change is the index alone — the encrypted metadata, as the user guessed.
DESIGN trap 31 records the model that was left behind. To be critiqued, then implemented.

**Critiqued the same night** (three Opus lenses — format, archive layer, app — 14 findings
confirmed by paired verifiers, 12 after merging, all folded in place). What it added: R39 now
binds identities (no all-zero id, no repeated id, one id space across both tables, fresh random
ids never recycled) and states the reader's order (identities, then chains, then files); the
writer holds the same invariants — the index encoder refuses a bad tree, and every staged change
that names or re-parents a record re-checks the whole subtree beneath it for depth, joined path
and case-folded sibling uniqueness against the transaction's own index; R20's element bound is
255 UTF-16 code units (what NTFS counts) rather than bytes, with the APFS/ext4 cost written down;
a directory's `modified_at` is the folder's own time and no change advances it (R32 gained the
directory tombstone's rule; SYNC notes that a directory has no tie-break); R33 keeps the record
order and every id under compaction and rotation. In APP: the root is the all-zero hex id at the
bound boundary and is never acted on; `Crumbs` runs root-inclusive down to the folder shown and
the page draws the breadcrumb from it alone, walking it upwards when a folder it stands in went;
`AddFolder` enters an existing directory whatever the policy and kinds that differ never replace
(`file.kind_mismatch`); `Move` and `Rename` are pre-flighted whole against R39 (`file.exists`,
`file.move_into_self`, `file.tree_bounds`, `file.not_found`); a deleted directory is one overlay
entry and one greyed row, nothing may be staged beneath it, and un-staging a staged directory
returns what was moved into it; extraction plans a set ordered parents-first, creates folders
because their records are live, sets times deepest-last on folders it made, and fails whole at
plan time on a containment miss; the file drop carries a directory id, never a path.

**Landed in Go, 2026-09-09** (format → archive → app, one Opus implementer each, a reviewer with
six minors, all fixed): `index_version` 2 with `DirRecord`, `ValidateName` in UTF-16 units, R39
in six passes (identities, fields, chains memoised, files, folded siblings by a fold-key map that
a test pins against `strings.EqualFold`, joined paths) run from both `Encode` and `DecodeIndex`;
the archive layer's `Tx.AddDir` / `Delete` of a subtree / `Rename` / `Move`, `Children` and
`Path` in place of the whole-name lookup, `Compact` and `RotateKey` carrying the tree; the app's
merged view rebuilt per call, `Page` with root-inclusive `Crumbs`, `CreateFolder` as a staged
`Tx.AddDir` returning at once, the policy rules, `Move` refused whole, extraction's ordered set
with times only on folders it made, the drop by `dirId`. Two deviations worth the record: a
file's `modified_at` is now the content's clock — an add, a replace and a deletion advance it, a
rename or a move does not (§11 amended; Explorer does not move a file's date on rename either);
and the archive layer checks sibling uniqueness by scanning both tables with `EqualFold` per
staged change, O(records) — fine at this size, a per-parent map if a folder ever holds tens of
thousands. `CheckNames` offers a directory by a trailing `/` on the name. The frontend follows.

**And in the page, the same morning** (one implementer, a reviewer with nine findings — one
major: a failed listing left the page standing in a folder it never showed — all fixed): the
folder is a directory id, the breadcrumb is `Crumbs`, a created folder is the core's record, rows
carry folders with the sum beneath, a deleted folder is one greyed row, Rename and Delete take
folders, a drag onto a folder row or a crumb is `Move` with its refusal under the target,
*Extract all* sends the root id, the drop carries `dirId` and a per-path kind the shell now stats
(`main_windows.go`), the collision dialog names kinds and greys *Replace* across kinds, and the
per-item outcomes have a surface the docs had not named: a *What happened* dialog, opened for
failed and skipped items alike (a skipped subtree is one line for its top and would otherwise
vanish; narrowing it to failures is one line). Left open, small: *Extract all* is no longer gated
(the file count cannot say whether the tree holds anything — a record count on `ArchiveStat`
would), Move has no keyboard path, and the mock's Discard does not revert a staged move.

## 2026-09-09 — Operations commit at once (the staged model retired), the extract dialog, print detection, the details modal

The user, on the built tree: "is the confirm-changes mechanism really necessary? WinRAR has
none — an add needs only a Cancel, a delete a warning that says what is being permanently
deleted." Weighed: the staged model bought a multi-step batch published in one commit and a way
to drop it whole, at the price of a dirty state nobody else's archiver has — a pending bar,
*Save changes* and *Discard*, an expiry prompt with extensions, a per-archive cap, an overlay
with a precedence vocabulary and un-staging rules, and the question "did I save?" that every
archiver answers by never asking it. Per-operation commits keep every atomicity the format
gives (one commit per operation, all-or-nothing, a crash leaving the previous index) and cost a
few milliseconds of index rewrite per rename. **Ruled: each operation is its own transaction**,
committed at its end; *Cancel* aborts an add or a replace (the bytes it wrote lie in extents the
committed free map still holds free); a delete asks first — files and folders counted apart, "a
folder takes everything beneath it", "this cannot be undone" — and then commits; the overlay,
the pending vocabulary, `Save`, `Discard`, `KeepOpen`, `archive.expiring`, `Dirty`, `CapAt` and
`SessionAlive` go; `ArchiveStat.Records` arrives so *Extract all* can be greyed on an empty
archive. Progress is by bytes within the file in hand — the bar had stood still for a whole file.

*Extract all* extracts from the root straight into the chosen destination, never into a folder
it makes on its own. The user asked whether the picker could prefill the archive's name when the
user makes a new folder; the native picker cannot (Wails exposes no such hook and the dialog's
*New folder* is its own), so the page gets an extract dialog with an editable destination
prefilled from `lastExtractFolder`, *Browse…*, and one action that appends `\<archive name>` —
WinRAR's destination field, in effect.

The recovery key's saved and printed name is `Enfold Keystore Recovery Key <ID>.txt` — the
user's choice, BitLocker's own shape ("BitLocker Recovery Key 5A58C3B0-…") — the key's ID and
not the vault's name; the same string heads the file and the sheet, and `document.title` carries
it into Print to PDF. Whether a print was
submitted or cancelled — which BitLocker knows — is read from the print spooler: the shell
snapshots every local printer's jobs before `window.print()` and polls for three seconds after
`afterprint`; a new job, even one that later fails, is a submission, and only an unreadable
spooler falls back to the second question.

The details modal loses its column of *Copy* buttons for selectable values with a right-click
*Copy*, wraps the hash, reads *N/A* for an all-zero one, scrolls as a whole, and shows at least
three key versions before that table scrolls. Sorting is still to be designed.

**Landed the same morning** (one Go implementer, one frontend implementer, a reviewer with twelve
findings — one major, a doc sentence the code had outrun — all fixed): `beginOp` / `commitOp` /
`abortOp` make every operation one transaction with the receipt-owed path untouched; the overlay,
the pending vocabulary, `Save`, `Discard`, `KeepOpen`, `archive.expiring`, the cap clock,
`Dirty`, `CapAt`, `SessionAlive`, `DirtyArchives` are gone from Go, the bindings, the page, the
CSS and the mock; `Records`; the byte counter is a forward front (the compression probe samples
the middle and the end of a file, so a sum would over-count); an extract streams through a
temporary beside the target and is placed exclusively, so the bar moves within a file there too;
`internal/spool` reads winspool.drv behind an interface with a fake, and the shell's
`PrintBegin` / `PrintEnd` wrap `window.print()`; the reveal names its file and its print
"Enfold Keystore Recovery Key <ID>" and treats a submitted print as done; the details modal is
selectable with a right-click *Copy*. One consequence worth knowing: with `SessionAlive` gone,
everything on the Archive page but *Delete archive…* works while the vault is locked, as APP
§2.3 has always said it should, the receipt owed until the next unlock.

## 2026-09-09 — The first outside audit: Codex over the tree and the immediate-operations code

The user added a skill that runs the OpenAI Codex CLI as a read-only subprocess, for a second
pair of eyes that shares none of this project's history and is billed elsewhere. First use: one
Astra pass (its own subagents failed to launch, so one review rather than three) over the tree
and the immediate-operations change against FORMAT §11/R39 and APP §2.3/§3/§5 — 27 files,
eleven findings, spot-checked here before anything was done with them. What held, and what it
changed: (1) a crash inside the rotation's in-place envelope rewrite left an archive that would
not open, because the reader decoded the envelope before trying any key; R33 now makes an
envelope that fails its checksum *absent*, the reader trying the registry's keys against the
index and rewriting the envelope — the envelope was never trusted for anything else (§10).
(2) An add or a replace had no deferred abort, so a panic recovered by the operation runner
left the archive's transaction open until it was closed; every operation now aborts on any exit
that is not a commit. (3) A cancel arriving after the last check while the commit ran was
answered as if it had worked; `CancelOp` now says the operation is already committing. (4) The
idle clock looked at readers and compaction but not at an operation still walking its source
before taking the archive's lock; it now holds for any running operation. (5) The extract's
temporary name carried the whole target name plus a suffix, so a valid 255-unit name could not
be extracted; the temporary is a short random name beside the target. (6) The spooler watch took
one snapshot at `Begin` and looked again only at `End`, so a job that spooled and finished while
the print dialog stood was missed — it now polls from `Begin` on and only stops three seconds
after `End`; and a snapshot that stalls is abandoned at the deadline rather than holding the
dialog. (7) R20's "no control character" was implemented as C0 and DEL only; `unicode.IsControl`
now, which adds U+0080–U+009F. (8) Compaction checked for a cancel between files but not inside
a multi-gigabyte one; it checks per chunk. Two findings became doc corrections rather than code:
the reopen check compares `last_seq` only (a file ahead of the record is a lost receipt and is
adopted; the size is not compared, an aborted tail being normal), and the shutdown's receipt
write is bounded by nothing but a healthy disk. One was declined: that a rotation leaves both
keys usable is already what R33 says, and the reader tries them in order.

## 2026-09-09 — Space comes back; the print watch retired; the reveal asks nothing twice; the strip counts

The user's second pass on the built app. *A deleted file left the archive its old size* — an
emptied archive of 8 GB — because deletion is a tombstone and cryptographic erasure and the space
waited in the free map for the next add or a compaction, with R31 forbidding a writer to truncate
what the previous superblock still references. Ruled: a cancelled add truncates at `Abort` (it
already did); a commit that frees the file's tail is followed at once by an empty commit that
truncates it — the quarantine lasts exactly one commit and that is the one — and any commit
leaving the free space at or above 64 MiB and a quarter of the file is followed by a compaction
the core runs itself, shown as *Reclaiming space* and cancellable. WinRAR rewrites the whole
archive on every delete; a quarter is where rewriting the live three quarters is worth the
holes.

*The print watch is retired.* It lagged two seconds on a cancel and could not see *Save as PDF*
at all: the WebView's print dialog writes that PDF itself and no spooler job exists. The
alternative — the system print dialog through the WebView2 API, which does spool every path —
is not reachable through Wails, and the user chose the simpler contract over more machinery:
pressing *Print…* counts as done, and so does *I have written it down*, with no second
confirmation for either ("a user set on clicking out is not stopped by a second dialog; the key
can be shown again, and the vault is empty at that moment"). `internal/spool`, `Shell.PrintBegin`
and `Shell.PrintEnd` go; DECISIONS keeps their story.

*The strip says what it does*: "Adding — adding" becomes *Adding 3 files*, `OpView.Items`
carrying the planned count; a count of one is singular everywhere ("1 files" was on the status
line).

**Audited the same evening by Codex** (read-only, two subagents, 20 files): the mechanism holds
under honest `Sync` — retirement keeps recovery, `seq-1` makes no tie, one torn write leaves a
valid copy, both copies cannot tear from one crash, the relocated index carries the right AAD
and key, the free-map hash matches, an interrupted follow-up never double-frees. Two findings
kept: a read-only handle opened beside a writable one in the same process registers its readers
with itself, so a trim could truncate under it — the archive layer now refuses that second open
(`ErrBusy`) where the path is spelled the same way, that table being keyed on the canonical
path, and R31 says why every other reader fails closed instead: a foreign process's, and a
read-only handle under a `\\?\` spelling, a junction or a short name, which no lock catches
either; and the whole rule assumes an honest `Sync`, now written into R31. Two test gaps closed:
the crash seam tears and fails writes rather than skipping them, and an interrupted follow-up is
retried on the same handle. One prompt lesson: telling Codex "do not run any tool" stops it
reading files; say what it may not do.

## 2026-09-10 — In-place compaction; an open archive has no timeout; extract's destination and its conflicts; the red Delete

The user's third pass. **In place** (asked as "why can't we modify the archive file directly?"):
a file system cannot cut a hole out of the middle of a file, but a live extent can be moved
verbatim — same DEK, same nonces, same tags, the chunk AAD naming no offset — into an earlier
hole by an ordinary commit that updates `data_off` and quarantines the old extent (FORMAT R40).
Reclaiming space is that, one extent per commit from the front, the tail cut as it comes free,
cancellable between commits, resumed by the next; the cost is the live bytes after the first
hole (WinRAR's whole-archive rewrite in the worst case, far less usually), no second file, no
double space. It runs after any commit that leaves a hole of 64 MiB or more before live data;
the whole-file rewrite stays as the explicit *Compact*. The auto-reclaim of 2026-09-09 (a
rewrite above a quarter) is superseded.

**No timeout of the archive's own.** The user: the per-archive idle expiry "cut work off for no
reason"; an archive should stay open while it is in Enfold's management view, vault locked or
not; leaving the view closes it at once and destroys the DEKs, unless something is reading it
over HTTP (a state for the later external-player playback, with its own timeout then, and the
server bound to 127.0.0.1 and nothing else, written into §4 now); *Close archive* stays as a
kill switch that drops readers too; and the Archives page's own operations — Verify, Compact,
Rotate key — never ask the user to open the archive first: while the vault is unlocked they
unwrap the key with the session's KWK, open for the operation, and close. DESIGN §10's earlier
rule ("otherwise keep-it-open bypasses the session timeout") is reversed and the reasoning
recorded there. The locked banner is one plain line.

**Extract.** The destination is prefilled by one rule: *Extract all* → the archive's own folder
plus a folder named after the archive, created when the extract starts; a selection → the
archive's own folder, no extra level. The "+ a folder named after the archive" action and
`lastExtractFolder` are gone. `replace` is the default policy — the wizard default of every
archiver, and the case the first design forgot — written through the temporary and placed over
the old file in one move; `ask` is the drag-and-drop shape: extract what collides with nothing,
then one dialog for one conflict (Replace / Skip / Compare both files) or for many (Replace all /
Skip all / Let me decide for each file), the compare list after Windows Explorer's — the type's
icon, *Files from the archive* against *Files already in the destination*, dates and sizes,
ticks on either side, "Skip N files with the same date and size" at the foot. Drag out of the
archive does not exist yet; when it does, it is `ask` with no dialog first.

**The Delete button** was the accent's green with red text; it is a filled red button.

**The outside critique** (Codex Astra, read-only, over R40 and the lifetime rules, the same
day) held up on every anchor it cited and amended both. On R40: the destination is pinned
*wholly before the source* and never appended (the archive layer's allocator prefers an exact
fit anywhere and appends otherwise, so it cannot be used unchanged); a file no hole before it
holds is skipped, not a stop; a commit moves as many extents as fit in a 64 MiB budget rather
than one — a qualifying hole in front of ten thousand small files would otherwise cost ten
thousand index rewrites; the trigger measures **bytes the file system gets back**, at least
64 MiB and a quarter of what must move, instead of the size of a hole, since a hole filled
behind a file that cannot move returns nothing and a small hole at the head of a huge archive
is not worth the rewrite; a hole freed by the commit just made is still under R31's quarantine
and an unchanged transaction publishes nothing, so a run that wants it begins with the empty
commit that publishes it; an extent a reader holds is left for the run and the plan is
re-made when the last reader closes; a cancel is honoured per chunk of the copy, as the
whole-file Compact already does, so *Close archive* is never behind a 100 GB copy; the free
map is always appended and the index sometimes, so a move commit can leave the file larger
until the follow-up cuts the tail, and a reclaim that fails after the user's edit committed
says "saved; reclaim incomplete"; and "fewer holes" was the wrong word — a move can turn one
hole into two; what a move does is lower the live data. On the lifetime rules: "closed the
instant it stops being looked at" was not true — an unattended desktop, or a window minimised
to the taskbar, keeps the page mounted — so DESIGN §2 and §10 now say what is conceded (the
review also caught that the window's close, which destroys it, sent no Leave at all, and the
user then supplied the rule that was missing: **closing the window exits every archive;
minimising to the taskbar does not** — `Core.LeaveAll` on the window's close; and when the
external player exists, a close while something is still being served to it asks once first,
marked in APP §2.3 and §4 for that day); and "for the readers
alone" had no boundary — the whole handle and its token stayed — so leaving with a body in
flight is a **draining** state (no new request, no operation, closed after the last body), and
the external player of a later version gets a file-scoped lease with a deadline bound to the
playback the user started, never to requests. The critique's own subagents failed to launch
("no thread with id"); it read the fourteen files itself, in 101k tokens.

**The review experiment** (the user's idea: let Codex Astra review what Opus implemented,
then an Opus fixer, instead of Opus reviewing Opus). The batch implementing the rulings above —
two Opus implementers, Go then frontend, no Claude reviewer — passed every gate; Astra then
read the diff (56 files, 175k tokens) and returned thirteen findings, every anchor of which
held: four high — *Leave* only cleared the page's flag, so the token, `findArchive` and every
page method went on working after the page was gone; closing the window sent no *Leave* at
all, so an archive's keys outlived the window (the user's rule, above, followed); *Close* took
the operation mutex first, so the kill switch waited behind a running add; and `Archive.Close`
tore a compressed reader down under a `Read` that was inside it, a nil dereference in
`compress.Reader.classify` — seven medium (two openers of a closed archive both reached
`archive.Open` and the second got `archive.busy`; a locked page could mount a handle the core
had opened for a verify; the page's own walk of `Page` to find a conflict's record id stopped
at the first 200 rows; the *ask* bookkeeping raced the operation's end and lived in the
component, which the lock scene destroys; *Extract all* kept an old "not twice" exception; the
pre-check under *ask* against "a stat after the refusal") and two low (new copy outside
`strings.ts`; dark brown ink on the dark theme's red button) — and judged eight of the
implementers' recorded deviations sound in a line each. All but the pre-check finding were
fixed (that one is an accepted deviation, the doc reworded: the collision may be seen by the
pre-check, the stat comes after it, nothing is written over on a stat's word): draining is the
page's flag alone — unmounted, every page method answers `archive.not_open` and the preview
URL 404s, *Open* re-mounts, the last body closes; `Core.LeaveAllArchives` on the window's
closing event; *Close* drops the token, cancels the operation, kills the readers
(`Archive.DropReaders`) and only then waits for the handle; a `Reader` mutex held across
`Read`/`Seek` and taken by the kill, a.mu before r.mu everywhere; an opening reservation the
second opener waits on; no mount of an unmounted handle while locked; `FileOutcome` carries
the record's `ID`, `Size` and `ModifiedAt` and `OpView` an extract's `Policy` and
`Destination`, so the conflict question is derived from the store's operations, survives the
lock scene and needs no walk; *Extract all* always adds its level; the batch's copy in
`strings.ts`; white ink on a saturated red in both themes. Verdict: this shape found more, and
graver, than the Opus-reviews-Opus batches did — a panic and a kill switch that waited would
have reached the user — and it costs Anthropic usage nothing; keep it. Astra's own subagents
fail to launch every time ("no thread with id"); it reviews alone and still delivers.

## 2026-09-10 — In-place compaction implemented (R40)

The archive layer gained the move step behind three calls: `PlanReclaim`, a dry run on the
in-memory free map that answers one commit's moves — each live extent, in offset order, into
the earliest published hole wholly before it that holds it, held sources and oversized files
skipped — and a run-level estimate beside them; `Publish`, the explicit empty commit that spends
R31's quarantine; and `MoveExtents`, one commit of moves whose destinations are taken exactly
from the transaction's pool by a new `tx.take` (never the allocator's first fit, never an
append), the record pointed at the copy before a byte is written, the copy made in 1 MiB chunks
with the cancel checked at each, the source freed and quarantined by the commit like a deleted
file's data, and the whole thing aborted — originals live, copies in free space, the file no
larger — on any error. A plan a commit can no longer honour (a source moved, a hole retired or
held) is refused whole with `ErrStalePlan` and writes nothing; the app plans again.

**The adversary's pass** (an Opus reviewer told to break it and to leave its proofs as tests,
`adversary_*_test.go`): a crash at every write of a move commit — the copy chunks, the index,
the map, the flip, each step of the follow-up — every cancel and torn write per chunk, a Close
under the copy, a reader opened mid-copy or holding the old tail, a damaged free map, and every
hand-crafted destination a plan would never choose (held, quarantined, live, the losing index,
another move's source or destination): no data loss, no state Open cannot read, R31's fallback
kept, the map's invariants held on the handle and on a reopen. Two low findings: the
tail-returned estimate over-promised by one index and one map when the move commit's own index
first-fitted just above the new last live byte, in the run the follow-up would cut — fixed at
the root, a move commit and a publishing commit keep their index out of that run, appending it
if no other hole holds it (the file ends tighter, not looser, for it); and the contract's app
sketch worked one plan through several commits, which the layer refuses safely — the app plans
afresh for every commit instead, since the commit's own index takes a hole and the sources just
moved are in quarantine.

**One commit deep was not enough.** The app implementer, building the worth rule on the plan,
found that `[hole S][S][S]` — the user deletes the first of three equal files, the case that
started all this — plans one move with nothing returned (the third file still anchors the tail),
so the run would never start although two commits give S back. The plan's estimate is now the
whole run, simulated commit by commit on the free-space model: a source one commit frees is a
hole for the commits after the next, an empty publishing commit inserted where the quarantine
demands it, bounded and answering for what it walked, never above what the real run returns
(proved by running three layouts to convergence against the figure). The worth rule weighs
`RunTailReturned` and `RunBytesToMove`; the one-commit figures stay for the tests that pin them.

**The app** plans before each commit, publishes when the plan wants a quarantined hole, moves
up to 64 MiB of ciphertext per commit, pays the registry receipt after each, does not quiesce
readers (a move needs no drain; whole-file *Compact* keeps its), is triggered by every
operation's commit and by the last reader's close, is not gated on the session (a commit is
not; the receipt waits), ends as cancelled under *Cancel* or *Close archive*, and otherwise
reports `Returned` — the strip's toast says *Reclaimed 1.2 GB* — or `archive.reclaim_incomplete`
("Saved. Reclaiming space did not finish."), never touching the edit's own outcome. The
constants — 64 MiB returned, a quarter of what moves, 64 MiB per commit — sit in one rule,
lowered by the tests. `RotateKey` rewrites the file and needs no reclaim.

**The outside review of the implementation** (Codex Astra over the diff, 38 files, 214k tokens):
no high finding; three medium, two low, all real. The run-level estimate simulated each step's
whole move list while the app commits a budgeted prefix and plans again — a budget changes which
holes coalesce and so which files move, and on a contrived layout the real run moved five times
what the estimate weighed — so the dry run now takes the same budgeted steps, and the run stops
by itself, cut short rather than failed, if what it has moved exceeds four times what has come
back plus what the fresh plan promises. The last-reader trigger was lost when an extract's own
readers were released by a bare decrement or when a reader closed during another operation —
every operation's end now re-plans, a reclaim's own end never (a cancelled reclaim is resumed by
the next qualifying commit, not by itself). The first extent of a commit ignoring the budget is
kept as the necessary exception — an extent larger than the budget cannot be split and would
otherwise never move — and written into §2.3. The mock's overlapping reclaims and the
"Reclaimed …" line outside `strings.ts` were the two low.

## 2026-09-10 — The list: `..`, four columns, checkboxes, sorting; dialogs stay put; names the destination refuses; no lock scene first

The user's fourth pass, from the built app. **The heading is the archive's name alone** and a
button to the root; the folder is shown by the list itself, whose first row in a folder is `..`
— up one level, pinned under every sort, no checkbox, never selected, not counted by Ctrl+A.
**Four columns** — Name, Size, Type, Modified — *Stored as* leaves the list (the details keep
it); a folder shows no size; the type is drawn from the extension, *File* for none; columns
give way from the right when the pane is narrow. **Checkboxes** head every row and the header
row of both lists, the header ticked exactly when every row is and never a third state; ticks
are the selection, cleared by a blank click, by entering a folder or going up, persisting
nowhere. Two selection faults: Ctrl+A did nothing, and Shift+click after a blank click still
ranged from the row that click had deselected — the anchor is the last row clicked without
Shift, a blank click clears it, and with no anchor Shift selects the clicked row alone. The list
keeps one row's height free under its last row, scrolled or not. **Sorting**, at last: the
core's, through `Page`'s `sort`, so paging stays in one order — name ascending by default,
directories always first, a general collation (the root locale of `x/text/collate` with `Numeric` and `IgnoreCase`,
checked on the machine: digits by value, accents secondary, case ignored with a code-point
tie-break, scripts in the Unicode collation's order and Han by code point — since a
locale-specific order would differ by machine and the user asked for the general way); Modified opens descending and
breaks ties by name in the name column's direction; Size opens ascending, folders (sizeless)
first; Type is the extension, folded, none first. **Dialogs stay put**: any dialog with a choice
ignores a click outside it — "they have a Cancel" — and only a dialog whose one action is
*Close* dismisses on the backdrop. **A window opened from the tray while the vault is unlocked**
flashed the lock scene: the page now draws nothing until the first status and then the right
scene. **Names the destination refuses**: R20 already holds Windows' rules on the way in, so the
name itself always fits a Windows volume; what cannot be known beforehand is the destination's
path length and the volume's own limit (SMB, exFAT), so an extract that meets a refusal reports
that file as `name_refused` with the rest written — never a failed batch, never a hang, and no
name loop runs unbounded (keep-both numbering stops at the first refusal that is not "already
exists") — and the page asks per file: *Shorten* (the extension kept, the stem halved until the
volume takes it), *Rename…*, *Skip*. **A drag out of the window** onto the desktop or Explorer —
the user's ask, the `ask` policy with no dialog before it — waits on the feasibility answer
(WebView2, OLE, a cgo-free data object); the ruling stands, the mechanism is the next entry.

**The critique** (Codex Astra over the rulings as written, 21 files): fifteen findings, all
about the specification and none against the decisions, folded in: the heading superseded two
older sentences that still drew a breadcrumb and made crumbs drop targets (now the `..` row and
the heading are); one signed key could not carry the Name column's tie-break direction (`sort`
is one or two signed keys); the root collation puts the Han extension blocks after the unified
block, so "by code point" is said per block; the per-archive `Seq` rule read literally rejected
a second page at the same revision (a request token tells stale from same-revision, and a newer
`Seq` restarts the listing, ids surviving); *Shorten* and *Rename…* had no way through
`Extract` (a `names` map for this extract only); a refused folder name and a refused
destination root had no path (the folder's subtree reported once; the root is the operation's
error); *Shorten* had no floor and no answer to a refused temporary (one rune; the path is the
problem then, *Skip all like it*); the header's tick and Ctrl+A meant "every row" over a list
that pages (`Children` answers the folder's ids); the Archives pane and its ticks could name
different archives (the pane shows the last-clicked row while ticked, else the sole ticked
one); `..` needed a focus model apart from selection; Ctrl+A needed a scope; the blank boot
needed a failure exit; the extension and folder-in-Size rules needed saying; and Esc needed an
answer in a dialog without *Cancel* (*Skip*, never *Replace*). The keep-both numbering loop was
checked and already stops — the fear of an unbounded loop was not the code's defect.

**Drag out, researched** (Codex Astra, 40 sources read, the same evening). Feasible, and the
shape is settled: WebView2 does turn a page's drag into a native OLE drag, but a page cannot
supply file *contents* — only strings, URLs and existing paths — so the host must own the
drag: the page cancels `dragstart` and hands the gesture to a bound call, the shell calls
`DoDragDrop` on the UI thread with its own data object. Wails beta.16 has drop-in only (issue
4648 asks for drag-out) and never calls `OleInitialize`; pure-Go COM objects with
`syscall.NewCallback` vtables exist (go-ole's example, zzl/go-com's `IDataObject`,
`IDropSource`, `IStream`) and are building blocks, not a finished exporter. Two mechanisms:
`CF_HDROP` over files staged in %TEMP% — what 7-Zip's FAQ describes and its `PanelDrag.cpp`
does, WinRAR reportedly the same — or **virtual files**, `FileGroupDescriptorW` plus
`FileContents` streams Explorer pulls at drop time, what Windows' own zip folders hand over;
Enfold takes the second, since the first writes plaintext where nobody asked. What the user
asked for — ask about a conflict only when it occurs — is exactly what Explorer does for a
virtual-file drop, with its own *Replace or Skip Files* dialog; but it is Explorer's dialog and
Explorer's decision, the source never learns the destination or a per-file receipt, and there
is no "skip and ask at the end" to be had. Streaming gigabytes works when the stream is real
(a reader-backed `IStream`, not a buffer filled in `GetData`), the STA must not be stalled by
a slow read, and `IDataObjectAsyncCapability` lets Explorer copy in the background while the
archive stays open. Ruled: design written into APP §3; a stand-alone prototype under
`tools/dragproto` first — a window that drags a synthetic 5 GiB virtual file onto the desktop
— before a line of it enters the shell.

**The list, implemented, reviewed, fixed.** Three Opus implementers in sequence — the core
(`sort.go`: one collator per Core behind a mutex, keys computed once per row; `Page` renders
only the window it was asked for; `Children`; `Extract`'s `names`; the two refusals; keep-both
exhaustion as `failed`/`file.exists`), the Archive page (`lib/sort`, `lib/selection`,
`lib/paging`, `lib/refused`, the `..` row, the checkboxes, scroll paging, the refused-name
dialog), then the dialogs, the boot gate and the Archives list — and the outside reviewer over
the diff: fifteen findings, two high, ten of the implementers' deviations judged sound. The two
high were the selection's: unticking the last row (Ctrl+click or its checkbox) emptied the
selection but kept the anchor, so the next Shift+click ranged from a row the user had just
deselected — the very fault the user reported, in a second dress; and a select-all's
`Children` reply arriving late overwrote a selection the user had changed meanwhile, which a
Delete could then act on. Both fixed (an anchor lives only while something is selected; a
selection generation guards the reply), with the medium ones: a sort change mid-scroll mixed two
orders; a superseded load-more left paging dead; the destination de-duplication used
`ToLower` where R39 folds (now the index's own `FoldKey`); a refused folder name was reported
as a path refusal, hiding *Shorten*; conflict re-issues dropped the names a *Shorten* had
chosen; the Delete question counted only loaded rows (`Children` now answers kinds too and
the deletion acts on exactly what the question named); `Stat` replies had no token or `Seq`;
the Details modal's Copy menu fought the focus trap; every open dialog answered Esc (a dialog
stack — the topmost owns Esc, the trap and the backdrop); the ceremony's Esc now cancels it;
focus after going up survives paging; an event before the first `Status` reply opened the
boot gate (it no longer does; the gate is the call's completion); and `name,-name` is accepted.
Recorded so the next reader knows which of the list's rules were the reviewer's.

**The prototype, built** (`tools/dragproto`, the same night): a Windows-only, cgo-free program
— a small window; `OleInitialize` on its locked thread; on press-and-move, one `DoDragDrop`
with a data object of its own — `IDataObject` and `IDataObjectAsyncCapability` on one
refcount, `IDropSource`, `IEnumFORMATETC`, and an `IStream` per file, every vtable a pinned
block of `syscall.NewCallback` addresses looked up by the bare `this` and never dereferenced.
The files are synthetic (a 5 GiB one and a 1 KiB one by default; `-n`, `-size`, `-delay`,
`-folder`), their bytes a pure function of the offset generated by a producer goroutine into
a bounded buffer, so `Read` only drains and a seek is free. Every struct layout was compiled
against the Windows SDK (FILEDESCRIPTORW 592 bytes, cFileName at 72) rather than recalled, the
descriptor the encoder writes was parsed back in C, and the generator was cross-checked in
Python. An independent read-only ABI audit found the vtables, IIDs and HRESULTs exact and four
real defects — a four-byte over-read of a caller's HGLOBAL in `SetData`, a latent double
release of the async self-reference, a goroutine-stack address handed through
`syscall.SyscallN` (which keeps the value alive but does not move it to the heap — and a
`make([]uint32, 1)` did not either, the race detector proved; a `//go:uintptrescapes`
wrapper does), and unlocked reads at teardown — all fixed, with the stream pointer now left
at the *start* by default (the documentation and Raymond Chen's sample leave it at the end,
which is now the experiment), `FD_UNICODE` set, and released objects kept as tombstones so a
call on one is logged rather than misattributed. Two things only a real drop can answer, and
the user's run is for: whether a relative path in `cFileName` makes Explorer create the folder
(the documentation says nothing), and Explorer's own dialog and progress on a collision, a
cancel and a stalled read.

**The first drop** (the user, the same night, Windows 11): a 1 MiB virtual file dragged onto
the desktop arrived whole with its SHA-256 matching; then the 5 GiB file and the 1 KiB file
together — both whole, 5 368 709 120 bytes exactly. What the log says Explorer does: it asks
for `IMarshal` and `IAgileObject` and, refused, marshals every call back to the apartment that
made the object; it runs the asynchronous protocol (`SetAsyncMode`, `StartOperation`,
`EndOperation(S_OK, COPY)`); it requests the contents stream once *before* the drop and never
reads that one, then again after the drop and reads that in 256 KiB chunks — 20 481 reads,
7.3 s, about 730 MB/s — then `Seek(0)` and release; a second request for the same file is
therefore the ordinary case, not a corner; peak working set 85.5 MiB, nearly all of it the
runtime and the window. Every call, the whole copy included, landed on the drag thread — the
STA — which in Enfold would be the WebView's UI thread pumping reads for the length of the
copy; so the next experiment is an *agile* data object (the free-threaded marshaler
aggregated, `IAgileObject` answered) so Explorer's worker calls the streams on its own thread,
which is also the shape the decryption goroutine wants. `Get-FileHash` over 5 GiB merely took
its time; it was not a hang. The second drop taught the other rule: dropped again onto the
desktop, *Replace* chosen, Explorer began the operation and asked for the stream — and never
read a byte, because that `Get-FileHash` still held the destination open and Explorer's copy
engine stalled before its first read, its progress dialog unable even to cancel; the user then
closed the prototype, which destroyed a data object Explorer still referenced. So: a target may
ask for a stream and then not read for an arbitrary time, and the source must keep the object
and everything behind it alive until `EndOperation` — never tear down what the target still
holds; a close while an operation is in flight waits, and a forced one leaves the streams
answering an error rather than freed memory. The prototype gained both, and an `-agile` mode
for the next round.

**The second research pass** (Codex Astra, 52 sources, the user's question after the drops:
is the stream route a marginalised one, and does 7-Zip's temp-file route have its reasons?).
What held up: the bar-only dialog is the long-standing behaviour of the descriptor/contents
route — practitioners reported it in 2012 and 2023 — and no descriptor flag upgrades it
(`FD_FILESIZE` supplies the size, `FD_PROGRESSUI` asks for a dialog, neither chooses its
style); the modern dialog is reachable only by handing Explorer real shell items — a namespace
extension with `ITransferSource` — a far larger build. The protocol is documented, undeprecated
and still implemented by Chromium and Outlook, but nothing shows Microsoft investing in its
dialog. Cancellation on that route is cooperative — the shell checks between chunked reads, so a
`Read` that blocks hangs both sides — and errors stop the copy without a *Retry*; the stall
behind a locked destination could not be attributed to any documented limit (Windows answers a
sharing violation at once) and needs a diagnosis, not an assumption. The temp route, read in
7-Zip's own source: an empty temporary directory is made *before* `DoDragDrop`, early
`CF_HDROP` requests get it, the button's release switches the paths and arms the extraction,
which then runs inside the next `GetData` — because targets ask for `CF_HDROP` during the hover,
and 7-Zip's comments name the consumers that broke on it (Sticky Notes, Edge). Its costs, as
its authors document them: staging space and a second pass of writes (a same-volume move can
spare the payload copy), plaintext that must outlive the drop — Igor Pavlov acknowledges that
deleting the staging after `DoDragDrop` breaks consumers that open the paths later, Chromium
schedules its staged downloads for deletion at reboot, WinRAR scavenges files older than an
hour at its next start, PeaZip documents residue after a crash — and no ordinary deletion is a
secure erasure. `CF_HDROP` reaches more targets (Notepad++, plain `WM_DROPFILES` receivers),
though browsers accept virtual files too (Chromium materialises them itself). Advertising both
formats does not keep the choice ours — the target picks, and Mozilla fixed a real
format-selection bug of that kind. The reviewer's position: the virtual route for Explorer and
the desktop, an explicit *Extract…* as the escape hatch, never `CF_HDROP` silently beside it;
reconsider only if plaintext staging became acceptable. The decision is the user's and is
pending.

**Ruled: the staged route** (the user, after the second pass): "B — fewer problems ahead, and
the common practice. A drag is one or two files the user wants out quickly; double the space
is nothing next to a copy that stalls half-way and starts over. For the whole archive I use
*Extract all* and name the folder." APP §3 rewritten: `CF_HDROP` by delayed rendering, a
staging folder per drag under `%LOCALAPPDATA%\Enfold\drag`, hover-time requests answered with
the paths the files will have, the extraction run by the drop's own request after release,
`EndOperation` the signal to delete, an hourly scavenge at launch and delete-at-reboot as the
backstops, `DROPEFFECT_COPY` only, the object agile so the extraction never runs on the
WebView's thread. The prototype's virtual-file work stays as the record of what that route
does. A third research pass — 7-Zip's source and both archivers' communities on the staging
folder's lifetime — precedes the shell integration.

**The third research pass** (Codex Astra, 62 sources, 7-Zip's source read at 26.03): what
the archivers actually do. 7-Zip makes an empty `7zE<8 hex>` directory straight under
`GetTempPath` before `DoDragDrop`; hover-time `CF_HDROP` requests get that directory's path,
the button's release arms the copy, and the next `GetData` runs the extraction with a modal
progress window inside the still-outstanding `DoDragDrop` — but `GetData` returns the names
whether the extraction succeeded or not, and the directory is a stack object whose destructor
makes one recursive delete and never retries, with no launch-time sweep anywhere in the
inspected code (24.04 added a manual "delete temporary files" window). Its comments name the
consumers its early placeholder broke — Sticky Notes refuses a path that does not exist, Edge
caches the early name — and its tracker holds the other side: deleting after `DoDragDrop`
took the files from under FileZilla, VMware, a configuration dialog that kept the paths for
minutes, TeraCopy; Igor Pavlov: "another program can't open input files in that case". 7-Zip
advertises copy *and* move and returns *move* without touching the member — a same-volume
move of the staged copy is faster and keeps creation time — and refuses to delete members on
a drag (a rewrite, a risk). WinRAR stages under its configurable temporary folder and deletes
externally used files, drags included, on a later run once they are an hour old, because
"external applications may still need them". Chromium stages a dragged download and marks it
for deletion at reboot — which needs an administrator and deletes a directory only when empty
— and ignores the result; it is an attempt. Windows' asynchronous protocol ends *the target's
transfer* at `EndOperation`, not every later use of a path, and no trace proved Explorer
negotiates it for a `CF_HDROP` source at all; a currently unlocked file says nothing about
whether a consumer reopens it later. Folded into APP §3: a manifested folder per drag under
`%LOCALAPPDATA%\Enfold\drag`; final paths at hover, the extraction at the post-release request,
a failed extraction failing `GetData`; copy and move allowed with move preferred and the record
never touched; deletion at once for a drag that handed nothing out, at `EndOperation` when
negotiated, and otherwise by a scavenge at launch and every ten minutes of manifested folders
older than an hour, retried with bounded backoff — never delete-at-reboot; the explicit
*Extract…* for what staging serves badly. The reviewer proposed a 24-hour grace; the user's
threshold stays WinRAR's hour, plaintext being the cost that matters here.

**The findings kept.** The three passes' raw findings — positions, every finding with its
confidence, its verification status and the URLs the researcher opened, and its own gaps —
and the measured facts of the two real drops are in `docs/research/drag-out.md`, so that later
work (the external player, other shell integrations) consults them instead of running the
research again (the user's ask).

**The staged route, measured.** The user's `-hdrop` round (research file, last section):
Explorer asks for `CF_HDROP` during the hover and takes future paths; it negotiates the
asynchronous protocol for a `CF_HDROP` source but never calls `EndOperation`, so the design's
"delete at `EndOperation`" is a courtesy and the scavenge is the mechanism; with the object
agile the extraction ran on Explorer's thread; a same-volume drop was a move, instant, nothing
left to clean; and the *Replace* of an existing 5 GiB file stalled before Explorer touched
the source — the second time, once on each route — while `avp.exe` scanned, which points at
the machine's on-access scanner holding a large file's open and not at either route; an
attribution test without the prototype is the next step. Nothing in the design changes; the
scavenge's place in it is confirmed.

**Confirmed, and one more rule** (2026-09-11, 00:40). With Kaspersky paused the same
*Replace* of the 5 GiB file completed at once and the process exited cleanly: the stall was
the scanner's on-access read of a large unfamiliar file, held across Explorer's open, on
either route. The user, having watched the pause before Explorer starts: "this must be why
WinRAR and 7-Zip still show an extraction progress window after the drop — we need one too,
the strip we show when adding files would do; the user must never think we froze, and the
whole window freezing is out of the question." APP §3: the staging phase is the operation
strip — *Preparing 2 files*, by bytes, *Cancel* — the request running on Explorer's thread so
the window stays alive, a cancel failing the request so Explorer abandons the drop.
The strip has two phases (the user's refinement): *Preparing N files* with its bar and
*Cancel* while the request runs, then *Awaiting Windows Explorer*, no bar, once Explorer has
the paths — cleared when the staged files are gone, when `EndOperation` comes, or when they
have been read and left alone for five seconds. And the scanner is not a release concern: "a
5 GB .bin dropped into a temporary folder and immediately operated on looks suspicious, and
getting locked for a scan is normal behaviour; real use will not see such a file, and if it
does, that is the user's to sort out."
**One gesture** (2026-09-11, before the integration): a page's HTML5 drag cannot become the
native drag and two drags cannot run at once, so the list's rows stop being HTML5-draggable
and every press-and-move starts the native drag; a release over Enfold's own window is a
self-drop — nothing extracted, the folder deleted at once — that the page turns into the
`Move` it always was, by the ids it kept in flight; a release anywhere else is the drag out.

## 2026-09-11 — Drag out, integrated

Two Opus implementers (the first interrupted by the session's limit and resumed on top of its
own half — it had lifted the prototype faithfully; four things were wrong or unfinished),
then the outside review, then two fixers. **What landed.** `internal/dragout` is the
prototype's COM runtime made a library: the pinned vtables, the refcounts with the
self-reference ledger, the free-threaded marshaler aggregated and `IAgileObject` answered,
the `CF_HDROP` data object with `IDataObjectAsyncCapability`, the enumerator, the drop source
that arms the extraction on the button's release and tells a self-drop from the window under
the cursor, the staging folder — `manifest.json` at its top, the items under `items\` so that
a record called `manifest.json` cannot touch it — with its state machine (hover requests
answered with the paths the items will have; the first request after the release runs the
caller's extraction inside `GetData` and fails it if the extraction failed or was cancelled,
even a cancel that lands during the last file's placement), the watch over every item, files
and folders alike, and the four ways *Awaiting* ends (gone, `EndOperation`, read then idle
five seconds, released then five seconds with no read — the last because a target that keeps
the paths for a later read would hold the strip for ever, and because Explorer never calls
`EndOperation`: the async self-reference is given back when the target's own references
reach zero), the cleanup table (a drag that ended without a drop and wrote nothing deletes at
once; an accepted drop waits for the target to let go) and the scavenge that asks the
exclusive-open question before it deletes, deletes the manifest last and rewrites it when a
delete fails half-way, backs off 1 s, 10 s, 60 s, never enters a reparse point, and logs no
file name. `InitOLE` runs on Wails' main thread through `InvokeSync` before the window exists
(WebView2's later `CoInitializeEx` on that thread becomes an `S_FALSE`, not a mode change) and
`UninitOLE` runs last at shutdown, skipping `OleUninitialize` while a target still holds an
object. `Shell.DragOut(archiveID, ids)` asks the core for the plan, runs `DoDragDrop` on the
main thread — whose modal loop keeps the WebView alive — and returns `{SelfDrop, Extracted,
Effect, Folder, OpID}` when the drag ends. The core's operation of kind `dragout` holds the
archive like any operation (Leave lets it finish, Close cancels it), runs the existing extract
machinery with `replace` into the items folder as its callback, and moves through `dragging`
(the hover, nothing shown), `preparing` (*Preparing N files*, by bytes, *Cancel*) and
`awaiting` (*Awaiting Windows Explorer*, no bar) to a `DragResult` of `self_drop`,
`cancelled`, `refused`, `moved`, `ended`, `idle` or `failed`; the scavenge runs at `Start` and
every ten minutes. The page's rows are no longer HTML5-draggable: a press-and-move past four
pixels calls `DragOut` once with the selection, and a drop that lands back on a folder row,
the `..` row or the heading is the gesture's own only when it carries the gesture's own names
(or paths under the drag's folder), in which case it is the `Move` the list always had; any
other drop in that second is a real file's add. The mock plays the phases on a clock.

**The review** (Codex Astra, 36 files, 348k tokens): fourteen findings, three high — a
dragged record named `manifest.json` would have overwritten the manifest (hence `items\`); a
sweep whose delete failed half-way took its own manifest with it and so abandoned the
plaintext for good (hence manifest last, rewritten on failure); and a real file dropped
during a self-drop's one-second grace would have moved the previous selection (hence the
drop's identity by names and paths) — and eleven medium, all applied: the async
self-reference hid the target's release; directory-only moves never completed; a cancel
during the last placement still succeeded; release-and-idle was undocumented (now the fourth
way, in APP §3); cancelled drags waited for the target; the sweep deleted before asking; the
per-drag trace lacked the formats and the bytes; and four in the mock. Nine of the
implementers' deviations were judged sound. Not yet measured in the real window: that
WebView2 hands the page one `File` per `CF_HDROP` path for a self-drop whose paths do not
exist — if it did not, a self-drop would be judged foreign and the *Move* would silently not
happen; the first real self-drop says.

**The first launch died.** Every start after the integration ended at "application created":
`OleInitialize` had been wrapped in `application.InvokeSync` before `Run`, and in Wails
beta.16 the platform implementation that `InvokeSync` dispatches through is made inside
`Run` (`a.impl = newPlatformApp(a)`), so the call dereferenced nil on the main goroutine —
a panic no handler sees in a windowed process. The implementer had read the module and
concluded the opposite; the module says otherwise. The main goroutine is the main thread
(Wails locks it at package init), so `InitOLE` is called directly. Recorded as the kind of
claim to check by running, not by reading, when the run is allowed.

**The first real drag** (2026-09-11, the user, a video from an archive onto the desktop): the
file arrived, but the *Preparing* bar was never seen — the staging was over before the strip
had appeared — and, having answered *Skip* to Explorer's conflict dialog on a second drop, the
user found the operation hung at *Awaiting Windows Explorer*: Explorer neither read nor moved
the staged file, never ended the asynchronous operation and never let the data object go, so
none of the four ways to clear could fire. Two rules (APP §3): the strip is on the screen from
the drag's start, labelled *Extracting N items* throughout — label alone during the hover, the
byte bar with *Cancel* during the staging, the bar replaced by *Awaiting Windows Explorer* at
its end (the user's shape: "first the label, then the bar, then swap the bar for Awaiting");
and a fifth way to clear: thirty seconds after the drop with the files never opened and the
object still held is *idle*, the folder left to the scavenge.

**The synchronous drop** (2026-09-11, the user's question after the hung *Skip*: "so we
cannot know whether Explorer finished? Skip should count as finished. WinRAR holds its own
window while Explorer copies, keeps Explorer's dialog in front, and treats the extraction as
done whichever the user chose — replace, skip, or a cancel half-way — then releases the
window"). That is Windows' own rule, and the asynchronous protocol was the mistake: a source
that offers `IDataObjectAsyncCapability` lets the target copy in the background after `Drop`
returns, and Explorer, having taken that offer, never called `EndOperation` and after a *Skip*
neither read, moved nor let the object go — hence four heuristics and then a fifth to guess
when a drop was over. A source that does not offer it obliges the target to finish inside
`Drop`: `DoDragDrop` returns when Explorer has copied, or the user has answered its dialog, or
cancelled, with the real effect. So the capability goes; *Awaiting Windows Explorer* is the
time inside `DoDragDrop` and ends when it returns; the result is *moved*, *copied*,
*cancelled*, *refused*, *self-drop* or *failed*; the staging folder is deleted at the return
when the release was over an Explorer window or the desktop (the window class recorded at the
release) or a move took everything, and kept for the scavenge otherwise; the watch, the idle
clocks and the release-tracking are gone. The main thread sits in the modal loop meanwhile —
the WebView paints, the strip moves, Explorer's dialog is in front, a main-thread call waits —
WinRAR's held window, which the user named the acceptable price. 7-Zip is on the same path:
its extraction runs inside the outstanding `DoDragDrop`.
And simpler still, the user's next thought: no *Awaiting Windows Explorer* at all — the bar is
ours (the staging), it holds at 100 % while Explorer copies, the only control meanwhile is
Explorer's own window, and when Explorer is done, for whatever reason, the window is released
and the strip destroyed. APP §3 says so; the words are gone.

**No strip, no held window** (2026-09-11, the user's second real drag on the synchronous
build): the drag works, but the strip never appears — not in the hover, not during the
extraction — and the page still takes clicks while Explorer copies. Two things were wrong in
our understanding, and an outside review (Codex Astra, the research file's pass 4) put them
right. First, the page's events travel by `ExecuteScript` through Wails' main-thread
dispatcher, and that dispatcher takes every pending callback in one batch and runs them in
order: when our `DoDragDrop` sits in the batch before the event drainer, the drainer waits for
the drag to end while the "draining" flag keeps later events from scheduling another —
starvation for the whole drag, a Wails mechanism rather than an OLE one (plausible, not yet
measured). Second, and decisive: Explorer's synchronous `Drop` is an *outgoing* COM call on
which our thread blocks, and an STA waiting on an outgoing call dispatches only a handful of
special messages — and the extraction, the very thing the bar is for, runs inside that
`Drop`. With the main thread as the drag thread, the extraction's progress cannot reach the
page by any dispatch; being agile moves our callbacks onto an RPC thread of our own process,
not off the main thread's wait. So the drag must run on a **dedicated OLE thread** — the
review's position, and Chromium's own history (a `Chrome_DragDropThread` with `OleInitialize`,
input forwarded and `AttachThreadInput` for the cursor and the button state) — with the main
thread never waiting on it; the held window then is an explicit `EnableWindow(FALSE)`, and only
from the moment Explorer has the paths (the hover needs the capture, the extraction needs
*Cancel* and the self-drop needs the drop) to `DoDragDrop`'s return. Two things the review
insists be measured before the design is final: the input handoff between the two threads (a
fast release, Escape, Ctrl and Shift, the self-drop), and whether Explorer's cross-volume copy
is really over when `DoDragDrop` returns (the staged file still read after the return would
forbid deleting it then). The prototype gains `-postprobe`, `-thread`, `-disable` and a
cross-volume poll for exactly that; the design paragraph waits for the numbers.

**Measured, and ruled: the drag thread** (2026-09-11, evening; the research file's last
section). On the main thread, posted messages reach the window through the whole hover — so
the strip's absence there was Wails' batch of callbacks, not OLE — and none reach it during
the extraction inside Explorer's `Drop` — that is OLE, an outgoing call's restricted pumping.
On a dedicated OLE thread with `AttachThreadInput` (the drag thread attached to the window's,
Chromium's direction) the drag works and the window's queue is alive throughout, extraction
included. And across volumes the staged file was still being read eighteen seconds after
`DoDragDrop` returned: Explorer's `Drop` hands the copy to its engine and returns. Ruled: the
drag runs on its own thread (`OleInitialize` there, the main thread never waiting on it); the
window is not held — there is no moment to hold it for, Explorer's copy being its own affair
after the return, and Enfold's own extraction already wears the strip with *Cancel*; the strip
is *Extracting N items*, its bar during the staging, full until `DoDragDrop` returns, then
gone; the staging folder is deleted at the return only for a move that took everything, a
self-drop, or nothing written — never by the target's window class — and the scavenge takes
the rest. The main-thread `OleInitialize` at startup, which killed the first launch, is no
longer needed.

**The drag thread in the real window** (2026-09-11, late evening, the user's test with a
real video): the strip appears from the press, the bar moves through the staging, and a fresh
write, a *Skip* and a *Replace* all end cleanly; the window is not held, but Explorer's copy
dialog and the destination folder come to the front by themselves, which the user called
acceptable. Two rulings from what was seen: the bar stalled for seconds at each file's end —
the per-file `fsync` a real extract pays — so the staged copy is written without it (it is
disposable; Explorer's copy is what lands); and *Cancel* vanishing at the second phase reflowed
the strip thinner, so it stays, greyed, and the strip keeps its shape.

**The staging under `%TEMP%`, and a sweep at exit** (2026-09-11, the user's question: does
Windows clean up for us at a reboot?). It does not: `%LOCALAPPDATA%\Enfold\drag` is nobody's
temporary folder; `%TEMP%` is not emptied at boot either; delete-at-reboot needs an
administrator and, under Fast Startup, a shutdown is a hibernation that never processes it.
The only cleaner is Enfold. So: a sweep at a normal exit too (one pass within the shutdown
budget, a folder in use left for the next launch); and the staging moves to `%TEMP%\Enfold\drag`
— WinRAR's neighbourhood — for three reasons the user weighed: Storage Sense and Disk Cleanup
sweep `%TEMP%` eventually (weak, incidental, never relied on, but where users and cleaners look
for an application's leavings); a user's `TEMP` redirection is honoured — a RAM disk keeps the
plaintext off persistent storage for free, another volume only turns a desktop drop from a
rename into a copy; and the later "open a file in an outside program, repack what changed"
workflow belongs in the same place, under the same manifest and sweep. The hour stays.

## 2026-09-11 — The Archives page's bottom bar, the banner's line, the row's focus ring

The user's pass over the pages after the drag-out: the locked banner's text sat below the
middle of its button — one line of 40 px now, the small button, the text centred; the
Archives page's details pane, stacked under the list in a narrower window, was a tall block
that pushed the list away — it becomes a bottom bar: 44 px collapsed with *SELECTED* and the
name and a greyed chevron, the list above it and never under it, the name appearing on a
click without the bar growing, the expand sliding the panel up over the list with the selected
row brought to the first line, the collapse sliding it back, everything animated, the
threshold a fixed 1120 px of body width rather than a proportion, and the wide window's side
pane untouched; and the focus ring on a selected row, drawn by `outline` on the `<tr>`, came
out black, square and uneven (thicker under the name where the row's border met it) — it is
an inset ring of a green a step darker than the selected row's ground, even on every side,
on every selectable row of both lists.
Refined on the first build (2026-09-12): not a bar plus a drawer but **one panel** — its
header is the collapsed line and stays fixed at its top when expanded, one line becoming
two; the list is never resized, only covered, the panel stopping where the list still shows
its header and the selected row, scrolled to the top; the whole header is the control, the
chevron a sign; the body scrolls under the header.
And the motion, as the user pictured it: the rising panel *pushes* the selected row up ahead
of its top edge, the list scrolling in step, at most to the first slot; the collapse is a spring let go — the list scrolls back down while blank space opens beneath
it and rows are still pushed out above, and stops when either runs out. The second build
read the push as bounded by the list's end, which left the last row of a list already at
its end with a panel no taller than its clipped header: the spring sentence only means
something if the push can carry the list past its end, so it does — a spacer under the
panel gives the room, every row reaches the first slot, the panel always opens to the same
height, and the collapse takes the spacer back with the scroll.

**The panel's frame cost, measured** (2026-09-12). The first build of the bottom panel on the
user's 240 Hz monitor: one or two frames badly late at an expand or a collapse, and the body's
scroll choppy; the user also saw the foot's countdown refresh as they scrolled and asked
whether every pixel raised an activity event. Measured in the browser pane at 238 Hz with a
post-render probe (the long-animation-frame API is blind below 16 ms): every glide frame cost
2.0–2.4 ms of main-thread time against 4.17 ms — the card had no compositor layer, so each
frame's height write re-laid-out and repainted the panel, its rounded clip and its shadow, and
re-scrolled a 40-row table painted on the main thread — with three discrete spikes: the
click's own task (4.5 ms, a whole frame), a forced layout in the handler when the spacer was
set (`void scrollHeight` after a padding write through an inherited custom property: the
first painted frame at 11.6–12.8 ms, the panel frozen for three frames), and the spacer's
removal on the collapse's last frame (5.0 ms). The idle countdown and the `vault.state` flush
on an accepted Activity were bystanders (≤ 0.5 ms end to end); Activity is one call per five
seconds while the user scrolls, never per pixel, and the countdown's refresh is the design —
a wheel is input. A/B in the same rig: writing the height to the element's own style instead of the inherited
`--panel-h` was the single biggest win — the median frame 2.3 → 1.7 ms, no dropped frames in
either direction, the over-scroll expand's first paint 11.6–12.8 → 4.7 ms, the collapse's end
spike gone — while a layer on the list's scroller gained nothing (its scroll already cost
0.9 ms a step) and a layer on the card added little once the variable was gone; the body's
scroller halved its step cost with one. Ruled (APP §6): the card's inner is laid out once at
the open height and the card's height alone animates over it; card, inner and the body's
scroller are compositor layers below the threshold; per-frame values go to the element's own style, never an
inherited custom property; the handler reads everything, then writes, with no forced layout;
the spacer is an element after the table and the list's viewport is held while the panel is
up (a padding spacer grew a short list instead of scrolling it — a review's finding); the row
is pushed from contact rather than eased in step; the body is inert on collapse; sort,
filter, resize and the breakpoint reconcile. From the same review (Codex Astra, 13 findings,
all anchors spot-checked): the foot's countdown shows the nearer of the two deadlines; the
file list's focus ring keeps its right edge where columns are dropped; an event's status
never overwrites an operation the page tracks; the idle timer carries a generation and checks
its deadline before locking, since a callback already fired cannot be stopped; the banner's 40 px is a minimum; a remnant in `Activity()` is gone. And a find on the side: the
save bar's frost never rendered in a build — the minifier kept only the `-webkit-` declaration
and the engine honours only the standard one — so the prefix goes.

**The rebuilt panel, reviewed** (2026-09-12). The pass built to the ruling above measured as
intended (the handler's forced layout gone, 0.1-0.4 ms; the first painted frame 5.0-5.5 ms
from 11.6-12.8; the median frame 1.6-2.0 ms; the short list scrolling) and a second outside
review (Codex Astra, eight findings, every one on the panel and every one real; nothing on
the countdown, the status merge or the timer generations) closed the sequences the first
build had not thought through: a selection the filter took out could not open (the card
stayed a line with the open header's shape) - it opens to its height with nothing to push;
a row sorted far down the list while the panel was up could not ride the edge home and the
collapse ended displaced - a ride that cannot end at home eases there instead (APP §6); a
banner or an operation strip appearing above a short, held list moved it without a size
change the observer saw - the split itself is observed; a sort or a second selection during
the opening glide froze the card at its intermediate height - the shift always drives it to
the open height; the resize path read after it wrote - it writes, then measures a frame
later; a filter that removed the row mid-glide left the loop running - it is cancelled; the
breakpoint crossing left a hidden field focused - the header takes the focus; and the
header's cross-fade ran on CSS transitions beside the frame clock - its opacities are the
glide's now, a function of the card's height, so a reversal or a snap cannot leave them
behind.

**Close waits for the lock's handle** (2026-09-12). The test suite's random "TempDir RemoveAll
cleanup: The directory is not empty" had been put down to the antivirus. Half of it was ours:
a lock hands the keystore to a goroutine (`afterLock`, which first waits for a cancelled
ceremony's end and a pending touch, then closes the file), and `Core.Close` returned without
waiting for it, so whoever removed the vault's directory right after Close — every test's
cleanup — could race the open handle. Close now waits for that goroutine — for at most one second, and never past what is left
of §5's three after `ResolveForShutdown` has had its share (closing the handle is
microseconds; the bound is for what afterLock waits for first, the card's own fifteen
seconds, which is not the shutdown's to wait for; an outside review caught the first cut
adding its second outside the three) — before the preview server stops: §5's order and its
~3 s stand, and §2.3's Close, the
archive's, is not this one. Three deterministic tests, one of which reproduces the flake
exactly when the wait is taken out. The other half is the machine's: in ~1 % of removals a
filter driver holds a delete-pending child (an upper-cased `VAULT.EKS.tmp` nothing in this
repository writes) for a few hundred milliseconds, and Go's cleanup retries sharing
violations but not `ERROR_DIR_NOT_EMPTY`; a retry 300 ms later always succeeds. That is the
scanner in the Go temp folder despite its exclusion — a setting, not code — and is left to
the machine.

## 2026-09-13 — Before the phone: what is struck, what is deferred, what is asked

The user's pass over the list of what remains before a phone application, after the panel
landed. **Struck:** BitLocker detection — no unelevated mechanism was measured and the product
never asks for elevation; the import dialog's sentence about BitLocker-protected drives stays
as advice. **Deferred, with its reason written:** code signing — "a personal project,
distributed from GitHub, which is why NSIS"; the certificate's cost is not justified; the
release notes will say the binaries are unsigned. **Kept as it is:** the password's minimum of
8 with no entropy estimate — a word-aware estimate has no standard to agree with, the entangled
password is optional, and a password as the only way in is not the recommended one. **To
Astra, since there is nobody else to look:** the outside review of `FORMAT.md` and of the fuzz
harnesses' reach (SCOPE "Before the format is frozen", items 2 and 3); the feasibility of
`memguard` and `VirtualLock` in a Go program built without cgo; and PDF preview under one
condition — an RCE in the PDF renderer must not reach the keystore, and if that cannot be
excluded the PDF is extracted to a temporary file and handed to the browser. **Wails:** the
version is to be looked at (beta.17–20 exist; a probe in a worktree). **Decided by use:**
destroy, not hide, on the way to the tray — reopening shows nothing worth ~130 MB resident.
**And a rule:** the close button never means "to the tray" by default. The first close — the
button or Alt+F4 — asks whether to keep Enfold in the tray or to quit, with *Remember my
choice*; the answer and the asking are both changeable in Settings; the `closeToTray`
destroy/hide setting goes with it. The tray's *Close all archives* goes too: the window's
close already leaves every page, and an item that changed the core under a page that did not
refresh was worse than none.

**Three evaluations, and what they settled** (2026-09-13, Codex Astra, each alone — its
subagents would not spawn). **`memguard`:** not adopted. In a Go program every secret crosses
into crypto/aes, HKDF, Argon2 and ML-KEM as a plain slice the library copies, so an enclave
protects nothing past the first call, and the threat in scope — the pagefile, a later read of
the disk — is met by the smaller thing: the retained VMK, KWK and K_P in pages allocated
outside the Go heap, `VirtualLock`ed and erased explicitly; best-effort zeroing elsewhere;
Windows Error Reporting off for the process (SCOPE's line rewritten). **PDF preview:** no
route inside the window gives the isolation the user asked for — pdf.js in the page inherits
the page's authority, which is every bound service; a cross-site iframe separates the DOM but
the runtime shim runs in child frames too; a second Wails window shares the application's
bindings and runtime, and a bridge-free WebView2 is integration work past what beta.16
offers; the built-in PDFium viewer is available but its toolbar writes plaintext to disk and
a policy can swap it for another reader. So the user's fallback stands as the design: a
temporary copy under the staging folder, opened by the program the user chooses (a browser,
which is sandboxed, rather than whatever PDF handler ShellExecute finds), with the manifest
and the sweep drag-out already has — and the same lifecycle is what "open a temporary copy,
edit, put it back" will need, so it is designed once (to be written up when it is built; not
in v1). Two things the pass found on the way are fixed now: a page could add the vault's own
file to an archive and read it back (`AddFiles`/`Replace` refuse a source inside the data
folder; APP §3), and a staging manifest marked live is never swept even when the process that
owned it is gone (a dead owner makes it sweepable). **`FORMAT.md`:** not ready to freeze — the
reviewer's words — because it says less than the code in several places and treats an
unauthenticated `seq` as a copy's freshness; the precision items (nonce generation, the
registry's landing extent and its barrier, A/B initialization and ties, the duplicated tags,
length-field boundaries, the entanglement salt's two contradicting sentences, Argon2 lanes vs
threads) are being written into the text, the fuzz harnesses' reach widened; the semantic
ones — `seq` in the index AAD, `seq` across compaction, an intact envelope of an unsupported
version, the erasure claim against R31's retained state, a per-key budget for random-IV GCM —
wait for the user's rulings, being format changes.

**The format, before it freezes: five rulings** (2026-09-13, the user's "do as you suggest" on
the outside review's semantic findings; format changes, made now because no file exists yet
that they would break). **`seq` goes into the AAD** of the archive index and of the keystore
registry: an attacker who can write the file could otherwise keep an older valid index (or
registry), raise the plaintext superblock's `seq` to the expected value and recompute its
unkeyed checksum, and the copy would pass as current — with `seq` authenticated, a promoted
copy fails to open. **`seq` continues across compaction** rather than restarting at 1, so
one `archive_id` never reuses a sequence value for different contents and R36's identity
(`archive_id`, `seq`) holds across a copy's whole life; a compacted file carries the old
file's last `seq` plus one. **An intact envelope of an unsupported `format_version` is
refused**, not treated as absent: R33's recovery is for a torn or corrupt envelope, and an
older reader opening a newer file through it — and repairing the envelope on the way — is
the opposite of fail-closed evolution. **R32's erasure claim is qualified**: a deleted file's
wrapped DEK is gone from the index the winning superblock names, and for one more commit it
is still in the index the losing superblock keeps (R31); the next commit retires that, and a
compaction erases it for good — the text says so. **Random-IV GCM gets its budget written
down**: SP 800-38D §8.3's 2^32 invocations per key for random 96-bit IVs; the wrapping
domains (the KWK, the archive wrap key, the identity and secrets keys) spend a handful of
invocations per commit, so the ceiling is unreachable in a file's life, and the text states
the bound and the assumption instead of a counter. The KDF test vectors and the fuzz seeds
follow the AAD change.

**The hardenings, reviewed** (2026-09-13). The outside review of the vault-source refusal, the
dead-owner sweep and `secmem` found six things, all real, and the fix found a seventh: a
`\\?\` spelling or an 8.3 name of the vault passed the name comparison; the check was on the
name given while the open, later, would follow a link swapped in between — now the opened
handle answers, its identity against the vault file's (`SameFile`, which sees a hard link) and
its final path against the data folder; an extraction checked its root and then followed a
junction beneath it — it never descends into a reparse point now (`file.destination_link`);
the sweep's "an unknown owner is dead after a day" was a guess — an unknown owner is never
swept while the manifest says live, a process that exists but refuses to be queried is alive,
a recorded id without its creation time is unknown; the WER exclusion took a path longer than
`MAX_PATH` — the base name goes then. And the seventh: `filepath.EvalSymlinks` left a
junction as it found it on this machine, so a folder junctioned onto the data folder had
compared as unrelated — the file system's own final name (`GetFinalPathNameByHandle`) is
the canonical spelling now. `secmem` itself drew no finding.

**The five rulings, implemented — and the one thing they needed** (2026-09-13). `seq` in the
AAD collides with the A/B duplication: a writer that must put both copies on one state writes
the losing copy at `seq − 1` (R31's retirement before a truncation; a new file's copy B at 0;
a compacted file's copy B at n − 1), and that copy names an index sealed at `seq + 1`, so a
strict AAD opened nothing for it — twenty-six of R31's tests said so. Ruled with the
implementation: a reader accepts an index or a registry that authenticates under the copy's
own `seq` **or under `seq + 1`**, and nothing else (FORMAT.md §7, §11, R31). It runs one way:
a copy may name a state one commit newer than its number, never older, so an old extent can
never be presented under a higher number than it was sealed with, and the attack the rulings
were for — keep an old index, raise the plaintext `seq`, recompute the unkeyed checksum —
still opens nothing; a copy can only read as behind the registry, the conservative direction.
The alternatives — sealing the index twice in four places, a real change to the crash
protocol; or letting byte-identical copies share a `seq`, which §4 forbids — were rejected.
The version stays 1: FORMAT.md's own Status says nothing is frozen until v1 ships, and
Revision 2 set the precedent. The compacted file's continued sequence reaches the registry
too: `Compact`'s receipt names the source's last `seq` plus one rather than 1, so
`hash_at_seq` is current instead of a file's worth of commits behind. Every writer now refuses
at 2^64 − 1 (`ErrSeqExhausted`, before any byte is written). The KDF vectors were untouched —
they cover the KDF chain and the key-wrap AADs, not the metadata's.

**The tolerance, reviewed twice** (2026-09-13). The second outside pass on the format
accepted the tolerance's argument — a state sealed at k can never authenticate under a number
above k — and found what the first implementation of it left open: a copy opened through the
tolerance kept the copy's number in memory, so the next commit sealed a different state under
the number the previous state already carried, and the replaced file, restored, read as
current against the registry. Ruled: **the state's number is the one the index authenticated
under, and a writer continues from it, never from the copy's** — the open adopts it, the
keystore the same, a compacted file refuses an index that authenticates at anything but its
own number. And with it: the exhaustion refusal moved to where a transaction begins, since a
transaction fills free extents as it goes and an abort cannot unwrite an interior one; the
open's steps written as a numbered recipe (selection and the equal-number rejection first, only
the winner opened, two GCM attempts at most per key, no fall-back to the loser on an
authentication failure); the GCM budget restated as an assumption about a person's workload
with the rotations named as the remedy; a plain copy of the file draws no nonce, since a copy
is not an encryption. **And R32 narrowed:** deletion makes a file *unreachable* — no live
index carries its key — not erased: freed extents keep their bytes until reused, and a holder
of the archive key recovers an old index from them without its nonce (GCM is counter mode; a
predictable first block gives the keystream block and AES⁻¹ of it is the nonce and counter),
so what removes the bytes is a compaction, and the page says "unreachable" where it said
"erased" (APP §3, §6).

**Wails v3 beta.16 → beta.20** (2026-09-13). Probed in a worktree before it was taken: the
four tags between them changed nothing this shell binds — the CLI, the templates and the
NSIS scripts byte-identical, `InvokeSync` and the main-thread dispatcher unchanged (the
platform application is still created inside `Run()`, so the 2026-09-11 lesson stands), the
systray, the window events, `NativeWindow()`, the bindings generator and the injected runtime
the same — and one thing worth having: the `log.Fatal` in `WebResourceRequested` that killed
the process when COM would not set a request's out-pointer under load, bypassing the ordered
shutdown, the lock and the drag sweep, is gone (it logs and drops the one request). What is
new and unproven without the window: a CDP-based request-cancellation mechanism, Windows only,
that defers the first navigation behind an asynchronous setup and runs on `WM_CLOSE` and on
`destroy()` — exactly the destroy-and-recreate, file-drop and drag-thread paths this shell is
unusual in. So the upgrade is four files — `go.mod`, `go.sum`, the frontend's `package.json`
and its lock — with no source change, the regenerated bindings a zero diff and the bundle's
hash unchanged, and it lands on the user's launch test (start, tray, close and reopen, a file
drop, a drag out) rather than on the green gates alone; the commit stands on its own so that
a misbehaviour is one revert away.

## 2026-09-21 — The installer's semantics, before it is built

The user, after the day's pass and with VMware freshly installed: the installer now, the
release later. Packaging is not polish — it decides where the program lives, what the
uninstaller may touch, what `.efd` means to Windows and what happens to a running instance —
and each of those was better decided before 1.1 than after. Ruled (APP §14, every point the
user's "do it this way"): per-user, no elevation, `%LOCALAPPDATA%\Programs\Enfold` — an
unsigned binary behind a UAC prompt is the worst first impression it can make, the vault is
per user already, and the threat model gives Program Files' write protection nothing to
protect; Welcome → files → Finish, no directory page, no licence page, no desktop shortcut;
the WebView2 bootstrapper when the runtime is absent, the installer stopping if it fails;
never a kill — `enfold.exe` opened for writing first, and "Enfold is running. Quit it from the
tray icon, then Retry."; upgrade and downgrade both the installer run again, the format's
version rule the only refusal; `.efd` registered, opened by the envelope's `archive_id`
through the single instance, the record's `last_path` adopting the path, a key not in the
vault named as such; the uninstaller removing the program, the shortcut, the association, the
entry and the WebView2 profile, and nothing else under the data folder, saying so on its last
page; GitHub Releases with one asset and its SHA-256, the notes saying unsigned and what
SmartScreen shows; start-with-Windows, a machine-wide install and other languages not in 1.0.
And the user's addition, designed now for the next release: a maintenance page — the installed
version read from the uninstall entry, *Update*, *Repair* or *Uninstall* offered by comparison,
*Modify* in *Apps & features* opening the same page — which 1.0 does not need, having no
predecessor to tell apart. An in-application update check waits with the other online
services.

**The installer and the `.efd` opening, built** (2026-09-21). Two things the build taught.
The checked-in `wails_tools.nsh` still carried the template's "My Company" / "My Product"
defaults and `project.nsi` never overrode them — the installer would have been named *My
Product* and installed to `Programs\My Product`; the file is the generator's output now, from
`build/config.yml`, and the association with it (`Enfold.efd` the class — a ProgID takes no
spaces — "Enfold archive" what Explorer shows). And `makensis` emits a 32-bit image, so a
class key written without `SetRegView 64` lands in the WOW64 view where 64-bit Explorer never
looks; it had only worked by the accident of the WebView2 macro's own `SetRegView` earlier in
the section, and is explicit now. The running-Enfold check opens the executable for appending —
a write handle Windows refuses for a running image, with nothing destroyed if the install then
stops; the first cut used write mode, which truncates. The uninstaller needs no self-delete
machinery: NSIS's uninstaller copies itself to the temporary folder and runs from there by
default (the `_?=` switch exists to turn that off), so the folder really goes. The `.efd`
opening: the first launch's argument waits in a slot the page asks for at boot, since an event
emitted before the page exists is heard by nobody; a second launch's arguments arrive through
the single instance with the program's own path first, unlike `os.Args[1:]`, and are trimmed;
a sequence number makes a request open once whichever way it reached the page. The record's
path moves through `Locate` itself, so that write has one home. The clean-machine test is the
user's, on a VMware guest; the installer was compiled here (three pages, two for the
uninstaller, no elevation in the manifest, the class keys in the 64-bit view) and never run.

**The installer and the opening, reviewed** (2026-09-21, Codex Astra, twelve findings, all
real). The installer: an upgrade would have overwritten the association's backup with Enfold's
own class, so the uninstaller "restored" what it had just deleted — the backup is taken only
when the current default is not `Enfold.efd`, restored only while `.efd` is still Enfold's
(another program that took it since keeps it), and the stale backup value removed; the open
command carried the executable unquoted, and a per-user path always holds the user's name —
quoted now, the icon too; a WebView2 version of `0.0.0.0` passed as installed — absent, as
Microsoft's rule says; and an access denied on a stopped executable would have looped "Enfold
is running" for ever — the check is a `CreateFileW` through the System plug-in with the error
taken inside the call (`?e`), 32 the retry loop, 5 a permissions sentence and a stop. To keep
the fixes across a regeneration of `wails_tools.nsh`, `project.nsi` defines Enfold's own copies
of the three macros and no longer inserts the template's; the association's constants are
therefore in two places (`config.yml` and the script), and the script says so. The opening:
a copy of an archive already open from another path would have moved the record while the page
read the old file — refused now (`archive.open_elsewhere`, the open path named), the same path
merely shown; a second launch before the page took the first's request replaced it — merged
now, the first path first; a refusal for the lock arriving after the unlock retried never —
at once now, once; another archive opened from Explorer over an archive page left the old one
mounted — left first now; two requests could finish out of order — serialised, and a result
the page has moved past is dropped, refusal included; the envelope was read past the name
check alone — from a handle that passed the opened-source check now, a hard link to the vault
being `archive.source_is_vault`; the mock's numbering and a dialog that outlived its request,
fixed. The error carries a `Path` beside `Retries` and `Slot` for the one code that names a
file.

**The opening's second pass** (2026-09-21). Five more, all in the ordering: the "open from
another path" check read the installed handles but not the opens in flight, and let go of the
mutex before the record moved — so a copy could be recorded while another copy was being
opened and the page joined that open; the decision is one critical section now (the record,
the handles, the reservations, the deletions, then the reservation taken for this id — held
across the `Locate`, released before the `Open`, which takes its own — a reservation on another
file refused, on the same file waited for and the question asked again, a handle closing waited
out). The page: a request overtaken while queued never reaches the core; a success that comes
back overtaken gives its mount back unless it is the one displayed; the request's number is
asked again after the second call, before any state is written or a word said; and the leave
of the archive on the page is awaited before the next open, so A → B → A cannot have a late
leave of A close the A being shown. The mock raises its high-water mark when a request is
staged and when it is taken.

**The opening's third pass** (2026-09-21). The reservation was let go before the handle was
installed, and in that gap another copy's request could reserve, relocate and install its own
handle — the first call then joined it and answered success for a file it had not opened. The
open routine is split so that a caller holding a reservation opens the path it reserved and
releases only once the handle stands (`openReserved`; `OpenArchive` is the same routine behind
its own reservation), a failed relocation releasing and returning. On the page, a request
overtaken while the displayed archive is being left now gives back the mount it already holds
before it steps aside, and the cleanup of an overtaken open is awaited before the chain moves
on — so a late leave can never close the archive a newer request has just shown. One
test-only seam pauses `OpenPath` between the move and the open to prove the window is shut.

**The opening's fourth pass** (2026-09-21). One window left: the archive already open at the
same path was recognised under the mutex and then mounted through `OpenArchive` after the mutex
was let go, so a close and another copy's open in between made the call join that copy. The
decision is a loop now — session, record, forgotten, the handles, the reservations, the
deletions read under one hold each turn, every wait sending the loop back to the top — and the
same-path case mounts the handle it found in that same hold, through the one locked helper
`OpenArchive`'s already-open path uses too; the file's own path is resolved once before the
loop so the lock holds nothing slow. Sixteen `OpenPath` tests, one of which starts a close and
a copy's open from inside the held mutex and requires both to be kept out.

## 2026-09-30 — The first clean-machine test: the bootstrapper needs the machine's rights

The user's VMware guest — Windows 10 Enterprise LTSC 2021, updated, Microsoft Edge on it, the
WebView2 runtime force-uninstalled to reach the bootstrapper's path. The installer ran the
bootstrapper as the user, the runtime stayed absent, the sentence showed, and after *OK* the
installer stood on its progress page. Two things. Microsoft's distribution notes say it
outright: a bootstrapper run without elevation installs a per-user runtime, "however, a
per-user install is automatically replaced by a per-machine install if a per-machine
Microsoft Edge Updater is in place" — and Edge brings that updater, so on a machine that has
Edge and lacks the runtime (not rare on Windows 10) the per-user run cannot succeed; ruled:
the bootstrapper runs as the user first, its exit code in the details, and when the runtime is
still absent runs once more elevated — the one UAC prompt the install can show, and it is
Microsoft's signed bootstrapper asking, not Enfold's unsigned one — with the sentence and the
exit code if that fails too. And `Abort` after the sentence only marked the install aborted,
leaving a progress page with nothing to do but find the greyed *Cancel*. The user's ruling,
over a bare quit: ask — "Install it now? Windows will ask for permission — it is Microsoft's
installer" — and on *Cancel*, or on a failure after the elevated run, end on a page that says
*Installation cancelled* and *Nothing was installed* (true: the check runs before any file, key
or shortcut is written), with the reason, the download address and a *Close* button (APP §14).

**The cancelled page, built** (2026-09-30). Three things NSIS made of the ruling. A message
box's buttons are Win32's and cannot be renamed, so the question is answered *Yes* or *No*
(the doc says so now). A *Close* set from the section is overwritten a moment later when the
installer moves to its completed state, so the page is made in a leave function of the
instfiles page — header, hidden *Next*, *Close* relabelled, enabled and focused, the title-bar
X alive — before Modern UI's own abort handling, and only when a flag set just before the
first file says nothing was written; a stop after that keeps Modern UI's *Installation
Aborted*, which is then the truth. `ExecShellWait` throws the elevated run's exit code away,
so the details show the as-user run's (in hexadecimal, as Microsoft documents them) and say
that the elevated one is not reported. And a bug of the first build's, found on the way:
`project.nsi` includes Modern UI **1**, whose finish page is an InstallOptions page that
decodes `\r`, `\n` and `\t` in its text — the uninstaller's "Your vault and settings stay in
C:\Users\rober\…" lost characters for any profile folder starting with a lowercase r, n or t,
which Microsoft-account names often do; the text now goes through InstallOptions' own
escaping. The audit that "Nothing was installed" is literally true stands: before the flag the
section touches only the plug-ins folder, which NSIS removes on every exit.

**The second test, and the page's shape** (2026-09-30). The per-user bootstrapper run on the
guest reported `0x80040719` — the code Microsoft's own feedback tracker lists for a silent
Evergreen install that fails without elevation (WebView2Feedback #2204) — so the diagnosis
holds and the elevated retry is the right remedy. And the cancelled page, built on the
progress page with its header and button rewritten, was rejected on sight: a progress bar at a
quarter and a log still read as a hang. Ruled: the stop ends on a page of the finish page's
shape — *Enfold was not installed*, the reason and the way out in plain words, no *Run* box,
*Close* — reached by letting the wizard run on past a section that wrote nothing; and the
uninstaller's stops end the same way, *Enfold was not removed*.

**The third test: the runtime installs, in silence** (2026-09-30). The elevated path worked
on the guest — and for tens of seconds the installer showed nothing while Microsoft's
bootstrapper downloaded and installed, which reads as a hang. The user's suggestion was a
console window to watch; the better answer was already in the bootstrapper: it has a window
of its own, with a progress bar and a *Cancel*, that `/silent` had been hiding. Ruled: both
runs, as the user and elevated, run without `/silent`; the details say the window is
Microsoft's; a cancel there is a failed run and ends on the *not installed* page.

**The fourth test: one question, one prompt** (2026-09-30). With its window, the bootstrapper
run as the user on a machine with Edge asked for the machine's rights by itself — Microsoft's
prompt, then Enfold's question, then the prompt again (its code that time `0x80040716`, not in
any public listing). Ruled: a machine-level Edge Updater present (Edge's own; its `path` under
the EdgeUpdate key, seen on this Windows 11 machine) means the run as the user is skipped —
Microsoft says it cannot succeed there — and the install goes straight to the question and
the one elevated run; the run as the user stays for machines without Edge, where it needs no
prompt at all.

**The clean-machine test passes** (2026-09-30, the user, a VMware guest with Windows 10
Enterprise LTSC 2021 x64, updated, Microsoft Edge present). With the fourth build of the
installer (`371b96d`): the WebView2 runtime removed, the install met one question and one
prompt, Microsoft's window showed the runtime's progress, and Enfold followed; the install,
the uninstall that keeps the vault, the reinstall that finds it, and the application itself
all behaved as the development build on the host does. One thing the guest could not show:
SmartScreen never appeared, because the installer reached the guest by a VMware copy, which
carries no mark of the web — a browser download does, and only such a file is what
SmartScreen judges; the README's sentence about it is to be checked against a file that
carries the mark (writing the `Zone.Identifier` stream by hand reproduces it).

**SmartScreen seen, and 1.0 held** (2026-09-30). With the mark of the web written by hand on
the guest, SmartScreen stopped the installer as expected — *Windows protected your PC*, *More
info*, the file's name and *Unknown publisher*, *Run anyway* — and the README says exactly
that now. The user's ruling on the release: not yet. The test passed, but "there is a lot
still to polish, more than a few rough details"; they use the application day to day and
collect them, and the cut of 1.0 waits for that pass. The guest has done what it was for —
the path without a WebView2 runtime, the install and the uninstall.

## 2026-10-13 — Polish, round one: three things that outlived their truth

**A failed reset is a moment, not a standing state** (2026-10-13). A release whose reset meets a
sharing violation (DESIGN.md §11 trap 27, the fallback's `token.reset_failed`) toasted the
warning and put it in the status's warnings, from which nothing ever removed it: only the core's
start began with the map empty. The lock screen's foot lists those warnings, so after one failed
release every later lock screen said the key "may stay PIN-verified for a few seconds" — hours
later, when the next open of a card had long since reset it (`piv.Open`'s probe disconnects with
a reset). Ruled: the toast says it once; the status carries it only until the next successful
open of a card — the ceremony that connects next has reset it — or the next lock trigger, in any
state, whichever comes first; each clears it under the state mutex and emits the state. A
ceremony that opens no card (a password, the recovery key) leaves it standing, since nothing has
reset the card; a release that a lock's own cancel causes comes after the trigger and is said on
that lock screen, which is where it happened. The copy loses its "few seconds", which nothing
measured — a verified card stays so until Windows powers it down, ten seconds after the last
program lets go of it (DESIGN.md §11 trap 14), and whoever won the gap holds it for as long as
they please — and says what ends it: remove the key and plug it back in. APP.md §2.2 says the
lifetime.

**A merge source that fails its own region hash says so** (2026-10-13). *Import records…* proves
the file it opens, and the keystore already computed that file's own R25 verdict
(`ForeignRegistry.Tampered`: its slot region does not match the hash its registry
authenticates); `InspectRecords` only logged it, as Revision 2's implementation recorded
(2026-09-08: no view type carried it, a 1.1 item), so the dialog listed the records of an
altered file exactly as those of a sound one, and nothing told the user that the backup they had
just picked is not one to keep. Ruled: the dialog says it. Still never a refusal — every field
of a row comes from the file's authenticated registry, and what R25 guards (the slot records'
public keys, which a rotation wraps the next VMK to) is nothing a merge uses: the proof step
only lists the file's slots as plaintext claims, and a recovery slot the file is opened through
by its own key is checked by its own AAD. Refusing would only close a way back. The fact is
about the file, not about any record, so it travels as one: `IncomingRecords` answers
`IncomingFile{Records, Tampered}` rather than a bare list — not a flag repeated on every row,
and not a toast that is gone before the list is read. The dialog shows an attention bar above
the list saying that the records can be merged but the file itself is not to be kept or trusted
as a backup — this app's Import and Verify backup already refuse such a file (`vault.tampered`),
so merge was the only path that stayed silent; the ticks work as before. APP.md §13 says it.

**A form marks a field the user left, not a window the user left** (2026-10-13). The user
reported "This field is required." under a secret field before anything had been typed or
pressed. The code had three ways to it. `SecretInput` focuses the field on every new prompt and
marked on any blur, and a window losing focus blurs its focused element — so a switch to a
password manager, or a click on another window, came back to an untouched field saying it was
required; `TextField` and the delete dialog's typed name did the same. A blur also marked
whatever the field held, so a field left right and later emptied to retype was marked on the
keystroke. And a press set its flag on every field, wrong or not, and the merged card's new
prompt reset only the PIN's flags: after a PIN refused with the password right, clearing the
password marked it at once, with neither a leave nor a press since it went wrong. Ruled: a leave
is focus moving to something else in the page — the blur names its target, or names none while
the page keeps focus, read a task later because the element's blur is dispatched before the
window's; the window losing focus is not one, and neither is a field taken out of the page from
under the focus. That last case was found in review, on the merged card's commonest keyboard
path: PIN, Tab, password, Enter; the PIN is accepted, the card turns into the password alone,
and the focused password input is removed — Chromium blurs it with no target while the page
keeps focus, and a task later, after the new prompt had already cleared every mark, the deferred
leave marked the fresh, empty password as required. So the deferred test also asks whether the
field is still in the page, and a form counts its prompts so that a leave begun under one prompt
is dropped under the next. A leave or a press marks a field only when it holds something wrong,
typing only ever takes a mark away, and a new prompt clears every mark the form made itself,
after the form's own focus move, while the values stay where the ruling of 2026-09-08 keeps them
(the merged card's password across a refused PIN); the core's refusal under the new prompt is
said as before, and a password the accepted PIN would send but the page would refuse is marked
as the press it answers would mark it. The decision lives in `lib/forms.ts` — one flag per field
and the blur test, tested in the node environment — and `SecretInput`, `TextField`, the delete
dialog and the recovery key's cells use it. The cells had the same carried press: "All 48 digits
are needed." came back on the first keystroke into a group selected for retyping after the key
had been completed; the press's mark now goes once all 48 digits are in, while a mistyped group
still turns red at once by its checksum, which needs no press. The delete dialog changes
visibly: its typed-name line used to drop on any keystroke, and now stays while the name is
still wrong and goes when it matches, as §6 already said. APP.md §6 says it.

**The polish review** (2026-10-13). The user, using the application day to day, felt "a
roughness I cannot name" and asked for directions rather than fixes, with everything on screen
open to change and past rulings read as context, not constraint. An eight-lens panel
(information architecture, typographic craft, motion and states, copy, Windows 11 fidelity,
drift from the approved mockup, security communication, task flows; Opus 5.5, each lens's
findings verified by a second agent) read the spec, this log and the mockup, looked at 122
screenshots of the mock backend taken with headless Edge, and kept 123 findings; a synthesis
ranked them into ten directions and four larger forks, with a demo page that puts numbered
markers on the current screens beside before/after mocks drawn from the app's own tokens. The
report is `docs/research/polish-directions.md`; the demo is the artifact
https://claude.ai/artifact/PX9sqcChxcgK3T2TNjHgWk; the same day's audit of what remains unbuilt,
and of the documents that have drifted from the code, is
`docs/research/remaining-work-2026-10-13.md`. Nothing in them is ruled: the directions are the
user's to pick, and each says which earlier ruling it would reopen. One plain bug the review
turned up is recorded here so it is not lost: Settings says the vault's name shows in the tray,
and the tray only ever says "Enfold".

## 2026-10-14 — Polish, round two: the release paths, the documents, the first reactions

**Every close of a card goes through a named release** (2026-10-14). The main path released a
card through `closeCard` → `releaseCard`, which logs a failed reset and a degraded fallback and
raises `token.reset_failed`; six early exits in `tokenCredentialFor`, the probe that reads a
key's slots, and the key-gone exits closed with a bare `card.Close()` whose error went nowhere,
so a failed reset after a cancelled entangled-password prompt or a failed `Token` was neither
logged nor warned of. Ruled: no bare close of a card this process opened. Before the PIN step —
no slot matched, the key not usable, the probe — the card was never asked for its PIN, so a
failed reset is logged and not warned of (`releaseUnverified`): the warning says the key may
still be PIN-verified, which such a card cannot be. From the PIN step on — a VERIFY sent and its
answer lost, a PIN state that found the card verified and a cancel after it, the entangled
password refused, `Token` failing — the release step runs and a failed reset warns
(`verifiedExit`); review moved the boundary here from "after a successful verify", since `piv`
marks the card dirty before the VERIFY goes out. A key pulled meanwhile keeps its plain close,
now said at each site: the pull took the verified state with it, and a Releasing state while the
flow goes back to waiting would be false. Three tests pin the three cases; APP.md §2.2 says the
rule. Visible: a cancel at the PIN or password prompt now passes through the Releasing step, as
the main path does.

**The documents brought back to the code** (2026-10-14). The audit of 2026-10-13 listed what the
documents still said that the code no longer did, and the user asked for the cleanup. Done, each
passage rewritten as history where the file is one: overwrite on extraction is no longer
deferred (it shipped as replace, skip, rename and ask); `RestoreArchiveRecord` points at *Import
records…*; APP §9 and DESIGN §10 say the BitLocker checks were struck on 2026-09-13 and what
advice remains, and `SetWarning`'s comment no longer names them; destroy-on-close is no longer
provisional in APP §2.4 and DESIGN; the pdf.js sentence says no renderer comes into the window;
every beta.16 reads beta.20, with facts measured on beta.16 kept as measured; the WebView2
profile is "every response no-store, swept at start, removed at exit, inspected as a release
gate", not "caching off"; SCOPE's DPAPI bullet binds the sync release; SCOPE says no sync merge;
the `policy` field's bits 1–5 are in use and only bit 0 is unenforced, in SCOPE, DESIGN trap 10
and the Details dialog ("reserved, not enforced"); SCOPE's fuzz item says harnesses written and
no campaign run, and the external review is closed by Astra's; FORMAT's status is "implemented,
not yet frozen", and §17's window and PQ bullets are closed; SYNC says `secmem`, not memguard,
and its mitigation-policy bullet moved to DESIGN §10 as desktop hardening; the Keys page's
remove dialog says the truth of revocation (a copy made earlier still opens until its recovery
keys are replaced and the vault key rotated); Settings' recovery-record sentence says the
volumes arrive later; README names the beta.20 CLI; DESIGN's dependency table pins x/crypto at
v0.56.0. Left for the user: SCOPE:44 and DESIGN:383 (rotation pre-selected on every removal —
not built); FORMAT §17's superblock size and the retention of retired archive-key versions; APP
§12's timeout range; APP §14's silent install. Left for the next pass: DESIGN §14's "Why Go"
argument still reasons with memguard where `secmem` is what shipped.

**The user's first reactions to the review, and four rulings** (2026-10-14). On the three fixes:
agreed. On direction 3 (the open archive as a place): the head and the rail are the two parts to
think hardest about, and nothing is ruled on the rail. On the head's crumbs, first rulings: the
leading *Archives* crumb goes; the archive's name is the root and never collapses; the folders
below it may; what collapses becomes an ellipsis button whose menu lists the collapsed folders,
each cut to a width with the full name in a tooltip of the app's own style and no long delay,
the menu capped in height with a scrollbar and a few rows of slack; and the way back to the list
stays until the rail carries the open archive — Explorer's conventions come with Explorer's
obligations. Still to design: how a very long archive or folder name is cut (a fixed cap, the
window's width, or both) and how many middle folders fold; the proposal on the table is both — a
per-crumb width cap with an end ellipsis and a tooltip, plus a fit-to-width fold that keeps the
root and the current folder and adds parents from the current one outward while they fit,
re-measured once per resize. The user also asked that names never exceed NTFS's and SMB's common
limits and that over-long names fail gracefully — which R20 (255 UTF-16 units per element,
reserved names, forbidden characters) and the `name_refused` / `path_refused` flow already do;
the one gap is that the page's own name fields check only the slash, so an over-long name is
refused by the core with a generic line — a small item for the next batch. Rulings: the form
rule stays as written — leaving an untouched empty field marks it, the reviewer's "only a field
typed into since the prompt" refinement declined; the `wails3` CLI is aligned to the pinned
beta.20 (its bindings differ from beta.16's in nothing but a comment); the bare closes are fixed
at the orchestrator's discretion (above); the drifted documents are cleaned (above).

**Phase 0 of the polish review: the small exact fixes and the S-sized wins** (2026-10-14). The
user asked for phase 0 as the review defines it — section (c)'s thirty one-liners and the
S-sized pieces that need no foundation; the pieces that belong to directions 5, 8 and 9 wait for
phases 1 and 2, and the crumbs of direction 3 wait for their fold rule. Four Opus 5.5 groups,
each owning its files, each reviewed and three repaired; one more agent took the two halves that
fell between groups. Done: the touch sub-line and the danger underline drawn as meant (a marked
field keeps its red underline and nothing else); disabled buttons keep the pointer so their
title says why they are greyed; the Keystore's Backups card hands *Import records…* over instead
of only going there; the ceremony panel no longer prints its title under the dialog's; the step
cards ease opacity and shadow, not a gradient, and the third card stays green from the touch to
Done; the rail's hover is visible and the tick is 160 ms in the spec as in the code; every page
head is one height (62 px); size columns are right-aligned by their header; every command that
opens a dialog or picker ends with an ellipsis; the key-name placeholder says what an empty
field produces (the serial, on import too); the recovery reveal names the key ID once and "the
Keystore page"; the brand mark sits at one point on the lock screen and in the rail; Settings
explains the vault/machine split once; compacting and forgotten rows grey the commands the core
would refuse, with its words; the details pane's Open is a standard button; *New archive…* opens
the new archive on its root with the Add menu open; *Delete archive…* and *Forget key…* ask
first and let the archive go only on consent, on both pages; the Files and Key columns leave the
Archives list (Files was "—" for every row not open) and the key version lives in Details; an
empty vault shows real buttons; *Open file…* (Ctrl+O) and an `.efd` dropped on the Archives page
open by §14's chain; "unused", not "free", for an archive's slack; the empty-folder line names
the folder; the conflict questions put the accent on no button; Extract defaults to *Ask* and
remembers the last policy for the run; Rename, New folder and Extract are forms (Enter submits,
the field has focus, Rename selects the stem); the preview pane keeps its size and shows a ring
only after 300 ms; the page's name fields mirror R20 exactly (255 UTF-16 units, forbidden and
control characters, reserved names, trailing dot); the user's own Cancel ends in a neutral
"Stopped.", the strip's Cancel reads *Cancelling…*, the drag-out hover says *Dragging N items*,
the strip names the archive; quantities are figures; an unknown code says "Something went wrong
(code)" with the code in mono; the foot's countdown is the rule as static text until the last
minute, a clock time when the cap is nearer; the tray names the vault and its state in a greyed
header and the tooltip, and offers *Unlock…* where the window would show the lock screen.

Rulings reversed or refined by it, each marked in APP.md: Extract's default `ask` reverses
2026-09-10's `replace` ("the wizard default of every archiver" — WinRAR's own help marks *Ask
before overwrite* as its default, Explorer's Extract All asks per conflict) and the remembered
policy refines that day's "nothing is kept from the last time"; the Archives list's columns
reverse 2026-09-07 Revision 2's set; the quiet countdown refines 2026-09-12's always-on seconds;
*Dragging N items* refines 2026-09-11's one label throughout; the tray's header and *Unlock…*
refine APP §2.4; the delete asked first refines §13's close-first; the third card's green
through Deriving refines §6 Motion; the Backups card's pointer refines §13; disabled buttons
taking the pointer and the 62 px heads are new rules. Left, named here so they are not lost: the
compare list of the conflict dialog still starts every differing row on *replace* (direction 7's
question now that Extract asks); the tray stays *Open* while the vault is locked with archives
open, since a ceremony begun under the archive page would run unseen; the idle clamp is mirrored
in the page and the tray because the core does not expose the effective minutes — a
`VaultStatus` field would be one truth; the empty vault's line flashes for one List round trip;
the Archives page's own `letGo` closes with the kill switch where the core says a delete cancels
nothing; direction 4's *Stay unlocked* and InfoBar and direction 10's running-operation tray
line wait for their phases. Nothing of this phase was looked at in a real window: the gates and
a few uimock checks only — the user's eye is the next gate.

## 2026-10-17 — After phase 0: the compare list, the tray's Unlock, one truth for the timeouts

**The compare list keeps replace, and counts** (2026-10-17). Phase 0 left the extract conflict
dialog's compare list — *Let me decide for each file* — starting every differing row on replace
while the dialog's own default had just become `ask`. Asked, the user ruled the default stays:
extracting into a folder that already holds the files is, nearly always, putting new copies over
old ones, and adding only what is missing is the rarer wish, one click a row, *Skip all* before
the list or *Cancel* in it. The alternative the user also offered — nothing pre-selected and
*Continue* held until every row is answered — was weighed and not taken: it taxes the common
case to guard the rare one, in a list entered by choosing to decide. What changes is visibility:
the foot now counts what *Continue* will do — "3 will be replaced · 1 kept under a new name · 2
skipped" — from the same plan the button sends, so the count cannot drift from the act. APP.md
§3 says it.

**The tray unlocks from any locked state** (2026-10-17). Phase 0's tray offered *Unlock…* only
when the window would show the lock screen; locked with archives still open, the window shows
their page and its banner, and a ceremony begun under it would have run unseen, so the item
stayed *Open*. Ruled: the item reads *Unlock…* whenever the vault is locked; it begins the
ceremony as the lock screen's first button does, shows the window, and emits `shell.unlock` — no
payload — which the page answers as the banner's own Unlock does, with the lock scene over
whatever it holds, so the ceremony is seen; the page ignores it with no vault or the vault
already open. Two edges, accepted and named: the lock scene unmounts the archive page, so an
extract dialog not yet confirmed, or the compare list's ticks, are lost under a tray unlock (the
conflict question itself lives in the store and returns) — a guard that kept the page would
bring back the unseen ceremony, the very thing this removes; and a window just re-created from
the tray is not listening when the event is sent, which only matters while a left archive is
still draining a body (`OpenArchives` above zero for a few seconds) — the fix, when it is worth
it, is a pulled flag at boot like §14's `PendingOpen`. APP.md §2.4 says the rule; the mock plays
the event.

**One truth for the timeouts** (2026-10-17). The idle and absolute timeouts are the registry's
minutes after the core's clamp (`timeouts()`: 0 is the default, 1–30 kept, outside clamped with
`vault.timeouts_clamped`), and phase 0's static foot line and tray header each re-derived that
rule from the stored value — two copies that would have drifted silently the day the clamp
changed. Ruled: `VaultStatus` carries `IdleEffectiveMinutes` and `AbsoluteEffectiveMinutes`, the
minutes the timers were armed with, set in the critical section that arms them and zero while
not unlocked, as `LocksAt` and `AbsoluteAt` are; the foot and the tray say the core's number and
keep no rule of their own; the page's and the tray's re-derivations are deleted, the bindings
regenerated, the mock's canned status carries the fields (a state made unlocked from outside
gets the defaults). One label still knows the default by itself — Settings' "default (10
minutes)" — and goes with direction 8's copy. APP.md §3 lists the fields, §6 names them for the
foot.

**The first way in, as the user wants it** (2026-10-17, ruled for direction 1, to be built in
phase 2). Reading direction 1's mock of the create dialog, the user had one change: until a way
in is chosen, each way's card shows only its compact introduction — no name field, no password,
no checkbox — and the chosen card expands on the click, animated, the other collapsing as it
opens; the chosen password, standalone or the one every YubiKey must carry, is typed in that
step, two fields that slide open under the card (under the checkbox, for a YubiKey) rather than
in a later prompt; and the YubiKey's name stays optional. Checked against the core: `firstWayIn`
asks the chosen password *first*, before the key is enrolled, for both kinds, so the dialog's
*Continue* starts the ceremony and the page sends the typed password at that first prompt by the
auto-send path a PIN's acceptance already uses, then clears it — the secret stays in the page no
longer than it does today, and the core changes nothing. Taken with it, the orchestrator's
additions: a line under the cards that says what comes next and changes with the choice ("Next:
insert the key, enter its PIN and touch it. Then your recovery key is shown once." / "Next: your
recovery key is shown once."); the recovery key as a fixed card that says it is always made and
shown right after; the same component reading right in the import dialog ("How you'll unlock the
imported vault"); the mock's location line ("Kept in … · Keep it elsewhere…"); the expansion by
grid rows over 220 ms on the entering curve, still under reduced motion; arrow keys moving the
choice with the expansion following; the form rule of `lib/forms.ts` for the fields and the
minimum of 8 for the password. Phase 1 (directions 2, 5, 8) was approved the same day and
started first, since direction 1's mocks are drawn in its tokens and words.

## 2026-10-17 — Phase 1 of the polish review: the type ramp, the controls, the words

**Direction 2, a type ramp and a 4 px grid** (2026-10-17). Built as the review drew it: six type
tokens on whole-pixel line boxes — cap 12/16, body 13/20, strong 600 13/20, sect 600 16/22, sub
600 20/28, hero 600 28/36 — and nothing else (the fifteen sizes are gone, with every
letter-spacing, uppercase eyebrow and weight but 400 and 600); a spacing scale of 4, 8, 12, 16,
20, 24 with its rules of use (card inset 16, strip 12, icon-to-label 8, layer gutter 24), the
twenty-three literal gaps snapped to it; secondary text in `--ink-2` wherever it is read (6:1 or
better on every ground in both themes), `--ink-3` only for a placeholder, a disabled label, an
icon; one key-value component, `<dl class="kv">`, inline or stacked, for every fact the panels
and dialogs show; mono at 0.92 of its line in the second ink. Kept against the review: the heads
stay centred at the 62 px phase 0 ruled, not aligned on baselines (the three groups disagreed
and the arithmetic favoured centring); the kv row pitch is 28, on the grid, not the mock's 26.
Open: whether the touch lead inside a 460 px dialog should take sub rather than hero; the
recovery cells overflow at the 880 px minimum width, a layout question for direction 1.

**Direction 5, Windows controls, not web controls** (2026-10-17). Built: text fields with a
neutral underline at rest, a fill on hover, the 2 px accent only on focus, the 2 px danger when
invalid — the always-on accent underline of the mockup is gone, and with it the painted radial
"Mica", a solid ground until phase 5 gives the window the real thing; disabled buttons lose
their hue through `--ink-dis` / `--accent-dis` / `--on-dis` in both themes, no opacity ghosts,
and enable over 120 ms; the rail item as NavigationView, a fill and a 3 px pill inside the item,
regular weight — not the raised white card the mockup drew; cards flat, shadows only on what
floats; list rows with a rounded hover, selection as wash and pill alone (the floating tick and
the bold name are gone), checkboxes revealed on hover or selection; the dialog as a
ContentDialog — 24 px body, a 20/28 title, a footer band with equal-width buttons that wrap, the
act first and the way out last; WinUI's 20 px checkbox and radio, the slider's 4 px track and 12
px core, the 3 px progress line; a hyperlink button only where a control reveals or goes
somewhere, no underline at rest (reversing 2026-09-07's underline); a forced-colours block for
contrast themes (so this entry said; none was built, which the phase-5 study found and
2026-11-01 built). Not built, named: one indicator sliding between rail items (the pills still
grow and shrink), the Archives list's single-select (direction 6), the ceremony dialogs' in-body
Cancel (the one web-modal shape left, direction 1's), Segmented's bold selection, the wide
dialogs at 640 rather than WinUI's 548.

**Direction 8, one word per thing, consequences first** (2026-10-17). Built: the glossary on
every label and in `strings.ts` — vault (never keystore on a screen; the page is *Vault*),
unlock method (never slot or way in), backup, *Re-key archive…* and *Re-key vault…*, *Forget
archive…* and *Restore*, *Find missing files*, *Inspect a backup…* and *Test that a backup
opens…*, *Import archives from a backup…*, *Replace this vault with a copy…*, *Password with
every YubiKey*, a YubiKey never a bare key; the verb table (a command names what happens, ends
in … when it opens a dialog, and the dialog's primary repeats it); the dialog template for every
consequence dialog — the consequence first, in the user's words, then the safety net; the lines
table ("Opening the vault…", "This key unlocks <vault>.", the backups card, the reopen banner,
the Settings labels, chips in sentence case, a relative date only where recency is the point);
two registers, the format's words moved into a *Technical details* section of the Details dialog
and the warnings' *Why?*; a vitest that walks `strings.ts` and fails on a banned term outside
that section; the *Look* row removed (one look in this version — the 2026-09-06 ruling stands,
the row goes) and the *Recovery record* row hidden until a volume export exists; quantities in
figures. Chosen along the way: the house voice keeps its uncontracted forms ("cannot", "you
are") where the review wrote Windows' contractions — one voice, changeable in one pass if the
user prefers the other.

**What the visual checks found, and the fix pass** (2026-10-17). Each direction ended with
headless screenshots against the mock backend, compared with the mocks: the type ramp, the grid,
the states and the words were there as built, and so were defects no gate sees — the Archive
page's title cut to "Photos 2…" in an empty head (`.head-name`'s max-width against a
shrink-to-fit heading), a ticked box drawn without its tick (a `display: block` from the days of
Chromium's own box beating the new grid), a lost space in the Archives head's meta line (Svelte
trims the start of an `{#if}` block), kv values cut at one line where the direction wraps them,
two-line rows whose cells sat 8 px below the name, option labels in the second ink, Chromium's
own search-cancel glyph and selection blue, a resize grip on the description, the Vault's cards
12 px apart against Settings' 4, the step named "PIN" at rest and "Password and PIN" live with
the PIN first, the Delete dialog's name as hint and placeholder both, the purge toast passive
and saying "key", the close question's accent on the tray. A fix pass of two groups, reviewed,
took every one of them — the title whole at 880 as at 1280, the tick drawn, the space back,
values wrapping, cells on the name's line at 36 and 52 px, option labels in ink, Chromium's
glyph and blue gone, the grip gone, the Vault's cards at 4 px, *Technical details…* a hyperlink
button under the facts, the Settings section *Compression*, the Rename and Extract titles naming
their object, the step *PIN and password* in one name at rest and live, the Delete dialog's
field focused and its hint said once, the purge toast in the user's words under the banned-terms
walk, the close question with two standard buttons and *Quit* first, the lock screen's last
inline lines in `strings.ts` — and a re-shoot of twenty-nine screens found nothing left of the
list. The wide dialogs stay at 640: at WinUI's 548 the Technical details' key-version table cuts
its KID. Open for the user: a described row is now 52 px where one-line rows are 36 (direction
6's height, taken early); the lock screen's recovery refusal during a backup check or an import
now names the file's key, not the vault's; "Name this key" in the add-method dialog is the one
bare key left, by the spec's own quote; Enter confirms the Delete dialog once the typed name
matches. Nothing of this phase has been seen in a real window: the user's eye is the next gate.

**The close question's buttons, by the user** (2026-10-17). Phase 1's fix pass had made the
close question's two buttons equal — standard both, *Quit* first — reading the 2026-09-13 ruling
as a ban on any default. Seeing it, the user ruled otherwise: if the window's close is to ask,
the question wants a way out of its own — a close button in its top-right corner that cancels
the question, leaves the window open and remembers nothing, the same as Esc — and *Quit* drawn
in the accent, since quitting is what closing means by default; *Keep running in the tray* stays
a standard button beside it, and "Remember my choice" applies to whichever is pressed. This
keeps the 2026-09-13 point exactly: the close never defaults to the tray — it defaults to
quitting, and Enter says so. Built as a corner button the dialog component offers on request (32
px, subtle, the × glyph, on the title's line inside the dialog's padding; "Cancel (Esc)" as its
title), used by this dialog first and open to others later; the footer band holds the two
answers only. APP.md §2.3 says it.

**The first way in, built** (2026-10-17). Seeing the new build, the user asked why the create
flow looked unchanged — it was: the ruling of the same morning had been recorded, not built, and
phase 1 only restyled the old select. Built now, ahead of the rest of direction 1: the method
cards (YubiKey, Password, and the recovery key as one fixed caption line rather than a card, so
the dialog fits), collapsed until chosen, the chosen one opening by grid rows over 220 ms with
the other closing, real radios under the card heads so the arrows move the choice; the YubiKey's
optional name and the tick for a password with every YubiKey, whose hint says that every YubiKey
added later asks for it and the recovery key never does; the two password fields sliding open
under the tick or in the Password card, judged by the form rule and the minimum of 8 before
anything starts; a caption under the cards saying what comes next; the location line as one
caption line with the path shortened in the middle; the create, setup and import dialogs as
forms, anchored at the top so the head stays put while a card grows (the create dialog's tallest
state, 775 px, fits an 820 px window). The password's path: typed in the card's own state, never
bound out; taken by *Create vault* into a one-shot slot in the store; sent through
`submitSecret` at the ceremony's first Choose prompt — which the core asks first for both kinds
— and cleared there, on every end of that ceremony before the prompt, on the dialog's close and
on a failed call; card 2 then says "Using the password you chose." and falls back to its two
fields if the core keeps the prompt. The mock now plays the create, import and setup ceremonies
so the flow can be shot. Left open, measured: the import dialog with a backup and the YubiKey
ticked is 864 px of body and scrolls at 820 (shorter import copy, a wider import dialog, or
folding its facts — not ruled); the create dialog with a chosen place scrolls 47 px when the
replace note adds two lines; at 1024x768 the ticked states scroll by about 50 px; the anchor is
20 px rather than a tenth of the window until the window is about 975 px tall; the tick's hint
wraps to two caption lines; the open card's focus ring touches the next card 4 px below; Enter
on a card's radio submits, as WinUI's default button does, so Enter on the YubiKey card starts
the ceremony with the name it has. Also in the same commit: the close question as the user ruled
it (the entry above).

## 2026-10-18 — Direction 1: one stage for the unlock

**One stage for the unlock, built** (2026-10-18). The user asked for the rest of direction 1
after the cards, and it was built in three stages — the stage, the states, the dialogs — each
reviewed, each shot with headless Edge against the mock and fixed from what the shots showed,
then reviewed as a whole. The lock screen is one centred panel, 440 px wide with its top at 14vh
in every state, that changes in place — the ruling of 2026-09-06 restored, and the three cards
of 2026-09-07/08, two of them dim placeholders, gone with their wording in APP.md §6. The step
line (1 YubiKey · 2 PIN and password · 3 Touch; the password's and the recovery key's shorter
lines) exists only while a ceremony runs, its discs filling with a check as steps pass, and its
space is kept at rest so nothing moves. At rest: the vault's name, "Locked · last unlocked
yesterday, 03:24", *Unlock with YubiKey* focused so Enter starts, *Unlock with recovery key*,
and the two maintenance links of every daily unlock folded into a quiet *Backups and copies…*
menu; a gear beside the state word opens Settings, which needs no vault. An explicit Unlock —
the banner's, the foot's, the Vault page's, an Explorer open's, the tray's — starts the ceremony
at once by the vault's everyday way in; an idle or Windows lock lands on the rest panel. Insert:
the key art (one component, `KeyArt`, four LED states) breathing while the page listens. PIN and
password: the slot chip, the PIN with its tries as the hint, a reserved line that holds the rule
or the error without moving anything, the password under it, *Continue*; retries turn attention
at 2 and danger at 1, and the last try carries an attention bar with the one way out, *Use
recovery key*; a password refused after the touch keeps the touch's check and its button reads
*Unlock*. Touch: the whole stage turns the touch gradient (the overlay's opacity eases 220 ms;
the leaving PIN view fades as it was), the rings pulse, the hero lead, no timeout number;
Opening and Releasing keep the green with the rings held at half and only the words crossing;
Done pops its check and holds 320 ms before the shell rises, the header's padlock opening with
it. Failure where it happened: a touch timeout stays on step 3 in neutral ink with *Start
again*; a wrong PIN crosses into the reserved line. The password-only vault unlocks in one step,
the field in place. The timing table is APP.md §6 Motion's Unlock paragraph now.

**The states on the stage** (2026-10-18). The recovery key's step: the vault's name, "Type or
paste the 48 digits from the sheet…", the vault's recovery keys listed ID first and quietly,
eight 90 × 40 px cells with 20 px digits, a small accent tick on a finished group that checks
out, a 2 px danger underline and the group's number in the message on one that does not,
*Unlock* with *Cancel* beside it and "5 of 8 groups" at the row's end; a refused key keeps its
digits, marks every cell at 1 px as any refusal is marked, and names the key ID as the thing to
check. No match: the art with the LED dark and *Use recovery key* as a button where a sentence
used to offer it; two keys in: the second key fading in the art; the pending touch at rest: the
art breathing, the info line, and *Continue unlocking* as the primary since it adopts the touch;
the deadline note on the same info line; blocked: a danger bar naming whose PIN and the recovery
key as the way, the only way out on the last try; no Smart Card service: an attention line under
the insert view. First run: "Create your vault" and one sentence, *Create a vault…*, *Restore
from a vault or backup…*, *Test that a backup opens…*, no numbered START, no empty white; finish
setting up takes the same shape. The damaged vault: the name and the path, the kept copy first
as an attention bar with *Use that copy* inside it, *Try again* and *Restore from another
file…*, *Rebuild the vault…* last with its consequence on its own line; the absent, busy and
broken vaults on the same panel, each with its own state word (*Open elsewhere*, *Damaged*,
*Needs attention*, *Needs setting up*, *Not found*, *No vault yet*). Every view that replaces
the one holding focus gives it to its first button. The ceremony in a dialog (`CeremonyPanel`)
has the stage's internals: the two-part line for an enrolment ("Prove it is you · Add the new
unlock method"), the key art, the chip, the fields, the touch takeover inside the box, a pinned
height so the box never jumps, the dialog's own foot band for *Cancel* and, after a failure the
user did not choose, *Start again*; a typed proof leads with what to type and why; and the green
stays through an enrolment's second touch, which the whole-tree review caught leaving early. The
mock stages every state (its previews are listed in server.py's docstring) and plays explicit
and tray unlocks.

**Chosen along the way, and left** (2026-10-18). Chosen against the mock, for the house: the
step label is *YubiKey*, never *Key*; no contractions; the busy vault's word is *Open
elsewhere*; the damaged vault's kept copy says "Enfold kept the vault it replaced on <date>",
since the retired file is whatever a replacement retired; a lead inside a dialog takes the
section size under the dialog's own title; a refused recovery key underlines the cells at 1 px
and points at the key ID rather than faulting a group. Left: the insert view's *Cancel* now
takes the focus, so Enter twice after *Unlock with YubiKey* cancels the wait (the focus could
stay on the stage there); the panel's height eases only across a view change, not for an error
line inside one; "Drive D: is not connected" for an absent vault needs a drive-root check the
core does not make; the Done hold of 320 ms is coded but the mock cannot play a whole unlock; in
a dialog, *Start again* keeps the failed ceremony on screen until the new one's first event, and
its way out reads *Cancel* where *Close* may be truer; the setup-needed panel still shows
*Backups and copies…*; `.u-lead`/`.u-meta` are dead rules and a few comments still say "card 2";
the deadline note keeps the string §2.2 quotes. Nothing of direction 1 has been seen in a real
window: the user's eye is the next gate, and the YubiKey's real timing (the LED, the touch's
blink) is what the mock cannot show.

## 2026-10-18 — Direction 9: rank the warnings; give safety its receipts

**Rank the warnings; give safety its receipts, built** (2026-10-18). The user asked for
direction 9 after direction 1, skipping the close question, which was ruled and built on
2026-10-17. Three facts were checked before anything was designed, and they decide the words:
Verify hashes the file's raw bytes (SHA-256) and authenticates nothing — it repairs a stale
envelope, records the hash with the seq and size and clears the open archive's copy-mismatch,
and the hash is shown in Technical details and read nowhere else; the Tampered state freezes the
vault file at the keystore (every registry write refused, every mutation ceremony refused, the
reveal admitted) while an archive's own saves still commit and owe their receipts; and an
archive left open after a lock is decrypted and still saves (§2.3's "what stays usable after a
lock"). Built, in three parts and a spec pass: the tiers, fixed by code in `lib/notices.ts` —
danger for the three tampered codes, info for the stale copy and the clamped timeouts, attention
for the rest and for any code no one has classified — the tier setting the colour and the icon
(a new error circle for danger) and nothing else, the Locked chip with no tier; the Tampered
banner as one component on five surfaces (the lock screen's notices, first; the Archives page,
an archive's page, the Vault page and Settings, first in the body), its three sentences,
*Replace with a copy…* that locks first from a page and asks the lock screen once, and *Why?*
opening the two-cause sentence; the locked copy made true in its three places — "Photos 2024 is
still open in Enfold, decrypted. Changes to it are still saved." with *Show* and *Close it* on
the lock screen, "The vault is locked. Photos 2024 is still open: decrypted, and changes to it
are still saved." with *Close archive* and *Unlock* on the pages — from `VaultStatus.Opened`,
which follows renames; the backups card opening with its receipt from `Vault.BackupStatus` (the
last backup's time, the archives, the archives created since, the archives re-keyed since —
never `modified_at`, which every save moves): never, behind and current, *Export backup…* in the
accent while a backup is owed, the consequence sentence, the old caveat only under a date; the
recovery key's dialog at 520 px with the ID once as the heading's label, the two risks in two
sentences, *Print…* the suggested action, *Save as a text file…* straight to the native dialog
with its caution inline, an optional readback of two random groups that ticks and never gates,
and *Done* after any way out; *Verify* renamed *Refresh fingerprint* with a *Fingerprint* fact
row in four states (none, owed, current with the check, behind by N saves), Technical details'
rows renamed and explained, the copy-mismatch note naming the command, the command greyed while
Tampered since it writes the registry; the password-off dialog on a standard button with "After
this, a YubiKey opens the vault with its PIN and touch alone. One of the vault's unlock methods
is asked for first."; one info line on every extract, "The extracted copies are ordinary files,
outside Enfold's protection."; and the boot failure as a panel — the brand, "Enfold could not
start", the code's sentence, *Retry*, *Open the data folder* (`Shell.OpenDataFolder`) and *Copy
details* — with a gap that predates it closed: a status accepted after the first call failed now
opens the gate instead of clearing the failure and leaving a bare splash. The spec was written
in one pass after the code and reviewed against it; `IncomingFile.Tampered`'s line in the import
dialog and every failure bar wear the danger wash and the error circle with the banner.

**Chosen along the way, and left** (2026-10-18). Ruled at the end, against the briefs where they
differed: "again" appears only on a way actually taken (after a print the band is *Done*, *Print
again…*, *Save as a text file…*), since *Save again…* would claim a save that never happened;
the boot page's button is *Open the data folder*, the name the ruled sentence of 2026-10-14 and
Settings already use, not *Open Enfold's folder*; the re-key count is archives re-keyed, each
once, which the banners agent changed in the core against its brief and rightly, since a version
count would say two for one archive re-keyed twice; the caveat "Recorded here, not proof the
file is still there." stands only under a date, never under "No backup is recorded here"; *Show*
before *Close it*; failure bars (a refused unlock, a blocked PIN, a dialog's failure) sit
outside the tier table but take the error circle, the merge dialog's line over a file that fails
its own hash is danger, and the reveal's used-link state is info; two accent buttons on the
Vault page while a backup is owed are accepted, each card keeping its own primary; the extract
line is said always, because it is true of every destination and a drive-type oracle would miss
synced folders. Left: the lock screen's archives-open notice is reached only through Unlock,
since a lock with archives open shows the page — intended; the copy-mismatch note names *Refresh
fingerprint*, which lives on the Archives page's bar and not on the archive's page; a dated
fingerprint fact ("Taken 2026-10-11") needs a time in the record the format does not keep; a
real authenticated check of an archive's contents stays the honest next step for the command;
the attention and info warnings that arrive while unlocked are still the toast until direction
4's foot popover; the mock cannot stage a never-taken fingerprint or an owed receipt per
archive, and its Lock does not clear Tampered as the core's does; the strip's second line still
shows the core's "hashing"; the replace ask survives a damaged or absent lock card until the
route leaves the lock screen; `--stage-w` and `--stage-top` moved to `:root` so the boot panel
and the lock panel cannot drift. Nothing of direction 9 has been seen in a real window.

## 2026-10-18 — Phase 3: status gets a home and an ending; Explorer's habits

**Phase 3, built** (2026-10-18). The user asked for the third phase after direction 9: direction
4's foot as the status bar, done line, ops flyout, rail dot, cancellable work, pending ring and
standing notices, and direction 7's keys, one *Extract…*, and the conflict and refused-name
dialogs — the research's own cut, with InfoBars, list motion, row menus, *Move to…* and the
viewer left to phase 4 and named as not to be half-built. Built in four parts and a spec pass,
each reviewed, the whole shot against the mock and read: **the foot is the status bar** — 34 px,
always there, so the list never moves (its top measured the same before, during and after an
operation, with two running and the flyout open); the left slot cycles the page's note, the
running operation and the done line, cross-fading; the running line names the operation and its
archive, a 160 px line 3 px high by bytes (a moving segment while the total is unknown), the
bytes and a time left from the last 5 s of samples, and a subtle *Cancel* that reads
*Cancelling…* greyed until the end; two or more running show the latest with *+N*, which opens a
flyout of 40 px rows with each one's *Cancel* or *Runs to the end*; the 42 px strip above the
list is retired with its rules restated for the foot. **The done line**, 6 s or until the next
press in the page's body, queued up to three: *Extracted 15 files to …* with *Show in Explorer*,
*Stopped. 6 of 15 files were written to …* in neutral ink for a cancel (the neutral toast of
phase 0 retired), *Added 2 of 4 files to …* with *Details*, *Compacted Photos 2024: 2.9 GB given
back* (the core's Compact fills Returned now), *Fingerprint refreshed for …*, *Re-keyed …*,
*Backup saved to …* with *Show in Explorer* (its toast retired), *Checked 3 archives · all files
present* (CheckFiles returns a report, {probed, missing}, after joining or starting the pass) or
*No archive was checked* when nothing was probed; a failed operation keeps its error toast.
**The results dialog** is titled by its outcome (*2 files were not added*), each row the name
and the code's copy with *Show in Explorer* for a source on disk, *Copy details* and *Close*
equal. **The rail**: an 8 px accent dot on Archives while anything runs, a 14 px ring at the
percentage when one runs with a known total. **Refresh fingerprint and Extract are cancellable**
(the core already checked its context; a cancelled extract keeps what it wrote and the line says
how many), and the compact and re-key dialogs say *It runs to the end once started.* **The
pending ring**: one primitive, 300 ms, aria-busy, the 14 px ring the preview pane already drew,
on Open from the list (and the row's status cell), Find missing files, Delete, Merge, Save and
Create, with one verb set (*Opening…*, *Deleting…*, *Merging…*, *Saving…*, *Checking…*). **Stay
unlocked** in the idle deadline's last minute; the too-slow refusal says to lock and unlock.
**Standing notices** gather behind *N notices* on the foot's lock chip, a popover with each line
and its tier's icon (direction 9's deferral closed), the arrival toast kept and its kind now
following the tier. **The keys**: one pure keymap (`lib/listkeys.ts`) for both lists — arrows
move the selection and the pane follows (reversing 2026-09-10's *Space selects, arrows move
focus*: that suited a checkbox list, not Explorer), Shift and Ctrl with the arrows,
Home/End/PgUp/PgDn, Space and Ctrl+Space, Ctrl+A, Esc, Enter on a folder, Backspace and Alt+Up,
Alt+Left back to the list, Ctrl+E/Del/F2/Ctrl+Shift+N/F5, Ctrl+N/Ctrl+O/Ctrl+F/Alt+Enter on the
Archives list, a 700 ms type-ahead, Ctrl+L *Lock now* on every page from the foot; the titles
say the key; the *Missing* chip is a button that runs *Locate…*. **One *Extract…*** on the
toolbar with a scope line — the selected items or everything — the destination following the
2026-09-10 rule per scope until the field is edited, Ctrl+E, the pane's *Extract…* as the
selection's shortcut; *Extract all…* retired. **The conflict question** in Explorer's shape: a
title that counts and names the place, three command rows of equal weight with their
consequences, no accent, Esc and the corner close are *Skip*; **the add collisions** the same,
with *Keep both*, a folder meeting a folder said as a merge of what is inside; **the compare
list's** button says what it does (*Extract 2, skip 1*), replacing the 2026-10-17 count line,
with the ticks' rule as one caption; **the refused name** shows the name it would write with
*Use this name* (*Shorten* retired), *Rename…* and *Skip*, all standard, a *Do the same for the
other N* tick for the rest, and how names are shortened behind a disclosure.

**Chosen along the way, and left** (2026-10-18). Ruled at the end: the page's command keys (Del,
F2, Backspace, Esc, F5, Ctrl+E) act from anywhere in the window but a text field, the rail and
the foot included, since the handler is the window's and Explorer's own keys behave so; Ctrl+O
works inside the Filter as the named exception to a field keeping its keys (ruled 2026-10-14,
kept); the done line holds its 6 s even while another operation runs, the slot's *Cancel*
waiting behind it and the flyout keeping it when open; *Opening…* and *Checking…* stay as
labels, the button reserving its wider width at rest so nothing beside it moves; the rail ring's
track is the stroke, not the quiet fill, which vanished on the current item's own fill; the
notices' dot wears the highest tier gathered; *Do the same for the other N* starts unticked,
Explorer's way, and a path refusal's *Skip* is standard like the rest; the conflict question has
no band and no *Cancel* (the corner close is *Skip (Esc)*); when every collision is a folder
meeting a folder the question is still asked, since CheckNames sees the top level only and any
silent policy could overwrite or skip unasked; the two new loops have their tokens. Left: the
core queues a second operation on an archive behind its handle rather than refusing it, so a
running refresh or re-key is said by a chip (*Refreshing fingerprint*, *Re-keying*) and greys
nothing; CheckFiles waits for its whole pass, bounded per path at 2 s but not in total; a dated
fingerprint and the add collisions' sizes and dates still need core fields; the compaction test
fails about 2 in 100 runs on the antivirus's temp-dir race; the mock's paths mix separators; the
foot's fit was measured at 1024 px while the window's minimum is 880; a status re-read that
re-learns a running operation would clear a standing done line. Nothing of phase 3 has been seen
in a real window.

**The reveal's ways, by the user** (2026-10-18). Seeing direction 9's build in the real window —
the recovery key's dialog from *Show recovery key…* — the user found its logic unchanged and the
demo's shape not taken: *Print…* and *Save as a text file…* still stood in the band, equal and
wide, beside *I have written it down*. Ruled, the user's: the two ways that leave the machine
move up under the digits they act on, on one row at their own width, with *Check what I wrote*
beside them; the band holds one button, *I have written it down*, which reads *Done* after a
print, a save the core acknowledged or its own press, and then closes with one click. Built so
(`lib/reveal.ts` `ways` and `band`): *Print…* keeps the accent and the document icon in the row
until any way is taken, and *Done* takes the accent then — one accent at a time. The create's
first showing is the same dialog (App.svelte mounts one component for every kind, *Your recovery
key* titled), so both have it. The "again" rule stands: a way is worded again only once it was
actually taken.

## 2026-10-19 — Phase 4a: one rail, the archive as a place, vault things in one place, the Archives page at its real size

**Phase 4a, built** (2026-10-19). The user asked for the fourth phase after phase 3; it was
split in two, and this is the first half — directions 3, 10 and 6 together, since they share the
rail — with direction 7's row menus, *Move to…* and the viewer and direction 4's InfoBars and
list motion left to 4b. Built in five parts (the core and the rail in parallel, then the Archive
page, the Vault page and Settings, the Archives page), each reviewed, the whole shot against the
mock at four window widths, a spec pass reviewed against the code, an integration review, and a
fix pass on what the reviews left open. **Leaving is explicit** (reversing 2026-09-10's "leaving
the page closes it", whose aim — no timer cuts work off — is kept): an archive closes only by
the rail child's ×, the head's *Close*, opening another archive, *Delete archive…* or the window
closing; a route change keeps it open and mounted and the page comes back to the same folder,
sort and selection; *Close* is the graceful leave everywhere — the head, the rail, the locked
lines of the Archive and Archives pages, the lock screen's notice, the needs-reopen bar — and
*Force close*, the kill switch, is offered only for an archive still held after a leave. **The
rail** is one spec: the brand row (until direction 5's caption), the vault head (the name over
its state word, a quiet button to the Vault page), *Archives* with an indented child row per
open archive (the name, the app's tooltip, a 20 px ×), *Vault*, the gap, *Settings*; below 1008
px it is 48 px of icons with a hamburger flyout carrying the labels, the head a 32 px padlock
that is *Lock now* or *Unlock*, the op dot or ring on the icon's corner, the child a 20 px
glyph; the app's own tooltip (`lib/tip.ts`: 300 ms, on focus at once, one at a time) stands
beside a rail item, since under it it covered the next one. **The Archive page**: the head is
the path as crumbs with the user's rulings of 2026-10-14 and the fold rule now closed — a
per-crumb cap of 240 px (the root 320) with an end ellipsis and the tooltip, and a fit-to-width
fold that keeps the root and the current folder and adds parents from the current one outward
while they fit, the folded ones in an ellipsis menu in path order, capped at about eight rows
with a scrollbar; an ancestor's crumb is a *Move* drop target; the toolbar *Add ▾* (*Add files…
· Add a folder… · ─ · Create folder… Ctrl+Shift+N*), *Extract…*, *Rename…*, *Delete…*, More
(with *Delete archive…* in danger ink until 4b's row menu) and *View ▾ › Preview pane Alt+P*
kept in settings.json (`PreviewPane`, this PC's); the pane at rest names the folder, counts it
and lists the archive's facts with *Extract…*; with several selected it counts them and offers
the accent *Extract N items…*; a file with no preview shows its type at 48 px, "No preview for
PDF documents", the facts and a standard *Extract…* — never offered as the cure; the empty
folder offers *Add files…* and *Add a folder…* and "or drop files here"; the last opened archive
is remembered in memory only and offered after the unlock with the foot's "Enter opens Photos
2024"; a file opened from Explorer while locked is named on the stage's rest and unlock views
("Unlock to open photos-2024.efd", with a ×) and opened again after an import's merge. **The
Vault page** in three sections: *Unlock methods* with the header's *Add an unlock method…* and
*Re-key vault…* and each card's own *Show recovery key…* and *Remove…*; *This vault* with
*Rename…* (a one-field dialog, the only place the name is edited; the core's SetSettings moves
the status's name so the tray follows) and the two lock times as selects applying the moment
they are chosen with the pending ring and a refusal line, reading "Unlock to see" while locked;
*Backups and copies* with every maintenance action — *Export backup…*, *Inspect a backup…*,
*Test that a backup opens…* (the file picked first, then the lock, then the lock screen takes
the one-shot ask), *Import archives from a backup…* (the merge dialog mounted above every
route), *Replace this vault with a copy…*, and "Archive files: 1 missing" with *Find missing
files*. **Settings is this PC only**: one column, *When the window closes* as three radios,
*Theme*, *Compression*, *About*, every choice applying at once, no save bar — the bar's one job
is the staged edit it was designed for, the archive's name and description. **The tray** names
the running operation and its percentage under its header (the shell routes the operation events
to it). **The Archives page**: titled *Archives*; a 40 px bar that never wraps, folding its
verbs into More from the right with the destructive ones last in danger ink and a greyed item's
reason as a second line; *View ▾* with *Show hidden* and *Forgotten (N)*; rows of 52 px in two
lines (the name with its chips, then the description or the file's folder); single select
without checkboxes (reopening 2026-09-10's one list idiom for this list only, since every action
here is one archive); the side pane from 1133 px of window with the facts first, the file, the
edit behind a pencil with the save bar, *Technical details…* and *More ▾*, and the vault's
summary when nothing is selected; the bottom panel below that; the Forgotten view with *Restore*
and *Delete archive…* per row and a chip into it; *Show hidden* lists hidden records only. The
core applies the lock times only from a read taken unlocked, which closes a race the old draft
path had too.

**Chosen along the way, and left** (2026-10-19). Ruled against the briefs or the reviews: the
app's tooltip stands beside a rail item, not under it; the Vault page keeps two accents while a
backup is owed (each section's own primary), and its *Rename…* stays live while locked, since
the name is this PC's; at 1008 versus 1007 px the file list folds *Modified* with the expanded
rail and shows it with the compact one — each width shows what fits its own list; "(Compact to
reclaim)" stands on its own caption line in the 264 px pane; the bottom panel's collapsed line
carries the vault summary's head and backup row when nothing is selected, since the panel's
motion is built around a row; the summary's *Export backup…* starts the export on arrival; the
Settings section holding the close action is *Window*; the Forgotten chip stays while its view
is up, as the way out; the *Do the same* ellipsis menu's slack is up to ten rows whole, else
eight and a half with a scrollbar; the needs-reopen bar hides its button while draining, the
head's *Force close* being the one way; the tray says "Dragging out from" where the foot says
"Extracting N items from" after a drop; the shell's event routing to the tray (main_windows.go)
was outside the brief and is kept, since the core emits no status while an operation runs. Left:
"Drop now…" for a forgotten record and a slot's rename need core calls that do not exist;
"Archive files: not checked yet" stands after an unlock although the core's own pass ran, since
nothing exposes its report; a one-field `SetPreviewPane` would spare a whole-struct write;
CheckFiles waits for its whole pass with no total cap; the tray's tooltip can pass Windows' 127
units with a long name; the merge list does not pin the file the user opened; the ellipsis
menu's 240 px cut is a literal, since the menu is portalled out of the head's custom properties;
the locked Vault page shows the timeouts' default for a frame right after an unlock; the add
collisions still lack sizes and dates. Nothing of phase 4a has been seen in a real window; the
rail's two forms and the crumbs' fold are what the user's eye should judge first.

## 2026-10-26 — Phase 4b: row menus, the viewer, Move to…; InfoBars, the notice slot, list motion

**Phase 4b, built** (2026-10-26). The user asked for the second half of phase 4 and said they
would look at the whole after it. Built in three parts in sequence (the menus; the viewer and
*Move to…*; the notices and the motion), each reviewed and repaired, the whole shot against the
mock and read, a spec pass reviewed against the code, an integration review and its repair, then
a short fix pass. **The menus**: the app's own context menu (`ContextMenu` on `lib/menu.ts`, the
component that draws every menu) on every row of both lists — a right-click selects an
unselected row first and keeps a selection; the default item bold and first; the key at the
item's right; a greyed item's reason as its second line; the danger ink for the destructive ones
— on the lists' blank areas (*Create folder…*, *Add files…*, *Add a folder…*; *New archive…*,
*Open file…*), on every text field that is not a secret (*Cut*, *Copy*, *Paste*, *Select all*;
*Paste* through the page's clipboard read and greyed with "Use Ctrl+V" where the WebView refuses
it) and on the Technical details dialog (*Copy all as text*); Shift+F10 and the Menu key open
the focused row's menu, bringing a row scrolled out of view back first; the file menu reads
*Open · Extract… · ─ · Rename… · Move to… · ─ · Delete… · ─ · Copy name*, the archive row's the
bar's own commands with *Technical details…*, *Locate…* on a missing row and *Restore* in the
Forgotten view, one command list per row shared by the bar, the pane's More and the menu. This
is not the WebView2 menu 2026-09-06 turned off, which stays off. **The viewer**: Enter on a
file, a double-click or the menu's *Open* opens it large over the layer on the pane's own
pipeline — a dark stage in both themes, a 40 px bar with the name, its place among the folder's
previewable files, its facts, *Extract…* and ×; ← → Home End step, Esc or Enter closes and the
focus returns to the row; video and audio with their own controls; a PDF, a HEIC or any kind the
pane cannot show opens on its type at 96 px with "No preview for PDF documents" and *Extract…* —
no renderer in the window (2026-09-13 kept); a picture is only ever shrunk to fit, never
enlarged; nothing is written and nothing kept after it closes; a picture cannot be dragged out
of the viewer or the pane as a file (the integration review's catch: an <img> is draggable by
default and Chromium hands a dragged image to the drop target as a file). **Move to…** from the
menu, Ctrl+Shift+M and More: a dialog with the archive's folder tree read lazily from `Page`,
the current folder and the moved folders' own subtrees greyed with their reasons, *Create
folder…* in place, *Move* the accent; and spring-loaded folders during a self-drag (700 ms over
a folder enters it, over `..` goes up). **InfoBars replace toasts** (2026-09-07's top-centre
placement superseded): `store.notice(text, kind)` with info, success and error; the bars stand
in the page's notice slot over the list's top under the banners, the list's width, with the
tier's icon, left-aligned text and a ×; info and success leave after 3 s plus 50 ms a character,
at most 8 s, pausing while hovered, while the window is away and while the viewer is up; errors
stay until closed; three at a time, newest first, the rest waiting; a repeat of the same words
takes the top with a whole life; Esc closes the newest error after a dialog, a menu, a popover
and the viewer have had the key; on the Vault and Settings pages, the lock screen and the boot
failure the bars stand in flow at the top, and inside the topmost dialog while one is up. **The
notice slot** between the command bar and the list holds the stateful banners in direction 9's
order and opens and closes each one's height over 220 ms, so the list slides; the Tampered
banner stands in it, under the commands it greys (reversing 2026-10-18's "first in the body", so
one slot holds every notice; the greyed commands' title now says "the banner on this page has
the button"). **List motion**: the tbody fades in from ±8 px on a folder change, rows an
operation added wear a 1.2 s accent wash at half the selection's, a deleted row fades 100 ms
before the list re-reads; the Forgotten view fades the same way; nothing under reduced motion.
With this the ten directions of the 2026-10-13 review are all built; direction 5's window is
what remains.

**Chosen along the way, and left** (2026-10-26). Ruled: "Extract here" and "Properties" are not
offered (Enfold has no "here" on disk; the pane is the facts); Space keeps selecting and Enter
opens, Explorer's split; *Rename…* in the menu acts on the clicked row of a multi-selection
while the toolbar's stays greyed, Explorer's way; *Close* and *Force close* stand in the
Archives row menu since the row's commands are one list; in the Move to… tree Enter on an open
or leaf folder presses *Move*, and the arrows do not wrap at the ends; a small picture stays its
own size in the viewer; the secret fields (the PIN, the password, the recovery cells, the
readback) get no menu at all; the rail's flyout takes Esc on the window while open so an error
bar never holds it; the shorter "Restore it first" replaces "Forgotten. Restore it first."; the
InfoBars stand in flow where there is no list, moving the lock panel down a bar's height, since
a floating bar covered its heading; Delete fades its rows and Move does not. Left for the user's
real window, since headless Edge cannot say: whether WebView2 under Wails answers
`navigator.clipboard.readText()` (the field menu's *Paste*; Ctrl+V works regardless), the
spring's 600 ms freshness and 4 px rest slop under a real `Shell.DragOut` drag, the away pause
through the window's focus and visibility events, the viewer's mono text weight on a dark stage.
Left as work: the merge list does not pin the file the user opened; the viewer counts a `none`
kind opened by Enter into its sequence; the bars' sizes are literals where no control-size token
exists; a few older rulings still say "toast" and stand under the InfoBars paragraph's blanket
sentence. Nothing of phase 4b has been seen in a real window.

**The user's first look at the whole: Paste, the Add button, Details…** (2026-10-26). With the
ten directions built, the user opened the real window and found three things on the first pass.
**Paste.** Files copied in Explorer could not be pasted into an open archive: the right-click
menu had no *Paste* and Ctrl+V did nothing. Ruled and built: Paste means "add the files the
clipboard names to the folder shown" — the clipboard's own file list (CF_HDROP), read by the
core through a new `Shell.ClipboardFiles` (never the WebView's clipboard, which holds no files),
then the same path a drop from Explorer takes: the name check, the collisions question, AddFiles
and AddFolder, the operation on the foot and its done line; Ctrl+V in the file list (not in a
field, where it pastes text as before) and *Paste Ctrl+V* first in the blank-area menu, greyed
with "Nothing to paste" when the clipboard holds no files, with an info notice on an empty
Ctrl+V; a list *cut* in Explorer is treated as copied — a paste never deletes anything from the
user's disk, and the item's caption says the originals stay where they are; a path that is gone
by then is left out; a clipboard another program holds answers `io` after a short retry. There
is no *Copy* of archive files to the clipboard: that would be an extraction by another name, and
the drag out stays the one staged way out. **The Add button.** After *New archive…* the Archive
page opened its Add menu by itself — phase 0's small fix 24 "open it instead, with the Add menu
ready" read as a popup. The user did not want it to pop open without a click: the Add button
takes the focus instead, so Enter or Space opens it. **Details….** *Technical details…* in the
archive list's row menu and the bottom panel is too long a name for what Alt+Enter opens; the
user offered *Details* or *Properties*. Ruled *Details…* — the research's own word for the
archive row; *Properties* would promise Explorer's whole sheet while the pane holds the facts —
wherever the archive row's dialog is named, the dialog titled *Details*; the Tampered banner's
*Why?* and the second-register table keep their names.

**The lead of the file list: one slot, the icon at rest, the box when picking; the header over
the names** (2026-10-26). The user's second finding in the real window: with nothing selected,
the space before a file's name reads empty — the hidden checkbox column, then the type icon,
then the name — and Explorer was named as the reference ("compress the lead; the row's box is
more compact than the header's"), with the icon itself in question. A study was run before
anything was built: an Opus agent measured the user's screenshots and Explorer's (at 125 %, the
first ink in an Enfold row stood 52 CSS px from the card's edge and the name at 74, against
about 24 and 38 in Explorer: 4 px transparent end, 40 px box column, 12 px cell padding, 14 px
icon, 8 px gap), built three faithful mock variants from app.css itself — *a* Explorer-tight
(box and icon packed side by side, first ink at 32), *b* one slot (the icon stands in the box's
16 px slot at rest and gives way to the box when the box would show, first ink at 17, the name
at 40 like the Archives list's 38), *c* no icon (the control: 40 px of nothing before every
name) — shot them in both themes, and an independent judge ranked them; the user saw the contact
sheets and a live page. **Ruled *b*, with *b′*.** The icon stays: it carries no fact the Type
column lacks, but it sits at the scan edge, it is the only kind cue once Type folds in a narrow
list, and the only folder-versus-file mark at the name; in front of the Type words it would
repeat them and fold with them, so that was not taken. The markup: the icon leaves `.fname` and
stands in `td.chk` inside a 16 × 16 `.chk-slot` grid after the input, so one slot shows the
glyph or the box and never neither; the `..` row's folder glyph stands in the same slot with no
input and always shows; the name starts right after the slot (`td.sel-mark` padding 0, the name
at 40, the move-note under it at the same edge). *b′* is the reveal rule: a row's box shows on
the row under the pointer, the focused row and a selected row, and when its own input is focused
or ticked — and on no other row because something else is selected, which reverses 2026-10-17's
"every box once anything is selected": in *b* that clause would have taken every icon away for
the whole of a selection, including the folder glyphs of the rows a Move drag is aimed at, and
the user chose to keep the other rows' icons. The header's tick-all box keeps showing on hover,
on focus, when all are ticked and while anything is selected, so the picking affordance stays
where Ctrl+A's receipt is. The header word *Name* stands over the names on both lists (the file
list's at 40; the Archives list's moves from over its glyph to over its names), the user's third
call. Left as it was: the 16 px box (20 physical px at 125 %, against Explorer's 16 — the user's
"more compact" was read as spacing, not size, and no variant tried a smaller box), the 40 px
check column, the pill at the row's left edge and the 4 px rounded ends; the preview pane's name
line, the viewer and the conflict dialog keep their own icons. Not taken: *a* (the icon
permanent but 32 px of blank left and the pill crowding the box at 5 px), *c* (no icon: a narrow
list would show no kind at all).

**Move to… greyed with no reason while nothing is selected** (2026-10-27). The user's third
finding in the real window: the toolbar's *More*, opened on an archive with nothing selected,
showed *Move to…* greyed with "Select what to move" under it, and the line read as clutter — a
reason the screen already gives, since the list shows nothing picked, and three lines of it, the
menu being only as wide as its first line. Ruled: *Move to…* is greyed with no second line while
nothing is selected; while the archive drains it keeps the closing title, which the list does
not show. The 2026-10-26 rule — a greyed item says its reason under its label — stands for
reasons the screen does not already give (*Paste* with nothing to paste, a closing archive, a
forgotten archive). `archivePageCopy.moveNeedsSome` is gone; the toolbar's own greyed buttons
keep their reasons as tooltips, which cost no room. Seen in passing and not ruled here: a reason
wraps at its label's width rather than at the menu's measure, against the rule's own words in
app.css — the wrap, not the words, made three lines of "Select what to move".

**FORMAT §17: the archive superblock stays 4 KiB** (2026-10-27). The last open layout question
in FORMAT §17 asked whether an archive holding one small file needs the full 4 KiB superblock,
of which about 150 bytes carry fields and the rest is zero fill before the checksum. Closed: no
change. The size is the atomic-write and alignment unit, not the content's: the A/B flip (§11,
under §4's rules) rests on a power loss tearing at most one copy, which holds while each copy
owns one physical 4 KiB sector; two 512-byte copies in one sector would be torn together by a
512e disk's read-modify-write, and padding each back to its own sector is the current layout.
The saving would be 8 KiB per archive — nothing against archives of photos and course videos —
and a second superblock size would be a second layout every reader carries for ever, while the
envelope's 4 KiB stayed. The format passed its pre-freeze reviews with this layout. The user
asked whether it had better not be full, read the reasons, and ruled it closed; §17 strikes the
item.

**No anti-virus false-positive submissions at 1.0** (2026-10-27). SCOPE's release list carried
submitting each shipped build to the vendors' false-positive desks (Microsoft, Kaspersky,
whichever flags it) until a signing certificate's reputation makes it unnecessary; the
2026-10-13 audit listed it as a question for the user. Ruled: not for now — 1.0 ships without
submissions; the release notes carry SmartScreen's two clicks and the SHA-256, as ruled
2026-09-13 with the deferral of code signing; the step is revisited if users report blocks.
SCOPE's bullet says so.

**VMK rotation at a slot's removal and a password change: build it** (2026-10-27). SCOPE:44
promises "VMK rotation, pre-selected on removals and password changes" and DESIGN §5 rules the
shape — the factual question at a removal ("Why are you removing this key?": still held and
never out of my control, or lost, stolen or not sure, the second the default and the one that
re-keys), the default to re-key on any password change, and the plain sentence that re-keying
protects the future and not the past — but only the pieces exist: the keystore's Rotate and the
Vault page's *Re-key vault…*, a removal and a password change each its own ceremony, no question
and no default. The 2026-10-13 audit listed it as blocking 1.0 with the choice "code or doc must
change". Ruled: the code changes. A lost YubiKey is the case the product exists for, and FORMAT
§6.2 says why an un-rotated removal is weaker than it looks: an old copy of the keystore revives
the removed slot. The design — one ceremony for the removal or the password change and the
rotation together, the question's words, the defaults, how the Re-key dialog's backup-first rule
applies — is being written against the code and lands with its own entry.

**A greyed item's reason wraps at the menu's measure** (2026-10-27). Seen beside the *Move to…*
finding: the second caption line a greyed item carries (ruled 2026-10-18 and 10-26) did not wrap
at the menu's own width, as app.css's comment claimed, but in the label's column beside the key.
In the toolbar's *More*, drawn at its narrowest, the closing sentence under *Move to…* broke
into seven lines of 57 px; in the context menus, drawn at their content's width, a reason sat
beside the key and widened the menu by 30–56 px, which the ruling forbids. Fixed in CSS alone: a
two-line item is a grid of four columns (tick, icon, label, key) with the reason as its second
row, from the label's left edge under the key to where the key ends, contributing nothing to the
menu's intrinsic width (width 0, then min-width 100 %), so the menu is as wide as its first
lines and its minimum make it whatever the reason says; the label's column is 1fr, whose floor
is the label's text (minmax(0, 1fr) measured collapsing labels to nothing in the narrowest
menus); the 248 px cap on the reason is gone, the measure being the cap; text-wrap: pretty
spares a lone last word. Markup, aria and the keyboard are untouched. Measured in headless Edge
at 125 % in both themes over 14 menus and about 120 two-line items: every reason starts at the
label's first letter and ends inside the key's edge; the closing sentence under *Move to…* is
three lines at 159 px in a menu still 207 px wide; the context menus a reason had widened are
their first lines' width again (263 → 207, 288 → 232, 239 → 188 px); hover and the focus ring
cover both lines, screen-reader names are unchanged. APP.md §13's menu clause says so. Seen and
left: "This archive is closing" on a file row's menu is 156 px of text in a 159 px measure, so
the real window's metrics may give it two lines, which the rule allows.

**VMK rotation at a removal and a password change, and replacing the recovery keys: designed and
built** (ruled 2026-10-27; built 2026-10-28). The entry of 2026-10-27, *VMK rotation at a slot's
removal and a password change: build it*, ruled the rotation built; this is
how, after the designer's six critiques, two outside reviews and the owner's rulings on each
(docs/research/vmk-rotation.md, whose section *As built* says where the build departed from it;
from now on the specs, not that document, are the authority). *One commit*: the keystore gained
`RemoveSlotAndRotate`, `ChangeEntangledPasswordAndRotate`, `SetEntangledAndRotate` and
`ReplaceRecoveryAndRotate` over one internal rotation that `Rotate` now also calls, pruning and
wrapping the slot set the commit writes rather than the live one; FORMAT §8 already allowed it
and now says so. Two commits were declined: a stop between them leaves a removal without its
rotation that nothing on disk records, and the other order wraps the new VMK into the slot being
removed. *The retiring commit* (FORMAT R41): the losing superblock copy kept the whole state
before every commit, and a registry-only save left the other slot region copy as it was, so
after a removal the file itself still opened with the removed credential; every act that writes
the slot region, an enrolment included, is now followed by a full commit that writes the live
region into the copy that is not live, its rest zeroed, and re-seals the registry with only its
date advanced, and every region write zeroes the rest of its copy. The live copy is never
written in place, which is what FORMAT §4 doubles the region to avoid: a file that holds an old
tail there takes a second retiring commit once the first has made the other copy live, and one
still owed after two is corrupt. *No registry left unnamed* (the second review's finding 1,
taken as written): a registry no superblock copy names is not inert, as the design first said —
AES-GCM is a counter mode, and with the Metadata key it was sealed under and one known block,
every registry beginning with the same sixteen bytes, its holder reads the rest — so every
registry write pads its last 4 KiB unit with zeros, and every commit, after its flip, writes
zeros over every 4 KiB unit of the registry area that no superblock copy's registry touches, up
to the file's physical end, which the writer keeps, since a commit that failed before its flip
can leave a registry past the end of the last one: never a unit a reader reads, never a
superblock, so the zero-fill has no commit point, and never once another writer has committed,
which it reads both superblock copies again to know. *Made durable* (ruled on the first review's
finding that a failed retirement was only logged): the mark is the file's own bytes — a
retirement is owed while either region copy holds anything but the live region or zeros, the
losing superblock copy is damaged, of another vault or generation, names a registry outside the
file or anything but the live region, or the registry area holds a nonzero byte outside the two
named registries, a byte that cannot be read counting as owed while the vault still opens — so
it survives a failure, a crash, a reopen and a copy, and the unlock finishes one before the
Session is installed, as *Finish setting up* does before its first unlock method. While a region
copy or the losing superblock copy is owed, a registry-only save carries one retiring pass in
its own flip, and is made as it is where that pass cannot be written. *Where it cannot be
finished* (ruled 2026-10-27 on the second review, R-A): the vault stays readable, and every
mutation that writes a slot, an archive record or a secret, and every backup, waits behind a
barrier until the retirement has landed in full, each first trying to finish it; the content of
an existing archive does not wait, since a content write changes no key and writes only the
archive's receipt, which the design verified operation by operation, and an archive's key, which
no vault re-key changes, reaches content written before and after alike. As built the barrier
holds the keystore acts, the export, creating, re-keying, forgetting, restoring and deleting an
archive, the merge and its inspection, *Finish setting up* and, deferred rather than refused,
the purge at unlock; a receipt, a verify's hash, an archive's name, description, hidden flag and
path and the vault's lock times are not held. Its state is read from the file's bytes and kept
with the lock screen's facts, so it holds across a lock and a Broken state; unknown outcomes
stay Broken; a retirement that reports an error but leaves nothing owed has landed; a Tampered
vault that owes is retired as far as R25 allows — a registry-only commit in place of each
retiring one, zeros over the slot region copy no superblock copy names, the zero-fill
— and refuses the archive changes the barrier holds only while a live copy's own tail
remains, until a good copy is imported, the core admitting them on a Tampered vault that
owes nothing and the page greying them either way, while the keystore acts and the export
are refused on any Tampered vault, as they always were; a commit that fails before its
flip is retired at once inside its own act; an import over a vault that still owes keeps
a dated copy that still opens with what the owed change withdrew, which its confirmation
says. Revision 3's stricter reading, the vault kept locked, was ruled out, and so was
its gate on archive content. A superblock mark (`rotation_pending` reused) was declined:
unauthenticated, blind to files written before, and the bytes are the hazard itself. The first
review's lighter mirror-and-wipe was declined too: a second write path beside `commit`, and one
that cannot clear a tail in the live copy without writing it in place; its merits — no registry
sealed, no date moved, a shape the reader already accepts — were real. An earlier draft's
reason, that two bodies give the reader a fallback, was wrong and was struck: a reader chooses a
superblock copy by its checksum alone, and FORMAT has no fallback on a damaged body, which would
be a rollback lever.

*One ceremony*: `Keys.RemoveSlot(id, rekey, backupPath)`, `Keys.ChangeEntangledPassword(rekey,
backupPath)`, `Keys.SetEntangled(on, rekey, backupPath)` and `Keys.RotateNow(backupPath)` take
the choice as arguments, `Keys.BeginEnroll(kind, label, withRecoveryKey)` the switch below,
their call IDs unchanged, and `Keys.ReplaceRecoveryKeys(backupPath)` is new; the user proves an
unlock method once, is not asked for the YubiKey a re-keying removal takes away, and a removal
the invariant would refuse is refused before any ceremony, as is a backup that would hold no
recovery key; a lock that lands after the commit ends the act done, not failed; a record that
does not open is `vault.invalid`, not `archive.invalid`. *The questions*: DESIGN §5's words,
naming the method ("Why are you removing this YubiKey?"), the re-keying answer first and
pre-selected, each answer saying what it does; a password, removed or changed, is asked whether
someone else may know it; turning the password on, whether the vault file could have been copied
before; turning it off asks nothing. *The limit*, said plainly under every question: "Re-keying
protects the future, not the past: whatever someone could open until now, they may already have
copied.", with what the recovery keys' escrow leaves open and the act that closes it; no dialog
promises any longer that an earlier copy "reaches no archive created from now on" while its
recovery keys still open the vault. The bodies of the password change and the re-key say that
one unlock method proves it is you and the other YubiKeys need not be present; they said no
YubiKey was needed. The change's disclosure says there is no field for the old password, while a
YubiKey's proof still asks the current one; it said the old password was not asked for. *The
backup is taken after the change* (ruled 2026-10-27, reversing 2026-09-07 and 2026-10-17, which
took it before and ruled "no backup means no rotation"), inside the act's ceremony, at the
vault's new key, by one rule in five dialogs, ticked on every answer that re-keys, since the
act's own re-key leaves every earlier backup at the vault's old key; and only once the
retirement has landed, being otherwise skipped and said so, its stamp unchanged: a backup taken
before is at the vault's key being retired, and adopting it would bring the vault's retired key
back. The stamp now records the generation and the recovery keys a backup holds, so the backups
card says when the last backup predates a re-key or holds only replaced recovery keys; the
import's confirmation says when a copy predates a re-key, from the file's own generation against
the vault's. *Replace recovery keys…* (ruled 2026-10-27; it was left undone on 2026-09-07, and
the first review's option of folding it into the removal was declined): an act of its own in the
head of *Unlock methods*, one ceremony and one commit — the proof, then as many new recovery
keys as the vault has, each with the old one's label and an ID that no unlock method of the
vault and no other new recovery key shows, held in a locked page and shown in the recovery key's
dialog until kept, then its one confirmation, which pairs each new ID with the one it replaces,
then the commit that adds them, removes every old recovery key and re-keys, so no new recovery
key is ever escrowed where an exposed VMK reads it. No recovery key's showing asks a second time
(R-B: 2026-09-09 holds everywhere, the replacement included; the design's first reading of the
quoted 2026-09-07 words, a second confirmation for a recovery key written down, was retired, and
SCOPE and DESIGN were brought to 2026-09-09's words). A cancel or a failure before the commit
changes nothing, and the page names the recovery keys shown and never added; an outcome not
known, a conflict included, which may come after the replacement committed, says to keep every
sheet until the Vault page's IDs, after a reopen, decide it, never to destroy them. Its end says
to destroy the replaced recovery keys' sheets once the new backup opens, and of the earlier
backups only what is true: they still open with the replaced recovery keys, and this vault can
still import archives from them (FORMAT §18.2). *The chain*: the removal's "lost"
path, the password change's "someone else may know it" path and a re-keying turn-on point onward
in their info line and, as a button, in their end, saying when it is needed — *Add an unlock
method…* first where a YubiKey's removal left the vault with recovery keys alone, then the
password where it is on, then *Replace recovery keys…*, whose own end offers the password where
it is on and was not changed before it. The end decides from what the act committed, carried in
its final state, not from a slot list read before. A chain is the acts begun from one another's
ends: within one, no end points back to recovery keys or a password the chain itself
changed; an act begun from the page starts a new chain, so a later exposure gets the
whole advice again (the second review's finding 6: the first design suppressed it by
every recovery key made since the page loaded). Each act is its own commit, not one
repair: until the chain's last lands, the recovery keys an earlier copy held still
open the vault. *The recovery-key proof* (ruled 2026-10-27, narrowing 2026-10-17's
"the dialogs offer no recovery key"): a re-keying removal of the vault's only YubiKey
proves with a recovery key, and *Add an unlock method…* adding a YubiKey or a recovery
key offers *Use recovery key instead* under its wait and *Use recovery key* at its *No
match*, the one exception APP §6's *No match* rule now names; a password's removal still proves
with the password, and nothing else does. Cryptographically it adds nothing the VMK it yields
does not give; through the app it lets a recovery key enrol a YubiKey, and a showing is
authorised by a protector, which may itself have been enrolled with a recovery key, so the
replacement and the recovery key's removal ask the user to remove any unlock method they did not
add. The case the feature exists for — one YubiKey, lost, one recovery key — is its acceptance
scenario: unlock with the recovery key, add the new YubiKey with it, remove the lost one with a
re-key, change the password if it is on, replace the recovery key; with no new YubiKey yet, a
second recovery key added the same way lets the lost one be removed at once. *Finish setting up*
is refused before its ceremony while the vault's password is on (`vault.setup_password_on`),
since a removal can now leave such a vault with recovery keys alone and `AddFirstWayIn` cannot
take its header; the lock screen greys it, says why in its line and gives the accent to *Unlock
with recovery key*. *Ends*: "Unlock method removed and vault re-keyed", "Password changed and
vault re-keyed", "Password turned on and vault re-keyed", "Password changed", "Recovery keys
replaced and vault re-keyed"; the change of the password has its own ceremony kind, `password`,
and the replacement `replace`. The remove dialog's body no longer says a removed YubiKey or
password still opens backups: a backup holds the recovery keys only.

*As built* (2026-10-28), in six parts, each built against the design and reviewed, and repaired
where its review asked, with an integration review and repair of the first three before the
rest: the keystore's retirement, its combined commits and the replacement, the app and its
barrier, the bindings and the UI mock, the page's logic and copy, its components. The specs say
what was built where it departs from the design; these departures matter to a reader. The owed
condition's losing-copy clause also counts another vault's copy and a registry extent outside
the file, and a byte that cannot be read counts as owed while the vault still opens (the design
was silent; R-A asks for a readable vault). A registry save carries the retiring pass only while
a region copy or the losing superblock copy is owed, earlier registry bytes alone being left to
every commit's own zero-fill. A retirement that reports an error with nothing left owed is
treated as landed, never as a failure; a trim or a zero-fill whose fsync failed is still owed,
however the bytes read back through the cache, and a retry makes that fsync even when it finds
nothing left to zero (the outside review of the diff, findings 1 and 2). A new archive's key,
and an archive re-key's, is wrapped inside the registry write that publishes it, under the
Session that write commits with; a re-key drops the records a merge has staged, and a merge
refuses records wrapped at another generation; the barrier before a registry write refuses while
a ceremony or a pending touch holds the vault's handle, whatever the cached fact says, and an
archive re-key meets it before anything reads the vault; the replacement's warning names the
idle time the session runs on, not the minutes as stored (the same review, findings 3, 4, 5 and
9, and the review of those repairs). The date and the size the Vault page shows follow every
retirement the core makes, not only the barrier's; a reopen refused as busy keeps a failed
retirement's warning for the next open of the same vault. Every act of the Vault page, the
reveal included, is refused with `op.in_progress` while a delete is between removing an
archive's file and forgetting its record. A lock that lands between a recovery key's enrolment
and its showing ends the act done, the recovery key shown again from the Vault page. A Tampered
vault's export stays refused, as it always was (the design's §2.4 said it was admitted). A
recovery key's enrolment ends in the recovery key's dialog, not at Done (save when a lock landed
before the recovery key could be shown), so its next step is said in the Vault page's notice
slot once that dialog closes; an enrolment's commit leads "Adding the unlock method…". A count
of one is singular in every line that counts the recovery keys — the info lines, the ends, the
replacement's dialog and its keep mode, the recovery note — where the design gave several only
in the plural; the command alone keeps "Replace recovery keys…", since
a command names the act, and the *How this works* texts keep "the recovery keys it held", an
earlier copy's, uncounted. The lock screen's line under a greyed *Finish setting up…* is its
reason, not the setup line. The bindings are generated as build/Taskfile.yml's generate task
runs them, with the build flags, which change nothing in the output (the design named the line
before it and no flags). *Two defects found on the way and fixed*: the Re-key dialog's *Back up,
then re-key* never re-keyed — the page began the rotation while the export's ceremony still ran,
the core refused it with `ceremony.in_progress`, and the mock hid it; the backup written inside
the act's own ceremony, after the re-key, removed the fault, and the act's tests land both. And
two app tests, TestExtractOfAName255UnitsLong and TestDragOutRunsAsAnOperation, compared
`t.TempDir()` paths as strings, which with `GOTMPDIR` exported in its POSIX form from Git Bash
hold both kinds of slash, so they had failed since they were added while the files landed where
they should; fe9b2ec cleans the paths before comparing. *Not done here*: a *Change…* for the
standalone password; a recovery-key proof for a vault whose standalone password is forgotten; a
lock-screen path that gives a vault left with recovery keys alone, its password on, a YubiKey
through `AddSlot`; erasing a shown recovery key's digits from memory rather than dropping the
last reference to them; re-keying every archive in one act. *Seen in the build and left*: the
lock screen's setup line says "its recovery key" also where a removal left two and the password
is off, since the status carries no count while Locked; a replacement whose outcome is unknown
offers *Start again*, unseen behind Broken; the *How this works* texts say "the recovery keys it
held" on a vault that has none, and the bodies of the re-key and the password change say "the
other YubiKeys need not be present" on a vault with one; the on-screen invariant still says a
recovery key is always kept, which two YubiKeys with the password off need not. *After the
specs* (2026-10-28), two layout fixes from the last screenshots of the build (headless Edge,
1086 × 694), no word changed: a refusal of the Vault page's own press now brings its notice slot
into view, since the barrier's refusal of *Export backup…* had opened its bar above a short
window and the press seemed to do nothing; and the import dialog *Replace this vault with a
copy* is 520 px wide and says its confirmation before the cards and "Prove it with", a press the
cards refuse bringing them into view, since its content ran to 861–901 px in a 654 px box and
the tick its greyed *Replace vault* waits for stood below the fold. The import dialog's order is
the build's, not a ruling: the owner may reverse it.

**The bottom panel opens to its content; the first slot's foot is the ceiling** (2026-11-01).
The user's first finding in the real window after the VMK batch, on the Archives page under the
pane threshold: with one archive, the Details panel filled the whole card below the row.
2026-09-12 had it open from the first slot's foot to the card's foot for every row, so that
every row reached the first slot. Ruled: the open height is the panel's own content's — the 64
px header, the body's own height (its facts, file, name and description and their insets) and
the card's border, measured with the rest in one read; the old height is the cap, binding on a
short window or a tall body, and only then does the body scroll under the header. The ride keeps
its meaning against the real edge: a row the edge never reaches is not moved, a row under the
card ends just above the edge, at the cap the first slot as before, and the spacer gives exactly
the room the push needs. A body that grows or shrinks while the panel is up (the pencil's
fields, the Fingerprint row arriving) refits the panel: a row in view rides the edge, any other
eases clear of it as a pick does. lib/archbar.ts stays pure (ListMetrics gains body; openHeight,
capHeight, slotScroll, pushScroll, canRide; 71 tests, 37 before). Measured in the mock at the
user's window: one archive, a 228 px panel in place of 448, no push; thirty archives with a low
row, the row's foot on the edge and the spacer exactly the push. Left, both older than this: the
opening of a row far above the first slot still moves the list in one frame, and a capped body's
last 2 px sit under the inner's layout.

**The file list's row box is 14 px** (2026-11-01). The second finding: the 16 px box in the type
icon's slot read a little large beside the 14 px icon (the 2026-10-26 study had left the size
alone, reading "more compact" as spacing). Ruled: the row's box is 14 × 14 with --r-sm, its tick
scaled by 14/16 about the middle, in the 16 px slot the icon shares, so box and glyph now stand
on one rect (0 px apart on every edge at the user's window); the header's tick-all box stays 16,
as Explorer's header box outsizes its rows'. The hit area shrinks with it: a press on the slot's
rim selects the row, as Explorer's does.

**The ground's glow is back until Mica** (2026-11-01). The third finding: the user remembered
the light green gradient of the lookbook and the demo and found a flat ground. Direction 5
(2026-10-17) had ruled the painted radial "Mica" gone, "a solid ground until phase 5 gives the
window the real thing" — a ruling the user never saw in the real window. Reversed by the user's
call: the lookbook's tokens and recipe are restored as commit 497e78f had them (--ground-tint
#e3eeeb light, #20302d dark; radial-gradient(140% 100% at 8% -10%, var(--ground-tint) 0%,
transparent 58%) over var(--ground) on the body), showing where they showed then, until Mica
lands in the window batch now in study. The dark tint is the one the research called a light
leak in the rail's top-left (polish-directions 971), restored as it was for the user to judge in
the real window; in light the glow is faint at the lookbook's values, about 11 levels at the
rail's head.

## 2026-11-01 — Phase 5: the study ruled; group A, part 1 — the shooting driver, the contrast-theme block, the mark's one geometry

**Phase 5's study, ruled by the judge's picks** (2026-11-01). The phase-5 study — direction 5's
window, fork D's identity and the icon system, three designers' records, mocks shot against
the real stylesheet and the real sprite, and an independent judge's critique over them — put
nine questions to the user, who ruled "the judge's picks on all nine": the chrome glyphs as
option A, the sprite redrawn on its 20 grid at 16 px with the 14 px size retired and the row's
box back to 16 beside the 16 px glyph; the caption reads "Enfold"; the shell's file-type icons
left as they are; Mica for the window where the build supports backdrop types and Solid where it
does not, with the caption's theme set on the settings event; the scrollbars styled by CSS only
if the real window's bar proves to be the classic one; the app icon drawn in Go from the mark's
own geometry, in the sheet's facets, with no binary in the repository; and fork D's identity
drawings at 96 and 128 px with the three brand rows gone. The build goes in two groups: A, what
the mock can prove — the shooting driver, the contrast-theme block and the mark's geometry
first, then fork D, the glyphs and the app icon — and B, what only the real window can (the
caption's theme, Mica, the scrollbars, the app icon in the shell, Windows 11's four contrast
themes), behind a switch and after the user's own baseline screenshot at 125 %. The user added
one ask for fork D: the lock stage's panel as a floating frosted card — a little translucent, "a
little is enough", so the ground's colour just touches it; an edge shadow for depth; a hairline
border.

**The mock's shooting driver, and its two lessons** (2026-11-01). `tools/uimock/cdp.mjs` is
the headless Edge driver every tour now uses, `shoot.mjs` a tour on it and `README.md` the
manual; the judge's two findings about every earlier tour are its reason. One: shoot at the
native scale — `--force-device-scale-factor=1.25` on Edge's command line and `deviceScaleFactor:
0` in the metrics override — since the emulated route lays SVG boxes between device pixels, and
a bitmap or a stroke in a box at a fractional device position blurs or smears over three; the
driver's `snapCheck` tells the two routes apart by probe boxes at quarter-pixel offsets, and
says so when the factor is whole and the check proves nothing. Two: never pass
`--hide-scrollbars=false` — the switch's presence hides every bar, whatever its value, and every
earlier tour had measured the bar at 0 px; the driver refuses the switch in any form, one dash,
two or a slash. `strokeProfile` scores a stroke's columns against the ink it is painted with
(`CanvasText` in a contrast theme), since a score against the stroke's own darkest column passes
a stroke split evenly over two half columns as two full ones, the very case the proof must
exclude; and the tour fails a look unless the mark's left side is two full device columns, 1.875
px of ink within a quarter, centred where the geometry puts it. What the shots prove is headless
Edge's own drawing — Edge 156's 15 px Fluent bar with an 11 px thumb included; whether WebView2
lays out and draws the same is the real window's screenshot to confirm (group B's first step),
and the repository's text says so rather than "as the window draws it". Seen and left for B: the
file list's bar runs the full height of its wrap, beside the sticky column header, where
Explorer's starts below it.

**The contrast-theme block, built; 2026-10-17's claim corrected** (2026-11-01). Direction 5's
entry of 2026-10-17 listed "a forced-colours block for contrast themes" among what was built;
none existed, as the study's judge found and the driver's forced-colour shots of HEAD showed:
transparent row borders drawn as bars with end triangles, greyed buttons in the legacy palette's
green, the marks and accents still teal because the engine does not force SVG paint. Built as
APP §6 *Controls* now says, one `@media (forced-colors: active)` block at the stylesheet's end,
in system colours alone: Highlight under HighlightText for the selected row, the command or menu
item under the pointer, the accent and filled danger buttons, a ticked box and the chosen
segment; the current rail item's 3 px pill and its edge in Highlight (direction 5 asked for a 3
px border, which would move the item's words); the row focus ring as a 2 px box drawn by each
cell — Highlight, and CanvasText on a selected row, where a Highlight ring vanishes into the
fill; the window designer drew it Highlight on every row, and drew it as an outline on the row,
which the cells paint over, while a pseudo-element on the row lays out as a table column; what
is greyed in GrayText, and a greyed menu item under the keyboard with a Highlight ring and no
fill, since the first build's fill left GrayText on Highlight at 1.03:1, the review's one major;
the borders that only space things painted the Canvas; the icons in their text's colour; the
mark and the key art drawn in system colours explicitly, the key art's port in GrayText and its
LED in Highlight; and nothing opting out of the forcing but what puts Highlight behind text and
the rail's progress ring, whose measure is a gradient — the touch's green gives way to Highlight
rings round a CanvasText glyph, so the palette the user chose to read by wins. Measured in both
emulated palettes under both Theme settings, light and dark unchanged to the pixel. Left: a
list row's hover is unmarked in a contrast theme, since a 1 px Highlight box would look like the
2 px keyboard ring the list can put on an unselected row (the owner may want a mark of a
different kind); the invalid red of a field and the recovery cells is forced to CanvasText, the
error line still saying it; the legacy HC Black palette's GrayText is a loud green on the key
art's port; Windows 11's own four palettes cannot be emulated and wait for the real window (B.6);
fork D's identity drawings join the block with A.4, and any scrollbar CSS must sit outside it.

**The mark's one geometry: brand.Sheet** (2026-11-01). The study's first finding was that the
window's mark (the sprite's i-mark), the lock stage's drawing and the app icon were three
figures drawn by hand — the icon a different object altogether, a box on a tile. Ruled: one
geometry, in Go, that every rendering comes from, so that no two can drift. `internal/brand`'s
`Sheet(size)` is the folded sheet — a regular pointy-top hexagon with the fold vertex F at its
exact centre (fork D's demo had F a unit above, which bent its diagonal by about 3 degrees), the
fold from the top vertex down to F, the straight diagonal from the upper-left vertex through F
to the lower-right one, the flap between the top vertex, the upper-right vertex and F; from 48
px the thin crease from the upper-right vertex to F and D2's three lines of writing. It keeps
D2's fit at every size: the vertical lines — both sides and the top fold — centred on multiples
of 0.8 CSS px, one device pixel at the user's 125 %, so a 1.6 px stroke covers exactly two
device pixels; the stroke 1.5 below 48 px, the sprite's own weight, and 1.6 from it;
`Cropped()` the 96 × 72 box the lock stage wants; each part given as vertices and as path data.
The sprite's i-mark is redrawn from `Sheet(20)` as three paths — the wash, the flap, the lines
over both — and `--mark-flap` joins the three theme blocks: the surface in light; in dark the
accent's line colour, a step above the wash, since the dark surface is no lighter than the wash
(1.04:1) and the flap would read as a hole; transparent on the touch's green, where the mark is
an outline in the brand's ink; Canvas under forced colours. `sheet_test.go` holds the geometry
tests and the drift guard, which reads Icons.svelte and compares the whole i-mark symbol with
the one Sheet(20) draws, whitespace aside — the review found a transform, a stroke-width or an
extra element slipping past a compare of path data alone, and twelve such changes now fail it.
Measured in the driver: the lock header's mark and the rail's, in light, dark and both forced
palettes, put each of their three verticals on two full device columns with no partial one,
1.88 px of ink against the 1.875 the geometry gives; HEAD's drawing smeared its top fold over
three. `brand.Mark`, the icon as it stands, is unchanged and its comment says it is to go. Left:
the 96 and 128 px drawings (A.4) and the app icon (A.6) come from Sheet and join the guard; the
dark flap on the accent line reads 4.55:1 against the line and is for the user's eye in the real
window.

## 2026-11-02 — Phase 5, group A, part 2: fork D and the frosted panel, the glyphs at 16, the app icon in Go

**Fork D built: the identity drawings, the stage, the floating frosted panel** (2026-11-02).
`Art.svelte` draws the folded sheet from `brand.Sheet` as static markup — `Sheet(96).Cropped(72)`
in a 96 × 72 box on the lock stage, `Sheet(128)` at the first run, and the 72 px open box of
the no-archives state — and `art_test.go` reads it and fails when the data drifts from the
geometry (six kinds of edit fail it; a whitespace reflow passes). The stage as the judge's
section 8 and section 5 settle it: the mark first in the column, 64 px down and 8 px clear —
the judge's "about 164" for the panel's top put the hexagon's bottom corner against the step
line's words, so the panel's top is 172 (228 at the first run) — then the InfoBars, the notices
and the step line, so a notice moves the panel and never the mark; the 64 px wash band on the
panel with the lead on it; the rest panel's padlock gone, since the mark above, the header's
padlock and the caption say it; on the touch's green the mark fades with the wash's 220 ms and
keeps its room; the splash and the boot failure draw the mark where the stage does, measured
identical in CSS and device px at both window sizes, so boot to lock does not jump; the three
brand rows gone (the vault head rises; the compact rail has no brand); the open box above "No
archives in this vault yet"; an empty folder kept plain. The user's addition, the panel as a
floating frosted card: the surface at 92 % over a 24 px backdrop blur, a hairline stroke, a
two-layer shadow, the band on top; opaque with no blur and no shadow under
prefers-reduced-transparency, and in a contrast theme Canvas in a CanvasText stroke with no band.
Found and recorded: where the panel stands the ground's glow from the window's corner has all
but faded, so the frost lets the ground's colour through and not its glow — at the real tokens
92 % and 86 % differ by one level (light 254 against 253, opaque 255; dark 42,42,48 against
42,42,47, opaque 44,44,49) and the mechanism shows only with a loud tint; the sentence now says
the ground's colour touches the card; 92 % stays, and over real Mica the material may show more
(group B). The boot failure's panel took the same card, since a Retry that succeeds would
otherwise change the material under the user. At the 866 × 554 minimum the column is centred on
the window, not on the scroller (`margin-left: calc(100vw - 2 * var(--s6) - 100%)`, which equals
the scrollbar's width when one shows), so the states that scroll there — the last try by 47 px,
a pending touch at rest by 16, a refused recovery key by 13, the Tampered notice at rest by 1 —
move neither the mark nor the panel; the record says which states scroll. Left for the user: a
ceremony begun from the first run swaps the 128 px mark for the 96 and the panel rises 56 px as
it begins (the options: the 96 px mark at the first run too; `Sheet(128).Cropped(96)` for a 24
px rise; the 128 kept through such a ceremony, whose touch view then scrolls about 40 px at the
minimum; a transition) — APP records the jump meanwhile; in a contrast theme the mark also
fades on the touch, where there is no green; the dark shadow reads weaker on screen than the
light one (1.08:1 against 1.24:1) though its tokens are stronger — the real window decides; the
sprite's 20 px i-mark has no use left on the page and stays, held by sheet_test.go, for the
glyph step's or the tray's use.

**The chrome glyphs as option A, built; the row box back to 16** (2026-11-02). The sprite is
43 symbols drawn by hand on the 20-unit grid for 16 px, one unit a device pixel at 125 %, every
vertical and horizontal stroke centred on a half unit so a 1.5 px stroke draws one solid pixel
with a quarter either side (a stroke centred on a grid line, as the brief had it, would draw two
75 % columns and no solid pixel); one 1.5 weight and one corner radius; Windows' metaphor where
Windows has one — the gear for Settings (straight teeth, since the icon designer's put the
cardinal flats off the grid), Explorer's Rename, Move to and View, the folders, and Edit's
pencil (E70F) as a new `i-edit` for the Archives pane's icon-only *Edit name and description*,
the review's one major: `i-rename` had been that button's pencil and became Windows' field and
I-beam, against 2026-10-26's "the edit behind a pencil" and five APP sentences, so the symbol
was split as `i-box` was; *Compact* has its own glyph, two arrows pressing onto a line, so the
box means an archive alone (its arrow tips on half units for a 0.64 solid share; the review's
longer arrows measured 0.49); `i-shield` and `i-save`, which nothing drew, are gone; the 14 px
size is retired, out of 145 class lists in 25 components, with every margin the 2 px moved
re-centred; `i-mark` is untouched. The file list's row box is 16 × 16 on the 16 px type glyph's
rect again, reversing 2026-11-01's 14 as the user ruled with the judge's picks; the header's box
stays 16. Measured at the native scale: a solid share of 0.60 on the judge's fourteen glyphs
(option A's mock 0.56, HEAD 0.41) and 0.597 over the set; ClearType fringes greyscale (|R−B|
4.7); sixteen strokes in place read 0.25/1/0.25 and 1.50 device px in four looks at both window
sizes; no 14 px glyph, no wrapped label, no button past its kind. Left for the user: the glyphs
that keep their ruled 20 px — the rail's open archives under the 16 px Archives glyph, a first
way in's methods, the touch's glyph where a touch stopped waiting — are 25 device px, off the
grid and visibly softer (the rail shows the two sizes one under the other); NavigationView's
child size is 16, and the edits for a ruling of 16 are in the notes; the new shapes want the
real window, with Segoe Fluent beside them as the judge's B.7 asks; an HEIC row wears the plain
file glyph because the icon's kind is the preview's kind and Chromium cannot show HEIC — a kind
of the icon's own is a follow-up; the tiers' dots are r 1 and More's and the password's r 1.25,
disclosed and harmless.

**The application icon drawn in Go from Sheet; the binaries leave the tree** (2026-11-02).
`brand.Icon(n)` paints the folded sheet in solid facets with no tile, Windows 11's unplated
idiom: the lit face a lighter tint of the accent, the front shading down to the accent, the face
beside the flap a darker tint, the flap the sheet's white back shading to a pale tint toward F
with its outer edge in the accent, clipped to the flap (the study's butt-capped stroke put an
accent sliver across the top fold), and a fold drawn only as the edge where two facets meet.
Ten sizes — 16, 20, 24, 30, 32, 40, 48, 64, 128 and 256 — each drawn for its own pixels, the
sides and the top fold on whole pixels, and below 48 px the figure raised half a pixel where
that puts its points nearer the middle of their rows, so the 16 px apex is a solid pixel and not
a smear; the rasteriser gains a polygon fill and a one-pass shade so no seam of the ground shows
between facets. `brand.ICO` writes the ICONDIR with PNG entries, which Windows reads at every
size since Vista; `tools/appicon` writes `build/windows/icon.ico` and `build/appicon.png`, and
`generate:icons` runs only it (`wails3 generate icons`, which scaled one 1024 px PNG down to
each entry, is no longer used); both files are gitignored and left the index at this landing,
so brand's "no binary assets in the repository" is true of the tree; the window's fallback icon
is `Icon(256)`; the tray draws at `SM_CXSMICON` unscaled, today's rings pixel for pixel as at
HEAD; `brand.Mark`, the Y-cube on a tile, is gone. Tests hold the icon to Sheet, the sides to
whole pixels, the 16 px solid share (0.85 against 0.17 for the old icon), two facets above 3:1
on both taskbars, and the .ico's parse; the generator is deterministic. The installer never
told the shell of the `.efd` association, so Explorer could keep the old icon after an install:
`SHChangeNotify(SHCNE_ASSOCCHANGED)` now follows both the association and its removal in
project.nsi, untested until the next package build (makensis is not run here; the .ico was
PNG-only before as well). Left: sizes 36, 60, 72, 80 and 96 are not drawn, and Windows scales
the next larger entry there; the tray is drawn once at the system DPI and not redrawn on a DPI
change; the figure sits half a pixel high at 16, 20, 30 and 32 px, and the 48 and 64 px apex
rows have no solid pixel; the caption's icon — Wails sets only the large icon, 40 px at 125 %,
and no small one — is for the real window (B.5), as are the taskbars, Alt+Tab, Start, the
installer and `.efd` in Explorer.

**The frost at 86 %; every glyph at 16** (2026-11-02). Two of the three calls left open above,
by the user from the shots: the lock panel's frost is 86 %, not 92 — the two differ by a level
at the real tokens, and 86 is the one the user chose from the pair; and the glyphs that had
kept their ruled 20 px — the rail's open archives (direction 3, 2026-10-18), a first way in's
methods and the touch's glyph where a touch stopped waiting — come down to 16 with the rest of
the sprite, since at the user's 125 % a 20 px glyph is 25 device pixels, off the grid and
visibly softer than the 16 px glyphs beside it; the `.i-20` size is gone from the stylesheet.
The third call, the first run's mark when a ceremony begins there, stays open.

**The first run keeps its 128 px mark through a ceremony begun there** (2026-11-02). The third
call, ruled by the user as option 3 ("按 3，效果不行再说"): the first run is one scene from its
first card to the unlocked app, so a create, a restore or a backup's test begun from it runs
under the first run's 128 px mark in every step, and neither the mark nor the panel's top moves
as it begins or as it ends back at the first run, cancelled or failed. Built as a pure rule,
`markAfter` in lib/lockscreen.ts, of the view that began the stage's current sequence rather
than the view shown: the rest view sets the 96; the first-run panel sets the 128 on its fresh
card and the 96 on an absent or a damaged vault's card, which report a problem and take no
drawing; every ceremony view keeps the mark its sequence began under, and an unlock's or a
setup's view takes the 96 whatever came before, since only a vault that exists runs either (so a
restore's landing and an unlock begun at once, which can reach the page in one task with the
rest view never drawn, still run under the 96 — the review's flush-timing finding); Lock.svelte
turns the mark in a pre-effect, so no frame shows the mark and the view out of step. Measured
with the driver at 1086 × 694 and 866 × 554 in both themes: one box for the mark through every
step of a create driven from the page, its cancel, a restore (one swap, to the 96 with the
panel at 172, in the frame the rest view arrives — the move the ruling names) and a test, and
through every staged step with a notice over it. The cost, measured and written into APP's list
of the states that scroll at the smallest window: under the 128 px mark a ceremony's touch,
derivation and Done scroll the stage by 40 px, a chosen password asked on the panel by 48, the
last try by 27, a backup's test's recovery key by 4 (32 refused), the first run's own panel
with a failure said on it by 17 (as at HEAD), and one notice over most of those steps; in a
1086 × 694 window two notices over the touch, the green after it, the last try, a chosen
password or a refused recovery key scroll it by 22 to 43 px, where nothing scrolled under the
96. The column stays centred on the window while any of it scrolls, so the mark keeps its x and
its strokes stay on whole pixels with the bar shown. Left: a page that joins such a ceremony
without seeing it begin (a reload mid-ceremony, which WebView2 does not do) draws the 96 and
drops to the 128 if the ceremony ends back at the first run; on a first launch the splash draws
the stage's 96 px mark, since nothing yet says whether a vault exists, so the mark swaps to the
128 when the first card arrives — outside the ruling's scene, for the user's eye; the mock's
`cancel_unlock` ends only an unlock's staged ceremony, not a backup's test, against its own
docstring (the mock, not the app).

## 2026-11-02 — Phase 5, group B: the caption follows the theme, Mica behind a switch

**Group B opened by the user** (2026-11-02). After the real-window look at group A ("基本都
OK"), the user said to go on with group B. Built in the mock and the compiler, since the agents
never run the window: B.2 the caption's theme and B.3 Mica behind a switch, below. B.4, the
scrollbars, waits for the user's screenshot of a scrolled list at 125 % (the CSS route only if
the bar is the classic one); B.5, the app icon in the shell, and B.6, Windows 11's four contrast
themes, are the user's checks on this build and the installer packaged from it.

**The caption follows the theme at once** (2026-11-02). The judge's section 5, part 1. Wails
sets a window's theme only when it makes the window, so a theme saved in Settings left the
caption stale until the next launch. Built: the core emits `settings.changed {Theme}` after
every written save (the theme alone — nothing of the registry rides on it, and a refused save
emits nothing); the shell catches it, and `SystemThemeChanged` while the setting is *Follow
Windows*, and sets the window's dark mode through Wails' exported `w32.SetTheme`
(`DWMWA_USE_IMMERSIVE_DARK_MODE`, 20), then has DWM re-read the frame with `SetWindowPos` and
`SWP_FRAMECHANGED` (the Wails call invalidates the client area alone), with `SWP_NOACTIVATE` so a
flip made in Windows' own Settings does not bring Enfold forward, and moves the window's
background colour with it. The window is always made in the resolved Light or Dark and never
Wails' `SystemDefault`, whose per-window listener would put the caption back on Windows' theme
over an explicit choice; the setting is resolved afresh on each change, so Light and Dark stand
through a flip of Windows' mode. Two findings of the review, both from the Wails source: Windows'
mode is read from the registry itself (`w32.IsCurrentlyDarkMode`), since `Env.IsDarkMode`
answers false until the application runs and the first window is made before it does — with
the first draft, every cold start on a dark Windows with *Follow Windows* made a light window,
which the user's light-mode machine would not have shown; and the shell touches a window only
once its page has loaded (`WebViewNavigationCompleted`, its listener attached through
`Window.OnCreate` so no first load is missed), because Wails pumps the main thread's messages
while WebView2 is made, and a background colour set from there reaches a controller that does
not exist, which freezes the main thread or ends the process. A save that leaves the resolved
theme as it was repaints nothing. Under a contrast theme the caption is Windows' own and is left
alone, as Wails leaves it; when a contrast theme ends without a mode change no event fires, so
the caption may stay stale until the next save or flip (B.6). The Settings page's line "The
window's own theme follows at the next open" became "The title bar follows it at once". For the
user's eye (the exact steps are in the batch notes and were sent in chat): Light, Dark and
Follow Windows with the window open; Windows' own mode flipped behind Windows Settings; the
inactive caption; a cold start on a dark Windows; a resize right after a flip; the tray reopen.

**Mica behind a switch, Solid the default** (2026-11-02). The judge's section 4 and the window
designer's 1.5, mica-50. The shell reads `ENFOLD_BACKDROP` once as it starts: `mica` asks for
the material, and the window is made with `BackgroundTypeTranslucent` and `BackdropType: Mica`
only when `w32.SupportsBackdropTypes()`, build 22621 or later — below it Wails lays a Windows 10
blur under a translucent window rather than a solid, so the shell chooses Solid itself; unset,
`solid` or anything else keeps today's Solid window with the painted glow, the default until the
user has judged the material in the real window. The page is told what the shell applied, never
what was asked: the window opens at `/?backdrop=mica` and main.ts sets `data-backdrop="mica"`
on the root before the mount, in the same task, so the first frame is the material's. The CSS
is the designer's block, additive under the attribute: the body, the rail and the foot
transparent, the layer at white 50 % in light and #3A3A3A 30 % in dark, cards, menus and
dialogs opaque as they are, the lock stage's frosted panel and its wash over the material as
they are (the panel's blur reaches only the page; 14 % of the material shows through it as it
is, which is itself a blur). The block sits inside `@media not (forced-colors: active)`: its
body rule outweighs the contrast block's `body { background: Canvas }` by specificity although
it comes earlier, and over a transparent base the material would show through a contrast theme
— measured, and held by a test. Measured in the mock: without the attribute every pixel equals
HEAD's in 24 shots; under both forced palettes the attribute changes nothing; on the designer's
stand-in ground ink-2 keeps its floor (6.61 light, 7.99 dark). Found in the Wails source and
recorded: under a translucent window Wails paints none of the BackgroundColour (no class brush,
no erase fill, no redirection surface), so the window holds it at alpha 0 and, where the material
cannot draw — transparency effects off, battery saver, Remote Desktop — what shows behind the
page is what DWM draws in its place, which only the real window can show. Seen in the mock and
left for the user's judgement: over a transparent base Edge 156 draws all of the page's text in
greyscale antialiasing rather than ClearType, the opaque cards' text included (the judge
expected only the rail's and the layer's to change); the real window decides whether that is
acceptable. The log line `start: backdrop mica|solid` is written after `application.New`, so a
second launch, which exits inside New, never writes it. Not done: whether Mica fills a framed,
HWND-hosted WebView2 window without `DwmExtendFrameIntoClientArea` is the user's first check
(the remedy, if not, is `w32.ExtendFrameIntoClientAreaWithMargins` with -1 margins);
prefers-reduced-transparency does not switch the Mica ground back to the glow; making Mica the
default on 22621 and later is the user's call after the checks.

**Rename the vault: the button greyed while the name is unchanged, a problem said only for an
empty or invalid name** (2026-11-02). The user's finding in the real window: leaving the field
with the vault's own name in it marked the field red and said "This is the vault's name
already", which is noise — the user asked that *Rename* simply grey while the name is unchanged,
with nothing said, and that a problem be said only when the name is empty or invalid, the button
greyed then too. Built, leaving the form rule (APP §6, Forms: the primary stays enabled and a
press marks the field) for this one dialog by the user's call: *Rename* is greyed until the
name, compared trimmed, differs from the one the dialog opened with and can be saved — judged
against the opening name, not the live one, since the store takes the typed name as soon as a
save starts and the button greyed and dropped the focus during its own save (the review's
first finding); the name the vault has is never said to be wrong, and `sameName` is gone from
the strings; an empty or over-60-character name is said under the field ("This field is
required.", "Up to 60 characters.") once the field is left or Enter is pressed in it — a form
whose default button is disabled has no implicit submission, so Enter had done and said nothing
(the review's second finding); a keydown on the field's wrapper now counts it as the press — and
from then on while the typing keeps it wrong, never as the dialog opens; the rule is a pure
pair in lib/validate.ts (`vaultNameProblem`, `vaultNameReady`) with tests, and the dialog's
wiring is held by a source-reading test. Taken along the way: the dialog's refusal line was a
`<p>` that the dialog's own paragraph rule coloured grey, so a refused save read in the second
ink rather than the danger ink; it is a div like every other field error now. Left to the user:
typing a 61st character greys *Rename* at once but says why only when the field is left or Enter
is pressed, since the form rule holds that typing never marks; a click on the greyed button
counts as leaving the field and so says the reason (Chromium moves the focus to the dialog).

## 2026-11-02 — The painted ground: the demo's ground on the body, the card of the layer's paint, the caption painted, Mica retired

**The user's findings on group B in the real window** (2026-11-02). Three, from the Solid window
in light: the ground's gradient looked odd and nothing like the demo's "D2-mica" — the cool
lavender `--ground` meeting the green glow at the corner read as a two-hued gradient; the lock
card did not blend, an opaque white card with a green band; and without Mica the caption and
the page did not merge into one surface. Then the user ran the Mica switch: the caption and the
client became one material and the glow was gone, but on the user's wallpaper the material was
a flat pale pink, and the user said the demo's background was "much nicer, except the unlock
card". Two studies followed on the real page in the mock, each with an independent judge, both
published at https://claude.ai/artifact/NB8No6BimDxPS5eQATLqWC. What they settled: the demo's
"D2-mica" had been drawn over the study's own stand-in — a dark wallpaper blurred under #F3F3F3
at 82 %, a mid grey #D3D4D8 with faint hues, about 30 levels below the built ground, over which
the white card stood 38 levels — and no Solid ground and no real Mica in light looks like it;
under the glow the caption seam was 14 levels light and 12 dark, under a flat ground painted
into the caption 0; over a flat ground a frosted card at p % is a plain mix of surface and
ground, so 86 % to 70 % moved the fill two levels and only the band and the shadow showed; and a
ground drawn on `html::before/::after`, the stand-in's own recipe, switches every line of text
on the page to greyscale antialiasing, the opaque cards and tables included, while the same
layers painted as the body's background keep ClearType and differ by at most 7 levels.

**Ruled, taking the judge's picks** (2026-11-02, "推荐的看起来都不错，和我想的基本一样"): the page
paints the demo's ground itself, on the body — the three hues (#3C78C8, #E08A3C, #4AA37A) over
the diagonal base under the theme's veil (rgba(243,243,243,.82) light, rgba(32,32,32,.86) dark),
no blur, in the demo's box 80 px past the viewport, with its top 96 px faded to one plain colour
(#D5D3D5 light, #262526 dark) that the caption can take; the lock card, and the boot failure's,
takes the layer's mica-50 paint (white at 50 % light, #3A3A3A at 30 % dark) with no backdrop
blur and no wash band, the hairline kept and the shadow halved, so it belongs to the ground at
1.24:1 and its text is ClearType again; the working pages' layer is mica-50 over the painted
ground with the foot transparent, opaque again under reduced transparency; the inks on the
ground are a step darker in light — `--ink-2` #47484E on the rail, the lock stage and the
splash, `--ink-3` #6E6F76 on the rail's close x, the step line and the stage's card — so the
ground's text keeps 6:1 while cards and tables keep the plain inks; the shell paints the caption
the ground's first-row colour; and Mica is retired. This reverses 2026-11-01's "the ground's
glow is back until Mica", fork D's wash band and the 86 % frost (2026-11-01 and 11-02), and
closes group B's Mica switch (2026-11-02): the painted ground is the same on every machine and
on Windows 10, keeps ClearType, and matches the caption on a wider range of builds than Mica.

**Built** (2026-11-02): app.css carries the six tokens (`--ground-paint`, `--ground-paint-0`,
`--ground-veil`, `--layer-paint`, `--ink-2-ground`, `--ink-3-ground`) in all three theme states,
the body painted by one plain rule inside `@media not (forced-colors: active)` (never on the
root's pseudo-elements, never under `:root[...] body`, which would outweigh the contrast
block's Canvas), `--ground-tint`, `--stage-frost`, the wash band and the Mica block gone,
`--ground` kept for KeyArt's slot and the window's colour, the contrast block given `.layer {
background: Canvas }` since a forced palette keeps a fill's alpha; main.ts's backdrop line and
the mock's stand-in gone. Measured against the judge's PICK shots: every pixel within 1 level
outside the mock clock's text, the first row #D5D3D5 exactly in light and a one-level dither of
#262526 in dark, ink-2 on the ground 6.1 to 6.6, the card #E9E9EB / #2C2C2D, ClearType on every
run the change touches, the ground fixed while the list scrolls, both forced palettes a Canvas
body with no image. The shell: `groundOf` is the ground's first row; the window is Solid at "/"
over it; at creation `Windows.CustomTheme`'s four entries carry each theme's ground as the
caption colour, since Wails applies the custom theme once, as it makes the window; on every
sync the caption's colour is set with `w32.SetTitleBarColour` (`DWMWA_CAPTION_COLOR`, 35) after
the dark-mode attribute and before the frame repaint — on Windows 11 build 22000 and later only,
never under a contrast theme and never while the user has accent title bars on (`ColorPrevalence`
1 under HKCU's DWM key), where a painted caption is reset to `DWMWA_COLOR_DEFAULT`; the border
(34) is DWM's. Found in the Wails source and built beyond the judge's text: Wails raises
`SystemThemeChanged` only when the light or dark mode moves, so a contrast theme or the accent
setting toggled with the window open would not have reached the guards until the next theme
flip — the shell hooks `WndProcInterceptor` and re-runs the sync on `WM_SETTINGCHANGE`,
`WM_SYSCOLORCHANGE` and `WM_DWMCOLORIZATIONCOLORCHANGED` (always passing the message on), and the
caption's record holds its colour as well as its theme so the touch guard answers per
attribute. ENFOLD_BACKDROP, the backdrop rule and look, the `/?backdrop=mica` URL and their
tests are gone. Left for the user's eye: the judge's `.rail` and `.unlock` scopes also give the
darker ink-2 to the compact rail's flyout and the stage's InfoBars, opaque surfaces; in dark the
tables and the preview pane sit 3 to 4 levels from the translucent layer, raised or recessed is
the real window's to say; the light card's hairline all but vanishes on its fill, so the edge is
the 23-level step and the halved shadow; which messages Windows sends for the accent and
contrast toggles is recalled; the Archives details pane's head draws greyscale text for a reason
older than this (its `will-change`), which a zoomed screenshot will show; the Vault page,
Settings, the other lock views and the touch's dissolve on the new card were not shot. On
Windows 10 and builds before 22000 the caption stays DWM's own, about 32 levels off the page in
light.

**The caption joins the touch's takeover** (2026-11-03). The user's first look at the painted
ground in the real window: "overall good", but on the touch step the caption bar was still the
ground's grey — a grey strip over the green that takes the whole surface — and the user asked
either for the caption to change or for the touch's background to be redesigned. Ruled, of the
two ways offered: the caption takes the green too, as the demo drew the touch; the other way,
the green fading to the ground's grey at its top under a grey caption, was not taken. Built: the
green wash's top is made plain as the painted ground's is — one flat green, `--touch-top`,
#0D695E light and #0B4B43 dark, the gradient's own colour at the middle of its top edge, held
for the first px and fading into the gradient over 96 px, so the window's first row is one
colour across its width and the page below the band is pixel for pixel what it was; the lock
stage tells the shell when the green comes and goes (`Shell.StageGreen`, a boolean and nothing
of the ceremony, sent as the stage mounts, at each change and as it leaves; only a change is
sent, and the calls are chained so they land in order), since the page is what knows; the
shell, under the same guards as the ground's colour — Windows 11 build 22000 and later, no
contrast theme, no accent title bars — paints the caption the touch green with white text
(`DWMWA_TEXT_COLOR`, 36) while the green is up, and gives the caption the ground's colour and
its text back to DWM as the green goes; where no page can say so the shell restores the caption
itself: the green belongs to the window it was said in, so a window made again from the tray
wears none until its own page speaks, and a vault state with no ceremony on the stage takes it
down after two seconds unless the page has spoken since. Measured in the mock: the first row is
the token across the width in every green view (the touch, the derivation and Done, the first
run's create) at both window sizes and both themes; the dissolve and the return are unchanged;
the call fires on every path, a timeout, a lock mid-touch and a reload included. The reviewer
probed DWM on this machine (build 26300): on a green caption DWM draws the title and the glyphs
white of its own accord when the window is active and dims the glyphs when it is inactive, so
the explicit white keeps only the title fully white on an inactive window. For the user's eye:
the caption changes in one frame while the page dissolves over 220 ms, so it leads the page on
the way in and stays green through the 160 ms lift after Done; the glyphs' colour on the green,
active and inactive; a touch that times out; the first run's create at the smallest window,
where the stage's light scrollbar track now meets a green caption. Left: a reload whose boot
fails mid-touch keeps the caption green over the boot failure until the ceremony leaves the
stage; Windows 11 builds before 26300 were not probed for the glyphs' colour.

**The caption changes as the page does** (2026-11-03). The user, in the real window: the caption's
one-frame switch to the touch's green was out of step with the page's 220 ms dissolve, and asked
for it to be as smooth as the page. Ruled and built: the shell eases the caption's colour and its
text's colour itself, frame by frame, from what the caption shows at that moment to the look
the page now shows, over the duration the page says and on the page's own curve, mixed in sRGB
as Chromium composites the wash's opacity, or the scene's, over the ground — so the caption is
the page's first row at every frame; a frame every 8 ms on the main thread, each setting the two
colour attributes alone, the frame re-read at the first and the last (`fadeFrameChanged` adds it
to every frame, should the real caption be seen to hold still until a fade ends — no source
says whether DWM shows a new caption colour without it). The page says each change as its own
change begins — the wash's fade in (220 ms on `--ease-enter`), its fade out on a timeout, a lock
or a cancel (160 ms on `--ease-exit`, or the shorter time the browser gives a reversed fade), and
the scene's lift after Done (160 ms, Svelte's curve sent as a CSS `linear()` of its keyframes) —
with the duration and the curve read off what the browser actually runs (`Shell.StageGreen(on,
ms, curve)`; the shell keeps no copy of any curve, since two of the three last 160 ms and differ
by 112 levels at half time); 0 ms where the page draws no transition (reduced motion, a reload
mid-touch), and the caption changes at once there, as do a theme change, a guard change and a
backstop, each stopping a running fade. The review found one path where the page had said its
word before any change was drawn — a pending touch picked up by an unlock begun outside the lock
scene, such as the tray's *Unlock…* over an open archive, where the stage mounts already green
inside a scene that flies in — and the repair holds the first word until the scene's entrance
begins and sends the entrance's own curve, the scene's opacity times the share of the first row
its rising top edge covers, measured against Chromium within 2 levels. The text fades between
white and the ink DWM draws on the ground, black on the light ground, and the dimmed #7F7E7F
when the window is inactive, read from the earlier probe's images (the dark ground's ink is
white as recalled, unprobed). Measured in the mock: the page's calls on every path, and the shell's
own mix against the page's first row within 2 levels at 114 sampled moments through the fade in,
the fade out, a reversed fade and the lift, in both themes; the race detector clean over the
ticker. For the user's eye in the real window: whether the caption moves through a fade at all
without the per-frame repaint (if not, flip `fadeFrameChanged`), the lag between the page's call
and the shell's first frame, a light inactive window's title through a timeout's fade, the dark
theme's title at a fade's last frame, and the adopted-touch path above. Left: whether WebView2
draws a rising scene's edge as headless Edge does; a change of the green within the entrance's
first quarter second is sent on the wash's curve or dropped as a repeat.

**Two small calls from the painted ground, both taken as recommended** (2026-11-03). The judge's
`.rail` and `.unlock` scopes gave the ground's darker second ink to two opaque surfaces inside
them, the compact rail's flyout and the lock stage's InfoBars, where the plain ink already keeps
6:1 and the darker one only flattens the step under the first ink: both now read the plain
second ink again (`--ink-2-plain`, the theme's own value), the lock card keeping the darker one
as the judge measured it. And the painted ground's top fade holds its plain colour for the first
px, as the touch's band does, so the window's first row is exactly the caption's colour in dark
too, where it had dithered one level.

**A scrollbar is WinUI's thin bar, drawn in CSS** (2026-11-03, B.4). The user, in the real window
at 125 %: the file list and Settings drew WebView2's own bar, a thick grey gutter with an arrow at
each end, and asked for the Fluent thin bar; the phase-5 window study's CSS route is taken, with
four measured departures from the study's block. Ruled and built: a 12 px gutter with no arrows
that never changes width, clear at rest but for a 2 px rounded line in the strong control stroke
3 px in from its edge, which grows to a 6 px thumb on a faint track while the pointer is over the
scroller, the second ink under the pointer and the ink while held; `::-webkit-scrollbar` and never
`scrollbar-width` or `scrollbar-color`, since either makes Chromium drop the pseudo-elements; the
whole block inside `@media not (forced-colors: active)`, so a contrast theme keeps the system's
bars, arrows and all, in its palette; Windows' overlay bars not taken (WebView2's option for them
is out of Wails' reach, the `OverlayScrollbar` flag is unverified there, hides the bar at rest so
nothing says a list scrolls, and is a Chromium name a runtime update can drop). The departures,
each measured in headless Edge 156 on the native 125 % path: (1) a `:hover` on the bar's parts
alone did not redraw most bars — Chromium restyles a custom scrollbar only when the scroller's
own style changes — so the state is a registered, non-inherited `--scroll-over`, 1 on `:hover`,
read by the parts with `inherit`; (2) Chromium floors a thumb's borders to whole device pixels, so
the study's 7 and 3 px borders drew 4 and 9 device px at 125 %, and the left border is 7.4 px at
rest and 3.4 under the pointer: 3 and 8 device px at 125 %, the nearest crisp widths to 2.5 and
7.5, and the design's own 2 and 6 at 100, 150 and 200 % (not 7.2 and 3.2, which sit on a
device-pixel edge at 125 % and draw 4 and 10 at 150 %); (3) an outer scroller is `:hover` too
while the pointer is in an inner one, so a `:has()` list of the classes every one of whose boxes
is a scroller (the table wrap, the preview's facts, the art's pre, a text box, the merge list, the
compare list, the Move to tree, the sidebar's pop, a menu) holds the outer bar at rest — a list
kept by hand, a scroller that can stand inside another joining it, taken over a pointer-tracking
script, and a text box counting as a scroller even while its text is too short to scroll; (4) the
viewer, dark in both themes, drew the light theme's near-black line on its dark panel (1.3:1,
where the system's bar had 5.3:1), so the bar's colours are tokens of its own (`--bar-line`,
`--bar-track`, `--bar-over`, `--bar-held`, falling back to the general ones) and the viewer sets
them to the dark theme's (5.05:1 at rest and 4.70 under the pointer in light). Measured on every
scroller in seven scenes, both sizes, both themes: the line 3 device px at rest and 8 under the
pointer, 3 in from the edge, each colour within 1.2 of its token; content 3 px wider beside
headless Edge's 15 px bar with nothing wrapping or clipping anew (the Details dialog's 32-digit
key ids now fit); the Details dialog's body and its versions table, the preview's text and facts,
and the Archives pane and panel each answer alone. The repo tour now asserts the app's bar in
light and dark (12 px, no arrows, the line's width and its gap on whole device pixels at rest and
grown under the pointer, which also proves the redraw) and the system's under a contrast palette,
and exits 1 when the block, its hover rules or its guard is removed. For the user's eye in the
real window: the thin line in the file list and on Settings at 125 %, growing under the pointer
and shrinking back when it leaves (the redraw evidence is headless Edge's alone); a long text in
the viewer under the light theme, its bar a light line on the dark panel; a real contrast theme,
and Aquatic, Desert, Dusk or Night sky, which cannot be emulated, bringing the system's bars back.
Left: the real window's classic bar was never measured, so the record names no width for it;
175 % draws 4 and 11 device px against the design's 3.5 and 10.5, which no CSS value fixes; the
tour stages only the file list, so the viewer's colours are not asserted by it.

**The scrollbar's line does not grow** (2026-11-03, after e31353c). The user, in the real window
at 125 %: the thin line draws and does redraw under the pointer, but its growth to a 6 px thumb
looks odd and jumps — Chromium animates no part of a `::-webkit-scrollbar`, so no transition can
smooth it — and a line that only darkens while pointing at the bar would read better. Ruled and
built: the line keeps its 2 px at rest and under the pointer alike, and darkens to the ink while
the pointer is over the thumb itself and while it is held (Chromium tracks the thumb's own
`:hover` and `:active`, which the first build already measured exact); the `--scroll-over`
property, the `:has()` list and the scroller's hover rule go with the growth, and `--bar-held`
folds into `--bar-over`, now the ink, the viewer's its own; the tour measures the line at rest
alone and no longer stages the pointer; APP's section 6 says so. Left for the user's eye: whether
the darkened line reads at 3 device pixels, and whether the line is easy to take hold of (the
thumb's box is the whole 12 px gutter, its borders transparent, so the pointer need not land on
the line itself).

**The scrollbar's line, a hair wider and round at its ends** (2026-11-03, after 519e5fb). The user,
in the real window at 125 %: the darkened line reads well, but the line is a little too thin,
and its ends look like a round-ended thumb cut down its middle, pointed where they should be
round. The cause of the ends: one 6 px radius on the whole 12 px thumb box, with the fill
clipped to the padding box behind transparent borders of 7.4 px on the left and 3 on the right,
leaves the fill's left corners no radius at all (6 less 7.4) and its right corners 3 px, so the
line was flat on its left and a half-circle on its right. Ruled and built: the line is 3 px (the
left border 6.6 px, which Chromium's floor to device pixels draws as 8 of the gutter's 15 at
125 %, leaving a 4-device-pixel line against the design's 3.75; 3 px at 100 %, 5 device pixels
at 150, 175 and 200 % — a border that gave 200 % its 6 would put 125 % on a device pixel's edge),
and its corner radii are set per corner, 8 px on the left and 4 on the right, together exactly
the thumb's width (a wider pair Chromium scales down together first, which a first try with 8.6
and 5 showed, its right end rounder than its left), so that at 125 %, where the floors leave the
borders at 6.4 and 2.4 px, the fill's corners come out alike, 2 device pixels each, half the
line: a half-circle at each end, read in the tour's zoom (at 100 % they are 1.4 and 1 px
against a half-width of 1.5, a little flat in the middle). The tour's left border follows
(6.6), its line expectations with it; APP's section 6 says so. For the user's eye: the width
and the ends in the real window, which the tour measures only as a width and a gap.

**A name in a dialog never scrolls the dialog sideways** (2026-11-03). The user, in the real
window: the add conflict's question for a file with a long name ran past the box's edge, the
body grew a horizontal scrollbar, and the file's row under the title was cut without saying so;
asked for a box that may grow, with a hard cap, and a cut past it. Ruled and built: a user-given
name — a file's, a folder's, an archive's, a vault's, a YubiKey's label — in a dialog's title or
in one of its rows is one run that never breaks (`.cut-name`, `Dialog.svelte`'s `nameParts` and
its `named` snippet); the box widens from its ruled width (460, 520 or 640) until the longest
such name stands whole, up to a cap of 640 px — the wide dialog's own, so no dialog is wider
than the widest one ruled — or the window less the 20 px every dialog already keeps at each side
(the box's own max-width margin, so the cap and the margin never disagree), which is never the
smaller from the 866 × 554 minimum up; past the cap the name is cut at its end with an ellipsis
and the app's tooltip holds it whole while it is cut, as the lists, the crumbs and the rail cut a
name (the middle cut stays a path's alone, *Kept in*). A title wraps its words around the name,
which takes a line of its own when it must, its glued punctuation going with it; the width is
settled as the dialog opens and again when its title changes, and never narrows while it is up.
Anything else too long — a path, a name in a sentence or in a field's label or hint — breaks at
the edge (`.dialog-body` `overflow-wrap: anywhere`), and *Delete archive…*'s name to type wraps
under its label, never cut. The rule covers the add conflict's names and its *Replace the file
in …* row, the compare list (its tooltip the whole path, always), *Move to…*'s title and tree,
the results dialog, the merge list, the extract's *Everything in …*, the import's *Replace this
vault (…)* tick, Rename and its refusals, Delete archive, Compact, Details, Open and Remove.
Measured in the mock by the builder and again by the reviewer (176 dialog states at 1086 × 694
and 866 × 554, light and dark; names of 255 and 120 units, a 255-unit CJK name, the user's own
45-character name, archive names of 255 and 1000): every body's scrollWidth is its clientWidth,
no element stands past the box, the box never exceeds the cap, the user's name widens the
conflict from 460 to 529 and stands whole. Left, the reviewer's nits: a results row's colon
stands a glyph from the ellipsis when its name is cut (the "(folder)" and the colon are outside
the run); the import's tick appears after *Choose…*, so a long vault name on it is cut at 520
although the cap would hold it (the width is settled at opening, as ruled); a greyed command
row's cut folder name may not show the app's tooltip, Chromium sending few pointer events to a
disabled button's children, the row's native title still giving the reason; two names alike up
to the cut look alike, their tooltips telling them apart. For the user's eye in the real
window: the conflict question with the file that started this, and *Move … to…* when the name
takes the line.

**The results dialog opens by itself only for a failure** (2026-11-03). The user, in the real
window: after *Skip* in an add's conflict question, the results dialog opened at once to say the
file was skipped — a second prompt for the choice just made. Ruled and built: the dialog opens
by itself, on the archive's page where the batch ran, only when something in it failed; a batch
whose only leftovers are skips does not open it, the done line still counts them ("Added 2 of 3
files to Photos 2024" with *Details*), and *Details* opens the same dialog with the skipped rows
and their reason, as before. The test is a pure predicate, `opensAtOnce` in `lib/results.ts`
(true for a failed outcome alone), called from the one place that opens the dialog at once
(`store.applyOp`); `troubles`, `resultsTitle` and `hasTrouble` are as they were, so the dialog's
rows and the done line's *Details* still count a skip. Why no skip is news enough to open it: a
skip is the user's own answer (the question's *Skip*, a *Skip* policy), or the add's own skip of
a name that came to stand in the folder after the page asked `CheckNames`, which sees only what
is committed (a second drop of a file still being added; an earlier item of the same drop whose
name folds onto it), or an extract's folder already in the destination, used as it stands — none
a write that went wrong. The reviewer's finding, taken: with the dialog quiet, the done line was
the page's only word, and an add whose skip was a folder's (a folder offered where a file of
its name stands, answered *Skip*) read "Added 0 of 0 files to Photos 2024", or "Added 1 of 1
file" beside an added file, since the line counts file outcomes alone; now trouble that is no
file's leaves the line saying what was added ("Added 1 file to Photos 2024") or that nothing was
("Nothing was added to Photos 2024"), in the neutral ink with *Details*, never a count of
nothing. Measured in the mock by the builder and the reviewer (the reviewer's mock honouring the
policy as the core does), at both sizes and in both themes: a chosen skip opens no dialog, one
file skipped opens none, a failure opens "1 file was not added" at once, a failure beside a skip
opens "1 file was not added and 1 was skipped", a clean add opens nothing and has no *Details*,
an extract under *Skip* opens nothing and its *Details* says "3 files were skipped"; the four
frontend gates and the repo tour pass. Left: the mock's `AddFiles` ignores the policy (it adds a
colliding name a second time), so a tour that stages a skip needs a shim or a mock that honours
the policy; the done line after a chosen skip says "Added 2 of 3 files", the same line as a
batch that lost a file, and never "1 skipped" — the dialog's caption has that count.

## 2026-11-03 — The busy archive: a second drop or paste while an operation runs, the rail's ring, the foot on its own page, the quit question

**What a busy archive does with a second drop or a paste** (2026-11-03). The user's finding: files
dropped on an archive while an add was running started a second batch, which then skipped or
collided with the first; asked whether to queue or to refuse, and whether a full-page veil was
the way to say it (their own first idea, with the worry that it would feel like the web). A
design study of four directions was mocked on the real page (V1 the list says it with a standing
veil; V2 the foot says it with greyed commands and an InfoBar on a hover; V3 the page veil; V4 the
study's own mix) and judged against Windows' idiom, the record, the ink and the cost; published
for the user's pick. Two facts decided most of it, confirmed in the code: a refused drop never
arrives (the Wails runtime sets the drop effect from `data-file-drop-target` after the page's own
handlers, so with the attribute off the list Chromium fires dragleave instead of drop, and
nothing is queued), and the list stays live during an add (only the short calls wait on the
archive's turn). The user took the judge's V4 with its corrections and ruled the rest: a reclaim
counts as busy; *Extract…* is greyed while busy and a row does not lift for a drag out; the quiet
rest is accepted; the study's Ctrl+V InfoBar is replaced by a callout that points at the foot;
the veil's words go on a plate; and *Delete archive…* is not greyed but stops the operation
first. Built: an archive is busy while any operation of its own is unfinished, a reclaim
included, a drag out still hovering excluded, and while an add is *starting* (the store keeps
the ids `AddFiles` and `AddFolder` return until the core first reports on them, since an
operation emits nothing until its plan is made — the gap in which the bug would have come back).
At rest nothing is veiled: *Add*, *Extract…*, *Rename…* and *Delete…*, the pane's three
*Extract* buttons and the viewer's, are greyed with the operation's reason as their title
("Adding 20 files… wait for it to end"; "Adding files…" in the gap), the menus' items with the
reason as a second line kept to one line (the menu widens for it); the greyed commands' keys do
nothing; the empty state's two buttons are greyed and its caption reads "The files appear here
once they are added" for an add. Files held over the busy list: the attribute is off, so
Windows' no-drop pointer stands and a release drops nothing; one `held` state replaces
`dropping` (set on dragenter and every dragover of an outside file drag, cleared when the drag
leaves the card, drops or ends), which also fixes the ring going out as a drag crossed onto a
row; the list's card alone takes a veil of the surface at 80 % with its two lines on a plate of
the surface at 96 %, the card's stroke and radius, centred ("Adding 20 files to Photos 2024" /
"Drop here when it ends"), so the words never meet what is beneath — measured about 17:1 in
light and 12:1 in dark over a 60-row list, the plate opaque Canvas under both contrast
palettes; the veil gives way to the ring under the hand if the operation ends. A paste while
busy reads the clipboard first (no files: the InfoBar as today; files: the callout; files and
the operation over: the paste runs), and a drop that still arrives is refused the same way: a
callout in WinUI's TeachingTip idiom over the foot's running line of this archive, its tail on
the line's name, one line of body ink ("Paste again when it ends." / "Drop again when it
ends."), the line washed while it stands; it goes after 5 s, on Esc, any key or pointer press,
or the operation's end, never stacks and never takes focus. *Delete archive…* stays live here
and on the Archives page's row: its dialog says "… is still running. Deleting stops it first."
above the name to type, and on consent the page cancels what runs, waits for each operation's
end, then lets the archive go and deletes it; a delete the core still refuses as busy after the
stop is said as the error it is ("The archive is busy with another operation.", `deleteOutcome`),
not as a held file; behind a compaction or a re-key, which run to their end, *Delete archive…*
is greyed with that reason instead. Measured in the mock by the builder (114 checks) and the
reviewer (160 more, a real CDP drag, the gap, the clipboard, the delete flow), at both sizes,
light, dark and the two contrast palettes; 35 new tests. Left: the callout's wash on the dark
foot is a hairline, the ruling's letter, for the user's eye; one Esc with an error InfoBar up
closes the bar and sends the callout away (it goes on any key); held is cleared by a dragleave,
which CDP's synthetic cancel never sends, so Esc mid-drag is a real-window check; the core's
`archive.busy` names both the archive's turn and a file another program holds, so a delete
refused after a stop because an antivirus holds the file says the former (a separate code would
be a Go change); the compact rail at 866 × 554 names a busy archive by its name alone once the
foot is scoped to its page (below).

**The rail's ring, the foot on its own page, and the quit question** (2026-11-03, the user's
three rulings with the pick). *The rail*: while an archive is busy its row's × gives way to the
house's progress ring, the Archives mark's own 14 px ring filled to the percentage when the
total is known, else a quarter arc of the accent turning on the existing keyframes; every
turning ring is anchored to the document timeline's origin (`inPhase`), so two archives busy at
once turn as one (measured: two rings mounted 370 ms apart read the same angle in three
same-frame samples; a hand-made offset read 133° apart as a control); the ring is aria-hidden
and the row's name and tooltip say "Photos 2024 · Adding 20 files"; the row still opens the
archive; under reduced motion the quarter stands still. *The foot*: the running line, with its
bar, bytes, time left and *Cancel*, shows only while the page above is the busy archive's own
(`latestOp(ops, archiveId)`, `pageOps`); on the Archives page, Settings and another archive's
page the rail says it instead; the +N flyout counts this archive's; the done line is unchanged.
*The quit question with a running operation* moves from the native Yes/No box to the page's own
dialog (`quitGate`, `runQuit`, `closeGate` in the shell, testable; `Shell.QuitDecided(proceed)`
bound): with *Ask each time* the close question gains the sentence "Adding 20 files to Photos
2024 is still running. Quit stops it; in the tray it goes on." and its *Quit* never asks again;
with the preset *Quit* the shell shows the window if it is hidden and the page asks *Quit* /
*Keep running*, no tray option; the tray's *Quit* shows the window first, made again if none,
then asks the same; once up the question stays until answered — if the operation ends meanwhile
the sentence says it "has finished" and nothing quits by itself. The native "An unlock is in
progress" question is kept only when nothing else runs. Left for the user's eye in the real
window: the tray's *Quit* with the window closed to the tray (the mock cannot make a window), and
minimised; the preset *Quit*'s × during an add; the sentence changing while the dialog is up;
the ring's --stroke track on the current row in dark, where a low percentage is a speck; a real
contrast theme on the row's ring; the compact rail's glyph naming only the archive (a nit to
take: the words of the busy row on the glyph and the flyout's row); Narrator reading the
question's sentence only when it changes.

**The lock screen's open-archive notice is one quiet line** (2026-11-03). The user, in the real
window, at the PIN step and over the touch's green: the yellow attention bar "test is still open
in Enfold, decrypted. Changes to it are still saved." with *Show* and *Close it* stood above the
ceremony's card; take it away or redesign it. Ruled: the fact stays — an archive decrypted in
memory behind a locked vault is what a user who locked the vault must know — but as one quiet
line on the painted ground, not a bar and not a box: the closed padlock at 16 px, the archive's
name in the strong weight ("N archives" for several), "is still open, decrypted", then *Show* and
*Close it* (*Close them*) as text buttons in the accent ink with a 32 px hit height, on one line
centred at the card's width, 24 px under the mark and 16 over the step strip, in the ground's
second ink (measured 6.0:1 in light and 7.0:1 in dark on the worst ground pixel); the dropped
sentence is the line's tooltip and its name for a reader. It stands at rest and through the
unlock's first step, and from the second step on — the PIN and password, the recovery key —
through the touch it fades out and its room folds, the card rising to where it stands without an
open archive (the builder had kept the room so the card never moves, which left a 64 px gap
through the ceremony and scrolled the smallest window's PIN step by 62 px; ruled the other way);
a cancel's return to the rest view brings it back with its room; it is never drawn on the
touch's green. The notice is no longer among the tier notices (it ranked as attention under the
Tampered banner); the Archives and Archive pages' own open-archive lines keep their attention
tier. The builder also shot the page with the line removed, the user's other choice, for the
user's eye. Left: `lib/notices.ts`'s `OPENED` and `lockNotices`' third parameter were dead after
this and are removed with the follow-up; the name on the line is drawn in the first ink at the
strong weight, mirroring the step strip's live step, which the reviewer left for the user's eye.

**A drop's two answers in colour, the plate off the drag image, the refused release's callout,
and two list bugs** (2026-11-03, the user's first real-window look at the busy archive). The
user, with a real Explorer drag during an add: the drag image, a thumbnail the size of a card,
covered the plate's two lines; and a drop should show both its answers, "a light green or blue
for taken, a light red for refused, on the veil, with a border in the same", and a refused drop
should say so at the foot as a refused paste does. Ruled and built: files held over an idle list
veil the card in the accent's wash (70 %) under the dashed 2 px accent ring, now a border 1 px
inside the card's stroke; held over a busy list, the danger's wash (80 %) under a solid 2 px
border in the danger ink, the plate's two lines in the plain ink, so the colours say refused and
the words say why; under forced colours the veil is plain Canvas at the same alpha and the
border Highlight when taken, CanvasText when refused. The plate stands in the half of the list
the pointer is not in, read from each dragover, and changes halves only past the middle third's
far edge, so it does not flap, whole in either half at the 866 × 554 minimum. A release over the
busy list never arrives as a drop (the runtime fires dragleave), so a dragleave whose pointer is
still inside the list's box with no dragover anywhere in the next 150 ms is read as a refused
release and raises the foot's callout "Drop again when it ends." as a drop that still arrives
does; a leave through the edge, onto the pane, the head, the foot or the rail, or out of the
window, says nothing; Esc mid-drag fires the same dragleave inside the box and raises the callout
too, accepted (the words stay true; CDP cannot send it, so it is a real-window check, as is a fast
flick out of the window whose last point is still inside the box). Two bugs: after a
multi-selection's delete the folder above came out selected — `doDelete` had handed the focus
to the nearest surviving row before the deleted run, the folder's row, whose focus effect
selected it; now a delete empties the selection, the anchor and the pending focus
(`store.deleted`), and the keyboard focus goes to the folder's first row or, if none is left, the
empty folder's first button, never `..`. And a horizontal scrollbar flashed along the list's
foot on the way into a folder, not only an empty one: the folder-change slide (`lib/motion.ts`
`slideIn`, translateX 8 px on the table body) pushed the body 8 px past the card for about 23
frames; the table now clips its own sideways overflow (`.file-split table { overflow-x: clip }`,
on the element that overflows, not on the card, which still scrolls), and 0 of 217 sampled
frames show a bar. Measured by the builder and the reviewer in the mock at both sizes, light,
dark and both contrast palettes, with CDP drags, releases inside the box, leaves through every
edge and out of the window; 1421 tests. For the user's eye in the real window: the green and
the red under Explorer's own drag; the plate taking the other half as the pointer moves; the
callout on a release and on Esc, and none on a flick out of the window; the red turning green
under the hand when the add ends; the empty folder's entrance; a delete's end with nothing
selected; a high-contrast theme's borders.

**The plate stays put, and the refused release is read from the last dragover** (2026-11-03, the
user's first real-window look at fc38f2d). Two rulings. The plate on the busy list's veil no
longer moves between the halves of the list: it stands centred, always, and Explorer's drag
image may cover it, which the user accepts (the halves, their middle-third rule and their
transform are gone). And the callout for a refused release did not fire in the real window: a
real OLE drag's refused release reaches the page as a dragleave with no point — Chromium's drop
target forwards DragLeave with empty points (`WebContentsViewAura::OnDragExited`), so the event
carries clientX and clientY 0,0 — while CDP's synthetic drag, which the mock's probes used,
carries real coordinates, which is why the rule held only in the mock. Ruled and built: the page
keeps the point of the last dragover it saw on the list; a dragleave on the list, whatever point
it carries, followed by 150 ms without a dragover anywhere in the window, is a refused release
when that last point lies inside the list's box by 12 px from every edge, or the leave's own
point does (`releasedInside` in `lib/ops.ts`, with its cases), and a plain leave otherwise, since
a leave through the edge has its last dragover near the edge. Esc mid-drag raises the callout
too, as before, and a fast flick out of the window from deep inside the list may, accepted: the
words stay true and the callout goes by itself. Measured in the mock with a fresh Edge per
scene: the 0,0 leave staged two ways (a CDP drop sent at 0,0; a page-made dragleave at 0,0 with
relatedTarget null, the real window's shape) raises the callout after a beat and drops it after
5 s; a leave through the right edge with the last dragover 4 px inside, a leave onto the pane and
a release there raise nothing; an idle release adds the files; the plate's centre equals the
veil's at every pointer height; 24 checks, 0 failures. For the user's eye in the real window: a
release mid-list during an add (the callout after a beat), a slow drag out through the edge (no
callout), and WebView2's leave itself, whose point and relatedTarget the rule no longer depends
on.

## 2026-11-04 — An add commits as it goes

**An add commits at checkpoints** (ruled 2026-11-03, the user's: "add and replace should be atomic
per file, as Explorer does: a file shows in the list as soon as it is added; cancel drops only
the queued files and the one being added, and keeps what was added"; the format's costs checked
first for the user, who asked whether the superblock's cost grows with the number of commits:
the superblock is two fixed 4 KiB copies that alternate, so its cost is constant; the index is
sealed whole and placed first-fit, the free map appended, the previous two freed and
quarantined for one commit, so the metadata kept never passes two generations, while a commit's
work grows with the index it seals and the two syncs it pays, which is why checkpoints are
rate-limited). Built: `AddFiles` and
`AddFolder` commit at checkpoints — as the next file is about to begin, the files written since
the last commit are committed when at least one second has passed on the core's clock or at
least 256 MiB of source were written (`addCheckpoint`, a package-level rule with a test hook; the
decision is lazy so the plan's last file always goes with the final commit and no transaction
ends empty) — and at the end as before; a file is never split across commits, the folders made
on the way go with the next. Each checkpoint is a commit like any other (`opTx.publish`: the
index sealed, the superblock flipped, the snapshot taken again, the receipt or a receipt owed,
`archive.changed`) followed by a fresh `Begin` on the same operation under the same `opMu`
(`opTx.checkpoint`), so the plan made before the first write stays valid; R31's quarantine needed
no archive-layer change — the pool a `Begin` clones leaves out the last commit's loser and
`assertWritable` refuses it independently — and a test reads the old content back through the
losing superblock, failing when both guards are switched off. A cancel (`CancelOp`, the lock
trigger, Close's drain) and a failure abort only the transaction open since the last
checkpoint and keep what the checkpoints committed; the results are cut back to what they held at
the last commit (`results[:kept]`), so the operation ends `op.cancelled` (or with its error) with
the committed files' outcomes and none for the rest; the final commit alone keeps the
`markCommitting` mark and the `op.committing` refusal, a cancel that lands while a checkpoint
commits is taken and the add stops after it; a checkpoint never plans the reclaim, the final
commit or the operation's end does. `ReplaceFile` is one file in one transaction and has no
checkpoint. The foot's stopped line counts what landed: "Stopped. 6 of 20 files were added to
Photos 2024", with *Details* when the kept results hold a skip or a failure; the open folder's
list fills as the checkpoints commit, since the store already re-reads the folder on every
`archive.changed` of the open archive, its own running add's included (measured in the mock: the
scroll, the selection and the focused row kept across three checkpoints). Measured: ten new Go
tests by the builder and three by the reviewer (the bytes rule, the time rule, a stopped
AddFolder naming exactly the committed records; a cancel landing between a checkpoint's check and
its flip through a test seam; a Begin failure after a published checkpoint), the race run over
them clean (one unexplained failure of the internal/app race run in the repair's first attempt,
its output lost, not reproduced in seven reruns and a 15× loop of the checkpoint tests: watched);
1419 frontend tests; the repo tour. An outside read-only audit of the Go diff (Codex, gpt-6-astra,
the user's standing rule for backend changes) found five things, all real and fixed before the
commit: a panic after a checkpoint reported no outcomes (the recovery passed nil; the committed
prefix now lives on the operation, set by a hook the moment a commit stands, two tests); the
stopped add's second number counted the skips (ruled: it is the files the add set out to write,
`Items`, as the stopped extract's is its plan, skips in neither, "Stopped. 1 of 2 files was
added"); a refresh of a listing deeper than one page dropped the rows past the first page and the
focused row with them, which an add's checkpoints would have repeated every second (`refill`
re-reads the pages held at one sequence before replacing the listing, up to three tries when
the folder changes mid-way; three store tests); the mock published a checkpoint of failures
alone; and the record's "a commit costs the same whatever the archive holds" was false (the
metadata kept is bounded, the work grows with the index). Watched: the internal/app package's
full test run failed once in the repair and once in the audit fix, both times with only
"fakes_test.go:670: locked: exit" in the output and no test named, and passed in every rerun
(six and seven); not reproduced. Left: the accent wash still marks every added row at
`op.done`, so with checkpoints the rows appear earlier unwashed and wash together at the end (a
stopped add washes nothing); the mock's `AddFolder` lands its one record at the end, so only
`AddFiles` stages the filling list; the tail-trim branch of the sequence test is not exercised.
For the user's eye in the real window: drop several large files and watch the list fill;
Cancel and read "Stopped. N of M files were added to X"; make one fail part way and see the
error line stand with the list showing what landed.

## 2026-11-04 — Reclaim space: a delete stays instant, the reclaim is cheap or the user's, and the archive says what a run would give back

**Delete does not compact; the reclaim runs by itself only when cheap, and the user starts the
rest** (ruled 2026-11-03 after an investigation and an outside critique; built 2026-11-04). The
user asked whether a delete should become "delete and compact", as WinRAR makes the user wait on
every delete. Investigated first (a Claude research agent and Codex gpt-6-astra, cross-checked;
the notes kept with the session): 7-Zip and WinRAR rewrite the whole archive to a temp file on
every delete because their formats have no free map (7-Zip even deletes the original before the
move; a 7z solid block that lost an item is re-encoded whole; WinRAR 7.20's partial repack broke
RAR4 archives and was reverted by 7.22), and their users complain about the per-delete wait and
the temp space; the containers that never shrink (VeraCrypt, SQLite's default) draw the other
complaint, that space does not come back; nobody asks to wait. For this format a delete is an
index-only commit, and the in-place reclaim (R40) copies ciphertext without recompression at a
cost that grows with the live bytes above the hole, not with the deleted file, so "always
compact" could cost minutes per delete on a hard disk and would hold the archive's turn for the
run; the critique ranked C > B > A (C: instant delete with the tail trim, interior relocation on
the user's word with the figures shown; B: today's automatic run when worth it, whose hidden
ratio could start a long involuntary wait right after a delete; A: always). Ruled C with one
softening, and the analysis of the core that followed (the same day, for the UI study) found
that "a delete is instant" was not yet true: the dry-run plan that decides whether a run is
worth it ran synchronously inside `DeleteRecords` and the other edits under the archive's turn,
0.35 to 3.7 s at 200 to 1,000 holes and 71 s at 50,000, because `space.union` subtracted the
whole set from every extent, a quadratic the tail trim paid on every commit as well; and that
the estimate, cut short at its bounds, reported 0 back in silence. Built: the set operations in
`internal/archive/space.go` are a binary search plus a fold and a sorted single pass (a plan
over 50,000 holes in 45 ms, the every-tenth-deleted layout in 50 ms), checked against the old
implementation as an oracle at scale; the estimate says whether it walked the run to its end
(`RunComplete`); the plan runs on a goroutine after a commit, an operation's end, an open and the
last reader's close, one plan at a time per archive, a newer trigger superseding the plan in
hand, a plan whose archive moved on without a new trigger dropped, its figures kept on the open
archive as `ArchiveStat.Reclaim` and `ArchiveSummary.Reclaim` `{Back, Move, Complete, AtSeq}`
(never in the registry; none for a closed archive) and announced by `archives.changed` only when
the figure changed. The core starts a run by itself only when the plan is whole, moves 256 MiB
at most and gives back 64 MiB at least (the quarter share is then implied; a free tail with
nothing to move stays automatic; the 64 MiB batch and the in-loop guard stay); a cancelled run
is held on the open handle — the next commit only makes the figures again — until the user's
`ReclaimSpace` or a reopen, while a run the guard stopped is not held. The user's run,
`Archives.ReclaimSpace(id)`: refused with `archive.not_open`, `archive.nothing_to_reclaim`
(the figure at the archive's current state is whole with nothing back) or `archive.busy` (a
reclaim already registered); no worth gate; a budget per commit of 64 MiB or eight times the
sealed index, whichever is larger, so the per-batch reseal stays at an eighth of the work; the
guard's share the rule's or the ratio the first whole plan promised, whichever is larger, and a
stop once it has moved half again what that plan said; Cancel at any chunk; `Requested`,
`Moved`, `Ended` and a running `Returned` on the operation for the foot. Both runs grey the
commands with "Reclaiming space… wait for it to end" (ruled for 1.0; `Requested` is kept so a
later ruling can let the core's own cheap run yield). Compact's gate checks the archive's drive
before it writes a byte for about `Size − FreeSpace` free (`GetDiskFreeSpaceEx`; a drive that
cannot be measured is not refused on a guess) and refuses with `archive.compact_no_space`
carrying `Needed`, `Free` (present at 0) and `Volume`. The user also asked whether Compact should
tidy the metadata as it goes: nothing worth tidying in 1.0 — the free map is always coalesced,
the trim's follow-up already reseals the index at the lowest place it can sit, R31 fixes when
the quarantine is spent, the index is rewritten whole every commit, the tombstones are kept by
R32 and R33, no dictionary is ever installed, and the receipts live in the vault; the real
metadata costs were the two performance faults above, now fixed. Measured: the plan over
50,000 holes 54 ms and over 100,000 separated runs 58 ms by the reviewer; the cheap rule's
corners, the hold after a cancel, never two reclaims at once under concurrent calls, a refused
Compact letting go of the handle it opened, the union against the old implementation at scale,
a remove not reaching a clone; the race run clean (one run failed on the known flake, this time
`TestStagedCopyUnlocksPurgeNothing` with "ceremony.in_progress" and "locked: exit", the third
test name it has worn, and passed on the rerun). An outside read-only audit of the Go diff
(Codex, gpt-6-astra, the standing rule for backend changes) found four things, all real and
fixed before the commit: Compact measured the drive's room before it held the archive's turn,
so an add queued ahead of it could grow the need past what was measured (the need and the room
are measured again under the turn, before the temp file); a plan triggered by an open or a
reader's close while an add's transaction was open counted the appended, uncommitted bytes as
an unused tail, since a transaction grows the file at once while the index still describes the
committed files (the snapshot now uses the committed size); a whole plan that said nothing comes
back while a reader pinned the tail stayed the refusal of `ReclaimSpace` after that reader
closed, since only the last reader's close planned again (a cached zero is made again before it
refuses); and the user's run's bound was read as none when the first whole plan promised a tail
with nothing to move, so a reader's release could let the run go on unbounded (a bound set is
kept apart from its value; the share guard had still capped such a run at four times what
came back). Left: a refusal of Compact on its own turn reaches the page as the code alone, since
`OpView` carries no figures, so the dialog's "Only 11 GB is free" line is said only by the
first check; `firstFitBefore` still scans holes
from the lowest, so a layout of many small holes below large files is quadratic in the step; the
estimate's bounds (1,024 steps, 2^20 visits) are unchanged, so the every-tenth layout stays
"not whole" (raising the visit bound to about 2^23 would likely complete it in a few hundred
ms, the owner's call); the background plan uses the rule's 64 MiB budget while the user's run
plans with its own, so the shown figure can differ a little from what the run does.

**Where the archive says what a reclaim would give back** (ruled 2026-11-04 from a design study
of five placements mocked on the real pages and judged; built the same day). The user wanted a
concise bar-style indicator taken in at one look, certainly in Details, perhaps in the Archives
list, the selected archive's panel or the archive page's foot. Ruled, the judge's pick: the
Details dialog's "Unused space" block above the IDs — the `SpaceBar` (8 px: archive data in the
strong stroke, what a run gives back in the accent with a 3 px minimum, what only Compact
reaches as accent stripes, drawn only at 64 MiB or more and folded into the accent below; a 1 px
gap of the ground between segments; aria-hidden, the words carrying it; no width animation; never
red; under forced colours an empty Canvas track in a CanvasText frame with Highlight fills),
the unused share at the right, one line of words, a legend of the segments present, then
*Reclaim space* and *Compact…* as standard buttons with their hints beside them — *Close*
keeping the dialog's accent and Enter (Enter must never start an 11 GB run); the archive page's
pane, where the "Unused space" fact grows a 4 px bar under its figure, the share at its right,
and a *Reclaim space* link (title "Moves about 11 GB inside the file") when a run would give
back 64 MiB or more and the figure is whole, "(Compact to reclaim)" when only Compact reaches
it, "Reclaiming · 1.1 GB back so far" during a run, and the link with the title "Moves files
inside the archive until no more space comes back" and a plain-track bar while the figure is
not whole; below today's floor the row keeps its figure alone, no bar and no link — hidden,
never greyed (the user first asked for a greyed control there and withdrew it the same day: the
pane's frame must look the same whenever nothing can be given back); and the Archives page's
bottom panel, whose open facts reuse the row and whose collapsed line says "2.9 GB reclaimable"
or "Reclaiming space". Not built: a chip in the list row (noise beside Open and Missing, and a
closed archive has no figure), a segment in the foot (3.8 device pixels at 6 %, a dot beside the
lock indicator, a second bar beside the running line) and an InfoBar (loud, repeating the pane,
back every session). The words: "6 % unused"; "2.9 GB unused of 48 GB · Reclaim space gives all
of it back"; "3.1 GB unused of 8.3 GB · Reclaim space gives back 1.2 GB; only Compact reaches the
rest"; "No unused space worth reclaiming · 48 GB"; "Open the archive to see its unused space.";
the legend "Archive data" · "Reclaim gives back" · "Only Compact reaches" ("Unused" for the
unsplit segment of a figure not whole); the hints "Moves about 11 GB inside the file. Adding and
extracting wait until it ends; you can cancel it." and "Rewrites the whole file; needs about
45 GB free on D:" (the figure the core gives; "up to 48 GB" for a closed archive, the file's size
bounding the need); the refusal "Only 11 GB is free on D: and Compact needs about 45 GB. Make
room on the drive, then try again."; the run line "Reclaiming space · 4.5 GB of 11 GB moved ·
1.1 GB back so far"; the foot's "Reclaimed 2.9 GB in Photos 2024", "Stopped reclaiming space in
Photos 2024 · 1.1 GB given back" and "Reclaimed no space in Photos 2024: the files that remain
cannot move lower"; never "free" for the space inside the file. *Compact…* is greyed on the bar,
in the menus and in the block while a reclaim runs; *Delete archive…* stays live and stops the
run first, by the earlier ruling; *Reclaim space* is not greyed while changes are off (the
Tampered freeze is the vault file's, and the core does not refuse a reclaim), on every page
alike. Measured in the mock by the builder (144 shots) and the reviewer at 1086 × 694 and
866 × 554, light, dark and both contrast palettes: the words 6.2:1 or better, the accent fill
3.67:1 (light) and 4.72:1 (dark) against the archive-data segment; nothing overflows. Left: Enter
does nothing in Details, as before (a Dialog change if wanted); the 4 px row's plain track for a
figure not whole is faint, for the user's eye; Details opened while a compaction holds an open
archive with no figure kept says "Open the archive to see its unused space."

**The rail's busy mark is a plain spinner** (2026-11-04, the user's first look at bd07f6b in the real
window: everything else right, but the two rings in the rail — beside *Archives* and in the busy
archive's row — looked odd, a C-shaped arc rather than a whole circle, and the user wanted a
plain spinner, no progress, turning more slowly, in a style that looks right). The cause: the
14 px ring was a conic gradient filled to the percentage and cut to a ring by a radial mask,
whose edges do not come out clean at 125 %, over a track in the stroke token that all but
vanishes on the rail's ground (1.0 to 1.3:1 measured), so only the arc showed. Three styles were
mocked on the real page as frame strips: an SVG quarter arc turning over a neutral track, the
WinUI indeterminate ring's breathing arc without a track, and the conic approach repaired; the
designer picked the breathing arc, the review found it faster, not slower (its ends sweep at up
to 2.8 and 3.6 turns a second at their peak against the old ring's steady one, and it never
closes into a circle, a 40° dash at its shortest), and the repair ruled the plain ring. Built:
an SVG circle of radius 6 in a 16 px box with a 2 px stroke and round ends — the arc 22/100 of
the circle, about 100° with its caps, in the accent, turning at a steady pace once every 1.8 s
(the head at 0.56 turns a second) over a whole circle in a pale tint of the accent (1.35 to
1.38:1 in light and 1.7:1 in dark, enough to draw the circle under the arc without reading as a
second ink; a GrayText track outweighed the arc under forced colours, so there the arc stands
alone, Highlight, HighlightText while hovering); the compact rail's 10 px mark the same at
radius 4.25 and a 1.5 px stroke. It is the one busy mark everywhere: the *Archives* item's mark
while anything runs (the accent dot and the ring filled to the percentage are retired), the busy
archive's row in place of its close button, and the compact mark; every spinner in phase
(`inPhase` anchors each `rail-spin` animation to the document timeline's origin, now through the
SVG subtree, measured within 7 of 765 between two rows); a still quarter from twelve o'clock
under reduced motion; the three marks on one vertical line (they stood 6 px apart). Gone with the
fill: `--pct` and its registered property, the conic and mask rules, `railMark`'s ring and dot
branches (now busy or not) and the rows' ring field; the pending ring's own turn is untouched.
Measured in the mock at 125 %: a whole circle, outer 16.3 to 18.5 device px against the nominal
17.5, the stroke about 2.5; the arc 3.7:1 on the item's fill and 4.3:1 on the ground in light,
6.6 to 7.9:1 in dark, 14 to 15:1 under both palettes; 1472 frontend tests (two percentage tests
merged into the spinner's), the repo tour. For the user's eye in the real window: whether the
1.8 s turn reads as calm and the tinted track as a whole circle; two adds at once, the three
marks turning as one on one line; the compact rail's 10 px ring off the *Archives* icon's corner. Seen the same day: right, but
1.8 s a turn read as a touch slow; ruled 1.4 s (the old ring's 1 s was too fast).

**Three test flakes in the core's package, found and fixed** (2026-11-04; the user: "do this task
here"). The first, seen five times in a day across normal and race runs under three test names
(`TestDiscardRecordsAndLockTriggerDropTheHandle`, `TestMergeOfAForgottenRecordIsAnExplicitRestore`,
`TestStagedCopyUnlocksPurgeNothing`), always an inspect refused with `ceremony.in_progress` and
the fake's "locked: exit", never on a rerun. The cause, proved by holding the window open with a
temporary sleep in `ceremony.run` (twelve tests then failed on the unfixed tree, every one at its
reported line; all passed with the fix): a ceremony's flow publishes its own last step from
inside the flow — the records ceremony's `StepRecords`, the unlock's `StepDone`, the reveal's
recovery URL, create's, import's and verify's `StepDone` — before it returns, and only then do its
deferred closes run and `finish` clear the installed ceremony; the tests' recorder returned on
that first event, so the test's next gated call reached the core while the ceremony was still
installed, in a window the size of a keystore close and a staged file's removal on Windows,
stretched now and then by the antivirus. Nothing crossed a test boundary; "locked: exit" was the
failing test's own cleanup closing the core. Fixed in the tests alone: after an ending step the
recorder waits on that ceremony's own done channel, bounded at five seconds, only while the
installed ceremony is still the one the event named (its kind and sequence); never on a failed
step, since a parked ceremony stays installed until it is cancelled. The second, older: tests
that build a core by hand left their data folder to the test runner's own removal, which does
not wait for the antivirus's stray copy of a deleted file ("the directory is not empty");
their shared helper and the ten tests that call `New` themselves now register the harness's
own `removeTempDirs`, which waits it out (a 300-run stress of the three worst went from two or
three failures to none). The third, found while verifying under twenty race runs: the sort
test's "modified" order expected the twelve adds to land within one wall-clock second, since a
file's `modified_at` is the time it was added, not the source file's; an archive-package clock
hook in the shape of the keystore's (nil outside tests, returning its restore) now gives each
add its own second, and the test says what the field is. Measured: twenty race runs and twenty
plain runs of the package clean after the first fix; the second verified by the stress; the
third by a hundred race runs of the test; the race detector never reported a data race in any
of it; an outside read-only audit of the diff (Codex, gpt-6-astra) found nothing: the recorder
releases both mutexes before it waits, every terminal flow closes the done channel through
`run`'s deferred close, parked failures are excluded, the hook restores exactly what it
replaced and has no caller outside tests. Left: the page receives `StepRecords` or `StepDone` a few milliseconds before the ceremony
clears, so a user's gated call in that window would be refused — only a human could not act
that fast, and `IncomingRecords`, which the merge dialog calls on its own, is not gated — the
core's event order is unchanged; if ever it must be guaranteed, `finish` becomes the only
sender of a final step. Also: a twenty-run race pass of the package takes about fourteen
minutes, past `go test`'s ten-minute default, so it needs `-timeout=40m`.

## 2026-11-06 — Add an unlock method, after the first real-key pass

The owner began the VMK real-key pass on a real YubiKey, the vault's password with every YubiKey
on, and came back from *Add an unlock method…* with four findings: with a YubiKey already in,
*Use recovery key instead* was never shown; where it was shown it did not read as a button, "not
even a supporting one"; a YubiKey whose serial was already one of the vault's was refused only
at the very end; and the list carried a *Password* entry that could not be pressed. Reading the
code for them found two more. Three read-only walks (the core's state machine, the page, the
record) confirmed each with file and line before anything was built. Ruled the same day:

- **A YubiKey that already unlocks the vault is refused on insertion, as a wait.** Before, an
  enrolment's second half compared nothing until `AddSlot`: the proving YubiKey put back as the
  new one was asked its PIN and a touch, and only then did the keystore's `ErrDuplicate` end the
  ceremony as "Could not continue" with *Start again* — which is the proof again. Worse, and
  never seen: the comparison is by public key alone, so a YubiKey whose vault key is not a
  usable 9d key (9d unusable while a key Enfold generated in a retired PIV slot is the unlock
  method, or a usable 9d that belongs elsewhere) was given a second key and enrolled twice, a
  slot on the card spent. Now the card opened to be enrolled is read first (`Keys`: no PIN, no
  touch) and held from that read to the enrolment; when any key on it, in any slot, usable or
  not, is the public key of any hardware record of the file, nothing is asked of it — no PIN,
  no management key, no generated key, no touch — and the ceremony waits for it to leave: the
  swap's step with `RemoveLabel` naming that unlock method and `vault.duplicate_slot` as a note,
  the way the waits carry `token.no_card`. The proving YubiKey left in is only the first case
  of the same rule, and keeps its own words and no note; the rule also covers the same YubiKey
  put back, another YubiKey of the vault (named in its turn if swapped in through the same
  port), and a proof by recovery key with one of the vault's YubiKeys in the reader, which
  before went straight to its PIN. The wait ends by itself, runs under the second half's one
  deadline so that it never lengthens that half, and is ended by *Cancel* or a lock. No step,
  type or binding was added; `ErrDuplicate` stays as the backstop.
- **The switch through the whole proof**, widening 2026-10-27's "under the opening wait and at
  *No match*" and overturning, for this act, 2026-10-17's "a dialog offers no recovery key" at
  the last try. Where the YubiKey's way waits on the user, *Use recovery key instead* stands:
  the wait for a YubiKey of the vault, the PIN's form, alone or with the vault's password,
  after a wrong PIN too, the vault's password asked alone after a wrong one (never on the
  prompt the merged form answers by itself), and *No match* as before. On the last try the
  attention bar carries it as the lock screen's does — a small standard *Use recovery key*
  inside the bar, whose sentence names the way out ("…; your recovery key can prove it is you
  instead.") — and it is not drawn twice. A blocked PIN in the proof offers it too: *Use
  recovery key* in the foot beside *Cancel*, the bar saying "It will not accept a PIN until it
  is reset; your recovery key can prove it is you instead." (the lock screen's "still opens the
  vault" would be false of a vault already open). The accent stays on *Use recovery key* at
  *No match*, and Blocked has it likewise: neither view has a *Continue* (the owner, asked).
  There the button takes the focus and the blocked PIN is announced, as on the lock screen.
  Never while the YubiKey is read, with two in, at the touch or the derivation, in the second
  half, or for another act; `offersRecoverySwitch` keeps its meaning and one pure rule,
  `recoverySwitchAt`, says where. The recovery proof's note no longer says "since no YubiKey
  of this vault is at hand", which the switch under a PIN's form made false: "Your recovery
  key proves it is you instead of a YubiKey. The new YubiKey comes next."
- **In a dialog the switch is a button**, overturning there the Controls rule that this command
  is a subtle one: alone under a caption a borderless button read as a line of text. A standard
  button at the default height, start-aligned, the recovery key's glyph before its label, the
  last thing in its view one `--s4` under what precedes it, on the insert view, the PIN's and
  the password's alike; the accent stays with *Continue*. The lock screen keeps its subtle
  button, where it stands in a row of buttons: one command drawn two ways, knowingly, until
  the owner says otherwise.
- **The second half asks the new YubiKey for its PIN alone.** The page drew the merged form
  there — the PIN and "The vault's password" — though the core never asks that password (the
  new YubiKey inherits the vault's switch and is wrapped from the kept K_P), refused *Continue*
  until something was typed in it, and dropped what was typed. It came and went with timing:
  the form forgot that the password had gone out whenever a poll saw the reader empty between
  the halves, which pulling the proving YubiKey nearly always causes. `mergesPassword` is now
  false in the second half whatever came before, the lead reads "Type the new YubiKey's PIN",
  and the chip names it.
- **No *Password* in the list where none can be added**: on a vault with a YubiKey the list
  holds the YubiKey and another recovery key; a remembered choice of *Password* falls back to
  the YubiKey. The name field reads "Name this YubiKey", never a bare "key".
- **The one height** of a dialog's ceremony rose from 356 to 376 px (the box from 519 to 539):
  the last try's bar, carrying its button, wraps its sentence to three lines over the merged
  form. The import's proof shares the height and grows with it.

**The outside audit, three passes** (Codex, gpt-6-astra, read-only, before the commit, as every
change to the core now has). The first pass found two things in the refusal's wait. Its re-probe of
the reader went through the ordinary open, whose exhausted busy retries park the ceremony: a
program taking the reader for two seconds turned the promised wait into a dead end only
*Cancel* left. The probe now never parks — a card another program holds is a poll that told
nothing, the note standing; a device that cannot be read ends the wait and is met by the
enrolment as any inserted device is. And the early check matched the active unlock methods
while `AddSlot` refuses a public key held by any non-empty hardware record, a retired one
included (FORMAT §6's state 2: nothing in 1.0 writes one, the reader accepts it): the check
now reads `HardwareRecords`, beside `Slots`, so that it and the backstop refuse the same
YubiKeys, and the first way in of an adopted backup (an import, *Finish setting up*) excludes
its file's records the same way. Where that last case would show on the lock screen, which has
no view for it, the generic swap's words stand — false there, and unreachable with any file
1.0 writes; left.

**A double close, older than this change.** The new test of the switch — the page cancels a
proof and begins the recovery-key one the moment the cancelled one ends — failed twice in a
hundred runs at the password asked alone. After a wrong password the attempt gives the card
back before it asks again, since the retry re-derives from the kept touch; every caller of the
agreement (the lock screen's unlock, the Vault page's proofs, the import's) kept its own
reference to that card and closed it once more, with a needless Releasing step: on the right
password after a wrong one, always, and on a cancel whenever the attempt's own end won the
race against the ceremony's. On a YubiKey the second close does nothing (`Card.Close` is
idempotent); the fakes counted it. The card now comes back with the answer: `await` returns
the card the attempt still holds — none after the early release, none when disowned — and each
caller closes that and nothing else; and an attempt its owner's cancel ended is disowned by
the same handover whichever side saw the cancel first, so a cancel, a lock or the deadline at
that prompt always ends as the pending touch (§2.2). Two things the fix brought to light and
mended: after a retried password the enrolment's swap no longer forgot which YubiKey had
proved, and an adopted attempt's card is read under the lock. Three hundred runs of the
failing case, a hundred of the whole test and forty under the race detector: none failed.

The audit's second pass, on that repair, found what the repair had opened: the handover on a
cancel also cleared the ceremony's reference to its attempt, so a ceremony that had *adopted* a
pending touch and was cancelled before it began to wait found no attempt and started a second
agreement on the keystore handle the first was closing. Ownership and the reference are now
two things: a disowning clears the ownership alone, and only the wait clears the reference, so
whoever adopted an attempt waits for that attempt, is told it is the pending touch's again,
and touches neither its handle nor its card. A test holds the adopter in that window — a
cancel, a lock, the kept touch's deadline, on the lock screen and on the Vault page — and
fails six times in six without the fix. The same pass had an import's staged copy outlive a
cancel at the new YubiKey's PIN until the next start swept it, since the proof's attempt, which
holds the card and not the file, tried the removal while the import still held the file open:
the copy is now removed by whoever closes its handle, after the close. A third pass, on that
repair alone, found nothing in the core and one hazard in the tests' own hook — a plain
variable that a failing test could take away while an attempt still read it — which is now
loaded atomically.

Left, each a question the walks or the reviews raised and the owner has not ruled: a vault
with a standalone password and no YubiKey still learns that a YubiKey cannot join it only at
`AddSlot` (`vault.slot_policy`), after the PIN, perhaps a key generated on the card, and the
touch — the mirror of the dead end closed here. The owner asked for a dedicated upgrade flow,
and for its reverse, the last YubiKey traded for a password, with ample warning either way;
both are designed and judged (three designs, an analysis of what one commit can do, three
critiques; the study with the session's notes) and nothing is built until the owner rules. A
device without PIV, or a card held busy, in the second half is a failure where it could be a
wait (the owner: the next round); a deadline ends a ceremony as a cancel does; the focus still
falls to the body when the PIN's view leaves for a view with neither a field nor a way out in
the foot; the first swap shows for one event when the proving YubiKey is already out; under
the merged form the switch stands 41 px below the password field, since the field's reserved
error line comes first; a YubiKey found blocked on insertion passes through a Releasing step
it does not need (no warning can come of it on a real YubiKey); the comments on the pending
touch that feed the bindings still say its key call "is still answering", loose since the
early release, and wait for the next change that regenerates them.

Also: the checklist for the real-key pass asked the owner to "add the test key again", which is
exactly what the vault refuses, and a vault keeps two unlock methods, one of them a recovery
key; with one physical YubiKey the lost-key scenario is a second recovery key, an unlock by
recovery key, a re-keying removal of the YubiKey, and the YubiKey added back.

## 2026-11-07 — Switch to a YubiKey: a password vault gains a YubiKey in one commit

The mirror of the dead end closed the day before: a vault whose unlock methods are a standalone
password and a recovery key could not gain a YubiKey — DESIGN §5's rule that a standalone
password never stands beside a hardware slot, refused by the keystore as `ErrPolicy` — and the
page learned it only at `AddSlot`, after the new YubiKey's PIN, perhaps a key generated on the
card, and its touch. DESIGN had said what should happen instead: carry the passphrase over as
the password asked with every YubiKey, OR becomes AND, nothing destroyed in silence. The owner
asked for a dedicated upgrade flow, then for its reverse too — the last YubiKey given up for a
password — with ample notice and warning either way; a read-only study followed (an analysis
of what the keystore can commit, three designs of both directions from three stances, a judge,
three critics, a second judging), kept with the session's notes, and the owner ruled on it:

- **Build the upgrade for 1.0; the downgrade gets today's acts with their words and one warning
  repaired (the study's option A), its own flow later.** Its usefulness is doubtful, and a user
  who lost the YubiKey is usually better served by a new one, which today's chain offers.
- **The verb is *Switch*.** *Switch to a YubiKey…* on the password's card (and *Switch to a
  password…* when the day comes), not the judge's *Replace with…*: *Replace* already names two
  other acts on the page, and the upgrade keeps the password rather than replacing it.
- **The password always goes on.** No "No password" answer: a vault whose every slot is hybrid
  would turn into one classical slot that a harvested file opens; *Turn off…* afterwards stays
  the deliberate act for that.
- **No backup in either flow, and the backup tick unticked everywhere.** The study carried the
  house's "Export a backup afterwards"; the owner struck it: a local backup is a marginal feature
  for most users and, ticked by default, adds confusion and copies of the key material (what may
  matter is a cloud backup or sync, later). For consistency every act that offers the tick —
  *Turn on…*, the re-keying removal, *Replace recovery keys…* and the rest — now opens with it
  unticked; the tick itself stays.
- The judge's other defaults stand: the same words by default, typed once as the proof; the
  re-key by *Turn on…*'s question, re-keying by default; a tick inside the one attention bar, "I
  know where this vault's recovery key is kept.", unticked each time, gating the primary — the
  one mistake that costs access; the recovery-key proof widened to this act when a new password
  is chosen (the old one forgotten is not a dead end) and refused with the same words (those are
  what is carried over); attention for a weaker guarantee, danger only for a failure.

**What was built.** In the keystore, `CanTradePassword` ranks its refusals (not a password vault,
no recovery key, a second password) with no key derived, and `TradePasswordForToken` is one
commit over the final slot set: the standalone slot removed, the hardware slot added wrapped from
the new K_P, the header with the switch on and a fresh `entangle_salt`, the kind-2 record written
— through the writes `Turn on…` and a re-key already make — with the invariant checked over
that set before any Argon2id runs, so no refusal follows a derivation; a vault whose switch had
been left on with no YubiKey gets its old K_P replaced; a crash at any write leaves the old vault
or the new. Option A's half: a standalone password added to a vault with no hardware slot zeroes
the header and drops the kind-2 record in the same commit, so the switch never outlives the last
YubiKey. In the core, `BeginSwitchToToken` runs the act as a ceremony of its own kind: the proof
with the password — the typed words kept, in ordinary memory, zeroed on every way out, only when
they are to be carried over — or, with a new password, with the password or a recovery key; then
the new password, typed twice, before any card; then the enrolment's second half as it is (the
swap, the new YubiKey's PIN alone, the touch, the day before's wait for a YubiKey that already
unlocks a vault); then the trade through the one landing every slot-region change takes, with
the retiring commit after it. Every vault-side rule is decided from the unlocked keystore before
the ceremony begins and again after the proof, and `BeginEnroll` of a YubiKey on a password vault
is refused before any card is opened: nothing is written to a YubiKey that the vault will refuse.
A blocked PIN, a full card, an unusable key or a failed proof in the second half parks on a
prompt of its own, which the page answers with *Use another YubiKey*: the refused card is waited
out by its serial and the next one goes through; a key Enfold generated in this unlock is reused
when the same card comes back — in any enrolment, until a record holds it or the vault locks —
and every end after a key was made says that the YubiKey keeps it. On the page: the command on
the password's card with its greyed reasons in order, hidden on any other vault; *Add an unlock
method…* with YubiKey chosen on a password vault says why and points to it, the name carried
over; the password's greyed *Remove…* names it; the row *Password with every YubiKey* says its
four no-YubiKey states instead of describing a YubiKey the vault does not have; the form
*Switch to a YubiKey?* as the study drew it, less the backup; the ceremony's halves and ends
(*Switched to a YubiKey*, *…and vault re-keyed*, the next step as a small standard button:
*Change…*, *Replace recovery keys…* or *Add an unlock method…* by the case); a cancel after a
key was made stays as an end with *Close*, since it has something to say. Option A on the page:
*Add an unlock method…* with Password chosen on a vault of recovery keys alone carries the
downgrade's warning, "This password opens the vault by itself, so the vault is only as strong as
the password…", and, with the switch on, "Password with every YubiKey ends here, since the vault
has no YubiKey for it to go with."; the last YubiKey's greyed *Remove…*, the last-protector line
and the re-keying removal's end name a password as well as a YubiKey.

**The outside audit** (Codex, gpt-6-astra, read-only, twice, before the commit). It found the one
commit sound — the stand-in record gives the invariant's verdict, the salt is fresh, the old
K_P and the password record's material leave the live state, the rotation keeps the recovery
escrow and the VMK history, the same words normalise the same way — and three places where
"nothing is written to a YubiKey the vault will refuse" did not yet hold. The ordinary enrolment
of a YubiKey, and an adopted backup's first way in, decided the policy from cached facts alone,
so a cache made stale by another act could let a key be generated before `ErrPolicy`: both now
ask the handle the proof opened, before any card work. The memory of keys generated in this
unlock was a map by serial that a generation finishing under a lock could repopulate, and that an
import of another vault did not clear: it is now scoped to the vault and an unlock epoch, written
under the mutex only while the act's epoch stands, cleared at every lock and at every open of
another vault, and forgotten on every commit path. And a label past the format's 65 535 bytes, or
a slot region with no room, was refused only at the encoding, after the key and the derivation: a
preflight shared by the switch, the enrolment and the first way in now checks the label (valid
UTF-8, the house's 120 characters, the format's bytes) and the region's room on the exact
encoding before any card, and the keystore asks the same before its Argon2id; the two name
fields take 120 characters. The kept password's guarantee is now stated as it is: the retained
buffer is zeroed on every way out; the strings it arrives and travels as cannot be, as for every
password the core handles. The second pass, on those repairs, found the memory of generated keys
surviving Broken (cleared there too now, the epoch moved), a Busy detour on Reopen dropping it
for no reason (the known-vault comparison decides now), and two false refusals in the preflight
— an unnamed YubiKey measured at the longest name its serial could give, and the stand-in key's
identity counted by the duplicate rule: the longest name now only admits and the shortest only
refuses, between them the card's own name is measured once the card is read and before its PIN
or any key, and an unknown key is a size, never an identity. Left from it: on a real YubiKey a
generation whose readback fails (the card pulled at that instant) leaves a key the app never
recorded, so the next attempt generates in the next slot and the end omits the sentence about it
— the smallest fix is written with the notes (the PIV layer returning the key with the error);
the registry's 64 MiB is not measured by the preflight (tens of bytes against it); a failed
import of another vault drops this vault's memory of a generated key, which only wastes a slot;
a switch refused at that re-measure ends rather than offering another YubiKey.

**Left.** The form does not fit in one view: 777 px of body against 580 visible at the default
window and 440 at the smallest; it scrolls under its fixed foot, the bar and its tick always in
view, as no other dialog of the house does at the default window — the owner decides whether to
trim it (the info line folded into *How this works*, the name field out) or to let it stand. A
ceremony dialog that mounts straight onto a typed prompt can take the focus from the field and
mark it required (a house race, older than this act; the real core's events land apart). *Turn
on…* on a vault with a standalone password and no YubiKey is still accepted by the core, which
is how the switch-on-with-no-YubiKey state is made; the page greys it. The study's downgrade
flow, *Switch to a password…*, with its primitives (`TradeTokenForPassword`, a rotation that
turns the switch off), waits for 1.1.

## 2026-11-29 — Unlock methods after the VMK real-key pass: names, Rename…, the recovery key's proof

The owner ran the VMK real-key pass on a real YubiKey (a second recovery key, an unlock by
recovery key, a re-keying removal of the YubiKey, the YubiKey added back, the password changed,
the recovery keys replaced) and it held; what they brought back was about the unlock methods
themselves. Ruled the same day:

- **A recovery key's name is optional.** It had to be named at *Add* and could never be renamed;
  the key ID, not the name, is what tells two apart. An empty name is "Recovery key", as the
  vault's first is.
- **Rename…** on each YubiKey's and each recovery key's card (the password's has none: its name
  is fixed). A record's label lies inside the authenticated data of its wrapped VMK, so a new
  name means that record wrapped again: one commit that re-wraps it alone from its stored public
  halves, as a re-key re-wraps every record — the same VMK, generation and header, the record's
  identity, date and escrow kept, every other record byte for byte — and so an act with a proof
  like every other, without any change to the format. The form is the house's small one: the
  name selected, *Restore default* emptying the field, and an empty name meaning the default
  here as at *Add* ("Recovery key"; a YubiKey's serial's name). The serial is not kept in the
  file, so a YubiKey renamed to its default is proved with that YubiKey alone, whose serial the
  core reads from the card that proved. The end is quiet: the foot says "Renamed to …".
- **A recovery key proves every act**, widening 2026-10-27's two cases and overturning
  2026-10-17's "the dialogs offer no recovery key". The owner's complaint was that removing a
  recovery key could not be proved with one while removing a YubiKey could be proved with it;
  the main session made it one rule rather than one more case: every act of the Vault page whose
  proof would be a YubiKey's offers *Use recovery key instead*, by the placement rule the
  enrolment already had, on a vault that holds a recovery key. What a recovery key opens did not
  change: it has always opened the vault's key by itself, and so everything the vault holds.
  What changed is the app's authority, and exactly where: on a vault with one YubiKey its holder
  could already reach the rest through the cases that existed (the re-keying removal of the only
  YubiKey is proved by a recovery key, and the vault of recovery keys it leaves proves the
  others); on a vault with a second YubiKey, or a second password, they could not — there the
  app now gives them changing or turning off the password with every YubiKey without its current
  words, re-keying, replacing the recovery keys, exporting a backup and removing any unlock
  method the invariant allows. Three exceptions: the switch to a YubiKey with the same words
  (the words are what is carried over); a YubiKey renamed to its default (a recovery key has no
  serial to give); and *Show recovery key…*, which stays a YubiKey's or a password's to
  authorise — the owner's ruling of 2026-09-07, which a complaint about a removal does not
  overturn: one paper key would otherwise show every other. The owner may narrow the rest.
- **Small things.** The commands at the right of an unlock method's card fade linearly, 160 ms
  in and 220 ms out: the house's 120 ms on the entering curve was already there and read as no
  fade at all in the real window, so this one is a ruled exception to "entering eases out".
  *Add an unlock method…* always opens on its first entry, the YubiKey, not on the kind added
  last. The lock screen's recovery step lists the key IDs alone — no date, no name — several to
  a line, none broken. The records import's proof offers the recovery key as every act's does.
- **Not changed, and said:** a lock during an act's dialog (the tray's, Win+L, idle) ends the
  act with nothing changed, and *Lock now* in the foot stays under a dialog's scrim; the
  checklist's step that asked for a lock "right after a change" cannot be done by hand, the
  retiring commit running inside the ceremony before it says Done (the tests hold that window).
  The *Switch to a YubiKey?* form's scroll was accepted as built (2026-11-27).

The core's change was reviewed in the house first, on the model the owner now reserves for the
steps that must not be wrong, and then audited from outside as every change to the core is. The
house review found a race worth recording: the decision that a YubiKey's default name is proved
by that YubiKey alone was made in a pre-check that is skipped while the vault is not yet
Unlocked, so in a narrow window a recovery key could prove it and the name written would be
"YubiKey 0"; the decision is now made once, under the mutex, where the act begins. The build
also corrected the brief: a recovery record needs no escrow opened to be re-wrapped, and even
the password's record could be renamed — it is refused by ruling, not by necessity.

The outside audit (Codex, gpt-6-astra, twice) found the rename's commit and wrap sound and one
older gap that the widened proof made matter: a showing checked for a protector, released the
mutex, and only then began — had the vault's last YubiKey been removed in between, the core
would by itself have fallen back to a recovery key's proof, and one recovery key would have
shown another. The rule that must not fail now has two locks: the showing's proof is a
protector's alone, refused before any digits are asked where none exists, and the escrow is
opened only for a handle that an active YubiKey's or password's record opened. Every act's
other security pre-checks were swept the same way and re-decided inside the act from the
handle that proved (a replacement on a vault of recovery keys alone was the one more found).
A typed recovery key is now parsed into one buffer its ceremony owns and erased before every
retry and on every way out, at the lock screen as in an act's proof; it was never erased. And
the record's first account of the widening — that a recovery key's holder "could already reach
every act" — was wrong in both directions before it was right, and now says the above.

Left: the recovery keys the app itself generates (at *Add* and at a vault's creation) are not
zeroed after they are shown, so SCOPE's sentence on secret buffers is wider than the code; an
import's and a creation's "a vault is already here" are decided before the ceremony's own hold
of the mutex; a showing whose key is renamed in the instant before it begins shows the old
name.

The audit's second pass confirmed those repairs and, in the same sweep, named two older gaps of
the same family that this change does not close and the next one does: an import or a creation
begun while another finishes can install over the vault that one made, its "a vault is already
here" having been decided before the ceremony's hold (the replaced file is kept, as every
replaced vault is); and a removal that asked for a backup can land after the recovery key its
backup needed was removed by an act in between. Neither is reachable from the page, which runs
one act at a time; both are the core's to refuse.

## 2026-11-30 — The core's gates decide under the hold that acts

The outside audit of the unlock-methods change named two older gaps of one family, and the
review of their repair found a third: a refusal decided under one hold of the core's mutex and
acted on under a later one, with nothing decided again in between. None is reachable from the
page, which runs one act at a time; all three are the core's to refuse.

- **An import or a creation no longer installs over a vault that arrived meanwhile.** Each now
  decides every refusal from one function at its first gate and again under the hold that
  creates its ceremony (an import's "a vault is already here" without the replace consent; a
  creation's kept vault, its damaged file's own place and its open archives), and the install
  itself refuses an existing file it has no consent to replace, before anything is closed or
  retired.
- **An act that takes a backup decides its recovery key again from the handle that proved.** A
  removal that asked for a backup could land after the recovery key that backup needs had been
  removed by an act in between, leaving a vault with no recovery key and no backup; the
  removal, the re-key, and the password's switch-on and change now refuse it first in their
  bodies, before anything is asked or written.
- **Opening or reopening a vault file decides again under the hold that writes.** An open
  racing an unlock could set Locked beneath a live session.

The audit of this repair (Codex, gpt-6-astra) confirmed the three and found no new false
refusal, then listed five more of the same family, all older, all left for one designed change
rather than five patches — the vault's selection wants a revision that every delayed result is
checked against: a creation without consent can still overwrite a file another process writes
between its last look and its rename (exclusive placement would close it); a failed reopen can
publish its stale failure over a replacement that completed at the same path; a lock's
deferred refresh can write the old vault's facts over a newly selected one; the selection saved
to settings can fall behind the selection in memory; and a vault lost while archives were open
leaves a state from which an import or a selection is not held back by those archives.

## 2026-12-05 — Plain words: ten rules for what a screen says, one 'i', and what is never hidden

The owner, after the VMK pass in the real window (2026-11-29): the explanations on the screens are
too long and too complex; keep them concise and necessary, or put the rest behind a "?" or an
"i". A read-only study answered it the same day — an inventory of every surface's words (85
surfaces, 6,363 words), two designs written apart (one that cuts, one that tucks), a critic, and
a judge who took the second's frame with the first's cuts — and the owner ruled on its mock: the
wording is about right; the "i" as drawn there was not (2026-11-30: it must sit on the text's
line at about the text's size; one that leads a paragraph may be larger; the final one must not
look rough). Built 2026-12-04, the page only; the core is untouched.

- **The ten rules** (APP.md §6 holds them; each has its test). A dialog is a title, a body of at
  most 2 sentences and 32 words that says what changes for the user, at most one bar, the
  choices, at most one line beginning "Next:", and the buttons. Mechanism goes — who proves it,
  in what order, which write — and lives in docs/: *How this works* is gone from the seven Vault
  forms. Advice waits behind the "i". The next step stands open. A greyed command's title is
  the way alone, in at most 10 words. Budgets by surface: 60 words open on a dialog, 100 with a
  question, 30 more per further question or field group, 50 on a Done view, 14 on a row's line.
- **Never hidden.** What costs access, weakens the vault, cannot be undone or leaves a copy that
  still opens stands open every time, with its way out beside it: in the body, in the one bar,
  on the answer's second line, or in the hint under the tick that consents to it. The list is
  the study's (17 items over 111 surface states), and it is a test. An "i" may add to such a
  sentence and never hold it alone.
- **The answer carries its follow-up.** Every option of a re-key question has a second line. The
  cautious one says the re-key and what to do after it, per state, before the press — a user
  who answers "it never left my control" wrongly passes no other warning — and Done says the
  same step again as its Next line with its button, only after the cautious answer. One
  function now decides both (lib/rekey nextKey), and a test plays 100 form states to their end
  to hold the line and the Done view to each other.
- **One way to tuck: the "i"** (InfoTip.svelte). A real button after what it explains and
  outside the legend and the label, so that Narrator does not repeat it at every radio and a
  press never toggles a box; opened by a click, Enter or Space, never by hover; one paragraph of
  at most 50 words in a flyout of the popover layer, so the dialog never changes height; Esc
  closes it first; one open at a time; at most 2 on a dialog; never on the lock screen or a step
  that waits for a PIN or a touch. Its glyph by the owner's word: 14 px beside the 13 px body,
  drawn on whole pixels, its centre on the centre of the text's line (measured within half a
  pixel at 100, 125 and 150 per cent, in 72 placements), 4 px after the last word, the 24 by 24
  px press target drawn around it without widening or raising the line. For Narrator it is a
  toggletip: "About …", expanded or not, and a polite live region that receives the paragraph
  once on open.
- **In figures.** Over the 20 surfaces the study rewrote, each in its heaviest state, 2,672 words
  stood open before; the ruled tables come to 1,462 open and 577 behind an "i" or *Why?*.
- **Where the ruled words were false, the code decided.** The build was told to use the tables
  verbatim unless a line was false against the code, and to list every line it wrote itself for
  the owner's eye. The ones that matter: the Vault page's rule line is "The vault always keeps 2
  unlock methods, one without the password." — the tables' "one a recovery key" is not the
  invariant, which asks for two methods with disjoint secrets, and two YubiKeys without the
  password keep it with no recovery key; a Next line names the proof the ceremony will really
  ask (the switch with a new password asks the vault's password first, not a recovery key; *Add*
  asks a YubiKey of the vault or its password where it has one); *Turn on* and *Change* on a
  vault with no YubiKey do not speak of earlier copies opening "with a YubiKey"; a backup of
  another vault says that none of this vault's archives are in it; a count of one is singular
  everywhere. Removing the only password now draws the bar that removing the last YubiKey drew,
  and its re-keying removal ends in "add a YubiKey or a password", as the form's line says.
- **The tests are the rules.** A word-budget test ports the study's counter and holds every
  surface in every listed state (66) to its budgets; a never-hidden test holds the 111 rows, 50
  from a server render of the component and 61 through the strings the component calls, each
  with a check that the component still draws that string open; a guards test pins each of
  those 86 wires to the conditions around it — the review showed that narrowing a bar's
  condition passed every test before it existed. Hand breaks, each restored, proved all three.
- **Reviewed through three lenses**, then repaired: the words against the tables; the truth of
  each sentence against the core, read-only; the control and every screen in the browser.

Left, and said. The hint under the consent tick of *Replace this vault with a copy* now says the
kept vault "may still open with what its last change removed": the page cannot tell a clearing
owed after a removal from one owed after an enrolment, or for a remnant alone, where the plain
"still opens" was false; the exact sentence waits for a fact from the core. Narrator's reading
of the toggletip inside a modal dialog must be tried by hand (the fallback is aria-describedby
while open). The first-method cards lost their recovery-key caption in every dialog that shares
them, the creation's and the finished setup's among them, since the Next line says it; an
enrolment's Done view lost its line of steps. *Rebuild the vault* and *Replace this vault with a
copy* still scroll at 1086 by 694, as before. A *Change* begun from a removal's Next button and
answered "Only I have ever known it" ends with no Next line, the chain's last step unsaid. The
"i" beside the 16 px section head is drawn at 14 px like the others.

## 2026-12-06 — The 'i' answers the pointer, and the password with every YubiKey starts on

The owner, after the plain-words build in the real window, and on the statements of 2 December:
the 'i' sits about right, but "pointing at the i should show the tooltip directly, no click
needed; it needs a fade in and a fade out; when the mouse moves away the tooltip disappears";
the password with every YubiKey is to be "enabled by default (it can be turned off) and marked
as recommended"; the hardware slot's move to P-384 may be made now, "study the design first";
and a post-quantum hardware slot "has to wait for hardware". The page only; the core is
untouched, so no outside audit ran.

- **The 'i' is a tooltip.** This overturns 2026-12-05's "opened by a click, Enter or Space,
  never by hover", its native title and its toggletip for Narrator. The flyout shows at once
  while a mouse pointer is on the 24 by 24 px target and goes when it leaves; it fades, opacity
  only, on the linear curve of the Vault page's card commands, 160 ms in and 220 ms out (the
  curve ruled on 2026-11-29 because an eased fade "read as none at all in the real window"),
  and not at all under reduced motion. Measured in headless Edge with real pointer moves, 42
  runs over the Vault page and three dialogs at 100, 125 and 150 per cent, light and dark: no
  click, no delay, both fades linear at their durations. Nothing at rest moved: the glyph, its
  line and its target measure as they did at e01d39f at all three scales.
- **Where the owner did not speak, the lead decided, and these are for the owner's eye.** No
  delay before it shows. The flyout takes no pointer, as the app's own tooltip takes none, so
  moving onto it is leaving. A mouse press on the 'i' does nothing: it neither hides the flyout
  nor pins it. Keyboard focus shows it and blur hides it. Esc hides it and is spent there while
  the 'i' holds the focus; with the focus elsewhere Esc hides it and goes on, as past the app's
  own tooltip. A touch or a pen shows it with a tap. A dialog that opens under a resting pointer
  shows nothing until the pointer moves. For Narrator it is a real tooltip: the paragraph in a
  `role="tooltip"` element that is always in the document, the button described by it, read
  once on focus. One box at a time, an 'i''s flyout or the app's own tooltip (`lib/tip.ts`
  `claimScreen`). The flyout leaves the layer when its fade ends, and by a timer of the fade's
  own length when the fade's event comes late or never.
- **The password with every YubiKey is on by default.** Until now it was recommended for vaults
  of high value and off, on the argument that a forced, high-friction ritual gets defeated by
  short passwords (`DESIGN.md`, *Known and accepted*). What changed is the other side of that
  scale. On 2 December 2026 the Office of the National Cyber Director, NSA and CISA said that
  companies "have disclosed discoveries that impact the security of some cryptography currently
  in use", ones that "do not present an immediate and widespread threat to that cryptography";
  NSA's advisory of the same days (PP-26-4956) asks for an inventory of "elliptic curves other
  than P-384 or P-521 for ECDH or ECDSA" among the algorithms CNSA does not approve. Neither
  names an attack, a cost or a curve that fell, and nothing in this record or on a screen says
  that P-256 or a YubiKey is broken. But a copied vault file whose YubiKey slot has no password
  opens for whoever can undo that one curve, and that was accepted here as the price of a
  machine that does not exist. It is no longer only that. The password is the one defence that
  does not rest on the curve, so a new vault gets it unless its owner says no; it is still not
  forced, which is what the old argument was against.
- **What was built.** The vault's switch is chosen in four dialogs, all through one tick (the
  first-unlock-method cards: create, rebuild, finish setting up, an adopted backup); the tick
  now opens ticked (`lib/firstwayin.ts` `ENTANGLE_DEFAULT`) and only the user's own press takes
  it off, one press with nothing asked. It reads "Password with every YubiKey (recommended)",
  the setting's own name. Under it, ticked: "A recovery key never asks for it."; unticked, in
  the same place and never behind an 'i': "Without it, a YubiKey and its PIN alone open this
  vault." (it joins the never-hidden table, now 113 rows). On the Vault page the row reads
  "Off. Turning it on is recommended." where the switch is off on a vault with a YubiKey and
  *Turn on…* can be pressed. The switch to a YubiKey always keeps a password and *Add an unlock
  method* inherits the vault's switch, so neither had a default to turn.
- **The first dialog had to fit.** The window opens at 1100 by 700. With the tick on, choosing
  the YubiKey's card opened the two password fields and *Create a vault* became 700 px of
  content in a 579 px body: the Password card and the Next line fell below the fold, on the
  first screen a new user sees. Five changes, measured one by one, brought it to 552 with 27 px
  to spare, an error showing or not (*Finish setting up*: 644 to 512). The two password fields
  stand side by side over one reserved line each, so an error moves nothing (80 px). The tick's
  label is one line (20): the builder's first wording, "Also require a password with every
  YubiKey (recommended)", wrapped. The line under the tick is one line (16): "every YubiKey" in
  the label now says what its first half said. The YubiKey card's own line folds away while the
  card is open, as the Password card's always has, which also keeps "recommended" from standing
  twice in one card (16). The Next line is one line, in the grammar the adopted backup's already
  had: "Next: the YubiKey's PIN and a touch, then your recovery key, shown once." (16). These
  words are the lead's and are for the owner's eye.
- **The tour drives both.** It points at the Vault page's 'i' with a real pointer move in its
  four looks and reads the paragraph, then that the flyout is gone; and it opens *Create a
  vault*, finds the tick on, takes it off with one press, and measures that the dialog fits.
  The first form of its flyout check raced the fade's end and failed 6 runs in 15; the timer
  above and a check that polls for what the layer promises made it 20 of 20, over the builder's
  and the reviewer's runs on fresh profiles. 2,237 frontend tests (2,183 before).
- **The record.** `DESIGN.md` and `FORMAT.md` §16 say the new default and why; §16's sentence on
  Yubico's prototype was stale (its next YubiKey does ML-KEM in PIV, in public beta since
  2026-11-03, for evaluation only); `SCOPE.md`; `APP.md` §6 and §13.
- **Left.** A vault of recovery keys alone that gets its first YubiKey through *Add an unlock
  method* inherits the switch as it stands, off, and is told so only by the row afterwards: the
  core takes the switch at a create, an adopted backup and a finished setup, never at an
  enrolment, and changing that is the core's. *Rebuild* and the import of a backup still scroll
  at the first window size (by 96 and 137 px with the tick on; they scrolled before, by more).
  The pen's tap was fixed in headless Edge and has met no real pen. Rule 9 reads a group's
  second lines on the closed cards; it does not yet say how an open card's folded line is read.
- **P-384.** A read-only study ran the same day — the facts checked at their sources (NSA's
  text, Yubico's PIV table, Apple's and Android's key-agreement APIs), two maps of every place
  that knows the curve, three designs written apart, a critic, a judge, two verifiers — and its
  page asks the owner five rulings. Nothing of it is built, and nothing will be before they are
  made. What it recommends, in one line: every YubiKey slot a P-384 key made on the card, P-256
  removed rather than kept beside it, the owner's own key in 9d never touched.

## 2026-12-07 — FORMAT Revision 3: the YubiKey slot moves to P-384

The owner, on the statements of 2 December (the entry before this one): the move of the hardware
slot to P-384 "can be done now — study the design first"; a post-quantum hardware slot "has to
wait for hardware". A read-only study ran on 2026-12-06 — the facts checked at their sources, two
maps of every place that knew the curve, three designs written apart (one curve; two curves and
a move; the least change, which also argued against doing it), a critic, a judge, two verifiers —
and put five questions. The owner, 2026-12-07: "do it by the combination you named".

- **What is public, and what this is not.** NSA's advisory PP-26-4956 asks for an inventory of
  "elliptic curves other than P-384 or P-521 for ECDH or ECDSA" among what CNSA does not
  approve, and names CNSA 1.0, whose ECDH curve is P-384, as a possible interim step. No source
  says P-256 was attacked, none gives a cost, and none says how long P-384 is good for. Enfold
  moves because P-384 is the one such curve a YubiKey does in PIV (the 5 series, in 9d and
  the spare slots) and because the move is cheap before any release. P-384 is not
  post-quantum; no figure for its margin is claimed anywhere; Enfold takes the curve and not the
  suite (HKDF stays SHA-256). The password with every YubiKey, on by default since the entry
  before this one, and keeping the vault file out of public cloud storage still matter most.
- **Ruling 1: one curve.** P-256 leaves the hardware slot; nothing reads or writes it; there is
  no second curve to carry and no act that moves a vault from one to the other. `curve_id` 3,
  97-byte public halves, a 48-byte `H`; the curve follows the slot type (the new R42), checked
  before any length or point, which also closes an old leniency: a hardware record on X25519
  used to pass. `H` always goes through HKDF now, under two new labels that name the curve,
  `Enfold/v1/p384/token` and `Enfold/v1/p384/entangle`; `Enfold/v1/entangle` and `curve_id` 1
  are retired and never given another meaning. A record with a 19-byte label is 402 bytes.
- **This reopens 2026-08-30 (the curve).** P-256 was chosen so that a phone's secure hardware
  could one day hold a slot. That door closes for v1: the Secure Enclave's key agreement and
  StrongBox are P-256 only. It may not need reopening as it was: Apple's CryptoKit now lists
  `SecureEnclave.MLKEM768` and `MLKEM1024` beside `P256`, so a later iPhone or Mac slot could
  be post-quantum outright (checked 2026-12-06); StrongBox still makes P-256 keys alone.
- **What the study had wrong, and the code decided.** It said a Revision 2 vault is refused
  whole, its recovery key with it. That is true of a vault FILE that holds a P-256 record, and
  only of that. A file with no hardware record is the same bytes under both revisions: a vault
  of a password and recovery keys, and every exported backup, which carries the recovery slots
  alone. So a backup of an old vault still restores with its recovery key and gets a P-384 key
  as its first way in. That moves the slot and nothing else: the restored vault has the key
  the old file's P-256 slot wrapped, so it is re-keyed, and the old copies destroyed, if the
  move is to mean anything. The owner's own vault is a test vault and is made anew.
- **Ruling 3: which key on a YubiKey Enfold uses.** One it can adopt — generated on the
  YubiKey, P-384, touch always, PIN once or always — the first such in 9d, then 82 to 95,
  before it makes one. This reopens 2026-09-04 ("reuse across keystores is the design", then
  of a usable key in 9d alone): reuse widens to the spare slots, where a YubiKey whose 9d is
  taken now gets its key, and narrows to keys the YubiKey says it generated, since an imported
  key may be one somebody else holds. 2026-09-04's list of what is refused read "RSA, P-384";
  it reads "RSA, P-256" now. 2026-09-05's `Usable` was P-256.
- **Ruling 2, and one unlock never makes two keys.** Where no key can be adopted Enfold makes
  its own in the first empty slot — 9d, else the lowest spare — and never in an occupied one:
  no path sets `Overwrite` (2026-09-04 planned a second-confirmed overwrite in the UI; it was
  never built and now never will be). The slot is remembered, by serial and slot, BEFORE the
  GENERATE is sent and until the lock, so a YubiKey pulled mid-way, or a made key that reads
  back unusable, is met again at that slot and no second key is made. The owner's main YubiKey
  holds the owner's own P-256 key in 9d, which nothing uses or touches; it is not enrolled
  until a pass on the test YubiKey has rehearsed that shape.
- **Ruling 5: the factory management key.** A YubiKey that stores no PIN-protected management
  key was asked for a key in hex that its owner never set. Now the factory key is tried first, by
  the GENERATE itself (a refused key writes nothing, and the management key has no retry
  limit), then the user is asked. This is 2026-09-04's "if the default works, warn", built at
  last: a notice among the vault's own, "This YubiKey still has its factory management key, so
  anyone who holds this YubiKey can change what it stores. Set your own with Yubico's
  software." 2026-09-05's "`pivtool` never tries the factory key" stands: only the app does.
  Departing from the study, the notice is raised only when the act ends well with the vault
  open — a failed act enrolled nothing, and a failed creation has no vault to show it in — is
  dropped at the lock and at Broken, and is not raised for a key adopted after a lock.
- **Ruling 4, and a full YubiKey.** Two sentences are new on the PIN's step and at a refusal:
  "Enfold adds its own key to this YubiKey, and it stays there. Nothing else on it changes."
  under the PIN lead while a key will be made (a dated exception to 2026-10-17's "the PIN step
  has no line": what cannot be undone stands open), and "This YubiKey cannot make the key
  Enfold needs. Use another YubiKey." The owner then asked what a YubiKey with every slot
  taken is told, and whether Enfold should offer to delete a key "with a strong warning, or
  not at all"; and ruled: "when it is full, only tell the user and suggest Yubico
  Authenticator; no option to delete." Enfold cannot know what a key in a slot guards — the
  spare slots exist to hold old decryption keys — so no warning could say which is safe. The
  sentence names the slots, since freeing 9a, 9c or 9e helps nothing: "Every slot Enfold can
  use on this YubiKey is taken, and Enfold overwrites nothing. Use another YubiKey, or free
  slot 9d or one of 82 to 95 with Yubico Authenticator." Below firmware 5.7 a single key
  cannot be deleted by any tool, so there the sentence ends at "Use another YubiKey." (the
  lead's detail). "The YubiKey keeps a key Enfold made" is drawn in the switch alone; elsewhere
  the line on the PIN step is what told the user.
- **How it was checked.** Six build steps, text first; two security reviews by the stronger
  model, one of the derivation, the format and the keystore, one of the token, the ceremony
  and the secrets; a third reviewer who broke 23 rules by hand, one at a time, to see a test
  fail. They found: Broken kept the factory notice, which then met the next unlock whatever
  YubiKey that used; after a reset, a GENERATE could go into a slot that another program had
  meanwhile given a certificate; and writing the memory after the GENERATE instead of before
  it failed no test. All three fixed, each with the test that now fails without the fix. The
  outside audit found nothing new in the change at any severity, and one older gap that the
  change made matter, since making a key is now the common road: a GENERATE could still be
  sent after the user's Cancel, or after a lock, that landed while the management key was
  being fetched. It is closed at one commit point: the hold of the session's mutex that
  writes the memory of the slot now refuses on the act's own cancellation as well as on a
  lock, and everything that ends an act — Cancel, a deadline, every lock, the shutdown,
  Broken — ends it under that mutex, so each lands wholly before the point (nothing is sent,
  nothing remembered) or wholly after it. What is left is by design: between that hold's
  release and the card command no lock is held, since holding one would make a lock wait
  for a card; an end decided there counts as one that came during the GENERATE — the key may
  exist, a lock forgets it, and a later unlock adopts it. The outside audit's second pass
  judged that boundary sound and named one more end of the same kind, older still: the
  kept touch's five-minute deadline decided under the mutex that the act ends and cancelled
  it in a second hold, so an act could pass the commit point between the two. The cancel now
  sits in the hold that decides, with a test that fails on the old order. The same pass zeroes
  the typed management key's buffers on every return, and forgets a remembered slot that
  turns out to hold a certificate and no key, where the page used to say a key was made.
- **The vectors.** `tools/kdfvec` pins the new chain, the leading-zero `H` and a whole slot
  record with its AAD and wrapped key; the generator was run in full, the 512 MiB case
  computed, and gave the committed files byte for byte. A clean-room run — an implementer
  given §1, §2, §3 and §6 and the inputs file, and no code — reproduced 31 of 31 values, and
  had to guess in six places, each now a sentence of the text (the curve's citation; fields in
  the table's order with no padding; a hardware slot's `slot_salt` and `mlkem_ct`; that a
  string's length counts bytes; which `K_P` and which `IK` the two new vectors take).
- **What no pass has proved.** No YubiKey was opened by any step of this: every statement
  about a card rests on Yubico's pages and on fakes. The owner's pass on the test YubiKey
  comes next and its result is appended here: that a P-384 key is made where it should be and
  nothing else on the card changes (`pivtool info` prints a digest of every slot's key, before
  and after); that the agreement answers 48 bytes when `H` begins with a zero; the timings;
  whether PIN-once holds from the management key through the GENERATE to the proof; how
  Yubico Authenticator shows a key in a spare slot, which the full-YubiKey sentence leans on.
  Fakes alone cover a wrong management key, a YubiKey that refuses P-384, a made key that reads
  back unusable and a YubiKey pulled during GENERATE.
- **Left.** A PIN longer than 8 bytes still ends at "firmware is too old" (the PIN's field
  sets no limit, and the adapter maps the refusal to the wrong sentence): its own small change.
  The factory notice arrives as a red bar, as every warning of its tier does, and then stands
  amber: for the owner's eye. The vault-selection races wait as they did.

## 2026-12-10 — FORMAT Revision 3: the first pass on a YubiKey

The owner ran the pass the entry before this one asks for, on the test YubiKey (a 5C NFC,
firmware 5.7.4; slot 9d emptied beforehand; PIN, PUK and management key at their factory
values), with two vaults in data folders of their own. Every item came out as expected.

- **A key is made where it should be, and nothing else changes.** Before: every slot Enfold may
  use, empty. Creating a vault showed the line under the PIN lead, asked the PIN once and no
  management key; the log: "no PIN-protected management key; trying the factory one",
  "generated in 9d in 958ms", "the YubiKey accepted the factory management key", "the key
  proved itself" one second later, so PIN-once held from the GENERATE to the proof. After: one
  key, in 9d, P-384, PIN once, touch always, generated on the YubiKey and attested by Yubico.
  The notice about the factory management key arrived.
- **A second vault adopts it.** "token holds 9d P-384 pin=once touch=always usable=true
  adoptable=true", "reusing the key in 9d": no line under the PIN lead, no management key, no
  notice. `pivtool info` afterwards: the same key with the same digest, and the first empty
  slot still 82. Adding the same YubiKey to the first vault again, proved with the recovery
  key: "already unlocks the vault ... nothing asked of it".
- **The agreement.** `pivtool selftest`, 7 rounds and the forced one (a shared X coordinate
  beginning with 00, found after 202 draws): each 48 bytes and equal to the software's. The
  least time of the 8 was 543 ms, the touch in it, so an upper bound; the GENERATE took 958 ms.
- **An old vault file.** The owner's Revision 2 vault, started with this build: "format:
  invalid: slot_type 1 carries curve_id 1, want 3 (R42)". Refused whole, as §19 says.
- **Yubico Authenticator** shows the key as "Key without certificate loaded", ECCP384, with
  *Delete key* and *Move key* among its actions: what the full-YubiKey sentence points at
  exists there for 9d. How it lists a spare slot was not seen: none holds a key yet.
- **Not proved by this pass.** A YubiKey whose 9d is taken, where the key must go to slot 82:
  the second pass, before the owner's main YubiKey is ever enrolled. A PIN-protected and a
  typed management key. What the entry before this one lists as covered by fakes alone.
- **Seen in the window, to be changed.** The two password fields side by side are too cramped:
  two rows again, with a way to show what was typed, even where the dialog then scrolls. The
  recovery key's screen stacks its confirmations and the factory notice with no transition,
  and they push one another. The touch step's panel is shorter at a creation than at an unlock.

## 2026-12-10 — From the pass's window: two rows and an eye, and a button that says it is kept

The owner, in the real window during the pass above: "even if it needs scrolling, the two
passwords should be on two rows: two boxes in one row is too cramped; and it had better have a
button that shows the password, which can be small"; on the recovery key's screen "the two green
bars appear with no transition, and the three bars push one another: perhaps written down should
not be a bar at all but a button animation — a circle with a green tick, then the state that can
be clicked to leave; after a print or a save the same; no bars"; and "the page that waits for
the touch while a vault is created is a little short, not like the one at an unlock". The page
only; the core is untouched.

- **The password pair stands on two rows again.** This overturns the side-by-side pair of
  2026-12-06, which was made so that *Create a vault* fits the window's first size: each field
  has the card's width under its own label, 12 px apart, the rule under the first and what is
  wrong under each. The other four things of that day stay (the tick's one-line label, the one
  line under it, the YubiKey card's line folded while open, the one-line Next). So the dialog
  scrolls again at 1100 by 700: with the YubiKey's card open and the tick on, 632 px in a 579
  px body, the Password card's head and the Next line below the fold; *Finish setting up* 592,
  only its bottom inset below; *Rebuild* 755 and a backup's import 796, as they scrolled before.
- **An eye shows what was typed.** A 16 px glyph in a 24 px target inside the field's right end,
  the second ink, the accent's while shown; a real button after its field in the Tab order,
  which leaves the caret where it was. One state for the pair: either eye shows or hides both
  fields, so the two can be compared. It opens hidden every time and goes back by itself when
  the form is sent, the card or the dialog closes, the tick comes off, the window loses the
  focus or the vault locks. Only where a new password is typed twice: the first-unlock-method
  cards and the chosen pair of a ceremony (*Turn on…*, *Change…*, a password added, the switch's
  new password). A PIN, a management key, an unlock's password and the recovery key's cells get
  nothing, and were measured unchanged, box and pixel.
- **The recovery key's screen has no bars.** The owner's own idea, and the better one: being kept
  is a state of that screen's one button, not a message beside it. When a way is taken — *I
  have written it down* pressed, a save completed, *Print…* pressed — the button's label fades
  out, a tick in a circle fades in at its centre, stands for the house's one deliberate pause
  and fades into *Done*, the accent button, which closes with one click: 760 ms on the motion
  tokens (100, 140, 320, 60, 140), at a fixed size, the focus kept. It takes no press while it
  plays, and the second click of a double click counts nowhere: the review found that under
  reduced motion, where nothing plays, a double click on *I have written it down* closed the
  screen. The series of keys that replaces recovery keys plays the same into *Next recovery
  key* or *Continue*. The one fact a bar carried that is needed stands in the quiet line under
  the buttons, in place: "Saved to {path}. Keep it off this PC and out of synced folders.", a
  long path cut in the middle. A print and *written down* leave no line.
- **Nothing else lands on that screen.** The warning about the factory management key arrives
  exactly when a new vault's recovery key is shown, and stood over the foot band among the
  bars. A notice raised while the recovery key's screen is up is now held and shown on the page
  when the screen closes, in the order it came; an error of the screen's own acts still shows.
- **Left: the touch step.** Measured, the panel is the same 342 px at an unlock and at a
  creation. Two things differ above it: an unlock draws its step line with three discs, a
  creation keeps that line empty (2026-10-17: only an unlock has fixed steps); and a creation
  begun at the first run stands under the 128 px mark's room, 56 px lower than an unlock under
  the 96 (ruled 2026-11-02 with "if the effect is bad we will see"). Which of the two the owner
  saw is asked before anything is moved.
- **For the owner's ear and eye.** The eye is named by what a press does and is also a toggle
  button, which Narrator may say twice over. Headless Edge cannot lose the window's focus, so
  the eye going back on Alt+Tab was shown only with the event. 2,402 frontend tests.

## 2026-12-10 — A creation's green views at an unlock's height; the cards lose the name field

The owner, on the measurements of the entry before this one: "it is the overall position that
is low: change it as you proposed"; and of the optional field *Name this YubiKey* in the
first-unlock-method cards: "the naming can be left for later, when the user needs it and
renames, because mostly it is not needed — so remove it." The page only.

- **The green views of a ceremony begun at the first run stand where an unlock's stand.** Since
  2026-11-02 such a ceremony keeps the first run's 128 px mark through all its steps (the
  owner's option 3 then, "if the effect is bad we will see"), which put its touch 56 px lower
  than an unlock's. The mark is not drawn on the green ground, so there its room is the 96's
  (`markRoom` in lib/lockscreen.ts; `markAfter`, which mark the sequence began under, is as it
  was), and the grey steps keep the 128 in one box as ruled. Measured with live ceremonies in
  the mock, at 1086 by 694 and 866 by 554, at 100, 125 and 150 per cent, light and dark: the
  rings' centre and the title's top at the touch of a creation — finished, cancelled or failed
  — a restore, a finished setup and a rebuild equal an unlock's to 0.00 px; over every frame
  of the turns, never the 96 drawn on a grey step, never the 128 over green content, never
  green content at the old height. The frame in which the room turns is a cut, not a fade: the
  leaving view and, into the green, the panel's fill go at once, and the panel's height does
  not ease there (the review found the eased height flashing the scrollbar for a fifth of a
  second at the smallest window). At that window the green views no longer scroll (by 40
  before). A creation still draws no step line (2026-10-17).
- **The cards ask no name.** *Name this YubiKey* leaves the YubiKey's card in *Create a vault*,
  *Finish setting up*, a backup's import and *Rebuild*: the core names the key by its serial
  when the label is empty, and *Rename…* on the Vault page gives another. The Vault page's own
  *Add an unlock method* keeps its name field, where a second YubiKey is told apart by it.
- **So the first dialog fits again, on two rows.** *Create a vault* with the YubiKey's card
  open and the tick on is 564 px in a 579 px body at rest (632 with the field), and the tour
  holds it to that. An error still scrolls it, by 13 px with one and 41 with one under each
  field; *Finish setting up* is 1 px over only with an error under each field; *Rebuild* and
  a backup's import still scroll with the tick on (by 108 and 149, 68 less than before).
  No spacing and no word was changed for those: the owner said the dialog may scroll.
- **For the owner's eye.** The cut into and out of the green, in the real window. 2,412
  frontend tests.

## 2026-12-10 — Small things left over: a PIN that is not one, a cancel that is one, a first YubiKey

The owner: "handle those small fixes first". Four, each left by an earlier entry.

- **A PIN that cannot be one is never called old firmware.** The P-384 study found that the
  adapter mapped two of the card layer's own refusals, a bad argument and a slot outside 9d and
  82 to 95, to the sentence about firmware older than 5.3. Neither is the user's to fix: both
  now pass through and end as the core's internal failure, logged; the firmware sentence
  stays for the one road that is true. The page already stopped a PIN over 8 bytes on every
  road a PIN is typed — the lock screen and the ceremony's dialog, Enter, a click, a paste, a
  retry, a second PIN of one act — with the field's rule turning red in place; that is pinned
  by tests now, 66 tries in the mock with nothing sent. Two things were weighed and not done.
  The field does not cut a ninth character: a masked field that drops one silently sends a
  PIN the user did not type and spends a try on it. And no minimum is measured: the card layer
  states none, and 2026-09 ruled that an existing PIN is never judged for being short.
- **After a Cancel nothing more is asked of the YubiKey.** Between the key and its proof the
  enrolment now looks, by the ceremony's own check, whether the act was cancelled or locked:
  an act ended during the GENERATE used to start the proof's agreement, and the YubiKey
  blinked for a touch nobody would give. The made key is remembered or forgotten as the commit
  point's rules say; the tests count the card's agreements, on the three management-key roads
  and for an adopted key, for a Cancel and for a lock. A Cancel that lands after that look and
  before the proof starts is a cancel during the proof, as it always was.
- **A vault with no YubiKey says so before its first.** The password with every YubiKey is on
  where a vault's first unlock method is chosen, but a vault of recovery keys alone, its
  switch off, takes its first YubiKey through *Add an unlock method* with the switch as it
  stands: the core reads the switch at a creation, an adopted backup and a finished setup,
  never at an enrolment, and that is not changed here. The form now says it, open, where its
  note on an inherited password goes, only in that state: "This YubiKey and its PIN alone will
  open the vault. To ask for a password too, turn on Password with every YubiKey first."
- **The mock** names a new vault's YubiKey by its serial when no name is given, as the core
  does, and lands the vault with its own unlock methods instead of canned ones.
- **Not small, so not here.** *Rebuild* and a backup's import still scroll at the window's first
  size, which spacing cannot cure. The core taking the switch at a first enrolment is a change
  of the core's contract with its own review. The outside audit of the two core changes
  found no defect. 2,424 frontend tests.

## 2026-12-10 — The second hardware pass: an occupied 9d is left alone

The owner ran the second pass on the test YubiKey (5C NFC, serial 35678166, firmware 5.7.4;
PIN, PUK and management key all factory), with a P-256 key of their own making in slot 9d
(made with Yubico Authenticator after the first pass's key was deleted there) and a new
data folder. This is the case the main YubiKey is in.

- Before: `pivtool info` shows 9d P-256, pin=once, touch=never, generated, sha256
  449d33a8...a1bf, "not usable: the key is P-256, not P-384"; first empty slot 82.
- Create a vault (YubiKey with the password): the log reads "token holds 9d P-256 ...
  usable=false adoptable=false (the key is P-256, not P-384)", "generating in 82", "no
  PIN-protected management key; trying the factory one", "generated in 82 in 738ms", "the
  YubiKey accepted the factory management key", "the key proved itself". Then a lock, an
  unlock and a lock by hand.
- After: 9d's digest is unchanged (449d33a8...a1bf). Slot 82 holds a P-384 key, pin=once,
  touch=always, generated, sha256 f6d6a418...bfb0, attested by Yubico for this serial; first
  empty slot 83.
- `pivtool selftest -slot 82 -rounds 2`: two rounds and the forced round (a shared X that
  begins with 00, found after 378 draws), 48 bytes each, each equal to the software's
  agreement; the shortest 622 ms with the touch.
- Yubico Authenticator lists slot 82 as "Retired Key Management", ECCP384, "Key without
  certificate loaded", with Move key and Delete key; 9d still reads ECCP256. So the
  sentence for a full YubiKey ("free slot 9d or one of 82 to 95 with Yubico Authenticator")
  names something the user can do there.

Both passes are clean. The condition of 2026-12-07 on the main YubiKey (not enrolled before
the second pass is clean) is met: on it Enfold will make its key in slot 82 and leave 9d as
it is. The test folder is removed.

From the same window, three things of the page, taken up in the next page change: the eye
turns over both rows of a password pair where the owner expects the row it sits on; the eye
takes a Tab stop between the two fields; and the lock screen after a creation's first lock
says "Created, but it did not open on its own", which is false there (the creation had
opened): the page kept the creation as its last outcome because the creation's last steps
arrive after the status that says unlocked.

## 2026-12-10 — The selection's races: an identity at each site, not one revision

The entry of 2026-11-30 left five gaps of one family "for one designed change rather than five
patches" and guessed its shape: "the vault's selection wants a revision that every delayed
result is checked against". The review (`research/selection-races.md`: six verifiers, an
outside reading, two designs, a critic, a check) found all five real and the guess wrong: a
lock or an unlock of the same vault is not a new selection, and a result that must survive one
would be dropped by a revision that moves with it. **That sentence is amended:** there is no
session-wide revision. A late result is checked, in the hold that writes it, against what
identifies its vault at that site.

The owner ruled the four questions the review could not, all as recommended ("R1 a, R2 a, R3
a, R4 a"):

- **R1, the shape.** An identity at each site, with one counter of publications inside the
  gated open and nowhere else.
- **R2, when.** Now, before 1.0, as one change.
- **R3, another process writing in the vault's folder.** Exactly the exclusive placement, no
  more. Accepted and not built: the window between the kept copy and the replacing rename of a
  replacement the user asked for; a second Windows session of the same user running a second
  Enfold; the rename's durability across a power cut.
- **R4, the mutex rule,** worded as the code keeps it: **`Core.mu` is never held across
  unbounded file or card work — an open, a copy, a rename, a card.** The work it is held
  across is named so that audits stop reporting it: the registry's commit (now also the lock
  times of a settings save, decided and written in one hold); a vault handle's `Close` (a
  refused or overtaken open closes its own handle in the hold that refuses); and an archive's
  `Close`, on every closing path since long before this change, which now also runs where an
  unlock finds another vault at its path. The only order of two locks is `settingsMu`, then
  `mu`.
- **The third is not bounded as the rule wants,** and the outside audit said so: an archive's
  `Close` waits for one read or seek of a preview in flight to end, so a preview stalled on a
  dead share holds the mutex, and every lock trigger with it, until that read returns. It is
  older than this change, which adds one rare caller. Taking the close off the mutex (detach
  under it, close after) changes when an archive's file is let go and is a change of its own.

**The identities.**

- *The handle.* A successful open, an unlock and a lock's refresh are checked against the
  handle's own vault ID and path; while it is open no other reading of that path exists in
  this process. The archive guard is decided again from it: another vault's file at the path
  already selected is refused `vault.archives_open` while an archive is open.
- *`rev`,* one counter beside `busyID`, moved in every hold that publishes None, Busy, Locked,
  Unlocked or Broken, read by `openVaultFileGated` alone. It answers one question — was
  anything published since this open's first hold — for two results: an open that failed or
  found its file busy, and an open that would move the selection to another path. It names
  no vault, no unlock and no session.
- *`lostID`,* the vault ID a lost vault's facts carried, so that the same vault coming back —
  after None, or after a Busy in between — is the same vault: its archives stay open and what
  it owes them stands. Another vault there, with an archive open, is refused.
- *The ceremony's latch and its cancel,* for a merge's converted records; *the session and the
  vault ID an archive's open began with,* decided again where the archive is installed.
- *`settingsMu`,* one writer at a time for `settings.json` through two functions, the
  temporary file flushed before the rename. Once every writer has finished, the file is
  memory as it stands if the last write landed. A selection that first opens Busy is saved
  (it never was). A selection whose save fails raises `settings.unsaved`, as an install
  always did; the warning is kept under the writer lock, in the order of the writes, and the
  next write that lands, whoever makes it, clears it and says so in a status (the outside
  audit found the first build clearing it out of order, and then clearing it without telling
  the page).
- *The file system,* against another process: the vault file is placed with `MoveFileEx`
  without `MOVEFILE_REPLACE_EXISTING`. A file that arrived after the last look is refused
  (`vault.exists`, left as it is) or, with consent to replace, kept as a copy before it is
  replaced. Microsoft's page for the function describes the flag as what replaces an existing
  file and does not state the refusal without it; the tests see it on this machine's NTFS
  (`ERROR_ALREADY_EXISTS`). SMB, FAT and exFAT are not verified.

**The five gaps,** each with the test that holds it: a creation without consent no longer
replaces a file that arrived (G1); a Reopen's stale failure is not written over a replacement
(G2); a lock's late refresh is not written over, or under the path of, another selection (G3);
the saved selection cannot fall behind memory, whichever of six writers saves last (G4); a
vault lost with archives open holds back another vault's file, an import and a creation (G5).
With them, members 1 to 13 of the family (the review's section 3).

**Left open, as the review names them:** members 14 to 22 — `CreateArchive` registering in
whatever vault is unlocked at its end; a deleted archive's forget landing by ID after a
switch; a stale session's `LockNow`; a receipt written by archive ID alone; a card's reset
warning among the next unlock's notices; a tamper verdict shown under the previous vault's
facts; a rotation's stale-envelope warning on the vault then selected; `finish` after a
panic; `OpenPath`'s `Locate` writing a last path into a later selection. Each needs a hand
inside milliseconds or a panic, or is display only. Also: two selections in flight are
decided by which finishes first, not which was asked last.

**For a later page change, named and not made.** An overtaken selection is answered
`ceremony.in_progress`, which the page words "An unlock is already in progress." — inexact
there; a code of its own would be one string. And the Busy and Broken cards drop `Reopen`'s
answer, so the new `vault.archives_open` refusal shows nothing.

**What the build corrected in the review.** Its table test for G4 could not catch a writer
that saved outside the writer lock (it now asserts the lock at every save). And the design
said nothing of a settings save whose changed lock times find their vault locked or another
unlocked: the first build answered success; it answers `vault.needs_unlock`, with the
machine-local part saved and the lock times never written to another vault.

**Recorded as they are.** From Busy the core refuses every way out but *Try again*, and a
Busy selection is now saved, so a restart returns to it and not to the vault before. After
the exclusive move finds the name taken with consent, a file that vanishes again before its
copy is kept ends the install with an error (a second attempt places it); a dangling link at
the vault's path fails every time. A page's save echoes the display name it read, so a
selection landing inside it is named as the vault before (display only). A settings save
overtaken from Broken or None answers `vault.needs_unlock` where it answered the session's
own refusal; one that begins after the lock writes no lock times and says nothing, as
before. Two failed selections of one missing path can leave the older verdict of the two
(damaged or not) until the next click. The registry is read under the mutex while a
ceremony's commit assigns it outside (`GetSettings` has always shared this): a keystore
change of its own.

**How it was checked.** The build saw 18 of its 23 tests fail on the code before it, each for
the reason the review gives; the other five are controls. A concurrency review by the
stronger model found one late result dropped (the settings save above). A mutation review
found four checks that no test held and four smaller ones. The repair fixed all nine; the
re-review by the stronger model found four more unheld halves and added their tests: of 55
mutants, 50 are killed and five left (three moves of `rev` no path can observe, the flush
that only a power cut shows, one equivalent). The outside audit (Codex, gpt-6-astra)
confirmed the five gaps closed and named the warning's order and the archive's close; its
second pass found the order right and asked for the status. 45 tests in four files; the
selection's own 44 ran 50 times each under the race detector, the warning's 30.

## 2026-12-10 — From the second pass's window: an eye for each row, and a line that was false

Three things the owner saw while running the second hardware pass, ruled the same day.

- **The eye turns its own row.** "The eye should show the row it is clicked on." The entry
  above ("two rows and an eye") gave the pair one state; that is replaced. Each field has its
  own (`lib/firstwayin.ts` `PeekPair`, `peekAfter(pair, event, row)`): a press turns that row
  and no other, and everything that hid the pair hides each row — sent, closed, the tick
  taken off, the other card, the window's blur, the document hidden, a lock, a remount. In
  the four dialogs with the cards, the Vault page's twice-typed prompts and the lock screen's
  own.
- **The eye takes no Tab stop; Alt+F8 is the keyboard's way.** "It should not be reached by
  Tab: Tab in one field should go straight to the next." Asked whether the keyboard should
  keep a way to it: "add the keyboard path." The eye is out of the Tab order (`tabindex -1`),
  still answers the pointer without moving focus or caret, and stays in the accessibility
  tree with its name and pressed state. Alt+F8 with the caret in a field turns that field's
  eye. It is Microsoft Edge's own shortcut for its password reveal (learn.microsoft.com,
  *Customize the password reveal button*: "a user can click the password reveal button or
  press Alt+F8"), so it is the one a Windows user may already know. The eye's name and
  tooltip say it — "Show password (Alt+F8)", "Hide password (Alt+F8)" — and the field carries
  `aria-keyshortcuts`.
- **One state, ours.** On every secret field without an eye — a PIN, an unlock's password,
  the management key, a recovery key's cells — Alt+F8 is swallowed and shows nothing, and
  Edge's own reveal button is hidden on every secret field (`::-ms-reveal`; no rule hid it
  before). In headless Edge no reveal of Edge's own was drawn before or after, and a
  synthetic Alt+F8 reached the page and did nothing; what the real WebView2 does with the key
  cannot be shown there, and the handler is built so that the answer does not matter. It is
  the owner's to press in the real window, in a PIN field.
- **A creation that opened says nothing at its lock.** "At the first lock the unlock screen's
  'Created, but it did not open on its own...' looks odd; do we really need it?" — and it
  showed at the first lock only. A bug, not only wording: the page drops the last ceremony's
  outcome when a status says Unlocked, but a creation's last events — the recovery key's
  screen and the end — arrive after that status and set it again, so the first lock found
  "created" still standing and said the vault had not opened, which it had; the next unlock
  cleared it. Now no outcome is kept while the vault is unlocked, in either order, for a
  creation, an import and a test of a backup alike (`lib/outcome.ts`).
- **Do we need the line: yes, for the one case it is true.** A creation can end without the
  vault ever opening (the core, read for this: a lock that lands before it opens, its opening
  failing or finding the file busy). There the lock screen would otherwise show a plain
  unlock after *Create vault* with no word that the vault exists. The line stays for that
  case, without "on its own": **"Vault created. Unlock it with the unlock method you
  chose."** It also shows when a lock lands while the recovery key's screen is still up, and
  is true there too.
- **Why the tour never saw it.** The mock sent a creation's events in the wrong order — the
  key's event before the status — which is the one order in which the bug cannot show. It now
  sends the core's order, and the tour runs the owner's sequence (create, close the recovery
  key's screen, lock: no line at rest); with the fix undone by hand the tour fails.

The layout of the four dialogs is unchanged to the pixel. 2,452 frontend tests. Left: the mock
has no way to end a creation with the vault never opened, so the reworded line is held by the
store's and the component's tests and not by a tour scene. For the owner's eye in the real
window: Alt+F8 in a PIN field and in an unlock's password (nothing shows), the tooltip's
wording, a screen reader on the eye, both rows hidden when another window takes the focus.

## 2026-12-11 — An archive's close off the mutex: nothing under it waits for a read

The entry of the selection's races named three kinds of work `Core.mu` is held across and said
of the third: "an archive's `Close` waits for one read or seek of a preview in flight to end,
so a preview stalled on a dead share holds the mutex, and every lock trigger with it, until
that read returns." The owner, the same day: "do that archive-close change." **That bullet is
amended:** no hold of the mutex waits for another goroutine's read of an archive any more.
The study (a map of the sites, two designs, a judge; `research/archive-close.md` is its
specification) found the fault wider than the audit's one path — the exit and a user's *Close*
had it too — and one design of the two unbuildable: closing later is not enough, because the
other bodies of the same archive would go on serving the vault before.

**The rule.**

- `Core.mu` calls `Archive.Close` only with the handle's turn (`opMu`) held and no reader
  counted, which is today's code wherever nothing reads. Then the close waits for nobody.
- A caller that can wait closes the handle itself, with the turn held and the mutex free,
  before the hold it always took: the user's *Close* of an archive, and a compaction's end.
- A caller that cannot wait — another vault's publication, the exit — **cuts** a handle
  something still reads and lets it go: `Archive.StopReads`, one atomic store after which
  every body's next read and every new reader of that handle are refused; the handle leaves
  the open archives for `Core.going`; a goroutine of its own (`letGo`) is handed its turn
  locked, closes it, and only then closes `gone`. The cut is what keeps the rule that nothing
  of the vault before is served under the vault after; the hand-over is what keeps an
  operation that already held the handle from beginning anything.
- While a handle is going: an open of that archive waits for it before it reserves (after
  every answer that needs no handle, so `archive.not_found` and `vault.needs_unlock` never
  wait); `Delete` and `Forget` answer `archive.busy`; a text preview that was reading it
  decides again once its read has returned, its reader is closed and its count released —
  nothing waits between the decision and the answer — and answers `archive.not_open` with
  nothing handed on (one read can fill its whole buffer, a quarter of a megabyte, and never
  meet the cut: measured by the re-review, as at cb48d0c).
- The exit locks the vault first and then waits for what is going, within its budget and once;
  a read that outlives the budget leaves that handle to the end of the process. Before, the
  exit did not end at all.

**The second part: the view a commit ends with.** Closing was not the only way the mutex took
an archive's own. Six commit ends — a publish, an abort, a reclaim's commit and its failure, a
rotation's end, a verification — read the archive's tables under `Core.mu`, and the archive's
mutex can be held by a `DropReaders` that waits for a stalled read, or by a compressed
reader's opening. The view is now taken before the mutex and installed under it; the turn is
held at every one of the six, so no commit lands in between. Without this the rule would not
be true, so it was built with the first part on the judge's recommendation.

**The order of the locks, as it is.** `settingsMu`, then `mu`. The turn, then `mu`. The turn,
then the archive's own, then a reader's. `mu` takes an archive's own only in the close of the
first bullet (every caller holds the turn) and on a handle its opener alone holds; `mu` never
waits for a turn (it tries). The specification's "nothing holding the archive's mutex takes
`mu`" is false and was never true: a compaction's and a reclaim's progress callbacks run under
the archive's mutex and take `mu`; they hold the turn, which is why it is safe.

**What stays open.** A read on a dead share never returns, and nothing interrupts a call in
flight: until it does, that one handle keeps its keys, its file and its place, exactly as long
as before — the core is no longer frozen meanwhile. A compressed preview still decompresses to
wherever it seeks, now off every lock of the core. The other bodies of a handle that is going,
already cut, wait in their own close until the stalled one returns. An operation queued on
such a handle stays listed as running until then, and fails. With nothing reading, a close
under the mutex still makes the file's own unlock and close, this goroutine's call, which R4
names. An archive in the middle of an operation when another vault is published stays open
under it (member 17, not widened).

**Found in passing, older, not this change.** An open's lost-receipt branch calls `os.Stat`
on the archive's path under the mutex, and the registry's commit is under it by R4: APP.md's
"a lock trigger is never held up by I/O" is still wider than the code. A rotation queued on
a handle writes its new key version by archive ID once it has its turn, before it finds the
handle closed: after another vault's publication that is the other vault's record, if it has
one for that archive (a sibling of members 14 to 22; it wants the vault the act began with
carried to the hold that writes). `Delete` and `Forget` decide "nothing reads it" in one hold
and close in another, so a preview that begins between the two is cut, not refused. And a
call already admitted finishes: a body's admitted read, an extraction's finished files, a
finished drag staging are delivered, as before.

**How it was checked.** The specification was written by reading alone, and three of its tests
did not hold what it said: one passed on the code without its fix (the builder found it), two
held the cut only by the order of a map (the mutation review: without its fix one still
passed 18 runs in 20). Each got a seam
that makes it decisive — a hook where a reader's call is admitted, one before a close kills
its readers, one where a commit's end takes its view — all nil outside tests. The concurrency
review by the stronger model could not break the change and corrected the lock-order
sentence; the repair closed nine findings, all in the tests; the re-review killed 22 mutants,
added the test for the openers' order, and measured the text preview. The outside audit
(Codex, gpt-6-astra) walked its own finding through the new code and found the mutex free of
the read at every site; in two passes it found the text preview's decision standing before
its reader's close and then before the release of its count, each of which can wait: both
now come before the decision, with a test that fails on the other order. 26 tests in three
files of the core and two in the archive package, each 50 times under the race detector.

## 2026-12-11 — Typing a secret is felt: a trace under each edit, a row that steps

The owner, after trying the password fields in the real window (2026-12-10): "Can we add a
motion when the user types a password? Design the visible and the hidden state separately.
Typing should become smoother, and especially when the field is already full the user should
feel that they are typing or backspacing, instead of almost no visible change once the text
has run up against the right edge."

- **How it was chosen.** A probe measured what the browser allows (the input's scroll can be
  held and eased; a mark placed from the length alone lands on the bullets within a third of
  a pixel; `InputEvent.data` carries the typed characters even in a password field, so it is
  never read). Three designs were built as pages to type into — A, the browser's glyphs with
  a halo; B, dots of our own; C, a trace under each edit and a stepping row — with three
  strengths each, and a judge tried them. The first drafts moved almost nothing, and the
  owner saw them by accident and said so ("slowed four times I still could not see any"):
  from then on a motion had to be shown in slowed frames, not only measured.
- **The ruling** (2026-12-11, after typing into the comparison): "Choose C. Strength: Plain.
  Keep the fade. Keep the fade-out and fade-in at the switch but it can be faster. And the
  ground of selected text is the light green of the Dots design, not the default blue."
- **What is built** (`lib/secretMotion.ts`, every `SecretField`; APP.md §6 has the measures).
  Every edit leaves a trace under exactly the characters it changed, hidden or shown: an
  accent cell with a small bar that rises and fades for a character added, a grey cell that
  narrows into the caret for one removed. When the text is wider than the field the row
  steps one character's advance, so a new character comes in from the edge and a removed one
  leaves; nothing queues, and the last state is there at once when the next key comes. The
  left edge fades where text runs out of sight, also under reduced motion. The browser keeps
  its own glyphs, caret, selection and editing: B's own dots were not taken, because a script
  that failed would leave a field showing only a caret.
- **The eye's turn** is 140 ms in all, half out and half in (it was studied at 240), and now
  keeps the scroll, which jumped before. The review found the first build turning the row's
  state at the midpoint of the fade: a reset in those 70 ms — the window left, a lock —
  was then overturned and the password left shown. The row's state turns at the press, as it
  always did; only the input's type waits for the midpoint, where it takes the state as it
  then stands. A reset is the last word.
- **Selected text** already wears that light green in the app (`::selection`, the accent's
  line, ruled 2026-10-17); the pages of A and C had not copied the rule. It is now asserted
  on a secret field in both states and both themes, and the trace's layer draws nothing
  while text is selected.
- **What it reads.** Hidden: the value's length, the selection and the scroll, and a count of
  a prefix's code points, used and dropped. Shown: a prefix measured on a canvas that draws
  nothing. The layer is one hidden-from-assistive-technology span that holds no text; a
  marker typed in the tests is found in the input's value and nowhere else.

At rest every secret field is what it was, pixel for pixel (270 crops against the commit
before). 2,498 frontend tests. Not seen by anyone yet, the owner's to try in the real window:
the real frame rate, a real paste, an input method, Narrator, the Windows contrast themes,
and the eye pressed just before Alt+Tab. The recovery key's cells are another component and
have no motion.

## 2026-12-12 — A secret field stays a password field; no Chinese, Japanese or Korean text in it

The owner, 2026-12-11, trying the typing motion in the real window: "a paste may be allowed,
but a CJK input method should not be." Chromium already turns an input method away in a
password-type input — its engine gives that type a disabled input context — and the owner saw
it do so in a hidden password and a PIN. With the eye on, the field had become a text input,
and Chinese could be typed.

- **Why not turn it back from outside.** The owner asked for what recent Minecraft does. A
  probe on the owner's machine (Windows 11, Microsoft Pinyin) and the outside consultation
  (Codex, gpt-6-astra, with a survey of Minecraft 26.1 and its GLFW, the mods before it, SDL,
  Qt, WPF, AutoHotkey's IME scripts) agree: every one of them disables the input context of a
  window it owns. Enfold's keyboard focus is a window of WebView2's own process. From outside
  only one thing works — a message to that thread's IME window that presses Microsoft Pinyin
  back into its English mode (`IMC_SETOPENSTATUS` 0; the conversion mode cannot be set) —
  and nothing tells another process that the mode changed, so holding it means watching.
  Asked whether the method can be truly disabled instead, the answer was: only by the
  engine, and it does so for a password input. The owner: "fine, go in that direction."
- **The field never leaves `type=password`.** Hidden, shown through the eye, and for the
  management key that is always shown. Shown means the browser's bullets lose their ink and
  the characters are drawn by us in one layer over the input, each in the cell of its own
  bullet (Chromium draws one bullet for each grapheme cluster), so the browser's caret and
  selection stand on our characters. Where the layer cannot be drawn exactly, the field shows
  its bullets. The eye's turn changes nothing of the input any more: inks fade.
- **What that changes on purpose.** No input method is ever active in a secret field. The
  browser allows no copy and no cut in a password input, so a shown password cannot be
  copied. A screen reader meets a password field in both states. Windows and the input
  method do not learn what is typed there.
- **The exception to the secrets rule.** While a row is shown by the owner's own act its
  characters stand in that one layer besides the input's value; nowhere else, and it is
  emptied in the same turn in which the row is hidden, by the eye or by any reset.
- **No Chinese, Japanese or Korean text or punctuation, by any road** (the owner, the same
  day: "do not let CJK text and punctuation be pasted in either, whether the eye is on or
  off"; "refuse those curly quotes, the ellipsis and the dash too"). One refused character
  refuses the whole insertion and the field keeps exactly what it held: nothing is stripped
  and nothing is normalised, because a stripped password is not the one the user holds. A
  paste and a drop are looked at before they land; whatever else arrives is judged at the
  input and put back. Refused: the scripts Han, Hiragana, Katakana, Hangul and Bopomofo and
  the ideographs' own blocks; the CJK radicals, strokes, symbols and punctuation, the
  vertical and small forms, the whole of the fullwidth and halfwidth forms; Kanbun, the
  enclosed CJK letters, CJK compatibility, the enclosed ideographic supplement and the
  counting rods (added under the ruling: text of these languages however it is named); and
  the marks a Chinese punctuation mode types elsewhere, U+2018, U+2019, U+201C, U+201D,
  U+2026, U+2014 and U+00B7. The owner named the quotes, the ellipsis and the dash; the
  middle dot is taken with them. The line under the field: "No Chinese, Japanese, Korean
  text or marks. Nothing changed."

**How it was checked.** Built and reviewed by agents; a security re-review by the stronger
model then broke the first promise on an ordinary path — a management key sent by Enter
stayed drawn over its emptied field, because an Enter is a `beforeinput` no `input` follows
and the layer was waiting — and found three smaller faults (a hide that a throw in the
layer's own drawing could stop; a right-to-left field drawn beside its caret; an unfocused
shown row that did not follow its field). All four were repaired and confirmed by it. The
confirmation found the repair refusing an emoji typed as its two halves, as Windows types a
character outside the BMP; the gate now pairs the halves. The second promise held against
every road tried, 42 of them. 2,588 frontend tests.

Left, the owner's calls: the refusal line is not announced to a screen reader when it
appears; a character the typeface lacks is drawn small in its cell; symbols of Chinese origin
that are not text (the hexagrams, the mahjong tiles) pass. The recovery key's cells are
another component, digits only, and were measured, not changed. The probe is not in the
repository. A password set before today that holds a refused character can no longer be
pasted to unlock; the owner's vaults are test vaults.

## 2026-12-12 — The refusal line goes when the field is left; a fullwidth digit is a digit

Two things from the owner's reading of the change above, the same day.

- **The line under a secret field** ("No Chinese, Japanese, Korean text or marks. Nothing
  changed.") is worded as the owner wants it, and "can go at the next accepted character or
  when the user clicks away; it need not stay hanging there." It went at the next accepted
  edit already; it now goes when the focus leaves the field too.
- **The recovery key's cells keep dropping, not refusing.** Asked whether they should follow
  the secret field's rule, the owner: a pasted key "often brings a few spaces or a line
  break, which is why what is not accepted is dropped and the whole is not refused." The two
  differ in kind: a password is being set, so a silently altered one is not the one the user
  holds; a recovery key is being entered and the vault decides whether it is right. One
  thing is added: a fullwidth digit is taken as the plain digit it is, in the cells and in
  the reveal's readback (`lib/validate.ts` `plainDigits`). Those are text inputs, where an
  input method can be on, and in its fullwidth mode the digit keys typed a character that
  was dropped: a key press showed nothing. Nothing else is converted.

Left as they are, by the owner's word: the line's announcement to a screen reader, and the
symbols of Chinese origin that are not text. The registry change (its specification is
`research/vault-identity.md`) waits for the owner's word to start.

## 2026-12-12 — A registry write is its vault's: marked in the first hold, checked where it writes

The record of the selection's races left members 14 to 22 open, and the archive's close found
their worst sibling: "A rotation queued on a handle writes its new key version by archive ID
once it has its turn ... it wants the vault the act began with carried to the hold that
writes." The owner, 2026-12-11: "do that core change"; the study's two questions were ruled
on 2026-12-12, both as it recommends ("not this time"). `research/vault-identity.md` is the
specification: a map of every late registry writer, two designs and a judge.

**The rule.** Every act that ends with a registry write takes, in its first hold of the
mutex, a mark of the vault it began under: `vaultMark`, the vault ID and the place of its
file. The hold that writes compares the mark with the vault selected then
(`sameVaultLocked`), before the barrier and before the registry, and writes only when they
are the same. A handle carries its mark from the open that installed it, a reservation from
the hold that reserved it, an owed receipt from its handle. A lock and an unlock of that
vault, a re-key, a ceremony, a Busy or a lost-and-found in between leave both halves of the
mark as they are, and everything lands as before. There is still no session-wide revision.

**What "the same vault" is.** The same ID at the same path, in whatever state. A copy of the
file opened at another path is not it; a vault rebuilt at the same path is not it; another
vault, with a record of the archive or without, is not it. A file of the same ID put back at
the same path is it, as ruled on 2026-12-10 ("the same vault coming back").

**Under any other vault nothing is written anywhere.**

- A receipt — a commit's, a checkpoint's, a reclaim's, a compaction's, a rotation's — is
  written nowhere and owed to no one; the handle shows it pending; the archive's file is the
  receipt, adopted at its next open under its own vault. A compaction is not reopened there.
- A receipt owed earlier is paid only into the vault at the place it was owed to.
- A record the registry does not hold is never counted as paid. Before, an absent record made
  an empty commit, restamped `modified_at` and cleared the pending flag; a verification of
  such a record answered success and now answers `archive.not_found`.
- A verification's hash is not written and the operation fails. A rotation writes no key
  version and leaves the file; it also looks, now, whether its handle is still the installed
  one (`archive.not_open` when it was closed or let go while the rotation waited its turn).
  A new archive is registered in no vault and its file is removed. A delete's forget and its
  presence mark are not written (`archive.delete_failed`, the record current with its file
  gone, as a lock in between leaves it). A forget and a moved path are refused. An open is
  not installed.
- The answers are codes the page already words: `archive.not_found` while another vault is
  unlocked, else that state's own refusal; `vault.needs_unlock` for an open or an `OpenPath`
  overtaken, on which the page asks once more. No page file changed.

**Closed by it.** Members 14, 15, 17 as to every write, and 22; the queued rotation, both
halves; two sites the map and both designs had missed (Forget's write, the page's *Locate*);
and the gap behind 22, an open reserved under one vault and installed under a copy of it at
another path. **Member 17's root stays, by the owner's ruling:** an archive in the middle of
an operation when another vault is published stays open and mounted under it and can be read
and edited there; its saves go to its own file, its receipt reads pending, and nothing it
does reaches that vault's registry any more. Members 16 and 18 to 21 stay as recorded: no
registry write, display only, or a panic's path whose owed half this closes by construction.

**Two departures from the specification, found by the reviews.**

- It kept the unlock's payment of owed receipts "as today's", which counted a receipt as paid
  when no record took it (the record gone, its kid moved, or forgotten): against its own
  first section. Such an entry is still dropped, as APP.md says, but its handle keeps showing
  it pending, and a batch no record took makes no commit.
- It kept an owed entry while the same vault ID was selected at another path, even when a
  newer receipt of the archive was written there. Another path can be another name of the
  same file (a hard link, a junction, a mapped drive against its UNC path), and the kept
  entry was then paid over the newer one at the first name's next unlock: the record moved
  back, seen by the review with a hard link. A written receipt supersedes any entry owed for
  its archive, which is the line as it stood before this change.

**Left, said plainly.** The path is compared as text. A vault file the user moves to another
folder is the same ID at another path: receipts owed before the move are not paid there;
they are kept, lost at exit, and each archive's next open adopts its file (a compaction's
hash then stays behind until a Verify, as it does when the superseding receipt is an open's
adoption, which carries none). Two files whose paths differ only in case, in a case-sensitive
folder, compare as one place: the one direction in which the comparison fails open, and not
a default Windows volume. A compaction asked under another vault on a handle left there
rewrites its file before its end refuses (member 17's root). The lock times and the presence
pass compare the vault ID alone (the specification's table calls the lock times "not late";
they are late). Between Forget's mark and its check, its close goes by archive ID: the family
of Delete's quiet check, left on 2026-12-11. An older file of the same ID restored in place
takes late writes, as ruled. No code of its own says "the vault changed", by the owner's
ruling: `archive.not_found` is inexact where the other vault lists the archive, and
`archive.delete_failed` where the file is in fact gone.

**How it was checked.** The specification was written by reading alone and marked its
verdicts unverified. The builder ran the 25 tests that can run on the code before, with only
the two new seams added: the 19 said to fail failed and the 6 controls passed (one fails
with `archive.key`, the reopen under the other vault's record, and not at the record). Our
own review searched for late writers by itself and found no thirteenth site, and reached no
write, payment, mark or install under a vault that was not the mark's, in any state of that
vault; it found the two departures by probes. The mutation review ran 36 mutants through
`go test -overlay`: six rules were held by no test (the reservation's check in an open's
first hold, the state's own refusal under another vault that is locked, the owed table's
delete, no commit for an absent record in Verify, and two no reachable state tells apart);
each has its test now. The re-review found three mutants of the repair itself unheld — a
kid that moved counted as paid, an unpaid entry cleared beside a paid one, a payable batch
abandoned whole — and wrote the two tests that hold them. By hand afterwards:
`publishRegistry`, left without a caller, was removed, so that no later writer reaches for a
publication that takes no mark; the re-review's tests were folded into
`lateregistry_test.go`; two sentences of APP.md were made exact for a vault that is lost or
broken.

**What the outside audit found that ours had not.** `Delete` took its mark after its close
of the open archive, and that close lets the mutex go: both checks then passed against a
vault published during the close, and a delete the user confirmed under one vault removed
the other vault's copy and forgot its record. The specification had put the mark there (what
it called the first hold was the second), the builder followed it, and neither review nor
any of 36 mutants saw it, because the mutants move a check that exists and none moves a mark
earlier than the specification has it. The mark is now taken before the close and checked
first in the hold after it, as Forget's was; a test with another vault published inside the
close's seam fails on the old placement, the delete answering success. The audit confirmed
the queued rotation closed in both halves, the two departures right, and no lock or wait
added; its second pass found nothing left in the correction. Its other finding, that an open
which waits adopts the vault then selected, it withdrew on the reasoning of the next
paragraph.

**An open that waits begins again when its wait ends.** An `OpenPath`, or an open by ID, that
finds another open of the same archive on its way waits and then asks its whole question
again in one hold: session, record, last path and the reservation's mark are all read
there, so nothing read under the vault before is used after. What crosses the wait is the
request alone — a file the user named, or an ID — and it lands under the vault then
selected, which is where the refusal of an open overtaken leads as well (the page asks once
more by itself). Nothing destructive and nothing confirmed under one vault is applied under
another, which is what tells it from Delete. One thing does cross the wait, older than this
change and left: the file `OpenPath` was given is resolved through its links once, before
the first hold, so a link retargeted to another copy during the wait still opens the copy it
named when the call was made, where a fresh call would answer `archive.open_elsewhere`.

**Gates.** `internal/app/lateregistry_test.go` holds 48 tests, each run 50 times under the
race detector; the whole suite, the race run, the 2590 page tests and the tour pass. Four
product files changed (`session.go`, `archives.go`, `ops.go`, `records.go`), no page file,
no bound type, no code, no setting, no file format.

## 2026-12-12 — The installer is Inno Setup's: the modern wizard, every behaviour kept, never run

The owner, with two screenshots of the Visual Studio Code installer: "Can we change the
installer to this style? Many new open-source projects use this kind of installer too; it does
not look like a throwback to the XP / Windows 7 era." That look is Inno Setup's modern wizard,
and NSIS's Modern UI cannot be made into it without a second UI toolkit. **2026-09-06's "the
installer is NSIS only" is amended: the installer is Inno Setup only**, version 7.1.1. Its
reason then, a personal project distributed from GitHub, holds as it stands; MSIX stays out.

The study came first and built nothing (`research/installer-inno.md`: a map of the NSIS
installer as built and ruled, Inno Setup read from its help and its source, other projects'
scripts, one design, a judge). The owner ruled it the same day, each point as it recommends:
the four shapes Inno's wizard changes are accepted (the first page is *Install Enfold*, Inno's
Ready page, not a Welcome page; a stop is the Preparing page rewritten, not the finish page's
shape; the uninstaller asks first and speaks in message boxes; its last words show
`%LOCALAPPDATA%\Enfold` unexpanded); the wizard follows Windows' dark mode (`modern dynamic`)
with Enfold's mark alone on the Finished page; an install made by the NSIS installer is taken
over. The owner installed the compiler; nothing was downloaded by the build.

**What it is.** `build/windows/inno/enfold.iss`, hand-kept as `project.nsi` was, which is
removed with `wails_tools.nsh`. Per user and never elevated (`PrivilegesRequired=lowest`; the
compiled Setup's manifest says `asInvoker`); a 32-bit Setup in 64-bit install mode, so that a
32-bit Windows gets a sentence and not a refusal to start. The pages are *Install Enfold*,
Setup's own Preparing page in three states, *Installing*, *Finished*; no tasks page, because
the record leaves nothing optional. The wizard's fourteen pictures are drawn by
`tools/appicon -wizard` from `internal/brand` and never committed, like the icon. All
thirty-two behaviours the map lists are kept, and the fourteen differences the specification's
section 4 names are the only ones the user can see.

**Where the script departs from the specification, and why.** The specification was written
by reading; the compiler, two reviews of ours and the outside audit then read the script.

- `PrepareToInstall` is wrapped in `try..except`. Inno runs it in `try..finally` only: an
  error raised there (the bootstrapper that cannot be unpacked) showed a box and left the
  Preparing page with *Next* enabled, and *Next* went on to the files without the runtime
  check and without the running check. It is a stop now, with a seventh text the
  specification does not have: *Setup could not get ready:* and the error's own words.
- A second barrier behind it: a flag set only when `PrepareToInstall` returns nothing, and
  `Abort` at the first install step when it is not set, before any file, key or shortcut.
- The class `Enfold.efd` is written by `[Code]` after the last step that can fail, not by a
  `[Registry]` line: a rollback of a failed upgrade deleted the class an earlier install had
  registered and left `.efd` naming nothing. It is deleted at uninstall after `.efd` has been
  given back.
- `CloseApplicationsFilterExcludes` names Enfold's files. `CloseApplications=no` alone is
  overridden by `/CLOSEAPPLICATIONS` with `/FORCECLOSEAPPLICATIONS`, and Restart Manager could
  then close an Enfold started after the running check: "never killed" has no exception for a
  switch.
- The running check opens `enfold.exe` directly; only "file not found" and "path not found"
  mean it is not there. Asking first whether the file exists took a failed query, or a folder
  of that name, for absence.
- Results are read: a previous owner of `.efd` that cannot be saved or cannot be read, or a
  class that cannot be written, means `.efd` is not claimed; `.efd` that cannot be given back
  keeps its backup; the
  NSIS entry goes only when NSIS's `uninstall.exe` is gone, and is tried again at the next run
  otherwise. The class's name is compared without case, as `project.nsi` compared it.
- The build chain: ISCC is looked for on `PATH`, then where a per-user install puts it
  (`%LOCALAPPDATA%\Programs\Inno Setup 7`), then under Program Files, and a path given that is
  not there stops the task; the package task shows the compiler's warnings; it builds amd64
  and nothing else; the fourteen pictures are listed one by one, so a deleted one is redrawn.

**Never run.** No agent may run an installer, so every behaviour was read against Inno Setup
7.1.1's help and its source at the tag, and compiled (exit code 0, no warning, the output the
same bytes on every compile). The complete chain, `wails3 task package`, was run once: an
installer of 8,899,827 bytes (the last NSIS one was 8,321,061), version 0.1.0, unsigned.
What only a run can show waits for the owner's passes on the guest (the specification's T1 to
T16): that Windows' prompt shows for the elevated bootstrapper and how a decline and an exit
code come back; a negative code printed as Microsoft writes it; the pages in light and dark,
the transparent pictures, the labels painting while Microsoft's installer runs, the stop with
one *Close*; the exit codes; a rollback; the takeover on a machine with the NSIS install; and
how SmartScreen and antivirus treat an unsigned Inno Setup installer. Two passes are added to
the sixteen: a build with an error forced in `PrepareToInstall` (never the shipped one), and
Setup started with `/CLOSEAPPLICATIONS /FORCECLOSEAPPLICATIONS` while Enfold runs.

**Left, said plainly.** `/DIR=` and `/LOADINF=` can move the install folder, and `/LOG=`
writes the file it is given before any check: Inno's own switches, which no directive turns
off. Inno's shortcut step also clears `Enfold.url` and `Enfold.pif` in the Start menu. Between
the running check and the first file there is still an instant, and a copy of Enfold running
from another folder is not seen; a check of the application's own mutex would be a new
behaviour, the owner's to rule. Setup started with *Run as administrator* installs for that
account and its uninstaller asks for elevation. A failed start of the elevated bootstrapper is
always worded as a declined permission, the owner's words as NSIS had them. The uninstaller's
last message says everything was removed even when the profile folder could not be. ISCC found
first on `PATH` may be older; the script then refuses to compile. Nothing checks at build time
that the bootstrapper packed is Microsoft's signed file; today's is. And from the audit's second
pass, each Inno's own way or NSIS's before it: a file error during the copy still offers to
skip the file, and the install then finishes with the executable it had; `/VERYSILENT` without
`/NORESTART`, on a machine where Windows holds a pending rename of Enfold's files, restarts
Windows (a silent install is not offered); `.efd` that cannot be given back at uninstall is
left naming a class that is removed; NSIS's `uninstall.exe` that could not be deleted keeps its
entry until the next run, and that entry, used meanwhile, removes the folder as it always did.

**Found in passing, older, the next change.** The application empties its WebView2 profile
folder at every start and at exit, and the uninstaller removes it whole, but nothing refuses a
vault created or selected inside it. The owner, the same day: "do that task too", once this is
committed.

**How it was checked, and what went wrong on the way.** Our harm review (Mythos) found the
open failure of `PrepareToInstall`; our other review held every text against the
specification, character by character. The outside audit (Astra, two passes) then found what
both had missed or passed as notes: the Restart Manager switch, the rollback, the running
check's false absence, the ignored results, the mislabelled architecture; its second pass held
the corrections right, and the one guard taken from it (a default of `.efd` that cannot be
read is not replaced) was made by hand after it and compiled, not audited again. One of our
reviewers
compiled once without naming an output folder: the script's own is `bin/`, and the compiler
deleted the last NSIS installer there, a build product that is not in the repository. One was
rebuilt from the removed script with makensis for the takeover pass. Every compile by an agent
now names its output folder, and the rule says why.

## 2026-12-12 — Nothing kept goes where Enfold clears: one predicate, asked before the lock

The outside audit of the installer said of the vault: "The application accepts a chosen vault
path. Its reserved-name check does not exclude the WebView2 directory." Enfold empties that
folder at every start and at exit, and the uninstaller removes it whole; a vault made in it
was removed when that same run exited. The owner: "do that task too", once the installer was
committed, and "just open a workflow". `research/swept-folders.md` is the specification: a
map of what Enfold clears and of every path of the user's that reaches something it keeps,
one design, a judge. Its three questions went ahead on their defaults, as the owner asked the
task to go straight on, and are theirs to amend: the sentence below as written; the rule in
its full scope; an archive kept elsewhere in the data folder left as it is.

**The rule.** Nothing the user keeps through Enfold — a vault, a vault backup, an archive —
is created at, selected at or moved to a place Enfold clears by itself: the WebView2 profile
(this run's, and the installed application's, which `ENFOLD_DATA_DIR` does not move), the
drag staging root, `settings.json` and its `.tmp`, the log's two files. The map found the
last four: a vault created at `settings.json` was written over by the settings in the same
call. The shell names its own places to the core (`Deps.Swept`); the core adds the ones it
clears. What is only read stays readable there: importing a file out of such a place is the
way out of it. What can be recreated (an extraction, a drag, the recovery key's text) is not
covered, nor is `%TEMP%` at large.

**The predicate.** `sweptPlace` (`internal/app/swept.go`) reads the disk, so it is asked
before the first hold of the state mutex at nine calls (creating and selecting a vault,
exporting a backup, the five acts that write one, creating an archive) and between holds in
`Locate`, which `OpenPath`'s move of the last path goes through. It judges the path part by
part up to its volume, each part three ways: by its resolved spelling, by the name the file
system reached it by, and by file identity against each swept place. The answer is one new
code, `swept_place`: "Enfold clears out that place by itself, so a file kept there would be
lost. Choose somewhere else." No page code changed.

**A backup anywhere in the data folder is refused**, which the contract has said since
2026-09-07 and the code did not keep: it refused the folder itself and let a subfolder
through.

**No barrier in the shell, and nothing to rescue.** The sweep is not taught to spare a vault:
by the time a start sweeps, a vault made there in an earlier run is already gone, and a rule
in two places is two rules.

**Where the predicate departs from the specification.** The specification compared spellings
and identities after `filepath.Abs`. Our reviews walked around that four times, each with a
file really written into the profile, and each is closed:

- the NT prefix (`\??\D:\...`), which `filepath.Abs` does not know and Windows opens;
- a drive's name further along a device path (`\\?\Global\D:\...`,
  `\\?\GLOBALROOT\??\D:\...`), which the specification's cut of stream names took for a
  stream: its sentence "no element of a Windows path holds a colon otherwise" is wrong;
- the volume's other local names (`\\?\Volume{...}\`, `\\?\GLOBALROOT\Device\...`) with a
  junction inside, or naming a swept file that is not there: each part is now also judged by
  the name the file system reached it by;
- a junction whose own name ends in a dot, under `\\?\`: `filepath.Abs` trims the dot and
  Windows opens the name as written, so a verbatim path is walked both ways.

A link whose target is not there is judged by its own text. That is strictness beyond need
(Go's exclusive create does not follow a link) and it stays, since it does not rest on the
create's flags staying as they are.

**Left, said plainly.** The time of the check: a folder turned into a junction into a swept
place between the check and the write is not seen. A share's spelling of this disk that
passes a junction into a folder inside a swept place, or names one of the four files while
it is not there. Symbolic links are checked by reading only: this machine holds no privilege
to make one, and their two tests skip here (junctions run the same code and are tested).
`resolveLinks` itself puts a `\\?\` path through `filepath.Abs`, so the older refusal of the
data folder by name does not see it through a junction named with a trailing dot: a change
of its own. An archive created or located elsewhere in the data folder is accepted, while
`OpenPath` refuses it: it opens from the list and not by a double-click, and nothing is lost.
The data folder's refusal of a backup answers `params`, not a code of its own. A long tail
that is not there, beneath a loop of junctions made on purpose, takes seconds; no lock is
held meanwhile. Not tried: a `subst` drive, a file system that gives every file one identity
(a guard drops such an identity), and what the Save dialog can and cannot return.

**How it was checked, and what was not.** The builder ran the tests against the code before
each fix: every row the specification predicted held. One test settled two things reading
could not: Go's `os.SameFile` does match through the loopback share and through the volume's
GUID name, on this machine. Our security review (Mythos) and the mutation review each walked
around the predicate with the NT spellings above; the re-review found the dotted junction;
the confirmation ran the old predicate against the new over 19,545 spellings (none refused
before and allowed now) and 7,668 legitimate ones (none refused). Two corrections from the
confirmation were made by hand afterwards and checked by a mutant each. **There was no
outside audit of this change.** The request was refused twice by the provider's filter as a
possible cybersecurity risk, once as written and once reworded as a correctness review; the
code is full of unusual Windows path forms, which is the likely cause. The owner: "skip the
outside audit for this one." The standing rule stands for the changes after it.

**Gates.** `internal/app/swept_test.go` and `swept_windows_test.go`, with the shell's tests in
`main_windows_test.go`; the whole suite, the race run and 2591 page tests pass. Nineteen
files changed, three of them new; one generated line in the bindings, one sentence in the
page's strings.

## 2026-12-13 — Yesterday's words and scope stand; a test build for the stop page

The owner, of what the two entries of 2026-12-12 left to them: "the wording and the scope both
stay as they are now." So the sentence of `swept_place` stands as written, and the rule
covers every place Enfold clears, not the profile alone. It is read as covering the
installer's seventh stop text too, *Setup could not get ready:* with the error's own words,
which was put to the owner beside them; if that was not meant, it is one line of the script.

The stop that an error in `PrepareToInstall` ends in cannot be reached on demand, and it is
one of the two passes added to the guest's sixteen. The script therefore carries a switch for
a test build: compiled with `-dForcePrepareError`, the runtime step raises an error before it
reads or runs anything. Without the define the compiled installer is the same bytes as
before the switch existed (the same SHA-256 as the packaged one, checked). A test build is
made by hand, into a folder of its own, under a name that says what it is
(`enfold-amd64-installer-TEST-forced-error.exe`); the package task never defines the switch.
Expected on the guest: the page *Enfold was not installed*, the text *Setup could not get
ready:* with "A forced error, for the test of the stop page.", one *Close*, exit code 7, and
nothing written.

## 2026-12-13 — The installer on real machines: the first passes, and a verdict that went away

What the owner ran, and what was read afterwards.

- **The stop for an error while Setup gets ready** (the forced-error build), light mode: the
  page as designed. *Enfold was not installed*, *Nothing was installed on this computer.*, the
  error mark, *Setup could not get ready:* with the forced text, *Click Close to leave
  Setup.*, one *Close*, the mark at the top right.
- **Over the NSIS install, on the owner's own machine** (the sixteenth pass, done first). Read
  afterwards: the uninstall entry is Inno's alone (0.1.0, `unins000.exe`); NSIS's entry and
  its `uninstall.exe` are gone; the folder holds the packaged executable, the icon and Inno's
  two files; `.efd` names `Enfold.efd` with the NSIS install's backup value kept (empty); the
  class's command and icon name the folder; the shortcut names the installed executable.
  Kaspersky there did not react, at the install or on a scan.
- **On a Windows 11 machine with Defender alone**, downloaded from the owner's site:
  SmartScreen's unknown-publisher box, *Run anyway*, installed and ran.
- **On the guest (Windows 10 LTSC 2021; Defender with cloud protection and sample submission
  on) the download was deleted as `Trojan:Win32/Wacatac.B!ml`**, and a plain copy of the same
  file was refused afterwards. It was a verdict on that one file at its first sight anywhere,
  not on the kind of file. The forced-error build, the same package but for a few bytes,
  fetched the same way, passed on both machines. The guest's Defender is the newer of the two
  (platform 4.18.26110.10 against 4.18.26100.4). The second machine fetched the very file
  minutes later and met no verdict. And once the guest's dynamic signatures were removed
  (`MpCmdRun -RemoveDefinitions -DynamicSignatures`) the same file passed there too. So the
  cloud judged a never-seen unsigned download, took the sample, and no longer blocked it
  minutes later; the guest had kept its copy of the first answer. Nothing in the package was
  changed for it.

**What it means for a release.** An unsigned build that nobody has fetched before can meet
this once, on the first machine that fetches it. A step for the release path, proposed and
not yet ruled: fetch each published file once on a machine with Defender's cloud protection
on, and give out the link after it passes. Signing stays out for 1.0 (2026-09-13). Fifteen
variant packages were compiled to look for a trigger inside the package and were not needed;
they are not in the repository.

Still owed on the guest: the runtime absent (the question, the one prompt, the three stops),
the uninstaller, dark mode and scaling, the running check with and without the closing
switches, and the old NSIS install that stands there.

## 2026-12-13 — A desktop shortcut, when asked for; and the rest of the guest's passes

**More of the guest.** Over the installation the September NSIS installer had left there: one
Enfold in *Apps and features*, the archive on the desktop under the new icon. The vault that
installation had made reads *Personal vault could not be opened* under today's build: nothing
is frozen before 1.0 and the version stays 1, so a vault of September's layout is not one
today's build reads; the installer does not touch the data folder. Then, from the snapshot
without the runtime: the page *Installing the WebView2 Runtime*, the question, *Yes*, one
permission prompt and Microsoft's, the install, the application at its first vault. The owner:
"the UAC prompt appeared once and it was Microsoft's; the other behaviours were as expected."

**The ruling.** The owner, of that fresh install: "it seems no desktop shortcut was made this
time, and it did not ask at the start; that may be a point to improve." None was made by
design (*no desktop shortcut: Enfold lives in the tray*, 2026-09-21, decision 2), and the
NSIS installer made none either. Asked whether to add the page of the installer they had
shown, with one box: **add it, unticked by default.** Decision 2 is amended, and so is
2026-12-12's "no tasks page, because the record leaves nothing optional".

**What changed.** Inno's *Select Additional Tasks* page now comes first, with one box, *Create
a desktop shortcut*, in Inno's own words, unticked. Ticked, a shortcut is made on the user's
own desktop, the *Install Enfold* page lists it, and the uninstaller removes it through its
log. An upgrade shows the box as it was left; unticking it then leaves a shortcut already
made where it is, until the uninstall. `/TASKS=` and `/MERGETASKS=` can name the task in a
silent install, which is still not offered. The message boxes of Setup carry the installer's
name, *Enfold Setup*, where the owner's screenshot of the runtime question showed *Setup*
(the NSIS boxes had the name); the uninstaller's early error boxes say *Enfold Uninstall*, as
its later ones already did. Nothing else of the script moved: the checks, the stops, the
association, the takeover and the test switch are as they were.

Compiled, reviewed (Mythos, against Inno's source: the delta is these lines and no more;
`PrepareToInstall` still runs once; the stop page still hides *Back*), packaged, never run.
For the next pass on a machine: the new page in light and dark, the shortcut made and
removed, the remembered box on an upgrade, the boxes' captions.

**Asked the same day, being designed:** the runtime step itself. The owner: when the user
declines the prompt or the install, "the message that comes back looks very crude, and it
lacks an explanation and an option for the user to launch the install again; since we moved
to the new installer it should have a UI and wording that are friendly and easy to
understand."

## 2026-12-13 — The runtime step asks, explains, and gives a second chance

The owner, after the guest's passes: when the user declines the permission prompt or the
install, "the message that comes back looks very crude, and it lacks an explanation and an
option for the user to launch the install again; since we moved to the new installer it
should have a UI and wording that are friendly and easy to understand." The step had come
over from NSIS as it was: a system box with *Yes* and *No*, and after any no an immediate
*Enfold was not installed*, to be closed and begun again. `research/installer-runtime-flow.md`
is the specification: what Inno Setup 7.1.1 gives, two designs (dialogs; a page of the
wizard's own), a judge. The dialogs were taken: a page would have put the consent on a wizard
button that Enter presses.

**The rulings.** Shown the three states (the question, the dialog after a decline, the last
page) and asked the tone: the shorter; then, "the third needs no change, it is just right;
the first two can be shorter", and of the shortened words, "the wording is fine". The stop
page keeps *Back* for the runtime's stops, which amends "one *Close*" of 2026-09-30; the
other stops keep their one *Close*. Microsoft's address is the page it names for end users.

**What it is now.** Still inside `PrepareToInstall`, with the runtime found absent:

- A dialog, *Enfold needs the WebView2 Runtime*: one paragraph on what it is and why Windows
  will ask, and two named choices, *Install it* (with Windows' shield) and *Do not install
  it*, each with a line under it saying what follows.
- After a try that did not install it, a second dialog, *The WebView2 Runtime is not
  installed yet*, in the words of what happened: the prompt declined; Microsoft's installer
  ran and the runtime is still missing, with a hint and its code; Windows could not start it.
  Three choices: *Try again*, *Open Microsoft's download page*, *Stop Setup*.
- *Enfold was not installed* only when the user chose to stop, with the reason, a link to
  Microsoft's page, and *Back*: *Install* can be clicked again without starting over.

**What stays true, and was the first thing reviewed.** Setup is never elevated. Microsoft's
bootstrapper is started with `runas` at one place, reached only after the runtime was read
absent right before and the user chose *Install it* or *Try again* in a dialog of that very
try. Both dialogs are ones no switch answers. Every error in the step is a stop; a stop
writes nothing; the running check is still last; with Edge's machine-level updater the user
meets one question and one prompt. Opening Microsoft's page starts the user's browser and
elevates nothing.

**Where the script departs from the specification.** One place: its pseudo-code wrapped the
dialogs' labels onto lines that begin with `[`, and the compiler reads any such line as a
section tag; the bracket ends the line before. After the reviews, by hand: the bootstrapper
is unpacked again before a try if it is gone, since security software can remove it between
tries and every *Try again* would then only say that Windows could not start it.

**Never run.** Compiled (no warning, no hint), reviewed twice by us against Inno's source
(the harm review found nothing above a note; every ruled word is in the script, checked by
a script), packaged. The specification's section 6 lists sixteen passes for the guest's
snapshot without the runtime; this machine has the runtime and cannot show the step. What
those passes settle: the Windows error of a declined prompt (1223 expected); Microsoft's
exit codes for a cancel, no network and a policy block, which Microsoft does not document
(the hints follow the numbering of the updater it is built on; a wrong guess shows the
general hint); which choice has the focus and how the dialogs and the link look in dark
mode; *Back* then *Install* as a clean second pass; a silent run waiting at each dialog.
Left: Setup started with *Run as administrator* also starts the browser elevated, as it
already started Enfold so; Enter takes the first choice, as it took *Yes* before.

## 2026-12-14 — The runtime question is a page of the wizard

**The ruling.** Shown the task dialog of 2026-12-13 on the guest, the owner: "has this UI
gone back somehow? It looks a bit odd; why do we not show it inside the installer itself?"
and, to the proposal of a page of Setup's own: "yes, make it a page of the wizard." This
amends the two dialogs of 2026-12-13. Their words stand wherever they still fit a page.

**What it is now.** A page after *Select Additional Tasks* and before *Install Enfold*, shown
only on a PC without the runtime, never in a silent run:

- The question, in the ruled paragraph, with *Install it* as a command link that carries
  Windows' shield and its ruled note. There is no *Next* until the runtime is there. The no
  is Setup's own *Cancel*, or *Back*.
- While Microsoft's installer runs the page says so, and *Back* and *Cancel* are grey.
- What happened is said on the same page in the ruled words, with *Try again* (the shield)
  and *Open Microsoft's download page* as command links.
- *The WebView2 Runtime is installed*, with *Next*: one more click than before in the run
  that goes well.
- `PrepareToInstall` keeps a second reading of the runtime and its stop. A silent run on a
  PC without the runtime now stops at once with exit code 7; the dialogs used to wait for a
  person even then. The list on *Install Enfold* no longer names the runtime.

**Words that differ from the ruled ones; the owner has not ruled them yet.**

1. The choices *Do not install it* and *Stop Setup* are gone; *Cancel* does what they did.
   In their place a sentence: `Or click Cancel to leave Setup. Nothing is installed.` and,
   after a try, `Or click Cancel to leave Setup. Nothing of Enfold's has been installed.`
2. The stop page says `Click Back twice to try again.`; it said `Click Back to try again.`
3. The stop page has one reason, `The WebView2 Runtime is not installed.`, where it had
   four. The sentences about an administrator installing the runtime once for every account
   are shown nowhere any more.
4. New, where nothing was ruled. The installed view: `The WebView2 Runtime is installed`,
   `Enfold itself is not installed yet. Click Next to continue.`, and one of `Microsoft's
   installer added it for the whole PC.`, `Microsoft's installer added it for your account
   alone, so Windows did not ask for permission.`, `Setup looked again and found it on this
   PC.` Without Edge's machine-level updater: `Microsoft's installer first tries to add it
   for your account alone, which needs no permission.`, with the note `Windows does not ask
   for permission for this try.` An error: `Setup could not run Microsoft's installer:`
   *Cancel* once the runtime came in this run: `Setup has not installed Enfold yet. If you
   leave now, only the WebView2 Runtime stays installed.` and `Leave Setup?`
5. Not new words but a new place: `Setup is waiting for your answer.` is the line under the
   page's title; it stood behind the dialog before.

**What stays true, read in the script before the commit.** Setup is never elevated. The one
`runas` is in the `OnClick` of the button with the shield and nowhere else; it is reached
only on that page, not in a silent run, with the runtime read absent on the line before.
Coming to the page, leaving it, *Next* and *Back* start nothing; the focus arrives on
*Cancel*, so Enter on arrival never installs (in the dialog it took the first choice). Each
handler is wholly inside a `try`; an error is shown as what happened. Nothing of Enfold's is
written before the checks; the running check is still last; the `Prepared` flag stands.
Without Edge's machine-level updater the run for the account alone now needs a press too.

**After the review.** One finding above a note. Where the button without the shield is
pressed with a double click and that run fails at once, the page is drawn again with the
shield button in the same place, and the second click could press it: Windows' prompt with
no deliberate press. Windows' own prompt still stands between, and such machines are few.
Repaired all the same: a press of *Install it* or *Try again* made less than a double
click's time after the page last changed is ignored and logged. The cost is that a
deliberate click made that soon does nothing.

**Never run.** Compiled (no warning, no hint; the normal build and the forced-error one)
and packaged. The second review of the repair was stopped before it reported; the page's
code and its way to the `runas` were read by hand in its place. Not audited outside: a
script, not Go. `docs/research/installer-runtime-page.md` lists the passes for the guest's
snapshot without the runtime (section 8) and what only a run settles (section 9): how
command links look on a wizard page in light and dark and at 150 per cent, where the focus
goes, whether the longest state fits the page, whether Setup comes to the front again when
Microsoft's window closes. This machine has the runtime and shows none of it.
