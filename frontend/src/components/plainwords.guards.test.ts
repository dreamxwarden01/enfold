// The branches every picker's line is drawn under (the panel's repair,
// 2026-12-04). A picker's line reaches the never-hidden and budget tests
// through a wire, the expression in the component's open markup that draws
// it; the wire alone proved the markup and not the {#if} it stands under,
// so the removal's last-protector bar narrowed to a YubiKey passed the
// whole suite. Here each wire's enclosing branches are pinned as the kit
// models them: the kit adds that line under the same condition (for
// example `if (last)` beside "{#if last}"), so a branch narrowed, widened
// or moved in a component fails here, and a new wire must be added with
// the condition the kit gives it. Read with plainwords.kit.ts guardsOf, a
// later branch named with the branches before it.
import { describe, expect, it } from "vitest";
import { guardsOf, surfaces } from "./plainwords.kit";

// component, wire, the {#if} branches round it, outermost first.
const GUARDS: [string, string, string[]][] = [
  ["SwitchDialog", "cautiousLineOf({ act: \"toToken\", passwordOn: true, recoveryLeft: n, keepPassword: password === \"same\" })", []],
  ["SwitchDialog", "<p class=\"sw-next\">{password === \"same\" ? switchCopy.formNextSame : switchCopy.formNextFresh}</p>", []],
  ["ReplaceDialog", "{primaryOf(\"replace\", true, ticked, n)}", []],
  ["KeysPage", "<Dialog title={dialogCopy.removeUnlockMethod.title(target.label, removeAdded(target))}", []],
  ["KeysPage", "<p>{dialogCopy.removeUnlockMethod.body(target.label, target.type, st?.retiredCopies ?? 0, target.recoveryId ?? \"\")}</p>", ["{#if removing}"]],
  ["KeysPage", "<div class=\"bar attention\"><svg class=\"i\" aria-hidden=\"true\"><use href=\"#i-warn\" /></svg><span>{dialogCopy.removeUnlockMethod.lastProtector}</span></div>", ["{#if removing}","{#if last}"]],
  ["RekeyQuestion", "<span id=\"{name}-legend\">{legend}</span>", []],
  ["RekeyQuestion", "<span>{rekey}</span><small>{line}</small>", []],
  ["KeysPage", "line={cautiousLineOf({ act: \"remove\", type: target.type, passwordOn: !!ent?.on, recoveryLeft: recoveryKeys - (target.type === \"recovery\" ? 1 : 0), leavesSetup: last })}", ["{#if removing}"]],
  ["RekeyQuestion", "<span>{keep}</span>", []],
  ["RekeyQuestion", "<small>{dialogCopy.rekeyQuestion.keeps}</small>", []],
  ["BackupChoice", "{dialogCopy.backupAfter.tick}</label>", ["{#if possible}"]],
  ["BackupChoice", "dialogCopy.backupAfter.lastNone", []],
  ["KeysPage", "{primaryOf(\"remove\", removeAnswer === \"rekey\", removeTicked)}", ["{#if removing}"]],
  ["KeysPage", "{dialogCopy.cancel}", ["{#if adding}"]],
  ["EntangledDialog", "primaryOf(act, answer === \"rekey\", ticked)", []],
  ["KeysPage", "<Dialog title={dialogCopy.rekeyVault.title}", []],
  ["KeysPage", "<p>{dialogCopy.rekeyVault.body}</p>", ["{#if rotating}"]],
  ["KeysPage", "<p>{dialogCopy.rekeyVault.next(!!st?.hasHardwareSlot)}</p>", ["{#if rotating}"]],
  ["KeysPage", "{primaryOf(\"rotate\", true, rotateBackup)}", ["{#if rotating}"]],
  ["KeysPage", "<Dialog title={dialogCopy.addUnlockMethod.title}", []],
  ["KeysPage", "<label for=\"ak-kind\">{dialogCopy.addUnlockMethod.kind}</label>", ["{#if adding}"]],
  ["KeysPage", "{dialogCopy.addUnlockMethod[k]}</option>", ["{#if adding}"]],
  ["KeysPage", "<span>{dialogCopy.addUnlockMethod.aloneBar}</span>", ["{#if adding}","{#if addPoints} {:else if addKind === \"password\"}","{#if addAlone}"]],
  ["KeysPage", "{#if ent?.on}<p>{dialogCopy.addUnlockMethod.aloneOff}</p>{/if}", ["{#if adding}","{#if addPoints} {:else if addKind === \"password\"}","{#if addAlone}"]],
  ["KeysPage", "{#if !addPoints}<p>{dialogCopy.addUnlockMethod.next(addKind, addProof)}</p>{/if}", ["{#if adding}"]],
  ["KeysPage", "{dialogCopy.addUnlockMethod.primary}</button>", ["{#if adding}","{#if addPoints} {:else}"]],
  ["KeysPage", "{addKind === \"token\" ? dialogCopy.addUnlockMethod.nameKey : dialogCopy.addUnlockMethod.nameRecovery}</label>", ["{#if adding}","{#if addPoints} {:else if addKind === \"password\"} {:else}"]],
  ["KeysPage", "<span class=\"hint\">{dialogCopy.addUnlockMethod.optional}</span>", ["{#if adding}","{#if addPoints} {:else if addKind === \"password\"} {:else}"]],
  ["KeysPage", "placeholder={addKind === \"token\" ? dialogCopy.addUnlockMethod.keyPlaceholder : dialogCopy.addUnlockMethod.recoveryPlaceholder}", ["{#if adding}","{#if addPoints} {:else if addKind === \"password\"} {:else}"]],
  ["KeysPage", "<p>{dialogCopy.addUnlockMethod.inherits}</p>", ["{#if adding}","{#if addPoints} {:else if addKind === \"password\"} {:else}","{#if addKind === \"token\" && ent?.on}"]],
  ["KeysPage", "<p>{dialogCopy.addUnlockMethod.switchNote}</p>", ["{#if adding}","{#if addPoints}"]],
  ["KeysPage", "openSwitch(\"\"); }}>{commandCopy.switchToYubiKey}</button>", ["{#if adding}","{#if addPoints}"]],
  ["ImportDialog", "kept ? importCopy.replaceTitle : importCopy.restoreTitle", []],
  ["ImportDialog", "<label for=\"im-path\">{vaultCopy.file}</label>", []],
  ["ImportDialog", "placeholder={importCopy.fileHint}", []],
  ["ImportDialog", "{importCopy.choose}</button>", []],
  ["ImportDialog", "<dt>{vaultCopy.inspected.kind}</dt><dd>{isBackup ? importCopy.kindBackup : vaultCopy.inspected.vault}</dd>", ["{#if inspecting} {:else if problem} {:else if info}"]],
  ["ImportDialog", "<dt>{vaultCopy.inspected.dated}</dt>", ["{#if inspecting} {:else if problem} {:else if info}"]],
  ["ImportDialog", "<dt>{vaultCopy.inspected.thisVault}</dt><dd>{info.vaultMatches ? age : vaultCopy.inspected.no}</dd>", ["{#if inspecting} {:else if problem} {:else if info}","{#if kept}"]],
  ["ImportDialog", "<TextField id=\"im-name\" label={vaultCopy.name}", ["{#if inspecting} {:else if problem} {:else if info}"]],
  ["ImportDialog", "<div class=\"bar attention\"><svg class=\"i\"><use href=\"#i-warn\" /></svg><span>{bar}</span></div>", ["{#if inspecting} {:else if problem} {:else if info}","{#if openArchives > 0} {:else if kept && st}"]],
  ["ImportDialog", "importCopy.replaceTick(st.displayName)", ["{#if inspecting} {:else if problem} {:else if info}","{#if openArchives > 0} {:else if kept && st}"]],
  ["ImportDialog", "{#if st.retireOwed}<p class=\"hint\">{importCopy.owesHint(st.displayName)}</p>{/if}", ["{#if inspecting} {:else if problem} {:else if info}","{#if openArchives > 0} {:else if kept && st}"]],
  ["ImportDialog", "heading={firstMethodCopy.headImport}", ["{#if inspecting} {:else if problem} {:else if info}","{#if isBackup}"]],
  ["FirstWayIn", "{firstMethodCopy.token.title}", []],
  ["FirstWayIn", "{firstMethodCopy.token.line}", []],
  ["FirstWayIn", "{firstMethodCopy.password.title}", []],
  ["FirstWayIn", "{firstMethodCopy.password.line}", []],
  ["FirstWayIn", "const next = $derived(nextLine(method, context));", []],
  ["ImportDialog", "{kept ? importCopy.replacePrimary : importCopy.restorePrimary}", ["{#if eff === \"inplace\"} {:else}"]],
  ["ImportDialog", "{dialogCopy.cancel}", []],
  ["CeremonyPanel", "{follow.label}</button>", ["{#if b === \"continue\"} {:else if b === \"recovery\"} {:else if b === \"another\"} {:else if b === \"again\"} {:else if b === \"close\" && follow && shown === \"done\"}"]],
  ["CeremonyPanel", "{dialogCopy.close}</button>", ["{#if whyOpen && retire}"]],
  ["Lock", "rebuild ? lockCopy.rebuildTitle : lockCopy.createTitle", []],
  ["Lock", "<TextField id=\"cv-name\" label={vaultCopy.name}", ["{#if create}"]],
  ["Lock", "let createName = $state(lockCopy.defaultName);", []],
  ["Lock", "<span><span class=\"mono\">{st.missingPath}</span> {lockCopy.rebuildBar}</span>", ["{#if create}","{#if openArchives > 0} {:else if rebuild && st}"]],
  ["Lock", "{lockCopy.rebuildTick}</label>", ["{#if create}","{#if openArchives > 0} {:else if rebuild && st}"]],
  ["Lock", "heading={firstMethodCopy.headCreate}", ["{#if create}"]],
  ["FirstWayIn", "label={firstMethodCopy.nameYubiKey}", []],
  ["FirstWayIn", "hint={dialogCopy.addUnlockMethod.optional}", []],
  ["FirstWayIn", "placeholder={dialogCopy.addUnlockMethod.keyPlaceholder}", []],
  ["FirstWayIn", "{lockCopy.entangleTick}</label>", []],
  ["FirstWayIn", "{tickHint(entangle)}</span>", []],
  ["FirstWayIn", "label={firstMethodCopy.passwordField}", ["{#if on}"]],
  ["FirstWayIn", "rule={PASSWORD_RULE}", ["{#if on}"]],
  ["FirstWayIn", "label={firstMethodCopy.again}", ["{#if on}"]],
  ["Lock", "{rebuild ? lockCopy.rebuildPrimary : lockCopy.createPrimary}", ["{#if create}"]],
  ["Lock", "{dialogCopy.cancel}</button>", ["{#if shown === \"firstrun\"} {:else if shown === \"rest\"} {:else if shown === \"insert\" && c}"]],
  ["RecoveryReveal", "keep ? keepTitle(keep.index, keep.count)", []],
  ["RecoveryReveal", "<span class=\"kid\"", ["{#if recoveryId && !failed}"]],
  ["RecoveryReveal", "{#if keep}<p class=\"t-quiet\">{keep.replaces}</p>{/if}", ["{#if failed && !keep} {:else}"]],
  ["RecoveryReveal", "<p>{keep ? revealCopy.keepOpensNow : revealCopy.opensItself}</p>", ["{#if failed && !keep} {:else}"]],
  ["RecoveryReveal", "{#each groups as g, i (i)}<span>{g}</span>{/each}", ["{#if failed && !keep} {:else}","{#if keep && gone} {:else if !digits} {:else}"]],
  ["RecoveryReveal", "{b.label}</button>", ["{#if failed && !keep} {:else}","{#if keep && gone} {:else if !digits} {:else}"]],
  ["RecoveryReveal", "{revealCopy.check}</button>", ["{#if failed && !keep} {:else}","{#if keep && gone} {:else if !digits} {:else}","{#if !checking}"]],
  ["RecoveryReveal", "<p class=\"t-quiet\">{revealCopy.textFileHint}</p>", ["{#if failed && !keep} {:else}","{#if keep && gone} {:else if !digits} {:else}"]],
  ["RecoveryReveal", "revealCopy.title : revealCopy.titleNew", []],
  ["RecoveryReveal", "{#if !keep}<p>{revealCopy.leadNothing}</p>{/if}", ["{#if failed && !keep} {:else}"]],
  ["RecoveryReveal", "{#if !keep}<p class=\"t-quiet\">{againNote}</p>{/if}", ["{#if failed && !keep} {:else}","{#if keep && gone} {:else if !digits} {:else}"]],
  ["RecoveryReveal", "<span>{revealCopy.sentToPrint(title)}</span>", ["{#if failed && !keep} {:else}","{#if keep && gone} {:else if !digits} {:else}","{#if printed}"]],
  ["RecoveryReveal", "{foot.label}</button>", ["{#if keep} {:else if failed} {:else}"]],
  ["Lock", "<h2 class=\"t-title\">{c.kind === \"unlock\" || c.kind === \"setup\" ? vaultName : actLead}</h2>", ["{#if shown === \"firstrun\"} {:else if shown === \"rest\"} {:else if shown === \"insert\" && c} {:else if shown === \"edge\" && c} {:else if shown === \"secret\" && c} {:else if shown === \"recovery\" && c}"]],
  ["Lock", "<div class=\"cap\">{lockCopy.recoveryType}</div>", ["{#if shown === \"firstrun\"} {:else if shown === \"rest\"} {:else if shown === \"insert\" && c} {:else if shown === \"edge\" && c} {:else if shown === \"secret\" && c} {:else if shown === \"recovery\" && c}"]],
  ["Lock", "{#each recoveryIds as id, i (i)}<li>{id}</li>{/each}", ["{#if shown === \"firstrun\"} {:else if shown === \"rest\"} {:else if shown === \"insert\" && c} {:else if shown === \"edge\" && c} {:else if shown === \"secret\" && c} {:else if shown === \"recovery\" && c}","{#if recoveryIds.length}"]],
  ["Lock", "lockCopy.recoveryWrong(vaultName)", ["{#if shown === \"firstrun\"} {:else if shown === \"rest\"} {:else if shown === \"insert\" && c} {:else if shown === \"edge\" && c} {:else if shown === \"secret\" && c} {:else if shown === \"recovery\" && c}"]],
  ["Lock", "c.kind === \"unlock\" ? commandCopy.unlock", ["{#if shown === \"firstrun\"} {:else if shown === \"rest\"} {:else if shown === \"insert\" && c} {:else if shown === \"edge\" && c} {:else if shown === \"secret\" && c} {:else if shown === \"recovery\" && c}"]],
  ["Lock", "cancel={{ label: dialogCopy.cancel", ["{#if shown === \"firstrun\"} {:else if shown === \"rest\"} {:else if shown === \"insert\" && c} {:else if shown === \"edge\" && c} {:else if shown === \"secret\" && c}","{#if store.chosenSent && store.chosenSent === c.promptId} {:else if c.promptId && form.shows !== \"none\"}"]],
  // FORMAT Revision 3 (the owner's rulings 4 and 5 a and Amendment A of
  // 2026-12-07): the PIN's step with its made-key line, which stands under
  // {#if madeKey} (lib/lockscreen madeKeyShown, the kit's own condition)
  // inside the PIN's lead in both components, and the refusals of a
  // YubiKey with no free slot or that cannot make the key.
  ["Lock", "{pinLeads(c.kind, form.shows) ? lockCopy.pinLead : actLead}", ["{#if shown === \"firstrun\"} {:else if shown === \"rest\"} {:else if shown === \"insert\" && c} {:else if shown === \"edge\" && c} {:else if shown === \"secret\" && c}","{#if oneStep} {:else if c.kind !== \"unlock\"}"]],
  ["Lock", "<div class=\"cap\">{lockCopy.madeKey}</div>", ["{#if shown === \"firstrun\"} {:else if shown === \"rest\"} {:else if shown === \"insert\" && c} {:else if shown === \"edge\" && c} {:else if shown === \"secret\" && c}","{#if oneStep} {:else if c.kind !== \"unlock\"}","{#if madeKey}"]],
  ["Lock", "label={secretLabel}", ["{#if shown === \"firstrun\"} {:else if shown === \"rest\"} {:else if shown === \"insert\" && c} {:else if shown === \"edge\" && c} {:else if shown === \"secret\" && c}","{#if store.chosenSent && store.chosenSent === c.promptId} {:else if c.promptId && form.shows !== \"none\"}"]],
  ["Lock", "hint={form.shows === \"pin\" ? retriesText(c) : \"\"}", ["{#if shown === \"firstrun\"} {:else if shown === \"rest\"} {:else if shown === \"insert\" && c} {:else if shown === \"edge\" && c} {:else if shown === \"secret\" && c}","{#if store.chosenSent && store.chosenSent === c.promptId} {:else if c.promptId && form.shows !== \"none\"}"]],
  ["Lock", "button={oneStep || afterTouch ? commandCopy.unlock : lockCopy.continue}", ["{#if shown === \"firstrun\"} {:else if shown === \"rest\"} {:else if shown === \"insert\" && c} {:else if shown === \"edge\" && c} {:else if shown === \"secret\" && c}","{#if store.chosenSent && store.chosenSent === c.promptId} {:else if c.promptId && form.shows !== \"none\"}"]],
  ["CeremonyPanel", "{second ? ceremonyCopy.pinNew : lockCopy.pinLead}</h3>", ["{#if shown === \"insert\"} {:else if shown === \"swap\"} {:else if shown === \"edge\"} {:else if shown === \"secret\"}","{#if pinLeads(c.kind, form.shows)}"]],
  ["CeremonyPanel", "<div class=\"cap\">{lockCopy.madeKey}</div>", ["{#if shown === \"insert\"} {:else if shown === \"swap\"} {:else if shown === \"edge\"} {:else if shown === \"secret\"}","{#if pinLeads(c.kind, form.shows)}","{#if madeKey}"]],
  ["CeremonyPanel", "label={secretLabel}", ["{#if shown === \"insert\"} {:else if shown === \"swap\"} {:else if shown === \"edge\"} {:else if shown === \"secret\"}","{#if c.promptId && form.shows !== \"none\"}"]],
  ["CeremonyPanel", "hint={form.shows === \"pin\" ? retriesText(c) : \"\"}", ["{#if shown === \"insert\"} {:else if shown === \"swap\"} {:else if shown === \"edge\"} {:else if shown === \"secret\"}","{#if c.promptId && form.shows !== \"none\"}"]],
  ["CeremonyPanel", "{shown === \"confirm\" ? primaryOf(\"replace\", true, false, keys) : lockCopy.continue}</button>", ["{#if b === \"continue\"}"]],
  ["CeremonyPanel", "onclick={() => (over ? onclose() : void Vault.CancelUnlock())}>{dialogCopy.cancel}</button>", ["{#if b === \"continue\"} {:else if b === \"recovery\"} {:else if b === \"another\"} {:else if b === \"again\"} {:else if b === \"close\" && follow && shown === \"done\"} {:else if b === \"close\"} {:else}"]],
  ["CeremonyPanel", "<div class=\"lead\"><h3 class=\"t-section\">{switchCopy.refusedLead}</h3></div>", ["{#if shown === \"insert\"} {:else if shown === \"swap\"} {:else if shown === \"edge\"} {:else if shown === \"secret\"} {:else if shown === \"recovery\"} {:else if shown === \"touch\"} {:else if shown === \"opening\"} {:else if shown === \"confirm\"} {:else if shown === \"done\"} {:else if shown === \"failed\" && switching && (another || keptAfterCancel(c))}","{#if another}"]],
  ["CeremonyPanel", "<div class=\"lead\"><h3 class=\"t-section\">{switchCopy.refusedLead}</h3></div>\n            <div class=\"bar danger\"><svg class=\"i\"><use href=\"#i-error\" /></svg><span>{codeText(c.error ?? \"\")}</span></div>", ["{#if shown === \"insert\"} {:else if shown === \"swap\"} {:else if shown === \"edge\"} {:else if shown === \"secret\"} {:else if shown === \"recovery\"} {:else if shown === \"touch\"} {:else if shown === \"opening\"} {:else if shown === \"confirm\"} {:else if shown === \"done\"} {:else if shown === \"failed\" && switching && (another || keptAfterCancel(c))}","{#if another}"]],
  ["CeremonyPanel", "<p class=\"t-quiet\">{switchCopy.nothingChanged}</p>", ["{#if shown === \"insert\"} {:else if shown === \"swap\"} {:else if shown === \"edge\"} {:else if shown === \"secret\"} {:else if shown === \"recovery\"} {:else if shown === \"touch\"} {:else if shown === \"opening\"} {:else if shown === \"confirm\"} {:else if shown === \"done\"} {:else if shown === \"failed\" && switching && (another || keptAfterCancel(c))}"]],
  ["CeremonyPanel", "onclick={useAnother} use:takeFocus>{switchCopy.another}</button>", ["{#if b === \"continue\"} {:else if b === \"recovery\"} {:else if b === \"another\"}"]],
  ["CeremonyPanel", "{#if c.generated}<p class=\"t-quiet\">{switchCopy.keyLeft}</p>{/if}", ["{#if shown === \"insert\"} {:else if shown === \"swap\"} {:else if shown === \"edge\"} {:else if shown === \"secret\"} {:else if shown === \"recovery\"} {:else if shown === \"touch\"} {:else if shown === \"opening\"} {:else if shown === \"confirm\"} {:else if shown === \"done\"} {:else if shown === \"failed\" && switching && (another || keptAfterCancel(c))}"]],
  ["CeremonyPanel", "{switching && nothingChanged(c) ? switchCopy.failedLead : stepText(c.step).title}</h3></div>", ["{#if shown === \"insert\"} {:else if shown === \"swap\"} {:else if shown === \"edge\"} {:else if shown === \"secret\"} {:else if shown === \"recovery\"} {:else if shown === \"touch\"} {:else if shown === \"opening\"} {:else if shown === \"confirm\"} {:else if shown === \"done\"} {:else if shown === \"failed\" && switching && (another || keptAfterCancel(c))} {:else if shown === \"failed\"}","{#if c.error === \"token.touch\"} {:else}"]],
  ["CeremonyPanel", "{switching && nothingChanged(c) ? switchCopy.failedLead : stepText(c.step).title}</h3></div>\n            <div class=\"bar danger\"><svg class=\"i\"><use href=\"#i-error\" /></svg><span>{codeText(c.error ?? \"\")}</span></div>", ["{#if shown === \"insert\"} {:else if shown === \"swap\"} {:else if shown === \"edge\"} {:else if shown === \"secret\"} {:else if shown === \"recovery\"} {:else if shown === \"touch\"} {:else if shown === \"opening\"} {:else if shown === \"confirm\"} {:else if shown === \"done\"} {:else if shown === \"failed\" && switching && (another || keptAfterCancel(c))} {:else if shown === \"failed\"}","{#if c.error === \"token.touch\"} {:else}"]],
  ["Lock", "<div class=\"lead\"><h2 class=\"t-title\">{stepText(c.step).title}</h2></div>", ["{#if shown === \"firstrun\"} {:else if shown === \"rest\"} {:else if shown === \"insert\" && c} {:else if shown === \"edge\" && c} {:else if shown === \"secret\" && c} {:else if shown === \"recovery\" && c} {:else if shown === \"touch\"} {:else if shown === \"opening\" && c} {:else if shown === \"done\" && c} {:else if shown === \"failed\" && c}","{#if c.error === \"token.touch\"} {:else}"]],
  ["Lock", "<div class=\"lead\"><h2 class=\"t-title\">{stepText(c.step).title}</h2></div>\n            <div class=\"bar danger\"><svg class=\"i\"><use href=\"#i-error\" /></svg><span>{codeText(c.error)}</span></div>", ["{#if shown === \"firstrun\"} {:else if shown === \"rest\"} {:else if shown === \"insert\" && c} {:else if shown === \"edge\" && c} {:else if shown === \"secret\" && c} {:else if shown === \"recovery\" && c} {:else if shown === \"touch\"} {:else if shown === \"opening\" && c} {:else if shown === \"done\" && c} {:else if shown === \"failed\" && c}","{#if c.error === \"token.touch\"} {:else}"]],
  ["Lock", "{lockCopy.startAgain}</button>", ["{#if shown === \"firstrun\"} {:else if shown === \"rest\"} {:else if shown === \"insert\" && c} {:else if shown === \"edge\" && c} {:else if shown === \"secret\" && c} {:else if shown === \"recovery\" && c} {:else if shown === \"touch\"} {:else if shown === \"opening\" && c} {:else if shown === \"done\" && c} {:else if shown === \"failed\" && c}","{#if restartable && againWay}"]],
  ["Lock", "onclick={leaveFailed}>{dialogCopy.cancel}</button>", ["{#if shown === \"firstrun\"} {:else if shown === \"rest\"} {:else if shown === \"insert\" && c} {:else if shown === \"edge\" && c} {:else if shown === \"secret\" && c} {:else if shown === \"recovery\" && c} {:else if shown === \"touch\"} {:else if shown === \"opening\" && c} {:else if shown === \"done\" && c} {:else if shown === \"failed\" && c}","{#if restartable && againWay}"]],
];

describe("every picker's line stands under the branch the kit gives it", () => {
  const wires = new Map<string, [string, string]>();
  for (const s of surfaces()) for (const l of s.lines) if (l.wire) wires.set(JSON.stringify(l.wire), l.wire);
  const pinned = new Map(GUARDS.map(([c, w, g]) => [JSON.stringify([c, w]), g]));

  it("pins every wire the kit draws, and no other", () => {
    expect([...wires.keys()].filter((k) => !pinned.has(k))).toEqual([]);
    expect([...pinned.keys()].filter((k) => !wires.has(k))).toEqual([]);
  });

  for (const [c, w, g] of GUARDS) {
    it(`${c}: ${w.slice(0, 70)}`, () => {
      expect(guardsOf(c, w), `${c} draws ${w} under other branches`).toEqual(g);
    });
  }
});
