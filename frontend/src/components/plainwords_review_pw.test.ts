// The reviewer's check of the password-on-by-default build (ruled
// 2026-12-06): the import's counted state with the YubiKey's card open and
// its tick on as the dialog opens, the heaviest state the cards can reach
// there, which the kit counts with the cards closed. Its open words are the
// kit's count less the closed card's line, which folds away as the card
// opens (ruled 2026-12-06), plus what the open, ticked card adds, and must
// stay within rule 10's allowance. The open card asks no name since the
// name field left the cards (ruled 2026-12-10), so its label, its
// Optional and its placeholder are no longer among what it adds.
import { describe, expect, it } from "vitest";
import { ENTANGLE_DEFAULT, tickHint } from "../lib/firstwayin";
import { firstMethodCopy, lockCopy, vaultCopy } from "../lib/strings";
import { PASSWORD_RULE } from "../lib/validate";
import { passwordRow } from "../lib/rekey";
import { openOf, surfaces, wc } from "./plainwords.kit";

const all = surfaces();

describe("the import with the YubiKey's card open and ticked", () => {
  const s = all.find((x) => x.surface === "import-replace" && x.counted)!;
  const added = [
    lockCopy.entangleTick,
    tickHint(ENTANGLE_DEFAULT),
    firstMethodCopy.passwordField,
    PASSWORD_RULE,
    firstMethodCopy.again,
  ];
  const words = wc(openOf(s)) - wc(firstMethodCopy.token.line) + added.reduce((n, t) => n + wc(t), 0);
  it(`${words} open words, within 100 + 30 x ${s.groups}`, () => {
    expect(ENTANGLE_DEFAULT).toBe(true);
    expect(words).toBeLessThanOrEqual(100 + 30 * s.groups);
  });
});

describe("the row's line in each state of passwordRow", () => {
  it("is recommended only when off beside a YubiKey, and every line is at most 14 words", () => {
    const states = [
      { on: true, hasHardware: true, hasStandalone: false },
      { on: false, hasHardware: true, hasStandalone: false },
      { on: false, hasHardware: false, hasStandalone: false },
      { on: true, hasHardware: false, hasStandalone: false },
      { on: false, hasHardware: false, hasStandalone: true },
      { on: true, hasHardware: false, hasStandalone: true },
    ];
    for (const f of states) {
      const line = passwordRow(f).line;
      expect(wc(line), line).toBeLessThanOrEqual(14);
      expect(/recommended/i.test(line), JSON.stringify(f)).toBe(!f.on && f.hasHardware);
    }
    expect(wc(vaultCopy.passwordBlocked)).toBeLessThanOrEqual(14);
  });
});
