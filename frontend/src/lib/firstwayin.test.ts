import { describe, expect, it } from "vitest";
import { ENTANGLE_DEFAULT, PEEK_DEFAULT, PEEK_KEY, asksPassword, begin, keepsPassword, nextLine, peekAfter, peekKey, peekKeyOf, peekName, problems, refuses, shown, tickHint } from "./firstwayin";
import type { FirstForm } from "./firstwayin";
import { firstMethodCopy, keyHint, keyNames, lockCopy, vaultCopy } from "./strings";
import { CONFIRM_SECRET, PASSWORD_RULE, REQUIRED } from "./validate";

// The first unlock method's cards (APP.md §6, ruled 2026-10-17): which card
// is open and what it shows, what Continue refuses, what the line under
// the cards says, and what the ceremony is started with.

const form = (over: Partial<FirstForm> = {}): FirstForm => ({ method: "", entangle: false, password: "", again: "", ...over });

describe("the cards", () => {
  it("show nothing but their lines until one is chosen", () => {
    expect(shown("", false)).toEqual({ tick: false, password: false });
    expect(shown("", true)).toEqual({ tick: false, password: false });
  });

  it("open the YubiKey on its tick, and the password under the tick only when ticked", () => {
    expect(shown("token", false)).toEqual({ tick: true, password: false });
    expect(shown("token", true)).toEqual({ tick: true, password: true });
  });

  it("open the Password card on the two fields, whatever the YubiKey's tick says", () => {
    expect(shown("password", false)).toEqual({ tick: false, password: true });
    expect(shown("password", true)).toEqual({ tick: false, password: true });
    expect(asksPassword("password", true)).toBe(true);
    expect(asksPassword("token", false)).toBe(false);
    expect(asksPassword("", true)).toBe(false);
  });

  it("keep the typed password only while the same card keeps asking for it", () => {
    expect(keepsPassword({ method: "password", entangle: false }, { method: "password", entangle: true })).toBe(true);
    expect(keepsPassword({ method: "token", entangle: true }, { method: "token", entangle: true })).toBe(true);
    // The tick taken off, the card changed, either way: the fields clear.
    expect(keepsPassword({ method: "token", entangle: true }, { method: "token", entangle: false })).toBe(false);
    expect(keepsPassword({ method: "token", entangle: true }, { method: "password", entangle: true })).toBe(false);
    expect(keepsPassword({ method: "password", entangle: false }, { method: "token", entangle: true })).toBe(false);
  });
});

// The owner's ruling (ruled 2026-12-06): the password with every YubiKey
// is on by default, can be turned off, and is marked recommended.
describe("the password with every YubiKey, on by default", () => {
  it("starts ticked, so the YubiKey card opens on the password pair", () => {
    expect(ENTANGLE_DEFAULT).toBe(true);
    expect(shown("token", ENTANGLE_DEFAULT)).toEqual({ tick: true, password: true });
    // A YubiKey chosen with the tick as it opens asks for the password.
    expect(refuses(form({ method: "token", entangle: ENTANGLE_DEFAULT }))).toBe(true);
    expect(problems(form({ method: "token", entangle: ENTANGLE_DEFAULT })).password).toBe(REQUIRED);
  });

  it("keeps the tick as the user left it when the card changes and comes back, the typed words cleared", () => {
    // To Password and back: the tick is not reseeded (the form's entangle
    // is untouched), and the fields the YubiKey's card showed are cleared.
    expect(keepsPassword({ method: "token", entangle: true }, { method: "password", entangle: true })).toBe(false);
    expect(keepsPassword({ method: "password", entangle: true }, { method: "token", entangle: true })).toBe(false);
    expect(keepsPassword({ method: "password", entangle: false }, { method: "token", entangle: false })).toBe(false);
    // The tick taken off clears the pair, so putting it back asks again
    // from empty fields.
    expect(keepsPassword({ method: "token", entangle: true }, { method: "token", entangle: false })).toBe(false);
  });

  it("says what is given up in the hint's place while it is off, and the vault's reach while it is on", () => {
    expect(tickHint(true)).toBe(firstMethodCopy.entangleHint);
    expect(tickHint(false)).toBe(firstMethodCopy.entangleOff);
    expect(firstMethodCopy.entangleOff).toBe("Without it, a YubiKey and its PIN alone open this vault.");
    expect(firstMethodCopy.entangleHint).toBe("A recovery key never asks for it.");
    // One line in each state (ruled 2026-12-06): one sentence each.
    for (const on of [true, false]) expect(tickHint(on).split(/[.?!;]\s/).length).toBe(1);
  });

  it("marks the tick recommended, and never says the word twice in the YubiKey's card", () => {
    expect(lockCopy.entangleTick).toBe("Password with every YubiKey (recommended)");
    // The tick is the setting's own name, the one the Vault page's row
    // says, with the mark (ruled 2026-12-06).
    expect(lockCopy.entangleTick).toBe(`${vaultCopy.password} (recommended)`);
    const times = (t: string) => (t.match(/recommended/gi) ?? []).length;
    // Closed, the card's line ranks the cards; open, it folds away
    // (FirstWayIn) and the tick carries the word: once in the open card.
    expect(firstMethodCopy.token.line).toBe("PIN and touch. Recommended.");
    expect(Object.keys(firstMethodCopy.token)).toEqual(["title", "line"]);
    for (const on of [true, false]) expect(times([lockCopy.entangleTick, tickHint(on)].join(" "))).toBe(1);
  });

  it("starts the ceremony with the tick on for a YubiKey once the password is typed, and off only when taken off", () => {
    expect(begin(form({ method: "token", entangle: ENTANGLE_DEFAULT, password: "long enough", again: "long enough" }))).toEqual({ kind: "token", label: "", entangle: true, password: "long enough" });
    expect(begin(form({ method: "token", entangle: false }))).toEqual({ kind: "token", label: "", entangle: false, password: "" });
  });
});

describe("what Continue refuses", () => {
  it("refuses with no card chosen, and says so on the group", () => {
    expect(refuses(form())).toBe(true);
    expect(problems(form()).method).toBe(firstMethodCopy.chooseOne);
    expect(begin(form())).toBeNull();
  });

  it("takes a YubiKey with nothing typed, and asks it no name", () => {
    expect(refuses(form({ method: "token" }))).toBe(false);
    expect(begin(form({ method: "token" }))).toEqual({ kind: "token", label: "", entangle: false, password: "" });
  });

  // The name field left the cards (ruled 2026-12-10, the owner: naming
  // can wait until the user needs it and renames): the label goes empty
  // for a YubiKey, always, and the core names it by its serial
  // (internal/app/keys.go keyName, taken for an empty label at the
  // enrolment); begin takes no label at all.
  it("sends a YubiKey's label empty, so the core names it by its serial", () => {
    expect(begin.length).toBe(1);
    for (const entangle of [true, false]) {
      const b = begin(form({ method: "token", entangle, password: "long enough", again: "long enough" }));
      expect(b?.label).toBe("");
    }
    expect(Object.keys(shown("token", true)).sort()).toEqual(["password", "tick"]);
  });

  it("marks both fields of an empty password, and only what is wrong", () => {
    expect(problems(form({ method: "password" }))).toEqual({ method: "", password: REQUIRED, again: REQUIRED });
    expect(problems(form({ method: "password", password: "short", again: "short" }))).toEqual({ method: "", password: PASSWORD_RULE, again: "" });
    expect(problems(form({ method: "password", password: "long enough", again: "long enougH" }))).toEqual({ method: "", password: "", again: CONFIRM_SECRET });
    expect(refuses(form({ method: "password", password: "long enough", again: "long enough" }))).toBe(false);
  });

  it("counts the minimum in characters, not bytes", () => {
    expect(problems(form({ method: "password", password: "密码密码密码密码", again: "密码密码密码密码" })).password).toBe("");
    expect(problems(form({ method: "password", password: "密码密码密码密", again: "密码密码密码密" })).password).toBe(PASSWORD_RULE);
  });

  it("asks the YubiKey's password only when ticked", () => {
    expect(refuses(form({ method: "token", entangle: true }))).toBe(true);
    expect(refuses(form({ method: "token", entangle: true, password: "long enough", again: "long enough" }))).toBe(false);
    // Unticked, what the hidden fields hold is nothing to judge.
    expect(problems(form({ method: "token", password: "x", again: "y" }))).toEqual({ method: "", password: "", again: "" });
  });
});

describe("what the ceremony is started with", () => {
  it("names a password unlock method Password", () => {
    expect(begin(form({ method: "password", password: "long enough", again: "long enough" }))).toEqual({ kind: "password", label: "Password", entangle: false, password: "long enough" });
  });

  it("carries the tick for a YubiKey alone, with the password held beside it", () => {
    expect(begin(form({ method: "token", entangle: true, password: "long enough", again: "long enough" }))).toEqual({ kind: "token", label: "", entangle: true, password: "long enough" });
    expect(begin(form({ method: "password", entangle: true, password: "long enough", again: "long enough" }))?.entangle).toBe(false);
  });

  it("holds no password for a YubiKey without the tick, whatever the fields kept", () => {
    expect(begin(form({ method: "token", password: "long enough", again: "long enough" }))?.password).toBe("");
  });
});

describe("the line under the cards", () => {
  it("is empty until a card is chosen", () => {
    expect(nextLine("")).toBe("");
    expect(nextLine("", "adopt")).toBe("");
  });

  it("says what comes next, by the choice", () => {
    expect(nextLine("token")).toBe("Next: the YubiKey's PIN and a touch, then your recovery key, shown once.");
    expect(nextLine("password")).toBe("Next: your recovery key is shown once.");
  });

  it("puts the backup's own recovery key first for an adopted backup, and shows none", () => {
    for (const m of ["token", "password"] as const) {
      expect(nextLine(m, "adopt")).toMatch(/^Next: the backup's recovery key/);
      expect(nextLine(m, "adopt")).not.toMatch(/shown once/);
    }
  });
});

// The line under the cards is a caption in the dialog's 412 px measure
// (ruled 2026-10-17). Measured in Edge on 2026-10-17, the caption averages
// under 5.4 px a character, so a line of 410 px holds about 76 characters.
// A budget in characters keeps the copy from outgrowing it.
const CAPTION_LINE = 76;

describe("the recovery key's caption", () => {
  // Cut by the plain-words ruling (2026-11-29): the Next line says the
  // recovery key, so no caption under the cards says it again.
  it("is gone, and the Next line says the recovery key instead", () => {
    expect(Object.keys(firstMethodCopy)).not.toContain("recoveryMade");
    expect(Object.keys(firstMethodCopy)).not.toContain("recoveryKept");
    for (const m of ["token", "password"] as const) {
      expect(nextLine(m, "create")).toMatch(/recovery key(,| is) shown once\.$/);
      expect(nextLine(m, "adopt")).toMatch(/^Next: the backup's recovery key/);
    }
  });
});

describe("the next line's shape", () => {
  const all = (["create", "adopt"] as const).flatMap((c) => (["token", "password"] as const).map((m) => nextLine(m, c)));

  it("is one statement that begins with Next and ends with a full stop", () => {
    for (const t of all) {
      expect(t).toMatch(/^Next: [a-z]/);
      expect(t.endsWith(".")).toBe(true);
    }
  });

  // One caption line each (ruled 2026-12-06: the YubiKey's create line
  // took two, and the create dialog scrolled at the window's first size).
  it("takes one caption line, whatever the choice", () => {
    for (const t of all) expect(t.length, t).toBeLessThanOrEqual(CAPTION_LINE);
  });
});

// The eyes of a new password's pair (ruled 2026-12-10, in the real window;
// each row its own state, ruled 2026-12-10 in the second hardware pass,
// where one state for the pair stood until then): both hidden as every
// pair opens, a press turning its own row alone, and each row hidden
// again by everything else that happens to the pair.
describe("the pair's eyes", () => {
  const both = (first: boolean, again: boolean) => ({ first, again });
  it("opens with both rows hidden", () => {
    expect(PEEK_DEFAULT).toEqual(both(false, false));
    expect(Object.isFrozen(PEEK_DEFAULT)).toBe(true);
  });
  it("turns the row pressed, either way, and never the other", () => {
    expect(peekAfter(both(false, false), "press", "first")).toEqual(both(true, false));
    expect(peekAfter(both(false, false), "press", "again")).toEqual(both(false, true));
    expect(peekAfter(both(true, false), "press", "again")).toEqual(both(true, true));
    expect(peekAfter(both(true, true), "press", "first")).toEqual(both(false, true));
    expect(peekAfter(both(false, true), "press", "again")).toEqual(both(false, false));
    // The state given is not changed in place.
    const p = both(false, false);
    peekAfter(p, "press", "first");
    expect(p).toEqual(both(false, false));
  });
  it("hides each row by itself on every other event, and keeps both hidden", () => {
    for (const e of ["sent", "closed", "untick", "away", "locked"] as const) {
      for (const p of [both(true, true), both(true, false), both(false, true), both(false, false)]) {
        expect(peekAfter(p, e)).toEqual(both(false, false));
        expect(peekAfter(p, e, "again")).toEqual(both(false, false));
      }
    }
  });
  it("is named by what a press does to its own row, with the key, from strings.ts", () => {
    expect(peekName(false)).toBe(keyHint(firstMethodCopy.showPassword, keyNames.peek));
    expect(peekName(true)).toBe(keyHint(firstMethodCopy.hidePassword, keyNames.peek));
    expect(peekName(false)).toBe("Show password (Alt+F8)");
    expect(peekName(true)).toBe("Hide password (Alt+F8)");
    expect(PEEK_KEY).toBe("Alt+F8");
  });
  it("takes Alt+F8 alone as the eye's key: no other modifier, no other key, not while composing", () => {
    const k = (over: Partial<Parameters<typeof peekKey>[0]> = {}) => ({ key: "F8", alt: true, ctrl: false, shift: false, meta: false, ...over });
    expect(peekKey(k())).toBe(true);
    expect(peekKey(k({ alt: false }))).toBe(false);
    expect(peekKey(k({ ctrl: true }))).toBe(false);
    expect(peekKey(k({ shift: true }))).toBe(false);
    expect(peekKey(k({ meta: true }))).toBe(false);
    expect(peekKey(k({ composing: true }))).toBe(false);
    for (const key of ["F7", "F9", "f", "Enter", "Escape", "Alt"]) expect(peekKey(k({ key }))).toBe(false);
    expect(peekKeyOf({ key: "F8", altKey: true, ctrlKey: false, shiftKey: false, metaKey: false, isComposing: false })).toBe(true);
    expect(peekKeyOf({ key: "F8", altKey: false, ctrlKey: false, shiftKey: false, metaKey: false, isComposing: false })).toBe(false);
  });
});
