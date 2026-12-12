// The typing motion of a secret's field (APP.md §6, Motion, *Typing a
// secret*; the typing motion, ruled 2026-12-11: design C of the study,
// "step and trace", at its plain strength), and the shown state the field
// draws itself (APP.md §6, *A secret field stays a password field*; ruled
// 2026-12-11). The owner asked that typing a password be felt, most of all
// once the field is full and the text stands against its right edge, in
// the hidden state and the shown one alike.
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
// A secret field stays a password field (ruled 2026-12-11, the owner: "Fine,
// go in that direction"): the input is type=password in every state, so the
// engine's own rule keeps an input method away from it, shown or not. Shown
// means that the browser's bullets lose their ink (app.css, data-shown) and
// this module draws the characters in one aria-hidden layer over the input,
// each in the cell of its own bullet: Chromium draws one bullet per
// grapheme cluster, each one advance wide, and its caret and selection stand
// on those cells (measured in headless Edge at 1, 1.25 and 1.5, 2026-12-11),
// so they stand right on the characters drawn here. A character the face
// lacks (an emoji, Arabic, Devanagari) is centred in its cell and scaled
// down to fit it, never left to push the rest off the caret. Whenever the
// layer cannot be drawn exactly, the field shows its bullets.
//
// What it reads, and why that is safe. Nothing but the value's length, the
// selection, the scroll and the cell counts of a prefix (below, used at once
// and dropped) leaves the input for the motion; event.data, which carries the
// typed characters even in a password field, is never read. THE ONE
// EXCEPTION to the secrets rule (APP.md §6; ruled 2026-12-11): while a row
// is shown, its characters stand in that one layer besides the input's
// value. They are on the screen there by the owner's own act: nowhere else
// (no attribute, no dataset, no style, no log, no canvas), and not a turn
// longer: the layer is emptied in the same turn its row is hidden, by the
// eye or by any reset, and as the field is destroyed. A field with no eye
// and no text prop never has any. A layer with text holds exactly its
// input's value: it is drawn again at every write of the value, the app's
// own included, whatever the motion was waiting for (found in the security
// re-review, 2026-12-12: the management key, sent by Enter, stayed drawn over
// its emptied field).
import { prefersReducedMotion } from "svelte/motion";
import { FAST, MOVE, RHYTHM, TURN_OUT, enter, exit } from "./motion";
import { refusedEvent } from "./secretChars";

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
// the motion is moved on by a timer, so that its end state (the eye's ink
// back, the row at the browser's scroll, the padding let go) is never late
// for want of frames. Headless Edge was measured giving no frame for 300 ms
// and more after the eye's press (2026-12-11); the motion is timed by the
// clock, so a late frame only skips its middle.
export const WATCH = 50;
// A gap between keys longer than this starts a new rhythm: the first key
// after a pause steps over the whole of FAST.
export const PAUSE = 400;
// How far a drawn character's cell may stand from the advance the field
// measured before the layer gives up and shows the bullets (CSS px): the
// layout's own rounding is a thousandth of that.
export const SLACK = 0.05;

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

// The cells: Chromium draws one bullet per extended grapheme cluster, each
// one advance wide, and stands its caret only between them (measured in
// headless Edge, 2026-12-11: a combining mark, a ZWJ sequence, a flag and a
// variation selector each join the cluster before them; until then the
// trace counted code points, one bullet each, and stood a cell off after
// any of them). The segmenter is the engine's own ICU; where a runtime has
// none, code points stand in.
const SEG = typeof Intl !== "undefined" && typeof Intl.Segmenter === "function" ? new Intl.Segmenter(undefined, { granularity: "grapheme" }) : null;

// cellStarts: where each cell of s starts, in UTF-16 units. It reads the
// value only to count; the segmenter's own objects are dropped at once and
// only the numbers are kept.
export function cellStarts(s: string): number[] {
  const out: number[] = [];
  if (SEG) {
    for (const g of SEG.segment(s)) out.push(g.index);
    return out;
  }
  for (let i = 0; i < s.length; i++) {
    if (i > 0 && (s.charCodeAt(i) & 0xfc00) === 0xdc00 && (s.charCodeAt(i - 1) & 0xfc00) === 0xd800) continue;
    out.push(i);
  }
  return out;
}

// cellsTo: how many cells of s end at or before index i (UTF-16): the cell
// a caret at i stands after. An index inside a cluster counts the clusters
// wholly before it.
export function cellsTo(s: string, i: number, starts: number[] = cellStarts(s)): number {
  let n = 0;
  for (let k = 0; k < starts.length; k++) {
    const end = k + 1 < starts.length ? starts[k + 1] : s.length;
    if (end <= i) n++;
    else break;
  }
  return n;
}

// cellsOf turns an edit's UTF-16 place and count into cells, from the
// value after it and the count of cells before it (a removed run is gone
// from the value). An edit that changed a cluster without adding or taking
// a cell (a combining mark typed or removed) traces that one cell.
export function cellsOf(value: string, e: Edit, before: number): { at: number; n: number } {
  const starts = cellStarts(value);
  const at = cellsTo(value, e.at, starts);
  if (e.kind === "ins") return { at, n: Math.max(1, cellsTo(value, Math.min(value.length, e.at + e.n), starts) - at) };
  return { at, n: Math.max(1, before - starts.length) };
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

// fitCell: how a drawn character whose glyph is not one advance wide (the
// face lacks it, and a fallback face draws it) is put in its cell, so that
// nothing is ever misplaced against the caret: centred on the bullet's own
// box (the advance less the letter-spacing that trails it) and scaled down
// to fit it less INSET on each side, since a fallback glyph's ink may stand
// a little outside its advance (measured in headless Edge, 2026-12-11: a
// mathematical bold A by 0.9 px); one that is narrower is centred and kept
// at its size.
export const INSET = 0.5;
export function fitCell(glyph: number, adv: number, spacing: number): { dx: number; scale: number } {
  const box = Math.max(0, adv - spacing);
  const room = box - 2 * INSET;
  if (!(glyph > 0) || !(room > 0)) return { dx: 0, scale: 1 };
  const scale = Math.min(1, room / glyph);
  return { dx: (box - glyph * scale) / 2, scale };
}

// ---------- the field ----------

interface Metrics { adv: number; sp: number; left: number; cw: number; pr: number; bw: number; br: number; top: number; bottom: number; h: number; dpr: number }
interface Step { from: number; to: number; pad: number; t0: number; dur: number }
interface Trace { kind: "ins" | "del"; x: number; w: number; t0: number; dur: number; seen: boolean }
// A turn of the eye: to shown, the bullets' ink leaves and the drawn
// characters' arrives; to hidden, the characters went at the press (a
// hidden row holds none a turn longer) and the bullets' ink arrives.
interface Turn { to: boolean; out: number; inn: number; t0: number; phase: "out" | "in" }
// What SecretField tells the field: whether its row is shown, and how
// many times its eye has been pressed, so that a change of shown that a
// press brought turns with the eye's motion and any other (a reset) is at
// once.
export interface Shown { shown: boolean; presses: number }

// A detached canvas for the advance of the constant "0": never in the
// document and never drawn on, and given no character of the value. Made
// on first use.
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

// The layer's next siblings after the input, by class.
function sibling(el: Element, cls: string): HTMLElement | null {
  for (let n = el.nextElementSibling, i = 0; n && i < 3; n = n.nextElementSibling, i++) {
    if (n instanceof HTMLElement && n.classList.contains(cls)) return n;
  }
  return null;
}

class Field {
  el: HTMLInputElement;
  fx: HTMLElement | null;
  edge: HTMLElement | null;
  bar: HTMLElement | null;
  // The shown text's layer (SecretField: .secret-text) and its row.
  txt: HTMLElement | null;
  row: HTMLElement | null = null;
  m: Metrics | null = null;
  rest = 0; // the scroll the browser last asked for
  wrote: number | null = null; // this field's own last scroll write, so its echo passes
  step: Step | null = null;
  trace: Trace | null = null;
  turn: Turn | null = null;
  before: (Sel & { type: string; cells: number }) | null = null;
  comp: { len: number; sel: number } | null = null;
  lastKey = -Infinity;
  gap = Infinity;
  armed = -Infinity;
  edited = false;
  len = 0; // the length after the last edit this field saw
  ax = 0; // the motion's layer's left and top, as last placed
  ay = 0;
  tx = 0; // the shown text's layer's left and top, as last placed
  ty = 0;
  gone = false; // destroyed: nothing of this field runs again
  shown = false; // the row is shown: the layer draws its characters
  drawn = false; // the layer holds the characters now (shown, and drawn exactly)
  presses = 0;
  picked: [number, number] = [-1, -1]; // the cells of the selection, as last marked
  lineH = 0; // the drawn row's line, the face's normal line, as last measured
  off: (() => void)[] = [];

  constructor(el: HTMLInputElement, s: Shown) {
    this.el = el;
    this.txt = sibling(el, "secret-text");
    this.fx = sibling(el, "secret-fx");
    this.edge = this.fx?.querySelector<HTMLElement>(".edge") ?? null;
    this.bar = this.fx?.querySelector<HTMLElement>(".trace") ?? null;
    this.len = el.value.length;
    this.presses = s.presses;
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
      this.before = { ss: el.selectionStart ?? 0, se: el.selectionEnd ?? 0, len: v.length, type: e.inputType, cells: cellStarts(v).length };
    });
    on("input", (e) => this.onInput(e as InputEvent));
    // A composition's updates are held from this field by the gate until
    // its end (lib/secretChars), so a shown row could not follow them: it
    // shows its bullets while one runs, and is drawn again at its end, a
    // refused one included (the gate puts it back and lets its end through;
    // found in the security re-review, 2026-12-12). A refused end traces
    // nothing: it changed nothing.
    on("compositionstart", () => {
      this.settle();
      this.comp = { len: el.value.length, sel: (el.selectionEnd ?? 0) - (el.selectionStart ?? 0) };
      if (this.drawn) this.fail();
    });
    on("compositionend", (e) => {
      const c = this.comp;
      this.comp = null;
      this.len = el.value.length;
      this.paint();
      if (!c || refusedEvent(e)) return;
      const n = el.value.length - c.len + c.sel;
      if (n > 0) this.startTrace({ kind: "ins", at: Math.max(0, (el.selectionEnd ?? 0) - n), n }, cellStarts(el.value).length);
    });
    on("scroll", () => this.onScroll());
    on("mousedown", () => this.settle());
    on("keyup", () => this.draw());
    on("select", () => this.draw());
    on("selectionchange" as keyof HTMLElementEventMap, () => this.draw());
    on("focus", () => { this.measure(); this.resize(true); this.rest = el.scrollLeft; this.paint(); this.draw(); });
    on("blur", () => { this.settle(); this.resize(false); this.rest = el.scrollLeft; this.draw(); });
    fields.add(this);
    byInput.set(el, this);
    if (s.shown) this.reveal(true, false);
  }

  // The field destroyed: the layer is emptied with it, whatever its row,
  // first, so that nothing the motion's own settling throws can leave it
  // filled (found in the security re-review, 2026-12-12: settled first, a
  // throw in the layer's own measure kept the characters drawn).
  destroy() {
    this.shown = false;
    this.watchInert(false);
    this.empty();
    try { this.settle(); } catch { /* the layer is already empty */ }
    this.gone = true;
    this.resize(false);
    for (const f of this.off) f();
    fields.delete(this);
    byInput.delete(this.el);
  }

  // While the field has the focus, a change of the window's size or scale
  // measures it again, so that the advance, the content box and the bar's
  // snap to device pixels follow it (the study's prototype listened for the
  // same; found in the build's review, 2026-12-11).
  sized = () => { if (!this.gone) { this.measure(); this.paint(); this.draw(); } };
  sizing = false;
  resize(on: boolean) {
    if (on === this.sizing || typeof window === "undefined" || typeof window.addEventListener !== "function") return;
    this.sizing = on;
    if (on) window.addEventListener("resize", this.sized);
    else window.removeEventListener("resize", this.sized);
  }

  // The advance from a constant sample character, the content box from the
  // computed style. The one text measurement this module makes is the
  // constant "0", which holds no character of the value (the bullet and
  // "0" measured the same advance in this face, 2026-12-11).
  measure() {
    const el = this.el, s = getComputedStyle(el), c = ctx();
    if (!c) return;
    // The face from its longhands: under a contrast theme the computed
    // shorthand came back as nothing the canvas takes, which left it on its
    // default face and the advance a fifth short (measured 2026-12-11).
    c.font = `${s.fontStyle} ${s.fontWeight} ${s.fontSize} ${s.fontFamily}`;
    c.letterSpacing = s.letterSpacing;
    const adv = c.measureText("0").width;
    const sp = parseFloat(s.letterSpacing) || 0;
    const left = (parseFloat(s.borderLeftWidth) || 0) + (parseFloat(s.paddingLeft) || 0);
    const held = el.style.paddingRight !== "";
    const pr = held && this.m ? this.m.pr : parseFloat(s.paddingRight) || 0;
    const r = el.getBoundingClientRect();
    const bw = r.width;
    const br = parseFloat(s.borderRightWidth) || 0;
    const right = br + pr;
    const top = parseFloat(s.borderTopWidth) || 0;
    // The bottom keeps the border and the focus underline's second pixel
    // clear: the trace's bar never paints over them.
    const bottom = 2 * (parseFloat(s.borderBottomWidth) || 0);
    this.m = { adv, sp, left, cw: bw - left - right, pr, bw, br, top, bottom: parseFloat(s.borderBottomWidth) || 0, h: r.height, dpr: window.devicePixelRatio || 1 };
    if (this.fx) this.fx.style.clipPath = `inset(${top}px ${right.toFixed(3)}px ${bottom}px ${left.toFixed(3)}px)`;
    if (this.edge) this.edge.style.left = `${left.toFixed(3)}px`;
    // The bar on whole device pixels, so it is as firm at 1.25 as at 1.
    const dpr = this.m.dpr;
    if (this.bar) this.bar.style.setProperty("--bar", `${Math.max(1, Math.round(BAR * dpr)) / dpr}px`);
    // The shown text's layer takes the input's face, so that a character
    // the face has is drawn as the input itself would draw it.
    const t = this.txt;
    if (t) {
      t.style.fontFamily = s.fontFamily;
      t.style.fontSize = s.fontSize;
      t.style.fontWeight = s.fontWeight;
      t.style.fontStyle = s.fontStyle;
      t.style.letterSpacing = s.letterSpacing;
      t.style.lineHeight = "normal";
    }
  }

  // The motion's layer is shown only while it draws something, and placed
  // on the input's border box from the two boxes as they stand each time it
  // is shown, so a layout that moved since is followed. At rest it is not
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

  // ---------- the shown text ----------

  // reveal: the row's state, as the form holds it. Shown, the layer draws
  // the characters; hidden, it is emptied now, in this turn, whatever a
  // fade was doing, and first: what runs is settled after it, so that
  // nothing the settling throws can stop the hide (found in the security
  // re-review, 2026-12-12: settled first, a throw in the layer's own
  // measure left the row drawn and the eye pressed). turn says the change
  // is the eye's own press, which turns with the eye's motion; any other
  // change (a reset) is at once.
  reveal(on: boolean, turn: boolean) {
    if (this.gone || on === this.shown) return;
    if (!on) {
      this.shown = false;
      this.watchInert(false);
      this.empty();
      try { this.settle(); } catch { /* the layer is already empty */ }
      if (turn) this.startTurn(false);
      return;
    }
    // Guarded as the hide's is (the confirmation, 2026-12-12): a throw in
    // settling what ran must not stop the press, which would leave the eye
    // unpressed over a row the form holds shown; the row is painted below,
    // or falls back to its bullets.
    try { this.settle(); } catch { /* nothing was drawn */ }
    this.shown = true;
    this.watchInert(true);
    this.paint();
    if (turn && this.drawn) this.startTurn(true);
  }

  // A shown field that turns inert holds nothing: a dialog fading out (the
  // framework makes what leaves inert at once), a card closing over it, a
  // dialog standing over its own. The row keeps its state; the layer is
  // emptied the turn the field turns inert and drawn again if it comes back,
  // so the characters never fade out with a closing dialog.
  inertWatch: MutationObserver | null = null;
  watchInert(on: boolean) {
    if (!on) {
      this.inertWatch?.disconnect();
      this.inertWatch = null;
      return;
    }
    if (this.inertWatch || typeof MutationObserver !== "function" || typeof document === "undefined" || !document.documentElement) return;
    this.inertWatch = new MutationObserver(() => {
      if (this.gone || !this.shown) return;
      if (this.inert()) { if (this.drawn) this.fail(); }
      else if (!this.drawn) this.paint();
    });
    this.inertWatch.observe(document.documentElement, { attributes: true, attributeFilter: ["inert"], subtree: true });
  }

  inert(): boolean {
    return typeof this.el.closest === "function" && !!this.el.closest("[inert]");
  }

  // empty: the layer holds nothing, not displayed, the bullets' ink back.
  empty() {
    const t = this.txt;
    if (t) {
      t.replaceChildren();
      t.style.display = "";
      t.style.opacity = "";
    }
    this.row = null;
    this.drawn = false;
    this.picked = [-1, -1];
    this.el.removeAttribute("data-shown");
    this.ink(1);
  }

  // fail: the layer could not be drawn exactly. The field shows its
  // bullets, never a text that stands somewhere the caret is not; the next
  // edit, focus or measure tries again.
  fail() {
    const shown = this.shown;
    this.empty();
    this.shown = shown;
  }

  // paint: the shown row's characters, one cell each, from the value as it
  // stands; nothing while the row is hidden. Bullets while a composition
  // runs (above), and wherever the field is not left to right: the row is
  // laid from the content box's left, as a left-to-right field stands its
  // bullets, and a secret field is held left to right by the stylesheet
  // (app.css .input.secret), which this backs (found in the security
  // re-review, 2026-12-12: given dir=rtl, the field stood its caret and
  // selection at the right while the row was drawn at the left).
  paint() {
    if (this.gone || !this.shown) return;
    const t = this.txt;
    if (!t || this.inert() || this.comp) { this.fail(); return; }
    try {
      if (getComputedStyle(this.el).direction !== "ltr") throw new Error("not left to right");
      if (!this.m || !(this.m.adv > 0)) this.measure();
      const m = this.m;
      if (!m || !(m.adv > 0) || !Number.isFinite(m.adv)) throw new Error("no advance");
      const v = this.el.value;
      const starts = cellStarts(v);
      const row = document.createElement("span");
      row.className = "row";
      for (let k = 0; k < starts.length; k++) {
        const c = document.createElement("span");
        c.textContent = v.slice(starts[k], k + 1 < starts.length ? starts[k + 1] : v.length);
        c.style.left = `${(k * m.adv).toFixed(3)}px`;
        row.append(c);
      }
      t.replaceChildren(row);
      this.row = row;
      this.picked = [-1, -1];
      t.style.display = "block";
      // The face's normal line, measured once the layer is displayed.
      this.lineH = row.firstElementChild ? row.firstElementChild.getBoundingClientRect().height : 0;
      this.anchorText();
      // A character the face lacks is not one advance wide: it is centred
      // in its cell and scaled to fit it (fitCell). Told by the widths
      // alone.
      for (const c of row.children) {
        const w = c.getBoundingClientRect().width;
        if (!Number.isFinite(w)) throw new Error("no width");
        if (Math.abs(w - m.adv) <= SLACK) continue;
        (c as HTMLElement).classList.add("fit");
        const g = c.getBoundingClientRect().width;
        const f = fitCell(g, m.adv, m.sp);
        (c as HTMLElement).style.transform = `translateX(${f.dx.toFixed(3)}px) scale(${f.scale.toFixed(4)})`;
      }
      // The bullets the browser draws: one per cell. Where the row runs
      // past the field, its scroll width says how many it drew; a count
      // that does not agree is a cell this layer cannot find.
      const span = starts.length * m.adv;
      if (span > m.cw + 1 && Math.abs(this.el.scrollWidth - Math.round(span)) > 2) throw new Error("the bullets are not the cells");
      this.el.setAttribute("data-shown", "");
      this.drawn = true;
      this.placeText();
    } catch {
      this.fail();
    }
  }

  anchorText() {
    const t = this.txt;
    if (!t) return;
    const a = this.el.getBoundingClientRect(), b = t.getBoundingClientRect();
    // Nothing is written when the layer already stands on the input's box,
    // which is every frame but the one after a layout moved the field.
    if (Math.abs(a.left - b.left) < 0.001 && Math.abs(a.top - b.top) < 0.001 && Math.abs(a.width - b.width) < 0.001 && Math.abs(a.height - b.height) < 0.001) return;
    this.tx += a.left - b.left;
    this.ty += a.top - b.top;
    t.style.left = `${this.tx.toFixed(3)}px`;
    t.style.top = `${this.ty.toFixed(3)}px`;
    t.style.width = `${a.width.toFixed(3)}px`;
    t.style.height = `${a.height.toFixed(3)}px`;
  }

  // placeText: the row where the input's own text stands now: its content
  // box's left less the scroll, its line centred as the input centres its
  // own; clipped as the input's content is, the padding a step holds
  // included. The cells of a selection are marked for a contrast theme,
  // whose selected text is HighlightText.
  placeText() {
    const t = this.txt, row = this.row, m = this.m;
    if (!t || !row || !m || !this.drawn) return;
    // The layer is put on the input's box again first: a layout that moved
    // the field since the last paint (a line inserted above it) must not
    // leave the row where the field was (found in the review, 2026-12-11).
    this.anchorText();
    const el = this.el;
    const pr =el.style.paddingRight !== "" ? parseFloat(el.style.paddingRight) || m.pr : m.pr;
    t.style.clipPath = `inset(${m.top}px ${(m.br + pr).toFixed(3)}px ${m.bottom}px ${m.left.toFixed(3)}px)`;
    row.style.left = `${(m.left - el.scrollLeft).toFixed(3)}px`;
    // The line centred in the content box as the input centres its own
    // text: on the face's normal line, not the field's 20 px line height,
    // which stood the row a device pixel above the input's own text at 100
    // and 150 %, and up to the next layout unit (a 64th of a pixel), as the
    // layout takes it (measured in headless Edge against a type=text input
    // of the field's style at twelve fractional places and three scales,
    // 2026-12-11: the same row at all 36; the fraction itself missed one).
    row.style.top = `${(Math.ceil((m.top + (m.h - m.top - m.bottom - this.lineH) / 2) * 64) / 64).toFixed(6)}px`;
    const v = el.value, ss = el.selectionStart ?? 0, se = el.selectionEnd ?? 0;
    const pick: [number, number] = se > ss ? [cellsTo(v, ss), cellsTo(v, se)] : [0, 0];
    if (pick[0] !== this.picked[0] || pick[1] !== this.picked[1]) {
      this.picked = pick;
      let k = 0;
      for (const c of row.children) { c.classList.toggle("sel", k >= pick[0] && k < pick[1]); k++; }
    }
  }

  onInput(e: InputEvent) {
    const el = this.el, b = this.before;
    this.before = null;
    this.len = el.value.length;
    this.paint();
    if (e.inputType === "insertCompositionText" || this.comp || !b) { this.draw(); return; }
    const a = { ss: el.selectionStart ?? 0, se: el.selectionEnd ?? 0, len: el.value.length };
    const edit = editOf(e.inputType, b, a);
    if (edit) this.startTrace(edit, b.cells);
    this.draw();
  }

  // The trace: a cell under what an edit changed, placed from the edit's
  // place and count alone, cell by cell, in both states.
  startTrace(e: Edit, cellsBefore: number) {
    const dur = traceTime();
    if (!this.m) this.measure();
    const m = this.m;
    if (dur <= 0 || !m || e.n <= 0) { this.trace = null; this.draw(); return; }
    const pt = cellsOf(this.el.value, e, cellsBefore);
    const x = pt.at * m.adv;
    const w = pt.n * m.adv;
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

  // Draws the layers from the scroll as it stands, the trace's numbers and
  // the caret's place; the shown row moves with the scroll in the same
  // frame, so it is never a frame behind the bullets.
  draw(t: number = clock()) {
    const m = this.m, el = this.el;
    // A throw in the row's own placing shows the bullets, as paint's does
    // (found in the security re-review, 2026-12-12: unguarded, it escaped
    // into the frame and the settling that a hide ran).
    if (this.drawn) {
      try { this.placeText(); } catch { this.fail(); }
    }
    if (!m || !this.fx) return;
    const sl = el.scrollLeft;
    const ss = el.selectionStart ?? 0, se = el.selectionEnd ?? 0;
    const selected = se > ss;
    const T = this.trace;
    const traced = !!(T && T.seen && !selected);
    let eo = 0;
    if (this.edge && document.activeElement === el && sl > 0) {
      // The caret's x: its cell times the advance (counted, used, dropped).
      const cx = cellsTo(el.value, ss) * m.adv - sl;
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
  // ruled 2026-12-11: nothing else moves). A shown row is drawn again from
  // the value as it now stands, at every write, whatever the motion was
  // waiting for.
  written(len: number) {
    // An edit of the user's own may be under way between its beforeinput
    // and its input: Svelte's bind takes the new value in its own input
    // listener, before this field's, and that is not the app's write, so
    // the motion leaves it to that input. But a beforeinput that no input
    // follows (Enter in a single-line field, a Delete at the end) leaves
    // the same state, and a composition may be under way: the shown row is
    // drawn from the value now in every case (found in the security
    // re-review, 2026-12-12: returning here, a management key sent by
    // Enter stayed drawn over its emptied field until the next key).
    if (this.before || this.comp) { this.paint(); return; }
    if (len === this.len) { this.paint(); return; }
    this.len = len;
    this.settle();
    this.rest = this.el.scrollLeft;
    this.lastKey = -Infinity;
    this.gap = Infinity;
    this.paint();
    this.draw();
  }

  // The eye's turn (the typing motion, ruled 2026-12-11: FAST in all, half
  // out and half in). The input never changes: its caret, its selection and
  // its scroll are untouched by construction. To shown, the bullets' ink
  // leaves, then the drawn characters' ink arrives; to hidden, the
  // characters went at the press, and the bullets' ink arrives over the in
  // share. At once under reduced motion and a contrast theme.
  startTurn(to: boolean) {
    const forced = typeof matchMedia === "function" && matchMedia("(forced-colors: active)").matches;
    const [out, inn] = turnTimes(prefersReducedMotion.current, forced);
    if (out <= 0 && inn <= 0) return;
    this.turn = { to, out, inn, t0: clock(), phase: to ? "out" : "in" };
    if (to) { this.ink(1); this.textInk(0); }
    else this.ink(0);
    wake();
  }

  turnFrame(t: number): boolean {
    const T = this.turn;
    if (!T) return false;
    if (T.phase === "out") {
      const p = T.out > 0 ? Math.min(1, (t - T.t0) / T.out) : 1;
      this.ink(1 - exit(p));
      if (p < 1) return true;
      T.phase = "in";
      T.t0 = t;
      this.ink(0);
      return true;
    }
    const p = T.inn > 0 ? Math.min(1, (t - T.t0) / T.inn) : 1;
    if (T.to) this.textInk(enter(p));
    else this.ink(enter(p));
    if (p < 1) return true;
    this.endTurn();
    return false;
  }

  endTurn() {
    this.turn = null;
    this.textInk(1);
    this.ink(1);
  }

  // The bullets' ink at a share of the ink token; the caret keeps its own.
  // At 1 the inline style goes, and the stylesheet's state stands: the ink
  // hidden, the row shown (app.css, data-shown), or the field's own ink.
  ink(a: number) {
    const s = this.el.style;
    if (a >= 1) { s.color = ""; s.caretColor = ""; this.tidy(); return; }
    s.color = `color-mix(in srgb, var(--ink) ${(a * 100).toFixed(1)}%, transparent)`;
    s.caretColor = "var(--ink)";
  }

  // The drawn characters' ink, as the layer's opacity.
  textInk(a: number) {
    const t = this.txt;
    if (t) t.style.opacity = a >= 1 ? "" : a.toFixed(3);
  }
}

// secretMotion: the Svelte action on a secret field's input, with the
// row's state (Shown). The layers it draws are the spans right after the
// input (SecretField: .secret-text, then .secret-fx).
export function secretMotion(node: HTMLInputElement, s: Shown = { shown: false, presses: 0 }) {
  const f = new Field(node, s);
  return {
    update(n: Shown) {
      const turn = n.presses !== f.presses;
      f.presses = n.presses;
      f.reveal(n.shown, turn);
    },
    destroy: () => f.destroy(),
  };
}

// secretWritten: the bound value's length after the app wrote it (the
// field's $effect); a length the field's own input event already saw is
// nothing new to the motion, and a shown row is drawn from the value again.
export function secretWritten(node: HTMLInputElement | undefined, len: number) {
  if (node) byInput.get(node)?.written(len);
}
