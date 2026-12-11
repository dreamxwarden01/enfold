<script lang="ts">
  // One secret's field: the label, the count or hint beside it, the masked
  // input, the static rule under it and what is wrong now. It holds no
  // policy of its own — SecretInput decides when a field is marked and
  // what it says (APP.md §6, Forms) — so that a form carrying more than
  // one field says it the same way in each.
  import { tick, untrack } from "svelte";
  import { fade } from "svelte/transition";
  import { PEEK_KEY, peekKeyOf, peekName } from "../lib/firstwayin";
  import { FAST, GAP, delay, motion } from "../lib/motion";
  import { secretMotion, secretTurn, secretWritten } from "../lib/secretMotion";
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
    text?: boolean; // a management key is typed in the clear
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

  // The eye's press keeps the caret where it was (ruled 2026-12-10): the
  // button takes no focus from a mouse (mousedown, below), and the field's
  // type changing from password to text is not let move the caret or the
  // selection either, so typing goes on where it stopped. Alt+F8 in the
  // field runs the same turn. The turn itself is the typing motion's
  // (lib/secretMotion; the typing motion, ruled 2026-12-11): the ink fades
  // out and in over FAST in all, and the scroll is kept with the caret and
  // the selection, where it jumped until then; at once under reduced motion.
  // The selection's direction is kept with it, so that a Shift+arrow after
  // the turn moves the same end it moved before.
  //
  // The row's state turns at the press, as it always did; only the input's
  // type waits for the turn's midpoint. The press tells the form at once,
  // so that a reset coming during the turn (the window left, the vault
  // locked, a new prompt, a send) is the last word: the midpoint then
  // takes the row's state as it stands, never a toggle of its own, and a
  // field reset to hidden stays hidden (the typing motion, ruled
  // 2026-12-11; found in its review: a late toggle overturned a reset).
  // typeShown is the type's own state; turning counts the turns whose
  // midpoint has not come, while which a change of shown waits for it.
  let typeShown = $state(untrack(() => shown));
  let turning = $state(0);
  $effect(() => {
    const s = shown;
    if (turning === 0) typeShown = s;
  });
  async function press() {
    const held = el && document.activeElement === el ? ([el.selectionStart, el.selectionEnd, el.selectionDirection ?? "none"] as const) : null;
    turning++;
    onpeek?.();
    await secretTurn(el, async () => {
      typeShown = shown;
      turning = Math.max(0, turning - 1);
      await tick();
      if (held && el && held[0] !== null && held[1] !== null) el.setSelectionRange(held[0], held[1], held[2]);
    });
  }

  // The app's own writes of the value (a refused PIN cleared, a field
  // emptied after a send) fire no input event: the typing motion follows
  // the bound value's length here, quietly, so that nothing it was drawing
  // is left standing over the new value.
  $effect(() => {
    const n = value.length;
    untrack(() => secretWritten(el, n));
  });

  // Alt+F8 (ruled 2026-12-10, the second hardware pass) is ours on every
  // secret field: with an eye it turns this row, as a press does; without
  // one (a PIN, an unlock's password, a management key) it is swallowed
  // and shows nothing, so the WebView's own reveal is never reached by it.
  // A held key's repeats are swallowed too and turn nothing.
  function key(e: KeyboardEvent) {
    if (!peekKeyOf(e)) return;
    e.preventDefault();
    if (peek && !e.repeat) void press();
  }
</script>

<div class="field-top">
  <label for={id}>{label}</label>
  {#if hint}<span class="hint num" class:attention={hintTone === "attention"} class:danger={hintTone === "danger"}>{hint}</span>{/if}
</div>
<!-- data-secret: no menu of the page's own reaches this field
     (lib/fieldmenu.ts; direction 7) — a secret never passes through the
     page's menu code, and the WebView's own menu is off (2026-09-06).
     Shown by its eye, the field is the same input as type="text" with
     everything else as it is: the value is never copied anywhere. -->
{#snippet field()}
  <input
    {id}
    bind:this={el}
    bind:value
    data-secret=""
    class="input secret"
    class:peeked={peek}
    class:invalid
    type={text || (peek && typeShown) ? "text" : "password"}
    inputmode={numeric ? "numeric" : "text"}
    autocomplete="off"
    autocapitalize="off"
    spellcheck="false"
    aria-label={label}
    aria-invalid={invalid}
    aria-describedby={[rule ? `${id}-rule` : "", said ? `${id}-said` : ""].filter(Boolean).join(" ") || undefined}
    aria-keyshortcuts={peek ? PEEK_KEY : undefined}
    onblur={(e) => onblur?.(e)}
    oninput={() => oninput?.()}
    onkeydown={key}
    use:secretMotion
  />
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
{:else}
  {@render field()}
{/if}
{#if reserve}
  <!-- One 16 px line: what is wrong replaces the rule in it, 140 ms, and
       the rule comes back when it is right. -->
  <div class="fieldline">
    {#if said}
      <div id="{id}-said" class="field-error" in:fade={motion(FAST, { delay: delay(GAP) })} out:fade={motion(FAST)}>{said}</div>
    {:else if rule}
      <div id="{id}-rule" class="pin-note" class:danger={ruleBroken} in:fade={motion(FAST, { delay: delay(GAP) })} out:fade={motion(FAST)}>{rule}</div>
    {/if}
  </div>
{:else}
  {#if rule}<div id="{id}-rule" class="pin-note" class:danger={ruleBroken}>{rule}</div>{/if}
  {#if said}<div id="{id}-said" class="field-error" transition:fade={motion()}>{said}</div>{/if}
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
