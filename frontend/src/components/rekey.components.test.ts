// The components of the acts that may re-key the vault (ruled 2026-10-27;
// docs/research/vmk-rotation.md 3.1-3.4, 3.6, 3.8), read as source. No
// component is mounted in a test here (the decisions are lib/rekey.ts's,
// lib/lockscreen.ts's and lib/reveal.ts's, tested there), so these pin the
// wiring those tests cannot see: which dialogs are forms and what they open
// on, which bound calls carry the answer and the backup's file, that every
// act is recorded for its end's next step, that the panel asks the tested
// predicates rather than lists of its own, and that no new component says
// on screen what strings.ts does not. The precedent is fieldmenu.test.ts
// and infobar.test.ts, which read components the same way.
import { describe, expect, it } from "vitest";

const sources = import.meta.glob(
  [
    "./KeysPage.svelte",
    "./EntangledDialog.svelte",
    "./ReplaceDialog.svelte",
    "./RekeyQuestion.svelte",
    "./BackupChoice.svelte",
    "./CeremonyPanel.svelte",
    "./RecoveryReveal.svelte",
    "./Dialog.svelte",
    "./Lock.svelte",
    "./ImportDialog.svelte",
    "./SwitchDialog.svelte",
  ],
  { query: "?raw", import: "default", eager: true },
) as Record<string, string>;

function src(name: string): string {
  const hit = Object.entries(sources).find(([f]) => f.endsWith(`/${name}.svelte`));
  if (!hit) throw new Error(`not read: ${name}`);
  // One line ending, so a pattern that spans lines matches in a CRLF file.
  return hit[1].replace(/\r\n/g, "\n");
}

// The markup alone: no script, no style, no comment, so a test of what is
// drawn reads only what is drawn.
function markup(name: string): string {
  return src(name)
    .replace(/<script[\s\S]*?<\/script>/g, "")
    .replace(/<style[\s\S]*?<\/style>/g, "")
    .replace(/<!--[\s\S]*?-->/g, "");
}

// The opening tag that contains a marker, whole.
function tagWith(s: string, marker: string): string {
  const at = s.indexOf(marker);
  if (at < 0) return "";
  const from = s.lastIndexOf("<", at);
  return s.slice(from, s.indexOf(">", at) + 1);
}

describe("the dialogs that may re-key, read as source", () => {
  it("reads every component it pins", () => {
    expect(Object.keys(sources)).toHaveLength(11);
  });

  it("asks the fact in a fieldset marked as the question, the re-keying answer first and each answer's second line drawn", () => {
    const q = markup("RekeyQuestion");
    expect(q).toMatch(/<fieldset[^>]*data-question/);
    expect(q).toContain("<legend");
    const radios = q.match(/<input type="radio"[^>]*>/g) ?? [];
    expect(radios.map((r) => r.match(/value="(\w+)"/)?.[1])).toEqual(["rekey", "keep"]);
    for (const r of radios) expect(r).toContain("bind:group={answer}");
    // The cautious answer's line is the form's (cautiousLineOf, rule 3).
    expect(q).toContain("<small>{line}</small>");
    expect(q).toContain("dialogCopy.rekeyQuestion.keeps");
  });

  it("opens a form with no field on the checked answer of its question, and only then on its submit", () => {
    const d = src("Dialog");
    expect(d).toContain(`'fieldset input[type="radio"]:checked:not([disabled])'`);
    expect(d).toContain("(answer ?? act ?? box).focus()");
  });

  it("makes the removal, the change, turning on and the replacement forms whose primary is the submit", () => {
    const k = markup("KeysPage");
    expect(k).toMatch(/<Dialog title=\{dialogCopy\.removeUnlockMethod\.title\([^\n]*onsubmit=\{\(\) => void doRemove\(\)\}>/);
    expect(k).toMatch(/<button type="submit" class="btn danger-fill">\{primaryOf\("remove"/);
    const e = markup("EntangledDialog");
    expect(tagWith(e, "<Dialog")).toContain("onsubmit={asks ? go : undefined}");
    expect(e).toMatch(/<button type="submit" class="btn accent">\{primary\}/);
    const r = markup("ReplaceDialog");
    expect(tagWith(r, "<Dialog")).toContain("onsubmit={go}");
    expect(r).toMatch(/<button type="submit" class="btn accent">\{primaryOf\("replace"/);
  });

  it("keeps turning the password off a standard button that asks nothing", () => {
    const e = markup("EntangledDialog");
    expect(e).toContain('<button type="button" class="btn" onclick={go}>{primary}</button>');
    expect(src("EntangledDialog")).toContain('Keys.SetEntangled(false, false, "")');
  });

  it("names each primary by what the press does, never by the words the design removed", () => {
    for (const name of ["KeysPage", "EntangledDialog", "ReplaceDialog"]) {
      const s = src(name);
      expect(s, name).toContain("primaryOf(");
      expect(s, name).not.toContain("removeUnlockMethod.primary");
      expect(s, name).not.toContain("primaryWithBackup");
      expect(s, name).not.toContain("backupFirst");
    }
  });

  it("begins every act with its answer and the file its backup goes to", () => {
    const k = src("KeysPage");
    expect(k).toContain("Keys.RemoveSlot(id, rekey, b)");
    expect(k).toContain("Keys.RotateNow(b)");
    expect(k).toContain("Keys.ExportBackup(b)");
    expect(k).toContain("Keys.BeginEnroll(kind, label, false)");
    expect(k).toContain("Keys.BeginEnroll(kind, label, true)");
    const e = src("EntangledDialog");
    expect(e).toContain("Keys.SetEntangled(true, rekey, b)");
    expect(e).toContain("Keys.ChangeEntangledPassword(rekey, b)");
    expect(src("ReplaceDialog")).toContain("Keys.ReplaceRecoveryKeys(b)");
    // The re-key that never re-keyed (the export, then RotateNow refused
    // while the export's ceremony ran) is gone with the function.
    expect(k).not.toMatch(/async function rekey\(/);
  });

  it("asks the Save dialog for the backup's file before anything begins, and begins nothing when it is cancelled", () => {
    for (const [name, pick] of [["KeysPage", "pickBackup()"], ["EntangledDialog", "pick()"], ["ReplaceDialog", "pick()"]] as const) {
      const s = src(name);
      const n = s.split(`path = await ${pick};`).length - 1;
      expect(n, name).toBeGreaterThan(0);
      expect(s.split("if (!path) return").length - 1, name).toBe(n);
    }
  });

  it("records every act the page begins for its end's next step, and an act with none as none", () => {
    const k = src("KeysPage");
    expect(k).toContain('store.noteAct({ act: "remove", type: target.type, rekey, fromFollow: false })');
    expect(k).toContain('store.noteAct({ act: "rotate", rekey: true, fromFollow: false })');
    expect(k).toContain('store.noteAct({ act: "enroll", type: kind, fromFollow })');
    // An export, a reveal and a rename have no next step.
    expect(k.split("store.noteAct(null)").length - 1).toBe(3);
    expect(k).toContain("store.noteRecoverySwitch()");
    const e = src("EntangledDialog");
    expect(e).toContain('store.noteAct({ act: m === "on" ? "on" : "password", rekey, fromFollow })');
    expect(e).toContain("store.noteAct(null)");
    expect(src("ReplaceDialog")).toContain('store.noteAct({ act: "replace", rekey: true, fromFollow })');
  });

  it("draws the panel by the tested predicates, never by lists or lookups of its own", () => {
    const c = src("CeremonyPanel");
    for (const f of ["provesFirst(c.kind)", "choosesVaultPassword(c.kind)", "doneTitleOf(c)", "phaseLeadOf(c)", "recoveryNoteOf(c, store.lastAct, recoveryKeys, provers.length)", "failedNotes(c)", "offersRecoverySwitch(c, store.lastAct, store.slots, second)", "endsWithMore(c,"]) {
      expect(c, f).toContain(f);
    }
    expect(c).not.toContain('c.kind === "entangle"');
    expect(c).not.toContain("ceremonyCopy.doneTitle[");
    expect(c).not.toContain("recoveryNote[c.kind]");
    expect(c).not.toMatch(/\]\.includes\(c\.kind\)/);
  });

  it("answers the replacement's prompts through the one mailbox, and keep mode is not closed by Escape", () => {
    expect(src("CeremonyPanel")).toContain('submitSecret("confirm", c.promptId, "")');
    const r = src("RecoveryReveal");
    expect(r).toContain('submitSecret("kept", keep.promptId, "")');
    expect(r).toContain("keepBand(");
    expect(markup("RecoveryReveal")).toContain("onclose={() => {}}");
  });

  it("mounts keep mode in the act's dialog's place at StepKeepKey, one key after another", () => {
    const k = markup("KeysPage");
    expect(k).toContain("c.step === CeremonyStep.StepKeepKey");
    expect(k).toMatch(/\{#key c\.slotLabel\}\s*<RecoveryReveal[^>]*keep=\{/);
  });

  // The ready line's minutes are the ones the session runs on: the
  // settings answer the vault's minutes as stored, which the core replaces
  // with the default when out of range (settings.go timeouts), so an
  // imported vault that stores 60 would be promised 60 and locked after 10.
  it("hands the replacement the idle time the session runs on, never the setting as stored", () => {
    // The whole element, to its self-closing end: its onclose's arrow holds
    // a ">", where tagWith would stop.
    const tag = markup("KeysPage").match(/<ReplaceDialog\b[^\n]*?\/>/)?.[0] ?? "";
    expect(tag).toContain("onclose=");
    expect(tag).toContain("minutes={replaceMinutes(st)}");
    expect(tag).not.toContain("idleMinutes");
  });

  it("titles the ceremony dialog by its kind, a replacement by its count", () => {
    const k = src("KeysPage");
    expect(k).toContain("ceremonyTitleOf(shownC, recoveryKeys, renameFrom)");
    expect(k).not.toContain("vaultCopy.ceremonyTitle[");
  });

  it("greys Replace recovery keys… and a YubiKey's Remove… with what to do as the title", () => {
    const k = markup("KeysPage");
    expect(k).toContain("disabled={!!replaceWhy} title={replaceWhy}");
    expect(src("KeysPage")).toContain("removeRule(s.type, otherRecovery(s))");
  });

  it("greys Finish setting up… on a vault whose password is on, says why under the title, and gives the accent and the focus to the recovery key", () => {
    const l = markup("Lock");
    expect(src("Lock")).toContain("finishGreyed(st)");
    // The caption says what the greyed button's title says, never the
    // setup line that asks for the method the button cannot add.
    expect(l).toContain('<div class="cap">{setupNeeded ? (finishWhy ?? lockCopy.setupLine) :');
    expect(l).toMatch(/\{:else if setupNeeded && finishWhy\}\s*<button type="button" class="btn wide" disabled title=\{finishWhy\}>/);
    expect(l).toMatch(/<button type="button" class="btn accent wide" onclick=\{\(\) => begin\("recovery"\)\} use:takeFocus>\{lockCopy\.unlockWithRecovery\}/);
  });

  it("draws the backup's tick only where a backup can be made, and the line that says why in its place", () => {
    const b = markup("BackupChoice");
    // The tick, its 'i' after the label and never inside it (the plain-words
    // ruling, 2026-11-29; none on the replacement's, whose body has one), and
    // the last backup as its hint.
    expect(b).toMatch(/\{#if possible\}\s*<div class="backup-tick">\s*<div class="tick-line">\s*<label class="check"><input type="checkbox" bind:checked=\{ticked\} \/>\{dialogCopy\.backupAfter\.tick\}<\/label>\s*\{#if act !== "replace"\}<InfoTip name=\{dialogCopy\.backupInfoName\} text=\{dialogCopy\.backupInfo\} \/>\{\/if\}\s*<\/div>\s*<p class="hint">\{hint\}<\/p>/);
    expect(b).toMatch(/\{:else\}\s*<p>\{dialogCopy\.backupAfter\.none\}<\/p>/);
    expect(src("BackupChoice")).toContain("can && backupTicked(");
    // Set once as the dialog opens, never moved by the answer (ruled 2026-11-07).
    expect(src("BackupChoice")).toContain("if (!opened || !can) ticked =");
  });

  it("says the import's one bar, its re-key sentence only when the file predates one, and the leftover as the tick's hint", () => {
    const i = src("ImportDialog");
    expect(i).toContain("const rekeyed = info.rekeyed ? (isBackup ? importCopy.predatesRekey : importCopy.predatesRekeyVault) : \"\";");
    expect(markup("ImportDialog")).toContain("{#if st.retireOwed}<p class=\"hint\">{importCopy.owesHint(st.displayName)}</p>{/if}");
    expect(markup("ImportDialog").match(/<div class="bar attention">/g)).toHaveLength(2);
  });

  // The final shoot's two fixes (at a 1086 x 694 window): a refusal
  // of the Vault page's own press brings its bar into view, and the import
  // dialog says its confirmation before its cards, in the medium box, and
  // brings the cards into view when its press marks them.
  it("brings the page's refusal into view, and the import's confirmation above its cards", () => {
    expect(src("KeysPage")).toMatch(/function fail\(e: unknown\) \{\s*store\.notice\(codeText\(errorOf\(e\)\.code\), "error"\);\s*slot\?\.reveal\(\);/);
    expect(markup("KeysPage")).toContain("<NoticeSlot flow bind:this={slot}>");
    const i = markup("ImportDialog");
    expect(i).toContain("doImport())} anchored medium>");
    const tick = i.indexOf('<label class="check"><input type="checkbox" bind:checked={confirm} />');
    expect(i.indexOf("<span>{bar}</span>")).toBeGreaterThan(0);
    expect(tick).toBeGreaterThan(i.indexOf("<span>{bar}</span>"));
    expect(i.indexOf("<FirstWayIn ")).toBeGreaterThan(tick);
    expect(i.indexOf('<select id="im-method"')).toBeGreaterThan(tick);
    expect(src("ImportDialog")).toMatch(/if \(!way\) \{[^}]*first\?\.reveal\(\);\s*return;\s*\}/);
  });

  // The add flow, polished (ruled 2026-11-06, R2-R6).
  it("draws the recovery-key switch where the tested rule puts it, a standard button with the recovery key's glyph", () => {
    const c = src("CeremonyPanel");
    expect(c).toMatch(/recoverySwitchAt\(\{\s*offered: switchOn,/);
    expect(c).toContain('recovery: switchAt === "foot"');
    // The password prompt the merged form answers by itself draws no switch (R9).
    expect(c).toContain('sends: form.send === "password",');
    // A blocked PIN's bar says the way out by the same rule as the foot (R8).
    expect(markup("CeremonyPanel")).toContain('<div class="bar danger"><svg class="i"><use href="#i-error" /></svg><span>{blockedMeansOf(switchAt)}</span></div>');
    expect(c).not.toContain("ceremonyCopy.blockedMeansWayOut");
    const m = markup("CeremonyPanel");
    // One button, rendered on the insert view and under the PIN's form.
    expect(m.match(/\{@render switchButton\(\)\}/g)).toHaveLength(2);
    expect(m.match(/\{#if switchAt === "under"\}\{@render switchButton\(\)\}\{\/if\}/g)).toHaveLength(2);
    const b = m.match(/<button type="button" class="btn start switch" onclick=\{recovery\}><svg class="i"><use href="#i-recovery" \/><\/svg>\{lockCopy\.useRecoveryInstead\}<\/button>/);
    expect(b).not.toBeNull();
    expect(m).not.toMatch(/class="btn subtle[^"]*"[^>]*onclick=\{recovery\}/);
    // The last try's bar carries the small one, and its sentence names the way out.
    expect(m).toMatch(/\{switchAt === "bar" \? ceremonyCopy\.lastTryWayOut : ceremonyCopy\.lastTryHere\}<\/span>\s*\{#if switchAt === "bar"\}<button type="button" class="btn sm" onclick=\{recovery\}>\{lockCopy\.useRecoveryKey\}<\/button>\{\/if\}/);
    // Each view's switch is its last thing: after the Smart Card line, after the form.
    const insert = m.slice(m.indexOf('{#if shown === "insert"}'), m.indexOf('{:else if shown === "swap"}'));
    expect(insert.indexOf("@render switchButton")).toBeGreaterThan(insert.indexOf('class="infoline"'));
    const secret = m.slice(m.indexOf('{:else if shown === "secret"}'), m.indexOf('{:else if shown === "recovery"}'));
    expect(secret.trimEnd().endsWith('{#if switchAt === "under"}{@render switchButton()}{/if}')).toBe(true);
  });

  it("asks the second half's PIN alone under its own lead, and words the swap by the core's note", () => {
    const c = src("CeremonyPanel");
    expect(c).toContain("mergesPassword({ entangled: !!store.status?.entangled, way, choose: c.choose, second })");
    expect(markup("CeremonyPanel")).toContain("{second ? ceremonyCopy.pinNew : lockCopy.pinLead}");
    expect(c).toContain("swapWordsOf(c)");
    expect(markup("CeremonyPanel")).toContain('<div class="lead"><h3 class="t-section">{swapWords.lead}</h3><div class="cap">{swapWords.line}</div></div>');
    expect(c).not.toContain("ceremonyCopy.swapLead(");
    // Keyed on the wait it is, and said once to Narrator as it appears.
    expect(c).toContain(":already:${c.removeLabel");
    expect(markup("CeremonyPanel")).toContain('<p class="said-aloud" aria-live="polite">{saidAloud}</p>');
  });

  it("gives the foot's Use recovery key the focus at Blocked and No match, and says a blocked PIN aloud", () => {
    const c = src("CeremonyPanel");
    expect(markup("CeremonyPanel")).toContain('<button type="button" class="btn accent" onclick={recovery} use:takeFocus>{lockCopy.useRecoveryKey}</button>');
    // Only from the dialog or the document, never another place's focus.
    expect(c).toContain('if (at && at !== document.body && !node.closest(\'[role="dialog"]\')?.contains(at)) return;');
    expect(c).toContain(': `${ceremonyCopy.blockedLead}. ${blockedMeansOf(switchAt)}`');
    // The bar's own switch and the view's switch do not take it; the
    // switch's Use another YubiKey, which stands where they would, does.
    expect(markup("CeremonyPanel").match(/use:takeFocus/g)?.length).toBe(2);
    expect(markup("CeremonyPanel")).toContain('<button type="button" class="btn accent" onclick={useAnother} use:takeFocus>{switchCopy.another}</button>');
  });

  it("lists the unlock methods by the tested rule, with no greyed Password", () => {
    const k = src("KeysPage");
    expect(markup("KeysPage")).toContain("{#each addKinds(!!st?.hasHardwareSlot) as k (k)}<option value={k}>{dialogCopy.addUnlockMethod[k]}</option>{/each}");
    expect(k).not.toContain("passwordNotHere");
    // Add opens on the list's first entry, and a preset where a command
    // gives one (ruled 2026-11-29); never the kind chosen last time.
    expect(k).toContain("addKind = addOpensOn(!!st?.hasHardwareSlot);");
    expect(k).toContain('addKind = addOpensOn(!!st?.hasHardwareSlot, "recovery");');
    expect(k).not.toMatch(/addKind = addKindFor\(addKind, !!st\?\.hasHardwareSlot\);\n\s*adding = true/);
  });

  // Switch to a YubiKey… (ruled 2026-11-07): the form's gate, its primary's
  // names, the call its press makes, and what it never offers.
  it("gates the switch's primary on the tick in its bar, names its press, and offers no backup", () => {
    const w = markup("SwitchDialog");
    const sw = src("SwitchDialog");
    expect(w).toMatch(/<Dialog title=\{switchCopy\.title\} medium \{onclose\} onsubmit=\{go\}>/);
    expect(w).toMatch(/<div class="bar attention sw-bar">[\s\S]*<strong>\{switchCopy\.formLost\}<\/strong>\s*<label class="check"><input type="checkbox" bind:checked=\{known\} \/>\{switchCopy\.formTick\}<\/label>\s*<span class="t-quiet sw-cap">\{switchCopy\.formTickHint\}<\/span>/);
    expect(w).toContain('<button type="submit" class="btn accent" disabled={!known} title={known ? undefined : switchCopy.formTickFirst}>{primary}</button>');
    expect(sw).toContain("let known = $state(false);");
    expect(sw).toContain('const primary = $derived(switchPrimary(answer === "rekey"));');
    expect(sw).toContain("if (!known) return;");
    expect(sw).toContain('let password = $state<"same" | "new">("same");');
    expect(sw).toContain('let answer = $state<Answer>("rekey");');
    expect(sw).toContain('questionOf("on")');
    expect(sw).not.toContain("BackupChoice");
    expect(w).not.toMatch(/type="password"/);
    const k = src("KeysPage");
    expect(k).toContain("Keys.BeginSwitchToToken(o.label, o.keep, o.rekey, false)");
    expect(k).toContain("const viaRecovery = o.keep ? null : () => begin(() => Keys.BeginSwitchToToken(o.label, false, o.rekey, true), true, null);");
    expect(k).toContain('store.noteAct({ act: "toToken", rekey: o.rekey, keepPassword: o.keep, fromFollow: false });');
    expect(markup("KeysPage")).toContain("{#if switchShown(m, !!st?.hasHardwareSlot)}");
    expect(markup("KeysPage")).toContain("disabled={!!switchWhy} title={switchWhy} onclick={() => openSwitch()}");
  });

  // The page's repairs (2026-11-07): the Add pointer greyed with the card's
  // reason, the touch timeout's notes, and a lead that claims no failure
  // when the save's outcome is unknown.
  it("greys the Add pointer by the card's rule and words the switch's failures by what is known", () => {
    expect(markup("KeysPage")).toContain('<button type="button" class="btn accent" disabled={!!switchWhy} title={switchWhy} onclick={() => { adding = false; addLabel = ""; openSwitch(""); }}>{commandCopy.switchToYubiKey}</button>');
    const c = markup("CeremonyPanel");
    expect(c).toMatch(/\{lockCopy\.stoppedLine\}<\/div><\/div>\s*\{#if switching\}\{#each failedNotes\(c\) as note, i \(i\)\}/);
    expect(c).toContain("{switching && nothingChanged(c) ? switchCopy.failedLead : stepText(c.step).title}");
  });

  it("says nothing on screen that strings.ts does not, in the components this act added", () => {
    for (const name of ["RekeyQuestion", "BackupChoice", "ReplaceDialog", "SwitchDialog"]) {
      const words = markup(name).match(/>\s*[A-Za-z][^<{]*</g) ?? [];
      expect(words, name).toEqual([]);
    }
  });
});
