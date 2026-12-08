# Enfold file formats v1

Byte-level specification. Read `DESIGN.md` first — this document assumes the key hierarchy and
the reasoning behind it, and specifies only serialisation.

Status: **implemented, not yet frozen.** `internal/format`, `internal/kdf`, `internal/stream`,
`internal/compress`, `internal/keystore` and `internal/archive` implement this text as it stands,
Revision 2 (§18) included since 2026-09-08. Nothing is frozen until v1 ships; after that, every
change needs a format version bump. The semantic changes ruled on 2026-09-13 — `seq` in the index
and registry AADs (§7, §11), `seq` continued across compaction (R33), an intact envelope of an
unsupported `format_version` refused (§10, R33) — are made under that rule, as Revision 2's were
(§18): no file exists outside a test vault that they could break, so `format_version` stays `1`
and readers accept the revised layouts only. Revision 3 (§19, ruled 2026-12-07) moved the
hardware slot from P-256 to P-384 under the same rule: no file exists outside a test vault, so
`format_version` stays `1` and readers accept the revised layout only.

> **This document was rewritten on 2026-09-01.** An earlier draft described a single container
> holding slots, index and data together. That design was replaced: the keystore is now its own
> file and archives are separate, portable files. See `DECISIONS.md`.

---

## 1. Conventions

| | |
| --- | --- |
| Byte order | **Little-endian**, everywhere, no exceptions — including the STREAM chunk counter (§12), which deliberately diverges from age's big-endian choice. One rule with no carve-outs is worth more than interoperability we will never use |
| Integers | `u8`/`u16`/`u32`/`u64` unsigned; `i64` for timestamps |
| Timestamps | `i64`, Unix seconds UTC. Display and last-resort tie-breaking only — never a merge primitive |
| Strings | UTF-8, `u16` length-prefixed, no NUL terminator, no BOM. The length counts the bytes of the UTF-8 encoding, not characters |
| Public keys | Length-prefixed. P-384 uncompressed X9.62 (`0x04 ‖ X ‖ Y`, 97 bytes: `X` and `Y` are 48 bytes each, big-endian); X25519 raw (32 bytes). P-384 is the curve NIST SP 800-186 names P-384, which FIPS 186-5 approves, and SEC 2 names `secp384r1` (Go: `crypto/ecdh.P384`) |
| Reserved fields | **MUST** be written as zero and **MUST** be ignored on read |
| Unknown records | A reader meeting an unknown record type **MUST** fail closed, never skip. Silently ignoring the unrecognised is how downgrade bugs happen |

## 2. Two file types

```
Keystore file  *.eks     one per device, default %LOCALAPPDATA%\Enfold\keystore.eks
  slots  +  encrypted registry of archives and their keys

Archive file   *.efd     many, anywhere — including untrusted places
  envelope  +  encrypted file index  +  data
```

`.eks` reads as **E**nfold **K**ey **S**tore; `.efd` as Enfold data. Neither extension is
load-bearing — both files begin with magic bytes (`ENFOLDK\x01`, `ENFOLDA\x01`) and identification
uses those, never the name. Extensions exist for the shell and the user, so a renamed file still
opens and a correctly-named impostor still fails.

Both are claimed elsewhere by obscure software — `.efd` by Parallels Desktop among others, `.eks`
by a niche BI product — which was accepted after checking: the alternatives were worse (`.enf` is
taken by Finale, EndNote and EnCase Forensic), and the magic bytes make a collision a shell
annoyance rather than a correctness problem.

**Archives are designed to live in relatively untrusted locations** — public cloud storage,
removable media, someone else's machine. Nothing that could unlock one is ever written into it.

An archive therefore contains:

| | Confidential? |
| --- | --- |
| `archive_id`, `KID` | **plaintext** — needed to find the right key without trial decryption |
| Per-file DEKs, wrapped under the archive key | wrapped; useless without the keystore |
| File index (names, sizes, hashes) | encrypted under the archive key |
| File data | encrypted under per-file DEKs |

The wrapped DEKs use a symmetric AEAD, so **an archive contains no asymmetric key material and
presents no target for Shor's algorithm**. Someone who steals only archives holds ciphertext and
identifiers; the only attack is brute force against a 256-bit key.

The cost of plaintext `archive_id` is **linkability**: an observer can tell that two archive files
are versions of the same archive. This is an accepted trade — the alternative is trial decryption
against every known key on every open.

## 3. Key hierarchy

```
VMK  (random 256-bit, memory only, never persisted)
 ├─ HKDF(info = "Enfold/v1/metadata" ‖ vault_id) → Metadata key    encrypts the registry
 ├─ HKDF(info = "Enfold/v1/db"       ‖ vault_id) → DB key          local caches
 ├─ HKDF(info = "Enfold/v1/wrap/archive"  ‖ vault_id) → KWK        wraps archive keys
 ├─ HKDF(info = "Enfold/v1/wrap/identity" ‖ vault_id) → KWK_identity
 └─ HKDF(info = "Enfold/v1/wrap/secrets"  ‖ vault_id) → KWK_secrets    seals the secrets section (§7.6): escrowed recovery keys (R38), the entangled password's key K_P (§3.1), retired VMKs (§8)

archive key   (random 256-bit, one per archive VERSION, named by KID, stored wrapped in the keystore)
 ├─ HKDF(info = "Enfold/v1/archive/index" ‖ archive_id) → archive index key   encrypts the file list
 └─ HKDF(info = "Enfold/v1/archive/wrap"  ‖ archive_id) → archive wrap key    wraps per-file DEKs

per-file DEK  (random 256-bit, one per file, wrapped in the archive)
 └─ file content = STREAM(AES-256-GCM, DEK, [zstd(plaintext)])
```

Three levels rather than two. The middle one is what makes an archive portable but locked: it
carries everything except the single archive key, which lives only in the keystore.

### 3.1 Reaching the VMK — IK derivation, per slot type

All three end at `IK = HKDF-SHA256(pre, salt = ∅, info = "Enfold/v1/IK" ‖ vault_id ‖ recipient_id)`
and differ only in how `pre` is produced.

**Hardware slot** (`slot_type = 1`) — classical, see §16 for the accepted limitation.

```
H     = ECDH(SK_hw, epk)                          on the token, P-384, after PIN + touch;
                                                  48 bytes (R5)
pre   = HKDF(H, salt = ∅, info = "Enfold/v1/p384/token" ‖ vault_id ‖ recipient_id) → 32
                                                  when the vault has no entangled password
                                                  (slot region header entangle = 0, §6)
otherwise, with the vault's entangled password P (Revision 2, §18.1):
K_P   = Argon2id(P, vault_salt', m, t, p) → 32    P per R4; m, t, p and entangle_salt (16 bytes)
                                                  are the slot region header's (§6);
                                                  vault_salt' = SHA-256(entangle_salt ‖ vault_id)
pre   = HKDF(H ‖ K_P, salt = ∅, info = "Enfold/v1/p384/entangle" ‖ vault_id ‖ recipient_id) → 32
```

Since Revision 3 (§19) `H` always goes through HKDF, with a password or without: 48 bytes cannot
be `pre` itself. `curve_id`, `epk` and `slot_pubkey` are bound through the AAD (R14), not through
the info string.

`K_P` depends on the password alone — not on `H`, not on the slot — so it is computed once per
unlock and kept under `KWK_secrets` in the registry's secrets section (§7.6), which is what lets
every hardware slot be re-wrapped with no token present and no password typed (§8 step 4).
§18.1 says what that trades away.

**Recovery slot** (`slot_type = 3`) — **hybrid X25519 + ML-KEM-1024, post-quantum**

```
creation, from the 128-bit recovery key R:
  seed_x = HKDF(R, salt = slot_salt, info = "Enfold/v1/recovery/x25519" ‖ vault_id ‖ recipient_id) → 32 B
  seed_k = HKDF(R, salt = slot_salt, info = "Enfold/v1/recovery/mlkem"  ‖ vault_id ‖ recipient_id) → 64 B
  (sk_x, pk_x) = X25519 from seed_x
  (dk,   ek)   = ML-KEM-1024 from seed_k
  store pk_x and ek; destroy both seeds, sk_x and dk immediately. R itself is kept once
  more — in the registry's secrets section under KWK_secrets (§7.6, R38), so that whoever
  holds the VMK can be shown it again — and nowhere else

wrapping — offline, the recovery key need NOT be present:
  (e, E)    = fresh X25519 pair;  H_x = ECDH(e, pk_x);  destroy e
  (K_k, ct) = ek.Encapsulate()
  pre = HKDF(H_x ‖ K_k, salt = ∅, info = "Enfold/v1/recovery/combine" ‖ vault_id ‖ recipient_id)
  store E and ct

unlock — the user types the 48 digits:
  re-derive sk_x and dk from R
  H_x = ECDH(sk_x, E);  K_k = dk.Decapsulate(ct);  same pre
```

No Argon2id here: `R` is full entropy, so HKDF alone suffices.

**Standalone password slot** (`slot_type = 2`) — the same hybrid shape, with both seeds derived
from an Argon2id output over the password instead of from `R`. Argon2id is mandatory here, since
a user-chosen password is not full entropy.

### 3.2 Why the software slots are hybrid and the hardware slot is not

Both software slots are asymmetric so that VMK rotation can re-wrap them without the credential
present. That property has a cost that is easy to miss:

> A purely classical asymmetric slot hands a quantum attacker the private key **directly from the
> stored public key** — which means it bypasses the recovery key and the standalone password
> *entirely*. No grinding, no guessing.

For a user who has set an entangled password, that made the recovery slot a **free back door
around their own password**. Hybridising closes it: an attacker must break X25519 *and* ML-KEM to
recover `pre`.

The hardware slot cannot be given the same treatment, because the PQ half would have to run on the
token and no shipping YubiKey does ML-KEM (§16). Its `pre` still rests on P-384 alone — with the
entangled password, when set, as the remaining defence.

**Concrete parameters**, verified against Go 1.26's `crypto/mlkem` rather than taken from the spec
document: seed 64 bytes, encapsulation key 1568 bytes, ciphertext 1568 bytes, shared key 32 bytes,
and key generation from a seed is deterministic — which is what makes derive-from-`R` possible at
all. ML-KEM-1024 rather than the library's recommended 768 because 768 is roughly AES-192 while
everything else here is 256-bit; the size difference is irrelevant inside a 128 KiB slot region.

`KWK` and `KWK_identity` are **separate wrapping domains on purpose**. The low-trust-PC channel
exists to release individual archive keys; if the sync identity private key were wrapped in the
same domain, an over-broad request or an indexing bug could dispense it. Separate domains make
that structurally impossible rather than something the code must remember not to do.

### 3.3 Byte-exact rules

Everything above reads unambiguously to a person and ambiguously to two implementers. Each rule
below is a place where two reasonable implementations would otherwise diverge — and every wrong
choice still yields 32 plausible bytes, so nothing but a test vector would ever notice.
`testdata/kdf-vectors.json` pins each of these.

**R1 — HKDF.** Always HKDF-SHA256 as Extract-then-Expand (RFC 5869). `salt = ∅` means a
zero-length salt, which Extract treats as 32 zero bytes. Output length is 32 bytes unless a rule
says otherwise. Go: `hkdf.Key(sha256.New, ikm, salt, info, n)`.

**R2 — Concatenation.** `‖` is raw byte concatenation. No separators, no length prefixes, no
padding. `info = "Enfold/v1/IK" ‖ vault_id ‖ recipient_id` is exactly 12 + 16 + 16 = 44 bytes.

**R3 — Info strings.** ASCII, no terminator. The complete registry:

| Derives | `info` prefix | IKM | salt | out |
| --- | --- | --- | --- | --- |
| `IK` from `pre` | `Enfold/v1/IK` ‖ vault_id ‖ recipient_id | `pre` | ∅ | 32 |
| `pre`, hardware, no password | `Enfold/v1/p384/token` ‖ vault_id ‖ recipient_id | `H` | ∅ | 32 |
| `pre`, hardware entangled | `Enfold/v1/p384/entangle` ‖ vault_id ‖ recipient_id | `H ‖ K_P` | ∅ | 32 |
| `seed_x`, recovery | `Enfold/v1/recovery/x25519` ‖ vault_id ‖ recipient_id | `R` | `slot_salt` | 32 |
| `seed_k`, recovery | `Enfold/v1/recovery/mlkem` ‖ vault_id ‖ recipient_id | `R` | `slot_salt` | 64 |
| `pre`, recovery | `Enfold/v1/recovery/combine` ‖ vault_id ‖ recipient_id | `H_x ‖ K_k` | ∅ | 32 |
| `seed_x`, password | `Enfold/v1/password/x25519` ‖ vault_id ‖ recipient_id | `A` | `slot_salt` | 32 |
| `seed_k`, password | `Enfold/v1/password/mlkem` ‖ vault_id ‖ recipient_id | `A` | `slot_salt` | 64 |
| `pre`, password | `Enfold/v1/password/combine` ‖ vault_id ‖ recipient_id | `H_x ‖ K_k` | ∅ | 32 |
| Metadata key | `Enfold/v1/metadata` ‖ vault_id | VMK | ∅ | 32 |
| DB key | `Enfold/v1/db` ‖ vault_id | VMK | ∅ | 32 |
| `KWK` | `Enfold/v1/wrap/archive` ‖ vault_id | VMK | ∅ | 32 |
| `KWK_identity` | `Enfold/v1/wrap/identity` ‖ vault_id | VMK | ∅ | 32 |
| `KWK_secrets` | `Enfold/v1/wrap/secrets` ‖ vault_id | VMK | ∅ | 32 |
| archive index key | `Enfold/v1/archive/index` ‖ archive_id | archive key | ∅ | 32 |
| archive wrap key | `Enfold/v1/archive/wrap` ‖ archive_id | archive key | ∅ | 32 |

`K_P` (§3.1) is Argon2id, not HKDF, so it has no row: it takes no info string, and its salt rule
— `vault_salt' = SHA-256(entangle_salt ‖ vault_id)` — is pinned by the vectors like the rows above.

`Enfold/v1/entangle` was Revision 2's label for the P-256 hardware slot. It is retired with
`curve_id` 1 (§19) and is never used again, for anything.

The recovery and password slots use **distinct** strings even though their shapes are identical.
Domain separation is free, and it forecloses any construction in which one slot type's output
could be mistaken for another's.

**R4 — Passwords.** A password is the **UTF-8 encoding of the NFC-normalised string**. Not NFKC,
not the raw code points the platform happened to produce. The same passphrase typed on two
machines with different input methods must derive the same key, and combining sequences are the
usual way that fails. **An empty password is rejected at input**; "no entangled password" is the
slot region header's `entangle` = 0 (§6, §18.1), never inferred from length.

**R5 — Raw ECDH outputs.** A P-384 private scalar, wherever one is given as bytes — a test
vector's `hw_sk`, `hw_esk` and `hw_esk_lz`, the app's ephemeral key — is the **48-byte
big-endian integer** `crypto/ecdh`'s `NewPrivateKey` takes; §1's little-endian rule is for the
file's integers, not for curve scalars. P-384 ECDH output is the **48-byte big-endian X
coordinate** of the shared point, exactly as `crypto/ecdh` returns it: fixed width, leading
zero bytes kept. A token answer of any other length is refused, never padded and never
trimmed. X25519 output is likewise the **raw 32-byte u-coordinate**. Nothing is hashed at this
stage on either curve; `H` feeds the HKDF of §3.1 — alone, or as `H ‖ K_P` when the vault has
an entangled password — and is never `pre` itself; `H_x` feeds the combine step directly. In the
vectors `hw_sk` is the token's `SK_hw`, whose public key is the record's `slot_pubkey`, and
`hw_esk` and `hw_esk_lz` are a wrap's ephemeral keys, whose public keys are `epk`; each public
key is §1's 97-byte encoding, and `H` is the same whichever side computes it.

**R6 — Argon2id.** Version `0x13`. `m` is in **KiB**. `p` is the **parallelism parameter — the
number of lanes** the algorithm fills, not a count of OS threads: the output depends on it, so
the `p` a slot or a slot region header stores must be used exactly as stored and never adjusted
to the machine that happens to be deriving (RFC 9106 §3.1, `DESIGN.md` §6). **How those lanes are computed is an implementation's own business**: fewer
execution threads than lanes — one, on a single-core machine — give the same 32 bytes, only more
slowly. What is forbidden is changing `p` itself, upward on a machine with cores to spare as much
as downward. Output 32 bytes. Go: `argon2.IDKey(pwd, salt, t, m, p, 32)`, whose `p` is the lane
count.

**R7 — Retired (Revision 2).** The HMAC fold `pwd' = HMAC-SHA256(key = H, msg = P)` is gone:
nothing folds `H` into the password any more (§3.1, §18.1). The number is kept so that the rules
after it do not renumber.

**R8 — The standalone password slot in full.** This was under-specified above; it is:

```
P      = UTF-8(NFC(password))                       R4
salt'  = SHA-256(salt ‖ vault_id ‖ recipient_id)
A      = Argon2id(P, salt', m, t, p) → 32           no HMAC fold — there is no H to fold with
seed_x = HKDF(A, slot_salt, "Enfold/v1/password/x25519" ‖ …) → 32
seed_k = HKDF(A, slot_salt, "Enfold/v1/password/mlkem"  ‖ …) → 64
```

and from there identical to the recovery slot, using the `password/combine` info.

**R9 — Seeds to keypairs.** `seed_x` (32 bytes) is the X25519 private scalar as-is; clamping is
the function's job, not the caller's. Go: `ecdh.X25519().NewPrivateKey(seed_x)`. `seed_k` (64
bytes) is the FIPS 203 `d ‖ z` seed. Go: `mlkem.NewDecapsulationKey1024(seed_k)`. Both are
deterministic — the same seed must always give the same public key, and a vector checks it.

**R10 — Hybrid combine.** The IKM is `H_x ‖ K_k` in that order: the 32-byte X25519 shared secret,
then the 32-byte ML-KEM shared key. 64 bytes.

**R11 — Recovery key bytes and digits.** `R` is 16 bytes, read as **8 little-endian `u16`
values** `v₀ … v₇`. Digit group `i` is `v_i × 11`, zero-padded to 6 digits; groups are printed in
order, separated by `-`. Decoding checks each group is < 720 896 and divisible by 11 before
dividing. This fixes the byte order the BitLocker description leaves open; no claim of
compatibility with BitLocker's own key material is made or wanted.

**R12 — `wrapped_vmk` plaintext.** `VMK ‖ u64 vmk_generation`, the integer little-endian per
§1. 40 bytes in, 56 out with the tag. AES-256-GCM **keyed by that slot's `IK`**, 12-byte nonce,
16-byte tag appended.

**R13 — Two salts, and which is which.** A slot record carries two 32-byte salts with different
jobs, and the prose above uses the bare word "salt" for one of them:

| Field | Used as |
| --- | --- |
| `salt` | Input to `salt' = SHA-256(salt ‖ vault_id ‖ recipient_id)`, the Argon2id salt of the standalone password slot; the vault's `entangle_salt` in the slot region header plays the same part for `K_P` (§3.1) |
| `slot_salt` | The HKDF salt when deriving `seed_x` and `seed_k` in software slots (R3, R8) |

Wherever §3.1 or R8 writes `salt` unqualified, it means the `salt` field. The standalone password
slot's Argon2id parameters and `salt` are the slot record's own; a hardware slot and a recovery
slot write those four fields as zero, and a hardware slot takes the vault's from the slot region
header (§6, §18.1).

**A note on what the vectors can and cannot catch.** These rules were checked by having an
independent implementation written from this section and `testdata/kdf-inputs.json` alone, with
no access to the reference generator; it matched the reference on every one of 63 values. R13 and
the X25519 half of R5 exist because that implementer reported having to guess them — correctly,
as it turned out, but a guess is a guess.

Two choices of the P-384 vectors (§19.1) are the vectors' and not the format's, and are stated
here so that nobody has to guess them: the leading-zero vector's entangled case
(`hardware_slot_lz.password_tiny`) uses the tiny case's `K_P` (`password_ascii` at
`argon2_tiny`), and the record vector (`hardware_record`) is sealed under
`hardware_slot.no_password.IK`, the `IK` of `hw_esk` with no password.

### 3.4 Pinned during implementation (2026-09-04)

`internal/format` is the reference for the byte layouts below. Each item is a place where the
prose above admitted two readings; the code takes one and this section records it.

**R14 — The slot AAD.** The AAD for `wrapped_vmk` is **every byte of the record from
`slot_state` through `wrap_nonce` inclusive, followed by `vault_id`.** `record_len` is not part
of it, and neither is `wrapped_vmk` — the phrase "with `wrapped_vmk` zeroed" in §6.1 meant
"excluded", not "present as 56 zero bytes". For a hardware slot this is the record minus 4 minus
56, plus 16.

**R15 — Length prefixes.** Public keys (`pubkey`) carry a `u16` length prefix, the same as
`string` and `bytes (u16 len)`. Records inside a region — slot records in §6, directory and file
records in §11 — carry a `u32 record_len` and must be consumed exactly; a record with bytes left
over is invalid, not tolerated.

**Every length prefix counts what follows it and never itself.** `record_len` is the length of
the record body that follows those four bytes: R18's hardware slot record is 402 bytes *on the
wire*, and the `record_len` it opens with reads 398. The same holds for a `u16` string or `bytes`
prefix and for the index's `u32`-prefixed `dict` (§11). The lengths in a superblock are not
prefixes, but they are exact in the same way: `slot_region_len` is the header and the records as
packed, not the 128 KiB copy that holds them (§5); `registry_len`, `index_len` and `freemap_len`
are the encoded length of what they name, with the two AEAD extents carrying their 16-byte tag
**on top of** the stated length (§5, §11). A reader that added or omitted the four bytes of a
prefix anywhere would decode a different structure, so there is nothing here to choose.

**R16 — Reserved values fail closed; reserved fields do not.** A reader meeting `key_source = 2`
(prf-derived) or `alg_id = 2` (ChaCha20-Poly1305) rejects the record, per §1's rule on the
unrecognised. Reserved *fields* (`reserved0`, `reserved1`, `pack_id`) are ignored on read, also
per §1. Unknown bits in `flags`, `policy` and `capabilities` are rejected.

**R17 — Archive superblock, index plaintext and free-space map.** Specified in §11 and §13
below, which previously said only "mirrors §5".

**R18 — A hardware slot record is 402 bytes** with a 19-byte label: 383 bytes plus the label,
so 863 at the keystore's 480-byte label bound. (Revision 2's was 338: two 65-byte P-256 points
where there are now two of 97.) Three realistic slots still encode to under 8 KB: two hardware
slots and one recovery slot are 4,244 bytes with the 32-byte region header.

**R19 — Bounds.** Every variable-length extent has a ceiling beyond which a superblock is corrupt
rather than describing something large: `registry_len` ≤ 64 MiB, `index_len` ≤ 1 GiB,
`freemap_len` ≤ 64 MiB, and a file's `orig_size` ≤ 2^48 (256 TiB). The last keeps the chunk
arithmetic far from overflow; the others keep a hostile superblock from directing a gigabyte
read. A reader also checks that the registry, index and free-map extents lie inside the file and,
for the archive, do not overlap each other.

**R20 — Names.** A live record's `name` — a file's or a directory's (§11) — is **one path
element**: valid UTF-8 of at most **255 UTF-16 code units** (Go: `len(utf16.Encode([]rune(name)))`), with no `/`, not empty, not `.` or `..`, no control
character, none of `\ : * ? " < > |`, not ending in a space or a dot, and not a Windows reserved
device name (`CON`, `PRN`, `AUX`, `NUL`, `COM1`–`COM9`, `LPT1`–`LPT9`, with or without an
extension). The path a record is extracted to is its ancestors' names and its own, joined by `/`,
at most 4096 bytes (R39). The code unit, not the byte, is what NTFS, ReFS and SMB count a path
component in, so no name is refused *for its length* that the volume it came from could hold: a
200-character CJK folder name is 200 units but 600 bytes, legal on every Windows volume and
legal under the path-wide bound this rule replaced. No second byte rule is needed — 255 code
units of valid UTF-8 is at most 765 bytes, a BMP scalar being one unit and at most three bytes
and a non-BMP scalar two units and four — which is what bounds the record on the wire. APFS and
ext4 count a component in 255 bytes instead, so a name this format accepts may not extract on the
platforms the container is kept portable to; that is a per-record extraction failure there,
never an archive that will not open. The other rules below still refuse names a `\\?\` path or a
share can present — a trailing dot or space, `CON`, a `:` from an alternate data stream — because
Enfold must be able to write back every name it stores. The reader enforces this, not only the
writer: an archive from an
untrusted place must not be able to name a file `..\..\something`. Tombstones keep whatever name
they had. Names are stored as given, not normalised — a filesystem does not normalise them
either — but live siblings are unique under simple Unicode case folding (R39): the platforms
this project extracts to would put `A.txt` and `a.txt` on one file.

**R21 — Canonical slot records.** `key_source` is on the wire for every slot type and must be
zero for software slots; the reserved value 2 fails closed on every slot type. `credential_id`
is on the wire with length zero and a non-zero length fails closed. An empty slot (`slot_state =
0`) must be entirely zero apart from its state. `recipient_id` is unique among the non-empty
records of a region; a duplicate is invalid. The point of all three is that decoding is
canonical — every accepted byte is represented — so that re-encoding a decoded record
reproduces the bytes read, which is what an AAD computed from the struct relies on. The fuzz
targets assert byte-exact round trips for slot records, the slot region header (§6), the
registry — including the order of its secrets section (§7.6) — and the free-space map. Since
Revision 2 every accepted encoding is canonical: registry version 3 is the only one read (§7).

**R22 — AADs for the key wraps.** §7.2 and §11 name the wrapped keys and their
nonces but not their AADs. Each binds the wrapped key to the record that carries it, with an
ASCII prefix for domain separation, so a wrapped key moved between records inside an otherwise
authenticated structure fails to open:

| Wrapped key | Under | AAD |
| --- | --- | --- |
| `wrapped_archive_key` (§7.2) | `KWK` | `"Enfold/v1/aad/archive-key"` ‖ archive_id ‖ kid |
| `wrapped_dek` (§11) | archive wrap key | `"Enfold/v1/aad/dek"` ‖ archive_id ‖ file_id ‖ u32 dek_epoch |
| `wrapped_identity_key` (§7) | `KWK_identity` | `"Enfold/v1/aad/identity"` ‖ vault_id ‖ device_id |
| secrets records (§7.6, R38) | `KWK_secrets` | `"Enfold/v1/aad/secret"` ‖ vault_id ‖ u8 kind ‖ u8[16] id |

All four are AES-256-GCM, 32 bytes in, 48 out — a secrets record's plaintext is padded to 32
where the secret is shorter (§7.6); every wrap draws a fresh 96-bit random nonce. `wrapped_vmk`
keeps its own AAD (R14).

**The two metadata encryptions draw their nonces the same way.** `registry_nonce` (§5) and
`index_nonce` (§11) are 96-bit values read fresh from the OS CSPRNG **at every sealing** of the
registry and of the index — never derived from `seq` or from any counter, never carried forward
from the value a read found, and never reused by a later sealing, whether it is an ordinary
rewrite, an export, a key rotation or a compaction. The rule binds encryptions, not bytes:
**copying sealed bytes verbatim is not an encryption and draws no nonce.** A plain file copy, a
backup, R40's verbatim move of a live extent, and the duplicated superblock a writer leaves in the
other copy all carry the nonce they already had, which is correct — the same ciphertext under the
same key with the same nonce is one encryption, not two — and a copier holding no key could not
comply with a rule written any other way. Nothing else keeps sealings apart: the Metadata key
survives every registry rewrite and the archive index key every commit, so uniqueness under one
key rests on the randomness alone, which is why a writer that reused one would be handing over the
keystream of two states.

**The budget for random IVs, and the workload this format assumes.** NIST SP 800-38D §8.3 bounds a
key used with random 96-bit IVs at **2^32 invocations**, which holds the probability of a repeated
IV under 2^−32; past it the guarantee is gone, and with a repeated IV under one key so is the
confidentiality of both messages and the authentication key. Nothing in the file counts
invocations, so the ceiling is met by an assumption about the workload, stated here rather than
enforced anywhere:

| Key | What it seals | Invocations spent |
| --- | --- | --- |
| Metadata key | the registry (§5, §7) | **one per keystore commit** |
| archive index key | the file index (§11) | **one per archive commit**, two when the commit gives the tail back (R31) |
| archive wrap key | `wrapped_dek` (§11) | **one per DEK minted**: one per file added, one per *replace* of a file, and one per live file at a key rotation |
| `KWK` | `wrapped_archive_key` (§7.2) | one per archive key wrapped: one per archive created or re-keyed, and one per archive at a VMK rotation |
| `KWK_identity`, `KWK_secrets` | the identity key and the secrets records (§7, §7.6) | a handful per commit that touches them; a VMK rotation re-encrypts the whole secrets section |

These are **cumulative over the key's life, not bounded by what the file holds at any moment**.
R19's ceilings bound the records present in one snapshot and say nothing about how often a record
was rewritten: a thousand replaces of one file spend a thousand of the archive wrap key's
invocations while the index still holds one record, and so do commits that were abandoned, and so
does every independently edited copy of the file that shares the key. The assumption is therefore
about use, and it is a wide one: a file would have to reach **2^32 commits, or 2^32 DEKs minted
under one archive key**, to approach the bound — a replace every second for 136 years. A vault
committing once a second for a century spends about 2^31.5 invocations of its Metadata key, which
is the closest ordinary use comes.

**Where the assumption does not hold, rotation is the remedy, and it already exists.** Every
wrapping key here is derived, not stored, so a rotation retires the key and its budget with it: a
**key rotation** (§7.3) derives a new archive index key and archive wrap key and re-wraps every
live DEK under it, and a **VMK rotation** (§8) derives a new `KWK`, `KWK_identity`, `KWK_secrets`
and Metadata key before re-wrapping anything. What a rotation itself spends is charged to a key
that has never been used before. A writer that expects a workload of this size — an automated one,
not a person — **must rotate the wrapping key before its budget is spent** rather than lean on
these numbers.

So **no counter is kept**: there is no field for one, and a reader trusts none. The two
assumptions written down instead are the ones that matter — that `crypto/rand` is a real CSPRNG
and every nonce comes from it fresh, and that the workload is a person's rather than a machine's.
A writer that reused a nonce would have broken the first rule, not exhausted this budget.
(R26's 2^32 is the same number reached from the other side: a file's STREAM chunks use
deterministic counter nonces, so there the bound is a hard limit on chunks per DEK rather than a
birthday budget.)

**R23 — Recovery-key input.** Whitespace is ignored and the groups may be typed with `-`, with
spaces, or run together; what is checked is exactly 48 digits, each group of 6 below 720 896 and
divisible by 11. Rendering always uses the dashed form of R11.

**R24 — Argon2id parameter bounds.** `argon2_m` in [8·p, 2 097 152] KiB (2 GiB), `argon2_t` in
[1, 32], `argon2_p` in [1, 32], checked by the reader before any derivation. The lower bounds are
the function's own; the upper bounds exist because the parameters are read from the slot record
*before* anything is authenticated — they are in the AAD, but the AAD is only checked after
Argon2id has run — so without a ceiling a hostile record turns an unlock attempt into a
multi-gigabyte allocation. 2 GiB is twice the top of `DESIGN.md`'s recommended range. **Work is
bounded as well as memory:** `argon2_m × argon2_t` ≤ 8 388 608 KiB·passes (2 GiB × 4, 1 GiB × 8,
512 MiB × 16), since a memory ceiling alone would still let a hostile record demand 32 passes
over 2 GiB. A slot that does not use Argon2id — every hardware slot, every recovery slot —
carries all three as zero. The slot region header's three parameters (§6) are checked against
these same bounds only when its `entangle` is 1; with `entangle` 0 they are zero. Discovered the
hard way: a review agent demonstrating the attack took the development machine down.

**R25 — The registry authenticates the slot region.** The slot region is checksummed but not
authenticated (§5), and each record's AAD is checked only when *that* slot is used to unlock. That
left one attack unanalysed: an attacker with write access to the keystore replaces a software
slot's `slot_pubkey` and `mlkem_ek` — or a hardware slot's `slot_pubkey` — with keys of their own,
and waits. The next VMK rotation (§8 step 4, pre-selected on every slot removal and credential
change) re-wraps the new VMK to the stored public keys *without any credential present*, which
is the design's own feature, and the attacker's key receives it. Splicing (§6.2) and Argon2
downgrade were analysed; this was not.

Hence `slot_region_hash` in the registry plaintext: SHA-256 over the encoded slot region exactly
as written, authenticated by the registry's AEAD under the Metadata key. Rules:

- Every write of the slot region also rewrites the registry with the new hash, in the order §8
  step 5 already fixes: slot region, then registry, then the superblock flip. The two are never
  out of step, because they land in one flip. R41's retiring commit is the one write of the slot
  region that carries the hash forward rather than recomputing it: it writes the live region
  byte for byte into the other copy, so the hash already vouches for those bytes, and it is made
  only while the live region verifies against it. The converse is a rule too: a registry write
  that does not accompany a slot-region write carries the existing hash forward unchanged and
  never recomputes it over the region on disk — otherwise the first routine registry update
  after a detected mismatch would authenticate the tampered region and destroy the evidence.
- After decrypting the registry, the reader verifies the live slot region against the hash. A
  mismatch is reported as **tampering of the slot region**, never as corruption and never
  silently repaired; the vault stays usable through the slot that just opened it, and no
  rotation, re-wrap or slot mutation proceeds until the user has seen the message.
- Rotation refuses to re-wrap into any region that does not match. That closes the substitution
  above, and it turns the spliced old region of §6.2 from "detectable after the next rotation"
  into "detected at the next unlock".
- An export (§15) carries the registry, hash included; a restore builds a fresh region and
  recomputes it.

The P-384 public keys in a hardware slot are also validated as curve points on read (R42;
`DESIGN.md` §11 trap 2), so an off-curve `epk` never reaches the token.

**R26 — STREAM framing is canonical and length-driven.** Chunk *i* of a file's content occupies
bytes [65552·*i*, 65552·(*i*+1)) of its extent. Every chunk but the last carries exactly 65536
plaintext bytes; the last carries between 1 and 65536, or 0 only when it is the only chunk — a
plaintext whose length is a multiple of 65536 ends in a full chunk marked final, never in an
empty trailing one (the encoding age v1.0.0 produced and later versions reject). A plaintext of
*n* bytes therefore has exactly one encoding, of length *n* + 16·⌈*n*/65536⌉ (16 for *n* = 0),
and `stored_size` fixes the framing. A reader works out which chunk is final from `stored_size`,
which reaches it through the authenticated index; it rejects a `stored_size` that no canonical
framing produces, and never tries a chunk under both values of the final flag. The flag inside
the nonce is the second, independent check: a blob cut at a chunk boundary has a canonical length
and is caught only because its last chunk was sealed non-final. A reader reports a clean end of
data only after the final chunk has authenticated — an empty file is one empty final chunk whose
tag still has to verify. Counters run from 0 to at most 2^32 − 1: R19's 2^48-byte file limit is
exactly 2^32 chunks, which is also the NIST SP 800-38D bound on AES-GCM invocations under one key.

**R27 — The index dictionary, and what a compressed file's frame must say.** `dict` is at most
16 MiB and, when non-empty, is a zstd dictionary in the reference format — the bytes `37 A4 30 EC`
(the little-endian encoding of the magic 0xEC30A437) followed by a non-zero little-endian u32 ID;
a reader rejects an index that breaks any of those. A live compressed file (`storage` 2 or 3)
has `orig_size` ≥ 1 — an empty file is stored raw — and its content is exactly one zstd frame,
optionally followed by skippable padding frames; a reader finds the end of the frame by walking
its block headers, hands the decoder that frame and nothing else, and then accepts only
skippable frames before the end of the content. An empty content, one that begins with a
skippable frame, a second frame, or trailing bytes are corrupt. The frame header is checked
against the record before anything is decoded: a `storage = 3` frame references the index
dictionary's ID and a `storage = 2` frame references none; a declared content size, when present
(the format carries one from 256 bytes), equals `orig_size`; and the window is at most the
smallest power of two greater than `orig_size`, never below 1 KiB and never above 512 MiB, the
largest this program writes — a frame cannot usefully reference further back than its content
is long, so the decoder's window, and with it its allocation, is bounded by the record rather
than by the frame. A single-segment frame declares no window; the format makes its content size
the window, and the same rule applies to that. After decoding, the output is exactly `orig_size` bytes. Nothing in the frame
is trusted to size an allocation (`DESIGN.md` §11 trap 16). The window used to write a frame is
not recorded, so the 512 MiB ceiling is part of the format: a writer that wants more needs a new
`storage` value.

**R28 — An export is a keystore file.** The backup of §15 is a keystore file of this same format,
with the same `vault_id`, `vmk_generation` and registry, whose slot region holds only the active
recovery slots — never a stale one — and whose superblock copies start again as any new file's
do: copy A at `seq` 1 and copy B the same superblock at `seq` 0, never both at 1 (§4), with
`modified_at` set to the time of the export (R35). The recovery key opens it like any keystore,
which is how an export is verified before it is needed and how it is restored: open it, unlock
with the recovery key, enrol new slots. Of the secrets section (§7.6) an export carries the
`recovery_escrow` records of the recovery slots it carries, so that the reveal works once the
export is adopted (§15), and every `vmk_history` record — the history is the vault's memory of
itself, and a vault rebuilt from the export keeps it, so its older backups still open without
their sheets — and **never the `entangled_key`**: an export holds no hardware slot, so nothing in
it could use `K_P`, and `K_P`, unlike the VMK an export carries, survives every rotation, so an
export that carried it would hand the vault's second factor to whoever leaks the export, for
good. An export's slot region header is therefore written with `entangle` 0, a zero
`entangle_salt` and zero Argon2 parameters, and adopting one chooses the entanglement afresh at
its first way in (§15). The escrow records mean that whoever opens an export with one of its
recovery keys can read every recovery key the vault had when the export was made. With one
recovery slot that is nothing new; with more than one, all recovery keys share a fate: an export
or a copy that may have leaked is answered by replacing every recovery slot of its date and
rotating, in one commit, and by changing the entangled password, with a rotation of its own, if
the vault has one (§8, §15, `DESIGN.md` §5). Nothing else travels.

**R29, R30 — Retired (Revision 2).** `rewrap_stale` and the completion of a deferred rotation are
gone with the per-slot entangled password (§18.1): no rotation lacks a slot's secret any more, so
no bit of `flags` sits outside the AAD (§6.1) and no slot is ever left behind (§8). The numbers
are kept so that the rules after them do not renumber.

**R31 — A writer keeps the losing superblock's state intact for one more commit.** The two
superblock copies are only a fallback if what the losing copy references still exists. So a
transaction never writes into an extent the live superblock references, nor into one the
previous commit freed — the previous index and free-map extents, and the data of files it
replaced or deleted — nor into one an open reader still holds; those extents are published as
free in the map the commit writes, but allocated only from the commit after next. **What the
fallback promises is a complete state, one whose every file is readable**: a reader that finds
the live copy damaged opens the archive one commit behind — except after a commit that gave the
tail back, where it opens that same commit's state. A writer also never truncates anything but a
reservation it made itself at the end of the file within the commit that frees it; space freed
at the tail is reclaimed by the **next** commit — the quarantine's own expiry — which the
archive layer issues at once as an empty commit whenever a commit has freed the tail (`APP.md`
§2.3), so the losing copy is never left pointing past the end of the file. That follow-up commit
is what makes the fallback its own state rather than the one before it, and there is no other
way round it: no placement can shorten the file while a copy still references a byte of the run
being given back, so the losing copy is retired onto the state just committed *before* anything
is truncated, and brought onto the follow-up commit's state after the flip. Both copies then
name one state — the same files, readable — and the previous state is spent. A retired copy
carries that state's superblock at one less than its number, since two valid copies are never
equal (§4) — the same shape §4's initialisation leaves on a new file and a compaction on a fresh
one, and the reason a reader accepts an index or a registry sealed at `seq` + 1 as well as at
`seq`, and at nothing higher (§7, §11). That is the price of the truncation this rule requires,
and it is paid only by a commit that freed the tail; every other commit leaves the fallback one
behind, as above. Two things this rule assumes, written
down after an outside audit (2026-09-09): **`Sync` is honest** — a drive that acknowledges a
write before it is persistent voids every ordering here, as it voids every journaling file
system's, and no barrier the format could add would restore it; and **the readers a writer
protects are its own** — the extents an open `Reader` holds are known to the handle that opened
it, so a second handle on the same file in the same process is refused while a writable one is
open (the archive layer's rule), and a reader in another process, which the writer's lock does
not stop, fails closed on the chunk it was reading (a tag that does not verify, or an extent
past the end of the file) and is never served wrong bytes. Open reclaims as free whatever no
superblock references (the tail an interrupted transaction appended), and never writes: a stale
envelope after an interrupted key rotation is reported, not repaired.

**R32 — A tombstone keeps its identity and its merge fields and nothing else.** Deleting a file
sets `state = 2` and advances `revision`, `last_writer` and `modified_at`; it keeps `file_id`,
`name` and `dek_epoch` (monotone per file, never reused); it zeroes `orig_size`, `stored_size`,
`data_off`, `content_hash`, `dek_nonce`, `wrapped_dek` and `dek_created_at`; and it sets
`storage` to raw so that no tombstone references the dictionary, which may then be replaced or
cleared once no live record uses it. Deletion makes the content **unreachable**: the commit writes
a whole new index and the deleted file's `wrapped_dek` is not in it, so nothing a reader follows
leads to the key any more.

**What "cryptographic erasure" means here, and what it does not.** It means exactly the sentence
above — the key is dropped from the structure a reader follows — and it is worth being precise
about the rest, because "erasure" invites more than it delivers:

1. **The DEK is unreachable, not erased.** The deleting commit's own losing superblock still names
   the *previous* index, which carries the wrapped DEK: R31 keeps that state whole for one more
   commit so that a torn live copy opens something complete, and that state is the one in which
   the file was not yet deleted. From the next commit on, no live superblock names an index
   carrying it.
2. **Retiring a superblock removes no bytes.** The previous index's ciphertext lies in an extent
   the commit published free, and a freed interior extent keeps its bytes until something writes
   over it. The deleted file's own ciphertext does the same.
3. **Those bytes are not protected by their nonce having gone with the superblock.** AES-GCM is
   counter mode: a holder of the archive index key who finds an old index extent can guess its
   first plaintext block — an index opens with `index_version` and a `dict` length, both
   predictable — XOR it with the ciphertext to recover that keystream block, and decrypt the
   keystream block with AES to recover the counter block it came from: `IV ‖ 0^31 ‖ 2`, since a
   96-bit IV makes `J0 = IV ‖ 0^31 ‖ 1`, `J0` is spent on the tag mask, and the first plaintext
   block is encrypted under `inc32(J0)` (SP 800-38D §7.1). The IV is that block's leading 96
   bits, so the whole old index falls out without its superblock; only its *authentication* is
   lost, and confidentiality was never in the nonce. So "the nonce is gone" is not a security
   argument, here or anywhere.
4. **What removes it.** A **compaction** writes a fresh file from the current records alone: the
   old index and the deleted extents are not in it, and the file that held them is replaced. A
   **key rotation** puts the old index beyond the archive's current key — it opens only under the
   retired one, which §7.2 keeps deliberately so that older copies of the file stay readable, so a
   rotation moves the reach rather than ending it until that retired key is pruned.
5. **The medium is outside the format's reach.** Blocks freed inside the file, the file the
   compaction replaced, backups, snapshots and copies someone else holds are not this rule's to
   promise anything about (`DESIGN.md`, "what no design can revoke").

A user deleting a file in order to destroy it is therefore served by a compaction, and by the
commit after next only against a reader who follows the format rather than the bytes.

**A directory tombstone is the same rule with one field short.** Deleting a directory — the same
write tombstoning every live record beneath it, R39 — sets `state = 2` on the directory record and
advances `revision` and `last_writer` **only**: it keeps `dir_id`, `parent_id` and `name`, so the
shape a merge needs in order to explain what went is still there; it has nothing to zero; and it
leaves `modified_at` exactly as it was, because a folder's `modified_at` is the folder's own time
and not a clock (§11). Files swept up by that write follow the file rule above, their
`modified_at` advanced like any other deletion's. Keeping a tombstone's name costs nothing: R39
folds names among *live* children only, so a tombstone reserves nothing.

**R33 — Compaction and key rotation, what they keep.** Compaction writes a fresh file with the same `archive_id` and `kid`, every record — directory and
file, live and tombstone, unchanged apart from a live file record's `data_off` — and the
dictionary; the records are re-encoded in the order §11 requires, directories before the files
that name them, and no `dir_id` or `file_id` changes under compaction or key rotation, so the
tree a caller was holding is the tree it gets back (`APP.md` §3); live extents are copied verbatim, since every chunk
AAD and every wrapped DEK binds `archive_id` and `file_id` and would fail under any other.
**Compaction continues the sequence**: the fresh file's copy A carries the source's committed
`seq` plus one and its copy B the same superblock one lower, which is §4's initialisation rule at
*n* and *n* − 1 rather than at 1 and 0. It does not restart at 1, because one `archive_id` must
never name two different contents by the same `seq` — a compacted file that began again at 1
would collide with every state the source had published, and R36's identity would hold only until
the first compaction. A writer that cannot advance refuses the compaction, as §4 requires of
every commit.

Key rotation re-wraps every live DEK under the new archive key's wrap key with a fresh nonce and the
same `dek_epoch` (the DEK AAD does not include the kid), re-seals the index with the new kid in
its AAD, and rewrites the envelope last. **The registry is written first**: the new version is
recorded as current and the old retired before the archive is touched, so a crash anywhere
leaves an archive under one of two keys the registry holds — the reverse order would leave, on
a crash, an archive under a key that exists nowhere. A reader opening an archive therefore tries the envelope's kid first and the archive's other
known kids after it. **The envelope is not the reader's only way in** (found by an outside audit,
2026-09-09): rotation rewrites the 4096-byte envelope in place, and a crash inside that write
leaves a checksum that fails — so a reader handed the registry's `archive_id` and every key the
record holds treats an envelope that does not decode as *absent*, tries each key against the
superblock and the index (whose AAD binds `archive_id` ‖ `kid`, which is what decides), reports
the envelope stale, and the next *Verify* rewrites it before the hash is taken (`APP.md` §3 —
Open itself never writes); only when no key opens the index is the file corrupt. §10
already says the envelope is trusted for nothing but a fast lookup.

**An intact envelope of an unsupported `format_version` is refused, not treated as absent.** The
recovery above is for an envelope that is *torn*: one that does not decode, or whose checksum
fails. An envelope that decodes and whose checksum holds is what the writer meant to leave, and if
its `format_version` is not one this reader supports then the file is a later format's and this
reader has no business opening it — it refuses with the version error, tries no key, recovers
nothing and repairs nothing. The difference matters because the repair is the damage: a reader
that treated a version it does not know as "absent" would open a newer file through the candidate
list and then, at the next *Verify*, rewrite the envelope in its own version over it. That is the
opposite of fail-closed evolution (§1, §10), which is the whole reason the field is there.

**R34 — One token, one slot.** No two non-empty slot records in a region may carry the same
`slot_pubkey`; a decoder refuses the region (alongside R21's `recipient_id` rule), and a writer
refuses the mutation that would produce it (in this implementation the keystore's invariant
check, which every mutation passes through; the format encoder validates records, not sets). Reason: an unlock walks every active slot and runs
the credential's ceremony against each one whose verifier matches, and the region is only
checksummed — a file spliced to name one token in 32 slots would put 32 touch prompts in front
of the user before the registry's authenticated hash (R25) could say the region was altered.
Touch is the one barrier a hardware slot keeps against software on the machine, and a user
trained to touch through a run of prompts has lost it.

**R35 — `modified_at` dates a keystore, and the registry vouches for it.** Every commit writes
the wall clock (Unix seconds) into the superblock's `modified_at`, never less than one past the
previous value, so a clock set back cannot make a later state look older; an export, being a
fresh file, carries the time it was made. The field is plaintext so that a copy can be dated
before anything is unlocked — which backup is the newer one is a question the user asks with
the recovery key still in the drawer — and it is in the registry's AAD, so an edited date
cannot be acted on: the copy still shows the false date, but it fails to unlock. The registry's
own `modified_at` inside the ciphertext is the same value. Filesystem timestamps are not consulted for anything: copying,
syncing and restoring rewrite them.

**R36 — A save records identity, not a hash.** Every commit that publishes an archive records
`last_seq` (the receipt's superblock `seq`), `last_stored_size`, `last_written_at` and
`revision` in the archive record. `last_ciphertext_hash` is a whole-file read and is refreshed
only where the file is already read end to end — compaction, and an explicit verify — with
`hash_at_seq` set to the `last_seq` of that moment; a hash whose `hash_at_seq` is behind
`last_seq` is stale by that many commits and is shown as such, never as corruption. Reason: a
manager that re-read 48 GB to save three renames would not be used. Key rotation and envelope
repair change bytes without refreshing the hash, so they too leave it behind.

**The identity is (`archive_id`, `seq`), and `seq` is monotonic for the life of an `archive_id`.**
It counts commits and never restarts: not on a key rotation, which is a commit like any other, and
**not on a compaction**, whose fresh file carries the source's committed `seq` plus one (R33). One
`archive_id` therefore never names two different contents by the same number — the pair identifies
a state for as long as the archive exists — and a copy's number is authenticated by the index it
names (§11), so a raised `seq` is a file that does not open rather than a copy that lies about
which state it holds. The creation of the archive is the one place a sequence begins, at 1 (§4);
nothing afterwards resets it.

**R37 — Session timeouts live in the registry.** `idle_minutes` and `absolute_minutes` are
authenticated under the Metadata key, so a process that cannot unlock cannot lengthen them; a
settings file is never consulted for them. Zero means the reader's default (10 and 60). A reader
clamps what it finds (idle at most 30 minutes, absolute at most 8 hours) and treats absent,
zero or out-of-range values as the default, never as "no timeout"; there is no value that
means off.

**R38 — The recovery key is kept once more, under the VMK.** A recovery key is shown to a human
once, when it is made, and humans lose paper. So the registry keeps, for every active recovery
slot, a `recovery_escrow` record in the secrets section (§7.6): the 16-byte `R` under
AES-256-GCM with `KWK_secrets` (R3) and the AAD of R22, keyed by the slot's `recipient_id`. The
record's life is the slot's: written by the commit that creates the slot (creation, `AddSlot`,
or a replacement of the recovery slots, which seals it under `KWK_secrets'`, §8),
removed by the commit that removes it, re-encrypted under `KWK_secrets'` by a rotation (§8 step
3), which also drops it if its slot is gone. Only a key derived from the VMK opens it; the
cached keys of a session (`DESIGN.md` §10: KWK, Metadata, DB) cannot, so showing a recovery key
again is a ceremony that recovers the VMK through a protector first (`APP.md` §3 Keys). Escrow
adds no new principal — whoever can open a record already holds the VMK — but it makes a VMK
exposure a recovery-key exposure: the digits a VMK holder reads outlive every rotation, since
rotation re-wraps the recovery slot from its public keys, and the answer to a suspected VMK
exposure is replacing every recovery slot and rotating in one commit — the new slots'
`recovery_escrow` records sealed under the new `KWK_secrets` only, so no new recovery key is
ever readable with an exposed VMK (§8) — and changing the entangled password if the vault has
one, with a rotation of its own: `K_P` sits under the same `KWK_secrets` (§7.6) and, like
the digits, survives every rotation (`DESIGN.md` §5). Before a showing, the reader derives the
slot's X25519 key from `R` (§3.1) and checks it against `slot_pubkey` (§6.3); a record that does
not match its slot is refused, never shown. Every recovery slot has its record from the commit
that creates it: registry version 3 is the only version read or written (§7), so there is no
slot without one. Orphans are the keystore layer's concern, since the format layer never sees
the slot region: every write of the slot region — creation, `AddSlot`, `RemoveSlot`, `Rotate`
and a rotation that carries a change (§8), an export — writes the registry with the
`recovery_escrow` records of exactly the recovery slots active in the region it writes. That
rule is kind 1's alone: the `entangled_key` and `vmk_history` records belong to the vault, not
to a slot, and no slot-region write ever drops one — the one exception is an export, which by
R28 leaves the `entangled_key` behind and takes the history. A record that does not unwrap fails
the rotation (§1, fail closed), and two records of the same kind with the same `id` are invalid.

**R39 — The tree.** The root is implicit: id zero, never a record, the parent of every top-level
record. A live file's or directory's `parent_id` is the root or a **live** directory record of the
same index; a tombstone's may name anything. No record's id is all-zero and no id names two
records: a `dir_id` is unique among the index's directory records, a `file_id` among its file
records, and no `file_id` equals a `dir_id`, tombstones counted alongside live records in all
three. The all-zero id is the root, which has no record — a record claiming it would be a second
root whose children could not be told from the top level — and it is what the app reads as *the
root* wherever it takes an id (`APP.md` §3). One id therefore names one record for as long as the
archive keeps it: it is what a `parent_id` resolves against, what a merge keys on (`SYNC.md` §5),
and the single id space `Delete`, `Rename`, `Move` and `Extract` address. A writer mints a fresh
random 128-bit value the way a KID is minted (§7.2), never one the index already holds and never
one it has freed — a recycled id would let a peer's delete land on a new record. An all-zero id, a
repeated one, or an id standing in both tables is invalid, and is never settled by taking the
first record found; `parent_id` carries another record's id or the root's zero, and `pack_id` and
`last_writer` are not identities of the record that carries them. Among the live children of one
parent, files and directories share one namespace and their names are unique under simple
Unicode case folding (Go's `strings.EqualFold`). Every live directory reaches the root by
following `parent_id` in at most 255 steps without meeting itself — a longer chain or a cycle is
invalid — and the joined path of every live record is at most 4096 bytes (R20). A reader checks
all of this before the index is used (§1, fail closed), identities first — no id resolved until
they are known distinct, since every check below assumes one id names one record — then the
directories' chains to the root, then the files against them, each `file_id` checked against the
directory ids as well as its `parent_id`.

**The writer holds the same invariants, ahead of the work.** The index encoder refuses a tree that
breaks any rule of this R, so no commit, compaction or key rotation publishes an index the next
open would reject on these grounds; the index is encoded whole — unlike the slot region, whose
set rules R34 leaves to the keystore because no slot encoder sees more than one record at a time
— so the walk has one place to live and compaction and rotation inherit it by re-encoding through
it. Neither check stands in for the other: the reader's answers an archive from an untrusted place
and is never skipped because a writer is presumed to have checked; the writer's answers a bug of
our own, and the cost of its absence is not a refusal but an archive that does not open — R31's
fallback opens one commit behind when a superblock is torn, not when a live index decrypts,
decodes and then fails this rule. Two of these bounds are properties of a whole subtree, so a
writer's blast radius is never the one record it was handed: every staged change that creates a
record, or that changes a live record's `name` or its `parent_id`, re-checks that record **and
every live record beneath it** — each live directory among them still reaching the root in at
most 255 steps, and each of them, file or directory, still joining to a path of at most 4096
bytes. Renaming `a` to a 250-byte name lengthens every descendant's path; moving a subtree
re-depths all of it; walking a folder in does both to records that do not exist yet — and in each
case the record the caller named looks fine. Sibling uniqueness is the writing layer's rule too,
and not its caller's: every operation that gives a live record a name or a parent refuses a name
that folds onto a live child of the target parent, compared against the index the transaction is
building rather than the one last committed, so a directory staged a moment ago is as real a
parent as any. A record is not its own sibling — changing only the case of a name is a rename,
never a collision; a tombstone is not a live sibling, so a deleted record's name is free; and
replacing a live record's content leaves its name and parent alone and cannot collide. A change
that would break any of this is refused before the working index is touched, and a merge that
would produce a collision or a cycle resolves it before it encodes (`SYNC.md` §5) rather than
leaving the next open to find it. The app's own pre-flight (`APP.md` §3) is there to put the
question to the user once, never to be the only guard.

Deleting a directory tombstones it and every live record beneath it in the same write, so a live
record never stands under a tombstone; moving a directory into itself or into a descendant is
refused. Nothing is ever derived from a path: extraction creates a directory because its record is
live, never because a file's name has a prefix, and a `name` with a `/` is invalid.

**R40 — A live extent may be moved within the file, verbatim.** A commit may give a live file
record a new `data_off` whose extent holds a byte-for-byte copy of the old one — nothing about
the content changes: the same DEK, the same nonces, the same tags, and the chunk AAD
(`archive_id ‖ file_id ‖ alg_id ‖ chunk_size`, §12) names no offset. The destination is taken
from the published, unquarantined free space (R31's writer rule) and lies **wholly before the
source**, never appended: a move that would not lower the extent is not a move, and a file
larger than every hole before it is skipped, the run going on to the next. The index is
committed naming the new extent; the old one is freed by that commit and quarantined like a
deleted file's. A reader that holds the old extent keeps reading it where it lies — R31 keeps a
held extent from reuse and from truncation until the hold ends — and nothing is ever
retargeted. One commit may move several extents, each to its own place, within a budget of bytes
the app sets (`APP.md` §2.3); a cancel is honoured per chunk of the copy, not per extent, and one
that lands before the commit publishes leaves the originals live and the copies in free space,
while one between two commits leaves a consistent archive with its live data lower in the file
than before, the next such commit going on from there. What a move gives back is the tail, when
the last live byte moves down and the follow-up commit of R31 truncates it; the metadata a commit
writes takes space of its own — the free map is always appended, the index when no hole holds it, and a move commit keeps its
index out of the run the follow-up will truncate — so a single move commit may leave the file
larger for the moment, and what came back is
never confused with what was moved. This is compaction **in place**: an archive gives its space
back without a second file and without ever needing twice its size on disk. Whole-file
compaction (R33) remains, on request, for what a move cannot do: a file whose extent is larger
than every hole before it.

**R41 — A writer retires the state before a slot region write, and leaves no registry no
superblock names.** The keystore's two superblock copies alternate (§4), so after any commit the
copy that lost still names the previous state: its slot region copy and its registry, intact and
kept addressable on purpose. After a commit that wrote the slot region — a slot added or
removed, the header changed, a rotation — that state can hold a way in the commit withdrew: a
removed slot's record, the hardware slots under the old `K_P` or under none, a replaced recovery
slot, and through that state's registry every archive key and every escrowed recovery key of its
moment (R38); after a rotation it is also the one state the retiring VMK still opens. A
registry-only commit does not end it: it names the live region and leaves the other copy's bytes
as they were. Nor is a registry gone when no superblock copy names it: its ciphertext stays
where it was written until a later write lands on it, and the registry is AES-256-GCM, a counter
mode, so whoever holds the Metadata key it was sealed under and knows one block of its plaintext
— every registry of a vault begins with the same 16 bytes, its format version and the start of
`device_id` — recovers the counter, and with it the nonce, and reads the rest. Nothing need be
damaged to use any of this: whoever holds the file can read it. So **every slot region write
fills the rest of its 128 KiB copy with zeros; every registry write fills the rest of its last 4
KiB unit with zeros**, never past the file's physical end before the commit nor into the live
registry's extent; **after every commit's flip and trim, the writer writes zeros over every 4
KiB unit of `[0x42000, the file's physical end)` that holds no byte of the registry either
superblock copy names** and holds a nonzero byte. The physical end is the end as far as the
writer has written, which a commit that failed before its flip after writing its registry past
the last flip's end has moved, so the writer keeps it rather than that last end: the trim cuts
to the later named registry's end, and the zero-fill covers what a failed trim leaves. The
zero-fill never writes a unit that holds such a byte, so never a sector a reader of either state
reads (the 4 KiB unit is the atomic-write unit, §17), and never a superblock, so that it has no
commit point; it is not made when the superblock copies, read again first, show that another
writer has committed since the flip. The trim and the zero-fill are made durable by an fsync
after them, made whenever either changed the file: until it succeeds a power loss can bring back
what they removed, so the writer counts the retirement owed however the bytes read back through a
cache, and a retry that finds nothing left to zero makes that fsync all the same. And the writer
follows a commit that wrote the slot region
at once with a **retiring commit**: the live slot region, byte for byte, written into the copy
the live superblock does not name, the rest of that copy zeroed, and the registry re-sealed at
the same generation with only its `modified_at` advanced (R35) and its `slot_region_hash`
carried, which the writer does only while the live region verifies against that hash (R25); its
superblock goes to the losing copy, as every commit's does, and its zero-fill follows. The live
copy is never written in place (§4): a live copy that holds bytes past `slot_region_len`, or a
live registry whose last 4 KiB unit holds bytes past its tag, as a writer before this rule could
leave, is settled by a second retiring commit once the first has left it no longer live, and a
file still owed after two is treated as corrupt. **A retirement is owed** exactly while the live
slot region copy holds anything past `slot_region_len` but zeros; or the other copy holds
anything but the live region followed by zeros, or zeros alone; or the losing superblock copy
fails its checksum, carries a `vault_id` or a `vmk_generation` other than the live one's, names
a registry extent that does not lie inside the file, or names a slot region copy whose bytes
`[0, its slot_region_len)` are not exactly the live region; or a 4 KiB unit of `[0x42000, the
file's physical end)` holds a nonzero byte outside both named registries. A byte the writer
cannot read counts as owed, and the file still opens, since no reader of either state needs it;
so, for the writer that made them, does a trim or zeros whose fsync has not succeeded, which no
reading of the bytes can show.
The predicate is over the file's own bytes, so it survives a failed retiring commit — one that
wrote its bodies and lost its superblock write included — a crash between the two commits, a
zero-fill cut short, a reopen and a copy of the file, and it trusts no field anyone could clear:
`rotation_pending` stays reserved (§5). While a slot region copy or the losing superblock copy
is owed, every registry-only commit the writer makes carries one retiring pass in its own flip,
when the live region verifies (R25), or, when that pass cannot be written, is made as the plain
commit it is; registry bytes alone are met by every commit's own zero-fill. While anything is
owed the application writes no slot, no new, removed or forgotten archive record and no secret,
and exports no backup, before the retirement has landed in full (`APP.md` §2.1); the writer
finishes it after unlocking, before the vault is used. A slot region that fails R25 is never
written forward: in place of each retiring commit the writer then makes a registry-only commit,
which carries the hash it was given as every registry-only commit does, and, once both
superblock copies name the live slot region copy, reads them again and writes zeros over the
other copy, which neither names, and makes the zero-fill; what can then remain is a live copy's
own tail, and while it does the application refuses what it holds until a copy is imported
(`APP.md` §2.1). The retiring commit decides nothing the first did not; its failure does not
undo the first. What it does not change: a reader still chooses a superblock copy by its
checksum and `seq` alone (§4) and reads the region and the registry that copy names, with no
fallback on a damaged body; with the live superblock copy damaged, the other opens the same
state after a retirement, and the state one commit behind otherwise. What it does not establish:
physical erasure of the old bytes, which an SSD may keep, as it may keep the space a trim gave
back (`DESIGN.md` §5), or anything about copies of the file taken before it landed, the dated
copy included that an import keeps of a vault that still owes one, which the import's
confirmation names (`APP.md` §2.1). A rotation's own atomicity is §8's and is not changed by it.
The word is this rule's own: a retiring commit is a full commit, neither R31's retired copy, a
superblock copy carried at `seq` − 1 onto the live state, nor a slot whose `slot_state` is 2.

**R42 — The curve follows the slot type** (Revision 3, 2026-12-07, §19). A non-empty slot record
of `slot_type` 1 carries `curve_id` 3 (NIST P-384), whatever its `key_source`; one of `slot_type`
2 or 3 carries `curve_id` 2 (X25519). Every other pairing is invalid, and so is every other
`curve_id`: `1` (NIST P-256, the hardware curve until Revision 3) stays assigned and is refused.
A reader checks, in this order, before any curve operation: (1) `slot_type` is known and
`curve_id` is the one it requires; (2) `epk` and `slot_pubkey` are each exactly that curve's
public-key length, 97 bytes for P-384 and 32 for X25519; (3) for P-384, each of the two is an
uncompressed point (`0x04`) whose coordinates are both below the field prime and which lies on
the curve (Go: `ecdh.P384().NewPublicKey`; the point at infinity has no such encoding). Each
field's length is already bounded by its record's `record_len`, and every `record_len` by the
128 KiB region, before any byte is allocated for it (§6, R15). A record that fails any of the
three fails the region (§6), as every invalid record does. Check (3) runs again on `epk`
immediately before it is sent to a token. A later revision that admits another curve for
`slot_type` 1 gives it its own `pre` labels (R3); it never shares P-384's.


---

# Part I — Keystore file

## 4. Keystore layout

```
0x00000  Superblock A          4 KiB
0x01000  Superblock B          4 KiB
0x02000  Slot region A       128 KiB
0x22000  Slot region B       128 KiB
0x42000  Registry              encrypted; offset and length in the superblock
                               registry_len + 16 bytes on disk: the ciphertext, then its tag
```

The keystore is small — a few MB even with thousands of archives — so the registry is **rewritten
wholesale** on every change and lands in one superblock flip. **No allocator is needed here.**

Superblocks alternate: write the one that is not live, fsync, and it becomes live by carrying the
higher `seq`. A reader takes the valid superblock with the higher `seq`; "valid" means the
checksum verifies.

**Initialisation, ties and exhaustion.** A new file is written with copy A at `seq` 1 and copy B
holding the same superblock at `seq` 0 — a valid predecessor rather than an empty or damaged
copy, so that a fresh file has no damage to report and the first commit, which targets B, has a
loser to leave behind. `seq` 0 is a real sequence number, not a marker for "unused". **Two valid
copies with equal `seq` are a corrupt file**: not a tie to be broken, and never "identical, so
take either" — equal numbers mean something other than this writer's alternation produced them,
and a reader refuses the file rather than choosing. A valid copy beats a copy that does not
decode whatever number the damaged bytes appear to carry, and the damaged copy is exactly the one
the next commit writes, which is how it is repaired. `seq` counts commits, one per commit, and
**never wraps**: a writer that would pass 2^64 − 1 must refuse the commit rather than wrap to 0,
since a wrapped counter would make the new state lose to the old one — a rule no file will reach
and every writer must keep, the range being what it is. Nothing resets it either: an export is a
new file rather than a new sequence, and starts as any new file does (R28). All of this holds for
the archive superblocks of §11 as well, which alternate by the same rules — with one addition
there: an archive's compaction writes a fresh file and still continues the sequence, at *n* and
*n* − 1 rather than 1 and 0, since the contents keep their `archive_id` (R33, R36).

**A new registry never lands on the committed one.** The extent the winning superblock names —
`registry_off` through `registry_off + registry_len + 16`, the appended tag included (§5, R19) —
is not written to by the commit that replaces it. The commit places the new registry at the fixed
`0x42000` when the live registry lies above it and the new one, tag included, ends at or before
where the live one begins; otherwise at the next 4 KiB boundary at or after the end of the live
registry's tag. The two extents are therefore always disjoint, and the committed registry is
intact until the flip and after it. The order is a barrier, not just a sequence: the slot region
(when the commit writes one) and the new registry are written, **fsynced**, and only then is the
inactive superblock written and fsynced, so no flip can be durable before the bytes it points at
are. Once the flip is durable the file is trimmed to the end of the later of the two registries —
the losing superblock's extent stays addressable, so a reader that finds the live copy damaged
still has a registry to open, which is R31's guarantee one level up.

**Nor does a registry the two superblock copies no longer name stay in the file** (R41). Every
registry write fills the rest of its last 4 KiB unit with zeros, never past the file's physical
end before the commit nor into the live registry's extent; and once the flip is durable and the
file trimmed to the later named registry's end, the writer reads both superblock copies again
and, if no other writer has committed since, writes zeros over every 4 KiB unit from `0x42000`
to the file's physical end that holds no byte of either named registry and holds a nonzero byte,
then fsyncs whenever the trim or the zeros changed the file: a cut or zeros the disk does not
yet hold come back with a power loss, so until that fsync succeeds the writer still counts the
retirement owed, and a retry that finds nothing left to zero makes it all the same.
A unit that holds any byte of a named registry is never written, so the zero-fill never rewrites
a sector a reader of either state reads (the 4 KiB unit is the atomic-write unit, §17), and it
writes no superblock, so it has no commit point: cut short, it leaves only bytes no superblock
names, which the next commit's zero-fill or the next unlock's retirement clears. Such bytes are
not harmless: the registry is AES-256-GCM, a counter mode, so whoever holds the Metadata key a
registry was sealed under and one block of its plaintext — every registry of a vault begins with
the same sixteen bytes — reads the rest.

### Why the slot region is doubled too

Slot mutations must be crash-atomic, and a VMK rotation rewrites **every** slot record with a
fresh `epk` and `wrapped_vmk`. Overwriting in place would let a crash leave a corrupt slot region
and an unopenable keystore.

Allocating a second landing site from a free map was rejected: the registry is encrypted and needs
the Metadata key, while slot writes happen around unlock and rotation. Doubling the region instead
reuses the superblock argument one level down and needs no new correctness reasoning:

```
1. write the new slot region into the inactive copy, the rest of the copy zeroed (R41), fsync
2. write the inactive superblock with seq+1 pointing at it, fsync
```

Record sizes differ by an order of magnitude between slot types, so size the region for the worst
case:

| Slot type | Record size | Why |
| --- | --- | --- |
| Hardware (PIV) | ~400 bytes | one P-384 `epk`, one `slot_pubkey`, two 32-byte salts, no credential ID |
| Recovery / standalone password | **~3.3 KB** | hybrid: `ek` 1568 + `ct` 1568, plus the X25519 halves (§3.1) |
| `prf-derived` *(reserved)* | up to ~1.3 KB | a FIDO credential ID may reach 1023 bytes |

**`slot_count` is capped at 32**, and 32 hybrid slots is ~106 KB, so **128 KiB per copy** covers
even a pathological configuration with room left. A realistic vault — two hardware keys and one
recovery key — is 4,244 bytes (R18).

The cap is a judgement rather than a technical limit: a vault with 32 unlock methods is a
misconfiguration, and each extra slot adds to the cost of reasoning about the invariant.

## 5. Keystore superblock

Fixed 4096 bytes. Everything before `checksum` is covered by it.

| Field | Type | Notes |
| --- | --- | --- |
| `magic` | `u8[8]` | ASCII `ENFOLDK\x01` |
| `format_version` | `u16` | `1` |
| `reserved0` | `u16` | |
| `seq` | `u64` | Monotonic; higher valid superblock wins |
| `vault_id` | `u8[16]` | Random at creation, **immutable**. In HKDF info strings and AADs |
| `slot_region_off` | `u64` | Which slot region copy is live |
| `slot_region_len` | `u64` | The encoded region's own length: the 32-byte header plus the records packed after it (§6), never the 128 KiB the copy is sized for. The rest of the copy is not part of the region, is not read, and is not covered by `slot_region_hash` (R25); a writer reads it only to decide whether a retirement is owed (R41) |
| `registry_off` | `u64` | |
| `registry_len` | `u64` | Ciphertext length, excluding tag. The tag follows the ciphertext, so the extent occupies `registry_len + 16` bytes on disk |
| `registry_nonce` | `u8[12]` | 96 bits drawn fresh from the OS CSPRNG at every **sealing** of the registry — a verbatim copy of sealed bytes is not one; never derived from `seq` and never reused (R22) |
| `registry_tag` | `u8[16]` | The registry's AEAD tag — **stored twice**: here, and appended to the ciphertext extent. A reader requires the appended copy to equal this one and reports a difference as corruption, before any key is tried (R22) |
| `vmk_generation` | `u64` | `1` at creation; incremented on each VMK rotation, so `0` never exists. Plaintext and checksummed only: it orders, it never decides (§6.2, §18.2) |
| `rotation_pending` | `u8` | Reserved since Revision 2: written zero — a rotation is one atomic flip and can no longer be partial (§8) — and ignored on read, since the superblock is checksummed, not authenticated, and failing on it would hand anyone with write access a one-byte denial of service |
| `modified_at` | `i64` | Unix seconds of the commit that sealed this registry; never decreases; an export's is the time of the export (R35) |
| `reserved1` | `u8[…]` | Zero-filled to 4064 |
| `checksum` | `u8[32]` | SHA-256 over bytes `[0, 4064)` |

**Checksummed, not authenticated.** It must be readable before unlocking, so no key exists to MAC
it. Integrity of what matters comes from the registry AEAD instead: `seq`, `registry_off`,
`registry_len`, `registry_nonce`, `vault_id` and `modified_at` are all in the registry's AAD, so
editing them causes an authentication failure rather than a silent misread. `seq` is there for the
freshness it decides: the higher valid copy wins, and the number that wins must be the one the
registry it names was sealed under — or one less, §7's single tolerance for the copy §4 retires
onto a state it did not itself publish, never one more. A reader that opened through that
tolerance takes the number the registry authenticated under as the state's, and writes from it
(§7, R36).

## 6. Slot region

```
u32    slot_count
u8     entangle          0 off · 1 on; any other value is invalid (§1)
u8     argon2_p
u8[2]  reserved          written zero, ignored on read
u32    argon2_m          KiB
u32    argon2_t
u8[16] entangle_salt
then slot_count records, each prefixed with u32 record_len
```

**The header is 32 bytes**; the first record begins at offset 32 and a region shorter than that
is invalid. R21's canonicality covers the header as well as the records: every byte but
`reserved` is represented by the decode and re-encoding reproduces it, which the fuzz target
asserts over the whole region.

**The vault's entanglement lives here** (Revision 2, §18.1). With `entangle` 0 the other four
fields are zero and R24's bounds are not applied — the carve-out for a reader that will run no
Argon2id; with `entangle` 1 all four are non-zero, R24's bounds and its work ceiling are checked
before any derivation, and a header that breaks either rule is invalid. `entangle_salt` is 16
fresh random bytes, drawn from the OS CSPRNG **by exactly the writes that set the vault's
password or change it** — creating a vault with one, taking the first way in of an adopted export
(§15), turning the switch on, a password change, and the switch of a password vault to a YubiKey
(below) — and never reused. Turning the password off zeroes all four fields, and so does adding a
standalone password to a vault whose switch is on (below). **No other write draws one, and no
other write alters the header**: a write that is not about the password carries the header
forward byte for byte, `entangle_salt` included, whatever else it changes (see *What
authenticates the header* below, which is why the carried bytes are the ones R25 already vouched
for). The lock screen reads the header to know whether to ask for the password before the PIN.

*What authenticates the header.* No slot record does: R14's AAD is the record's own bytes, and
extending it to the header would make turning the password on or off re-wrap the standalone
password slot, whose `pre` needs that password typed (R8) — which would break the rule that
switching and changing are offline. Two things cover it instead. The derivation binds it: all
five fields feed `K_P`, and `K_P` feeds every entangled hardware slot's `IK`, so an edited header
yields a key that opens nothing rather than a weaker one — an attacker who wants to brute-force
runs Argon2id at whatever parameters he likes on his own machine, so the parameters need no
protection against *him*, only R24's ceiling against the multi-gigabyte allocation a hostile
header would otherwise demand of the honest reader. And `slot_region_hash` (R25) covers the
header as part of the region as written, which is what catches an edit to `slot_count` or to a
header the current way in does not read. The R25 check runs only after the registry decrypts,
so an unlock against an edited header first shows as *this credential did not open the vault*,
indistinguishable at that moment from a wrong password; it is named as tampering when the vault
is opened a way that does not use the header, and from then R25's freeze applies — no rotation,
re-wrap or slot mutation, which includes turning the password on, changing it and enrolling a
key. A write never takes these values from the file: setting or changing the password draws a
fresh salt and takes `argon2_m/t/p` from the app's defaults, turning it off zeroes the switch and
the other four fields with it, and every write that is neither — the whole of the rest — copies
the header forward byte for byte after R25 has passed.

**Two writes change the slot set and the header in one commit** (ruled 2026-11-07); each is a
composition of what this section and §6.4 already allow, and neither changes a byte of the
format. *The switch of a password vault to a YubiKey* removes the standalone password slot, adds
the hardware slot, and writes the header with `entangle` 1, a fresh `entangle_salt`, the app's
Argon2id parameters and the `entangled_key` record (§7.6) holding the `K_P` they derive from the
password the vault keeps, in the same words or new ones, all in one superblock flip. No
two-commit route exists: no legal set holds a standalone password beside a hardware slot (§6.4),
and the only legal state between them, recovery slots alone, is the one this avoids, so a crash
leaves the password vault or the YubiKey vault, never a mix. The invariant is evaluated over the
final set under the header the commit writes before the salt is drawn and before Argon2id runs,
and so is every other refusal the records alone decide: the new record's label (valid UTF-8 within
its 65 535 bytes, and the writer's own bound of 120 characters) and the region's room for it (§4's
32 records, the region's 128 KiB), measured on the encoding the commit would write. A writer asks
the same of an enrolment and of a first way in before the token is asked to make a key, so that
nothing is written to a token for a region that would refuse it (ruled 2026-11-07). Where the
label is a default the writer derives from the token itself (Enfold's "YubiKey" and the serial),
unknown until the token is read, the longest such label only admits and the shortest only refuses;
between the two the writer measures the token's own once it is read, before anything is asked of
it. A key not yet known is a size there, never an identity: the duplicate rule (R34) is decided
with the real key (the switch audit's second pass, the same day).
A vault that kept a `K_P` beside its standalone password (its switch turned on with no hardware
slot) has that record replaced, never inherited. It may carry a rotation (§8). *Adding a
standalone password to a vault whose switch is on* — possible only where no hardware slot is
active, since the two never coexist — zeroes the header's five fields and drops the
`entangled_key` record in the same commit as the slot, as turning the password off does: a `K_P`
beside a password that opens the vault by itself protects nothing, and kept, it would wrap the
next hardware slot from words the user may no longer know. Each is a slot-region change and is
retired by the commit after it (R41).

A slot record is its fields encoded in the table's order, back to back, with no padding and no
alignment between them.

| Field | Type | Notes |
| --- | --- | --- |
| `record_len` | `u32` | |
| `slot_state` | `u8` | `0` empty · `1` active · `2` retired |
| `slot_type` | `u8` | `1` external-ECDH · `2` standalone-password · `3` recovery |
| `key_source` | `u8` | For type 1: `1` yubikey-piv · `2` prf-derived *(reserved)* · `3` phone-native |
| `curve_id` | `u8` | `2` X25519 · `3` P-384 — fixed by `slot_type` (R42). `1` P-256 is retired and refused |
| `recipient_id` | `u8[16]` | Random, stable for the slot's life; used in HKDF info and AAD |
| `flags` | `u32` | bit0 *reserved, must be zero* (was `has_entangled_password`, Revision 2) · bit1 `prf_raw_salt_mode` · bit2 `uv_required` · bit3 *reserved, must be zero* (was `rewrap_stale`) |
| `label` | `string` | Display only — never matched on |
| `created_at` | `i64` | |
| `epk` | `pubkey` | Per-slot ephemeral public key; regenerated on every re-wrap |
| `slot_pubkey` | `pubkey` | `P`, present for all asymmetric slots; **also the verifier** |
| `salt` | `u8[32]` | Argon2 salt of the standalone password slot; zero in every other slot type (R13) |
| `argon2_m` | `u32` | KiB; standalone password slot only, zero elsewhere (R13, R24) |
| `argon2_t` | `u32` | |
| `argon2_p` | `u8` | Part of the algorithm — changing it changes the output |
| `slot_salt` | `u8[32]` | Seed derivation and domain separation for derived-keypair slots (§3.1). A hardware slot derives no seed and writes it as 32 zero bytes |
| `mlkem_ek` | `bytes` (`u16` len) | ML-KEM-1024 encapsulation key, 1568 B. Software slots only; empty for hardware slots |
| `mlkem_ct` | `bytes` (`u16` len) | ML-KEM ciphertext from the last wrap, 1568 B. Software slots only; empty for hardware slots. Regenerated on every re-wrap alongside `epk` |
| `credential_id` | `bytes` (`u16` len) | FIDO credential ID; empty for PIV slots |
| `wrap_nonce` | `u8[12]` | |
| `wrapped_vmk` | `u8[56]` | AES-256-GCM over `VMK ‖ u64 vmk_generation`: 40 bytes ciphertext ‖ 16 bytes tag |

### 6.1 AAD for `wrapped_vmk`

**Every byte of the record from `slot_state` through `wrap_nonce` inclusive**, followed by
`vault_id`. `record_len` and `wrapped_vmk` are not part of it (R14).

The Argon2 parameters cannot be encrypted — they must be read before any key exists — but they
must be authenticated, or an attacker rewrites `argon2_m` from 1 GiB to 8 KiB and brute-forces
cheaply. Same for `epk`, `salt`, `flags`, `mlkem_ek` and `mlkem_ct` — all of `flags`, with no
exception since Revision 2. The vault's own Argon2 parameters and `entangle_salt` are in no
record's AAD: they live in the slot region header, and §6 says what covers them.

The `label` is in the AAD too, so a label changes only by re-wrapping its record under the new
one: the same VMK and generation wrapped again from the record's stored public keys, its
`recipient_id`, `created_at` and keys kept (APP.md §3, `BeginRename`; nothing in this layout moves).

### 6.2 `vmk_generation` travels *inside* the wrapped blob

`wrapped_vmk` encrypts `VMK ‖ u64 vmk_generation`, not the VMK alone. Inside the plaintext rather
than in the AAD, deliberately: AEAD authenticates its plaintext just as firmly, and this way a
successful unwrap **tells you** the generation instead of requiring you to know it in advance.

It answers two things at once.

**Splicing.** An attacker with write access to the keystore — plausible, since backups exist — can
otherwise paste an old slot region back, point the superblock at it, and keep the current registry:
a deleted slot springs back to life. Binding each `wrapped_vmk` to a generation makes such a record
detectably stale the moment the VMK has been rotated. It does **not** help while the VMK is
unrotated, since the generation is then unchanged; the real defence there is to rotate, which is
why rotation now defaults to on (§8).

**Diagnosis — since Revision 2, a verdict.** No slot can be behind any more (§8): a recovered
generation that is not the superblock's means the slot region and the superblock do not belong
together — a spliced or rolled-back region, or a damaged file. It is reported as tampering
(R25), never as *this credential is behind* and never with an invitation to unlock another way,
which would talk a user past a rollback.

### 6.3 `slot_pubkey` doubles as a verifier

After deriving a slot's private scalar, compute `d·G` and compare with `slot_pubkey` **before**
attempting to unwrap. This separates two failures that would otherwise both read as "decryption
failed": a mismatch means *this authenticator no longer produces this slot's key*, which is
actionable while other slots still work; a match with a failed unwrap means corruption.

For hybrid software slots, verify the X25519 half this way and let the ML-KEM half be checked by
the AEAD — a wrong `dk` yields a wrong shared key, a wrong `pre`, a wrong `IK` and an
authentication failure, with no separate verifier needed.

Be aware *why* the AEAD is the only place that failure can surface: **ML-KEM uses implicit
rejection.** Decapsulating with the wrong `dk` does not return an error; it returns a different,
perfectly valid-looking 32-byte key. Nothing in the ML-KEM step itself will ever signal a problem.
Code that expects `Decapsulate` to fail on a bad key is waiting for something that cannot happen.

### 6.4 Slot invariant

Before committing any slot mutation — an add, a remove, a replace, or a change to the slot
region header's `entangle` byte — evaluate: **there exist two active slots whose required-secret
sets are disjoint** (`DESIGN.md` §5). A mutation that would break it is refused. A predicate over
the whole set, not a per-record check.

Its inputs are the slot records **and** the header. While `entangle` is 1, the required-secret
set of every active slot of `slot_type` 1 is that slot's credential *and* the vault password, one
and the same secret for all of them; slots of `slot_type` 2 and 3 are never entangled, which is
what keeps a recovery slot disjoint from every token. Setting `entangle` from 0 to 1 is therefore
evaluated over the sets as the new value would make them, before the header is written and
before any slot is re-wrapped: a vault whose active slots are all hardware slots is refused, and
in practice must add a recovery slot first. Clearing it to 0 only shrinks every set and is never
refused.

## 7. Registry

One AES-256-GCM ciphertext under the Metadata key.

```
AAD = vault_id ‖ seq ‖ registry_off ‖ registry_len ‖ registry_nonce ‖ format_version ‖ modified_at
```

`seq` is the superblock's own sequence number (§5), a `u64` little-endian like the offsets beside
it: the registry opens only under the number of the commit that sealed it, so a registry kept from
an earlier commit and pointed at by a superblock whose plaintext `seq` was raised — the checksum
recomputed, which anyone with write access can do — fails to authenticate instead of passing as
the current state. §11's one tolerance holds here too and for the same reason: a reader accepts
the registry under the copy's own `seq` or under `seq` + 1, since §4's initialisation leaves copy
B holding copy A's superblock at one less, and a fresh file whose copy A is damaged must still
open. It runs one way — a copy may name a state one commit newer than its number, never an older
one — so an old registry can never be promoted. §11's step-by-step open is the recipe here too,
the registry standing where the index does, and so is what follows from it: **the state's number
is the one the registry authenticated under, and a writer continues from it, never from the
copy's.** A commit sealed at the copy's number would leave two different states under one number,
and the keystore file it replaced could be put back as the current one.

Plaintext:

```
u32    registry_version        3 — the only version read or written (Revision 2, §18.2)
u8[16] device_id               this replica's stable identity (SYNC.md)
i64    modified_at
u8[48] wrapped_identity_key    device identity X25519 private key, under KWK_identity
u8[12] identity_nonce
u8[32] slot_region_hash        SHA-256 of the live slot region as written (R25)
u16    idle_minutes            session idle lock, 0 = the reader's default (R37)
u16    absolute_minutes        session absolute lock, 0 = the reader's default (R37)
u32    archive_count
       … archive records
u32    peer_count
       … peer pin records
u32    secret_count
       … secret records (§7.6, R38)
```

### 7.1 Archive record

One per archive, carrying **all of its versions**.

| Field | Type | Notes |
| --- | --- | --- |
| `archive_id` | `u8[16]` | Stable identity. **Never match on filename** |
| `name` | `string` | The trusted name — see §7.4 |
| `last_path` | `string` | Where it was last seen. A hint, never an identity |
| `policy` | `u32` | bit0 `always_require_full_auth` (ignores the session cache) · bit1 `hidden` (not listed; the record and its keys stay) · bit2 `no_compression` (every file stored raw, trap 8) · bits 3–5 `level`: the zstd preset every compressed file of this archive is written with — 0 unset (the writer's default, Normal), 1 Fastest, 2 Normal, 3 Better, 4 Best; 5–7 invalid (§1). Chosen per archive at creation and carried here so that every writer of this archive compresses the same way; the match window is not recorded and follows the preset (`DESIGN.md` trap 16). Bits 6–31 reserved, zero |
| `created_at` | `i64` | |
| `current_kid` | `u8[16]` | Which version record is in use now |
| `last_ciphertext_hash` | `u8[32]` | SHA-256 of the whole archive file as of `hash_at_seq` — refreshed by compaction and by an explicit verify, never by an ordinary save (R36) |
| `last_stored_size` | `u64` | |
| `last_written_at` | `i64` | |
| `revision` | `u64` | Merge (SYNC.md §5) |
| `last_writer` | `u8[16]` | Merge |
| `last_seq` | `u64` | The archive superblock's `seq` at the last commit this record saw: the keyless identity of a copy (R36) |
| `hash_at_seq` | `u64` | The `last_seq` at which `last_ciphertext_hash` was computed; equal to `last_seq` means the hash is current; never greater |
| `description` | `string` | Optional, empty when none; at most 1 024 bytes of UTF-8, longer is invalid (§1) |
| `forgotten_at` | `i64` | Zero unless the record was forgotten: the `modified_at` of the write that forgot it (§18.2) |
| `version_count` | `u32` | |
| … | | version records |

**`last_ciphertext_hash` is over the ciphertext on purpose**, and it is computable with **no keys
at all**. Plugging in a USB stick is enough to answer "is this copy intact?" without unlocking
anything, and `last_seq` answers "is this copy the current one?" from the copy's own plaintext
superblock, also without a key and without reading the whole file. That is a different question from the per-file **plaintext**
hashes inside the archive (§11), which verify that a decryption produced the right bytes. Both
exist; do not conflate them.

**The plaintext `seq` is read without a key, but it is not unauthenticated.** It is in the index's
AAD (§11) and in the registry's (§7), so a copy's `seq` is authenticated by the very index or
registry it names: raising the number over an older extent — the obvious forgery against a
checksummed superblock — produces a file that fails to open rather than one that passes as
current. `last_seq` therefore identifies a copy: a file whose superblock says *n* holds the state
this record saw at commit *n*, or it does not open at all — with the one exception §11 states, a
copy retired onto the state one commit newer than its own number, which reads as *older* than it
is and so is shown as an older copy rather than taken for the current one.

It lives on the archive record rather than on a version record because the ciphertext changes on
every edit while the archive key does not — see §7.2.

### 7.2 Version record

A version is **a key, not a snapshot**.

| Field | Type | Notes |
| --- | --- | --- |
| `kid` | `u8[16]` | **Random**, never sequential — see below |
| `wrapped_archive_key` | `u8[48]` | Under `KWK` |
| `wrap_nonce` | `u8[12]` | |
| `created_at` | `i64` | |
| `retired_at` | `i64` | Zero while current |
| `state` | `u8` | `1` current · `2` retired |

**KIDs must be random, not sequential.** The reason is coordination, not privacy: archives get
created independently on several devices, and a counter would collide without a shared allocator.
128 random bits are unique without anyone having to agree on anything. A secondary benefit is that
a counter appearing in plaintext in every envelope would leak how many keys exist — but do not
justify it by "hiding creation order", which it does not achieve: the filesystem's mtime already
exposes that.

**Editing a file does not create a version.** Editing mints a fresh **per-file DEK** (§12) and
leaves the archive key and KID untouched. A new version appears only when the **archive key is
deliberately rotated**, which is rare. Version count therefore tracks rotations, not edits.

**Retired keys are retained deliberately.** After a rotation, any copy of the archive made earlier
— on a USB stick, in cloud storage — is still encrypted under the previous archive key. Drop that
key and the backup becomes permanently unopenable while the file sits there intact.

Retention still widens the compromise surface over time, so the UI should show the count and offer
pruning — "3 retired keys, needed to open older copies of this archive" — and let the user make
that trade knowingly. Because rotations are rare, the list stays short in normal use.

### 7.3 Rotating an archive key

Rotation mints a new archive key and a new KID, re-derives the archive index key and archive wrap
key, **re-wraps every per-file DEK under the new archive wrap key, and rewrites the archive's
index. No file data is re-encrypted.** The cost is proportional to the file count, not the archive
size — the same trick as VMK rotation, one level down.

The motivating case is the low-trust-PC mode: **that PC received the archive key.** Rotating it
afterwards is how access is withdrawn. R33 fixes the order: the registry records the new version
before the archive is re-keyed, never after. As everywhere else in this design, it withdraws future
access — the copy that machine may have kept remains readable under the old key, and no
construction can change that.

### 7.4 The name in the registry is the trusted one

Two names exist for every archive: the one in this record, and the filename on disk.

```
filename on disk       anyone can change it, no key required
name in the registry   encrypted; unchangeable without unlocking the keystore
```

**Every authorisation prompt shows the registry name.** Otherwise malware renames
`tax-records.efd` to `photos.efd` and the user approves "open photos" without a second
thought. Using the registry name closes that path, at the cost that a prompt can show a stale name
after an out-of-band rename. That cost is worth paying: a trusted source overriding an untrusted
one is exactly what is wanted.

Update policy:

- **Renamed through the manager**, keystore local and metadata unlocked → update the registry
  directly, no ceremony. The change came through the trusted path.
- **Mismatch detected on disk** → surface it ("this archive was renamed to *photos*") rather than
  silently absorbing it, and only after a successful authorised open. A rename is either the
  user's own doing, in which case they glance and move on, or it is not, in which case they should
  see it.

### 7.5 Peer pin record

```
pubkey  peer_identity_pubkey    X25519; the ONLY thing matched on
string  device_name             display only, attacker-chosen, never matched
i64     paired_at
i64     last_seen_at
u32     capabilities            bit0 open_archive · bit1 append_dek · bit2 full_sync
u8      device_class            1 ephemeral-session · 2 enrolled-personal
```

### 7.6 Secrets section

Registry version 3 replaced the escrow section with the **secrets section**: `u32 secret_count`,
then records of

| Field | Type | Notes |
| --- | --- | --- |
| `kind` | `u8` | 1 `recovery_escrow` (R38, one per active recovery slot) · 2 `entangled_key` (`K_P`, §3.1, one at most) · 3 `vmk_history` (a retired VMK, one per past generation, §8) |
| `id` | `u8[16]` | For `recovery_escrow`, the recovery slot's `recipient_id`. For `entangled_key`, sixteen zero bytes. For `vmk_history`, the retired generation as a little-endian `u64` (§1) in bytes 0–7, bytes 8–15 zero. A reader rejects an `entangled_key` record whose `id` is not all zero and a `vmk_history` record whose tail is not |
| `nonce` | `u8[12]` | A fresh 96-bit random value at every write of the record (R22) |
| `ciphertext` | `u8[48]` | AES-256-GCM under `KWK_secrets` (R3) over a 32-byte plaintext. AAD = `Enfold/v1/aad/secret` (20 ASCII bytes, no length prefix) ‖ `vault_id` (16) ‖ `kind` (1) ‖ `id` (16) = 53 bytes |

The 32-byte plaintext is `K_P` for `entangled_key`, the retired VMK for `vmk_history`, and for
`recovery_escrow` the 16-byte `R` followed by sixteen zero bytes: a reader takes the first
sixteen and rejects the record if the tail is not zero. Records are written sorted ascending by
`kind`, then by `id` compared as unsigned bytes, and a decoder rejects a section that is not so
ordered, so decode and re-encode stay byte-exact (R21). No two records share a (`kind`, `id`)
pair; a `kind` outside 1–3 fails closed (§1); there is exactly one `entangled_key` record when
the slot region header's `entangle` is 1 and none when it is 0, and a registry that disagrees
with its header is refused. Which records a write keeps is R38's; what a rotation does to them
is §8 step 3; what an export carries is R28.

## 8. VMK rotation

**Offered on every slot removal and credential change, with rotation pre-selected.** `DESIGN.md`
§5 covers why the default sits there rather than on "skip". Turning the vault's password on is a
credential change in this sense; turning it off is not: the file then opens without the
password, so a rotation would revoke nothing (`DESIGN.md` §5). The mechanics:

1. Generate `VMK'`, increment `vmk_generation`, derive the five subordinate keys.
2. Unwrap every archive key with `KWK`, re-wrap with `KWK'`. **No archive file is touched** — the
   archive keys themselves are unchanged, only their wrappers.
3. Decrypt the whole secrets section (§7.6) under the retiring VMK's `KWK_secrets`, keeping the
   plaintext `K_P` for step 4. Re-wrap the identity private key under `KWK_identity'`, and
   re-encrypt under `KWK_secrets'` — each with a fresh 96-bit random nonce (R22) and its AAD
   unchanged — every record this commit keeps: every `recovery_escrow` whose recovery slot is
   active in the region this commit writes (R38 prunes the rest, so a removal-then-rotation
   drops the removed slot's record and never carries it forward), the `entangled_key`, and every
   `vmk_history` record. Then append one `vmk_history` record holding the retiring VMK, its `id`
   **the generation that VMK held** — the value `vmk_generation` had before step 1's increment. A
   record that fails to unwrap, or any kept record left un-re-encrypted, fails the rotation (§1,
   fail closed): the superblock is not flipped and the vault stays at its old generation.
4. Re-wrap `VMK' ‖ vmk_generation` into every surviving slot with a fresh `epk` — deriving each
   hardware slot's `pre` from a fresh ECDH against its stored `slot_pubkey` and, while the slot
   region header's `entangle` is 1, from the `K_P` step 3 held (§3.1) — and, for hybrid software
   slots, a fresh ML-KEM encapsulation, so `mlkem_ct` is replaced too.
5. Write the slot region into the copy that is not live and the registry into an extent clear of
   the live one, **fsync**, then write the superblock into the copy that is not live and fsync
   again. §4 fixes where each lands, and why the barrier sits between the bodies and the flip:
   the committed registry and the committed slot region are untouched until the flip makes their
   successors live, so an interrupted rotation leaves the previous state whole.

The whole rotation lands in **one superblock flip**, so it is atomic: a crash leaves the old VMK
and old registry fully intact. There is never a moment when some archive keys are under the new
`KWK` and others under the old, which is why no per-record generation tag is needed on archive
records.

After the flip the writer retires the state before (R41) with a second commit at the new
generation: until it lands, the losing superblock copy and the other slot region copy still hold
the state step 5 replaced, which the retiring VMK opens and whose slot region still holds every
slot of before, a removed one included, and its zero-fill clears every earlier registry no
superblock names. It is a commit of its own and changes nothing above: a crash between the two
leaves the new state live and the retirement owed.

Cost is roughly 60 bytes per **archive**, not per file, because only archive keys are re-wrapped.
A vault with a thousand archives rotates in well under a second.

### No rotation is deferred (Revision 2)

Step 4 needs each slot's key material, and every v1 slot type is asymmetric: hardware slots use
the stored `slot_pubkey` and — while the header's `entangle` is 1 — the `K_P` step 3 held,
software slots the stored `slot_pubkey` plus `mlkem_ek`. So **no credential need be present and
no password typed**, and a rotation that commits re-wraps every slot at once: there is no stale
slot, no `rewrap_stale`, no partial rotation and no VMK retained inside any slot; what the file
still holds of the state before is retired by the commit after it (R41). The one VMK history is
the secrets section's (§7.6), reachable only through the current VMK. A future symmetric
hardware slot (§16) would be the exception, and would need its own rule.

Revocation is not weakened: the removed slot's record is deleted, and the retired VMK it could
have yielded is kept only under the new `KWK_secrets`, which the removed credential does not
reach; the state before, whose slot region copy and superblock copy still hold the removed
record until then, is retired by the commit that follows the rotation (R41).

**A rotation may carry a removal, a new password or new recovery slots** (ruled 2026-10-27). The
slots of step 4 are the records this commit writes: a removal that rotates deletes its record
from that set before step 3 prunes against it, so the removed slot's `recovery_escrow` record is
dropped rather than re-encrypted, and the slot is never wrapped the new VMK. A replacement of
the recovery slots deletes every recovery record, whatever its `slot_state`, and adds the new
ones, whose public keys were derived from their recovery keys before the commit; step 3 drops
the old records' escrow and seals the new ones' under `KWK_secrets'` alone, and step 4 wraps the
new VMK into them as into every surviving slot, so no new recovery key is ever escrowed under a
VMK an old one opens. A password change that rotates, turning the password on with a
rotation, and the switch of a password vault to a YubiKey with a rotation (§6; ruled 2026-11-07:
its new hardware slot is in the set step 4 wraps, from the new `K_P`) write their new slot region
header, `entangle_salt` included, in step 5. In step 3 the
`entangled_key` record, where there is one, still opens under the retiring `KWK_secrets` — a
record that does not open fails the rotation — and its plaintext is discarded; the record
written holds the new password's `K_P` sealed under `KWK_secrets'`, created when the switch was
off, and step 4 wraps every hardware slot from it. The old `K_P` is in no record of the new
state. Each is still one superblock flip: a crash leaves the old state whole or the new one,
never a removal, a password change or a replacement without its rotation; R41's retiring commit
then retires the state before, after which no copy in the file still holds a state the removed
credential, the old password or an old recovery key opens.

---

# Part II — Archive file

## 9. Archive layout

```
0x0000  Envelope              4 KiB, plaintext
0x1000  Superblock A          4 KiB
0x2000  Superblock B          4 KiB
0x3000  File index            encrypted under the archive index key
                              index_len + 16 bytes on disk: the ciphertext, then its tag
   …    Free-space map
   …    Data region           per-file chunk streams
```

Unlike the keystore, an archive **does** need a free-space map. Editing one file inside a 50 GB
archive must rewrite that file's extent, not the archive — that is the whole reason for per-file
DEKs (`DESIGN.md` §8).

## 10. Envelope

Plaintext, 4096 bytes, readable by anyone holding the file. It says only what is needed to find
the right key.

| Field | Type | Notes |
| --- | --- | --- |
| `magic` | `u8[8]` | ASCII `ENFOLDA\x01` |
| `format_version` | `u16` | `1` |
| `reserved0` | `u16` | |
| `archive_id` | `u8[16]` | Which archive this is |
| `kid` | `u8[16]` | Which archive key opens it |
| `reserved1` | `u8[…]` | Zero-filled to 4064 |
| `checksum` | `u8[32]` | SHA-256 over `[0, 4064)` |

**Nothing here is confidential and nothing here is trusted.** The manager uses `kid` to look up a
key and everything after that is authenticated by AEAD. An attacker editing the envelope achieves
a failed lookup, not a misdirected decryption.

**`format_version` is the one field a reader acts on before any key.** An envelope that decodes
with a checksum that holds and a `format_version` this reader does not support is refused outright
— no key is tried, the recovery R33 allows a *torn* envelope is not entered, and nothing is
repaired. A reader that cannot read a file must say so; opening it anyway, through a path meant
for damage, is how a newer file gets rewritten by an older program (R33, §1).

**No `vault_id`, deliberately.** An earlier draft carried one so the manager could "fail fast and
clearly", and it was wrong twice over. It **breaks sync**: every device has its own keystore with
its own `vault_id` (`SYNC.md` §1), so a phone that receives an archive key legitimately would find
a PC's `vault_id` in the envelope and reject a file it can perfectly well open. And if the field
were therefore not checked, all it would do is **link every archive a person owns, wherever it is
stored, to one identity, and each of them to a specific keystore file** — a far wider leak than the
per-archive linkability accepted in §2. A failed `kid` lookup is already a fast, clear failure;
looking up `archive_id` in the registry distinguishes "not from this keystore" from "corrupt".

**No `created_at` either.** It contributes nothing to finding the key, sits in plaintext where it
is not authenticated, and duplicates what the filesystem's mtime already exposes. The authenticated
copy lives in the encrypted index.

## 11. Archive superblock and file index

The superblock mirrors §5 in structure — `seq`, offsets and lengths for the index and free map,
a checksum — and alternates the same way, so an edit is atomic. §4's `seq` rules hold here
unchanged: a new archive is written with copy A at `seq` 1 and copy B the same superblock at
`seq` 0, the valid copy with the higher `seq` wins, two valid copies with equal `seq` are a
corrupt file rather than a tie, and `seq` never wraps. A compacted file is not a new archive and
does not start again: its copy A carries the source's committed `seq` plus one and its copy B one
lower, the same rule at *n* and *n* − 1 (R33, R36). Fixed 4096 bytes:

| Field | Type | Notes |
| --- | --- | --- |
| `magic` | `u8[8]` | ASCII `ENFOLDS\x01` — distinct from the envelope's, so neither can be mistaken for the other |
| `format_version` | `u16` | `1` |
| `reserved0` | `u16` | |
| `seq` | `u64` | Higher valid copy wins |
| `index_off` | `u64` | ≥ `0x3000` |
| `index_len` | `u64` | Ciphertext length, excluding tag. The tag follows the ciphertext, so the extent occupies `index_len + 16` bytes on disk — which is what an allocation, a free-map entry and the overlap checks all count, while R19's ceiling bounds `index_len` itself |
| `index_nonce` | `u8[12]` | 96 bits drawn fresh from the OS CSPRNG at every **sealing** of the index, a key rotation's reseal and a tail-reclaiming rewrite included — a verbatim copy of sealed bytes is not one; never derived from `seq` and never reused (R22) |
| `index_tag` | `u8[16]` | The index's AEAD tag — **stored twice**: here, and appended to the ciphertext extent. A reader requires the appended copy to equal this one and reports a difference as corruption, before any key is tried (R22) |
| `freemap_off` | `u64` | ≥ `0x3000` |
| `freemap_len` | `u64` | |
| `freemap_hash` | `u8[32]` | SHA-256 of the encoded free-space map (§13) |
| `reserved1` | `u8[…]` | Zero-filled to 4064 |
| `checksum` | `u8[32]` | SHA-256 over `[0, 4064)` |

**The index and the free-space map are relocatable extents**, not fixed regions: the index is
rewritten wholesale on every change and grows, so a new copy is written into free space (or
appended) and the old extent is released. `0x3000` in §9 is where the first index lands, not
where every index lives. `archive_id` and `kid` are taken from the envelope; the index AAD binds
them, so a swapped envelope fails authentication rather than misdirecting a decryption.

The file index is one AES-256-GCM ciphertext under the **archive index key**.

```
AAD = archive_id ‖ kid ‖ seq ‖ index_off ‖ index_len ‖ index_nonce ‖ format_version
```

`seq` is the sequence number of the superblock that names this index, a `u64` little-endian like
the offsets beside it. It is in the AAD because the superblock is checksummed and not
authenticated: without it, anyone with write access could keep an older index, raise the winning
copy's plaintext `seq` and recompute the unkeyed checksum, and a promoted older state would open
as the current one. With it, that file fails to open at all — the index authenticates under the
number it was sealed with, and under no other save the single case below (R36).

**One tolerance, and it runs one way only.** Two valid copies never carry equal `seq` (§4), so a
writer that must put *both* copies on one state gives the losing copy that state's superblock at
one less: R31's retirement before a truncation, a new file's copy B at `seq` 0 beside copy A's 1,
a compacted file's copy B at *n* − 1. A reader therefore accepts an index that authenticates
under the copy's own `seq` **or under `seq` + 1**, and under nothing else. What that allows is a
copy naming a state one commit *newer* than its own number; what it still forbids is the
promotion the rule exists to stop, since no index can be presented under a **higher** number than
it was sealed with. A copy's `seq` can therefore understate its state by one commit and never
overstate it — the direction that fails closed, since a copy reading as behind the registry is
shown as an older copy (R36) rather than accepted as the current one.

**The state's number is the one the index authenticated under, and a writer continues from it,
never from the copy's.** A reader that opened through the tolerance holds a state whose number is
`seq` + 1; that is the number it reports, and the next commit is that number plus one. Sealing
the next commit at the copy's number instead would put **two different states under one number**:
the state the index already holds, and the new one. The file just replaced would then still be a
valid, openable copy carrying the very number the registry recorded for the new one (R36), and
putting those bytes back would be a rollback no reader could name — the failure the `seq` in this
AAD exists to make impossible. The same rule governs the registry (§7).

**The open, step by step**, so that two implementations cannot diverge:

1. Decode both superblock copies and select structurally: the valid copy with the higher `seq`
   wins; two valid copies with **equal** `seq` are a corrupt file and the read stops there (§4).
2. Only the winner is opened. The losing copy is read for the extents it names — which a writer
   must not reuse for one commit (R31) — and for nothing else.
3. Require the tag appended to the ciphertext extent to equal the one in the superblock before
   any key is tried (R22).
4. For each candidate key in turn (the envelope's `kid` first, then the archive's other known
   kids, R33): **one** GCM open with the AAD built from the stored `seq`; only if that fails to
   authenticate, **one** more with the AAD's `seq` incremented by one and nothing else changed —
   never at 2^64 − 1, where there is no next number (§4). At most two attempts per candidate key,
   and no third.
5. Decode the plaintext only after it has authenticated: a structure that did not authenticate is
   never parsed.
6. If the winner authenticates under neither number, the read fails. It does **not** fall back to
   the losing copy: that copy is R31's fallback for a superblock that did not *decode*, not for an
   index that did not authenticate, and trying it would hand an attacker a second state to
   present by damaging the first.
7. Adopt the number that authenticated as the state's own (above), and write from it.

Plaintext:

```
u32    index_version          2 — the only version read (directories, ruled 2026-09-08); a 1 is refused
bytes  dict (u32 len)         zstd trained dictionary; empty when unused. The prefix counts the
                              dictionary's bytes only, so the field is 4 + len (R15, R27)
u32    dir_count
       … directory records, each prefixed with u32 record_len (R15)
u32    file_count
       … file records, each prefixed with u32 record_len (R15)
```

Both record tables are framed the same way and the framing is the reader's authority on where a
record ends: `record_len` is the length of the body that follows those four bytes, so a record
occupies `4 + record_len` bytes of the plaintext, and `dir_count` and `file_count` say how many
of each follow — no terminator, no padding between records, and nothing after the last file
record. A record body must be consumed **exactly**: bytes left over inside one, a `record_len`
reaching past the end of the plaintext, or trailing bytes after the last record are all invalid
(§1, R15).

**The index is a tree, not a list of keys** (ruled 2026-09-08, DECISIONS). A directory is a
record of its own and a file hangs off a directory by id: nothing is derived from a path, an
empty folder exists, a folder's modified time survives, and moving or renaming a folder changes
one record. Directory records come first so that a reader validates every parent in one pass
(R39). The first design kept a full path in each file record and derived folders from the
prefixes — object-store keys — and that is `DESIGN.md` trap 31 now.

Directory record:

| Field | Type | Notes |
| --- | --- | --- |
| `dir_id` | `u8[16]` | Stable identity; the value every child's `parent_id` names. Never all-zero, and unique across both record tables (R39) |
| `state` | `u8` | `1` live · `2` tombstone — a deleted folder leaves its record, as a deleted file does |
| `parent_id` | `u8[16]` | The containing directory; all-zero is the root, which has no record (R39) |
| `name` | `string` | One path element (R20) |
| `modified_at` | `i64` | The folder's own time, not a change clock: the source folder's time when it was added, the time of creation when it was made in the app, and nothing writes it again — a rename, a move, a child added or removed beneath it, and the tombstoning of the record all leave it alone (R32). Extraction sets it on a folder the extraction created, after that folder's contents; a folder that was already there keeps its own (`APP.md` §3) |
| `revision` | `u64` | Merge |
| `last_writer` | `u8[16]` | Merge |

`storage = 3` requires a non-empty dictionary, and the dictionary itself is bounded and checked
by R27. A live file with `storage` 2 or 3 has `orig_size` ≥ 1: an empty file is stored raw
(R27). `chunk_size` must be 65536 in v1. For `storage = 1` (raw), `stored_size` must equal
`orig_size` plus one 16-byte tag per chunk, with a zero-length file occupying exactly one empty
final chunk (16 bytes); compressed files are checked by the archive layer, which knows the
compressed length, and their frames are held to the record by R27. Every live file has a `name` that satisfies
R20; a tombstone may have any.

| Field | Type | Notes |
| --- | --- | --- |
| `file_id` | `u8[16]` | Stable across edits; the identity used in merge. Never all-zero, and unique across both record tables (R39) |
| `state` | `u8` | `1` live · `2` tombstone — the record survives deletion so a sync cannot resurrect it |
| `parent_id` | `u8[16]` | The containing directory; all-zero is the root (R39) |
| `name` | `string` | One path element (R20), never a path |
| `orig_size` | `u64` | Plaintext length; `stored_size` is what tells the reader which chunk is final (R26) |
| `stored_size` | `u64` | |
| `storage` | `u8` | `1` raw · `2` zstd · `3` zstd + dictionary |
| `content_hash` | `u8[32]` | SHA-256 of the **plaintext** |
| `data_off` | `u64` | |
| `chunk_size` | `u32` | 65536 for v1 |
| `alg_id` | `u16` | `1` AES-256-GCM · `2` ChaCha20-Poly1305 *(reserved)* |
| `dek_nonce` | `u8[12]` | |
| `wrapped_dek` | `u8[48]` | Under the **archive wrap key** |
| `dek_epoch` | `u32` | Incremented each time this file's DEK is replaced |
| `dek_created_at` | `i64` | |
| `pack_id` | `u8[16]` | Reserved for small-file packing; all-zero when unused |
| `revision` | `u64` | Merge |
| `last_writer` | `u8[16]` | Merge |
| `modified_at` | `i64` | Display and last-resort tie-break, and a change clock for the content: an add, a replace and a deletion advance it (R32); a rename or a move changes `name` or `parent_id` and the merge fields only, so what the page shows as *Modified* stays the content's time. It is neither the source file's time nor set on an extracted file — a directory's is the folder's own (above) |

`content_hash` is over the **plaintext** because that is the question the AEAD does not already
answer: whether the content changed as distinct from whether the key changed (`dek_epoch`), and
whether what came out equals what went in — which catches bugs in this project's own compression
and chunking rather than attacks. Corruption of the ciphertext is already caught by the GCM tags.

## 12. Data region

Each file's content is an independent STREAM-chunked AEAD blob:

- Nonce = 11-byte **little-endian** counter ‖ 1-byte final flag (`0x00` / `0x01`), following the
  STREAM construction of age and Tink but with this project's byte order (§1). The counter
  prevents reordering; the final flag prevents truncation. **Reaching the end of an extent
  without decrypting a chunk marked final is an error.**
- 65536 bytes of plaintext per chunk plus a 16-byte tag; only the last chunk may be shorter, and
  it is empty only when it is the only chunk. R26 pins the framing and how a reader finds the
  final chunk.
- AAD per chunk: `archive_id ‖ file_id ‖ alg_id ‖ chunk_size`.

**Any modification to an existing file mints a fresh DEK** and rewrites its extent. Never reuse a
`(DEK, counter)` pair — reuse is catastrophic for GCM. Always minting a new key makes the mistake
structurally impossible rather than merely avoided by care.

**This is the per-file DEK only.** The archive key and its KID are untouched by an edit; they
change only on a deliberate archive-key rotation (§7.3). The two levels rotate on completely
different schedules and for completely different reasons, and conflating them is the easiest
mistake to make in this design:

| | Changes when | Why |
| --- | --- | --- |
| **per-file DEK** | every edit of that file | nonce reuse would be catastrophic |
| **archive key / KID** | explicit rotation only | withdrawing access someone was granted |

`dek_epoch` on the file record counts the former. `version_count` on the archive record counts the
latter.

## 13. Free-space map

```
u32   extent_count
then per extent:  u64 offset, u64 length
```

First-fit with coalescing on free. Rewritten with the index and covered by the same superblock
flip, so it is always consistent with the extents the index references.

**Plaintext, hashed rather than encrypted**: the superblock carries its SHA-256 (`freemap_hash`),
and a reader rejects a map that does not hash to it. What the map reveals — where the gaps are —
is already visible from the ciphertext layout. A reader also requires the extents to be sorted
by offset, non-empty, non-overlapping and entirely past `0x3000`; whether they lie inside the
file is checked by the archive layer, which knows the file size. Nothing in the map is trusted for
*safety*: before writing into a free extent the archive layer verifies it does not overlap any
extent the index references, so a tampered map can waste space but cannot direct a write over
existing data.

Compaction is done in place (R40) by the app itself, a budget of bytes per commit, after any
commit whose free space would give enough of the tail back to be worth the moves (`APP.md`
§2.3); the whole-file rewrite of R33 is an explicit operation, run on request. These two are the only
operations that move file data without changing a DEK, which is permissible because ciphertext
bytes are copied verbatim rather than re-encrypted. What the rewrite must keep is pinned in R33
and what a move must keep in R40; what a writer must leave alone between commits, in R31.

---

## 14. Algorithm identifiers

Assign once; never reuse a number, never renumber.

| Registry | ID | Meaning |
| --- | --- | --- |
| `alg_id` | 1 | AES-256-GCM |
| `alg_id` | 2 | ChaCha20-Poly1305 *(reserved — better on ARM)* |
| `curve_id` | 1 | NIST P-256 *(retired by Revision 3, §19: refused on read and not written under this revision; the number is never reassigned)* |
| `curve_id` | 2 | X25519 |
| `curve_id` | 3 | NIST P-384 |
| `storage` | 1 | raw · 2 zstd · 3 zstd + trained dictionary |
| `slot_type` | 1 | external-ECDH · 2 standalone-password · 3 recovery |
| `key_source` | 1 | yubikey-piv · 2 prf-derived *(reserved)* · 3 phone-native |

`slot_type = 1` covers all three key sources deliberately: they produce **identical slot records**
— `{epk, slot_pubkey, wrapped_vmk}` — and share the offline re-provisioning path verbatim. That is
what makes the backend choice reversible rather than architectural.

Since Revision 3 every `slot_type` 1 record is on P-384, whatever its `key_source`. A phone
whose secure hardware agrees on P-256 only (`DESIGN.md` §12) would need a revision that admits
`curve_id` 1 again for `key_source` 3, with labels of its own (R42).

## 15. Losing the keystore

**Without the keystore, every archive is permanently unopenable**, however intact the files are.

The recovery key does not help: it unlocks *a* keystore, it does not reconstruct one. These two
are extremely easy to confuse and the confusion only surfaces at the worst possible moment, so the
UI must state it plainly. The escrow of R38 changes none of this: it keeps the recovery key
*inside* the keystore, to show it again; a keystore that is gone takes it along. What R38 and
the secrets section (§7.6) do change is what a copy carries: every export, every retired or
damaged copy holds, under its own VMK, every recovery key of its date and every VMK the vault
had retired by then — and a copy of the keystore itself, rather than an export, the entangled
password's key `K_P` as well. A copy that may have leaked is therefore answered by replacing
every recovery slot that was active when it was made — not only the one it was opened with — in
one commit with a rotation, and by changing the entangled password, which is the only step that
replaces `K_P`, with a rotation of its own (§8).

**Keystore backup is a separate concern from the recovery key**, and its design is **deferred**.
An earlier draft called automatic backup a mandatory feature; that was premature. Automatic backup
raises questions this project cannot answer offline — when to write a copy, where to write it, and
how stale copies are reconciled — and it only really coheres once there is an online service to
own those answers. For v1 the practical guarantee is the slot invariant: **at least two
independent ways in** (§6.4).

What v1 *should* ship is a **manual export**, with overwrite or incremental update of a chosen
target. That is achievable offline and puts the user in control of the three hard questions.

### What goes in an export — the question with a real answer

The obvious options split badly:

| Contents | Restorable? | Exposure |
| --- | --- | --- |
| Registry only | **No.** Archive keys are wrapped under `KWK`, which needs the VMK, which needs a slot | low |
| Registry + all slots | Yes | **The entire keystore** — precisely the artefact §16 says not to let out, and the input to the splice attack in §6.2 |

**A useful backup must carry a slot, and carrying the hardware slots is what makes it dangerous.**
The way out is to carry exactly one:

> **Export = registry + the recovery slot only.** No hardware slots, no standalone password slot.

R28 pins the form: an export is a keystore file whose slot region holds only the recovery slots.

An export always presents itself with the entangled password off (R28: it carries no `K_P`).
Adopting one takes its first way in exactly as at creation (`APP.md` §2.1), and the entanglement
is chosen there: the password typed at that moment writes a fresh `entangle_salt`, a new `K_P`
and the header's `entangle` in the same commit.

This is restorable — the recovery key opens it, yielding the VMK, from which a fresh keystore is
rebuilt and the YubiKeys re-enrolled. It is **post-quantum safe**, because the recovery slot is the
hybrid one (§3.1) and no classical-only slot material travels with it. And it is not useful to
splice, since the slot it carries cannot be opened without the recovery key, and anyone holding
that has no need to splice anything.

**Where the export goes is still a security decision**, because it remains a copy of the registry:

| Target | Verdict |
| --- | --- |
| Second local drive, or removable media | **Recommended** — with BitLocker To Go on the removable one |
| A machine the user controls, over the LAN | Fine |
| Public cloud storage | **Discouraged**, though far less catastrophic than exporting the full keystore would be |

An export must also be **verifiable**: the user needs a way to confirm the file will actually open
*before* they need it to. An untested backup is a belief, not a backup.

## 16. Accepted limitation: the hardware slot is not post-quantum

The software slots are hybrid X25519 + ML-KEM-1024 (§3.1) and need no further protection. **The
hardware slot is not, and cannot be in v1**: the PQ operation would have to run on the token, and
no shipping YubiKey performs ML-KEM. Yubico's next YubiKey does (ML-KEM in PIV, a new secure
element), but it is a public beta since 2026-11-03, for evaluation and not for production use.

Since Revision 3 (§19) the hardware slot's curve is NIST P-384, the curve CNSA 1.0 names for
ECDH, which NSA's advisory of December 2026 gives as a possible interim step. Enfold uses the
curve and does not claim the suite: its HKDF stays SHA-256 (R1). **P-384 is not post-quantum**,
and everything in this section holds for it exactly as it held for P-256. This document claims
no figure for what the larger curve adds: what the advance disclosed privately in December 2026
is, and how it scales with the size of a curve, nobody outside can say. The move rests on the
guidance, and on its being cheap while nothing is released.

That the constraint is temporary matters, because it argues against contorting the design around
it. **ML-KEM is asymmetric**, so encapsulation needs only the stored public key — a PQ hardware
slot would be post-quantum *and* keep the offline re-provisioning this design depends on. The
symmetric alternative (FIDO2 `hmac-secret`) would buy post-quantum security only by destroying
that property permanently, to work around a hardware gap that is expected to close. When a PIV
applet ships ML-KEM, adopting it costs one new `slot_type` and one new `alg_id`; the slot region
is already sized for it.

Until then, the exposure is bounded and specific:

- **Archives are unaffected.** They contain no asymmetric material (§2), so a stolen archive is
  brute-force-only, now and later.
- **The keystore is the whole of the exposure.** Someone who copies it today and later gains a
  cryptographically-relevant quantum computer recovers `H` from the stored `epk` or `slot_pubkey`.

Hence the operational guidance, which belongs in the product and not only in this file:

1. **Do not put the keystore in public cloud storage.** This is the single highest-value piece of
   advice in the document, and §15 aligns the backup defaults with it.
2. **Encrypt the storage layer with BitLocker** — the system volume for the keystore and local
   archives, BitLocker To Go for USB and removable backups. Note precisely what this does and does
   not do: **BitLocker is volume-level**, so a file copied to a cloud folder leaves the protected
   volume in the clear. It defends against a stolen laptop or a lost USB stick, not against upload.
3. Keep the **entangled password**, on by default since 2026-12-06 (`DECISIONS.md`). It is the only
   thing between a harvested keystore and whoever can undo the curve, a far more concrete reason to
   recommend it than "defence in depth". Since Revision 2 be precise about what it buys: an
   extracted or quantum-recovered `H` alone still opens nothing, but the Argon2id grind over the
   password can be run before the curve is broken (§18.1), so it is the password's entropy,
   multiplied by the KDF's cost per guess, that sets the time — the wait for the curve no longer
   adds to it.

BitLocker also quietly repays the metadata leakage accepted in §2: to anyone holding the disk, the
number of archives, their sizes and their filenames disappear along with everything else.

## 17. Open

- Retention policy for retired archive versions: a default count, a size budget, or manual only.
- ~~Whether to reserve space for a post-quantum KEM in the slot record.~~ **Closed: no** — slot
  records are variable-length and carry an algorithm ID, so a new `slot_type` and `curve_id` value
  is all a future KEM would need.
- ~~Whether the archive superblock needs the full 4 KiB or can be smaller for archives holding
  one small file.~~ **Closed: no** (ruled 2026-10-27) — 4 KiB is the atomic-write and alignment
  unit, not the content's size: the A/B flip of §11 rests on a power loss tearing at most one
  copy, which holds while each copy owns one physical sector; two smaller copies in one sector
  would be torn together by a 512e disk's read-modify-write. The saving would be 8 KiB per
  archive, and a second superblock size would be a second layout every reader carries for ever.
- ~~**Compression parameters**: whether to record the zstd window per file.~~ **Closed by R27**
  (`SCOPE.md`, `DECISIONS.md` 2026-09-05). The pure-Go zstd (`klauspost/compress`) exposes four
  speed presets rather than zstd's 22 levels, a match window of 1 KiB–512 MiB (default 4–8 MiB by
  level; the reference implementation's `--long` reaches 2 GiB), and dictionaries built from
  caller-chosen samples rather than COVER-trained ones. The window used to write a frame is not
  recorded, and R27 makes the 512 MiB ceiling part of the format (`internal/compress` pins it as
  `MaxWindow`): a writer that wants more needs a new `storage` value, so no future default can
  orphan an old reader. A reader caps the decoder by the record's `orig_size`, never by the frame
  (`DESIGN.md` trap 16); the preset an archive is written with travels in `policy` (§7.1).
- **Volumes and recovery records** are planned as forms *beside* the archive — a split export
  with per-part headers, and Reed–Solomon parity over ciphertext as a sidecar or per part — so
  that the live format is untouched. Their layouts are not specified yet.

## 18. Revision 2 — ruled 2026-09-07, critiqued the same day, amended in place

Only a test vault exists and it holds no archive, so this revision replaced the rules it names
rather than adding compatibility to them: readers accept the revised layouts only. The sections
it amends were rewritten in place after the critique — §3.1 and R3–R5, R7, R13, R22, R24, R28,
R29–R30 (retired), R38, §5, §6 to §6.4, §7, §7.1, §7.6, §8, §15, §16 — so the body of this
document is the specification and this section keeps what changed and why.

### 18.1 The entangled password is the vault's, not a slot's

One password for every hardware slot, one switch for all of them (DECISIONS 2026-09-07). It is a
password people keep, and people keep one; and its purpose — a second factor should the token or
its curve be broken — is served by one password as well as by many, since any one of them would
open the vault. The chain (§3.1) puts `K_P = Argon2id(P, vault_salt')` on the password alone,
and `pre = HKDF(H ‖ K_P, …)` mixes the token in after the KDF, so that `K_P` can be **kept
under `KWK_secrets`** (§7.6). With it every hardware slot can be re-wrapped from its stored
`slot_pubkey` — a fresh ephemeral ECDH gives `H` — with no token present and no password typed:
changing the password, turning it on or off, enrolling a key and rotating the VMK are all
offline (§8), and the slot region header carries the switch, the salt and the Argon2 parameters
for the whole vault (§6).

**What it trades away, stated rather than hidden.** First, `K_P` no longer depends on `H`:
`entangle_salt` and the Argon2 parameters are in the plaintext header and `vault_id` in the
superblock, so an attacker holding only the file can grind candidates into `K_P` **before** the
token's curve is broken and test the stored table at HKDF-and-AES-GCM speed the moment `H`
becomes computable. The old fold (R7, retired) forbade that: without `H` the grind could not
start. The work is the same — Argon2id per candidate, at the parameters of §6 — only its timing
moves, to before the curve breaks instead of after; `vault_salt'` binds `vault_id`, so a table
serves one vault, and a password change redraws `entangle_salt` and voids it. What is left is
the password's own entropy times the KDF's cost per guess, which now carries the whole of
`DESIGN.md` §4 rather than supplementing it. Second, `K_P` is reachable only through a VMK —
but not only through a wrap that needs `K_P`: the recovery slot and the standalone password
slot reach the VMK without the password (§3.1), which is what makes the switch offline. So
whoever ever holds any generation's VMK reads `K_P`, can grind it back to the password itself,
and keeps it: a rotation re-wraps `K_P`, it never replaces it. A suspected VMK exposure is
therefore answered in three steps, not two — replace every recovery slot, **change the
entangled password**, then rotate (R38, §15, `DESIGN.md` §5) — and the app says so where it
offers them (`APP.md` §13).

**The header, not the records.** The per-slot `has_entangled_password` flag, and the `salt` and
Argon2 parameters of hardware slots, are retired: the fields stay on the wire, zero in every
slot but the standalone password slot (R13, R24), so R18's record size, R14's AAD span and
R21's round trip are unchanged. The header's five fields are authenticated by the derivation —
an edited header yields a `K_P` that opens nothing — and by `slot_region_hash` (R25), never by a
record's AAD (§6 says why). **Gone with it:** `rewrap_stale`, R29 and R30, the deferred and
partial rotation of §8, the *Diagnosis* of §6.2 (a generation mismatch is tampering now), and
R7. `K_P` is computed once per unlock and once per change.

New R3 rows: `pre`, hardware entangled — `Enfold/v1/entangle` ‖ vault_id ‖ recipient_id, IKM
`H ‖ K_P`, salt ∅, out 32 (this row and its label were retired by Revision 3, §19);
`KWK_secrets` — `Enfold/v1/wrap/secrets` ‖ vault_id, IKM VMK, salt ∅, out 32; `K_P` has no info
string (Argon2id takes none) and its salt rule is in §3.1.
`testdata/kdf-vectors.json` is regenerated and the clean-room check of SCOPE "Before the format
is frozen" is done again over the new chain.

### 18.2 Registry version 3

Read and written as version 3 only (§7); the version-1 and version-2 readers and the fuzz
target's version-1 carve-out are removed.

Archive record (§7.1), two fields after `hash_at_seq`: `description` and `forgotten_at`. A
forgotten record keeps its keys and is listed only on request. `forgotten_at` is Unix seconds
in the same epoch as the superblock's `modified_at`, and the write that sets it stores that
write's own `modified_at`, never the raw system clock; a restore sets it to zero. A writer may
drop a forgotten record only in a write whose own `modified_at` exceeds `forgotten_at` by more
than 2 592 000 seconds (thirty days), and never while `forgotten_at` is greater than that
`modified_at` — a stamp from a faster clock is treated as freshly forgotten, not as overdue.
R35's rule is a floor and not a ceiling, so a clock set forward is not stopped by the format;
which write performs the drop, and the confirmation before it, are the app's (`APP.md` §13). A
purged record leaves no tombstone, so a merge from a backup older than the purge offers the
record again as a new one. `last_path` is unchanged and is written in the writer's own path
syntax; a reader on another platform treats it as text — a drive letter on macOS is obviously
not a path here — and offers *Locate*.

The escrow section became the **secrets section** (§7.6): `recovery_escrow`, `entangled_key`
and `vmk_history` records under one `KWK_secrets`, with `KWK_recovery` and
`RecoveryEscrowAAD` gone. Which records a write keeps is per kind (R38): the escrow records
follow their slots, the other two belong to the vault and no slot-region write drops them.

**VMK history.** A rotation re-encrypts every secrets record the commit keeps under the new
`KWK_secrets` and appends the VMK it retires, keyed by the generation that VMK held (§8 step
3); a rotation that drops or fails to re-encrypt a kept record is aborted, never committed (§1,
fail closed). No `vmk_history` record ever carries the vault's current generation, and two
records for one generation are invalid. A backup of this vault from any earlier generation — a
backup is *registry + recovery slots*, and its registry is under that generation's VMK — is
therefore readable by the current vault with no recovery key: the vault knows every VMK it ever
had. Which VMK to try is not read from the file's `vmk_generation` — plaintext, checksummed,
unauthenticated (§5) — but found by trial: the current VMK, then each history record, at most
one attempt each, the file's generation ordering the attempts and deciding nothing; the AEAD
deciding is what proves the file is this vault's. A backup from a *later* generation than this
vault's — possible only when an older copy of the vault was re-adopted (`APP.md` §2.1) — is not
readable this way and needs its own recovery key. A backup of another vault always does. Nothing
is exposed that the current VMK did not already open: a rotation never changes an archive key,
only its wrapper, so an old backup with its old VMK yields the same archive keys the current
vault holds — save those of records forgotten or deleted since, which is what a merge from an
old backup is for, and which the app shows as new records rather than restoring silently. An
export carries the history (R28), so a vault rebuilt from one keeps it.

### 18.3 Rotation is one flip, and nothing is kept beside it

§8 stands: slot region, registry, then the superblock flip, atomic. It is not a new file renamed
over the old, and no pre-rotation copy is kept, in the file or beside it: a rotation usually
follows a removal, and the copy would still open with the slot just removed, so the state the
losing superblock copy and the other slot region copy hold is retired at once (§8, R41). The
safety net is the backup the app offers to take right after the rotation (`APP.md` §13): at the
new generation, holding the recovery slots only. Until 2026-10-27 the app asked for it before
rotating; it was moved after, since a backup made before a rotation is at the retiring VMK — it
still opens with the recovery slots it holds and is read through `vmk_history` (§18.2), but
adopting it continues at that VMK, which a removed credential may have reached through an
earlier copy — so the app says when the last backup predates a re-key and asks for a new one.

### 18.4 The recovery key has an ID

The recovery slot's `recipient_id`, its first eight hex digits grouped as `3F7A-9C21`, is the
key's ID: printed on the sheet, written into the text file, shown at the reveal, and listed by
the unlock prompt, the ID alone for each recovery slot (ruled 2026-11-29; a label and a date
stood beside it until then). The digits' checksum catches a
mistyped group; the ID catches the wrong sheet. Nothing new is stored, and nothing is revealed:
`recipient_id` is plaintext in the slot region already. A replacement of the recovery slots (§8,
ruled 2026-10-27) draws each new slot's `recipient_id` again while its first four bytes, the ID,
are an active slot's or another new slot's, and refuses after sixteen draws, so that no sheet it
hands over shares an ID with a slot the vault keeps.

## 19. Revision 3 — the hardware slot moves to P-384 (ruled 2026-12-07, amended in place)

No version has shipped and every vault that exists is a test vault, so this revision, like
Revision 2 (§18), replaced the rules it names instead of adding compatibility to them:
`format_version` stays `1` and readers accept the revised layout only. The sections it amends
were rewritten in place — §1, §3.1, §3.2, R3, R5, R15, R18, R25, §4, §6, §14, §16, and a note
in §18.1 — and R42 is new; this section keeps what changed and why.

**What changed.** A hardware slot's key agreement is ECDH on NIST P-384 (`curve_id` 3): `epk`
and `slot_pubkey` are 97 bytes each and `H` is 48 (R5). `pre` is derived from `H` by HKDF in
both cases, under two new labels that name the curve (§3.1, R3); `H` is never `pre` itself.
`curve_id` 1 and the label `Enfold/v1/entangle` are retired: refused and never written under
this revision, and never given another meaning. The curve is fixed by the slot type (R42).

**What did not.** The slot record's field order and types, the AAD rule (R14), the `IK` step,
`wrapped_vmk`, the slot region header, the superblock, the registry, every software slot and
every archive are byte for byte what they were.

**A Revision 2 file.** No field marks a revision: Revision 3 is a property of hardware records
alone. A file whose slot region holds a hardware record carries `curve_id` 1 and is refused
whole, its recovery slot with it (R42, §6); a Revision 2 build refuses a Revision 3 region that
holds a hardware record the same way (`curve_id` 3 is unknown to it). A file with no hardware
record is the same bytes under both revisions and opens under either: a vault of a standalone
password and recovery keys, and every export (§15), which carries the recovery slots alone.
Nothing converts a hardware record; a new vault is made. An export of a Revision 2 vault does
restore under Revision 3, with a P-384 key as its first way in, and it brings the VMK and the
archive keys the Revision 2 file's P-256 slot wrapped: restoring it moves the slot, not what a
copy of the old file still guards. A restored vault is rotated (§8), and its old copies
destroyed, if the move is to mean anything; archives made before it keep their keys.

**Why.** §16 and `DECISIONS.md` 2026-12-07, "FORMAT Revision 3". P-384 is the curve CNSA 1.0
names for ECDH; it is not post-quantum, and this document claims no more for it than §16 says.

**Sizes.** With a label of 0, 19 and 480 bytes (480 is the keystore's own label bound, 120
characters) a hardware slot record is 383, 402 and 863 bytes on the wire, its `record_len` 379,
398 and 859, and its AAD (R14: the record minus 4 minus 56, plus 16) 339, 358 and 819; under
Revision 2 the same records were 319, 338 and 799. The region's cap is unchanged (§4): its
worst case is still 32 software slots, 123,840 bytes of 131,072; 31 software slots and one
hardware slot are 120,834, and 32 hardware slots 27,648.

### 19.1 The vectors this revision changed

`testdata/kdf-vectors.json`, written by `tools/kdfvec` with `testdata/kdf-inputs.json` beside it,
pins this revision's chain as it pinned Revision 2's (§3.3). What follows says how each new
value is made, from the inputs file and the rules of §3 and §6 alone, and gives the value; the
JSON is the authority where the two ever differ. A clean-room run (`SCOPE.md`, "Before the
format is frozen") is given §3, §6 and the inputs file and not this section, so that it
computes the values instead of reading them; every rule it needs is in those sections.

*Inputs*, each a hex string in the inputs file unless said otherwise, every one of them bytes
exactly as written (no integer in them is re-ordered): `vault_id` (16 bytes), `recipient_id`
(16), `vmk` (32), `vmk_generation` (a JSON integer, 7), `wrap_nonce` (12), `wrap_aad` (the old
vector's placeholder AAD, below), `entangle_salt` (16), the passwords and the two Argon2id
parameter sets as in Revision 2, and, new or changed in this revision: `hw_sk`, `hw_esk` and
`hw_esk_lz`, each a 48-byte P-384 scalar, big-endian (R5); `wrap_ik` (32 bytes); and the object
`hardware_record`, below. `hw_sk` is the token's private key `SK_hw`; its public key is
`hardware_slot.pk_hw`, the record's `slot_pubkey`. `hw_esk` is the ephemeral private key of a
wrap; its public key is `hardware_slot.epk`. `hw_esk_lz` is a second ephemeral key, chosen so
that its `H` begins with a zero byte. Every public key is the 97-byte encoding of §1.

*The chain.* `H` = P-384 ECDH of `hw_sk` with the ephemeral public key, equal to ECDH of the
ephemeral scalar with `pk_hw`: 48 bytes, leading zeros kept (R5). Without a password, `pre` =
HKDF(`H`, salt ∅, `info_hw_token`) and `IK` = HKDF(`pre`, salt ∅, `Enfold/v1/IK` ‖ vault_id ‖
recipient_id), each 32 bytes (R1, R2). With a password, `K_P` is Argon2id over the password at
the case's parameters with salt `vault_salt'` (§3.1, R4, R6), unchanged by this revision:
`password_tiny` is `password_ascii` at `argon2_tiny`, `password_nfc` is the NFC form of
`password_nfd_input` (equal to `password_nfc_input`) at `argon2_tiny`, and `password_anchor` is
`password_ascii` at `argon2_anchor`. Then `entangle_ikm` = `H ‖ K_P` (80 bytes), `pre` =
HKDF(`entangle_ikm`, salt ∅, `info_hw_entangle`) and `IK` as above.

| Name | Value |
| --- | --- |
| `inputs.hw_sk` (48 B) | `c1c2c3c4c5c6c7c8c9cacbcccdcecfd0d1d2d3d4d5d6d7d8d9dadbdcdddedfe0e1e2e3e4e5e6e7e8e9eaebecedeeeff0` |
| `inputs.hw_esk` (48 B) | `d1d2d3d4d5d6d7d8d9dadbdcdddedfe0e1e2e3e4e5e6e7e8e9eaebecedeeeff0f1f2f3f4f5f6f7f8f9fafbfcfdfeff00` |
| `inputs.hw_esk_lz` (48 B) | `d1d2d3d4d5d6d7d8d9dadbdcdddedfe0e1e2e3e4e5e6e7e8e9eaebecedeeeff0f1f2f3f4f5f6f7f8f9fafbfcfdfe00f4` |
| `info_hw_token` (52 B) | `456e666f6c642f76312f703338342f746f6b656e` ‖ `0102030405060708090a0b0c0d0e0f10` ‖ `1112131415161718191a1b1c1d1e1f20` |
| `info_hw_entangle` (55 B) | `456e666f6c642f76312f703338342f656e74616e676c65` ‖ the same two IDs |
| `hardware_slot.pk_hw` (97 B) | `04f2701d2dd41eab23c57634fff69cd95b409d59fc7e6f14c51587154d96c40106caa7438917d8f6851578240b9f1234bbc2514b28b13007b30a71dcfe65a6b85c396d39c552dde6f6c8499175c1d50c0c99f327d6725ebc0f53d2975fa23b92ae` |
| `hardware_slot.epk` (97 B) | `0412373da4e27ef0c2afdac1155ee7fa5805801d07424eeb4ed9e763b047f1756722afd68b420865c6492877110ab2a557ee01a8988c69871364cf159ba93933ad4943f05e9b8d71b5fa1a88d553ebb1e40ae5770658d678b87fb58b8e56bbc27f` |
| `hardware_slot.H` (48 B) | `0e4ccecaff81067be8eb2c0c036aeacf22f2434eddde5645313e2a592f9467d860f3055f98d53899ca683f7844c436a9` |
| `hardware_slot.no_password.pre` | `e339a1de5719f6cd7060ebd57bd1d0a99e0350fd200c1857a75ae5debeec8ea1` |
| `hardware_slot.no_password.IK` | `7c05e95e5bd973b06c9a45f1397c6c8c818a559121faae5108323a1ac457f101` |
| `hardware_slot.password_tiny.entangle_ikm` (80 B) | `0e4ccecaff81067be8eb2c0c036aeacf22f2434eddde5645313e2a592f9467d860f3055f98d53899ca683f7844c436a90165190a7dd62a4f763a45d4edf7f55cdb08186a3892cb014f629ef46543fa35` |
| `hardware_slot.password_tiny.pre` | `5db1dcf19832d9612b563fe22eb531c18444c6cd52737b1f4ea318fcf34c0103` |
| `hardware_slot.password_tiny.IK` | `6d7b9f6884079239ff1fbf764e0c2728548cfbc7e763061b3b95b9373275281d` |
| `hardware_slot.password_nfc.entangle_ikm` (80 B) | `0e4ccecaff81067be8eb2c0c036aeacf22f2434eddde5645313e2a592f9467d860f3055f98d53899ca683f7844c436a99f26142d48901d2d88bb97fed61bb0d97e4febeec34c0ce88058e6fc4baf8ece` |
| `hardware_slot.password_nfc.pre` | `d218c3ed5ee03270a43f1e27a79467decf8ada06329d98846c4458b329e81541` |
| `hardware_slot.password_nfc.IK` | `debf50ab875634ad544a68f4a8682a23917107a4a6060111df69780af3e8b12a` |
| `hardware_slot.password_anchor.entangle_ikm` (80 B) | `0e4ccecaff81067be8eb2c0c036aeacf22f2434eddde5645313e2a592f9467d860f3055f98d53899ca683f7844c436a946c78717c9625cb129e74ccea6b6b1477fac89823eeefcf6f90789288e19865e` |
| `hardware_slot.password_anchor.pre` | `f0109e08e0a4110a808f17112dd7e1db0e94bd9ab7094b93de4c300cb3696be6` |
| `hardware_slot.password_anchor.IK` | `ef991c07127a69aa58993e264a8e304199b1c17549d72a38a4c3a4d80569bc66` |
| `hardware_slot_lz.epk` (from `hw_esk_lz`) | `042e52e050639fe5b1a3350a0efd90974b69e6553519547aa7a7e2f3a11107539fdd9b4a977a803f0481fe4f50c023d6c69489a1da4dfd18fa7b129fbeeb06d76a5bef707a8bb830b32ac6e5812c15bb227de15ca608a96a2c55366f6cab3ee179` |
| `hardware_slot_lz.H` (first byte zero) | `00be53b8672086994f50452e911635c7e3d3030e69959dcac4def25ce4f0c35d414116fe7cdaf2752a5644cc254f6ee2` |
| `hardware_slot_lz.pre` (no password) | `3e50fa3bc22126bdf91edd93e55082148571d78b429a262c7de731927418ee13` |
| `hardware_slot_lz.IK` | `e06df82259a49b071bc6803e691fc3b9feaacb87c10c6607e4c6ed168ee6828c` |
| `hardware_slot_lz.password_tiny.entangle_ikm` (80 B, first byte zero) | `00be53b8672086994f50452e911635c7e3d3030e69959dcac4def25ce4f0c35d414116fe7cdaf2752a5644cc254f6ee20165190a7dd62a4f763a45d4edf7f55cdb08186a3892cb014f629ef46543fa35` |
| `hardware_slot_lz.password_tiny.pre` | `8ec55beeb0cf12dfd466a24caeeaa882d1d3cac0e94cc5a89e7efe435db708d3` |
| `hardware_slot_lz.password_tiny.IK` | `6f26870d5eaed987134c62aca437aea2bea60e2dc5e7679abc36478357b5d6cd` |

The `K_P` of each password case is Revision 2's, and `hardware_slot_lz` uses the tiny case's.
An implementation that strips the leading zero of `hardware_slot_lz.H` gets `pre` =
`a468b16cffc52fdc312f2de6780c207898abbc47903e0ae649b2732525d7d33e` without a password and, from a
79-byte IKM, `5e715f18a60e8b0e86437772da1bf747b642a0b2a6535907a26df29a05825376` with the tiny
password: both wrong (R5).

*The record vector*, `hardware_record`: one complete slot record of §6, encoded field by field
in §6's order with §1's little-endian integers and R15's prefixes (`u16` before the label, `epk`,
`slot_pubkey`, `mlkem_ek`, `mlkem_ct` and `credential_id`; `u32 record_len` before the whole).
Its fields: `slot_state` 1, `slot_type` 1, `key_source` 1, `curve_id` 3, `recipient_id` the
inputs' `recipient_id`, `flags` 0 (`u32`), `label` "YubiKey 5C — desk" (19 bytes of UTF-8,
`597562694b657920354320e28094206465736b`), `created_at` 1756000000 (`i64`), `epk` =
`hardware_slot.epk`, `slot_pubkey` = `hardware_slot.pk_hw`, `salt` 32 zero bytes, `argon2_m`,
`argon2_t` and `argon2_p` zero (R13), `slot_salt` 32 zero bytes (§6), `mlkem_ek`, `mlkem_ct` and
`credential_id` empty (a zero `u16` length each), `wrap_nonce` the inputs' `wrap_nonce`. Its AAD
is R14's: the record from `slot_state` through `wrap_nonce`, then the inputs' `vault_id`. Its
`wrapped_vmk` is R12's: AES-256-GCM under `hardware_slot.no_password.IK`, nonce `wrap_nonce`,
plaintext `vmk ‖ u64 vmk_generation` (little-endian), that AAD, the 16-byte tag appended. The
inputs file carries every field that no other input gives (`slot_state`, `slot_type`,
`key_source`, `curve_id`, `flags`, the label's UTF-8 as hex, `created_at`); the JSON carries
the whole record and the whole AAD as hex.

| Name | Value |
| --- | --- |
| sizes | record 402 bytes (opens `8e010000` = 398), AAD 358, `wrapped_vmk` 56 |
| `hardware_record.wrapped_vmk` | `23f75e0c9479ec3a9496e1058410547dddfc28e4702eb1e186d5d370ae0a1a77e034f3403fbf649f303e6d4b814a37357d805dde123c5315` |
| SHA-256 of `hardware_record.aad` | `5c3d5ef3d2d62ed191424936db14e260879cbc1afe5379fac5aa4f7609d98e75` |
| SHA-256 of `hardware_record.record` | `15744f8776d1909167eedaebe4476c7b6101bd191b73d2d2271c8ee300930c33` |

The AAD is the only part of a slot's own derivation and wrap that binds the stored `epk`: ECDH
keeps the X coordinate alone, so the negated point gives the same `H` (R25's hash also covers the
region's bytes, but only once a slot has opened).

*The old `wrapped_vmk` vector keeps its bytes and leaves the hardware chain.* Until this revision
it was sealed under the hardware chain's own no-password `IK`. It is now an R12 vector alone:
AES-256-GCM under the literal key `inputs.wrap_ik` =
`8d9ddd001ffdc1114ef94cdb63ce24f0d8fcf223668bafd409395366341ba909` (Revision 2's P-256
no-password `IK`, from now on just a fixed key), nonce `wrap_nonce`, plaintext `vmk ‖ u64
vmk_generation` (little-endian), AAD `wrap_aad`, so `wrapped_vmk.wrapped_vmk` is still
`513e6987f346e923fdc4ce3b02e802cddfdb2db76957bd8db6c825f2e860396d3791ab833c2312eba23b0819d1e03a7ecc9f1b62f83a0447`. That the hardware `IK` is the key that seals a slot's
`wrapped_vmk` is pinned by `hardware_record` instead. `info_entangle` is gone with its label;
every other entry of the vector file is unchanged.
