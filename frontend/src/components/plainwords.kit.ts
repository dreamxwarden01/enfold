// What each of the plain-words ruling's 20 surfaces shows, state by state
// (the plain-words ruling, 2026-11-29; judge.md, "Every surface, before and
// after"), for the tests of its ten rules: plainwords.budget.test.ts (rules
// 1, 3, 7, 8, 9 and 10), plainwords.hidden.test.ts (rule 2) and
// plainwords.rules.test.ts (rules 4, 5 and 6). Written by the build's test
// step, apart from the builders, so that it checks what they built.
//
// Two ways to see a surface, and every line says which it took:
//
// - The render: the component itself, rendered by svelte/server with its
//   props and the store set as the state has them, and read from the HTML
//   it gives back. The house's component tests read components as source
//   and mount none (rekey.components.test.ts); a server render runs in the
//   test runner's node environment with no new package and draws the very
//   markup the window draws, less what effects and presses add.
// - The pickers: where the render cannot reach a state (a dialog the Vault
//   page holds in its own state, a tick or an answer the user gives, the
//   digits a reveal fetches, the foot band a ceremony draws by an effect),
//   the strings and pickers the component calls, with the arguments it
//   passes. Each such line carries its wire, the expression the
//   component's markup must hold outside any InfoTip and any title
//   attribute, so a component that drops the line, or moves it into a tip,
//   fails as a rendered one would (plainwords.hidden.test.ts).
//
// Open is what stands without a press: the rendered text less every
// InfoTip (its glyph, its role-tooltip paragraph and its flyout), every title
// attribute, everything aria-hidden or inert, the half of a pending label
// that is off, and the panel's words said aloud only; a field's
// placeholder counts, as the inventory counted it, and of a select only
// the chosen option.
import { render } from "svelte/server";
import { CeremonyStep, Code, VaultState } from "../lib/api";
import type { CeremonyState, SlotView, VaultStatus } from "../lib/api";
import { store } from "../lib/state.svelte";
import type { FollowUp } from "../lib/rekey";
import { backupPossible, cautiousLineOf, firstKeyAlone, lastProtector, passwordAlone, primaryOf, questionOf, retireBar } from "../lib/rekey";
import { addKinds, addOpensOn, madeKeyShown } from "../lib/lockscreen";
import { band, keepBand, keepTitle, quietLine, ways } from "../lib/reveal";
import { ENTANGLE_DEFAULT, nextLine as firstNext, tickHint } from "../lib/firstwayin";
import { PASSWORD_RULE } from "../lib/validate";
import { date, dateTime } from "../lib/format";
import { ceremonyCopy, codeText, commandCopy, dialogCopy, firstMethodCopy, importCopy, lockCopy, retriesText, revealCopy, stepText, switchCopy, technicalCopy, vaultCopy } from "../lib/strings";
import SwitchDialog from "./SwitchDialog.svelte";
import ReplaceDialog from "./ReplaceDialog.svelte";
import EntangledDialog from "./EntangledDialog.svelte";
import KeysPage from "./KeysPage.svelte";
import CeremonyPanel from "./CeremonyPanel.svelte";

// The counter of judge_count.py, ported exactly: a "|" is a space, and a
// word is a whitespace-separated token holding a letter or a digit.
export function wc(s: string): number {
  return s
    .replace(/\|/g, " ")
    .split(/\s+/)
    .filter((t) => t !== "" && /[\p{L}\p{N}]/u.test(t)).length;
}

// Sentences: runs ended by . ? ! or … before a space and a capital, or the
// end ("Replace recovery keys… replaces" is one sentence: an ellipsis ends
// one only before a capital that starts the next).
export function sentences(s: string): number {
  return s
    .trim()
    .split(/(?<=[.?!])\s+(?=[A-Z0-9“"])|(?<=…)\s+(?=[A-Z][a-z]+ (?!recovery|backup|archive))/)
    .filter((x) => x.trim() !== "").length;
}

// ---------------------------------------------------------------- HTML

export interface El {
  tag: string;
  attrs: Record<string, string>;
  kids: Node[];
}
export type Node = El | string;

const VOID = new Set(["area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "source", "track", "wbr"]);

function decode(s: string): string {
  return s
    .replace(/&#(\d+);/g, (_, d) => String.fromCodePoint(Number(d)))
    .replace(/&#x([0-9a-f]+);/gi, (_, h) => String.fromCodePoint(parseInt(h, 16)))
    .replace(/&nbsp;/g, " ")
    .replace(/&quot;/g, '"')
    .replace(/&#39;|&apos;/g, "'")
    .replace(/&lt;/g, "<")
    .replace(/&gt;/g, ">")
    .replace(/&amp;/g, "&");
}

// A parser for the server render's markup, which is well formed.
export function parse(html: string): El {
  const root: El = { tag: "#root", attrs: {}, kids: [] };
  const stack: El[] = [root];
  const re = /<!--[\s\S]*?-->|<\/([a-zA-Z][\w-]*)\s*>|<([a-zA-Z][\w-]*)((?:\s+[^\s=>/]+(?:\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+))?)*)\s*(\/?)>|[^<]+/g;
  for (const m of html.matchAll(re)) {
    const top = stack[stack.length - 1];
    if (m[0].startsWith("<!--")) continue;
    if (m[1]) {
      const at = stack.map((e) => e.tag).lastIndexOf(m[1].toLowerCase());
      if (at > 0) stack.length = at;
      continue;
    }
    if (m[2]) {
      const attrs: Record<string, string> = {};
      for (const a of (m[3] ?? "").matchAll(/([^\s=>/]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+)))?/g)) {
        attrs[a[1].toLowerCase()] = decode(a[2] ?? a[3] ?? a[4] ?? "");
      }
      const el: El = { tag: m[2].toLowerCase(), attrs, kids: [] };
      top.kids.push(el);
      if (!m[4] && !VOID.has(el.tag)) stack.push(el);
      continue;
    }
    top.kids.push(decode(m[0]));
  }
  return root;
}

export function classes(e: El): string[] {
  return (e.attrs.class ?? "").split(/\s+/).filter(Boolean);
}

export function all(e: El, pick: (x: El) => boolean, out: El[] = []): El[] {
  for (const k of e.kids) {
    if (typeof k === "string") continue;
    if (pick(k)) out.push(k);
    all(k, pick, out);
  }
  return out;
}

function hidden(e: El): boolean {
  const c = classes(e);
  return (
    c.includes("itip") ||
    c.includes("said-aloud") ||
    c.includes("off") ||
    "inert" in e.attrs ||
    e.attrs["aria-hidden"] === "true" ||
    ["svg", "style", "script", "template"].includes(e.tag)
  );
}

// The open words of an element, every element's edge a word's edge (the
// render writes "Yes, or I am not sure" and its second line in two spans
// with nothing between them). skip leaves out what a role does not hold.
export function openText(e: El, skip: (x: El) => boolean = () => false): string {
  const out: string[] = [];
  const walk = (n: Node) => {
    if (typeof n === "string") {
      out.push(n);
      return;
    }
    if (hidden(n) || skip(n)) return;
    if (n.tag === "input" || n.tag === "textarea") {
      if (n.attrs.placeholder) out.push(` ${n.attrs.placeholder} `);
      return;
    }
    if (n.tag === "select") {
      const opts = all(n, (x) => x.tag === "option");
      const chosen = opts.find((o) => "selected" in o.attrs) ?? opts[0];
      if (chosen) out.push(` ${openText(chosen)} `);
      return;
    }
    out.push(" ");
    for (const k of n.kids) walk(k);
    out.push(" ");
  };
  walk(e);
  return out
    .join("")
    .replace(/\s+/g, " ")
    .replace(/ ([.,:;)])/g, "$1")
    .replace(/\( /g, "(")
    .trim();
}

// ---------------------------------------------------------------- the seen

export type Kind = "dialog" | "done" | "page";
export type Role = "title" | "body" | "bar" | "second" | "cautious" | "next" | "hint" | "note" | "row" | "label" | "button" | "fact" | "error" | "tick" | "other";

// An open line: its role, its words, and where it came from. A render's
// line has no wire; a picker's names the component and the expression in
// its markup that draws it (or that the picker's words reach it through).
export interface Line {
  role: Role;
  text: string;
  wire?: [string, string];
}

export interface Tip {
  name: string;
  text: string;
  // control: what it follows (rule 7: at most 1 per control).
  control: string;
}

export interface Seen {
  surface: string;
  state: string;
  kind: Kind;
  // The state judge.md counts, the surface's heaviest.
  counted: boolean;
  // Rule 10's allowance: the questions, and the field groups beside them
  // (each named where the surface is built).
  questions: number;
  groups: number;
  // What the render drew, open; "" where nothing was rendered.
  rendered: string;
  // The lines by role: the render's (no wire) and the pickers' (wired);
  // a picker's line stands on the surface beside what was rendered.
  lines: Line[];
  tips: Tip[];
  greyed: string[];
  whys: string[];
  // Each option group's second lines ("" where an option has none).
  options: string[][];
  // A page's cards: each one's name and the meta line under it.
  cards: [string, string][];
}

// Every open word of a surface, in the order it stands: the render, then
// the lines the pickers add.
export function openOf(s: Seen): string {
  return [s.rendered, ...s.lines.filter((l) => l.wire).map((l) => l.text)].filter(Boolean).join(" ");
}

function seen(o: Partial<Seen> & Pick<Seen, "surface" | "state" | "kind">): Seen {
  return { counted: false, questions: 0, groups: 0, rendered: "", lines: [], tips: [], greyed: [], whys: [], options: [], cards: [], ...o };
}

// ---------------------------------------------------------------- reading a render

// The paragraph behind an 'i', by its name and what it follows: a name is
// not unique (three tips are About re-keying), so the control tells them
// apart, as the components pass them.
function tipFor(name: string, control: string): string {
  if (name === dialogCopy.backupInfoName) return dialogCopy.backupInfo;
  if (name === dialogCopy.replaceRecoveryKeys.whenInfoName && control.includes("recovery key")) return control.includes("the old one stops") ? dialogCopy.replaceRecoveryKeys.whenInfoOne : dialogCopy.replaceRecoveryKeys.whenInfo;
  if (name === vaultCopy.passwordInfoName) return vaultCopy.passwordInfo;
  if (name === vaultCopy.backupsInfoName) return vaultCopy.backupsInfo;
  if (name === dialogCopy.rekeyInfoName) {
    if (control.includes(dialogCopy.rekeyVault.body)) return dialogCopy.rekeyVault.whenInfo;
    if (control.includes("this recovery key?")) return dialogCopy.rekeyInfoRecovery;
    return dialogCopy.rekeyInfo;
  }
  return "";
}

// Reads a render into its Seen: the open text, the roles its markup marks
// (a title, a bar, a question's second lines, a hint, a Next line, the
// body), each 'i' with the control it follows, the titles of greyed
// commands, a page's row lines.
function readRender(markup: string, s: Seen): Seen {
  const root = parse(markup);
  s.rendered = openText(root);
  const lines: Line[] = [];
  const isControl = (e: El) => e.tag === "label" || e.tag === "button" || classes(e).includes("hint") || classes(e).includes("sw-cap");
  for (const h of all(root, (e) => e.tag === "h2" || (e.tag === "h3" && classes(e).includes("t-section")))) lines.push({ role: "title", text: openText(h) });
  for (const b of all(root, (e) => classes(e).includes("bar"))) lines.push({ role: "bar", text: openText(b, isControl) });
  for (const f of all(root, (e) => e.tag === "fieldset")) {
    const seconds = all(f, (e) => e.tag === "label").map((l) => {
      const sm = all(l, (e) => e.tag === "small")[0];
      return sm ? openText(sm) : "";
    });
    s.options.push(seconds);
    const isRekey = all(f, (e) => e.tag === "input" && e.attrs.value === "rekey").length > 0;
    seconds.forEach((t, i) => t && lines.push({ role: isRekey && i === 0 ? "cautious" : "second", text: t }));
  }
  for (const h of all(root, (e) => classes(e).includes("hint") || classes(e).includes("sw-cap"))) lines.push({ role: "hint", text: openText(h) });
  for (const p of all(root, (e) => e.tag === "p")) {
    const t = openText(p);
    if (t.startsWith("Next:")) lines.push({ role: "next", text: t });
  }
  const body = all(root, (e) => classes(e).includes("dialog-body"))[0];
  if (body) {
    const first = body.kids.find((k): k is El => typeof k !== "string" && k.tag === "p");
    if (first && !openText(first).startsWith("Next:")) lines.push({ role: "body", text: openText(first) });
  }
  for (const r of all(root, (e) => classes(e).includes("setrow") || classes(e).includes("slot"))) {
    const lab = all(r, (e) => classes(e).includes("lab") || classes(e).includes("body"))[0];
    const line = lab && all(lab, (e) => e.tag === "span" && !classes(e).includes("itip") && (classes(e).length === 0 || classes(e).includes("meta")))[0];
    if (line && !all(line, (e) => classes(e).includes("itip")).length) lines.push({ role: "row", text: openText(line) });
  }
  for (const c of all(root, (e) => e.tag === "li" && classes(e).includes("slot"))) {
    const b = all(c, (e) => e.tag === "b")[0];
    const m = all(c, (e) => classes(e).includes("meta"))[0];
    if (b && m) s.cards.push([openText(b), openText(m)]);
  }
  for (const b of all(root, (e) => e.tag === "button" && "disabled" in e.attrs && !!e.attrs.title && !classes(e).includes("itip-b"))) s.greyed.push(b.attrs.title);
  const walkTips = (e: El) => {
    e.kids.forEach((k, i) => {
      if (typeof k === "string") return;
      if (classes(k).includes("itip")) {
        const btn = all(k, (x) => classes(x).includes("itip-b"))[0];
        const name = btn?.attrs["aria-label"] ?? "";
        let prev = "";
        for (let j = i - 1; j >= 0 && !prev.trim(); j--) prev = typeof e.kids[j] === "string" ? (e.kids[j] as string) : openText(e.kids[j] as El);
        s.tips.push({ name, text: tipFor(name, prev.trim()), control: prev.trim() });
      } else walkTips(k);
    });
  };
  walkTips(root);
  s.lines = [...lines, ...s.lines];
  return s;
}

// ---------------------------------------------------------------- fixtures

const DAY = 86400_000;
export const NOW = Date.UTC(2026, 11, 4, 12);

export function slot(recipientId: string, type: string, label: string, recoveryId = "", removable = true): SlotView {
  return { recipientId, type, label, createdAt: Math.floor((NOW - 30 * DAY) / 1000), recoveryId, removable } as SlotView;
}

function status(o: Partial<VaultStatus> = {}): VaultStatus {
  return {
    seq: 1,
    state: VaultState.StateUnlocked,
    path: "C:/Users/me/AppData/Local/Enfold/vault.eks",
    displayName: "Personal vault",
    lastUnlockedAt: NOW,
    locksAt: 0,
    absoluteAt: 0,
    idleEffectiveMinutes: 10,
    absoluteEffectiveMinutes: 60,
    modifiedAt: Math.floor((NOW - DAY) / 1000),
    entangled: false,
    vaultFileSize: 4096,
    tampered: false,
    warnings: [],
    ops: [],
    openArchives: 0,
    opened: [],
    hasPasswordSlot: false,
    hasHardwareSlot: false,
    pendingTouch: false,
    setupNeeded: false,
    defaultPath: "",
    missingPath: "",
    keptElsewhere: false,
    retiredCopies: 0,
    retiredPath: "",
    damaged: false,
    damagedCopyPath: "",
    retireOwed: false,
    ...o,
  } as VaultStatus;
}

// The store as a state has it: every field a surface reads is set, so no
// state leaks into the next.
export function setStore(o: { slots: SlotView[]; st?: Partial<VaultStatus>; on?: boolean; canEnable?: boolean; reason?: string; switchReason?: string; archives?: number; backup?: boolean }): void {
  const hasHardware = o.slots.some((s) => s.type === "hardware");
  const hasPassword = o.slots.some((s) => s.type === "password");
  store.status = status({ hasHardwareSlot: hasHardware, hasPasswordSlot: hasPassword, entangled: !!o.on, ...o.st });
  store.slots = o.slots;
  store.entangled = { on: !!o.on, canEnable: o.canEnable ?? true, reason: o.reason as Code | undefined, hasHardware, hasStandalone: hasPassword, canSwitch: hasPassword, switchReason: o.switchReason as Code | undefined };
  store.settings = { idleMinutes: 10, absoluteMinutes: 60, timeoutsAdjustable: true, displayName: "Personal vault" } as never;
  store.lastExportAt = 0;
  store.now = NOW;
  store.backup = o.backup === false ? null : { at: 0, archives: o.archives ?? 3, missing: 0, rekeyed: 0, vaultRekeyed: false, keysReplaced: false };
  store.ceremony = null;
  store.lastAct = null;
  store.chain = null;
  store.replaceNotice = null;
}

export const Y1 = slot("y1", "hardware", "YubiKey 5C");
export const Y2 = slot("y2", "hardware", "Spare YubiKey");
export const P1 = slot("p1", "password", "Password");
export const P2 = slot("p2", "password", "Second password");
const IDS = ["40E7-56A3", "568A-007D", "9C1B-33E0"];
export const R = (n: number): SlotView[] => Array.from({ length: n }, (_, i) => slot(`r${i}`, "recovery", i === 0 ? "Recovery key" : `${i + 1}`, IDS[i]));

const noop = () => {};
const later = async () => "";

export function html(component: unknown, props: Record<string, unknown>): string {
  return render(component as never, { props } as never).body;
}

// ---------------------------------------------------------------- the Vault page's forms (pickers)

const K = "KeysPage";
const CANCEL: Line = { role: "button", text: dialogCopy.cancel, wire: [K, "{dialogCopy.cancel}"] };

// The backup tick and its hint, as BackupChoice draws them (the hint by
// lastExportAt, none recorded in every state counted here).
function tickLines(): Line[] {
  return [
    { role: "tick", text: dialogCopy.backupAfter.tick, wire: ["BackupChoice", "{dialogCopy.backupAfter.tick}</label>"] },
    { role: "hint", text: dialogCopy.backupAfter.lastNone, wire: ["BackupChoice", "dialogCopy.backupAfter.lastNone"] },
  ];
}

// A re-key question, as RekeyQuestion draws it.
function questionLines(q: { legend: string; rekey: string; keep: string }, line: string, lineWire: [string, string]): Line[] {
  return [
    { role: "label", text: q.legend, wire: ["RekeyQuestion", '<span id="{name}-legend">{legend}</span>'] },
    { role: "label", text: q.rekey, wire: ["RekeyQuestion", "<span>{rekey}</span><small>{line}</small>"] },
    { role: "cautious", text: line, wire: lineWire },
    { role: "label", text: q.keep, wire: ["RekeyQuestion", "<span>{keep}</span>"] },
    { role: "second", text: dialogCopy.rekeyQuestion.keeps, wire: ["RekeyQuestion", "<small>{dialogCopy.rekeyQuestion.keeps}</small>"] },
  ];
}

// The removal form, as KeysPage draws it for `target` among `slots` (its
// {#if removing} block): the title, the body, the bar where no YubiKey or
// password stays, the question with its 'i', the tick with its 'i', the
// primary and Cancel. Its allowance: one question and the tick.
function removal(surface: string, state: string, slots: SlotView[], target: SlotView, o: { on: boolean; retired: number; ticked: boolean; counted?: boolean }): Seen {
  setStore({ slots, on: o.on, st: { retiredCopies: o.retired } });
  const q = questionOf("remove", target.type);
  const last = lastProtector(slots, target);
  const recoveryKeys = slots.filter((x) => x.type === "recovery").length;
  const line = cautiousLineOf({ act: "remove", type: target.type, passwordOn: o.on, recoveryLeft: recoveryKeys - (target.type === "recovery" ? 1 : 0), leavesSetup: last });
  const lines: Line[] = [
    { role: "title", text: dialogCopy.removeUnlockMethod.title(target.label, undefined), wire: [K, "<Dialog title={dialogCopy.removeUnlockMethod.title(target.label, removeAdded(target))}"] },
    { role: "body", text: dialogCopy.removeUnlockMethod.body(target.label, target.type, o.retired, target.recoveryId ?? ""), wire: [K, '<p>{dialogCopy.removeUnlockMethod.body(target.label, target.type, st?.retiredCopies ?? 0, target.recoveryId ?? "")}</p>'] },
  ];
  if (last) lines.push({ role: "bar", text: dialogCopy.removeUnlockMethod.lastProtector, wire: [K, '<div class="bar attention"><svg class="i" aria-hidden="true"><use href="#i-warn" /></svg><span>{dialogCopy.removeUnlockMethod.lastProtector}</span></div>'] });
  lines.push(
    ...questionLines(q, line, [K, 'line={cautiousLineOf({ act: "remove", type: target.type, passwordOn: !!ent?.on, recoveryLeft: recoveryKeys - (target.type === "recovery" ? 1 : 0), leavesSetup: last })}']),
    ...tickLines(),
    { role: "button", text: primaryOf("remove", true, o.ticked), wire: [K, '{primaryOf("remove", removeAnswer === "rekey", removeTicked)}'] },
    CANCEL,
  );
  const s = seen({ surface, state, kind: "dialog", counted: !!o.counted, questions: 1, groups: 1, lines });
  s.options = [[line, dialogCopy.rekeyQuestion.keeps]];
  s.tips = [
    { name: dialogCopy.rekeyInfoName, text: target.type === "recovery" ? dialogCopy.rekeyInfoRecovery : dialogCopy.rekeyInfo, control: q.legend },
    { name: dialogCopy.backupInfoName, text: dialogCopy.backupInfo, control: dialogCopy.backupAfter.tick },
  ];
  return s;
}

// Re-key the vault? (KeysPage's {#if rotating} block). No question; the
// tick is its one field group.
function rekeyVault(ticked: boolean): Seen {
  setStore({ slots: [Y1, ...R(2)], on: true });
  return seen({
    surface: "rekey-vault",
    state: ticked ? "Export a backup afterwards ticked" : "Export a backup afterwards unticked (the default)",
    kind: "dialog",
    counted: ticked,
    groups: 1,
    lines: [
      { role: "title", text: dialogCopy.rekeyVault.title, wire: [K, "<Dialog title={dialogCopy.rekeyVault.title}"] },
      { role: "body", text: dialogCopy.rekeyVault.body, wire: [K, "<p>{dialogCopy.rekeyVault.body}</p>"] },
      ...tickLines(),
      { role: "next", text: dialogCopy.rekeyVault.next(true), wire: [K, "<p>{dialogCopy.rekeyVault.next(!!st?.hasHardwareSlot)}</p>"] },
      { role: "button", text: primaryOf("rotate", true, ticked), wire: [K, '{primaryOf("rotate", true, rotateBackup)}'] },
      CANCEL,
    ],
    tips: [
      { name: dialogCopy.rekeyVault.whenInfoName, text: dialogCopy.rekeyVault.whenInfo, control: dialogCopy.rekeyVault.body },
      { name: dialogCopy.backupInfoName, text: dialogCopy.backupInfo, control: dialogCopy.backupAfter.tick },
    ],
  });
}

// Add an unlock method (KeysPage's {#if adding} block), the kind chosen.
// The select is its field group; the name field another where drawn.
function addMethod(state: string, slots: SlotView[], kind: "token" | "password" | "recovery", on: boolean, counted = false): Seen {
  setStore({ slots, on });
  const st = store.status!;
  const points = kind === "token" && st.hasPasswordSlot;
  const alone = passwordAlone(kind, slots);
  const proof = st.hasHardwareSlot ? "yubikey" : st.hasPasswordSlot ? "password" : "recovery";
  const AU = dialogCopy.addUnlockMethod;
  const lines: Line[] = [
    { role: "title", text: AU.title, wire: [K, "<Dialog title={dialogCopy.addUnlockMethod.title}"] },
    { role: "label", text: AU.kind, wire: [K, '<label for="ak-kind">{dialogCopy.addUnlockMethod.kind}</label>'] },
    { role: "label", text: AU[kind], wire: [K, "{dialogCopy.addUnlockMethod[k]}</option>"] },
  ];
  if (points) lines.push({ role: "note", text: AU.switchNote, wire: [K, "<p>{dialogCopy.addUnlockMethod.switchNote}</p>"] });
  else if (kind === "password") {
    if (alone) {
      lines.push({ role: "bar", text: AU.aloneBar, wire: [K, "<span>{dialogCopy.addUnlockMethod.aloneBar}</span>"] });
      if (on) lines.push({ role: "note", text: AU.aloneOff, wire: [K, "{#if ent?.on}<p>{dialogCopy.addUnlockMethod.aloneOff}</p>{/if}"] });
    }
  } else {
    lines.push(
      { role: "label", text: kind === "token" ? AU.nameKey : AU.nameRecovery, wire: [K, "{addKind === \"token\" ? dialogCopy.addUnlockMethod.nameKey : dialogCopy.addUnlockMethod.nameRecovery}</label>"] },
      { role: "hint", text: AU.optional, wire: [K, '<span class="hint">{dialogCopy.addUnlockMethod.optional}</span>'] },
      { role: "label", text: kind === "token" ? AU.keyPlaceholder : AU.recoveryPlaceholder, wire: [K, 'placeholder={addKind === "token" ? dialogCopy.addUnlockMethod.keyPlaceholder : dialogCopy.addUnlockMethod.recoveryPlaceholder}'] },
    );
    if (kind === "token" && on) lines.push({ role: "note", text: AU.inherits, wire: [K, "<p>{dialogCopy.addUnlockMethod.inherits}</p>"] });
    // The first YubiKey of a vault whose switch is off (ruled 2026-12-10).
    else if (firstKeyAlone(kind, { on, canEnable: true, hasHardware: st.hasHardwareSlot, hasStandalone: st.hasPasswordSlot }))
      lines.push({ role: "note", text: AU.noPassword, wire: [K, "<p>{dialogCopy.addUnlockMethod.noPassword}</p>"] });
  }
  if (!points) lines.push({ role: "next", text: AU.next(kind, proof), wire: [K, "{#if !addPoints}<p>{dialogCopy.addUnlockMethod.next(addKind, addProof)}</p>{/if}"] });
  lines.push(points ? { role: "button", text: commandCopy.switchToYubiKey, wire: [K, 'openSwitch(""); }}>{commandCopy.switchToYubiKey}</button>'] } : { role: "button", text: AU.primary, wire: [K, "{dialogCopy.addUnlockMethod.primary}</button>"] }, CANCEL);
  const named = !points && kind !== "password";
  return seen({ surface: "add-method", state, kind: "dialog", counted, groups: named ? 1 : 0, lines });
}

// ---------------------------------------------------------------- the Done views

let seq = 1;
function cer(o: Partial<CeremonyState>): CeremonyState {
  return {
    seq: seq++,
    kind: "remove",
    step: CeremonyStep.StepDone,
    choose: false,
    retries: 0,
    retriesKnown: false,
    verified: true,
    readerCount: 0,
    n: 0,
    pinAsked: false,
    archives: 0,
    rekey: true,
    backedUp: false,
    keepIndex: 0,
    keepCount: 0,
    ...o,
  } as CeremonyState;
}

// The Next line's command, as KeysPage's followLabel names it.
function followLabel(f: FollowUp): string {
  return f.act === "add" ? commandCopy.addUnlockMethod : f.act === "change" ? vaultCopy.change : commandCopy.replaceRecoveryKeys;
}

// A Done view: the panel rendered with the ceremony as it ended and the
// end's next step as KeysPage passes it (store.followUp, its Next line by
// key), and the foot band, which the panel hands its dialog by an effect,
// from lib/lockscreen.ts dialogFoot's end ("close", the next step's
// command first where there is one).
function doneView(surface: string, state: string, c: CeremonyState, last: { act: "remove" | "toToken" | "replace"; type?: string; rekey?: boolean; keepPassword?: boolean }, slots: SlotView[], counted = false): Seen {
  setStore({ slots, on: !!c.after?.entangled });
  store.ceremony = c;
  store.noteAct({ act: last.act, type: last.type, rekey: !!last.rekey, keepPassword: last.keepPassword, fromFollow: false });
  if (last.rekey) store.chain = { id: 1, replaced: c.kind === "replace" ? [...(c.newIds ?? [])] : [], changed: false };
  const f = store.followUp;
  const follow = f ? { text: ceremonyCopy.nextLine[f.key] ?? f.text, label: followLabel(f), onpress: noop } : undefined;
  const s = readRender(html(CeremonyPanel, { c, onclose: noop, follow, onexport: noop }), seen({ surface, state, kind: "done", counted }));
  const r = retireBar(c);
  if (r) s.whys.push(r.why);
  if (follow) s.lines.push({ role: "button", text: follow.label, wire: ["CeremonyPanel", "{follow.label}</button>"] });
  s.lines.push({ role: "button", text: dialogCopy.close, wire: ["CeremonyPanel", "{dialogCopy.close}</button>"] });
  return s;
}

// ---------------------------------------------------------------- the surfaces

export function surfaces(): Seen[] {
  const out: Seen[] = [];

  // switch: Switch to a YubiKey?, rendered. Its allowance: two questions
  // (the password's and Turn on's), the name field and the bar's tick.
  {
    const st = (state: string, n: number, retired: number, counted = false) => {
      setStore({ slots: [P1, ...R(n)], st: { retiredCopies: retired } });
      return readRender(html(SwitchDialog, { recoveryKeys: n, retired, onclose: noop, onstart: noop }), seen({ surface: "switch", state, kind: "dialog", counted, questions: 2, groups: 2 }));
    };
    const base = st("the vault's password kept, 2 recovery keys, 2 replaced copies", 2, 2, true);
    out.push(base, st("1 recovery key", 1, 2), st("No replaced copies", 2, 0));
    // Choose a new password is the form's own answer: the two lines it
    // changes come from the pickers the form calls, the rest is the render.
    const keep = cautiousLineOf({ act: "toToken", passwordOn: true, recoveryLeft: 2, keepPassword: true });
    const fresh = cautiousLineOf({ act: "toToken", passwordOn: true, recoveryLeft: 2, keepPassword: false });
    const s = seen({ ...base, state: "Choose a new password", counted: false });
    s.rendered = base.rendered.replace(keep, "").replace(switchCopy.formNextSame, "");
    s.lines = [
      ...base.lines.filter((l) => l.text !== keep && l.text !== switchCopy.formNextSame),
      { role: "cautious", text: fresh, wire: ["SwitchDialog", 'cautiousLineOf({ act: "toToken", passwordOn: true, recoveryLeft: n, keepPassword: password === "same" })'] },
      { role: "next", text: switchCopy.formNextFresh, wire: ["SwitchDialog", '<p class="sw-next">{password === "same" ? switchCopy.formNextSame : switchCopy.formNextFresh}</p>'] },
    ];
    s.options = base.options.map((g) => g.map((t) => (t === keep ? fresh : t)));
    out.push(s);
  }

  // replace-keys: Replace recovery keys?, rendered; the tick is the user's
  // (unticked as it opens, A2), so the ticked state's primary is the
  // picker's. No question; the tick is its field group.
  {
    const st = (state: string, n: number, ticked: boolean, counted = false) => {
      setStore({ slots: [Y1, ...R(n)], on: true });
      const s = readRender(html(ReplaceDialog, { onclose: noop, beginWith: later, pick: later, minutes: 10 }), seen({ surface: "replace-keys", state, kind: "dialog", counted, groups: 1 }));
      if (ticked) tickPrimary(s, primaryOf("replace", true, false, n), primaryOf("replace", true, true, n), ["ReplaceDialog", '{primaryOf("replace", true, ticked, n)}']);
      return s;
    };
    out.push(st("2 recovery keys, Export a backup afterwards ticked", 2, true, true), st("1 recovery key", 1, false), st("2 recovery keys, unticked (the default)", 2, false));
  }

  // The removals (pickers: KeysPage holds the form in its own state).
  {
    const two = R(2);
    const three = R(3);
    const rm = removal;
    out.push(
      rm("remove-yubikey", "the last YubiKey, Password with every YubiKey on, 2 recovery keys, 2 replaced copies, Export a backup afterwards ticked", [Y1, ...two], Y1, { on: true, retired: 2, ticked: true, counted: true }),
      rm("remove-yubikey", "The last YubiKey, the password off", [Y1, ...two], Y1, { on: false, retired: 2, ticked: false }),
      rm("remove-yubikey", "Another YubiKey or a password stays, the password on", [Y1, Y2, ...two], Y1, { on: true, retired: 2, ticked: false }),
      rm("remove-yubikey", "Another YubiKey or a password stays, the password off", [Y1, Y2, ...two], Y1, { on: false, retired: 2, ticked: false }),
      rm("remove-yubikey", "1 recovery key (any of the above)", [Y1, ...R(1)], Y1, { on: true, retired: 2, ticked: false }),
      rm("remove-yubikey", "No replaced copies", [Y1, ...two], Y1, { on: true, retired: 0, ticked: false }),
      rm("remove-recovery", "3 recovery keys, the password off, 2 replaced copies, Export a backup afterwards ticked", [Y1, ...three], three[2], { on: false, retired: 2, ticked: true, counted: true }),
      rm("remove-recovery", "1 other recovery key", [Y1, ...two], two[1], { on: false, retired: 2, ticked: false }),
      rm("remove-recovery", "No replaced copies", [Y1, ...three], three[2], { on: false, retired: 0, ticked: false }),
      rm("remove-password", "the only password and no YubiKey, 2 recovery keys, 2 replaced copies, Export a backup afterwards ticked", [P1, ...two], P1, { on: false, retired: 2, ticked: true, counted: true }),
      rm("remove-password", "Another password stays", [P1, P2, ...two], P1, { on: false, retired: 2, ticked: false }),
      rm("remove-password", "No replaced copies", [P1, ...two], P1, { on: false, retired: 0, ticked: false }),
    );
  }

  // password-change and password-on, rendered (EntangledDialog); the tick
  // is the user's. One question and the tick.
  for (const [surface, mode, act] of [["password-change", "change", "password"], ["password-on", "on", "on"]] as const) {
    const st = (state: string, n: number, ticked: boolean, counted = false, alone = false) => {
      setStore({ slots: alone ? R(n) : [Y1, ...R(n)], on: mode === "change", st: alone ? { setupNeeded: true } : undefined });
      const s = readRender(html(EntangledDialog, { mode, onclose: noop, begin: later, beginWith: later, pick: later }), seen({ surface, state, kind: "dialog", counted, questions: 1, groups: 1 }));
      if (ticked) tickPrimary(s, primaryOf(act, true, false), primaryOf(act, true, true), ["EntangledDialog", 'primaryOf(act, answer === "rekey", ticked)']);
      return s;
    };
    // A vault of recovery keys alone: a state no table lists (the panel's
    // repair), its body and its cautious line composed.
    out.push(st("2 recovery keys, Export a backup afterwards ticked", 2, true, true), st("1 recovery key", 1, false), st("a vault of recovery keys alone", 2, false, false, true));
  }

  out.push(rekeyVault(true), rekeyVault(false));

  // add-method (pickers: KeysPage's own state).
  out.push(
    addMethod("Password chosen, on a vault of recovery keys alone", R(2), "password", true, true),
    addMethod("YubiKey (the default)", R(2), addOpensOn(false) as "token", false),
    addMethod("YubiKey, with Password with every YubiKey on", R(2), "token", true),
    addMethod("Another recovery key", [Y1, ...R(1)], "recovery", false),
    addMethod("YubiKey on a password vault", [P1, ...R(2)], "token", false),
    // Ruled 2026-12-10: the note of a first YubiKey with the switch off is
    // absent where the vault already has a YubiKey.
    addMethod("YubiKey on a vault with a YubiKey, the password off", [Y1, ...R(1)], "token", false),
  );

  // vault-page: the Vault page, rendered.
  {
    setStore({ slots: R(2), on: true, st: { setupNeeded: true, retiredCopies: 2, retiredPath: "C:/Users/me/AppData/Local/Enfold/retired" }, archives: 3 });
    out.push(readRender(html(KeysPage, {}), seen({ surface: "vault-page", state: "a vault of recovery keys alone, no backup", kind: "page", counted: true })));
    // The password's row off on a vault that has a YubiKey, and on (ruled
    // 2026-12-06: off there, the line says turning it on is recommended).
    for (const on of [false, true]) {
      setStore({ slots: [Y1, ...R(2)], on, archives: 3 });
      out.push(readRender(html(KeysPage, {}), seen({ surface: "vault-page", state: on ? "a YubiKey and 2 recovery keys, the password on" : "a YubiKey and 2 recovery keys, the password off", kind: "page" })));
    }
  }

  // vault-titles: the page rendered once per greyed command, the title
  // read from the greyed button (the blocked row is its own state).
  {
    const page = (state: string, o: Parameters<typeof setStore>[0]) => {
      setStore(o);
      return readRender(html(KeysPage, {}), seen({ surface: "vault-titles", state, kind: "page" }));
    };
    out.push(
      page("Remove… on the last YubiKey beside the password's switch", { slots: [{ ...Y1, removable: false }, ...R(1)], on: true }),
      page("Remove… on the password beside one recovery key", { slots: [{ ...P1, removable: false }, ...R(1)] }),
      page("Remove… on the only recovery key", { slots: [Y1, Y2, { ...R(1)[0], removable: false }] }),
      page("Every change, with the Tampered banner", { slots: [Y1, ...R(2)], st: { tampered: true, tamperedReason: "vault.tampered" as Code } }),
      page("Replace recovery keys… while setup is needed", { slots: R(2), st: { setupNeeded: true } }),
      page("Replace recovery keys… with no recovery key", { slots: [Y1, Y2] }),
      page("Switch to a YubiKey… with no recovery key", { slots: [P1, Y1], switchReason: "vault.no_recovery_slot" }),
      page("Switch to a YubiKey… beside another password", { slots: [P1, P2, ...R(1)], switchReason: "vault.two_passwords" }),
      page("Turn on… on a password vault", { slots: [P1, ...R(2)], on: false, canEnable: true }),
      page("the blocked row: every unlock method a YubiKey", { slots: [Y1, Y2], on: false, canEnable: false, reason: "vault.invariant" }),
    );
  }

  // import-replace (pickers: the dialog holds the file it read).
  {
    const name = "Personal vault";
    const when = date(Math.floor((NOW - 40 * DAY) / 1000));
    const st = (state: string, rekeyed: boolean, owed: boolean, counted = false) => {
      setStore({ slots: [Y1, ...R(2)], st: { state: VaultState.StateLocked, retireOwed: owed } });
      const I = "ImportDialog";
      const bar = rekeyed ? `${importCopy.missingSince(when, name)} ${importCopy.predatesRekey}` : importCopy.missingSince(when, name);
      const lines: Line[] = [
        { role: "title", text: importCopy.replaceTitle, wire: [I, "kept ? importCopy.replaceTitle : importCopy.restoreTitle"] },
        { role: "label", text: vaultCopy.file, wire: [I, '<label for="im-path">{vaultCopy.file}</label>'] },
        { role: "label", text: importCopy.fileHint, wire: [I, "placeholder={importCopy.fileHint}"] },
        { role: "button", text: importCopy.choose, wire: [I, "{importCopy.choose}</button>"] },
        { role: "fact", text: `${vaultCopy.inspected.kind} ${importCopy.kindBackup}`, wire: [I, "<dt>{vaultCopy.inspected.kind}</dt><dd>{isBackup ? importCopy.kindBackup : vaultCopy.inspected.vault}</dd>"] },
        { role: "fact", text: `${vaultCopy.inspected.dated} ${dateTime(Math.floor((NOW - 40 * DAY) / 1000))}`, wire: [I, "<dt>{vaultCopy.inspected.dated}</dt>"] },
        { role: "fact", text: `${vaultCopy.inspected.thisVault} ${importCopy.thisOlder}`, wire: [I, "<dt>{vaultCopy.inspected.thisVault}</dt><dd>{info.vaultMatches ? age : vaultCopy.inspected.no}</dd>"] },
        { role: "label", text: vaultCopy.name, wire: [I, '<TextField id="im-name" label={vaultCopy.name}'] },
        { role: "bar", text: bar, wire: [I, '<div class="bar attention"><svg class="i"><use href="#i-warn" /></svg><span>{bar}</span></div>'] },
        { role: "tick", text: importCopy.replaceTick(name), wire: [I, "importCopy.replaceTick(st.displayName)"] },
      ];
      if (owed) lines.push({ role: "hint", text: importCopy.owesHint(name), wire: [I, '{#if st.retireOwed}<p class="hint">{importCopy.owesHint(st.displayName)}</p>{/if}'] });
      lines.push(
        { role: "label", text: firstMethodCopy.headImport, wire: [I, "heading={firstMethodCopy.headImport}"] },
        { role: "label", text: firstMethodCopy.token.title, wire: ["FirstWayIn", "{firstMethodCopy.token.title}"] },
        { role: "second", text: firstMethodCopy.token.line, wire: ["FirstWayIn", "{firstMethodCopy.token.line}"] },
        { role: "label", text: firstMethodCopy.password.title, wire: ["FirstWayIn", "{firstMethodCopy.password.title}"] },
        { role: "second", text: firstMethodCopy.password.line, wire: ["FirstWayIn", "{firstMethodCopy.password.line}"] },
        { role: "next", text: firstNext("token", "adopt"), wire: ["FirstWayIn", "const next = $derived(nextLine(method, context));"] },
        { role: "button", text: importCopy.replacePrimary, wire: [I, "{kept ? importCopy.replacePrimary : importCopy.restorePrimary}"] },
        { role: "button", text: dialogCopy.cancel, wire: [I, "{dialogCopy.cancel}"] },
      );
      // Its allowance: the file, the name, the consent tick, and the
      // question of how it will unlock.
      const s = seen({ surface: "import-replace", state, kind: "dialog", counted, questions: 1, groups: 3, lines });
      s.options = [[firstMethodCopy.token.line, firstMethodCopy.password.line]];
      return s;
    };
    out.push(st("an older backup, made before a re-key, while the current vault still owes a clearing", true, true, true), st("Not before a re-key", false, true), st("No clearing owed", true, false));
  }

  // The Done views, rendered.
  {
    const rk = (n: number) => R(n).map((x) => x.recoveryId ?? "");
    const after = (on: boolean, n = 2, setup = false) => ({ entangled: on, setupNeeded: setup, recoveryIds: rk(n) });
    // A file that could not be written, the code a failed write is
    // classified as (keys.go: the backup's and the retirement's errors).
    const RETIRE = Code.CodeIO;
    const FAIL = Code.CodeIO;
    const Yr = [Y1, ...R(2)];
    out.push(
      doneView("cer-done-retire", "after a removal answered 'Lost', the password on, a backup asked for", cer({ rekey: true, retireError: RETIRE as Code, backupError: Code.CodeRetireOwed, after: after(true) }), { act: "remove", type: "hardware", rekey: true }, Yr, true),
      doneView("cer-done-retire", "No backup asked for", cer({ rekey: true, retireError: RETIRE as Code, after: after(true) }), { act: "remove", type: "hardware", rekey: true }, Yr),
      doneView("cer-done-retire", "After 'I still have it'", cer({ rekey: false, retireError: RETIRE as Code, after: after(true) }), { act: "remove", type: "hardware", rekey: false }, Yr),
      doneView("cer-done-remove", "a YubiKey removed after 'Lost', the password on, the backup failed", cer({ backupError: FAIL as Code, after: after(true) }), { act: "remove", type: "hardware", rekey: true }, Yr, true),
      doneView("cer-done-remove", "The password off", cer({ backupError: FAIL as Code, after: after(false) }), { act: "remove", type: "hardware", rekey: true }, Yr),
      doneView("cer-done-remove", "The last YubiKey or password went, the password off", cer({ backupError: FAIL as Code, after: after(false, 2, true) }), { act: "remove", type: "hardware", rekey: true }, R(2)),
      doneView("cer-done-remove", "The last YubiKey went, the password on", cer({ backupError: FAIL as Code, after: after(true, 2, true) }), { act: "remove", type: "hardware", rekey: true }, R(2)),
      doneView("cer-done-remove", "A recovery key removed", cer({ backupError: FAIL as Code, after: after(true) }), { act: "remove", type: "recovery", rekey: true }, Yr),
      doneView("cer-done-remove", "A recovery key removed, the password off", cer({ backupError: FAIL as Code, after: after(false) }), { act: "remove", type: "recovery", rekey: true }, Yr),
      doneView("cer-done-remove", "1 recovery key left (any of the above)", cer({ backupError: FAIL as Code, after: after(true, 1) }), { act: "remove", type: "hardware", rekey: true }, [Y1, ...R(1)]),
      doneView("cer-done-remove", "After 'I still have it'", cer({ rekey: false, backupError: FAIL as Code, after: after(true) }), { act: "remove", type: "hardware", rekey: false }, Yr),
      doneView("cer-done-switch", "'No, it was never copied'", cer({ kind: "toToken", rekey: false, keepPassword: true, after: after(true) }), { act: "toToken", rekey: false, keepPassword: true }, Yr, true),
      doneView("cer-done-switch", "After 'Yes', the password kept", cer({ kind: "toToken", rekey: true, keepPassword: true, after: after(true) }), { act: "toToken", rekey: true, keepPassword: true }, Yr),
      doneView("cer-done-switch", "After 'Yes', a new password", cer({ kind: "toToken", rekey: true, keepPassword: false, after: after(true) }), { act: "toToken", rekey: true, keepPassword: false }, Yr),
    );
    const replaced = (on: boolean, counted = false) => {
      const c = cer({ kind: "replace", rekey: true, keepCount: 2, oldIds: ["40E7-56A3", "568A-007D"], newIds: ["7A10-2B3C", "D4E5-F607"], after: { entangled: on, setupNeeded: false, recoveryIds: ["7A10-2B3C", "D4E5-F607"] } });
      return doneView("cer-done-replace", on ? "the password on, no backup since" : "The password off", c, { act: "replace", rekey: true }, [Y1, ...R(2)], counted);
    };
    out.push(replaced(true, true), replaced(false));
  }

  // lock-rebuild (pickers: the lock screen holds its create dialog in its
  // own state; the cards are FirstWayIn's, the YubiKey's open). Its
  // allowance: the cards' question, the vault's name, the consent tick and
  // the open card's tick (its name field left the cards, ruled
  // 2026-12-10). The tick is on as the dialog opens
  // (ENTANGLE_DEFAULT, ruled 2026-12-06), so the counted state, the
  // heaviest, carries the password pair under it; the tick taken off
  // trades the pair for the line that says what is given up. The open
  // card's own line folds away (aria-hidden) as the Password card's does
  // (ruled 2026-12-06), so it is not open text here; rule 9 is read on
  // the cards as they rank, closed, where both lines stand.
  {
    setStore({ slots: [], st: { state: VaultState.StateNone, missingPath: "C:/Users/me/AppData/Local/Enfold/vault.eks", damaged: true } });
    const Lk = "Lock";
    const rebuild = (state: string, entangle: boolean, counted: boolean) => {
      const lines: Line[] = [
        { role: "title", text: lockCopy.rebuildTitle, wire: [Lk, "rebuild ? lockCopy.rebuildTitle : lockCopy.createTitle"] },
        { role: "label", text: vaultCopy.name, wire: [Lk, '<TextField id="cv-name" label={vaultCopy.name}'] },
        { role: "label", text: lockCopy.defaultName, wire: [Lk, "let createName = $state(lockCopy.defaultName);"] },
        { role: "bar", text: `${store.status!.missingPath} ${lockCopy.rebuildBar}`, wire: [Lk, '<span><span class="mono">{st.missingPath}</span> {lockCopy.rebuildBar}</span>'] },
        { role: "tick", text: lockCopy.rebuildTick, wire: [Lk, "{lockCopy.rebuildTick}</label>"] },
        { role: "label", text: firstMethodCopy.headCreate, wire: [Lk, "heading={firstMethodCopy.headCreate}"] },
        { role: "label", text: firstMethodCopy.token.title, wire: ["FirstWayIn", "{firstMethodCopy.token.title}"] },
        { role: "tick", text: lockCopy.entangleTick, wire: ["FirstWayIn", "{lockCopy.entangleTick}</label>"] },
        { role: "hint", text: tickHint(entangle), wire: ["FirstWayIn", "{tickHint(entangle)}</span>"] },
      ];
      if (entangle) {
        lines.push(
          { role: "label", text: firstMethodCopy.passwordField, wire: ["FirstWayIn", "label={firstMethodCopy.passwordField}"] },
          { role: "hint", text: PASSWORD_RULE, wire: ["FirstWayIn", "rule={PASSWORD_RULE}"] },
          { role: "label", text: firstMethodCopy.again, wire: ["FirstWayIn", "label={firstMethodCopy.again}"] },
        );
      }
      lines.push(
        { role: "label", text: firstMethodCopy.password.title, wire: ["FirstWayIn", "{firstMethodCopy.password.title}"] },
        { role: "second", text: firstMethodCopy.password.line, wire: ["FirstWayIn", "{firstMethodCopy.password.line}"] },
        { role: "next", text: firstNext("token", "create"), wire: ["FirstWayIn", "const next = $derived(nextLine(method, context));"] },
        { role: "button", text: lockCopy.rebuildPrimary, wire: [Lk, "{rebuild ? lockCopy.rebuildPrimary : lockCopy.createPrimary}"] },
        { role: "button", text: dialogCopy.cancel, wire: [Lk, "{dialogCopy.cancel}</button>"] },
      );
      const s = seen({ surface: "lock-rebuild", state, kind: "dialog", counted, questions: 1, groups: 3, lines });
      s.options = [[firstMethodCopy.token.line, firstMethodCopy.password.line]];
      return s;
    };
    out.push(rebuild("YubiKey chosen", ENTANGLE_DEFAULT, true), rebuild("YubiKey chosen, the password tick taken off", !ENTANGLE_DEFAULT, false));
  }

  // The reveals (pickers: the digits, and what follows them, wait for the
  // one-time URL's fetch). No question; the readback is its field group.
  {
    const RR = "RecoveryReveal";
    const keep = () => {
      const band = keepBand({ savedTo: "", printed: false, wroteDown: false }, { last: false, gone: false, stay: false });
      const row = ways({ savedTo: "", printed: false, wroteDown: false });
      const lines: Line[] = [
        { role: "title", text: keepTitle(1, 2), wire: [RR, "keep ? keepTitle(keep.index, keep.count)"] },
        { role: "fact", text: "4F2A-91C0", wire: [RR, '<span class="kid"'] },
        { role: "note", text: revealCopy.replaces("Recovery key", "40E7-56A3"), wire: [RR, '{#if keep}<p class="t-quiet">{keep.replaces}</p>{/if}'] },
        { role: "body", text: revealCopy.keepOpensNow, wire: [RR, "<p>{keep ? revealCopy.keepOpensNow : revealCopy.opensItself}</p>"] },
        { role: "fact", text: "123456 234567 345678 456789 567890 678901 789012 890123", wire: [RR, "{#each groups as g, i (i)}<span>{g}</span>{/each}"] },
        ...row.map((b) => ({ role: "button" as Role, text: b.label, wire: [RR, "{b.label}</button>"] as [string, string] })),
        { role: "button", text: revealCopy.check, wire: [RR, "{revealCopy.check}</button>"] },
        // The quiet line under the ways, the caution before a save
        // (lib/reveal.ts quietLine; ruled 2026-12-10).
        { role: "hint", text: quietLine("").text, wire: [RR, "{quiet.text}</p>"] },
        // The act is the band's played button, its label the face drawn
        // before a way is taken (ruled 2026-12-10); Cancel is plain.
        ...band.map((b) => ({ role: "button" as Role, text: b.label, wire: [RR, b.act === "wrote" ? '<span class="face" class:on={face.label}>{label}</span>' : "{b.label}</button>"] as [string, string] })),
      ];
      return seen({ surface: "reveal-keep", state: "before any save", kind: "dialog", counted: true, groups: 1, lines });
    };
    // After Print, and after a save (ruled 2026-12-10, in the real window):
    // no bar says which way was taken — the band's button plays it and
    // ends as Done — and a save says where the file went in the quiet
    // line, in the caution's place; a print adds no line.
    const fresh = (state: string, alone: boolean, counted = false, savedTo = "") => {
      const k = { savedTo, printed: !savedTo, wroteDown: false };
      const row = ways(k);
      const lines: Line[] = [
        { role: "title", text: revealCopy.titleNew, wire: [RR, "revealCopy.title : revealCopy.titleNew"] },
        { role: "fact", text: "4F2A-91C0", wire: [RR, '<span class="kid"'] },
        { role: "body", text: revealCopy.opensItself, wire: [RR, "<p>{keep ? revealCopy.keepOpensNow : revealCopy.opensItself}</p>"] },
        { role: "body", text: revealCopy.leadNothing, wire: [RR, "{#if !keep}<p>{revealCopy.leadNothing}</p>{/if}"] },
        { role: "fact", text: "123456 234567 345678 456789 567890 678901 789012 890123", wire: [RR, "{#each groups as g, i (i)}<span>{g}</span>{/each}"] },
        ...row.map((b) => ({ role: "button" as Role, text: b.label, wire: [RR, "{b.label}</button>"] as [string, string] })),
        { role: "button", text: revealCopy.check, wire: [RR, "{revealCopy.check}</button>"] },
        { role: "hint", text: quietLine(savedTo).text, wire: [RR, "{quiet.text}</p>"] },
        { role: "note", text: alone ? revealCopy.againOnce : revealCopy.againAfter, wire: [RR, '{#if !keep}<p class="t-quiet">{againNote}</p>{/if}'] },
        { role: "button", text: band(k).label, wire: [RR, '<span class="face" class:on={face.next}>{next}</span>'] },
      ];
      return seen({ surface: "reveal-new", state, kind: "dialog", counted, groups: 1, lines });
    };
    out.push(keep(), fresh("after Print", false, true), fresh("A vault of recovery keys alone", true), fresh("after a save", false, false, "E:\\Keys\\Enfold Keystore Recovery Key 4F2A-91C0.txt"));
  }

  // lock-recovery (pickers: the lock screen's step is drawn by its own
  // held view). No question; the digits are its field group.
  {
    const Lk = "Lock";
    out.push(
      seen({
        surface: "lock-recovery",
        state: "a wrong entry",
        kind: "dialog",
        counted: true,
        groups: 1,
        lines: [
          { role: "title", text: "Personal vault", wire: [Lk, '<h2 class="t-title">{c.kind === "unlock" || c.kind === "setup" ? vaultName : actLead}</h2>'] },
          { role: "note", text: lockCopy.recoveryType, wire: [Lk, '<div class="cap">{lockCopy.recoveryType}</div>'] },
          { role: "fact", text: "40E7-56A3 568A-007D", wire: [Lk, "{#each recoveryIds as id, i (i)}<li>{id}</li>{/each}"] },
          { role: "error", text: lockCopy.recoveryWrong("Personal vault"), wire: [Lk, "lockCopy.recoveryWrong(vaultName)"] },
          { role: "button", text: commandCopy.unlock, wire: [Lk, 'c.kind === "unlock" ? commandCopy.unlock'] },
          { role: "button", text: dialogCopy.cancel, wire: [Lk, "cancel={{ label: dialogCopy.cancel"] },
        ],
      }),
    );
  }

  // FORMAT Revision 3 (the owner's rulings 4 and 5 a and Amendment A of
  // 2026-12-07): the PIN's step with and without the made-key line, and
  // the refusals of a YubiKey with no free slot or that cannot make the
  // key. Pickers, as lock-recovery: each step is drawn by a held view the
  // render does not reach. The made-key line is added under the condition
  // both components draw it by (madeKeyShown), so a branch narrowed or
  // widened fails plainwords.guards.test.ts.
  const PIN = (o: Partial<CeremonyState>): CeremonyState => cer({ step: CeremonyStep.StepPIN, promptId: "p1", retries: 3, retriesKnown: true, verified: false, slotLabel: "YubiKey 21043355", ...o });

  // lock-pin: a create's YubiKey asking its PIN on the lock screen. The
  // PIN is its field group.
  {
    const Lk = "Lock";
    const pin = (state: string, c: CeremonyState, counted = false) => {
      const lines: Line[] = [{ role: "title", text: lockCopy.pinLead, wire: [Lk, "{pinLeads(c.kind, form.shows) ? lockCopy.pinLead : actLead}"] }];
      if (madeKeyShown(c, "pin")) lines.push({ role: "note", text: lockCopy.madeKey, wire: [Lk, '<div class="cap">{lockCopy.madeKey}</div>'] });
      lines.push(
        { role: "label", text: ceremonyCopy.pin, wire: [Lk, "label={secretLabel}"] },
        { role: "hint", text: retriesText(c), wire: [Lk, 'hint={form.shows === "pin" ? retriesText(c) : ""}'] },
        { role: "button", text: lockCopy.continue, wire: [Lk, "button={oneStep || afterTouch ? commandCopy.unlock : lockCopy.continue}"] },
        { role: "button", text: dialogCopy.cancel, wire: [Lk, "cancel={{ label: dialogCopy.cancel"] },
      );
      return seen({ surface: "lock-pin", state, kind: "dialog", counted, groups: 1, lines });
    };
    out.push(
      pin("a create, a key to be made", PIN({ kind: "create", willGenerate: true }), true),
      pin("a create, a key already on the YubiKey adopted", PIN({ kind: "create" })),
      pin("a create, the PIN asked again after the key was made", PIN({ kind: "create", pinAsked: true, generated: true })),
    );
  }

  // cer-pin: the new YubiKey's PIN in a dialog's panel, the second half of
  // Add a YubiKey or of Switch to a YubiKey…; the foot's Continue and
  // Cancel. The PIN is its field group.
  {
    const CP = "CeremonyPanel";
    const pin = (state: string, c: CeremonyState, counted = false) => {
      const lines: Line[] = [{ role: "title", text: ceremonyCopy.pinNew, wire: [CP, "{second ? ceremonyCopy.pinNew : lockCopy.pinLead}</h3>"] }];
      if (madeKeyShown(c, "pin")) lines.push({ role: "note", text: lockCopy.madeKey, wire: [CP, '<div class="cap">{lockCopy.madeKey}</div>'] });
      lines.push(
        { role: "label", text: ceremonyCopy.pin, wire: [CP, "label={secretLabel}"] },
        { role: "hint", text: retriesText(c), wire: [CP, 'hint={form.shows === "pin" ? retriesText(c) : ""}'] },
        { role: "button", text: lockCopy.continue, wire: [CP, '{shown === "confirm" ? primaryOf("replace", true, false, keys) : lockCopy.continue}</button>'] },
        { role: "button", text: dialogCopy.cancel, wire: [CP, "onclick={() => (over ? onclose() : void Vault.CancelUnlock())}>{dialogCopy.cancel}</button>"] },
      );
      return seen({ surface: "cer-pin", state, kind: "dialog", counted, groups: 1, lines });
    };
    out.push(
      pin("Add a YubiKey, a key to be made", PIN({ kind: "enroll", willGenerate: true }), true),
      pin("Add a YubiKey, a key already on the YubiKey adopted", PIN({ kind: "enroll" })),
      pin("Add a YubiKey, the PIN asked again after the key was made", PIN({ kind: "enroll", pinAsked: true, generated: true })),
      pin("Switch to a YubiKey, a key to be made", PIN({ kind: "toToken", willGenerate: true, keepPassword: true })),
      pin("Switch to a YubiKey, a key already on the YubiKey adopted", PIN({ kind: "toToken", keepPassword: true })),
    );
  }

  // cer-refused: the new YubiKey refused in a dialog's panel. In Switch to
  // a YubiKey… the act stands at the refusal with Use another YubiKey
  // (lib/lockscreen anotherAsked); in Add a YubiKey it ends there, the
  // sentence its way out, with Close.
  {
    const CP = "CeremonyPanel";
    const BAR = '<span>{codeText(c.error ?? "")}</span></div>';
    const refused = (state: string, code: Code, generated: boolean, counted = false) => {
      const lines: Line[] = [
        { role: "title", text: switchCopy.refusedLead, wire: [CP, '<div class="lead"><h3 class="t-section">{switchCopy.refusedLead}</h3></div>'] },
        { role: "bar", text: codeText(code), wire: [CP, `<div class="lead"><h3 class="t-section">{switchCopy.refusedLead}</h3></div>\n            <div class="bar danger"><svg class="i"><use href="#i-error" /></svg>${BAR}`] },
        { role: "note", text: switchCopy.nothingChanged, wire: [CP, '<p class="t-quiet">{switchCopy.nothingChanged}</p>'] },
      ];
      if (generated) lines.push({ role: "note", text: switchCopy.keyLeft, wire: [CP, '{#if c.generated}<p class="t-quiet">{switchCopy.keyLeft}</p>{/if}'] });
      lines.push(
        { role: "button", text: switchCopy.another, wire: [CP, "onclick={useAnother} use:takeFocus>{switchCopy.another}</button>"] },
        { role: "button", text: dialogCopy.cancel, wire: [CP, "onclick={() => (over ? onclose() : void Vault.CancelUnlock())}>{dialogCopy.cancel}</button>"] },
      );
      return seen({ surface: "cer-refused", state, kind: "dialog", counted, lines });
    };
    const ended = (state: string, code: Code) => {
      const lead = "{switching && nothingChanged(c) ? switchCopy.failedLead : stepText(c.step).title}</h3></div>";
      return seen({
        surface: "cer-refused",
        state,
        kind: "dialog",
        lines: [
          { role: "title", text: stepText(CeremonyStep.StepFailed).title, wire: [CP, lead] },
          { role: "bar", text: codeText(code), wire: [CP, `${lead}\n            <div class="bar danger"><svg class="i"><use href="#i-error" /></svg>${BAR}`] },
          { role: "button", text: dialogCopy.close, wire: [CP, "{dialogCopy.close}</button>"] },
        ],
      });
    };
    out.push(
      refused("Switch to a YubiKey, no free slot, firmware 5.7 or later", Code.CodeTokenFull, false, true),
      refused("Switch to a YubiKey, no free slot, older firmware", Code.CodeTokenFullFixed, false),
      refused("Switch to a YubiKey, the YubiKey refused to make the key", Code.CodeTokenCannotMake, false),
      refused("Switch to a YubiKey, the key made reads back unusable", Code.CodeTokenCannotMake, true),
      ended("Add a YubiKey, no free slot, firmware 5.7 or later", Code.CodeTokenFull),
      ended("Add a YubiKey, no free slot, older firmware", Code.CodeTokenFullFixed),
      ended("Add a YubiKey, the YubiKey refused to make the key", Code.CodeTokenCannotMake),
    );
  }

  // lock-failed: a create's YubiKey refused on the lock screen: the act
  // stands at Failed until it is begun again or cancelled.
  {
    const Lk = "Lock";
    const lead = '<div class="lead"><h2 class="t-title">{stepText(c.step).title}</h2></div>';
    const failed = (state: string, code: Code, counted = false) =>
      seen({
        surface: "lock-failed",
        state,
        kind: "dialog",
        counted,
        lines: [
          { role: "title", text: stepText(CeremonyStep.StepFailed).title, wire: [Lk, lead] },
          { role: "bar", text: codeText(code), wire: [Lk, `${lead}\n            <div class="bar danger"><svg class="i"><use href="#i-error" /></svg><span>{codeText(c.error)}</span></div>`] },
          { role: "button", text: lockCopy.startAgain, wire: [Lk, "{lockCopy.startAgain}</button>"] },
          { role: "button", text: dialogCopy.cancel, wire: [Lk, "onclick={leaveFailed}>{dialogCopy.cancel}</button>"] },
        ],
      });
    out.push(
      failed("a create, no free slot, firmware 5.7 or later", Code.CodeTokenFull, true),
      failed("a create, no free slot, older firmware", Code.CodeTokenFullFixed),
      failed("a create, the YubiKey refused to make the key", Code.CodeTokenCannotMake),
    );
  }

  return out;
}

// A ticked state: the render's primary swapped for the ticked one, from
// the picker the dialog calls (the tick is the user's, unticked as the
// dialog opens since fb91388, A2).
function tickPrimary(s: Seen, unticked: string, ticked: string, wire: [string, string]): void {
  const at = s.rendered.lastIndexOf(unticked);
  if (at >= 0) s.rendered = s.rendered.slice(0, at) + s.rendered.slice(at + unticked.length);
  s.lines.push({ role: "button", text: ticked, wire });
}

// The components' source, read as the house's component tests read it.
const SOURCES = import.meta.glob(["./*.svelte"], { query: "?raw", import: "default", eager: true }) as Record<string, string>;

// A component's source as it stands open: no comment, no InfoTip (what it
// is handed stands behind the 'i'), no title attribute (a tooltip). A
// wire found here draws its words where they stand without a press.
export function openSource(name: string): string {
  const hit = Object.entries(SOURCES).find(([f]) => f.endsWith(`/${name}.svelte`));
  if (!hit) throw new Error(`not read: ${name}`);
  return hit[1]
    .replace(/\r\n/g, "\n")
    .replace(/<!--[\s\S]*?-->/g, "")
    .replace(/^\s*\/\/.*$/gm, "")
    .replace(/<InfoTip\b[^>]*\/>/g, "")
    .replace(/\stitle=\{[^}]*\}/g, "");
}

// The block a wire stands in: the headers of the {#if} branches that
// enclose the wire's first place in the open source, outermost first, each
// as written, a later branch with the branches before it ("{#if last}",
// "{#if a} {:else if b}", "{#if a} {:else}"). A
// picker's line is drawn only where its branch is taken, so the kit's own
// condition for the line must be the branch's (the panel's repair, after a
// narrowed {#if} passed the whole suite: the wire checked the markup
// alone). {#each}, {#key}, {#snippet} and {#await} are passed through.
export function guardsOf(name: string, wire: string): string[] {
  const src = openSource(name);
  const at = src.indexOf(wire);
  if (at < 0) return [];
  const stack: { kind: string; header: string; branches: string[] }[] = [];
  let i = 0;
  while (i < at) {
    const open = src.indexOf("{", i);
    if (open < 0 || open >= at) break;
    // The tag's end: braces balanced, so an expression's own braces stay in.
    let depth = 0;
    let end = open;
    for (; end < src.length; end++) {
      if (src[end] === "{") depth++;
      else if (src[end] === "}" && --depth === 0) break;
    }
    const tag = src.slice(open, end + 1).replace(/\s+/g, " ");
    const m = /^\{([#:/])(\w+)/.exec(tag);
    if (m) {
      const [, sigil, word] = m;
      if (sigil === "#") stack.push({ kind: word, header: tag, branches: [tag] });
      else if (sigil === "/") stack.pop();
      else if (stack.length && stack[stack.length - 1].kind === "if") {
        // A later branch is named with every branch before it, since each
        // earlier condition, false, is part of its own.
        const top = stack[stack.length - 1];
        top.branches.push(tag);
        top.header = top.branches.join(" ");
      }
    }
    // A wire inside a tag's expression (a picker's call) is reached
    // through that tag, which encloses nothing.
    if (end >= at) break;
    i = end + 1;
  }
  return stack.filter((b) => b.kind === "if").map((b) => b.header);
}

// The innermost {#if} branch a wire stands in, or "" at the top.
export function guardOf(name: string, wire: string): string {
  const g = guardsOf(name, wire);
  return g[g.length - 1] ?? "";
}

// The strings behind every 'i' and every Why? (rule 7: one paragraph of at
// most 50 words, no link).
export function tipStrings(): { key: string; name: string; text: string }[] {
  return [
    { key: "dialogCopy.rekeyInfo", name: dialogCopy.rekeyInfoName, text: dialogCopy.rekeyInfo },
    { key: "dialogCopy.rekeyInfoRecovery", name: dialogCopy.rekeyInfoName, text: dialogCopy.rekeyInfoRecovery },
    { key: "dialogCopy.backupInfo", name: dialogCopy.backupInfoName, text: dialogCopy.backupInfo },
    { key: "dialogCopy.replaceRecoveryKeys.whenInfo", name: dialogCopy.replaceRecoveryKeys.whenInfoName, text: dialogCopy.replaceRecoveryKeys.whenInfo },
    // Its singular, for a vault of one recovery key (a composed line).
    { key: "dialogCopy.replaceRecoveryKeys.whenInfoOne", name: dialogCopy.replaceRecoveryKeys.whenInfoName, text: dialogCopy.replaceRecoveryKeys.whenInfoOne },
    { key: "dialogCopy.rekeyVault.whenInfo", name: dialogCopy.rekeyVault.whenInfoName, text: dialogCopy.rekeyVault.whenInfo },
    { key: "vaultCopy.passwordInfo", name: vaultCopy.passwordInfoName, text: vaultCopy.passwordInfo },
    { key: "vaultCopy.backupsInfo", name: vaultCopy.backupsInfoName, text: vaultCopy.backupsInfo },
  ];
}

export { technicalCopy, backupPossible, addKinds };
