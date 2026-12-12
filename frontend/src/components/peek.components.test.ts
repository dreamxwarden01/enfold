// The eyes of a new password's pair and the recovery key's band (ruled
// 2026-12-10, in the real window; each eye its own row's, out of the Tab
// order, with Alt+F8 as the keyboard's way, ruled 2026-12-10 in the second
// hardware pass). The rules are lib/firstwayin's (peekAfter,
// peekName) and lib/reveal's (BAND_STEPS, bandPlays, bandTakes, bandShows,
// quietLine), tested there; lib/infobar's holds is tested there and in the
// store's tests. This pins the wiring: SecretField's eye is opt-in and only
// the pairs opt in, the eye is a real toggle that never takes the focus,
// takes no Tab stop and never wears a native title, each eye turns its own
// row, both pairs hide each row on every event the ruling names, Alt+F8 is
// the eye's key and is swallowed on every other secret field, and the recovery key's screen draws no bar, plays its band on one
// button that takes no press mid-play, and holds the bars raised over it.
// Components are read as source, as the house's component tests read them,
// and SecretField is rendered by svelte/server as plainwords.kit.ts renders.
import { render } from "svelte/server";
import { describe, expect, it } from "vitest";
import { firstMethodCopy } from "../lib/strings";
import SecretField from "./SecretField.svelte";

const sources = import.meta.glob("./*.svelte", { query: "?raw", import: "default", eager: true }) as Record<string, string>;
const src = (name: string) => sources[`./${name}.svelte`].replace(/\r\n/g, "\n");
const fieldsOf = (s: string) => s.match(/<SecretField\b[\s\S]*?\/>/g) ?? [];

describe("SecretField's eye", () => {
  it("draws nothing new without peek: the input stands where it always did, masked, with no button and no key", () => {
    const html = render(SecretField, { props: { id: "f", label: "PIN", value: "", numeric: true } }).body;
    expect(html).not.toMatch(/peek/);
    expect(html).not.toMatch(/<button/);
    expect(html).not.toMatch(/aria-keyshortcuts/);
    expect(html).toMatch(/<input[^>]*type="password"/);
    expect(html).toMatch(/<input[^>]*data-secret=""/);
  });

  it("draws a real toggle inside the field with peek, out of the Tab order, named by what a press does to its row with the key", () => {
    const hidden = render(SecretField, { props: { id: "f", label: "Password", value: "", peek: true, shown: false } }).body;
    expect(hidden).toMatch(/<span class="peekbox[^"]*">\s*<input[^>]*type="password"/);
    expect(hidden).toMatch(/<input[^>]*aria-keyshortcuts="Alt\+F8"/);
    expect(hidden).toMatch(/<button type="button" class="peek[^"]*" tabindex="-1" aria-pressed="false" aria-label="Show password \(Alt\+F8\)"/);
    expect(hidden).not.toMatch(/<button[^>]*title=/);
    const shown = render(SecretField, { props: { id: "f", label: "Password", value: "", peek: true, shown: true } }).body;
    // Shown is the same password field (ruled 2026-12-11: it never leaves
    // type=password; it turned to type=text until then): lib/secretMotion
    // draws the characters over its bullets.
    expect(shown).toMatch(/<input[^>]*type="password"/);
    expect(shown).not.toMatch(/type="text"/);
    expect(shown).toMatch(/<button type="button" class="peek[^"]*" tabindex="-1" aria-pressed="true" aria-label="Hide password \(Alt\+F8\)"/);
    // Everything else as it is.
    for (const a of ['data-secret=""', 'autocomplete="off"', 'spellcheck="false"', 'autocapitalize="off"', 'aria-keyshortcuts="Alt+F8"']) expect(shown).toContain(a);
  });

  it("keeps the focus in the field on a mouse press, the caret where it was, and tips through the app's own tooltip", () => {
    const s = src("SecretField");
    expect(s).toMatch(/onmousedown=\{\(e\) => e\.preventDefault\(\)\}/);
    expect(s).toMatch(/use:tip=\{peekName\(shown\)\}/);
    // The caret, the selection with its direction and the scroll are the
    // input's own and untouched by construction: the field never leaves
    // type=password (ruled 2026-12-11), so nothing is put back after a
    // turn (the caret and the selection were put back, and the scroll with
    // them, while the type turned to text).
    expect(s).toMatch(/\n\s*type="password"\n/);
    expect(s).not.toMatch(/type=\{/);
    expect(s).not.toMatch(/setSelectionRange|typeShown|secretTurn/);
    // The row's state turns at the press, as it always did, and the press
    // is counted, so that the motion turns with the eye for a press and at
    // once for any other change: a reset during the turn (the window left,
    // a lock, a new prompt, a send) is the last word (found in the typing
    // motion's review, 2026-12-11). The model is lib/secretMotion's test
    // with the form's peekAfter.
    expect(s).toMatch(/function press\(\) \{\n\s*presses\+\+;\n\s*onpeek\?\.\(\);\n\s*\}/);
    expect(s.match(/onpeek\?\.\(\)/g)?.length).toBe(1);
    expect(s).toMatch(/use:secretMotion=\{\{ shown: revealed, presses \}\}/);
    expect(firstMethodCopy.showPassword).toBe("Show password");
  });

  it("takes Alt+F8 in the field: with an eye it turns this row as a press does, without one it is swallowed and shows nothing", () => {
    const s = src("SecretField");
    expect(s).toMatch(/oninput=\{\(\) => oninput\?\.\(\)\}\n\s*onkeydown=\{key\}/);
    expect(s).toMatch(/function key\(e: KeyboardEvent\) \{\n\s*if \(!peekKeyOf\(e\)\) return;\n\s*e\.preventDefault\(\);\n\s*if \(peek && !e\.repeat\) press\(\);\n\s*\}/);
    // Edge's own reveal is hidden on every secret field: one state, ours.
    expect(s).toMatch(/\.input\.secret::-ms-reveal \{ display: none; \}/);
  });

  it("is opted into by the new-password pairs alone: no PIN, management key, unlock's password or recovery cell has one", () => {
    const users = Object.keys(sources).map((k) => k.slice(2, -7)).filter((n) => n !== "SecretField" && fieldsOf(src(n)).length);
    expect(users.sort()).toEqual(["FirstWayIn", "SecretInput"]);
    const fw = fieldsOf(src("FirstWayIn"));
    expect(fw).toHaveLength(2);
    for (const f of fw) expect(f).toMatch(/^\s*peek$/m);
    const si = fieldsOf(src("SecretInput"));
    expect(si).toHaveLength(4);
    // The merged card's PIN and the password beside it: none.
    expect(si[0]).not.toMatch(/\bpeek\b/);
    expect(si[1]).not.toMatch(/\bpeek\b/);
    // The single field: only when it is the first of a chosen pair.
    expect(si[2]).toMatch(/^\s*peek=\{twice\}$/m);
    // The second copy, drawn only under {#if twice}.
    expect(si[3]).toMatch(/\bpeek shown=\{peeking\.again\}/);
    expect(src("SecretInput")).toMatch(/\{#if twice\}\s*<div class="pairfield">\s*<SecretField id="secret-\{promptId\}-again"/);
  });

  it("swallows Alt+F8 on every other secret field of the app: the recovery key's cells and its readback", () => {
    // Every input marked secret is a SecretField's, or one of these two,
    // each of which swallows the key.
    const marked = Object.keys(sources).map((k) => k.slice(2, -7)).filter((n) => /<input[^>]*\n?[^>]*data-secret=""/.test(src(n)) || /<input\s[\s\S]*?data-secret=""[\s\S]*?\/>/.test(src(n)));
    expect(marked.sort()).toEqual(["RecoveryInput", "RecoveryReveal", "SecretField"]);
    expect(src("RecoveryInput")).toMatch(/function key\(i: number, e: KeyboardEvent\) \{\n(?:\s*\/\/.*\n)*\s*if \(peekKeyOf\(e\)\) \{\n\s*e\.preventDefault\(\);\n\s*return;/);
    expect(src("RecoveryInput")).toMatch(/onkeydown=\{\(e\) => key\(i, e\)\}/);
    expect(src("RecoveryReveal")).toMatch(/data-secret=""[\s\S]*?onkeydown=\{\(e\) => \{ if \(peekKeyOf\(e\)\) e\.preventDefault\(\); \}\}\n\s*\/>/);
  });

  for (const name of ["FirstWayIn", "SecretInput"]) {
    it(`${name}: each row its own state, both hidden on every event the ruling names`, () => {
      const s = src(name);
      expect(s).toMatch(/let peeking = \$state<PeekPair>\(\{ \.\.\.PEEK_DEFAULT \}\);/);
      expect(s).toMatch(/function peekOn\(e: PeekEvent, row\?: PeekRow\) \{\n\s*peeking = peekAfter\(peeking, e, row\);/);
      expect(s).toMatch(/<svelte:window onblur=\{\(\) => peekOn\("away"\)\} \/>/);
      expect(s).toMatch(/onvisibilitychange=\{\(\) => document\.hidden && peekOn\("away"\)\}/);
      expect(s).toMatch(/peekOn\("sent"\)/);
      expect(s).toMatch(/peekOn\("locked"\)/);
      // Each eye turns its own row: the first field's state and press are
      // the first row's, the second's the second's, never shared.
      expect(s.match(/onpeek=\{\(\) => peekOn\("press", "first"\)\}/g)?.length).toBe(1);
      expect(s.match(/onpeek=\{\(\) => peekOn\("press", "again"\)\}/g)?.length).toBe(1);
      expect(s.match(/shown=\{peeking\.first\}/g)?.length).toBe(1);
      expect(s.match(/shown=\{peeking\.again\}/g)?.length).toBe(1);
      expect(s).not.toMatch(/shown=\{peeking\}/);
      expect(s).not.toMatch(/peekOn\("press"\)/);
    });
  }

  it("FirstWayIn hides both when the tick comes off or the card closes, and on the way out", () => {
    const s = src("FirstWayIn");
    expect(s).toMatch(/if \(keepsPassword\(from, \{ method, entangle \}\)\) return;\n\s*peekOn\(from\.method === method && method === "token" && !entangle \? "untick" : "closed"\);/);
    expect(s).toMatch(/onDestroy\(\(\) => \{\n\s*peeking = \{ \.\.\.PEEK_DEFAULT \};/);
  });

  it("SecretInput hides both at each new prompt", () => {
    expect(src("SecretInput")).toMatch(/untrack\(\(\) => \{\n\s*peekOn\("closed"\);/);
  });
});

describe("the recovery key's screen", () => {
  const s = src("RecoveryReveal");
  it("draws no bar for a way taken", () => {
    expect(s).not.toMatch(/class="bar accent"/);
    expect(s).not.toMatch(/sentToPrint|writtenDown|revealCopy\.savedTo\b/);
  });
  it("says where a saved file went in the quiet line, crossing in the caution's place", () => {
    expect(s).toMatch(/\{#key quiet\.text\}\s*<p class="t-quiet" title=\{quiet\.title \|\| undefined\} in:fade=\{motion\(FAST, \{ delay: delay\(GAP\) \}\)\} out:fade=\{motion\(FAST\)\}>\{quiet\.text\}<\/p>/);
  });
  it("plays the band on one button, its faces stacked, and takes no press mid-play", () => {
    // The click's count travels with the press, so the second click of a
    // double click is refused even under reduced motion, where no play
    // stands between the two (review 2026-12-10).
    expect(s).toMatch(/onclick=\{\(e\) => bandPress\(run, e\.detail\)\}/);
    expect(s).toMatch(/if \(bandTakes\(stage, clicks\)\) run\(\);/);
    expect(s).toMatch(/<span class="faces" aria-hidden="true">/);
    expect(s).toMatch(/aria-label=\{face\.named === "next" \? next \|\| label : label\}/);
    // The band's button is one element from its label to Done: never
    // disabled for the play, so the focus stays on it.
    expect(s).toMatch(/\{@render played\(revealCopy\.done, revealCopy\.wroteDown, !digits, /);
    // Keep mode keys its act as one button, so the play runs on it.
    expect(s).toMatch(/\{#each keepFoot as b, i \(i === 0 && \(b\.act === "wrote" \|\| b\.act === "next"\) \? "act" : b\.act\)\}/);
  });
  it("holds the bars raised over it, and keeps its own acts' errors where they were", () => {
    expect(s).toMatch(/<Dialog title=\{dialogTitle\} onclose=\{\(\) => \{\}\} medium holdNotices>/);
    expect(s.match(/"error", true\)/g)?.length).toBe(2);
    const d = src("Dialog");
    expect(d).toMatch(/if \(!untrack\(\(\) => holdNotices\)\) return;\n\s*untrack\(\(\) => store\.holdNotices\(1\)\);\n\s*return \(\) => untrack\(\(\) => store\.holdNotices\(-1\)\);/);
    // No other dialog holds them.
    const holders = Object.keys(sources).filter((k) => /<Dialog\b[^\n]*\bholdNotices\b/.test(sources[k]));
    expect(holders).toEqual(["./RecoveryReveal.svelte"]);
  });
});
