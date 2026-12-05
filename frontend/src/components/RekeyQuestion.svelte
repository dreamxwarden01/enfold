<script lang="ts">
  // The question a dialog asks before an act that may re-key the vault: a
  // removal, a password change, turning the password on (DESIGN §5; ruled
  // 2026-10-27). It asks the fact the user can answer, never the technical
  // choice, and the answer that re-keys stands first and pre-selected, so a
  // user who reads one line reads the one that re-keys. Each answer has a
  // second line that says what it does, always drawn, so the dialog keeps
  // its height whichever is chosen (APP.md §6, Type and spacing: an
  // option's label is the ink, its description the second ink).
  //
  // The plain-words ruling (2026-11-29, rule 3): the cautious answer's
  // second line carries the follow-up the end will name, per state
  // (lib/rekey.ts cautiousLineOf, given as `line`); the other's is "The
  // vault keeps its key.". Re-keying's limit is behind the legend's 'i'
  // (`info`), never on an option.
  //
  // A fieldset with its legend as the field label, marked data-question:
  // Dialog opens a form on its checked answer (Dialog.svelte's focus), so
  // a screen reader reads the question first, and Enter on it still
  // presses the form's submit. The group is named by the legend's words
  // alone (aria-labelledby), so the 'i', which stands after the legend in
  // the DOM and on its line by CSS, is not said again at every radio, and
  // Tab reaches it after the group's name and before the first answer.
  import type { Answer } from "../lib/rekey";
  import { dialogCopy } from "../lib/strings";
  import InfoTip from "./InfoTip.svelte";

  interface Props {
    legend: string;
    // rekey: the re-keying answer's words; keep: the other's.
    rekey: string;
    keep: string;
    answer: Answer;
    // line: the cautious answer's second line (cautiousLineOf).
    line: string;
    // info: the legend's 'i', its name and its paragraph (strings.ts).
    info?: { name: string; text: string };
  }
  let { legend, rekey, keep, answer = $bindable(), line, info }: Props = $props();

  // One name per question, so two dialogs' radios never join one group.
  const name = $props.id();
</script>

<fieldset class="field choices" class:with-i={!!info} data-question aria-labelledby="{name}-legend">
  <legend class="lbl"><span id="{name}-legend">{legend}</span></legend>
  {#if info}<InfoTip name={info.name} text={info.text} />{/if}
  <label class="check">
    <input type="radio" {name} value="rekey" bind:group={answer} />
    <span class="two"><span>{rekey}</span><small>{line}</small></span>
  </label>
  <label class="check">
    <input type="radio" {name} value="keep" bind:group={answer} />
    <span class="two"><span>{keep}</span><small>{dialogCopy.rekeyQuestion.keeps}</small></span>
  </label>
</fieldset>

<style>
  /* A fieldset that is a .field (APP.md §6, Type and spacing), as the
     extract dialog's: the options stand 8 apart, and the legend — which
     sits outside the column's gap — is a field label, strong, 8 above the
     first of them. */
  .choices { border: 0; margin: 0; padding: 0; min-width: 0; }
  .choices .lbl { font: var(--t-strong); color: var(--ink); padding: 0 0 var(--s2); }
  /* With its 'i' (the plain-words ruling, 2026-11-29): the legend floats,
     so it is an item of the fieldset's own box and not the rendered
     legend, and the column becomes rows that wrap: the legend and its 'i'
     on the first, each answer on a row of its own, 8 apart as before. */
  .choices.with-i { flex-direction: row; flex-wrap: wrap; column-gap: 0; row-gap: var(--s2); }
  .choices.with-i .lbl { float: left; padding: 0; }
  .choices.with-i .check { flex: 1 0 100%; }
  /* Each answer is two lines, its words in the ink and what it does under
     them in caption: the radio stands on the first line, as a greyed
     radio's does in the extract dialog. */
  .check { align-items: flex-start; }
  .check input { margin-top: 3px; flex: none; }
  .two { display: flex; flex-direction: column; min-width: 0; }
  .two small { font: var(--t-cap); color: var(--ink-2); }
</style>
