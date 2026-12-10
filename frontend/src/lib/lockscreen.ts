// The lock screen's stage (APP.md §6, ruled 2026-10-17): one panel that
// changes in place, a step line above it while a ceremony runs, and the
// touch's green over the whole stage. Pure — given the status's facts and
// the ceremony's event, what the stage shows — so that the decisions can
// be tested apart from the component. The steps themselves are the
// core's (APP.md §2.2); this only says where each one is drawn.
import { CeremonyStep, Code } from "./api";
import { ceremonyCopy, codeText } from "./strings";

// Way is the ceremony's way in, as far as the page knows it.
export type Way = "token" | "password" | "recovery" | "";

// wayOf: the core's own Method once it has named it; before that, an
// unlock's is the button the page pressed, and the step is the last
// evidence (a PIN or a touch is the YubiKey's, a password or a recovery
// key prompt is not).
export function wayOf(method: string, begun: Way, c: { kind: string; step: CeremonyStep } | null | undefined): Way {
  if (method === "token" || method === "password" || method === "recovery") return method;
  if (!c) return begun;
  if (c.kind === "unlock" && begun) return begun;
  switch (c.step) {
    case CeremonyStep.StepPIN:
    case CeremonyStep.StepTouch:
    case CeremonyStep.StepProbing:
    case CeremonyStep.StepTwoKeys:
    case CeremonyStep.StepNoMatch:
      return "token";
    case CeremonyStep.StepRecovery:
      return "recovery";
    case CeremonyStep.StepPassword:
      return "password";
  }
  return "";
}

// View is what the panel holds.
//   firstrun  no vault yet, or the configured one absent or damaged
//   rest      locked, nothing running
//   insert    the key art: waiting for the YubiKey, two in, reading it
//   edge      the YubiKey is not this vault's, or another program holds it
//   secret    a PIN, a password, a management key (SecretInput)
//   recovery  the recovery key's cells (RecoveryInput)
//   touch     the green: the touch, then the derivation, the release and
//             Done of a YubiKey's way in — one view, so the rings stay
//   opening   the derivation and the release of a typed way in, neutral
//   done      Done of a typed way in, neutral
//   failed    the ceremony stopped, said on the step where it stopped
//   blocked   the PIN is blocked (the core parks there until a cancel)
//   swap      an enrolment's swap in a dialog: the YubiKey that proved it
//             is you to come out before the new one goes in (dialogViewOf)
//   confirm   a replacement's one confirmation before its commit: each new
//             recovery key beside the one it replaces (StepConfirm)
//   wait      any other step that asks nothing here (records, a swap, a
//             recovery key being shown, a replacement's new key, which the
//             recovery key's dialog shows in keep mode)
//   hold      nothing new to draw: keep what is on the panel
export type View = "firstrun" | "rest" | "insert" | "edge" | "secret" | "recovery" | "touch" | "opening" | "done" | "failed" | "blocked" | "swap" | "confirm" | "wait" | "hold";

export interface StageFacts {
  // running: a ceremony is on the screen, the settle after the unlock
  // included.
  running: boolean;
  firstRun: boolean;
  way: Way;
  c: { kind: string; step: CeremonyStep; error?: string; promptId?: string; removeLabel?: string } | null | undefined;
  // passed: the ceremony on the screen has been at a step other than its
  // opening WaitingForKey (passedAfter), so a WaitingForKey now is a real
  // wait for a YubiKey — a setup's or an import's enrolment after the
  // recovery key, a create's after the chosen password.
  passed?: boolean;
  // afterTouch: the touch is behind this event with nothing asked since —
  // the derivation, the release and Done that follow it (passedAfter).
  afterTouch?: boolean;
}

// failedShown: a ceremony that stopped for a reason the user did not give
// stays on the panel until it is dismissed or begun again — while the
// core still parks on it, and for an unlock after the state went back to
// Locked too (the other kinds say their failure on the rest or first-run
// panel, as a bar).
export function failedShown(f: StageFacts): boolean {
  const c = f.c;
  return !!c && c.step === CeremonyStep.StepFailed && c.error !== "ceremony.cancelled" && (f.running || c.kind === "unlock");
}

// viewOf is the view the facts ask for.
export function viewOf(f: StageFacts): View {
  if (failedShown(f)) return "failed";
  if (!f.running) return f.firstRun ? "firstrun" : "rest";
  const c = f.c;
  if (!c) return "hold";
  switch (c.step) {
    case CeremonyStep.StepWaitingForKey:
      // A ceremony opens at WaitingForKey whatever its way (APP.md §2.2):
      // a password's or a recovery key's moves on at once, and drawing
      // the key art for that instant would flash it. Every other
      // WaitingForKey is a wait for a YubiKey and is drawn as one: the
      // YubiKey's way in, and any wait after another step of the same
      // ceremony — a create's, a setup's or an import's enrolment, a
      // YubiKey pulled mid-ceremony — whatever method the core named.
      return f.way === "token" || f.passed ? "insert" : "hold";
    case CeremonyStep.StepSwapKey:
      // An enrolment's token flow opens at SwapKey (APP.md §3). With
      // nothing to remove — a create, a setup, a backup's import: no
      // YubiKey unlocked anything — it is the wait for the YubiKey to
      // add, the key art's; a swap proper asks nothing here.
      return c.removeLabel ? "wait" : "insert";
    case CeremonyStep.StepTwoKeys:
    case CeremonyStep.StepProbing:
      return "insert";
    case CeremonyStep.StepNoMatch:
    case CeremonyStep.StepBusy:
      return "edge";
    case CeremonyStep.StepPIN:
    case CeremonyStep.StepPassword:
    case CeremonyStep.StepManagementKey:
      return "secret";
    case CeremonyStep.StepRecovery:
      return c.promptId ? "recovery" : "wait";
    // A replacement asks its one confirmation in the act's own dialog
    // (APP.md §13, ruled 2026-10-27, R-B); its new keys are shown by the
    // recovery key's dialog in keep mode, which the Vault page mounts in
    // this dialog's place, so the panel has nothing to draw for them.
    case CeremonyStep.StepConfirm:
      return c.promptId ? "confirm" : "wait";
    case CeremonyStep.StepKeepKey:
      return "wait";
    case CeremonyStep.StepTouch:
      return "touch";
    // The green holds through whatever follows a touch in the same
    // ceremony (APP.md §6, ruled 2026-10-17): a create's or a setup's
    // derivation after its YubiKey's touch as much as an unlock's, whatever
    // way the core named. An unlock by the YubiKey keeps it too when the
    // page saw no touch (one joined late, a touch the YubiKey cached).
    case CeremonyStep.StepDeriving:
    case CeremonyStep.StepReleasing:
      return f.way === "token" || f.afterTouch ? "touch" : "opening";
    case CeremonyStep.StepDone:
      return f.way === "token" || f.afterTouch ? "touch" : "done";
    case CeremonyStep.StepBlocked:
      return "blocked";
    case CeremonyStep.StepFailed:
      return "hold"; // cancelled: the next event says what follows
  }
  return "wait";
}

// Passed is what passedAfter keeps of the ceremony on the screen: its
// kind; whether it has left its opening WaitingForKey (passed); whether a
// touch is behind it with nothing asked since (afterTouch), so that the
// green holds through the derivation, the release and Done that follow
// it; whether its last event was a derivation (deriving); and whether a
// derivation is behind it (opened) — a setup's or an import's first one
// opens the vault or the backup, the one after it adds the first way in
// (derivingOf).
export interface Passed {
  kind: string;
  passed: boolean;
  afterTouch: boolean;
  deriving: boolean;
  opened: boolean;
}

export const NOT_PASSED: Passed = { kind: "", passed: false, afterTouch: false, deriving: false, opened: false };

// passedAfter follows the ceremony's events. Done and Failed end it, so
// the WaitingForKey after them opens the next one; so does a new kind.
// Done keeps afterTouch: it is drawn on the touch's green.
export function passedAfter(prev: Passed, c: { kind: string; step: CeremonyStep } | null | undefined): Passed {
  // Compared by value: the page may hold a copy (a $state proxy).
  if (!c) return samePassed(prev, NOT_PASSED) ? prev : NOT_PASSED;
  const same = c.kind === prev.kind;
  const opening = c.step === CeremonyStep.StepWaitingForKey;
  const ended = c.step === CeremonyStep.StepDone || c.step === CeremonyStep.StepFailed;
  const passed = ended ? false : !same ? !opening : prev.passed || !opening;
  const follows = c.step === CeremonyStep.StepDeriving || c.step === CeremonyStep.StepReleasing || c.step === CeremonyStep.StepDone;
  const afterTouch = c.step === CeremonyStep.StepTouch || (follows && same && prev.afterTouch);
  const deriving = c.step === CeremonyStep.StepDeriving;
  // A derivation said again (a note on it) is still the same one.
  const opened = !ended && same && (prev.opened || (prev.deriving && !deriving));
  const next: Passed = { kind: c.kind, passed, afterTouch, deriving, opened };
  return samePassed(prev, next) ? prev : next;
}

function samePassed(a: Passed, b: Passed): boolean {
  return a.kind === b.kind && a.passed === b.passed && a.afterTouch === b.afterTouch && a.deriving === b.deriving && a.opened === b.opened;
}

// Derivation is what a derivation says it does, by the act (APP.md §6,
// ruled 2026-10-17): an unlock or a test opens the vault; a create
// creates it — there is no vault to open yet; a setup or an import, past
// the derivation that opened the vault or the backup, adds its first way
// in. ("Opening the vault…" was said for all of them, a create's
// included.)
export type Derivation = "opening" | "creating" | "adding";

export function derivingOf(kind: string, opened: boolean): Derivation {
  if (kind === "create") return "creating";
  if ((kind === "setup" || kind === "import") && opened) return "adding";
  return "opening";
}

// shownAfter is the view on the panel after the facts ask for `want`:
// "hold" keeps what is there; with nothing there yet, the quiet one.
export function shownAfter(prev: View | null, want: View): View {
  if (want !== "hold") return want;
  return prev ?? "wait";
}

// FOUND_HOLD: the key found, its LED held solid this long before the
// panel moves on (APP.md §6, Motion: Unlock).
export const FOUND_HOLD = 200;

// holdBefore is how long the panel keeps `from` before it turns to `to`:
// the key art holds its found LED when the YubiKey answered, and nothing
// else waits. A failure or a cancel never waits.
export function holdBefore(from: View | null, to: View): number {
  if (from !== "insert" || to === "insert") return 0;
  return to === "failed" || to === "rest" || to === "firstrun" ? 0 : FOUND_HOLD;
}

// Led is the key art's LED (KeyArt.svelte): breathing while the app
// listens, solid once the YubiKey answered, dim and still when nothing can
// be heard from the reader, two YubiKeys when two are in.
export type Led = "listen" | "found" | "still" | "off" | "two";

// insertLed: the insert view's LED, from the step the view holds (kept
// under the found LED while the core moves on) and the event. The Smart
// Card service not running (token.no_service, said after ten seconds at
// the insert step) stops the breathing: the app is not hearing anything
// (APP.md §6, ruled 2026-10-17).
export function insertLed(held: CeremonyStep, found: boolean, c: { step: CeremonyStep; error?: string } | null | undefined): Led {
  if (held === CeremonyStep.StepTwoKeys) return "two";
  if (held !== CeremonyStep.StepWaitingForKey || found) return "found";
  return c?.step === CeremonyStep.StepWaitingForKey && c.error === "token.no_service" ? "still" : "listen";
}

// padlockOpen: the header's glyph says what its word says (APP.md §6,
// Motion: Lock and Done). Open on arrival until the lock settles, closed
// at rest, and open again at an unlock's Done, where the word is
// *Unlocked* — a create's, a setup's or a test's Done opens nothing.
export function padlockOpen(settled: boolean, running: boolean, c: { kind: string; step: CeremonyStep } | null | undefined): boolean {
  return !settled || (running && c?.kind === "unlock" && c.step === CeremonyStep.StepDone);
}

// pinLeads: whether the secret view of a ceremony heads with the PIN's
// own instruction. A ceremony with a step line (an unlock) names the step
// there; one without heads its PIN's step as its YubiKey's and touch's
// steps are headed, never with the act's name the header already says
// (APP.md §6, ruled 2026-10-17).
export function pinLeads(kind: string | undefined, shows: string): boolean {
  return kind !== "unlock" && (shows === "pin" || shows === "both");
}

// madeKeyShown: whether the PIN's lead carries the made-key line
// (lockCopy.madeKey), the one rule the lock screen and a dialog's panel
// both draw it by (FORMAT Revision 3, the owner's ruling 4 of 2026-12-07;
// APP.md §6, The PIN's step). Only while the core says it is about to make
// a key on the YubiKey being read (willGenerate): a key already on the
// YubiKey that Enfold adopts makes none, and the core clears the flag as
// soon as Generate returns, so a PIN asked after the key exists carries
// no such line. Never on an unlock, which makes no key and has no PIN
// lead of its own.
export function madeKeyShown(c: { kind?: string; willGenerate?: boolean } | null | undefined, shows: string): boolean {
  return !!c && !!c.willGenerate && pinLeads(c.kind, shows);
}

// green: the whole stage wears the touch's gradient (APP.md §6, ruled
// 2026-09-06: the touch moment is a full-surface takeover).
export function green(v: View): boolean {
  return v === "touch";
}

// openLineAfter is whether the lock screen's line for the archives the
// lock left open is drawn once the panel shows `shown`, `prev` whether it
// was (APP.md §6, Archives open while the vault is locked; ruled
// 2026-11-03). The user locking the vault must know an archive is still
// decrypted behind it, so the line stands at rest and through the
// ceremony's first step, the YubiKey's (insert, edge) or the hold and the
// wait that open a way in, where the user may still turn to it. From the
// second step on (the PIN and password, the recovery key) through the
// touch, the derivation and Done the pages are the ceremony's and the line
// has been read, so it goes and stays gone, its room folding with it so
// that the card rises to where it stands without the line (app.css
// .openfold; the owner, 2026-11-03): a YubiKey pulled after its PIN
// is drawn on the insert view again and does not bring it back, and
// neither does a failure, which keeps what it found. It comes back with
// the rest view, which a cancel returns to. The first run has no vault to
// lock and so no line.
export function openLineAfter(prev: boolean, shown: View): boolean {
  switch (shown) {
    case "rest":
      return true;
    case "insert":
    case "edge":
    case "hold":
    case "wait":
    case "failed":
      return prev;
    default:
      return false;
  }
}

// Mark is the stage's mark (fork D; APP.md §6, ruled 2026-11-01): the
// 128 px sheet of the first run ("first") or the 96 px one in its 72 px
// box ("stage").
export type Mark = "first" | "stage";

// markAfter is the stage's mark once the panel shows `shown`, `prev` the
// one it stood under and `kind` the kind of the ceremony on the stage, if
// any. It follows the view that began the stage's current sequence, not
// the view on the panel (ruled 2026-11-02): the first run is one scene
// from its first card to the unlocked app, so a ceremony begun from it (a
// create, a restore, a backup's test) runs under its 128 px mark
// throughout: the mark and the panel's top stay put as one begins and as
// one cancelled or failed ends back at the first run (its green views
// stand under the 96's room since 2026-12-10: markRoom, below). Only a view that
// begins a sequence sets the mark: the first-run panel's (the 128 on its
// own card; the 96 on an absent or a damaged vault's, which report a
// problem and so take no drawing of their own) and the rest view's, a
// vault that exists, under the 96. Every view of a ceremony keeps the mark
// its sequence began under, and so does the first-run panel held while a
// ceremony opens, when the status no longer says None and there is no card
// to read; but an unlock's or a setup's view takes the 96 whatever came
// before, since only a vault that exists runs either, so the rule does not
// hang on the rest view being drawn between the two: a restore's landing
// and the unlock begun at once can reach the page in one task, the rest
// view never on the panel.
export function markAfter(prev: Mark, shown: View, card: "fresh" | "absent" | "damaged" | null, kind: string | undefined): Mark {
  if (shown === "rest") return "stage";
  if (shown === "firstrun") return card ? (card === "fresh" ? "first" : "stage") : prev;
  if (kind === "unlock" || kind === "setup") return "stage";
  return prev;
}

// markRoom is the mark the stage lays out over the view shown, `seq` the
// mark its sequence stands under (markAfter). A green view stands under
// the 96 px mark's room whatever the sequence began under (ruled
// 2026-12-10, the owner: "it is the overall position that is low"; it
// replaces 2026-11-02's 128 through every step of a ceremony begun at the
// first run): the touch, and the derivation, the release and Done after
// it, which are the same view, so a first-run create's or restore's touch
// stands exactly where an unlock's does. The mark is not drawn on the
// green, so the room it keeps there is the only thing that changes, and
// every grey view of that ceremony keeps the sequence's 128 in one box
// from the first card on, as 2026-11-02 ruled. Where the two differ the
// stage draws no mark at all (Lock.svelte, app.css .stage-mark.away): its
// size changes only while it is not drawn, and it is back at 128 in its
// box in the frame the grey ground returns, before it is drawn again.
export function markRoom(seq: Mark, shown: View): Mark {
  return green(shown) ? "stage" : seq;
}

// Phase is how far along the step line a ceremony is: the index of the
// live step, or Past once every step is done.
export const PAST = 99;

// LineKind: which step line a ceremony draws. Only an unlock has fixed
// steps; the setup, the import and the backup test have none, and a
// password's way in is one step, which a line would not help.
export type LineKind = "token" | "recovery" | "";

export function lineKind(kind: string | undefined, way: Way): LineKind {
  if (kind !== "unlock") return "";
  return way === "token" ? "token" : way === "recovery" ? "recovery" : "";
}

// phaseOf is the live step's index for step, given the phase before it: a
// failure, a park and a cancel stay where the ceremony was — a touch that
// timed out is the touch's, wherever the page joined.
export function phaseOf(line: LineKind, step: CeremonyStep, prev: number, error = ""): number {
  if (line === "token") {
    switch (step) {
      case CeremonyStep.StepWaitingForKey:
      case CeremonyStep.StepTwoKeys:
      case CeremonyStep.StepProbing:
      case CeremonyStep.StepNoMatch:
      case CeremonyStep.StepBusy:
        return 0;
      case CeremonyStep.StepPIN:
      case CeremonyStep.StepPassword:
      case CeremonyStep.StepManagementKey:
      case CeremonyStep.StepBlocked:
        return 1;
      case CeremonyStep.StepTouch:
        return 2;
      case CeremonyStep.StepDeriving:
      case CeremonyStep.StepReleasing:
      case CeremonyStep.StepDone:
        return PAST;
      case CeremonyStep.StepFailed:
        return error === "token.touch" ? 2 : prev === PAST ? 2 : Math.max(prev, 0);
    }
    return Math.max(prev, 0);
  }
  if (line === "recovery") {
    switch (step) {
      case CeremonyStep.StepRecovery:
      case CeremonyStep.StepWaitingForKey:
        return 0;
      case CeremonyStep.StepDeriving:
      case CeremonyStep.StepReleasing:
        return 1;
      case CeremonyStep.StepDone:
        return PAST;
      case CeremonyStep.StepFailed:
        return prev === PAST ? 1 : Math.max(prev, 0);
    }
    return Math.max(prev, 0);
  }
  return 0;
}

// Phased is the phase with the event it was last advanced by, so that a
// failure, which carries no step of its own, is drawn where the last
// event left the ceremony. touched: the vault's password is asked again
// after the touch (a wrong one is known only then, APP.md §2.2), so the
// PIN's step is live once more while the touch is already done.
export interface Phased {
  seq: number;
  phase: number;
  touched: boolean;
}

export const NO_PHASE: Phased = { seq: -1, phase: 0, touched: false };

export function phaseAfter(prev: Phased, line: LineKind, c: { seq: number; step: CeremonyStep; error?: string; n?: number } | null | undefined): Phased {
  if (!c) return prev.seq === -1 ? prev : NO_PHASE;
  if (c.seq === prev.seq) return prev;
  const phase = phaseOf(line, c.step, prev.phase, c.error ?? "");
  return { seq: c.seq, phase, touched: touchedAfter(prev, line, c) };
}

// touchedAfter: the touch is behind a password prompt when the ceremony
// was past the touch before it, or — for a page that joined there — when
// the event counts a touch already made on this YubiKey (n). A failure
// keeps what was; any other step clears it.
function touchedAfter(prev: Phased, line: LineKind, c: { step: CeremonyStep; n?: number }): boolean {
  if (line !== "token") return false;
  if (c.step === CeremonyStep.StepPassword) return prev.touched || prev.phase === PAST || prev.phase === 2 || (c.n ?? 0) > 0;
  if (c.step === CeremonyStep.StepFailed) return prev.touched;
  return false;
}

export type Disc = "done" | "live" | "next";

// discs is each step's state on the line: the ones before the live step
// done, the live one live, the rest to come — except the touch, done
// while the password is asked again after it (touched).
export function discs(count: number, phase: number, touched = false): Disc[] {
  return Array.from({ length: count }, (_, i) => (i < phase || (touched && i === 2 && phase < i) ? "done" : i === phase ? "live" : "next"));
}

// explicitMethod is the way in an explicit Unlock begins with — the
// locked banner's, the foot's, the Vault page's, an Explorer open's — so
// that the lock scene opens on the ceremony already running, as the
// tray's Unlock… does (APP.md §6, ruled 2026-10-17): the YubiKey where
// the vault has one, else its password. Only a vault at rest: one being
// unlocked is already shown, and one that needs setting up, is open in
// another Enfold, is broken or is not there has its own panel to read
// first. An idle lock or a Windows lock never comes this way.
export function explicitMethod(s: { state: string; setupNeeded: boolean; hasHardwareSlot: boolean; hasPasswordSlot: boolean } | null | undefined): "token" | "password" | null {
  if (!s || s.state !== "locked" || s.setupNeeded) return null;
  if (s.hasHardwareSlot) return "token";
  return s.hasPasswordSlot ? "password" : null;
}

// Halves is how far an enrolment in a dialog is along its two-part line
// (APP.md §13, ruled 2026-10-17): proving it is you with a way in the
// vault already has, then adding the new one. The core's SwapKey, or a
// prompt that chooses a new secret, is the turn; Done passes both.
export interface Halves {
  seq: number;
  phase: number;
}

export const NO_HALVES: Halves = { seq: -1, phase: 0 };

// twoHalves: the acts drawn as the enrolment's two halves — Add an unlock
// method…, and Switch to a YubiKey…, which is an enrolment whose commit
// also takes the password's slot away (ruled 2026-11-07). Its turn is the
// same: the new password chosen first, or the wait for the new YubiKey.
export function twoHalves(kind: string): boolean {
  return kind === "enroll" || kind === "toToken";
}

// The steps of a switch's proof, and of its ends (twoHalves; halvesAfter).
// Its opening wait is told by its Method, which no proof has named yet (the
// core's newCeremonyLocked); a wait for a YubiKey once the proof has named
// its way is the new YubiKey's.
const SWITCH_PROOF = new Set<CeremonyStep>([CeremonyStep.StepPassword, CeremonyStep.StepRecovery, CeremonyStep.StepDeriving, CeremonyStep.StepFailed, CeremonyStep.StepDone]);

export function halvesAfter(prev: Halves, c: { seq: number; kind: string; step: CeremonyStep; choose?: boolean; method?: string } | null | undefined): Halves {
  if (!c || !twoHalves(c.kind)) return prev.seq === -1 ? prev : NO_HALVES;
  if (c.seq === prev.seq) return prev;
  if (c.step === CeremonyStep.StepDone) return { seq: c.seq, phase: PAST };
  // A switch's proof is typed, so after its opening wait every step but the
  // proof's own (a password, a recovery key, their derivation, an end) is
  // the new YubiKey's: the turn holds even where the SwapKey that opens the
  // second half was not seen, two events landing in one pass. The opening
  // wait, of this act or of one begun again in the same dialog, is not.
  const opening = c.step === CeremonyStep.StepWaitingForKey && !c.method;
  const switchSecond = c.kind === "toToken" && prev.phase !== PAST && !opening && !SWITCH_PROOF.has(c.step);
  const turned = c.step === CeremonyStep.StepSwapKey || !!c.choose || switchSecond;
  // Nothing follows Done in the same ceremony: an event after it opens
  // the next enrolment, from its first half.
  return { seq: c.seq, phase: turned ? 1 : prev.phase === PAST ? 0 : prev.phase };
}

// Tone is the retries' ink in the PIN's label row: the second ink at
// three or more, attention at two, danger at one (APP.md §6, ruled
// 2026-10-17). A verified card cannot count, and says so plainly.
export type Tone = "" | "attention" | "danger";

export function retriesTone(s: { retries: number; retriesKnown: boolean; verified: boolean }): Tone {
  if (!s.retriesKnown || s.verified || s.retries <= 0) return "";
  return s.retries === 1 ? "danger" : s.retries === 2 ? "attention" : "";
}

// lastTry: the next wrong PIN blocks the YubiKey's PIN, so the panel says
// it above the field, with the way out beside it.
export function lastTry(s: { retries: number; retriesKnown: boolean; verified: boolean }): boolean {
  return retriesTone(s) === "danger";
}

// ---- The ceremony in a dialog (APP.md §6, §13; ruled 2026-10-17) ---------
// The Vault page's acts — Add an unlock method, Remove, Re-key, Show the
// recovery key, Export a backup, the password with every YubiKey — and
// the proof of Import archives from a backup… run the lock screen's
// ceremony inside their dialog, drawn by the same views.

// dialogWay: the way a dialog's ceremony proves it is you. The core's own
// Method once it has named it; before that, the step's evidence; and with
// none, the YubiKey where the vault has one — the core proves with a
// YubiKey whenever the vault has one (keys.go acquireUnlocked), so the
// opening wait is drawn as the YubiKey's at once rather than flashing a
// quiet panel first.
export function dialogWay(method: string, hasHardware: boolean, c: { kind: string; step: CeremonyStep } | null | undefined): Way {
  const w = wayOf(method, "", c);
  if (w) return w;
  return hasHardware ? "token" : "";
}

// typedProofLeads: a dialog's typed proof heads with what to type and why
// (ceremonyCopy.typeProve), as the YubiKey's wait heads with what to
// insert — only the proof itself, not a password being chosen nor an
// enrolment's second half, whose line names the step (APP.md §13, ruled
// 2026-10-17).
export function typedProofLeads(f: { way: Way; shows: string; choose?: boolean; second?: boolean }): boolean {
  return f.way === "password" && f.shows === "password" && !f.choose && !f.second;
}

// FootButton is one of a dialog ceremony's foot-band buttons, in their
// order: the act first, the way out after it. "recovery" is Use recovery
// key, the act at a proof's No match and at its blocked PIN where the
// switch is offered (offersRecoverySwitch); "another", Switch to a YubiKey…'s Use another YubiKey
// where the YubiKey inserted was refused in a way another could pass
// (anotherAsked).
export type FootButton = "continue" | "again" | "recovery" | "another" | "cancel" | "close";

// dialogFoot: what a dialog ceremony's foot band holds (APP.md §6,
// Controls; ruled 2026-10-17). Continue beside Cancel at a prompt; Cancel
// alone while nothing is asked. Over, a failure the user did not choose —
// the YubiKey stopped waiting, a refusal — offers Start again beside
// Cancel, as the lock screen's failure does, where the page can begin the
// act again; anything else over has Close alone. At No match, where the
// recovery-key switch is offered (recovery, offersRecoverySwitch), the
// lock screen's own row: Use recovery key, then Cancel (ruled 2026-10-27
// for an enrolment, 2026-11-29 for every act but the reveal). A blocked PIN in the same
// proof has the same row, as the lock screen's Blocked view does (ruled
// 2026-11-06, R8); without the switch either keeps Cancel alone.
export function dialogFoot(f: { over: boolean; view: View; asks: boolean; again: boolean; recovery?: boolean; another?: boolean; step?: CeremonyStep }): FootButton[] {
  if (f.over) return f.view === "failed" && f.again ? ["again", "cancel"] : ["close"];
  if (f.another) return ["another", "cancel"];
  if (f.recovery && f.view === "edge" && f.step === CeremonyStep.StepNoMatch) return ["recovery", "cancel"];
  if (f.recovery && f.view === "blocked" && f.step === CeremonyStep.StepBlocked) return ["recovery", "cancel"];
  return f.asks ? ["continue", "cancel"] : ["cancel"];
}

export interface DialogFacts {
  c: { kind: string; step: CeremonyStep; error?: string; promptId?: string; removeLabel?: string } | null | undefined;
  way: Way;
  // passed, afterTouch: as StageFacts' (passedAfter).
  passed?: boolean;
  afterTouch?: boolean;
  // endsWithMore: the end carries more than its title (endsWithMore below),
  // so it is drawn on the neutral done view whatever came before it.
  endsWithMore?: boolean;
}

// dialogViewOf is the view a dialog's panel asks for: the lock screen's
// (viewOf), the dialog standing open for as long as the ceremony is on it,
// with two differences. An enrolment's swap — the YubiKey that proved it
// is you to come out — has a view of its own, the key art's. And the
// green is only ever a touch's (ruled 2026-10-17): the derivation, the
// release and Done stay on it when a touch is behind them with nothing
// asked since — the proof's touch, or the new YubiKey's in an enrolment's
// second half (keys.go proveKey touches it) — and are drawn on the
// neutral panel otherwise: after a typed proof, or after a prompt that
// came between the proof's touch and the end (a new password chosen, a
// recovery key shown), where the green would arrive only to leave.
//
// An end with more to say than its title (endsWithMore) is drawn on the
// neutral done view even after a touch: the touch's view holds its rings
// and a hero title, so a bar and a receipt would pass the panel's height,
// and an attention bar on the touch's green would read as success and
// failure at once (ruled 2026-10-27).
export function dialogViewOf(f: DialogFacts): View {
  const c = f.c;
  const v = viewOf({ running: true, firstRun: false, way: f.way, c, passed: f.passed, afterTouch: f.afterTouch });
  if (!c) return v;
  // A cancelled switch that made a key on the YubiKey ends on the failed
  // view, which says the key stays there (keptAfterCancel; ruled
  // 2026-11-07); every other cancel closes its dialog.
  if (keptAfterCancel(c)) return "failed";
  if (v === "wait" && c.step === CeremonyStep.StepSwapKey && c.removeLabel) return "swap";
  if (c.step === CeremonyStep.StepDone && f.endsWithMore && (v === "touch" || v === "done")) return "done";
  if (v === "touch" && c.step !== CeremonyStep.StepTouch && !f.afterTouch) return c.step === CeremonyStep.StepDone ? "done" : "opening";
  return v;
}

// endsWithMore: a dialog's end carries more than its title — a retirement
// that did not land, a backup not saved, a replacement's receipt, the next
// step's button (follow) or the line after an enrolment proved with the
// switch (nextLine) — and so stands on the neutral done view.
export function endsWithMore(
  c: { kind: string; step: CeremonyStep | string; retireError?: string; backupError?: string; newIds?: readonly string[] | null },
  o: { follow?: boolean; nextLine?: boolean } = {},
): boolean {
  if (c.step !== CeremonyStep.StepDone) return false;
  // Switch to a YubiKey…'s Done stands on the neutral done view whatever it
  // carries, as it has since it was ruled (2026-11-07).
  if (c.kind === "toToken") return true;
  return !!c.retireError || !!c.backupError || (c.kind === "replace" && !!c.newIds?.length) || !!o.follow || !!o.nextLine;
}

// provesFirst: the acts that prove it is you with an unlock method the
// vault already has, so that their wait names the vault's YubiKeys (APP.md
// §13); an unlock method's Rename… among them (ruled 2026-11-29).
const PROVES_FIRST = new Set(["enroll", "remove", "rotate", "export", "reveal", "entangle", "password", "records", "replace", "rename"]);
export function provesFirst(kind: string): boolean {
  return PROVES_FIRST.has(kind);
}

// choosesVaultPassword: the acts whose chosen password is the vault's,
// asked of every YubiKey: turning it on, and changing it.
export function choosesVaultPassword(kind: string): boolean {
  return kind === "entangle" || kind === "password";
}

// nothingChanged: a failure of these acts changed nothing — a failure
// before the change landed leaves the file as it was, and no backup is
// written before the change — unless the save could not be confirmed or
// another writer changed the file, which Broken says in its own words.
const CHANGES = new Set(["remove", "password", "entangle", "rotate", "replace", "toToken", "rename"]);
export function nothingChanged(c: { kind: string; error?: string }): boolean {
  return CHANGES.has(c.kind) && c.error !== Code.CodeIndeterminate && c.error !== Code.CodeConflict;
}

// offersRecoverySwitch: Use recovery key instead is offered through the
// proof of every act on the Vault page whose proof would be a YubiKey's,
// and Use recovery key at its No match and its blocked PIN (ruled
// 2026-11-29, widening 2026-10-27's enrolment; where in the proof,
// recoverySwitchAt, ruled 2026-11-06): an act that proves first
// (provesFirst), begun without the switch, in its first half (the proof),
// on a vault whose unlock methods hold a recovery key and a YubiKey that
// may prove it — not the one a re-keying removal leaves out (without),
// which the core never asks for. The lock screen has always taken a
// recovery key, and whoever holds one could already reach every act
// through the cases that existed (the owner, 2026-11-29).
//
// An enrolment keeps its own record of the switch (a, the act the page
// began: withRecoveryKey once taken) and offers it for a YubiKey or a
// recovery key only, since the core refuses a password's (keys.go
// BeginEnroll). The three exceptions: Switch to a YubiKey… with the same
// words, which only their typing proves (ruled 2026-11-07, O4; with a new
// password its proof is the vault's password, typed, and the switch stands
// under that form); a YubiKey renamed to its default, which is proved by
// that YubiKey alone, its serial read from the card that proved
// (insertLabel names it; ruled 2026-11-29): a recovery key has no serial to
// give; and Show recovery key…, at every view and step, since a showing is
// a YubiKey's or the password's and never a recovery key's (DESIGN §5, the
// owner's ruling of 2026-09-07, kept 2026-11-29; the core refuses it,
// keys.go RevealRecoveryKey).
export function offersRecoverySwitch(
  c: { kind: string; insertLabel?: string; without?: string; choose?: boolean },
  a: { act: string; type?: string; withRecoveryKey?: boolean; keepPassword?: boolean } | null | undefined,
  slots: readonly { type: string; recipientId?: string }[],
  second: boolean,
): boolean {
  if (c.kind === "reveal") return false;
  if (c.kind === "toToken") return !!a && a.act === "toToken" && !a.withRecoveryKey && !a.keepPassword && !second;
  // A password being chosen (a change's, turning it on) is past the proof:
  // the form there is the new password's, not the vault's asked again.
  if (second || c.choose || !provesFirst(c.kind)) return false;
  if (c.kind === "enroll" && (!a || a.act !== "enroll" || a.withRecoveryKey || (a.type !== "token" && a.type !== "recovery"))) return false;
  if (c.kind === "rename" && c.insertLabel) return false;
  return slots.some((s) => s.type === "hardware" && !(c.without && s.recipientId === c.without)) && slots.some((s) => s.type === "recovery");
}

// SwitchAt is where a dialog's ceremony draws the recovery-key switch:
//   under  Use recovery key instead, a standard button, the view's last
//          thing (the insert view's, the PIN's, the vault's password asked
//          alone after a wrong one)
//   bar    Use recovery key, a small button inside the last try's bar,
//          whose sentence then names the way out
//   foot   Use recovery key in the foot band, at No match and at a blocked
//          PIN, whose bar then names the way out (dialogFoot)
//   ""     nowhere
export type SwitchAt = "" | "under" | "bar" | "foot";

// recoverySwitchAt: where the switch stands, once offersRecoverySwitch
// has said it is offered at all (offered). The proof offers it wherever
// the YubiKey's way waits on the user (ruled 2026-11-06, widening
// 2026-10-27's wait and No match): the wait for a YubiKey of the vault,
// the PIN's form, alone or merged with the vault's password and after a
// wrong PIN too, and No match. On the last try the bar carries it, as the
// lock screen's does, and it is not drawn twice. A blocked PIN offers it in
// the foot, as No match does and as the lock screen's Blocked view does
// (R8), and the vault's password asked alone after an accepted PIN and a
// wrong password offers it under that form (R9; the core asks no PIN and
// no touch again there, pinform's "password"). Never while the YubiKey is
// read (Probing, and the found LED held before the next view), never with
// two in (the core carries on by itself once one is out), never at the
// touch or the derivation, never on the password prompt the merged form
// answers by itself (sends: the held password going out, where a button
// would flash for the instant before the touch), and never in the second
// half, which offered already excludes.
export function recoverySwitchAt(f: {
  offered: boolean;
  view: View;
  step: CeremonyStep;
  insertStep: CeremonyStep;
  found: boolean;
  shows: string;
  sends: boolean;
  lastTry: boolean;
}): SwitchAt {
  if (!f.offered) return "";
  switch (f.view) {
    case "insert":
      return f.insertStep === CeremonyStep.StepWaitingForKey && !f.found ? "under" : "";
    case "secret":
      if (f.step === CeremonyStep.StepPIN && (f.shows === "pin" || f.shows === "both")) return f.lastTry ? "bar" : "under";
      if (f.step === CeremonyStep.StepPassword && f.shows === "password" && !f.sends) return "under";
      return "";
    case "edge":
      return f.step === CeremonyStep.StepNoMatch ? "foot" : "";
    case "blocked":
      return f.step === CeremonyStep.StepBlocked ? "foot" : "";
  }
  return "";
}

// blockedMeansOf: the sentence on a dialog's Blocked bar, by where the
// switch stands (ruled 2026-11-06, R8). Where the foot offers the recovery
// key, the lock screen's Blocked sentence with its way out, said as the
// dialog's last try says it (the vault is open already, so the recovery
// key proves it is you); elsewhere the meaning alone, since nothing on the
// screen is a way out to name.
export function blockedMeansOf(at: SwitchAt): string {
  return at === "foot" ? ceremonyCopy.blockedMeansProve : ceremonyCopy.blockedMeans;
}

// mergesPassword: whether a dialog's PIN form carries the vault's password
// beside the PIN (lib/pinform's merged). Only a proof by YubiKey on a vault
// whose password is on: a chosen password is never merged, and an
// enrolment's second half never, since the new YubiKey inherits the
// vault's switch and is wrapped from the kept K_P, so the core asks the new
// YubiKey's PIN alone there (keys.go BeginEnroll; ruled 2026-11-06: it drew
// a password field the core never asked for, whenever the reader had been
// seen empty between the halves).
export function mergesPassword(f: { entangled: boolean; way: Way; choose?: boolean; second: boolean }): boolean {
  return f.entangled && f.way === "token" && !f.choose && !f.second;
}

// enrolledAlready: an enrolment's second half waits for a YubiKey that
// already unlocks this vault to come out (ruled 2026-11-06, R1): the core
// read the opened card's keys before asking anything of it and found one
// of the vault's, so it names that unlock method (removeLabel) beside the
// note vault.duplicate_slot and carries on by itself with the next YubiKey
// inserted. The proving YubiKey's own swap carries no note.
export function enrolledAlready(c: { step: CeremonyStep; removeLabel?: string; error?: string } | null | undefined): boolean {
  return !!c && c.step === CeremonyStep.StepSwapKey && !!c.removeLabel && c.error === Code.CodeDuplicateSlot;
}

// ANOTHER_HELPS: the second half's refusals of the YubiKey inserted that
// another YubiKey could pass (keys.go anotherHelps): its PIN blocked, no
// free slot for a key (either firmware's words, Amendment A of FORMAT
// Revision 3), a key it cannot use, a key that does not prove itself, a
// key it cannot make (the owner's ruling 4 of 2026-12-07).
const ANOTHER_HELPS = new Set<string>([Code.CodeTokenPINBlocked, Code.CodeTokenFull, Code.CodeTokenFullFixed, Code.CodeTokenNotUsable, Code.CodeTokenProof, Code.CodeTokenCannotMake]);

// anotherAsked: Switch to a YubiKey… stands at such a refusal with its
// prompt of kind "another" (ruled 2026-11-07): Use another YubiKey answers
// it, Cancel ends the act. The step is the refusal's own (Blocked, or
// Failed), so a Failed with this prompt is not an end. A final Failed may
// still carry a stale prompt (a cancel at the new YubiKey's PIN, as every
// enrolment's does), which its code tells apart: it is never one of these.
export function anotherAsked(c: { kind: string; step: CeremonyStep | string; promptId?: string; error?: string } | null | undefined): boolean {
  if (!c || c.kind !== "toToken" || !c.promptId) return false;
  if (c.step !== CeremonyStep.StepBlocked && c.step !== CeremonyStep.StepFailed) return false;
  return ANOTHER_HELPS.has(c.error ?? "");
}

// keptAfterCancel: a cancelled Switch to a YubiKey… that made a key on the
// YubiKey (CeremonyState.generated) stays on its dialog, so that its end can
// say the key stays on the card (ruled 2026-11-07: every end after a key was
// made says so); every other cancelled ceremony is over the moment it says
// so, and its dialog closes.
export function keptAfterCancel(c: { kind: string; step: CeremonyStep | string; error?: string; generated?: boolean } | null | undefined): boolean {
  return !!c && c.kind === "toToken" && c.step === CeremonyStep.StepFailed && c.error === Code.CodeCancelled && !!c.generated;
}

// AddKind is an entry of Add an unlock method…'s Unlock method list.
export type AddKind = "token" | "password" | "recovery";

// addKinds: the entries the list holds (ruled 2026-11-06, R6). A
// standalone password never joins a vault with a YubiKey (DESIGN §5), so
// on such a vault the list has no Password, rather than a greyed one that
// cannot be pressed.
export function addKinds(hasHardware: boolean): AddKind[] {
  return hasHardware ? ["token", "recovery"] : ["token", "password", "recovery"];
}

// addKindFor: the choice the list keeps while the dialog stands: a Password
// chosen on a vault that has gained a YubiKey meanwhile falls back to the
// YubiKey.
export function addKindFor(kind: AddKind, hasHardware: boolean): AddKind {
  return addKinds(hasHardware).includes(kind) ? kind : "token";
}

// addOpensOn: the entry Add an unlock method… opens on (ruled 2026-11-29):
// the list's first, the YubiKey, never the kind chosen the last time; a
// command that presets a kind (Add a recovery key…, an end's next step)
// opens on that one, where the list holds it.
export function addOpensOn(hasHardware: boolean, preset?: AddKind): AddKind {
  const kinds = addKinds(hasHardware);
  return preset && kinds.includes(preset) ? preset : kinds[0];
}

// finishGreyed: the lock screen's Finish setting up… on a vault whose
// password is on, whose first unlock method the setup cannot write (ruled
// 2026-10-27): greyed with this reason as its title, and the accent passes
// to Unlock with recovery key. Both facts are known while Locked.
export function finishGreyed(st: { setupNeeded: boolean; entangled: boolean } | null | undefined): string | undefined {
  return st?.setupNeeded && st.entangled ? codeText(Code.CodeSetupPasswordOn) : undefined;
}
