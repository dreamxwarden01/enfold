// No Chinese, Japanese or Korean text or punctuation in a secret, by any
// road (lib/secretChars; ruled 2026-12-11): the table of what is refused and
// what passes, and the gate's wiring driven by a stand-in input in node (no
// DOM here; the real page is the uimock tour's, tools/uimock/shoot.mjs, in
// headless Edge). Characters are written by their code points.
import { describe, expect, it, vi } from "vitest";
import { REFUSED_BLOCKS, REFUSED_MARKS, refusedChar, refusedEvent, refusedIn, secretGate } from "./secretChars";

const ch = (...cps: number[]) => String.fromCodePoint(...cps);
const hex = (cp: number) => "U+" + cp.toString(16).toUpperCase().padStart(4, "0");

describe("the characters refused, line by line", () => {
  const table: [string, number[]][] = [
    // The five scripts, by the Script property: an astral ideograph and
    // Hangul's compatibility jamo among them.
    ["Han", [0x6c49, 0x5b57, 0x4e00, 0x9fff, 0x3400, 0x20000, 0x2a700, 0xf900]],
    ["Hiragana", [0x3042, 0x3093, 0x1b001]],
    ["Katakana", [0x30a2, 0x30f3, 0x31f0, 0x32d0, 0x1b000]],
    ["Hangul", [0xac00, 0xd7a3, 0x1100, 0x3131, 0xffa0]],
    ["Bopomofo", [0x3105, 0x312f, 0x31a0]],
    // The blocks, whole.
    ["the CJK radicals", [0x2e80, 0x2f00, 0x2fd5, 0x2fdf]],
    ["the ideographic description characters", [0x2ff0, 0x2fff]],
    ["the CJK symbols and punctuation, the ideographic space among them", [0x3000, 0x3001, 0x3002, 0x300a, 0x300c, 0x3010, 0x303f]],
    ["the Hiragana and Katakana blocks, their marks with them", [0x3099, 0x309b, 0x30a0, 0x30fb, 0x30fc]],
    ["the CJK strokes", [0x31c0, 0x31ef]],
    ["the vertical forms", [0xfe10, 0xfe19, 0xfe1f]],
    ["the CJK compatibility forms", [0xfe30, 0xfe4f]],
    ["the small form variants", [0xfe50, 0xfe6f]],
    ["the fullwidth and halfwidth forms: letters, digits, the yen sign", [0xff00, 0xff01, 0xff0c, 0xff10, 0xff19, 0xff21, 0xff41, 0xff5e, 0xff61, 0xff71, 0xffe5, 0xffef]],
    // The ideographs' own blocks, by block whatever the engine's Unicode
    // data: Extension A, the unified ideographs, the compatibility
    // ideographs, and planes 2 and 3 whole, Extension J (Unicode 17, which
    // Node's Unicode 16 does not know) and unassigned code points included.
    ["the ideographs' blocks, newer than the engine included", [0x3400, 0x4dbf, 0x4e00, 0x9fff, 0xf900, 0xfaff, 0x20000, 0x2fa1f, 0x2fffd, 0x30000, 0x323b0, 0x3347f, 0x3fffd, 0x3ffff]],
    // Five blocks more, whole (ruled by the orchestrator under the owner's
    // ruling, 2026-12-12, from the security re-review: what stands in them
    // is such text however it is named).
    ["Kanbun", [0x3190, 0x3192, 0x319f]],
    ["the enclosed CJK letters and months: circled ideographs and Hangul, the squared Reiwa", [0x3200, 0x3220, 0x3260, 0x3280, 0x32ff]],
    ["the CJK compatibility block: squared katakana words and the ideographic units", [0x3300, 0x3357, 0x337b, 0x33ff]],
    ["the enclosed ideographic supplement: squared Han and katakana, some of them emoji", [0x1f200, 0x1f201, 0x1f202, 0x1f210, 0x1f21a, 0x1f22f, 0x1f23b, 0x1f240, 0x1f248, 0x1f250, 0x1f251, 0x1f2ff]],
    ["the counting rod numerals", [0x1d360, 0x1d372, 0x1d376, 0x1d37f]],
    // A lone surrogate half: no encoding holds one (typed halves are paired)
    // (found in the security re-review, 2026-12-12: the high half of an
    // astral ideograph landed alone by script).
    ["a lone surrogate half, high or low", [0xd800, 0xd840, 0xdbff, 0xdc00, 0xdfff]],
    // The marks a Chinese punctuation mode types that live elsewhere.
    ["the curly quotes, the ellipsis, the em dash and the middle dot", [0x2018, 0x2019, 0x201c, 0x201d, 0x2026, 0x2014, 0x00b7]],
  ];
  for (const [name, cps] of table) {
    it(`refuses ${name}`, () => {
      for (const cp of cps) {
        expect(refusedChar(cp), hex(cp)).toBe(true);
        // A surrogate half cannot be written by its code point as a
        // character; it stands as one UTF-16 unit.
        const one = cp >= 0xd800 && cp <= 0xdfff ? String.fromCharCode(cp) : ch(cp);
        expect(refusedIn("ab" + one + "cd"), hex(cp)).toBe(true);
      }
    });
  }

  it("lists its blocks and marks as ruled", () => {
    expect(REFUSED_BLOCKS).toEqual([
      [0x2e80, 0x2fdf], [0x2ff0, 0x2fff], [0x3000, 0x303f], [0x3040, 0x30ff], [0x31c0, 0x31ef],
      [0xfe10, 0xfe1f], [0xfe30, 0xfe4f], [0xfe50, 0xfe6f], [0xff00, 0xffef],
      [0x3400, 0x4dbf], [0x4e00, 0x9fff], [0xf900, 0xfaff], [0x20000, 0x3ffff],
      [0x3190, 0x319f], [0x3200, 0x32ff], [0x3300, 0x33ff], [0x1f200, 0x1f2ff], [0x1d360, 0x1d37f],
    ]);
    expect([...REFUSED_MARKS].sort((a, b) => a - b)).toEqual([0x00b7, 0x2014, 0x2018, 0x2019, 0x201c, 0x201d, 0x2026]);
  });
});

describe("the characters that pass", () => {
  const pass: [string, number[]][] = [
    ["printable ASCII, every one", Array.from({ length: 0x7f - 0x20 }, (_, i) => 0x20 + i)],
    ["accented Latin", [0xe9, 0xf1, 0xfc, 0xc5, 0x0151, 0x1ea1]],
    ["a combining dot below, which Vietnamese types (Script, not its extensions)", [0x0323, 0x0301]],
    ["Cyrillic", [0x0436, 0x044b, 0x0429]],
    ["Greek", [0x03b1, 0x03c9, 0x0394]],
    ["an emoji", [0x1f600, 0x1f468, 0x200d, 0xfe0f]],
    ["the yen sign U+00A5 (its fullwidth form alone is refused)", [0x00a5]],
    ["the other dashes, the straight quotes and the bullet", [0x2013, 0x2010, 0x22, 0x27, 0x201a, 0x2022]],
    ["what stands beside the ideographs' blocks: the Yijing hexagrams, Yi, the Latin ligatures, the last of plane 1, a tag", [0x4dc0, 0x4dff, 0xa000, 0xfb00, 0x1fffd, 0xe0067]],
  ];
  for (const [name, cps] of pass) {
    it(`takes ${name}`, () => {
      for (const cp of cps) expect(refusedChar(cp), hex(cp)).toBe(false);
      expect(refusedIn(ch(...cps))).toBe(false);
    });
  }

  it("refuses a text whole for one character, and takes an empty one", () => {
    expect(refusedIn("correct horse battery staple")).toBe(false);
    expect(refusedIn("correct horse" + ch(0x3000) + "battery")).toBe(true);
    expect(refusedIn("")).toBe(false);
    expect(refusedIn(null)).toBe(false);
    expect(refusedIn(undefined)).toBe(false);
  });

  it("takes an astral character whose halves stand paired, and refuses either half alone", () => {
    const emoji = ch(0x1f600);
    expect(refusedIn("a" + emoji + "b")).toBe(false);
    expect(refusedIn("a" + emoji[0])).toBe(true);
    expect(refusedIn(emoji[1] + "b")).toBe(true);
    // The two halves out of order are two lone halves.
    expect(refusedIn(emoji[1] + emoji[0])).toBe(true);
  });
});

// A stand-in input: its capture listeners, its value and its selection.
class FakeInput {
  value = "";
  selectionStart = 0;
  selectionEnd = 0;
  listeners: { type: string; fn: (e: Event) => void; capture: boolean }[] = [];
  dispatched: string[] = [];
  // The last event fired, to ask the gate whether it put it back.
  last: Event | null = null;
  addEventListener(type: string, fn: (e: Event) => void, o?: { capture?: boolean }) { this.listeners.push({ type, fn, capture: !!o?.capture }); }
  removeEventListener(type: string, fn: (e: Event) => void) { this.listeners = this.listeners.filter((l) => !(l.type === type && l.fn === fn)); }
  setSelectionRange(a: number, z: number) { this.selectionStart = a; this.selectionEnd = z; }
  dispatchEvent(e: Event) { this.dispatched.push(e.type); return true; }
  // An event fired at the input: the gate's listeners, then whoever comes
  // after it (Svelte's binding, the typing motion, the form) unless it
  // was stopped.
  fire(type: string, props: Record<string, unknown> = {}): { prevented: boolean; stopped: boolean; after: boolean } {
    const r = { prevented: false, stopped: false, after: false };
    const e = { type, ...props, preventDefault: () => { r.prevented = true; }, stopImmediatePropagation: () => { r.stopped = true; } } as unknown as Event;
    this.last = e;
    for (const l of this.listeners.filter((x) => x.type === type)) l.fn(e);
    r.after = !r.stopped;
    return r;
  }
}

describe("the gate on a secret field's input", () => {
  const setup = () => {
    const input = new FakeInput();
    const said = { refused: 0, edited: 0 };
    // The bound state: the last accepted value, which the gate never writes.
    let bound = "";
    const a = secretGate(input as unknown as HTMLInputElement, {
      accepted: () => bound,
      refused: () => { said.refused++; },
      edited: () => { said.edited++; },
    });
    // An accepted edit as the browser makes it: the value changes, then
    // input; the binding (after the gate) takes the value when it hears it.
    const edit = (v: string, props: Record<string, unknown> = {}) => {
      input.value = v;
      input.selectionStart = input.selectionEnd = v.length;
      const r = input.fire("input", props);
      if (r.after) bound = input.value;
      return r;
    };
    return { input, said, a, edit, bound: () => bound };
  };
  const paste = (text: string) => ({ clipboardData: { getData: (t: string) => (t === "text/plain" ? text : "") } });
  const drop = (text: string) => ({ dataTransfer: { getData: (t: string) => (t === "text/plain" ? text : "") } });

  it("stands before everything else: every listener a capture listener", () => {
    const { input, a } = setup();
    expect(new Set(input.listeners.map((l) => l.type))).toEqual(new Set(["keydown", "select", "selectionchange", "compositionstart", "blur", "paste", "drop", "beforeinput", "input", "compositionend"]));
    expect(input.listeners.every((l) => l.capture)).toBe(true);
    a.destroy();
    expect(input.listeners).toHaveLength(0);
  });

  it("refuses a paste and a drop whole before they land, and lets a permitted one land as before", () => {
    const { input, said } = setup();
    for (const [what, ev] of [["paste", paste], ["drop", drop]] as const) {
      const r = input.fire(what, ev("pass" + ch(0x5bc6) + "word"));
      expect(r, what).toEqual({ prevented: true, stopped: true, after: false });
      const ok = input.fire(what, ev("password-" + ch(0xe9)));
      expect(ok, what).toEqual({ prevented: false, stopped: false, after: true });
    }
    expect(said.refused).toBe(2);
  });

  it("refuses a cancelable beforeinput that carries a refused character, and leaves one it cannot cancel to the gate at input", () => {
    const { input, said } = setup();
    expect(input.fire("beforeinput", { inputType: "insertText", cancelable: true, data: ch(0x3042) })).toEqual({ prevented: true, stopped: true, after: false });
    expect(input.fire("beforeinput", { inputType: "insertFromPaste", cancelable: true, data: null, dataTransfer: { getData: () => "x" + ch(0xff21) } }).stopped).toBe(true);
    expect(input.fire("beforeinput", { inputType: "insertText", cancelable: true, data: "a" }).after).toBe(true);
    expect(input.fire("beforeinput", { inputType: "insertReplacementText", cancelable: false, data: ch(0x6c49) }).after).toBe(true);
    expect(said.refused).toBe(2);
  });

  it("puts the input back to the last accepted value at input, with its selection, and the bound state never takes the refused one", () => {
    const { input, said, edit, bound } = setup();
    edit("abc");
    expect(bound()).toBe("abc");
    expect(said.edited).toBe(1);
    // The caret between b and c, then an autofill or an uncancelled commit
    // puts a refused character in: nothing of it stays.
    input.setSelectionRange(2, 2);
    input.fire("keydown");
    const r = edit("ab" + ch(0x5b57) + "c");
    expect(r.stopped).toBe(true);
    expect(input.value).toBe("abc");
    expect(bound()).toBe("abc");
    expect([input.selectionStart, input.selectionEnd]).toEqual([2, 2]);
    expect(said.refused).toBe(1);
    // Refused whole, never stripped: an insertion of allowed and refused
    // characters together leaves the field exactly as it was.
    const s = edit("abX" + ch(0x3000) + "Yc");
    expect(s.stopped).toBe(true);
    expect(input.value).toBe("abc");
    expect(bound()).toBe("abc");
    // An undo that brings a refused character back is refused the same way.
    expect(edit("abc" + ch(0xff10), { inputType: "historyUndo" }).stopped).toBe(true);
    expect(input.value).toBe("abc");
    // The next accepted edit says so.
    edit("abcd");
    expect(said.edited).toBe(2);
    expect(bound()).toBe("abcd");
  });

  it("holds every update of a composition from the rest, and decides at its end", () => {
    const { input, said, edit, bound } = setup();
    edit("ab");
    input.fire("compositionstart");
    // The composition's own updates cannot be cancelled: each is held from
    // the binding, a taken one ("ni") as much as a refused one, so the
    // bound state keeps the value from before the composition (found in
    // headless Edge, 2026-12-11: "ni" let through became the value a
    // refused commit was put back to).
    expect(edit("abni", { isComposing: true }).stopped).toBe(true);
    expect(edit("ab" + ch(0x306b), { isComposing: true }).stopped).toBe(true);
    expect(bound()).toBe("ab");
    // Its end, the value refused: put back to the value before it, said,
    // and let through, marked refused: the typing motion ends its
    // composition on it (stopped until the security re-review, 2026-12-12,
    // the motion waited for an end for ever and drew no write of the
    // app's), and traces nothing for it.
    const end = input.fire("compositionend");
    expect(end.stopped).toBe(false);
    expect(end.after).toBe(true);
    expect(refusedEvent(input.last!)).toBe(true);
    expect(input.value).toBe("ab");
    expect([input.selectionStart, input.selectionEnd]).toEqual([2, 2]);
    expect(said.refused).toBe(1);
    // Nothing is dispatched for it: the binding hears no input, so the
    // bound state keeps the value from before the composition.
    expect(input.dispatched).toEqual([]);
    expect(bound()).toBe("ab");
    // A composition ended on a value the gate takes: the rest hear it then,
    // as one input.
    input.fire("compositionstart");
    edit("abn", { isComposing: true });
    expect(input.fire("compositionend").stopped).toBe(false);
    expect(refusedEvent(input.last!)).toBe(false);
    expect(input.dispatched).toEqual(["input"]);
    // An end with no update held dispatches nothing more.
    input.fire("compositionend");
    expect(input.dispatched).toEqual(["input"]);
  });

  // Found in the security re-review, 2026-12-12: an execCommand fires no
  // beforeinput in Chromium, and an autofill's shape no key; the caret went
  // back to where it stood before the last key.
  it("puts the caret back where it stood on a road with no key and no beforeinput: the selection is kept at select and selectionchange", () => {
    const { input, said, edit, bound } = setup();
    input.fire("keydown");
    edit("abcdef");
    // The caret moved by the mouse, which the gate hears as a selectionchange.
    input.setSelectionRange(2, 2);
    input.fire("selectionchange");
    // A refused insertion by a road with no key and no beforeinput.
    input.value = "ab" + ch(0x6c49) + "cdef";
    input.setSelectionRange(3, 3);
    expect(input.fire("input").stopped).toBe(true);
    expect(input.value).toBe("abcdef");
    expect([input.selectionStart, input.selectionEnd]).toEqual([2, 2]);
    // A selection made, heard as select: kept too.
    input.setSelectionRange(1, 4);
    input.fire("select");
    input.value = "a" + ch(0x3002) + "ef";
    input.setSelectionRange(2, 2);
    input.fire("input");
    expect(input.value).toBe("abcdef");
    expect([input.selectionStart, input.selectionEnd]).toEqual([1, 4]);
    expect(said.refused).toBe(2);
    expect(bound()).toBe("abcdef");
  });

  it("keeps no selection from within a composition: a refused one is put back with the selection from before it", () => {
    const { input, edit } = setup();
    edit("abcd");
    input.setSelectionRange(4, 4);
    input.fire("compositionstart");
    // A selectionchange within the composition is not the place to put back to.
    input.value = "abcd" + ch(0x306b);
    input.setSelectionRange(5, 5);
    input.fire("selectionchange");
    input.fire("input", { isComposing: true });
    input.fire("compositionend");
    expect(input.value).toBe("abcd");
    expect([input.selectionStart, input.selectionEnd]).toEqual([4, 4]);
    // After its end the selection is kept again.
    input.setSelectionRange(1, 1);
    input.fire("selectionchange");
    input.value = "a" + ch(0x3000) + "bcd";
    input.setSelectionRange(2, 2);
    input.fire("input");
    expect(input.value).toBe("abcd");
    expect([input.selectionStart, input.selectionEnd]).toEqual([1, 1]);
  });

  it("reads the inserted text only to test it: nothing of it is kept on the gate", () => {
    const hooks = { accepted: vi.fn(() => ""), refused: vi.fn(), edited: vi.fn() };
    const input = new FakeInput();
    const a = secretGate(input as unknown as HTMLInputElement, hooks);
    input.fire("paste", paste("marker-" + ch(0x6c49)));
    expect(JSON.stringify(a)).not.toMatch(/marker/);
    expect(hooks.refused).toHaveBeenCalledTimes(1);
    expect(hooks.refused.mock.calls[0]).toEqual([]);
  });
});

describe("the source keeps its promises", () => {
  const source = (Object.values(import.meta.glob("./secretChars.ts", { query: "?raw", import: "default", eager: true }))[0] as string).replace(/\r\n/g, "\n");
  const code = source.replace(/\/\/.*$/gm, "");
  it("strips nothing and normalises nothing: it refuses or it takes", () => {
    expect(code).not.toMatch(/\.normalize\(|\.replace\(/);
    expect(code).not.toMatch(/console\./);
  });
});
