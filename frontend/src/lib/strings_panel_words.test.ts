// The words panel of the plain-words build's review (2026-12-04): the
// ruled words of judge.md (the plain-words ruling, 2026-11-29) pinned
// verbatim where the panel read them rendered in the mock, so a later edit
// to strings.ts that drifts from the ruling fails here and not only in a
// screenshot; and the vitest counter's parity with judge_count.py's rule (a
// word is any whitespace token with a letter or a digit, "|" a space).
import { describe, expect, it } from "vitest";
import { wc } from "../components/plainwords.kit";
import { ceremonyCopy, dialogCopy, importCopy, lockCopy, revealCopy, switchCopy, vaultCopy } from "./strings";

// judge_count.py's wc, as written there, for the parity check.
function judgeWc(s: string): number {
  return s
    .replace(/\|/g, " ")
    .split(/\s+/)
    .filter((t) => t !== "" && [...t].some((c) => /[\p{L}\p{N}]/u.test(c))).length;
}

describe("the ruled words, verbatim (judge.md's tables)", () => {
  const d = dialogCopy;
  const rows: [string, string, string][] = [
    ["switch body", switchCopy.formBody(2), "The password then opens the vault only with a YubiKey. Earlier copies still open with the password alone, and the 2 replaced copies in Enfold's folder may, until you delete them."],
    ["switch bar", switchCopy.formLost, "If this YubiKey is lost, only a recovery key opens the vault."],
    ["switch tick", switchCopy.formTick, "I know where a recovery key for this vault is kept"],
    ["switch hint", switchCopy.formTickHint, "If not, Cancel and use Show recovery key… first."],
    ["switch next, same", switchCopy.formNextSame, "Next: type the password, then insert the YubiKey, enter its PIN and touch it."],
    ["switch greyed", switchCopy.formTickFirst, "Tick that you know where a recovery key is kept."],
    ["replace body", d.replaceRecoveryKeys.bodyNow(2), "You get 2 new recovery keys, and the old ones stop opening this vault. Earlier copies and backups still open with the old ones."],
    ["replace body, 1", d.replaceRecoveryKeys.bodyNow(1), "You get a new recovery key, and the old one stops opening this vault. Earlier copies and backups still open with the old one."],
    ["replace note", d.replaceRecoveryKeys.readyNote(10), "Have a printer or a drive ready: if Enfold locks after 10 minutes idle, nothing is changed."],
    ["removal body", d.removeUnlockMethod.body("[label]", "hardware", 2), "[label] stops opening this vault now. Earlier copies of the vault file still open with it, and the 2 replaced copies in Enfold's folder may, until you delete them."],
    ["recovery removal body", d.removeUnlockMethod.body("[label]", "recovery", 2, "[id]"), "[label] ([id]) stops opening this vault now. Earlier copies and backups still open with it, and the 2 replaced copies in Enfold's folder may, until you delete them."],
    ["removal bar", d.removeUnlockMethod.lastProtector, "After this only the recovery keys open the vault. Add a YubiKey or a password here afterwards."],
    ["exposed", d.rekeyLine.exposed, "Re-keys the vault. The others may be exposed: Cancel and use Replace recovery keys…"],
    ["exposed, 1", d.rekeyLine.exposedOne, "Re-keys the vault. The other may be exposed: Cancel and use Replace recovery keys…"],
    ["change body", d.passwordChange.bodyNow, "Every YubiKey will ask for the new password. Earlier copies still open with a YubiKey and the old password."],
    ["change next", d.passwordChange.nextLine, "Next: one unlock method, then the new password. Other YubiKeys need not be here."],
    ["turn on body", d.passwordOn.bodyNow, "Every YubiKey will ask for this password after its PIN, so a stolen YubiKey alone cannot open this vault file. Earlier copies still open with a YubiKey alone."],
    ["turn on next", d.passwordOn.nextLine, "Next: one unlock method, then choose the password."],
    ["re-key body", d.rekeyVault.body, "Every unlock method gets the vault's new key. Earlier copies and backups keep opening with the unlock methods they had, and reaching the archives they held."],
    ["re-key next", d.rekeyVault.next(true), "Next: one unlock method; the other YubiKeys need not be present."],
    ["add bar", d.addUnlockMethod.aloneBar, "This password opens the vault by itself: anyone with a copy of the vault file can try to guess it. Choose YubiKey above for a stronger vault."],
    ["add note", d.addUnlockMethod.aloneOff, "Password with every YubiKey turns off."],
    ["add next, password", d.addUnlockMethod.next("password", "recovery"), "Next: type a recovery key, then the new password twice."],
    ["add next, YubiKey", d.addUnlockMethod.next("token", "recovery"), "Next: a recovery key, then insert the YubiKey, enter its PIN and touch it."],
    ["add next, recovery", d.addUnlockMethod.next("recovery", "recovery"), "Next: one unlock method; the new recovery key is then shown once."],
    ["vault setup bar", vaultCopy.setupLine(2), "This vault has only its recovery keys. Add a YubiKey or a password."],
    ["replaced row", vaultCopy.replacedLine(2), "2 in Enfold's folder still open with old unlock methods; yours to delete."],
    ["blocked row", vaultCopy.passwordBlocked, "Off. Add a recovery key to turn it on."],
    ["retire bar", ceremonyCopy.retireNow(ceremonyCopy.retireWhat.remove), "The vault file's old state is not cleared: a copy taken now still opens with the removed unlock method. Enfold tries again at each change."],
    ["retire Why?", ceremonyCopy.retireWhy("[code text]"), "[code text] Until it has, changes to unlock methods, re-keying, backups, and creating, importing, forgetting, restoring or deleting archives wait. Archives open as usual."],
    ["switch done next", ceremonyCopy.nextLine.addSecond, "Next: add a second YubiKey, kept apart, in case this one is lost."],
    ["import bar", importCopy.missingSince("[date]", "[name]") + " " + importCopy.predatesRekey, "Archives added since [date] are not in this backup; they stay in [name], kept in Enfold's folder. It predates a re-key: recovery keys removed since may still open it."],
    ["import hint", importCopy.owesHint("[name]"), "[name] may still open with what its last change removed: delete it once this vault opens."],
    ["rebuild bar", "[path] " + lockCopy.rebuildBar, "[path] cannot be read; Enfold keeps it in its folder. Your archives then open only from a backup or a copy of this vault."],
    ["recovery step", lockCopy.recoveryType, "Type the 48 digits from your recovery key's sheet."],
    ["recovery error", lockCopy.recoveryWrong("[vault]"), "These digits do not open [vault]. Check the key ID at the top of the sheet."],
    ["reveal, keep", revealCopy.keepOpensNow, "Once you confirm, it opens this vault by itself. Keep it from others."],
    ["reveal, new", revealCopy.opensItself, "This key opens the vault file or a backup by itself. Keep it from others."],
    ["reveal, nothing", revealCopy.leadNothing, "Without the vault file or a backup, this key opens nothing. Keep those too."],
    ["text file hint", revealCopy.textFileHint, "Keep a text file off this PC and out of synced folders."],
    ["show again", revealCopy.againAfter, "Show recovery key… shows it again, after a YubiKey or a password."],
    ["show again, alone", revealCopy.againOnce, "Show recovery key… shows it again once a YubiKey or a password is added."],
  ];
  for (const [what, got, ruled] of rows) it(what, () => expect(got).toBe(ruled));

  it("the 7 tips, verbatim and each at most 50 words", () => {
    const tips: [string, string][] = [
      [d.rekeyInfo, "Re-keying protects the future, not the past. An earlier copy or backup still holds the recovery keys, which open this vault until replaced. It also still opens each archive it held, until Re-key archive… runs on it."],
      [d.rekeyInfoRecovery, "Re-keying protects the future, not the past. Whoever opens an earlier copy or backup with this recovery key can read the other recovery keys, which still open this vault; Replace recovery keys… replaces them all. Check the unlock methods too, and remove any you did not add."],
      [d.backupInfo, "A backup made before now is at the vault's old key; restoring it would bring that key back. One made afterwards would not."],
      [d.replaceRecoveryKeys.whenInfo, "Replace them when an earlier copy or backup of the vault may have been opened by someone else: it holds every recovery key. If it was opened with a YubiKey or a password, remove that unlock method first."],
      [d.rekeyVault.whenInfo, "Re-key when an unlock method you removed, or an earlier copy of the vault file, may be in other hands: from now on it reaches nothing new. An archive that existed before stays open to that copy until Re-key archive… runs on it."],
      [vaultCopy.passwordInfo, "A YubiKey then asks for this password after its PIN, so a stolen YubiKey alone cannot open this vault file. A recovery key never asks for it."],
      [vaultCopy.backupsInfo, "Your archives open only with this vault file or a backup of it. A recovery key opens either one; it cannot replace them."],
    ];
    for (const [got, ruled] of tips) {
      expect(got).toBe(ruled);
      expect(wc(got), got).toBeLessThanOrEqual(50);
    }
  });

  // The repair after the panel: the 'i' on Replace speaks in the singular
  // on a vault of one recovery key (a composed line, for the owner).
  it("Replace's 'i' follows the count", () => {
    expect(d.replaceRecoveryKeys.whenInfoOf(2)).toBe(d.replaceRecoveryKeys.whenInfo);
    expect(d.replaceRecoveryKeys.whenInfoOf(1)).toBe(d.replaceRecoveryKeys.whenInfoOne);
    expect(d.replaceRecoveryKeys.whenInfoOne).not.toMatch(/\bthem\b|every recovery key|recovery keys/);
    expect(wc(d.replaceRecoveryKeys.whenInfoOne)).toBeLessThanOrEqual(50);
  });
});

describe("the counter is judge_count.py's", () => {
  it("counts as the study's rule does, tokens with a letter or a digit, '|' a space", () => {
    const samples = [
      "Re-keys the vault. The others may be exposed: Cancel and use Replace recovery keys…",
      "40E7-56A3 · added 2026-10-17",
      "Password with every YubiKey | On, from the next YubiKey added",
      "— … · : ;",
      "Next: a recovery key, then insert the YubiKey, enter its PIN and touch it.",
      "Sent to print as “Enfold Keystore Recovery Key 6D8E-7850”.",
    ];
    for (const s of samples) expect(wc(s), s).toBe(judgeWc(s));
    expect(wc("— … · : ;")).toBe(0);
    expect(wc("40E7-56A3 · added 2026-10-17")).toBe(3);
  });
});
