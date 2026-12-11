// The lock screen's line after a creation (ruled 2026-12-10, from the
// owner's window). It shows only where a creation ended with the vault
// never opened: at rest, the vault locked, the outcome a create's. The
// store keeps no outcome while the vault is unlocked (lib/outcome
// outcomeAfter; state.test.ts holds the orders, the core's among them),
// so a creation that opened says nothing at its first lock. This pins
// the wiring: the line is drawn in one place, the rest view's outcome
// bar, and its first-run twin (a reopen after the install that failed)
// keeps its own sentence in the first-run view.
import { describe, expect, it } from "vitest";
import { lockCopy } from "../lib/strings";

const sources = import.meta.glob("./*.svelte", { query: "?raw", import: "default", eager: true }) as Record<string, string>;
const src = (name: string) => sources[`./${name}.svelte`].replace(/\r\n/g, "\n");

describe("the line after a creation", () => {
  it("reads without 'on its own', since only a vault never opened reaches it", () => {
    expect(lockCopy.created).toBe("Vault created. Unlock it with the unlock method you chose.");
    expect(lockCopy.created).not.toMatch(/on its own/);
  });

  it("is drawn once, in the rest view's outcome bar, under a create's outcome, and nowhere else", () => {
    const users = Object.keys(sources).filter((k) => /lockCopy\.created\b(?!Unopened)/.test(sources[k]));
    expect(users).toEqual(["./Lock.svelte"]);
    const s = src("Lock");
    expect(s.match(/\{lockCopy\.created\}/g)?.length).toBe(1);
    const rest = s.indexOf('{:else if shown === "rest"}');
    const at = s.indexOf("{lockCopy.created}");
    expect(rest).toBeGreaterThan(0);
    expect(at).toBeGreaterThan(rest);
    // Within the rest view: no other view begins between the two.
    expect(s.slice(rest + 1, at)).not.toMatch(/\{:else if shown === "/);
    expect(s.slice(0, at)).toMatch(/\{:else if outcome\?\.kind === "create"\}\n(?:\s*<!--[\s\S]*?-->\n)?\s*<div class="bar accent"><svg class="i"><use href="#i-check" \/><\/svg><span>$/);
  });

  it("keeps the first-run view's own sentence for a reopen that failed after the install", () => {
    const s = src("Lock");
    expect(s.match(/\{lockCopy\.createdUnopened\}/g)?.length).toBe(1);
    const first = s.indexOf('{#if shown === "firstrun"}');
    const rest = s.indexOf('{:else if shown === "rest"}');
    const at = s.indexOf("{lockCopy.createdUnopened}");
    expect(at).toBeGreaterThan(first);
    expect(at).toBeLessThan(rest);
  });
});
