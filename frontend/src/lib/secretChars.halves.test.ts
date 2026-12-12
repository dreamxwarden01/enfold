// A character outside the BMP typed as its two halves (the confirmation of
// the field that stays a password field, 2026-12-12). On Windows WM_CHAR
// carries one UTF-16 unit, so such a character arrives as two messages and
// the engine makes two insertions of them, each with one half in its data
// (w3c/uievents issue 346: the on-screen keyboard's emoji in Edge). A lone
// half is refused (lib/secretChars refusedChar: the high half of an astral
// ideograph once landed alone and stayed in the bound state), so the gate
// pairs the two: the high half is held from the listeners after the gate
// and the pair is judged when its low half lands. An emoji typed so lands
// as the one character; an astral ideograph leaves nothing; and no value
// the bound state ever takes holds a half.
import { describe, expect, it } from "vitest";
import { refusedIn, secretGate } from "./secretChars";

const EMOJI = String.fromCodePoint(0x1f600);
const HAN = String.fromCodePoint(0x20000);
const lone = (s: string) => /[\ud800-\udbff](?![\udc00-\udfff])|(?<![\ud800-\udbff])[\udc00-\udfff]/.test(s);

// A stand-in input, as lib/secretChars.test.ts has it: its capture
// listeners, its value and its selection; an event the gate dispatches
// itself is heard by the binding too.
class FakeInput {
  value = "";
  selectionStart = 0;
  selectionEnd = 0;
  listeners: { type: string; fn: (e: Event) => void }[] = [];
  heard: (() => void) | null = null;
  addEventListener(type: string, fn: (e: Event) => void) { this.listeners.push({ type, fn }); }
  removeEventListener(type: string, fn: (e: Event) => void) { this.listeners = this.listeners.filter((l) => !(l.type === type && l.fn === fn)); }
  setSelectionRange(a: number, z: number) { this.selectionStart = a; this.selectionEnd = z; }
  dispatchEvent(e: Event) { if (e.type === "input") this.heard?.(); return true; }
  fire(type: string, props: Record<string, unknown> = {}): { prevented: boolean; after: boolean } {
    const r = { prevented: false, after: true };
    const e = { type, ...props, preventDefault: () => { r.prevented = true; }, stopImmediatePropagation: () => { r.after = false; } } as unknown as Event;
    for (const l of this.listeners.filter((x) => x.type === type)) l.fn(e);
    return r;
  }
}

const setup = (start: string) => {
  const input = new FakeInput();
  const said = { refused: 0, edited: 0 };
  // The bound state, and every value it ever took: the gate never writes
  // it; the binding does, when it hears an input the gate let through.
  let bound = start;
  const took: string[] = [];
  const take = () => { bound = input.value; took.push(bound); };
  input.heard = take;
  input.value = start;
  input.selectionStart = input.selectionEnd = start.length;
  const a = secretGate(input as unknown as HTMLInputElement, {
    accepted: () => bound,
    refused: () => { said.refused++; },
    edited: () => { said.edited++; },
  });
  // One insertion at the end, as the browser makes it for a typed
  // character: keydown, a cancelable beforeinput with the text, the value,
  // then input.
  const typed = (text: string) => {
    input.fire("keydown", {});
    if (input.fire("beforeinput", { inputType: "insertText", cancelable: true, data: text }).prevented) return false;
    input.value += text;
    input.selectionStart = input.selectionEnd = input.value.length;
    if (input.fire("input", { inputType: "insertText", data: text }).after) take();
    return true;
  };
  return { input, said, a, typed, bound: () => bound, took };
};

describe("an astral character typed as its two halves (the confirmation, 2026-12-12)", () => {
  it("whole, an emoji lands; a low half that follows nothing is refused alone", () => {
    const whole = setup("ab");
    expect(whole.typed(EMOJI)).toBe(true);
    expect(whole.bound()).toBe("ab" + EMOJI);
    expect(whole.said.refused).toBe(0);
    whole.a.destroy();

    const stray = setup("ab");
    expect(stray.typed(EMOJI[1])).toBe(false);
    expect(stray.input.value).toBe("ab");
    expect(stray.bound()).toBe("ab");
    expect(stray.said.refused).toBe(1);
    stray.a.destroy();
  });

  it("the two halves of an emoji, one insertion each, land as the one character, and the bound state never holds a half", () => {
    const g = setup("ab");
    g.typed(EMOJI[0]);
    // Between the two insertions the bound state holds what it held.
    expect(g.bound()).toBe("ab");
    g.typed(EMOJI[1]);
    expect(g.input.value).toBe("ab" + EMOJI);
    expect(g.bound()).toBe("ab" + EMOJI);
    expect(g.said.refused).toBe(0);
    expect(g.took.some(lone)).toBe(false);
    g.a.destroy();
  });

  // What the second repair closed must stay closed by whatever pairs the
  // halves: no half of a refused character in the bound state, and no half
  // ever sent.
  it("keeps the hole closed: the halves of an astral ideograph leave nothing, and no value the bound state took holds a half", () => {
    const g = setup("ab");
    g.typed(HAN[0]);
    g.typed(HAN[1]);
    expect(g.input.value).toBe("ab");
    expect(g.bound()).toBe("ab");
    expect(g.took.some(lone)).toBe(false);
    expect(g.said.refused).toBeGreaterThan(0);
    // A high half followed by something that is not its low half is put
    // back as well.
    const h = setup("ab");
    h.typed(EMOJI[0]);
    h.typed("c");
    expect(lone(h.bound())).toBe(false);
    expect(h.took.some(lone)).toBe(false);
    expect(refusedIn(h.bound())).toBe(false);
    h.a.destroy();
    g.a.destroy();
  });
});

describe("a held half that nothing completes", () => {
  it("goes at a paste, a drop, a composition and the focus leaving, quietly, and the field is the accepted value", () => {
    for (const ender of ["paste", "drop", "compositionstart", "blur"]) {
      const g = setup("ab");
      g.typed(EMOJI[0]);
      expect(g.input.value).toBe("ab" + EMOJI[0]);
      expect(g.bound()).toBe("ab");
      g.input.fire(ender, {});
      expect(g.input.value, ender).toBe("ab");
      expect(g.bound(), ender).toBe("ab");
      expect(g.said.refused, ender).toBe(0);
      expect(g.took.some(lone), ender).toBe(false);
      g.a.destroy();
    }
  });

  it("a high half that arrives by a paste is refused as any lone half is", () => {
    const g = setup("ab");
    const r = g.input.fire("paste", { clipboardData: { getData: () => EMOJI[0] } });
    expect(r.prevented).toBe(true);
    expect(g.said.refused).toBe(1);
    g.a.destroy();
  });

  it("two high halves in a row leave nothing of either", () => {
    const g = setup("ab");
    g.typed(EMOJI[0]);
    g.typed(EMOJI[0]);
    g.typed("c");
    expect(g.took.some(lone)).toBe(false);
    expect(lone(g.bound())).toBe(false);
    g.a.destroy();
  });
});
