import { describe, expect, it } from "vitest";
import {
  WEEK,
  actEnd,
  afterRecoveryProof,
  backupBar,
  backupOwed,
  backupPossible,
  backupSavedOnClose,
  backupTicked,
  cautiousLineOf,
  cautiousOf,
  ceremonyTitleOf,
  chainAfter,
  chainFor,
  failedNotes,
  followUp,
  firstKeyAlone,
  lastProtector,
  pairRows,
  passwordAlone,
  passwordRow,
  primaryOf,
  questionOf,
  recoveryNoteOf,
  removeRule,
  DEFAULT_RECOVERY_NAME,
  renameAsked,
  renameGreyed,
  renameNoSwitch,
  renamePlaceholder,
  renameShown,
  replaceBackupItems,
  replaceFacts,
  replaceGreyed,
  replaceMinutes,
  replaceNotice,
  replaceResult,
  retireBar,
  swapWordsOf,
  switchGreyed,
  switchPrimary,
  switchShown,
} from "./rekey";
import type { AfterFacts, CautiousState, Chain, LastAct } from "./rekey";
import { CeremonyStep, Code } from "./api";
import { ceremonyCopy, codeText, dialogCopy, replaceCopy, retireHeld, switchCopy, vaultCopy } from "./strings";

// The acts that may re-key the vault (APP.md §13, ruled 2026-10-27): the
// backup taken after the change, the dialogs' primaries, the end's next
// step along one chain, and what a replacement's end means for the keys it
// showed. KeysPage has no component test, so its decisions are pinned here.

const now = 1_760_000_000_000;
const sec = now / 1000;
const day = 86_400;

describe("the question (questionOf)", () => {
  const q = dialogCopy.rekeyQuestion;
  it("asks a YubiKey and a recovery key whether lost, a password whether known, the switch whether copied", () => {
    expect(questionOf("remove", "hardware")).toEqual({ legend: "Why are you removing this YubiKey?", rekey: "Lost, stolen, or I am not sure", keep: "I still have it, and it never left my control" });
    expect(questionOf("remove", "recovery")).toEqual({ legend: q.recovery, rekey: q.lost, keep: q.kept });
    expect(questionOf("remove", "password")).toEqual({ legend: q.password, rekey: q.known, keep: q.onlyMe });
    expect(questionOf("password")).toEqual({ legend: "Why are you changing the password?", rekey: "Someone else may know it, or I am not sure", keep: "Only I have ever known it" });
    expect(questionOf("on")).toEqual({ legend: "Could the vault file have been copied before now?", rekey: "Yes, or I am not sure", keep: "No, it was never copied" });
  });
});

describe("whether a backup is owed (backupOwed)", () => {
  const owed = (o: Partial<{ lastExportAt: number; vaultRekeyed: boolean; keysReplaced: boolean }>) =>
    backupOwed({ lastExportAt: 0, nowMs: now, vaultRekeyed: false, keysReplaced: false, ...o });
  it("is owed with none recorded here, and when the last is over a week old", () => {
    expect(owed({})).toBe(true);
    expect(owed({ lastExportAt: sec - 8 * day })).toBe(true);
    expect(WEEK).toBe(7 * day);
  });
  it("is not owed for a backup six days old", () => {
    expect(owed({ lastExportAt: sec - 6 * day })).toBe(false);
  });
  it("is owed for a recent backup the vault's re-key or a replacement left behind", () => {
    expect(owed({ lastExportAt: sec - 6 * day, vaultRekeyed: true })).toBe(true);
    expect(owed({ lastExportAt: sec - 6 * day, keysReplaced: true })).toBe(true);
  });
  it("trusts no stamp ahead of the clock", () => {
    expect(owed({ lastExportAt: sec + day })).toBe(true);
  });
});

describe("whether a backup can be taken after the act (backupPossible)", () => {
  it("needs a recovery key left after it", () => {
    expect(backupPossible({ recoveryKeys: 1, removing: "hardware" })).toBe(true);
    expect(backupPossible({ recoveryKeys: 1, removing: "recovery" })).toBe(false);
    expect(backupPossible({ recoveryKeys: 2, removing: "recovery" })).toBe(true);
    expect(backupPossible({ recoveryKeys: 0 })).toBe(false);
    expect(backupPossible({ recoveryKeys: 1 })).toBe(true);
  });
});

// The owner, 2026-11-07 (O8): the tick stays in every dialog that offers it,
// and opens unticked whatever the act, the answer and the backup's date.
describe("the backup's tick (backupTicked)", () => {
  it("is never ticked by default, in any act, on any answer, owed or not", () => {
    for (const act of ["remove", "password", "on", "rotate", "replace"] as const) {
      for (const rekey of [true, false]) {
        for (const owed of [true, false]) {
          for (const removing of [undefined, "hardware", "recovery", "password"]) {
            expect(backupTicked({ owed, act, rekey, removing }), `${act} ${rekey} ${owed} ${removing}`).toBe(false);
          }
        }
      }
    }
  });
});

describe("the dialogs' primaries (primaryOf)", () => {
  it("names what the press does, the backup included, for every act", () => {
    const all = (act: Parameters<typeof primaryOf>[0]) => [primaryOf(act, false, false), primaryOf(act, true, false), primaryOf(act, false, true), primaryOf(act, true, true)];
    expect(all("remove")).toEqual(["Remove unlock method", "Remove and re-key", "Remove, then back up", "Remove, re-key and back up"]);
    expect(all("password")).toEqual(["Change password", "Change and re-key", "Change, then back up", "Change, re-key and back up"]);
    expect(all("on")).toEqual(["Turn on password", "Turn on and re-key", "Turn on, then back up", "Turn on, re-key and back up"]);
    expect(all("rotate")).toEqual(["Re-key vault", "Re-key vault", "Re-key, then back up", "Re-key, then back up"]);
    expect(all("replace")).toEqual(["Replace recovery keys", "Replace recovery keys", "Replace, then back up", "Replace, then back up"]);
  });
  it("says a replacement of one key in the singular", () => {
    expect(primaryOf("replace", true, false, 1)).toBe("Replace recovery key");
    expect(primaryOf("replace", true, false, 2)).toBe("Replace recovery keys");
    expect(primaryOf("replace", true, true, 1)).toBe("Replace, then back up");
  });
  it("never ends a primary on an ellipsis", () => {
    for (const act of ["remove", "password", "on", "rotate", "replace"] as const) {
      for (const p of [primaryOf(act, false, false), primaryOf(act, true, true, 1)]) expect(p.endsWith("…"), p).toBe(false);
    }
  });
});

describe("the last protector (lastProtector)", () => {
  const A = { recipientId: "a", type: "hardware" };
  const B = { recipientId: "b", type: "hardware" };
  const R1 = { recipientId: "r1", type: "recovery" };
  const R2 = { recipientId: "r2", type: "recovery" };
  const P1 = { recipientId: "p1", type: "password" };
  const P2 = { recipientId: "p2", type: "password" };
  it("is the only YubiKey beside recovery keys alone", () => {
    expect(lastProtector([A, R1, R2], A)).toBe(true);
  });
  it("is not a YubiKey with another beside it, nor a recovery key", () => {
    expect(lastProtector([A, B, R1], A)).toBe(false);
    expect(lastProtector([A, R1, R2], R1)).toBe(false);
  });
  // The plain-words ruling (2026-11-29): the only password draws the same
  // bar when no YubiKey and no other password stays.
  it("is the only password where no YubiKey and no other password stays", () => {
    expect(lastProtector([P1, R1, R2], P1)).toBe(true);
    expect(lastProtector([P1, P2, R1], P1)).toBe(false);
    expect(lastProtector([P1, A, R1], P1)).toBe(false);
    // The YubiKey's case counts a password as staying.
    expect(lastProtector([A, P1, R1], A)).toBe(false);
  });
});

// One chain, the password first (the outside review's second reading,
// finding 6): the acts begun from one another's ends.
const after = (recoveryIds: string[] | null, entangled = false, setupNeeded = false): AfterFacts => ({ recoveryIds, entangled, setupNeeded });
const done = (kind: string, o: { rekey?: boolean; after?: AfterFacts | null; newIds?: string[]; retireError?: string } = {}) => ({ kind, step: "done", ...o });
const act = (a: Partial<LastAct> & Pick<LastAct, "act">): LastAct => ({ fromFollow: false, chain: null, ...a });

describe("the chain an act begins in (chainFor) and leaves (chainAfter)", () => {
  const ch: Chain = { id: 3, replaced: ["AAAA-0001"], changed: false };
  it("begins a new chain from the page for an act that re-keys, with the next id", () => {
    expect(chainFor(ch, false, "remove", true, 4)).toEqual({ id: 4, replaced: [], changed: false });
    expect(chainFor(null, false, "replace", true, 1)).toEqual({ id: 1, replaced: [], changed: false });
  });
  it("begins none from the page for an act that does not re-key", () => {
    expect(chainFor(ch, false, "remove", false, 4)).toBeNull();
    expect(chainFor(ch, false, "enroll", false, 4)).toBeNull();
  });
  it("continues the chain of the end whose button began it", () => {
    expect(chainFor(ch, true, "password", true, 4)).toBe(ch);
    expect(chainFor(ch, true, "enroll", false, 4)).toBe(ch);
  });
  it("takes a replacement's new keys into replaced", () => {
    expect(chainAfter(ch, { kind: "replace", step: "done", rekey: true, newIds: ["BBBB-0002"] })).toEqual({ id: 3, replaced: ["AAAA-0001", "BBBB-0002"], changed: false });
  });
  it("marks a re-keying password change or turning-on as changed", () => {
    expect(chainAfter(ch, { kind: "password", step: "done", rekey: true })?.changed).toBe(true);
    expect(chainAfter(ch, { kind: "entangle", step: "done", rekey: true })?.changed).toBe(true);
    expect(chainAfter(ch, { kind: "password", step: "done", rekey: false })).toBe(ch);
  });
  it("is left by a removal, a failure and no chain at all", () => {
    expect(chainAfter(ch, { kind: "remove", step: "done", rekey: true })).toBe(ch);
    expect(chainAfter(ch, { kind: "replace", step: "failed", newIds: ["BBBB-0002"] })).toBe(ch);
    expect(chainAfter(null, { kind: "replace", step: "done", newIds: ["BBBB-0002"] })).toBeNull();
  });
});

describe("the step an act ends at (actEnd)", () => {
  it("is Done for every act, and a recovery key's enrolment's final showing", () => {
    expect(actEnd({ kind: "remove", step: "done" })).toBe(true);
    expect(actEnd({ kind: "enroll", step: "done" })).toBe(true);
    // The core ends a recovery key's enrolment at StepRecovery, no prompt,
    // its committed facts set (keys.go BeginEnroll; finish keeps the step).
    expect(actEnd({ kind: "enroll", step: "recovery", promptId: "", after: after(["AAAA-0001", "AAAA-0002", "AAAA-0003"]) })).toBe(true);
  });
  it("is not a showing that ended nothing, nor any step before the end", () => {
    expect(actEnd({ kind: "reveal", step: "recovery", promptId: "", after: after(["AAAA-0001"]) })).toBe(false);
    expect(actEnd({ kind: "enroll", step: "recovery", promptId: "" })).toBe(false);
    expect(actEnd({ kind: "enroll", step: "recovery", promptId: "p1", after: after(["AAAA-0001"]) })).toBe(false);
    expect(actEnd({ kind: "enroll", step: "deriving", after: after(["AAAA-0001"]) })).toBe(false);
    expect(actEnd({ kind: "remove", step: "failed" })).toBe(false);
  });
});

// ---- Switch to a YubiKey… (ruled 2026-11-07) ------------------------------

describe("Switch to a YubiKey…'s command (switchShown, switchGreyed)", () => {
  const live = { unlocked: true, tampered: false, recoveryKeys: 1, passwords: 1 };
  it("stands on a password's card on a vault with no YubiKey, and nowhere else", () => {
    expect(switchShown({ type: "password" }, false)).toBe(true);
    expect(switchShown({ type: "password" }, true)).toBe(false);
    expect(switchShown({ type: "recovery" }, false)).toBe(false);
    expect(switchShown({ type: "hardware" }, true)).toBe(false);
  });
  it("is live with one password, no YubiKey and a recovery key, unlocked and not Tampered", () => {
    expect(switchGreyed(live)).toBeUndefined();
    expect(switchGreyed({ ...live, recoveryKeys: 3 })).toBeUndefined();
  });
  it("is greyed with the reasons in their order: locked, Tampered, no recovery key, a second password", () => {
    const all = { unlocked: false, tampered: true, recoveryKeys: 0, passwords: 2 };
    expect(switchGreyed(all)).toBe(codeText(Code.CodeNeedsUnlock));
    expect(switchGreyed({ ...all, unlocked: true })).toBe(vaultCopy.changesOff);
    expect(switchGreyed({ ...all, unlocked: true, tampered: false })).toBe(switchCopy.noRecovery);
    expect(switchGreyed({ ...all, unlocked: true, tampered: false, recoveryKeys: 1 })).toBe(switchCopy.twoPasswords);
  });
  it("says the core's reason where the cards do not show it, in the same order", () => {
    expect(switchGreyed({ ...live, reason: Code.CodeNoRecoverySlot })).toBe(switchCopy.noRecovery);
    expect(switchGreyed({ ...live, reason: Code.CodeSlotPolicy })).toBe(switchCopy.twoPasswords);
    expect(switchGreyed({ ...live, reason: Code.CodeVaultTampered })).toBe(vaultCopy.changesOff);
    expect(switchGreyed({ ...live, reason: Code.CodeNoRecoverySlot, passwords: 2 })).toBe(switchCopy.noRecovery);
    expect(switchGreyed({ ...live, reason: "vault.slot_not_found" })).toBe(codeText("vault.slot_not_found"));
  });
});

describe("Switch to a YubiKey…'s form and end (switchPrimary, failedNotes)", () => {
  it("names its press: the switch, and the re-key with it; never a backup", () => {
    expect(switchPrimary(false)).toBe("Switch to a YubiKey");
    expect(switchPrimary(true)).toBe("Switch and re-key");
  });
  it("says after a failure that the password still opens the vault, and that a key made stays on the YubiKey", () => {
    expect(failedNotes({ kind: "toToken", step: "failed", error: "io" })).toEqual([switchCopy.nothingChanged]);
    expect(failedNotes({ kind: "toToken", step: "failed", error: "io", generated: true })).toEqual([switchCopy.nothingChanged, switchCopy.keyLeft]);
    // An outcome not known says nothing of what was changed, but the key on the card still stays.
    expect(failedNotes({ kind: "toToken", step: "failed", error: "vault.indeterminate", generated: true })).toEqual([switchCopy.keyLeft]);
    expect(failedNotes({ kind: "toToken", step: "done" })).toEqual([]);
  });
  it("says the recovery key's note of its own when it proves the switch", () => {
    expect(recoveryNoteOf({ kind: "toToken" }, act({ act: "toToken", withRecoveryKey: true }), 1)).toBe(switchCopy.recoveryNote);
  });
});

describe("Switch to a YubiKey…'s next step (followUp)", () => {
  const t = ceremonyCopy.followUp;
  const end = (o: { rekey: boolean; keepPassword: boolean; ids?: string[] }) => ({ kind: "toToken", step: "done", rekey: o.rekey, keepPassword: o.keepPassword, after: after(o.ids ?? ["AAAA-0001"], true) });
  it("says the Done view's Next line in the ruled words, per answer (the plain-words ruling, 2026-11-29)", () => {
    const keep = act({ act: "toToken", rekey: true, keepPassword: true, chain: { id: 1, replaced: [], changed: false } });
    const fresh = act({ act: "toToken", rekey: true, keepPassword: false, chain: { id: 1, replaced: [], changed: false } });
    const no = act({ act: "toToken", rekey: false, keepPassword: true });
    const two = ["AAAA-0001", "AAAA-0002"];
    const line = (f: { key: string } | null) => (f ? ceremonyCopy.nextLine[f.key] : undefined);
    expect(line(followUp(no, end({ rekey: false, keepPassword: true, ids: two })))).toBe("Next: add a second YubiKey, kept apart, in case this one is lost.");
    expect(line(followUp(keep, end({ rekey: true, keepPassword: true, ids: two })))).toBe("Next: change the password, then replace the recovery keys.");
    expect(line(followUp(fresh, end({ rekey: true, keepPassword: false, ids: two })))).toBe("Next: replace the recovery keys.");
  });
  it("re-keyed with the same words: change the password first, then the recovery keys", () => {
    const a = act({ act: "toToken", rekey: true, keepPassword: true, chain: { id: 1, replaced: [], changed: false } });
    expect(followUp(a, end({ rekey: true, keepPassword: true }))).toMatchObject({ act: "change", text: t.changeFirstOne });
    expect(followUp(a, end({ rekey: true, keepPassword: true, ids: ["AAAA-0001", "AAAA-0002"] }))).toMatchObject({ act: "change", text: t.changeFirst });
  });
  it("re-keyed with a new password: replace the recovery key", () => {
    const a = act({ act: "toToken", rekey: true, keepPassword: false, chain: { id: 1, replaced: [], changed: false } });
    expect(followUp(a, end({ rekey: true, keepPassword: false }))).toMatchObject({ act: "replace", text: t.replaceOne });
    expect(followUp(a, end({ rekey: true, keepPassword: false, ids: ["AAAA-0001", "AAAA-0002"] }))).toMatchObject({ act: "replace", text: t.replace });
  });
  it("not re-keyed: a second YubiKey kept apart, whatever the password", () => {
    for (const keepPassword of [true, false]) {
      const a = act({ act: "toToken", rekey: false, keepPassword });
      expect(followUp(a, end({ rekey: false, keepPassword }))).toMatchObject({ act: "add", text: switchCopy.addSecond });
    }
  });
  it("says first that the press retries the clearing, while a retirement is owed", () => {
    const a = act({ act: "toToken", rekey: false, keepPassword: true });
    expect(followUp(a, { ...end({ rekey: false, keepPassword: true }), retireError: "io" })?.text).toBe(switchCopy.addSecond + t.retryFirst);
  });
  it("starts a chain when it re-keys, and counts a new password as the chain's change", () => {
    expect(chainFor(null, false, "toToken", true, 7)).toEqual({ id: 7, replaced: [], changed: false });
    expect(chainFor(null, false, "toToken", false, 7)).toBeNull();
    const ch: Chain = { id: 7, replaced: [], changed: false };
    expect(chainAfter(ch, { kind: "toToken", step: "done", rekey: true, keepPassword: false })).toEqual({ ...ch, changed: true });
    expect(chainAfter(ch, { kind: "toToken", step: "done", rekey: true, keepPassword: true })).toBe(ch);
    expect(chainAfter(ch, { kind: "toToken", step: "done", rekey: false, keepPassword: false })).toBe(ch);
  });
});

// ---- The cautious answer's second line (the plain-words ruling, 2026-11-29) --

// cautiousLineOf mirrors followUp state by state (rule 3): every state a form
// can stand in is played to its end with the facts the act leaves there,
// and the line the form drew must be the one for the next step the end
// names. A recovery key's removal names its way out, Replace recovery
// keys…, whatever the end names.
describe("the cautious answer's line agrees with the end's next step (cautiousLineOf)", () => {
  const l = dialogCopy.rekeyLine;
  // One state, and the end the act would reach from it.
  function end(o: CautiousState): ReturnType<typeof followUp> {
    const kind = o.act === "on" ? "entangle" : o.act;
    const ids = Array.from({ length: o.recoveryLeft }, (_, i) => `K${i}`);
    const a: LastAct = { act: o.act === "toToken" ? "toToken" : o.act, type: o.type, rekey: true, keepPassword: o.keepPassword, fromFollow: false, chain: { id: 1, replaced: o.unreplaced === false ? ids : [], changed: false } };
    const after: AfterFacts = { recoveryIds: ids, entangled: o.act === "remove" ? o.passwordOn : true, setupNeeded: !!o.leavesSetup };
    return followUp(a, { kind, step: CeremonyStep.StepDone, rekey: true, keepPassword: o.keepPassword, after });
  }
  const states: CautiousState[] = [];
  for (const passwordOn of [false, true]) {
    for (const recoveryLeft of [1, 2, 3]) {
      for (const unreplaced of [true, false]) {
        states.push({ act: "remove", type: "hardware", passwordOn, recoveryLeft, unreplaced });
        states.push({ act: "remove", type: "password", passwordOn, recoveryLeft, unreplaced });
        states.push({ act: "remove", type: "recovery", passwordOn, recoveryLeft, unreplaced });
        states.push({ act: "password", passwordOn, recoveryLeft, unreplaced });
        states.push({ act: "on", passwordOn, recoveryLeft, unreplaced });
        states.push({ act: "toToken", passwordOn, recoveryLeft, unreplaced, keepPassword: true });
        states.push({ act: "toToken", passwordOn, recoveryLeft, unreplaced, keepPassword: false });
        // The last YubiKey or password: recovery keys alone are at least 2.
        if (recoveryLeft >= 2) {
          states.push({ act: "remove", type: "hardware", passwordOn, recoveryLeft, unreplaced, leavesSetup: true });
          states.push({ act: "remove", type: "password", passwordOn, recoveryLeft, unreplaced, leavesSetup: true });
          // Change and Turn on on a vault of recovery keys alone (the
          // panel's repair: the form named a step its end did not).
          states.push({ act: "password", passwordOn, recoveryLeft, unreplaced, leavesSetup: true });
          states.push({ act: "on", passwordOn, recoveryLeft, unreplaced, leavesSetup: true });
        }
      }
    }
  }

  it("plays every state", () => {
    expect(states.length).toBe(2 * 3 * 2 * 7 + 2 * 2 * 2 * 4);
  });
  it("names the next step the end names, in every state", () => {
    for (const o of states) {
      const f = end(o);
      const line = cautiousLineOf(o);
      const k = cautiousOf(o);
      const at = JSON.stringify(o);
      if (o.act === "remove" && o.type === "recovery") {
        // Its way out, whatever the end names first.
        expect(line, at).toBe(o.recoveryLeft === 1 ? l.exposedOne : l.exposed);
        continue;
      }
      expect(k?.key ?? null, at).toBe(f?.key ?? null);
      expect(k?.act ?? null, at).toBe(f?.act ?? null);
      expect(line, at).toBe(f ? l[f.key] : l.alone);
    }
  });
  it("says the ruled line in each state the ruling lists", () => {
    // The last YubiKey, the password on / off (remove-yubikey).
    expect(cautiousLineOf({ act: "remove", type: "hardware", passwordOn: true, recoveryLeft: 2, leavesSetup: true })).toBe("Re-keys the vault. Then add a YubiKey, change the password, replace the recovery keys.");
    expect(cautiousLineOf({ act: "remove", type: "hardware", passwordOn: false, recoveryLeft: 2, leavesSetup: true })).toBe("Re-keys the vault. Then add a YubiKey or a password, then replace the recovery keys.");
    // Another YubiKey or a password stays.
    expect(cautiousLineOf({ act: "remove", type: "hardware", passwordOn: true, recoveryLeft: 2 })).toBe("Re-keys the vault. Then change the password and replace the recovery keys.");
    expect(cautiousLineOf({ act: "remove", type: "hardware", passwordOn: false, recoveryLeft: 2 })).toBe("Re-keys the vault. Then replace the recovery keys.");
    // The only password and no YubiKey (remove-password), and another stays.
    expect(cautiousLineOf({ act: "remove", type: "password", passwordOn: false, recoveryLeft: 2, leavesSetup: true })).toBe("Re-keys the vault. Then add a YubiKey or a password, then replace the recovery keys.");
    expect(cautiousLineOf({ act: "remove", type: "password", passwordOn: false, recoveryLeft: 2 })).toBe("Re-keys the vault. Then replace the recovery keys.");
    // A recovery key's removal, 2 others and 1.
    expect(cautiousLineOf({ act: "remove", type: "recovery", passwordOn: false, recoveryLeft: 2 })).toBe("Re-keys the vault. The others may be exposed: Cancel and use Replace recovery keys…");
    expect(cautiousLineOf({ act: "remove", type: "recovery", passwordOn: false, recoveryLeft: 1 })).toBe("Re-keys the vault. The other may be exposed: Cancel and use Replace recovery keys…");
    // Change, Turn on, 2 recovery keys and 1.
    for (const act of ["password", "on"] as const) {
      expect(cautiousLineOf({ act, passwordOn: true, recoveryLeft: 2 })).toBe("Re-keys the vault. Then replace the recovery keys.");
      expect(cautiousLineOf({ act, passwordOn: true, recoveryLeft: 1 })).toBe("Re-keys the vault. Then replace the recovery key.");
      // On a vault of recovery keys alone, the re-key alone (composed).
      expect(cautiousLineOf({ act, passwordOn: true, recoveryLeft: 2, leavesSetup: true })).toBe("Re-keys the vault.");
    }
    // The switch: the password kept, a new one, and 1 recovery key.
    expect(cautiousLineOf({ act: "toToken", passwordOn: false, recoveryLeft: 2, keepPassword: true })).toBe("Re-keys the vault. Then change the password and replace the recovery keys.");
    expect(cautiousLineOf({ act: "toToken", passwordOn: false, recoveryLeft: 2, keepPassword: false })).toBe("Re-keys the vault. Then replace the recovery keys.");
    expect(cautiousLineOf({ act: "toToken", passwordOn: false, recoveryLeft: 1, keepPassword: true })).toBe("Re-keys the vault. Then change the password and replace the recovery key.");
  });
  it("keeps every cautious line to 15 words", () => {
    for (const t of Object.values(l)) expect(t.split(/\s+/).filter((w) => /[A-Za-z0-9]/.test(w)).length, t).toBeLessThanOrEqual(15);
  });
  it("names the Done view's Next line for every next step the end can name", () => {
    for (const o of states) {
      const f = end(o);
      if (f) expect(ceremonyCopy.nextLine[f.key], JSON.stringify(o)).toMatch(/^Next: /);
    }
  });
});

// ---- The password's row and option A (ruled 2026-11-07) ----------------------

// Ruled 2026-12-10: the first YubiKey of a vault that has none, added with
// the switch off, is told before the press that it opens with its PIN alone.
describe("the first YubiKey of a vault that has none (firstKeyAlone)", () => {
  const f = (o: Partial<{ on: boolean; canEnable: boolean; hasHardware: boolean; hasStandalone: boolean }>) => ({ on: false, canEnable: true, hasHardware: false, hasStandalone: false, ...o });
  it("is said with YubiKey chosen on recovery keys alone, the switch off and able to turn on", () => {
    expect(firstKeyAlone("token", f({}))).toBe(true);
  });
  it("is absent with the switch on, a YubiKey already there, the switch unable to turn on, beside a standalone password, and for the other kinds", () => {
    expect(firstKeyAlone("token", f({ on: true }))).toBe(false);
    expect(firstKeyAlone("token", f({ hasHardware: true }))).toBe(false);
    expect(firstKeyAlone("token", f({ canEnable: false }))).toBe(false);
    expect(firstKeyAlone("token", f({ hasStandalone: true }))).toBe(false);
    expect(firstKeyAlone("recovery", f({}))).toBe(false);
    expect(firstKeyAlone("password", f({}))).toBe(false);
  });
});

describe("the password's row by the vault's ways in (passwordRow, E4)", () => {
  it("says a vault with a standalone password and the switch off is off, and greys Turn on… with the way", () => {
    expect(passwordRow({ on: false, hasHardware: false, hasStandalone: true })).toEqual({ line: vaultCopy.passwordOff, turnOnWhy: vaultCopy.turnOnNeedsYubiKey });
    expect(vaultCopy.turnOnNeedsYubiKey).toBe("Switch to a YubiKey first.");
  });
  it("says the switch left on beside a standalone password waits for the next YubiKey, and greys Change… alone", () => {
    expect(passwordRow({ on: true, hasHardware: false, hasStandalone: true })).toEqual({ line: vaultCopy.passwordOnNext, changeWhy: vaultCopy.changeBySwitch });
  });
  it("says on recovery keys alone with the switch on that the next YubiKey asks for it, nothing greyed", () => {
    expect(passwordRow({ on: true, hasHardware: false, hasStandalone: false })).toEqual({ line: vaultCopy.passwordOnNext });
  });
  it("keeps the state's word on recovery keys alone with the switch off, and on a vault with a YubiKey and the switch on", () => {
    expect(passwordRow({ on: false, hasHardware: false, hasStandalone: false })).toEqual({ line: vaultCopy.passwordOff });
    expect(passwordRow({ on: true, hasHardware: true, hasStandalone: false })).toEqual({ line: vaultCopy.passwordOn });
    expect(passwordRow({ on: true, hasHardware: true, hasStandalone: true })).toEqual({ line: vaultCopy.passwordOn });
  });
  // Ruled 2026-12-06: the password is recommended with every YubiKey, so
  // its row says so while it is off on a vault that has one, and only then.
  it("says turning it on is recommended while it is off on a vault with a YubiKey, nothing greyed", () => {
    expect(vaultCopy.passwordOffRecommended).toBe("Off. Turning it on is recommended.");
    expect(passwordRow({ on: false, hasHardware: true, hasStandalone: false })).toEqual({ line: vaultCopy.passwordOffRecommended });
    expect(passwordRow({ on: false, hasHardware: true, hasStandalone: true })).toEqual({ line: vaultCopy.passwordOffRecommended });
    for (const hasStandalone of [false, true]) {
      expect(passwordRow({ on: false, hasHardware: false, hasStandalone }).line).not.toMatch(/recommended/i);
      for (const on of [false, true]) expect(passwordRow({ on, hasHardware: true, hasStandalone }).line.split(/\s+/).length).toBeLessThanOrEqual(14);
    }
  });
});

describe("option A's bar in Add an unlock method… (passwordAlone)", () => {
  const R = { type: "recovery" };
  it("is drawn for a password on a vault of recovery keys alone", () => {
    expect(passwordAlone("password", [R, R])).toBe(true);
    expect(passwordAlone("password", [R])).toBe(true);
  });
  it("is not drawn for another kind, beside a YubiKey or a password, or on no vault at all", () => {
    expect(passwordAlone("token", [R, R])).toBe(false);
    expect(passwordAlone("recovery", [R, R])).toBe(false);
    expect(passwordAlone("password", [R, { type: "password" }])).toBe(false);
    expect(passwordAlone("password", [R, { type: "hardware" }])).toBe(false);
    expect(passwordAlone("password", [])).toBe(false);
  });
});

describe("the end's next step (followUp)", () => {
  const t = ceremonyCopy.followUp;
  const fresh = (): Chain => ({ id: 1, replaced: [], changed: false });
  it("offers the replacement after a re-keying removal of a YubiKey with the password off", () => {
    const a = act({ act: "remove", type: "hardware", rekey: true, chain: fresh() });
    expect(followUp(a, done("remove", { rekey: true, after: after(["AAAA-0001", "AAAA-0002"]) }))).toMatchObject({ act: "replace", text: t.replace });
    expect(followUp(a, done("remove", { rekey: true, after: after(["AAAA-0001"]) }))).toMatchObject({ act: "replace", text: t.replaceOne });
  });
  it("offers the password first with it on", () => {
    const a = act({ act: "remove", type: "hardware", rekey: true, chain: fresh() });
    expect(followUp(a, done("remove", { rekey: true, after: after(["AAAA-0001", "AAAA-0002"], true) }))).toMatchObject({ act: "change", text: t.changeFirst });
    expect(followUp(a, done("remove", { rekey: true, after: after(["AAAA-0001"], true) }))).toMatchObject({ act: "change", text: t.changeFirstOne });
  });
  it("says the acceptance scenario's one recovery key in the singular", () => {
    // Desk YubiKey removed as lost, one recovery key left (3.4, step 4), then the change (step 5).
    const a = act({ act: "remove", type: "hardware", rekey: true, chain: fresh() });
    expect(followUp(a, done("remove", { rekey: true, after: after(["51D0-77AA"]) }))?.text).toBe("If an earlier copy of the vault file may be out there, replace the recovery key too.");
    expect(followUp(a, done("remove", { rekey: true, after: after(["51D0-77AA"], true) }))?.text).toBe("If an earlier copy of the vault file may be out there, change the password, then replace the recovery key.");
    const change = act({ act: "password", rekey: true, fromFollow: true, chain: fresh() });
    expect(followUp(change, done("password", { rekey: true, after: after(["51D0-77AA"], true) }))?.text).toBe("If an earlier copy of the vault file may be out there, replace the recovery key too.");
  });
  it("offers to add an unlock method first where the removal left recovery keys alone", () => {
    const a = act({ act: "remove", type: "hardware", rekey: true, chain: fresh() });
    expect(followUp(a, done("remove", { rekey: true, after: after(["AAAA-0001", "AAAA-0002"], false, true) }))).toMatchObject({ act: "add", text: t.addFirst });
    expect(followUp(a, done("remove", { rekey: true, after: after(["AAAA-0001", "AAAA-0002"], true, true) }))).toMatchObject({ act: "add", text: t.addFirstOn });
  });
  it("says the other recovery keys after a recovery key's removal, one of them in the singular", () => {
    const a = act({ act: "remove", type: "recovery", rekey: true, chain: fresh() });
    expect(followUp(a, done("remove", { rekey: true, after: after(["AAAA-0002", "AAAA-0003"]) }))).toMatchObject({ act: "replace", text: t.replaceRecovery });
    expect(followUp(a, done("remove", { rekey: true, after: after(["AAAA-0002", "AAAA-0003"], true) }))).toMatchObject({ act: "change", text: t.changeFirstRecovery });
    expect(followUp(a, done("remove", { rekey: true, after: after(["AAAA-0002"]) }))).toMatchObject({ act: "replace", text: t.replaceRecoveryOne });
    expect(followUp(a, done("remove", { rekey: true, after: after(["AAAA-0002"], true) }))).toMatchObject({ act: "change", text: t.changeFirstRecoveryOne });
  });
  it("goes on after an enrolment begun from a follow-up, and says nothing after one begun from the page", () => {
    // The vault was left with recovery keys alone, so at least 2 of them.
    const ch = fresh();
    expect(followUp(act({ act: "enroll", type: "token", fromFollow: true, chain: ch }), done("enroll", { after: after(["AAAA-0001", "AAAA-0002"], true) }))).toMatchObject({ act: "change", text: t.changeFirst });
    expect(followUp(act({ act: "enroll", type: "token", fromFollow: true, chain: ch }), done("enroll", { after: after(["AAAA-0001", "AAAA-0002"]) }))).toMatchObject({ act: "replace", text: t.replace });
    expect(followUp(act({ act: "enroll", type: "token" }), done("enroll", { after: after(["AAAA-0001", "AAAA-0002"], true) }))).toBeNull();
  });
  it("offers the replacement after a re-keying password change and a re-keying turn-on", () => {
    expect(followUp(act({ act: "password", rekey: true, chain: fresh() }), done("password", { rekey: true, after: after(["AAAA-0001", "AAAA-0002"], true) }))).toMatchObject({ act: "replace", text: t.replace });
    expect(followUp(act({ act: "on", rekey: true, chain: fresh() }), done("entangle", { rekey: true, after: after(["AAAA-0001", "AAAA-0002"], true) }))).toMatchObject({ act: "replace", text: t.replace });
    expect(followUp(act({ act: "password", rekey: true, chain: fresh() }), done("password", { rekey: true, after: after(["AAAA-0001"], true) }))).toMatchObject({ act: "replace", text: t.replaceOne });
    expect(followUp(act({ act: "on", rekey: true, chain: fresh() }), done("entangle", { rekey: true, after: after(["AAAA-0001"], true) }))).toMatchObject({ act: "replace", text: t.replaceOne });
  });
  it("never loops in one chain: a replacement then a change", () => {
    // The replacement, begun from the page, then the change its end offered.
    let ch: Chain | null = chainFor(null, false, "replace", true, 1);
    const replace = done("replace", { rekey: true, newIds: ["NEW1-0001"], after: after(["NEW1-0001"], true) });
    ch = chainAfter(ch, replace);
    expect(followUp(act({ act: "replace", rekey: true, chain: ch }), replace)).toMatchObject({ act: "change", text: t.changeAfterReplace });
    ch = chainFor(ch, true, "password", true, 2);
    const change = done("password", { rekey: true, after: after(["NEW1-0001"], true) });
    ch = chainAfter(ch, change);
    // replaced holds every recovery ID the change's end has.
    expect(followUp(act({ act: "password", rekey: true, fromFollow: true, chain: ch }), change)).toBeNull();
  });
  it("never loops in one chain: a change then a replacement", () => {
    let ch: Chain | null = chainFor(null, false, "password", true, 1);
    const change = done("password", { rekey: true, after: after(["OLD1-0001"], true) });
    ch = chainAfter(ch, change);
    expect(followUp(act({ act: "password", rekey: true, chain: ch }), change)).toMatchObject({ act: "replace", text: t.replaceOne });
    ch = chainFor(ch, true, "replace", true, 2);
    const replace = done("replace", { rekey: true, newIds: ["NEW1-0001"], after: after(["NEW1-0001"], true) });
    ch = chainAfter(ch, replace);
    expect(ch?.changed).toBe(true);
    expect(followUp(act({ act: "replace", rekey: true, fromFollow: true, chain: ch }), replace)).toBeNull();
  });
  it("offers the password after a replacement begun from the head with it on, and nothing with it off", () => {
    expect(followUp(act({ act: "replace", rekey: true, chain: fresh() }), done("replace", { rekey: true, after: after(["NEW1-0001"], true) }))).toMatchObject({ act: "change", text: t.changeAfterReplace });
    expect(followUp(act({ act: "replace", rekey: true, chain: fresh() }), done("replace", { rekey: true, after: after(["NEW1-0001"]) }))).toBeNull();
  });
  it("gives the whole advice again for a later compromise, once the chain has gone", () => {
    // A chain that replaced the keys, dropped at a lock; then a re-keying
    // change begun from its card, the same recovery IDs in after.
    const later = chainFor(null, false, "password", true, 2);
    const change = done("password", { rekey: true, after: after(["NEW1-0001", "NEW2-0002"], true) });
    expect(followUp(act({ act: "password", rekey: true, chain: chainAfter(later, change) }), change)).toMatchObject({ act: "replace", text: t.replace });
  });
  it("says nothing without the committed facts, after a kept removal, a failure or a turn-on without a re-key", () => {
    const a = act({ act: "remove", type: "hardware", rekey: true, chain: fresh() });
    expect(followUp(a, done("remove", { rekey: true }))).toBeNull();
    expect(followUp(a, done("remove", { rekey: true, after: null }))).toBeNull();
    expect(followUp(act({ act: "remove", type: "hardware", rekey: false }), done("remove", { rekey: false, after: after(["AAAA-0001"], true) }))).toBeNull();
    expect(followUp(a, { kind: "remove", step: "failed", rekey: true, after: after(["AAAA-0001"]) })).toBeNull();
    expect(followUp(act({ act: "on", rekey: false }), done("entangle", { rekey: false, after: after(["AAAA-0001"], true) }))).toBeNull();
    expect(followUp(act({ act: "rotate", rekey: true, chain: fresh() }), done("rotate", { after: after(["AAAA-0001"], true) }))).toBeNull();
    expect(followUp(null, done("remove", { rekey: true, after: after(["AAAA-0001"]) }))).toBeNull();
  });
  it("says nothing where no recovery key is left, and for a recovery key's removal from a vault of recovery keys alone", () => {
    expect(followUp(act({ act: "remove", type: "recovery", rekey: true, chain: fresh() }), done("remove", { rekey: true, after: after([]) }))).toBeNull();
    expect(followUp(act({ act: "remove", type: "recovery", rekey: true, chain: fresh() }), done("remove", { rekey: true, after: after(["AAAA-0002", "AAAA-0003"], false, true) }))).toBeNull();
  });
  // The plain-words ruling (2026-11-29): the only password's removal draws
  // the same bar as the last YubiKey's, and its end offers to add as that
  // one's does, as its cautious answer said before the press.
  it("offers to add after a YubiKey's or a password's removal that leaves recovery keys alone, and after no other", () => {
    // A password and two recovery keys; the password removed with a re-key.
    const a = act({ act: "remove", type: "password", rekey: true, chain: fresh() });
    expect(followUp(a, done("remove", { rekey: true, after: after(["AAAA-0001", "AAAA-0002"], false, true) }))).toMatchObject({ act: "add", key: "addFirst", text: t.addFirst });
    // A recovery key's removal cannot leave recovery keys alone without a
    // YubiKey or a password it did not take: nothing to add.
    const r = act({ act: "remove", type: "recovery", rekey: true, chain: fresh() });
    expect(followUp(r, done("remove", { rekey: true, after: after(["AAAA-0001", "AAAA-0002"], false, true) }))).toBeNull();
  });
  it("answers a vault left with recovery keys alone first: add again, never change or replace", () => {
    const ch = fresh();
    // A recovery key added from the "add" button leaves the vault so still.
    // Its enrolment ends where the core ends it: the new key's showing, no
    // prompt, the committed facts set (never Done while the vault is open).
    const recoveryEnd = { kind: "enroll", step: "recovery", promptId: "", after: after(["AAAA-0001", "AAAA-0002", "AAAA-0003"], true, true) };
    expect(followUp(act({ act: "enroll", type: "recovery", fromFollow: true, chain: ch }), recoveryEnd)).toMatchObject({ act: "add", text: t.addFirstOn });
    expect(followUp(act({ act: "enroll", type: "recovery", fromFollow: true, chain: ch }), { ...recoveryEnd, after: after(["AAAA-0001", "AAAA-0002", "AAAA-0003"], false, true) })).toMatchObject({ act: "add", text: t.addFirst });
    // Not before that end.
    expect(followUp(act({ act: "enroll", type: "recovery", fromFollow: true, chain: ch }), { ...recoveryEnd, step: "deriving" })).toBeNull();
    // The same enrolment begun from the page offers nothing: the Vault page's own line says to add one.
    expect(followUp(act({ act: "enroll", type: "recovery", chain: null }), recoveryEnd)).toBeNull();
    expect(followUp(act({ act: "password", rekey: true, chain: ch }), done("password", { rekey: true, after: after(["AAAA-0001", "AAAA-0002"], true, true) }))).toBeNull();
  });
  it("is only the act LastAct names: turning the password off is not its turn-on", () => {
    expect(followUp(act({ act: "on", rekey: true, chain: fresh() }), done("remove", { rekey: true, after: after(["AAAA-0001"]) }))).toBeNull();
    expect(followUp(act({ act: "remove", type: "hardware", rekey: true, chain: fresh() }), done("entangle", { rekey: false, after: after(["AAAA-0001"]) }))).toBeNull();
  });
  it("says the press retries the clearing first while the retirement is owed", () => {
    const a = act({ act: "remove", type: "hardware", rekey: true, chain: fresh() });
    expect(followUp(a, done("remove", { rekey: true, after: after(["AAAA-0001", "AAAA-0002"]), retireError: "io" }))).toMatchObject({ act: "replace", text: t.replace + t.retryFirst });
    expect(followUp(a, done("remove", { rekey: true, after: after(["AAAA-0001"]), retireError: "io" }))).toMatchObject({ act: "replace", text: t.replaceOne + t.retryFirst });
  });
  it("reads a core's null list of recovery keys as none", () => {
    expect(followUp(act({ act: "password", rekey: true, chain: fresh() }), done("password", { rekey: true, after: after(null, true) }))).toBeNull();
  });
});

describe("Replace recovery keys… greyed (replaceGreyed)", () => {
  const f = { unlocked: true, tampered: false, recoveryKeys: 2, setupNeeded: false };
  it("says why, each reason in its turn", () => {
    expect(replaceGreyed({ ...f, unlocked: false })).toBe(codeText("vault.needs_unlock"));
    expect(replaceGreyed({ ...f, tampered: true })).toBe(vaultCopy.changesOff);
    expect(replaceGreyed({ ...f, recoveryKeys: 0 })).toBe(vaultCopy.noRecoveryToReplace);
    expect(replaceGreyed({ ...f, setupNeeded: true })).toBe(vaultCopy.replaceNeedsProtector);
    expect(replaceGreyed(f)).toBeUndefined();
  });
  it("says its own words, not the setup's", () => {
    expect(vaultCopy.replaceNeedsProtector).not.toBe(codeText("vault.setup_needed"));
  });
});

describe("what the replacement's dialog reads (replaceFacts)", () => {
  it("reads a follow-up's committed facts and the chain, though the store's differ", () => {
    const from = { after: after(["AAAA-0001"], true), changed: true };
    expect(replaceFacts({ from, recoveryKeys: 3, entangled: false })).toEqual({ count: 1, passwordOn: true, changed: true });
  });
  it("reads the store from the page, a new chain beginning with it", () => {
    expect(replaceFacts({ recoveryKeys: 2, entangled: true })).toEqual({ count: 2, passwordOn: true, changed: false });
  });
});

describe("the idle time the replacement's ready line names (replaceMinutes)", () => {
  // The status's idleEffectiveMinutes, the core's clamp already applied
  // (settings.go timeouts), so that the line promises the time the session
  // gives. The setting as stored is not the same number: an imported vault
  // that stores 60 runs on 10, and its status says 10.
  it("names the minutes the session runs on, as the status gives them", () => {
    expect(replaceMinutes({ idleEffectiveMinutes: 2 })).toBe(2);
    expect(replaceMinutes({ idleEffectiveMinutes: 30 })).toBe(30);
    const stored60 = { idleMinutes: 60, idleEffectiveMinutes: 10 };
    expect(replaceMinutes(stored60)).toBe(10);
    expect(dialogCopy.replaceRecoveryKeys.readyNote(replaceMinutes(stored60))).toContain("if Enfold locks after 10 minutes idle");
  });
  it("falls back to the default only while the status names no number", () => {
    expect(replaceMinutes({ idleEffectiveMinutes: 0 })).toBe(10);
    expect(replaceMinutes(null)).toBe(10);
    expect(replaceMinutes(undefined)).toBe(10);
  });
});

describe("the recovery view's note in a dialog (recoveryNoteOf)", () => {
  const n = ceremonyCopy.recoveryNote;
  it("says the removal's when the YubiKey removed is left out", () => {
    expect(recoveryNoteOf({ kind: "remove", without: "a1b2" }, act({ act: "remove", type: "hardware", rekey: true }), 2)).toBe(n.remove);
  });
  it("says the switch's for an enrolment begun with it, by the kind it adds", () => {
    expect(recoveryNoteOf({ kind: "enroll" }, act({ act: "enroll", type: "token", withRecoveryKey: true }), 1)).toBe(n.enroll);
    expect(recoveryNoteOf({ kind: "enroll" }, act({ act: "enroll", type: "recovery", withRecoveryKey: true }), 1)).toBe(n.enrollRecovery);
  });
  it("says a vault of recovery keys alone proves with one, with what comes next for an enrolment", () => {
    expect(recoveryNoteOf({ kind: "enroll" }, act({ act: "enroll", type: "password" }), 2)).toBe(n.only + n.nextMethod);
    expect(recoveryNoteOf({ kind: "remove" }, act({ act: "remove", type: "recovery", rekey: true }), 3)).toBe(n.only);
    expect(recoveryNoteOf({ kind: "replace" }, null, 2)).toBe(n.only);
  });
  it("says a vault of one recovery key, never set up, in the singular", () => {
    expect(recoveryNoteOf({ kind: "enroll" }, act({ act: "enroll", type: "token" }), 1)).toBe("This vault has only its recovery key, so it proves it is you. The new unlock method comes next.");
    expect(recoveryNoteOf({ kind: "rotate" }, null, 1)).toBe(n.onlyOne);
  });
  it("keeps the notes of the kinds that always ask a recovery key", () => {
    expect(recoveryNoteOf({ kind: "verify" }, null, 1)).toBe("The backup's recovery key. Nothing here changes.");
    expect(recoveryNoteOf({ kind: "import" }, null, 1)).toBe(n.import);
    expect(recoveryNoteOf({ kind: "records" }, null, 1)).toBe(n.records);
  });
  it("never says the recovery key stands in for a YubiKey for an enrolment that did not say so", () => {
    expect(recoveryNoteOf({ kind: "enroll" }, act({ act: "enroll", type: "password" }), 2)).not.toMatch(/instead of a YubiKey/);
  });
});

describe("what a replacement's end means for the keys it showed (replaceResult)", () => {
  const r = (step: string, error = "", newIds: string[] | null = ["NEW1-0001"]) => replaceResult({ kind: "replace", step, error, newIds });
  it("is replaced at Done", () => {
    expect(r("done")).toBe("replaced");
  });
  it("is never added after a cancel once keys were shown", () => {
    expect(r("failed", "ceremony.cancelled")).toBe("notAdded");
    expect(r("failed", "io")).toBe("notAdded");
  });
  it("is unknown for a save that could not be confirmed, and for a conflict, never not added", () => {
    expect(r("failed", "vault.indeterminate")).toBe("unknown");
    // whether the conflict was the commit's or the retirement's
    expect(r("failed", "vault.conflict")).toBe("unknown");
  });
  it("is nothing before any key was shown, while it runs, and for another act", () => {
    expect(r("failed", "ceremony.cancelled", [])).toBeNull();
    expect(r("failed", "ceremony.cancelled", null)).toBeNull();
    expect(r("keep_key")).toBeNull();
    expect(replaceResult({ kind: "remove", step: "done" })).toBeNull();
  });
});

describe("the Vault page's notice about the keys a replacement showed (replaceNotice)", () => {
  const ids = ["NEW1-0001", "NEW2-0002"];
  const failed = (error: string) => ({ kind: "replace", step: "failed", error, newIds: ids });
  it("is raised as known by a never-added end and as not known by an unknown one", () => {
    expect(replaceNotice(null, failed("ceremony.cancelled"))).toEqual({ ids, known: true });
    expect(replaceNotice(null, failed("vault.conflict"))).toEqual({ ids, known: false });
  });
  it("is cleared at Done and at a new replacement's first event", () => {
    const n = { ids, known: true };
    expect(replaceNotice(n, { kind: "replace", step: "done", newIds: ["NEW3-0003"] })).toBeNull();
    expect(replaceNotice(n, { kind: "replace", step: "waiting_for_key" })).toBeNull();
  });
  it("is kept across unrelated events", () => {
    const n = { ids, known: true };
    expect(replaceNotice(n, { kind: "remove", step: "done" })).toBe(n);
    expect(replaceNotice(n, null)).toBe(n);
    expect(replaceNotice(n, { kind: "replace", step: "failed", error: "ceremony.cancelled" })).toBe(n);
  });
  it("settles an unknown one by the recovery keys listed after the reopen", () => {
    const n = { ids, known: false };
    expect(replaceNotice(n, null, ["NEW1-0001", "NEW2-0002"])).toBeNull();
    expect(replaceNotice(n, null, ["OLD1-0001", "OLD2-0002"])).toEqual({ ids, known: true });
    // A listing that names some and not others says nothing either way.
    expect(replaceNotice(n, null, ["NEW1-0001", "OLD2-0002"])).toBe(n);
    // A known one is not unsettled by a listing.
    const k = { ids, known: true };
    expect(replaceNotice(k, null, ids)).toBe(k);
  });
});

describe("a replacement's receipt and its end (pairRows, replaceBackupItems)", () => {
  const slots = [
    { recoveryId: "51D0-77AA", label: "Safe" },
    { recoveryId: "0B44-1E07", label: "Office" },
  ];
  it("pairs each new key with the one it replaces, under the name it takes", () => {
    expect(pairRows({ oldIds: ["51D0-77AA", "0B44-1E07"], newIds: ["3F7A-9C21", "9E10-4D3B"] }, slots)).toEqual([
      { label: "Safe", text: "3F7A-9C21 replaces 51D0-77AA" },
      { label: "Office", text: "9E10-4D3B replaces 0B44-1E07" },
    ]);
    // Read again after the act: the cards then hold the new IDs, the names kept.
    expect(pairRows({ oldIds: ["AAAA-0001"], newIds: ["51D0-77AA"] }, slots)[0].label).toBe("Safe");
    expect(pairRows({ oldIds: null, newIds: null }, slots)).toEqual([]);
  });
  it("keeps the old sheets until the new backup opens, when it was written", () => {
    expect(replaceBackupItems({ kind: "replace", backedUp: true, keepCount: 2 })).toEqual([{ tone: "plain", text: replaceCopy.backedUpKeep }]);
    expect(replaceBackupItems({ kind: "replace", backedUp: true, keepCount: 1 })).toEqual([{ tone: "plain", text: replaceCopy.backedUpKeepOne }]);
  });
  it("bars that no backup holds the new keys when none was asked for, with Export backup…", () => {
    expect(replaceBackupItems({ kind: "replace", keepCount: 2 })).toEqual([{ tone: "attention", text: replaceCopy.noBackupKeep, exports: true }]);
    expect(replaceBackupItems({ kind: "replace", keepCount: 1 })).toEqual([{ tone: "attention", text: replaceCopy.noBackupKeepOne, exports: true }]);
    expect(replaceCopy.noBackupKeep).toBe("No backup holds the new keys yet; keep the old sheets until one does, then destroy them.");
  });
  it("says why a backup failed on the bar, with Export backup…, then keeps the old sheets", () => {
    expect(replaceBackupItems({ kind: "replace", backupError: "file.exists", keepCount: 1 })).toEqual([
      { tone: "attention", text: ceremonyCopy.backupNotSavedBar(codeText("file.exists")), exports: true },
      { tone: "plain", text: replaceCopy.failedKeepOne },
    ]);
  });
  it("leaves the one bar to the retirement where it held the backup back, the old sheets kept on a plain line", () => {
    expect(replaceBackupItems({ kind: "replace", backupError: "vault.retire_owed", keepCount: 2 })).toEqual([{ tone: "plain", text: replaceCopy.noBackupKeep }]);
  });
  it("says nothing of the kind for another act", () => {
    expect(replaceBackupItems({ kind: "remove", backedUp: true })).toEqual([]);
  });
});

describe("a failed act's captions (failedNotes)", () => {
  it("says nothing was changed for the acts whose failure leaves the file as it was", () => {
    for (const kind of ["remove", "password", "entangle", "rotate"]) expect(failedNotes({ kind, step: "failed", error: "token.touch" }), kind).toEqual(["Nothing was changed."]);
    expect(failedNotes({ kind: "remove", step: "failed", error: "vault.indeterminate" })).toEqual([]);
    expect(failedNotes({ kind: "enroll", step: "failed", error: "token.touch" })).toEqual([]);
    expect(failedNotes({ kind: "remove", step: "done" })).toEqual([]);
  });
  it("adds what is known of the keys a replacement showed, singular for one", () => {
    expect(failedNotes({ kind: "replace", step: "failed", error: "io", newIds: ["A", "B"] })).toEqual(["Nothing was changed.", ceremonyCopy.keysNeverAdded]);
    expect(failedNotes({ kind: "replace", step: "failed", error: "io", newIds: ["A"] })).toEqual(["Nothing was changed.", ceremonyCopy.keysNeverAddedOne]);
    expect(failedNotes({ kind: "replace", step: "failed", error: "vault.conflict", newIds: ["A", "B"] })).toEqual([ceremonyCopy.keysWorkIfListed]);
    expect(failedNotes({ kind: "replace", step: "failed", error: "vault.indeterminate", newIds: ["A"] })).toEqual([ceremonyCopy.keysWorkIfListedOne]);
    expect(failedNotes({ kind: "replace", step: "failed", error: "token.touch", newIds: null })).toEqual(["Nothing was changed."]);
  });
});

describe("the end's bars (retireBar, backupBar)", () => {
  it("says what a copy taken now opens with and that Enfold tries again, the held acts behind Why?, and the backup when it waits", () => {
    const bar = retireBar({ kind: "remove", rekey: true, retireError: "io", backupError: "vault.retire_owed" });
    expect(bar).toEqual({
      text: "The vault file's old state is not cleared: a copy taken now still opens with the removed unlock method. Enfold tries again at each change.",
      why: `${codeText("io")} Until it has, changes to unlock methods, re-keying, backups, and creating, importing, forgetting, restoring or deleting archives wait. Archives open as usual.`,
      backupWaits: true,
    });
    expect(retireBar({ kind: "remove", rekey: true, retireError: "io" })?.backupWaits).toBe(false);
    expect(retireBar({ kind: "remove", rekey: true })).toBeUndefined();
  });
  it("words the bar by what is left: nothing withdrawn, or only earlier lists of archives", () => {
    expect(retireBar({ kind: "enroll", retireError: "io" })?.text).toBe(ceremonyCopy.retireNothing);
    expect(retireBar({ kind: "entangle", retireError: "io", after: { entangled: false } })?.text).toBe(ceremonyCopy.retireNothing);
    expect(retireBar({ kind: "remove", rekey: true, retireError: "io", retireRemnant: true })?.text).toBe(ceremonyCopy.retireRemnant(true));
    expect(retireBar({ kind: "remove", rekey: false, retireError: "io", retireRemnant: true })?.text).toBe(ceremonyCopy.retireRemnant(false));
    expect(retireBar({ kind: "replace", keepCount: 1, retireError: "io" })?.text).toContain("still opens with the replaced recovery key.");
    expect(retireBar({ kind: "toToken", rekey: true, retireError: "io" })?.text).toContain("still opens with the password alone.");
  });
  it("bars a backup not saved, but not one the retirement held back, nor a replacement's", () => {
    expect(backupBar({ kind: "remove", backupError: "io" })).toBe(`The backup was not saved: ${codeText("io")}`);
    expect(backupBar({ kind: "remove", backupError: "vault.retire_owed" })).toBeUndefined();
    expect(backupBar({ kind: "replace", backupError: "io" })).toBeUndefined();
    expect(backupBar({ kind: "remove" })).toBeUndefined();
  });
});

describe("the small decisions of the page", () => {
  it("says the lost YubiKey comes next only after an enrolment of a YubiKey begun with the switch", () => {
    const d = { kind: "enroll", step: "done" };
    expect(afterRecoveryProof(d, act({ act: "enroll", type: "token", withRecoveryKey: true }))).toBe(true);
    expect(afterRecoveryProof(d, act({ act: "enroll", type: "token" }))).toBe(false);
    expect(afterRecoveryProof(d, act({ act: "enroll", type: "recovery", withRecoveryKey: true }))).toBe(false);
    expect(afterRecoveryProof({ kind: "enroll", step: "failed" }, act({ act: "enroll", type: "token", withRecoveryKey: true }))).toBe(false);
  });
  it("shows the backup's done line on close after an export and after an act that wrote one", () => {
    expect(backupSavedOnClose({ kind: "export", step: "done" })).toBe(true);
    expect(backupSavedOnClose({ kind: "remove", step: "done", backedUp: true })).toBe(true);
    expect(backupSavedOnClose({ kind: "remove", step: "done", backedUp: false })).toBe(false);
    expect(backupSavedOnClose({ kind: "export", step: "failed" })).toBe(false);
    expect(backupSavedOnClose(null)).toBe(false);
  });
  it("titles the ceremony dialog by its act, a replacement of one key in the singular", () => {
    expect(ceremonyTitleOf({ kind: "password" }, 2)).toBe("Change the password for every YubiKey");
    expect(ceremonyTitleOf({ kind: "replace", keepCount: 2 }, 1)).toBe("Replace the recovery keys");
    expect(ceremonyTitleOf({ kind: "replace", keepCount: 0 }, 1)).toBe("Replace the recovery key");
    expect(ceremonyTitleOf({ kind: "replace", keepCount: 1 }, 3)).toBe("Replace the recovery key");
    // A new kind is never titled as another act.
    expect(ceremonyTitleOf({ kind: "remove" }, 1)).toBe("Remove an unlock method");
  });
  // The plain-words ruling (2026-11-29, rule 8): the way alone, the rule
  // line under the cards saying the reason.
  it("says the way first on every greyed Remove…, never the rule", () => {
    expect(removeRule("hardware")).toBe("Add another YubiKey or a recovery key first.");
    expect(removeRule("hardware", 0)).toBe(vaultCopy.ruleYubiKey);
    expect(removeRule("password")).toBe("Add another unlock method first.");
    expect(removeRule("recovery", 1)).toBe(vaultCopy.rulePassword);
    expect(removeRule("recovery", 0)).toBe("Add another recovery key first.");
    for (const t of [vaultCopy.ruleYubiKey, vaultCopy.rulePassword, vaultCopy.ruleRecovery]) {
      expect(t.split(/\s+/).length, t).toBeLessThanOrEqual(10);
      expect(t, t).not.toContain(vaultCopy.rule);
    }
  });
});

// The swap's two waits (ruled 2026-11-06, R5): the proving YubiKey's keeps
// its words; a YubiKey that already unlocks the vault is named by its unlock
// method, never by the chip's label, and told apart by the core's note.
describe("the swap's words (swapWordsOf)", () => {
  const S = CeremonyStep;
  it("keeps the first swap's words with no note", () => {
    expect(swapWordsOf({ step: S.StepSwapKey, removeLabel: "YubiKey 5C — desk", error: "" })).toEqual({
      lead: "Remove YubiKey 5C — desk",
      line: "Then insert the new YubiKey. Enfold carries on by itself.",
      already: false,
    });
  });
  it("names the unlock method a YubiKey already is, and says what to do", () => {
    expect(swapWordsOf({ step: S.StepSwapKey, removeLabel: "YubiKey 35678166", error: "vault.duplicate_slot" })).toEqual({
      lead: "YubiKey 35678166 already unlocks this vault",
      line: "Remove it, then insert the YubiKey to add. Enfold carries on by itself.",
      already: true,
    });
    expect(swapWordsOf({ step: S.StepSwapKey, removeLabel: "YubiKey 35678166", error: "vault.duplicate_slot" }).lead).toBe(ceremonyCopy.alreadyLead("YubiKey 35678166"));
  });
});

// Rename… (ruled 2026-11-29): the form's gate, its default and its proof.
describe("an unlock method's Rename…", () => {
  const recovery = { type: "recovery", label: "Recovery key — the drawer" };
  const yubikey = { type: "hardware", label: "YubiKey 5C — desk" };
  it("stands on a YubiKey's card and a recovery key's, never on a password's", () => {
    expect(renameShown({ type: "hardware" })).toBe(true);
    expect(renameShown({ type: "recovery" })).toBe(true);
    expect(renameShown({ type: "password" })).toBe(false);
  });
  it("greys Rename while the name is the one it has, spaces around it included", () => {
    expect(renameGreyed(recovery.label, recovery)).toBe(true);
    expect(renameGreyed(`  ${recovery.label} `, recovery)).toBe(true);
    expect(renameGreyed("Paper", recovery)).toBe(false);
    expect(renameGreyed(yubikey.label, yubikey)).toBe(true);
    expect(renameGreyed("Travel", yubikey)).toBe(false);
  });
  it("takes the empty name as the default, greyed only where the recovery key is already called by it", () => {
    expect(DEFAULT_RECOVERY_NAME).toBe("Recovery key");
    expect(renameGreyed("", recovery)).toBe(false);
    expect(renameGreyed("   ", recovery)).toBe(false);
    expect(renameGreyed("", { type: "recovery", label: "Recovery key" })).toBe(true);
    expect(renameGreyed("   ", { type: "recovery", label: "Recovery key" })).toBe(true);
    // A YubiKey's default is its serial's name, which the page does not know.
    expect(renameGreyed("", yubikey)).toBe(false);
    expect(renameGreyed("", { type: "hardware", label: "YubiKey 35678166" })).toBe(false);
  });
  it("sends the name trimmed, a name of spaces being the default", () => {
    expect(renameAsked("  Paper  ")).toBe("Paper");
    expect(renameAsked("   ")).toBe("");
    expect(renameAsked("")).toBe("");
  });
  it("says in the placeholder what the empty name gives, by kind", () => {
    expect(renamePlaceholder("recovery")).toBe("Recovery key");
    expect(renamePlaceholder("hardware")).toBe("Named after its serial number");
  });
  it("keeps no recovery-key switch for a YubiKey renamed to its default alone", () => {
    expect(renameNoSwitch(yubikey, "")).toBe(true);
    expect(renameNoSwitch(yubikey, "Travel")).toBe(false);
    expect(renameNoSwitch(recovery, "")).toBe(false);
  });
  it("titles the form and its ceremony with the name the method had", () => {
    expect(dialogCopy.renameMethod.title("YubiKey 5C")).toBe("Rename YubiKey 5C");
    expect(ceremonyTitleOf({ kind: "rename" }, 2, "YubiKey 5C")).toBe("Rename YubiKey 5C");
  });
});

// The recovery proof's note for every act (ruled 2026-11-29): the plain
// thing once, and the act's own next step where it has one.
describe("the recovery view's note after Use recovery key instead", () => {
  const n = ceremonyCopy.recoveryNote;
  it("says the recovery key proves it instead of a YubiKey wherever a YubiKey may prove it", () => {
    for (const kind of ["remove", "rotate", "export", "reveal", "replace", "rename"]) {
      expect(recoveryNoteOf({ kind }, null, 2, 1), kind).toBe("Your recovery key proves it is you instead of a YubiKey.");
    }
    expect(recoveryNoteOf({ kind: "remove", without: "a1" }, act({ act: "remove", type: "hardware", rekey: true }), 2, 1)).toBe(n.instead);
  });
  it("adds the act's own next step: the kind an enrolment adds, the password a change or turning it on chooses", () => {
    expect(recoveryNoteOf({ kind: "enroll" }, act({ act: "enroll", type: "token" }), 2, 1)).toBe(n.enroll);
    expect(recoveryNoteOf({ kind: "enroll" }, act({ act: "enroll", type: "recovery" }), 2, 1)).toBe(n.enrollRecovery);
    expect(recoveryNoteOf({ kind: "password" }, act({ act: "password", rekey: true }), 2, 1)).toBe("Your recovery key proves it is you instead of a YubiKey. You choose the password next.");
    expect(recoveryNoteOf({ kind: "entangle" }, act({ act: "on", rekey: true }), 2, 1)).toBe(n.choosePassword);
    // Turning it off chooses nothing.
    expect(recoveryNoteOf({ kind: "entangle" }, null, 2, 1)).toBe(n.instead);
  });
  it("keeps the vault's own reasons where no YubiKey may prove it", () => {
    expect(recoveryNoteOf({ kind: "remove", without: "a1" }, act({ act: "remove", type: "hardware", rekey: true }), 2, 0)).toBe(n.remove);
    expect(recoveryNoteOf({ kind: "rotate" }, null, 2, 0)).toBe(n.only);
  });
});
