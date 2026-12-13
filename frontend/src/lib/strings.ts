// The one table of copy (APP.md §7): ceremony steps, error codes, and the
// rules the words must respect — retries are shown before a PIN is asked,
// and never as "0 attempts".
//
// One word per thing, consequences first (APP.md §7, ruled 2026-10-17;
// direction 8 of the design review). strings.test.ts holds every value
// here to it.
//
// The glossary. On screen:
// - *vault* is the .eks file and what it holds. Never "keystore", and no
//   "Keys page": the rail item and the page are *Vault*.
// - *unlock method* is a YubiKey, the password or a recovery key. Never
//   "slot", "way in", "way to unlock" or "kind": "Add an unlock
//   method…", "4 unlock methods".
// - *backup* is an exported copy of the vault; a *copy* is any other file
//   of this vault, and a backup counts as one.
// - *archive key*, KID, key versions, the slot region, superblock,
//   registry, generation, seq, VMK and session keys are format words:
//   they appear only in technicalCopy below — an archive's *Details*
//   dialog, a "Why?" or a "How this works" disclosure — never on a main
//   surface (the two registers).
// - *Details…* opens an archive's second-register dialog (the row menu,
//   the pane's and the bottom panel's action, Alt+Enter). Never
//   "Technical details" (ruled 2026-10-26) and never "Properties", which
//   promises Explorer's whole sheet.
// - The vault's password with every YubiKey is *Password with every
//   YubiKey*, never "entangled".
// - *fingerprint* is the archive file's SHA-256 the registry keeps (APP.md
//   §2.3, Verify): it tells this file from another copy of it, and checks
//   nothing inside it, so it is never "verified". The command that takes
//   it again is *Refresh fingerprint* (direction 9, ruled 2026-10-18).
//
// The verb table (commandCopy). A command names what happens and ends
// with "…" when a dialog or a picker follows; the dialog's primary
// button repeats the verb with its object (*Forget archive…* →
// [Forget archive]). Hide / Unhide are the list's alone; *Forget
// archive…* / *Restore* make a record soft for 30 days and back; *Re-key
// archive…* and *Re-key vault…* are two operations with two names;
// *Replace recovery keys…* makes a new recovery key for each one the vault
// has and re-keys the vault in the same step, the plural whatever the
// count, since a command names the act (ruled 2026-10-27); the
// backup verbs are exactly four — *Inspect a backup…*, *Test that a backup
// opens…*, *Import archives from a backup…*, *Replace this vault with a
// copy…* (*Replace with a copy…* on a banner's button) — and *Restore
// from a vault or backup…* is the last one's first-run form, when there
// is no vault to replace.
//
// The plain words (the plain-words ruling, 2026-11-29, after the owner's
// pass in the real window: "keep them concise and necessary, or put the
// rest behind a ? or an i"). Ten rules, each with its test:
//  1. Shape. A dialog is a title that asks and names the object, a body of
//     at most 2 sentences and 32 words saying what changes for the user, at
//     most one bar, the choices, at most one Next line, and the buttons.
//  2. Never hidden. A consequence of the press or the answer that costs
//     access, weakens the vault, cannot be undone or leaves a copy that
//     still opens stands open every time, with its way out beside it: in
//     the body, the one bar (at most 2 sentences and 35 words), the answer's
//     second line, or the hint under the tick that consents to it. An 'i'
//     may add to it, never hold it alone.
//  3. The answer carries its follow-up. Every option of a re-key question
//     has a second line; the cautious answer's says the re-key and the
//     follow-up in at most 15 words, per state as lib/rekey.ts followUp
//     chooses (cautiousLineOf); the other's is "The vault keeps its key."
//     At Done the same follow-up is the Next line, after that answer only.
//  4. Once per act. No clause is said twice across a form, its ceremony,
//     its Done view and the greyed titles of its page.
//  5. Mechanism goes, advice waits. Who proves it, in what order, which
//     write: cut from the screens (docs/ keeps them). Re-keying's limits
//     and when to act: behind an 'i', unless rule 2 claims the sentence.
//  6. The next step stands open. What the user must type, choose, have
//     ready or present next is said in the body or in a line beginning
//     "Next:" of at most 20 words, never in an 'i'.
//  7. One way to tuck. On a dialog only the 'i' tucks (InfoTip.svelte): at
//     most 2 per dialog and 1 per control, each one paragraph of at most 50
//     words with no link or control, named "About" and a subject of at most
//     4 words (the *Name keys beside each tip). Re-key archive… and the
//     refused-name dialog keep their How this works (`how`); the Tampered
//     bar and the Done bar keep Why?.
//  8. A greyed title is the way: one sentence of at most 10 words naming
//     what to do first ("Add a recovery key first."), never the reason.
//  9. In a group of options every option has a second line or none does,
//     at most 12 words (rule 3's cautious line excepted), never restating
//     the legend or another option; no line restates the line above it,
//     so a card's meta never repeats its name.
// 10. Budgets, open words with labels and buttons counted: at most 60 on a
//     dialog without a question, 100 with one, 30 more for each further
//     question or field group (the backup tick with its hint is one); at
//     most 50 on a Done view; at most 14 on a page's row line.
//
// Conventions: sentence case everywhere, chips included; numerals for
// counts and times ("30 days", ruled 2026-10-14); at most one dash per line; the app's ISO
// date in lists, facts and dialogs, and a relative phrase (sinceText)
// only where recency is the point — the last unlock, the last backup.

import { CeremonyStep, Code } from "./api";
import type { CeremonyState, CodeKey, StepKey } from "./api";
import { bytes, clockTime, dateTime, ext, plural } from "./format";
import type { FingerprintKind } from "./archlist";

export interface StepCopy {
  title: string;
  body: string;
}

// stepCopy is what the ceremony panel says at each step; the token flow's
// three moments (insert, PIN, touch) are the ones the lock screen builds
// around.
export const stepCopy: Record<StepKey, StepCopy> = {
  [CeremonyStep.StepWaitingForKey]: { title: "Insert your YubiKey", body: "The YubiKey that unlocks this vault." },
  // The instruction is the heading, and the core carries on by itself
  // once one is out (ruled 2026-10-17): nothing to press but Cancel.
  [CeremonyStep.StepTwoKeys]: { title: "Two YubiKeys are in", body: "Remove one; Enfold carries on by itself." },
  [CeremonyStep.StepProbing]: { title: "Reading the YubiKey", body: "Checking that it is one of this vault's unlock methods." },
  // The page carries the button the body names (lockCopy.useRecoveryKey):
  // a sentence that offers the recovery key has something to press.
  [CeremonyStep.StepNoMatch]: { title: "This YubiKey is not one of this vault's unlock methods", body: "Try another YubiKey, or use your recovery key." },
  [CeremonyStep.StepBusy]: { title: "The YubiKey is in use", body: "Another program holds the YubiKey. Close it, or wait, then try again." },
  [CeremonyStep.StepPassword]: { title: "Password", body: "" },
  // No line of its own (ruled 2026-10-17): the retries in the label row
  // say what counting there is, and the field's reserved line holds its
  // rule or what is wrong.
  [CeremonyStep.StepPIN]: { title: "PIN", body: "" },
  // No number in the body: the wait is the YubiKey's and the blinking is
  // its clock (DESIGN.md trap 23; APP.md §6, ruled 2026-10-17).
  [CeremonyStep.StepTouch]: { title: "Touch your YubiKey now", body: "Touch it while it blinks. If it stops blinking, start again." },
  [CeremonyStep.StepBlocked]: { title: "The PIN is blocked. Use your recovery key.", body: "This YubiKey will not accept a PIN again until it is reset." },
  // What the step does in the user's words; the derivation it is lives in
  // technicalCopy (ruled 2026-10-17).
  [CeremonyStep.StepDeriving]: { title: "Unlocking", body: "Opening the vault…" },
  [CeremonyStep.StepManagementKey]: { title: "Management key", body: "This YubiKey has no PIN-protected management key. Type it as hex so Enfold can make a new key on it." },
  [CeremonyStep.StepRecovery]: { title: "Recovery key", body: "" },
  // The records ceremony ends here, with the incoming registry read on a
  // staged copy and nothing written to either file (APP.md §13).
  [CeremonyStep.StepRecords]: { title: "Archives found", body: "Choose which archives to bring into this vault." },
  [CeremonyStep.StepSwapKey]: { title: "Swap YubiKeys", body: "Remove the YubiKey that unlocked the vault, then insert the one to add." },
  [CeremonyStep.StepReleasing]: { title: "Releasing the YubiKey", body: "It forgets the PIN." },
  [CeremonyStep.StepDone]: { title: "Done", body: "" },
  [CeremonyStep.StepFailed]: { title: "Could not continue", body: "" },
  // A replacement's new recovery key, shown in the recovery key's dialog
  // in keep mode (APP.md §13, ruled 2026-10-27): nothing is the vault's
  // until the confirmation, so the line says so.
  [CeremonyStep.StepKeepKey]: { title: "Keep the new recovery key", body: "Print it, save it as a text file, or write it down. Nothing changes until you confirm." },
  // The replacement's one confirmation before its commit (ruled
  // 2026-10-27, R-B): the panel draws each new key beside the one it
  // replaces under replaceCopy.ready, which is this title.
  [CeremonyStep.StepConfirm]: { title: "Ready to replace", body: "" },
};

// stepText is stepCopy for any step value, the generator's zero included.
export function stepText(step: CeremonyStep): StepCopy {
  return (stepCopy as Record<string, StepCopy>)[step] ?? { title: "", body: "" };
}

// listJoin says a list the way a sentence does: "a", "a and b", "a, b and
// c". One shape for the groups mistyped and the recovery keys a
// replacement showed.
function listJoin(items: readonly (string | number)[]): string {
  return items.length < 2 ? items.join("") : `${items.slice(0, -1).join(", ")} and ${items[items.length - 1]}`;
}

// What waits while a retirement is owed (FORMAT R41, ruled 2026-10-27,
// R-A): the list for the refusal of a held act (vault.retire_owed; an act's
// Done says it shorter behind its bar's Why?, ceremonyCopy.retireWhy),
// naming by their on-screen
// words exactly the acts the core holds, then what does not wait. The
// content of an archive is not held, so the last sentence says the files
// inside can still be changed by the user, never that they change by
// themselves.
export const retireHeld =
  "changes to the unlock methods, re-keying the vault, backups, and creating, importing, re-keying, forgetting, restoring or deleting archives wait; Enfold tries again at each of them and at the next unlock. You can still open your archives and change the files inside them.";

// What a ceremony says beyond its step's own line, on the lock screen's
// panel and the Vault page's alike (APP.md §6, ruled 2026-10-17). The
// PIN's step is named in the order its fields stand: the PIN first, as the
// core asks it (APP.md §2.2), then the vault's password when the vault
// asks for one.
export const ceremonyCopy = {
  pinAndPassword: "PIN and password",
  pin: "PIN",
  password: "Password",
  recoveryKey: "Recovery key",
  managementKey: "Management key",
  managementKeyField: "Management key (hex)",
  vaultPassword: "The vault's password",
  choosePassword: "Choose a password",
  chooseVaultPassword: "Choose the vault's password",
  wrongPin: "Wrong PIN.",
  wrongPassword: "Wrong password.",
  // No match where nothing offers the recovery key (an import's proof, a
  // create, a dialog's ceremony): the line says what can be done instead
  // of naming a button the screen does not have.
  noMatchWithoutRecovery: "Try another YubiKey.",
  // A blocked PIN on the lock screen, on the PIN's step where it arises
  // (APP.md §6, ruled 2026-10-17): the lead says whose PIN, and the danger
  // bar says in one sentence what it means and, where the panel offers
  // it, the way out.
  blockedLead: "This YubiKey's PIN is blocked",
  blockedMeans: "It will not accept a PIN until it is reset.",
  blockedMeansWayOut: "It will not accept a PIN until it is reset; your recovery key still opens the vault.",
  // The same bar in an enrolment's proof, which offers the recovery key
  // (ruled 2026-11-06, R8): the lock screen's sentence, its way out said as
  // the dialog's last try says it, since the vault is open already and the
  // recovery key proves it is you rather than opening anything.
  blockedMeansProve: "It will not accept a PIN until it is reset; your recovery key can prove it is you instead.",
  // The recovery key's cells (APP.md §6, ruled 2026-10-17): the group to
  // fix by its number, and how far the typing is.
  groupsMistyped: (groups: number[]): string =>
    groups.length === 1
      ? `Group ${groups[0]} does not check out. Compare its six digits with the sheet.`
      : `Groups ${listJoin(groups)} do not check out. Compare their digits with the sheet.`,
  groupsTyped: (n: number, of: number): string => `${n} of ${of} groups`,
  // The dialogs' enrolment: two halves, not three steps (ruled
  // 2026-10-17) — proving it is you, then adding the new unlock method.
  halves: ["Prove it is you", "Add the new unlock method"],
  halvesLabel: "Adding an unlock method",
  // The wait of a dialog's ceremony (APP.md §13, ruled 2026-10-17): the
  // vault's YubiKeys by name, and for an enrolment what comes next; the
  // other acts prove it is you and say nothing of a next step.
  insertProve: "Insert a YubiKey that already unlocks this vault",
  insertProveLine: (labels: string[], enrol: boolean): string =>
    [labels.length ? `${labels.join(", or ")}.` : "", enrol ? "The new unlock method comes next." : ""].filter(Boolean).join(" "),
  // A typed proof (a vault with no YubiKey proves it is you with its
  // password): headed as the YubiKey's wait is, with what to type and why
  // (APP.md §13, ruled 2026-10-17) — a bare field under the dialog's title
  // said neither.
  typeProve: "Type a password that already unlocks this vault",
  typeProveLine: (enrol: boolean): string => (enrol ? "The new unlock method comes next." : "It proves it is you."),
  insertNew: "Now insert the new YubiKey",
  insertNewLine: "The one to add to this vault.",
  // An enrolment's swap: the YubiKey that proved it is you comes out
  // first, so the same one is not added twice (keys.go enrollToken). The
  // core's own InsertLabel ("the key to enroll") is never shown.
  swapLead: (label: string): string => (label ? `Remove ${label}` : "Remove the YubiKey"),
  swapLine: "Then insert the new YubiKey. Enfold carries on by itself.",
  // A YubiKey that already unlocks this vault, inserted as the new one
  // (ruled 2026-11-06, R1 and R5): refused on insertion, as a wait, with
  // nothing asked of it. The lead names the unlock method the core found
  // on it; the line says what to do, and that nothing needs pressing.
  alreadyLead: (label: string): string => `${label || "This YubiKey"} already unlocks this vault`,
  alreadyLine: "Remove it, then insert the YubiKey to add. Enfold carries on by itself.",
  // The new YubiKey's PIN in an enrolment's second half, asked alone
  // (ruled 2026-11-06, R4): the lead names which YubiKey it is.
  pinNew: "Type the new YubiKey's PIN",
  // The proof's derivation in a dialog: the vault is open already, so
  // nothing is being opened.
  checking: "Checking that it is you…",
  // The last try in a dialog: the consequence alone where no recovery key
  // is offered (ruled 2026-10-17); in the proof of an act that offers one
  // (every act on a vault with a recovery key, ruled 2026-11-29), the bar
  // names the way out and carries its button, as the lock screen's does
  // (ruled 2026-11-06, R2).
  lastTryHere: "A wrong PIN now blocks this YubiKey's PIN until it is reset.",
  lastTryWayOut: "A wrong PIN now blocks this YubiKey's PIN; your recovery key can prove it is you instead.",
  // The end of a dialog's ceremony, by kind: what is now true, over the
  // dialog's Close.
  // A password change is its own act with its own end (kind "password");
  // turning the password on or off without a re-key keeps the generic
  // "Done", there being no entry for kind "entangle".
  doneTitle: {
    enroll: "Unlock method added",
    remove: "Unlock method removed",
    rotate: "Vault re-keyed",
    export: "Backup saved",
    password: "Password changed",
    // Switch to a YubiKey… (ruled 2026-11-07): the verb is the act's.
    toToken: "Switched to a YubiKey",
    // Rename… (ruled 2026-11-29) ends quietly, its dialog closed and the
    // foot's line said; its end is drawn only where it carries more.
    rename: "Unlock method renamed",
  } as Record<string, string>,
  // An act that re-keyed the vault in the same step as its own change
  // says both (ruled 2026-10-27; CeremonyState.rekey). doneTitleOf picks.
  doneRekeyed: {
    remove: "Unlock method removed and vault re-keyed",
    password: "Password changed and vault re-keyed",
    entangle: "Password turned on and vault re-keyed",
    replace: "Recovery keys replaced and vault re-keyed",
    replaceOne: "Recovery key replaced and vault re-keyed",
    toToken: "Switched to a YubiKey and vault re-keyed",
  } as Record<string, string>,
  // What is being done once the proof has passed (CeremonyState.phase):
  // the change and its re-key under "commit", the backup asked for under
  // "backup" (APP.md §13). phaseLeadOf picks.
  phaseLead: {
    remove: "Removing the unlock method…",
    removeRekey: "Removing the unlock method and re-keying the vault…",
    password: "Changing the password…",
    passwordRekey: "Changing the password and re-keying the vault…",
    entangle: "Updating every YubiKey…",
    entangleRekey: "Turning the password on and re-keying the vault…",
    rotate: "Re-keying the vault…",
    replaceRekey: "Replacing the recovery keys and re-keying the vault…",
    replaceRekeyOne: "Replacing the recovery key and re-keying the vault…",
    // Switch to a YubiKey…'s one commit: what the user sees happen is the
    // YubiKey added; the password's going is said at the end.
    toToken: "Adding the YubiKey…",
    toTokenRekey: "Adding the YubiKey and re-keying the vault…",
    rename: "Renaming the unlock method…",
    backup: "Saving the backup…",
  } as Record<string, string>,
  // Under the danger bar of a failed removal, password change, turning on
  // or off, re-key or replacement: a failure before the change landed
  // leaves the file as it was, and no backup is written before the change.
  // Not for vault.indeterminate or vault.conflict, whose own words say a
  // save could not be confirmed (lib/lockscreen.ts nothingChanged).
  nothingChanged: "Nothing was changed.",
  // What a copy of the file taken now still opens with, by the act. None
  // after an enrolment or turning the password off, which withdrew
  // nothing: the state before asked for more, not less.
  retireWhat: {
    // The removal's in the ruling's words (cer-done-retire).
    remove: "still opens with the removed unlock method",
    password: "still opens with a YubiKey and the old password",
    entangle: "still opens with a YubiKey alone",
    replace: "still opens with the replaced recovery keys",
    replaceOne: "still opens with the replaced recovery key",
    rotate: "still holds the vault's old key",
    // Switch to a YubiKey…: the state before opened with the password by
    // itself, which is what the switch withdrew.
    toToken: "still opens with the password alone",
  } as Record<string, string>,
  // A failed replacement, by what is known of the keys it showed
  // (lib/rekey.ts replaceResult): never added, so the sheets name keys
  // that never existed; or not known, so nothing says to destroy them. A
  // count of one is singular, and "both sheets" are the old and the new.
  keysNeverAdded: "The recovery keys shown were never added: destroy what you kept of them.",
  keysNeverAddedOne: "The recovery key shown was never added: destroy what you kept of it.",
  keysWorkIfListed: "The new recovery keys work only if the Vault page lists their IDs after you reopen it: keep every sheet until you have looked.",
  keysWorkIfListedOne: "The new recovery key works only if the Vault page lists its ID after you reopen it: keep both sheets until you have looked.",
  // The end's next step (ruled 2026-10-27): one chain, the password first,
  // and an unlock method first where only recovery keys are left
  // (lib/rekey.ts followUp picks one; the button names its command).
  followUp: {
    // A password is named beside the YubiKey (ruled 2026-11-07, option A):
    // one added to a vault of recovery keys alone ends the switch, which
    // the Add dialog says where it is chosen.
    addFirst: "Add the new YubiKey or a password now; then, if an earlier copy of the vault file may be out there, replace the recovery keys.",
    addFirstOn: "Add the new YubiKey or a password now; then, if an earlier copy of the vault file may be out there, change the password and replace the recovery keys.",
    changeFirst: "If an earlier copy of the vault file may be out there, change the password, then replace the recovery keys.",
    changeFirstRecovery: "If an earlier copy or backup may be out there, change the password, then replace the other recovery keys.",
    replace: "If an earlier copy of the vault file may be out there, replace the recovery keys too.",
    replaceRecovery: "If an earlier copy or backup may be out there, replace the other recovery keys too.",
    // The same four for one recovery key left: a count of one is singular
    // everywhere (DECISIONS 2026-09-09), and the acceptance scenario's
    // vault has exactly one. followUp picks by the end's committed count.
    // addFirst and addFirstOn need none: a vault left with recovery keys
    // alone keeps at least 2 of them (the two-method rule).
    changeFirstOne: "If an earlier copy of the vault file may be out there, change the password, then replace the recovery key.",
    changeFirstRecoveryOne: "If an earlier copy or backup may be out there, change the password, then replace the other recovery key.",
    replaceOne: "If an earlier copy of the vault file may be out there, replace the recovery key too.",
    replaceRecoveryOne: "If an earlier copy or backup may be out there, replace the other recovery key too.",
    // After a replacement, the password on and not changed yet in the chain.
    changeAfterReplace: "If an earlier copy of the vault file may be out there, change the password too: the vault's own record of it was readable the same way.",
    // Added while the end carries a retirement that did not land: the next
    // act's begin is the retry, which the bar above says waits.
    retryFirst: " Enfold first tries again to finish clearing the vault file.",
  },
  // The Done view's Next line (the plain-words ruling, 2026-11-29), keyed
  // as followUp's sentence above is (lib/rekey.ts FollowUp.key), standing
  // only after the cautious answer, with its button. The singular for one
  // recovery key left, and the other recovery keys after a recovery key's
  // removal, by the same pattern (composed: the ruling lists the plural).
  nextLine: {
    addFirst: "Next: add a YubiKey or a password, then replace the recovery keys.",
    addFirstOn: "Next: add a YubiKey or a password, then change the password and replace the recovery keys.",
    changeFirst: "Next: change the password, then replace the recovery keys.",
    changeFirstOne: "Next: change the password, then replace the recovery key.",
    changeFirstRecovery: "Next: change the password, then replace the other recovery keys.",
    changeFirstRecoveryOne: "Next: change the password, then replace the other recovery key.",
    replace: "Next: replace the recovery keys.",
    replaceOne: "Next: replace the recovery key.",
    replaceRecovery: "Next: replace the other recovery keys.",
    replaceRecoveryOne: "Next: replace the other recovery key.",
    changeAfterReplace: "Next: if the vault file was copied, change the password too.",
    addSecond: "Next: add a second YubiKey, kept apart, in case this one is lost.",
  } as Record<string, string>,
  // The Done bar of an end whose retirement did not land, the retry open
  // in it (the ruling's cer-done-retire): what a copy taken now opens with,
  // by retireWhat; the held acts go behind the bar's Why? (retireWhy).
  retireNow: (what: string): string => `The vault file's old state is not cleared: a copy taken now ${what}. Enfold tries again at each change.`,
  retireWhy: (why: string): string =>
    `${why} Until it has, changes to unlock methods, re-keying, backups, and creating, importing, forgetting, restoring or deleting archives wait. Archives open as usual.`,
  backupWaits: "The backup you asked for waits too.",
  // The same bar where the act withdrew nothing a copy could open with (an
  // enrolment, a rename, turning the password off), or where only earlier
  // versions of the list of archives are left, worded by whether the act
  // re-keyed (composed by the ruled bar's pattern).
  retireNothing: "The vault file's old state is not cleared. Enfold tries again at each change.",
  retireRemnant: (oldKey: boolean): string =>
    `${oldKey ? "The vault file still holds earlier versions of its list of archives, which the vault's old key reads." : "The vault file still holds earlier versions of its list of archives."} Enfold tries again at each change.`,
  // The title of the bar's Why? (composed: the ruling words what it says).
  retireWhyTitle: "Why changes wait",
  // The Done bar of an act whose backup was not saved, with Export backup…
  // as its button (the ruling's cer-done-remove).
  backupNotSavedBar: (why: string): string => `The backup was not saved: ${why}`,
  // After an enrolment of a YubiKey begun with Use recovery key instead,
  // and after no other: the lost YubiKey is the next thing to remove.
  afterRecoveryProof: "Now remove the lost YubiKey: Remove… on its card asks why, and re-keys the vault when it was lost.",
  // Whose recovery key the panel asks for, and why one proves it (APP.md
  // §13): the kinds that always ask one, by kind; the others by cause, a
  // YubiKey left out of a removal, the switch, or a vault of recovery keys
  // alone (lib/rekey.ts recoveryNoteOf), never by kind, since adding a
  // password to such a vault would read "instead of a YubiKey". The
  // switch's note says the recovery key stands in for a YubiKey, not that
  // none is at hand: the switch is offered at a blocked PIN and under the
  // password asked alone, with the YubiKey still in the reader (ruled
  // 2026-11-06, R8 and R9; it read "since no YubiKey of this vault is at
  // hand" until then).
  //
  // instead: any act begun again with Use recovery key instead (ruled
  // 2026-11-29: every act offers it but the reveal), said once, with the act's own next
  // step after it where it has one (lib/rekey.ts recoveryNoteOf).
  recoveryNote: {
    verify: "The backup's recovery key. Nothing here changes.",
    import: "The copy's own recovery key: it replaces this vault only once it opens.",
    records: "This vault's recovery key first, if the file is a copy of this vault; if it does not open the file, the file's own recovery key is asked for next.",
    instead: "Your recovery key proves it is you instead of a YubiKey.",
    enroll: "Your recovery key proves it is you instead of a YubiKey. The new YubiKey comes next.",
    enrollRecovery: "Your recovery key proves it is you instead of a YubiKey. The new recovery key comes next.",
    choosePassword: "Your recovery key proves it is you instead of a YubiKey. You choose the password next.",
    remove: "One of this vault's recovery keys proves it is you, since the YubiKey being removed is not asked for.",
    only: "This vault has only its recovery keys, so one of them proves it is you.",
    nextMethod: " The new unlock method comes next.",
    // A vault never set up has one recovery key, and its Vault page adds
    // the first unlock method (vaultCopy.setupLine): one is singular.
    onlyOne: "This vault has only its recovery key, so it proves it is you.",
  } as Record<string, string>,
  recoveryRefused: {
    file: "That is not that file's recovery key. Check the digits against its paper.",
    records: "That recovery key was refused. Check the digits against the sheet they were printed on.",
    vault: "That is not this vault's recovery key. Check the digits against the paper.",
  },
  // The note under a password being chosen: the lock screen's create and
  // first unlock method, the panel's new unlock method, the entangle acts.
  choosePasswordNote: "Longer is better; a passphrase of several words is best.",
  chooseMethodPasswordNote: "The new unlock method's password. Longer is better; a passphrase of several words is best.",
  chooseVaultPasswordNote: "Every YubiKey in this vault will ask for it. Longer is better; a passphrase of several words is best.",
  // A slot that asks for more than one touch counts them.
  touchCount: (n: number): string => `Touch ${n} on this YubiKey`,
  // A backup check's outcome, one wording on the lock screen and in the
  // panel (it read "Opens. …" in the panel).
  verified: (archives: number): string => `The backup opens. ${plural(archives, "archive")} inside.`,
};

// doneTitleOf is the end of a dialog's ceremony, what is now true (APP.md
// §6, Controls), by kind and whether the act re-keyed (CeremonyState.rekey);
// a replacement always re-keys, and one key is singular (keepCount).
// Undefined where the end is the generic "Done" (turning the password on
// or off without a re-key).
export function doneTitleOf(c: { kind: string; rekey?: boolean; keepCount?: number }): string | undefined {
  if (c.kind === "replace") return (c.keepCount ?? 0) === 1 ? ceremonyCopy.doneRekeyed.replaceOne : ceremonyCopy.doneRekeyed.replace;
  return (c.rekey ? ceremonyCopy.doneRekeyed[c.kind] : undefined) ?? ceremonyCopy.doneTitle[c.kind];
}

// phaseLeadOf is the lead once the proof has passed, by the act's phase
// (CeremonyState.phase); undefined during the proof, where the panel says
// it is checking that it is you.
export function phaseLeadOf(c: { kind: string; rekey?: boolean; phase?: string; keepCount?: number }): string | undefined {
  if (c.phase === "backup") return ceremonyCopy.phaseLead.backup;
  if (c.phase !== "commit") return undefined;
  if (c.kind === "replace" && c.keepCount === 1) return ceremonyCopy.phaseLead.replaceRekeyOne;
  // An enrolment's commit says what its second half's wait already says: a
  // recovery key's enrolment has no second half, and would otherwise read
  // "Checking that it is you…" while its new unlock method is written (the
  // core sets the phase for every act that changes the unlock methods).
  if (c.kind === "enroll") return lockCopy.derivingLead.adding;
  return ceremonyCopy.phaseLead[c.rekey ? `${c.kind}Rekey` : c.kind];
}

// codeCopy is what an error code says. Every code has an entry; the test
// checks it.
export const codeCopy: Record<CodeKey, string> = {
  [Code.CodeInternal]: "Something went wrong inside Enfold. The log in the data folder has the details.",
  [Code.CodeNoVault]: "No vault is open.",
  [Code.CodeVaultLocked]: "The vault is locked.",
  // The reopen banner's line (ruled 2026-10-17): what happened, then what
  // to do, naming what is reopened — the lock screen's broken panel says
  // it over *Reopen the vault*, the page's banner over *Reopen*.
  [Code.CodeVaultBroken]: "A save could not be confirmed. Reopen the vault to see which version was kept.",
  [Code.CodeVaultBusy]: "The vault file is open in another Enfold. Close it first.",
  // The three tampered codes say the same thing on a main surface: the
  // remedy is one, and which check failed is the Details dialog's and
  // the log's (technicalCopy.tamperedWhy, ruled 2026-10-17).
  [Code.CodeVaultTampered]: "This vault file does not match itself, so changes to it are off. Replace it with a copy you trust.",
  [Code.CodeTamperedHash]: "This vault file does not match itself, so changes to it are off. Replace it with a copy you trust.",
  [Code.CodeTamperedGeneration]: "This vault file does not match itself, so changes to it are off. Replace it with a copy you trust.",
  // Since Revision 2 no unlock method is left holding an old key: this is
  // the vault file's second superblock copy, damaged (FORMAT.md §5); the
  // format words are technicalCopy.staleWhy.
  [Code.CodeVaultStale]: "Part of the vault file was damaged, and Enfold used its spare copy. The next change repairs it.",
  [Code.CodeVaultNotFound]: "The vault file was not found.",
  [Code.CodeVaultInvalid]: "This is not a vault file, or it is damaged.",
  [Code.CodeVaultExists]: "A vault, or a file, is already at that place. Replacing it must be confirmed first.",
  [Code.CodePasswordShort]: "The password must be at least 8 characters.",
  [Code.CodeVaultUnlocked]: "Lock the vault first.",
  [Code.CodeSettingsUnsaved]: "The vault's place could not be recorded in the settings. Check the data folder is writable, or Enfold may open the previous vault next time.",
  [Code.CodeSetupNeeded]: "This vault has only its recovery key so far. Finish setting it up first.",
  // A retirement still owed (FORMAT R41, ruled 2026-10-27): one cause,
  // true wherever the owed state came from (a change, a re-key alone, an
  // older file's first unlock here, earlier versions of the list of
  // archives alone), and every act that waits for it. It reads right as
  // the standing notice and as the refusal of a held act.
  [Code.CodeRetireOwed]: `Enfold has not finished clearing the vault file's earlier state. Until it has, ${retireHeld}`,
  // Finish setting up refused before its ceremony while the vault's
  // password is on: its first unlock method cannot be written then, and a
  // recovery key and the Vault page can (ruled 2026-10-27). The lock
  // screen's greyed Finish setting up… says it too.
  [Code.CodeSetupPasswordOn]: "This vault's password is on, so its setup cannot be finished here. Unlock with a recovery key, then add a YubiKey on the Vault page.",
  [Code.CodeArchivesOpen]: "Close the open archives first: their saves would land in the wrong vault.",
  [Code.CodeNeedsUnlock]: "Unlock the vault first.",
  [Code.CodeAuth]: "That did not open the vault.",
  [Code.CodeNoSlot]: "None of this vault's unlock methods matches.",
  [Code.CodePasswordNeeded]: "This YubiKey also needs the vault's password.",
  [Code.CodeInvariant]: "At least 2 unlock methods are always kept, one of them a recovery key.",
  // Met where a YubiKey would join a vault with a standalone password,
  // which the core refuses before any card work (ruled 2026-11-07); the
  // way there is the switch, on the password's card.
  [Code.CodeSlotPolicy]: "A YubiKey cannot be added beside a password that opens the vault by itself. Use Switch to a YubiKey… on the password's card.",
  [Code.CodeDuplicateSlot]: "This YubiKey is already one of this vault's unlock methods.",
  // Met before any card work when the vault file has no room for one more
  // unlock method (FORMAT.md §4: 32 records, or §6's 128 KiB), since
  // 2026-11-07 (the switch audit's finding 3).
  [Code.CodeSlotsFull]: "This vault has as many unlock methods as it can hold. Remove one first.",
  [Code.CodeNoRecoverySlot]: "A vault always keeps a recovery key.",
  [Code.CodeSlotNotFound]: "That unlock method no longer exists.",
  [Code.CodeEscrowMissing]: "The vault keeps no copy of this recovery key. Add a new recovery key, then remove this one.",
  [Code.CodeEscrowMismatch]: "The vault's copy of this recovery key does not match the key itself, so it is not shown.",
  [Code.CodeRecoveryPlace]: "Not there: keep the recovery key out of Enfold's own folder and the vault's, and give it a file name of its own.",
  [Code.CodeVaultKept]: "This PC already has its vault, and Enfold keeps a single one. Replace it with a copy instead; only a damaged vault is rebuilt.",
  // Never worded as damage (APP.md §13). "A later version of this one" is
  // a backup from a generation this vault no longer keeps — a vault rolled
  // back to an older copy; technicalCopy.notThisVaultWhy says so.
  [Code.CodeNotThisVault]: "This vault cannot open that file: it belongs to another vault, or to a later version of this one. Its own recovery key opens it.",
  [Code.CodeConflict]: "The vault changed under Enfold. Reopen it.",
  [Code.CodeIndeterminate]: "A save could not be confirmed. Reopen the vault to see which version was kept.",
  [Code.CodeCeremonyRunning]: "An unlock is already in progress.",
  [Code.CodeReleasing]: "The YubiKey is being released; try again in a moment.",
  [Code.CodeNoCeremony]: "Nothing is waiting for that.",
  [Code.CodeStalePrompt]: "That prompt has passed.",
  [Code.CodeCancelled]: "Cancelled.",
  [Code.CodeTokenNoService]: "The Smart Card service is not running. Windows starts it when a YubiKey is plugged in; if it stays off, start the Smart Card service.",
  [Code.CodeTokenNoReader]: "No YubiKey is attached.",
  [Code.CodeTokenNoCard]: "The YubiKey went away. Insert it again to go on.",
  [Code.CodeTokenBusy]: "Another program holds the YubiKey.",
  [Code.CodeTokenNoPIV]: "This device has PIV turned off, or it is not a YubiKey.",
  [Code.CodeTokenUnsupport]: "This YubiKey's firmware is too old (5.3 or later is needed).",
  [Code.CodeTokenNoKey]: "This YubiKey is not one of this vault's unlock methods.",
  [Code.CodeTokenNotUsable]: "This YubiKey is not set to need both a PIN and a touch, so Enfold will not use it.",
  [Code.CodeTokenPIN]: "Wrong PIN.",
  [Code.CodeTokenProof]: "The YubiKey did not prove itself: what it computed does not match its own public key. It was not added.",
  [Code.CodeTokenPINBlocked]: "The PIN is blocked. Use your recovery key.",
  [Code.CodeTokenPINAgain]: "The YubiKey asks for the PIN again.",
  [Code.CodeTokenTouch]: "The YubiKey was not touched in time. Try again, and touch it when it blinks.",
  [Code.CodeTokenPending]: "The YubiKey is still answering the cancelled request. Touch it, or pull it out, to end that now.",
  // The touch is kept for five minutes so that a wrong password costs no
  // second one; past that the ceremony ends where a cancel ends it and the
  // lock screen carries this line (APP.md §2.2, the ruling of 2026-09-08).
  [Code.CodePasswordDeadline]: "The password was not given within 5 minutes; unlock again with the YubiKey.",
  [Code.CodeTokenTooMany]: "Too many operations on one YubiKey. Start again.",
  [Code.CodeTokenReset]: "The YubiKey was released but could not be reset, so it may still be PIN-verified.",
  // A status notice, never an error (warningCopy says it through here): the
  // YubiKey a key was just made on took the factory management key. It
  // says what the setting is and the way out, and nothing about the
  // YubiKey being broken; it stands among the vault's notices until the
  // lock (the owner's ruling 5 a of 2026-12-07, FORMAT Revision 3, its
  // words; APP.md §2.2).
  [Code.CodeTokenFactoryKey]: "This YubiKey still has its factory management key, so anyone who holds this YubiKey can change what it stores. Set your own with Yubico's software.",
  // A slot here is the YubiKey's own (PIV), the word Yubico's tools show,
  // not the vault's: strings.test.ts lists these as exceptions.
  [Code.CodeTokenOccupied]: "That slot on the YubiKey holds something already.",
  // A YubiKey with no free slot of the ones Enfold uses, refused before
  // anything is asked of it (Amendment A of FORMAT Revision 3, the owner's
  // words of 2026-12-07: "when it is full, only tell the user and suggest
  // Yubico Authenticator; no option to delete"). Enfold never deletes or
  // overwrites a key. From firmware 5.7 one key can be deleted from a
  // slot, so the way out names the tool and the slots that help (9a, 9c
  // and 9e do not); an older YubiKey's keys can only be overwritten or the
  // whole PIV application reset, which no screen suggests, so its words
  // name no tool. Two sentences, a bar's most (rule 2), and no run of four
  // words with the management key's step, which can follow in one Switch.
  [Code.CodeTokenFull]: "Every slot Enfold can use on this YubiKey is taken, and Enfold overwrites nothing. Use another YubiKey, or free slot 9d or one of 82 to 95 with Yubico Authenticator.",
  [Code.CodeTokenFullFixed]: "Every slot Enfold can use on this YubiKey is taken, and Enfold overwrites nothing. Use another YubiKey.",
  // A YubiKey that refused to make the key, or whose made key reads back as
  // one Enfold may not use (the owner's ruling 4 of 2026-12-07, its
  // words). In Switch to a YubiKey… the button beside it is Use another
  // YubiKey; elsewhere the act ends here and the sentence is the way out.
  [Code.CodeTokenCannotMake]: "This YubiKey cannot make the key Enfold needs. Use another YubiKey.",
  [Code.CodeTokenNoMgmtKey]: "The YubiKey stores no PIN-protected management key.",
  [Code.CodeTokenMgmtKey]: "The management key was refused.",
  [Code.CodeTokenTwoKeys]: "Two YubiKeys are inserted. Remove one.",
  [Code.CodeArchiveNotOpen]: "The archive is not open.",
  [Code.CodeArchiveOpen]: "The archive is already open.",
  // Not a state the user can be in since 2026-09-09 — an archive is clean
  // between operations — but the code stands for the archive layer's
  // "a transaction is already open on this handle", which is a bug.
  [Code.CodeArchiveDirty]: "Something went wrong inside Enfold: an operation was begun on an archive that already had one. The log in the data folder has the details.",
  [Code.CodeArchiveBusy]: "The archive is busy with another operation.",
  [Code.CodeArchiveCompacting]: "The archive is being compacted.",
  [Code.CodeArchiveNeedsReopen]: "The archive needs to be reopened.",
  [Code.CodeArchiveKey]: "This vault cannot open this archive.",
  [Code.CodeArchiveReadOnly]: "The archive is read-only.",
  [Code.CodeArchiveNotFound]: "The archive is not in this vault.",
  [Code.CodeArchiveInvalid]: "The file is not an archive, or it is damaged.",
  // The archive layer creates with O_EXCL: Enfold never overwrites a file
  // it did not make, whatever the save dialog's own replace prompt said
  // (APP.md §3, §6).
  [Code.CodeArchiveExists]: "A file is already there. Enfold never overwrites; choose another name.",
  [Code.CodeArchiveMissing]: "The archive file is not where the vault last saw it.",
  // The copy-mismatch banner (ruled 2026-10-17): what it is likely to be,
  // then what the next save does.
  // The command that also makes it the current one is named, since the
  // fingerprint is what tells the copies apart (direction 9).
  [Code.CodeArchiveCopyMismatch]: "This is not the copy the vault saved last; maybe an older backup. Your next save, or Refresh fingerprint, makes it the current one.",
  [Code.CodeArchiveForgotten]: "This archive is forgotten. Restore it to use it again; 30 days after it was forgotten it can no longer be opened.",
  [Code.CodeArchiveNotThisOne]: "The file there is not this archive: another archive, or a copy someone made. Nothing was deleted.",
  [Code.CodeArchiveUnreachable]: "The folder that file is in could not be reached. Nothing was deleted and nothing was forgotten.",
  [Code.CodeArchiveDeleteFailed]: "The file is this archive, and it could not be deleted. Nothing was forgotten: the archive is forgotten only once its file is gone.",
  // The two refusals of a file opened from Explorer (APP.md §14): an
  // archive whose keys are somewhere else — the page offers *Import
  // archives from a backup…* beside this line — and a file that is not one
  // at all.
  [Code.CodeKeyNotInVault]: "This archive is not in your vault.",
  [Code.CodeNotAnArchive]: "That file is not an Enfold archive, or it could not be read.",
  // The line without the path, for a list. What the InfoBar says names the
  // file the handle is on (openElsewhereText).
  [Code.CodeOpenElsewhere]: "This archive is already open from another file. Close it there first.",
  [Code.CodeDescriptionLong]: "The description is too long: at most 1 024 bytes.",
  [Code.CodeArchiveName]: "That name cannot be used: a name is needed, and at most 1 024 bytes of text.",
  [Code.CodeFileExists]: "Something with that name is already there.",
  [Code.CodeFileNotFound]: "That is no longer in the archive.",
  [Code.CodeFileName]: "That name cannot be stored.",
  // The three per-item codes of the tree (APP.md §3, FORMAT.md R39).
  [Code.CodeKindMismatch]: "A file and a folder never replace one another. Skip it, or keep both.",
  [Code.CodeMoveIntoSelf]: "A folder cannot be moved into itself, or into anything inside it.",
  [Code.CodeTreeBounds]: "That would put it too deep, or give it a name too long to store: at most 255 folders down, and 4 096 bytes of joined name.",
  [Code.CodeSourceChanged]: "The source file changed while it was being read.",
  [Code.CodeSourceIsVault]: "Enfold's own folder and the vault file are not yours to put in an archive, or to write over. Choose somewhere else.",
  [Code.CodeContentHash]: "The file's content does not match its record.",
  [Code.CodeNoSpace]: "Not enough space.",
  [Code.CodeDictInUse]: "The dictionary is still in use.",
  [Code.CodeOpNotFound]: "That operation is gone.",
  [Code.CodeOpCancelled]: "Cancelled.",
  [Code.CodeOpCommitting]: "The operation is already being saved; it will finish.",
  [Code.CodeOpRunning]: "An operation is still writing the vault. Wait for it to finish.",
  // The cap cannot be extended (APP.md §2.2): the way out is a fresh session.
  [Code.CodeTooSlow]: "This would not finish before the session ends. Lock and unlock to start a fresh session, then try again.",
  // A move commit of a reclaim failed — the core's own after an edit, or
  // the user's *Reclaim space*: the edit itself is saved, a cheap run is
  // taken up by a later commit and a larger one waits for *Reclaim space*
  // again (APP.md §2.3). Never "the edit failed".
  [Code.CodeReclaimIncomplete]: "Saved. Reclaiming space did not finish.",
  // *Reclaim space* when the last whole plan says no move gives anything
  // back (APP.md §2.3): what unused space there is, only Compact reaches.
  [Code.CodeNothingToReclaim]: "Moving files would give no space back. Only Compact reaches the unused space that is left.",
  // Compact refused before it writes (ruled 2026-11-04). The dialog says it
  // with the figures the error carries; this is the line without them.
  [Code.CodeCompactNoSpace]: "There is not enough free space on the drive for the compacted copy.",
  // The two refusals of a destination (APP.md §3, ruled 2026-09-10): the
  // final name refused on placement, where a shorter one may do, and the
  // folder's path, where no name helps. The page asks per record in its
  // own words (refusedCopy); these are the codes' lines for a list.
  [Code.CodeDestinationLink]: "A link stands where this folder would go. An extract never follows one out of its destination.",
  [Code.CodeFileNameRefused]: "The destination cannot take a name this long.",
  [Code.CodeFilePathRefused]: "The folder's path is too long for this destination.",
  // The drag out of the window (APP.md §3): no native drag can run here,
  // or one is already running.
  [Code.CodeDragUnsupported]: "Dragging files out of the window is not available.",
  [Code.CodeDragBusy]: "Another drag is still running.",
  [Code.CodeParams]: "Enfold refused the request.",
  [Code.CodeIO]: "A file could not be read or written.",
  [Code.CodeSweptPlace]: "Enfold clears out that place by itself, so a file kept there would be lost. Choose somewhere else.",
};

// Shell warnings are codes the core does not define.
const extraCodes: Record<string, string> = {
  "shell.lock_detection_unavailable": "Workstation-lock detection is unavailable; Enfold polls instead and may lock a few seconds late.",
  "vault.timeouts_clamped": "The vault's stored timeouts were outside the permitted range and were replaced by the defaults.",
  // The envelope left behind by a rotation (FORMAT.md R33), in the verb
  // table's words.
  "archive.envelope_stale": "An archive's file still names its old key after a re-key; re-keying it again repairs it.",
};

// codeText is a code's copy. A code with none — one the core gained
// before its words were written — is never shown raw as "Error: <code>":
// the line says something went wrong, keeps the code for whoever reads
// the log, and says where the log is (ruled 2026-10-14).
export function codeText(code: string | undefined): string {
  if (!code) return "";
  return (codeCopy as Record<string, string>)[code] ?? extraCodes[code] ?? unknownCodeText(code);
}

export function unknownCodeText(code: string): string {
  return `Something went wrong (${code}). The log in the data folder has the details.`;
}

// unknownCodeParts splits a line that carries the fallback around its
// code — before, the code, after — so the place that renders it can set
// the code in muted mono (InfoBars.svelte); null for every other line. The
// fallback may stand after a prefix, as an operation's name does in its
// InfoBar (ops.ts opErrorLine).
export function unknownCodeParts(text: string): [string, string, string] | null {
  const lead = "Something went wrong (";
  const m = /Something went wrong \(([^()\s]+)\)\. The log in the data folder has the details\./.exec(text);
  if (!m) return null;
  const at = m.index + lead.length;
  return [text.slice(0, at), m[1], text.slice(at + m[1].length)];
}

// lockedOpenText is the locked banner's sentence on the Archives page and
// the Archive page (direction 9, ruled 2026-10-18): what an archive left
// open after a lock still is — decrypted, and still saving, since every
// operation commits to the archive file and owes the vault its receipt
// (APP.md §2.3, "What stays usable after a lock"). One archive is named;
// several are counted. With none open the page is not shown (App.svelte
// showLock), so the bare first sentence is only ever a moment's.
export function lockedOpenText(names: readonly string[]): string {
  return leadText(lockedOpenLead(names));
}

// A banner's sentence split where it is drawn: `head`, the first sentence,
// set strong, then `rest` (direction 9's mock, ruled 2026-10-18: a bar
// opens with what happened, in the strong weight, as the backups card's
// status does). The split is the copy's own, never a search for ". ",
// since an archive's name may hold one.
export interface Lead {
  head: string;
  rest: string;
}

export function leadText(l: Lead): string {
  return l.rest ? `${l.head} ${l.rest}` : l.head;
}

export function lockedOpenLead(names: readonly string[]): Lead {
  const head = "The vault is locked.";
  if (names.length === 0) return { head, rest: "" };
  if (names.length === 1) return { head, rest: `${names[0]} is still open: decrypted, and changes to it are still saved.` };
  return { head, rest: `${plural(names.length, "archive")} are still open: decrypted, and changes to them are still saved.` };
}

// ---- The archive page's own lines (APP.md §2.3, §6, ruled 2026-09-10) --
//
// The locked banner names what the lock left open (direction 9): the
// archive is still decrypted and still saves, which "stays open while you
// are here" did not say. The two titles are what stops *Delete archive…*,
// said on the button itself, and the third is what the kill switch does
// that leaving does not. *Force close* stands in the head only while the
// archive drains after its *Close* (APP.md §2.3, ruled 2026-10-18), and its
// title says what still holds it.
export const archivePageCopy = {
  lockedBanner: (name: string): string => lockedOpenText([name]),
  lockedBannerLead: (name: string): Lead => lockedOpenLead([name]),
  forceCloseServing: "A preview is still being served from this archive. Force close stops it and closes the archive now.",
  forceCloseRunning: "An operation is still running on this archive. Force close cancels it and closes the archive now.",
  closing: "This archive is closing. Nothing more can be done in it.",
  // Said beside the head's *Force close* while the archive drains (the
  // final shoot of phase 4a): why the page still stands after its Close.
  drainingRunning: "Closes when its operation ends",
  drainingServing: "Closes when the preview ends",
  deleteNeedsUnlock: "Unlock the vault first: the record is the vault's.",
  deleteTampered: "This vault file does not match itself, so changes to it are off.",
  // A greyed command's title says why it is greyed (APP.md §6).
  extractNothing: "This archive holds nothing yet",
  renameNeedsOne: "Select one item to rename",
  deleteNeedsSome: "Select what to delete",
  extractNeedsSome: "Select what to extract",
  // A row menu's greyed item while the archive drains after its *Close*
  // (direction 7): the toolbar's closing title in a few words, since the
  // menu says it under every item it stops.
  menuClosing: "This archive is closing",
  // The blank area's *Paste* (ruled 2026-10-26; lib/paste.ts): greyed with
  // this when the clipboard names no files, and — files cut in Explorer —
  // saying under it that a paste never deletes the originals: a cut is
  // added as copied.
  nothingToPaste: "Nothing to paste",
  pasteKeepsOriginals: "The originals stay where they are",
  // The foot's note (direction 3, phase 4a): the folder shown and its count;
  // the archive's figures moved to the pane at rest.
  foot: (folder: string, n: number): string => `${folder} · ${plural(n, "item")}`,
  // The head's crumbs (ruled 2026-10-14 and 2026-10-18): the path from the
  // archive's name, the folders that did not fit behind one ellipsis.
  crumbsLabel: "Location",
  folded: (n: number): string => `${plural(n, "folder")} in between`,
  // The toolbar's two menus at its right: More, which holds *Delete
  // archive…* (the Archives list's row menu offers it too), and View.
  more: "More",
  view: "View",
  previewPane: "Preview pane",
  // An empty folder (direction 3): named, with both ways to fill it under
  // the line and the drop said last, in the caption.
  emptyTitle: (folder: string): string => `${folder || "This folder"} is empty`,
  emptyDrop: "or drop files here",
};

// The busy archive (APP.md §6; the busy-archive study and the user's
// rulings of 2026-11-03). One archive does one thing at a time (§2.3): an
// operation holds the archive for its whole run, and the short calls wait
// behind it, so while one runs the page greys what would wait or start a
// second and says what it waits for, in these words.
export const busyCopy = {
  // A greyed command's reason, as its title or a menu item's second line:
  // the operation's name without the archive, then the wait — "Adding 20
  // files… wait for it to end", "Compacting… wait for it to end".
  reason: (label: string): string => `${label}… wait for it to end`,
  // The name of an add, a replace or an extract whose count is not planned
  // yet (lib/ops.ts busyLabel): "Adding files", never a bare verb.
  adding: "Adding files",
  replacing: "Replacing files",
  extracting: "Extracting files",
  extractingItems: "Extracting items",
  // The plate on the list's veil, under the operation's name with the
  // archive, while files from outside are held over a busy list: the drop
  // is refused, and this is when it will be taken.
  dropHere: "Drop here when it ends",
  // The callout at the foot's running line (one line, a sentence): a paste
  // read while the archive is busy, and a drop that still arrived, the
  // operation having begun between the last hover and the release.
  pasteAgain: "Paste again when it ends.",
  dropAgain: "Drop again when it ends.",
  // The empty folder's caption while an add fills it, in place of "or drop
  // files here".
  appearing: "The files appear here once they are added",
  // Delete archive…'s body while an operation runs on the archive, above
  // the name to type: the delete is the one command that does not wait,
  // and it says what it stops.
  deleteStops: (label: string, more = 0): string =>
    more > 0 ? `${label} and ${plural(more, "other operation")} are still running. Deleting stops them first.` : `${label} is still running. Deleting stops it first.`,
};

// typePlural is a file type said of every file of it: "PDF documents",
// "disc images", "Go source files". The type's own name is the strings
// table's (typeLabel); a name that is a mass noun or ends in y takes
// "files" rather than an s, and a first word that is not a name — not an
// acronym, a product or a format — is lower-cased mid-sentence.
const massEnds = new Set(["data", "source", "text", "audio"]);
const commonFirst = new Set(["disc", "application", "library", "icon", "settings", "style", "batch", "shell", "raw", "bitmap", "web", "log", "text", "rich", "file"]);
export function typePlural(label: string): string {
  const words = label.split(" ");
  const last = words[words.length - 1].toLowerCase();
  if (commonFirst.has(words[0].toLowerCase())) words[0] = words[0].toLowerCase();
  const said = words.join(" ");
  return massEnds.has(last) || last.endsWith("y") ? `${said} files` : `${said}s`;
}

// The Archive page's pane (direction 3, phase 4a; lib/archpane.ts): at
// rest it describes the folder shown — "3 items · 9.3 KB", the bytes only
// once every row is on hand — and the archive; with several selected it
// counts them; with one it previews it. A file it cannot preview is said
// as a fact of its type, and *Extract…* stands as an action of its own,
// never as the cure for a missing preview.
export const paneCopy = {
  // An empty folder is "0 items", with no size beside it to say.
  figures: (n: number, total: number | null): string => (total === null || n === 0 ? plural(n, "item") : `${plural(n, "item")} · ${bytes(total)}`),
  // After the Unused space figure, when only a whole-file Compact reaches
  // the unused space (the pane's row, SpaceBar.svelte spaceRow): Compact
  // is the Archives page's.
  compactHint: "(Compact to reclaim)",
  noPreview: (name: string): string => {
    const label = typeLabel(name, false);
    return label === plainFileType ? "No preview for this file" : `No preview for ${typePlural(label)}`;
  },
  folderInside: (size: string): string => `Folder · ${size} inside`,
  previewFailed: "The preview could not be loaded",
  // A file selected while the archive drains after its Close, which the
  // pane does not ask for (every read would answer archive.not_open): the
  // row menu's words for it.
  closing: archivePageCopy.menuClosing,
  extractSome: (n: number): string => `Extract ${plural(n, "item")}…`,
};

// The viewer (direction 7, Explorer's habits; lib/viewer.ts): a file
// looked at large inside the window — its name, its place among the
// folder's files the viewer can show ("4 of 13"), the facts in one
// caption line, *Extract…* and the close. A kind the WebView cannot show
// says so as a fact of its type, in the pane's own words (paneCopy.noPreview).
export const viewerCopy = {
  label: (name: string): string => `Viewing ${name}`,
  counter: (at: number, of: number): string => `${at} of ${of}`,
  close: "Close (Esc)",
  previous: "Previous (←)",
  next: "Next (→)",
  // Under a text cut at the pane's cap (lib/viewer.ts PREVIEW_TEXT_CAP).
  truncated: "Only the first 64 KB are shown here.",
};

// Move to… (direction 7; lib/movetree.ts): the title counts what moves or
// names the one item, the tree says why a folder cannot take the move,
// and the line under it says where the move goes.
export const moveToCopy = {
  title: (n: number, name = ""): string => (n === 1 && name ? `Move ${name} to…` : `Move ${plural(n, "item")} to…`),
  tree: "Folders",
  alreadyHere: "Already here",
  intoItself: "A folder cannot move into itself",
  reading: "Reading the folder",
  cut: (limit: number): string => `More than ${limit} items: some folders are not shown`,
  open: (name: string): string => `Open ${name}`,
  to: (path: string): string => `To ${path}`,
  pathSep: " › ",
  newFolderIn: (folder: string): string => `New folder in ${folder}`,
  create: "Create",
  move: "Move",
};

// ---- The rail (APP.md §6, Rail; directions 3, 6 and 10, ruled 2026-10-18) --
//
// The vault head names the vault and its state in the lock header's own
// words (lockCopy.header); the open archive is a row of its own under
// *Archives*, closed by its × — "Close Photos 2024" — and the compact
// rail's padlock says the vault, its state and what a press does.
export const railCopy = {
  label: "Main",
  archives: "Archives",
  vaultPage: "Vault page",
  // The vault head's name when there is no vault yet to name.
  noVault: "Vault",
  closeArchive: (name: string): string => `Close ${name}`,
  // An open archive's row while an operation runs on it (APP.md §6, Rail;
  // ruled 2026-11-03): its tooltip and its name say the archive and the
  // operation, "Photos 2024 · Adding 20 files", since the ring that stands
  // where its × stood says nothing to a reader.
  busyRow: (name: string, what: string): string => `${name} · ${what}`,
  openNav: "Open navigation",
  closeNav: "Close navigation",
  vaultButton: (name: string, word: string, act: string): string => [name, word, act].filter(Boolean).join(" · "),
};

// reclaimedText is what a finished *Reclaiming space* says: the bytes the
// file system got back — the archive's own shrinking (OpView.Returned) —
// said apart from the bytes the run moved, since the two are never the same
// figure (APP.md §2.3), and the archive, since the run may be the core's
// own and the foot is on another page: "Reclaimed 2.9 GB in Photos 2024".
// Its caller decides when there is anything to say (lib/foot.ts doneLine).
export function reclaimedText(returned: number, archive = ""): string {
  return `Reclaimed ${bytes(returned)}${archive ? ` in ${archive}` : ""}`;
}

// The unused space inside an archive's file and the two ways to give it
// back (APP.md §6, *Unused space*; the reclaim study's ruling of
// 2026-11-03): the Details dialog's block, the Archive page's row and the
// Archives page's panel. The space inside the file is never "free", which
// names only the disk's (ruled 2026-10-14); every figure is bytes()'s,
// handed in already written. The words are SpaceBar.svelte's to choose
// between (spaceBlock, spaceRow, panelLine).
export const spaceCopy = {
  title: "Unused space",
  // The share at the head's right: "6 % unused", "<1 % unused".
  share: (pct: string): string => `${pct} unused`,
  // The block's one line: the unused figure strong, then the rest.
  unusedOf: (size: string): string => ` unused of ${size}`,
  allBack: " · Reclaim space gives all of it back",
  someBack: (back: string): string => ` · Reclaim space gives back ${back}; only Compact reaches the rest`,
  // All of it is space a move cannot give back (a file larger than every
  // hole before it): Compact alone reaches it.
  noneBack: " · only Compact reaches it",
  underFloor: (size: string): string => `No unused space worth reclaiming · ${size}`,
  closed: "Open the archive to see its unused space.",
  // The legend: only the segments the bar draws. The unsplit segment of a
  // figure cut short or not planned yet is the unused space as a whole,
  // since what a run would give back is not known.
  legend: { live: "Archive data", back: "Reclaim gives back", only: "Only Compact reaches", unsplit: "Unused" },
  reclaim: "Reclaim space",
  reclaimHint: (move: string): string => `Moves about ${move} inside the file. Adding and extracting wait until it ends; you can cancel it.`,
  reclaimHintOpen: "Moves files inside the archive until no more space comes back. You can cancel it.",
  nothingToReclaim: "Nothing to reclaim",
  nothingBack: "Moving files would give nothing back",
  // Compact's hint: the core's figure (ArchiveStat.CompactNeeds, about
  // Size less FreeSpace) and the archive's drive; a closed archive has no
  // figure, so the file's size bounds it.
  compactHint: (needs: string, volume: string): string => `Rewrites the whole file; needs about ${needs} free on ${volume}`,
  compactHintClosed: (size: string, volume: string): string => `Rewrites the whole file; needs up to ${size} free on ${volume}`,
  // A drive the path does not name (a mount folder, another system's).
  itsDrive: "its drive",
  // The run, in the block: what it has moved of what it set out to, and
  // what has come back.
  running: (moved: string, total: string, back: string): string =>
    `Reclaiming space · ${total ? `${moved} of ${total}` : moved} moved · ${back} back so far`,
  // The pane's row and the panel's open facts: the link's title, and the
  // line in its place while a run goes on.
  linkTitle: (move: string): string => `Moves about ${move} inside the file`,
  // The link's title while the figure is pending or cut short: what the
  // run does, since how much it moves is not known (the judge's P1 table).
  linkTitleOpen: "Moves files inside the archive until no more space comes back",
  rowRunning: (back: string): string => `Reclaiming · ${back} back so far`,
  // The panel's collapsed line, after the name.
  reclaimable: (back: string): string => `${back} reclaimable`,
  panelRunning: "Reclaiming space",
};

// The drag out of the window in the layer's foot (APP.md §3, ruled
// 2026-09-11 after the first real drag; the foot since direction 4):
// there from the moment the drag starts, so that a staging over in an
// instant is a change inside a line already on the screen and never a
// line that flashes. The hover
// shows the label alone, *Dragging 2 items*, since nothing is chosen yet
// (ruled 2026-10-14); from the drop on it is *Extracting 2 items*, and
// the staging adds the bar, which moves by bytes and offers
// *Cancel*; and when the bytes are written the bar simply stays full, its
// *Cancel* greyed and no words of its own — from then on Explorer's own window
// is in front and the only control there is — until DoDragDrop returns and
// the foot moves on. A finished drag out that failed is named by the verb its
// InfoBar counts with (ops.ts opLabel).
export const dragOutCopy = {
  dragging: "Dragging",
  extracting: "Extracting",
  name: "Dragging out",
};

// The foot's words for a running operation (ops.ts opLabel),
// here so the glossary's walk sees them. A re-key is named by the verb
// its button says, *Re-key archive…* (commandCopy.rekeyArchive): one act,
// one name, in the foot and in its InfoBar (ruled 2026-10-17). The bare
// form stands when the archive's name is not known.
export const opCopy = {
  rekeying: "Re-keying",
  rekeyingArchive: "Re-keying archive",
  // *Refresh fingerprint* running: what it does, of which archive
  // (direction 9) — never "Verifying", which promised a check.
  refreshing: "Refreshing the fingerprint",
};

// ---- The foot as the status bar (direction 4, phase 3; APP.md §6) -------
//
// The layer's foot is where status lives: the running operation with its
// line, its bytes and the time left; the done line once it ends; the
// standing notices and the countdown on the right. Cancel and Stay
// unlocked are commands, so they are buttons; Show in Explorer and
// Details reveal something, so they are hyperlink buttons.
export const footCopy = {
  cancel: "Cancel",
  cancelling: "Cancelling…",
  // In the flyout, where a compaction's or a re-key's Cancel would stand:
  // neither is the user's to stop halfway (APP.md §2.3).
  runsToEnd: "Runs to the end",
  // The button after the latest operation when more than one runs.
  more: (n: number): string => `+${n}`,
  moreLabel: (n: number): string => `${plural(n, "more operation")} running`,
  flyoutLabel: "Running operations",
  bytesOf: (done: string, total: string): string => `${done} of ${total}`,
  minutesLeft: (m: number): string => `about ${m} min left`,
  underAMinute: "less than a minute left",
  details: "Details",
  stayUnlocked: "Stay unlocked",
  notices: (n: number): string => plural(n, "notice"),
  noticesLabel: "Notices",
};

// The done line (direction 4): one sentence for how an operation ended,
// said in the foot for 6 s on whichever page is up. Figures, the archive
// named, no full stop at the end, as a status bar says it; a stop is the
// user's own ending and says what is left, never "failed".
function wereWritten(n: number): string {
  return n === 1 ? "was" : "were";
}
export const doneCopy = {
  extracted: (n: number, dest: string): string => `Extracted ${plural(n, "file")} to ${dest}`,
  extractedOf: (n: number, of: number, dest: string): string => `Extracted ${n} of ${plural(of, "file")} to ${dest}`,
  extractStopped: (n: number, of: number, dest: string): string => `Stopped. ${n} of ${plural(of, "file")} ${wereWritten(n)} written to ${dest}`,
  extractStoppedNone: "Stopped. Nothing was written",
  added: (n: number, archive: string): string => `Added ${plural(n, "file")}${archive ? ` to ${archive}` : ""}`,
  addedOf: (n: number, of: number, archive: string): string => `Added ${n} of ${plural(of, "file")}${archive ? ` to ${archive}` : ""}`,
  addedFolders: (n: number, archive: string): string => `Added ${plural(n, "folder")}${archive ? ` to ${archive}` : ""}`,
  // An add whose only trouble is a folder's, nothing written (lib/foot.ts).
  addedNone: (archive: string): string => `Nothing was added${archive ? ` to ${archive}` : ""}`,
  replaced: (n: number, archive: string): string => `Replaced ${plural(n, "file")}${archive ? ` in ${archive}` : ""}`,
  replacedOf: (n: number, of: number, archive: string): string => `Replaced ${n} of ${plural(of, "file")}${archive ? ` in ${archive}` : ""}`,
  compacted: (archive: string): string => `Compacted ${archive || "the archive"}`,
  compactedBack: (archive: string, back: string): string => `Compacted ${archive || "the archive"}: ${back} given back`,
  refreshed: (archive: string): string => `Fingerprint refreshed${archive ? ` for ${archive}` : ""}`,
  rekeyed: (archive: string): string => `Re-keyed ${archive || "the archive"}`,
  draggedOut: (n: number): string => `${plural(n, "item")} left Enfold as ordinary files`,
  backupSaved: (path: string): string => `Backup saved to ${path}`,
  // An unlock method's Rename… (ruled 2026-11-29): its dialog closes, and
  // the foot says the name it now has.
  renamed: (name: string): string => `Renamed to ${name}`,
  checked: (probed: number, missing: number): string =>
    `Checked ${plural(probed, "archive")} · ${missing > 0 ? `${plural(missing, "file")} missing` : "all files present"}`,
  // A pass that measured no path (only local fixed drives are probed, APP.md
  // §13) says so, and claims nothing about presence.
  checkedNone: "No archive was checked",
  // A stop the user chose, by kind: what did not happen, in neutral ink.
  // An add keeps what its checkpoints committed (APP.md §2.3, ruled
  // 2026-11-03) and says how many, as a stopped extract does.
  addStopped: (n: number, of: number, archive: string): string => `Stopped. ${n} of ${plural(of, "file")} ${wereWritten(n)} added${archive ? ` to ${archive}` : ""}`,
  stoppedAdd: (archive: string): string => `Stopped. Nothing was added${archive ? ` to ${archive}` : ""}`,
  stoppedReplace: (archive: string): string => `Stopped. Nothing was replaced${archive ? ` in ${archive}` : ""}`,
  stoppedRefresh: (archive: string): string => `Stopped. The fingerprint${archive ? ` of ${archive}` : ""} was not refreshed`,
  // A reclaim keeps every commit it made (APP.md §2.3), so its stop says
  // what came back; nothing back says nothing more.
  stoppedReclaim: (archive: string, back: string): string => `Stopped reclaiming space${archive ? ` in ${archive}` : ""}${back ? ` · ${back} given back` : ""}`,
  // The user's *Reclaim space* that gave nothing back (APP.md §2.3): it
  // always says what came back, nothing included.
  reclaimedNone: (archive: string): string => `Reclaimed no space${archive ? ` in ${archive}` : ""}: the files that remain cannot move lower`,
  stoppedOther: (archive: string): string => `Stopped. ${archive || "The archive"} is as it was`,
};

// One verb set for a wait the user started (direction 4, the pending
// primitive), used only where the label gains something by it; elsewhere
// the label stays and the ring alone says the wait.
export const pendingCopy = {
  opening: "Opening…",
  deleting: "Deleting…",
  merging: "Merging…",
  saving: "Saving…",
  checking: "Checking…",
};

// The results dialog (APP.md §3, FileOutcome; direction 4): its title is
// the outcome, counted; each row the item's name, then the code's own
// copy after a colon.
function wasOrWere(n: number): string {
  return n === 1 ? "was" : "were";
}
export const resultsCopy = {
  notDone: (n: number, unit: string, verb: string): string => `${plural(n, unit)} ${wasOrWere(n)} not ${verb}`,
  skipped: (n: number, unit: string): string => `${plural(n, unit)} ${wasOrWere(n)} skipped`,
  notDoneAndSkipped: (n: number, unit: string, verb: string, skipped: number): string =>
    `${plural(n, unit)} ${wasOrWere(n)} not ${verb} and ${skipped} ${wasOrWere(skipped)} skipped`,
  folder: "folder",
  skippedReason: "Something of that name is already here, so it was skipped.",
  failedReason: "It could not be done.",
  copyDetails: "Copy details",
  copied: "Details copied",
  copyFailed: "The details could not be copied.",
  more: (n: number): string => `and ${n} more.`,
};

// ---- The extract dialog and what an `ask` comes back with (APP.md §3,
// §6, ruled 2026-09-10) ----------------------------------------------
//
// The four policies in the words the dialog offers them: *Keep both* is
// the `rename` policy, the incoming file numbered, and *Ask me about each
// conflict* is the one that comes back with a question.
export const policyLabels: Record<string, string> = {
  replace: "Replace",
  skip: "Skip",
  rename: "Keep both",
  ask: "Ask me about each conflict",
};

export const extractCopy = {
  policyLegend: "If a file is already there",
  // One info line above the band, on every extract (direction 9, ruled
  // 2026-10-18): true of any destination, and a check of the drive's type
  // would miss a synced folder. A sentence, not a gate.
  ordinaryFiles: "The extracted copies are ordinary files, outside Enfold's protection.",
  // One Extract… with a scope (direction 7): the title names the archive
  // (ruled 2026-10-17), and the scope line asks what first — the
  // selection, counted as the pane counts it (files and folders alike), or
  // everything. With nothing selected the first radio is greyed and keeps
  // its reason (archivePageCopy.extractNeedsSome).
  title: (archive: string): string => `Extract from ${archive || "this archive"}`,
  scopeLegend: "What to extract",
  scopeSelection: (n: number): string => (n <= 0 ? "The selected items" : n === 1 ? "The selected item" : `The ${n} selected items`),
  scopeAll: (archive: string): string => `Everything in ${archive || "this archive"}`,
};

// conflictTitle is the question asked first, in the shape of Explorer's
// own "Replace or Skip Files" (direction 7): the title counts and names
// the place — the extract's destination — and one conflict names the file.
export function conflictTitle(n: number, name: string, place: string): string {
  const where = place || "the destination";
  if (n === 1) return `A file named ${name} is already in ${where}`;
  return `${n} files with the same names are already in ${where}`;
}

// The question's three command rows (CommandRows), each a strong line and
// its consequence, of equal weight and none the accent: Replace, Skip and
// the compare list. `others` is what the extract wrote besides the
// conflicts, so the skip's consequence never speaks of a rest that is not
// there.
export const conflictCopy = {
  replace: (n: number): string => (n === 1 ? "Replace the file in the destination" : "Replace the files in the destination"),
  replaceSays: (n: number): string => (n === 1 ? "The file already there is overwritten." : `The ${n} files already there are overwritten.`),
  skip: (n: number): string => (n === 1 ? "Skip this file" : "Skip these files"),
  skipSays: (n: number, others: number): string => {
    const stay = n === 1 ? "The file stays as it is in the destination" : `The ${n} files stay as they are in the destination`;
    return others > 0 ? `${stay}; the rest were extracted.` : `${stay}.`;
  },
  decide: (n: number): string => (n === 1 ? "Compare both files" : "Let me decide for each file"),
  decideSays: (n: number): string => (n === 1 ? "See their dates and sizes side by side." : "Compare the two copies side by side."),
};

// The add collisions (APP.md §3, CheckNames), in the conflict question's
// shape (direction 7): the title counts what is already there by its kind
// and names the folder, the names follow (the first 6 and a count), then
// Replace · Keep both · Skip as command rows and Cancel in the band. A
// collision carries the two kinds only, so no size or date is said.
// A folder that meets a folder is not a clash: the add enters it and
// merges the two whatever the policy, and the policy reaches only the
// files inside (internal/app/ops.go planNodes). So the rows count and
// speak of the clashes alone — files that meet files, and a file that
// meets a folder — and a merge is said as one, with what the choice does
// inside it (lib/conflicts.ts collisionPlan puts these together).
export interface KindCount {
  files: number;
  folders: number;
}

function kindNoun(c: KindCount, n: number): string {
  if (c.folders === 0) return n === 1 ? "file" : "files";
  if (c.files === 0) return n === 1 ? "folder" : "folders";
  return n === 1 ? "item" : "items";
}

export const collisionCopy = {
  title: (c: KindCount, name: string, place: string): string => {
    const n = c.files + c.folders;
    const where = place || "this folder";
    if (n === 1) return `A ${kindNoun(c, 1)} named ${name} is already in ${where}`;
    return `${n} ${kindNoun(c, n)} with the same names are already in ${where}`;
  },
  // Each name's kind: what is here, what is being added when the two
  // differ, and a merge when two folders meet.
  kind: (isDir: boolean, existingIsDir: boolean): string => {
    if (isDir === existingIsDir) return existingIsDir ? "Folder; the two are merged" : "File";
    return existingIsDir ? "A folder here; a file is being added" : "A file here; a folder is being added";
  },
  andMore: (n: number): string => `and ${n} more`,
  // What a merge does, said once under the names: alone, the choice is
  // only for the files inside; beside clashes, it reaches inside too.
  mergeNote: (merges: number, clashes: number): string => {
    if (clashes === 0) {
      return merges === 1
        ? "The folder is merged with the one already here. The choice below is for any file inside it with the same name as one already there."
        : `The ${merges} folders are merged with the ones already here. The choice below is for any file inside them with the same name as one already there.`;
    }
    return merges === 1
      ? "The folder of the same name is merged with the one already here, and the choice below also applies to the files inside it."
      : `The ${merges} folders of the same names are merged with the ones already here, and the choice below also applies to the files inside them.`;
  },
  replace: (c: KindCount, place: string): string => {
    const n = c.files + c.folders;
    const where = place || "this folder";
    return n === 1 ? `Replace the ${kindNoun(c, 1)} in ${where}` : `Replace the ${n} ${kindNoun(c, n)} in ${where}`;
  },
  replaceSays: (n: number): string => (n === 1 ? "The copy already in the archive is overwritten." : "The copies already in the archive are overwritten."),
  // Replace's reason when a file and a folder meet (APP.md §3): kinds that
  // differ never replace one another, in either direction.
  replaceOff: "A file and a folder never replace one another.",
  keepBoth: "Keep both",
  keepBothSays: (n: number): string => (n === 1 ? "The new one gets a number in its name." : "The new ones get a number in their names."),
  skip: (c: KindCount): string => {
    const n = c.files + c.folders;
    return n === 1 ? `Skip this ${kindNoun(c, 1)}` : `Skip these ${kindNoun(c, n)}`;
  },
  skipSays: (c: KindCount, others: number): string => {
    const n = c.files + c.folders;
    const stay = n === 1 ? `The ${kindNoun(c, 1)} already here stays` : `The ${n} ${kindNoun(c, n)} already here stay`;
    return others > 0 ? `${stay}; the rest are added.` : `${stay}; nothing is added.`;
  },
  // The rows when every name is a merge: the choice is for the files
  // inside that meet files already there, which CheckNames cannot see.
  replaceInside: "Replace files with the same names",
  replaceInsideSays: "Those copies already in the archive are overwritten.",
  keepBothInsideSays: "The new ones get a number in their names.",
  skipInside: "Skip files with the same names",
  skipInsideSays: "Those copies already in the archive stay; the other files are added.",
};

// The compare list after Windows Explorer's: the two columns, the rule
// of the ticks said once over them, and its two buttons — *Continue*
// reading what it will do (compareGoText).
export const compareCopy = {
  title: "Which files do you want to keep?",
  fromArchive: "Files from the archive",
  inDestination: "Files already in the destination",
  keepBoth: "Tick both to keep both copies",
  cancel: "Cancel",
};

// skipSameText is the foot's tick, singular at one and empty at none —
// there is nothing to tick when no two copies match.
export function skipSameText(n: number): string {
  return n === 0 ? "" : `Skip ${plural(n, "file")} with the same date and size`;
}

// compareGoText is *Continue* as it reads (direction 7): what it will do
// with the ticks as they stand — "Extract 2, skip 1", "Extract 3", "Skip
// 3". A copy kept beside the one there is extracted too, under a number.
export function compareGoText(c: { replace: number; both: number; skip: number }): string {
  const extract = c.replace + c.both;
  if (extract === 0) return `Skip ${c.skip}`;
  if (c.skip === 0) return `Extract ${extract}`;
  return `Extract ${extract}, skip ${c.skip}`;
}

// retriesText is the count shown in the PIN's label row. The card is asked
// before the prompt, so the count is always known here; when the card is
// verified it cannot say, and the copy says that instead of a number. It
// never says "0". The last try is said by its ink and, on the lock screen,
// by the bar above the field (lockCopy.lastTry; ruled 2026-10-17: it read
// "1 attempt left — the last one" in the ink of the first).
export function retriesText(s: Pick<CeremonyState, "retries" | "retriesKnown" | "verified">): string {
  if (!s.retriesKnown || s.verified) return "Tries left unknown";
  if (s.retries <= 0) return "";
  return s.retries === 1 ? "1 try left" : `${s.retries} tries left`;
}

// tamperedCopy is the Tampered banner (APP.md §13): what happened and what
// to do, the same words whatever VaultStatus.TamperedReason says, since
// the remedy is one; the page carries *Replace with a copy…*. Which check
// failed — and the rule that, with no reason to hand, both causes are
// named, because guessing one would be a claim — moved to
// technicalCopy.tamperedWhy, the banner's "Why?" (ruled 2026-10-17).
// The last sentence answers the fear the first one raises (direction 9,
// ruled 2026-10-18): the freeze is the vault file's, and the archive
// files keep saving (APP.md §2.3).
export function tamperedCopy(reason?: string): string {
  return leadText(tamperedLead(reason));
}

// The same words split for the banner: what happened, strong, then the
// freeze and its limit.
export function tamperedLead(_reason?: string): Lead {
  return {
    head: "This vault file does not match itself, so it may have been changed outside Enfold.",
    rest: "Changes to the vault are off until you replace it with a copy you trust. Your archive files are not affected.",
  };
}

// warningCopy is what a status warning says in the banner.
export function warningCopy(code: string, reason?: string): string {
  switch (code) {
    case Code.CodeVaultTampered:
      return tamperedCopy(reason);
    case Code.CodeVaultStale:
      return codeCopy[Code.CodeVaultStale];
    case Code.CodeTokenReset:
      // Said only just after the failed release: the status drops it at the
      // next open of a card, which resets it, or at the next lock (APP.md
      // §2.2). How long it stays verified is not known, so no time is named.
      return "Your YubiKey could not be reset after release and may still be PIN-verified; remove it and plug it back in to be sure.";
  }
  return codeText(code);
}

// ---- The file list (APP.md §6, ruled 2026-09-10) -----------------------
//
// Four columns — Name, Size, Type, Modified — the `..` row that goes up
// one level, and what the header's checkbox and the list's empty states
// say. The column labels are one table so the Name cell can carry a
// hidden column's key beside its arrow.
export const columnLabels = {
  name: "Name",
  size: "Size",
  type: "Type",
  modified: "Modified",
};

export const listCopy = {
  up: "..",
  upLabel: "Up one level",
  tickAll: "Select everything in this folder",
  tickRow: (name: string): string => `Select ${name}`,
  // the header cell's tooltip says what the first click will do
  sortBy: (column: string): string => `Sort by ${column}`,
};

// The boot (APP.md §2.4): a first Status() that failed is a panel of its
// own (direction 9, ruled 2026-10-18) — the stage's mark, this heading, the
// code's own words, and three ways on: Retry, the data folder that holds
// the log, and the details copied for a report. The lock scene is never
// drawn on no evidence, and nothing of the vault is.
export const bootCopy = {
  title: "Enfold could not start",
  retry: "Retry",
  openFolder: "Open the data folder",
  copyDetails: "Copy details",
  copied: "Details copied",
  copyFailed: "The details could not be copied.",
  // What *Copy details* copies: the heading, the code, and when, in ISO
  // form so a report reads the same wherever it is pasted.
  details: (code: string, iso: string): string => `Enfold could not start · ${code} · ${iso}`,
};

// The close question (APP.md §2.3, ruled 2026-09-13): the close button
// never means "to the tray" until the user has said so, so the first close
// is cancelled and this is asked — one sentence, the two answers, and the
// tick that makes the answer the setting. Esc is neither: the window
// stays. The quiet line is there because the tick is a setting and the
// user should know where to undo it.
export const closeCopy = {
  title: "Close Enfold?",
  // The two answers in the order the buttons stand (ruled 2026-10-17).
  body: "Quit, or keep it running in the tray, ready to open?",
  tray: "Keep running in the tray",
  quit: "Quit",
  remember: "Remember my choice",
  inSettings: "You can change this in Settings.",
  // The quit question (APP.md §2.4; ruled 2026-11-03, the user's): a quit
  // asked for while an operation runs — the window's close under the Quit
  // setting, which never goes to the tray, or the tray's Quit — asks it,
  // with Quit and Keep running and no tray.
  quitTitle: "Quit Enfold?",
  keepRunning: "Keep running",
  // The quit question's corner button and Esc answer Keep running, not Cancel.
  keepRunningEsc: "Keep running (Esc)",
  // The sentence both questions add while an operation runs, naming the
  // latest begun and counting the rest, and what each answer does; tray
  // is the close question's, which offers the tray.
  stillRunning: (label: string, more: number, tray: boolean): string => {
    const one = more === 0;
    const what = one ? `${label} is still running.` : `${label} and ${plural(more, "other operation")} are still running.`;
    const stops = one ? "Quit stops it" : "Quit stops them";
    if (!tray) return `${what} ${stops}.`;
    return `${what} ${stops}; in the tray ${one ? "it goes" : "they go"} on.`;
  },
  // The same sentence once what it named has ended while the question
  // stood: the question stays until it is answered, and Quit then simply
  // quits.
  finished: (label: string, more: number): string =>
    more === 0 ? `${label} has finished.` : `${label} and ${plural(more, "other operation")} have finished.`,
};

// Opening an archive from Explorer (APP.md §14, decision 4): a
// double-click, an *Open with*, a path on the command line. Two of the
// three answers are said in place — the archive opens, or a file that is
// not one is an InfoBar — and the third is this dialog: the file *is* an
// Enfold archive and no record here holds its keys, so the one way on is
// *Import archives from a backup…*, and the file was not touched.
export const openCopy = {
  title: (name: string) => `Open ${name}`,
  // The code's own line, said once: the dialog is where it is read.
  keyNotInVault: codeCopy[Code.CodeKeyNotInVault],
  how: "Import it from a backup or another copy of this vault that has it. Nothing in the file was changed.",
  importRecords: "Import archives from a backup…",
  close: "Close",
};

// archive.open_elsewhere names the file the archive is already open from
// (APP.md §14): two copies of one archive, and the handle is on the other
// one. The whole path, not the leaf: the point is which of two files that
// look alike is the one being read.
export function openElsewhereText(path: string): string {
  return `This archive is already open from ${path}. Close it there first.`;
}

// purgedText is the InfoBar the purge raises at the end of an unlock (APP.md
// §13, ruled 2026-10-17): the consequence first, and in the user's words —
// it said "The key of … was dropped", the format's act on a main surface.
export function purgedText(names: string[]): string {
  return names.length === 1
    ? `"${names[0]}" was forgotten more than 30 days ago, so it can no longer be opened.`
    : `${names.length} forgotten archives can no longer be opened: ${names.join(", ")}. Each was forgotten more than 30 days ago.`;
}

// What a launch that named more than one file says about the rest: the
// first is opened and the others are named, the way the purge names the
// keys it dropped (APP.md §14, "the rest are named in a toast"). The
// names are leaves: the folder they came from is the one the user was
// standing in, and says nothing.
export function moreNotOpened(names: string[]): string {
  return `${plural(names.length, "more archive")} ${names.length === 1 ? "was" : "were"} not opened: ${names.join(", ")}. Enfold opens one at a time.`;
}

// The InfoBars (direction 4, phase 4b; InfoBars.svelte; APP.md §6,
// Notices): the region's name for a screen reader, the bar's close, whose
// title names Esc on the newest error, which the key closes, and the bars
// the page raises in words of its own.
export const noticeCopy = {
  label: "Notifications",
  close: "Close",
  closeEsc: "Close (Esc)",
  // A drop from outside the window that the page cannot place (APP.md
  // §3): on a page with no archive's list, at an archive other than the
  // one shown, or beside the list. It is refused with where to drop,
  // never retargeted at a folder the user did not aim at.
  dropNoArchive: "Drop files onto an open archive's file list.",
  dropOtherArchive: "Drop files onto the archive they belong in.",
  dropOffList: "Drop files onto the file list.",
  // Ctrl+V on the file list with no files on the clipboard (ruled
  // 2026-10-26): what a paste takes, and where it comes from.
  nothingToPaste: "Nothing to paste. Copy files in Explorer first.",
  // The folder the page stood in went — a Discard dropped it, a Delete
  // took an ancestor — and the page walked its crumbs upwards (APP.md §6):
  // its name as the page last had it, "That folder" when it had none, and
  // where the page stands now.
  folderWent: (name: string, now: string): string => `${name ? `"${name}"` : "That folder"} is no longer in the archive.${now ? ` Showing ${now}.` : ""}`,
};

// The Archives list (APP.md §6, §13; direction 6, phase 4a): one archive
// selected at a time — no checkboxes, every action here takes one — the
// details pane following it, and the vault's summary when none is.
export const archivesCopy = {
  // The page is the list of archives (direction 10): the vault's name is
  // the rail head's.
  title: "Archives",
  listLabel: "Archives",
  selectFirst: "Select an archive first.",
  selectedName: (name: string): string => `${name} selected`,
  enterOpens: (name: string): string => `Enter opens ${name}`,
  // The bottom panel the details become in a narrow body (APP.md §6,
  // refined 2026-09-12): the same eyebrow the side pane carries, and a
  // header that is the control — so its name is what a click will do,
  // and which archive it will do it for.
  panelLabel: "Selected archive",
  panelEyebrow: "Selected",
  panelShow: (name: string): string => `${name} — show the details`,
  panelHide: (name: string): string => `${name} — hide the details`,
  // Open file… (Ctrl+O) and the empty page's buttons (APP.md §13, §14,
  // ruled 2026-10-14): an .efd from anywhere, opened the way Explorer's
  // double-click opens it.
  openFile: "Open file…",
  openFileTitle: "Open an archive",
  emptyVault: "No archives in this vault yet",
  // The list's other empty states.
  noMatch: "No archive matches that.",
  allHidden: "No archives are shown. Hidden ones are listed under View › Show hidden, forgotten ones under View › Forgotten.",
  noneForgotten: "No archive is forgotten.",
  filter: "Filter archives",
  // The bar's two menus (direction 6): More, the selected archive's verbs
  // the bar has no room for and the ones that hide or destroy it; View,
  // what the list shows. Forgotten is a view of its own, like the Recycle
  // Bin, with its count, and a chip beside the title leads into it while
  // any record is forgotten.
  more: "More",
  view: "View",
  showHidden: "Show hidden",
  forgottenView: (n: number): string => `Forgotten (${n})`,
  forgottenPlain: "Forgotten",
  forgottenChip: (n: number): string => `Forgotten · ${n}`,
  forgottenChipOpen: "Show the forgotten archives",
  forgottenChipClose: "Show every archive again",
  forgottenNote: "A forgotten archive keeps its key for 30 days. After that its file cannot be opened.",
  // A forgotten row's second line: the day its key goes (FORMAT.md §18.2,
  // the thirty days direction 8's dialog names; lib/retention.ts).
  keptUntil: (when: string): string => `Key kept until ${when}`,
  // The pane with nothing selected (direction 6): the vault's summary,
  // its last backup and what the list marks missing.
  // Hidden ones are counted apart while the list does not show them, so
  // the figure squares with the title's "N archives shown".
  summary: (n: number, size: string, hidden = 0): string => `${plural(n, "archive")}${hidden > 0 ? `, ${hidden} hidden` : ""} · ${size}`,
  // While locked the core lists only what is open, so the head says
  // that and no figures (a count of the open ones is not the vault's).
  summaryLocked: (open: number): string => (open > 0 ? `Locked · ${plural(open, "archive")} open` : "Locked"),
  vaultFallback: "Vault",
  noneOpen: "No archives are open.",
  lastBackup: (when: string): string => `Last backup ${when}`,
  // The summary's way to a new backup: the Vault page's *Export backup…*,
  // started there (store.askExport); the line before it says what.
  exportLink: "Export…",
  missingRow: (name: string): string => `${name} — file missing`,
  // The name and the description, edited behind the pane's pencil
  // (direction 6) under the save bar, the one staged edit it is for.
  // Why a menu item is greyed, said under it (direction 6, lib/menu.ts
  // secondLine): the reason in a few words, since a menu says it of
  // every item it stops — the codes' own sentences stay the buttons'
  // titles. A phrase without a full stop, in the house form of every
  // greyed item's second line ("Select one item to rename", "This archive
  // is closing"; the final shoot of phase 4b found these alone ending in
  // one).
  why: {
    locked: "Unlock the vault first",
    tampered: "Changes to this vault are off",
    forgotten: "Restore it first",
    alreadyForgotten: "Already forgotten",
    compacting: "Wait until its compaction ends",
    // *Delete archive…* while a re-key runs on the archive: a re-key runs to
    // the end (APP.md §2.3), so the delete, which stops what it can first,
    // cannot stop this one.
    rekeying: "Wait until its re-key ends",
    // *Compact…* while a reclaim of the archive runs (lib/archcmds.ts):
    // both runs grey the commands in 1.0 (ruled 2026-11-04).
    reclaiming: "Wait until reclaiming space ends",
    // *Show in Explorer* on a record whose last path is another system's
    // (lib/paths.ts foreignPath): this machine has no such place to show.
    foreign: "Last seen on another system",
  },
  nameAndDescription: "Name and description",
  editNameDescription: "Edit name and description",
  noDescription: "No description",
  descriptionHint: "Shown under the name in the list",
  // The details pane's facts (ruled 2026-10-17): user words only. The key
  // version and the KID went to the Details dialog, where the KID was
  // already shown once; "free" reads as the disk's, so the space inside
  // the file is *Unused space*.
  facts: {
    size: "Size",
    files: "Files",
    created: "Created",
    lastSaved: "Last saved",
    compression: "Compression",
    unused: "Unused space",
    file: "File",
    name: "Name",
    description: "Description",
    foreign: "Last seen on another system at",
    fingerprint: "Fingerprint",
  },
  // The fingerprint's fact (direction 9, ruled 2026-10-18): how far the
  // hash the registry keeps is behind the archive's saves, said as what
  // it is — which copy of the file, not a check of what is in it. Most
  // records never had one taken (only Refresh fingerprint and Compact
  // take one), and that is said rather than counted from seq 0; while a
  // receipt is owed the file has saves the registry has not counted, so
  // no number is claimed (lib/archlist.ts fingerprintOf).
  fingerprint: (f: { kind: FingerprintKind; behind: number }): string =>
    f.kind === "none"
      ? "Not taken yet"
      : f.kind === "owed"
        ? "From before the last save"
        : f.kind === "behind" && f.behind > 0
          ? `From ${plural(f.behind, "save")} ago`
          : "Matches the last save",
  // The archive row's second-register dialog (APP.md §13): *Details…*
  // since 2026-10-26, the user's ruling; it was *Technical details…*.
  details: "Details…",
  // The Missing chip is a button that runs Locate… for its row (direction
  // 7): the chip names the trouble, the button is its cure.
  missingChip: (why: string): string => `${why} ${commandCopy.locate} asks where it is now.`,
  // The locked banner (direction 9): the archives the lock left open, by
  // name from VaultStatus.opened, and that they still save.
  lockedBanner: (names: readonly string[]): string => lockedOpenText(names),
  lockedBannerLead: (names: readonly string[]): Lead => lockedOpenLead(names),
  // The pane's line for a forgotten record (APP.md §13): when it was
  // forgotten, the undo, and the date its key goes.
  forgottenLine: (on: string, purge: string): string => `${chipCopy.forgottenOn(on)}. Restore it to open it again; after ${purge} its key is gone.`,
};

// commandCopy is the verb table (the glossary above): a command's label
// wherever it is offered — the command bar, a context menu, a card, a
// banner — so one operation never goes by two names. "…" is there
// exactly when a dialog or a picker follows.
export const commandCopy = {
  open: "Open",
  close: "Close",
  // One meaning for *Close*, app-wide (APP.md §2.3, ruled 2026-10-19): the
  // graceful leave, Archives.Leave, wherever it stands — the Archives
  // page's locked line says *Close archive* / *Close all* for it. *Force
  // close* (and *Force close all*) is the kill switch, Archives.Close or
  // CloseAll, and stands only for an archive a leave left that something
  // still holds (lib/leave.ts decides which).
  closeArchive: "Close archive",
  closeAll: "Close all",
  forceClose: "Force close",
  forceCloseAll: "Force close all",
  newArchive: "New archive…",
  hide: "Hide",
  unhide: "Unhide",
  forgetArchive: "Forget archive…",
  restore: "Restore",
  deleteArchive: "Delete archive…",
  compact: "Compact…",
  rekeyArchive: "Re-key archive…",
  rekeyVault: "Re-key vault…",
  // Named for what it does (direction 9): it hashes the file's raw bytes
  // and records the hash; it authenticates nothing, so it is not "Verify".
  refreshFingerprint: "Refresh fingerprint",
  locate: "Locate…",
  showInExplorer: "Show in Explorer",
  findMissing: "Find missing files",
  addUnlockMethod: "Add an unlock method…",
  addRecoveryKey: "Add a recovery key…",
  // On the password's card (ruled 2026-11-07): the password goes on with
  // the YubiKey, so the verb is a switch, not a replacement.
  switchToYubiKey: "Switch to a YubiKey…",
  removeUnlockMethod: "Remove…",
  showRecoveryKey: "Show recovery key…",
  // Every recovery key at once, so it stands in the head of Unlock
  // methods and not on one card; plural whatever the count (ruled
  // 2026-10-27).
  replaceRecoveryKeys: "Replace recovery keys…",
  exportBackup: "Export backup…",
  inspectBackup: "Inspect a backup…",
  testBackup: "Test that a backup opens…",
  importArchives: "Import archives from a backup…",
  replaceVault: "Replace this vault with a copy…",
  replaceShort: "Replace with a copy…",
  restoreFrom: "Restore from a vault or backup…",
  createVault: "Create a vault…",
  rebuildVault: "Rebuild the vault…",
  reopen: "Reopen",
  // One Extract… (direction 7): the toolbar's, the pane's and Ctrl+E's,
  // whose dialog asks the scope. There is no *Extract all…*.
  extract: "Extract…",
  lockNow: "Lock now",
  unlock: "Unlock",
  // The Archive page's own commands on its rows (APP.md §6).
  rename: "Rename…",
  delete: "Delete…",
  createFolder: "Create folder…",
  // The Add menu's two pickers (direction 3): each opens a picker, so the
  // ellipsis; *Create folder…* stands apart under the separator.
  addFiles: "Add files…",
  addFolder: "Add a folder…",
  // The row menus (direction 7): the selection into a folder chosen in a
  // tree, and a row's name to the clipboard.
  moveTo: "Move to…",
  copyName: "Copy name",
  // The blank area's first item and Ctrl+V (ruled 2026-10-26): the files
  // copied in Explorer added to the folder shown, as a drop adds them. No
  // ellipsis: nothing is asked first, as with a drop — the collisions
  // dialog stands only when a name is taken.
  paste: "Paste",
};

// keyNames: the key that runs a command, as a menu shows it at an item's
// right (direction 7, Explorer's habits) — the words keyTitles puts in
// parentheses, so a menu and a title never name one key two ways.
export const keyNames = {
  open: "Enter",
  extract: "Ctrl+E",
  delete: "Del",
  rename: "F2",
  moveTo: "Ctrl+Shift+M",
  createFolder: "Ctrl+Shift+N",
  newArchive: "Ctrl+N",
  openFile: "Ctrl+O",
  details: "Alt+Enter",
  filter: "Ctrl+F",
  lockNow: "Ctrl+L",
  // The eye of a new password's field, from the field itself (ruled
  // 2026-12-10: the eye takes no Tab stop; Alt+F8 is Microsoft Edge's own
  // key for its password reveal). Said in the eye's name and tooltip.
  peek: "Alt+F8",
  previewPane: "Alt+P",
  cut: "Ctrl+X",
  copy: "Ctrl+C",
  paste: "Ctrl+V",
  selectAll: "Ctrl+A",
};

// fieldCopy: a text field's menu (direction 7), the app's own since the
// shell turned WebView2's off (2026-09-06). Paste reads the clipboard
// through the WebView; where the WebView refuses the read, the item is
// greyed with the key that still pastes. A secret field has no menu at all.
export const fieldCopy = {
  menuLabel: "Edit",
  cut: "Cut",
  copy: "Copy",
  paste: "Paste",
  selectAll: "Select all",
  pasteRefused: "Use Ctrl+V",
};

// keyHint is a command's title where a key runs it (direction 7; APP.md
// §6): the label as the verb table has it, then the key — "Extract…
// (Ctrl+E)". A greyed button keeps its reason as its title instead.
export function keyHint(label: string, key: string): string {
  return `${label} (${key})`;
}

// keyTitles: every command whose key exists, titled once here so the
// glossary walk reads each title as the button shows it.
export const keyTitles = {
  extract: keyHint(commandCopy.extract, keyNames.extract),
  delete: keyHint(commandCopy.delete, keyNames.delete),
  rename: keyHint(commandCopy.rename, keyNames.rename),
  moveTo: keyHint(commandCopy.moveTo, keyNames.moveTo),
  createFolder: keyHint(commandCopy.createFolder, keyNames.createFolder),
  newArchive: keyHint(commandCopy.newArchive, keyNames.newArchive),
  openFile: keyHint(archivesCopy.openFile, keyNames.openFile),
  deleteArchive: keyHint(commandCopy.deleteArchive, keyNames.delete),
  details: keyHint(archivesCopy.details, keyNames.details),
  filter: keyHint(archivesCopy.filter, keyNames.filter),
  lockNow: keyHint(commandCopy.lockNow, keyNames.lockNow),
};

// chipCopy is every chip's word, in sentence case (ruled 2026-10-17: they
// were lower-case), on the Archives list and the import list alike.
export const chipCopy = {
  locked: "Locked",
  open: "Open",
  compacting: "Compacting",
  // A Refresh fingerprint or a re-key running on the row (direction 4): the
  // core queues a second operation behind the handle rather than refusing
  // it, so the chip says what runs and nothing is greyed for it.
  refreshing: "Refreshing fingerprint",
  rekeying: "Re-keying",
  missing: "Missing",
  hidden: "Hidden",
  forgotten: "Forgotten",
  alreadyHere: "Already here",
  update: "Update",
  new: "New",
  forgottenOn: (when: string): string => `Forgotten on ${when}`,
};

// The Type column (APP.md §6): a folder is *Folder*, a file's type is
// drawn from its extension — the part after the last dot; none when the
// dot is the first character or there is none — by this table, "<EXT>
// file" for an extension without a name of its own, and *File* for none.
export const folderType = "Folder";
export const plainFileType = "File";

export const extensionNames: Record<string, string> = {
  jpg: "JPEG image",
  jpeg: "JPEG image",
  png: "PNG image",
  gif: "GIF image",
  webp: "WebP image",
  bmp: "Bitmap image",
  svg: "SVG image",
  avif: "AVIF image",
  ico: "Icon",
  heic: "HEIC image",
  heif: "HEIF image",
  tif: "TIFF image",
  tiff: "TIFF image",
  raw: "Raw image",
  dng: "DNG image",
  cr2: "Canon raw image",
  nef: "Nikon raw image",
  arw: "Sony raw image",
  psd: "Photoshop document",
  mp4: "MP4 video",
  m4v: "MP4 video",
  mov: "QuickTime video",
  webm: "WebM video",
  mkv: "Matroska video",
  avi: "AVI video",
  wmv: "Windows Media video",
  ogv: "Ogg video",
  mp3: "MP3 audio",
  wav: "WAV audio",
  flac: "FLAC audio",
  aac: "AAC audio",
  m4a: "MPEG-4 audio",
  ogg: "Ogg audio",
  opus: "Opus audio",
  wma: "Windows Media audio",
  aiff: "AIFF audio",
  txt: "Text document",
  md: "Markdown document",
  rtf: "Rich text document",
  log: "Log file",
  csv: "CSV table",
  tsv: "TSV table",
  json: "JSON data",
  xml: "XML document",
  yaml: "YAML document",
  yml: "YAML document",
  toml: "TOML document",
  ini: "Settings file",
  pdf: "PDF document",
  doc: "Word document",
  docx: "Word document",
  odt: "OpenDocument text",
  xls: "Excel workbook",
  xlsx: "Excel workbook",
  ods: "OpenDocument spreadsheet",
  ppt: "PowerPoint presentation",
  pptx: "PowerPoint presentation",
  odp: "OpenDocument presentation",
  epub: "EPUB book",
  mobi: "Kindle book",
  zip: "ZIP archive",
  "7z": "7-Zip archive",
  rar: "RAR archive",
  tar: "Tar archive",
  gz: "Gzip archive",
  bz2: "Bzip2 archive",
  xz: "XZ archive",
  zst: "Zstandard archive",
  iso: "Disc image",
  efd: "Enfold archive",
  eks: "Enfold vault",
  exe: "Application",
  msi: "Windows installer",
  dll: "Library",
  bat: "Batch script",
  cmd: "Batch script",
  ps1: "PowerShell script",
  sh: "Shell script",
  py: "Python source",
  js: "JavaScript source",
  ts: "TypeScript source",
  go: "Go source",
  rs: "Rust source",
  c: "C source",
  h: "C header",
  cpp: "C++ source",
  cs: "C# source",
  java: "Java source",
  html: "HTML page",
  htm: "HTML page",
  css: "Style sheet",
  sql: "SQL script",
  ttf: "TrueType font",
  otf: "OpenType font",
  woff: "Web font",
  woff2: "Web font",
};

export function typeLabel(name: string, isDir: boolean): string {
  if (isDir) return folderType;
  const e = ext(name);
  if (e === "") return plainFileType;
  return extensionNames[e] ?? `${e.toUpperCase()} file`;
}

// ---- A name the destination refuses (APP.md §3, ruled 2026-09-10) -----
//
// Asked per refused record: the final name refused on placement shows the
// name it would write and offers *Use this name*, *Rename…* and *Skip*,
// with "Do the same for the other N" when more names of that kind wait
// (direction 7); a refused path — the temporary or a folder, where no name
// helps — offers *Skip* and *Skip all like it*. Esc is *Skip*. The count
// is where the record stands in the list of refused ones, so a long list
// says how much is left.
export const refusedCopy = {
  nameTitle: "The destination cannot take a name this long",
  pathTitle: "The folder's path is too long for this destination",
  notWritten: (name: string): string => `${name} was not written.`,
  // The question, around the shorter name set strong: "Write it as …?"
  writeAs: "Write it as",
  howTitle: "How names are shortened",
  how: "Use this name halves the name and keeps its extension; a name refused again is asked about again. Rename… writes it under a name you type, for this extract only. The archive keeps the name as it is.",
  pathBody: (name: string, isDir: boolean): string =>
    isDir
      ? `The folder ${name} and everything in it were not written: the destination cannot take a path this long, and no name would help. Extract it to a shorter path instead.`
      : `${name} was not written: the folder it goes in has a path the destination cannot take, and no name would help. Extract it to a shorter path instead.`,
  progress: (at: number, of: number): string => (of > 1 ? `${at} of ${of}` : ""),
  useName: "Use this name",
  nothingShorter: "The name is down to 1 character and cannot be shortened further.",
  rename: "Rename…",
  renameLabel: "Name for this extract",
  renameBack: "Back",
  renameGo: "Extract as this",
  skip: "Skip",
  skipAllLike: "Skip all like it",
  // Use this name or Skip, given to every refused name still waiting;
  // Rename… is one record's alone.
  sameForRest: (n: number): string => `Do the same for the other ${n}`,
};

// ---- The consequence dialogs (the dialog template above, ruled
// 2026-10-17) ------------------------------------------------------------
//
// Each one: a question that names the object, the consequence for the
// user's files and then the safety net, the primary's verb and object,
// and `how` — the mechanism — for a "How this works" disclosure. Screen
// 76's "Permanently delete 2 files from Photos 2024? This cannot be
// undone." is the reference. The primary stands first, in the foot band's
// order (APP.md §6, Controls).
export const dialogCopy = {
  cancel: "Cancel",
  // The title of a dialog's corner close button, which does what Esc does
  // (APP.md §6, Controls; ruled 2026-10-17); its name is plain *Cancel*.
  cancelEsc: "Cancel (Esc)",
  skipEsc: "Skip (Esc)",
  close: "Close",
  howThisWorks: "How this works",
  // The 'i' of every re-key question but a recovery key's removal (the
  // switch, the YubiKey and password removals, Change and Turn on), and
  // that one's own, and the backup tick's, each with its name (InfoTip;
  // the plain-words ruling, 2026-11-29). An 'i' never holds what must
  // stand open: these add to the answers' own lines.
  rekeyInfo:
    "Re-keying protects the future, not the past. An earlier copy or backup still holds the recovery keys, which open this vault until replaced. It also still opens each archive it held, until Re-key archive… runs on it.",
  rekeyInfoName: "About re-keying",
  rekeyInfoRecovery:
    "Re-keying protects the future, not the past. Whoever opens an earlier copy or backup with this recovery key can read the other recovery keys, which still open this vault; Replace recovery keys… replaces them all. Check the unlock methods too, and remove any you did not add.",
  backupInfo: "A backup made before now is at the vault's old key; restoring it would bring that key back. One made afterwards would not.",
  backupInfoName: "About backing up",
  deleteArchive: {
    title: (name: string): string => `Delete ${name}?`,
    body: (path: string): string => `Deletes ${path} for good, after checking that the file really is this archive. Its key is kept for 30 days in case a copy of the file turns up.`,
    primary: "Delete archive",
    // What happened, then the undo and its date: a forgotten record shows
    // in View › Forgotten alone, never under Show hidden (APP.md §13,
    // ruled 2026-10-19). `until` is the purge's date.
    forgotDone: (name: string, until: string): string => `The file stays where it is. You can restore ${name} from View › Forgotten until ${until}; after that its key is gone.`,
    deletedDone: (until: string): string => `The file is gone. Its key is kept until ${until}, so you can restore the archive from View › Forgotten if a copy of the file turns up.`,
  },
  // `until` is the purge's date (APP.md §13): the first unlock after it
  // drops the key.
  forgetArchive: {
    title: (name: string): string => `Forget ${name}?`,
    body: (until: string): string => `The file stays where it is. You can restore it from View › Forgotten until ${until}; after that its key is gone and the file cannot be opened.`,
    primary: "Forget archive",
  },
  // The typed name is the brake of both (APP.md §13).
  confirmName: "Type the archive's name to confirm",
  // What is known here about a backup that holds the key (APP.md §13).
  // One sentence, the date in apposition (ruled 2026-10-17).
  lastBackup: (when: string): string => `The last backup of this vault, ${when}, can open this archive if you still have it.`,
  noBackup: "No backup of this vault is recorded here, so once its key is gone no copy of this archive can be opened.",
  // The Delete that did not delete (APP.md §13): each says nothing was
  // lost first, then what is left to do.
  notThisArchive: {
    title: "Nothing was deleted",
    body: "That file is not this archive, so nothing was deleted and nothing was forgotten.",
    next: "If the archive moved, locate it. Or forget the archive and leave that file alone.",
    forgetOnly: "Forget archive only…",
  },
  forgetOnly: {
    title: (name: string): string => `Forget ${name} only?`,
    body: "The file at that path stays exactly as it is. You can restore the archive from View › Forgotten for 30 days.",
    primary: "Forget archive",
  },
  unreachable: "That folder could not be reached, so nothing was deleted and nothing was forgotten.",
  unreadable: "That file could not be read, so nothing was deleted and nothing was forgotten. Forgetting an archive whose file may still be whole would lose its key.",
  deleteFailed: "That file is this archive, but it could not be deleted. Nothing was forgotten: the archive is forgotten only once its file is gone.",
  forgotten: "The archive is forgotten",
  compact: {
    title: (name: string): string => `Compact ${name}?`,
    body: "Rewrites the file to give back its unused space; the files inside do not change, and a big archive takes a while. It runs to the end once started.",
    // What the fresh copy needs on the drive (ArchiveStat.CompactNeeds),
    // said before the press for an open archive (ruled 2026-11-04).
    needs: (needs: string, volume: string): string => `It needs about ${needs} free on ${volume} while it runs.`,
    // archive.compact_no_space, with the error's figures: the dialog
    // stays up and says it, nothing written, in place of the note above
    // (ArchivesPage drops the note once refused, so the need is said once).
    noSpace: (needed: string, free: string, volume: string): string =>
      `Only ${free} is free on ${volume} and Compact needs about ${needed}. Make room on the drive, then try again.`,
    primary: "Compact archive",
  },
  // Registry first, then the file (FORMAT.md R33).
  rekeyArchive: {
    title: (name: string): string => `Re-key ${name}?`,
    body: "From now on the archive opens with a new key; its old keys stay in the vault, so copies made before today still open. It runs to the end once started.",
    how: "The new key is added to the vault first, then the archive's file is changed to use it.",
    primary: "Re-key archive",
  },
  // FORMAT.md §18.3, DESIGN trap 29: the backup is asked for, never
  // required, and no copy of the vault is kept beside it.
  // The body says what authorises the act: one unlock method proves it is
  // you, a YubiKey wherever the vault has one (keys.go acquireUnlocked).
  // The backup is the shared block's (backupAfter, primaries), taken after
  // the re-key (ruled 2026-10-27).
  rekeyVault: {
    title: "Re-key the vault?",
    // What re-keying does and what it leaves open (the plain-words ruling,
    // 2026-11-29); when to re-key and the archive limit behind its 'i'.
    body: "Every unlock method gets the vault's new key. Earlier copies and backups keep opening with the unlock methods they had, and reaching the archives they held.",
    whenInfo:
      "Re-key when an unlock method you removed, or an earlier copy of the vault file, may be in other hands: from now on it reaches nothing new. An archive that existed before stays open to that copy until Re-key archive… runs on it.",
    whenInfoName: "About re-keying",
    // Who is asked (keys.go acquireUnlocked: one unlock method, a YubiKey
    // wherever the vault has one); with no YubiKey there are no others to
    // spare (composed by the ruling's pattern).
    next: (yubiKey: boolean): string => (yubiKey ? "Next: one unlock method; the other YubiKeys need not be present." : "Next: one unlock method."),
    primary: "Re-key vault",
  },
  // The question at a removal, a password change and turning the password
  // on (DESIGN §5; ruled 2026-10-27): the fact the user can answer, never
  // the technical choice. The answer that re-keys stands first and is
  // pre-selected; each has a second line that says what it does.
  rekeyQuestion: {
    hardware: "Why are you removing this YubiKey?",
    recovery: "Why are you removing this recovery key?",
    password: "Why are you removing this password?",
    change: "Why are you changing the password?",
    on: "Could the vault file have been copied before now?",
    lost: "Lost, stolen, or I am not sure",
    kept: "I still have it, and it never left my control",
    known: "Someone else may know it, or I am not sure",
    onlyMe: "Only I have ever known it",
    copied: "Yes, or I am not sure",
    notCopied: "No, it was never copied",
    keeps: "The vault keeps its key.",
  },
  // The cautious answer's second line (rule 3), keyed as followUp's next
  // step (lib/rekey.ts cautiousLineOf picks): the re-key, then the follow-up
  // the end would name. A recovery key's removal names its way out instead,
  // Replace recovery keys…, which replaces the others too. alone: no
  // follow-up in that state (composed: the ruling lists none).
  rekeyLine: {
    addFirst: "Re-keys the vault. Then add a YubiKey or a password, then replace the recovery keys.",
    addFirstOn: "Re-keys the vault. Then add a YubiKey, change the password, replace the recovery keys.",
    changeFirst: "Re-keys the vault. Then change the password and replace the recovery keys.",
    changeFirstOne: "Re-keys the vault. Then change the password and replace the recovery key.",
    replace: "Re-keys the vault. Then replace the recovery keys.",
    replaceOne: "Re-keys the vault. Then replace the recovery key.",
    exposed: "Re-keys the vault. The others may be exposed: Cancel and use Replace recovery keys…",
    exposedOne: "Re-keys the vault. The other may be exposed: Cancel and use Replace recovery keys…",
    alone: "Re-keys the vault.",
  } as Record<string, string>,
  // The backup an act offers to take after its change (APP.md §13, ruled
  // 2026-10-27): the tick, the reason under the Last backup fact by what
  // ticks it (lib/rekey.ts backupReason), and the line in the tick's place
  // where no recovery key would remain, since a backup holds the recovery
  // keys alone (FORMAT R28).
  backupAfter: {
    tick: "Export a backup afterwards",
    // The hint under the tick (the plain-words ruling, 2026-11-29): the last
    // backup as a fact; why one helps is behind the tick's 'i' (backupInfo).
    last: (when: string): string => `Last backup: ${when}`,
    lastNone: "Last backup: none recorded",
    none: "No backup of this vault can be made without a recovery key.",
  },
  // The primaries, by act: [kept, re-keyed, kept and backed up, re-keyed
  // and backed up] (lib/rekey.ts primaryOf). Each names what the press
  // does; none ends on "…", since no dialog follows but the Save dialog,
  // which is the system's.
  primaries: {
    remove: ["Remove unlock method", "Remove and re-key", "Remove, then back up", "Remove, re-key and back up"],
    password: ["Change password", "Change and re-key", "Change, then back up", "Change, re-key and back up"],
    on: ["Turn on password", "Turn on and re-key", "Turn on, then back up", "Turn on, re-key and back up"],
    rotate: ["Re-key vault", "Re-key vault", "Re-key, then back up", "Re-key, then back up"],
    replace: ["Replace recovery keys", "Replace recovery keys", "Replace, then back up", "Replace, then back up"],
  } as Record<string, [string, string, string, string]>,
  // The replacement's primary for one key, in the singular.
  replaceOne: "Replace recovery key",
  removeUnlockMethod: {
    // Every password is named "Password", so two cards can read alike: the
    // title then says when this one was added, as its card does.
    title: (label: string, added?: string): string => (added ? `Remove ${label} (added ${added})?` : `Remove ${label}?`),
    // What stops, and what still opens with it (the plain-words ruling,
    // 2026-11-29): a backup holds the recovery keys alone (FORMAT R28), so
    // only a recovery key's removal names backups; the replaced copies in
    // Enfold's folder are counted whole with "may", since the core cannot
    // tell which held the method, and their way out is said with them. id:
    // a recovery key's ID, beside its name. One replaced copy is singular
    // (composed by the ruling's pattern).
    body: (label: string, type: string, replaced = 0, id = ""): string => {
      const who = type === "recovery" && id ? `${label} (${id})` : label;
      const earlier = type === "recovery" ? "Earlier copies and backups still open with it" : "Earlier copies of the vault file still open with it";
      const copies = replaced === 1 ? ", and the 1 replaced copy in Enfold's folder may, until you delete it" : replaced > 1 ? `, and the ${replaced} replaced copies in Enfold's folder may, until you delete them` : "";
      return `${who} stops opening this vault now. ${earlier}${copies}.`;
    },
    // The bar, when the YubiKey or the password removed leaves no YubiKey
    // and no password (lib/rekey.ts lastProtector), with its way out.
    lastProtector: "After this only the recovery keys open the vault. Add a YubiKey or a password here afterwards.",
  },
  // Replace recovery keys… (ruled 2026-10-27): one ceremony and one step
  // that adds the new keys, removes every old one and re-keys the vault,
  // so that no new key is ever kept in the vault where an old one can read
  // it. The title and the body count, so the user knows how many sheets to
  // have ready; one key is singular everywhere.
  replaceRecoveryKeys: {
    title: (n: number): string => (n === 1 ? "Replace the recovery key?" : `Replace the ${n} recovery keys?`),
    // The plain-words ruling (2026-11-29): the body that says the earlier
    // copies, when to replace behind its 'i', and the one line to be ready.
    bodyNow: (n: number): string =>
      n === 1
        ? "You get a new recovery key, and the old one stops opening this vault. Earlier copies and backups still open with the old one."
        : `You get ${n} new recovery keys, and the old ones stop opening this vault. Earlier copies and backups still open with the old ones.`,
    whenInfo:
      "Replace them when an earlier copy or backup of the vault may have been opened by someone else: it holds every recovery key. If it was opened with a YubiKey or a password, remove that unlock method first.",
    // The same for one recovery key: a count of one is singular everywhere
    // (DECISIONS 2026-09-09; composed by the ruled line's pattern).
    whenInfoOne:
      "Replace it when an earlier copy or backup of the vault may have been opened by someone else: that copy holds the recovery key. If it was opened with a YubiKey or a password, remove that unlock method first.",
    whenInfoOf: (n: number): string => (n === 1 ? dialogCopy.replaceRecoveryKeys.whenInfoOne : dialogCopy.replaceRecoveryKeys.whenInfo),
    whenInfoName: "About when to replace",
    readyNote: (minutes: number): string => `Have a printer or a drive ready: if Enfold locks after ${plural(minutes, "minute")} idle, nothing is changed.`,
  },
  addUnlockMethod: {
    title: "Add an unlock method",
    kind: "Unlock method",
    token: "YubiKey (PIN and touch)",
    password: "Password",
    recovery: "Another recovery key",
    // A YubiKey is never a bare "key" on screen (the glossary).
    nameKey: "Name this YubiKey",
    optional: "Optional",
    keyPlaceholder: "Named after its serial number",
    // A recovery key's name is optional too (ruled 2026-11-29): its ID tells
    // it apart, and an empty name is the core's default, which the
    // placeholder says.
    nameRecovery: "Name this recovery key",
    recoveryPlaceholder: "Recovery key",
    primary: "Add unlock method",
    // The plain-words ruling (2026-11-29): the bar keeps the cost and names
    // the way out; the switch's end is a note; the next step stands open.
    aloneBar: "This password opens the vault by itself: anyone with a copy of the vault file can try to guess it. Choose YubiKey above for a stronger vault.",
    aloneOff: "Password with every YubiKey turns off.",
    inherits: "It will also ask for the vault's password.",
    // A vault with no YubiKey whose switch is off and can be turned on, YubiKey
    // chosen (ruled 2026-12-10): the core does not take the switch at an
    // enrolment, so the first YubiKey opens with its PIN alone; said before the
    // press, with the way to change it first (a consequence for what opens
    // the vault: never hidden).
    noPassword: "This YubiKey and its PIN alone will open the vault. To ask for a password too, turn on Password with every YubiKey first.",
    switchNote: "This vault opens with a password: switch to a YubiKey instead.",
    // The Next line by the kind added and the proof the vault asks for
    // (keys.go acquireUnlocked: a YubiKey wherever there is one, else the
    // password, else a recovery key). The ruling words the vault of
    // recovery keys alone; the others are composed by its pattern.
    next: (kind: string, proof: "yubikey" | "password" | "recovery"): string => {
      if (kind === "recovery") return "Next: one unlock method; the new recovery key is then shown once.";
      if (kind === "password") return proof === "password" ? "Next: type this vault's password, then the new password twice." : "Next: type a recovery key, then the new password twice.";
      return proof === "yubikey" ? "Next: a YubiKey of this vault, then the new YubiKey, its PIN and a touch." : "Next: a recovery key, then insert the YubiKey, enter its PIN and touch it.";
    },
  },
  // Password with every YubiKey (APP.md §13): no field asks for the old
  // password, though a YubiKey's proof asks the current one with its PIN;
  // why is the disclosure's, not the body's. The body says what authorises
  // the act, and turning it on promises what is true of this file only: a
  // copy made before keeps opening with a YubiKey alone.
  passwordOn: {
    title: "Require a password with every YubiKey?",
    // The plain-words ruling (2026-11-29): the body keeps "this vault file"
    // and says what an earlier copy still opens with; the next step open.
    bodyNow: "Every YubiKey will ask for this password after its PIN, so a stolen YubiKey alone cannot open this vault file. Earlier copies still open with a YubiKey alone.",
    // On a vault with no YubiKey the first sentence alone: no earlier copy
    // need hold a YubiKey to open with (composed, the panel's repair).
    bodyAlone: "Every YubiKey will ask for this password after its PIN, so a stolen YubiKey alone cannot open this vault file.",
    nextLine: "Next: one unlock method, then choose the password.",
  },
  passwordChange: {
    title: "Change the password for every YubiKey?",
    // The plain-words ruling (2026-11-29): what an earlier copy still opens
    // with; who proves it and the absent YubiKeys on the Next line.
    bodyNow: "Every YubiKey will ask for the new password. Earlier copies still open with a YubiKey and the old password.",
    // On a vault with no YubiKey, as Turn on's (composed, the panel's repair).
    bodyAlone: "Every YubiKey will ask for the new password.",
    nextLine: "Next: one unlock method, then the new password. Other YubiKeys need not be here.",
  },
  // Turning it off weakens the vault, so its primary is a standard button,
  // not the accent (direction 9, ruled 2026-10-18), and the body says the
  // ceremony that follows will ask for an unlock method first.
  passwordOff: {
    title: "Stop requiring a password with every YubiKey?",
    body: "After this, a YubiKey opens the vault with its PIN and touch alone. One of the vault's unlock methods is asked for first.",
    primary: "Turn off the password",
  },
  // An unlock method's Rename… (ruled 2026-11-29): the house's small rename
  // form. The field holds the name it has; an empty one is the default,
  // here as at Add, and the placeholder says what that gives.
  renameMethod: {
    title: (label: string): string => `Rename ${label}`,
    name: "Name",
    restore: "Restore default",
    recoveryPlaceholder: "Recovery key",
    keyPlaceholder: "Named after its serial number",
    primary: "Rename",
  },
  // No placeholder in the name field: an invented name read as a default
  // already filled in (ruled 2026-10-14 for the key's name).
  newArchive: {
    title: "New archive",
    name: "Name",
    compression: "Compression",
    body: "Next, choose where to save it; its file name is filled in for you.",
    primary: "Create archive…",
  },
};

// ---- The Vault page (APP.md §6; "Keystore" until 2026-10-17) -----------
//
// The rail item and the page title are *Vault*; its foot names the vault
// alone, since the page says the count.
export const vaultCopy = {
  title: "Vault",
  unlockMethods: "Unlock methods",
  methodCount: (n: number): string => plural(n, "unlock method"),
  // The rule line under the cards (the plain-words ruling, 2026-11-29): it
  // explains every greyed Remove… for a user who never hovers, so each
  // greyed title below says the way alone (rule 8). Composed by the ruled
  // line's pattern, 10 words: the core keeps 2 unlock methods that share
  // no secret (keystore checkSet), and the only secret 2 can share is the
  // password, so 2 YubiKeys without it keep the rule with no recovery key
  // (the review of the plain-words build, 2026-12-04).
  rule: "The vault always keeps 2 unlock methods, one without the password.",
  // A YubiKey's greyed Remove…, the last one's or not: a new YubiKey, or a
  // recovery key added with Use recovery key instead when none is at hand
  // yet, either of which makes it removable (ruled 2026-10-27).
  ruleYubiKey: "Add another YubiKey or a recovery key first.",
  // A password's and a recovery key's, while the two-method rule stops
  // them; the only recovery key's names the one thing that frees it
  // (composed by the ruling's pattern).
  rulePassword: "Add another unlock method first.",
  ruleRecovery: "Add another recovery key first.",
  lockedLine: "Unlock the vault to change its unlock methods.",
  // By the recovery keys' count: one is a vault never set up; two or more
  // were left by a removal. Who is asked first is the dialog's Next line.
  setupLine: (n: number): string =>
    n === 1 ? "This vault has only its recovery key. Add a YubiKey or a password." : "This vault has only its recovery keys. Add a YubiKey or a password.",
  // Replace recovery keys…'s greyed titles: a vault with none to replace
  // (composed: the core keeps one always), and one whose unlock methods
  // are all recovery keys, where a new key could be shown again only
  // through a YubiKey or a password it does not have.
  noRecoveryToReplace: "Add a recovery key first.",
  replaceNeedsProtector: "Add a YubiKey or a password first.",
  foot: (name: string): string => name,
  // A change's greyed title while Tampered (APP.md §13): the way, the
  // banner's button, which every page that greys a change shows (rule 8).
  changesOff: "Replace the vault from the banner first.",
  // Section 3 (direction 10, phase 4a): every backup action in one row,
  // the two that need a lock among them — they lock and hand the lock
  // screen its ask.
  backups: "Backups and copies",
  backupsNote: "Keep backups on a drive apart from this PC.",
  // The Backups and copies head's 'i' (the plain-words ruling, 2026-11-29).
  backupsInfo: "Your archives open only with this vault file or a backup of it. A recovery key opens either one; it cannot replace them.",
  backupsInfoName: "About backups",
  // What can be said of the archives' files (lib/vaultfiles.ts): the
  // archive.file_missing notes counted over the whole registry; "all
  // present" only on the word of a Find missing files pass of this
  // unlock that measured every record; nothing while Locked, when the
  // core lists no registry.
  files: "Archive files:",
  filesMissing: (n: number): string => `${n} missing`,
  filesPresent: "all present",
  filesUnread: "not checked yet",
  filesLocked: "not known while the vault is locked",
  filesUnmeasured: "none could be checked from this PC",
  filesNoneOf: (n: number): string => `none missing of the ${n} checked`,
  // The backups card (direction 9, ruled 2026-10-18): the status, then
  // the consequence, then the buttons. The status compares the last
  // backup with what the vault holds — archives created and archives
  // re-keyed since (Vault.BackupStatus), never the last change, which
  // every save moves. Which line is drawn is lib/backup.ts's; the date
  // is relative, since recency is the point (sinceText).
  backupNever: (archives: number): string =>
    archives === 1 ? "Your 1 archive is only in this vault file." : `All ${plural(archives, "archive")} are only in this vault file.`,
  backupNeverHead: "No backup is recorded here.",
  backedUp: (when: string): string => `Backed up ${when}.`,
  // What the last backup lacks: the archives created since and those
  // re-keyed since, each counted, one sentence for both.
  backupLacks: (created: number, rekeyed: number): string => {
    const verb = created + rekeyed === 1 ? "is" : "are";
    if (created > 0 && rekeyed > 0) return `${plural(created, "archive")} created since and ${rekeyed} re-keyed since are not in it.`;
    if (created > 0) return `${plural(created, "archive")} created since ${verb} not in it.`;
    return `${plural(rekeyed, "archive")} re-keyed since ${verb} not in it.`;
  },
  backupHoldsAll: "It holds every archive key.",
  // A backup behind for a reason no count says (Vault.BackupStatus): made
  // before the vault was re-keyed, or holding only recovery keys a
  // replacement removed. Each stands for the counts, and the second wins,
  // being the more pressing (lib/backup.ts).
  backupBeforeRekey: "It was made before the vault was re-keyed.",
  backupKeysReplaced: "It opens only with recovery keys this vault no longer has.",
  // The old caveat, under the status: the stamp is this PC's record of an
  // export, not a look at the file (lastExportAt gates nothing).
  backupCaveat: "Recorded here, not proof the file is still there.",
  // What *Inspect a backup…* reads off the file's label.
  inspected: {
    file: "File",
    kind: "What it is",
    dated: "Dated",
    thisVault: "This vault",
    methods: "Unlock methods",
    backup: "A backup: opens with its recovery key only",
    vault: "A full vault",
    yes: "Yes",
    no: "No, another vault",
    older: (when: string): string => `Older than this vault (changed ${when}).`,
    newer: "Newer than this vault. Lock, then replace this vault with it from the lock screen.",
  },
  thisVault: "This vault",
  name: "Name",
  // The vault's name is edited here only, through its one-field dialog
  // (direction 10), which leaves the form rule by the user's call (ruled
  // 2026-11-02): Rename is greyed until the name is changed and can be
  // saved; the vault's own name is never said to be wrong, and an empty
  // or too long one is said under the field once it is left or Enter is
  // pressed in it (lib/validate.ts, vaultNameProblem).
  renameTitle: "Rename the vault",
  // A setting of this PC's (Settings.displayName), which the core's status,
  // and so the tray, follows at once (APP.md §3, Settings); the line says
  // what the name is, not where it is shown.
  renameLine: "The name this PC gives the vault. The file keeps its own name.",
  renamePrimary: "Rename",
  // A name over the limit (validate.ts, VAULT_NAME_MAX); an empty one is
  // the form's own "This field is required.".
  nameLong: (max: number): string => `Up to ${max} characters.`,
  // The lock times are the vault's policy, written into it (direction
  // 10): each applies the moment it is chosen, one write per choice.
  unlockToChange: "Unlock to change",
  // The lock times' selects while the vault is locked (ruled 2026-10-19):
  // the core reads them from the vault, so locked it has none to give, and
  // "10 minutes (default)" would be a time the vault may not keep.
  unlockToSee: "Unlock to see",
  // The pickers' own titles (Shell.SaveFile, Shell.PickFiles).
  exportPicker: "Export a backup of the vault",
  inspectPicker: "Inspect a backup",
  idleLock: "Lock when idle",
  // The rows' lines (the plain-words ruling, 2026-11-29): the select says
  // the time, and its list says the limit.
  idleLine: "Without mouse or keyboard.",
  absoluteLock: "Always lock after",
  absoluteLine: "Even while you are working.",
  defaultValue: (value: string): string => `${value} (default)`,
  lastChanged: "Last changed",
  file: "File",
  password: "Password with every YubiKey",
  // The row's line (the plain-words ruling, 2026-11-29): the state alone,
  // what it means behind the row's 'i' (passwordInfo). On a vault with no
  // YubiKey it waits for the next one (lib/rekey.ts passwordRow picks);
  // beside a standalone password that is the switch's, whose title says so.
  passwordOn: "On",
  passwordOff: "Off",
  // Off on a vault that has a YubiKey (ruled 2026-12-06: the password is
  // recommended with every YubiKey; it read "Off"). A vault with no
  // YubiKey keeps "Off".
  passwordOffRecommended: "Off. Turning it on is recommended.",
  passwordOnNext: "On, from the next YubiKey added",
  // Off where every unlock method is a YubiKey, with its button: one
  // password would then stand in front of all of them.
  passwordBlocked: "Off. Add a recovery key to turn it on.",
  passwordInfo: "A YubiKey then asks for this password after its PIN, so a stolen YubiKey alone cannot open this vault file. A recovery key never asks for it.",
  passwordInfoName: "About this setting",
  // Turn on… and Change… beside a standalone password: the switch sets it.
  turnOnNeedsYubiKey: "Switch to a YubiKey first.",
  changeBySwitch: "Switch to a YubiKey first.",
  // A card's second line (rule 9): its kind, its ID and when it was added,
  // never its name again, so a card left with its kind's own name says the
  // rest alone, its first word raised (composed by the ruling's pattern).
  // A YubiKey's kind is its name and how it opens: only the name repeats,
  // so one named "YubiKey" keeps "PIN and touch".
  cardMeta: (type: string, label: string, id: string, added: string): string => {
    const kind = type === "hardware" ? "YubiKey" : type === "recovery" ? "Recovery key" : "Password";
    const same = label.trim().toLowerCase() === kind.toLowerCase();
    const parts = [same ? "" : kind, type === "hardware" ? "PIN and touch" : "", type === "recovery" ? id : "", `added ${added}`].filter(Boolean);
    const line = parts.join(" · ");
    return line.charAt(0).toUpperCase() + line.slice(1);
  },
  change: "Change…",
  turnOn: "Turn on…",
  turnOff: "Turn off…",
  replacedCopies: "Replaced copies",
  // They still open with what they had (the plain-words ruling, 2026-11-29).
  replacedLine: (n: number): string => `${n} in Enfold's folder still open with old unlock methods; yours to delete.`,
  damagedCopy: "Damaged copy",
  // At most 14 words on a row's line (rule 10; composed by its pattern).
  damagedLine: "Kept in Enfold's folder when the vault was rebuilt; yours to delete.",
  show: "Show",
  // The ceremony dialog's title, by ceremony kind: the act it names.
  ceremonyTitle: {
    enroll: "Add an unlock method",
    remove: "Remove an unlock method",
    rotate: "Re-key the vault",
    reveal: "Show the recovery key",
    entangle: "Password with every YubiKey",
    export: "Export a backup",
    password: "Change the password for every YubiKey",
    replace: "Replace the recovery keys",
    replaceOne: "Replace the recovery key",
    toToken: "Switch to a YubiKey",
  } as Record<string, string>,
};

// ---- Switch to a YubiKey… (ruled 2026-11-07) -----------------------------
//
// A password vault reaches a YubiKey in one act and one commit (APP.md §13):
// the password goes on with it, the vault's password asked after the
// YubiKey's PIN, in the same words or new ones. The study's words, the verb
// a switch (the owner: never "Replace" or "in the password's place"), and no
// backup anywhere in the act. n is the vault's recovery keys: one is
// singular everywhere (DECISIONS 2026-09-09).
export const switchCopy = {
  // The command's greyed titles after the house's (locked, Tampered), the
  // way alone (rule 8), in the order the page ranks them (lib/rekey.ts
  // switchGreyed).
  noRecovery: "Add a recovery key first.",
  twoPasswords: "Remove the other password first.",
  title: "Switch to a YubiKey?",
  // [kept, re-keyed]: no backup form (ruled 2026-11-07).
  primary: ["Switch to a YubiKey", "Switch and re-key"] as [string, string],
  // The ceremony: the proof's lead and its line by the choice; the recovery
  // key's note, with a new password only.
  proveLead: "Type this vault's password",
  proveSame: "It stays the vault's password, asked after the YubiKey's PIN.",
  proveNew: "Then you choose the new one.",
  recoveryNote: "One of this vault's recovery keys proves it is you.",
  // The second half's first view with a new password, before the card.
  chooseLead: "Choose the password asked after the YubiKey's PIN",
  // A YubiKey refused in the second half that another could pass: its PIN
  // blocked, or a key it cannot hold or use; the accent offers another.
  blocked: "This YubiKey's PIN is blocked, so it cannot be used here. Nothing was changed: the password still opens the vault.",
  refusedLead: "This YubiKey cannot be used here",
  another: "Use another YubiKey",
  // A failure the user did not choose, and a cancel after a key was made.
  failedLead: "Could not add the YubiKey",
  cancelledLead: "The switch was cancelled",
  nothingChanged: "Nothing was changed: the password still opens the vault.",
  // Every end after a key was made on the YubiKey (CeremonyState.generated):
  // nothing can take it back off the card.
  keyLeft: "The YubiKey keeps a key Enfold made for this vault; it is unused, and takes one of the YubiKey's slots.",
  // The next step after a switch that kept the vault's key.
  addSecond: "A second YubiKey, kept apart, opens the vault when this one is not at hand.",
  // The form in the plain-words ruling's words (2026-11-29): the body with
  // the copies that still open with the password alone, the replaced
  // copies counted with their way out (one is singular, composed); the bar,
  // the tick and its hint, the way out; the password's question with no
  // second lines; the Next line by that answer; the greyed primary's way.
  formBody: (replaced: number): string =>
    "The password then opens the vault only with a YubiKey. Earlier copies still open with the password alone" +
    (replaced === 1 ? ", and the 1 replaced copy in Enfold's folder may, until you delete it." : replaced > 1 ? `, and the ${replaced} replaced copies in Enfold's folder may, until you delete them.` : "."),
  formLost: "If this YubiKey is lost, only a recovery key opens the vault.",
  formTick: "I know where a recovery key for this vault is kept",
  formTickHint: "If not, Cancel and use Show recovery key… first.",
  formLegend: "Password",
  formSame: "Keep this vault's password",
  formFresh: "Choose a new password",
  formNextSame: "Next: type the password, then insert the YubiKey, enter its PIN and touch it.",
  // The proof a new password's switch asks first is the vault's password,
  // as with the same words (keys.go BeginSwitchToToken; the ceremony heads
  // proveLead), a recovery key only through Use recovery key instead: the
  // ruled "Next: a recovery key, ..." named the wrong proof (the build's
  // test step, 2026-12-04, a composed line by the ruling's pattern).
  formNextFresh: "Next: type the password, then the new password twice, then the YubiKey's PIN and a touch.",
  formTickFirst: "Tick that you know where a recovery key is kept.",
};

// ---- The lock screen (APP.md §6) -----------------------------------------
//
// The header's states (ruled 2026-10-17), then the panel's lines (one
// panel changing in place, ruled 2026-10-17). A button names the next
// thing that happens: the PIN's is *Continue*, since a touch follows;
// *Start again* only where it does start again.
export const lockCopy = {
  regionLabel: "Enfold, vault locked",
  // The lead of a test of a backup: the file it opens, by its name.
  testingFile: (name: string): string => `Testing ${name}`,
  header: {
    locked: "Locked",
    unlocking: "Unlocking",
    unlocked: "Unlocked",
    replacing: "Replacing the vault",
    // The same import at first run, where there is no vault to replace.
    restoring: "Restoring a vault",
    settingUp: "Setting up",
    testing: "Testing a backup",
    creating: "Creating the vault",
    // The panel's lead says where (busyLead); the header's word is short.
    busy: "Open elsewhere",
    damaged: "Damaged",
    absent: "Not found",
    none: "No vault yet",
    broken: "Needs attention",
    setupNeeded: "Needs setting up",
    // An unlock that stopped, while the panel says where.
    failed: "Not unlocked",
  },
  // A derivation that opens no vault says what it does (APP.md §6, ruled
  // 2026-10-17): a create's makes the vault; a setup's or an import's,
  // after the one that opened the vault or the backup, adds its first way
  // in. An unlock's keeps the step's own "Opening the vault…".
  derivingLead: {
    creating: "Creating the vault…",
    adding: "Adding the unlock method…",
  },
  firstRunLead: "Create your vault",
  firstRunLine: "A vault is one file: the keys to your archives, opened by a YubiKey, a password or a recovery key.",
  keptIn: "Enfold keeps it in",
  // The vault that is gone or damaged, named; the path is the line under
  // it, in mono (ruled 2026-10-17).
  damagedLead: (vault: string): string => `${vault} could not be opened`,
  absentLead: (vault: string): string => `${vault} is not where Enfold left it`,
  // The damaged vault's best remedy first: the vault a replacement
  // retired, by the date it was retired (vault-replaced-<unix>-<n>.eks).
  keptCopy: (date: string): string => (date ? `Enfold kept the vault it replaced on ${date}.` : "Enfold kept a vault it replaced."),
  useThatCopy: "Use that copy…",
  restoreOther: "Restore from another file…",
  rebuildLine: "Rebuilding starts a new, empty vault and keeps the damaged file beside it. Archives locked to this vault then open only from a backup or a copy of it.",
  findIt: "Find it…",
  findPicker: "Find the vault",
  tryAgain: "Try again",
  // A dialog follows, so the ellipsis (the verb table's rule).
  createInstead: "Create a new vault instead…",
  // The replaced copy's bar, when no vault is kept: restoring it is the
  // first-run verb.
  restoreIt: "Restore it…",
  // The step line, shown only while an unlock runs: the YubiKey's three
  // steps (the second named as the PIN field's label is) and the
  // recovery key's two. A password's way in is one step and draws none.
  stepsLabel: "Unlock steps",
  stepKey: "YubiKey",
  stepTouch: "Touch",
  stepUnlock: "Unlock",
  // The rest panel's caption: the state, then the last unlock, relative
  // because recency is the point (sinceText).
  restLine: (when: string): string => (when ? `Locked · last unlocked ${when}` : "Locked"),
  // A broken vault's caption names the header's state, not Locked.
  brokenLine: (when: string): string => (when ? `Needs attention · last unlocked ${when}` : "Needs attention"),
  // The PIN's step of a ceremony with no step line (a create, a setup, an
  // import's proof): its own instruction, as the YubiKey's and the
  // touch's steps have theirs.
  pinLead: "Type your YubiKey's PIN",
  // The line under the PIN's lead while Enfold is about to make its own key
  // on this YubiKey (CeremonyState.willGenerate; lib/lockscreen.ts
  // madeKeyShown), drawn by the lock screen and by a dialog's panel alike.
  // A dated exception to 2026-10-17's PIN step, which had no line of its
  // own: a key Enfold makes stays on the YubiKey for good, and what cannot
  // be undone stands open every time (APP.md §6, On-screen words rule 2;
  // the owner's ruling 4 of 2026-12-07, FORMAT Revision 3, its words).
  madeKey: "Enfold adds its own key to this YubiKey, and it stays there. Nothing else on it changes.",
  // The password-only vault's lead, at rest and in its one step.
  unlockVault: (vault: string): string => `Unlock ${vault}`,
  // A YubiKey that is not this vault's, named for the vault (ruled
  // 2026-10-17).
  noMatch: (vault: string): string => `This YubiKey is not one of ${vault}'s unlock methods`,
  // Open elsewhere (another Enfold has the vault): its own lead, never
  // the rest panel's.
  busyLead: (vault: string): string => `${vault} is open in another Enfold`,
  busyLine: "Close it there, then try again.",
  // The list of the vault's recovery key IDs under it, as Narrator names it
  // (ruled 2026-11-29: the IDs alone, as a list).
  recoveryIdsLabel: "This vault's recovery key IDs",
  // The plain-words ruling (2026-11-29): the IDs stand above the field,
  // so the note says only where the digits are; the ID is checked in the
  // error, where it bites.
  recoveryType: "Type the 48 digits from your recovery key's sheet.",
  recoveryWrong: (vault: string): string => `These digits do not open ${vault}. Check the key ID at the top of the sheet.`,
  // Listening for the YubiKey; under reduced motion the LED stands still,
  // so the lead says the waiting the breathing would.
  insertLine: (vault: string): string => `Waiting for a YubiKey that unlocks ${vault}.`,
  insertStill: "Waiting for your YubiKey…",
  // A create's, a setup's or a backup's import: the YubiKey waited for
  // is the one being added, which unlocks nothing yet.
  insertAdd: "Waiting for the YubiKey to add to this vault.",
  // The PIN's last try (ruled 2026-10-17): the consequence, then the way
  // out, on an attention bar above the field.
  lastTryHead: "Last try.",
  lastTry: "A wrong PIN now blocks this YubiKey's PIN; then only the recovery key opens the vault.",
  // The receipts under the touch's lead.
  pinAccepted: "PIN accepted",
  touched: "Touched",
  // A touch that timed out, said on the touch's step and in neutral ink:
  // nothing was refused (ruled 2026-10-17).
  stoppedWaiting: "The YubiKey stopped waiting",
  stoppedLine: "It waits only a short while for a touch.",
  setupLine: "This vault has only its recovery key so far. Choose its first unlock method; the recovery key is asked for first.",
  continue: "Continue",
  startAgain: "Start again",
  useRecoveryKey: "Use recovery key",
  useRecoveryInstead: "Use recovery key instead",
  unlockWithRecovery: "Unlock with recovery key",
  // The two maintenance commands, out of the daily unlock and behind one
  // quiet menu (ruled 2026-10-17).
  backups: "Backups and copies…",
  reopen: "Reopen the vault",
  // The recovery key's note and refusal are ceremonyCopy's, shared with
  // the Vault page's panel.
  testButton: "Test",
  replaced: "Replaced. Unlock it with one of its own unlock methods.",
  restored: "Restored. Unlock it with one of its own unlock methods.",
  restoredUnopened: "Restored, but the file could not be opened afterwards. Try again.",
  createdUnopened: "Created, but the file could not be opened afterwards. Try again.",
  // The panel's word when a ceremony ends, by kind.
  done: {
    unlock: "Unlocked",
    created: "Created",
    replaced: "Replaced",
    restored: "Restored",
    setup: "Set up",
    verify: "Opens",
  },
  unlockWithYubiKey: "Unlock with YubiKey",
  unlockWithPassword: "Unlock with password",
  testPicker: "Test that a backup opens",
  createPrimary: "Create vault",
  rebuildPrimary: "Rebuild vault",
  // The lock screen at rest after a creation that ended with the vault never
  // opened: a lock that landed before the vault opened, or its opening
  // failing (internal/app keys.go:2909-2913, 2952-2969). Ruled 2026-12-10: it
  // read "Created, but it did not open on its own. ..." and stood at the
  // first lock after a creation that had opened; no outcome is kept while
  // the vault is unlocked now (lib/outcome outcomeAfter).
  created: "Vault created. Unlock it with the unlock method you chose.",
  createTitle: "Create a vault",
  rebuildTitle: "Rebuild the vault",
  keptInLabel: "Kept in",
  keepElsewhere: "Keep it elsewhere…",
  usualPlace: "Use the usual place",
  finishTitle: "Finish setting up",
  finishLead: (vault: string): string => `Finish setting up ${vault}`,
  finishBody: "The vault opens with its recovery key first; then the unlock method you choose here is added.",
  // Ticked by default and marked recommended (the owner's ruling, ruled
  // 2026-12-06; it read "…with every YubiKey in this vault", unticked).
  // The setting's own name, the one the Vault page's row and its dialogs
  // use, with the mark, on one line (ruled 2026-12-06, so the create
  // dialog fits the window's first size): its words "every YubiKey" say
  // that a YubiKey added later asks for it too.
  entangleTick: "Password with every YubiKey (recommended)",
  // The touch a cancelled ceremony left on the YubiKey (APP.md §2.2).
  // The primary says what pressing it does: it picks the touch up.
  pendingTouch: "The YubiKey is still blinking from the unlock you cancelled. Continue, or touch it or pull it out to end it.",
  continueUnlocking: "Continue unlocking",
  // The gear beside the state word: Settings needs no vault.
  settings: "Settings",
  // The vault file that is damaged or gone; the path stands between the
  // two halves, in mono.
  vaultAt: "Enfold keeps your vault at",
  damagedAt: ", and that file is no longer a readable vault.",
  missingAt: ", and that file is missing.",
  defaultName: "Personal vault",
  savePicker: "Where to keep the vault",
  // The create dialog's bars. Archives open on the vault being replaced
  // would save into the wrong one, so the create waits for them.
  stillOpen: (n: number): string =>
    n === 1
      ? "1 archive is still open. Close it first: its saves would land in the wrong vault."
      : `${plural(n, "archive")} are still open. Close them first: their saves would land in the wrong vault.`,
  // Archives left open when the vault locked (direction 9, ruled
  // 2026-10-18): still decrypted, and every change to them still saves
  // (APP.md §2.3, "What stays usable after a lock"). One is named, several
  // are counted; the names are VaultStatus.opened's.
  openWhileLocked: (names: readonly string[]): string => leadText(lockCopy.openWhileLockedLead(names)),
  openWhileLockedLead: (names: readonly string[]): Lead =>
    names.length === 1
      ? { head: `${names[0]} is still open in Enfold, decrypted.`, rest: "Changes to it are still saved." }
      : { head: `${plural(names.length, "archive")} are still open in Enfold, decrypted.`, rest: "Changes to them are still saved." },
  // The lock screen's line for them (ruled 2026-11-03, the user in the
  // real window: the attention bar stood above the ceremony's card through
  // the PIN and over the touch's green). One quiet caption on the ground:
  // the name, or the count, in the strong weight, then the fact. No full
  // stop, since its buttons follow on the same line. The second sentence
  // is dropped from the line and kept whole in its tooltip, which is
  // openWhileLocked: the name uncut, and that changes still save (APP.md
  // §2.3, What stays usable after a lock).
  openLine: (names: readonly string[]): Lead =>
    names.length === 1
      ? { head: names[0], rest: "is still open, decrypted" }
      : { head: plural(names.length, "archive"), rest: "are still open, decrypted" },
  // The notice's close is the graceful leave; *Force close* / *Force
  // close them* once a leave has left the archives still held (APP.md
  // §2.3, ruled 2026-10-19; lib/leave.ts).
  closeIt: "Close it",
  closeThem: "Close them",
  forceCloseThem: "Force close them",
  // A file opened from Explorer while locked (direction 3): the line says
  // the open waits for the unlock, the file's name in strong after it.
  unlockToOpen: "Unlock to open",
  forgetOpen: (file: string): string => `Do not open ${file}`,
  replaceKept: "A file already at the chosen place is kept as a dated copy in Enfold's folder.",
  // The tampered bar's Why? dialog (direction 9): its title says what the
  // bar says is off; the body is technicalCopy.tamperedWhy.
  tamperedWhyTitle: "Why changes are off",
  // Rebuild the vault in the plain-words ruling's words (2026-11-29): the
  // cost said whole in the bar, after the damaged file's path in mono, and
  // the tick that no longer promises a copy; the cards' own Next line says
  // the rest (firstMethodCopy.next).
  rebuildBar: "cannot be read; Enfold keeps it in its folder. Your archives then open only from a backup or a copy of this vault.",
  rebuildTick: "Start a new, empty vault",
};

// ---- The first unlock method's cards (APP.md §6, ruled 2026-10-17) -----
//
// The create, restore and finish-setup dialogs offer the first unlock
// method as cards: each says what it is in one line until it is chosen,
// and the chosen one opens on its fields. The line under the cards says
// what comes next, by the choice, the recovery key with it: a create always
// makes one, and an adopted backup keeps its own (the plain-words ruling,
// 2026-11-29, cut the recovery key's own caption).
export const firstMethodCopy = {
  headCreate: "How you will unlock this vault",
  headImport: "How you will unlock it",
  // The YubiKey's line ranks the cards while it is closed; open, it folds
  // away as the Password card's does, and the tick carries the card's one
  // "recommended" (ruled 2026-12-06: the word never stands twice in one
  // card).
  token: { title: "YubiKey", line: "PIN and touch. Recommended." },
  password: { title: "Password", line: "At least 8 characters." },
  // The tick's hint while it is ticked, one line (ruled 2026-12-06): the
  // switch is the vault's, so every YubiKey added later inherits it
  // (APP.md §13, FORMAT.md §3.1), which the tick's own words "every
  // YubiKey" now say; the hint keeps the half they do not.
  entangleHint: "A recovery key never asks for it.",
  // In the hint's place while the tick is off (ruled 2026-12-06): what is
  // given up, open and never behind an 'i', since it says what opens the
  // vault (rule 2).
  entangleOff: "Without it, a YubiKey and its PIN alone open this vault.",
  passwordField: "Password",
  again: "Type it again",
  // The eye inside a new password's field (ruled 2026-12-10, in the real
  // window): its name, and its tooltip, by what a press does to its own
  // row, each with the key, "Show password (Alt+F8)" (lib/firstwayin
  // peekName; ruled 2026-12-10, the second hardware pass: each eye turns
  // its own row, and Alt+F8 is the keyboard's way; a press showed both
  // fields until then).
  showPassword: "Show password",
  hidePassword: "Hide password",
  // The radio group's refusal when Continue is pressed with no card chosen.
  chooseOne: "Choose a YubiKey or a password.",
  next: {
    // One line, in the adopted backup's grammar (ruled 2026-12-06; it was
    // two sentences on two lines).
    token: "Next: the YubiKey's PIN and a touch, then your recovery key, shown once.",
    password: "Next: your recovery key is shown once.",
  },
  // An adopted backup opens with its own recovery key before anything is
  // added, and no new one is made.
  nextAdopt: {
    // The plain-words ruling's import line (2026-11-29); the password's
    // stays, since the card above takes it before the press.
    token: "Next: the backup's recovery key, then the YubiKey's PIN and a touch.",
    password: "Next: the backup's recovery key.",
  },
  // The panel while the password typed in the dialog answers the prompt.
  sent: "Using the password you chose.",
};

// Every secret's field (SecretField: a PIN, a password, a new password typed
// twice, the management key). No Chinese, Japanese or Korean text or
// punctuation goes into one by any road, shown or hidden (ruled 2026-12-11;
// lib/secretChars): a refused insertion, a paste or a drop among them, is
// refused whole and changes nothing, and this one line under the field says
// so until the next accepted edit. The curly quotes, the ellipsis, the em
// dash and the middle dot a Chinese punctuation mode types are that
// punctuation, and the line names it with the characters as "marks" (until
// the review, 2026-12-11, it said "text here", which a refused curly quote
// or dash did not seem to be). Short enough to stand on one line under the
// narrowest secret field (Create a vault's cards, 353 px; measured in
// headless Edge, 2026-12-11: the line naming "characters" and "Nothing was
// changed" took 424 px, and "Japanese or Korean text or punctuation" and
// "or marks" broke onto a second line once the dialog's scroll bar came),
// so the lock screen's reserved line holds it and nothing below moves.
export const secretFieldCopy = {
  charsRefused: "No Chinese, Japanese, Korean text or marks. Nothing changed.",
};

// ---- Replacing the vault, and importing archives (APP.md §6, §13) -------
//
// *Replace this vault with a copy…* on the lock screen and *Restore from
// a vault or backup…* at first run are one dialog with two titles; what it
// says will happen differs by whether there is a vault to replace.
export const importCopy = {
  replaceTitle: "Replace this vault with a copy",
  restoreTitle: "Restore from a vault or backup",
  vaultReplaces: "It replaces this vault once it unlocks with one of its own unlock methods. Then unlock it as usual.",
  backupRestores: "It becomes your vault and opens with its recovery key; then the unlock method chosen below is added.",
  vaultRestores: "It becomes your vault once it unlocks with one of its own unlock methods.",
  proveWith: "Prove it with",
  methods: "Unlock methods",
  // Import archives from a backup… (APP.md §13): this vault stays.
  archivesTitle: "Import archives from a backup",
  archivesBody: "The ticked archives are added to this vault, which otherwise stays as it is. Where the two differ, this vault's own name and description are kept.",
  archivesPrimary: (n: number): string => (n > 0 ? `Import ${plural(n, "archive")}` : "Import archives"),
  // The plain-words ruling (2026-11-29): one bar, the missing archives
  // always and the re-key sentence only when the backup predates one (its
  // words true to FileInfo.rekeyed: recovery keys removed since); the kept
  // vault's leftover opening as the consent tick's hint, with its way out.
  // The hint says "may": a retirement is also owed after a change that
  // removed nothing and for a remnant alone, which the page cannot tell
  // apart from a removal's (the truth review, 2026-12-04; the exact
  // sentence waits for a fact from the core).
  missingSince: (date: string, name: string): string => `Archives added since ${date} are not in this backup; they stay in ${name}, kept in Enfold's folder.`,
  predatesRekey: "It predates a re-key: recovery keys removed since may still open it.",
  replaceTick: (name: string): string => `Replace this vault (${name})`,
  owesHint: (name: string): string => `${name} may still open with what its last change removed: delete it once this vault opens.`,
  // The same bar where the ruling does not word it (composed by its
  // pattern): the vault kept where it is (keptElsewhere, or the file used in
  // place), and a full vault replacing this one, which carries its own
  // archives and whose re-key sentence names any unlock method.
  missingSinceThere: (date: string, name: string): string => `Archives added since ${date} are not in this backup; they stay in ${name}, left where it is.`,
  keptVault: (name: string): string => `${name} is kept in Enfold's folder; archives only it holds open only with it.`,
  leftVault: (name: string): string => `${name} stays where it is; archives only it holds open only with it.`,
  // A backup of another vault (FileInfo.vaultMatches false): none of this
  // vault's archives are in it, not only the later ones (composed by the
  // ruled bar's pattern, the panel's repair).
  noneInBackup: (name: string): string => `None of ${name}'s archives are in this backup; they stay in ${name}, kept in Enfold's folder.`,
  noneInBackupThere: (name: string): string => `None of ${name}'s archives are in this backup; they stay in ${name}, left where it is.`,
  predatesRekeyVault: "It predates a re-key: unlock methods removed since may still open it.",
  switchTick: (name: string): string => `Switch to this file (${name})`,
  // The words the dialog drew inline until the ruling moved them here.
  fileHint: "A vault.eks or a backup",
  choose: "Choose…",
  reading: "Reading the file…",
  before: "For a backup, have its recovery key ready: a backup opens with nothing else. A full vault opens with any of its unlock methods.",
  kindBackup: "A backup",
  methodsOf: (hardware: number, password: number, recovery: number): string =>
    ([[hardware, "YubiKey"], [password, "password"], [recovery, "recovery key"]] as [number, string][])
      .filter(([n]) => n > 0)
      .map(([n, w]) => plural(n, w))
      .join(", "),
  // This vault: by the file's date against the vault's (the ruling words the
  // older; the newer and the same by its pattern).
  thisOlder: "Yes, older than this one",
  thisNewer: "Yes, newer than this one",
  thisSame: "Yes, as old as this one",
  advanced: "Advanced:",
  inPlace: "use the file where it is",
  inPlaceRest: "instead of copying it. Only on a BitLocker-protected fixed drive; removable media and network shares are outside Enfold's protection.",
  inPlaceIs: "the file stays where it is and becomes the vault by reference; nothing is copied, nothing is proved first.",
  copyIn: "Copy it in instead",
  useFile: "Use this file",
  replacePrimary: "Replace vault",
  restorePrimary: "Restore vault",
};

// ---- The Settings page (APP.md §6, ruled 2026-10-17) ---------------------
//
// The rows' names and lines. *Look* is gone until a second look exists
// (the ruling of 2026-09-06 stands); the recovery record is hidden until
// volume exports ship and comes back as *Repair data*.
//
// Settings is this PC only (direction 10, phase 4a): the lock times and
// the vault's name went to the Vault page, and every choice here applies
// the moment it is made — no save bar, no InfoBar on success.
export const settingsCopy = {
  title: "Settings",
  window: "Window",
  closeAction: "When the window closes",
  closeActionLine: "In the tray the vault stays unlocked until it locks. Open archives close with the window.",
  // The section holds the dictionary threshold alone while the recovery
  // record is hidden, so it is named for that (ruled 2026-10-17; it was
  // *Exports*).
  compression: "Compression",
  repairData: "Repair data",
  repairDataLine: "Used by volume exports (coming in 1.1).",
  dictionary: "Dictionary for small files",
  dictionaryLine: "Files below this size share a compression dictionary.",
  dictionaryOff: "Off",
  appearance: "Appearance",
  theme: "Theme",
  themeLine: "The title bar follows it at once.",
  themeChoices: [
    ["system", "Follow Windows"],
    ["light", "Light"],
    ["dark", "Dark"],
  ] as [string, string][],
  about: "About",
  version: "Enfold 0.1.0",
  aboutLine: "Encrypted, compressed archives unlocked with a YubiKey.",
  dataFolder: "Data folder",
  dataFolderLine: "%LOCALAPPDATA%\\Enfold: the vault, the settings and the log.",
  foot: "These settings are this PC's.",
};

// compressedText is the preview's *Compressed* fact (ruled 2026-10-17:
// "Stored as zstd + dictionary, 71% smaller" said the method, which is
// the Details dialog's): how much smaller, or that it is stored as is.
export const compressedLabel = "Compressed";
export function compressedText(storage: string, savedPercent: number): string {
  if (storage === "raw") return "No, stored as is";
  return savedPercent > 0 ? `${savedPercent}% smaller` : "Yes";
}

// sinceText is the relative date, for where recency is the point — the
// last unlock, the last backup — and nowhere else: lists, facts and
// dialogs keep the ISO form. Today and yesterday keep the clock time; up
// to 59 days it counts days; past that, and for a time ahead of the
// clock, it is the ISO form after all.
export function sinceText(unix: number, nowMs: number = Date.now()): string {
  if (!unix) return dateTime(0);
  const then = new Date(unix * 1000);
  const now = new Date(nowMs);
  if (then.getTime() > nowMs) return dateTime(unix);
  const day = (d: Date): number => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
  const days = Math.round((day(now) - day(then)) / 86_400_000);
  if (days === 0) return `today, ${clockTime(unix)}`;
  if (days === 1) return `yesterday, ${clockTime(unix)}`;
  return days < 60 ? `${days} days ago` : dateTime(unix);
}

// ---- The second register (ruled 2026-10-17) -----------------------------
//
// The one table where the format's words stand: an archive's *Details*
// dialog, a warning's "Why?" and a "How this works". strings.test.ts
// exempts it from the banned terms, and nothing else. The dialog was
// *Technical details* until 2026-10-26, when the user ruled it *Details*
// (APP.md §13): *Properties* would promise Explorer's whole sheet, and the
// table is still the second register under the plainer name.
export const technicalCopy = {
  title: "Details",
  titleOf: (name: string): string => `Details: ${name}`,
  why: "Why?",
  archiveId: "Archive ID",
  currentKid: "Current KID",
  keyVersion: "Key version",
  keyVersionValue: (n: number): string => (n > 0 ? `v${n}` : "—"),
  created: "Created",
  lastStoredSize: "Last stored size",
  lastSaved: "Last saved",
  revision: "Revision",
  lastWriter: "Last writer",
  // Two rows, each its own number: one combined label wrapped in the
  // dialog's label column, and the glossary keeps "fingerprint" for the
  // hash (direction 9).
  seq: "Last seq",
  fingerprintSeq: "Fingerprint at seq",
  storedAs: "Stored as",
  policy: "Policy",
  lastPath: "Last path",
  fingerprint: "Fingerprint (SHA-256 of the file)",
  // One caption under the dialog's rows (direction 9): what the
  // fingerprint is good for, and what it is not.
  fingerprintNote: "A fingerprint tells this file from another copy of it, such as a restored backup. It is not a check of the file's contents.",
  receipt: "Receipt",
  receiptPending: "Pending",
  // A value's menu (APP.md §13): the value, or every row as
  // "Label: value" lines for a report (direction 7).
  copy: "Copy",
  copyAll: "Copy all as text",
  keyVersions: "Key versions",
  columns: { kid: "KID", created: "Created", retired: "Retired", state: "State" },
  deriving: "Deriving the session keys.",
  // The Tampered banner's "Why?" (APP.md §13), worded from
  // VaultStatus.TamperedReason: the slot region does not match the
  // registry (FORMAT.md R25), or it does not belong with the superblock
  // (§6.2). With no reason to hand — a status from before the cause was
  // known — both causes are named, because the remedy is the same and
  // guessing one would be a claim.
  tamperedWhy: (reason?: string): string => {
    const why =
      reason === Code.CodeTamperedHash
        ? "does not match its registry"
        : reason === Code.CodeTamperedGeneration
          ? "does not belong with its superblock: it holds a key from another generation"
          : "does not match its registry, or does not belong with its superblock";
    return `The vault's slot region ${why}. Every change is disabled until a copy of this vault replaces it.`;
  },
  staleWhy: "One of the vault file's two superblock copies is damaged. Enfold opened the good one; the next write repairs the other.",
  notThisVaultWhy: "No VMK this vault keeps, current or retired, opens that file's registry: it is another vault's, or a backup from a generation this vault no longer keeps, as when this vault was rolled back to an older copy.",
  envelopeStaleWhy: "The archive's envelope still names a retired key version; Refresh fingerprint or a second re-key rewrites it.",
};

// ---- The recovery key's dialog (APP.md §6; direction 9, ruled 2026-10-18)
//
// The key ID once, as the heading's label; both risks in two sentences —
// the key opens the vault without a YubiKey, and opens nothing without
// the vault file or a backup; Print… suggested; the text file's caution
// in the body, since its own dialog went; and the optional readback.
export const revealCopy = {
  title: "Recovery key",
  // A create's or an added key's first showing.
  titleNew: "Your recovery key",
  idLabel: "Recovery key ID",
  leadNothing: "Without the vault file or a backup, this key opens nothing. Keep those too.",
  loading: "Loading…",
  // The core still refuses Enfold's own folder and the vault's
  // (vault.recovery_place); the rest is the user's to choose.
  check: "Check what I wrote",
  group: (n: number): string => `Group ${n}`,
  compare: "Compare it with what you wrote.",
  onlyACheck: "Only a check: nothing here is required.",
  print: "Print…",
  printAgain: "Print again…",
  save: "Save as a text file…",
  saveAgain: "Save again…",
  wroteDown: "I have written it down",
  done: "Done",
  saveTitle: "Save the recovery key",
  // After a save, in the text file's caution's place (ruled 2026-12-10, in
  // the real window: the three accent bars went, and the band's button
  // carries that a way was taken; where the file went is the one fact a
  // bar said that the user needs). A print and written down add no line.
  savedHint: (path: string): string => `Saved to ${path}. Keep it off this PC and out of synced folders.`,
  gone: "The recovery key could not be shown here: its one-time link was already used.",
  goneHow: "Show it again from the Vault page: unlock, then prove a YubiKey or a password once more.",
  notHeld: "The recovery key is no longer held. Show it again from the Vault page.",
  // A replacement's new key, shown before it is the vault's (APP.md §13,
  // ruled 2026-10-27): until the confirmation it opens nothing, so the
  // lead says from when it does, and "by itself" since "alone" read as
  // "only this key". No second confirmation here either (ruled 2026-09-09,
  // held for the replacement): the act's own confirmation is the one. Keep
  // mode, like every showing, is not dismissed by Escape or the backdrop:
  // Cancel is its one way out.
  titleKeep: (i: number, n: number): string => (n === 1 ? "Your new recovery key" : `New recovery key ${i} of ${n}`),
  replaces: (label: string, id: string): string => `Replaces ${label} · ${id}.`,
  // A key that cannot be shown before the commit: the ordinary showing's
  // words ("show it again from the Vault page") are false then.
  keepGone: "This recovery key could not be shown here. Nothing has changed: cancel, and start the replacement again.",
  next: "Next recovery key",
  continue: "Continue",
  // The plain-words ruling (2026-11-29): both risks open, "by itself" for
  // "without your YubiKey"; the text file's caution beside Save, before
  // the folder is chosen; showing it again with its condition.
  keepOpensNow: "Once you confirm, it opens this vault by itself. Keep it from others.",
  opensItself: "This key opens the vault file or a backup by itself. Keep it from others.",
  textFileHint: "Keep a text file off this PC and out of synced folders.",
  againAfter: "Show recovery key… shows it again, after a YubiKey or a password.",
  againOnce: "Show recovery key… shows it again once a YubiKey or a password is added.",
  // The print sheet's lines, which the dialog drew inline until the ruling
  // moved every string here.
  sheetVault: (name: string): string => `Vault: ${name}`,
  sheetPrinted: (at: string): string => `Printed: ${at}`,
  sheetBody:
    "This key opens the vault without a YubiKey or a password: anyone who has it can open every archive the vault holds the keys to. Keep it secret, and keep it where you can reach it when you need it. It does not replace the vault file itself: without that file, no key opens the archives.",
};

// ---- Replace recovery keys… inside its ceremony (APP.md §13, ruled 2026-10-27)
//
// The confirmation pairs each new key with the one it replaces, under the
// old key's name, and the end says the same as its receipt (FORMAT.md
// §18.4: the sheets carry the IDs). What the end says of earlier backups
// is what is true of them, never an order to destroy them: a merge still
// reads them. A count of one is singular everywhere (the One forms,
// chosen by keepCount).
export const replaceCopy = {
  ready: "Ready to replace",
  newKeys: "New",
  replacedKeys: "Replaced",
  readyLine: "The replaced keys stop unlocking this vault, and every new one works from now on. Check that you can read each new recovery key before you go on.",
  readyLineOne: "The replaced key stops unlocking this vault, and the new one works from now on. Check that you can read the new recovery key before you go on.",
  pair: (newId: string, oldId: string): string => `${newId} replaces ${oldId}`,
  // The Done bar in the plain-words ruling's words (2026-11-29): keep the
  // old sheets until a backup holds the new keys, then destroy them; one
  // key singular, and the backup written by the same pattern (composed).
  noBackupKeep: "No backup holds the new keys yet; keep the old sheets until one does, then destroy them.",
  noBackupKeepOne: "No backup holds the new key yet; keep the old sheet until one does, then destroy it.",
  backedUpKeep: "Keep the old sheets until the new backup opens, then destroy them.",
  backedUpKeepOne: "Keep the old sheet until the new backup opens, then destroy it.",
  // Under the bar of a backup asked for and not saved (composed by the
  // same pattern: that end's one bar says why).
  failedKeep: "Keep the old sheets until a backup holds the new keys, then destroy them.",
  failedKeepOne: "Keep the old sheet until a backup holds the new key, then destroy it.",
  // The Vault page's notice after a replacement ended without replacing
  // anything once keys were shown (lib/rekey.ts replaceNotice): the IDs,
  // since an ID is not secret and the sheets carry them.
  notAdded: (ids: string[]): string =>
    ids.length === 1
      ? `Nothing was replaced. Recovery key ${ids[0]} was shown but never added: destroy what you kept of it.`
      : `Nothing was replaced. Recovery keys ${listJoin(ids)} were shown but never added: destroy what you kept of them.`,
  // Its outcome not known (vault.indeterminate or vault.conflict): never
  // "destroy", and words true of both causes.
  unknown: (ids: string[]): string =>
    ids.length === 1
      ? `Recovery key ${ids[0]} was shown, and Enfold could not tell whether it replaced the old one. Reopen the vault; the Vault page then lists the recovery keys it has. Keep both sheets until then.`
      : `Recovery keys ${listJoin(ids)} were shown, and Enfold could not tell whether they replaced the old ones. Reopen the vault; the Vault page then lists the recovery keys it has. Keep every sheet until then.`,
};
