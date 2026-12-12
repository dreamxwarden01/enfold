// No Chinese, Japanese or Korean text or punctuation in a secret, by any
// road (lib/secretChars; ruled 2026-12-11), as the components wire it. The
// table and the gate are lib/secretChars' and tested there; the real page
// is the uimock tour's (tools/uimock/shoot.mjs, in headless Edge). This pins
// what only the components hold: every secret field carries the gate before
// the motion and the binding hear an edit, the gate's last accepted value is
// the bound state and nothing else, the line is said where the field's other
// lines stand and goes with any write of the value, and each send decides
// again. Components are read as source, as the house's component tests read
// them, and SecretField is rendered by svelte/server as plainwords.kit.ts
// renders.
import { render } from "svelte/server";
import { describe, expect, it } from "vitest";
import { secretFieldCopy } from "../lib/strings";
import SecretField from "./SecretField.svelte";

const sources = import.meta.glob("./*.svelte", { query: "?raw", import: "default", eager: true }) as Record<string, string>;
const src = (name: string) => sources[`./${name}.svelte`].replace(/\r\n/g, "\n");

describe("SecretField's gate", () => {
  const s = src("SecretField");

  it("stands on every secret field, before the motion: the PIN, the password, the pair, the management key", () => {
    expect(s).toMatch(/use:secretGate=\{gate\}\n\s*use:secretMotion=/);
    expect(s.match(/use:secretGate/g)?.length).toBe(1);
    // The one input the field draws, with no opt-in: every SecretField has it.
    expect(s.match(/<input\b/g)?.length).toBe(1);
    expect(s).not.toMatch(/\{#if [^}]*\}\s*use:secretGate/);
  });

  it("takes the bound value as the last accepted one, and nothing else", () => {
    expect(s).toMatch(/const gate = \{\n\s*accepted: \(\) => value,\n\s*refused: \(\) => \{ charsRefused = true; \},\n\s*edited: \(\) => \{ charsRefused = false; \},\n\s*\};/);
    expect(s).toMatch(/\n\s*bind:value\n/);
  });

  it("says the line where the field's other lines stand, in both shapes, and names it for a screen reader while it stands", () => {
    // The reserved line: the newest word first, then what is wrong, then
    // the rule.
    expect(s).toMatch(/<div class="fieldline">\n\s*\{#if charsRefused\}\n\s*<div id="\{id\}-chars" class="field-error"[^>]*>\{secretFieldCopy\.charsRefused\}<\/div>\n\s*\{:else if said\}/);
    // Without a reserved line, under the rule and what is wrong.
    expect(s).toMatch(/\{#if said\}<div id="\{id\}-said"[^\n]*\n\s*\{#if charsRefused\}<div id="\{id\}-chars" class="field-error" transition:fade=\{motion\(\)\}>\{secretFieldCopy\.charsRefused\}<\/div>\{\/if\}/);
    expect(s).toMatch(/charsRefused \? `\$\{id\}-chars` : ""/);
    expect(secretFieldCopy.charsRefused).toBe("No Chinese, Japanese, Korean text or marks. Nothing changed.");
  });

  it("drops the line with any write of the value: an accepted edit, a clear, a new prompt", () => {
    expect(s).toMatch(/\$effect\(\(\) => \{\n\s*const v = value;\n\s*untrack\(\(\) => \{\n\s*charsRefused = false;/);
    // A new prompt on a field already empty writes nothing: the line goes
    // with the prompt's own id (found in the security re-review,
    // 2026-12-12), and SecretInput names each prompt's fields by it.
    expect(s).toMatch(/\$effect\(\(\) => \{\n\s*void id;\n\s*untrack\(\(\) => \{ charsRefused = false; \}\);\n\s*\}\);/);
    expect(src("SecretInput")).toMatch(/<SecretField\n\s*id="secret-\{promptId\}"/);
  });

  it("drops the line when the focus leaves the field, before the form hears of the blur (ruled 2026-12-12)", () => {
    expect(s).toMatch(/onblur=\{\(e\) => \{ charsRefused = false; onblur\?\.\(e\); \}\}/);
    // And at an accepted edit, through the gate's own hook.
    expect(s).toMatch(/edited: \(\) => \{ charsRefused = false; \},/);
  });

  it("draws no line as the page is drawn, and a password field for every kind", () => {
    for (const props of [{ numeric: true }, { text: true }, { peek: true, shown: true }, { reserve: true, rule: "Up to 8 characters." }]) {
      const html = render(SecretField, { props: { id: "f", label: "Secret", value: "", ...props } }).body;
      expect(html).not.toContain(secretFieldCopy.charsRefused);
      expect(html).not.toMatch(/f-chars/);
      expect(html).toMatch(/<input[^>]*type="password"/);
    }
  });
});

describe("each send decides again", () => {
  it("SecretInput sends no secret that holds a refused character: the press, the merged card and the prompt an accepted PIN brought", () => {
    const s = src("SecretInput");
    expect(s).toMatch(/import \{ refusedIn \} from "\.\.\/lib\/secretChars";/);
    expect(s).toMatch(/if \(refusedIn\(value\)\) return;\n\s*if \(!autoSendable\(kind, value, choose\)\) \{/);
    expect(s).toMatch(/if \(refusedIn\(pinValue\) \|\| refusedIn\(value\)\) return;\n\s*if \(pinProblem \|\| problem\) return;\n\s*submitSecret\("pin", promptId, pinValue\);/);
    expect(s).toMatch(/if \(refusedIn\(value\) \|\| refusedIn\(confirm\)\) return;\n\s*const v = [^\n]*\n\s*peekOn\("sent"\);\n\s*submitSecret\(kind, promptId, v\);/);
    expect(s.match(/submitSecret\(/g)?.length).toBe(3);
  });

  it("FirstWayIn hands the dialog no password that holds one", () => {
    const s = src("FirstWayIn");
    expect(s).toMatch(/export function take\(\): Begin \| null \{\n(?:\s*\/\/.*\n)*\s*if \(refusedIn\(password\) \|\| refusedIn\(again\)\) return null;\n\s*const b = begin\(/);
  });
});
