<script lang="ts">
  // Replacing the vault with a copy, or restoring one at first run (APP.md
  // §2.1, §6; the two titles ruled 2026-10-17): pick the file, see what it
  // is and what will happen, confirm a replacement by name, then the
  // ceremony proves the file on the lock screen. The secret that proves it
  // — the recovery key, a password, a PIN — is never a field here; a
  // backup's new password is (FirstWayIn), typed twice and sent by the
  // page at the ceremony's Choose prompt, after the recovery key (APP.md
  // §6, ruled 2026-10-17) — never an argument of the bound call.
  import { Shell, Vault, VaultState, errorOf } from "../lib/api";
  import type { FileInfo } from "../lib/api";
  import { store } from "../lib/state.svelte";
  import { ceremonyCopy, codeText, dialogCopy, firstMethodCopy, importCopy, lockCopy, vaultCopy } from "../lib/strings";
  import { date, dateTime, leaf } from "../lib/format";
  import { fieldMenu } from "../lib/fieldmenu";
  import Dialog, { named } from "./Dialog.svelte";
  import FirstWayIn from "./FirstWayIn.svelte";
  import TextField from "./TextField.svelte";

  interface Props {
    onclose: () => void;
    prefill?: string;
    // prefer: the lock screen's Find it… opens the file where it is, the
    // advanced choice already taken (APP.md §6, ruled 2026-10-17); a
    // backup is always copied in, whatever this says.
    prefer?: "copy" | "inplace";
  }
  let { onclose, prefill = "", prefer = "copy" }: Props = $props();

  const st = $derived(store.status);
  const kept = $derived(!!st && st.state !== VaultState.StateNone);
  // With a vault kept here the file replaces it; at first run it is
  // restored, there being nothing to replace.
  const title = $derived(kept ? importCopy.replaceTitle : importCopy.restoreTitle);

  let path = $state("");
  let info = $state<FileInfo | null>(null);
  let inspecting = $state(false);
  let problem = $state("");
  let name = $state("");
  let method = $state<"token" | "password" | "recovery">("password");
  // A backup's first unlock method (FirstWayIn): the cards hold it, the
  // password among it, until the import's button takes it.
  let first = $state<ReturnType<typeof FirstWayIn>>();
  let confirm = $state(false);
  let nameValid = $state(true);
  let attempt = $state(0);
  // copy: the file is copied in and proved; inplace: it becomes the vault
  // where it is (advanced), copying and retiring nothing.
  let mode = $state<"copy" | "inplace">("copy");

  const isBackup = $derived(info?.kind === "backup");
  // A backup is always copied in: in-place is a vault's choice only.
  const eff = $derived(isBackup ? "copy" : mode);
  const ways = $derived.by(() => {
    const out: Array<{ v: "token" | "password" | "recovery"; t: string }> = [];
    if (info?.hardware) out.push({ v: "token", t: dialogCopy.addUnlockMethod.token });
    if (info?.password) out.push({ v: "password", t: dialogCopy.addUnlockMethod.password });
    out.push({ v: "recovery", t: ceremonyCopy.recoveryKey });
    return out;
  });
  // A vault's unlock methods by kind, counted ("1 YubiKey, 1 recovery key").
  const methods = $derived(info ? importCopy.methodsOf(info.hardware, info.password, info.recovery) : "");
  // This vault: the file's date against the vault's (plaintext, dated and
  // not authenticated, R35).
  const age = $derived(!info || !st ? "" : info.newer ? importCopy.thisNewer : info.modifiedAt < st.modifiedAt ? importCopy.thisOlder : importCopy.thisSame);
  // The kept vault is left where it is: used in place, or kept elsewhere.
  const leftThere = $derived(eff === "inplace" || !!st?.keptElsewhere);
  // The one bar (the plain-words ruling, 2026-11-29): what the replacement
  // costs, said once, and the re-key sentence only when the file predates
  // one, worded as FileInfo.rekeyed is true (recovery keys for a backup,
  // any unlock method for a full vault). A backup of another vault holds
  // none of this vault's archives, not only the later ones.
  const bar = $derived.by(() => {
    if (!info || !st) return "";
    const name = st.displayName;
    const head = isBackup
      ? info.vaultMatches
        ? (leftThere ? importCopy.missingSinceThere : importCopy.missingSince)(date(info.modifiedAt), name)
        : (leftThere ? importCopy.noneInBackupThere : importCopy.noneInBackup)(name)
      : leftThere
        ? importCopy.leftVault(name)
        : importCopy.keptVault(name);
    const rekeyed = info.rekeyed ? (isBackup ? importCopy.predatesRekey : importCopy.predatesRekeyVault) : "";
    return rekeyed ? `${head} ${rekeyed}` : head;
  });

  async function pick() {
    const p = (await Shell.PickFiles(title, false)) ?? [];
    if (p.length) await inspect(p[0]);
  }

  async function inspect(p: string) {
    path = p;
    info = null;
    problem = "";
    confirm = false;
    mode = "copy";
    inspecting = true;
    try {
      const i = await Vault.InspectFile(p);
      info = i;
      name = i.vaultMatches && st?.displayName ? st.displayName : leaf(p).replace(/\.eks$/i, "");
      method = i.hardware ? "token" : i.password ? "password" : "recovery";
      if (prefer === "inplace" && i.kind !== "backup") mode = "inplace";
    } catch (e) {
      problem = codeText(errorOf(e).code);
    } finally {
      inspecting = false;
    }
  }

  const ready = $derived(!!info && (!kept || confirm));
  const openArchives = $derived(st?.openArchives ?? 0);

  async function doImport() {
    attempt++;
    if (!info || !ready || !nameValid) return;
    // A backup takes its first unlock method from the cards, which judge
    // their own parts under the same press and answer null while any
    // refuses (lib/firstwayin); a vault proves itself with its own and
    // takes none — the core reads kind, label and tick for a backup alone.
    const way = isBackup ? first?.take() : { kind: "token" as const, label: "", entangle: false, password: "" };
    if (!way) {
      // The cards stand under the confirmation, so at a short window this
      // press can mark them below the fold: they are brought into view.
      first?.reveal();
      return;
    }
    onclose();
    store.dismissCeremony();
    // Held before the call, for the Choose prompt the adopted backup asks
    // after its recovery key (APP.md §6, ruled 2026-10-17).
    store.holdChosen("import", way.password);
    try {
      await Vault.ImportFile(path, name, method, way.kind, way.label, way.entangle, kept && confirm);
    } catch (e) {
      store.dropChosen();
      store.notice(codeText(errorOf(e).code), "error");
    }
  }

  // The advanced choice: the file stays where it is and becomes the
  // vault by reference; nothing is copied and nothing is retired.
  async function useInPlace() {
    attempt++;
    if (!info || isBackup || !ready || !nameValid) return;
    onclose();
    store.dismissCeremony();
    try {
      await Vault.OpenVaultFile(path, name);
    } catch (e) {
      store.notice(codeText(errorOf(e).code), "error");
    }
  }

  $effect(() => {
    if (prefill) void inspect(prefill);
  });
</script>

<!-- A form (APP.md §6, Dialogs stay put; ruled 2026-10-17): Enter in the
     name or a backup's password presses the primary shown — Use this file
     in place, else Replace or Restore vault — under the form rule; a
     greyed primary leaves Enter doing nothing, as the browser's implicit
     submission does. The read-only path is no field to type in, so the
     focus opens on the box until a file is read. Anchored at the top: a
     file read, and a card opened, make it taller, and the title must not
     climb. Medium (520 px), with the confirmation said before the choice
     of how the file will unlock: in a 1086 × 694 window a backup's box
     ran to 861 px (901 while the replaced vault owes its retirement)
     against the 654 it may take, and the tick the primary waits for
     stood below the fold, so nothing in view said why the primary was
     greyed (the re-key feature's final shoot, F2). The wider box takes a
     line each from the replace sentence and the bar, and the order puts
     the bar and its tick in view with the box; the cards follow, and what
     comes after the press stays the body's last line, over the button. -->
<Dialog {title} {onclose} onsubmit={() => void (eff === "inplace" ? useInPlace() : doImport())} anchored medium>
  <div class="field">
    <div class="field-top"><label for="im-path">{vaultCopy.file}</label></div>
    <div class="row">
      <input id="im-path" class="input grow" readonly value={path} placeholder={importCopy.fileHint} use:fieldMenu />
      <button type="button" class="btn" onclick={pick}>{importCopy.choose}</button>
    </div>
  </div>
  {#if inspecting}
    <p>{importCopy.reading}</p>
  {:else if problem}
    <div class="bar danger"><svg class="i"><use href="#i-error" /></svg><span>{problem}</span></div>
  {:else if info}
    <dl class="kv">
      <dt>{vaultCopy.inspected.kind}</dt><dd>{isBackup ? importCopy.kindBackup : vaultCopy.inspected.vault}</dd>
      {#if !isBackup}<dt>{importCopy.methods}</dt><dd>{methods}</dd>{/if}
      <dt>{vaultCopy.inspected.dated}</dt><dd>{dateTime(info.modifiedAt)}</dd>
      {#if kept}
        <dt>{vaultCopy.inspected.thisVault}</dt><dd>{info.vaultMatches ? age : vaultCopy.inspected.no}</dd>
      {/if}
    </dl>
    <TextField id="im-name" label={vaultCopy.name} bind:value={name} bind:valid={nameValid} {attempt} />
    {#if !kept}
      <p>{isBackup ? importCopy.backupRestores : importCopy.vaultRestores}</p>
    {:else if !isBackup}
      <p>{importCopy.vaultReplaces}</p>
    {/if}
    <!-- The confirmation, or what forbids the act, right under what the file
         does to this vault and before the choice of how it unlocks (the
         dialog's comment, above). -->
    {#if openArchives > 0}
      <div class="bar attention"><svg class="i"><use href="#i-warn" /></svg><span>{lockCopy.stillOpen(openArchives)}</span></div>
    {:else if kept && st}
      <!-- The one bar (the plain-words ruling, 2026-11-29): the archives the
           file lacks or the kept vault's own, and the re-key sentence only
           when the file predates one (FileInfo.rekeyed). -->
      <div class="bar attention"><svg class="i"><use href="#i-warn" /></svg><span>{bar}</span></div>
      <!-- The tick names the vault on one line, its name cut as a title
           cuts one (APP.md §6, Dialogs); the bar above says it whole. The
           hint under it, while the vault this replaces still holds its state
           from before its last change (VaultStatus.retireOwed), says what the
           copy kept of it opens with, and the way out (rule 2). -->
      <div class="consent">
        <label class="check"><input type="checkbox" bind:checked={confirm} /><span class="cut-run">{@render named(eff === "inplace" ? importCopy.switchTick(st.displayName) : importCopy.replaceTick(st.displayName), [st.displayName])}</span></label>
        {#if st.retireOwed}<p class="hint">{importCopy.owesHint(st.displayName)}</p>{/if}
      </div>
    {/if}
    {#if isBackup}
      <FirstWayIn bind:this={first} heading={firstMethodCopy.headImport} context="adopt" {attempt} idPrefix="im" />
    {:else}
      <div class="field">
        <div class="field-top"><label for="im-method">{importCopy.proveWith}</label></div>
        <select id="im-method" class="input" bind:value={method}>
          {#each ways as w (w.v)}<option value={w.v}>{w.t}</option>{/each}
        </select>
      </div>
      <p class="t-quiet">{importCopy.advanced} {#if eff === "copy"}<button type="button" class="btn link" onclick={() => (mode = "inplace")}>{importCopy.inPlace}</button> {importCopy.inPlaceRest}{:else}{importCopy.inPlaceIs} <button type="button" class="btn link" onclick={() => (mode = "copy")}>{importCopy.copyIn}</button>.{/if}</p>
    {/if}
  {:else}
    <p>{importCopy.before}</p>
  {/if}
  {#snippet actions()}
    {#if eff === "inplace"}
      <button type="submit" class="btn accent" disabled={!ready || openArchives > 0}>{importCopy.useFile}</button>
    {:else}
      <button type="submit" class="btn accent" disabled={!ready || openArchives > 0}>{kept ? importCopy.replacePrimary : importCopy.restorePrimary}</button>
    {/if}
    <button type="button" class="btn" onclick={onclose}>{dialogCopy.cancel}</button>
  {/snippet}
</Dialog>

<style>
  /* The consent tick and its hint read as one, as the backup tick's do
     (BackupChoice): the hint 4 under the tick, past the box, in the
     caption type and the second ink. */
  .consent { display: flex; flex-direction: column; gap: var(--s1); min-width: 0; }
  .consent .hint { margin: 0; padding-left: calc(20px + var(--s2)); font: var(--t-cap); color: var(--ink-2); }
</style>
