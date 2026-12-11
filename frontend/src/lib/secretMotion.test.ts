// The typing motion of a secret's field (lib/secretMotion; the typing
// motion, ruled 2026-12-11): its pure arithmetic, and the field's wiring
// driven by a stand-in input in node (no DOM here; the geometry is the
// uimock tour's, tools/uimock/shoot.mjs, in headless Edge).
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { PEEK_DEFAULT, peekAfter } from "./firstwayin";
import { FAST, MOVE, RHYTHM, TURN_OUT, enter } from "./motion";

// The media query as the field reads it, set by hand: no motion by
// default here, reduced where a case says so.
const rm = vi.hoisted(() => ({ reduced: false }));
vi.mock("svelte/motion", () => ({ prefersReducedMotion: { get current() { return rm.reduced; } } }));
import {
  EDGE, LIVE, PAUSE, WATCH, codePoints, edgeShare, editOf, gapOf, pointsOf, secretMotion, secretTurn, secretWritten,
  stepFrom, stepTime, traceAt, traceTime, turnTimes,
} from "./secretMotion";

const source = (Object.values(import.meta.glob("./secretMotion.ts", { query: "?raw", import: "default", eager: true }))[0] as string).replace(/\r\n/g, "\n");
// The code without its comments, for what the code itself does.
const code = source.replace(/\/\/.*$/gm, "");

const sel = (ss: number, se: number, len: number) => ({ ss, se, len });

describe("editOf, the edit from the selection and the length alone", () => {
  it("a key at the end, in the middle, and over a selection traces the inserted run", () => {
    expect(editOf("insertText", sel(5, 5, 5), sel(6, 6, 6))).toEqual({ kind: "ins", at: 5, n: 1 });
    expect(editOf("insertText", sel(2, 2, 5), sel(3, 3, 6))).toEqual({ kind: "ins", at: 2, n: 1 });
    // Four selected, one typed over them: the one inserted.
    expect(editOf("insertText", sel(1, 5, 10), sel(2, 2, 7))).toEqual({ kind: "ins", at: 1, n: 1 });
  });

  it("a paste, a drop, a replacement and a composition's commit are inserts; a composition's own updates are none", () => {
    expect(editOf("insertFromPaste", sel(3, 3, 3), sel(33, 33, 33))).toEqual({ kind: "ins", at: 3, n: 30 });
    expect(editOf("insertFromDrop", sel(0, 0, 0), sel(4, 4, 4))).toEqual({ kind: "ins", at: 0, n: 4 });
    expect(editOf("insertReplacementText", sel(2, 6, 8), sel(5, 5, 7))).toEqual({ kind: "ins", at: 2, n: 3 });
    expect(editOf("insertCompositionText", sel(0, 0, 0), sel(1, 1, 1))).toBeNull();
  });

  it("Backspace, Delete, the word deletes and a cut trace the removed run at the caret after", () => {
    expect(editOf("deleteContentBackward", sel(6, 6, 6), sel(5, 5, 5))).toEqual({ kind: "del", at: 5, n: 1 });
    expect(editOf("deleteContentForward", sel(2, 2, 6), sel(2, 2, 5))).toEqual({ kind: "del", at: 2, n: 1 });
    expect(editOf("deleteWordBackward", sel(9, 9, 9), sel(4, 4, 4))).toEqual({ kind: "del", at: 4, n: 5 });
    expect(editOf("deleteByCut", sel(2, 6, 9), sel(2, 2, 5))).toEqual({ kind: "del", at: 2, n: 4 });
    expect(editOf("deleteByDrag", sel(2, 6, 9), sel(2, 2, 5))).toEqual({ kind: "del", at: 2, n: 4 });
    // A Backspace at the start removes nothing: no trace.
    expect(editOf("deleteContentBackward", sel(0, 0, 4), sel(0, 0, 4))).toBeNull();
  });

  it("undo and redo are told by the lengths: a gain over the restored selection or before the caret, a loss at the caret", () => {
    expect(editOf("historyUndo", sel(10, 10, 10), sel(54, 58, 58))).toEqual({ kind: "ins", at: 54, n: 48 });
    expect(editOf("historyRedo", sel(5, 5, 5), sel(9, 9, 9))).toEqual({ kind: "ins", at: 5, n: 4 });
    expect(editOf("historyUndo", sel(9, 9, 9), sel(5, 5, 5))).toEqual({ kind: "del", at: 5, n: 4 });
    expect(editOf("historyUndo", sel(3, 3, 5), sel(3, 3, 5))).toBeNull();
  });

  it("any other inputType is no edit", () => {
    expect(editOf("formatBold", sel(0, 0, 3), sel(0, 0, 3))).toBeNull();
  });
});

describe("code points, so the hidden trace sits under the right bullet", () => {
  const astral = "ab\u{1F600}cd"; // one emoji: two UTF-16 units, one bullet
  it("counts an astral character once", () => {
    expect(astral.length).toBe(6);
    expect(codePoints(astral)).toBe(5);
    expect(codePoints(astral, 4)).toBe(3);
    expect(codePoints(astral, 6, 4)).toBe(2);
    // A low surrogate standing alone is one.
    expect(codePoints("\uDC00a")).toBe(2);
  });

  it("places a key typed after the emoji on the fourth bullet's right, not the fifth", () => {
    // "ab😀c" + "d": the d at UTF-16 index 5, code point 4.
    expect(pointsOf(astral, { kind: "ins", at: 5, n: 1 }, 4)).toEqual({ at: 4, n: 1 });
    // The emoji itself inserted: two units, one bullet.
    expect(pointsOf(astral, { kind: "ins", at: 2, n: 2 }, 4)).toEqual({ at: 2, n: 1 });
    // The emoji removed by one Backspace: from 5 code points to 4, at 2.
    expect(pointsOf("abcd", { kind: "del", at: 2, n: 2 }, 5)).toEqual({ at: 2, n: 1 });
  });
});

describe("the rhythm: the last state at once when the next key comes", () => {
  it("the step lasts FAST, cut to RHYTHM of the last gap between keys", () => {
    expect(RHYTHM).toBe(0.75);
    expect(stepTime(Infinity, false)).toBe(FAST);
    expect(stepTime(110, false)).toBe(Math.min(FAST, 82.5));
    expect(stepTime(33, false)).toBeCloseTo(24.75, 9);
    // The last gap, not the shortest of three: a slow key after quick ones
    // steps over its own gap's share.
    expect(stepTime(gapOf(1000, 1100), false)).toBe(75);
  });

  it("a gap past PAUSE starts a new rhythm", () => {
    expect(gapOf(0, PAUSE + 1)).toBe(Infinity);
    expect(gapOf(-Infinity, 50)).toBe(Infinity);
    expect(gapOf(100, 140)).toBe(40);
    expect(LIVE).toBeLessThan(PAUSE);
  });

  it("the trace lasts MOVE, never cut", () => {
    expect(traceTime(false)).toBe(MOVE);
  });

  it("the step starts one advance back; the rest of a longer jump is at once", () => {
    expect(stepFrom(100, 110.4, 10.2172)).toBeCloseTo(100.1828, 9);
    expect(stepFrom(110, 100, 10)).toBe(110);
    expect(stepFrom(0, 300, 10)).toBe(290);
    expect(stepFrom(300, 0, 10)).toBe(10);
  });
});

describe("reduced motion is zero", () => {
  it("no step, no trace, no turn; the edge, a state, stays", () => {
    expect(stepTime(Infinity, true)).toBe(0);
    expect(stepTime(33, true)).toBe(0);
    expect(traceTime(true)).toBe(0);
    expect(turnTimes(true, false)).toEqual([0, 0]);
    // The edge is not a duration: it is the same with motion reduced.
    expect(edgeShare(40, 200, 10, false)).toBe(1);
  });
});

describe("the eye's turn: FAST in all, half out and half in", () => {
  it("is 70 + 70 ms, not the study's 100 + 140", () => {
    expect(TURN_OUT).toBe(0.5);
    const [out, inn] = turnTimes(false, false);
    expect(out + inn).toBe(FAST);
    expect(out).toBe(FAST * TURN_OUT);
    expect(inn).toBe(FAST - out);
    expect(out + inn).toBeLessThan(240);
  });

  it("is at once under a forced-colours theme", () => {
    expect(turnTimes(false, true)).toEqual([0, 0]);
  });
});

describe("the trace's curve", () => {
  it("an added cell rises in over its first half and fades out on the exit's curve", () => {
    expect(traceAt("ins", 0)).toEqual({ y: 1, w: 1, o: 1 });
    expect(traceAt("ins", 0.5).y).toBeCloseTo(0, 9);
    expect(traceAt("ins", 0.25).y).toBeCloseTo(1 - enter(0.5), 9);
    expect(traceAt("ins", 1).o).toBeCloseTo(0, 9);
    // It holds, then goes: more than half its opacity at half its time.
    expect(traceAt("ins", 0.5).o).toBeGreaterThan(0.8);
  });

  it("a removed cell narrows into the caret and sinks", () => {
    expect(traceAt("del", 0)).toEqual({ y: 0, w: 1, o: 1 });
    const e = traceAt("del", 1);
    expect(e.w).toBeCloseTo(0, 9);
    expect(e.y).toBeCloseTo(1, 9);
    expect(e.o).toBeCloseTo(0, 9);
  });
});

describe("the left edge", () => {
  it("grows with the first advance of scroll and stands back from a caret near the left", () => {
    expect(edgeShare(0, 300, 10, false)).toBe(0);
    expect(edgeShare(5, 300, 10, false)).toBe(0.5);
    expect(edgeShare(40, EDGE, 10, false)).toBe(0);
    expect(edgeShare(40, EDGE * 1.5, 10, false)).toBe(0.5);
  });

  it("stands aside while text is selected, so nothing lies over the selection", () => {
    expect(edgeShare(40, 300, 10, true)).toBe(0);
  });
});

// A stand-in input: enough of HTMLInputElement for the field's wiring in
// node, with a value nothing reads but the spies below.
class FakeStyle {
  [k: string]: unknown;
  setProperty(k: string, v: string) { this[k] = v; }
  // What is set, as the browser's cssText says it: empty once every
  // property is written back to nothing.
  get cssText() { return Object.entries(this).filter(([, v]) => v !== "" && v !== undefined && v !== null).map(([k, v]) => `${k}: ${String(v)}`).join("; "); }
}
class FakeEl {
  style = new FakeStyle();
  classList = { contains: (c: string) => this.cls.has(c), toggle: (c: string, on: boolean) => (on ? this.cls.add(c) : this.cls.delete(c)), add: (c: string) => this.cls.add(c) };
  cls = new Set<string>();
  children: FakeEl[] = [];
  constructor(cls: string[] = []) { for (const c of cls) this.cls.add(c); }
  querySelector(s: string) { return this.children.find((c) => c.cls.has(s.slice(1))) ?? null; }
  getBoundingClientRect() { return { left: 0, top: 0, width: 0, height: 0 }; }
}
class FakeInput {
  type = "password";
  scrollLeft = 0;
  scrollWidth = 0;
  selectionStart = 0;
  selectionEnd = 0;
  style = new FakeStyle();
  reads = 0;
  #value = "";
  listeners = new Map<string, ((e: unknown) => void)[]>();
  nextElementSibling: FakeEl;
  constructor(fx: FakeEl) { this.nextElementSibling = fx; }
  get value() { this.reads++; return this.#value; }
  set value(v: string) { this.#value = v; }
  addEventListener(t: string, f: (e: unknown) => void) { this.listeners.set(t, [...(this.listeners.get(t) ?? []), f]); }
  removeEventListener(t: string, f: (e: unknown) => void) { this.listeners.set(t, (this.listeners.get(t) ?? []).filter((g) => g !== f)); }
  fire(t: string, e: object = {}) { for (const f of this.listeners.get(t) ?? []) f(e); }
  getBoundingClientRect() { return { left: 40, top: 100, width: 382, height: 32 }; }
  styleDropped = 0;
  // Asked only once every property is empty: counted, the style as it is.
  removeAttribute(a: string) { if (a === "style") this.styleDropped++; }
}

describe("the field's wiring, with a stand-in input", () => {
  let input: FakeInput, fx: FakeEl, frames: (() => void)[], T: number;
  // The detached canvas's context, one for the module's life as the
  // module keeps it: what face it was given is read below.
  const pen = { font: "", letterSpacing: "", measureText: () => ({ width: 10.2172 }) };
  // The page's clock, moved by hand; every frame asked for is run by hand.
  const run = (ms: number) => {
    T += ms;
    for (let i = 0; i < 100 && frames.length; i++) frames.shift()!();
  };
  beforeEach(() => {
    frames = [];
    T = 1000;
    vi.stubGlobal("performance", { now: () => T });
    fx = new FakeEl(["secret-fx"]);
    fx.children = [new FakeEl(["edge"]), new FakeEl(["trace"])];
    input = new FakeInput(fx);
    vi.stubGlobal("HTMLElement", FakeEl);
    vi.stubGlobal("window", { devicePixelRatio: 1.25 });
    vi.stubGlobal("document", {
      activeElement: input,
      createElement: () => ({ getContext: () => pen }),
    });
    vi.stubGlobal("getComputedStyle", () => ({ font: "", fontStyle: "normal", fontWeight: "400", fontSize: "13px", fontFamily: "mono", letterSpacing: "2.6px", borderLeftWidth: "0.8px", borderRightWidth: "0.8px", borderTopWidth: "0.8px", borderBottomWidth: "0.8px", paddingLeft: "12px", paddingRight: "12px" }));
    vi.stubGlobal("requestAnimationFrame", (f: () => void) => { frames.push(f); return frames.length; });
    vi.stubGlobal("matchMedia", () => ({ matches: false }));
  });
  // Everything ends before the next case: the one ticker is the module's.
  afterEach(() => {
    run(10_000);
    vi.unstubAllGlobals();
  });

  const typed = (ch: string, data: { reads: number }) => {
    input.fire("keydown", {});
    // An InputEvent whose data is a getter that counts its reads.
    const ev = { inputType: "insertText", get data() { data.reads++; return ch; } };
    input.fire("beforeinput", ev);
    input.value = input.value + ch;
    input.selectionStart = input.selectionEnd = input.value.length;
    input.fire("input", ev);
  };

  it("shows the layer only while it draws, placed on the input's own box, and takes it away at rest", () => {
    const a = secretMotion(input as unknown as HTMLInputElement);
    input.fire("focus", {});
    // Focused and empty: nothing drawn, the layer not displayed.
    expect(fx.style.display ?? "").toBe("");
    typed("1", { reads: 0 });
    T += 20;
    frames.shift()!();
    expect(fx.style.display).toBe("block");
    expect([fx.style.left, fx.style.top, fx.style.width, fx.style.height]).toEqual(["40.000px", "100.000px", "382.000px", "32.000px"]);
    run(MOVE + 1);
    expect(fx.style.display).toBe("");
    // Clipped to the content box: the border and the padding, and at the
    // foot the border and the focus underline's second pixel.
    expect(fx.style.clipPath).toBe("inset(0.8px 12.800px 1.6px 12.800px)");
    a.destroy();
  });

  it("gives the measuring canvas the face from its longhands, which a contrast theme leaves whole", () => {
    // The computed shorthand is "" here, as under a contrast theme.
    const a = secretMotion(input as unknown as HTMLInputElement);
    input.fire("focus", {});
    expect(pen.font).toBe("normal 400 13px mono");
    expect(pen.letterSpacing).toBe("2.6px");
    a.destroy();
  });

  it("never reads InputEvent.data", () => {
    const a = secretMotion(input as unknown as HTMLInputElement);
    input.fire("focus", {});
    const spy = { reads: 0 };
    for (const ch of "marker-1234") typed(ch, spy);
    const del = { inputType: "deleteContentBackward", get data() { spy.reads++; return null; } };
    input.fire("keydown", {});
    input.fire("beforeinput", del);
    input.value = input.value.slice(0, -1);
    input.selectionStart = input.selectionEnd = input.value.length;
    input.fire("input", del);
    expect(spy.reads).toBe(0);
    a.destroy();
  });

  it("draws the trace from numbers alone: the layer's styles hold no character of the value", () => {
    const a = secretMotion(input as unknown as HTMLInputElement);
    input.fire("focus", {});
    for (const ch of "zq") typed(ch, { reads: 0 });
    T += 30;
    frames.shift()!();
    const bar = fx.children[1];
    const all = JSON.stringify([fx.style, bar.style, fx.children[0].style, input.style]);
    expect(all).not.toMatch(/z|q/);
    expect(bar.style.transform).toMatch(/^translate\(-?[\d.]+px, -?[\d.]+px\)$/);
    a.destroy();
  });

  it("follows the app's own write of the value quietly: what ran ends, nothing is drawn, a typed edit is nothing new", () => {
    const a = secretMotion(input as unknown as HTMLInputElement);
    input.fire("focus", {});
    for (const ch of "123456") typed(ch, { reads: 0 });
    run(30);
    const bar = fx.children[1];
    expect(Number(bar.style.opacity)).toBeGreaterThan(0);
    // The value as the field's own input event left it: nothing new.
    secretWritten(input as unknown as HTMLInputElement, 6);
    expect(Number(bar.style.opacity)).toBeGreaterThan(0);
    // The app's clear: the trace ends at once and no removal cell comes.
    input.value = "";
    input.selectionStart = input.selectionEnd = 0;
    secretWritten(input as unknown as HTMLInputElement, 0);
    expect(bar.style.opacity).toBe("0");
    expect(bar.cls.has("del")).toBe(false);
    run(30);
    expect(bar.style.opacity).toBe("0");
    a.destroy();
  });

  it("takes an edit of the user's own, between its beforeinput and its input, for no write of the app's", () => {
    const a = secretMotion(input as unknown as HTMLInputElement);
    input.fire("focus", {});
    for (const ch of "1234") typed(ch, { reads: 0 });
    input.fire("keydown", {});
    const ev = { inputType: "deleteContentBackward" };
    input.fire("beforeinput", ev);
    input.value = "123";
    input.selectionStart = input.selectionEnd = 3;
    // Svelte's bind runs its own input listener first, and its effect
    // reports the new length before this field's listener runs.
    secretWritten(input as unknown as HTMLInputElement, 3);
    input.fire("input", ev);
    expect(fx.children[1].cls.has("del")).toBe(true);
    a.destroy();
  });

  it("under reduced motion draws no trace and steps nothing, and keeps the left edge, a state", () => {
    rm.reduced = true;
    try {
      const a = secretMotion(input as unknown as HTMLInputElement);
      input.fire("focus", {});
      for (const ch of "abcdefghijklmnopqrstuvwxyz0123456789abcd") typed(ch, { reads: 0 });
      // The browser's own scroll after the key: left where it put it.
      input.scrollLeft = 52;
      input.fire("scroll", {});
      expect(input.scrollLeft).toBe(52);
      expect(input.style.paddingRight ?? "").toBe("");
      run(30);
      const bar = fx.children[1], edge = fx.children[0];
      expect(bar.style.opacity ?? "0").toBe("0");
      // The caret at the end, far from the left: the edge stands whole.
      input.selectionStart = input.selectionEnd = 40;
      input.fire("keyup", {});
      expect(Number(edge.style.opacity)).toBe(1);
      a.destroy();
    } finally {
      rm.reduced = false;
    }
  });

  it("draws nothing over a selection: the trace and the edge stand aside while text is selected", () => {
    const a = secretMotion(input as unknown as HTMLInputElement);
    input.fire("focus", {});
    for (const ch of "abcdefghijklmnopqrstuvwxyz0123456789abcd") typed(ch, { reads: 0 });
    input.scrollLeft = 52;
    run(20);
    const bar = fx.children[1], edge = fx.children[0];
    expect(Number(bar.style.opacity)).toBeGreaterThan(0);
    expect(Number(edge.style.opacity)).toBeGreaterThan(0);
    // Shift+Home: the browser selects, the trace still running.
    input.selectionStart = 0;
    input.fire("select", {});
    expect(bar.style.opacity).toBe("0");
    expect(edge.style.opacity).toBe("0.000");
    run(20);
    expect(bar.style.opacity).toBe("0");
    a.destroy();
  });

  it("steps the row when the browser scrolls after a key at the end of a full field, and stands at its scroll when it ends", () => {
    const a = secretMotion(input as unknown as HTMLInputElement);
    input.fire("focus", {});
    for (const ch of "abcdefghijklmnopqrstuvwxyz0123456789abcd") typed(ch, { reads: 0 });
    input.scrollLeft = 52;
    input.fire("scroll", {});
    // Held one advance back, then eased to the browser's own.
    expect(input.scrollLeft).toBeCloseTo(52 - 10.2172, 3);
    run(FAST + 1);
    expect(input.scrollLeft).toBe(52);
    a.destroy();
  });

  it("moves on by the clock when no frame comes: the eye's type turns on time and the ink comes back", async () => {
    // The watch an earlier case left on the real clock ends first.
    await new Promise((r) => setTimeout(r, WATCH * 2));
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    try {
      let flipped = 0;
      const a = secretMotion(input as unknown as HTMLInputElement);
      input.fire("focus", {});
      void secretTurn(input as unknown as HTMLInputElement, () => { flipped++; input.type = "text"; });
      await Promise.resolve();
      // No frame is ever run here: only the watch moves the turn.
      T += FAST;
      vi.advanceTimersByTime(WATCH);
      for (let i = 0; i < 5; i++) await Promise.resolve();
      expect(flipped).toBe(1);
      T += FAST;
      vi.advanceTimersByTime(WATCH);
      expect(input.style.color).toBe("");
      a.destroy();
    } finally {
      vi.useRealTimers();
    }
  });

  it("turns at once where the field has no motion, and around the flip where it has", async () => {
    let flipped = 0;
    await secretTurn(undefined, () => flipped++);
    expect(flipped).toBe(1);
    const a = secretMotion(input as unknown as HTMLInputElement);
    input.fire("focus", {});
    input.scrollLeft = 104;
    await secretTurn(input as unknown as HTMLInputElement, () => { flipped++; input.type = "text"; input.scrollLeft = 0; });
    T += 35;
    frames.shift()!();
    // The ink leaves first: not flipped yet, the glyphs' colour a share of
    // the ink token and the caret its own.
    expect(flipped).toBe(1);
    expect(String(input.style.color)).toMatch(/^color-mix\(in srgb, var\(--ink\) [\d.]+%, transparent\)$/);
    // A key during the turn ends it at once, in the turned state.
    input.fire("keydown", {});
    await Promise.resolve();
    expect(flipped).toBe(2);
    expect(input.style.color).toBe("");
    // The scroll the turn found is written back after the type turned.
    await new Promise((r) => setTimeout(r, 0));
    expect(input.scrollLeft).toBe(104);
    a.destroy();
  });

  it("leaves no timer of a destroyed field running: the turn's second ask for its scroll is cleared, and a frame that still comes finds it gone", async () => {
    // Found in the build's review (2026-12-11): the turn's timer outlived
    // the field and reached for a document that was gone.
    await new Promise((r) => setTimeout(r, WATCH * 2));
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    try {
      const a = secretMotion(input as unknown as HTMLInputElement);
      input.fire("focus", {});
      input.scrollLeft = 104;
      void secretTurn(input as unknown as HTMLInputElement, () => { input.type = "text"; input.scrollLeft = 0; });
      // A key ends the turn at its midpoint: the flip runs and asks for its
      // scroll again by a frame and by a timer.
      input.fire("keydown", {});
      for (let i = 0; i < 5; i++) await Promise.resolve();
      expect(input.type).toBe("text");
      a.destroy();
      // The document gone: anything of the field that still ran would throw.
      vi.stubGlobal("document", new Proxy({}, { get() { throw new ReferenceError("document is not defined"); } }));
      input.scrollLeft = 0;
      expect(() => vi.advanceTimersByTime(WATCH * 4)).not.toThrow();
      expect(() => { while (frames.length) frames.shift()!(); }).not.toThrow();
      expect(input.scrollLeft).toBe(0);
    } finally {
      vi.useRealTimers();
    }
  });

  it("a field destroyed in the middle of the eye's turn flips, and then asks for nothing more", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    try {
      let flipped = 0;
      const a = secretMotion(input as unknown as HTMLInputElement);
      input.fire("focus", {});
      input.scrollLeft = 104;
      void secretTurn(input as unknown as HTMLInputElement, () => { flipped++; input.type = "text"; input.scrollLeft = 0; });
      a.destroy();
      for (let i = 0; i < 5; i++) await Promise.resolve();
      // The flip, so the type is not left half turned; then nothing.
      expect(flipped).toBe(1);
      vi.stubGlobal("document", new Proxy({}, { get() { throw new ReferenceError("document is not defined"); } }));
      expect(() => vi.advanceTimersByTime(WATCH * 4)).not.toThrow();
      expect(() => { while (frames.length) frames.shift()!(); }).not.toThrow();
      expect(input.scrollLeft).toBe(0);
    } finally {
      vi.useRealTimers();
    }
  });

  it("measures again on a resize while the field has the focus, and listens only then", () => {
    const on = new Map<string, () => void>();
    let adds = 0, removes = 0;
    vi.stubGlobal("window", {
      devicePixelRatio: 1.25,
      addEventListener: (t: string, f: () => void) => { adds++; on.set(t, f); },
      removeEventListener: (t: string, f: () => void) => { removes++; if (on.get(t) === f) on.delete(t); },
    });
    const a = secretMotion(input as unknown as HTMLInputElement);
    expect(on.has("resize")).toBe(false);
    input.fire("focus", {});
    expect(on.has("resize")).toBe(true);
    // A second focus adds no second listener.
    input.fire("focus", {});
    expect(adds).toBe(1);
    // The scale changed: the bar's snap follows the new device pixels.
    const bar = fx.children[1];
    expect(bar.style["--bar"]).toBe(`${Math.round(2 * 1.25) / 1.25}px`);
    (window as unknown as { devicePixelRatio: number }).devicePixelRatio = 1.5;
    on.get("resize")!();
    expect(bar.style["--bar"]).toBe(`${Math.round(2 * 1.5) / 1.5}px`);
    input.fire("blur", {});
    expect(on.has("resize")).toBe(false);
    input.fire("focus", {});
    a.destroy();
    expect(on.has("resize")).toBe(false);
    expect(adds).toBe(2);
    expect(removes).toBe(2);
  });

  it("a reset during the eye's turn is the last word: pressed, then the window left before the midpoint, the field ends hidden", async () => {
    // SecretField's press (found in the typing motion's review, 2026-12-11:
    // a late toggle overturned the window's reset and left the password
    // shown): the row's state turns at the press, with the form's own rule
    // (lib/firstwayin peekAfter), and the midpoint takes the state as it
    // stands, never a toggle of its own. SecretField's source is pinned to
    // this in peek.components.test.ts.
    const a = secretMotion(input as unknown as HTMLInputElement);
    input.fire("focus", {});
    let state = peekAfter(PEEK_DEFAULT, "press", "first");
    void secretTurn(input as unknown as HTMLInputElement, () => { input.type = state.first ? "text" : "password"; });
    run(10);
    expect(input.type).toBe("password");
    state = peekAfter(state, "away");
    run(FAST);
    for (let i = 0; i < 5; i++) await Promise.resolve();
    run(FAST);
    expect(state.first).toBe(false);
    expect(input.type).toBe("password");
    // The way it was built first, the toggle at the midpoint, ends shown:
    // what this case is here to catch.
    let late = PEEK_DEFAULT;
    void secretTurn(input as unknown as HTMLInputElement, () => { late = peekAfter(late, "press", "first"); input.type = late.first ? "text" : "password"; });
    run(10);
    late = peekAfter(late, "away");
    run(FAST);
    for (let i = 0; i < 5; i++) await Promise.resolve();
    run(FAST);
    expect(input.type).toBe("text");
    a.destroy();
  });

  it("leaves no empty style attribute on the input once a step or a turn is over", async () => {
    const a = secretMotion(input as unknown as HTMLInputElement);
    input.fire("focus", {});
    for (const ch of "abcdefghijklmnopqrstuvwxyz0123456789abcd") typed(ch, { reads: 0 });
    input.scrollLeft = 52;
    input.fire("scroll", {});
    run(FAST + 1);
    expect(input.style.cssText).toBe("");
    expect(input.styleDropped).toBeGreaterThan(0);
    const dropped = input.styleDropped;
    await secretTurn(input as unknown as HTMLInputElement, () => { input.type = "text"; });
    run(FAST + 1);
    for (let i = 0; i < 5; i++) await Promise.resolve();
    run(FAST + 1);
    expect(input.style.cssText).toBe("");
    expect(input.styleDropped).toBeGreaterThan(dropped);
    a.destroy();
  });
});

describe("the source keeps its promises", () => {
  it("reads no event's data, keeps no secret, and says so where it counts or measures", () => {
    expect(code).not.toMatch(/\.data\b/);
    expect(code).not.toMatch(/console\./);
    expect(source).toMatch(/event\.data is never read/);
    // The hidden state's places are counted in code points.
    expect(source).toMatch(/codePoints\(this\.el\.value, i\) \* m\.adv/);
    expect(source).toMatch(/const pt = pointsOf\(this\.el\.value, e, cpBefore\);\n\s*x = pt\.at \* m\.adv;/);
    // The measuring canvas is detached and never drawn on.
    expect(source).not.toMatch(/fillText|strokeText|appendChild/);
  });
});
