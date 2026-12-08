// The budgets of the plain-words ruling (2026-11-29): rule 10's open words
// and rule 1's shape, with rule 3's answer lines, rule 7's 'i', rule 8's
// greyed titles and rule 9's second lines, over what each of the 20
// surfaces shows in its heaviest state and in every other state judge.md
// lists (plainwords.kit.ts builds them: the render where it reaches the
// state, the pickers the component calls where it cannot). The counter is
// judge_count.py's, ported (kit wc), so these numbers are the study's.
import { describe, expect, it } from "vitest";
import { openOf, sentences, surfaces, tipStrings, wc } from "./plainwords.kit";
import type { Seen } from "./plainwords.kit";

const all = surfaces();

// The 20 surfaces judge.md rewrote, by its keys, and the 4 of FORMAT
// Revision 3 (ruled 2026-12-07): the PIN's step on the lock screen and in a
// dialog, with and without the made-key line, and a YubiKey refused for no
// free slot or a key it cannot make, in a dialog and on the lock screen.
const KEYS = [
  "switch",
  "replace-keys",
  "remove-yubikey",
  "remove-recovery",
  "password-change",
  "remove-password",
  "password-on",
  "rekey-vault",
  "add-method",
  "vault-page",
  "vault-titles",
  "import-replace",
  "cer-done-retire",
  "lock-rebuild",
  "reveal-keep",
  "reveal-new",
  "lock-recovery",
  "cer-done-remove",
  "cer-done-switch",
  "cer-done-replace",
  "lock-pin",
  "cer-pin",
  "cer-refused",
  "lock-failed",
];

const name = (s: Seen) => `${s.surface} / ${s.state}`;
const lines = (s: Seen, role: string) => s.lines.filter((l) => l.role === role).map((l) => l.text);

// Rule 10: at most 60 open words on a dialog without a question, 100 with
// one, and 30 more for each further question or field group (the backup
// tick with its hint is one); at most 50 on a Done view.
function budget(s: Seen): number {
  if (s.kind === "done") return 50;
  return (s.questions === 0 ? 60 : 100 + 30 * (s.questions - 1)) + 30 * s.groups;
}

describe("the 24 surfaces, each in its counted state", () => {
  it("builds every surface, the state judge.md counts among its states", () => {
    expect([...new Set(all.map((s) => s.surface))].sort()).toEqual([...KEYS].sort());
    for (const k of KEYS) expect(all.filter((s) => s.surface === k && s.counted), k).toHaveLength(k === "vault-titles" ? 0 : 1);
  });
});

describe("rule 10, the open words", () => {
  for (const s of all.filter((x) => x.kind !== "page")) {
    it(`${name(s)}: ${wc(openOf(s))} open words, at most ${budget(s)}`, () => {
      expect(wc(openOf(s))).toBeLessThanOrEqual(budget(s));
    });
  }

  for (const s of all.filter((x) => x.kind === "page")) {
    it(`${name(s)}: every row line at most 14 words`, () => {
      for (const r of lines(s, "row")) expect(wc(r), r).toBeLessThanOrEqual(14);
    });
  }
});

// The password's row (ruled 2026-12-06): off on a vault that has a YubiKey,
// its line says turning it on is recommended, open on the row; on, the
// state alone.
describe("the password's row, recommended while off beside a YubiKey", () => {
  const rowOf = (state: string) => lines(all.find((s) => s.surface === "vault-page" && s.state === state)!, "row");
  it("says turning it on is recommended while it is off, within the row's 14 words", () => {
    const off = rowOf("a YubiKey and 2 recovery keys, the password off");
    expect(off).toContain("Off. Turning it on is recommended.");
    for (const r of off) expect(wc(r), r).toBeLessThanOrEqual(14);
  });
  it("says the state alone while it is on, and on recovery keys alone", () => {
    expect(rowOf("a YubiKey and 2 recovery keys, the password on")).toContain("On");
    for (const st of ["a YubiKey and 2 recovery keys, the password on", "a vault of recovery keys alone, no backup"]) {
      expect(rowOf(st).join(" | "), st).not.toMatch(/recommended/i);
    }
  });
});

describe("rule 1, the shape", () => {
  for (const s of all.filter((x) => x.kind !== "page")) {
    it(`${name(s)}: a body of at most 2 sentences and 32 words, at most one bar of at most 2 sentences and 35 words, at most one Next line of at most 20`, () => {
      // A body may stand as two paragraphs (the reveal's two consequences,
      // ruled verbatim): each at most 2 sentences, together at most 32.
      const body = lines(s, "body");
      for (const b of body) expect(sentences(b), b).toBeLessThanOrEqual(2);
      expect(wc(body.join(" ")), body.join(" ")).toBeLessThanOrEqual(32);
      const bars = lines(s, "bar");
      expect(bars.length, bars.join(" | ")).toBeLessThanOrEqual(1);
      for (const b of bars) {
        expect(sentences(b), b).toBeLessThanOrEqual(2);
        expect(wc(b), b).toBeLessThanOrEqual(35);
      }
      const next = lines(s, "next");
      expect(next.length, next.join(" | ")).toBeLessThanOrEqual(1);
      for (const n of next) {
        expect(n.startsWith("Next: "), n).toBe(true);
        expect(wc(n), n).toBeLessThanOrEqual(20);
      }
    });
  }

  it("the Vault page's bars, each at most 2 sentences and 35 words", () => {
    const page = all.find((s) => s.surface === "vault-page")!;
    for (const b of lines(page, "bar")) {
      expect(sentences(b), b).toBeLessThanOrEqual(2);
      expect(wc(b), b).toBeLessThanOrEqual(35);
    }
  });
});

describe("rule 3 and rule 9, the second lines", () => {
  for (const s of all.filter((x) => x.options.length)) {
    it(`${name(s)}: the cautious answer's line at most 15 words, every other second line at most 12, every option of a group with one or none`, () => {
      for (const c of lines(s, "cautious")) {
        expect(c.startsWith("Re-keys the vault."), c).toBe(true);
        expect(wc(c), c).toBeLessThanOrEqual(15);
      }
      for (const o of lines(s, "second")) expect(wc(o), o).toBeLessThanOrEqual(12);
      for (const g of s.options) {
        const drawn = g.filter((t) => t !== "").length;
        expect(drawn === 0 || drawn === g.length, JSON.stringify(g)).toBe(true);
      }
      // The other answer's line is always the same words.
      if (lines(s, "cautious").length) expect(lines(s, "second")).toContain("The vault keeps its key.");
    });
  }
});

describe("rule 8, the greyed titles", () => {
  const titles = [...new Set(all.flatMap((s) => s.greyed))];
  it("reads a greyed title on every vault-titles state", () => {
    for (const s of all.filter((x) => x.surface === "vault-titles" && !x.state.startsWith("the blocked row"))) expect(s.greyed.length, s.state).toBeGreaterThan(0);
  });
  for (const t of titles) {
    it(`"${t}": one sentence of at most 10 words`, () => {
      expect(sentences(t)).toBe(1);
      expect(wc(t)).toBeLessThanOrEqual(10);
    });
  }
  it("the blocked row says the way on its line, with its button", () => {
    const s = all.find((x) => x.state.startsWith("the blocked row"))!;
    expect(s.rendered).toContain("Off. Add a recovery key to turn it on. Add a recovery key…");
  });
});

describe("rule 7, the 'i'", () => {
  for (const s of all.filter((x) => x.kind !== "page")) {
    it(`${name(s)}: at most 2 'i', at most 1 per control`, () => {
      expect(s.tips.length).toBeLessThanOrEqual(2);
      const controls = s.tips.map((t) => t.control);
      expect(new Set(controls).size).toBe(controls.length);
    });
  }
  for (const t of tipStrings()) {
    it(`${t.key}: one paragraph of at most 50 words, no link, named About and at most 4 words`, () => {
      expect(wc(t.text)).toBeLessThanOrEqual(50);
      expect(t.text).not.toMatch(/\n|https?:|www\.|<a\b/);
      expect(t.name).toMatch(/^About /);
      expect(wc(t.name) - 1).toBeLessThanOrEqual(4);
    });
  }
  it("every 'i' drawn holds one of the 7 tips", () => {
    const texts = tipStrings().map((t) => t.text);
    for (const s of all) for (const t of s.tips) expect(texts, `${name(s)}: ${t.name}`).toContain(t.text);
  });
  it("draws no 'i' on the lock screen, a reveal or a Done view", () => {
    for (const s of all.filter((x) => x.surface.startsWith("lock-") || x.surface.startsWith("reveal-") || x.kind === "done")) expect(s.tips, name(s)).toEqual([]);
  });
});
