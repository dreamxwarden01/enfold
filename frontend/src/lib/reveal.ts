// The recovery key's dialog, the part that decides (APP.md §6, ruled
// 2026-09-09: "None asks a second time"; direction 9, ruled 2026-10-18).
//
// The key is left by one of three ways — printed, saved to a text file the
// core writes, or written down — and each of them counts at once. There
// is no second confirmation for any of them: a user set on leaving is not
// stopped by one, the key can be shown again from the Vault page, and at
// the moment it is first shown the vault holds nothing yet.
//
// The readback (*Check what I wrote*) is optional and never a gate: two
// groups drawn at random, each ticked when its six digits match, and
// *I have written it down* stays pressable whatever it says — so nothing
// is asked twice.
//
// Keep mode is the same dialog for a new key Replace recovery keys… shows
// before it is the vault's (APP.md §13, ruled 2026-10-27, R-B): the ways
// count at once there too, with no second confirmation, since the act's
// own confirmation before its commit pairs every new key with the one it
// replaces. Its band goes on to the next key rather than closing, and
// Cancel is its one way out, which cancels the replacement.
import { FAST, GAP, LEAVE, SETTLE } from "./motion";
import { middlePath } from "./paths";
import { dialogCopy, footCopy, revealCopy } from "./strings";
import { plainDigits } from "./validate";

export interface Kept {
  // where the core wrote the text file, empty until it has
  savedTo: string;
  // *Print…* was pressed — nothing here reads a printer
  printed: boolean;
  wroteDown: boolean;
}

export function keptSomehow(k: Kept): boolean {
  return k.savedTo.trim() !== "" || k.printed || k.wroteDown;
}

export type Act = "print" | "save" | "wrote" | "done";

export interface BandButton {
  act: Act;
  label: string;
  accent: boolean;
}

// ways is the row under the digits (ruled 2026-10-18, the user's, after
// seeing the build: the band had held all three ways, equal and wide).
// The two ways that leave the machine stand with the digits they act on,
// at their own width: *Print…* the suggested one — the accent, with the
// document icon — until any way is taken, then both standard, worded
// again for whichever of them has already been done.
export function ways(k: Kept): BandButton[] {
  return [
    { act: "print", label: k.printed ? revealCopy.printAgain : revealCopy.print, accent: !keptSomehow(k) },
    { act: "save", label: k.savedTo.trim() ? revealCopy.saveAgain : revealCopy.save, accent: false },
  ];
}

// band is the dialog's foot: one button. *I have written it down*,
// standard, until any way is taken — a print, a save the core
// acknowledged, or its own press — and *Done*, the accent, from then on,
// which closes with one click. One accent at a time: the row's until a way
// is taken, the band's after. The button itself says that a way was taken
// (ruled 2026-12-10, in the real window, the owner's own idea: the three
// accent bars in the body went), by the play below; band is what it ends
// as.
export function band(k: Kept): BandButton {
  return keptSomehow(k) ? { act: "done", label: revealCopy.done, accent: true } : { act: "wrote", label: revealCopy.wroteDown, accent: false };
}

// ---- The band's play (ruled 2026-12-10, in the real window) ---------------
//
// No bars on this screen: when a way is taken the band's one button carries
// the confirmation. Its label fades out (LEAVE), a tick in a circle fades in
// at its centre in the accent's ink (FAST), stands for the one deliberate
// pause (SETTLE), and goes (FAST) as the next state arrives a GAP later
// (FAST): Done, the accent button, which closes with one click as before.
// Keep mode's act button plays the same, into Next recovery key or
// Continue. While it plays the button takes no press, so a double click on
// I have written it down never closes the dialog; its width and height
// never change and the focus stays on it. A way taken when the next state
// already stands plays nothing. Under reduced motion the label changes at
// once.
//
//   from   trigger                                   plays   ends as
//   ask    I have written it down pressed            yes     done
//   ask    a save the core acknowledged              yes     done
//   ask    Print… pressed (its dialog gone)          yes     done
//   done   any way taken again                       no      done
//   any    reduced motion                            no      done, at once
export type BandStage = "ask" | "leave" | "tick" | "hold" | "clear" | "arrive" | "done";

// BAND_STEPS: each stage of the play and how long it stands, in order; the
// stage after the last is done. 760 ms in all.
export const BAND_STEPS: readonly (readonly [BandStage, number])[] = [
  ["leave", LEAVE], // the label fades out
  ["tick", FAST], // the tick fades in
  ["hold", SETTLE], // the one deliberate pause
  ["clear", GAP], // the tick starts to go; what arrives waits for it
  ["arrive", FAST], // the next state fades in
];

export const BAND_PLAY_MS = BAND_STEPS.reduce((t, [, ms]) => t + ms, 0);

// bandPlays: a way taken plays the band once, from ask; never once the
// next state stands, and never under reduced motion, where the stage is
// done at once.
export function bandPlays(stage: BandStage, kept: boolean, reduced: boolean): "play" | "jump" | "stay" {
  if (!kept || stage !== "ask") return "stay";
  return reduced ? "jump" : "play";
}

// bandStageAt is the stage `ms` after a play began.
export function bandStageAt(ms: number): BandStage {
  let t = 0;
  for (const [stage, len] of BAND_STEPS) {
    t += len;
    if (ms < t) return stage;
  }
  return "done";
}

// bandTakes: whether a press counts. The button stands as it was before the
// play or as it ends, and takes no press in between. `clicks` is the
// press's click count (a MouseEvent's detail: 1 for a click, 2 for the
// second click of a double click, 0 for a key): the second click of a
// double click never counts, whatever the stage. Under reduced motion
// there is no play to take it, the next state standing at once, so without
// this a double click on I have written it down would close the dialog
// (found by review 2026-12-10; the ruling of that day says it must not).
export function bandTakes(stage: BandStage, clicks = 0): boolean {
  return (stage === "ask" || stage === "done") && clicks <= 1;
}

// bandShows: which of the button's three faces is drawn at a stage (the
// label, the tick, the next state), and whether it wears the accent, which
// arrives with the next state. Narrator hears the name, once: the label's
// until the next state arrives, then the next state's.
export interface BandFace {
  label: boolean;
  tick: boolean;
  next: boolean;
  accent: boolean;
  named: "label" | "next";
}

export function bandShows(stage: BandStage): BandFace {
  const next = stage === "arrive" || stage === "done";
  return { label: stage === "ask", tick: stage === "tick" || stage === "hold", next, accent: next, named: next ? "next" : "label" };
}

// The quiet line under the ways (ruled 2026-12-10): the text file's caution
// before a save, and after one where the file went with the same caution,
// in its place; a print and written down change nothing there. A long path
// is cut in the middle, as the house cuts a path (lib/paths middlePath),
// so the line keeps to two lines at the dialog's measure; the whole path is
// its title.
export const SAVED_PATH_MAX = 60;

export function quietLine(savedTo: string): { text: string; title: string } {
  const p = savedTo.trim();
  if (!p) return { text: revealCopy.textFileHint, title: "" };
  const shown = middlePath(p, SAVED_PATH_MAX);
  return { text: revealCopy.savedHint(shown), title: shown === p ? "" : p };
}

// ---- Keep mode ------------------------------------------------------------

export type KeepAct = Act | "next" | "stay" | "cancel";

export interface KeepButton {
  act: KeepAct;
  label: string;
  accent: boolean;
  // Stay unlocked is a subtle button, as the status bar's is.
  subtle?: boolean;
}

// keepBand is keep mode's foot, in the band's order: the act, any other way
// on, the way out. Before any way is taken, I have written it down
// (standard) and Cancel; once one is, Next recovery key (the accent), or
// Continue for the last, and Cancel. Each way counts at once, I have
// written it down included. A key that could not be shown (its one-time
// link failed, or the handle is no longer held) leaves Cancel alone: any
// other button would answer that a key the user never saw was kept, and a
// key never kept must never become the vault's. Stay unlocked stands in the
// idle deadline's last minute (lib/foot.ts staysUnlocked), since the dialog
// stands over the status bar that offers it, and keeping a key by hand is
// minutes without input.
export function keepBand(k: Kept, o: { last: boolean; gone: boolean; stay: boolean }): KeepButton[] {
  const cancel: KeepButton = { act: "cancel", label: dialogCopy.cancel, accent: false };
  if (o.gone) return [cancel];
  const act: KeepButton = keptSomehow(k)
    ? { act: "next", label: o.last ? revealCopy.continue : revealCopy.next, accent: true }
    : { act: "wrote", label: revealCopy.wroteDown, accent: false };
  return o.stay ? [act, { act: "stay", label: footCopy.stayUnlocked, accent: false, subtle: true }, cancel] : [act, cancel];
}

// keepTitle is keep mode's title: which of the new keys this is, and one
// key in the singular.
export function keepTitle(index: number, count: number): string {
  return revealCopy.titleKeep(index, count);
}

// The key is eight groups of six digits (FORMAT.md §18.4).
export const GROUPS = 8;
export const GROUP_LEN = 6;

// pickGroups draws the readback's two groups, distinct, once per dialog:
// zero-based indices, in the order they stand on the sheet. random is
// Math.random's shape, injected so a test can name the draw.
export function pickGroups(random: () => number = Math.random, count = GROUPS): [number, number] {
  const draw = (n: number) => Math.min(n - 1, Math.floor(random() * n));
  const a = draw(count);
  // The second is drawn from the others, so the two are never the same.
  let b = draw(count - 1);
  if (b >= a) b++;
  return a < b ? [a, b] : [b, a];
}

// digitsOnly keeps what a readback field may hold: digits, at most a
// group's six. A paste of "123 456" is "123456", and a fullwidth digit is
// the digit it is (ruled 2026-12-12; lib/validate plainDigits).
export function digitsOnly(s: string, max = GROUP_LEN): string {
  return plainDigits(s).replace(/\D/g, "").slice(0, max);
}

export type Mark = "" | "tick" | "bad";

// readbackMark judges one field against its group: nothing until six
// digits are typed, then the tick or the danger underline. The digits
// are compared here, in the page's memory, and go nowhere else.
export function readbackMark(typed: string, group: string): Mark {
  if (typed.length < GROUP_LEN) return "";
  return typed === group ? "tick" : "bad";
}
