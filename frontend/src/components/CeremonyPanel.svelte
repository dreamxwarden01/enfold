<script lang="ts">
  // A ceremony inside a dialog (APP.md §6, §13; ruled 2026-10-17): the
  // Vault page's acts — Add an unlock method…, Remove…, Re-key…, Show the
  // recovery key…, Export a backup…, the password with every YubiKey — and
  // the proof of Import archives from a backup…. Its insides are the lock
  // screen's stage at a dialog's size: the same views, chosen by the same
  // rule (lib/lockscreen dialogViewOf, viewOf's dialog form) and turned
  // the same way (lib/stage HeldView); the same key art, slot chip, fields
  // with their reserved lines, and the touch's green — here over the
  // dialog's body, the box's stroke fading and the foot band staying. An
  // enrolment draws a two-part line, since it is two halves and not three
  // steps. The panel keeps one height for every step, so the box never
  // jumps, and its buttons are the dialog's foot band's: Continue at a
  // prompt beside Cancel, Cancel alone while nothing is asked, Start again
  // beside Cancel after a failure the page can begin again, Close at the
  // end (lib/lockscreen dialogFoot, lib/dialogs DialogHost). The steps are
  // the core's (APP.md §2.2); this only draws them.
  //
  // The acts that may re-key the vault (ruled 2026-10-27) add four things.
  // The lead after the proof says what is being done (CeremonyState.phase).
  // A replacement's one confirmation is a view of its own, each new key
  // beside the one it replaces (StepConfirm). An end that carries more than
  // its title — the replacement's receipt, a retirement or a backup that did
  // not land, the next step's button (follow), the line after an enrolment
  // proved with the switch — is drawn on the neutral done view, those items
  // under the title in that order (lib/lockscreen endsWithMore). And every
  // act's proof but three (a showing of a recovery key, the switch to a
  // YubiKey with the same words, a YubiKey renamed to its default) offers
  // the recovery key instead wherever the YubiKey's way waits on the user
  // (onrecovery; lib/lockscreen offersRecoverySwitch, recoverySwitchAt;
  // ruled 2026-11-06 for an enrolment, 2026-11-29 for every other act on a
  // vault with a recovery key): under the wait, the PIN's form and
  // the vault's password asked alone after a wrong one, inside the last
  // try's bar, and in the foot at No match and at a blocked PIN, the two
  // exceptions to a dialog's foot holding Cancel alone where nothing is
  // asked.
  //
  // Switch to a YubiKey… (ruled 2026-11-07) is drawn as an enrolment, its
  // two halves and its views, with its own words where they differ: the
  // proof's lead and line by the password chosen, the new password's lead
  // before the card, a YubiKey refused in the second half that another
  // could pass (its PIN blocked, a key it cannot hold or use) answered by
  // Use another YubiKey (lib/lockscreen anotherAsked), the line that a key
  // made on the YubiKey stays there at every end after it, a cancel after
  // that drawn as an end (keptAfterCancel), and its Done, its title and its
  // Next line alone (the plain-words ruling, 2026-11-29). No backup line
  // anywhere in it.
  import { CeremonyStep, Code, Vault, submitSecret } from "../lib/api";
  import type { CeremonyState } from "../lib/api";
  import { fade } from "svelte/transition";
  import { cubicOut } from "svelte/easing";
  import { getContext, untrack } from "svelte";
  import { store } from "../lib/state.svelte";
  import { ceremonyCopy, codeText, commandCopy, dialogCopy, doneTitleOf, lockCopy, phaseLeadOf, replaceCopy, retriesText, stepText, switchCopy, technicalCopy } from "../lib/strings";
  import { motion, delay, FAST, GAP } from "../lib/motion";
  import { NO_TRACK, key as formKey, track } from "../lib/pinform";
  import { NO_HALVES, anotherAsked, blockedMeansOf, choosesVaultPassword, dialogFoot, dialogViewOf, dialogWay, discs, endsWithMore, green, halvesAfter, insertLed, keptAfterCancel, lastTry, madeKeyShown, mergesPassword, nothingChanged, offersRecoverySwitch, pinLeads, provesFirst, recoverySwitchAt, retriesTone, twoHalves, typedProofLeads } from "../lib/lockscreen";
  import { afterRecoveryProof, backupBar, failedNotes, pairRows, primaryOf, recoveryNoteOf, replaceBackupItems, retireBar, swapWordsOf } from "../lib/rekey";
  import { HeldView } from "../lib/stage.svelte";
  import { DIALOG_HOST } from "../lib/dialogs";
  import type { DialogHost } from "../lib/dialogs";
  import SecretInput from "./SecretInput.svelte";
  import RecoveryInput from "./RecoveryInput.svelte";
  import KeyArt from "./KeyArt.svelte";
  import Dialog from "./Dialog.svelte";

  interface Props {
    c: CeremonyState;
    onclose: () => void;
    // onagain begins the act again with what it was begun with (the page
    // keeps that; ruled 2026-10-17): a failure the user did not choose —
    // the YubiKey stopped waiting, a refusal — offers Start again in the
    // dialog, as the lock screen's does, rather than only Close and the
    // page's button pressed anew. Left out, a failure has Close alone.
    onagain?: () => void;
    // follow: the end's next step (lib/rekey.ts followUp, read by the page
    // from the act's committed facts and its chain): the Next line, and the
    // command its button opens, the foot's accent. The press closes this
    // dialog and opens the next act's.
    follow?: { text: string; label: string; onpress: () => void };
    // onrecovery: Use recovery key instead, which the page passes for every
    // act it can begin again proved by a recovery key; drawn only while
    // offersRecoverySwitch holds. The page cancels this ceremony and begins
    // the act again with a recovery key.
    onrecovery?: () => void;
    // onexport: Export backup… on an end's bar (the plain-words ruling,
    // 2026-11-29): the page closes this dialog and begins the export.
    onexport?: () => void;
  }
  let { c, onclose, onagain, follow, onrecovery, onexport }: Props = $props();

  // The dialog this panel stands in (Dialog.svelte): its foot band and its
  // green are lent to the panel while it is mounted.
  const host = getContext<DialogHost | undefined>(DIALOG_HOST);

  // Switch to a YubiKey…'s refusal that another YubiKey could pass stands
  // at a Failed (or Blocked) step with its prompt, and is not an end.
  const another = $derived(anotherAsked(c));
  const over = $derived((c.step === CeremonyStep.StepDone || c.step === CeremonyStep.StepFailed) && !another);
  const switching = $derived(c.kind === "toToken");

  // An enrolment is two halves, not three steps: proving it is you, then
  // adding the new unlock method. The core's SwapKey, or the new secret's
  // prompt, is the turn (lib/lockscreen halvesAfter). Settled before the
  // view is (a pre-effect), since the second half draws its own way.
  let halves = $state(NO_HALVES);
  $effect.pre(() => {
    const next = halvesAfter(untrack(() => halves), c);
    if (next !== halves) halves = next;
  });
  // The halves stand while the act runs, not at its Done: the end says
  // what changed and what is next, never the proof order again (the
  // plain-words ruling, 2026-11-29, rule 5; its Done view of the switch is
  // the title, the Next line and the buttons).
  const lineShown = $derived(twoHalves(c.kind) && c.step !== CeremonyStep.StepDone);
  const halfStates = $derived(discs(2, halves.phase));
  const second = $derived(twoHalves(c.kind) && halves.phase >= 1);

  // The way it proves it is you, and the view the step asks for.
  const way = $derived(dialogWay(c.method ?? "", !!store.status?.hasHardwareSlot, c));
  // After an enrolment of a YubiKey begun with the switch, the end says the
  // lost YubiKey is the next to remove (lib/rekey.ts afterRecoveryProof).
  const nextLine = $derived(afterRecoveryProof(c, store.lastAct));
  // An end with more to say than its title stands on the neutral done view.
  const more = $derived(endsWithMore(c, { follow: !!follow, nextLine }));
  // The green holds through what follows a touch — the proof's, or the new
  // YubiKey's in an enrolment's second half — and only that (afterTouch).
  const sameCeremony = $derived(store.ceremonyPassed.kind === c.kind);
  const want = $derived(
    dialogViewOf({ c, way, passed: store.ceremonyPassed.passed && sameCeremony, afterTouch: store.ceremonyPassed.afterTouch && sameCeremony, endsWithMore: more }),
  );
  // A derivation in the proof checks it is you, the vault being open
  // already; one in an enrolment's second half makes the new unlock method
  // (a key made on the new YubiKey before its touch). Once the proof has
  // passed, an act that writes the vault says what it is doing, by its
  // phase: the change (and its re-key), then the backup asked for.
  const derivingLead = $derived(phaseLeadOf(c) ?? (second ? lockCopy.derivingLead.adding : ceremonyCopy.checking));

  // The PIN's step, as on the lock screen (APP.md §6): the proof of every
  // token ceremony here asks the PIN and the vault's password in one form,
  // in the order the core asks them (APP.md §2.2). A chosen password — an
  // enrolment's, the password with every YubiKey's — is never merged, and
  // an enrolment's second half asks the new YubiKey's PIN alone (ruled
  // 2026-11-06, R4; lib/lockscreen mergesPassword). The halves are settled
  // above, before this pre-effect reads them.
  const merged = $derived(mergesPassword({ entangled: !!store.status?.entangled, way, choose: c.choose, second }));
  let tracked = $state(NO_TRACK);
  $effect.pre(() => {
    const next = track(untrack(() => tracked), c, untrack(() => merged));
    if (next !== tracked) tracked = next;
  });
  const form = $derived(tracked.form);
  const secretLabel = $derived(
    // The vault's password is the one asked beside a YubiKey; a typed
    // proof on a vault with no YubiKey asks its password, plainly.
    form.shows === "pin"
      ? ceremonyCopy.pin
      : c.choose
        ? switching
          ? ceremonyCopy.password
          : choosesVaultPassword(c.kind)
            ? ceremonyCopy.chooseVaultPassword
            : ceremonyCopy.choosePassword
        : way === "token"
          ? ceremonyCopy.vaultPassword
          : ceremonyCopy.password,
  );
  const secretNote = $derived(
    form.shows === "pin" || !c.choose ? "" : switching || choosesVaultPassword(c.kind) ? ceremonyCopy.chooseVaultPasswordNote : ceremonyCopy.chooseMethodPasswordNote,
  );
  // The made-key line under the PIN's lead (lib/lockscreen madeKeyShown).
  const madeKey = $derived(madeKeyShown(c, form.shows));
  const secretError = $derived(form.shows === "pin" ? (form.pinError ? ceremonyCopy.wrongPin : "") : form.passwordError ? ceremonyCopy.wrongPassword : "");

  // The secret view is keyed on what its form shows, not on the step —
  // the password typed beside the PIN must survive the prompt an accepted
  // PIN brings (lib/pinform) — and the key is taken only while the facts
  // ask for that view, so the form emptying as the touch arrives does not
  // cross the leaving view into itself. Taken before the view turns (the
  // HeldView below), so a view that turns to the secret in the same pass
  // is keyed once: keyed with the last key first, the form was drawn
  // twice, and the one that took the focus first marked its field as
  // left (APP.md §6, Forms).
  let secretKey = $state("");
  $effect.pre(() => {
    if (want !== "secret") return;
    secretKey = form.shows === "none" ? c.step : formKey(form);
  });
  const held = new HeldView(() => want, () => c);
  const shown = $derived(held.shown);
  const isGreen = $derived(green(shown));
  const insertStep = $derived(held.insertStep);

  // Every act on the Vault page, and the import's proof, proves it is you
  // with an unlock method the vault already has, so its wait for a
  // YubiKey says which (lib/lockscreen provesFirst). A re-keying removal of
  // a YubiKey does not ask for the one it removes (CeremonyState.without),
  // so the line leaves it out; a YubiKey renamed to its default is proved by
  // that YubiKey alone, which its wait names (CeremonyState.insertLabel;
  // ruled 2026-11-29).
  const proves = $derived(provesFirst(c.kind));
  const provers = $derived(store.slots.filter((s) => s.type === "hardware" && !(c.without && s.recipientId === c.without)));
  const hardwareLabels = $derived(c.kind === "rename" && c.insertLabel ? [c.insertLabel] : provers.map((s) => s.label));
  // In the second half the insert view is the new YubiKey's wait, at its
  // opening SwapKey with nothing to take out (a proof that was typed, or a
  // recovery key's) as at its WaitingForKey: "Swap YubiKeys" there asked
  // to remove a YubiKey that never proved anything (ruled 2026-11-07).
  const newWait = $derived(second && (insertStep === CeremonyStep.StepWaitingForKey || insertStep === CeremonyStep.StepSwapKey));
  const waitTitle = $derived(
    newWait
      ? ceremonyCopy.insertNew
      : insertStep !== CeremonyStep.StepWaitingForKey
        ? stepText(insertStep).title
        : proves
          ? ceremonyCopy.insertProve
          : stepText(insertStep).title,
  );
  const waitLine = $derived(
    newWait
      ? ceremonyCopy.insertNewLine
      : insertStep !== CeremonyStep.StepWaitingForKey
        ? stepText(insertStep).body
        : proves
          ? ceremonyCopy.insertProveLine(hardwareLabels, c.kind === "enroll")
          : stepText(insertStep).body,
  );

  // The views cross in place as the lock screen's do: the old one leaves
  // fast first, the new one arrives a gap later (APP.md §6, Motion).
  const xin = () => motion(FAST, { delay: delay(GAP) });
  const xout = () => motion(FAST, { easing: cubicOut });
  // An enrolment's swap is keyed on what it waits for too: the proving
  // YubiKey to come out, or a YubiKey that already unlocks the vault, by
  // its unlock method (ruled 2026-11-06, R5), so a turn from one to the
  // other crosses as every view does rather than changing words in place.
  const swapWords = $derived(swapWordsOf(c));
  const viewKey = $derived(
    shown === "secret"
      ? `secret:${secretKey}`
      : shown === "swap"
        ? `swap:${c.step}${swapWords.already ? `:already:${c.removeLabel ?? ""}` : ""}`
        : shown === "edge" || shown === "opening" || shown === "wait"
          ? `${shown}:${c.step}`
          : shown,
  );
  // The form's id, one per view, for the foot's Continue: the leaving view
  // keeps its own while it fades, so the button never names two forms.
  const formId = $derived(`ceremony-${viewKey.replace(/[^a-z0-9_-]/gi, "-")}`);
  const asks = $derived(
    !over &&
      ((shown === "secret" && !!c.promptId && (form.shows !== "none" || c.step === CeremonyStep.StepManagementKey)) ||
        (shown === "recovery" && !!c.promptId) ||
        (shown === "confirm" && !!c.promptId)),
  );
  // The recovery-key switch (ruled 2026-10-27, for every act 2026-11-29):
  // an act begun without it, in its proof, on a vault with a YubiKey that
  // may prove it and a recovery key, less its two exceptions — one tested
  // rule (lib/lockscreen). Where
  // it stands is a second tested rule (recoverySwitchAt; ruled 2026-11-06):
  // under the wait's lead, the PIN's form and the password asked alone
  // after a wrong one, inside the last try's bar, in the foot at No match
  // and at a blocked PIN, and never twice. The form's send says the
  // password prompt is the one the merged form answers by itself, where no
  // button is drawn for the instant before the touch (R9).
  const switchOn = $derived(!!onrecovery && offersRecoverySwitch(c, store.lastAct, store.slots, second));
  const switchAt = $derived(
    recoverySwitchAt({
      offered: switchOn,
      view: shown,
      step: c.step,
      insertStep,
      found: held.found,
      shows: form.shows,
      sends: form.send === "password",
      lastTry: lastTry(c),
    }),
  );
  // A cancel kept for its end (keptAfterCancel) has Close alone: the user
  // chose it, so nothing begins it again from there.
  const buttons = $derived(dialogFoot({ over, view: shown, asks, again: !!onagain && !keptAfterCancel(c), recovery: switchAt === "foot", another, step: c.step }));
  // Narrator hears the already-unlocks wait's lead once, as it appears
  // (ruled 2026-11-06, R5): the panel's views cross without moving the
  // focus, so the lead is also said in a polite live region that stands
  // through the ceremony and holds it only while that view does. A blocked
  // PIN is said there too, its lead and its bar's sentence: its view has no
  // role of its own, and the focus its foot takes names only the button
  // (APP.md §6, 2026-11-06; nothing was said before).
  const saidAloud = $derived(
    shown === "swap" && swapWords.already
      ? swapWords.lead
      : shown === "blocked"
        ? switching
          ? switchCopy.blocked
          : `${ceremonyCopy.blockedLead}. ${blockedMeansOf(switchAt)}`
        : shown === "failed" && another
          ? `${switchCopy.refusedLead}. ${codeText(c.error ?? "")}`
          : "",
  );

  // A view that replaces the one holding the focus gives the focus to its
  // first button, as the lock screen's do (APP.md §6, Lock.svelte
  // takeFocus): at No match and at a blocked PIN, the foot's Use recovery
  // key, where the switch stands there. Taken only while the focus is in
  // this dialog or on the document, which is where the leaving view's
  // field leaves it, so nothing else's focus is taken; its ring is drawn
  // only once the keyboard is used. It fell to the document before
  // (2026-11-06).
  function takeFocus(node: HTMLElement) {
    const at = document.activeElement;
    if (at && at !== document.body && !node.closest('[role="dialog"]')?.contains(at)) return;
    node.focus({ preventScroll: true, focusVisible: false } as FocusOptions);
  }

  // Use recovery key instead, pressed once per ceremony: the page cancels
  // this one and begins the act again in this same dialog, so the panel
  // starts over with it, as Start again's does.
  let switchFrom = -1;
  function recovery() {
    if (switchFrom === c.seq) return;
    switchFrom = c.seq;
    halves = NO_HALVES;
    tracked = NO_TRACK;
    onrecovery?.();
  }

  // Use another YubiKey (ruled 2026-11-07): answers the refusal's prompt,
  // once per ceremony state; the core then waits for the refused YubiKey to
  // leave, naming it, and meets the next as the enrolment meets any.
  let anotherFor = "";
  function useAnother() {
    if (!c.promptId || anotherFor === c.promptId) return;
    anotherFor = c.promptId;
    submitSecret("another", c.promptId, "");
  }

  // The replacement's confirmation (ruled 2026-10-27, R-B): each new key
  // beside the one it replaces, under the old key's name, which the new one
  // takes; the press answers the confirm prompt, once.
  const keys = $derived(c.keepCount || c.newIds?.length || 0);
  const rows = $derived(pairRows(c, store.slots));
  let confirmedFor = "";
  function confirmIt(e: SubmitEvent) {
    e.preventDefault();
    if (!c.promptId || confirmedFor === c.promptId) return;
    confirmedFor = c.promptId;
    submitSecret("confirm", c.promptId, "");
  }

  // The end's items, in the order they stand under the title (ruled
  // 2026-10-27): a replacement's receipt and what its backup did, a
  // retirement that did not land, a backup that was not saved, the next
  // step, the line after an enrolment proved with the switch.
  const ends = $derived(replaceBackupItems(c));
  let whyOpen = $state(false);
  const retire = $derived(retireBar(c));
  const backupNotSaved = $derived(backupBar(c));
  // The recovery view's note, by why a recovery key proves it (lib/rekey.ts
  // recoveryNoteOf), never by the kind alone.
  const recoveryKeys = $derived(store.slots.filter((s) => s.type === "recovery").length);

  // Start again: the page begins the act anew in this same dialog, so the
  // box stays where it is and the panel reads the new ceremony from its
  // opening wait — the halves and the form start over with it, as a fresh
  // panel's would (lib/lockscreen halvesAfter keeps a second half
  // otherwise).
  // Pressed once per failure: a second press before the new ceremony's
  // first event would ask the core for a second one.
  let againFrom = -1;
  function again() {
    if (againFrom === c.seq) return;
    againFrom = c.seq;
    halves = NO_HALVES;
    tracked = NO_TRACK;
    onagain?.();
  }

  // What the touch view says, by the step: only the words cross-fade, the
  // rings and the green stay (APP.md §6, Motion: Unlock). In a dialog the
  // vault is open already, so the derivation checks it is you.
  const touchLead = $derived(
    c.step === CeremonyStep.StepDone
      ? (doneTitleOf(c) ?? stepText(c.step).title)
      : c.step === CeremonyStep.StepDeriving
        ? derivingLead
        : stepText(c.step).title,
  );
  const touchSub = $derived(
    c.step === CeremonyStep.StepTouch || c.step === CeremonyStep.StepReleasing
      ? stepText(c.step).body
      : c.step === CeremonyStep.StepDeriving && c.error
        ? codeText(c.error)
        : "",
  );
  const touchReceipt = $derived.by(() => {
    if (c.step === CeremonyStep.StepTouch) {
      return [c.pinAsked ? lockCopy.pinAccepted : "", c.slotLabel, c.n > 1 ? ceremonyCopy.touchCount(c.n) : ""].filter(Boolean).join(" · ");
    }
    return [lockCopy.touched, c.slotLabel].filter(Boolean).join(" · ");
  });

  // Whose recovery key the cells ask for follows the act (APP.md §13): a
  // merge asks this vault's first and then, only when no key of this
  // vault opens the file, that file's own — so its refusal names no sheet
  // rather than the wrong one.
  function recoveryRefused(kind: string): string {
    switch (kind) {
      case "verify":
      case "import":
        return ceremonyCopy.recoveryRefused.file;
      case "records":
        return ceremonyCopy.recoveryRefused.records;
    }
    return ceremonyCopy.recoveryRefused.vault;
  }

  // The panel lends itself to the dialog: the wash under its body, the
  // green while the touch is on, and the foot band's buttons.
  $effect(() => {
    if (!host) return;
    host.ceremony = true;
    host.foot = foot;
    return () => {
      host.ceremony = false;
      host.green = false;
      if (host.foot === foot) host.foot = null;
    };
  });
  $effect(() => {
    if (host) host.green = isGreen;
  });
</script>

<!-- No title of its own: the dialog's names the act (ruled 2026-10-14). -->
<div class="cer-panel">
  {#if lineShown}
    <ol class="steps start" aria-label={ceremonyCopy.halvesLabel}>
      {#each ceremonyCopy.halves as label, i (i)}
        <li class={halfStates[i]} aria-current={halfStates[i] === "live" ? "step" : undefined}>
          <span class="disc">{#if halfStates[i] === "done"}<svg class="i" viewBox="5 5 10 10"><path d="m6.8 10.2 2.2 2.2 4.3-4.6" /></svg>{:else}<span class="num">{i + 1}</span>{/if}</span>{label}
        </li>
      {/each}
    </ol>
  {/if}
  <div class="views">
    {#key viewKey}
      <div class="view" class:center={shown === "touch" || shown === "done"} in:fade={xin()} out:fade={xout()}>
        {#if shown === "insert"}
          <KeyArt led={insertLed(insertStep, held.found, c)} />
          <div class="lead"><h3 class="t-section">{waitTitle}</h3>{#if waitLine}<div class="cap">{waitLine}</div>{/if}</div>
          {#if c.error && c.step === CeremonyStep.StepWaitingForKey}
            <!-- A cancelled touch still pending is a note, not a fault; the
                 Smart Card service not running is said in the attention ink
                 (APP.md §6, ruled 2026-10-17). -->
            <div class="infoline" class:att={c.error !== Code.CodeTokenPending}><svg class="i"><use href={c.error === Code.CodeTokenPending ? "#i-info" : "#i-warn"} /></svg><span>{codeText(c.error)}</span></div>
          {/if}
          <!-- No YubiKey of this vault at hand: the switch, the view's last
               thing. Two YubiKeys in, or one being read, it is not drawn:
               the core carries on by itself (recoverySwitchAt). -->
          {#if switchAt === "under"}{@render switchButton()}{/if}
        {:else if shown === "swap"}
          <!-- The YubiKey that proved it is you comes out first, so the same
               one is not added twice (keys.go enrollToken); or a YubiKey
               that already unlocks this vault, inserted as the new one, is
               waited out with nothing asked of it (ruled 2026-11-06, R5;
               lib/rekey swapWordsOf). Cancel alone in the foot. -->
          <KeyArt led="found" />
          <div class="lead"><h3 class="t-section">{swapWords.lead}</h3><div class="cap">{swapWords.line}</div></div>
        {:else if shown === "edge"}
          <KeyArt led={c.step === CeremonyStep.StepNoMatch ? "off" : "found"} />
          <div class="lead">
            <h3 class="t-section">{stepText(c.step).title}</h3>
            <!-- No match names the button the foot then has where the switch
                 is offered, as the lock screen's line does; elsewhere the
                 line says what can be done instead of naming one. -->
            <div class="cap">{c.step === CeremonyStep.StepNoMatch && !switchOn ? ceremonyCopy.noMatchWithoutRecovery : stepText(c.step).body}</div>
          </div>
        {:else if shown === "secret"}
          <!-- With no step line naming it, the PIN's step heads with its own
               instruction, as the waits and the touch do (APP.md §6). -->
          {#if pinLeads(c.kind, form.shows)}
            <!-- In an enrolment's second half the lead names the new
                 YubiKey, its chip the new one's label (ruled 2026-11-06). -->
            <!-- While Enfold is about to make its own key on this YubiKey,
                 one line under the lead says the key stays there (the
                 owner's ruling 4 of 2026-12-07, FORMAT Revision 3: a dated
                 exception to 2026-10-17's PIN step, which had no line of
                 its own; lib/lockscreen madeKeyShown). Never for a key
                 Enfold adopts, nor for a PIN asked after the key exists. -->
            <div class="lead"><h3 class="t-section">{second ? ceremonyCopy.pinNew : lockCopy.pinLead}</h3>{#if madeKey}<div class="cap">{lockCopy.madeKey}</div>{/if}</div>
          {:else if typedProofLeads({ way, shows: form.shows, choose: c.choose, second })}
            <!-- A typed proof heads as the YubiKey's wait does: what to type,
                 and why (APP.md §13, ruled 2026-10-17); the switch's says
                 whose password, and what becomes of it by the choice. -->
            {#if switching}
              <div class="lead"><h3 class="t-section">{switchCopy.proveLead}</h3><div class="cap">{c.keepPassword ? switchCopy.proveSame : switchCopy.proveNew}</div></div>
            {:else}
              <div class="lead"><h3 class="t-section">{ceremonyCopy.typeProve}</h3><div class="cap">{ceremonyCopy.typeProveLine(c.kind === "enroll")}</div></div>
            {/if}
          {:else if switching && c.choose && form.shows === "password"}
            <!-- The switch's new password, the second half's first view,
                 before the card: nothing typed can fail after a key is made
                 on the YubiKey. -->
            <div class="lead"><h3 class="t-section">{switchCopy.chooseLead}</h3></div>
          {/if}
          {#if c.slotLabel && c.step !== CeremonyStep.StepManagementKey && form.shows !== "password"}<span class="slotchip"><svg class="i"><use href="#i-yubi" /></svg>{c.slotLabel}</span>{/if}
          {#if c.promptId && form.shows !== "none"}
            {#if (form.shows === "pin" || form.shows === "both") && lastTry(c)}
              <!-- The last try, before it is typed: the consequence, and
                   where the switch is offered the way out, its small
                   standard button inside the bar as on the lock screen
                   (ruled 2026-11-06, R2); elsewhere no recovery key is
                   named. -->
              <div class="bar attention">
                <svg class="i"><use href="#i-warn" /></svg>
                <span class="grow"><strong>{lockCopy.lastTryHead}</strong> {switchAt === "bar" ? ceremonyCopy.lastTryWayOut : ceremonyCopy.lastTryHere}</span>
                {#if switchAt === "bar"}<button type="button" class="btn sm" onclick={recovery}>{lockCopy.useRecoveryKey}</button>{/if}
              </div>
            {/if}
            <SecretInput
              kind={form.shows === "pin" ? "pin" : "password"}
              promptId={form.promptId}
              send={form.send === "password"}
              pin={form.shows === "both" ? { label: ceremonyCopy.pin, hint: retriesText(c), hintTone: retriesTone(c), error: form.pinError ? ceremonyCopy.wrongPin : "" } : null}
              label={secretLabel}
              hint={form.shows === "pin" ? retriesText(c) : ""}
              hintTone={form.shows === "pin" ? retriesTone(c) : ""}
              note={secretNote}
              choose={form.shows === "password" && c.choose}
              error={secretError}
              reserve
              {formId}
            />
          {:else if c.promptId && c.step === CeremonyStep.StepManagementKey}
            <SecretInput kind="mgmtkey" promptId={c.promptId} label={ceremonyCopy.managementKeyField} note={stepText(c.step).body} reserve {formId} />
          {/if}
          <!-- The switch under the PIN's form, after a wrong PIN too, and
               under the vault's password asked alone after a wrong one
               (ruled 2026-11-06, R9); on the last try the bar above
               carries it instead. -->
          {#if switchAt === "under"}{@render switchButton()}{/if}
        {:else if shown === "recovery"}
          <RecoveryInput
            promptId={c.promptId ?? ""}
            note={recoveryNoteOf(c, store.lastAct, recoveryKeys, provers.length)}
            error={c.error === "vault.auth" ? recoveryRefused(c.kind) : ""}
            {formId}
          />
        {:else if shown === "touch"}
          <!-- The touch on the dialog's green: the rings, the hero lead, its
               line and the receipt, as on the lock screen; the derivation
               and Done hold the rings still and cross-fade the words. -->
          <div class="rings" class:live={c.step === CeremonyStep.StepTouch} class:still={c.step === CeremonyStep.StepDeriving || c.step === CeremonyStep.StepReleasing} class:done={c.step === CeremonyStep.StepDone} aria-hidden="true">
            <span></span><span></span><span></span>
            {#if c.step === CeremonyStep.StepDone}
              <div class="core pop"><svg viewBox="0 0 20 20"><path d="m5.6 10.3 2.9 2.9 5.9-6.2" /></svg></div>
            {:else}
              <div class="core"><svg viewBox="0 0 20 20"><use href="#i-touchdot" /></svg></div>
            {/if}
          </div>
          <div class="xf">{#key touchLead}<h3 class="touch-lead" in:fade={xin()} out:fade={xout()}>{touchLead}</h3>{/key}</div>
          <div class="xf">{#key touchSub}<div class="touch-sub" in:fade={xin()} out:fade={xout()}>{touchSub}</div>{/key}</div>
          <div class="xf">
            {#key touchReceipt}
              <div class="touch-slot" in:fade={xin()} out:fade={xout()}><svg class="i"><use href="#i-yubi" /></svg>{touchReceipt}</div>
            {/key}
          </div>
        {:else if shown === "opening"}
          <!-- A derivation with no touch behind it is drawn on the neutral
               panel: a typed proof's, or the key made on the new YubiKey
               before its touch. -->
          <div class="lead">
            <h3 class="t-section">{c.step === CeremonyStep.StepDeriving ? derivingLead : stepText(c.step).title}</h3>
            {#if c.step === CeremonyStep.StepDeriving ? !!c.error : !!stepText(c.step).body}<div class="cap">{c.step === CeremonyStep.StepDeriving ? codeText(c.error ?? "") : stepText(c.step).body}</div>{/if}
          </div>
        {:else if shown === "confirm"}
          <!-- The replacement's one confirmation: the pairing and where each
               sheet goes stand to the last check, then what the press does.
               The foot's submit names this form. -->
          <form id={formId} class="confirm" novalidate onsubmit={confirmIt}>
            <div class="lead"><h3 class="t-section">{replaceCopy.ready}</h3></div>
            <dl class="kv">
              {#each rows as r, i (i)}<dt>{r.label}</dt><dd>{r.text}</dd>{/each}
            </dl>
            <p class="t-quiet">{keys === 1 ? replaceCopy.readyLineOne : replaceCopy.readyLine}</p>
          </form>
        {:else if shown === "done"}
          <div class="donedisc pop" aria-hidden="true"><svg viewBox="0 0 20 20"><path d="m5.6 10.3 2.9 2.9 5.9-6.2" /></svg></div>
          <div class="lead"><h3 class="t-section">{doneTitleOf(c) ?? stepText(c.step).title}</h3></div>
          {#if more}
            <!-- What the end carries, under the title at the view's width and
                 read from the left, each only when it applies. -->
            <div class="ends">
              {#if c.kind === "replace" && rows.length}
                <dl class="kv">
                  {#each rows as r, i (i)}<dt>{r.label}</dt><dd>{r.text}</dd>{/each}
                </dl>
              {/if}
              <!-- The plain-words ruling (2026-11-29): at most one bar, each
                   with its button — Export backup… where the backup was not
                   saved or no backup holds the new keys, Why? where the
                   clearing did not finish, the held acts behind it — then a
                   note, then the Next line, whose command is the foot's
                   accent. -->
              {#each ends as item, i (i)}
                {#if item.tone === "attention"}
                  {@render endBar(item.exports ? "#i-backup" : "#i-warn", item.text, item.exports)}
                {:else}
                  <p>{item.text}</p>
                {/if}
              {/each}
              {#if retire}
                <div class="bar attention">
                  <svg class="i"><use href="#i-warn" /></svg>
                  <span class="grow">{retire.text}</span>
                  <button type="button" class="btn link" onclick={() => (whyOpen = true)}>{technicalCopy.why}</button>
                </div>
                {#if retire.backupWaits}<p>{ceremonyCopy.backupWaits}</p>{/if}
              {/if}
              {#if backupNotSaved}{@render endBar("#i-backup", backupNotSaved, true)}{/if}
              {#if follow}<p>{follow.text}</p>{/if}
              {#if nextLine}<p>{ceremonyCopy.afterRecoveryProof}</p>{/if}
            </div>
          {/if}
        {:else if shown === "failed" && switching && (another || keptAfterCancel(c))}
          <!-- The switch's YubiKey refused in a way another could pass, its
               reason on the danger bar and Use another YubiKey in the foot;
               or the switch cancelled after a key was made on the YubiKey,
               an end the user chose, so no bar. Each says what still opens
               the vault, and that the key made stays on the card. -->
          {#if another}
            {#if c.slotLabel}<span class="slotchip"><svg class="i"><use href="#i-yubi" /></svg>{c.slotLabel}</span>{/if}
            <div class="lead"><h3 class="t-section">{switchCopy.refusedLead}</h3></div>
            <div class="bar danger"><svg class="i"><use href="#i-error" /></svg><span>{codeText(c.error ?? "")}</span></div>
          {:else}
            <div class="lead"><h3 class="t-section">{switchCopy.cancelledLead}</h3></div>
          {/if}
          <p class="t-quiet">{switchCopy.nothingChanged}</p>
          {#if c.generated}<p class="t-quiet">{switchCopy.keyLeft}</p>{/if}
        {:else if shown === "failed"}
          {#if c.error === "token.touch"}
            <!-- Where it happened and in neutral ink: the YubiKey stopped
                 waiting, nothing refused anything (ruled 2026-10-17). -->
            <svg class="i restlock" viewBox="0 0 20 20" aria-hidden="true"><use href="#i-touchdot" /></svg>
            <div class="lead"><h3 class="t-section">{lockCopy.stoppedWaiting}</h3><div class="cap">{lockCopy.stoppedLine}</div></div>
            <!-- The switch makes its key before the touch, so a timeout
                 there still says what opens the vault and that the key made
                 stays on the YubiKey (judge U3; lib/rekey.ts failedNotes). -->
            {#if switching}{#each failedNotes(c) as note, i (i)}<p class="t-quiet">{note}</p>{/each}{/if}
          {:else}
            <!-- The switch's own lead only where nothing was changed: when a
                 save could not be confirmed it is not known whether the
                 YubiKey was added, so the house's lead stands (judge U3). -->
            <div class="lead"><h3 class="t-section">{switching && nothingChanged(c) ? switchCopy.failedLead : stepText(c.step).title}</h3></div>
            <div class="bar danger"><svg class="i"><use href="#i-error" /></svg><span>{codeText(c.error ?? "")}</span></div>
            <!-- That nothing was changed, for the acts whose failure before
                 the change leaves the file as it was, and what is known of
                 the keys a replacement showed (lib/rekey.ts failedNotes). -->
            {#each failedNotes(c) as note, i (i)}<p class="t-quiet">{note}</p>{/each}
          {/if}
        {:else if shown === "blocked"}
          <!-- On the PIN's step, where it arises: whose PIN, then what it
               means on a danger bar (APP.md §6, ruled 2026-10-17). Where
               the switch is offered the bar names the way out after its
               meaning, as the lock screen's Blocked view does, and the foot
               holds it, Use recovery key beside Cancel (ruled 2026-11-06,
               R8); elsewhere the meaning alone and Cancel alone. -->
          {#if c.slotLabel}<span class="slotchip"><svg class="i"><use href="#i-yubi" /></svg>{c.slotLabel}</span>{/if}
          {#if switching}
            <!-- The switch's new YubiKey, its PIN found blocked in the second
                 half (ruled 2026-11-07): the PIN's own lead, the bar's one
                 sentence saying what it means here and what still opens the
                 vault, and Use another YubiKey in the foot. -->
            <div class="lead"><h3 class="t-section">{ceremonyCopy.pinNew}</h3></div>
            <div class="bar danger"><svg class="i"><use href="#i-error" /></svg><span>{switchCopy.blocked}</span></div>
            {#if c.generated}<p class="t-quiet">{switchCopy.keyLeft}</p>{/if}
          {:else}
            <div class="lead"><h3 class="t-section">{ceremonyCopy.blockedLead}</h3></div>
            <div class="bar danger"><svg class="i"><use href="#i-error" /></svg><span>{blockedMeansOf(switchAt)}</span></div>
          {/if}
        {:else if c.step !== CeremonyStep.StepWaitingForKey}
          <!-- A step that asks nothing here (the records found, a recovery
               key being shown). The opening wait of a typed proof draws
               nothing for the instant before its prompt. -->
          <div class="lead">
            <h3 class="t-section">{stepText(c.step).title}</h3>
            {#if stepText(c.step).body}<div class="cap">{stepText(c.step).body}</div>{/if}
          </div>
        {/if}
      </div>
    {/key}
  </div>
  <p class="said-aloud" aria-live="polite">{saidAloud}</p>
</div>

<!-- An end's bar with Export backup… as its button where it has one (the
     plain-words ruling, 2026-11-29): the press closes this dialog and
     begins the export, as a next step's button does. -->
{#snippet endBar(icon: string, text: string, exports?: boolean)}
  <div class="bar attention">
    <svg class="i"><use href={icon} /></svg>
    <span class="grow">{text}</span>
    {#if exports && onexport}<button type="button" class="btn sm" onclick={onexport}>{commandCopy.exportBackup}</button>{/if}
  </div>
{/snippet}

{#if whyOpen && retire}
  <!-- Why changes wait: the code's own line and the acts held meanwhile,
       behind the bar's Why? as the Tampered bar's is (TamperedBar). Close
       is its one action, so the backdrop closes it too. -->
  <Dialog title={ceremonyCopy.retireWhyTitle} onclose={() => (whyOpen = false)} dismissable>
    <p>{retire.why}</p>
    {#snippet actions()}
      <button type="button" class="btn accent" onclick={() => (whyOpen = false)}>{dialogCopy.close}</button>
    {/snippet}
  </Dialog>
{/if}

<!-- Use recovery key instead (ruled 2026-11-06, R3): a standard button, the
     supporting one beside the foot's accent, start-aligned under what it
     follows, with the glyph the Vault page's recovery-key row wears; the
     same on the wait and on the PIN's form. -->
{#snippet switchButton()}
  <button type="button" class="btn start switch" onclick={recovery}><svg class="i"><use href="#i-recovery" /></svg>{lockCopy.useRecoveryInstead}</button>
{/snippet}

<!-- The foot band's buttons follow the step (APP.md §6, Controls; ruled
     2026-10-17): the act first and the way out after it, as every dialog's.
     Continue submits the view's form by its id, so Enter in a field still
     presses it; Cancel ends the ceremony as Escape does, and once it is
     over closes the dialog, nothing having changed. -->
{#snippet foot()}
  {#each buttons as b (b)}
    {#if b === "continue"}
      <!-- At the replacement's confirmation the submit names what it does. -->
      <button type="submit" class="btn accent" form={formId}>{shown === "confirm" ? primaryOf("replace", true, false, keys) : lockCopy.continue}</button>
    {:else if b === "recovery"}
      <button type="button" class="btn accent" onclick={recovery} use:takeFocus>{lockCopy.useRecoveryKey}</button>
    {:else if b === "another"}
      <button type="button" class="btn accent" onclick={useAnother} use:takeFocus>{switchCopy.another}</button>
    {:else if b === "again"}
      <button type="button" class="btn accent" onclick={again}>{lockCopy.startAgain}</button>
    {:else if b === "close" && follow && shown === "done"}
      <!-- The Next line's command is the end's accent, Close beside it
           (the plain-words ruling, 2026-11-29): one accent on the view. -->
      <button type="button" class="btn accent" onclick={follow.onpress}>{follow.label}</button>
      <button type="button" class="btn" onclick={onclose}>{dialogCopy.close}</button>
    {:else if b === "close"}
      <button type="button" class="btn accent" onclick={onclose}>{dialogCopy.close}</button>
    {:else}
      <button type="button" class="btn" onclick={() => (over ? onclose() : void Vault.CancelUnlock())}>{dialogCopy.cancel}</button>
    {/if}
  {/each}
{/snippet}

<style>
  /* One height for every step, the tallest's, so the box never jumps as
     the steps swap (APP.md §13, ruled 2026-10-17). The tallest is the
     PIN's last try in an enrolment's proof: the line (16 and its 16
     below), the lead, the slot chip, the last try's bar, whose small Use
     recovery key narrows its sentence to three lines, and the PIN and
     the vault's password with their reserved lines, 373.6 px in Edge
     (2026-11-06), to the 4 px grid 376; the dialog is then 539 px at
     every step. It was 356 (354 measured, 2026-10-17) before the bar
     carried the switch (ruled 2026-11-06), so it rose by 20. The PIN's
     form with the switch under it (332), the touch's 240, the recovery
     key's cells and a chosen password's two fields (228), a blocked PIN's
     view with the way out on its bar (162) and the vault's password asked
     alone with the switch under it (164; both 2026-11-06) stand inside
     it. The views share one cell, so the old one leaves where the
     new one arrives. */
  .cer-panel { --ceremony-h: 376px; min-height: var(--ceremony-h); display: flex; flex-direction: column; }
  .views { flex: 1; display: grid; min-width: 0; }
  .view { grid-area: 1 / 1; display: flex; flex-direction: column; gap: var(--s3); min-width: 0; }
  /* The touch, and the end on the neutral panel, stand in the middle, as
     on the lock screen. */
  .view.center { align-items: center; justify-content: center; text-align: center; }
  /* The line reads from the left, under the dialog's title. */
  .steps.start { justify-content: flex-start; margin: 0 0 var(--s4); }
  /* The dialog's rings are the stylesheet's 132 px; the view's gap spaces
     them from the lead. */
  .view .rings { margin-bottom: 0; }
  .view .touch-lead { margin: 0; }
  .view .touch-sub { min-height: 20px; }
  .view .touch-slot { padding-top: 0; }
  /* The switch stands at the view's start, its last thing, one --s4 under
     what precedes it where the views' own gap is --s3 (ruled 2026-11-06). */
  .view .start { align-self: flex-start; }
  .view .switch { margin-top: calc(var(--s4) - var(--s3)); }
  /* The live region that says the already-unlocks wait's lead: heard, not
     seen, and never in the layout. */
  .said-aloud { position: absolute; width: 1px; height: 1px; margin: 0; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  /* The confirmation is the view's own column. */
  .confirm { display: contents; }
  /* An end's items: under the centred check and title, at the view's
     full width and read from the left, 12 apart (APP.md §6). */
  .ends { align-self: stretch; display: flex; flex-direction: column; gap: var(--s3); text-align: left; }
</style>
