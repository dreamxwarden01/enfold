// The owner's rulings of 2026-11-29 on the Vault page, read as source: an
// unlock method's Rename…, the optional recovery key's name at Add, Add's
// first entry, the recovery-key switch on every act and the lock screen's
// list of key IDs. No component is mounted in a
// test here: the rules are lib/rekey.ts's (renameGreyed, renameAsked,
// renamePlaceholder, renameNoSwitch, recoveryNoteOf), lib/lockscreen.ts's
// (offersRecoverySwitch, addOpensOn) and lib/foot.ts's (renamedLine),
// tested there, so this pins the wiring those tests cannot see. The
// precedent is rekey.components.test.ts.
import { describe, expect, it } from "vitest";

// app.css is not read: the test runner hands a stylesheet over empty,
// whatever the query, so the cards' fade is measured in Edge instead (the
// builder's notes, 2026-11-29: opacity 0 to 1, linear, 160 ms in and 220 ms
// out after the page's repair).
const sources = import.meta.glob(["./RenameMethodDialog.svelte", "./KeysPage.svelte", "./CeremonyPanel.svelte", "./Lock.svelte", "./MergeDialog.svelte", "./RecoveryInput.svelte"], {
  query: "?raw",
  import: "default",
  eager: true,
}) as Record<string, string>;

function src(name: string): string {
  const hit = Object.entries(sources).find(([f]) => f.endsWith(`/${name}`));
  if (!hit) throw new Error(`not read: ${name}`);
  return hit[1].replace(/\r\n/g, "\n");
}

// The markup alone: no script, no style, no comment.
function markup(name: string): string {
  return src(name)
    .replace(/<script[\s\S]*?<\/script>/g, "")
    .replace(/<style[\s\S]*?<\/style>/g, "")
    .replace(/<!--[\s\S]*?-->/g, "");
}

// A CSS rule's body in a component's style block, by its selector.
function rule(css: string, selector: string): string {
  const at = css.indexOf(`  ${selector} {`);
  if (at < 0) return "";
  return css.slice(at, css.indexOf("}", at) + 1);
}

describe("an unlock method's Rename…, read as source", () => {
  it("reads every file it pins", () => {
    expect(Object.keys(sources)).toHaveLength(6);
  });

  it("is a form whose field opens holding the name, all of it selected, bounded as every label is", () => {
    const m = markup("RenameMethodDialog.svelte");
    expect(m).toMatch(/<Dialog title=\{dialogCopy\.renameMethod\.title\(card\.label\)\} names=\{\[card\.label\]\} \{onclose\} onsubmit=\{submit\} select=\{\(v\) => \[0, v\.length\]\}>/);
    expect(src("RenameMethodDialog.svelte")).toContain("let value = $state(card.label);");
    expect(m).toContain('<input id="rm-name" class="input" bind:this={field} bind:value maxlength="120" placeholder={renamePlaceholder(card.type)} use:fieldMenu />');
  });

  it("restores the default by emptying the field, and greys Rename by the tested rule", () => {
    const s = src("RenameMethodDialog.svelte");
    const m = markup("RenameMethodDialog.svelte");
    expect(m).toContain('<button type="button" class="btn sm" disabled={value === ""} onclick={restore}>{dialogCopy.renameMethod.restore}</button>');
    expect(s).toMatch(/function restore\(\) \{\s*value = "";/);
    expect(s).toContain("const greyed = $derived(renameGreyed(value, card));");
    expect(m).toContain('<button type="submit" class="btn accent" disabled={greyed}>{dialogCopy.renameMethod.primary}</button>');
    // The press sends the trimmed name, and only while Rename is live.
    expect(s).toMatch(/function submit\(\) \{\s*if \(greyed\) return;\s*onrename\(renameAsked\(value\)\);/);
  });

  it("stands on a YubiKey's and a recovery key's card before Remove…, and begins the act from the form", () => {
    const k = src("KeysPage.svelte");
    const m = markup("KeysPage.svelte");
    const acts = m.slice(m.indexOf('<div class="slot-acts">'), m.indexOf("</div>", m.indexOf('<div class="slot-acts">')));
    expect(acts).toContain("{#if renameShown(m)}");
    expect(acts.indexOf("{commandCopy.rename}")).toBeGreaterThan(0);
    expect(acts.indexOf("{commandCopy.rename}")).toBeLessThan(acts.indexOf("{commandCopy.removeUnlockMethod}"));
    expect(acts).toContain('<button type="button" class="btn sm" disabled={!unlocked || tampered} title={greyed} onclick={() => (renamingMethod = m)}>{commandCopy.rename}</button>');
    expect(m).toContain("<RenameMethodDialog {card} onclose={() => (renamingMethod = null)} onrename={(label) => startRename(card, label)} />");
    expect(k).toContain("void begin(() => Keys.BeginRename(id, label), false, renameNoSwitch(card, label) ? null : undefined);");
    // Its card is held while the form stands.
    expect(m).toContain("renamingMethod?.recipientId === m.recipientId");
  });

  it("titles its ceremony with the name the method had, and ends quietly with the foot's line", () => {
    const k = src("KeysPage.svelte");
    expect(k).toContain("renameFrom = card.label;");
    expect(markup("KeysPage.svelte")).toContain('names={shownC.kind === "rename" ? [renameFrom] : []}');
    expect(k).toMatch(/ended\.kind !== "rename" \|\| ended\.step !== CeremonyStep\.StepDone \|\| ended\.retireError\) return;\s*const name = ended\.slotLabel;\s*closeCeremony\(\);\s*if \(name\) store\.showDone\(renamedLine\(name\)\);/);
  });

  it("names the one YubiKey a default rename waits for", () => {
    expect(src("CeremonyPanel.svelte")).toContain('const hardwareLabels = $derived(c.kind === "rename" && c.insertLabel ? [c.insertLabel] : provers.map((s) => s.label));');
  });
});

describe("Add an unlock method… (ruled 2026-11-29), read as source", () => {
  it("asks a recovery key's name as a YubiKey's, optional, with the default as its placeholder", () => {
    const m = markup("KeysPage.svelte");
    expect(m).toContain('<span class="hint">{dialogCopy.addUnlockMethod.optional}</span>');
    expect(m).toContain('placeholder={addKind === "token" ? dialogCopy.addUnlockMethod.keyPlaceholder : dialogCopy.addUnlockMethod.recoveryPlaceholder}');
    expect(m).not.toContain("needName");
    expect(m).not.toContain("nameRecoveryHint");
  });

  it("never greys its primary for an empty name, and sends the name trimmed", () => {
    const m = markup("KeysPage.svelte");
    const primary = m.split("\n").find((l) => l.includes("{dialogCopy.addUnlockMethod.primary}</button>")) ?? "";
    expect(primary).not.toBe("");
    expect(primary).not.toContain("disabled");
    expect(primary).toContain("addLabel.trim()");
  });
});

describe("the recovery-key switch on every act (ruled 2026-11-29), read as source", () => {
  it("keeps every act begun again inside asRecoveryProof, and hands the panel the switch whenever one is kept", () => {
    const k = src("KeysPage.svelte");
    expect(k).toContain("const viaRecovery = recovery === undefined ? () => begin(() => asRecoveryProof(run), true, null) : recovery;");
    expect(k).toContain("again = () => begin(run, true, viaRecovery);");
    expect(markup("KeysPage.svelte")).toContain("onrecovery={toRecovery ? () => void switchToRecovery() : undefined}");
    // No list of kinds decides it on the page: the panel asks the tested rule.
    expect(k).not.toContain('shownC.kind === "enroll" || shownC.kind === "toToken"');
    expect(src("CeremonyPanel.svelte")).toContain("offersRecoverySwitch(c, store.lastAct, store.slots, second)");
  });

  it("keeps no recovery proof for Show recovery key…, a showing being a protector's (DESIGN §5)", () => {
    expect(markup("KeysPage.svelte")).toContain("void begin(() => Keys.RevealRecoveryKey(id), false, null);");
  });

  it("gives the records import's proof the switch, begun again inside asRecoveryProof and taken once", () => {
    const g = src("MergeDialog.svelte");
    expect(g).toContain("await (byRecovery ? asRecoveryProof(() => Vault.InspectRecords(path)) : Vault.InspectRecords(path));");
    expect(markup("MergeDialog.svelte")).toContain("onrecovery={byRecovery ? undefined : () => void switchToRecovery()}");
    // The cancelled ceremony is held until the new one's first event, as on the Vault page.
    expect(g).toContain("const shownC = $derived(cer ?? held);");
    expect(markup("MergeDialog.svelte")).toContain("<CeremonyPanel c={shownC}");
  });
});

describe("RecoveryInput after the lock screen's own ID list (2026-11-29)", () => {
  it("draws no list of recovery keys and takes none", () => {
    const r = src("RecoveryInput.svelte");
    expect(r).not.toMatch(/keylist|RecoverySlotLine|recoveryWords|slots/);
  });
});

describe("the lock screen's recovery step (ruled 2026-11-29), read as source", () => {
  it("lists the vault's recovery keys by ID alone, as a list, each ID one unbroken run", () => {
    const m = markup("Lock.svelte");
    expect(m).toContain('<ul class="rk-ids" aria-label={lockCopy.recoveryIdsLabel}>');
    expect(m).toContain("{#each recoveryIds as id, i (i)}<li>{id}</li>{/each}");
    const s = src("Lock.svelte");
    expect(s).toContain('store.slots.filter((s) => s.type === "recovery" && !!s.recoveryId).map((s) => s.recoveryId ?? "")');
    // No date and no name beside them, and RecoveryInput draws no list of its own here.
    const at = m.indexOf('<ul class="rk-ids"');
    const list = m.slice(m.indexOf(">", at) + 1, m.indexOf("</ul>", at));
    expect(list).not.toMatch(/createdAt|label|recoveryWords|date\(/);
    expect(m).not.toContain("slots={recoverySlots}");
    const css = src("Lock.svelte");
    expect(rule(css, ".rk-ids")).toContain("flex-wrap: wrap;");
    expect(rule(css, ".rk-ids li")).toContain("white-space: nowrap;");
    expect(rule(css, ".rk-ids li")).toContain("font-family: var(--font-mono);");
  });
});
