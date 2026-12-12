import { describe, expect, it } from "vitest";
import { BAND_PLAY_MS, BAND_STEPS, SAVED_PATH_MAX, band, bandPlays, bandShows, bandStageAt, bandTakes, digitsOnly, keepBand, keepTitle, keptSomehow, pickGroups, quietLine, readbackMark, ways } from "./reveal";
import { FAST, GAP, LEAVE, SETTLE } from "./motion";
import { revealCopy } from "./strings";
import { staysUnlocked } from "./foot";

const none = { savedTo: "", printed: false, wroteDown: false };
const row = (k: typeof none) => ways(k).map((b) => `${b.accent ? "*" : ""}${b.label}`);
const foot = (k: typeof none) => `${band(k).accent ? "*" : ""}${band(k).label}`;

// "None asks a second time" (APP.md §6, ruled 2026-09-09): each of the
// three ways out counts at once, and from the first of them *Done* leads.
describe("the reveal's done state", () => {
  it("is not reached by showing the key alone", () => {
    expect(keptSomehow(none)).toBe(false);
  });
  it("is reached by a save the core acknowledged", () => {
    expect(keptSomehow({ ...none, savedTo: "D:\\Safe\\key.txt" })).toBe(true);
  });
  it("is reached by pressing Print…, with nothing read of what happened there", () => {
    expect(keptSomehow({ ...none, printed: true })).toBe(true);
  });
  it("is reached by *I have written it down*, with no second dialog", () => {
    expect(keptSomehow({ ...none, wroteDown: true })).toBe(true);
  });
  it("is not reached by a path the shell handed back empty", () => {
    expect(keptSomehow({ ...none, savedTo: "   " })).toBe(false);
  });
});

// The band (direction 9, ruled 2026-10-18): Print… suggested first, then
// the text file, then the written-down way; after any of them, Done.
describe("the reveal's ways and its band", () => {
  it("suggests the print in the row before anything is done, with the one statement in the band", () => {
    expect(row(none)).toEqual(["*Print…", "Save as a text file…"]);
    expect(foot(none)).toBe("I have written it down");
    expect(band(none).act).toBe("wrote");
  });
  it("turns the band into Done after a print, the row worded again", () => {
    expect(row({ ...none, printed: true })).toEqual(["Print again…", "Save as a text file…"]);
    expect(foot({ ...none, printed: true })).toBe("*Done");
  });
  it("turns the band into Done after a save", () => {
    expect(row({ ...none, savedTo: "E:\\key.txt" })).toEqual(["Print…", "Save again…"]);
    expect(foot({ ...none, savedTo: "E:\\key.txt" })).toBe("*Done");
  });
  it("turns the band into Done after *I have written it down*, which then closes", () => {
    expect(row({ ...none, wroteDown: true })).toEqual(["Print…", "Save as a text file…"]);
    expect(band({ ...none, wroteDown: true }).act).toBe("done");
  });
  it("has exactly one accent across the row and the band", () => {
    for (const k of [none, { ...none, printed: true }, { ...none, savedTo: "x" }, { ...none, savedTo: "x", printed: true, wroteDown: true }]) {
      const accents = [...ways(k), band(k)].filter((x) => x.accent).length;
      expect(accents).toBe(1);
    }
  });
});

// Keep mode (APP.md §13, ruled 2026-10-27, R-B): a replacement's new key,
// shown before it is the vault's. Each way counts at once with no second
// confirmation, the band goes on to the next key, and Cancel is the one
// way out.
describe("keep mode's band", () => {
  const kb = (k: typeof none, o: Partial<{ last: boolean; gone: boolean; stay: boolean }> = {}) =>
    keepBand(k, { last: false, gone: false, stay: false, ...o }).map((b) => `${b.accent ? "*" : ""}${b.subtle ? "~" : ""}${b.label}`);
  it("offers I have written it down and Cancel before any way is taken", () => {
    expect(kb(none)).toEqual(["I have written it down", "Cancel"]);
    expect(keepBand(none, { last: false, gone: false, stay: false }).map((b) => b.act)).toEqual(["wrote", "cancel"]);
  });
  it("goes on at once after any way, with no second confirmation", () => {
    for (const k of [{ ...none, wroteDown: true }, { ...none, printed: true }, { ...none, savedTo: "E:\\key.txt" }]) {
      expect(kb(k)).toEqual(["*Next recovery key", "Cancel"]);
      expect(kb(k, { last: true })).toEqual(["*Continue", "Cancel"]);
    }
    expect(keepBand({ ...none, wroteDown: true }, { last: false, gone: false, stay: false })[0].act).toBe("next");
  });
  it("leaves Cancel alone when the key could not be shown", () => {
    expect(kb(none, { gone: true })).toEqual(["Cancel"]);
    expect(kb({ ...none, wroteDown: true }, { gone: true, stay: true })).toEqual(["Cancel"]);
  });
  it("carries Stay unlocked in the idle deadline's last minute only, subtle, before Cancel", () => {
    const at = 1_760_000_000;
    const stay = staysUnlocked(at, 0, (at - 30) * 1000);
    expect(stay).toBe(true);
    expect(staysUnlocked(at, 0, (at - 120) * 1000)).toBe(false);
    expect(kb(none, { stay })).toEqual(["I have written it down", "~Stay unlocked", "Cancel"]);
    expect(kb({ ...none, printed: true }, { stay, last: true })).toEqual(["*Continue", "~Stay unlocked", "Cancel"]);
  });
  it("has one accent across the row and the band", () => {
    for (const k of [none, { ...none, printed: true }, { ...none, wroteDown: true }]) {
      const accents = [...ways(k), ...keepBand(k, { last: false, gone: false, stay: true })].filter((x) => x.accent).length;
      expect(accents).toBe(1);
    }
  });
  it("leaves the ordinary showing's band as it was", () => {
    expect(foot(none)).toBe("I have written it down");
    expect(foot({ ...none, wroteDown: true })).toBe("*Done");
  });
  it("titles a new key by its place, and one key in the singular", () => {
    expect(keepTitle(1, 2)).toBe("New recovery key 1 of 2");
    expect(keepTitle(2, 2)).toBe("New recovery key 2 of 2");
    expect(keepTitle(1, 1)).toBe("Your new recovery key");
  });
});

describe("the readback's two groups", () => {
  const seq = (...xs: number[]) => {
    let i = 0;
    return () => xs[i++ % xs.length];
  };
  it("draws two distinct groups, in sheet order", () => {
    expect(pickGroups(seq(0, 0))).toEqual([0, 1]);
    expect(pickGroups(seq(0.99, 0.99))).toEqual([6, 7]);
    expect(pickGroups(seq(0.5, 0.0))).toEqual([0, 4]);
    expect(pickGroups(seq(0.5, 0.5))).toEqual([3, 4]);
  });
  it("never draws the same group twice, whatever the random says", () => {
    for (let a = 0; a < 1; a += 0.05) {
      for (let b = 0; b < 1; b += 0.05) {
        const [x, y] = pickGroups(seq(a, b));
        expect(x).toBeLessThan(y);
        expect(x).toBeGreaterThanOrEqual(0);
        expect(y).toBeLessThan(8);
      }
    }
  });
  it("stays in range for a random that returns 1", () => {
    const [x, y] = pickGroups(seq(1, 1));
    expect([x, y]).toEqual([6, 7]);
  });
});

describe("a readback field", () => {
  it("holds digits only, at most six", () => {
    expect(digitsOnly("123 456")).toBe("123456");
    expect(digitsOnly("12a3")).toBe("123");
    // A fullwidth digit is the digit it is (ruled 2026-12-12).
    expect(digitsOnly("\uff11\uff122\uff19")).toBe("1229");
    expect(digitsOnly("\u5bc6\uff10 7")).toBe("07");
    expect(digitsOnly("1234567")).toBe("123456");
  });
  it("marks nothing before six digits are typed", () => {
    expect(readbackMark("", "123456")).toBe("");
    expect(readbackMark("12345", "999999")).toBe("");
  });
  it("ticks six digits that match, and marks six that do not", () => {
    expect(readbackMark("123456", "123456")).toBe("tick");
    expect(readbackMark("123465", "123456")).toBe("bad");
  });
});

// The band's play (ruled 2026-12-10, in the real window, the owner's own
// idea): no bars on the screen; the band's one button says a way was taken.
describe("the band's play", () => {
  it("runs the label out, the tick in, the one pause, then the next state, on the motion tokens alone", () => {
    expect(BAND_STEPS).toEqual([["leave", LEAVE], ["tick", FAST], ["hold", SETTLE], ["clear", GAP], ["arrive", FAST]]);
    expect(BAND_PLAY_MS).toBe(LEAVE + FAST + SETTLE + GAP + FAST);
    expect(BAND_PLAY_MS).toBe(760);
  });
  it("names the stage at each moment of the play", () => {
    expect(bandStageAt(0)).toBe("leave");
    expect(bandStageAt(LEAVE - 1)).toBe("leave");
    expect(bandStageAt(LEAVE)).toBe("tick");
    expect(bandStageAt(LEAVE + FAST)).toBe("hold");
    expect(bandStageAt(LEAVE + FAST + SETTLE)).toBe("clear");
    expect(bandStageAt(LEAVE + FAST + SETTLE + GAP)).toBe("arrive");
    expect(bandStageAt(BAND_PLAY_MS)).toBe("done");
  });
  it("plays once, from the label, for each of the three ways", () => {
    expect(bandPlays("ask", keptSomehow({ ...none, wroteDown: true }), false)).toBe("play");
    expect(bandPlays("ask", keptSomehow({ ...none, savedTo: "E:\\key.txt" }), false)).toBe("play");
    expect(bandPlays("ask", keptSomehow({ ...none, printed: true }), false)).toBe("play");
  });
  it("plays nothing before a way is taken, mid-play, or once the next state stands", () => {
    expect(bandPlays("ask", false, false)).toBe("stay");
    for (const s of ["leave", "tick", "hold", "clear", "arrive", "done"] as const) expect(bandPlays(s, true, false)).toBe("stay");
  });
  it("changes the label at once under reduced motion", () => {
    expect(bandPlays("ask", true, true)).toBe("jump");
  });
  it("takes a press only before the play and once it has ended", () => {
    expect(bandTakes("ask")).toBe(true);
    expect(bandTakes("done")).toBe(true);
    for (const s of ["leave", "tick", "hold", "clear", "arrive"] as const) expect(bandTakes(s)).toBe(false);
  });
  it("never takes the second click of a double click, so one under reduced motion closes nothing", () => {
    // Under reduced motion the first click jumps the stage to done at once;
    // the second click (detail 2) finds Done standing and must not press it.
    expect(bandPlays("ask", true, true)).toBe("jump");
    expect(bandTakes("ask", 1)).toBe(true);
    expect(bandTakes("done", 2)).toBe(false);
    expect(bandTakes("done", 3)).toBe(false);
    expect(bandTakes("ask", 2)).toBe(false);
    // A later single click, and a key press (detail 0), still close.
    expect(bandTakes("done", 1)).toBe(true);
    expect(bandTakes("done", 0)).toBe(true);
  });
  it("draws one face at a time, the accent arriving with the next state, the name changing once", () => {
    expect(bandShows("ask")).toEqual({ label: true, tick: false, next: false, accent: false, named: "label" });
    expect(bandShows("leave")).toEqual({ label: false, tick: false, next: false, accent: false, named: "label" });
    expect(bandShows("tick")).toEqual({ label: false, tick: true, next: false, accent: false, named: "label" });
    expect(bandShows("hold")).toEqual({ label: false, tick: true, next: false, accent: false, named: "label" });
    expect(bandShows("clear")).toEqual({ label: false, tick: false, next: false, accent: false, named: "label" });
    expect(bandShows("arrive")).toEqual({ label: false, tick: false, next: true, accent: true, named: "next" });
    expect(bandShows("done")).toEqual({ label: false, tick: false, next: true, accent: true, named: "next" });
  });
  it("ends where band and keepBand end", () => {
    expect(band({ ...none, wroteDown: true }).label).toBe(revealCopy.done);
    expect(keepBand({ ...none, wroteDown: true }, { last: false, gone: false, stay: false })[0].label).toBe(revealCopy.next);
    expect(keepBand({ ...none, wroteDown: true }, { last: true, gone: false, stay: false })[0].label).toBe(revealCopy.continue);
  });
});

// Where a saved file went (ruled 2026-12-10): the quiet line under the ways
// says it in the caution's place; a print and written down add nothing.
describe("the quiet line", () => {
  it("is the text file's caution before a save, whatever else was done", () => {
    expect(quietLine("")).toEqual({ text: revealCopy.textFileHint, title: "" });
    expect(quietLine("   ")).toEqual({ text: revealCopy.textFileHint, title: "" });
  });
  it("says where the file went, with the same caution, after a save", () => {
    expect(quietLine("E:\\Keys\\key.txt")).toEqual({ text: "Saved to E:\\Keys\\key.txt. Keep it off this PC and out of synced folders.", title: "" });
  });
  it("cuts a long path in the middle, keeping its drive and its file, the whole path its title", () => {
    const long = "D:\\Users\\someone\\OneDrive - Contoso Corporation Limited\\Documents\\Keys and sheets\\2026\\Enfold Keystore Recovery Key 4F2A-91C0.txt";
    const q = quietLine(long);
    expect(q.title).toBe(long);
    expect(q.text.startsWith("Saved to D:\\")).toBe(true);
    expect(q.text).toContain("…");
    expect(q.text).toContain("Enfold Keystore Recovery Key 4F2A-91C0.txt. Keep it off this PC");
    expect(q.text.length).toBeLessThanOrEqual(revealCopy.savedHint("").length + SAVED_PATH_MAX);
  });
});
