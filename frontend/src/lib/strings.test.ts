import { describe, expect, it } from "vitest";
import { CeremonyStep, Code } from "../../bindings/github.com/dreamxwarden01/enfold/internal/app";
import * as strings from "./strings";
import * as validate from "./validate";
import { archivePageCopy, archivesCopy, bootCopy, leadText, tamperedLead, ceremonyCopy, chipCopy, closeCopy, codeCopy, codeText, collisionCopy, commandCopy, compareCopy, compressedText, conflictCopy, refusedCopy, lockedOpenText, dialogCopy, doneCopy, firstMethodCopy, doneTitleOf, extensionNames, extractCopy, importCopy, lockCopy, phaseLeadOf, purgedText, reclaimedText, replaceCopy, retireHeld, retriesText, revealCopy, sinceText, spaceCopy, stepCopy, switchCopy, tamperedCopy, technicalCopy, typeLabel, unknownCodeParts, vaultCopy, warningCopy } from "./strings";

// ---- One word per thing (APP.md §7, ruled 2026-10-17) -------------------
//
// The format's words never reach a main surface: they stand in
// technicalCopy (an archive's Details, "Why?", "How this works") and nowhere
// else. Each banned term carries the word the screen uses instead.
const banned: [RegExp, string][] = [
  [/\bkeystores?\b/i, "the file is the vault"],
  [/\bKeys page\b/i, "the page is Vault"],
  [/\bslots?\b/i, "an unlock method"],
  [/\bways? (in|into|to unlock)\b/i, "an unlock method"],
  [/\bentangle(d|ment)?\b/i, "Password with every YubiKey"],
  [/\bsuperblocks?\b/i, "the Details dialog only"],
  [/\bregistry\b/i, "the Details dialog only"],
  [/\bKIDs?\b/, "the Details dialog only"],
  [/\bVMKs?\b/, "the Details dialog only"],
  [/\bsession keys?\b/i, "Opening the vault…"],
  [/\bgenerations?\b/i, "the Details dialog only"],
  [/\bseq\b/, "the Details dialog only"],
  [/\bzstd\b/i, "Compressed"],
  [/\benvelopes?\b/i, "the Details dialog only"],
  [/\brotat(e|es|ed|ing|ion)\b/i, "Re-key"],
  [/\benrol(l|ls|led|ling|ment)?\b/i, "add an unlock method"],
  [/\bImport records\b/i, "Import archives from a backup…"],
  [/\bImport a (copy|backup)\b/i, "Replace this vault with a copy…"],
  [/\bForget key\b/i, "Forget archive…"],
  [/\bCheck files\b/i, "Find missing files"],
  [/\bCheck (a|that a) backup\b/i, "Inspect a backup… / Test that a backup opens…"],
  // The archive's hash checks nothing inside the file (direction 9).
  [/\b(Verify|Verifying|Last verified)\b/, "Refresh fingerprint / Fingerprint"],
  // The archive row's dialog is *Details…* (ruled 2026-10-26, the user's).
  [/\bTechnical details\b/i, "Details…"],
];

// A word that must stay where it is, with the line it stays in and why.
const exceptions: { term: RegExp; line: string; why: string }[] = [
  {
    term: /\bslots?\b/i,
    line: codeCopy[Code.CodeTokenOccupied],
    why: "a PIV slot on the YubiKey, the key's own word as Yubico's tools show it, not the vault's",
  },
  {
    term: /\bslots?\b/i,
    line: codeCopy[Code.CodeTokenFull],
    why: "a PIV slot on the YubiKey, named by number as Yubico Authenticator shows it, the way out of a full YubiKey (Amendment A of FORMAT Revision 3), not the vault's",
  },
  {
    term: /\bslots?\b/i,
    line: codeCopy[Code.CodeTokenFullFixed],
    why: "a PIV slot on the YubiKey, the key's own word as Yubico's tools show it, on a YubiKey whose firmware cannot free one (Amendment A of FORMAT Revision 3), not the vault's",
  },
  {
    term: /\bslots?\b/i,
    line: switchCopy.keyLeft,
    why: "a PIV slot on the YubiKey that a key Enfold made takes, the key's own word as Yubico's tools show it, not the vault's",
  },
];

// Arguments a copy function is tried with; one that throws on a shape is
// tried with the next.
const samples: unknown[][] = [
  [],
  ["Photos 2024"],
  [3],
  [1],
  [3, "Photos 2024"],
  ["Photos 2024", true],
  [["a.efd", "b.efd"]],
  [{ replace: 1, both: 1, skip: 1 }],
  [{ retries: 3, retriesKnown: true, verified: false }],
  [Code.CodeVaultTampered, Code.CodeTamperedGeneration],
  ["raw", 0],
  ["deflate", 71],
  [1_760_000_000, 1_760_100_000_000],
  // A recovery key's branches and the singular for one: a type of
  // "recovery", a list of one ID, and a count of one after a number.
  ["Paper", "recovery"],
  [["3F7A-9C21"]],
  [48, 1],
];

function lines(path: string, v: unknown, out: [string, string][], depth = 0): void {
  if (depth > 4 || v === null || v === undefined) return;
  if (typeof v === "string") {
    out.push([path, v]);
  } else if (typeof v === "function") {
    for (const args of samples) {
      try {
        lines(`${path}(${args.length ? "…" : ""})`, (v as (...a: unknown[]) => unknown)(...args), out, depth + 1);
      } catch {
        // a shape this function does not take
      }
    }
  } else if (Array.isArray(v)) {
    v.forEach((x, i) => lines(`${path}[${i}]`, x, out, depth + 1));
  } else if (typeof v === "object") {
    for (const [k, x] of Object.entries(v as Record<string, unknown>)) lines(`${path}.${k}`, x, out, depth + 1);
  }
}

function everyLine(): [string, string][] {
  const out: [string, string][] = [];
  for (const [name, v] of Object.entries(strings)) {
    if (name === "technicalCopy") continue; // the second register
    lines(name, v, out);
  }
  for (const [name, v] of Object.entries(validate)) lines(`validate.${name}`, v, out);
  for (const code of Object.values(Code)) if (code) out.push([`codeText(${code})`, codeText(code)]);
  for (const reason of [undefined, Code.CodeTamperedHash, Code.CodeTamperedGeneration]) {
    for (const w of [Code.CodeVaultTampered, Code.CodeVaultStale, Code.CodeTokenReset, Code.CodeTokenFactoryKey]) out.push([`warningCopy(${w}, ${reason})`, warningCopy(w, reason)]);
  }
  for (const step of Object.values(CeremonyStep)) if (step) out.push([`stepText(${step})`, strings.stepText(step).title + " " + strings.stepText(step).body]);
  return out;
}

describe("one word per thing", () => {
  it("keeps the format's words off every main surface", () => {
    const hits: string[] = [];
    for (const [path, text] of everyLine()) {
      for (const [term, instead] of banned) {
        if (!term.test(text)) continue;
        if (exceptions.some((e) => e.term.source === term.source && e.line === text)) continue;
        hits.push(`${path}: ${term} in "${text}" (say: ${instead})`);
      }
    }
    expect(hits).toEqual([]);
  });
  it("walks enough of the table to mean something", () => {
    expect(everyLine().length).toBeGreaterThan(400);
  });
  it("lets the second register's table, and only it, keep them", () => {
    const tech: [string, string][] = [];
    lines("technicalCopy", technicalCopy, tech);
    expect(tech.some(([, t]) => banned.some(([term]) => term.test(t)))).toBe(true);
  });
  it("gives every exception a reason and a line that still needs it", () => {
    for (const e of exceptions) {
      expect(e.why).toBeTruthy();
      expect(e.term.test(e.line), e.line).toBe(true);
    }
  });
});

// The verb table and the dialog template (strings.ts head).
describe("the verb table", () => {
  it("ends a command with an ellipsis exactly when a dialog or a picker follows", () => {
    const opensNothing = ["open", "close", "closeArchive", "closeAll", "hide", "unhide", "restore", "refreshFingerprint", "showInExplorer", "findMissing", "reopen", "lockNow", "unlock", "forceClose", "forceCloseAll", "copyName", "paste"];
    for (const [k, v] of Object.entries(commandCopy)) {
      expect(v.endsWith("…"), k).toBe(!opensNothing.includes(k));
    }
  });
  it("has no ellipsis on a dialog's primary, save where a picker follows", () => {
    const primaries = Object.entries(dialogCopy).flatMap(([k, v]) =>
      typeof v === "object" && v && "primary" in v ? [[k, (v as { primary: string }).primary] as const] : [],
    );
    expect(primaries.length).toBeGreaterThan(8);
    for (const [k, p] of primaries) expect(p.endsWith("…"), k).toBe(k === "newArchive");
  });
  it("asks a consequence dialog's title as a question, and keeps its body to two sentences", () => {
    const d = dialogCopy;
    const asks = [d.deleteArchive.title("Photos 2024"), d.forgetArchive.title("Photos 2024"), d.compact.title("Photos 2024"), d.rekeyArchive.title("Photos 2024"), d.rekeyVault.title, d.removeUnlockMethod.title("Desk key"), d.removeUnlockMethod.title("Password", "2026-09-01"), d.passwordOn.title, d.passwordChange.title, d.passwordOff.title, d.replaceRecoveryKeys.title(1), d.replaceRecoveryKeys.title(2)];
    for (const t of asks) expect(t).toMatch(/\?$/);
    const bodies = [
      d.deleteArchive.body("D:\\Archives\\photos-2024.efd"), d.forgetArchive.body("2026-11-12"), d.compact.body, d.rekeyArchive.body, d.rekeyVault.body,
      d.removeUnlockMethod.body("Desk key", "hardware"), d.removeUnlockMethod.body("Paper", "recovery"), d.removeUnlockMethod.body("Password", "password"), d.passwordOff.body,
      d.removeUnlockMethod.body("Desk key", "hardware", 2), d.removeUnlockMethod.body("Paper", "recovery", 1, "40E7-56A3"), d.passwordOn.bodyNow, d.passwordChange.bodyNow, switchCopy.formBody(2),
      d.replaceRecoveryKeys.bodyNow(1), d.replaceRecoveryKeys.bodyNow(2),
    ];
    for (const b of bodies) expect(b.split(/(?<=[.?!])\s+(?=[A-Z])/).length, b).toBeLessThanOrEqual(2);
    // A backup holds the recovery keys alone (FORMAT R28): only a recovery
    // key's removal names backups that still open with it.
    expect(d.removeUnlockMethod.body("Desk key", "hardware")).not.toMatch(/backup/);
    expect(d.removeUnlockMethod.body("Password", "password")).not.toMatch(/backup/);
    expect(d.removeUnlockMethod.body("Paper", "recovery")).toContain("Earlier copies and backups");
    expect(d.removeUnlockMethod.title("Password", "2026-09-01")).toBe("Remove Password (added 2026-09-01)?");
  });
  it("puts every chip in sentence case", () => {
    for (const [k, v] of Object.entries(chipCopy)) {
      const t = typeof v === "function" ? v("2026-10-13") : v;
      expect(t[0], k).toBe(t[0].toUpperCase());
    }
  });
});

// The phase 1 visual checks (ruled 2026-10-17): one name and one order
// for card 2, the YubiKey never a bare "key", the purge's consequence
// first, and one sentence for the backup that may still open an archive.
describe("the lock screen's and the dialogs' words", () => {
  it("names card 2 in its fields' order, the PIN first", () => {
    expect(ceremonyCopy.pinAndPassword).toBe("PIN and password");
    for (const line of [ceremonyCopy.pinAndPassword]) {
      expect(line.indexOf("PIN"), line).toBeGreaterThanOrEqual(0);
      expect(line.indexOf("PIN"), line).toBeLessThan(line.indexOf("password"));
    }
    // The setting's 'i' says the same order (the plain-words ruling,
    // 2026-11-29): the password is asked after the PIN.
    expect(vaultCopy.passwordInfo).toContain("asks for this password after its PIN");
  });
  it("never calls the YubiKey a bare key", () => {
    // "the key Enfold needs" (token.cannot_make, the owner's ruling 4 of
    // 2026-12-07, its words) is the key Enfold makes on the YubiKey, named
    // by whose it is, never the YubiKey: the one phrase let through.
    const bare = /\b(the|this) key\b(?! Enfold needs\b)/i;
    for (const code of Object.values(Code)) {
      if (code && code.startsWith("token.")) expect(codeText(code), code).not.toMatch(bare);
    }
    expect(codeText(Code.CodePasswordDeadline)).not.toMatch(/\bthe key\b/i);
    expect(lockCopy.insertLine("Personal vault")).toBe("Waiting for a YubiKey that unlocks Personal vault.");
    for (const s of [lockCopy.stepKey, lockCopy.lastTry, lockCopy.stoppedWaiting, lockCopy.stoppedLine, lockCopy.insertStill]) expect(s, s).not.toMatch(/\b(the|this|a) key\b|^key\b/i);
  });
  it("says what the purge means, the consequence first and no key", () => {
    expect(purgedText(["Old laptop backup"])).toBe('"Old laptop backup" was forgotten more than 30 days ago, so it can no longer be opened.');
    expect(purgedText(["A", "B"])).toMatch(/^2 forgotten archives can no longer be opened: A, B\./);
    for (const t of [purgedText(["A"]), purgedText(["A", "B"])]) expect(t).not.toMatch(/\bkeys?\b/i);
  });
  it("keeps the backup's safety net to one sentence", () => {
    const line = dialogCopy.lastBackup("2026-09-25");
    expect(line).toBe("The last backup of this vault, 2026-09-25, can open this archive if you still have it.");
    expect(line.split(/(?<=[.;?!])\s+/).length).toBe(1);
  });
  it("ends a lock-screen command that opens a dialog with an ellipsis", () => {
    expect(lockCopy.createInstead.endsWith("…")).toBe(true);
    for (const s of [lockCopy.findIt, lockCopy.useThatCopy, lockCopy.restoreOther]) expect(s.endsWith("…"), s).toBe(true);
  });
  it("says the stage's edge states in the house voice: no contraction, no bare key", () => {
    const said = [
      lockCopy.noMatch("Personal vault"), lockCopy.busyLead("Personal vault"), lockCopy.busyLine, lockCopy.absentLead("Personal vault"),
      lockCopy.damagedLead("Personal vault"), lockCopy.keptCopy("2026-10-01"), lockCopy.rebuildLine, lockCopy.finishLead("Personal vault"),
      lockCopy.pendingTouch, lockCopy.continueUnlocking,
      ceremonyCopy.blockedLead, ceremonyCopy.blockedMeans, ceremonyCopy.blockedMeansWayOut, lockCopy.pinLead, lockCopy.brokenLine(""), lockCopy.brokenLine("yesterday, 17:10"), lockCopy.header.busy, stepCopy[CeremonyStep.StepBlocked].body, ceremonyCopy.groupsMistyped([3]), ceremonyCopy.groupsMistyped([3, 5]),
      ceremonyCopy.insertProve, ceremonyCopy.insertProveLine(["Desk"], true), ceremonyCopy.insertProveLine(["Desk"], false), ceremonyCopy.insertNew, ...ceremonyCopy.halves,
      ceremonyCopy.swapLead("Desk"), ceremonyCopy.swapLine, ceremonyCopy.checking, ceremonyCopy.lastTryHere, ...Object.values(ceremonyCopy.doneTitle),
      ceremonyCopy.typeProve, ceremonyCopy.typeProveLine(true), ceremonyCopy.typeProveLine(false), codeText("vault.broken"), codeText("vault.indeterminate"),
      stepCopy[CeremonyStep.StepTwoKeys].title, stepCopy[CeremonyStep.StepTwoKeys].body, ...Object.values(lockCopy.derivingLead), lockCopy.done.created,
    ];
    for (const s of said) {
      expect(s, s).not.toMatch(/n't|'re|'ll|'ve|it's/i);
      // "key ID" is the recovery sheet's own word for its ID.
      expect(s, s).not.toMatch(/\b(the|this|a) key\b(?! ID)/i);
    }
    expect(lockCopy.noMatch("Personal vault")).toBe("This YubiKey is not one of Personal vault's unlock methods");
    // Only an enrolment's wait says what comes next (APP.md §13).
    expect(ceremonyCopy.insertProveLine(["Desk", "Travel"], true)).toBe("Desk, or Travel. The new unlock method comes next.");
    expect(ceremonyCopy.insertProveLine(["Desk"], false)).toBe("Desk.");
    expect(ceremonyCopy.insertProveLine([], false)).toBe("");
    // A typed proof says why; only an enrolment's what comes next.
    expect(ceremonyCopy.typeProveLine(false)).toBe("It proves it is you.");
    expect(ceremonyCopy.typeProveLine(true)).toBe("The new unlock method comes next.");
    // The broken line names what is reopened, the lock screen's button.
    expect(codeText("vault.broken")).toBe("A save could not be confirmed. Reopen the vault to see which version was kept.");
    // Whose PIN is in the lead; the bar is one sentence, the way out after its meaning.
    expect(ceremonyCopy.blockedLead).toBe("This YubiKey's PIN is blocked");
    expect(ceremonyCopy.blockedMeansWayOut.startsWith(ceremonyCopy.blockedMeans.slice(0, -1))).toBe(true);
    // A broken vault's caption names the state the header names.
    expect(lockCopy.brokenLine("")).toBe(lockCopy.header.broken);
    expect(lockCopy.brokenLine("yesterday, 17:10").startsWith(`${lockCopy.header.broken} · `)).toBe(true);
    expect(ceremonyCopy.groupsMistyped([3])).toBe("Group 3 does not check out. Compare its six digits with the sheet.");
    expect(ceremonyCopy.groupsMistyped([2, 3, 5])).toBe("Groups 2, 3 and 5 do not check out. Compare their digits with the sheet.");
    expect(ceremonyCopy.groupsTyped(5, 8)).toBe("5 of 8 groups");
    expect(stepCopy[CeremonyStep.StepPIN].body).toBe("");
  });
  it("asks the close question in the order its buttons stand", () => {
    expect(closeCopy.body.indexOf("Quit")).toBe(0);
    expect(closeCopy.body.indexOf("tray")).toBeGreaterThan(0);
  });
  // The questions while an operation runs (APP.md §2.4; ruled 2026-11-03).
  it("says what runs and what each answer does, agreeing in number, and then that it has finished", () => {
    expect(closeCopy.stillRunning("Adding 20 files to Photos 2024", 0, true)).toBe("Adding 20 files to Photos 2024 is still running. Quit stops it; in the tray it goes on.");
    expect(closeCopy.stillRunning("Adding 20 files to Photos 2024", 0, false)).toBe("Adding 20 files to Photos 2024 is still running. Quit stops it.");
    expect(closeCopy.stillRunning("Adding 20 files to Photos 2024", 1, true)).toBe("Adding 20 files to Photos 2024 and 1 other operation are still running. Quit stops them; in the tray they go on.");
    expect(closeCopy.stillRunning("Adding 20 files to Photos 2024", 2, false)).toBe("Adding 20 files to Photos 2024 and 2 other operations are still running. Quit stops them.");
    expect(closeCopy.finished("Adding 20 files to Photos 2024", 0)).toBe("Adding 20 files to Photos 2024 has finished.");
    expect(closeCopy.finished("Adding 20 files to Photos 2024", 1)).toBe("Adding 20 files to Photos 2024 and 1 other operation have finished.");
    // The quit question offers no tray: Quit and Keep running.
    expect(closeCopy.quitTitle).toBe("Quit Enfold?");
    expect(closeCopy.keepRunning).toBe("Keep running");
    expect(closeCopy.quit).toBe("Quit");
  });
  it("says a backup check's outcome one way, on the lock screen and in the panel", () => {
    expect(ceremonyCopy.verified(1)).toBe("The backup opens. 1 archive inside.");
    expect(ceremonyCopy.verified(3)).toBe("The backup opens. 3 archives inside.");
  });
  it("agrees in number when archives keep a vault from being created", () => {
    expect(lockCopy.stillOpen(1)).toBe("1 archive is still open. Close it first: its saves would land in the wrong vault.");
    expect(lockCopy.stillOpen(2)).toMatch(/^2 archives are still open\. Close them first: their saves/);
  });
  it("names the YubiKey, never a bare key, in the strip's and the panel's lines", () => {
    const said = [lockCopy.pendingTouch, ceremonyCopy.touchCount(2), ceremonyCopy.swapLead("Desk"), ceremonyCopy.swapLead(""), ceremonyCopy.swapLine, stepCopy[CeremonyStep.StepBlocked].title];
    for (const s of said) expect(s).not.toMatch(/\b(the|this) key\b/i);
    // The core's InsertLabel, "the key to enroll", is never shown: the
    // swap names the YubiKey to remove and says the new one follows.
    expect(ceremonyCopy.swapLead("Desk")).toBe("Remove Desk");
    expect(ceremonyCopy.swapLine).toBe("Then insert the new YubiKey. Enfold carries on by itself.");
    expect(stepCopy[CeremonyStep.StepBlocked].title).toBe("The PIN is blocked. Use your recovery key.");
  });
  // The add flow (ruled 2026-11-06): the already-unlocks wait, the second
  // half's PIN, the last try's way out and the list's field, in the house
  // voice and the glossary's words.
  it("says the add flow's new lines in the glossary's words", () => {
    const said = [ceremonyCopy.alreadyLead("YubiKey 35678166"), ceremonyCopy.alreadyLead(""), ceremonyCopy.alreadyLine, ceremonyCopy.pinNew, ceremonyCopy.lastTryWayOut, ceremonyCopy.blockedMeansProve, dialogCopy.addUnlockMethod.nameKey];
    for (const s of said) {
      expect(s, s).not.toMatch(/n't|'re|'ll|'ve|it's/i);
      expect(s, s).not.toMatch(/\b(the|this|a) key\b|^key\b/i);
    }
    expect(ceremonyCopy.alreadyLead("YubiKey 35678166")).toBe("YubiKey 35678166 already unlocks this vault");
    expect(ceremonyCopy.alreadyLead("")).toBe("This YubiKey already unlocks this vault");
    expect(ceremonyCopy.alreadyLine).toBe("Remove it, then insert the YubiKey to add. Enfold carries on by itself.");
    expect(ceremonyCopy.pinNew).toBe("Type the new YubiKey's PIN");
    expect(dialogCopy.addUnlockMethod.nameKey).toBe("Name this YubiKey");
    // The last try's way out begins as the consequence alone does, and names the recovery key.
    expect(ceremonyCopy.lastTryWayOut.startsWith("A wrong PIN now blocks this YubiKey's PIN")).toBe(true);
    expect(ceremonyCopy.lastTryWayOut).toMatch(/recovery key/);
    // A blocked PIN in an enrolment's proof (R8): the lock screen's Blocked
    // sentence, its meaning first, then the way out as the last try says it.
    expect(ceremonyCopy.blockedMeansProve.startsWith(ceremonyCopy.blockedMeans.slice(0, -1) + "; ")).toBe(true);
    expect(ceremonyCopy.blockedMeansProve.endsWith(ceremonyCopy.lastTryWayOut.slice(ceremonyCopy.lastTryWayOut.indexOf(";")))).toBe(true);
    expect(ceremonyCopy.blockedMeansProve.split(/(?<=[.?!])\s+/).length).toBe(1);
    // The greyed Password is gone with its words (R6).
    expect("passwordNotHere" in dialogCopy.addUnlockMethod).toBe(false);
  });
});

// Direction 9 (ruled 2026-10-18): safety's receipts, said as what they are.
describe("the receipts' words", () => {
  const house = /n't|'re|'ll|'ve|it's/i;
  it("says the fingerprint is which copy, never a check", () => {
    expect(archivesCopy.fingerprint({ kind: "current", behind: 0 })).toBe("Matches the last save");
    expect(archivesCopy.fingerprint({ kind: "behind", behind: 1 })).toBe("From 1 save ago");
    expect(archivesCopy.fingerprint({ kind: "behind", behind: 2 })).toBe("From 2 saves ago");
    // never taken: said, not counted from seq 0; owed: no number claimed
    expect(archivesCopy.fingerprint({ kind: "none", behind: 0 })).toBe("Not taken yet");
    expect(archivesCopy.fingerprint({ kind: "owed", behind: 3 })).toBe("From before the last save");
    expect(archivesCopy.facts.fingerprint).toBe("Fingerprint");
    expect(commandCopy.refreshFingerprint).toBe("Refresh fingerprint");
    expect(technicalCopy.fingerprint).toBe("Fingerprint (SHA-256 of the file)");
    expect(technicalCopy.fingerprintNote).toMatch(/It is not a check of the file's contents\.$/);
    // one word for the thing in that dialog: never a bare "hash" beside it
    expect([technicalCopy.seq, technicalCopy.fingerprintSeq]).toEqual(["Last seq", "Fingerprint at seq"]);
    expect(codeText(Code.CodeArchiveCopyMismatch)).toContain("Your next save, or Refresh fingerprint, makes it the current one.");
    expect(technicalCopy.envelopeStaleWhy).not.toMatch(/\bVerify\b/);
  });
  it("names the archive row's dialog Details, its title too (ruled 2026-10-26)", () => {
    expect(archivesCopy.details).toBe("Details…");
    expect(strings.keyTitles.details).toBe("Details… (Alt+Enter)");
    expect(technicalCopy.title).toBe("Details");
    expect(technicalCopy.titleOf("Photos 2024")).toBe("Details: Photos 2024");
    // The Tampered banner's Why? keeps its own name.
    expect(technicalCopy.why).toBe("Why?");
  });
  it("says turning the password off in two sentences, on a standard button", () => {
    expect(dialogCopy.passwordOff.body).toBe("After this, a YubiKey opens the vault with its PIN and touch alone. One of the vault's unlock methods is asked for first.");
    expect(dialogCopy.passwordOff.primary).toBe("Turn off the password");
  });
  it("says what an extract makes, every time", () => {
    expect(extractCopy.ordinaryFiles).toBe("The extracted copies are ordinary files, outside Enfold's protection.");
  });
  it("gives the recovery key both risks, one paragraph each", () => {
    expect(revealCopy.leadNothing).toBe("Without the vault file or a backup, this key opens nothing. Keep those too.");
    expect(revealCopy.group(3)).toBe("Group 3");
  });
  it("names the boot failure and copies its details in one line", () => {
    expect(bootCopy.title).toBe("Enfold could not start");
    expect(bootCopy.details("internal", "2026-10-18T09:12:00.000Z")).toBe("Enfold could not start · internal · 2026-10-18T09:12:00.000Z");
  });
  it("says the Tampered banner's three sentences, the archive files last", () => {
    expect(tamperedCopy()).toBe("This vault file does not match itself, so it may have been changed outside Enfold. Changes to the vault are off until you replace it with a copy you trust. Your archive files are not affected.");
    // the same words whatever the reason; the cause is the Why?'s
    expect(tamperedCopy(Code.CodeTamperedGeneration)).toBe(tamperedCopy());
    expect(warningCopy(Code.CodeVaultTampered, Code.CodeTamperedHash)).toBe(tamperedCopy());
    // no "above": the banner stands under the commands on the list pages;
    // a greyed title says the way alone (the plain-words ruling, 2026-11-29)
    expect(vaultCopy.changesOff).toBe("Replace the vault from the banner first.");
    // The rule line is true of the core: 2 YubiKeys without the password keep the rule with no recovery key.
    expect(vaultCopy.rule).toBe("The vault always keeps 2 unlock methods, one without the password.");
    // A card's meta drops only a repeated name, never how it opens.
    expect(vaultCopy.cardMeta("hardware", "YubiKey", "", "2026-11-01")).toBe("PIN and touch · added 2026-11-01");
    expect(vaultCopy.cardMeta("hardware", "Office", "", "2026-11-01")).toBe("YubiKey · PIN and touch · added 2026-11-01");
    expect(vaultCopy.cardMeta("password", "Password", "", "2026-09-01")).toBe("Added 2026-09-01");
  });
  it("splits each banner where its strong first sentence ends", () => {
    expect(tamperedLead()).toEqual({ head: "This vault file does not match itself, so it may have been changed outside Enfold.", rest: "Changes to the vault are off until you replace it with a copy you trust. Your archive files are not affected." });
    expect(leadText(tamperedLead(Code.CodeTamperedHash))).toBe(tamperedCopy());
    expect(archivesCopy.lockedBannerLead(["Photos 2024"]).head).toBe("The vault is locked.");
    expect(archivePageCopy.lockedBannerLead("Photos 2024").head).toBe("The vault is locked.");
    expect(lockCopy.openWhileLockedLead(["Photos 2024"])).toEqual({ head: "Photos 2024 is still open in Enfold, decrypted.", rest: "Changes to it are still saved." });
    // a name holding ". " is never split inside
    expect(lockCopy.openWhileLockedLead(["Vol. 2"]).head).toBe("Vol. 2 is still open in Enfold, decrypted.");
    for (const names of [["Photos 2024"], ["A", "B"], []]) {
      expect(leadText(archivesCopy.lockedBannerLead(names))).toBe(archivesCopy.lockedBanner(names));
    }
    expect(leadText(lockCopy.openWhileLockedLead(["A", "B"]))).toBe(lockCopy.openWhileLocked(["A", "B"]));
    expect(leadText(archivePageCopy.lockedBannerLead("Photos 2024"))).toBe(archivePageCopy.lockedBanner("Photos 2024"));
  });
  it("says what a lock left open is: decrypted, and still saving", () => {
    expect(lockCopy.openWhileLocked(["Photos 2024"])).toBe("Photos 2024 is still open in Enfold, decrypted. Changes to it are still saved.");
    expect(lockCopy.openWhileLocked(["Photos 2024", "Family videos"])).toBe("2 archives are still open in Enfold, decrypted. Changes to them are still saved.");
    // The lock screen's quiet line (ruled 2026-11-03): the name or the
    // count strong, the fact after it, no full stop; the whole notice is
    // its tooltip, so nothing the line drops is lost.
    expect(lockCopy.openLine(["Photos 2024"])).toEqual({ head: "Photos 2024", rest: "is still open, decrypted" });
    expect(leadText(lockCopy.openLine(["Photos 2024", "Family videos"]))).toBe("2 archives are still open, decrypted");
    expect(lockCopy.openLine(["Vol. 2"]).head).toBe("Vol. 2");
    expect(archivesCopy.lockedBanner(["Photos 2024"])).toBe("The vault is locked. Photos 2024 is still open: decrypted, and changes to it are still saved.");
    expect(archivesCopy.lockedBanner(["Photos 2024", "Family videos"])).toBe("The vault is locked. 2 archives are still open: decrypted, and changes to them are still saved.");
    expect(archivesCopy.lockedBanner([])).toBe("The vault is locked.");
    expect(archivePageCopy.lockedBanner("Photos 2024")).toBe(lockedOpenText(["Photos 2024"]));
    expect([lockCopy.closeIt, lockCopy.closeThem, commandCopy.closeArchive, commandCopy.closeAll]).toEqual(["Close it", "Close them", "Close archive", "Close all"]);
    // the old reassurance, gone everywhere
    for (const s of [lockCopy.openWhileLocked(["A"]), lockCopy.openWhileLocked(["A", "B"]), lockedOpenText(["A"]), lockedOpenText(["A", "B"])]) {
      expect(s).not.toMatch(/brows|stays open while|needs the vault/i);
    }
  });
  it("says the backups card's consequence, behind its head's 'i', and caveat", () => {
    expect(vaultCopy.backupsInfo).toBe("Your archives open only with this vault file or a backup of it. A recovery key opens either one; it cannot replace them.");
    expect(vaultCopy.backupCaveat).toBe("Recorded here, not proof the file is still there.");
  });
  it("keeps the house voice in every new line", () => {
    const said = [
      tamperedCopy(), vaultCopy.changesOff, vaultCopy.backupsInfo, vaultCopy.backupCaveat, vaultCopy.backupNeverHead, vaultCopy.backupNever(3), vaultCopy.backupLacks(2, 1),
      lockCopy.openWhileLocked(["Photos 2024"]), lockCopy.openWhileLocked(["A", "B"]), lockedOpenText(["Photos 2024"]), lockedOpenText(["A", "B"]),
      ...Object.values(revealCopy).filter((v): v is string => typeof v === "string"), revealCopy.savedHint("E:\\key.txt"),
      bootCopy.title, bootCopy.openFolder, bootCopy.copied, extractCopy.ordinaryFiles, dialogCopy.passwordOff.body, archivesCopy.fingerprint({ kind: "behind", behind: 2 }), archivesCopy.fingerprint({ kind: "none", behind: 0 }), archivesCopy.fingerprint({ kind: "owed", behind: 0 }),
      technicalCopy.fingerprintNote, lockCopy.tamperedWhyTitle,
      // One Extract… and its questions (direction 7).
      extractCopy.title("Photos 2024"), extractCopy.scopeLegend, extractCopy.scopeSelection(4), extractCopy.scopeAll("Photos 2024"),
      conflictCopy.replaceSays(3), conflictCopy.skipSays(3, 9), conflictCopy.skipSays(1, 0), conflictCopy.decideSays(3), compareCopy.keepBoth,
      collisionCopy.kind(true, false), collisionCopy.replaceSays(2), collisionCopy.keepBothSays(2), collisionCopy.skipSays({ files: 2, folders: 0 }, 1), collisionCopy.replaceOff, collisionCopy.kind(true, true), collisionCopy.mergeNote(1, 0), collisionCopy.mergeNote(2, 1), collisionCopy.replaceInside, collisionCopy.replaceInsideSays, collisionCopy.keepBothInsideSays, collisionCopy.skipInside, collisionCopy.skipInsideSays,
      refusedCopy.notWritten("a.jpg"), refusedCopy.how, refusedCopy.sameForRest(3),
    ];
    for (const s of said) expect(s, s).not.toMatch(house);
  });

  // A secret field's refusal (ruled 2026-12-11; lib/secretChars): one
  // caption line under the field, in two short sentences, saying what
  // cannot go there and that nothing was changed; the lock screen keeps one
  // reserved line for it, so it stays short.
  it("says a refused character's line in the house voice, in two short sentences", () => {
    const line = strings.secretFieldCopy.charsRefused;
    expect(line).toBe("No Chinese, Japanese, Korean text or marks. Nothing changed.");
    expect(line).not.toMatch(house);
    expect(line.split(/(?<=\.)\s+/)).toHaveLength(2);
    expect(line.split(/\s+/).length).toBeLessThanOrEqual(12);
    expect(line).not.toMatch(/\bsecret\b|\bpaste|\binput method|\bIME\b/i);
  });
});

// The re-key question at a removal, a password change and turning the
// password on, and Replace recovery keys… (DESIGN §5, ruled 2026-10-27):
// every line pinned, so that a change to one is a change someone meant.
describe("the re-key question and the replacement (DESIGN §5, ruled 2026-10-27)", () => {
  const d = dialogCopy;
  const house = /n't|'re|'ll|'ve|it's/i;
  const bare = /\b(the|this|a) key\b(?! ID)/i;
  const strs = (o: object): string[] => Object.values(o).filter((v): v is string => typeof v === "string");
  // Every line this change adds, for the house voice and the no-bare-key walk.
  const added = (): string[] => [
    ...strs(d.rekeyQuestion),
    ...strs(d.backupAfter), d.backupAfter.last("3 days ago"), ...Object.values(d.primaries).flat(), d.replaceOne,
    d.removeUnlockMethod.title("Desk key", "2026-09-01"), d.removeUnlockMethod.body("Desk key", "hardware"), d.removeUnlockMethod.body("Paper", "recovery"),
    d.removeUnlockMethod.body("Desk key", "hardware", 2), d.removeUnlockMethod.body("Paper", "recovery", 1, "40E7-56A3"),
    d.removeUnlockMethod.lastProtector,
    ...strs(d.rekeyLine), d.rekeyInfo, d.rekeyInfoRecovery, d.backupInfo, d.rekeyVault.whenInfo, d.rekeyVault.next(true), d.rekeyVault.next(false),
    d.replaceRecoveryKeys.title(1), d.replaceRecoveryKeys.title(2), d.replaceRecoveryKeys.bodyNow(1), d.replaceRecoveryKeys.bodyNow(2), d.replaceRecoveryKeys.whenInfo, d.replaceRecoveryKeys.readyNote(10),
    d.passwordOn.bodyNow, d.passwordOn.nextLine, d.passwordChange.bodyNow, d.passwordChange.nextLine, d.rekeyVault.body,
    ...Object.values(ceremonyCopy.doneRekeyed), ...Object.values(ceremonyCopy.phaseLead), ...Object.values(ceremonyCopy.followUp), ...Object.values(ceremonyCopy.retireWhat),
    ceremonyCopy.doneTitle.password, ceremonyCopy.nothingChanged, ceremonyCopy.backupNotSavedBar(codeText("io")), ceremonyCopy.retireNow("still opens with the removed unlock method"), ceremonyCopy.retireWhy(codeText("io")),
    ceremonyCopy.retireNothing, ceremonyCopy.retireRemnant(true), ceremonyCopy.retireRemnant(false), ceremonyCopy.retireWhyTitle, ceremonyCopy.backupWaits, ...Object.values(ceremonyCopy.nextLine),
    ceremonyCopy.keysNeverAdded, ceremonyCopy.keysNeverAddedOne, ceremonyCopy.keysWorkIfListed, ceremonyCopy.keysWorkIfListedOne, ceremonyCopy.afterRecoveryProof,
    ceremonyCopy.recoveryNote.enroll, ceremonyCopy.recoveryNote.enrollRecovery, ceremonyCopy.recoveryNote.remove, ceremonyCopy.recoveryNote.only, ceremonyCopy.recoveryNote.onlyOne, ceremonyCopy.recoveryNote.nextMethod,
    ...strs(replaceCopy), replaceCopy.pair("3F7A-9C21", "51D0-77AA"), replaceCopy.notAdded(["3F7A-9C21"]), replaceCopy.notAdded(["3F7A-9C21", "0B44-1E07"]), replaceCopy.unknown(["3F7A-9C21"]), replaceCopy.unknown(["3F7A-9C21", "0B44-1E07"]),
    revealCopy.titleKeep(1, 1), revealCopy.titleKeep(1, 2), revealCopy.replaces("Safe", "51D0-77AA"), revealCopy.keepGone, revealCopy.next, revealCopy.continue,
    vaultCopy.ceremonyTitle.password, vaultCopy.ceremonyTitle.replace, vaultCopy.ceremonyTitle.replaceOne, vaultCopy.backupBeforeRekey, vaultCopy.backupKeysReplaced, vaultCopy.noRecoveryToReplace, vaultCopy.replaceNeedsProtector, vaultCopy.ruleYubiKey, vaultCopy.setupLine(1), vaultCopy.setupLine(2),
    commandCopy.replaceRecoveryKeys, retireHeld, codeText("vault.retire_owed"), codeText("vault.setup_password_on"),
    stepCopy[CeremonyStep.StepKeepKey].title, stepCopy[CeremonyStep.StepKeepKey].body, stepCopy[CeremonyStep.StepConfirm].title,
  ];

  it("asks the fact, never the technical choice, with the re-keying answer first", () => {
    expect(d.rekeyQuestion).toEqual({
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
    });
  });
  it("offers the backup after the change: the tick, the last backup as its hint, why behind its 'i'", () => {
    const b = d.backupAfter;
    expect(b.tick).toBe("Export a backup afterwards");
    expect(b.lastNone).toBe("Last backup: none recorded");
    expect(b.last("3 days ago")).toBe("Last backup: 3 days ago");
    expect(b.none).toBe("No backup of this vault can be made without a recovery key.");
    expect(d.backupInfo).toBe("A backup made before now is at the vault's old key; restoring it would bring that key back. One made afterwards would not.");
    // The reasons by act and answer went with the plain-words ruling.
    for (const k of ["whyRekey", "whyRecovery", "whyReplace", "whyReplaceOne"]) expect(k in b, k).toBe(false);
    for (const k of ["lastBackup", "noBackup", "backupWhy", "backupFirst", "primaryWithBackup"]) expect(k in d.rekeyVault, k).toBe(false);
  });
  it("names what each primary does", () => {
    expect(d.primaries).toEqual({
      remove: ["Remove unlock method", "Remove and re-key", "Remove, then back up", "Remove, re-key and back up"],
      password: ["Change password", "Change and re-key", "Change, then back up", "Change, re-key and back up"],
      on: ["Turn on password", "Turn on and re-key", "Turn on, then back up", "Turn on, re-key and back up"],
      rotate: ["Re-key vault", "Re-key vault", "Re-key, then back up", "Re-key, then back up"],
      replace: ["Replace recovery keys", "Replace recovery keys", "Replace, then back up", "Replace, then back up"],
    });
    expect(d.replaceOne).toBe("Replace recovery key");
    for (const p of [...Object.values(d.primaries).flat(), d.replaceOne]) expect(p.endsWith("…"), p).toBe(false);
  });
  it("says the remove dialog's lines", () => {
    const r = d.removeUnlockMethod;
    // The switch still says the replaced copies its own way until its form is rebuilt.
    // The plain-words ruling (2026-11-29): the body with the copies that
    // still open and the replaced copies' way out; the bar where no YubiKey
    // or password stays; How this works gone.
    expect(r.lastProtector).toBe("After this only the recovery keys open the vault. Add a YubiKey or a password here afterwards.");
    expect("how" in r).toBe(false);
    expect("primary" in r).toBe(false);
  });
  it("says Replace recovery keys…'s dialog, singular for one key", () => {
    const r = d.replaceRecoveryKeys;
    expect([r.title(1), r.title(2)]).toEqual(["Replace the recovery key?", "Replace the 2 recovery keys?"]);
  });
  it("says the password's dialogs truly: no field for the old password, though a YubiKey's proof asks the current one", () => {
    // The plain-words ruling (2026-11-29): what re-keying does and leaves
    // open; who is asked on the Next line.
    expect(d.rekeyVault.body).toBe("Every unlock method gets the vault's new key. Earlier copies and backups keep opening with the unlock methods they had, and reaching the archives they held.");
    expect(d.rekeyVault.next(true)).toBe("Next: one unlock method; the other YubiKeys need not be present.");
    expect(d.rekeyVault.next(false)).toBe("Next: one unlock method.");
  });
  it("says the replacement's ceremony, its receipt and its end, singular for one key", () => {
    expect(replaceCopy.ready).toBe("Ready to replace");
    expect(stepCopy[CeremonyStep.StepConfirm].title).toBe(replaceCopy.ready);
    expect(replaceCopy.pair("3F7A-9C21", "51D0-77AA")).toBe("3F7A-9C21 replaces 51D0-77AA");
    expect(replaceCopy.readyLine).toBe("The replaced keys stop unlocking this vault, and every new one works from now on. Check that you can read each new recovery key before you go on.");
    expect(replaceCopy.readyLineOne).toBe("The replaced key stops unlocking this vault, and the new one works from now on. Check that you can read the new recovery key before you go on.");
    expect([replaceCopy.newKeys, replaceCopy.replacedKeys]).toEqual(["New", "Replaced"]);
    // The earlier backups are said, never ordered destroyed: a merge reads them.
    // The Done's lines (the plain-words ruling, 2026-11-29): keep the old
    // sheets until a backup holds the new keys, then destroy them.
    expect(replaceCopy.backedUpKeep).toBe("Keep the old sheets until the new backup opens, then destroy them.");
    expect(replaceCopy.failedKeep).toBe("Keep the old sheets until a backup holds the new keys, then destroy them.");
    for (const t of [replaceCopy.noBackupKeep, replaceCopy.noBackupKeepOne, replaceCopy.backedUpKeep, replaceCopy.backedUpKeepOne, replaceCopy.failedKeep, replaceCopy.failedKeepOne]) expect(t, t).toMatch(/then destroy (them|it)\.$/);
  });
  it("names the keys a replacement showed and never added, and never says destroy when it is not known", () => {
    expect(replaceCopy.notAdded(["3F7A-9C21"])).toBe("Nothing was replaced. Recovery key 3F7A-9C21 was shown but never added: destroy what you kept of it.");
    expect(replaceCopy.notAdded(["3F7A-9C21", "0B44-1E07"])).toBe("Nothing was replaced. Recovery keys 3F7A-9C21 and 0B44-1E07 were shown but never added: destroy what you kept of them.");
    expect(replaceCopy.notAdded(["A", "B", "C"])).toContain("Recovery keys A, B and C were shown");
    expect(replaceCopy.unknown(["3F7A-9C21"])).toBe("Recovery key 3F7A-9C21 was shown, and Enfold could not tell whether it replaced the old one. Reopen the vault; the Vault page then lists the recovery keys it has. Keep both sheets until then.");
    expect(replaceCopy.unknown(["3F7A-9C21", "0B44-1E07"])).toBe("Recovery keys 3F7A-9C21 and 0B44-1E07 were shown, and Enfold could not tell whether they replaced the old ones. Reopen the vault; the Vault page then lists the recovery keys it has. Keep every sheet until then.");
    for (const s of [replaceCopy.unknown(["A"]), replaceCopy.unknown(["A", "B"])]) {
      expect(s).not.toMatch(/destroy/i);
      expect(s).not.toMatch(/could not be confirmed/i);
    }
    expect(ceremonyCopy.keysNeverAdded).toBe("The recovery keys shown were never added: destroy what you kept of them.");
    expect(ceremonyCopy.keysNeverAddedOne).toBe("The recovery key shown was never added: destroy what you kept of it.");
    expect(ceremonyCopy.keysWorkIfListed).toBe("The new recovery keys work only if the Vault page lists their IDs after you reopen it: keep every sheet until you have looked.");
    expect(ceremonyCopy.keysWorkIfListedOne).toBe("The new recovery key works only if the Vault page lists its ID after you reopen it: keep both sheets until you have looked.");
    expect(ceremonyCopy.keysWorkIfListed).toContain("keep every sheet");
    expect(ceremonyCopy.keysWorkIfListedOne).toContain("keep both sheets");
  });
  it("says keep mode's words: by itself, and nothing changes until the confirmation", () => {
    expect(revealCopy.titleKeep(1, 2)).toBe("New recovery key 1 of 2");
    expect(revealCopy.titleKeep(1, 1)).toBe("Your new recovery key");
    expect(revealCopy.replaces("Safe", "51D0-77AA")).toBe("Replaces Safe · 51D0-77AA.");
    expect(revealCopy.keepGone).toBe("This recovery key could not be shown here. Nothing has changed: cancel, and start the replacement again.");
    expect([revealCopy.next, revealCopy.continue]).toEqual(["Next recovery key", "Continue"]);
  });
  it("titles the new ceremonies and says the Vault page's new lines", () => {
    expect(vaultCopy.ceremonyTitle.password).toBe("Change the password for every YubiKey");
    expect(vaultCopy.ceremonyTitle.replace).toBe("Replace the recovery keys");
    expect(vaultCopy.ceremonyTitle.replaceOne).toBe("Replace the recovery key");
    expect(vaultCopy.backupBeforeRekey).toBe("It was made before the vault was re-keyed.");
    expect(vaultCopy.backupKeysReplaced).toBe("It opens only with recovery keys this vault no longer has.");
    // Greyed titles say the way alone (the plain-words ruling, 2026-11-29).
    expect(vaultCopy.noRecoveryToReplace).toBe("Add a recovery key first.");
    expect(vaultCopy.replaceNeedsProtector).toBe("Add a YubiKey or a password first.");
    // Both ways serve: a new YubiKey, or a recovery key added with the switch.
    expect(vaultCopy.ruleYubiKey).toBe("Add another YubiKey or a recovery key first.");
    expect(vaultCopy.ruleYubiKey).toContain("a recovery key");
    expect(vaultCopy.setupLine(1)).toBe("This vault has only its recovery key. Add a YubiKey or a password.");
    expect(vaultCopy.setupLine(2)).toBe("This vault has only its recovery keys. Add a YubiKey or a password.");
    expect(commandCopy.replaceRecoveryKeys).toBe("Replace recovery keys…");
  });
  it("says the end by kind and re-key", () => {
    expect(Object.values(ceremonyCopy.doneRekeyed)).toEqual([
      "Unlock method removed and vault re-keyed",
      "Password changed and vault re-keyed",
      "Password turned on and vault re-keyed",
      "Recovery keys replaced and vault re-keyed",
      "Recovery key replaced and vault re-keyed",
      "Switched to a YubiKey and vault re-keyed",
    ]);
    expect(doneTitleOf({ kind: "remove", rekey: true })).toBe("Unlock method removed and vault re-keyed");
    expect(doneTitleOf({ kind: "remove", rekey: false })).toBe("Unlock method removed");
    expect(doneTitleOf({ kind: "password", rekey: true })).toBe("Password changed and vault re-keyed");
    expect(doneTitleOf({ kind: "password", rekey: false })).toBe("Password changed");
    expect(doneTitleOf({ kind: "entangle", rekey: true })).toBe("Password turned on and vault re-keyed");
    // Turning it on or off without a re-key keeps the generic Done.
    expect(doneTitleOf({ kind: "entangle", rekey: false })).toBeUndefined();
    expect(doneTitleOf({ kind: "rotate", rekey: false })).toBe("Vault re-keyed");
    expect(doneTitleOf({ kind: "replace", rekey: true, keepCount: 2 })).toBe("Recovery keys replaced and vault re-keyed");
    expect(doneTitleOf({ kind: "replace", rekey: true, keepCount: 1 })).toBe("Recovery key replaced and vault re-keyed");
    expect(doneTitleOf({ kind: "enroll" })).toBe("Unlock method added");
    expect(doneTitleOf({ kind: "export" })).toBe("Backup saved");
  });
  it("leads with what is being done once the proof has passed", () => {
    expect(phaseLeadOf({ kind: "remove", rekey: true })).toBeUndefined();
    expect(phaseLeadOf({ kind: "remove", rekey: true, phase: "" })).toBeUndefined();
    expect(phaseLeadOf({ kind: "remove", rekey: true, phase: "commit" })).toBe("Removing the unlock method and re-keying the vault…");
    expect(phaseLeadOf({ kind: "remove", rekey: false, phase: "commit" })).toBe("Removing the unlock method…");
    expect(phaseLeadOf({ kind: "password", rekey: true, phase: "commit" })).toBe("Changing the password and re-keying the vault…");
    expect(phaseLeadOf({ kind: "password", rekey: false, phase: "commit" })).toBe("Changing the password…");
    expect(phaseLeadOf({ kind: "entangle", rekey: true, phase: "commit" })).toBe("Turning the password on and re-keying the vault…");
    expect(phaseLeadOf({ kind: "entangle", rekey: false, phase: "commit" })).toBe("Updating every YubiKey…");
    expect(phaseLeadOf({ kind: "rotate", rekey: false, phase: "commit" })).toBe("Re-keying the vault…");
    expect(phaseLeadOf({ kind: "replace", rekey: true, phase: "commit", keepCount: 2 })).toBe("Replacing the recovery keys and re-keying the vault…");
    expect(phaseLeadOf({ kind: "replace", rekey: true, phase: "commit", keepCount: 1 })).toBe("Replacing the recovery key and re-keying the vault…");
    for (const kind of ["remove", "password", "entangle", "rotate", "replace", "export"]) expect(phaseLeadOf({ kind, rekey: true, phase: "backup" }), kind).toBe("Saving the backup…");
    // An enrolment's commit, a recovery key's included, which has no second
    // half to say it: the second half's own words.
    expect(phaseLeadOf({ kind: "enroll", phase: "commit" })).toBe("Adding the unlock method…");
    expect(phaseLeadOf({ kind: "enroll", phase: "commit" })).toBe(lockCopy.derivingLead.adding);
    expect(phaseLeadOf({ kind: "enroll" })).toBeUndefined();
  });
  it("lists what waits while a retirement is owed, in the barrier's order, and what does not", () => {
    expect(retireHeld).toBe(
      "changes to the unlock methods, re-keying the vault, backups, and creating, importing, re-keying, forgetting, restoring or deleting archives wait; Enfold tries again at each of them and at the next unlock. You can still open your archives and change the files inside them.",
    );
    const order = ["unlock methods", "re-keying the vault", "backups", "creating", "importing", "re-keying,", "forgetting", "restoring", "deleting archives"];
    const at = order.map((w) => retireHeld.indexOf(w));
    for (const i of at) expect(i).toBeGreaterThanOrEqual(0);
    expect([...at].sort((a, b) => a - b)).toEqual(at);
    expect(retireHeld.endsWith("change the files inside them.")).toBe(true);
    const owed = codeText("vault.retire_owed");
    expect(owed.startsWith("Enfold has not finished clearing")).toBe(true);
    expect(owed).toContain(retireHeld);
    expect(owed).not.toMatch(/last change/i);
    expect(owed).not.toMatch(/unlock methods is not finished/i);
    expect(codeText("vault.setup_password_on")).toBe("This vault's password is on, so its setup cannot be finished here. Unlock with a recovery key, then add a YubiKey on the Vault page.");
  });
  it("says the retirement's bar, its lead by what is left", () => {
    const state = (what: string) => `The vault file still holds its state from before this change: a copy of it taken now ${what}.`;
    // An enrolment and turning the password off withdrew nothing.
    // Only earlier versions of the list of archives are left.
    expect(ceremonyCopy.retireWhat.replaceOne).toBe("still opens with the replaced recovery key");
    expect(ceremonyCopy.nothingChanged).toBe("Nothing was changed.");
  });
  it("says the end's next steps, the password first", () => {
    expect(ceremonyCopy.followUp).toEqual({
      addFirst: "Add the new YubiKey or a password now; then, if an earlier copy of the vault file may be out there, replace the recovery keys.",
      addFirstOn: "Add the new YubiKey or a password now; then, if an earlier copy of the vault file may be out there, change the password and replace the recovery keys.",
      changeFirst: "If an earlier copy of the vault file may be out there, change the password, then replace the recovery keys.",
      changeFirstRecovery: "If an earlier copy or backup may be out there, change the password, then replace the other recovery keys.",
      replace: "If an earlier copy of the vault file may be out there, replace the recovery keys too.",
      replaceRecovery: "If an earlier copy or backup may be out there, replace the other recovery keys too.",
      changeFirstOne: "If an earlier copy of the vault file may be out there, change the password, then replace the recovery key.",
      changeFirstRecoveryOne: "If an earlier copy or backup may be out there, change the password, then replace the other recovery key.",
      replaceOne: "If an earlier copy of the vault file may be out there, replace the recovery key too.",
      replaceRecoveryOne: "If an earlier copy or backup may be out there, replace the other recovery key too.",
      changeAfterReplace: "If an earlier copy of the vault file may be out there, change the password too: the vault's own record of it was readable the same way.",
      retryFirst: " Enfold first tries again to finish clearing the vault file.",
    });
    expect(ceremonyCopy.afterRecoveryProof).toBe("Now remove the lost YubiKey: Remove… on its card asks why, and re-keys the vault when it was lost.");
  });
  // Switch to a YubiKey… and option A (ruled 2026-11-07): the study's words
  // under the owner's rulings — the verb a switch, never "Replace" or "in
  // the password's place", no backup anywhere, one recovery key singular.
  it("says Switch to a YubiKey… in the glossary's words and the house voice", () => {
    const s = switchCopy;
    const said: string[] = [];
    for (const v of Object.values(s)) {
      if (typeof v === "string") said.push(v);
      else if (Array.isArray(v)) said.push(...v);
      else if (typeof v === "function") said.push(String((v as (a: unknown, b?: unknown) => string)(1)), String((v as (a: unknown, b?: unknown) => string)(2)), String((v as (a: unknown, b?: unknown) => string)("Desk YubiKey", 1)), String((v as (a: unknown, b?: unknown) => string)("Desk YubiKey", 2)));
    }
    const a = dialogCopy.addUnlockMethod;
    said.push(a.aloneBar, a.aloneOff, a.switchNote, vaultCopy.ruleYubiKey, vaultCopy.rulePassword, vaultCopy.passwordOff, vaultCopy.passwordOn, vaultCopy.passwordOnNext, vaultCopy.turnOnNeedsYubiKey, vaultCopy.changeBySwitch, vaultCopy.ceremonyTitle.toToken, commandCopy.switchToYubiKey, codeCopy[Code.CodeSlotPolicy], ceremonyCopy.doneTitle.toToken, ceremonyCopy.doneRekeyed.toToken, ceremonyCopy.phaseLead.toToken, ceremonyCopy.phaseLead.toTokenRekey, ceremonyCopy.retireWhat.toToken);
    for (const t of said) {
      // A YubiKey is never a bare "key" (a key Enfold made on it is the key's own).
      expect(t, t).not.toMatch(/\b(the|this) key\b/i);
      expect(t, t).not.toMatch(/\b(can't|won't|don't|doesn't|isn't|it's|you're|we're)\b/i);
      // The verb is the switch's (the owner, 2026-11-07).
      expect(t, t).not.toMatch(/\bReplace with\b|in the password's place|take the password's place/i);
      // No backup in the act (O7).
      expect(t, t).not.toMatch(/\bback(ed)? ?up\b|\bbackups?\b/i);
    }
    expect(s.title).toBe("Switch to a YubiKey?");
    // The form in the plain-words ruling's words (2026-11-29).
    expect(s.formBody(2)).toBe("The password then opens the vault only with a YubiKey. Earlier copies still open with the password alone, and the 2 replaced copies in Enfold's folder may, until you delete them.");
    expect(s.formBody(0)).toBe("The password then opens the vault only with a YubiKey. Earlier copies still open with the password alone.");
    expect(s.formLost).toBe("If this YubiKey is lost, only a recovery key opens the vault.");
    expect(s.formTick).toBe("I know where a recovery key for this vault is kept");
    expect(s.formTickHint).toBe("If not, Cancel and use Show recovery key… first.");
    expect(s.formTickFirst).toBe("Tick that you know where a recovery key is kept.");
    expect(s.primary).toEqual(["Switch to a YubiKey", "Switch and re-key"]);
    expect(vaultCopy.ceremonyTitle.toToken).toBe("Switch to a YubiKey");
    expect(doneTitleOf({ kind: "toToken", rekey: false })).toBe("Switched to a YubiKey");
    expect(doneTitleOf({ kind: "toToken", rekey: true })).toBe("Switched to a YubiKey and vault re-keyed");
    expect(phaseLeadOf({ kind: "toToken", phase: "commit", rekey: true })).toBe("Adding the YubiKey and re-keying the vault…");
    expect(phaseLeadOf({ kind: "toToken", phase: "commit", rekey: false })).toBe("Adding the YubiKey…");
    expect(commandCopy.switchToYubiKey).toBe("Switch to a YubiKey…");
    expect(s.blocked).toBe("This YubiKey's PIN is blocked, so it cannot be used here. Nothing was changed: the password still opens the vault.");
    expect(s.keyLeft).toBe("The YubiKey keeps a key Enfold made for this vault; it is unused, and takes one of the YubiKey's slots.");
    // The greyed titles are the way alone (the plain-words ruling, 2026-11-29).
    expect(vaultCopy.rulePassword).toBe("Add another unlock method first.");
    expect(s.noRecovery).toBe("Add a recovery key first.");
    expect(s.twoPasswords).toBe("Remove the other password first.");
    expect(codeText(Code.CodeSlotPolicy)).toBe("A YubiKey cannot be added beside a password that opens the vault by itself. Use Switch to a YubiKey… on the password's card.");
  });
  // Ruled 2026-11-29: Rename…, the optional name, the recovery proof on
  // every act and the lock screen's list, in the house voice and the
  // glossary's words, each short (one sentence where one is needed).
  it("says Rename…, the optional name and the recovery proof in the glossary's words", () => {
    const r = dialogCopy.renameMethod;
    const said = [r.title("YubiKey 5C"), r.name, r.restore, r.recoveryPlaceholder, r.keyPlaceholder, r.primary, dialogCopy.addUnlockMethod.recoveryPlaceholder, dialogCopy.addUnlockMethod.optional, doneCopy.renamed("Paper"), ceremonyCopy.doneTitle.rename, ceremonyCopy.phaseLead.rename, ceremonyCopy.recoveryNote.instead, ceremonyCopy.recoveryNote.choosePassword, lockCopy.recoveryIdsLabel];
    for (const s of said) {
      expect(s, s).not.toMatch(/n't|'re|'ll|'ve|it's/i);
      expect(s, s).not.toMatch(/\b(the|this|a) key\b|^key\b/i);
      expect(s.split(/(?<=[.?!])\s+/).length, s).toBeLessThanOrEqual(2);
    }
    expect(r.title("YubiKey 5C")).toBe("Rename YubiKey 5C");
    expect(r.restore).toBe("Restore default");
    expect(r.primary).toBe("Rename");
    expect(r.recoveryPlaceholder).toBe("Recovery key");
    expect(r.keyPlaceholder).toBe(dialogCopy.addUnlockMethod.keyPlaceholder);
    expect(dialogCopy.addUnlockMethod.recoveryPlaceholder).toBe("Recovery key");
    expect(doneCopy.renamed("Paper")).toBe("Renamed to Paper");
    expect(ceremonyCopy.recoveryNote.instead).toBe("Your recovery key proves it is you instead of a YubiKey.");
    for (const k of ["enroll", "enrollRecovery", "choosePassword"]) expect(ceremonyCopy.recoveryNote[k].startsWith(ceremonyCopy.recoveryNote.instead + " "), k).toBe(true);
    // A recovery key no longer must be named: its gate and its hint are gone.
    expect("needName" in dialogCopy.addUnlockMethod).toBe(false);
    expect("nameRecoveryHint" in dialogCopy.addUnlockMethod).toBe(false);
    expect(commandCopy.rename).toBe("Rename…");
  });
  it("says why a recovery key proves it, by cause", () => {
    const n = ceremonyCopy.recoveryNote;
    expect(n.enroll).toBe("Your recovery key proves it is you instead of a YubiKey. The new YubiKey comes next.");
    expect(n.enrollRecovery).toBe("Your recovery key proves it is you instead of a YubiKey. The new recovery key comes next.");
    expect(n.remove).toBe("One of this vault's recovery keys proves it is you, since the YubiKey being removed is not asked for.");
    expect(n.only).toBe("This vault has only its recovery keys, so one of them proves it is you.");
    expect(n.onlyOne).toBe("This vault has only its recovery key, so it proves it is you.");
    expect(n.nextMethod).toBe(" The new unlock method comes next.");
  });
  it("covers the replacement's two steps", () => {
    expect(stepCopy[CeremonyStep.StepKeepKey].title).toBe("Keep the new recovery key");
    expect(stepCopy[CeremonyStep.StepKeepKey].body).toBe("Print it, save it as a text file, or write it down. Nothing changes until you confirm.");
  });
  it("ends no sentence on a command's ellipsis", () => {
    for (const [path, text] of everyLine()) expect(text.includes("…."), `${path}: ${text}`).toBe(false);
  });
  it("names the act as its command, with its ellipsis or without, and never otherwise", () => {
    for (const [path, text] of everyLine()) {
      for (const m of text.matchAll(/replace recovery keys?…?/gi)) {
        expect(["Replace recovery keys…", "Replace recovery keys", "Replace recovery key"], `${path}: ${text}`).toContain(m[0]);
      }
    }
    expect(d.primaries.replace[0]).toBe(commandCopy.replaceRecoveryKeys.slice(0, -1));
  });
  it("keeps the house voice and never calls the YubiKey a bare key, in every line it adds", () => {
    const lines = added();
    expect(lines.length).toBeGreaterThan(100);
    for (const s of lines) {
      expect(s, s).not.toMatch(house);
      expect(s, s).not.toMatch(bare);
    }
  });
});

describe("the second register's plain words", () => {
  it("says how much smaller, never the method", () => {
    expect(compressedText("zstd+dict", 71)).toBe("71% smaller");
    expect(compressedText("zstd", 0)).toBe("Yes");
    expect(compressedText("raw", 0)).toBe("No, stored as is");
  });
});

// Relative dates only where recency is the point (strings.ts head).
describe("sinceText", () => {
  const at = (y: number, m: number, d: number, h = 3, min = 24) => new Date(y, m - 1, d, h, min).getTime() / 1000;
  const now = new Date(2026, 9, 13, 12, 0).getTime();
  it("keeps the clock time today and yesterday", () => {
    expect(sinceText(at(2026, 10, 13), now)).toBe("today, 03:24");
    expect(sinceText(at(2026, 10, 12), now)).toBe("yesterday, 03:24");
  });
  it("counts days, then falls back to the ISO form", () => {
    expect(sinceText(at(2026, 9, 21), now)).toBe("22 days ago");
    expect(sinceText(at(2026, 6, 1), now)).toBe("2026-06-01 03:24");
  });
  it("never says a time ahead of the clock is past", () => {
    expect(sinceText(at(2026, 10, 14), now)).toBe("2026-10-14 03:24");
    expect(sinceText(0, now)).toBe("—");
  });
});

describe("copy table", () => {
  it("covers every ceremony step", () => {
    for (const step of Object.values(CeremonyStep)) {
      if (!step) continue; // the generator's zero value
      expect(stepCopy[step as keyof typeof stepCopy]?.title, step).toBeTruthy();
    }
  });
  it("covers every error code", () => {
    for (const code of Object.values(Code)) {
      if (!code) continue;
      expect(codeCopy[code as keyof typeof codeCopy], code).toBeTruthy();
      expect(unknownCodeParts(codeText(code)), code).toBeNull();
    }
  });
  // Nothing kept goes where Enfold clears, ruled 2026-12-12: the one thing a
  // user sees of that rule, word for word.
  it("says why a place Enfold clears is refused", () => {
    expect(codeText(Code.CodeSweptPlace)).toBe("Enfold clears out that place by itself, so a file kept there would be lost. Choose somewhere else.");
  });
  it("names an unknown code rather than inventing, and says where the log is", () => {
    expect(codeText("something.new")).toBe("Something went wrong (something.new). The log in the data folder has the details.");
  });
  it("splits the fallback around its code, wherever it stands in the line", () => {
    expect(unknownCodeParts(codeText("something.new"))).toEqual(["Something went wrong (", "something.new", "). The log in the data folder has the details."]);
    expect(unknownCodeParts(`Adding 3 files: ${codeText("x.y")}`)).toEqual(["Adding 3 files: Something went wrong (", "x.y", "). The log in the data folder has the details."]);
    expect(unknownCodeParts(codeText(Code.CodeArchiveDirty))).toBeNull();
  });
});

describe("retries", () => {
  it("never says 0 attempts", () => {
    expect(retriesText({ retries: 0, retriesKnown: true, verified: false })).not.toMatch(/0/);
    expect(retriesText({ retries: 0, retriesKnown: false, verified: false })).not.toMatch(/0/);
    expect(retriesText({ retries: 0, retriesKnown: true, verified: true })).not.toMatch(/0/);
  });
  it("shows the count before the PIN is asked", () => {
    expect(retriesText({ retries: 3, retriesKnown: true, verified: false })).toBe("3 tries left");
    expect(retriesText({ retries: 1, retriesKnown: true, verified: false })).toBe("1 try left");
  });
  it("says unknown when the card is verified", () => {
    expect(retriesText({ retries: 3, retriesKnown: true, verified: true })).toMatch(/unknown/);
  });
});

describe("what a finished reclaim says", () => {
  it("names the bytes the file system got back, and the archive", () => {
    expect(reclaimedText(1.2 * 1024 * 1024 * 1024)).toBe("Reclaimed 1.2 GB");
    expect(reclaimedText(2.9 * 1024 * 1024 * 1024, "Photos 2024")).toBe("Reclaimed 2.9 GB in Photos 2024");
  });
  it("says a stop with what came back, and the user's run that gave nothing", () => {
    expect(doneCopy.stoppedReclaim("Photos 2024", "1.1 GB")).toBe("Stopped reclaiming space in Photos 2024 · 1.1 GB given back");
    expect(doneCopy.stoppedReclaim("Photos 2024", "")).toBe("Stopped reclaiming space in Photos 2024");
    expect(doneCopy.reclaimedNone("Photos 2024")).toBe("Reclaimed no space in Photos 2024: the files that remain cannot move lower");
  });
});

// Unused space (APP.md §6; the reclaim study's words, 2026-11-03): the
// space inside the file is never "free" — that word names the disk's
// alone, in Compact's hint and its confirm (ruled 2026-10-14).
describe("the unused space's words", () => {
  it("says the block, the row and the panel in the judge's words", () => {
    expect(spaceCopy.title).toBe("Unused space");
    expect(spaceCopy.share("6 %")).toBe("6 % unused");
    expect("2.9 GB" + spaceCopy.unusedOf("48 GB") + spaceCopy.allBack).toBe("2.9 GB unused of 48 GB · Reclaim space gives all of it back");
    expect("3.1 GB" + spaceCopy.unusedOf("8.3 GB") + spaceCopy.someBack("1.2 GB")).toBe("3.1 GB unused of 8.3 GB · Reclaim space gives back 1.2 GB; only Compact reaches the rest");
    expect(spaceCopy.underFloor("48 GB")).toBe("No unused space worth reclaiming · 48 GB");
    expect(spaceCopy.closed).toBe("Open the archive to see its unused space.");
    expect(spaceCopy.legend).toEqual({ live: "Archive data", back: "Reclaim gives back", only: "Only Compact reaches", unsplit: "Unused" });
    expect(spaceCopy.reclaimHint("11 GB")).toBe("Moves about 11 GB inside the file. Adding and extracting wait until it ends; you can cancel it.");
    expect(spaceCopy.reclaimHintOpen).toBe("Moves files inside the archive until no more space comes back. You can cancel it.");
    expect([spaceCopy.nothingToReclaim, spaceCopy.nothingBack]).toEqual(["Nothing to reclaim", "Moving files would give nothing back"]);
    expect(spaceCopy.compactHint("45 GB", "D:")).toBe("Rewrites the whole file; needs about 45 GB free on D:");
    expect(spaceCopy.running("4.5 GB", "11 GB", "1.1 GB")).toBe("Reclaiming space · 4.5 GB of 11 GB moved · 1.1 GB back so far");
    expect(spaceCopy.linkTitle("11 GB")).toBe("Moves about 11 GB inside the file");
    expect(spaceCopy.rowRunning("1.1 GB")).toBe("Reclaiming · 1.1 GB back so far");
    expect([spaceCopy.reclaimable("2.9 GB"), spaceCopy.panelRunning]).toEqual(["2.9 GB reclaimable", "Reclaiming space"]);
  });
  it("calls only the disk's space free", () => {
    const inside = [spaceCopy.title, spaceCopy.share("6 %"), spaceCopy.unusedOf("1 GB"), spaceCopy.allBack, spaceCopy.someBack("1 GB"), spaceCopy.noneBack, spaceCopy.underFloor("1 GB"), spaceCopy.closed, ...Object.values(spaceCopy.legend), spaceCopy.reclaimHint("1 GB"), spaceCopy.reclaimHintOpen, spaceCopy.rowRunning("1 GB"), spaceCopy.reclaimable("1 GB")];
    for (const s of inside) expect(s).not.toMatch(/\bfree\b/i);
    expect(dialogCopy.compact.needs("45 GB", "D:")).toBe("It needs about 45 GB free on D: while it runs.");
    expect(dialogCopy.compact.noSpace("45 GB", "12 GB", "D:")).toBe("Only 12 GB is free on D: and Compact needs about 45 GB. Make room on the drive, then try again.");
  });
  it("names the two new refusals in their own words", () => {
    expect(codeText("archive.nothing_to_reclaim")).toBe("Moving files would give no space back. Only Compact reaches the unused space that is left.");
    expect(codeText("archive.compact_no_space")).toBe("There is not enough free space on the drive for the compacted copy.");
  });
});

// The Type column (APP.md §6): a folder, the table's name for an
// extension, "<EXT> file" for one without a name, *File* for none.
describe("the type column", () => {
  it("names a folder, whatever its name says", () => {
    expect(typeLabel("photos.zip", true)).toBe("Folder");
  });
  it("names the common extensions and says the extension for the rest", () => {
    expect(typeLabel("IMG_7201.jpg", false)).toBe("JPEG image");
    expect(typeLabel("DJI_0042.MP4", false)).toBe("MP4 video");
    expect(typeLabel("notes.txt", false)).toBe("Text document");
    expect(typeLabel("a.tar.gz", false)).toBe("Gzip archive");
    expect(typeLabel("model.blend", false)).toBe("BLEND file");
  });
  it("is File for a name with no extension", () => {
    expect(typeLabel("README", false)).toBe("File");
    expect(typeLabel(".env", false)).toBe("File");
  });
  it("keeps every key folded, since the extension is read folded", () => {
    for (const k of Object.keys(extensionNames)) expect(k).toBe(k.toLowerCase());
  });
});

// The owner's ruling (ruled 2026-12-06): the password with every YubiKey is
// on by default, can be turned off, and is marked recommended. The words say
// what is true in the house voice and nothing of how: no curve, no
// mechanism, never that a YubiKey is weak, never a bare "key".
describe("the password with every YubiKey, recommended", () => {
  const said = [lockCopy.entangleTick, firstMethodCopy.entangleHint, firstMethodCopy.entangleOff, firstMethodCopy.token.line, firstMethodCopy.next.token, vaultCopy.passwordOffRecommended, vaultCopy.passwordInfo];
  it("says the tick, its two lines and the row's line in the ruled words", () => {
    expect(lockCopy.entangleTick).toBe("Password with every YubiKey (recommended)");
    expect(firstMethodCopy.entangleHint).toBe("A recovery key never asks for it.");
    expect(firstMethodCopy.entangleOff).toBe("Without it, a YubiKey and its PIN alone open this vault.");
    expect(firstMethodCopy.token.line).toBe("PIN and touch. Recommended.");
    expect(firstMethodCopy.next.token).toBe("Next: the YubiKey's PIN and a touch, then your recovery key, shown once.");
    expect(vaultCopy.passwordOffRecommended).toBe("Off. Turning it on is recommended.");
    expect(vaultCopy.passwordOff).toBe("Off");
  });
  it("names no curve and no mechanism, and never calls a YubiKey weak or a bare key", () => {
    for (const t of said) {
      expect(t, t).not.toMatch(/P-?256|P-?384|P-?521|curve|ECDH|ECC|elliptic|quantum|crypto|broken|weak|\bAI\b|attack/i);
      expect(t, t).not.toMatch(/\b(the|this|a) key\b/i);
      expect(t, t).not.toMatch(/\b(can't|won't|don't|doesn't|isn't|it's|you're|we're)\b/i);
    }
  });
  it("keeps each line under the tick one sentence and the row's line within 14 words", () => {
    expect(firstMethodCopy.entangleOff.split(/[.?!]\s/).length).toBe(1);
    expect(firstMethodCopy.entangleHint.split(/[.?!]\s/).length).toBe(1);
    expect(vaultCopy.passwordOffRecommended.split(/\s+/).length).toBeLessThanOrEqual(14);
  });
});

// FORMAT Revision 3's sentences (the owner's rulings 4 and 5 a of
// 2026-12-07, their words; Amendment A's two, fitted to the on-screen
// rules from the lead's proposal; APP.md §3 Keys, §6 The PIN's step).
describe("FORMAT Revision 3's sentences", () => {
  const sentencesOf = (t: string) => t.split(/(?<=[.?!])\s+/).filter(Boolean).length;
  const wordsOf = (t: string) => t.split(/\s+/).filter((w) => /[A-Za-z0-9]/.test(w)).length;
  it("says the ruled words verbatim", () => {
    expect(lockCopy.madeKey).toBe("Enfold adds its own key to this YubiKey, and it stays there. Nothing else on it changes.");
    expect(codeCopy[Code.CodeTokenCannotMake]).toBe("This YubiKey cannot make the key Enfold needs. Use another YubiKey.");
    expect(warningCopy(Code.CodeTokenFactoryKey)).toBe("This YubiKey still has its factory management key, so anyone who holds this YubiKey can change what it stores. Set your own with Yubico's software.");
  });
  it("words a YubiKey with no free slot by its firmware, the way out named and nothing deleted", () => {
    const full = codeCopy[Code.CodeTokenFull];
    const fixed = codeCopy[Code.CodeTokenFullFixed];
    expect(full).toBe("Every slot Enfold can use on this YubiKey is taken, and Enfold overwrites nothing. Use another YubiKey, or free slot 9d or one of 82 to 95 with Yubico Authenticator.");
    expect(fixed).toBe("Every slot Enfold can use on this YubiKey is taken, and Enfold overwrites nothing. Use another YubiKey.");
    // From 5.7 the tool and the slots that help are named; before it no
    // tool can free one, so none is named.
    expect(full).toMatch(/Yubico Authenticator/);
    expect(full).toMatch(/\b9d\b.*\b82 to 95\b/);
    expect(fixed).not.toMatch(/Authenticator|Yubico|9d|82/);
    // The old sentence is gone.
    expect(Object.values(codeCopy)).not.toContain("Every slot on the YubiKey is occupied. Nothing is overwritten.");
  });
  it("keeps each within a bar's shape: at most 2 sentences and 35 words (rule 2)", () => {
    const counted: [string, number][] = [
      [lockCopy.madeKey, 17],
      [codeCopy[Code.CodeTokenCannotMake], 11],
      [codeCopy[Code.CodeTokenFull], 30],
      [codeCopy[Code.CodeTokenFullFixed], 17],
      [warningCopy(Code.CodeTokenFactoryKey), 25],
    ];
    for (const [t, n] of counted) {
      expect(wordsOf(t), t).toBe(n);
      expect(sentencesOf(t), t).toBe(2);
    }
  });
  it("offers no deletion, names no curve and says nothing is broken", () => {
    const all = [lockCopy.madeKey, codeCopy[Code.CodeTokenCannotMake], codeCopy[Code.CodeTokenFull], codeCopy[Code.CodeTokenFullFixed], warningCopy(Code.CodeTokenFactoryKey)];
    for (const t of all) {
      expect(t, t).not.toMatch(/\b(delete|deletes|deleted|erase|reset|wipe|remove)\b/i);
      expect(t, t).not.toMatch(/P-?256|P-?384|curve|ECDH|ECC|elliptic|quantum|broken|weak|insecure|unsafe|too old|firmware/i);
      expect(t, t).not.toMatch(/\b(can't|won't|don't|doesn't|isn't|it's|you're|we're)\b/i);
    }
  });
});
