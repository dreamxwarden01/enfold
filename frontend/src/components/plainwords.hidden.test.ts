// Rule 2 of the plain-words ruling (2026-11-29), never hidden: a
// consequence that costs access, weakens the vault, cannot be undone or
// leaves a copy that still opens stands open every time, in every state.
// judge.md's check, all 111 rows, the 2 the unticked password added
// (ruled 2026-12-06) and the 14 of FORMAT Revision 3 (ruled 2026-12-07:
// the key Enfold makes stays on the YubiKey; a YubiKey with no free slot
// is told the way out and that nothing is overwritten; a made key that
// cannot be used still takes a slot), the 2 of a saved recovery key and the
// 2 of a first YubiKey added with the password off (ruled 2026-12-10), as
// data: each phrase must stand in an
// open string of its surface in its state, outside every InfoTip, every
// title attribute and every Why? (plainwords.kit.ts says what open is).
//
// A row is read from the component's own render where the render reaches
// its state ("mounted" in the row's name), and otherwise from the picker
// the component calls, together with the wire that draws the picker's
// words in the component's markup outside any InfoTip and any title
// ("picker", with the component named). Either way the row fails if the
// component drops the line or moves it into a tip: the render loses the
// words, or the wire is gone from the markup left open. Proved by hand on
// five rows of five surfaces (the build's notes, three-build.txt).
import { describe, expect, it } from "vitest";
import { openOf, openSource, surfaces } from "./plainwords.kit";
import type { Seen } from "./plainwords.kit";

// judge.md, "Never hidden", "The check": surface, state, phrase.
const ROWS: [string, string, string][] = [
  ["switch", "the vault's password kept, 2 recovery keys, 2 replaced copies", "only a recovery key opens the vault"],
  ["switch", "Choose a new password", "only a recovery key opens the vault"],
  ["switch", "1 recovery key", "only a recovery key opens the vault"],
  ["switch", "No replaced copies", "only a recovery key opens the vault"],
  ["switch", "the vault's password kept, 2 recovery keys, 2 replaced copies", "Show recovery key"],
  ["switch", "Choose a new password", "Show recovery key"],
  ["switch", "1 recovery key", "Show recovery key"],
  ["switch", "No replaced copies", "Show recovery key"],
  ["switch", "the vault's password kept, 2 recovery keys, 2 replaced copies", "only with a YubiKey"],
  ["switch", "Choose a new password", "only with a YubiKey"],
  ["switch", "1 recovery key", "only with a YubiKey"],
  ["switch", "No replaced copies", "only with a YubiKey"],
  ["switch", "the vault's password kept, 2 recovery keys, 2 replaced copies", "still open with the password alone"],
  ["switch", "Choose a new password", "still open with the password alone"],
  ["switch", "1 recovery key", "still open with the password alone"],
  ["switch", "No replaced copies", "still open with the password alone"],
  ["remove-yubikey", "the last YubiKey, Password with every YubiKey on, 2 recovery keys, 2 replaced copies, Export a backup afterwards ticked", "only the recovery keys open the vault"],
  ["remove-yubikey", "The last YubiKey, the password off", "only the recovery keys open the vault"],
  ["remove-yubikey", "1 recovery key (any of the above)", "only the recovery keys open the vault"],
  ["remove-yubikey", "No replaced copies", "only the recovery keys open the vault"],
  ["remove-password", "the only password and no YubiKey, 2 recovery keys, 2 replaced copies, Export a backup afterwards ticked", "only the recovery keys open the vault"],
  ["remove-password", "No replaced copies", "only the recovery keys open the vault"],
  ["switch", "the vault's password kept, 2 recovery keys, 2 replaced copies", "until you delete them"],
  ["switch", "Choose a new password", "until you delete them"],
  ["switch", "1 recovery key", "until you delete them"],
  ["remove-yubikey", "the last YubiKey, Password with every YubiKey on, 2 recovery keys, 2 replaced copies, Export a backup afterwards ticked", "still open with it"],
  ["remove-yubikey", "The last YubiKey, the password off", "still open with it"],
  ["remove-yubikey", "Another YubiKey or a password stays, the password on", "still open with it"],
  ["remove-yubikey", "Another YubiKey or a password stays, the password off", "still open with it"],
  ["remove-yubikey", "1 recovery key (any of the above)", "still open with it"],
  ["remove-yubikey", "No replaced copies", "still open with it"],
  ["remove-yubikey", "the last YubiKey, Password with every YubiKey on, 2 recovery keys, 2 replaced copies, Export a backup afterwards ticked", "until you delete them"],
  ["remove-yubikey", "The last YubiKey, the password off", "until you delete them"],
  ["remove-yubikey", "Another YubiKey or a password stays, the password on", "until you delete them"],
  ["remove-yubikey", "Another YubiKey or a password stays, the password off", "until you delete them"],
  ["remove-yubikey", "1 recovery key (any of the above)", "until you delete them"],
  ["remove-recovery", "3 recovery keys, the password off, 2 replaced copies, Export a backup afterwards ticked", "still open with it"],
  ["remove-recovery", "1 other recovery key", "still open with it"],
  ["remove-recovery", "No replaced copies", "still open with it"],
  ["remove-recovery", "3 recovery keys, the password off, 2 replaced copies, Export a backup afterwards ticked", "until you delete them"],
  ["remove-recovery", "1 other recovery key", "until you delete them"],
  ["remove-password", "the only password and no YubiKey, 2 recovery keys, 2 replaced copies, Export a backup afterwards ticked", "still open with it"],
  ["remove-password", "Another password stays", "still open with it"],
  ["remove-password", "No replaced copies", "still open with it"],
  ["remove-password", "the only password and no YubiKey, 2 recovery keys, 2 replaced copies, Export a backup afterwards ticked", "until you delete them"],
  ["remove-password", "Another password stays", "until you delete them"],
  ["vault-page", "a vault of recovery keys alone, no backup", "yours to delete"],
  ["password-change", "2 recovery keys, Export a backup afterwards ticked", "the old password"],
  ["password-change", "1 recovery key", "the old password"],
  ["password-on", "2 recovery keys, Export a backup afterwards ticked", "with a YubiKey alone"],
  ["password-on", "1 recovery key", "with a YubiKey alone"],
  ["password-on", "2 recovery keys, Export a backup afterwards ticked", "this vault file"],
  ["password-on", "1 recovery key", "this vault file"],
  ["remove-recovery", "3 recovery keys, the password off, 2 replaced copies, Export a backup afterwards ticked", "may be exposed: Cancel and use Replace recovery keys"],
  ["remove-recovery", "1 other recovery key", "may be exposed: Cancel and use Replace recovery keys"],
  ["remove-recovery", "No replaced copies", "may be exposed: Cancel and use Replace recovery keys"],
  ["rekey-vault", "Export a backup afterwards ticked", "keep opening with the unlock methods they had"],
  ["rekey-vault", "Export a backup afterwards ticked", "reaching the archives they held"],
  ["remove-yubikey", "the last YubiKey, Password with every YubiKey on, 2 recovery keys, 2 replaced copies, Export a backup afterwards ticked", "Re-keys the vault. Then"],
  ["remove-yubikey", "The last YubiKey, the password off", "Re-keys the vault. Then"],
  ["remove-yubikey", "Another YubiKey or a password stays, the password on", "Re-keys the vault. Then"],
  ["remove-yubikey", "Another YubiKey or a password stays, the password off", "Re-keys the vault. Then"],
  ["remove-yubikey", "1 recovery key (any of the above)", "Re-keys the vault. Then"],
  ["remove-yubikey", "No replaced copies", "Re-keys the vault. Then"],
  ["password-change", "2 recovery keys, Export a backup afterwards ticked", "Re-keys the vault. Then"],
  ["password-change", "1 recovery key", "Re-keys the vault. Then"],
  ["password-on", "2 recovery keys, Export a backup afterwards ticked", "Re-keys the vault. Then"],
  ["password-on", "1 recovery key", "Re-keys the vault. Then"],
  ["remove-password", "the only password and no YubiKey, 2 recovery keys, 2 replaced copies, Export a backup afterwards ticked", "Re-keys the vault. Then"],
  ["remove-password", "Another password stays", "Re-keys the vault. Then"],
  ["remove-password", "No replaced copies", "Re-keys the vault. Then"],
  ["switch", "the vault's password kept, 2 recovery keys, 2 replaced copies", "Re-keys the vault. Then"],
  ["switch", "Choose a new password", "Re-keys the vault. Then"],
  ["switch", "1 recovery key", "Re-keys the vault. Then"],
  ["switch", "No replaced copies", "Re-keys the vault. Then"],
  ["replace-keys", "2 recovery keys, Export a backup afterwards ticked", "still open with the old"],
  ["replace-keys", "1 recovery key", "still open with the old"],
  ["cer-done-replace", "the password on, no backup since", "keep the old sheets until one does, then destroy them"],
  ["cer-done-replace", "The password off", "keep the old sheets until one does, then destroy them"],
  ["add-method", "Password chosen, on a vault of recovery keys alone", "try to guess it"],
  ["add-method", "Password chosen, on a vault of recovery keys alone", "Choose YubiKey above"],
  ["add-method", "Password chosen, on a vault of recovery keys alone", "turns off"],
  // Ruled 2026-12-10: the first YubiKey of a vault whose switch is off opens
  // it with its PIN alone, said before the press with its way out.
  ["add-method", "YubiKey (the default)", "its PIN alone will open the vault"],
  ["add-method", "YubiKey (the default)", "turn on Password with every YubiKey first"],
  ["import-replace", "an older backup, made before a re-key, while the current vault still owes a clearing", "are not in this backup"],
  ["import-replace", "Not before a re-key", "are not in this backup"],
  ["import-replace", "No clearing owed", "are not in this backup"],
  ["import-replace", "an older backup, made before a re-key, while the current vault still owes a clearing", "may still open it"],
  ["import-replace", "No clearing owed", "may still open it"],
  ["import-replace", "an older backup, made before a re-key, while the current vault still owes a clearing", "delete it once this vault opens"],
  ["import-replace", "Not before a re-key", "delete it once this vault opens"],
  ["reveal-keep", "before any save", "by itself"],
  ["reveal-new", "after Print", "by itself"],
  ["reveal-new", "A vault of recovery keys alone", "by itself"],
  ["reveal-new", "after Print", "opens nothing"],
  ["reveal-new", "A vault of recovery keys alone", "opens nothing"],
  ["reveal-keep", "before any save", "off this PC"],
  ["reveal-new", "after Print", "off this PC"],
  ["reveal-new", "A vault of recovery keys alone", "off this PC"],
  // After a save, where the file went and the same caution, in the
  // caution's place (ruled 2026-12-10).
  ["reveal-new", "after a save", "off this PC"],
  ["reveal-new", "after a save", "Saved to"],
  ["lock-rebuild", "YubiKey chosen", "only from a backup or a copy"],
  // Ruled 2026-12-06: the password tick taken off, what is given up stands
  // open in its hint's place (a consequence for what opens the vault).
  ["lock-rebuild", "YubiKey chosen, the password tick taken off", "only from a backup or a copy"],
  ["lock-rebuild", "YubiKey chosen, the password tick taken off", "a YubiKey and its PIN alone open this vault"],
  ["vault-page", "a vault of recovery keys alone, no backup", "are only in this vault file"],
  ["cer-done-retire", "after a removal answered 'Lost', the password on, a backup asked for", "still opens with the removed unlock method"],
  ["cer-done-retire", "No backup asked for", "still opens with the removed unlock method"],
  ["cer-done-retire", "After 'I still have it'", "still opens with the removed unlock method"],
  ["cer-done-remove", "a YubiKey removed after 'Lost', the password on, the backup failed", "was not saved"],
  ["cer-done-remove", "The password off", "was not saved"],
  ["cer-done-remove", "The last YubiKey or password went, the password off", "was not saved"],
  ["cer-done-remove", "The last YubiKey went, the password on", "was not saved"],
  ["cer-done-remove", "A recovery key removed", "was not saved"],
  ["cer-done-remove", "A recovery key removed, the password off", "was not saved"],
  ["cer-done-remove", "1 recovery key left (any of the above)", "was not saved"],
  ["cer-done-remove", "After 'I still have it'", "was not saved"],
  ["cer-done-retire", "after a removal answered 'Lost', the password on, a backup asked for", "waits too"],
  // FORMAT Revision 3 (the owner's ruling 4 of 2026-12-07): a key Enfold is
  // about to make stays on the YubiKey for good, said under the PIN's lead
  // wherever that PIN is asked.
  ["lock-pin", "a create, a key to be made", "and it stays there"],
  ["cer-pin", "Add a YubiKey, a key to be made", "and it stays there"],
  ["cer-pin", "Switch to a YubiKey, a key to be made", "and it stays there"],
  // Amendment A (2026-12-07): a YubiKey with no free slot says that Enfold
  // overwrites nothing and the way out its firmware allows, in each of its
  // places.
  ["cer-refused", "Switch to a YubiKey, no free slot, firmware 5.7 or later", "Enfold overwrites nothing"],
  ["cer-refused", "Switch to a YubiKey, no free slot, firmware 5.7 or later", "free slot 9d or one of 82 to 95 with Yubico Authenticator"],
  ["cer-refused", "Switch to a YubiKey, no free slot, older firmware", "Enfold overwrites nothing"],
  ["cer-refused", "Switch to a YubiKey, no free slot, older firmware", "Use another YubiKey."],
  ["cer-refused", "Add a YubiKey, no free slot, firmware 5.7 or later", "Enfold overwrites nothing"],
  ["cer-refused", "Add a YubiKey, no free slot, firmware 5.7 or later", "free slot 9d or one of 82 to 95 with Yubico Authenticator"],
  ["cer-refused", "Add a YubiKey, no free slot, older firmware", "Enfold overwrites nothing"],
  ["lock-failed", "a create, no free slot, firmware 5.7 or later", "Enfold overwrites nothing"],
  ["lock-failed", "a create, no free slot, firmware 5.7 or later", "free slot 9d or one of 82 to 95 with Yubico Authenticator"],
  ["lock-failed", "a create, no free slot, older firmware", "Enfold overwrites nothing"],
  // A made key that reads back unusable stays on the YubiKey, in a slot.
  ["cer-refused", "Switch to a YubiKey, the key made reads back unusable", "takes one of the YubiKey's slots"],
];

// FORMAT Revision 3 (ruling 4): the made-key line is said only while a key
// is about to be made. A key already on the YubiKey that Enfold adopts,
// and a PIN asked after the key exists, carry no such line: a line that
// stands where nothing is made would teach the user to read past it.
const ABSENT: [string, string, string][] = [
  ["lock-pin", "a create, a key already on the YubiKey adopted", "and it stays there"],
  ["lock-pin", "a create, the PIN asked again after the key was made", "and it stays there"],
  ["cer-pin", "Add a YubiKey, a key already on the YubiKey adopted", "and it stays there"],
  ["cer-pin", "Add a YubiKey, the PIN asked again after the key was made", "and it stays there"],
  ["cer-pin", "Switch to a YubiKey, a key already on the YubiKey adopted", "and it stays there"],
];

const norm = (s: string) => s.replace(/\s+/g, " ").replace(/[’]/g, "'").trim();

const all = surfaces();
function stateOf(surface: string, state: string): Seen {
  const s = all.find((x) => x.surface === surface && x.state === state);
  if (!s) throw new Error(`no state built: ${surface} / ${state}`);
  return s;
}

// Where a phrase stands open: in the render, or on a picker's line whose
// wire the component's open markup holds. Undefined where it is not open.
function where(s: Seen, phrase: string): { via: "mounted" } | { via: "picker"; wire: [string, string] } | undefined {
  const p = norm(phrase);
  if (norm(s.rendered).includes(p)) return { via: "mounted" };
  const line = s.lines.find((l) => l.wire && norm(l.text).includes(p));
  return line?.wire ? { via: "picker", wire: line.wire } : undefined;
}

describe("never hidden: judge.md's 111 rows and the 20 since, each open in its surface and state", () => {
  it("holds all 131 rows: judge.md's 111, the 2 of the unticked password (ruled 2026-12-06), the 14 of FORMAT Revision 3 (ruled 2026-12-07), the 2 of a saved recovery key and the 2 of a first YubiKey with the password off (ruled 2026-12-10)", () => {
    expect(ROWS).toHaveLength(131);
  });

  for (const [surface, state, phrase] of ROWS) {
    const s = stateOf(surface, state);
    const w = where(s, phrase);
    const how = !w ? "not found" : w.via === "mounted" ? "mounted" : `picker, ${w.wire[0]}`;
    it(`${surface} / ${state}: "${phrase}" [${how}]`, () => {
      expect(w, `${phrase} is not open on ${surface} in "${state}"`).toBeDefined();
      if (w && w.via === "picker") {
        // The picker's words reach the screen through this expression, and
        // only an expression outside every InfoTip and title is open.
        expect(openSource(w.wire[0]), `${w.wire[0]} no longer draws ${w.wire[1]} open`).toContain(w.wire[1]);
      }
      // Never only behind an 'i', a title or Why?.
      const behind = [...s.tips.map((t) => t.text), ...s.greyed, ...s.whys].some((t) => norm(t).includes(norm(phrase)));
      if (behind) expect(w).toBeDefined();
    });
  }
});

describe("the made-key line stands only where a key is about to be made (FORMAT Revision 3, ruling 4)", () => {
  for (const [surface, state, phrase] of ABSENT) {
    it(`${surface} / ${state}: no "${phrase}"`, () => {
      const s = stateOf(surface, state);
      expect(where(s, phrase), `${phrase} stands on ${surface} in "${state}"`).toBeUndefined();
      expect(norm(openOf(s))).not.toContain(norm(phrase));
    });
  }
});
