// The characters no secret field takes, and the gate that keeps them out
// (APP.md §6, Forms, *No Chinese, Japanese or Korean in a secret*; ruled
// 2026-12-11). The owner, that day: "A paste may be allowed, but a Chinese,
// Japanese or Korean input method should not be"; then "Do not let Chinese,
// Japanese and Korean text and punctuation be pasted in either, whether the
// eye is on or off"; then "Refuse those curly quotes, the ellipsis and the
// dash too". The engine already turns an input method away in a password
// input, and a secret field stays one (lib/secretMotion); this module shuts
// every other road: a paste, a drop, an inserted text, an autofill, a
// replacement, a commit that could not be cancelled, an undo.
//
// Nothing is normalised and nothing is stripped: one refused character
// refuses the whole insertion, and the field keeps exactly what it held.
// The text about to be inserted is tested at once and kept nowhere: this is
// the one place the page reads inserted text (lib/secretMotion still never
// reads InputEvent.data).

// The scripts refused whole, by the Unicode Script property (not its
// extensions, which reach Latin marks such as U+0323, the dot below that
// Vietnamese types).
const SCRIPTS = /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}\p{Script=Bopomofo}]/u;

// The blocks refused whole, first and last code point: the CJK radicals,
// the ideographic description characters, the CJK symbols and punctuation
// (the ideographic space among them), the Hiragana and Katakana blocks whole
// (their voiced marks, U+30FB and the prolonged sound mark U+30FC belong to
// no script of the five, and a Japanese input method types them), the CJK
// strokes, the vertical forms, the CJK compatibility forms, the small form
// variants, and the halfwidth and fullwidth forms (fullwidth letters,
// digits and the fullwidth yen sign with them). The ideographs' own blocks
// are refused by block too, besides the Han script: CJK Extension A, the
// unified ideographs, the compatibility ideographs, and planes 2 and 3
// whole, which hold nothing but ideographs. The Script property is only as
// new as the engine's Unicode data, so an ideograph of a newer extension
// passed where the engine was older (found in the review, 2026-12-11:
// U+323B0, Extension J of Unicode 17, was refused by Edge 159 and passed in
// Node's Unicode 16); a block no engine version can move. And,
// ruled by the orchestrator under the owner's ruling on 2026-12-12 (found
// in the security re-review: what stands in them is such text however the
// standard names it), five blocks more, whole: Kanbun (the marks that
// annotate classical Chinese), the enclosed CJK letters and months (circled
// ideographs and Hangul, the squared katakana of Reiwa), the CJK
// compatibility block (squared katakana words and the ideographic units),
// the enclosed ideographic supplement (squared Han and katakana, some of
// them emoji) and the counting rod numerals.
export const REFUSED_BLOCKS: readonly (readonly [number, number])[] = [
  [0x2e80, 0x2fdf],
  [0x2ff0, 0x2fff],
  [0x3000, 0x303f],
  [0x3040, 0x30ff],
  [0x31c0, 0x31ef],
  [0xfe10, 0xfe1f],
  [0xfe30, 0xfe4f],
  [0xfe50, 0xfe6f],
  [0xff00, 0xffef],
  [0x3400, 0x4dbf],
  [0x4e00, 0x9fff],
  [0xf900, 0xfaff],
  [0x20000, 0x3ffff],
  [0x3190, 0x319f],
  [0x3200, 0x32ff],
  [0x3300, 0x33ff],
  [0x1f200, 0x1f2ff],
  [0x1d360, 0x1d37f],
];

// The marks a Chinese punctuation mode types that live elsewhere: the
// curly quotes, the ellipsis, the em dash and the middle dot.
export const REFUSED_MARKS: readonly number[] = [0x2018, 0x2019, 0x201c, 0x201d, 0x2026, 0x2014, 0x00b7];

// refusedChar says whether one code point is refused. A lone surrogate
// half is refused too (found in the security re-review, 2026-12-12: the
// high half of an astral ideograph landed alone by script): no encoding
// holds one, and the half of a refused character is no character the field
// could take. A key CAN type one: Windows sends a character outside the
// BMP as two messages, one half each, and the engine makes two insertions
// of them; the gate pairs those (below), so that no value it accepts ever
// holds a half.
export function refusedChar(cp: number): boolean {
  if (cp >= 0xd800 && cp <= 0xdfff) return true;
  if (REFUSED_MARKS.includes(cp)) return true;
  for (const [a, z] of REFUSED_BLOCKS) if (cp >= a && cp <= z) return true;
  return cp >= 0x80 && SCRIPTS.test(String.fromCodePoint(cp));
}

// refusedIn says whether a text holds any refused character. It reads the
// text only to answer, and keeps nothing of it.
export function refusedIn(text: string | null | undefined): boolean {
  if (!text) return false;
  for (const ch of text) if (refusedChar(ch.codePointAt(0) ?? 0)) return true;
  return false;
}

// ---------- the gate, the Svelte action on a secret field's input ----------

// The events the gate put back, so that a listener after it (the typing
// motion) knows an event it hears changed nothing. Weakly held: an event
// is forgotten with itself, and nothing of its text is kept.
const refusedEvents = new WeakSet<Event>();
export function refusedEvent(e: Event): boolean {
  return refusedEvents.has(e);
}

export interface GateHooks {
  // accepted: the last accepted value, which is the component's bound
  // state and nothing else.
  accepted: () => string;
  // refused: an insertion was refused whole; the field says so.
  refused: () => void;
  // edited: an edit was accepted; the field's refusal line goes.
  edited: () => void;
}

// secretGate stands before everything else on the input: its listeners are
// capture listeners, which a browser runs at the target before the plain
// ones, so a refused edit is stopped before Svelte's binding, the typing
// motion and the form hear of it (stopImmediatePropagation): the bound
// state never takes a refused character, and the parent hears nothing.
//
//  · A paste and a drop are looked at before they land and prevented.
//  · beforeinput is refused where it is cancelable (a key, an inserted
//    text, a replacement, an undo or a redo whose text it carries).
//  · At input, the acceptance gate stands for everything else (an autofill,
//    a commit that could not be cancelled, an undo that brings a refused
//    character back): if the value now holds one, the input is put back to
//    the last accepted value, with the selection it had. The selection is
//    kept at every key, beforeinput, select and selectionchange outside a
//    composition, so a road that sends neither a key nor a beforeinput (an
//    execCommand, an autofill's shape) puts the caret back where it stood
//    (found in the security re-review, 2026-12-12: it went back to where it
//    stood before the last key).
//  · A composition is judged at its end: its own updates cannot be
//    cancelled, and the browser sends no input after compositionend, so
//    every composing update is held from the listeners after this one (the
//    bound state keeps the value from before the composition) until the end
//    decides: a refused value is put back, a taken one is heard then, as
//    one input. Found in headless Edge (2026-12-11): an update let through
//    because it held no refused character ("ni") became the accepted value,
//    and a refused commit was put back to it. A refused compositionend is
//    put back but not stopped: the typing motion ends its composition on it
//    (until the security re-review of 2026-12-12 it was stopped, and the
//    motion waited for an end for ever and drew no write of the app's). It
//    is marked refused (refusedEvent), so the motion traces nothing for it.
//  · A character outside the BMP typed as its two halves (the on-screen
//    keyboard's emoji; found in the confirmation, 2026-12-12, where the
//    refusal of a lone half had refused both) is paired: the high half is
//    let in but held from the listeners after this one, as a composing
//    update is, so the bound state keeps what it held; when its low half
//    lands the whole value is judged, and is heard as one input or put
//    back whole. Anything else that comes while a half is held (another
//    key, a paste, a drop, a composition, the focus leaving) puts the field
//    back to the accepted value first.
export function secretGate(node: HTMLInputElement, hooks: GateHooks) {
  let gate = hooks;
  // The selection before the edit under way, put back with the value.
  let sel: [number, number] = [node.selectionStart ?? 0, node.selectionEnd ?? 0];
  let held = false; // a composing value was held from the listeners after this one
  let composing = false; // between compositionstart and compositionend
  let half = false; // a typed high half is in the input and held from the rest
  const high = (u: number) => u >= 0xd800 && u <= 0xdbff;
  const low = (u: number) => u >= 0xdc00 && u <= 0xdfff;
  const oneUnit = (data: string | null | undefined, is: (u: number) => boolean) => !!data && data.length === 1 && is(data.charCodeAt(0));
  // A held half that nothing completed goes: the field is the accepted
  // value again, quietly (nothing was refused; half a character was typed).
  const dropHalf = () => {
    if (!half) return;
    half = false;
    const v = gate.accepted();
    node.value = v;
    const [a, z] = sel;
    if (typeof node.setSelectionRange === "function") node.setSelectionRange(Math.min(a, v.length), Math.min(z, v.length));
  };
  // heldHalf says whether the value's one fault is a high half standing
  // right before the caret with no low half after it: the first of two
  // insertions of one character.
  const heldHalf = () => {
    const v = node.value;
    const i = (node.selectionStart ?? v.length) - 1;
    if (i < 0 || !high(v.charCodeAt(i))) return false;
    if (i + 1 < v.length && low(v.charCodeAt(i + 1))) return false;
    return !refusedIn(v.slice(0, i) + v.slice(i + 1));
  };
  const off: (() => void)[] = [];
  const on = (type: string, fn: (e: Event) => void) => {
    node.addEventListener(type, fn, { capture: true });
    off.push(() => node.removeEventListener(type, fn, { capture: true }));
  };
  const keep = () => { if (!composing) sel = [node.selectionStart ?? 0, node.selectionEnd ?? 0]; };
  const stop = (e: Event) => {
    e.preventDefault();
    e.stopImmediatePropagation();
    gate.refused();
  };
  const putBack = (e: Event, stopIt: boolean) => {
    const v = gate.accepted();
    node.value = v;
    const [a, z] = sel;
    if (typeof node.setSelectionRange === "function") node.setSelectionRange(Math.min(a, v.length), Math.min(z, v.length));
    refusedEvents.add(e);
    if (stopIt) e.stopImmediatePropagation();
    gate.refused();
  };
  on("keydown", keep);
  on("select", keep);
  on("selectionchange", keep);
  on("compositionstart", () => { dropHalf(); keep(); composing = true; });
  on("blur", dropHalf);
  on("paste", (e) => {
    dropHalf();
    keep();
    if (refusedIn((e as ClipboardEvent).clipboardData?.getData("text/plain"))) stop(e);
  });
  on("drop", (e) => {
    dropHalf();
    keep();
    if (refusedIn((e as DragEvent).dataTransfer?.getData("text/plain"))) stop(e);
  });
  on("beforeinput", (e) => {
    const ev = e as InputEvent;
    const typed = ev.inputType === "insertText" && !ev.isComposing;
    // The low half of the character whose high half is held: let in, and
    // judged with it at input.
    if (half && typed && oneUnit(ev.data, low)) return;
    // Anything else ends a held half first.
    dropHalf();
    if (!ev.isComposing) keep();
    if (!ev.cancelable) return;
    // The high half of a character typed in two insertions: let in, and
    // held at input until its low half lands.
    if (typed && oneUnit(ev.data, high)) return;
    if (refusedIn(ev.data) || refusedIn(ev.dataTransfer?.getData("text/plain"))) stop(e);
  });
  on("input", (e) => {
    if ((e as InputEvent).isComposing) {
      // A composition's update: held from the rest, decided at its end.
      held = true;
      e.stopImmediatePropagation();
      return;
    }
    if (half) {
      // The insertion after a held half: the pair is whole now or it is
      // not, and the whole value is judged either way.
      half = false;
      if (refusedIn(node.value)) putBack(e, true);
      else gate.edited();
      return;
    }
    if (heldHalf()) {
      // Half a character: in the input, and nowhere else until it is whole.
      half = true;
      e.stopImmediatePropagation();
      return;
    }
    if (refusedIn(node.value)) putBack(e, true);
    else gate.edited();
  });
  on("compositionend", (e) => {
    const was = held;
    held = false;
    composing = false;
    if (refusedIn(node.value)) { putBack(e, false); return; }
    // The composition ended on a value the gate takes: the listeners after
    // this one hear it now, as an input.
    if (was) node.dispatchEvent(new Event("input", { bubbles: true }));
  });
  return {
    update(h: GateHooks) { gate = h; },
    destroy() { for (const f of off) f(); },
  };
}
