# Enfold — Design Specification

A compression and archive manager whose distinguishing feature is security and privacy.

Status: **design phase, no code written.** Implementation language is **Go** (§14).
Target platform: **Windows first.** macOS/Linux are a later concern, but the container
format is specified to be platform-independent from day one.

> **The name is load-bearing.** `Enfold` appears inside the HKDF `info` strings in §3.
> Renaming the project from here on is a **format change**, not a cosmetic one.

---

## 1. What this is

A compression + encryption manager. One **keystore file** holds the unlock methods and the keys to
every archive; **archive files** are separate and portable, each holding many files. Unlocking the
keystore is backed by a YubiKey (PIV, ECDH) so that the key-encryption key never exists on the
host disk.

## 2. Threat model

**In scope — this design defends against:**

- Stolen laptop or stolen disk
- The keystore or archive files leaking (cloud backup, misplaced external drive, shared machine)
- An attacker who obtains the keystore *and* extracts the YubiKey private key
  (this is why the entangled password exists — see §4)
- Malware without code execution on the host while the vault is unlocked

**Out of scope — this design does NOT defend against:**

- Malware running as the user *while the vault is unlocked*. It can read plaintext directly.
- Whoever reaches the desktop after the user walks away from an open archive's page. The vault
  locks on its timer; the open archive does not (§10, ruled 2026-09-10) — it stays open, its page usable, until someone closes it or closes the window
  (a closed window closes every open archive; a minimised one does not; a visit to another page
  does not either, ruled 2026-10-18). Accepted as the price of never
  cutting work off.
- Kernel-level compromise / rootkits
- Coerced disclosure of the PIN or password
- Evil-maid modification of the application binary itself

> **On Windows there is no process isolation between programs run by the same user, and none can
> be built in user mode.** Another process of the same user opens ours with `PROCESS_VM_READ` and
> reads our memory. A restrictive DACL on our own process does *not* fix this: the object's owner
> implicitly holds `WRITE_DAC`, so a same-user process rewrites the DACL and proceeds — and
> `SetWindowsHookEx`-style injection never goes through `OpenProcess` at all. Real protection of
> this kind is a kernel driver stripping rights via `ObRegisterCallbacks`, which is what
> anti-malware does and is not available to an ordinary application. An AppContainer is **not**
> an answer either, although it looks like one: measured 2026-09-04, an unelevated process of the
> same user opened every running AppContainer process for `PROCESS_VM_READ` and read its memory,
> and the isolated-storage folders grant the user full control. Microsoft's integrity mechanism
> restricts lower-integrity subjects only — "preventing information disclosure is not a goal" —
> and AppContainer exists to protect the system from the app, not the app from the user's other
> programs. The one Microsoft mechanism aimed at this threat is a VBS enclave (Windows 11
> 26100.2314+, Trusted Signing with enclave EKUs, MSVC-only, so closed to a Go codebase); PPL is
> reserved for anti-malware vendors. A separate SID helps only as a genuinely different account —
> a service process holding the keys, which would change what an attacker gets (use while
> unlocked, not extraction) at the price of administrator rights at install. **Rejected on
> least-privilege grounds: the application never asks for rights it does not need**, and the
> limitation is accepted as Windows' own (`DECISIONS.md` 2026-09-04). The core/UI boundary is
> nevertheless message-shaped, with `KWK` and session state on the core side only.
>
> **Do not build any argument on same-user isolation, and do not add measures that imply it
> exists.** What actually helps is already in the design: secrets in memory rather than on disk
> (which narrows the attack window from *any time later* to *concurrently*), short windows, and
> authority bound to a session rather than to a device.

**Known and accepted — a future cryptographically-relevant quantum computer:**

Every slot passes through an elliptic-curve operation (P-384 for hardware slots, X25519 for the
recovery slot). Shor's algorithm does not halve that security, it **removes it**: a private key is
recoverable from the stored public key. The symmetric layer is unaffected in practice — AES-256
and SHA-256 degrade to ~128-bit effective strength under Grover, which remains out of reach.

The concrete consequence is **harvest-now-decrypt-later**, and archives are a good target for it
because their value does not expire the way a session key's does. An adversary who copies the
keystore today and later gains such a machine recovers `H` from the stored `epk` or
`slot_pubkey`, and then:

| Configuration | Outcome |
| --- | --- |
| Hardware slot **with** entangled password | Falls back to the password through Argon2id — holds, if the password has real entropy |
| Hardware slot **without** password | Opens |
| Recovery slot | **Holds** — hybrid X25519 + ML-KEM-1024 (`FORMAT.md` §3.1) |
| Standalone password slot | **Holds** — same hybrid, over the Argon2id output |

The software slots are hybrid because leaving them classical was worse than it looked: a classical
asymmetric slot hands a quantum attacker the private key straight from the stored public key,
which **bypasses the recovery key and the standalone password entirely** — no grinding at all. For
anyone who had set an entangled password, the recovery slot was a free back door around it.
Hybridising is nearly free (`crypto/mlkem` is in the Go standard library) and closes that.

**The hardware slot cannot be treated the same way**, and that is the accepted limitation: the PQ
half would have to run on the token, and no shipping YubiKey performs ML-KEM. Because slots are
OR-semantic, that one slot sets the ceiling for the whole keystore. Since `FORMAT.md` Revision 3
(2026-12-07) the hardware slot is on P-384 (§3, *Why P-384*); it is still not post-quantum, and
everything in this section holds for it as it held for P-256.

This is deliberately *not* worked around. ML-KEM is asymmetric, so a future PQ hardware slot would
be quantum-resistant **and** keep the offline re-provisioning this design depends on; the
symmetric alternative available today (FIDO2 `hmac-secret`) would buy the first only by destroying
the second, permanently, to route around a hardware gap that is expected to close. Adopting a PQ
PIV applet later costs one new `slot_type` and one new `alg_id` — the format already has room
(`FORMAT.md` §16).

It does give the entangled password a second, independent justification alongside EUCLEAK: it is
the last line of defence under both "the hardware assumption failed" and "elliptic curves failed".
Since 2026-12-06 it is **on by default and marked recommended**; one tick turns it off. The
statements of December 2026 made "elliptic curves failed" more than a future machine's case
(`DECISIONS.md` 2026-12-06); the old default, off, feared a forced ritual, and none is forced.

**Operational guidance follows from this and belongs in the product**, not only in a document:
never put the keystore in public cloud storage; encrypt the storage layer with BitLocker (system
volume, and BitLocker To Go for removable backups), remembering that it is volume-level and so
does nothing for a file uploaded off that volume. `FORMAT.md` §16 has the detail.

**Partially mitigated (best effort only):**

- Hibernation and crash dumps. `VirtualLock` prevents paging to `pagefile.sys` but does
  **not** prevent hibernation from writing all of RAM to `hiberfil.sys`. Suspend
  notifications are not guaranteed to arrive (forced hibernate, power loss, Modern
  Standby / S0ix). See §10 for what we do anyway, and the BitLocker dependency.

## 3. Key hierarchy

```
YubiKey PIV slot 9d or a retired slot (82-95) -- P-384 private key SK_YK, never leaves hardware
   (Key Management)    PIN policy = ONCE, touch policy = ALWAYS
        |
        | ECDH(SK_YK, epk)      epk = per-slot ephemeral public key, stored in the header
        v
        H  (raw ECDH shared secret, the X coordinate, 48 bytes)
        |
        |  entangled password P (OPTIONAL, one for the vault — Revision 2, FORMAT.md §18.1):
        |  K_P = Argon2id(P, SHA256(entangle_salt || vault_id), m, t, p)
        |        salt and parameters from the slot region header; K_P is also kept
        |        under the VMK, so every hardware slot can be re-wrapped offline
        v
     pre = HKDF-SHA256(H || K_P, info = "Enfold/v1/p384/entangle" || vault_id || recipient_id)
        |      when no password is set:
        |      pre = HKDF-SHA256(H, info = "Enfold/v1/p384/token" || vault_id || recipient_id)
        v
     HKDF-SHA256(info = "Enfold/v1/IK" || vault_id || recipient_id)
        |
        v
       IK  (256-bit slot key)
        |
        | AEAD-decrypt the wrapped VMK   (AAD = the whole slot record, see §5)
        v
      VMK  (Master Vault Key, random 256-bit, memory only, never persisted)
        |
        +-- HKDF -> DB key         (resident while the vault is open)
        +-- HKDF -> Metadata key   (resident while the vault is open; encrypts the registry)
        +-- HKDF -> KWK_identity   (wraps the device identity key -- SYNC.md)
        +-- HKDF -> KWK            (global; unwraps every archive key -- see §10)
                     |
                     v
             archive key (random 256-bit, one per KID, wrapped under KWK, kept in the keystore)
                     |
                     +-- HKDF -> archive index key   (encrypts that archive's file list)
                     +-- HKDF -> archive wrap key
                                    |
                                    v
                           per-file DEK (random 256-bit, one per file, wrapped inside the archive)
                                    |
                                    v
                           content = STREAM(AES-256-GCM, DEK, [zstd(plaintext)])
```

Three key levels, not two. The middle one is what lets an archive be portable but locked: it
carries everything except its own archive key, which exists only in the keystore. `FORMAT.md` §3
gives the exact `info` strings.

### Why the password is folded in with HMAC instead of Argon2's `secret` parameter

Argon2 has a `K` (secret) and `X` (associated data) parameter. Using `K` for `H` would be
the textbook expression of this design. We deliberately do **not** use it:

1. Go's `golang.org/x/crypto/argon2` (verified against v0.55.0) exposes only
   `IDKey(password, salt, time, memory, threads, keyLen)`. There is no `secret` and no `AD`
   parameter. The pure design is inexpressible in Go.
2. More importantly, `K` and `X` are rarely used in practice and therefore thinly covered by
   test vectors across implementations. That is a bad property for a format meant to stay
   readable for years.

The HMAC fold gave that property: without `H` an attacker could not compute `pwd'`, so could not
begin the Argon2 grind at all. **Revision 2 gives it up deliberately** (`FORMAT.md` §18.1). One
vault-wide password whose key is kept under the VMK is what makes changing it, switching it,
enrolling a key and rotating offline, and a key that depends on `H` cannot be kept — at unlock
the VMK is not yet there to reach it, and any vault-wide secret that could stand in for `H` would
have to sit in the plaintext header where the attacker reads it. So `H` now enters after the
KDF, at `pre = HKDF(H ‖ K_P)`: the attacker must still have both factors, but he can pay the
guessing cost in advance and hold the answers until the curve breaks. Reasons 1 and 2 above
still say why the mixing is done outside Argon2; §4's entropy rules are what the design now
rests on.

### Why P-384

*Revision 3, 2026-12-07 (`FORMAT.md` §19); this replaced "Why P-256 and not X25519".* What
stood here from 2026-08-30 is kept as history: "X25519 (YubiKey firmware 5.7+) avoids a class
of point-validation footguns and would otherwise be the better choice. We use **P-256** anyway,
because iOS Secure Enclave stores only 256-bit EC keys and performs P-256 ECDH. Choosing X25519
would permanently close the door on the phone-as-hardware-key direction (§12). This is a
deliberate trade."

**What is public.** On 2026-12-02 three US agencies (the Office of the National Cyber Director,
NSA and CISA) said that companies had disclosed discoveries which, as they assess them, "do not
present an immediate and widespread threat"; they named no algorithm, curve, attack, cost or
date. NSA's advisory PP-26-4956 of December 2026 tells owners to look for "elliptic curves other
than P-384 or P-521 for ECDH or ECDSA", and says "An interim solution may be to update to use
CNSA 1.0 algorithms", whose table reads "Use Curve P-384 for all classification levels". The
wording lists P-256 as not approved in CNSA, which has been true of it since 2016; the advisory
gives no attack on it, no cost, and no date until which P-384 is acceptable. That P-256 is
weakened is an inference some cryptographers draw; no source states it, and this
project's record does not.

**What Enfold does.** The YubiKey slot moves to P-384, the one curve of that wording a YubiKey 5
does in PIV: Yubico's PIV table lists it for firmware 5.0.x to 5.6.x, 5.7.4 and 5.8.x (the table
does not enumerate every 5.7 patch), and does not list P-521 at all. X25519 is no way out: it
needs firmware 5.7 and is among the "elliptic curves other than P-384 or P-521" of the
advisory's wording. The move is cheap now, because nothing is released and every vault is a
test vault. The point-validation care the old text named is kept by the format (`FORMAT.md`
R42: every P-384 point is checked on the curve before any curve operation, and `epk` again
before it is sent to a token; trap 2).

**What it does not buy.** P-384 is not post-quantum, and the hardware slot stays the vault's
ceiling (§2, `FORMAT.md` §16). No established scaling of the undisclosed advance from P-256 to
P-384 exists, and the one estimate found is its author's own speculation; so Enfold claims no
margin, only that it follows the interim guidance. It uses CNSA 1.0's curve, not its suite:
HKDF stays SHA-256 (`FORMAT.md` R1), where CNSA 1.0's table names SHA-384. What still matters
most is the entangled password, on by default since 2026-12-06 (§2), and keeping the vault file
out of public cloud storage (`FORMAT.md` §16). A post-quantum YubiKey slot waits for hardware:
Yubico's next YubiKey, with ML-KEM in PIV, is a beta for evaluation, "not production use".

**What it costs: the phone door closes for v1.** The phones' secure hardware agrees on P-256:
the Secure Enclave's documented key agreement (CryptoKit's `SecureEnclave.P256`) offers no
P-384, and Android's StrongBox makes P-256 keys only; Android's TEE-backed KeyMint specifies
P-384 ECDH, but that is the tier below StrongBox (§12). A phone-native slot therefore needs a
revision that admits `curve_id` 1 for `key_source` 3 again, with `pre` labels of its own
(`FORMAT.md` R42, §14). The door may reopen another way: the lead verified on 2026-12-06 that
CryptoKit lists `SecureEnclave.MLKEM768` and `SecureEnclave.MLKEM1024` beside
`SecureEnclave.P256`, so a later iPhone or Mac slot could be post-quantum instead of P-256.

## 4. Why an entangled password at all

The YubiKey is the primary factor, but hardware guarantees are not permanent. YSA-2024-03
(EUCLEAK) revealed a side-channel in the Infineon library affecting YubiKey 5 firmware
< 5.7, with **no possibility of a firmware patch**. That advisory covers ECDSA and does not
mention ECDH, so this design is probably not directly affected — but the lesson generalises.

The entangled password means that even a fully extracted `SK_YK` does not open the vault. It
converts "the hardware is trustworthy" from an assumption into one of two required factors.

**However, the password is only as good as its entropy, and a KDF cannot fix that:**

- Argon2id at m=1 GiB buys a roughly fixed **2^25** slowdown versus an unhardened hash.
- A 1,000-GPU adversary reaches roughly **2^42** guesses per year against these parameters.
- Human-chosen passwords satisfying classic composition rules land around **25–40 bits** —
  inside that reach, in hours.
- A 6-word EFF diceware passphrase is **77.6 bits**. Permanently out of reach.

KDF hardening is additive; entropy is the base of the exponent. Therefore:

- **No character-class composition rules.** NIST SP 800-63B-4 states these SHALL NOT be
  imposed: they produce predictable patterns and reject strong passphrases.
- **Estimate real guessing entropy** (zxcvbn or equivalent) and show the user the concrete
  consequence — "~38 bits, roughly 2 hours against a 1000-GPU attacker" — not a coloured bar.
- **Ship a diceware generator**, offered but never mandatory. Users may choose convenience;
  they may not choose it uninformed.

## 5. Key slots

The VMK is wrapped independently once per unlock method. Each slot record stores:

| Field | Notes |
| --- | --- |
| `slot_type` | yubikey / standalone-password / recovery-key |
| `recipient_id` | stable identifier, used in the HKDF info and the AAD |
| `epk` | ephemeral public key (YubiKey slots only) |
| `salt` | Argon2 salt (standalone password slot only) |
| `argon2_params` | m, t, p (standalone password slot only) — **must be authenticated, see below** |
| `wrapped_vmk` | AEAD ciphertext + tag |

Whether the vault has an entangled password, its salt and its Argon2 parameters are the slot
region *header's*, one for the vault (`FORMAT.md` §6, Revision 2), not a record's.

**The entire slot record is the AAD of `wrapped_vmk`.** Argon2 parameters must be read
*before* anything can be decrypted, so they cannot be encrypted — but they must be
authenticated, or an attacker downgrades `m` from 1 GiB to 8 KiB and brute-forces cheaply.
The same applies to `epk` and `salt`. The header's parameters are covered differently — by the
derivation itself and by the registry's hash of the region (`FORMAT.md` §6, R25).

### Two different things are called "password"

These must never be conflated in code. Give them distinct types.

| | Semantics | Opens the vault alone? |
| --- | --- | --- |
| **Entangled password** | part of a hardware slot, folded into the KDF alongside `H` | No — YubiKey required |
| **Standalone password slot** | its own slot, OR semantics | Yes |

Rule: **a standalone password slot may not coexist with any hardware slot.** Otherwise OR
semantics drag the vault's security ceiling back down to password strength.

When a user upgrades from `password + recovery key` to a YubiKey, do **not** silently delete
the password slot. Offer to carry the same passphrase over as the new hardware slot's
*entangled* password: same words for the user, OR becomes AND, nothing is silently destroyed.

### The slot invariant

Counting slots is not sufficient. Two YubiKey slots sharing one entangled password are two
slots, but forgetting that password kills both.

> **Invariant: there must exist two slots whose required-secret sets are disjoint.**

This is a predicate evaluated before *every* slot add / remove / replace, not a check written
once in the creation flow.

Implementation note (revised 2026-09-07, `FORMAT.md` §18.1): there is one password for the
vault and the slot region header's `entangle` says whether it applies, so the predicate reads
that header as well as the records — with it on, every active hardware slot's set contains the
password, and turning it on is itself evaluated against the invariant. The 2026-09-05 note is
gone with the per-slot flag: a predicate that read records alone would now see `{YK_A}` /
`{YK_B}` where the truth is `{YK_A,pwd}` / `{YK_B,pwd}`.

| Configuration | Required-secret sets | Valid |
| --- | --- | --- |
| Two YubiKeys, the vault's password off | `{YK_A}` / `{YK_B}` | yes |
| Two YubiKeys, the vault's password on | `{YK_A,pwd}` / `{YK_B,pwd}` | **no** — needs a recovery key, and the switch is refused without one |
| One YubiKey + password + recovery key | `{YK,pwd}` / `{rec}` | yes |
| Standalone password + recovery key | `{pwd}` / `{rec}` | yes (low-security tier) |

### Recovery key

Randomly generated, **128 bits**, never user-chosen, not entangled with the password.
Because it is full entropy it needs no Argon2id — HKDF directly is sufficient.

128 bits is already unreachable by brute force. Doubling to 256 bits buys nothing against a
classical attacker while doubling transcription errors on the one artefact a human must copy
by hand. **The binding constraint on a recovery key is how it is stored, not its length.**

**Encoding: the BitLocker format, verbatim.** 48 digits in 8 groups of 6. Each group is
divisible by 11 and less than 720,896 (2^16 x 11), carrying 16 bits — 128 bits in total. The
sixth digit of each group is a check digit: `x6 = (x1 - x2 + x3 - x4 + x5) mod 11`.

The checksum is the point of copying this format. A mistyped group is caught at the moment it
is typed, instead of surfacing as an opaque "wrong key" after the user has entered all 48
digits with no idea which group is wrong.

#### The recovery slot is asymmetric too

The recovery key is therefore a **seed for a keypair**, not a KEK used directly.

The naive construction `IK = HKDF(recovery_key)` is symmetric, and that breaks VMK rotation
(see "Revocation" below). Rotation must re-wrap the new VMK to every surviving slot, and with
a symmetric recovery slot that means **the user has to dig the paper out of the drawer every
time a YubiKey is removed or a password is changed.**

That friction is not a UX annoyance, it is a security failure mechanism: users who find
rotation painful will skip it and delete the slot record instead, which revokes nothing.

```
Creation:  seed            = HKDF(R, info = "Enfold/v1/recovery-keypair")
           (sk_rec,pk_rec) = X25519 keypair derived from seed
           store pk_rec; destroy sk_rec and seed immediately

Wrapping:  identical to a YubiKey slot -- fresh epk, ECDH(esk, pk_rec)
           no recovery key needs to be present

Recovery:  user types the 48 digits -> re-derive sk_rec -> ECDH(sk_rec, epk) -> IK
```

(The hybrid X25519 + ML-KEM construction of `FORMAT.md` §3.1 supersedes this sketch; what
matters is the shape: a seed for a keypair.)

#### Kept once more, under the VMK

A recovery key is shown to a human once and then lives on paper, and paper is lost — and with
one vault per user (`APP.md` §2.1) there is no second vault to fall back on. So the keystore
keeps a second copy of `R`: wrapped under a key derived from the VMK (`KWK_secrets`, `FORMAT.md`
R3, R38, §7.6) in the authenticated registry, one record per recovery slot, removed with the
slot, re-encrypted by rotation. It adds no new principal — only a key derived from the VMK opens the
record, and the session's cached keys cannot — but it makes a VMK exposure a recovery-key
exposure, and one that rotation does not cure (§5 Revocation, trap 11). What it adds is a
*second showing*, from the Vault page, after a ceremony that recovers the VMK through a YubiKey
or a password — never through the recovery key itself (the ruling: a protector authorises the
showing; kept on 2026-11-29, when the other acts of the Vault page, two aside, came to take a
recovery key's proof), and never through the session's cached keys, which do not include the
VMK (the user's
ruling, 2026-09-07: "the KWK cannot open it, so a protector must open the VMK to authorise a
showing"). Every showing — the first one included — offers the same three ways out: the digits
saved as a text file that the core writes (the page passes a place, never the digits), printed,
or written down; each counts at once, with no second confirmation (ruled 2026-09-09, superseding
2026-09-07's: a user set on leaving is not stopped by one, the recovery key can be shown again
from the Vault page, and at the moment it is first shown the vault holds nothing yet). A
replacement of the recovery keys, whose new recovery keys cannot be shown again before its
commit, asks once before that commit, listing each new recovery key beside the one it replaces
(ruled 2026-10-27, `APP.md` §13).

**X25519 here, not the hardware slot's curve.** An X25519 private key is any 32 bytes after
clamping, so deterministic derivation from a seed is trivial. A NIST curve requires rejection
sampling into `[1, n-1]`, which is fiddly and easy to get subtly wrong. The recovery slot never
touches Secure Enclave, so what fixes the hardware slot's curve (§3) does not apply here. Slot
records already carry a `slot_type` and an algorithm ID, so mixing curves across slot types is free.

Result: **every slot type is asymmetric, and VMK rotation never requires any physical
credential to be present** — nor, since Revision 2, the entangled password: its key is kept
under the VMK (`FORMAT.md` §3.1, §18.1). Rotation can therefore be unconditional and invisible,
which is the only way it will actually happen, and it always re-wraps every way in at once
(`FORMAT.md` §8), the vault file's own earlier state being retired by the commit after it
(`FORMAT.md` R41).

### Revocation

Removing a slot record **revokes nothing on its own.** Anyone who copied that slot record
before the removal can still derive its IK and unwrap the VMK — and since the VMK is
unchanged, so is the KWK, so they can decrypt every DEK including those of files added *after*
the removal.

**Real revocation requires rotating the VMK.** This is what the `IK -> VMK` indirection is
actually for: it does not provide isolation by itself, it makes rotation *cheap*. Rotating the
VMK re-wraps every **archive key** — roughly 60 bytes per archive, not per file, so a vault with a
thousand archives rotates in well under a second — and **no file data is re-encrypted**.

| Depth | Cost | What it actually revokes |
| --- | --- | --- |
| Delete the slot record only | ~1 KB | Essentially nothing |
| **+ rotate the VMK** | ~60 B per archive | **What the removed credential reaches from now on.** It yields only the old VMK, which opens nothing in the current keystore — but an earlier copy it opened also gave up that day's recovery keys and `K_P`, which the rows below take back, and the keys of archives that existed then, which a VMK rotation never changes (`FORMAT.md` §8) |
| + rotate archive keys | index rewrite per archive | Withdraws access to archives whose keys were released to a low-trust machine |
| + replace every recovery slot | a new recovery key to keep, per slot; one act, *Replace recovery keys…*, which rotates in the same commit (`APP.md` §13) | What the escrow of `FORMAT.md` R38 exposed: a holder of the VMK — or of any copy of the keystore and one of its ways in — read every recovery key of that date, and those digits survive every rotation |
| + change the entangled password | one password to memorise; every hardware slot re-wrapped offline, no token present | What `K_P` under the VMK exposes (`FORMAT.md` §18.1): a holder of any generation's VMK read `K_P`, can grind it back to the password, and keeps the second factor for every later generation, since rotation re-wraps `K_P` and never replaces it |

**Rotation is offered on every slot removal and credential change, pre-selected.**

Not silently automatic, and not opt-in either. The reasoning for landing on that default:

- Rotation's entire value is protecting archives created *after* the removal, in the case where
  the old VMK must be assumed to have leaked. Removing a credential is not itself a leak —
  retiring an old YubiKey is routine.
- But **old copies of the keystore are likely to exist** — exports, a copy on a second drive, a
  file that once sat in a synced folder — so "no copy is out there" is an assumption rather than a
  fact. Worse, without rotation an attacker with write access to any copy can splice an old slot
  region back and revive a deleted slot outright (`FORMAT.md` §6.2). Un-rotated removal is
  therefore weaker than it looks, and it fails silently when it fails.
- Yet forcing it every time is friction that users route around by simply never removing stale
  slots — which leaves the credential live, the outcome the ceremony existed to prevent.

**Ask the factual question, not the technical one.** "Also rotate the VMK?" gets skipped because
nobody can answer it. This can be answered:

> **Why are you removing this key?**
> — I still have it and it was never out of my control → rotation not needed
> — Lost, stolen, or I am not sure → rotation strongly recommended *(default)*

**Changing a standalone or entangled password needs its own wording**, since the question above
does not fit it. Without rotation, "I changed my password because I think it leaked" accomplishes
nothing: the old password plus an old keystore copy still opens archives added afterwards.
Default to rotating on any password change.

**The change and its rotation are one commit, and the file keeps no state before it** (ruled
2026-10-27). The slot record goes, or the new password's `K_P` arrives, in the same superblock
flip that installs the new VMK (`FORMAT.md` §8), so a crash, a failure or a lock leaves the old
state whole or the new one, never a removal or a password change without the rotation it was
asked for; and a second commit at once retires the slot region and the superblock copy that
still name the state before (`FORMAT.md` R41), which the withdrawn credential would otherwise
open inside the vault file itself — two such commits where a writer before that rule left a tail
in the live slot region copy. Should that commit fail, the bytes themselves record that it is
owed: no change that writes a slot, an archive record or a secret, and no backup, lands until it
does, each trying to finish it first, while the vault stays readable and the files inside its
archives can still change; the next unlock finishes it before the vault is used. That commit,
and every commit after it, also zero-fills the registry ciphertext no superblock copy names any
more, which the retiring VMK would otherwise still read (`FORMAT.md` R41). On screen the
question names the method, "this YubiKey", "this recovery key" or "this password", since a
YubiKey is never a bare "key" there, and the re-keying answer stands first. A password,
standalone or entangled, is asked whether someone else may know it (`APP.md` §13). Turning the
entangled password on is a credential change too: a copy of the vault file made before the
switch keeps opening with a YubiKey alone, so the rotation is offered, pre-selected, asked as
whether the file could have been copied. Turning it off offers none: the file then opens without
the password anyway, so a rotation would revoke nothing. Replacing the recovery keys is an act
of its own, never folded into a removal: it makes and shows the new recovery keys first, each
kept as any recovery key is, asks once with each beside the one it replaces, and then, in one
commit, adds them, removes every old one and rotates, so no new recovery key is ever kept under
a VMK an exposed recovery key still opens; the removal and the password change point to it in
one chain, the password first, saying when it is needed. Where no YubiKey can prove a slot
change — the vault's only YubiKey is the one removed, or the user says at the enrolment that it
is lost — a recovery key may (ruled 2026-10-27). Since 2026-11-29 every act of the Vault page
whose proof would be a YubiKey's takes a recovery key by the user's word instead (*Use recovery
key instead*), as the lock screen always has (the owner). A recovery key has always opened the
vault's key by itself, and so everything the vault holds; what the ruling adds is the app's
authority. Through the cases above and a YubiKey of their own added first, its holder already
reached most acts of a vault whose password is off; but where the password is on with every
YubiKey and unknown to them, the YubiKey they add inherits it, and while two or more YubiKeys
stood they could not change or turn off that password, re-key, or remove a YubiKey; with one,
only by removing it first with a re-keying removal (the case above). On a vault of two
standalone passwords and no YubiKey they reached no act, a YubiKey being unable to join it.
Since 2026-11-29 the app gives a recovery key, with no YubiKey given up first, the authority of
changing or turning off the password with every YubiKey without its current words, re-keying,
replacing the recovery keys, exporting a backup and removing any unlock method the invariant
allows. Two acts keep a YubiKey's or the
password's proof: the switch to a YubiKey with the same words, which only their typing proves,
and a YubiKey renamed to its default, whose serial only that YubiKey can give. A recovery key
still never authorises a showing of an escrowed recovery key (the ruling of 2026-09-07, kept on
2026-11-29: one paper key would otherwise show every other), held by two locks, since it is the
rule that must not fail: the showing's proof never asks a recovery key, even where the vault's
last YubiKey or password went after the act was asked for, and the escrow is opened only for a
handle a YubiKey or the password opened (the rename audit of 2026-11-29). A YubiKey enrolled
with a recovery key can show one: so the replacement also asks the user to remove any unlock
method they did not add.

No rotation is deferred since Revision 2: every way in is re-wrapped from stored public keys
and the kept `K_P`, so a rotation that commits re-wraps every way in at once (`FORMAT.md` §8);
what the file still holds of the state before is retired next (`FORMAT.md` R41).

**This does not depend on TRIM or secure erasure, once the table's last rows are done.** After
rotation, a slot record recovered from unallocated SSD blocks decrypts to the *old* VMK, which
opens nothing in the current keystore by itself; an old registry recovered beside it is an
earlier copy like any other, whose recovery keys and `K_P` the table's last two rows take back.
Within the vault file the writer leaves neither (`FORMAT.md` R41); on the medium beneath it the
old bytes may stay, which is why those rows matter. Wear levelling and TRIM only become relevant
at the third tier.

**What no design can revoke:** data the adversary could already decrypt at the moment they
took their copy. They had the plaintext available then; nothing done afterwards un-discloses
it. Revocation protects the future, not the past. Say this plainly in the UI rather than
implying that removing a key undoes past exposure.

## 6. Argon2id parameters

- **Memory is the lever, not time.** RFC 9106's first recommendation is `t=1, m=2 GiB, p=4`.
  Prefer raising `m`; keep `t` clamped to 1–4.
- **`p` is part of the algorithm** — changing it changes the output. Fix `p=4` and store it.
  The number of OS threads used to compute may be lower without affecting the result, so a
  dual-core machine still decrypts correctly, only slower.
- **Do not auto-calibrate `t` to the creating machine.** A fast desktop picks `t=6` and a slow
  laptop then takes six seconds.
- **Size against physical RAM, not instantaneous free RAM.** Free memory fluctuates; a vault
  created with 12 GB free must still open when only 3 GB is free.
- Defaults: 512 MB baseline, 1 GB recommended, never more than half of physical RAM.
- Warn when: below 512 MB, above 1 GB (cross-device pain), or above half of physical RAM.
  Refuse anything above physical RAM.
- Check available memory at **both** creation and unlock.

## 7. Two files, three key levels

Byte-level layouts are in `FORMAT.md`; what matters here is the shape and why it is that shape.

```
Keystore file      one per device, in the user's app data directory
   slots  +  encrypted registry of archives and their keys

Archive files      many, anywhere — including places you do not control
   envelope (plaintext archive_id + KID)  +  encrypted file index  +  data
```

```
VMK → KWK → archive key (one per KID) → per-file DEK → file data
```

**Nothing that could unlock an archive is ever written into it.** Encrypted archives are *designed*
to be stored in relatively untrusted places — public cloud, removable media, someone else's
machine — so putting unlock material inside one dismantles the threat model, and would make a
centralised key manager pointless besides.

An archive therefore carries `archive_id` and `KID` in plaintext (so the right key can be found
without trial decryption), per-file DEKs wrapped under the archive key, an encrypted file index,
and ciphertext. **No asymmetric key material**, which is why an archive on its own presents no
target for Shor (§2).

The middle key level is what makes this work: an archive is fully self-describing but locked,
holding everything except the one archive key, which exists only in the keystore.

The file index is encrypted because **filenames leak more than contents do**. A name like
`2026-divorce-agreement.pdf` is the whole story on its own.

**Accepted cost:** separate files leak archive count, sizes and on-disk names, and a plaintext
`archive_id` makes versions of one archive linkable. The alternative — trial decryption against
every known key on every open — is worse.

**Consequence that must reach the user:** without the keystore, every archive is permanently
unopenable however intact the files are, and **the recovery key does not cover this** — it unlocks
*a* keystore, it does not reconstruct one. Keystore export is therefore its own feature, deferred
in design but not in importance; v1 ships a manual export carrying the registry plus **only** the
recovery slot, which is restorable, post-quantum safe, and not useful to an attacker who splices
it (`FORMAT.md` §15). The practical guarantee in the meantime is the slot invariant: at least two
independent ways in.

## 8. File encryption

**One DEK per file, not per archive.** The reason is in-place editing, which is a routine
operation for this product rather than an edge case.

Editing a file inside an archive changes its compressed size, shifting every subsequent byte.
Those chunks cannot be re-encrypted under the same `(DEK, counter)` — that is nonce reuse,
catastrophic for GCM (it leaks the authentication subkey and enables forgery).

| | Editing one 10 KB file |
| --- | --- |
| One DEK per 50 GB archive | rewrite **50 GB** |
| One DEK per file | rewrite **10 KB** |

Secondary benefits: the blast radius of a leaked DEK is one file, a single file can be
exported to someone else, and per-file compression decisions need per-file metadata anyway.

Accepted cost: no solid compression across files, and one index record (~60 bytes) per file.
100k files is ~6 MB of index, which is fine; a million would need rethinking.

### Chunked AEAD (STREAM)

- **AES-256-GCM**, 64 KiB chunks. Windows x86-64 always has AES-NI, making this several times
  faster than ChaCha20-Poly1305 on multi-GB archives.
- Nonce = 11-byte **little-endian** counter + 1-byte final-chunk flag (`0x00` / `0x01`),
  following the STREAM construction used by age and Tink but with this project's one byte order
  (FORMAT.md §1; age's is big-endian). The counter prevents reordering; the final flag prevents
  truncation. Reaching EOF without decrypting a final chunk is an error, and the reader learns
  which chunk is final from the authenticated `stored_size`, never by trial decryption (R26).
- **Do not invent a construction here.**
- **Do not use CBC or bare CTR.** CTR gives random access with zero authentication, meaning an
  attacker can flip bits in a stored file. CBC additionally brings padding oracles and
  malleability. Neither buys anything chunked AEAD does not already provide. (WinRAR's ability
  to add files to an archive comes from its per-file block layout, not from its use of CBC.)
- Chunk-size trade-off: the 16-byte tag costs 0.024% at 64 KiB and 0.39% at 4 KiB, and a seek
  wastes at most one chunk. 64 KiB is the sweet spot; below 16 KiB there is nothing to gain.
- Store both lengths in the authenticated index: `stored_size` fixes the STREAM framing, and so
  which chunk is final — for compressed files too, where `orig_size` says nothing about the
  chunk count; `orig_size` sizes the plaintext the caller sees.
- **Any modification to an existing file mints a fresh DEK.** This is the rule that makes nonce
  reuse structurally impossible rather than merely avoided by care.
- Put an **algorithm ID in the header** so ChaCha20-Poly1305 can be added later without a
  format break (it is the better choice on ARM, which matters if §12 happens).

### Random access and streaming

Chunked AEAD already supports random access: to read `[a,b)` decrypt chunks
`floor(a/C) .. floor(b/C)`. No cipher change is needed for streaming playback.

The real obstacle is compression, not encryption — zstd's sliding window means a single stream
must be decompressed from byte zero. This is moot in v1 given the compression policy in §9.

To hand a stream to an external player without a temp file: a **loopback HTTP server on
127.0.0.1** with Range support, a random port, an unguessable path, torn down when the player
exits. Range requests map directly onto chunks, so scrubbing only decrypts what is watched.
Note that any local process can reach 127.0.0.1 — the unguessable path is the actual access
control, not decoration.

**Known limitation, same family as trap #6:** streaming avoids *our* temp file, but not the
player's. Media players keep recently-opened lists, generate thumbnail caches, and buffer to their
own disk cache. The URL becoming useless once the server stops is not the problem — **cached
decoded content is plaintext on disk**, written by a process outside our control. Say so rather
than implying that streaming keeps plaintext off the disk entirely; it keeps *our* plaintext off
the disk, which is a narrower claim.

## 9. Compression policy

- **Do not compress incompressible data.** Video, audio, images and existing archives gain
  0–2% from zstd and lose clean random access in exchange.
- **Detect by sampling, not by extension.** Compress a 64–256 KiB sample at level 1
  (microseconds); if the ratio exceeds ~0.95, store raw. An extension allowlist is a fast path,
  not the decision — `.bin` and `.dat` could be anything, and PDFs vary wildly.
- **Sample several offsets, not just the head.** A PDF with embedded images has a compressible
  header and an incompressible body; judging from the first 256 KiB alone gets it backwards.
  Three samples — start, middle, and a point two thirds in — cost microseconds and are far more
  representative. A file up to three samples long (768 KiB) is compressed whole instead — no
  dearer than the samples it replaces, and exactly representative — and judged on that one
  ratio. **For the three-sample case the decision is the median of the sample ratios, not their
  mean**: a
  mean lets one compressible header vote a file of images into zstd (a text head at 0.35 and two
  image samples at 1.0 average to 0.78, which reads as "compress"); the median says 1.0, raw. The
  price is the mirror case — a compressible middle between two incompressible thirds is stored
  raw and loses the space it could have saved — which costs space only, never random access.
- Consequence: **v1 does not need the zstd seekable format at all.** The files worth seeking
  into (video, audio) are exactly the files stored uncompressed. Seekable zstd can be added
  later behind the algorithm ID, when someone genuinely wants to seek inside a 20 GB
  compressed log.
- For many small compressible files, zstd **dictionary training** recovers most of what solid
  compression would have given while keeping per-file independence. The dictionary is stored as
  encrypted metadata in the container.

## 10. Session model

The product is a *manager*: demanding YubiKey + PIN + touch + password for every archive opened
would be unusable. The global KWK is therefore cached after unlock.

**This is a conscious trade.** A cached KWK unwraps every archive key, so the cache window exposes
the whole vault, not merely the archive in use. Per-archive KWK derivation
(`HKDF(VMK, "wrap" || archive_id)`) was considered and rejected for exactly the UX reason
above. It remains available if the trade is ever revisited.

**Cached:** KWK, DB key, Metadata key.
**Destroyed immediately after use:** VMK.

Destroying the VMK while keeping the KWK is not cosmetic. An attacker who dumps memory holding
only the KWK gets a one-time snapshot of the contents. An attacker who gets the VMK can **add
their own YubiKey as a legitimate slot** and retain silent, permanent access — and, since
`FORMAT.md` R38, read every recovery key, which no rotation revokes: a suspected VMK exposure is
answered by replacing every recovery slot with a rotation in the same commit (*Replace recovery
keys…*) and by changing the entangled password with a rotation of its own (§5). Least privilege
applies to key caching, and the reveal ceremony is the one place besides a slot change where the
VMK is recovered at all.

### Timeouts

Both are required:

- **Idle timeout, ~10 minutes.** This is the one that matters. The common real exposure is
  unlocking and then walking away, which an absolute cap does nothing about.
- **Absolute cap, ~1 hour**, regardless of activity.

### Lock triggers

In rough order of how often they actually fire:

1. **Workstation lock / session switch** (`WTSRegisterSessionNotification` →
   `WM_WTSSESSION_CHANGE`). Most frequent and most reliable. Do not omit this one.
2. Manual lock from the UI
3. Idle timeout, absolute timeout
4. Display off (`GUID_SESSION_DISPLAY_STATUS` → monitor off, the trigger that actually fires
   on Modern Standby machines, where `PBT_APMSUSPEND` never does) and classic suspend /
   hibernate (`PBT_APMSUSPEND`) — the second is best effort, see §2; the handler zeroes the
   keys synchronously, since the process may be frozen ~2 s later
5. Application exit

On vault close, also destroy the decrypted index and the Metadata key.

### An already-open archive when auto-lock fires

Auto-lock destroys the KWK and the VMK and blocks opening anything new. Archives already open
stay usable until closed, so a running stream or an in-progress edit is not killed mid-flight.
An open archive has **no timeout of its own** (ruled 2026-09-10, reversing the earlier rule that it
must, lest "keep it open" bypass the session timeout): it stays open until the user closes it
— its *Close*, the rail row's ×, another archive opened, *Delete archive…*, or the window closed;
a visit to another page does not (ruled 2026-10-18, `APP.md` §2.3) — and is then closed, its DEKs
destroyed, unless a preview body is
still in flight, in which case it drains, below (`APP.md` §2.3, §4). What the earlier rule feared is answered differently: the session timeout guards the keystore
and the way to every other archive, and an archive open on screen is the user's deliberate,
visible state, closed when the user closes it; a timer that closed it under the user's eyes was
cutting work off for nothing. The concession is stated plainly, not hidden behind "visible": an
archive the user has not closed — the window minimised to the taskbar, a desktop walked away
from, another page shown — stays open past the vault's lock, and whoever sits down at that
desktop can use its page (§2 lists it). Closing the window is not that: it goes to the tray, is
destroyed, and closes every open archive (`LeaveAll`, `APP.md` §2.3, §2.4), so a closed window
never keeps a key in memory. A *Close* with a preview body in flight drains rather than closes:
no new request, no operation, closed after the last body (`APP.md` §2.3, §4). *Force close*,
offered while it drains, is the kill switch, readers or not.
Since 2026-09-09 an archive is clean between operations — every add, delete, rename, move and
folder creation is its own transaction, committed at its end, and a running one can be cancelled
(`APP.md` §2.3) — so a close never loses anything; the staged model with its Save / Discard
prompts and its per-archive cap is gone, as it is from every archiver the user compared.

### A result that arrives late

The session's mutex is never held across unbounded file or card work — an open, a copy, a
rename, a card; what it is held across is named at the end of this section — so the result of
each arrives after other things may have happened: a lock,
another vault selected, an import. There is no session-wide generation that every result is
stamped with (ruled 2026-12-10, `DECISIONS.md`, the selection's races;
`research/selection-races.md` is the review). Each result is checked, in the hold that writes
it, against what identifies its vault at that site:

- one that carries a handle — a successful open, an unlock, a lock's refresh — against the
  handle's own vault ID and path: while the handle is open, no other reading of that path
  exists in this process;
- an open that failed or found its file busy, and one that would move the selection to another
  path, against one counter of publications, which the open alone reads and which names no
  vault, no unlock and no session;
- an archive's open, where it is installed, against a usable session of the same vault — the
  vault ID it began with at its path, so a lock and an unlock of that vault in between let it
  land — and
  a ceremony's result — a merge's converted records included — against its latch and its
  cancel;
- a registry write an act on an archive ends with — a receipt, a verification's hash, a
  rotation's key version, a new archive's record, a deleted or forgotten record, a moved path —
  against the vault the act began under, its vault ID at its path, carried by the handle, the
  reservation, the owed receipt or the act (ruled 2026-12-11, `DECISIONS.md`, the vault's
  identity at registry writes; `research/vault-identity.md` is the specification): a lock and
  an unlock of that vault, or a re-key, let it land; under any other vault, a copy of its file
  at another path included, it is written nowhere;
- `settings.json` by one writer lock, taken before the mutex and never under it, so that once
  every writer has finished the file is memory as it stands if the last write landed, and the
  warning for a selection that could not be saved follows the writes in their order;
- and against another process, where only the file system can decide: a vault file is placed
  with a move that does not replace, so a file that arrived after the last look is refused or,
  with the user's consent to replace, kept as a copy first.

The work the mutex is held across is named in the same entry: the registry's commit, a vault
handle's `Close`, and an archive's `Close` where nothing reads the archive — no reader is
counted, so the close waits for nobody's read. A handle something still reads is never closed
under the mutex (ruled 2026-12-10, `DECISIONS.md`, an archive's close off the mutex;
`research/archive-close.md` is the specification): where the caller can wait — the user's
*Close*, a compaction's end — it closes the handle itself with the mutex free; where it cannot
— another vault's publication, the exit — the handle is cut with one atomic store, so that
every body's next read and every new reader are refused, taken out of the open archives, and
closed by a goroutine of its own that holds the handle's turn until it is closed. The view a
commit ends with is taken from the archive before the mutex, so the mutex takes an archive's
own only for that close and for a handle its opener alone holds.

### Making the unlocked state visible

- A banner with a countdown while the vault is unlocked, with a one-click **Lock now**.
- **The tray icon must change** when unlocked. When the window is minimised the banner is
  invisible, and a reminder nobody can see is not a reminder. It has three states, not two:
  locked, locked with archives still open (their listings and previews still serve plaintext),
  unlocked — each with a light and a dark icon set together.

### The token ceremony, in the order the user experiences it

With the vault's entangled password on, the password and the PIN are typed together on one card;
the PIN is verified at the card before the password is used, so a wrong PIN moves nothing, and
the touch follows (`APP.md` §6); a wrong password is known only after the touch — nothing can
verify `K_P` before the VMK is reached, and nothing may, since a verifier would be an offline
oracle for the password — so the attempt keeps the touch's `H` for five minutes and the retry
costs neither PIN nor touch (`APP.md` §2.2). PIN first, then touch: the YubiKey asks for a touch only after the PIN has been accepted, and the
person who just typed the PIN is then waiting with no cue (observed 2026-09-04 — "left standing"
after the PIN). The moment the PIN is accepted the UI must switch to an unmistakable "now touch
the key" prompt. Before asking for the PIN it must show the retries remaining: the counter is 3,
and a blocked PUK means a PIV application reset that destroys every slot, including keys the user
keeps on the same token for other purposes. One case the counter cannot be read in: a card that
is already PIN-verified answers the empty VERIFY with success instead of a count (the count is
then at its maximum, since a correct PIN restores it). A prompt in that state — PIN policy
*always* on a card verified moments ago — says the count is not readable, never "0 left", and
a blocked PIN is never prompted for at all (`internal/piv`, `PINStatus`).

**One YubiKey at a time.** With more than one YubiKey inserted the UI asks for all but one to be
removed before anything is tried — the behaviour Windows and the FIDO stack already train users
in — rather than guessing among readers. Which slot on the token holds the key is not stored
anywhere: the unlock scans 9d first, then the retired slots 82–95, by public key from metadata
(no PIN, no touch), and reports a token that holds none of the keystore's keys. What the lock
screen shows the user is the slot's `label`, typed at enrollment; no serial number travels in
the keystore (the user's ruling, 2026-09-05).

### The WebView boundary

The UI is a WebView2 (Wails v3, §14). **Keys never cross into the WebView.** Anything handed to
the renderer lives in a JS heap that cannot be zeroed. One scoped exception: the recovery key
crosses at a human's request only — shown at generation, shown again when a ceremony has
recovered the VMK through a protector (the escrow of `FORMAT.md` R38), typed at entry — because
there is no other channel to a human; a copy saved to a file is written by the core, addressed
by a handle, so the digits never ride a bound call; no other key ever does, and the four typed
secrets (PIN, password,
recovery digits, management key) travel on the raw message channel, never as bound-method
arguments, which Wails stringifies and can log (`APP.md` §1). Send the index one screenful at a time
rather than handing over the whole decrypted file list. The WebView2 also has a disk cache of
its own — trap #13 in §11: nothing decrypted is served to it without `no-store`. Destroying the
window on the way to the tray (provisional from 2026-09-04, decided by use 2026-09-13, §14)
additionally discards the renderer's copy of whatever was on screen.

### Dependency on full-disk encryption

Because hibernation defeats `VirtualLock` unconditionally, the vault's at-rest guarantee partly
rests on the system volume being encrypted. This section once said the application should
**detect whether the system volume is BitLocker-protected and warn if it is not**; that was
struck on 2026-09-13 (`DECISIONS.md`, "Before the phone"): no unelevated mechanism was measured
— the documented one is administrator-only — and the product never asks for elevation. What
remains is advice, in the product as §2 asks: the import dialog says a vault used where it lies
belongs on a BitLocker-protected fixed drive, and that removable media and network shares are
outside Enfold's protection. The same reasoning applied to crash dumps, and that half was built:
Windows Error Reporting is off for the process — `SetErrorMode` with `SEM_NOGPFAULTERRORBOX`
raises no report for the process's own faults, and `WerAddExcludedApplication`, per user and
with no elevation, excludes the executable from the rest, best effort — a failure is only logged,
and a path at or past `MAX_PATH` is excluded by base name (`wer_windows.go`). WER's local dump
collection is configured by an administrator, independently of both, and stays outside the
promise; the retained secrets themselves live in `internal/secmem`'s `VirtualLock`ed pages
outside the Go heap (§14).

### Process hardening still open

- **Microsoft-signed DLLs only.** Whether `SetProcessMitigationPolicy` with
  `ProcessSignaturePolicy` is worth enabling. It blocks a class of injection, but this process
  loads foreign code by design: the common file dialogs host shell extensions, OLE drag and
  drop goes through the shell's handlers, and anti-malware (Kaspersky, on the development
  machine) loads its own module into the process. A refused module breaks a feature or the start,
  so it must be tested with those present before it is ruled, not decided on paper. It is
  hardening, not a boundary — see §2 on same-user isolation. Moved here from `SYNC.md`'s open
  items on 2026-10-14: nothing about it is specific to sync.

## 11. Traps checklist

Correct in this document, and easy to lose during implementation.

1. **Destroy the ephemeral private key `esk`** after creating a slot, and never persist it.
   `ECDH(esk, PK_YK) == ECDH(SK_YK, epk) == H`; leaking `esk` removes the hardware entirely.
2. **Validate `epk` before sending it to the YubiKey.** It comes from the keystore slot record, so a
   malicious file controls it. Yubico's documentation says the key *ideally* checks that the
   point is on the curve — that is not a guarantee. Go's `crypto/ecdh` validates in
   `NewPublicKey`; do not hand-roll with the raw `elliptic` package.
3. **Argon2 parameters, `epk` and `salt` all go in the AEAD's AAD**, or downgrade attacks work.
4. **Rewriting a file mints a new DEK.** Never reuse a `(DEK, counter)` pair.
5. **Superblock writes are atomic**, or a crash bricks the container.
6. **Plaintext must not reach a temp file** during preview. For executables, where streaming is
   impossible, tell the user plainly that a plaintext copy is being written — and note that
   secure deletion on an SSD is unreliable (wear levelling, TRIM). Prefer a temp location on an
   encrypted volume.
7. **`VirtualLock` does not protect against hibernation.** It locks pages into the working set,
   which bounds `pagefile.sys` exposure only.
8. **Compression before encryption leaks length information** (CRIME/BREACH class). Acceptable
   for an archive manager, but make it a documented per-archive choice.
9. **The slot invariant is a predicate**, evaluated on every mutation — not a one-time check.
10. **Reserve `pack_id` and a per-archive `policy` field in the index now.** Small-file packing
    and "this archive always requires full authentication" are both v2 features that cannot be
    retrofitted into a format with no room for them. Both were reserved: `pack_id` in every
    file record of the archive index (`FORMAT.md` §11), written as zero and ignored on read,
    and `policy` in the keystore's archive record (`FORMAT.md` §7.1). `pack_id` is still only
    that; `policy` is not. Since 2026-09-06 bit 1 is `hidden` and bit 2 `no_compression`, and
    since 2026-09-08 bits 3–5 carry the archive's zstd level — all three written and honoured.
    Only bit 0, `always_require_full_auth`, remains the v2 feature it was reserved for: defined,
    kept by Import records when either side carries it, shown in the archive's details, and
    enforced by nothing (`SCOPE.md`: no per-archive authentication policy in v1). Bits 6–31 stay
    reserved.
11. **Removing a slot revokes nothing until the VMK is rotated.** Anyone holding an earlier copy
    of the slot record still reaches the unchanged VMK and therefore every archive key, including
    those of archives created afterwards — and with write access they can splice the old slot
    region back outright, and such copies are likely to exist. Rotation is pre-selected on every
    removal, every password change and turning the password on, and since Revision 2 none is
    deferred (§5, Revocation). Since `FORMAT.md` R38 a VMK that leaked read every recovery key
    too, and rotation does not revoke those: replacing every recovery slot does — one act that
    rotates in the same commit (`APP.md` §13).
12. **The keystore must never go to public cloud storage**, and the storage layer should be
    BitLocker-encrypted. This is the only mitigation for the post-quantum exposure in §2, and
    BitLocker is volume-level — it does nothing for a file uploaded off that volume
    (`FORMAT.md` §16).
13. **The WebView2 disk cache.** The browser engine caches what it fetches in its user-data
    folder. Every loopback response that carries decrypted content — the media-preview stream
    above all — must be `Cache-Control: no-store`. That header is the whole defence: Wails v3
    exposes no cache-disable or in-private option (the WebView2 APIs for them sit in its
    `internal/` packages; found on beta.16, and still so on beta.20, pinned since 2026-09-13,
    whose public browser options are the profile and runtime paths and the Chromium flags
    `EnabledFeatures`, `DisabledFeatures` and `AdditionalBrowserArgs`), and Chromium flags are
    unsupported in production per Microsoft. The profile lives in a directory the app owns
    (`%LOCALAPPDATA%\Enfold\WebView2`), swept at startup and deleted best-effort at exit;
    the core keeps nothing of the user's inside it (`APP.md` §3, `swept_place`, ruled
    2026-12-12);
    nothing clears it at lock. Inspecting that directory after a preview is a release gate,
    re-run whenever the pinned beta moves — and due again since the move to beta.20, which no
    inspection on record has covered.
    Otherwise decrypted content is written to disk by a component that is not this program.
    The same rule forbids any preview surface that offers a browser-provided save or print:
    the native context menu is disabled and the Edge PDF viewer is not used (`APP.md` §4). The
    recovery key's dialog is the one page surface with a browser output — `window.print()` over
    a stylesheet that prints the key's sheet and nothing of the app around it (`APP.md` §3
    Keys): a recovery key is
    meant to leave the machine; a preview never is.
14. **The token's PIN-once state outlives our connection.** Measured 2026-09-04 on a YubiKey
    5.7.4 (`DECISIONS.md`): after a VERIFY the card stays verified until Windows powers it down,
    which happens **10 s after the last application disconnects** — piv-go disconnects with
    `SCARD_LEAVE_CARD` and never resets. In that window any process on the machine can use the
    9d key without the PIN; touch is the only barrier. Whatever PIN policy is finally chosen
    (open, `SCOPE.md`), the unlock path must not leave a verified card behind it. Built in
    `internal/piv`: a `Card` is the exclusive connection (holding it is one session mechanism),
    and `Close` resets the card — on the exclusive handle itself since 2026-09-07 (trap 27),
    and before that through the package's own winscard connection, a *shared* connect dropped
    with `SCARD_RESET_CARD`, which another program holding the card exclusively *can* refuse
    (`SCARD_E_SHARING_VIOLATION`), as the takeover audit found — whenever a PIN went through
    the Card or a verified state was used; if the reset cannot be done and the card answers
    "verified", `Close` says so (`ErrResetFailed`, `Card.ResetFailed`) and the UI warns. `Open`
    resets too, so every Card starts unverified. The gap between piv-go's disconnect and a
    second connection's reset was called sub-millisecond and accepted here; trap 27 measured
    it winnable, and it is gone.
15. **Rotation re-wraps into stored public keys — verify the slot region first.** §8 step 4
    re-wraps the new VMK to each slot's stored `slot_pubkey` / `mlkem_ek` with no credential
    present. The slot region is only checksummed, so a substituted public key would receive the
    new VMK. The registry carries an authenticated SHA-256 of the slot region (`FORMAT.md` R25);
    verify it after every unlock and refuse to rotate, re-wrap or mutate slots while it
    mismatches. Found by the `internal/kdf` review on 2026-09-05, one layer before the code that
    would have had the bug.
16. **Cap the zstd decoder from the index and from constants, never from the frame.** An
    archive is untrusted input; a zstd frame declares its own window size and its own content
    size, and a hostile one can demand a 512 MiB window or expand without bound. The bound that
    matters is the reader's own: a frame's window may not exceed the smallest power of two above
    the record's `orig_size` (R27) — content cannot reference further back than it is long, and
    our writer, always told the size, never asks for more — so the decoder's allocation is
    bounded by the record, and a 10-byte frame for a 10-byte file costs the decoder a 1 KiB window
    — a few kilobytes of buffers — not 512 MiB.
    `WithDecoderMaxWindow` and `WithDecoderMaxMemory`, both set to the 512 MiB ceiling, are the
    library-side backstop. Do **not** set `WithDecoderMaxMemory` to `orig_size`, as an earlier
    version of this trap said: in streaming mode it is a *window* cap, not an output cap, and
    since the header window is always the power of two *above* the content it would reject every
    frame this program writes. The exact output length is enforced by counting against
    `orig_size`, plus the header's declared content size when the format carries one — never by
    a decoder option. The same reasoning as R24: the parameters are read before anything proves
    them honest.

17. **An error from a STREAM reader means discard, not keep.** Chunks authenticate one at a
    time, so a sequential reader can hand out 300 KiB of authentic plaintext and then fail on
    the chunk after it. Anything that materialises a file — extraction, preview spooling, an
    export — builds into a temporary and renames it into place only after the reader returned a
    clean end (`io.EOF`), and never presents the prefix as the file. The reader's side of the
    bargain is that it never reports a clean end before the final chunk has authenticated (R26),
    so "read to EOF without error" is the whole acceptance test.

18. **A re-wrap must not touch the record until it has succeeded.** Re-wrapping a slot replaces
    `epk` (and `mlkem_ct`), the nonce and `wrapped_vmk` together; a refused or failed re-wrap must
    leave every byte as it was, or the slot is unopenable — its old wrap authenticated against
    the old `epk`. The keystore layer's first deferred rotation replaced `epk` before discovering
    it had no password, and the slot it meant to leave stale never opened again. Build the new
    record in a copy and assign it whole.

19. **Retired (Revision 2).** `rewrap_stale` and R29 are gone: no rotation lacks a slot's secret
    any more, so no bit of `flags` sits outside the slot AAD (`FORMAT.md` §6.1), and a generation
    inside `wrapped_vmk` that is not the superblock's is tampering (§6.2), not a hint.
20. **The allocation pool is not the published free map.** The map a commit writes lists what
    the new state does not use, including what the commit itself just freed. A writer that
    allocates from that map overwrites, one commit later, the very extents the losing superblock
    copy still references — its index, its free map, the files it had — and the A/B pair
    protects against nothing but a torn write of the current commit. Freed extents are
    quarantined for one further commit (`FORMAT.md` R31), reader-held extents for as long as
    the reader lives, and nothing is truncated but a reservation the transaction made itself.
    Three independent design critiques found this before a line was written; the keystore's
    trim bug was the same mistake in miniature.

21. **Re-key the registry before the archive, never after.** An archive re-sealed under a key
    that only exists in RAM is lost on the next crash; a registry that holds a key the archive
    has not adopted yet is harmless, because the reader tries every kid it knows (`FORMAT.md`
    R33). The same shape as trap 18: the irreversible write goes last. The registry is the one
    the archive was opened under, and only while its handle is the installed one (ruled
    2026-12-11).

22. **A reused token key must have exactly the policies we would generate: touch *always*, PIN
    *once* or *always*.** The reject list ("RSA, P-256, touch=never" since `FORMAT.md` Revision
    3; `DECISIONS.md` of 2026-09-04 wrote "RSA, P-384, touch=never" while the slot was P-256) is
    illustrative; the rule is the invariant. Touch *cached* releases the key for 15 s after one
    touch — an oracle for anything on the machine during that window; PIN *never* drops the PIN
    factor the hardware slot's derivation is defined after (`FORMAT.md` §3); the Bio *match*
    policies cannot be driven without fingerprint support. `piv.KeyInfo.Usable` is that
    predicate, used at enrollment and asserted again when a `Token` is made, so a slot record
    can never name a key the unlock would then refuse. A key that fails it is left alone and
    ours goes into an empty slot — never over it (found by all three design critics,
    2026-09-05). Since `FORMAT.md` Revision 3 a key the token reports as imported is passed over
    the same way (`piv.KeyInfo.Adoptable`: `Usable` and generated on the token), and a key that
    passes is looked for in 9d, then 82 to 95, before one is made.
23. **Status word `6982` is overloaded.** The card answers "security status not satisfied" both
    for a missing touch and for an unsatisfied PIN policy (and, on the management-key path, a
    failed challenge). The package maps it by call site — `ErrManagementKey` inside `Generate`,
    and on the ECDH path it asks the card afterwards with the retry-free empty VERIFY: still
    verified means the touch (`ErrTouch`), not verified means the PIN (`ErrPINRequired`). Do not
    quote a touch timeout: Yubico documents 15 s only for the *cached* touch window; the wait for
    a touch is observed, not specified — 14.3 s on a 5.7.4 (2026-09-07). **A touch wait cannot be
    cut short from the host.** Measured with `tools/pivtool touchabort` on the test key: while
    the GENERAL AUTHENTICATE waits for the touch, `SCardCancel` on the context is accepted and
    does nothing to the transmit, and `SCardDisconnect` — with a reset or without — from another
    thread queues behind the transmit and returns with it, when the key gives up. Yubico's .NET
    SDK says of its own touch notification that "there is no cancelling", only the timeout. FIDO
    cancels at once because CTAPHID has a cancel message; CCID has no counterpart. So the wait
    is not cut short — it is *left*: the call outlives its ceremony as a pending touch that the
    next ceremony for the same VMK adopts, and that ends on its own when the card answers
    (APP.md §2.2). Nobody stands still for it, and nothing on the page says "cancelling".
24. **piv-go's `Open` leaks an exclusive connection** when the card is pulled between connect
    and transaction, or when the PIV SELECT fails (v2.6.0 `piv.go:172–179`) — the handle is
    unexported, and the lock lasts until the process exits, a tray process's lifetime. Every
    reader is probed first over the package's own PC/SC connection (SELECT, GET VERSION, reset
    disconnect) with typed errors from the real return codes (`ErrBusy`, `ErrNoCard`,
    `ErrNoPIVApplet`, `ErrUnsupported`), so piv-go is only handed a reader that just answered.
    Never retry a reader in a loop after a failed `Open` — except for a few seconds on a
    sharing violation, which is Windows' own services taking the card for a moment.
25. **The host resets an idle exclusive connection.** Measured 2026-09-07 on a YubiKey 5.7.4
    over winscard (`tools/pivtool idle`): an exclusive connection that carries no APDU survives
    5 s and is reset before 6 s — the next request answers `SCARD_W_RESET_CARD`, "the smart card
    has been reset" — and the reset clears a verified PIN; a probe every 4 s (an empty VERIFY)
    keeps it alive indefinitely. (It is the transaction's timer: Microsoft's `SCardBeginTransaction`
    remarks say a transaction held for more than five seconds with no operation on the card
    resets it, and piv-go holds a transaction for the connection's life.) The first hardware test lost every create and unlock whose PIN
    took longer than five seconds to type, because the card was held across the prompt. Rules:
    the operation lock is released while a prompter waits, so the caller can probe the card every
    3 s meanwhile — which is also how a key pulled during the prompt is noticed within 3 s — and
    a `SCARD_W_RESET_CARD` met by a request is answered by reconnecting (same reader, the serial
    checked) and repeating the request once, since the request it swallowed never reached the
    card; a PIN already collected is used again without a prompt. A close during a prompt no
    longer waits for the user: the operation finds the Card closed when the prompt returns.
    The reconnect probes the reader first, as `Open` does (trap 24), and retries a busy card
    briefly; when the card cannot be reopened the Card is *lost*: every later operation answers
    `ErrNoCard`, and its Close disconnects and resets nothing — the reset cleared the card. The
    operation resuming after its prompt *waits* for the operation lock (the caller's probe may
    hold it that instant) where every other entry refuses. A prompter's error keeps its identity
    under `ErrCancelled` (`%w: %w`), and so does the adapter's wrap: the app's "key gone" is
    recognisable at the far end of the round trip.
26. **A pulled key answers with Win32 codes first.** Seen in the fourth hardware test
    (2026-09-07, the app's log): a key pulled with a request on the wire fails that request with
    a Win32 device error from the CCID driver — `SCardTransmit` returned `ERROR_GEN_FAILURE`
    (0x0000001f, "a device attached to the system is not functioning") to piv-go's VERIFY, and
    `ERROR_BAD_COMMAND` (0x00000016) to the package's own preflight — and only afterwards does
    the resource manager notice the reader go, at which point the *next* request answers
    `SCARD_E_SERVICE_STOPPED`, because the last reader took the Smart Card service down with
    it. piv-go prints a code it has no text for as "unknown pcsc return code" and the package's
    message table had no entry, so the ceremony failed as *internal*. Two tables, one per
    layer, and a rule scoped by call:
    - The package's own layer (`scError.sentinel`, by number, and it knows the call): the
      facility's codes as before (`NO_SERVICE`, `SERVICE_STOPPED` → `ErrNoService`;
      `NO_READERS_AVAILABLE`, `UNKNOWN_READER`, `READER_UNAVAILABLE` → `ErrNoReader`;
      `SHARING_VIOLATION` → `ErrBusy`; `W_RESET_CARD` → `ErrCardReset`; `NO_SMARTCARD`,
      `W_REMOVED_CARD`, `W_UNPOWERED_CARD`, `W_UNRESPONSIVE_CARD`, `PROTO_MISMATCH`,
      `COMM_DATA_LOST` → `ErrNoCard`) plus `NOT_READY` (0x10), `COMM_ERROR` (0x13) and
      `UNEXPECTED` (0x1F) → `ErrNoCard` and `SYSTEM_CANCELLED` (0x12), `SHUTDOWN` (0x18) →
      `ErrNoService`; then any code outside the facility (`0x8010xxxx`) from a call that
      addresses a card or a card handle — connect, begin, transmit, status, end, disconnect — is
      the device gone, `ErrNoCard`, while the same from `SCardEstablishContext` or
      `SCardListReaders` is the service or the session, `ErrNoService`: Microsoft's own return
      table has one non-`SCARD_` entry, `ERROR_BROKEN_PIPE`, "a smart card operation in a remote
      session" without redirection, and the waiting state treats no service as no reader. The
      facility's codes that name this program's own mistakes — `INVALID_HANDLE`,
      `INVALID_PARAMETER`, `INVALID_VALUE`, `NOT_TRANSACTED`, the internal errors — stay
      unclassified: a bug is not a removal.
    - piv-go's layer (`mapErr`, by text, since its error type is unexported and it prints the
      codes it knows by their message): the rows as before plus "not ready to accept commands",
      "an internal communications error has been detected", "an unexpected card error has
      occurred" and "a communications error with the smart card has been detected" → `ErrNoCard`,
      "cancelled by the system, presumably to log off or shut down" and "aborted to allow the
      server application to exit" → `ErrNoService`; and a message of the form "unknown pcsc
      return code 0x…" — the number masked to 32 bits, since piv-go prints an `int64` — whose
      code lies outside the facility is `ErrNoCard`. Every piv-go call runs after the package's
      own preflight of the reader, so a Win32 code from piv-go's own context or connect is the
      same moment's failure and the caller waits for the key again; harmless.
    - A reset on Close the long way (trap 27) that cannot connect because the card or the
      reader is not there (`ErrNoCard`, `ErrNoReader`) is not a failed reset: an unpowered card
      holds nothing of ours. No service (`ErrNoService`) is the same verdict only after two
      seconds of retries: Windows stops the Smart Card service when the last reader leaves — the
      fourth test's log shows the key's removal taking it down — so a service that stays down is
      a reader that is gone. The one case this misjudges is an administrator restarting the
      service with the key still in, which is not measured (it needs an elevated shell). A
      connect refused because another program holds the card is retried for the same two
      seconds and then warns, as before.
27. **The release gap is winnable; the reset goes on the exclusive handle.** Measured 2026-09-07
    on the test key (YubiKey 5.7.4, `tools/pivtool hold` against `tools/pivtool probe` from a
    second process; DECISIONS "Takeover audit"): *while this program holds the card* — PIN
    verified and idle with keep-alive probes, or inside the touch wait — `SCardConnect` from
    another process answers `SCARD_E_SHARING_VIOLATION` in shared, exclusive and direct mode
    alike: nothing reaches the card. *When the process is killed*, the resource manager resets
    the card at the cleanup of its exclusive connection: killed while idle-verified, the next
    connection finds it unverified within milliseconds; killed inside the touch wait, the card
    stays "in use" until the GENERAL AUTHENTICATE runs out on its own (about 11 s more), then
    unverified. *At the release*, however, the two-step close the package had — piv-go's
    `SCardDisconnect(SCARD_LEAVE_CARD)`, then a fresh shared connection that disconnects with
    `SCARD_RESET_CARD` — leaves the card powered, PIN-verified and unowned between the two: a
    process spinning on `SCardConnect(EXCLUSIVE)` won that gap in one run of five, found the
    card **verified**, and this program's reset then failed with a sharing violation (the
    `token.reset_failed` warning, honest but late). With `SCardDisconnect(SCARD_RESET_CARD)`
    on piv-go's own exclusive handle — reached by reflection, `interrupt_windows.go` — the
    spinning process connected only after the reset in fourteen runs of fourteen (eight idle,
    one across the touch wait's end, six in the experiment before it shipped), always
    unverified. Rules: `Card.Close` resets on the exclusive handle first and falls back to the
    two-step release only when the handle cannot be reached or reset (a piv-go that renamed
    the field, the card gone); piv-go's own close afterwards answers `ERROR_INVALID_HANDLE`
    for its disconnect and still frees its context, which is ignored. A card left verified by
    a version of piv-go the reflection cannot read would be reported by the fallback's warning
    as before. The measurement tools stay in the tree (`hold`, `probe`, `Probe`, `ProbeSpin`).
    From the audit that followed (DECISIONS "Takeover audit", the audited paragraph): the long
    way connects *exclusive* now — so a program that won the gap makes the connect fail rather
    than share the card while it is reset — retrying a busy card and a stopped service for two
    seconds, asks the card whether it is verified, then resets; measured on purpose
    (`hold -release twostep`, five runs) the spinning process won the gap twice and held a
    verified card for the length of its own connection, and the retrying connect reset the card
    once it let go — the long way recovers from a momentary intruder and warns of a persistent
    one, and the handle path had no gap in seventeen runs of seventeen. A reset on the exclusive
    handle is trusted from its return code — nobody else is on the card — and the numbers are
    its confirmation. The layout the reflection depends on is pinned by `TestPivGoHandleLayout`
    (hardware-free, `-short`), so a piv-go bump fails there rather than sending every release
    the long way in silence; a release that did go the long way is said in the core's log ("the
    key was released the long way"), never inferred. And a ceremony that ends with a card still
    held — only a panic leaves one — releases it at its end rather than leaking the exclusive
    connection for the life of the process.
28. **Never delete an archive file by its name.** `last_path` is a hint (FORMAT §7.1); the file
    there may be another archive, or a copy someone made. A delete opens the file, reads the
    envelope's `archive_id`, and removes only a match; anything else leaves the file and says so.
29. **A pre-rotation copy of the vault re-opens the slot you just removed.** Rotation exists to
    revoke; a "keep the old file" safety net keeps the revoked way in alive, and so does the
    file's own losing superblock copy and slot region copy until they are retired (`FORMAT.md`
    R41). The safety net is a backup — recovery slots only — which every dialog that rotates
    offers to take right after the rotation, at the new VMK (APP.md §13): one taken before is at
    the VMK being retired, and adopting it would bring the retired VMK back (ruled
    2026-10-27; until then the backup was taken before).
30. **A secret kept under the VMK exposes nothing the VMK does not — except the one that is a
    function of a human secret.** The retired VMKs and the escrowed recovery keys are reachable
    only through a VMK of this vault, and none opens more than that VMK opened in its day.
    `K_P` is not like them: it is Argon2id over the password, so a VMK holder grinds it back to
    the *password* — a value the user may have reused elsewhere — and keeps it, since a rotation
    re-wraps `K_P` and only a password change replaces it. What such a record buys is an
    *offline* operation — re-wrapping without the token, reading an old backup without the sheet
    — what it must never do is let a secret be reached by less than the VMK (`FORMAT.md` §7.6,
    R28: an export carries no `K_P`), and where the secret is a human one the price is a third
    step in the answer to an exposure (§5).
31. **A directory is a record, never a prefix** (`FORMAT.md` §11, R39). The first design kept a
    full path in every file record and derived folders from the prefixes, the way an object
    store does: an empty folder could not exist, a folder's time was lost, a folder rename
    touched every file under it, and *Create folder* was a fiction of the page. The index is a
    tree now — directories are records with ids, files and directories hang off a parent by id —
    and everything that lists, extracts or merges reads the tree. Anything that infers a folder
    from a name, or joins a path to decide what exists, is the old model coming back.

## 12. Deferred

- **Small-file packs.** Bundle files under ~64 KB into ~4 MB packs, one DEK per pack, solid
  compression inside the pack. Editing a small file rewrites its pack, not the archive.
  Requires the reserved `pack_id`.
- **Virtual filesystem (WinFsp / Dokan).** The only approach satisfying both "any program can
  open the file" and "plaintext never touches the disk". This is the real answer for
  executables. Significant work; requires a kernel-mode driver to be installed.
- **Phone companion.** Specified in `SYNC.md`. Note the architecture, because an earlier draft of
  this document had it backwards: the phone is **not a slot on a PC's keystore**. The phone
  carries its **own** keystore, with its own VMK and its own slots, and either syncs metadata and
  DEKs with a PC that also has its own keystore, or — on a low-trust machine — releases the keys
  for a single archive over an end-to-end encrypted channel while the VMK and KWK never leave the
  phone.
  - The Secure Enclave / StrongBox P-256 key is how the **phone unlocks its own keystore**. That
    is `key_source = phone-native` in `FORMAT.md` §6 and §14 — the same external-ECDH slot shape
    as a YubiKey, which is why no new slot type is needed; since `FORMAT.md` §19 a phone slot
    needs a revision that admits P-256 for `key_source` 3 (the phone door is closed for v1, §3
    *Why P-384*).
  - Prefer **Key Attestation** (Android certificate chain, iOS App Attest) over Play Integrity.
    Attestation proves the property actually wanted — that the key was generated inside
    StrongBox/SE and is non-exportable — and is verifiable client-side. Play Integrity is a
    server-side device check that excludes rooted devices and custom ROMs, plausibly this
    product's users.
  - **Android needs a three-tier fallback, and each tier must be disclosed.** StrongBox ECDH is
    *not* a given: `KeyAgreement` support arrived with StrongBox version 100 / API 31, and
    StrongBox implements only a subset of algorithms, varying by vendor, with key generation
    permitted to fail outright when the hardware lacks support. So: **StrongBox → TEE-backed
    Keystore → pure software**, and the UI states which tier is in use at enrolment and at every
    unlock. The software tier is labelled plainly as basic integrity and relatively weak
    protection. Silently degrading and continuing to imply hardware backing would be the worst of
    the three outcomes.
  - Treat `phone-native` on Android as **unverified until tested on real hardware**. It should not
    be scoped into a release on the assumption that it works.
- **Passkey-backed slot (`key_source = prf-derived`).** The ID is reserved but nothing is planned.
  A WebAuthn PRF output can be turned into an asymmetric slot by deriving a keypair on the
  slot's curve from it and storing the public half — the same trick as the recovery slot. It
  would fit a future "unlock with Windows Hello" feature. It is **not** the phone-companion
  design and should not be confused with it. Two findings to carry forward if it is ever picked
  up: PRF output stability across synced/restored passkeys is an undocumented implementation behaviour rather than a
  guarantee, with observed divergence between Apple devices sharing one iCloud credential; and
  the WebAuthn Level 3 co-editor published a case against using passkeys for data encryption at
  all, on the grounds that delete UIs give no warning that removing a credential destroys
  ciphertext. Any such slot must never be a container's only slot.
- **Per-archive authentication policy.** Mark a sensitive archive "always require full
  authentication, ignore the session cache". Localises the UX/security tension instead of
  compromising globally. Requires the reserved `policy` field.
- **Seekable zstd**, if seeking inside large compressed files ever matters (§9).

## 13. Document map and remaining gaps

`APP.md` is the application layer: the core's state machines, the services the frontend
binds, the preview server, the lock triggers, the shell and the frontend.

| Document | Covers |
| --- | --- |
| `DESIGN.md` (this one) | Threat model, key hierarchy, slots and the invariant, Argon2 policy, chunked AEAD, compression, session model, traps |
| `FORMAT.md` | Byte-level layouts for both file types, record encodings, AAD definitions, algorithm ID registry, VMK rotation procedure, free-space map |
| `SYNC.md` | Device classes, identity keys, handshake, merge rules, low-trust-PC mode, relay exposure, abuse cases |
| **`SCOPE.md`** | **What v1 actually ships, what it explicitly does not, and what must happen before the format is frozen** |
| `DECISIONS.md` | Dated log of every decision with its reasoning and what was rejected |

**Read `SCOPE.md` before implementing anything here.** These documents describe a system
substantially larger than v1; most of `SYNC.md` in particular is out of scope for the first
release.

Remaining gaps are listed at the end of `FORMAT.md` and `SYNC.md`. Nothing in the cryptographic
design is open.

Settled by implication, recorded here so it is not re-litigated: the entangled password is
**vault-wide**, shared across all hardware slots, rather than per-slot. The slot invariant
(§5) already handles the consequence — a shared password makes two YubiKey slots
non-disjoint, so that configuration requires a recovery key.

## 14. Language and toolchain

**Decision: Go**, with **Wails v3** for the UI — a web UI rendered in the system WebView2.
v3 rather than v2 because only v3 can run as a zero-window tray process and destroy its window
on close; v2 can only hide it, which keeps the whole WebView2 process group resident. v3 has
been in beta since 2026-08-02; pin a specific beta tag, do not track nightly. The measurements
and the reasoning, including why a web UI is accepted against the original objection to one, are
in `DECISIONS.md` (2026-09-04). Fallback if the trade ever turns bad: `github.com/tailscale/walk`,
native Win32 controls at ~4 MB, which the Go core would not notice.

**Memory budget, measured 2026-09-04 on beta.16 (private working set, whole process tree):**
idle in the tray with the window closed, one Go process, 7–9 MB. Window open, ~130 MB baseline
from the WebView2 process group before any content — that group is an architectural floor of
Chromium, not a setting. **Closing to the tray destroys the window** rather than hiding it,
which is what makes the idle figure real; reopening recreates it (0.2 s measured warm with the
stock page). This was the provisional default from 2026-09-04, left pending until the real UI
existed on one criterion: if reopening showed no noticeable delay, stutter or state loss,
destroy stayed; otherwise the window would be hidden and ~130 MB resident accepted as the price.
**Decided by use on 2026-09-13: destroy** — reopening the real interface showed nothing worth
~130 MB resident, and the `closeToTray` destroy/hide setting went with the question (SCOPE.md,
"Deliberately unresolved"; `DECISIONS.md`, "Before the phone"). The same day ruled that the
close button never means "to the tray" by default: the first close asks whether to keep
Enfold running in the tray or quit (`APP.md` §2.3, §2.4). The session cache lives in the Go process either
way and is unaffected.

The whole dependency stack was verified to build and run with `CGO_ENABLED=0` on
windows/amd64, so **no C compiler is required**. Wails v3 carries its own pure-Go WebView2
binding in-tree (`v3/internal/webview2`); the probe binary's build info confirms
`CGO_ENABLED=0`. Versions as resolved on 2026-08-31 (Wails on 2026-09-04, moved to beta.20 on
2026-09-13):

| Dependency | Version | Role |
| --- | --- | --- |
| `github.com/go-piv/piv-go/v2` | v2.6.0 | YubiKey PIV; pure Go, talks to winscard directly. Verified on hardware 2026-09-04 (GET METADATA, AES management keys, ECDH). Lacks MOVE/DELETE KEY (0xF6), never resets the card on disconnect (trap 14), leaks an exclusive connection on two `Open` failure paths (trap 24); `internal/piv` wraps it with its own PC/SC probe and reset |
| ~~`github.com/awnumar/memguard`~~ | — | not adopted (2026-09-13): the retained secrets live in `internal/secmem`'s own `VirtualLock`ed pages instead; §11 below keeps the reasoning about what an enclave can and cannot hold |
| `github.com/klauspost/compress` | v1.20.0 | zstd, pure Go. Bumped 2026-09-05: 1.19.2 fixed three dictionary bugs; 1.20.0 differs from it only in regenerated assembly |
| `golang.org/x/crypto` | v0.56.0 | argon2 (`IDKey` only — see §3; the API was verified against v0.55.0) |
| `crypto/ecdh` | stdlib | P-384 for YubiKey slots, X25519 for the recovery slot; validates points on `NewPublicKey` (trap #2) |
| `crypto/hkdf`, `crypto/aes`, `crypto/cipher` | stdlib | HKDF, AES-256-GCM |
| `github.com/wailsapp/wails/v3` | v3.0.0-beta.20 (pin) | UI: zero-window tray app, WebView2 window on demand, file drop, tray icon. Pinned beta.16 from 2026-09-04; beta.20 since 2026-09-13, after a worktree probe found nothing this shell binds changed (`DECISIONS.md`) |

Runtime requirement: the **WebView2 Evergreen runtime** must be present. It is part of Windows
11; on Windows 10 it was rolled out by Microsoft in 2022–2023 and is installed by Microsoft 365
Apps, but a small number of machines still lack it. The installer checks the runtime's `pv`
registry value and runs Microsoft's ~2 MB bootstrapper when it is absent. Microsoft has committed
to updating Edge and WebView2 on Windows 10 22H2 until at least October 2028.

Installed on the development machine: the `wails3` CLI (v3.0.0-beta.20 since 2026-09-13, with
the frontend's `@wailsio/runtime` at the same tag), Node 24 and npm 11 for the frontend build.

**The frontend is a client of the core, never part of it.** Everything the product decides lives
in Go — the session state machine and its timers, the unlock ceremony's steps, staged changes
and their commit, the slot invariant, what a key may be used for — behind one application
service API (methods and events) that Wails binds into the WebView. The frontend renders what
the core reports and sends back what the user did; it holds no rule of its own beyond
presentation (how a retry count is worded, which surface takes over for the touch), and it never
sees a key. The layers below already have this shape: `piv.Prompter` is an interface the UI
implements, and the keystore and archive know nothing of any UI. The consequence, and the
reason for the rule: a second look — or a second frontend entirely — is a frontend-only change.
The 1.0 look is the Native direction in `docs/ui/native.html`.

### Why Go, given the memory-hygiene argument

The gap between Go and Rust here is **not a capability gap**, and it is narrower than the
usual framing suggests.

**Go can keep secrets out of the GC entirely.** [`memguard`](https://github.com/awnumar/memguard)
allocates through direct syscalls, bypassing the Go runtime, so the collector never scans,
copies or touches the region. It applies `VirtualLock`/`mlock`, adds guard pages and canaries,
and — notably — **keeps the secret encrypted in memory (XSalsa20Poly1305), decrypting into a
locked buffer only for the moment of use.**

That last property is worth dwelling on: `zeroize` only guarantees erasure *on drop*. While a
key is legitimately alive, plain Rust leaves it in cleartext in memory — and hibernation can
land precisely in that window. On this specific axis, **Go with memguard is ahead of a default
Rust + `zeroize` setup.**

Go's collector is also **non-moving**, including the Green Tea GC that becomes the default in
Go 1.26, so explicit zeroing genuinely works. (Non-moving is a long-standing implementation
property, not a language-spec guarantee — but it has held for a decade and survived the Green
Tea rewrite.)

**What Rust actually buys is that the compiler catches the mistakes:**

```rust
let key: Secret<[u8;32]> = ...;
println!("{:?}", key);   // Secret has no Debug  -> compile error
let k2 = key.clone();    // Secret has no Clone  -> compile error
```

```go
s := string(key)         // compiles; copy lands on the GC heap
log.Printf("%v", key)    // compiles; copy lands wherever the logger puts it
cache[id] = key          // compiles; escapes to the heap inside an interface
```

`memguard` protects the copy you *remembered* to put in a `LockedBuffer`. The moment some
function does `string(key)`, that copy escapes the protection and **nothing tells you**.

**Summary:** capability is roughly equal; the difference is discipline versus compile-time
enforcement. On the specific residual risk in this threat model — hibernation writing RAM to
disk — neither language helps during the window when the key is legitimately alive, and
memguard's in-memory encryption actually shortens that window. Rust's edge is against *stray
copies that outlive their intended lifetime*, which is a real risk but a narrower one than
"Rust wins on memory hygiene."
