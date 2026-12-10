// The first unlock method's cards as the dialogs mount them (FirstWayIn),
// after the owner's ruling (ruled 2026-12-06): the password with every
// YubiKey is ticked as the cards are mounted, taken off by one press with
// nothing asked, and while it is off the line under it says what is given
// up, in the hint's place and by the hint's id. The decisions are
// lib/firstwayin's and tested there; this pins the wiring: the seed, the
// one place the tick changes, the line the tick is described by, and that
// every dialog mounts the cards anew each time it opens. The cards are
// rendered by svelte/server as plainwords.kit.ts renders its surfaces, and
// read as source where a press is needed.
import { render } from "svelte/server";
import { describe, expect, it } from "vitest";
import { firstMethodCopy, lockCopy } from "../lib/strings";
import FirstWayIn from "./FirstWayIn.svelte";

const sources = import.meta.glob(["./FirstWayIn.svelte", "./Lock.svelte", "./ImportDialog.svelte"], { query: "?raw", import: "default", eager: true }) as Record<string, string>;
const src = (name: string) => sources[`./${name}.svelte`].replace(/\r\n/g, "\n");

describe("the password tick as the cards are mounted", () => {
  for (const [idPrefix, context] of [["cv", "create"], ["su", "adopt"], ["im", "adopt"]] as const) {
    it(`is ticked, described by the vault's reach, and marked recommended (${idPrefix}, ${context})`, () => {
      const html = render(FirstWayIn, { props: { heading: firstMethodCopy.headCreate, context, idPrefix } }).body;
      const box = html.match(/<input type="checkbox"[^>]*>/)?.[0] ?? "";
      expect(box).toMatch(/\bchecked\b/);
      expect(box).toContain(`aria-describedby="${idPrefix}-tick-hint"`);
      expect(html).toContain(`<span id="${idPrefix}-tick-hint" class="tickhint`);
      expect(html).toContain(firstMethodCopy.entangleHint);
      expect(html).not.toContain(firstMethodCopy.entangleOff);
      expect(html).toContain(lockCopy.entangleTick);
      // No card is chosen as the dialog opens: the YubiKey's line ranks it.
      expect(html).toContain(firstMethodCopy.token.line);
    });
  }
});

describe("the tick's wiring (source)", () => {
  const s = src("FirstWayIn");

  it("seeds the tick from the one default, and changes it in tick() alone", () => {
    expect(s).toContain("let entangle = $state(ENTANGLE_DEFAULT);");
    // Every way the tick could be written, however it is spaced: a plain or
    // compound assignment, an increment, or a two-way binding. The tick is
    // this component's own $state, so a helper that reset it would still
    // have to assign it here, and this count would see it.
    const sets = [...s.matchAll(/\bentangle\s*(?:[-+*/%&|^]|\*\*|&&|\|\||\?\?)?=(?!=)/g)].length;
    // The seed and tick()'s own assignment: no reset, no re-derivation.
    expect(sets).toBe(2);
    expect(s).not.toMatch(/\bentangle\s*(?:\+\+|--)|(?:\+\+|--)\s*entangle\b/);
    expect(s).not.toMatch(/bind:[a-z]+=\{\s*entangle\s*\}/);
    expect(s).toMatch(/function tick\(on: boolean\) \{\s*touched\(\);\s*const from = \{ method, entangle \};\s*entangle = on;\s*settle\(from\);\s*\}/);
    // A card changed keeps the tick as it stands.
    expect(s).toMatch(/function choose\(m: FirstMethod\) \{[^}]*\}/);
    expect(s.match(/function choose\(m: FirstMethod\) \{[^}]*\}/)?.[0]).not.toContain("entangle =");
    expect(s.match(/function settle\([^)]*\) \{[^}]*\}/)?.[0]).not.toContain("entangle =");
  });

  it("is a plain tick, taken off by one press with nothing asked", () => {
    expect(s).toContain('<input type="checkbox" checked={entangle} onchange={(e) => tick(e.currentTarget.checked)} aria-describedby="{idPrefix}-tick-hint" />{lockCopy.entangleTick}</label>');
    expect(s).not.toMatch(/confirm\(|window\.confirm/);
  });

  it("draws the line under the tick by its state, in one span with the hint's id", () => {
    expect(s).toContain('<span id="{idPrefix}-tick-hint" class="tickhint">{tickHint(entangle)}</span>');
  });

  // Each card's line folds away while its card is open, hidden from
  // Narrator and no longer describing the radio (ruled 2026-12-06 for the
  // YubiKey's, as the Password card's has since 2026-10-17).
  it("folds each card's line away while that card is open", () => {
    for (const [m, line] of [["token", "{firstMethodCopy.token.line}"], ["password", "{firstMethodCopy.password.line}"]]) {
      expect(s).toContain(`<span class="mgrow" class:on={method !== "${m}"} aria-hidden={method === "${m}" || undefined}><span class="minner"><span id="{idPrefix}-${m}-line" class="mline">${line}</span></span></span>`);
      expect(s).toContain(`value="${m}" checked={method === "${m}"} onchange={() => choose("${m}")} aria-describedby={method === "${m}" ? undefined : \`\${idPrefix}-${m}-line\`} />`);
    }
  });

  // The pair stands on two rows again, each field the card's full width
  // under its own label, 12 apart, in both cards (one snippet), with no
  // reserved line under either: the rule under the first field and what is
  // wrong under each, as the form rule has it (ruled 2026-12-10, in the
  // real window; they stood side by side from 2026-12-06). Each field
  // carries the pair's one eye state.
  it("stacks the two password fields, each the card's width, with no reserved line", () => {
    const pair = s.match(/\{#snippet pair\([^)]*\)\}[\s\S]*?\{\/snippet\}/)?.[0] ?? "";
    const fields = pair.match(/<SecretField\b[\s\S]*?\n\s*\/>/g) ?? [];
    expect(fields.length).toBe(2);
    for (const f of fields) {
      expect(f).not.toMatch(/^\s*reserve$/m);
      expect(f).toMatch(/^\s*peek$/m);
      expect(f).toMatch(/^\s*shown=\{peeking\}$/m);
    }
    expect(s.match(/\{@render pair\(/g)?.length).toBe(2);
    expect(s).toMatch(/\n  \.pair \{ display: flex; flex-direction: column; gap: var\(--s3\); \}\n/);
    expect(s).not.toMatch(/\.pair\s*\{[^}]*grid-template-columns/);
  });

  it("is mounted anew each time a dialog that shows the cards opens", () => {
    const lock = src("Lock");
    expect(lock).toMatch(/\{#if create\}[\s\S]*<FirstWayIn bind:this=\{createFirst\}[\s\S]*\{\/if\}/);
    expect(lock).toMatch(/\{#if setup\}[\s\S]*<FirstWayIn bind:this=\{setupFirst\}[\s\S]*\{\/if\}/);
    expect(src("ImportDialog")).toMatch(/\{#if isBackup\}\s*<FirstWayIn bind:this=\{first\}/);
  });
});
