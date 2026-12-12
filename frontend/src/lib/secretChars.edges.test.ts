// lib/secretChars at its edges (no Chinese, Japanese or Korean text or
// punctuation in a secret, ruled 2026-12-11; this table came with the
// review of that change): the first and last code point of every refused
// block, the code point on each side of it, the marks beside the refused
// ones, and the characters that must pass. It also pins the engine trap the
// review found: the five scripts are told by the Unicode Script property,
// which is only as new as the engine's Unicode data, so the ideographs'
// planes are refused by block, which no engine version can move.
import { describe, expect, it } from "vitest";
import { REFUSED_BLOCKS, refusedChar, refusedIn } from "./secretChars";

const hex = (cp: number) => "U+" + cp.toString(16).toUpperCase().padStart(4, "0");

describe("the refused blocks, at their edges", () => {
  it("refuses the first and last code point of every block", () => {
    for (const [a, z] of REFUSED_BLOCKS) {
      expect(refusedChar(a), hex(a)).toBe(true);
      expect(refusedChar(z), hex(z)).toBe(true);
    }
  });

  it("takes the code point just outside a block where no refused script stands", () => {
    // Before and after each block, by hand: U+2E7F (Supplemental
    // Punctuation), U+2FE0 (unassigned), U+2FEF (unassigned), U+318F
    // (unassigned, the last of the Hangul compatibility jamo's block),
    // U+FE0F (a variation selector), U+FE20 (a combining half mark),
    // U+FE2F, U+FE70 (Arabic), U+FFF0; and beside the five blocks added
    // on 2026-12-12, U+1D35F (unassigned, after the Tai Xuan Jing
    // symbols), U+1D380 (unassigned), U+1F1FF (the regional indicator Z,
    // half of a flag) and U+1F300 (an emoji, the cyclone). U+3190 (Kanbun)
    // passed until then: its block is refused whole now.
    for (const cp of [0x2e7f, 0x2fe0, 0x2fef, 0x318f, 0xfe0f, 0xfe20, 0xfe2f, 0xfe70, 0xfff0, 0x1d35f, 0x1d380, 0x1f1ff, 0x1f300]) {
      expect(refusedChar(cp), hex(cp)).toBe(false);
    }
    // Refused beside a block by a script or a block of their own: U+31A0
    // and U+31BF (Bopomofo Extended), U+31F0 and U+31FF (Katakana), and
    // U+3190 itself.
    for (const cp of [0x3190, 0x31a0, 0x31bf, 0x31f0, 0x31ff]) expect(refusedChar(cp), hex(cp)).toBe(true);
  });
});

describe("the marks beside the refused ones pass", () => {
  it("takes the en dash, the horizontal bar, the two-dot leader, the yen sign, the single low quote and the prime", () => {
    for (const cp of [0x2013, 0x2015, 0x2025, 0x00a5, 0x201a, 0x201e, 0x2032, 0x2033, 0x2027, 0x2022, 0x00b6]) {
      expect(refusedChar(cp), hex(cp)).toBe(false);
    }
  });

  it("refuses each ruled mark alone, and a text of permitted marks with one of them", () => {
    for (const cp of [0x2018, 0x2019, 0x201c, 0x201d, 0x2026, 0x2014, 0x00b7]) {
      expect(refusedIn(String.fromCodePoint(0x2013, cp, 0x2015)), hex(cp)).toBe(true);
    }
  });
});

describe("what must pass", () => {
  it("takes ASCII, accented Latin, Cyrillic, Greek, emoji and their sequences", () => {
    const s = [
      "Tr0ub4dor&3 !~",
      String.fromCodePoint(0xe9, 0xc5, 0x0151, 0x1ea1, 0x00df),
      String.fromCodePoint(0x0436, 0x044b, 0x0429, 0x0451),
      String.fromCodePoint(0x03b1, 0x03c9, 0x0394, 0x1f00),
      String.fromCodePoint(0x1f600, 0x1f469, 0x200d, 0x1f4bb, 0x2764, 0xfe0f, 0x1f1eb, 0x1f1f7),
      String.fromCodePoint(0x1f3f4, 0xe0067, 0xe0062, 0xe0065, 0xe006e, 0xe0067, 0xe007f),
    ];
    for (const t of s) expect(refusedIn(t), t).toBe(false);
  });
});

describe("the engine trap", () => {
  it("refuses the ideographs of Extensions B to I in this runtime", () => {
    for (const cp of [0x20000, 0x2a6df, 0x2a700, 0x2b740, 0x2b820, 0x2ceb0, 0x30000, 0x31350, 0x2ebf0]) {
      expect(refusedChar(cp), hex(cp)).toBe(true);
    }
  });
  // CJK Unified Ideographs Extension J (Unicode 17.0, U+323B0 to U+3347F):
  // headless Edge 159 knows it as Han, Node's Unicode 16.0 does not; the
  // planes of the ideographs (U+20000 to U+3FFFF) are refused by block, so
  // it is refused in both (it failed in Node until then, 2026-12-11).
  it("refuses an ideograph of Extension J in every engine, Unicode 16.0 included", () => {
    expect(refusedChar(0x323b0)).toBe(true);
  });
});
