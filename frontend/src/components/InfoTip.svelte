<script lang="ts" module>
  // The 'i' (the plain-words ruling, 2026-11-29, its affordance; the
  // owner's glyph, 2026-11-30): the one way a dialog or the Vault page tucks
  // a paragraph away. A real button in the Tab order right after what it
  // explains (a question's legend, a tick's label, a body, a section head or
  // a row label), never inside a legend or a label, so that Narrator does
  // not repeat it at every radio and a press never toggles the box. A click,
  // Enter or Space opens it, never hover; its native title is its name.
  //
  // What it opens is a flyout of one paragraph, at most 320 px wide, with
  // no title, button or link, drawn in the popover layer (position: fixed),
  // so the dialog around it never changes height. One is open at a time.
  // Esc closes the flyout only (a second Esc reaches the dialog), as do the
  // 'i' pressed again, a click outside, the focus leaving the 'i' and its
  // anchor scrolling out of view; a press on it over another 'i' opens
  // that one. For Narrator it is a toggletip: the button
  // is named "About" and a subject, with aria-expanded, and a polite live
  // region beside it, empty while closed, receives the paragraph on open,
  // so it is read once when asked and never on mere focus. It opens closed
  // every time and remembers nothing.
  //
  // What it may hold is the ruling's: never a consequence that must stand
  // open, its way out, the next step, the reason a primary is greyed, text
  // that changes with the answers, a figure or a link. It never stands on a
  // secret's field, on the lock screen, or on a step that waits for a PIN or
  // a touch.

  // A box in CSS px, as getBoundingClientRect gives it.
  export interface Box {
    left: number;
    top: number;
    right: number;
    bottom: number;
  }

  // The press target, 24 by 24 around the glyph (the affordance), which the
  // flyout keeps clear of; the gap from it to the tail's tip; the tail's
  // depth; the least room kept to the window's edges; the widest flyout.
  export const TARGET = 24;
  export const GAP = 2;
  export const TAIL = 6;
  export const EDGE = 8;
  export const FLY_MAX = 320;

  // placeFlyout is where the flyout stands: below the 'i', or flipped above
  // it when there is no room below and more above; centred on the glyph and
  // held inside the window; its tail at the glyph's centre, never nearer a
  // corner than 12 px. glyph is the glyph's box, size the flyout's own.
  export function placeFlyout(glyph: Box, size: { width: number; height: number }, view: { width: number; height: number }): { left: number; top: number; below: boolean; tail: number } {
    const cx = (glyph.left + glyph.right) / 2;
    const cy = (glyph.top + glyph.bottom) / 2;
    const half = TARGET / 2;
    const reach = GAP + TAIL;
    const roomBelow = view.height - (cy + half) - reach - EDGE;
    const roomAbove = cy - half - reach - EDGE;
    const below = size.height <= roomBelow || roomBelow >= roomAbove;
    const top = below ? cy + half + reach : cy - half - reach - size.height;
    const left = Math.max(EDGE, Math.min(cx - size.width / 2, view.width - EDGE - size.width));
    const tail = Math.max(12, Math.min(cx - left, size.width - 12));
    return { left: Math.round(left), top: Math.round(top), below, tail: Math.round(tail) };
  }

  // One open at a time: opening one closes the one open before.
  let current: (() => void) | null = null;

  export function claim(close: () => void): void {
    if (current && current !== close) current();
    current = close;
  }

  export function release(close: () => void): void {
    if (current === close) current = null;
  }

  // outOfView: the anchor has scrolled out of the box its scroller shows.
  export function outOfView(anchor: Box, port: Box): boolean {
    return anchor.bottom <= port.top || anchor.top >= port.bottom || anchor.right <= port.left || anchor.left >= port.right;
  }
</script>

<script lang="ts">
  import { tick } from "svelte";

  interface Props {
    // name: the button's accessible name and its tooltip, "About" and a
    // subject of at most 4 words (strings.ts, the tip's own Name key).
    name: string;
    // text: the paragraph, at most 50 words (strings.ts).
    text: string;
    // line: the line height of the text it stands beside, in px, so that
    // the glyph sits centred on that line: 20 beside the body, the strong
    // label and the legend, 22 beside a section head (app.css tokens).
    line?: number;
  }
  let { name, text, line = 20 }: Props = $props();

  let open = $state(false);
  let btn: HTMLButtonElement | undefined = $state();
  let fly: HTMLSpanElement | undefined = $state();
  let pos = $state<{ left: number; top: number; below: boolean; tail: number } | null>(null);

  function close() {
    if (!open) return;
    open = false;
    pos = null;
    release(close);
  }

  function toggle() {
    if (open) {
      close();
      return;
    }
    claim(close);
    open = true;
    void place();
  }

  // Measured once the flyout is drawn (unseen until placed), and again on
  // any scroll, whose anchor gone from view closes it.
  async function place() {
    await tick();
    if (!open || !btn || !fly) return;
    const g = btn.getBoundingClientRect();
    if (gone(btn, g)) {
      close();
      return;
    }
    pos = placeFlyout(g, { width: fly.offsetWidth, height: fly.offsetHeight }, { width: window.innerWidth, height: window.innerHeight });
  }

  // The nearest box that scrolls, and whether the anchor still shows in it.
  function gone(el: HTMLElement, g: DOMRect): boolean {
    for (let p = el.parentElement; p; p = p.parentElement) {
      const o = getComputedStyle(p).overflowY;
      if (o === "auto" || o === "scroll") return outOfView(g, p.getBoundingClientRect());
    }
    return outOfView(g, { left: 0, top: 0, right: window.innerWidth, bottom: window.innerHeight });
  }

  // Esc closes the flyout and is spent there, so the dialog under it stays
  // (Dialog.svelte reads defaultPrevented; the button's data-owns-esc and
  // aria-expanded keep App's own Esc off the notices meanwhile). The
  // flyout carries data-popover (lib/dialogs.ts), so a dialog's trap takes
  // it for its own.
  function keydown(e: KeyboardEvent) {
    if (e.key === "Escape" && open) {
      e.preventDefault();
      close();
    }
  }

  // A press outside the 'i' closes it; one on the 'i' is the toggle's.
  // A press on the flyout where another 'i' lies under it is that 'i''s:
  // the flyout closes and the press goes on to it, so the second 'i' of a
  // dialog opens with one press, as it does by keys (the panel's control
  // review, 2026-12-04). Any other press on the flyout only closes it, so
  // a tick or a choice under it is never pressed through it.
  function outside(e: PointerEvent) {
    if (!open || !btn || !(e.target instanceof Node) || btn.contains(e.target)) return;
    const on = fly?.contains(e.target) ? under(e.clientX, e.clientY) : null;
    close();
    if (on) passOn(e, on);
  }

  // The 'i' under a point, the flyout left out, or null.
  function under(x: number, y: number): HTMLButtonElement | null {
    for (const el of document.elementsFromPoint(x, y)) {
      if (fly?.contains(el)) continue;
      const b = el.closest(".itip-b");
      return b instanceof HTMLButtonElement && b !== btn ? b : null;
    }
    return null;
  }

  // The press is given to that 'i' once it ends: the gesture's own click,
  // wherever it lands now that the flyout is gone, is spent, and the 'i'
  // takes the focus and the click in the task after it.
  function passOn(e: PointerEvent, to: HTMLButtonElement) {
    e.preventDefault();
    const spend = (c: Event) => {
      c.preventDefault();
      c.stopPropagation();
    };
    // A cancelled gesture gives nothing on, and spends nothing after it.
    const end = (u: Event) => {
      window.removeEventListener("pointerup", end, true);
      window.removeEventListener("pointercancel", end, true);
      setTimeout(() => {
        window.removeEventListener("click", spend, true);
        if (u.type !== "pointerup" || !to.isConnected) return;
        to.focus();
        to.click();
      });
    };
    window.addEventListener("click", spend, true);
    window.addEventListener("pointerup", end, true);
    window.addEventListener("pointercancel", end, true);
  }

  $effect(() => () => release(close));
</script>

<svelte:window onpointerdowncapture={outside} onscrollcapture={() => open && void place()} onresize={close} />

<span class="itip" style:--itip-line="{line}px">
  <button bind:this={btn} type="button" class="itip-b" aria-label={name} title={name} aria-expanded={open} data-owns-esc="" onclick={toggle} onkeydown={keydown} onblur={close}>
    <svg class="itip-g" aria-hidden="true" focusable="false"><use href="#i-info-14" /></svg>
  </button>
  <span class="itip-live" role="status">{open ? text : ""}</span>
  {#if open}
    <span bind:this={fly} class="itip-fly" class:above={pos ? !pos.below : false} class:placed={!!pos} aria-hidden="true" data-popover="" style:left="{pos?.left ?? 0}px" style:top="{pos?.top ?? 0}px" style:--itip-tail="{pos?.tail ?? 0}px">{text}</span>
  {/if}
</span>

<style>
  /* The glyph at the size of the text beside it, 14 px beside the 13 px
     body, 4 px after its last word, its centre on the centre of that
     text's line box (the owner, 2026-11-30): the span is as tall as the
     glyph and stands from the line's top by half of what the line has to
     spare, so it never raises the line nor widens it. vertical-align: top
     sets it on a line of words; align-self does the same in a flex row. */
  .itip {
    position: relative; display: inline-block; vertical-align: top; align-self: flex-start; flex: none;
    width: 14px; height: 14px; line-height: 0;
    margin: calc((var(--itip-line) - 14px) / 2) 0 0 var(--s1);
  }
  /* The button is the glyph's own box; its 24 by 24 press target is drawn
     around it by ::before, which takes the pointer for it and holds the
     subtle fill and the focus ring, without taking any room of the line. */
  .itip-b {
    position: absolute; inset: 0; display: block; padding: 0; margin: 0; border: 0;
    background: none; color: var(--ink-2); cursor: default; isolation: isolate;
    border-radius: var(--r-ctl);
    transition: color var(--dur-out) var(--ease-enter);
  }
  /* The target starts where the 4 px gap starts, at the last word's edge,
     and takes the rest of its 24 px on the far side (4 + 14 + 6), so it
     never lies over that word, a tick's label among them (the review of
     the plain-words build, 2026-12-04). */
  .itip-b::before {
    content: ""; position: absolute; inset: -5px -6px -5px calc(-1 * var(--s1)); z-index: -1;
    border-radius: var(--r-ctl); background: transparent;
    transition: background var(--dur-out) var(--ease-enter);
  }
  .itip-b:hover::before { background: var(--fill-1); transition-duration: var(--dur-hover); }
  .itip-b:active::before { background: var(--fill-2); transition-duration: 0s; }
  /* The accent's ink while it is open: the one thing on the surface that
     says which paragraph is showing. */
  .itip-b[aria-expanded="true"] { color: var(--accent-ink); }
  /* The house focus ring, on the target and not on the glyph's 14 px:
     drawn inside the target's edge (its outer 2 px, then the inner 2 px)
     so that it fills the gap and never cuts into the last word. */
  .itip-b:focus-visible { outline: none; box-shadow: none; }
  .itip-b:focus-visible::before { outline: 2px solid var(--focus-outer); outline-offset: -2px; box-shadow: inset 0 0 0 4px var(--focus-inner); }
  .itip-g { display: block; width: 14px; height: 14px; }

  /* The live region: read by Narrator, never drawn. */
  .itip .itip-live { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }

  /* The flyout: one paragraph in the body type and the second ink, on the
     surface with its stroke and the pop shadow (APP.md §6, a popover), at
     most 320 px wide, fixed so that no box around it grows. It is placed
     after it is measured, and unseen until then. No motion: it appears
     where it stands, which honours reduced motion as it is. Its rules are
     held under .itip, so a row's own rule for its spans (app.css .setrow
     .lab span) cannot reach them. */
  .itip .itip-fly {
    position: fixed; z-index: 40; display: block; box-sizing: border-box;
    width: max-content; max-width: min(320px, calc(100vw - 2 * var(--s2)));
    padding: var(--s2) var(--s3);
    font: var(--t-body); color: var(--ink-2); text-align: left; white-space: normal; overflow-wrap: break-word;
    background: var(--surface); border: 1px solid var(--stroke); border-radius: var(--r-card);
    box-shadow: var(--shadow-pop); visibility: hidden; pointer-events: none;
  }
  .itip .itip-fly.placed { visibility: visible; pointer-events: auto; }
  /* The tail: a square turned 45 degrees, its two outer edges the stroke,
     its tip on the glyph's centre line, above the flyout or below it when
     flipped. */
  .itip .itip-fly::before {
    content: ""; position: absolute; left: calc(var(--itip-tail) - 5px); top: -6px;
    width: 10px; height: 10px; background: var(--surface);
    border: 1px solid var(--stroke); border-right: 0; border-bottom: 0;
    transform: rotate(45deg);
  }
  .itip .itip-fly.above::before { top: auto; bottom: -6px; transform: rotate(225deg); }

  /* A contrast theme: the system's inks, the open 'i' in Highlight, the
     flyout on the Canvas with its edge in the text's ink. */
  @media (forced-colors: active) {
    .itip-b { color: ButtonText; }
    .itip-b[aria-expanded="true"] { color: Highlight; }
    .itip-b:hover::before, .itip-b:active::before { background: transparent; }
    .itip .itip-fly, .itip .itip-fly::before { background: Canvas; color: CanvasText; border-color: CanvasText; box-shadow: none; }
  }
</style>
