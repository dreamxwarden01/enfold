// The repair after the review panel of the plain-words build (2026-12-04):
// each finding fixed is pinned here where the ruled-words tests did not
// reach it, so that it cannot come back unseen.
import { describe, expect, it } from "vitest";
import KeysPage from "./KeysPage.svelte";
import { R, Y1, html, openSource, setStore, surfaces } from "./plainwords.kit";
import { ceremonyCopy, dialogCopy, importCopy, vaultCopy } from "../lib/strings";

const all = surfaces();
const state = (surface: string, name: string) => {
  const s = all.find((x) => x.surface === surface && x.state === name);
  if (!s) throw new Error(`no state: ${surface} / ${name}`);
  return s;
};

describe("Turn on and Change on a vault of recovery keys alone (truth, M1 and M2)", () => {
  for (const [surface, mode] of [["password-on", "on"], ["password-change", "change"]] as const) {
    const s = state(surface, "a vault of recovery keys alone");
    const body = mode === "on" ? dialogCopy.passwordOn : dialogCopy.passwordChange;
    it(`${surface}: the body's first sentence alone, no earlier copy with a YubiKey`, () => {
      expect(s.rendered).toContain(body.bodyAlone);
      expect(s.rendered).not.toContain(body.bodyNow);
      expect(s.rendered).not.toMatch(/Earlier copies still open/);
    });
    it(`${surface}: the cautious line names no step its end does not`, () => {
      expect(s.rendered).toContain(dialogCopy.rekeyLine.alone);
      expect(s.rendered).not.toMatch(/Re-keys the vault\. Then/);
    });
  }
  it("keeps the ruled body and line beside a YubiKey", () => {
    const s = state("password-on", "1 recovery key");
    expect(s.rendered).toContain(dialogCopy.passwordOn.bodyNow);
    expect(s.rendered).toContain("Re-keys the vault. Then replace the recovery key.");
  });
});

describe("Replace this vault with a backup of another vault (truth, M3)", () => {
  it("says none of this vault's archives are in it, in both places the vault stays", () => {
    expect(importCopy.noneInBackup("Personal vault")).toBe("None of Personal vault's archives are in this backup; they stay in Personal vault, kept in Enfold's folder.");
    expect(importCopy.noneInBackupThere("Personal vault")).toBe("None of Personal vault's archives are in this backup; they stay in Personal vault, left where it is.");
  });
  it("is picked by FileInfo.vaultMatches in the dialog's one bar", () => {
    const src = openSource("ImportDialog");
    expect(src).toContain("? info.vaultMatches");
    expect(src).toContain("(leftThere ? importCopy.noneInBackupThere : importCopy.noneInBackup)(name)");
  });
});

describe("the Vault page's rule line stands only where it is true (truth, m2)", () => {
  it("is drawn on a vault of 2 unlock methods or more", () => {
    setStore({ slots: R(2), on: false, st: { setupNeeded: true } });
    expect(html(KeysPage, {})).toContain(vaultCopy.rule);
    setStore({ slots: [Y1, ...R(1)], on: false });
    expect(html(KeysPage, {})).toContain(vaultCopy.rule);
  });
  it("is not drawn on a vault never set up, with its recovery key alone", () => {
    setStore({ slots: R(1), on: false, st: { setupNeeded: true } });
    const page = html(KeysPage, {});
    expect(page).not.toContain(vaultCopy.rule);
    expect(page).toContain(vaultCopy.setupLine(1));
  });
});

describe("the held follow-up on the Vault page speaks the Done view's Next words (words m1)", () => {
  it("draws ceremonyCopy.nextLine, the old sentence only for a key it lacks", () => {
    const src = openSource("KeysPage");
    expect(src).toContain('<span class="grow">{ceremonyCopy.nextLine[hf.f.key] ?? hf.f.text}</span>');
    expect(src).not.toContain('<span class="grow">{hf.f.text}</span>');
    // Every key followUp can hold has its Next line, so the fallback is never drawn.
    for (const k of Object.keys(ceremonyCopy.followUp).filter((x) => x !== "retryFirst")) expect(ceremonyCopy.nextLine[k], k).toMatch(/^Next: /);
  });
});

describe("no Done view draws the proof order (words m3)", () => {
  it("draws the enrolment's halves while it runs, never at its Done", () => {
    expect(openSource("CeremonyPanel")).toContain("const lineShown = $derived(twoHalves(c.kind) && c.step !== CeremonyStep.StepDone);");
    for (const s of all.filter((x) => x.surface === "cer-done-switch")) {
      for (const h of ceremonyCopy.halves) expect(s.rendered, s.state).not.toContain(h);
    }
  });
});

describe("the first unlock method's cards carry no recovery-key caption (words m2)", () => {
  it("draws no fixed line under the cards; the Next line says the recovery key", () => {
    const src = openSource("FirstWayIn");
    expect(src).not.toContain("fixedLine");
    expect(src).not.toContain('class="fixed"');
    expect(src).toContain('<p class="next" aria-live="polite">{next}</p>');
  });
});
