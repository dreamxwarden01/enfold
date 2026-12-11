// The typing motion of a secret's field (lib/secretMotion; the typing
// motion, ruled 2026-12-11: design C, "step and trace", at its plain
// strength), as SecretField wires it. The arithmetic is lib/secretMotion's
// and tested there; the frames are the uimock tour's (tools/uimock/shoot.mjs,
// in headless Edge). This pins what a screen reader, the pointer and the
// stylesheet meet: one layer after every secret's input, aria-hidden, with
// no text and no pointer; the action on the input; the app's own writes of
// the value followed; the eye's turn around the press; and the stylesheet's
// rules, which draw nothing over a selection and keep the left edge under
// reduced motion. SecretField is rendered by svelte/server as
// plainwords.kit.ts renders, and read as source where a press is needed.
import { render } from "svelte/server";
import { describe, expect, it } from "vitest";
import SecretField from "./SecretField.svelte";
import fieldSource from "./SecretField.svelte?raw";

// The stylesheet as the house's component tests read it (lockmark, infotip).
const { readFileSync } = (await import(/* @vite-ignore */ ["node", "fs"].join(":"))) as { readFileSync: (u: URL, enc: "utf8") => string };
const field = fieldSource.replace(/\r\n/g, "\n");
const sheet = readFileSync(new URL("../app.css", import.meta.url), "utf8").replace(/\r\n/g, "\n");
const LAYER = '<span class="secret-fx" aria-hidden="true"><i class="edge"></i><i class="trace"></i></span>';

describe("the typing motion's layer", () => {
  for (const [name, props] of [
    ["a PIN", { id: "f", label: "PIN", value: "", numeric: true }],
    ["a management key", { id: "f", label: "Key", value: "", text: true }],
    ["a new password with its eye, hidden", { id: "f", label: "Password", value: "", peek: true, shown: false }],
    ["a new password with its eye, shown", { id: "f", label: "Password", value: "", peek: true, shown: true }],
  ] as const) {
    it(`stands right after the input of ${name}: aria-hidden, no text, nothing a pointer or a screen reader meets`, () => {
      const html = render(SecretField, { props: { ...props } }).body.replace(/ class="([^"]*?) svelte-[\w-]+"/g, ' class="$1"').replace(/<!--[^>]*-->/g, "");
      // The input, then the layer; no positioned box is put around an
      // input that had none (the eye's box was there before).
      expect(html).toMatch(/<input[^>]*>\s*<span class="secret-fx"/);
      expect(html).not.toMatch(/secretbox/);
      expect(/<span class="peekbox">\s*<input/.test(html)).toBe("peek" in props);
      expect(html).toContain(LAYER);
      expect(html.split("secret-fx").length).toBe(2);
    });
  }

  it("is the field's own: the action on the input, the layer its next sibling, the app's writes followed by length alone", () => {
    expect(field).toMatch(/onkeydown=\{key\}\n\s*use:secretMotion\n\s*\/>\n(?:\s*<!--[\s\S]*?-->\n)?\s*<span class="secret-fx" aria-hidden="true">/);
    expect(field).toMatch(/\$effect\(\(\) => \{\n\s*const n = value\.length;\n\s*untrack\(\(\) => secretWritten\(el, n\)\);\n\s*\}\);/);
  });

  it("takes no pointer, holds no text, and draws nothing over the app's own selection", () => {
    expect(sheet).toMatch(/\n\.secret-fx \{ display: none; position: absolute; left: 0; top: 0; width: 0; height: 0; pointer-events: none; overflow: hidden; \}/);
    expect(sheet).toMatch(/\n\.secret-fx > i \{ position: absolute; display: block; pointer-events: none; \}/);
    // The selection is the app's one rule (ruled 2026-10-17): the accent's
    // line under the ink. Nothing of the motion's restyles it.
    expect(sheet).toMatch(/\n::selection \{ background: var\(--accent-line\); color: var\(--ink\); \}/);
    expect(sheet.match(/::selection\s*[,{]/g)?.length).toBe(1);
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
  });

  it("raises the removal cell in dark, so a Backspace reads as clearly as a key (the judge's first fix)", () => {
    expect(sheet).toMatch(/--trace-out: var\(--ink-3\);\n\s*--trace-out-wash: 22%;/);
    expect(sheet.match(/--trace-out: var\(--ink-2\);\n\s*--trace-out-wash: 36%;/g)?.length).toBe(2);
  });
});
