// The eye of a new password's pair and the recovery key's band (ruled
// 2026-12-10, in the real window). The rules are lib/firstwayin's (peekAfter,
// peekName) and lib/reveal's (BAND_STEPS, bandPlays, bandTakes, bandShows,
// quietLine), tested there; lib/infobar's holds is tested there and in the
// store's tests. This pins the wiring: SecretField's eye is opt-in and only
// the pairs opt in, the eye is a real toggle that never takes the focus and
// never wears a native title, both pairs hide it on every event the ruling
// names, and the recovery key's screen draws no bar, plays its band on one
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
  it("draws nothing new without peek: the input stands where it always did, masked, with no button", () => {
    const html = render(SecretField, { props: { id: "f", label: "PIN", value: "", numeric: true } }).body;
    expect(html).not.toMatch(/peek/);
    expect(html).not.toMatch(/<button/);
    expect(html).toMatch(/<input[^>]*type="password"/);
    expect(html).toMatch(/<input[^>]*data-secret=""/);
  });

  it("draws a real toggle inside the field with peek, named by what a press does", () => {
    const hidden = render(SecretField, { props: { id: "f", label: "Password", value: "", peek: true, shown: false } }).body;
    expect(hidden).toMatch(/<span class="peekbox[^"]*">\s*<input[^>]*type="password"/);
    expect(hidden).toMatch(/<button type="button" class="peek[^"]*" aria-pressed="false" aria-label="Show password"/);
    expect(hidden).not.toMatch(/<button[^>]*title=/);
    const shown = render(SecretField, { props: { id: "f", label: "Password", value: "", peek: true, shown: true } }).body;
    expect(shown).toMatch(/<input[^>]*type="text"/);
    expect(shown).toMatch(/<button type="button" class="peek[^"]*" aria-pressed="true" aria-label="Hide password"/);
    // Shown is the same input with everything else as it is.
    for (const a of ['data-secret=""', 'autocomplete="off"', 'spellcheck="false"', 'autocapitalize="off"']) expect(shown).toContain(a);
  });

  it("keeps the focus in the field on a mouse press, the caret where it was, and tips through the app's own tooltip", () => {
    const s = src("SecretField");
    expect(s).toMatch(/onmousedown=\{\(e\) => e\.preventDefault\(\)\}/);
    expect(s).toMatch(/use:tip=\{peekName\(shown\)\}/);
    expect(s).toMatch(/el\.setSelectionRange\(held\[0\], held\[1\]\)/);
    expect(firstMethodCopy.showPassword).toBe("Show password");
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
    expect(si[3]).toMatch(/\bpeek shown=\{peeking\}/);
    expect(src("SecretInput")).toMatch(/\{#if twice\}\s*<div class="pairfield">\s*<SecretField id="secret-\{promptId\}-again"/);
  });

  for (const name of ["FirstWayIn", "SecretInput"]) {
    it(`${name}: one state for the pair, hidden on every event the ruling names`, () => {
      const s = src(name);
      expect(s).toMatch(/let peeking = \$state\(PEEK_DEFAULT\);/);
      expect(s).toMatch(/<svelte:window onblur=\{\(\) => peekOn\("away"\)\} \/>/);
      expect(s).toMatch(/onvisibilitychange=\{\(\) => document\.hidden && peekOn\("away"\)\}/);
      expect(s).toMatch(/peekOn\("sent"\)/);
      expect(s).toMatch(/peekOn\("locked"\)/);
      expect(s.match(/onpeek=\{\(\) => peekOn\("press"\)\}/g)?.length).toBe(2);
    });
  }

  it("FirstWayIn hides it when the tick comes off or the card closes, and on the way out", () => {
    const s = src("FirstWayIn");
    expect(s).toMatch(/if \(keepsPassword\(from, \{ method, entangle \}\)\) return;\n\s*peekOn\(from\.method === method && method === "token" && !entangle \? "untick" : "closed"\);/);
    expect(s).toMatch(/onDestroy\(\(\) => \{\n\s*peeking = PEEK_DEFAULT;/);
  });

  it("SecretInput hides it at each new prompt", () => {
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
