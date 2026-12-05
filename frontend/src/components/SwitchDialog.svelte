<script lang="ts">
  // Switch to a YubiKey…'s form (APP.md §13; ruled 2026-11-07, the study's
  // U1 under the owner's rulings): everything is said before anything is
  // asked, and nothing is asked here that the ceremony asks — no password is
  // typed in this form (a secret is a prompt's, never a bound call's
  // argument, APP.md §1). It opens from the password's card, or from Add an
  // unlock method… with a YubiKey chosen on a password vault, the name typed
  // there carried over.
  //
  // In the order it is read (the plain-words ruling, 2026-11-29): what
  // changes, and what earlier copies and the replaced vault files still
  // open with; the one attention bar — a lost YubiKey leaves only a
  // recovery key — with the tick inside it that gates the primary, unticked
  // every time the form opens (the one mistake that costs access), and its
  // way out as the tick's hint; the YubiKey's name; which password goes on
  // with it, the same words by default; Turn on…'s question, re-keying by
  // default, with the shared 'i'; the Next line. How this works went with
  // the ruling (docs/ keeps the mechanism). No backup is offered (the owner,
  // 2026-11-07). The password always goes on: a user who wants the YubiKey
  // alone turns it off afterwards with Turn off…, the deliberate act for it.
  // Its height does not change with the answers, so it stays centred
  // (APP.md §6, Dialogs stay put); where the window is too short, its body
  // scrolls under a fixed foot, as every dialog's does (Dialog.svelte).
  import type { Answer } from "../lib/rekey";
  import { cautiousLineOf, questionOf, switchPrimary } from "../lib/rekey";
  import { dialogCopy, switchCopy } from "../lib/strings";
  import { fieldMenu } from "../lib/fieldmenu";
  import Dialog from "./Dialog.svelte";
  import RekeyQuestion from "./RekeyQuestion.svelte";

  interface Props {
    // label: the name carried over from Add an unlock method…, else empty.
    label?: string;
    // recoveryKeys: the vault's, for the singular; retired: the replaced
    // vault files Enfold's folder keeps (VaultStatus.RetiredCopies).
    recoveryKeys: number;
    retired: number;
    onclose: () => void;
    // onstart begins the act with what the form chose (KeysPage startSwitch).
    onstart: (o: { label: string; keep: boolean; rekey: boolean }) => void;
  }
  let { label = "", recoveryKeys, retired, onclose, onstart }: Props = $props();

  // Unticked each time the form opens: the component is mounted per open.
  let known = $state(false);
  let name = $state("");
  let password = $state<"same" | "new">("same");
  let answer = $state<Answer>("rekey");
  // The name carried over, taken once as the form opens.
  $effect.pre(() => {
    name = label;
  });

  const q = questionOf("on");
  const n = $derived(recoveryKeys);
  const primary = $derived(switchPrimary(answer === "rekey"));
  // The cautious answer's line by the password's answer and the recovery
  // keys: the same words keep the password to change, a new one leaves the
  // recovery keys alone to replace.
  const line = $derived(cautiousLineOf({ act: "toToken", passwordOn: true, recoveryLeft: n, keepPassword: password === "same" }));
  const group = $props.id();

  // The form's own focus: on the checked answer of the password's question,
  // the first decision after the bar (the study's U1), rather than on the
  // optional name, which Dialog would pick as the form's first field. Taken
  // after Dialog's own, once, as the box opens.
  function first(node: HTMLInputElement) {
    const t = setTimeout(() => {
      if (node.checked && node.isConnected) node.focus();
    }, 0);
    return { destroy: () => clearTimeout(t) };
  }

  // Enter in the name field submits the form: the tick is asked again, so
  // that nothing begins without it.
  function go() {
    if (!known) return;
    onclose();
    onstart({ label: name.trim(), keep: password === "same", rekey: answer === "rekey" });
  }
</script>

<Dialog title={switchCopy.title} medium {onclose} onsubmit={go}>
  <!-- The body (the plain-words ruling, 2026-11-29): what changes, and the
       copies that still open with the password alone, the replaced copies
       in Enfold's folder counted with their way out. -->
  <p>{switchCopy.formBody(retired)}</p>
  <!-- The one bar: attention, a weaker guarantee rather than a failure
       (APP.md §6, Notices). Its tick is the user's word that a recovery
       key can be found, and gates the primary; the hint under it is the
       way out, open (rule 2). -->
  <div class="bar attention sw-bar">
    <svg class="i" aria-hidden="true"><use href="#i-warn" /></svg>
    <div class="grow sw-said">
      <strong>{switchCopy.formLost}</strong>
      <label class="check"><input type="checkbox" bind:checked={known} />{switchCopy.formTick}</label>
      <span class="t-quiet sw-cap">{switchCopy.formTickHint}</span>
    </div>
  </div>
  <div class="field">
    <div class="field-top"><label for="sw-label">{dialogCopy.addUnlockMethod.nameKey}</label><span class="hint">{dialogCopy.addUnlockMethod.optional}</span></div>
    <input id="sw-label" class="input" bind:value={name} maxlength="120" placeholder={dialogCopy.addUnlockMethod.keyPlaceholder} use:fieldMenu />
  </div>
  <!-- Which password goes on with the YubiKey: drawn as the house's
       question is (RekeyQuestion), with no second lines (rule 9: every
       option has one or none does, and the Next line below says what each
       asks for). -->
  <fieldset class="field sw-choices" data-question>
    <legend class="lbl">{switchCopy.formLegend}</legend>
    <label class="check"><input type="radio" name={group} value="same" bind:group={password} use:first />{switchCopy.formSame}</label>
    <label class="check"><input type="radio" name={group} value="new" bind:group={password} />{switchCopy.formFresh}</label>
  </fieldset>
  <!-- Turn on…'s question, the cautious answer carrying the follow-up the
       end will name (rule 3; lib/rekey.ts cautiousLineOf), re-keying's limit
       behind the legend's 'i', the form's only one. -->
  <RekeyQuestion legend={q.legend} rekey={q.rekey} keep={q.keep} {line} info={{ name: dialogCopy.rekeyInfoName, text: dialogCopy.rekeyInfo }} bind:answer />
  <!-- The next step, open (rule 6), by the password's answer. -->
  <p class="sw-next">{password === "same" ? switchCopy.formNextSame : switchCopy.formNextFresh}</p>
  {#snippet actions()}
    <!-- The accent: the switch strengthens the vault. Greyed until the
         tick is given, the way as its title (rule 8). -->
    <button type="submit" class="btn accent" disabled={!known} title={known ? undefined : switchCopy.formTickFirst}>{primary}</button>
    <button type="button" class="btn" onclick={onclose}>{dialogCopy.cancel}</button>
  {/snippet}
</Dialog>

<style>
  /* The bar's sentence, its tick and the tick's hint stand in one column,
     4 apart, as a tick and its hint stand on every form: the
     bar's words first, the tick under them as the thing to do, the hint
     under the tick as its way out. 4 rather than 8 keeps the form inside a
     1086 x 694 window with no scrollbar (the plain-words build,
     2026-12-04). */
  .sw-said { display: flex; flex-direction: column; gap: var(--s1); min-width: 0; }
  /* The Next line keeps the room of its longer answer (two lines at the
     box's 472 px measure), so the box does not move when the password's
     answer changes it (APP.md §6, Dialogs stay put). */
  .sw-next { min-height: 40px; }
  .sw-bar .check { align-items: flex-start; }
  .sw-bar .check input { margin-top: 3px; flex: none; }
  /* The caption lines up under the tick's words, past the box. */
  .sw-cap { padding-left: calc(20px + var(--s2)); }
  /* The password's question, as RekeyQuestion draws the house's (its
     rules are scoped there, so the same three here). */
  .sw-choices { border: 0; margin: 0; padding: 0; min-width: 0; }
  .sw-choices .lbl { font: var(--t-strong); color: var(--ink); padding: 0 0 var(--s2); }
</style>
