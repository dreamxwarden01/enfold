<script lang="ts">
  // One secret's field: the label, the count or hint beside it, the masked
  // input, the static rule under it and what is wrong now. It holds no
  // policy of its own — SecretInput decides when a field is marked and
  // what it says (APP.md §6, Forms) — so that a form carrying more than
  // one field says it the same way in each.
  import { untrack } from "svelte";
  import { fade } from "svelte/transition";
  import { PEEK_KEY, peekKeyOf, peekName } from "../lib/firstwayin";
  import { FAST, GAP, delay, motion } from "../lib/motion";
  import { secretFieldCopy } from "../lib/strings";
  import { secretGate } from "../lib/secretChars";
  import { secretMotion, secretWritten } from "../lib/secretMotion";
  import { tip } from "../lib/tip";

  interface Props {
    id: string;
    label: string;
    hint?: string;
    // rule: the standing requirement, red when it is what is broken.
    rule?: string;
    ruleBroken?: boolean;
    // said: what the field is refusing now, or the core's own refusal.
    said?: string;
    // note: a quiet line under the field, when the field carries one.
    note?: string;
    // hintTone: the hint's ink — the retries turn attention at two and
    // danger at one (APP.md §6, ruled 2026-10-17).
    hintTone?: "" | "attention" | "danger";
    // reserve: one line under the field, always there, where the rule and
    // what is wrong cross-fade in place (the lock screen's panel, ruled
    // 2026-10-17): an error arriving moves nothing below it.
    reserve?: boolean;
    // text: a management key is typed in the clear: always shown, drawn
    // over a password field like a shown row (ruled 2026-12-11).
    text?: boolean;
    // peek: the eye at the field's right end, for a new password typed
    // twice (ruled 2026-12-10, in the real window). Opt-in, so that no
    // other secret field changes: a PIN, a management key, an unlock's
    // password and the recovery key's cells have none. The state is this
    // row's own, held by the form (lib/firstwayin peekAfter; ruled
    // 2026-12-10, the second hardware pass: each eye turns its own row):
    // shown is what it is, onpeek the press or Alt+F8, which turns this
    // field and no other.
    peek?: boolean;
    shown?: boolean;
    onpeek?: () => void;
    numeric?: boolean;
    invalid?: boolean;
    value: string;
    el?: HTMLInputElement;
    onblur?: (e: FocusEvent) => void;
    oninput?: () => void;
  }
  let {
    id,
    label,
    hint = "",
    rule = "",
    ruleBroken = false,
    said = "",
    note = "",
    hintTone = "",
    reserve = false,
    text = false,
    peek = false,
    shown = false,
    onpeek,
    numeric = false,
    invalid = false,
    value = $bindable(""),
    el = $bindable(),
    onblur,
    oninput,
  }: Props = $props();

  // The eye (ruled 2026-12-10) turns its own row at the press, and the
  // press tells the form at once, so that a reset coming during the turn
  // (the window left, the vault locked, a new prompt, a send) is the last
  // word (found in the typing motion's review, 2026-12-11). The field never
  // leaves type=password (ruled 2026-12-11: the engine turns an input method
  // away from a password input, and the owner's direction keeps it one):
  // shown, the browser's bullets lose their ink and lib/secretMotion draws
  // the characters over them, cell by cell, so the caret, the selection with
  // its direction and the scroll are untouched by construction (until then
  // the type turned to text, and the caret and the scroll had to be put
  // back). The turn itself is the typing motion's: the bullets' ink out and
  // the characters' in, FAST in all; at once under reduced motion. presses
  // tells the motion that the change of shown it next sees is the eye's own
  // press, which turns; any other change is a reset, at once.
  let presses = $state(0);
  function press() {
    presses++;
    onpeek?.();
  }
  // The row as the motion draws it: the management key always (it is typed
  // in the clear), a row with an eye while its eye shows it, never another.
  const revealed = $derived(text || (peek && shown));

  // No Chinese, Japanese or Korean text or punctuation by any road (ruled
  // 2026-12-11; lib/secretChars secretGate): a refused insertion changes
  // nothing, the bound value never takes it, the form hears nothing of it,
  // and one line under the field says so until the next accepted edit, the
  // next write of the value, a new prompt, or the focus leaving the field
  // (the owner, 2026-12-12: "it can go at the next accepted character or
  // when the user clicks away; it need not stay hanging there").
  let charsRefused = $state(false);
  const gate = {
    accepted: () => value,
    refused: () => { charsRefused = true; },
    edited: () => { charsRefused = false; },
  };

  // The app's own writes of the value (a refused PIN cleared, a field
  // emptied after a send) fire no input event: the typing motion follows
  // the bound value's length here, quietly, so that nothing it was drawing
  // is left standing over the new value, and a shown row is drawn again
  // from the value as it now stands. A refusal's line goes with any write.
  $effect(() => {
    const v = value;
    untrack(() => {
      charsRefused = false;
      secretWritten(el, v.length);
    });
  });
  // A new prompt drops the line too, though it writes nothing to a field
  // already empty (found in the security re-review, 2026-12-12: the line
  // outlived it): each prompt names its fields by its own id (SecretInput,
  // secret-{promptId}).
  $effect(() => {
    void id;
    untrack(() => { charsRefused = false; });
  });

  // Alt+F8 (ruled 2026-12-10, the second hardware pass) is ours on every
  // secret field: with an eye it turns this row, as a press does; without
  // one (a PIN, an unlock's password, a management key) it is swallowed
  // and shows nothing, so the WebView's own reveal is never reached by it.
  // A held key's repeats are swallowed too and turn nothing.
  function key(e: KeyboardEvent) {
    if (!peekKeyOf(e)) return;
    e.preventDefault();
    if (peek && !e.repeat) press();
  }
</script>

<div class="field-top">
  <label for={id}>{label}</label>
  {#if hint}<span class="hint num" class:attention={hintTone === "attention"} class:danger={hintTone === "danger"}>{hint}</span>{/if}
</div>
<!-- data-secret: no menu of the page's own reaches this field
     (lib/fieldmenu.ts; direction 7) — a secret never passes through the
     page's menu code, and the WebView's own menu is off (2026-09-06).
     type="password" in every state (ruled 2026-12-11: a secret field stays
     a password field, shown or not, the management key included): the
     engine keeps an input method away from it, the browser allows no copy
     and no cut from it, and assistive technology meets a password field. -->
{#snippet field()}
  <input
    {id}
    bind:this={el}
    bind:value
    data-secret=""
    class="input secret"
    class:peeked={peek}
    class:invalid
    type="password"
    inputmode={numeric ? "numeric" : "text"}
    autocomplete="off"
    autocapitalize="off"
    spellcheck="false"
    aria-label={label}
    aria-invalid={invalid}
    aria-describedby={[rule ? `${id}-rule` : "", said ? `${id}-said` : "", charsRefused ? `${id}-chars` : ""].filter(Boolean).join(" ") || undefined}
    aria-keyshortcuts={peek ? PEEK_KEY : undefined}
    onblur={(e) => { charsRefused = false; onblur?.(e); }}
    oninput={() => oninput?.()}
    onkeydown={key}
    use:secretGate={gate}
    use:secretMotion={{ shown: revealed, presses }}
  />
  <!-- The shown row's characters (lib/secretMotion; ruled 2026-12-11), one
       cell over each bullet, drawn only while the row is shown and emptied
       in the same turn it is hidden: the one place besides the input's value
       where a secret's characters stand, on the screen by the owner's own
       act. aria-hidden, no pointer, no selection of its own. -->
  <span class="secret-text" aria-hidden="true"></span>
  <!-- The typing motion's layer (lib/secretMotion; the typing motion,
       ruled 2026-12-11): the trace under what an edit changed and the fade
       at the left edge, drawn over the input's content box and displayed
       only while it draws, so that the field at rest is what it was.
       aria-hidden, no pointer and no text: a screen reader hears nothing
       new, and the input keeps its own editing, caret and selection. -->
  <span class="secret-fx" aria-hidden="true"><i class="edge"></i><i class="trace"></i></span>
{/snippet}
{#if peek}
  <!-- The eye (ruled 2026-12-10, in the real window): a real toggle button
       inside the field's right end, named by what a press does to its own
       row with the key that does the same, with the app's own tooltip; the
       mouse's press never takes the focus from the field. No Tab stop
       (ruled 2026-12-10, the second hardware pass: Tab goes from one field
       straight to the next; it was reached by Tab after its field until
       then): the keyboard's way is Alt+F8 in the field, and the button
       stays in the accessibility tree with its name and its pressed state. -->
  <span class="peekbox">
    {@render field()}
    <button type="button" class="peek" tabindex="-1" aria-pressed={shown} aria-label={peekName(shown)} use:tip={peekName(shown)} onmousedown={(e) => e.preventDefault()} onclick={press}><svg class="i" aria-hidden="true"><use href={shown ? "#i-peek-off" : "#i-peek"} /></svg></button>
  </span>
{:else if text}
  <!-- The management key's box (ruled 2026-12-11, found in the review of
       the field that stays a password field): its row is always drawn, and
       its layer is tied to the input by the stylesheet's anchor, scoped to
       this box, so the layout carries it with the input. Placed by the
       script alone, a block put above the field between two paints left
       the drawn key standing over the label while the field looked empty.
       The box is not positioned: a positioned box changed how the drawn
       key was antialiased under a selection (measured in headless Edge
       against HEAD's type=text key, 2026-12-11), as a positioned box around
       every input changed how it was painted beside a running animation. -->
  <span class="textbox">{@render field()}</span>
{:else}
  {@render field()}
{/if}
{#if reserve}
  <!-- One 16 px line: what is wrong replaces the rule in it, 140 ms, and
       the rule comes back when it is right. A refused insertion's line
       (ruled 2026-12-11) is the newest word and stands first. -->
  <div class="fieldline">
    {#if charsRefused}
      <div id="{id}-chars" class="field-error" in:fade={motion(FAST, { delay: delay(GAP) })} out:fade={motion(FAST)}>{secretFieldCopy.charsRefused}</div>
    {:else if said}
      <div id="{id}-said" class="field-error" in:fade={motion(FAST, { delay: delay(GAP) })} out:fade={motion(FAST)}>{said}</div>
    {:else if rule}
      <div id="{id}-rule" class="pin-note" class:danger={ruleBroken} in:fade={motion(FAST, { delay: delay(GAP) })} out:fade={motion(FAST)}>{rule}</div>
    {/if}
  </div>
{:else}
  {#if rule}<div id="{id}-rule" class="pin-note" class:danger={ruleBroken}>{rule}</div>{/if}
  {#if said}<div id="{id}-said" class="field-error" transition:fade={motion()}>{said}</div>{/if}
  {#if charsRefused}<div id="{id}-chars" class="field-error" transition:fade={motion()}>{secretFieldCopy.charsRefused}</div>{/if}
{/if}
{#if note}<div class="pin-note">{note}</div>{/if}

<style>
  .fieldline { display: grid; min-height: 16px; }
  .fieldline > :global(*) { grid-area: 1 / 1; margin-top: 0; }
  .hint.attention { color: var(--attention); }
  .hint.danger { color: var(--danger); font-weight: 600; }
  /* Edge's own reveal button is hidden on every secret field (ruled
     2026-12-10, the second hardware pass): the eye, where there is one, is
     the one state, and a PIN or an unlock's password shows by no button
     at all. */
  .input.secret::-ms-reveal { display: none; }
  /* The eye (ruled 2026-12-10): a 16 px glyph in a 24 x 24 target, 4 px
     inside the 32 px field's right end and centred on its height; the
     field's right padding keeps that room and 4 more, so typed text never
     runs under it. The second ink, the accent's while the password is
     shown; a forced-colours theme keeps the system's ink (the glyph is
     drawn in currentColor). */
  .peekbox { position: relative; display: block; min-width: 0; }
  .textbox { display: block; min-width: 0; anchor-scope: --secret-field; }
  .peekbox .input.peeked { padding-right: calc(var(--s1) + 24px + var(--s1)); }
  .peek {
    position: absolute; top: var(--s1); right: var(--s1);
    display: flex; align-items: center; justify-content: center;
    width: 24px; height: 24px; padding: 0; border: 0; border-radius: var(--r-sm);
    background: transparent; color: var(--ink-2);
    transition: background var(--dur-out) var(--ease-enter), color var(--dur-hover) var(--ease-enter);
  }
  .peek:hover { background: var(--fill-1); transition-duration: var(--dur-hover); }
  .peek:active { background: var(--fill-2); transition-duration: 0s; }
  .peek[aria-pressed="true"] { color: var(--accent-ink); }
  @media (forced-colors: active) {
    .peek, .peek[aria-pressed="true"] { color: ButtonText; }
  }
</style>
