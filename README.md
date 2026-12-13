# Enfold

A compression and archive manager whose distinguishing feature is security and privacy.
Windows first, written in Go.

**Status: every layer built; the application is being exercised by hand.** The libraries
(`internal/format`, `kdf`, `stream`, `compress`, `keystore`, `archive`, `piv`) each went through a
design draft, an adversarial critique, implementation and a review before landing; the
application core (`internal/app`), the Wails shell (repository root) and the Svelte frontend
(`frontend/`) followed the same path (`docs/APP.md`). Run the Go tests with `scripts/test.ps1`
(the full suite includes a 512 MiB Argon2id anchor; `-short` skips it) and the frontend's with
`npm test` in `frontend/`.

## Installing

Download `enfold-amd64-installer.exe` from the releases page and check its SHA-256 against the one
in the release notes. **The binaries are not code-signed.** SmartScreen will therefore stop the
first run of each release with *"Windows protected your PC"* — click **More info** (the dialog
then names the file and says *Unknown publisher*), then **Run anyway**. That is the whole of
it: two clicks, once per release.

The installer is per user and asks for no administrator rights: Enfold's installer shows no UAC
prompt, though Microsoft's WebView2 installer may on a machine without the runtime: once, after
Setup asks you, and once more for each *Try again* you choose. It
writes `%LOCALAPPDATA%\Programs\Enfold`, a Start-menu shortcut (and a desktop one if you tick
its box) and the `.efd` file association, and
it installs Microsoft's Edge WebView2 runtime if the machine does not already have it. There is no
directory page: the one path Enfold lets you choose is the vault's, and you choose it inside the
application. Running the installer again upgrades in place. If Enfold is running it says so and
waits for you to quit it from the tray icon — it never kills the process.

Your vault (at its default place), `settings.json` and the log live in `%LOCALAPPDATA%\Enfold`,
apart from the program.
**Uninstalling keeps them.** It removes the program folder, the shortcut, the association, the
uninstall entry and the WebView2 profile, and nothing else under `%LOCALAPPDATA%\Enfold` — the
uninstaller's last message says as much. Delete that folder yourself if you mean to.

## Building

Windows, Go 1.26, Node 24 and the `wails3` CLI (v3.0.0-beta.20, the version `go.mod` pins).
`wails3 build` produces `bin/enfold.exe` (production: security headers on, no debug logging);
`wails3 task package` wraps it in an Inno Setup installer at `bin/enfold-amd64-installer.exe`, the
only installer — it needs [Inno Setup](https://jrsoftware.org/isinfo.php) 7.1.1's `ISCC.exe` on
`PATH` (or in Inno Setup's own folder, or named with `ISCC=<path>`), and it is per user because
the script, `build/windows/inno/enfold.iss`, says so. The executable also runs on its
own from anywhere, and the vault never lives beside it (`docs/APP.md` §2.1). The version the
installer stamps into the uninstall entry is the `ProductVersion` of `bin/enfold.exe`, which the
build takes from `build/windows/info.json`; the release bumps `info.version` in
`build/config.yml` and runs `wails3 task common:update:build-assets`, which rewrites `info.json`
from it (mind that task's side effects, listed in `build/Taskfile.yml`) — changing
`build/config.yml` alone changes nothing. `build/config.yml` also declares the `.efd`
association, and the script's `Associate` procedure (its `[Code]`) must match it by hand.
`wails3 dev` runs a development build with DevTools and debug
logging on —
point it only at a throwaway vault, and set `ENFOLD_DATA_DIR` to keep its settings and WebView2
profile away from the real ones. The TypeScript bindings under `frontend/bindings` are generated
and committed; a diff there is a change to the API the page can call.

## The shape of it

One **keystore file** holds the unlock methods and the keys to every archive. **Archive files** are
separate and portable — they are meant to live in places you do not control, so nothing that could
unlock one is ever written into one.

```
keystore                                    archive files (anywhere)
  slots + encrypted registry                  envelope + encrypted index + data

VMK ── KWK ── archive key ── per-file DEK ── file content
```

Unlocking the keystore is backed by a YubiKey (PIV, P-384 ECDH), so the key-encryption key
never exists on disk. An optional passphrase can be entangled into the derivation, making an
extracted hardware key insufficient on its own. A slot invariant enforces that **two independent
ways in always exist** — defined as two slots whose required-secret sets are disjoint, not merely
as a count.

## Documents

| | |
| --- | --- |
| [`docs/SCOPE.md`](docs/SCOPE.md) | **Start here.** What v1 ships, what it does not, and what must happen before the format is frozen |
| [`docs/DESIGN.md`](docs/DESIGN.md) | Threat model, key hierarchy, slots, session model, and a checklist of traps |
| [`docs/FORMAT.md`](docs/FORMAT.md) | Byte-level layouts, AAD definitions, algorithm registry, rotation procedure |
| [`docs/SYNC.md`](docs/SYNC.md) | Device pairing, identity binding, session semantics, merge rules |
| [`docs/DECISIONS.md`](docs/DECISIONS.md) | Dated log of every decision, its reasoning, and what was rejected |

`DECISIONS.md` is append-only and keeps reversals rather than editing them away. Several entries
record where an earlier conclusion turned out to be wrong and why — that history is the point.

## Notes on the threat model

The design is explicit about what it does not do. It does not defend against malware running as
you while the vault is unlocked, and it cannot: Windows provides no process isolation between
programs of the same user, and none can be built in user mode. It also carries a known
post-quantum limitation — the software slots are hybrid X25519 + ML-KEM-1024, but the hardware
slot cannot be, because no shipping YubiKey performs ML-KEM.

Both are stated plainly in `DESIGN.md` rather than glossed over.
