<script lang="ts">
  // The backup an act takes after its change (APP.md §13; ruled 2026-10-27:
  // written after the change and its retirement, at the new key), one block
  // for every dialog that may re-key: the tick, and under it the last
  // backup as a fact — or, where no recovery key would remain, the line
  // that says why there is none, since a backup holds the recovery keys
  // alone (FORMAT R28). It asks and never refuses: nothing is gated on the
  // date, which is local and unauthenticated (APP.md §13).
  //
  // The plain-words ruling (2026-11-29): the tick and its hint are one
  // field group; why a backup taken afterwards helps is behind the tick's
  // 'i' (dialogCopy.backupInfo), standing after the label in the DOM, so a
  // press on it never toggles the box, and on its line by CSS. The
  // replacement's tick has no 'i': its body has one, and the ruling gives
  // that dialog no second. The reasons by act and answer under a Last
  // backup fact went with the ruling.
  //
  // The decisions are lib/rekey.ts's. The tick opens unticked, in every act
  // and on every answer (backupTicked; the owner, 2026-11-07: ticked by
  // default it added confusion and copies of the key material), and is the
  // user's from then on: the answer no longer moves it, so a tick given
  // stands. Where no backup can be made it is cleared, the line that says
  // why standing in its place.
  import { untrack } from "svelte";
  import type { Act } from "../lib/rekey";
  import { backupOwed, backupPossible, backupTicked } from "../lib/rekey";
  import { store } from "../lib/state.svelte";
  import { dialogCopy, sinceText } from "../lib/strings";
  import InfoTip from "./InfoTip.svelte";

  interface Props {
    act: Act;
    // rekey: the answer (true for a re-key and a replacement).
    rekey: boolean;
    // removing: the type of the unlock method a removal takes away.
    removing?: string;
    // recoveryKeys: the vault's recovery keys when the dialog knows them
    // better than the page's last read (a replacement opened from an end's
    // button reads that end's committed facts).
    recoveryKeys?: number;
    ticked: boolean;
  }
  let { act, rekey, removing, recoveryKeys, ticked = $bindable() }: Props = $props();

  const recovery = $derived(recoveryKeys ?? store.slots.filter((s) => s.type === "recovery").length);
  const owed = $derived(
    backupOwed({ lastExportAt: store.lastExportAt, nowMs: store.now, vaultRekeyed: !!store.backup?.vaultRekeyed, keysReplaced: !!store.backup?.keysReplaced }),
  );
  const possible = $derived(backupPossible({ recoveryKeys: recovery, removing }));
  const hint = $derived(store.lastExportAt ? dialogCopy.backupAfter.last(sinceText(store.lastExportAt, store.now)) : dialogCopy.backupAfter.lastNone);

  // Set once as the dialog opens, and again only if a backup stops being
  // possible while it stands.
  let opened = false;
  $effect.pre(() => {
    const can = possible;
    untrack(() => {
      if (!opened || !can) ticked = can && backupTicked({ owed, act, rekey, removing });
      opened = true;
    });
  });
</script>

{#if possible}
  <div class="backup-tick">
    <div class="tick-line">
      <label class="check"><input type="checkbox" bind:checked={ticked} />{dialogCopy.backupAfter.tick}</label>
      {#if act !== "replace"}<InfoTip name={dialogCopy.backupInfoName} text={dialogCopy.backupInfo} />{/if}
    </div>
    <p class="hint">{hint}</p>
  </div>
{:else}
  <p>{dialogCopy.backupAfter.none}</p>
{/if}

<style>
  /* The tick and its hint read as one: the hint 4 under the tick, its
     words lined up past the box (20 px and the label's 8 px gap), in the
     caption type and the second ink. */
  .backup-tick { display: flex; flex-direction: column; gap: var(--s1); min-width: 0; }
  /* The label keeps its own width, so the 'i' stands 4 px after its last
     word on the label's 20 px line. */
  .tick-line { display: flex; align-items: flex-start; min-width: 0; }
  .tick-line .check { min-width: 0; }
  .hint { margin: 0; padding-left: calc(20px + var(--s2)); font: var(--t-cap); color: var(--ink-2); }
</style>
