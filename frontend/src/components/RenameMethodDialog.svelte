<script lang="ts">
  // An unlock method's Rename… (ruled 2026-11-29; APP.md §6, the Vault
  // page): the house's small rename form, for a YubiKey's card and a
  // recovery key's. The field opens holding the name the method has, all of
  // it selected, bounded as every label is (keystore.CheckLabel: 120
  // characters). An empty name is the default, here as at Add: the
  // placeholder says what it gives, and Restore default empties the field.
  // Rename is greyed while the name would not change (lib/rekey.ts
  // renameGreyed). The press closes the form and the page begins the act,
  // which proves it is you as every act on the page does: the label is
  // inside the record's authenticated wrap, so a new one is that record
  // wrapped again (keystore RenameSlot).
  import type { SlotView } from "../lib/api";
  import { dialogCopy } from "../lib/strings";
  import { renameAsked, renameGreyed, renamePlaceholder } from "../lib/rekey";
  import { fieldMenu } from "../lib/fieldmenu";
  import Dialog from "./Dialog.svelte";

  interface Props {
    // card: the unlock method whose Rename… was pressed.
    card: SlotView;
    onclose: () => void;
    // onrename: the name to send, trimmed; empty for the default.
    onrename: (label: string) => void;
  }
  let { card, onclose, onrename }: Props = $props();

  // svelte-ignore state_referenced_locally
  let value = $state(card.label);
  let field = $state<HTMLInputElement>();
  const greyed = $derived(renameGreyed(value, card));

  function submit() {
    if (greyed) return;
    onrename(renameAsked(value));
  }

  // Restore default empties the field and gives it the focus back, so the
  // placeholder is read where the name stood.
  function restore() {
    value = "";
    field?.focus();
  }
</script>

<Dialog title={dialogCopy.renameMethod.title(card.label)} names={[card.label]} {onclose} onsubmit={submit} select={(v) => [0, v.length]}>
  <div class="field">
    <div class="field-top"><label for="rm-name">{dialogCopy.renameMethod.name}</label></div>
    <div class="rm-row">
      <input id="rm-name" class="input" bind:this={field} bind:value maxlength="120" placeholder={renamePlaceholder(card.type)} use:fieldMenu />
      <button type="button" class="btn sm" disabled={value === ""} onclick={restore}>{dialogCopy.renameMethod.restore}</button>
    </div>
  </div>
  {#snippet actions()}
    <button type="submit" class="btn accent" disabled={greyed}>{dialogCopy.renameMethod.primary}</button>
    <button type="button" class="btn" onclick={onclose}>{dialogCopy.cancel}</button>
  {/snippet}
</Dialog>
