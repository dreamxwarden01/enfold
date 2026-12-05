// The review panel's control lens on the 'i' (the plain-words ruling,
// 2026-11-29, its affordance; the owner's glyph, 2026-11-30), read as
// source: where an 'i' may stand and how many. The geometry itself was
// measured in headless Edge at 100, 125 and 150 %; this pins the
// placements that measurement found, so that a later change cannot add a
// third 'i' to a dialog or put one on a step the ruling keeps clear.
import { describe, expect, it } from "vitest";

// Every component's source, as the other source-reading tests take it.
const sources = import.meta.glob("./*.svelte", { query: "?raw", import: "default", eager: true }) as Record<string, string>;
const all: string[] = Object.keys(sources).map((f) => f.slice(2));
const read = (name: string): string => {
  const hit = sources[`./${name}`];
  if (hit === undefined) throw new Error(`not read: ${name}`);
  return hit;
};
const tips = (src: string): string[] => src.match(/<InfoTip\b[^>]*\/>/g) ?? [];

describe("the 'i', where it stands", () => {
  it("stands in exactly the files the ruling places it in", () => {
    const users = all.filter((f) => f !== "InfoTip.svelte" && tips(read(f)).length > 0).sort();
    expect(users).toEqual(["BackupChoice.svelte", "KeysPage.svelte", "RekeyQuestion.svelte", "ReplaceDialog.svelte"]);
  });

  it("never stands on the lock screen, the ceremony's steps, a reveal or the first way in", () => {
    for (const f of ["Lock.svelte", "CeremonyPanel.svelte", "RecoveryReveal.svelte", "FirstWayIn.svelte", "ImportDialog.svelte"]) {
      expect(read(f)).not.toMatch(/InfoTip/);
    }
  });

  it("is at most 1 per control: one in the question, one beside the tick, one in a body", () => {
    expect(tips(read("RekeyQuestion.svelte"))).toHaveLength(1);
    expect(tips(read("BackupChoice.svelte"))).toHaveLength(1);
    expect(tips(read("ReplaceDialog.svelte"))).toHaveLength(1);
  });

  it("keeps the tick's 'i' off Replace recovery keys?, whose body already has one (2 at most)", () => {
    expect(read("BackupChoice.svelte")).toMatch(/\{#if act !== "replace"\}<InfoTip /);
  });

  it("gives the section head its own line height and every other placement the body's", () => {
    const page = tips(read("KeysPage.svelte"));
    expect(page).toHaveLength(3);
    expect(page.filter((t) => /line=\{22\}/.test(t))).toEqual([expect.stringContaining("vaultCopy.backupsInfo")]);
    for (const f of ["RekeyQuestion.svelte", "BackupChoice.svelte", "ReplaceDialog.svelte"]) {
      for (const t of tips(read(f))) expect(t).not.toMatch(/line=/);
    }
  });

  it("never shares an element with a secret's field", () => {
    for (const f of all.filter((x) => x !== "InfoTip.svelte")) {
      const src = read(f);
      for (const line of src.split(/\r?\n/)) {
        if (/<InfoTip\b/.test(line)) expect(line).not.toMatch(/type="password"|SecretField|PinField|inputmode="numeric"/i);
      }
    }
  });
});
