// The cheap tests the plain-words ruling's other rules name (2026-11-29;
// judge.md, "The rules"), over what the 20 surfaces show (plainwords.kit.ts):
// rule 4, once per act; rule 5, mechanism goes; rule 6, the next step
// stands open and never in an 'i'; rule 9, a card's meta never repeats its
// name.
import { describe, expect, it } from "vitest";
import { openOf, surfaces, tipStrings } from "./plainwords.kit";
import type { Seen } from "./plainwords.kit";
import { ceremonyCopy, commandCopy, stepText, switchCopy } from "../lib/strings";
import { CeremonyStep } from "../lib/api";

const all = surfaces();
const norm = (s: string) => s.toLowerCase().replace(/[^\p{L}\p{N}' -]+/gu, " ").replace(/\s+/g, " ").trim();

// The runs of 4 words a string holds.
function runs(s: string): Set<string> {
  const w = norm(s).split(" ").filter(Boolean);
  const out = new Set<string>();
  for (let i = 0; i + 4 <= w.length; i++) out.add(w.slice(i, i + 4).join(" "));
  return out;
}

// One act's strings: its form, its ceremony's own lines, its Done view and
// the greyed titles of its page, each a source of its own.
interface Said {
  where: string;
  text: string;
}

function linesOf(surfaces: Seen[], where: string): Said[] {
  return surfaces.flatMap((s) => s.lines.map((l) => ({ where: `${where}: ${s.state}: ${l.role}`, text: l.text, role: l.role })));
}

// Rule 3 asks the cautious answer's follow-up to stand again at Done as
// the Next line: that one repeat is the ruling's own, so a run shared by
// a cautious line and a Done view's Next line is not a second saying.
function sanctioned(a: Said & { role?: string }, b: Said & { role?: string }): boolean {
  const pair = [a.role, b.role].sort().join("+");
  return pair === "cautious+next" && (a.where.startsWith("done") || b.where.startsWith("done"));
}

// What rule 4 lets stand twice, and why:
// - A command's name ("Switch to a YubiKey…" on the button, the title it
//   opens and the greyed title that names it as the way): naming a command
//   is not saying a clause again.
// - The way "add a YubiKey or a password", which three other rules each
//   ask for in their own place: rule 2's way out on the removal's bar,
//   rule 3's follow-up on the cautious answer and at Done, rule 8's greyed
//   title. The ruled words say it in each (judge.md's tables).
const WAYS = ["add a yubikey or a password", ...Object.values(commandCopy).filter((v): v is string => typeof v === "string").map(norm)];
const exempt = (run: string) => WAYS.some((w) => w.includes(run));

function twice(act: string, parts: (Said & { role?: string })[]): string[] {
  const found: string[] = [];
  for (let i = 0; i < parts.length; i++) {
    for (let j = i + 1; j < parts.length; j++) {
      const a = parts[i];
      const b = parts[j];
      // The same string drawn in two states of one surface is one saying.
      if (a.text === b.text) continue;
      if (a.where.split(":")[0] === b.where.split(":")[0] && a.where.split(":")[2] === b.where.split(":")[2]) continue;
      if (sanctioned(a, b)) continue;
      const shared = [...runs(a.text)].filter((r) => runs(b.text).has(r) && !exempt(r));
      if (shared.length) found.push(`${act}: "${shared[0]}" in ${a.where} | ${b.where}`);
    }
  }
  return found;
}

const of = (key: string) => all.filter((s) => s.surface === key);
// One act's states of a surface several acts draw (FORMAT Revision 3's
// PIN step and refusals), by the act its state names first.
const ofAct = (key: string, act: string) => of(key).filter((s) => s.state.startsWith(act));

// The management key's step, which can follow a refused YubiKey in the
// same act (Switch to a YubiKey…: Use another YubiKey, then a YubiKey with
// no PIN-protected management key that refuses the factory one), so the
// no-free-slot sentences may share no run of 4 words with it (Amendment A
// of FORMAT Revision 3: the lead's "This YubiKey has no free slot" did).
const mgmtStep = [stepText(CeremonyStep.StepManagementKey).body, ceremonyCopy.managementKeyField].map((t) => ({ where: "ceremony: management key: lead", text: t, role: "lead" }));

describe("rule 4, once per act: no run of 4 words said twice across an act's form, its ceremony, its Done view and its page's greyed titles", () => {
  const titles = [...new Set(of("vault-titles").flatMap((s) => s.greyed))].map((t) => ({ where: "titles: page: title", text: t, role: "title" }));
  const acts: [string, (Said & { role?: string })[]][] = [
    ["remove a YubiKey", [...linesOf(of("remove-yubikey"), "form"), ...linesOf(of("cer-done-remove"), "done"), ...linesOf(of("cer-done-retire"), "done"), ...titles]],
    ["remove a recovery key", [...linesOf(of("remove-recovery"), "form"), ...linesOf(of("cer-done-remove"), "done"), ...titles]],
    ["remove a password", [...linesOf(of("remove-password"), "form"), ...linesOf(of("cer-done-remove"), "done"), ...titles]],
    [
      "switch to a YubiKey",
      [
        ...linesOf(of("switch"), "form"),
        ...[switchCopy.proveLead, switchCopy.proveSame, switchCopy.proveNew, switchCopy.chooseLead].map((t) => ({ where: "ceremony: step: lead", text: t, role: "lead" })),
        ...linesOf(of("cer-done-switch"), "done"),
        ...titles,
        // FORMAT Revision 3: the new YubiKey's PIN, its refusals, the
        // management key that can follow another YubiKey.
        ...linesOf(ofAct("cer-pin", "Switch"), "pin"),
        ...linesOf(ofAct("cer-refused", "Switch"), "refused"),
        ...mgmtStep,
      ],
    ],
    ["replace recovery keys", [...linesOf(of("replace-keys"), "form"), ...[ceremonyCopy.recoveryKey].map((t) => ({ where: "ceremony: step: lead", text: t, role: "lead" })), ...linesOf(of("cer-done-replace"), "done"), ...titles]],
    ["change the password", [...linesOf(of("password-change"), "form"), ...titles]],
    ["turn the password on", [...linesOf(of("password-on"), "form"), ...titles]],
    ["re-key the vault", [...linesOf(of("rekey-vault"), "form"), ...titles]],
    ["add an unlock method", [...linesOf(of("add-method"), "form"), ...titles]],
    ["replace the vault with a copy", linesOf(of("import-replace"), "form")],
    ["rebuild the vault", linesOf(of("lock-rebuild"), "form")],
    ["show a recovery key", [...linesOf(of("reveal-keep"), "form"), ...linesOf(of("reveal-new"), "form")]],
    // FORMAT Revision 3 (ruled 2026-12-07): the acts that make a key on a
    // YubiKey, each with its PIN's step, its refusals and the management
    // key's step.
    ["add a YubiKey", [...linesOf(of("add-method"), "form"), ...linesOf(ofAct("cer-pin", "Add"), "pin"), ...linesOf(ofAct("cer-refused", "Add"), "refused"), ...mgmtStep, ...titles]],
    ["create a vault", [...linesOf(of("lock-pin"), "pin"), ...linesOf(of("lock-failed"), "failed"), ...mgmtStep]],
  ];
  for (const [act, parts] of acts) {
    it(act, () => {
      expect(twice(act, parts)).toEqual([]);
    });
  }
});

describe("rule 5, mechanism goes: no open string holds 'protects the future', 'Replace them when' or a proof order", () => {
  for (const s of all) {
    it(`${s.surface} / ${s.state}`, () => {
      const open = openOf(s);
      expect(open).not.toMatch(/protects the future/i);
      expect(open).not.toMatch(/Replace them when/);
      // A proof order: who proves it, and in what order, outside the Next
      // line (rule 6 keeps what the user must do next open there). The
      // ceremony's halves line ("1 Prove it is you 2 Add the new unlock
      // method") is gone from every Done view, so it is not excused here.
      const rest = s.lines.filter((l) => l.role !== "next").map((l) => l.text).join(" ") + " " + s.rendered.replace(/Next: [^.]*\.( Then [^.]*\.)?/g, "");
      expect(rest).not.toMatch(/\bprove[sd]?\b|\bis asked (for )?first\b|\bproves it is you\b/i);
    });
  }
});

describe("rule 6, the next step stands open and never in an 'i'", () => {
  for (const t of tipStrings()) {
    it(`${t.key} holds no 'Next:', no 'choose' and no 'need not be'`, () => {
      expect(t.text).not.toMatch(/Next:|\bchoose\b|need not be/i);
    });
  }
  it("every Next line stands open, outside every 'i'", () => {
    for (const s of all) for (const t of s.tips) expect(t.text).not.toContain("Next:");
  });
});

describe("rule 9, a card's meta never repeats its name", () => {
  for (const s of all.filter((x) => x.kind === "page")) {
    it(`${s.surface} / ${s.state}`, () => {
      expect(s.cards.length).toBeGreaterThan(0);
      for (const [label, meta] of s.cards) expect(meta.toLowerCase().startsWith(label.toLowerCase()), `${label} / ${meta}`).toBe(false);
    });
  }
});

// Rule 6 says what the user must type next; a Next line that names
// another proof than the one asked first is not that. The switch's
// ceremony asks the vault's password first with either answer
// (switchCopy.proveLead, keys.go BeginSwitchToToken), a recovery key only
// through Use recovery key instead.
describe("rule 6, the Next line names what is asked first", () => {
  it("the switch's Next line, with either answer, begins with the vault's password", () => {
    expect(switchCopy.proveLead).toBe("Type this vault's password");
    for (const n of [switchCopy.formNextSame, switchCopy.formNextFresh]) expect(n.startsWith("Next: type the password, then "), n).toBe(true);
  });
});
