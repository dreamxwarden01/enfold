// The typing motion of a secret's field (lib/secretMotion; the typing
// motion, ruled 2026-12-11) and the shown row it draws (a secret field
// stays a password field, ruled 2026-12-11): its pure arithmetic, and the
// field's wiring driven by a stand-in input in node (no DOM here; the
// geometry is the uimock tour's, tools/uimock/shoot.mjs, in headless Edge).
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { PEEK_DEFAULT, peekAfter } from "./firstwayin";
import { FAST, MOVE, RHYTHM, TURN_OUT, enter } from "./motion";
import { secretGate } from "./secretChars";

// The media query as the field reads it, set by hand: no motion by
// default here, reduced where a case says so.
const rm = vi.hoisted(() => ({ reduced: false }));
vi.mock("svelte/motion", () => ({ prefersReducedMotion: { get current() { return rm.reduced; } } }));
import {
  EDGE, LIVE, PAUSE, WATCH, INSET, cellStarts, cellsOf, cellsTo, edgeShare, editOf, fitCell, gapOf, secretMotion, secretWritten,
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

describe("cells, one per bullet: Chromium draws one per grapheme cluster", () => {
  // Measured in headless Edge at 1, 1.25 and 1.5 (2026-12-11): an emoji,
  // a combining mark, a ZWJ sequence, a flag and a variation selector each
  // make one bullet with what they join; the trace counted code points
  // until then, and stood a cell off after the last four.
  it("counts an astral character, a combining mark, a ZWJ sequence, a flag and a variation selector as one cell each", () => {
    expect(cellStarts("ab\u{1F600}cd")).toEqual([0, 1, 2, 4, 5]);
    expect(cellStarts("e\u0301x")).toEqual([0, 2]);
    expect(cellStarts("\u{1F468}\u200D\u{1F469}\u200D\u{1F467}")).toEqual([0]);
    expect(cellStarts("\u{1F1EF}\u{1F1F5}")).toEqual([0]);
    expect(cellStarts("\u2764\uFE0Fz")).toEqual([0, 2]);
    // The Devanagari conjunct is one cluster, as Edge drew one bullet.
    expect(cellStarts("\u0915\u094D\u0937")).toEqual([0]);
    expect(cellStarts("")).toEqual([]);
  });

  it("puts a caret after the cells wholly before it, and an index inside a cluster before that cluster", () => {
    const s = "ab\u{1F600}cd";
    expect(cellsTo(s, 0)).toBe(0);
    expect(cellsTo(s, 4)).toBe(3);
    expect(cellsTo(s, 6)).toBe(5);
    expect(cellsTo(s, 3)).toBe(2);
    expect(cellsTo("e\u0301x", 1)).toBe(0);
    expect(cellsTo("e\u0301x", 2)).toBe(1);
  });

  it("places a key typed after the emoji on the fourth bullet, and the emoji itself on one", () => {
    // "ab😀c" + "d": the d at UTF-16 index 5, cell 4.
    expect(cellsOf("ab\u{1F600}cd", { kind: "ins", at: 5, n: 1 }, 4)).toEqual({ at: 4, n: 1 });
    expect(cellsOf("ab\u{1F600}cd", { kind: "ins", at: 2, n: 2 }, 4)).toEqual({ at: 2, n: 1 });
    // The emoji removed by one Backspace: from 5 cells to 4, at 2.
    expect(cellsOf("abcd", { kind: "del", at: 2, n: 2 }, 5)).toEqual({ at: 2, n: 1 });
  });

  it("traces the one cell a combining mark changed, typed or taken, where no cell came or went", () => {
    expect(cellsOf("e\u0301", { kind: "ins", at: 1, n: 1 }, 1)).toEqual({ at: 0, n: 1 });
    expect(cellsOf("e", { kind: "del", at: 1, n: 1 }, 1)).toEqual({ at: 1, n: 1 });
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

describe("fitCell: a character the face lacks, put in its bullet's cell", () => {
  // The advance and the spacing the field measured (13 px Cascadia Mono at
  // 0.2em): the bullet's own ink box is the advance less the spacing.
  const adv = 10.2172, sp = 2.6;
  it("scales a wide glyph down to the box less INSET on each side, and centres it", () => {
    const f = fitCell(20, adv, sp);
    expect(INSET).toBe(0.5);
    expect(f.scale).toBeCloseTo((adv - sp - 2 * INSET) / 20, 9);
    expect(f.dx).toBeCloseTo(INSET, 9);
    // What is drawn is never wider than the bullet's box less its inset.
    expect(20 * f.scale).toBeLessThanOrEqual(adv - sp - 2 * INSET + 1e-9);
  });

  it("centres a narrow glyph at its own size", () => {
    const f = fitCell(4, adv, sp);
    expect(f.scale).toBe(1);
    expect(f.dx).toBeCloseTo((adv - sp - 4) / 2, 9);
  });

  it("leaves a glyph with no width, or a cell with no box, as it is", () => {
    expect(fitCell(0, adv, sp)).toEqual({ dx: 0, scale: 1 });
    expect(fitCell(Number.NaN, adv, sp)).toEqual({ dx: 0, scale: 1 });
    expect(fitCell(8, 2, 2.6)).toEqual({ dx: 0, scale: 1 });
    expect(fitCell(8, 3.5, 2.6)).toEqual({ dx: 0, scale: 1 });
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
// The width a drawn cell takes in the stand-in's layout: one advance for a
// character the face has (here, anything below U+0250), and 20 px for any
// other, as a fallback face's emoji measured; with .fit (no spacing), the
// glyph alone. A combining mark joins its base's advance.
const ADV = 10.2172;
const widthOf = (t: string, fit: boolean) => (/^[\u0000-\u024f\u0300-\u036f]+$/u.test(t) ? ADV : fit ? 17.4 : 20);
class FakeEl {
  style = new FakeStyle();
  classList = {
    contains: (c: string) => this.cls.has(c),
    toggle: (c: string, on: boolean) => (on ? this.cls.add(c) : this.cls.delete(c)),
    add: (c: string) => this.cls.add(c),
  };
  cls = new Set<string>();
  children: FakeEl[] = [];
  className = "";
  textContent = "";
  nextElementSibling: FakeEl | null = null;
  // Set by a case: the element's own measure throws from then on, as a
  // script error inside the layer's drawing would (the security re-review,
  // 2026-12-12, broke it by hand in headless Edge).
  broken = false;
  constructor(cls: string[] = []) { for (const c of cls) this.cls.add(c); }
  querySelector(s: string) { return this.children.find((c) => c.cls.has(s.slice(1))) ?? null; }
  replaceChildren(...c: FakeEl[]) { this.children = c; }
  get firstElementChild() { return this.children[0] ?? null; }
  append(c: FakeEl) { this.children.push(c); }
  getBoundingClientRect() {
    if (this.broken) throw new Error("the layer's measure is broken");
    // The shown row's layer stands where its style puts it, its positioned
    // box at the page's origin, as a browser lays it out.
    if (this.cls.has("secret-text")) {
      const n = (v: unknown) => parseFloat(String(v ?? "")) || 0;
      return { left: n(this.style.left), top: n(this.style.top), width: n(this.style.width), height: n(this.style.height) };
    }
    const w = this.cls.has("secret-fx") || !this.textContent ? 0 : widthOf(this.textContent, this.cls.has("fit"));
    // A drawn cell's line, the face's normal line at 13 px and 1.25.
    return { left: 0, top: 0, width: w, height: w ? 15.2 : 0 };
  }
  // Every character the layer holds, in its text nodes.
  text(): string { return this.textContent + this.children.map((c) => c.text()).join(""); }
}
class FakeInput {
  type = "password";
  scrollLeft = 0;
  // The browser's scroll width: one bullet per cell, as Edge measured,
  // unless a case sets another.
  sw: number | null = null;
  get scrollWidth() { return this.sw ?? Math.round(cellStarts(this.#value).length * ADV); }
  set scrollWidth(v: number) { this.sw = v; }
  selectionStart = 0;
  selectionEnd = 0;
  style = new FakeStyle();
  reads = 0;
  #value = "";
  attrs = new Map<string, string>();
  listeners = new Map<string, ((e: unknown) => void)[]>();
  nextElementSibling: FakeEl;
  constructor(first: FakeEl) { this.nextElementSibling = first; }
  get value() { this.reads++; return this.#value; }
  set value(v: string) { this.#value = v; }
  addEventListener(t: string, f: (e: unknown) => void) { this.listeners.set(t, [...(this.listeners.get(t) ?? []), f]); }
  removeEventListener(t: string, f: (e: unknown) => void) { this.listeners.set(t, (this.listeners.get(t) ?? []).filter((g) => g !== f)); }
  fire(t: string, e: object = {}) { for (const f of this.listeners.get(t) ?? []) f(e); }
  // The input's box; a case moves it by hand, as a layout would.
  box = { left: 40, top: 100, width: 382, height: 32 };
  getBoundingClientRect() { return { ...this.box }; }
  setAttribute(a: string, v: string) { this.attrs.set(a, v); }
  // An ancestor made inert (a dialog fading out, a card closing): set by hand.
  inertAbove = false;
  closest(sel: string) { return sel === "[inert]" && this.inertAbove ? {} : null; }
  hasAttribute(a: string) { return this.attrs.has(a); }
  styleDropped = 0;
  // Asked only once every property is empty: counted, the style as it is.
  removeAttribute(a: string) { if (a === "style") this.styleDropped++; else this.attrs.delete(a); }
}

// The input's computed style as the stand-ins give it: the field's face at
// 13 px, its border and padding, left to right as the stylesheet holds it.
const STYLE = { font: "", fontStyle: "normal", fontWeight: "400", fontSize: "13px", fontFamily: "mono", letterSpacing: "2.6px", lineHeight: "20px", borderLeftWidth: "0.8px", borderRightWidth: "0.8px", borderTopWidth: "0.8px", borderBottomWidth: "0.8px", paddingLeft: "12px", paddingRight: "12px", direction: "ltr" };

describe("the field's wiring, with a stand-in input", () => {
  let input: FakeInput, txt: FakeEl, fx: FakeEl, frames: (() => void)[], T: number;
  // The detached canvas's context, one for the module's life as the
  // module keeps it: what face it was given is read below.
  const pen = { font: "", letterSpacing: "", adv: ADV, measureText(t: string) { return { width: t === "0" ? this.adv : NaN }; } };
  // The page's clock, moved by hand; every frame asked for is run by hand.
  const run = (ms: number) => {
    T += ms;
    for (let i = 0; i < 100 && frames.length; i++) frames.shift()!();
  };
  beforeEach(() => {
    frames = [];
    T = 1000;
    pen.adv = ADV;
    vi.stubGlobal("performance", { now: () => T });
    txt = new FakeEl(["secret-text"]);
    fx = new FakeEl(["secret-fx"]);
    fx.children = [new FakeEl(["edge"]), new FakeEl(["trace"])];
    txt.nextElementSibling = fx;
    input = new FakeInput(txt);
    vi.stubGlobal("HTMLElement", FakeEl);
    vi.stubGlobal("window", { devicePixelRatio: 1.25 });
    vi.stubGlobal("document", {
      activeElement: input,
      createElement: (tag: string) => (tag === "canvas" ? { getContext: () => pen } : new FakeEl()),
    });
    vi.stubGlobal("getComputedStyle", () => ({ ...STYLE }));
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
  const hidden = { shown: false, presses: 0 };
  const cells = () => (txt.children[0]?.children ?? []);

  it("shows the layer only while it draws, placed on the input's own box, and takes it away at rest", () => {
    const a = secretMotion(input as unknown as HTMLInputElement, hidden);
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

  it("gives the measuring canvas the face from its longhands, which a contrast theme leaves whole, and the constant 0 alone", () => {
    // The computed shorthand is "" here, as under a contrast theme.
    const seen: string[] = [];
    const was = pen.measureText;
    pen.measureText = function (t: string) { seen.push(t); return was.call(this, t); };
    try {
      const a = secretMotion(input as unknown as HTMLInputElement, { shown: true, presses: 0 });
      input.fire("focus", {});
      for (const ch of "zq") typed(ch, { reads: 0 });
      expect(pen.font).toBe("normal 400 13px mono");
      expect(pen.letterSpacing).toBe("2.6px");
      // No character of the value ever reaches the canvas, shown or not.
      expect(new Set(seen)).toEqual(new Set(["0"]));
      a.destroy();
    } finally {
      pen.measureText = was;
    }
  });

  it("never reads InputEvent.data", () => {
    const a = secretMotion(input as unknown as HTMLInputElement, { shown: true, presses: 0 });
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

  it("draws the trace from numbers alone: the layers' styles hold no character of the value", () => {
    const a = secretMotion(input as unknown as HTMLInputElement, { shown: true, presses: 0 });
    input.fire("focus", {});
    for (const ch of "\u00a7\u00a4") typed(ch, { reads: 0 });
    T += 30;
    frames.shift()!();
    const bar = fx.children[1];
    const all = JSON.stringify([fx.style, bar.style, fx.children[0].style, input.style, txt.style, txt.children[0].style, ...cells().map((c) => c.style), [...input.attrs]]);
    expect(all).not.toMatch(/\u00a7|\u00a4/);
    expect(bar.style.transform).toMatch(/^translate\(-?[\d.]+px, -?[\d.]+px\)$/);
    a.destroy();
  });

  it("places the trace cell by cell in both states: after a combining mark and an emoji, under the right bullet", () => {
    const a = secretMotion(input as unknown as HTMLInputElement, hidden);
    input.fire("focus", {});
    // "e" with a combining acute, then an emoji: two cells, four units.
    input.value = "e\u0301\u{1F600}";
    input.selectionStart = input.selectionEnd = 4;
    secretWritten(input as unknown as HTMLInputElement, 4);
    typed("x", { reads: 0 });
    T += 20;
    frames.shift()!();
    // The x stands in the third cell: two advances in, less half the spacing.
    const bar = fx.children[1];
    expect(bar.style.transform).toMatch(new RegExp(`^translate\\(${(12.8 + 2 * ADV - 1.3).toFixed(3)}px, `));
    a.destroy();
  });

  it("follows the app's own write of the value quietly: what ran ends, nothing is drawn, a typed edit is nothing new", () => {
    const a = secretMotion(input as unknown as HTMLInputElement, hidden);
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
    const a = secretMotion(input as unknown as HTMLInputElement, hidden);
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
      const a = secretMotion(input as unknown as HTMLInputElement, hidden);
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
    const a = secretMotion(input as unknown as HTMLInputElement, hidden);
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
    const a = secretMotion(input as unknown as HTMLInputElement, hidden);
    input.fire("focus", {});
    for (const ch of "abcdefghijklmnopqrstuvwxyz0123456789abcd") typed(ch, { reads: 0 });
    input.scrollLeft = 52;
    input.fire("scroll", {});
    // Held one advance back, then eased to the browser's own.
    expect(input.scrollLeft).toBeCloseTo(52 - ADV, 3);
    run(FAST + 1);
    expect(input.scrollLeft).toBe(52);
    a.destroy();
  });

  // ---------- the shown row (a secret field stays a password field, ruled 2026-12-11) ----------

  it("draws the shown row one cell per grapheme cluster, each at its bullet's advance, and the input stays a password field", () => {
    const a = secretMotion(input as unknown as HTMLInputElement, { shown: true, presses: 0 });
    input.fire("focus", {});
    for (const ch of "ab") typed(ch, { reads: 0 });
    // A combining mark joins its base; an emoji is one cell.
    input.value = "abe\u0301\u{1F600}c";
    input.selectionStart = input.selectionEnd = 7;
    input.fire("input", { inputType: "insertText" });
    expect(cells().map((c) => c.textContent)).toEqual(["a", "b", "e\u0301", "\u{1F600}", "c"]);
    expect(cells().map((c) => c.style.left)).toEqual([0, 1, 2, 3, 4].map((k) => `${(k * ADV).toFixed(3)}px`));
    // The emoji, wider than a cell in its fallback face, is centred in its
    // bullet's box and scaled to fit it; the others are drawn as they are.
    const fit = fitCell(17.4, ADV, 2.6);
    expect(cells()[3].cls.has("fit")).toBe(true);
    expect(cells()[3].style.transform).toBe(`translateX(${fit.dx.toFixed(3)}px) scale(${fit.scale.toFixed(4)})`);
    expect(cells().filter((c) => c.cls.has("fit")).length).toBe(1);
    // The bullets lose their ink; the type is never touched.
    expect(input.hasAttribute("data-shown")).toBe(true);
    expect(input.type).toBe("password");
    expect(txt.style.display).toBe("block");
    // The row stands where the input's text stands: the content box's
    // left less the scroll, the face's normal line centred in the content
    // box (0.8 + (32 - 1.6 - 15.2) / 2), up to the next 64th of a pixel.
    expect(txt.children[0].style.left).toBe("12.800px");
    expect(txt.children[0].style.top).toBe(`${(Math.ceil(8.4 * 64) / 64).toFixed(6)}px`);
    expect(txt.style.lineHeight).toBe("normal");
    a.destroy();
  });

  it("moves the shown row with the step, in the same frame as the bullets, and clips it with the padding a Backspace holds", () => {
    const a = secretMotion(input as unknown as HTMLInputElement, { shown: true, presses: 0 });
    input.fire("focus", {});
    for (const ch of "abcdefghijklmnopqrstuvwxyz0123456789abcd") typed(ch, { reads: 0 });
    input.scrollWidth = Math.round(40 * ADV);
    input.scrollLeft = 52;
    input.fire("scroll", {});
    const row = () => txt.children[0];
    for (let i = 0; i < 8; i++) {
      T += 16;
      frames.shift()?.();
      expect(row().style.left).toBe(`${(12.8 - input.scrollLeft).toFixed(3)}px`);
    }
    run(FAST);
    expect(row().style.left).toBe(`${(12.8 - 52).toFixed(3)}px`);
    // A held padding narrows the clip on the right as it narrows the box.
    input.style.paddingRight = "20.000px";
    input.fire("keyup", {});
    expect(txt.style.clipPath).toBe("inset(0.8px 20.800px 0.8px 12.800px)");
    a.destroy();
  });

  it("puts the shown row's layer on the input's box at every paint, so a field the layout moved is not left behind", () => {
    // Found in the review (2026-12-11): the management key's layer, placed
    // only on an edit, stayed over the label when a block was put above
    // its field. The layer is put on the input's box again at each paint.
    const a = secretMotion(input as unknown as HTMLInputElement, { shown: true, presses: 0 });
    input.fire("focus", {});
    for (const ch of "abc") typed(ch, { reads: 0 });
    const at = () => [txt.style.left, txt.style.top, txt.style.width, txt.style.height];
    expect(at()).toEqual(["40.000px", "100.000px", "382.000px", "32.000px"]);
    // Painted again with nothing moved: the layer stays exactly where it is.
    input.fire("select", {});
    expect(at()).toEqual(["40.000px", "100.000px", "382.000px", "32.000px"]);
    // A block 49 px tall put above the field moves it down; the next paint
    // (here a scroll) puts the layer on it, not where the field was.
    input.box = { left: 40, top: 149, width: 382, height: 32 };
    input.fire("scroll", {});
    T += 16;
    frames.shift()?.();
    expect(at()).toEqual(["40.000px", "149.000px", "382.000px", "32.000px"]);
    a.destroy();
  });

  it("a field with no eye and no text prop never holds a character in its layer", () => {
    const a = secretMotion(input as unknown as HTMLInputElement, hidden);
    input.fire("focus", {});
    for (const ch of "marker-1234") typed(ch, { reads: 0 });
    run(FAST);
    expect(txt.text()).toBe("");
    expect(txt.children.length).toBe(0);
    expect(input.hasAttribute("data-shown")).toBe(false);
    a.destroy();
  });

  it("empties the layer the turn its row is hidden, by the eye and by a reset alike, and as the field is destroyed", () => {
    const a = secretMotion(input as unknown as HTMLInputElement, hidden);
    input.fire("focus", {});
    for (const ch of "marker") typed(ch, { reads: 0 });
    a.update({ shown: true, presses: 1 });
    expect(txt.text()).toBe("marker");
    // The eye pressed again: the characters go at once, not at a midpoint.
    a.update({ shown: false, presses: 2 });
    expect(txt.text()).toBe("");
    expect(input.hasAttribute("data-shown")).toBe(false);
    // Shown again, then a reset (no press): empty at once.
    a.update({ shown: true, presses: 3 });
    expect(txt.text()).toBe("marker");
    a.update({ shown: false, presses: 3 });
    expect(txt.text()).toBe("");
    expect(txt.style.display).toBe("");
    // Shown, then destroyed.
    a.update({ shown: true, presses: 4 });
    expect(txt.text()).toBe("marker");
    a.destroy();
    expect(txt.text()).toBe("");
  });

  it("empties the layer while its field is inert (a dialog fading out), and draws it again if the field comes back", () => {
    // The framework makes what leaves inert at once (Svelte's outro), so
    // the characters never fade out with a closing dialog; found in the
    // build's headless proof, 2026-12-11.
    let seen: (() => void) | null = null;
    let watched: unknown = null;
    vi.stubGlobal("MutationObserver", class { constructor(f: () => void) { seen = f; } observe(t: unknown) { watched = t; } disconnect() { seen = null; } });
    (document as unknown as { documentElement: object }).documentElement = { root: true };
    const a = secretMotion(input as unknown as HTMLInputElement, { shown: true, presses: 0 });
    input.fire("focus", {});
    for (const ch of "marker") typed(ch, { reads: 0 });
    expect(txt.text()).toBe("marker");
    expect(watched).toEqual({ root: true });
    input.inertAbove = true;
    seen!();
    expect(txt.text()).toBe("");
    expect(input.hasAttribute("data-shown")).toBe(false);
    // Inert, an edit draws nothing either.
    typed("s", { reads: 0 });
    expect(txt.text()).toBe("");
    input.inertAbove = false;
    seen!();
    expect(txt.text()).toBe("markers");
    // Hidden, the watch goes.
    a.update({ shown: false, presses: 0 });
    expect(seen).toBeNull();
    a.destroy();
  });

  it("a reset during the eye's turn is the last word: the layer is emptied at once and the bullets' ink is back, whatever the fade was doing", () => {
    // SecretField's press (found in the typing motion's review, 2026-12-11:
    // a late toggle overturned the window's reset and left the password
    // shown): the row's state turns at the press, with the form's own rule
    // (lib/firstwayin peekAfter), and a reset is a change of shown with no
    // press, which the field takes at once.
    const a = secretMotion(input as unknown as HTMLInputElement, hidden);
    input.fire("focus", {});
    for (const ch of "marker") typed(ch, { reads: 0 });
    let state = peekAfter(PEEK_DEFAULT, "press", "first");
    a.update({ shown: state.first, presses: 1 });
    run(10);
    // Mid-turn: the bullets' ink going, the characters' not yet in.
    expect(String(input.style.color)).toMatch(/^color-mix\(in srgb, var\(--ink\) [\d.]+%, transparent\)$/);
    expect(txt.text()).toBe("marker");
    state = peekAfter(state, "away");
    a.update({ shown: state.first, presses: 1 });
    expect(state.first).toBe(false);
    expect(txt.text()).toBe("");
    expect(input.style.color ?? "").toBe("");
    expect(input.hasAttribute("data-shown")).toBe(false);
    run(FAST * 2);
    expect(txt.text()).toBe("");
    expect(input.type).toBe("password");
    a.destroy();
  });

  it("turns on the clock when no frame comes: the bullets' ink out, the characters' in, and nothing inline left", async () => {
    // The watch an earlier case left on the real clock ends first.
    await new Promise((r) => setTimeout(r, WATCH * 2));
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    try {
      const a = secretMotion(input as unknown as HTMLInputElement, hidden);
      input.fire("focus", {});
      for (const ch of "ab") typed(ch, { reads: 0 });
      run(FAST);
      a.update({ shown: true, presses: 1 });
      // No frame is ever run here: only the watch moves the turn.
      expect(txt.style.opacity).toBe("0.000");
      T += FAST;
      vi.advanceTimersByTime(WATCH);
      T += FAST;
      vi.advanceTimersByTime(WATCH);
      expect(input.style.color ?? "").toBe("");
      expect(txt.style.opacity).toBe("");
      expect(input.hasAttribute("data-shown")).toBe(true);
      a.destroy();
    } finally {
      vi.useRealTimers();
    }
  });

  it("turns at once under reduced motion and a contrast theme, and a key during the turn ends it in its end state", () => {
    const a = secretMotion(input as unknown as HTMLInputElement, hidden);
    input.fire("focus", {});
    for (const ch of "ab") typed(ch, { reads: 0 });
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    a.update({ shown: true, presses: 1 });
    expect(input.style.color ?? "").toBe("");
    expect(txt.style.opacity ?? "").toBe("");
    vi.stubGlobal("matchMedia", () => ({ matches: false }));
    a.update({ shown: false, presses: 2 });
    a.update({ shown: true, presses: 3 });
    run(10);
    expect(String(input.style.color)).toMatch(/^color-mix/);
    input.fire("keydown", {});
    expect(input.style.color ?? "").toBe("");
    expect(txt.style.opacity ?? "").toBe("");
    expect(txt.text()).toBe("ab");
    a.destroy();
  });

  it("fails safe: with no advance measured the field shows its bullets and the layer holds nothing", () => {
    pen.adv = Number.NaN;
    const a = secretMotion(input as unknown as HTMLInputElement, { shown: true, presses: 0 });
    input.fire("focus", {});
    for (const ch of "marker") typed(ch, { reads: 0 });
    expect(txt.text()).toBe("");
    expect(input.hasAttribute("data-shown")).toBe(false);
    // The measure back: the next edit draws the row.
    pen.adv = ADV;
    input.fire("focus", {});
    expect(txt.text()).toBe("marker");
    expect(input.hasAttribute("data-shown")).toBe(true);
    a.destroy();
  });

  it("fails safe: where the browser's bullets do not agree with the cells, the field shows its bullets", () => {
    const a = secretMotion(input as unknown as HTMLInputElement, { shown: true, presses: 0 });
    input.fire("focus", {});
    for (const ch of "abcdefghijklmnopqrstuvwxyz0123456789abcd") typed(ch, { reads: 0 });
    // Forty-one cells past the field, and a scroll width of forty-three
    // bullets.
    input.scrollWidth = Math.round(43 * ADV);
    typed("e", { reads: 0 });
    expect(txt.text()).toBe("");
    expect(input.hasAttribute("data-shown")).toBe(false);
    input.scrollWidth = Math.round(42 * ADV);
    typed("f", { reads: 0 });
    expect(txt.text()).toHaveLength(42);
    a.destroy();
  });

  it("fails safe where the field is not left to right: the field shows its bullets, and draws again once it is", () => {
    // Found in the security re-review, 2026-12-12: given dir=rtl, the field
    // stood its caret and selection at the right and the row at the left.
    // The stylesheet holds every secret field left to right; this backs it.
    vi.stubGlobal("getComputedStyle", () => ({ ...STYLE, direction: "rtl" }));
    const a = secretMotion(input as unknown as HTMLInputElement, { shown: true, presses: 0 });
    input.fire("focus", {});
    for (const ch of "marker") typed(ch, { reads: 0 });
    expect(txt.text()).toBe("");
    expect(txt.children.length).toBe(0);
    expect(input.hasAttribute("data-shown")).toBe(false);
    expect(input.type).toBe("password");
    vi.stubGlobal("getComputedStyle", () => ({ ...STYLE }));
    typed("s", { reads: 0 });
    expect(txt.text()).toBe("markers");
    expect(input.hasAttribute("data-shown")).toBe(true);
    a.destroy();
  });

  it("shows its bullets while a composition runs, whatever writes the value, and draws the row again at its end", () => {
    // The gate holds a composition's updates from this field until its end
    // (lib/secretChars), so the row could not follow them: bullets, never a
    // row that differs from the input (found in the security re-review,
    // 2026-12-12).
    const a = secretMotion(input as unknown as HTMLInputElement, { shown: true, presses: 0 });
    input.fire("focus", {});
    for (const ch of "ab") typed(ch, { reads: 0 });
    expect(txt.text()).toBe("ab");
    input.fire("compositionstart", {});
    expect(txt.text()).toBe("");
    expect(input.hasAttribute("data-shown")).toBe(false);
    input.value = "abc";
    input.selectionStart = input.selectionEnd = 3;
    secretWritten(input as unknown as HTMLInputElement, 3);
    expect(txt.text()).toBe("");
    input.fire("compositionend", {});
    expect(txt.text()).toBe("abc");
    expect(input.hasAttribute("data-shown")).toBe(true);
    a.destroy();
  });

  it("shows the bullets when the row's own placing throws in a frame, and lets nothing escape; the next focus draws it again", () => {
    // Every draw of the layer is guarded (found in the security re-review,
    // 2026-12-12: draw() placed the row unguarded, though paint() was).
    const a = secretMotion(input as unknown as HTMLInputElement, { shown: true, presses: 0 });
    input.fire("focus", {});
    for (const ch of "marker") typed(ch, { reads: 0 });
    expect(txt.text()).toBe("marker");
    txt.broken = true;
    expect(() => input.fire("keyup", {})).not.toThrow();
    expect(() => run(FAST)).not.toThrow();
    expect(txt.text()).toBe("");
    expect(input.hasAttribute("data-shown")).toBe(false);
    txt.broken = false;
    input.fire("focus", {});
    expect(txt.text()).toBe("marker");
    a.destroy();
  });

  it("measures again on a resize while the field has the focus, and listens only then", () => {
    const on = new Map<string, () => void>();
    let adds = 0, removes = 0;
    vi.stubGlobal("window", {
      devicePixelRatio: 1.25,
      addEventListener: (t: string, f: () => void) => { adds++; on.set(t, f); },
      removeEventListener: (t: string, f: () => void) => { removes++; if (on.get(t) === f) on.delete(t); },
    });
    const a = secretMotion(input as unknown as HTMLInputElement, hidden);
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

  it("leaves nothing of a destroyed field running: a turn cut short asks for no frame's work, and the document may be gone", async () => {
    // Found in the build's review (2026-12-11): the turn's timer outlived
    // the field and reached for a document that was gone. The turn no
    // longer has a timer of its own; the field is dropped from the ticker.
    await new Promise((r) => setTimeout(r, WATCH * 2));
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    try {
      const a = secretMotion(input as unknown as HTMLInputElement, hidden);
      input.fire("focus", {});
      for (const ch of "ab") typed(ch, { reads: 0 });
      a.update({ shown: true, presses: 1 });
      a.destroy();
      expect(txt.text()).toBe("");
      vi.stubGlobal("document", new Proxy({}, { get() { throw new ReferenceError("document is not defined"); } }));
      expect(() => vi.advanceTimersByTime(WATCH * 4)).not.toThrow();
      expect(() => { while (frames.length) frames.shift()!(); }).not.toThrow();
      expect(txt.text()).toBe("");
    } finally {
      vi.useRealTimers();
    }
  });

  it("leaves no empty style attribute on the input once a step or a turn is over", () => {
    const a = secretMotion(input as unknown as HTMLInputElement, hidden);
    input.fire("focus", {});
    for (const ch of "abcdefghijklmnopqrstuvwxyz0123456789abcd") typed(ch, { reads: 0 });
    input.scrollLeft = 52;
    input.fire("scroll", {});
    run(FAST + 1);
    expect(input.style.cssText).toBe("");
    expect(input.styleDropped).toBeGreaterThan(0);
    const dropped = input.styleDropped;
    input.scrollWidth = Math.round(40 * ADV);
    a.update({ shown: true, presses: 1 });
    run(FAST + 1);
    run(FAST + 1);
    expect(input.style.cssText).toBe("");
    expect(input.styleDropped).toBeGreaterThan(dropped);
    a.destroy();
  });
});

// An input that runs, as a browser does at its target, the capture
// listeners first and then the plain ones, each in the order it was added,
// and honours stopImmediatePropagation: what the gate (lib/secretChars,
// capture) and this field (plain) hear together.
type Fired = { prevented: boolean; stopped: boolean };
class CaptureInput {
  type = "password";
  scrollLeft = 0;
  get scrollWidth() { return Math.round([...this.value].length * ADV); }
  selectionStart = 0;
  selectionEnd = 0;
  style = new FakeStyle();
  value = "";
  attrs = new Map<string, string>();
  listeners: { type: string; fn: (e: unknown) => void; capture: boolean }[] = [];
  nextElementSibling: FakeEl;
  constructor(first: FakeEl) { this.nextElementSibling = first; }
  addEventListener(type: string, fn: (e: unknown) => void, o?: { capture?: boolean }) { this.listeners.push({ type, fn, capture: !!o?.capture }); }
  removeEventListener(type: string, fn: (e: unknown) => void) { this.listeners = this.listeners.filter((l) => !(l.type === type && l.fn === fn)); }
  fire(type: string, props: Record<string, unknown> = {}): Fired {
    const r: Fired = { prevented: false, stopped: false };
    const e = { type, ...props, preventDefault: () => { r.prevented = true; }, stopImmediatePropagation: () => { r.stopped = true; } };
    for (const capture of [true, false]) {
      for (const l of [...this.listeners]) {
        if (r.stopped) return r;
        if (l.type === type && l.capture === capture) l.fn(e);
      }
    }
    return r;
  }
  dispatchEvent(e: { type: string }) { this.fire(e.type, {}); return true; }
  setSelectionRange(a: number, z: number) { this.selectionStart = a; this.selectionEnd = z; }
  getBoundingClientRect() { return { left: 40, top: 100, width: 382, height: 32 }; }
  setAttribute(a: string, v: string) { this.attrs.set(a, v); }
  hasAttribute(a: string) { return this.attrs.has(a); }
  removeAttribute(a: string) { this.attrs.delete(a); }
  closest() { return null; }
}

// The security re-review of the field that stays a password field
// (2026-12-12): a layer with text holds exactly its input's value, at every
// write of the value, the app's own included, whatever the motion was
// waiting for; and a hide empties the layer first, so nothing its own
// drawing throws can stop it. Measured in headless Edge 159 first
// (rc1.mjs, rc2.mjs of that review), shown here with the gate and the
// field on one input.
describe("a layer with text holds exactly its input's value, and a hide empties it first", () => {
  let input: CaptureInput, txt: FakeEl, fx: FakeEl, frames: (() => void)[], T: number;
  const pen = { font: "", letterSpacing: "", measureText: (t: string) => ({ width: t === "0" ? ADV : NaN }) };
  const run = (ms: number) => {
    T += ms;
    for (let i = 0; i < 100 && frames.length; i++) frames.shift()!();
  };
  beforeEach(() => {
    frames = [];
    T = 1000;
    vi.stubGlobal("performance", { now: () => T });
    txt = new FakeEl(["secret-text"]);
    fx = new FakeEl(["secret-fx"]);
    fx.children = [new FakeEl(["edge"]), new FakeEl(["trace"])];
    txt.nextElementSibling = fx;
    input = new CaptureInput(txt);
    vi.stubGlobal("HTMLElement", FakeEl);
    vi.stubGlobal("window", { devicePixelRatio: 1.25 });
    vi.stubGlobal("document", {
      activeElement: input,
      createElement: (tag: string) => (tag === "canvas" ? { getContext: () => pen } : new FakeEl()),
    });
    vi.stubGlobal("getComputedStyle", () => ({ ...STYLE }));
    vi.stubGlobal("requestAnimationFrame", (f: () => void) => { frames.push(f); return frames.length; });
    vi.stubGlobal("matchMedia", () => ({ matches: false }));
  });
  afterEach(() => {
    run(10_000);
    vi.unstubAllGlobals();
  });

  const el = () => input as unknown as HTMLInputElement;
  // A key that types one character, as the browser sends it.
  const typed = (ch: string) => {
    input.fire("keydown", {});
    input.fire("beforeinput", { inputType: "insertText", cancelable: true, data: ch });
    input.value += ch;
    input.selectionStart = input.selectionEnd = input.value.length;
    input.fire("input", { inputType: "insertText" });
  };
  // The app's own clearing of the value after a send, as SecretField's
  // effect reports it: Svelte's bind writes the input, then the length.
  const cleared = () => {
    input.value = "";
    input.selectionStart = input.selectionEnd = 0;
    secretWritten(el(), 0);
  };
  const always = { shown: true, presses: 0 }; // the management key: always shown

  it("empties the management key's layer with its value when it is sent by the mouse, with no key before it", () => {
    const a = secretMotion(el(), always);
    input.fire("focus", {});
    for (const ch of "0123abcd") typed(ch);
    expect(txt.text()).toBe("0123abcd");
    cleared();
    expect(txt.text()).toBe("");
    a.destroy();
  });

  // Measured in headless Edge 159, 2026-12-12: Enter in the management
  // key's field fires keydown, beforeinput insertLineBreak and submit, and
  // no input; the form clears the value; the layer kept all 32 characters,
  // drawn and displayed, until the next key.
  it("draws a shown row again from the value the app wrote after Enter (beforeinput insertLineBreak, no input)", () => {
    const a = secretMotion(el(), always);
    input.fire("focus", {});
    for (const ch of "0123abcd") typed(ch);
    input.fire("keydown", {});
    input.fire("beforeinput", { inputType: "insertLineBreak", cancelable: true, data: null });
    cleared();
    try {
      expect(txt.text()).toBe("");
      expect(input.hasAttribute("data-shown")).toBe(true);
      // The next key draws from the value as it stands, with nothing left.
      typed("f");
      expect(txt.text()).toBe("f");
    } finally {
      a.destroy();
    }
  });

  it("draws a shown row again after a key that edited nothing (Delete at the end), then a send by the mouse", () => {
    const a = secretMotion(el(), always);
    input.fire("focus", {});
    for (const ch of "0123abcd") typed(ch);
    input.fire("keydown", {});
    input.fire("beforeinput", { inputType: "deleteContentForward", cancelable: true, data: null });
    cleared();
    try {
      expect(txt.text()).toBe("");
    } finally {
      a.destroy();
    }
  });

  // The gate's put-back stopped the compositionend (stopImmediatePropagation)
  // until then, which is the event the motion ends its composition on: it
  // waited for one for ever, and took no write of the app's until then.
  it("draws a shown row again from the app's write after a composition the gate refused", () => {
    let bound = "";
    const g = secretGate(el(), { accepted: () => bound, refused: () => {}, edited: () => {} });
    // Svelte's bind: a plain input listener, added before the motion's.
    input.addEventListener("input", () => { bound = input.value; });
    const a = secretMotion(el(), always);
    input.fire("focus", {});
    for (const ch of "0123abcd") typed(ch);
    expect(bound).toBe("0123abcd");
    input.fire("compositionstart", {});
    input.fire("beforeinput", { inputType: "insertCompositionText", cancelable: false, isComposing: true, data: null });
    input.value = "0123abcd" + String.fromCodePoint(0x4f60);
    input.fire("input", { inputType: "insertCompositionText", isComposing: true });
    // While it runs, the field shows its bullets: the gate holds its
    // updates from the motion, so the row could not follow them.
    expect(txt.text()).toBe("");
    // Put back, and let through to the motion, which ends its composition.
    expect(input.fire("compositionend", {}).stopped).toBe(false);
    // Refused whole: the field holds what it held, and the bound state too.
    expect(input.value).toBe("0123abcd");
    expect(bound).toBe("0123abcd");
    expect(txt.text()).toBe("0123abcd");
    cleared();
    try {
      expect(txt.text()).toBe("");
    } finally {
      a.destroy();
      g.destroy();
    }
  });

  it("traces nothing for a composition the gate refused, and traces one it took", () => {
    let bound = "";
    const g = secretGate(el(), { accepted: () => bound, refused: () => {}, edited: () => {} });
    input.addEventListener("input", () => { bound = input.value; });
    const a = secretMotion(el(), { shown: false, presses: 0 });
    input.fire("focus", {});
    for (const ch of "abcdef") typed(ch);
    run(MOVE + 1);
    const bar = fx.children[1];
    // A refused composition over a selection of three: put back, no trace.
    input.setSelectionRange(1, 4);
    input.fire("compositionstart", {});
    input.value = "a" + String.fromCodePoint(0x4f60) + "ef";
    input.setSelectionRange(2, 2);
    input.fire("input", { inputType: "insertCompositionText", isComposing: true });
    input.fire("compositionend", {});
    expect(input.value).toBe("abcdef");
    T += 20;
    while (frames.length) frames.shift()!();
    expect(Number(bar.style.opacity ?? 0)).toBe(0);
    // The control: a composition the gate takes leaves its trace.
    input.setSelectionRange(6, 6);
    input.fire("compositionstart", {});
    input.value = "abcdefn";
    input.setSelectionRange(7, 7);
    input.fire("input", { inputType: "insertCompositionText", isComposing: true });
    input.fire("compositionend", {});
    expect(bound).toBe("abcdefn");
    T += 20;
    frames.shift()?.();
    expect(Number(bar.style.opacity)).toBeGreaterThan(0);
    a.destroy();
    g.destroy();
  });

  // The direction's fail-safe names a script error. No error of the
  // engine's own was found on these paths; this breaks the layer's measure
  // by hand, as the re-review did in headless Edge, where the eye then
  // could not hide its row and a reset could not either.
  it("empties the layer when its row is hidden, though the layer's own drawing throws on the way", () => {
    const a = secretMotion(el(), { shown: true, presses: 1 });
    input.fire("focus", {});
    for (const ch of "marker") typed(ch);
    expect(txt.text()).toBe("marker");
    txt.broken = true;
    // Nothing escapes the hide now.
    expect(() => a.update({ shown: false, presses: 1 })).not.toThrow();
    try {
      expect(txt.text()).toBe("");
      expect(input.hasAttribute("data-shown")).toBe(false);
    } finally {
      txt.broken = false;
      a.destroy();
    }
  });

  it("empties the layer as the field is destroyed, though the layer's own drawing throws on the way", () => {
    const a = secretMotion(el(), { shown: true, presses: 1 });
    input.fire("focus", {});
    for (const ch of "marker") typed(ch);
    txt.broken = true;
    expect(() => a.destroy()).not.toThrow();
    try {
      expect(txt.text()).toBe("");
      // The destroyed field listens to nothing more.
      expect(input.listeners.length).toBe(0);
    } finally {
      txt.broken = false;
      a.destroy();
    }
  });
});

describe("the source keeps its promises", () => {
  it("reads no event's data, keeps no secret, and says so where it counts or draws", () => {
    expect(code).not.toMatch(/\.data\b/);
    expect(code).not.toMatch(/console\./);
    expect(source).toMatch(/event\.data is never read/);
    // The places are counted in cells, one per bullet, in both states.
    expect(source).toMatch(/const pt = cellsOf\(this\.el\.value, e, cellsBefore\);\n\s*const x = pt\.at \* m\.adv;/);
    expect(code).not.toMatch(/measureTo|this\.el\.value\.slice\(0/);
    // The measuring canvas is detached, never drawn on, and given "0".
    expect(source).not.toMatch(/fillText|strokeText|appendChild/);
    expect(code.match(/measureText\(/g)).toEqual(["measureText("]);
    expect(code).toMatch(/measureText\("0"\)/);
    // The one exception to the secrets rule is written where it is made.
    expect(source).toMatch(/THE ONE\n\/\/ EXCEPTION to the secrets rule/);
    // The characters go into text nodes of the layer, never into an
    // attribute, a dataset, a style or a log.
    expect(code).not.toMatch(/dataset|innerHTML|setAttribute\([^)]*value/);
  });

  it("draws the shown row at every write of the value, and empties the layer first at every hide", () => {
    // The security re-review, 2026-12-12: a write while an edit or a
    // composition seemed under way was not drawn, and a hide settled what ran
    // before it emptied.
    expect(code).toMatch(/if \(this\.before \|\| this\.comp\) \{ this\.paint\(\); return; \}/);
    expect(code).toMatch(/if \(!on\) \{\n\s*this\.shown = false;\n\s*this\.watchInert\(false\);\n\s*this\.empty\(\);\n\s*try \{ this\.settle\(\); \} catch \{/);
    expect(code).toMatch(/destroy\(\) \{\n\s*this\.shown = false;\n\s*this\.watchInert\(false\);\n\s*this\.empty\(\);\n\s*try \{ this\.settle\(\); \} catch \{/);
    expect(code).toMatch(/if \(this\.drawn\) \{\n\s*try \{ this\.placeText\(\); \} catch \{ this\.fail\(\); \}/);
    expect(code).toMatch(/if \(getComputedStyle\(this\.el\)\.direction !== "ltr"\) throw/);
  });

  it("never changes the input's type: a secret field stays a password field", () => {
    expect(code).not.toMatch(/\.type\s*=[^=]/);
    expect(code).not.toMatch(/"text"/);
  });
});
