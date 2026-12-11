// The typing motion of a secret's field (APP.md §6, Motion, *Typing a
// secret*; the typing motion, ruled 2026-12-11: design C of the study,
// "step and trace", at its plain strength). The owner asked that typing a
// password be felt, most of all once the field is full and the text stands
// against its right edge, in the hidden state and the shown one alike.
//
// Every edit leaves a trace under exactly what it changed: a character
// added, an accent cell with a small bar that rises in and fades; one
// removed, a grey cell that narrows into the caret, sinks and fades. When
// the text is wider than the field, the row itself steps: the browser's
// one-advance scroll is held and eased, so a new character is seen to come
// in from the edge and a removed one to leave. A soft fade at the left edge
// says that more text runs off there. The next key always ends what is
// running, at once: nothing queues. Under reduced motion there is no trace
// and no step, and the edge, a state rather than a motion, stays.
//
// What it reads, and why that is safe. In the hidden state nothing but the
// value's length, the selection, the scroll and the code-point counts of a
// prefix (below, used at once and dropped) is read; event.data, which
// carries the typed characters even in a password field, is never read.
// In the shown state the characters are on screen in the input already,
// and a trace is placed by measuring a prefix on a detached canvas that is
// never drawn on and never in the document; two numbers are kept. The layer
// it draws is aria-hidden, takes no pointer and holds no text, and the
// input stays the browser's own: its editing, caret, selection, clipboard
// rules, undo and accessible name are untouched.
import { prefersReducedMotion } from "svelte/motion";
import { FAST, MOVE, RHYTHM, TURN_OUT, enter, exit } from "./motion";

// The trace's travel: an added cell rises this far into place, a removed
// one sinks as far (the study's plain strength).
export const RISE = 2.5;
// The trace's foot, a firm bar under the washed cell, in CSS px.
export const BAR = 2;
// How far the left edge's fade reaches over the glyphs, in CSS px.
export const EDGE = 20;
// A scroll the browser makes within this long of a key or an edit is the
// key's own (the browser scrolls after the input event, in the next frame);
// any later one (a focus, a click) is left alone.
export const LIVE = 50;
// The watch: while something moves and no frame has come for this long,
// the motion is moved on by a timer, so that its end state (the eye's
// type turned, the row at the browser's scroll, the padding let go) is
// never late for want of frames. Headless Edge was measured giving no
// frame for 300 ms and more after the eye's press (2026-12-11); the
// motion is timed by the clock, so a late frame only skips its middle.
export const WATCH = 50;
// A gap between keys longer than this starts a new rhythm: the first key
// after a pause steps over the whole of FAST.
export const PAUSE = 400;

// ---------- the pure arithmetic ----------

// Sel is what an edit is told from, before and after it: the selection
// and the length, never a character.
export interface Sel { ss: number; se: number; len: number }
export interface Edit { kind: "ins" | "del"; at: number; n: number }

// editOf: what an edit added or removed, in UTF-16 units, from its
// inputType and the selection and length before and after (the probe's
// table: insertText, insertFromPaste, insertReplacementText and the other
// inserts; deleteContentBackward and -Forward, the word and line deletes,
// deleteByCut, deleteByDrag; historyUndo and historyRedo, which give only
// the lengths). A composition's own updates are none: compositionend
// traces what it committed. A replaced selection traces the inserted run;
// the removed part is seen in the row closing up, as today.
export function editOf(type: string, b: Sel, a: Sel): Edit | null {
  if (type === "insertCompositionText") return null;
  if (type === "historyUndo" || type === "historyRedo") {
    if (a.len > b.len) {
      const n = a.len - b.len;
      return { kind: "ins", at: Math.max(0, a.se > a.ss ? a.ss : a.ss - n), n };
    }
    if (a.len < b.len) return { kind: "del", at: a.ss, n: b.len - a.len };
    return null;
  }
  if (type.startsWith("delete")) {
    const n = b.len - a.len;
    return n > 0 ? { kind: "del", at: a.ss, n } : null;
  }
  if (!type.startsWith("insert")) return null;
  const n = a.len - b.len + (b.se - b.ss);
  return n > 0 ? { kind: "ins", at: b.ss, n } : null;
}

// codePoints counts the code points of s from start to end. It reads the
// characters only to count them, so that the hidden state's trace sits
// under the right bullet after an astral character (one bullet each, where
// it is two UTF-16 units); the count is used at once and dropped. No
// substring of the value is made.
export function codePoints(s: string, end: number = s.length, start = 0): number {
  let n = 0;
  for (let i = start; i < end; i++) {
    const c = s.charCodeAt(i);
    if (c >= 0xdc00 && c <= 0xdfff && i > start && (s.charCodeAt(i - 1) & 0xfc00) === 0xd800) continue;
    n++;
  }
  return n;
}

// pointsOf turns an edit's UTF-16 place and count into code points, from
// the value after it and the count of code points before it (a removed
// run is gone from the value). Counted, used at once, dropped.
export function pointsOf(value: string, e: Edit, before: number): { at: number; n: number } {
  const at = codePoints(value, e.at);
  if (e.kind === "ins") return { at, n: codePoints(value, Math.min(value.length, e.at + e.n), e.at) };
  return { at, n: Math.max(0, before - codePoints(value)) };
}

// gapOf: the last gap between two keys, or Infinity after a pause.
export function gapOf(last: number, now: number): number {
  const g = now - last;
  return g > 0 && g <= PAUSE ? g : Infinity;
}

// stepTime: how long the row's step lasts. FAST, cut to RHYTHM of the last
// gap between keys, so that under a held key the step ends before the next
// key comes (the judge's rhythm rule; the study took the shortest of the
// last three gaps). Zero under reduced motion.
export function stepTime(gap: number, reduced: boolean = prefersReducedMotion.current): number {
  if (reduced) return 0;
  return Math.max(0, Math.min(FAST, RHYTHM * gap));
}

// traceTime: how long a trace lasts. MOVE, never cut: the next key
// replaces it outright. Zero under reduced motion.
export function traceTime(reduced: boolean = prefersReducedMotion.current): number {
  return reduced ? 0 : MOVE;
}

// turnTimes: the eye's turn, out and in. FAST in all, TURN_OUT of it for
// the old ink to leave (the owner, ruled 2026-12-11: the fade kept, and
// faster). At once under reduced motion and under a forced-colours theme,
// where the ink is the system's and cannot fade.
export function turnTimes(reduced: boolean, forced: boolean): [number, number] {
  if (reduced || forced) return [0, 0];
  const out = FAST * TURN_OUT;
  return [out, FAST - out];
}

// stepFrom: where the row's step starts. One advance back from the scroll
// the browser asked for; the rest of a longer jump (a paste, Home) is at
// once.
export function stepFrom(prev: number, next: number, adv: number): number {
  const d = next - prev;
  return next - Math.sign(d) * Math.min(Math.abs(d), adv);
}

// traceAt: the trace's look at p, its share of its time (0 to 1). y is
// the share of RISE it stands below its place (an added cell rises in
// over the first half; a removed one sinks), w the share of its width (a
// removed cell narrows into the caret), o its opacity (it holds, then
// goes, on the exit's curve).
export function traceAt(kind: "ins" | "del", p: number): { y: number; w: number; o: number } {
  const q = Math.min(1, Math.max(0, p));
  const o = 1 - exit(q);
  if (kind === "ins") return { y: 1 - enter(Math.min(1, q * 2)), w: 1, o };
  return { y: enter(q), w: 1 - enter(q), o };
}

// edgeShare: the left edge's opacity. It grows with the first advance of
// scroll, steps back while the caret is within its reach of the left side
// (it never hides the caret), and stands aside while text is selected, so
// that nothing of this layer lies over the selection.
export function edgeShare(scroll: number, caretX: number, adv: number, selected: boolean): number {
  if (selected || scroll <= 0 || adv <= 0) return 0;
  const grow = Math.min(1, scroll / adv);
  return grow * Math.min(1, Math.max(0, (caretX - EDGE) / EDGE));
}

// ---------- the field ----------

interface Metrics { adv: number; sp: number; left: number; cw: number; pr: number; bw: number; font: string; ls: string; dpr: number }
interface Step { from: number; to: number; pad: number; t0: number; dur: number }
interface Trace { kind: "ins" | "del"; x: number; w: number; t0: number; dur: number; seen: boolean }
interface Turn { flip: () => unknown; out: number; inn: number; t0: number; phase: "out" | "in"; scroll: number }

// A detached canvas for text measurement: never in the document and never
// drawn on. Made on first use.
let canvas: CanvasRenderingContext2D | null = null;
function ctx(): CanvasRenderingContext2D | null {
  if (!canvas && typeof document !== "undefined") canvas = document.createElement("canvas").getContext("2d");
  return canvas;
}

const fields = new Set<Field>();
const byInput = new WeakMap<HTMLInputElement, Field>();
let ticking = false;
const clock = () => performance.now();

// One ticker for every field, running only while something moves, with
// the watch beside it (WATCH).
let lastFrame = 0;
let watching = false;
function wake() {
  if (!watching) {
    watching = true;
    setTimeout(watch, WATCH);
  }
  if (ticking) return;
  ticking = true;
  lastFrame = clock();
  requestAnimationFrame(tick);
}
function advance(t: number): boolean {
  let busy = false;
  for (const f of fields) busy = f.frame(t) || busy;
  return busy;
}
function tick() {
  lastFrame = clock();
  if (advance(lastFrame)) requestAnimationFrame(tick);
  else ticking = false;
}
function watch() {
  watching = false;
  if (!ticking) return;
  const t = clock();
  // No frame for a while: move on by the clock; the frame still asked for
  // takes over when it comes.
  if (t - lastFrame >= WATCH && !advance(t)) return;
  watching = true;
  setTimeout(watch, WATCH);
}

class Field {
  el: HTMLInputElement;
  fx: HTMLElement | null;
  edge: HTMLElement | null;
  bar: HTMLElement | null;
  m: Metrics | null = null;
  rest = 0; // the scroll the browser last asked for
  wrote: number | null = null; // this field's own last scroll write, so its echo passes
  step: Step | null = null;
  trace: Trace | null = null;
  turn: Turn | null = null;
  before: (Sel & { type: string; cp: number; x: number | null; w: number | null }) | null = null;
  comp: { len: number; sel: number } | null = null;
  lastKey = -Infinity;
  gap = Infinity;
  armed = -Infinity;
  edited = false;
  len = 0; // the length after the last edit this field saw
  ax = 0; // the layer's left and top, as last placed
  ay = 0;
  gone = false; // destroyed: nothing of this field runs again
  later: ReturnType<typeof setTimeout> | null = null; // the turn's second ask for its scroll
  off: (() => void)[] = [];

  constructor(el: HTMLInputElement) {
    this.el = el;
    const fx = el.nextElementSibling;
    this.fx = fx instanceof HTMLElement && fx.classList.contains("secret-fx") ? fx : null;
    this.edge = this.fx?.querySelector<HTMLElement>(".edge") ?? null;
    this.bar = this.fx?.querySelector<HTMLElement>(".trace") ?? null;
    this.len = el.value.length;
    const on = <K extends keyof HTMLElementEventMap>(type: K, fn: (e: HTMLElementEventMap[K]) => void) => {
      el.addEventListener(type, fn);
      this.off.push(() => el.removeEventListener(type, fn));
    };
    on("keydown", () => {
      const now = clock();
      this.before = null;
      this.settle();
      this.gap = gapOf(this.lastKey, now);
      this.lastKey = now;
      this.armed = now;
      this.edited = false;
    });
    // event.data is never read: it carries the typed characters.
    on("beforeinput", (e) => {
      this.settle();
      this.armed = clock();
      this.edited = true;
      if (e.inputType === "insertCompositionText") return;
      const v = el.value;
      const ss = el.selectionStart ?? 0, se = el.selectionEnd ?? 0;
      const b = { ss, se, len: v.length, type: e.inputType, cp: codePoints(v), x: null as number | null, w: null as number | null };
      // Shown only: where the removed run stands and how wide it is,
      // measured before it goes (a glyph the face lacks is wider than one
      // advance). The characters are on screen in the input; two numbers
      // are kept, never the text.
      if (this.shown() && e.inputType.startsWith("delete")) {
        let a = ss, z = se;
        if (a === z) {
          if (e.inputType.includes("Backward")) a = Math.max(0, a - (a >= 2 && (v.charCodeAt(a - 1) & 0xfc00) === 0xdc00 ? 2 : 1));
          else z = Math.min(v.length, z + ((v.charCodeAt(z) & 0xfc00) === 0xd800 ? 2 : 1));
        }
        b.x = this.measureTo(a);
        b.w = this.measureTo(z) - b.x;
      }
      this.before = b;
    });
    on("input", (e) => this.onInput(e as InputEvent));
    on("compositionstart", () => {
      this.settle();
      this.comp = { len: el.value.length, sel: (el.selectionEnd ?? 0) - (el.selectionStart ?? 0) };
    });
    on("compositionend", () => {
      const c = this.comp;
      this.comp = null;
      this.len = el.value.length;
      if (!c) return;
      const n = el.value.length - c.len + c.sel;
      if (n > 0) this.startTrace({ kind: "ins", at: Math.max(0, (el.selectionEnd ?? 0) - n), n }, codePoints(el.value));
    });
    on("scroll", () => this.onScroll());
    on("mousedown", () => this.settle());
    on("keyup", () => this.draw());
    on("select", () => this.draw());
    on("selectionchange" as keyof HTMLElementEventMap, () => this.draw());
    on("focus", () => { this.measure(); this.resize(true); this.rest = el.scrollLeft; this.draw(); });
    on("blur", () => { this.settle(); this.resize(false); this.rest = el.scrollLeft; this.draw(); });
    fields.add(this);
    byInput.set(el, this);
  }

  destroy() {
    this.settle();
    this.gone = true;
    if (this.later !== null) clearTimeout(this.later);
    this.later = null;
    this.resize(false);
    for (const f of this.off) f();
    fields.delete(this);
    byInput.delete(this.el);
  }

  // While the field has the focus, a change of the window's size or scale
  // measures it again, so that the advance, the content box and the bar's
  // snap to device pixels follow it (the study's prototype listened for the
  // same; found in the build's review, 2026-12-11).
  sized = () => { if (!this.gone) { this.measure(); this.draw(); } };
  sizing = false;
  resize(on: boolean) {
    if (on === this.sizing || typeof window === "undefined" || typeof window.addEventListener !== "function") return;
    this.sizing = on;
    if (on) window.addEventListener("resize", this.sized);
    else window.removeEventListener("resize", this.sized);
  }

  shown(): boolean {
    return this.el.type !== "password";
  }

  // The advance from a constant sample character, the content box from the
  // computed style. This is the one text measurement the hidden state
  // makes: the constant "0", which holds no character of the value; the
  // shown state alone measures a prefix (measureTo, below).
  measure() {
    const el = this.el, s = getComputedStyle(el), c = ctx();
    if (!c) return;
    // The face from its longhands: under a contrast theme the computed
    // shorthand came back as nothing the canvas takes, which left it on its
    // default face and the advance a fifth short (measured 2026-12-11).
    const font = `${s.fontStyle} ${s.fontWeight} ${s.fontSize} ${s.fontFamily}`;
    c.font = font;
    c.letterSpacing = s.letterSpacing;
    const adv = c.measureText("0").width;
    const sp = parseFloat(s.letterSpacing) || 0;
    const left = (parseFloat(s.borderLeftWidth) || 0) + (parseFloat(s.paddingLeft) || 0);
    const held = el.style.paddingRight !== "";
    const pr = held && this.m ? this.m.pr : parseFloat(s.paddingRight) || 0;
    const bw = el.getBoundingClientRect().width;
    const right = (parseFloat(s.borderRightWidth) || 0) + pr;
    const top = parseFloat(s.borderTopWidth) || 0;
    // The bottom keeps the border and the focus underline's second pixel
    // clear: the trace's bar never paints over them.
    const bottom = 2 * (parseFloat(s.borderBottomWidth) || 0);
    this.m = { adv, sp, left, cw: bw - left - right, pr, bw, font, ls: s.letterSpacing, dpr: window.devicePixelRatio || 1 };
    if (this.fx) this.fx.style.clipPath = `inset(${top}px ${right.toFixed(3)}px ${bottom}px ${left.toFixed(3)}px)`;
    if (this.edge) this.edge.style.left = `${left.toFixed(3)}px`;
    // The bar on whole device pixels, so it is as firm at 1.25 as at 1.
    const dpr = this.m.dpr;
    if (this.bar) this.bar.style.setProperty("--bar", `${Math.max(1, Math.round(BAR * dpr)) / dpr}px`);
  }

  // The layer is shown only while it draws something, and placed on the
  // input's border box from the two boxes as they stand each time it is
  // shown, so a layout that moved since is followed. At rest it is not
  // displayed at all, and no positioned box is put around the input for it
  // (app.css, the typing motion): either changed how the field or its eye
  // is painted, and the field at rest must be what it was.
  show(on: boolean) {
    const fx = this.fx;
    if (!fx) return;
    const shown = fx.style.display === "block";
    if (on === shown) return;
    fx.style.display = on ? "block" : "";
    if (on) this.anchor();
  }

  anchor() {
    const fx = this.fx;
    if (!fx) return;
    const a = this.el.getBoundingClientRect(), b = fx.getBoundingClientRect();
    this.ax += a.left - b.left;
    this.ay += a.top - b.top;
    fx.style.left = `${this.ax.toFixed(3)}px`;
    fx.style.top = `${this.ay.toFixed(3)}px`;
    fx.style.width = `${a.width.toFixed(3)}px`;
    fx.style.height = `${a.height.toFixed(3)}px`;
  }

  // The x of index i (UTF-16) in the unscrolled row. Hidden: every bullet
  // is one advance, one per code point (counted, used, dropped). Shown:
  // measured on the detached canvas, which draws nothing.
  measureTo(i: number): number {
    const m = this.m;
    if (!m) return 0;
    if (!this.shown()) return codePoints(this.el.value, i) * m.adv;
    const c = ctx();
    if (!c) return 0;
    c.font = m.font;
    c.letterSpacing = m.ls;
    return c.measureText(this.el.value.slice(0, i)).width;
  }

  onInput(e: InputEvent) {
    const el = this.el, b = this.before;
    this.before = null;
    this.len = el.value.length;
    if (e.inputType === "insertCompositionText" || this.comp || !b) { this.draw(); return; }
    const a = { ss: el.selectionStart ?? 0, se: el.selectionEnd ?? 0, len: el.value.length };
    const edit = editOf(e.inputType, b, a);
    if (edit) this.startTrace(edit, b.cp, edit.kind === "del" && b.x !== null && b.w !== null ? { x: b.x, w: b.w } : null);
    this.draw();
  }

  // The trace: a cell under what an edit changed, placed from the edit's
  // place and count alone (hidden) or by measurement (shown).
  startTrace(e: Edit, cpBefore: number, measured: { x: number; w: number } | null = null) {
    const dur = traceTime();
    if (!this.m) this.measure();
    const m = this.m;
    if (dur <= 0 || !m || e.n <= 0) { this.trace = null; this.draw(); return; }
    let x: number, w: number;
    if (measured) {
      x = measured.x;
      w = measured.w;
    } else if (this.shown()) {
      x = this.measureTo(e.at);
      w = e.kind === "ins" ? this.measureTo(e.at + e.n) - x : pointsOf(this.el.value, e, cpBefore).n * m.adv;
    } else {
      const pt = pointsOf(this.el.value, e, cpBefore);
      x = pt.at * m.adv;
      w = pt.n * m.adv;
    }
    // The cell spans the glyphs' advances, centred on their ink: half the
    // letter-spacing out on the left, half in on the right.
    this.trace = { kind: e.kind, x: x - m.sp / 2, w: Math.max(0, w), t0: clock(), dur, seen: false };
    this.bar?.classList.toggle("del", e.kind === "del");
    wake();
  }

  // The browser scrolled. This field's own write passes; a scroll within
  // LIVE of a key or an edit on the focused field is stepped.
  onScroll() {
    const el = this.el, s = el.scrollLeft;
    if (this.wrote !== null && Math.abs(s - this.wrote) < 0.01) return;
    this.wrote = null;
    const prev = this.rest;
    this.rest = s;
    const now = clock();
    const live = now - this.armed < LIVE && document.activeElement === el && !this.comp && !this.turn;
    const dur = stepTime(this.gap);
    // An edit in the middle is left to the browser: stepping the row would
    // move the run right of the caret twice. Only an edit at the end steps.
    const middle = this.edited && el.selectionEnd !== el.value.length;
    if (!live || s === prev || dur <= 0 || middle || !this.m) {
      // A step that held the Backspace's padding is dropped here by a scroll
      // that is not the key's own: the padding goes with it, or the field
      // would stand a little narrower on the right until the next step.
      const held = this.step?.pad;
      this.step = null;
      if (held) this.place(s, 0);
      this.draw();
      return;
    }
    const want = stepFrom(prev, s, this.m.adv);
    let pad = 0;
    el.scrollLeft = want;
    if (want - el.scrollLeft > 0.5) {
      // Shorter text: the old scroll is past the new end. The content box
      // narrows on the right by what is missing for one step, so it holds.
      pad = want - el.scrollLeft;
      el.style.paddingRight = `${(this.m.pr + pad).toFixed(3)}px`;
      el.scrollLeft = want;
    }
    this.wrote = el.scrollLeft;
    this.step = { from: this.wrote, to: s, pad, t0: now, dur };
    this.draw();
    wake();
  }

  place(scroll: number, pad: number) {
    const m = this.m;
    this.el.style.paddingRight = pad > 0 && m ? `${(m.pr + pad).toFixed(3)}px` : "";
    if (pad <= 0) this.tidy();
    this.el.scrollLeft = scroll;
    this.wrote = this.el.scrollLeft;
  }

  // An inline style emptied again leaves no empty style attribute behind:
  // the input at rest is the element it was (found in the build's review).
  tidy() {
    const el = this.el;
    if (el.style.cssText === "" && typeof el.removeAttribute === "function") el.removeAttribute("style");
  }

  // Everything at its end, now: the last state at once.
  settle() {
    if (this.turn) this.endTurn();
    if (this.step) {
      const a = this.step;
      this.step = null;
      this.place(a.to, 0);
    }
    this.trace = null;
    this.draw();
  }

  frame(t: number): boolean {
    let busy = false;
    const a = this.step;
    if (a) {
      const p = a.dur > 0 ? Math.min(1, Math.max(0, (t - a.t0) / a.dur)) : 1;
      if (p >= 1) { this.step = null; this.place(a.to, 0); }
      else {
        const e = enter(p);
        this.place(a.from + (a.to - a.from) * e, a.pad * (1 - e));
        busy = true;
      }
    }
    const T = this.trace;
    if (T && !T.seen && this.m) {
      // A cell wholly outside the view once the row has come to rest (an
      // undo in a full field: the browser does not reveal its caret) is
      // simply not drawn.
      const to = this.step ? this.step.to : this.el.scrollLeft;
      const x = T.x - to;
      if (x + T.w <= 0 || x >= this.m.cw) this.trace = null;
      else T.seen = true;
    }
    if (this.trace && t - this.trace.t0 >= this.trace.dur) this.trace = null;
    if (this.trace) busy = true;
    if (this.turn) busy = this.turnFrame(t) || busy;
    this.draw(t);
    return busy;
  }

  // Draws the layer from the scroll as it stands, the trace's numbers and
  // the caret's place; never from a character.
  draw(t: number = clock()) {
    const m = this.m, el = this.el;
    if (!m || !this.fx) return;
    const sl = el.scrollLeft;
    const ss = el.selectionStart ?? 0, se = el.selectionEnd ?? 0;
    const selected = se > ss;
    const T = this.trace;
    const traced = !!(T && T.seen && !selected);
    let eo = 0;
    if (this.edge && document.activeElement === el && sl > 0) {
      // The caret's x: hidden, its index in code points times the
      // advance (counted, used, dropped); shown, the same is near enough
      // for a fade.
      const cx = codePoints(el.value, ss) * m.adv - sl;
      eo = edgeShare(sl, cx, m.adv, selected);
    }
    this.show(traced || eo > 0);
    if (this.bar) {
      if (traced && T) {
        const k = traceAt(T.kind, (t - T.t0) / T.dur);
        // Below its place: an added cell rises from there, a removed one
        // sinks to there; the travel snapped to whole device pixels.
        const y = (Math.max(1, Math.round(RISE * m.dpr)) / m.dpr) * k.y;
        this.bar.style.width = `${(T.w * k.w).toFixed(3)}px`;
        this.bar.style.transform = `translate(${(m.left + T.x - sl).toFixed(3)}px, ${y.toFixed(3)}px)`;
        this.bar.style.opacity = k.o.toFixed(3);
      } else if (this.bar.style.opacity !== "0") {
        this.bar.style.opacity = "0";
      }
    }
    if (this.edge) {
      const v = eo.toFixed(3);
      if (this.edge.style.opacity !== v) this.edge.style.opacity = v;
    }
  }

  // The app's own write of the value (a refused PIN cleared, a field
  // emptied after a send): Svelte's bind sets it with no input event. The
  // motion follows the value here quietly: what runs ends at once and the
  // field takes the browser's scroll as its rest, but nothing is drawn,
  // since the app's clearing behaves as it always did (the typing motion,
  // ruled 2026-12-11: nothing else moves).
  written(len: number) {
    // An edit of the user's own is under way between its beforeinput and
    // its input: Svelte's bind takes the new value in its own input
    // listener, before this field's, and that is not the app's write.
    if (this.before || this.comp || len === this.len) return;
    this.len = len;
    this.settle();
    this.rest = this.el.scrollLeft;
    this.lastKey = -Infinity;
    this.gap = Infinity;
    this.draw();
  }

  // The eye's turn: the glyphs' ink leaves, the type turns with the caret,
  // the selection and the scroll kept, the new ink arrives (the typing
  // motion, ruled 2026-12-11: FAST in all, half out and half in).
  async turnWith(flip: () => unknown) {
    this.settle();
    const forced = typeof matchMedia === "function" && matchMedia("(forced-colors: active)").matches;
    const [out, inn] = turnTimes(prefersReducedMotion.current, forced);
    const turn: Turn = { flip, out, inn, t0: clock(), phase: "out", scroll: this.el.scrollLeft };
    if (out <= 0) { await this.flip(turn); return; }
    this.turn = turn;
    this.ink(1);
    wake();
  }

  async flip(turn: Turn) {
    const el = this.el;
    await turn.flip();
    // A field destroyed during the turn (its dialog closed) is left alone.
    if (this.gone) return;
    // The scroll is written back, as the browser honours it, unless the
    // shown text is not all of one advance (a glyph the face lacks): there
    // the browser's own reveal stands, so the caret stays in view. Told by
    // the widths alone.
    this.measure();
    if (this.oneAdvance()) {
      el.scrollLeft = turn.scroll;
      // The browser may put a turned field back at its start once more at
      // its next layout (measured under a contrast theme, 2026-12-11): the
      // scroll is asked for again then, unless a key has come since.
      // A field gone since asks for nothing: its timer is cleared in
      // destroy, and a frame that still comes finds it gone.
      const keys = this.lastKey;
      const again = () => {
        if (this.gone || this.lastKey !== keys || document.activeElement !== el || Math.abs(el.scrollLeft - turn.scroll) < 0.5) return;
        el.scrollLeft = turn.scroll;
        this.rest = el.scrollLeft;
        this.wrote = el.scrollLeft;
      };
      requestAnimationFrame(again);
      if (this.later !== null) clearTimeout(this.later);
      this.later = setTimeout(() => { this.later = null; again(); }, WATCH);
    }
    this.rest = el.scrollLeft;
    this.wrote = el.scrollLeft;
    this.draw();
  }

  oneAdvance(): boolean {
    const m = this.m;
    if (!m) return false;
    const w = this.el.value.length * m.adv;
    if (w + 1 <= m.cw) return true;
    return Math.abs(this.el.scrollWidth - (Math.ceil(w) + 1)) <= 1;
  }

  turnFrame(t: number): boolean {
    const T = this.turn;
    if (!T) return false;
    if (T.phase === "out") {
      const p = Math.min(1, (t - T.t0) / T.out);
      this.ink(1 - exit(p));
      if (p < 1) return true;
      T.phase = "in";
      T.t0 = t;
      this.ink(0);
      void this.flip(T);
      return true;
    }
    const p = Math.min(1, (t - T.t0) / T.inn);
    this.ink(enter(p));
    if (p < 1) return true;
    this.endTurn();
    return false;
  }

  // The glyphs' ink at a share of the ink token; the caret keeps its own.
  ink(a: number) {
    const s = this.el.style;
    if (a >= 1) { s.color = ""; s.caretColor = ""; this.tidy(); return; }
    s.color = `color-mix(in srgb, var(--ink) ${(a * 100).toFixed(1)}%, transparent)`;
    s.caretColor = "var(--ink)";
  }

  endTurn() {
    const T = this.turn;
    this.turn = null;
    if (T && T.phase === "out") void this.flip(T);
    this.ink(1);
  }
}

// secretMotion: the Svelte action on a secret field's input. The layer
// it draws is the span right after the input (SecretField: .secret-fx).
export function secretMotion(node: HTMLInputElement) {
  const f = new Field(node);
  return { destroy: () => f.destroy() };
}

// secretWritten: the bound value's length after the app wrote it (the
// field's $effect); a length the field's own input event already saw is
// nothing new.
export function secretWritten(node: HTMLInputElement | undefined, len: number) {
  if (node) byInput.get(node)?.written(len);
}

// secretTurn: the eye's turn around flip, the press's own state change
// with its caret and selection kept; at once where the field has no motion.
export async function secretTurn(node: HTMLInputElement | undefined, flip: () => unknown) {
  const f = node ? byInput.get(node) : undefined;
  if (f) await f.turnWith(flip);
  else await flip();
}
