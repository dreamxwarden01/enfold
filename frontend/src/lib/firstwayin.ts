// The first unlock method of a new vault, as the create, restore and
// finish-setup dialogs ask it (APP.md §6, ruled 2026-10-17): a radio
// group of cards — YubiKey, Password — over the Next line. Until one is
// chosen each card shows its line alone; the chosen
// card opens on its fields. The password, the standalone one or the one
// every YubiKey must carry, is typed here in two fields, judged here, and
// sent by the page at the ceremony's first Choose prompt (the store's
// holdChosen) — never as an argument of the bound call (APP.md §1).
//
// Pure: which card is open, which fields it shows, what Continue refuses,
// what the line under the cards says and what the dialog starts the
// ceremony with. FirstWayIn renders from it.
import { firstMethodCopy } from "./strings";
import { confirmSecretProblem, secretProblem } from "./validate";

// FirstMethod is the card chosen; "" until one is.
export type FirstMethod = "" | "token" | "password";

// Context: a create makes a recovery key and shows it once; an adopted
// backup (a restore, a finish setting up) opens with its own and keeps it.
export type FirstContext = "create" | "adopt";

// ENTANGLE_DEFAULT is the tick's state as every dialog that shows the cards
// opens: on, so the YubiKey card opens on the password pair (the owner's
// ruling, ruled 2026-12-06; it was off). Only the user's own press in that
// dialog takes it off: changing the card, a press of the dialog's button
// and the fields being emptied leave it as it stands, and a dialog opened
// again mounts the cards anew from here.
export const ENTANGLE_DEFAULT = true;

export interface FirstForm {
  method: FirstMethod;
  // entangle: the tick for the password with every YubiKey — a YubiKey's
  // option alone; the Password card ignores it.
  entangle: boolean;
  password: string;
  again: string;
}

// asksPassword says whether the vault's password is chosen in this
// dialog: the Password card, or the YubiKey card with the tick.
export function asksPassword(method: FirstMethod, entangle: boolean): boolean {
  return method === "password" || (method === "token" && entangle);
}

// Shown is what the dialog carries beyond the cards' own lines.
//   tick     — the YubiKey's tick, the card's one option
//   password — the two password fields, under the tick for a YubiKey
// No name for the YubiKey (ruled 2026-12-10, the owner: the naming can
// wait until the user needs it and renames, which is mostly never; the
// field "Name this YubiKey" stood above the tick until then): the core
// names it by its serial and Rename... on the Vault page gives another.
// The Vault page's own Add an unlock method keeps its name field, where a
// second YubiKey is told apart by it.
export interface Shown {
  tick: boolean;
  password: boolean;
}

export function shown(method: FirstMethod, entangle: boolean): Shown {
  return { tick: method === "token", password: asksPassword(method, entangle) };
}

// keepsPassword says whether what was typed in the two fields survives a
// change of the choice. It does only while the same card keeps asking for
// it: a card that closes, or a tick taken off, clears the fields, so the
// secret is never kept in a field no one sees, nor carried into the other
// card.
export function keepsPassword(from: { method: FirstMethod; entangle: boolean }, to: { method: FirstMethod; entangle: boolean }): boolean {
  return from.method === to.method && asksPassword(to.method, to.entangle);
}

// Problems is what each part of the form refuses now, "" where nothing is
// wrong: the choice itself, and the two fields while they are shown — the
// minimum of 8 and the two copies the same (lib/validate). The form rule
// (lib/forms.ts) decides when each is said.
export interface Problems {
  method: string;
  password: string;
  again: string;
}

export function problems(f: FirstForm): Problems {
  const asks = asksPassword(f.method, f.entangle);
  return {
    method: f.method ? "" : firstMethodCopy.chooseOne,
    password: asks ? secretProblem("password", f.password, true) : "",
    again: asks ? confirmSecretProblem(f.password, f.again) : "",
  };
}

export function refuses(f: FirstForm): boolean {
  const p = problems(f);
  return !!(p.method || p.password || p.again);
}

// tickHint is the line under the tick, which describes it: ticked, the
// vault's reach; unticked, what is given up (ruled 2026-12-06), open in
// the same place, never behind an 'i' (rule 2).
export function tickHint(entangle: boolean): string {
  return entangle ? firstMethodCopy.entangleHint : firstMethodCopy.entangleOff;
}

// nextLine is the line under the cards: what comes after Continue, by the
// choice, in a caption. It also says the recovery key, shown once on a
// create, the backup's own asked first on an adopt: the recovery key's own
// caption under the cards is cut (the plain-words ruling, 2026-11-29). Empty until a card is chosen — the line keeps one
// caption line's height, so nothing below it moves when it fills.
export function nextLine(method: FirstMethod, context: FirstContext = "create"): string {
  if (!method) return "";
  const lines = context === "adopt" ? firstMethodCopy.nextAdopt : firstMethodCopy.next;
  return lines[method];
}

// Begin is what the dialog starts the ceremony with: the kind, the label
// and the tick go to the bound call; the password is held by the store for
// the prompt and never goes with them.
export interface Begin {
  kind: "token" | "password";
  label: string;
  entangle: boolean;
  password: string;
}

// begin answers null while the form refuses. A password unlock method is
// named "Password"; a YubiKey's label goes empty, always (ruled
// 2026-12-10: the cards ask no name), and the core names it after its
// serial number ("YubiKey 12345678"; internal/app/keys.go keyName, taken
// for an empty label by mustString at the enrolment). password is "" when
// none is chosen here.
export function begin(f: FirstForm): Begin | null {
  if (refuses(f) || !f.method) return null;
  const token = f.method === "token";
  return {
    kind: f.method,
    label: token ? "" : "Password",
    entangle: token && f.entangle,
    password: asksPassword(f.method, f.entangle) ? f.password : "",
  };
}

// ---- The eye of a new password's pair (ruled 2026-12-10, in the real window)
//
// Wherever a new password is chosen and typed twice (these cards, and the
// ceremony's chosen password: SecretInput's pair), a small eye inside each
// field's right end shows what was typed. One state for the pair: pressing
// either eye shows or hides both fields, so the two copies can be compared
// at a glance. It opens hidden every time, and goes back to hidden by
// itself whenever the secret might be left on screen for someone else or
// carried into a later moment: the form sent, the card or the dialog
// closed, the tick taken off, the window losing the focus, the vault
// locking. Only the press itself shows it.
export type PeekEvent = "press" | "sent" | "closed" | "untick" | "away" | "locked";

// PEEK_DEFAULT: hidden, as every pair opens.
export const PEEK_DEFAULT = false;

// peekAfter is the pair's state after an event: a press turns it over,
// every other event hides it.
export function peekAfter(shown: boolean, e: PeekEvent): boolean {
  return e === "press" ? !shown : false;
}

// peekName is the eye's name and its tooltip, by what a press does.
export function peekName(shown: boolean): string {
  return shown ? firstMethodCopy.hidePassword : firstMethodCopy.showPassword;
}
