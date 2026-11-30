// The bound services and their models, re-exported from the generated
// bindings, plus the raw channel for the four typed secrets and the
// replacement's two answers (APP.md §1).
import { System } from "@wailsio/runtime";
import { Vault as VaultBound, Archives, Archive, Keys as KeysBound, Settings, Shell } from "../../bindings/github.com/dreamxwarden01/enfold/internal/app/api";
import type { CeremonyStep, Code } from "../../bindings/github.com/dreamxwarden01/enfold/internal/app";

export { Archives, Archive, Settings, Shell };

// Every act of the Vault page takes a recovery key's proof by the user's
// word (ruled 2026-11-29): the bound call's last argument, withRecoveryKey.
// The page offers it for every act but three (lib/lockscreen
// offersRecoverySwitch): the switch to a YubiKey with the same words, a
// YubiKey renamed to its default, and a showing of a recovery key, which
// the core refuses with the proof (keys.go RevealRecoveryKey).
// Left out, it is whatever asRecoveryProof says while the call is made:
// false, unless the call is made inside it, so that a caller proving with a
// YubiKey or a password says nothing of it.
//
// asRecoveryProof runs an act's begin with every wrapper below asking for
// the recovery key's proof: Use recovery key instead begins the act the
// page began again, through the very closure its dialog handed the page
// (KeysPage begin), whatever arguments that closure gives. The flag is read
// as the bound call is made, which is before the closure's first await, and
// is down again when it returns.
let recoveryProofAsked = false;
export function asRecoveryProof<T>(run: () => T): T {
  recoveryProofAsked = true;
  try {
    return run();
  } finally {
    recoveryProofAsked = false;
  }
}

export const Keys = {
  ...KeysBound,
  SetEntangled: (on: boolean, rekey: boolean, backupPath: string, withRecoveryKey = recoveryProofAsked) =>
    KeysBound.SetEntangled(on, rekey, backupPath, withRecoveryKey),
  ChangeEntangledPassword: (rekey: boolean, backupPath: string, withRecoveryKey = recoveryProofAsked) =>
    KeysBound.ChangeEntangledPassword(rekey, backupPath, withRecoveryKey),
  RemoveSlot: (recipientID: string, rekey: boolean, backupPath: string, withRecoveryKey = recoveryProofAsked) =>
    KeysBound.RemoveSlot(recipientID, rekey, backupPath, withRecoveryKey),
  RotateNow: (backupPath: string, withRecoveryKey = recoveryProofAsked) => KeysBound.RotateNow(backupPath, withRecoveryKey),
  ReplaceRecoveryKeys: (backupPath: string, withRecoveryKey = recoveryProofAsked) => KeysBound.ReplaceRecoveryKeys(backupPath, withRecoveryKey),
  ExportBackup: (path: string, withRecoveryKey = recoveryProofAsked) => KeysBound.ExportBackup(path, withRecoveryKey),
  RevealRecoveryKey: (recipientID: string, withRecoveryKey = recoveryProofAsked) => KeysBound.RevealRecoveryKey(recipientID, withRecoveryKey),
  BeginRename: (recipientID: string, label: string, withRecoveryKey = recoveryProofAsked) =>
    KeysBound.BeginRename(recipientID, label, withRecoveryKey),
};
export const Vault = {
  ...VaultBound,
  InspectRecords: (path: string, withRecoveryKey = recoveryProofAsked) => VaultBound.InspectRecords(path, withRecoveryKey),
};
export * from "../../bindings/github.com/dreamxwarden01/enfold/internal/app";
// The Settings service shadows the Settings model above; the model is SettingsView.
export type { Settings as SettingsView } from "../../bindings/github.com/dreamxwarden01/enfold/internal/app";

// StepKey and CodeKey are the enums without the generator's $zero member.
export type StepKey = Exclude<CeremonyStep, CeremonyStep.$zero>;
export type CodeKey = Exclude<Code, Code.$zero>;

// AppError is the one error shape a service returns (app.Error).
export interface AppError {
  code: string;
  retries?: number;
  slot?: string;
  // archive.open_elsewhere: the file the archive is already open from
  // (APP.md §14).
  path?: string;
  // archive.compact_no_space (APP.md §2.3, §3): the bytes the fresh copy
  // needs, the bytes free on the drive — sent even when 0 — and the drive
  // as Windows names it ("D:").
  needed?: number;
  free?: number;
  volume?: string;
}

// errorOf reads the coded error out of a rejected call. Wails attaches the
// marshalled error as `cause`; the message is the code itself.
export function errorOf(e: unknown): AppError {
  if (e && typeof e === "object") {
    const cause = (e as { cause?: unknown }).cause;
    if (cause && typeof cause === "object" && typeof (cause as AppError).code === "string") {
      return cause as AppError;
    }
    const msg = (e as { message?: unknown }).message;
    if (typeof msg === "string" && /^[a-z_.]+$/.test(msg)) {
      return { code: msg };
    }
  }
  return { code: "internal" };
}

// submitSecret hands a PIN, password, recovery digits or management key to
// the waiting prompt over the raw message channel, which Wails does not
// log. The value is never an argument of a bound call. A replacement's
// "kept" (a new recovery key is kept) and "confirm" (its one confirmation)
// go the same way with an empty value: the answer is that the prompt with
// this id may go on, which is what the mailbox is, and its id and kind
// must match, so neither can answer a PIN's prompt (ruled 2026-10-27).
// Switch to a YubiKey…'s "another" (Use another YubiKey, after the YubiKey
// inserted was refused in its second half) goes the same way (ruled
// 2026-11-07).
export function submitSecret(kind: "pin" | "password" | "recovery" | "mgmtkey" | "kept" | "confirm" | "another", promptId: string, value: string): void {
  System.invoke(`secret ${kind} ${promptId} ${value}`);
}

// stageGreen tells the shell whether the touch's green is up on the lock
// stage (APP.md §2.4, §6; ruled 2026-11-03), so that the window's caption
// takes the green with the page and gives it back with it: the page is
// what knows when the green is up. It is said as the page's own change
// begins, with how long that change takes in ms and the curve it runs on
// as CSS writes it, so that the shell eases the caption on them; 0 ms is
// a change the page draws at once. Nothing of the ceremony. Only a change
// of the green is sent, whatever its duration — a word repeated with
// another length moves nothing, since the green is where it was — and the
// first word of a page always: a page loaded again mid-ceremony says what
// it shows. Each call waits for the one before it to answer, since the
// shell takes every bound call on a goroutine of its own and two in
// flight could land in either order; the shell answers as it starts a
// fade, not as it ends one. A refusal, or a page with no shell behind it
// (the mock answers null), is nothing to the page: the caption is the
// shell's to keep.
let greenSaid: boolean | null = null;
let greenCalls: Promise<unknown> = Promise.resolve();
export function stageGreen(on: boolean, ms: number, curve: string): void {
  if (greenSaid === on) return;
  greenSaid = on;
  greenCalls = greenCalls.then(() => Shell.StageGreen(on, ms, curve)).catch(() => undefined);
}
