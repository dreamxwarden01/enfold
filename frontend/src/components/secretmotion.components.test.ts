// The typing motion of a secret's field (lib/secretMotion; the typing
// motion, ruled 2026-12-11: design C, "step and trace", at its plain
// strength), as SecretField wires it. The arithmetic is lib/secretMotion's
// and tested there; the frames are the uimock tour's (tools/uimock/shoot.mjs,
// in headless Edge). This pins what a screen reader, the pointer and the
// stylesheet meet: one layer after every secret's input, aria-hidden, with
// no text and no pointer; the action on the input; the app's own writes of
// the value followed; the eye's turn around the press; and the stylesheet's
// rules, which draw nothing over a selection and keep the left edge under
// reduced motion. And the shown row's layer (a secret field stays a
// password field, ruled 2026-12-11): one aria-hidden span between the input
// and the motion's layer, empty as the page is drawn, whatever the row's
// state, and the stylesheet that takes the bullets' ink while it draws.
// SecretField is rendered by svelte/server as plainwords.kit.ts renders,
// and read as source where a press is needed.
import { render } from "svelte/server";
import { describe, expect, it } from "vitest";
import SecretField from "./SecretField.svelte";
import fieldSource from "./SecretField.svelte?raw";

// The stylesheet as the house's component tests read it (lockmark, infotip).
const { readFileSync } = (await import(/* @vite-ignore */ ["node", "fs"].join(":"))) as { readFileSync: (u: URL, enc: "utf8") => string };
const field = fieldSource.replace(/\r\n/g, "\n");
const sheet = readFileSync(new URL("../app.css", import.meta.url), "utf8").replace(/\r\n/g, "\n");
const LAYER = '<span class="secret-fx" aria-hidden="true"><i class="edge"></i><i class="trace"></i></span>';
const TEXT = '<span class="secret-text" aria-hidden="true"></span>';

describe("the typing motion's layer", () => {
  for (const [name, props] of [
    ["a PIN", { id: "f", label: "PIN", value: "", numeric: true }],
    ["a management key", { id: "f", label: "Key", value: "", text: true }],
    ["a new password with its eye, hidden", { id: "f", label: "Password", value: "", peek: true, shown: false }],
    ["a new password with its eye, shown", { id: "f", label: "Password", value: "", peek: true, shown: true }],
  ] as const) {
    it(`stands right after the input of ${name}: aria-hidden, no text, nothing a pointer or a screen reader meets`, () => {
      const html = render(SecretField, { props: { ...props } }).body.replace(/ class="([^"]*?) svelte-[\w-]+"/g, ' class="$1"').replace(/<!--[^>]*-->/g, "");
      // The input, then the shown row's layer, empty as drawn, then the
      // motion's; no positioned box is put around an input that had none
      // (the eye's box was there before); the management key, whose row is
      // always drawn, gets a box that is not positioned, the scope of the
      // anchor that carries its layer (found in the review, 2026-12-11). The input is a password field in every state, the
      // management key's and a shown row's included.
      expect(html).toMatch(/<input[^>]*>\s*<span class="secret-text" aria-hidden="true"><\/span>\s*<span class="secret-fx"/);
      expect(html).toMatch(/<input[^>]*type="password"/);
      expect(html).not.toMatch(/type="text"/);
      expect(html).toContain(TEXT);
      expect(html.split("secret-text").length).toBe(2);
      expect(html).not.toMatch(/secretbox/);
      expect(/<span class="peekbox">\s*<input/.test(html)).toBe("peek" in props);
      expect(/<span class="textbox">\s*<input/.test(html)).toBe("text" in props);
      expect(html.split(/class="(?:peekbox|textbox)"/).length).toBe("peek" in props || "text" in props ? 2 : 1);
      expect(html).toContain(LAYER);
      expect(html.split("secret-fx").length).toBe(2);
    });
  }

  it("is the field's own: the gate then the action on the input, the two layers its next siblings, the app's writes followed", () => {
    expect(field).toMatch(/onkeydown=\{key\}\n\s*use:secretGate=\{gate\}\n\s*use:secretMotion=\{\{ shown: revealed, presses \}\}\n\s*\/>\n(?:\s*<!--[\s\S]*?-->\n)?\s*<span class="secret-text" aria-hidden="true"><\/span>\n(?:\s*<!--[\s\S]*?-->\n)?\s*<span class="secret-fx" aria-hidden="true">/);
    // The motion is told of the value's length; a shown row is drawn from
    // the value again by the motion itself, which reads the input.
    expect(field).toMatch(/\$effect\(\(\) => \{\n\s*const v = value;\n\s*untrack\(\(\) => \{\n\s*charsRefused = false;\n\s*secretWritten\(el, v\.length\);\n\s*\}\);\n\s*\}\);/);
    // The row the motion draws: the management key always, a row with an
    // eye while its eye shows it, never another.
    expect(field).toMatch(/const revealed = \$derived\(text \|\| \(peek && shown\)\);/);
    // Every row the layer draws is carried with its input by the layout:
    // a shown row by the eye's positioned box, the management key by an
    // anchor scoped to its own box, which is not positioned (a positioned
    // box changed the drawn key's antialiasing under a selection).
    expect(field).toMatch(/\{:else if text\}\n(?:\s*<!--[\s\S]*?-->\n)?\s*<span class="textbox">\{@render field\(\)\}<\/span>\n\{:else\}/);
    expect(field).toMatch(/\n\s*\.peekbox \{ position: relative; display: block; min-width: 0; \}/);
    expect(field).toMatch(/\n\s*\.textbox \{ display: block; min-width: 0; anchor-scope: --secret-field; \}/);
    expect(field).not.toMatch(/\.textbox[^{]*\{[^}]*position:/);
    expect(sheet).toMatch(/\n\.textbox > \.input\.secret \{ anchor-name: --secret-field; \}/);
    expect(sheet).toMatch(/\n\.textbox > \.secret-text \{ position-anchor: --secret-field; left: anchor\(left\) !important; top: anchor\(top\) !important; width: anchor-size\(width\) !important; height: anchor-size\(height\) !important; \}/);
    // A row with an eye: its layer is held on the eye's box, which is the
    // input's own, by the layout, so an unfocused shown row follows its
    // field when the dialog's scroll bar arrives (found in the security
    // re-review, 2026-12-12: placed by the script alone, it kept its old
    // width, one character more against the eye).
    expect(sheet).toMatch(/\n\.peekbox > \.secret-text \{ left: 0 !important; top: 0 !important; width: 100% !important; height: 100% !important; \}/);
    expect(field).toMatch(/\{#if peek\}\n(?:\s*<!--[\s\S]*?-->\n)?\s*<span class="peekbox">\n\s*\{@render field\(\)\}/);
  });

  it("holds every secret field and its drawn row left to right, whatever dir the page or the field is given", () => {
    // Found in the security re-review, 2026-12-12: given dir=rtl, the field
    // stood its caret and selection at the right and the row at the left.
    // An author rule outranks the dir attribute's hint; the motion draws
    // nothing where the computed direction is not ltr (lib/secretMotion).
    expect(sheet).toMatch(/\n\.input\.secret \{ font-family: var\(--font-mono\); letter-spacing: 0\.2em; direction: ltr; \}/);
    expect(sheet).toMatch(/\n\.secret-text \{[^}]*direction: ltr; \}/);
    expect(sheet).not.toMatch(/\.input\.secret[^{]*\{[^}]*direction: rtl/);
  });

  it("takes no pointer, holds no text, and draws nothing over the app's own selection", () => {
    expect(sheet).toMatch(/\n\.secret-fx \{ display: none; position: absolute; left: 0; top: 0; width: 0; height: 0; pointer-events: none; overflow: hidden; \}/);
    expect(sheet).toMatch(/\n\.secret-fx > i \{ position: absolute; display: block; pointer-events: none; \}/);
    // The shown row's layer: not displayed until it draws, no pointer, no
    // selection of its own, in the field's ink.
    expect(sheet).toMatch(/\n\.secret-text \{ display: none; position: absolute; left: 0; top: 0; width: 0; height: 0; pointer-events: none; overflow: hidden; user-select: none; color: var\(--ink\); white-space: pre; direction: ltr; \}/);
    // The selection is the app's one rule (ruled 2026-10-17): the accent's
    // line under the ink. Nothing of the motion's restyles it; a shown
    // field's own rule takes only the bullets' ink, so the ground is the
    // app's and the drawn characters stand on it (ruled 2026-12-11), and its
    // contrast theme's twin keeps the theme's Highlight.
    expect(sheet).toMatch(/\n::selection \{ background: var\(--accent-line\); color: var\(--ink\); \}/);
    expect(sheet).toMatch(/\n\.input\.secret\[data-shown\]::selection \{ color: transparent; \}/);
    expect(sheet).toMatch(/\n {2}\.input\.secret\[data-shown\]::selection \{ background: Highlight; color: transparent; \}/);
    expect(sheet.match(/::selection\s*[,{]/g)?.length).toBe(3);
    // Shown, the bullets lose their ink and the caret keeps its own.
    expect(sheet).toMatch(/\n\.input\.secret\[data-shown\] \{ color: transparent; caret-color: var\(--ink\); \}/);
    const rules = sheet.match(/\.secret-fx[^{]*\{[^}]*\}/g) ?? [];
    expect(rules.length).toBeGreaterThan(0);
    for (const r of rules) expect(r).not.toMatch(/selection|mix-blend|backdrop/);
  });

  it("keeps the left edge under reduced motion: no reduced-motion rule reaches the layer", () => {
    for (const block of sheet.match(/@media \(prefers-reduced-motion: reduce\) \{[\s\S]*?\n\}/g) ?? []) expect(block).not.toMatch(/secret-fx|\.edge|\.trace/);
  });

  it("draws in the system's inks under a contrast theme: Highlight and GrayText, the edge in the Canvas", () => {
    const forced = sheet.match(/@media \(forced-colors: active\) \{[\s\S]*?\n\}/g)?.join("\n") ?? "";
    expect(forced).toMatch(/\.secret-fx \.trace \{ forced-color-adjust: none; --mark: Highlight; --wash: 30%; \}/);
    expect(forced).toMatch(/\.secret-fx \.trace\.del \{ --mark: GrayText; --wash: 30%; \}/);
    expect(forced).toMatch(/\.secret-fx \.edge \{ forced-color-adjust: none; background: linear-gradient\(to right, Canvas, transparent\); \}/);
    // A shown field keeps the frame a hidden one has: CanvasText at rest,
    // the theme's Highlight hovered and focused (the hover was lost while
    // shown until the review, 2026-12-11).
    expect(forced).toMatch(/\.input\.secret\[data-shown\] \{ forced-color-adjust: none; color: transparent; caret-color: CanvasText; background-color: Canvas !important; border-color: CanvasText; box-shadow: none !important; \}/);
    expect(forced).toMatch(/\.input\.secret\[data-shown\]:hover:not\(:focus\) \{ border-color: Highlight; \}/);
    expect(forced).toMatch(/\.input\.secret\[data-shown\]:focus \{ border-color: Highlight; \}/);
  });

  it("raises the removal cell in dark, so a Backspace reads as clearly as a key (the judge's first fix)", () => {
    expect(sheet).toMatch(/--trace-out: var\(--ink-3\);\n\s*--trace-out-wash: 22%;/);
    expect(sheet.match(/--trace-out: var\(--ink-2\);\n\s*--trace-out-wash: 36%;/g)?.length).toBe(2);
  });
});
