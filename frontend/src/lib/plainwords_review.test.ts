// The review of step one of the plain-words build (the plain-words ruling,
// 2026-11-29): the cautious answer's line in each state the ruling's tables
// list, word for word; lastProtector's password case; and the Vault page's
// and the removals' strings against the ruled words. What the builder's own
// tests pin is not repeated here.
import { describe, expect, it } from "vitest";
import { cautiousLineOf, lastProtector, removeRule } from "./rekey";
import { dialogCopy, switchCopy, vaultCopy } from "./strings";

// The counter of judge_count.py: a word is a run with a letter or a digit.
const words = (s: string) => s.split(/\s+/).filter((w) => /[A-Za-z0-9]/.test(w)).length;

describe("the cautious answer's line, state by state as the ruling's tables list it", () => {
  const cases: [string, Parameters<typeof cautiousLineOf>[0], string][] = [
    ["remove-yubikey: the last YubiKey, the password on, 2 recovery keys", { act: "remove", type: "hardware", passwordOn: true, recoveryLeft: 2, leavesSetup: true }, "Re-keys the vault. Then add a YubiKey, change the password, replace the recovery keys."],
    ["remove-yubikey: the last YubiKey, the password off", { act: "remove", type: "hardware", passwordOn: false, recoveryLeft: 2, leavesSetup: true }, "Re-keys the vault. Then add a YubiKey or a password, then replace the recovery keys."],
    ["remove-yubikey: another stays, the password on", { act: "remove", type: "hardware", passwordOn: true, recoveryLeft: 2 }, "Re-keys the vault. Then change the password and replace the recovery keys."],
    ["remove-yubikey: another stays, the password off", { act: "remove", type: "hardware", passwordOn: false, recoveryLeft: 2 }, "Re-keys the vault. Then replace the recovery keys."],
    ["remove-recovery: 3 recovery keys", { act: "remove", type: "recovery", passwordOn: false, recoveryLeft: 2 }, "Re-keys the vault. The others may be exposed: Cancel and use Replace recovery keys…"],
    ["remove-recovery: 1 other recovery key", { act: "remove", type: "recovery", passwordOn: false, recoveryLeft: 1 }, "Re-keys the vault. The other may be exposed: Cancel and use Replace recovery keys…"],
    ["remove-password: the only password, no YubiKey", { act: "remove", type: "password", passwordOn: false, recoveryLeft: 2, leavesSetup: true }, "Re-keys the vault. Then add a YubiKey or a password, then replace the recovery keys."],
    ["remove-password: another password stays", { act: "remove", type: "password", passwordOn: false, recoveryLeft: 2 }, "Re-keys the vault. Then replace the recovery keys."],
    ["password-change: 2 recovery keys", { act: "password", passwordOn: true, recoveryLeft: 2 }, "Re-keys the vault. Then replace the recovery keys."],
    ["password-change: 1 recovery key", { act: "password", passwordOn: true, recoveryLeft: 1 }, "Re-keys the vault. Then replace the recovery key."],
    ["password-on: 2 recovery keys", { act: "on", passwordOn: false, recoveryLeft: 2 }, "Re-keys the vault. Then replace the recovery keys."],
    ["password-on: 1 recovery key", { act: "on", passwordOn: false, recoveryLeft: 1 }, "Re-keys the vault. Then replace the recovery key."],
    ["switch: the password kept, 2 recovery keys", { act: "toToken", passwordOn: false, recoveryLeft: 2, keepPassword: true }, "Re-keys the vault. Then change the password and replace the recovery keys."],
    ["switch: a new password", { act: "toToken", passwordOn: false, recoveryLeft: 2, keepPassword: false }, "Re-keys the vault. Then replace the recovery keys."],
    ["switch: the password kept, 1 recovery key", { act: "toToken", passwordOn: false, recoveryLeft: 1, keepPassword: true }, "Re-keys the vault. Then change the password and replace the recovery key."],
  ];
  for (const [name, state, line] of cases) {
    it(name, () => {
      expect(cautiousLineOf(state)).toBe(line);
      expect(words(line)).toBeLessThanOrEqual(15);
    });
  }
});

describe("lastProtector, the password's case", () => {
  const P = { recipientId: "p1", type: "password" };
  const P2 = { recipientId: "p2", type: "password" };
  const R1 = { recipientId: "r1", type: "recovery" };
  const R2 = { recipientId: "r2", type: "recovery" };
  const Y = { recipientId: "y1", type: "hardware" };
  it("is the only password beside recovery keys alone", () => {
    expect(lastProtector([P, R1, R2], P)).toBe(true);
  });
  it("is not a password with another password left", () => {
    expect(lastProtector([P, P2, R1], P)).toBe(false);
  });
  it("is never a recovery key, even where only recovery keys and it remain", () => {
    expect(lastProtector([P, R1, R2], R1)).toBe(false);
    expect(lastProtector([Y, R1, R2], R2)).toBe(false);
  });
  it("still holds for the last YubiKey and not for one of two", () => {
    expect(lastProtector([Y, R1, R2], Y)).toBe(true);
    expect(lastProtector([Y, { recipientId: "y2", type: "hardware" }, R1], Y)).toBe(false);
  });
});

describe("the Vault page's and the removals' words, as ruled", () => {
  it("the rows, the rule line and the two tips", () => {
    expect(vaultCopy.setupLine(2)).toBe("This vault has only its recovery keys. Add a YubiKey or a password.");
    expect(vaultCopy.rule).toBe("The vault always keeps 2 unlock methods, one without the password.");
    expect(vaultCopy.passwordOnNext).toBe("On, from the next YubiKey added");
    expect(vaultCopy.passwordInfo).toBe("A YubiKey then asks for this password after its PIN, so a stolen YubiKey alone cannot open this vault file. A recovery key never asks for it.");
    expect(vaultCopy.passwordInfoName).toBe("About this setting");
    expect(vaultCopy.idleLine).toBe("Without mouse or keyboard.");
    expect(vaultCopy.absoluteLine).toBe("Even while you are working.");
    expect(vaultCopy.replacedLine(2)).toBe("2 in Enfold's folder still open with old unlock methods; yours to delete.");
    expect(words(vaultCopy.replacedLine(2))).toBeLessThanOrEqual(14);
    expect(vaultCopy.backupsInfo).toBe("Your archives open only with this vault file or a backup of it. A recovery key opens either one; it cannot replace them.");
    expect(vaultCopy.backupsInfoName).toBe("About backups");
    expect(vaultCopy.backupsNote).toBe("Keep backups on a drive apart from this PC.");
  });
  it("a card's meta never repeats its name", () => {
    expect(vaultCopy.cardMeta("recovery", "Recovery key", "40E7-56A3", "2026-10-17")).toBe("40E7-56A3 · added 2026-10-17");
    expect(vaultCopy.cardMeta("recovery", "2", "568A-007D", "2026-11-29")).toBe("Recovery key · 568A-007D · added 2026-11-29");
  });
  it("every greyed title is the way alone, at most 10 words", () => {
    const titles = [vaultCopy.ruleYubiKey, vaultCopy.rulePassword, vaultCopy.changesOff, vaultCopy.replaceNeedsProtector, vaultCopy.turnOnNeedsYubiKey, switchCopy.noRecovery, switchCopy.twoPasswords];
    expect(titles).toEqual([
      "Add another YubiKey or a recovery key first.",
      "Add another unlock method first.",
      "Replace the vault from the banner first.",
      "Add a YubiKey or a password first.",
      "Switch to a YubiKey first.",
      "Add a recovery key first.",
      "Remove the other password first.",
    ]);
    for (const t of titles) expect(words(t)).toBeLessThanOrEqual(10);
    expect(vaultCopy.passwordBlocked).toBe("Off. Add a recovery key to turn it on.");
    expect(removeRule("hardware")).toBe(vaultCopy.ruleYubiKey);
  });
  it("the removals' bodies, bar and tips, the replaced copies counted", () => {
    const r = dialogCopy.removeUnlockMethod;
    expect(r.body("YubiKey 5C", "hardware", 2)).toBe("YubiKey 5C stops opening this vault now. Earlier copies of the vault file still open with it, and the 2 replaced copies in Enfold's folder may, until you delete them.");
    expect(r.body("YubiKey 5C", "hardware", 0)).toBe("YubiKey 5C stops opening this vault now. Earlier copies of the vault file still open with it.");
    expect(r.body("2", "recovery", 2, "568A-007D")).toBe("2 (568A-007D) stops opening this vault now. Earlier copies and backups still open with it, and the 2 replaced copies in Enfold's folder may, until you delete them.");
    expect(r.body("2", "recovery", 0, "568A-007D")).toBe("2 (568A-007D) stops opening this vault now. Earlier copies and backups still open with it.");
    expect(r.body("Password", "password", 2)).toBe("Password stops opening this vault now. Earlier copies of the vault file still open with it, and the 2 replaced copies in Enfold's folder may, until you delete them.");
    expect(r.lastProtector).toBe("After this only the recovery keys open the vault. Add a YubiKey or a password here afterwards.");
    expect(dialogCopy.rekeyInfoRecovery).toBe("Re-keying protects the future, not the past. Whoever opens an earlier copy or backup with this recovery key can read the other recovery keys, which still open this vault; Replace recovery keys… replaces them all. Check the unlock methods too, and remove any you did not add.");
    expect(dialogCopy.backupAfter.lastNone).toBe("Last backup: none recorded");
  });
  it("Re-key the vault?", () => {
    const v = dialogCopy.rekeyVault;
    expect(v.body).toBe("Every unlock method gets the vault's new key. Earlier copies and backups keep opening with the unlock methods they had, and reaching the archives they held.");
    expect(v.next(true)).toBe("Next: one unlock method; the other YubiKeys need not be present.");
    expect(v.whenInfoName).toBe("About re-keying");
    expect(dialogCopy.primaries.rotate[3]).toBe("Re-key, then back up");
  });
  it("every tip is at most 50 words and named About and at most 4 words", () => {
    const tips: [string, string][] = [
      [dialogCopy.rekeyInfoName, dialogCopy.rekeyInfo],
      [dialogCopy.rekeyInfoName, dialogCopy.rekeyInfoRecovery],
      [dialogCopy.backupInfoName, dialogCopy.backupInfo],
      [dialogCopy.replaceRecoveryKeys.whenInfoName, dialogCopy.replaceRecoveryKeys.whenInfo],
      [dialogCopy.rekeyVault.whenInfoName, dialogCopy.rekeyVault.whenInfo],
      [vaultCopy.passwordInfoName, vaultCopy.passwordInfo],
      [vaultCopy.backupsInfoName, vaultCopy.backupsInfo],
    ];
    for (const [name, text] of tips) {
      expect(name.startsWith("About ")).toBe(true);
      expect(words(name) - 1).toBeLessThanOrEqual(4);
      expect(words(text)).toBeLessThanOrEqual(50);
      expect(text).not.toMatch(/\d/);
    }
  });
});
