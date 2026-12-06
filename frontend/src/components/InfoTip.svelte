<script lang="ts" module>
  // The 'i' (the plain-words ruling, 2026-11-29, its affordance; the
  // owner's glyph, 2026-11-30; its mechanism ruled 2026-12-06, in the real
  // window): the one way a dialog or the Vault page tucks a paragraph away.
  // A real button in the Tab order right after what it explains (a
  // question's legend, a tick's label, a body, a section head or a row
  // label), never inside a legend or a label, so that Narrator does not
  // repeat it at every radio and a press never toggles the box.
  //
  // It is a tooltip, as the owner ruled after using the toggletip it was:
  // "pointing at the i shows the tooltip directly, no click needed; it
  // needs a fade-in / fade-out effect; when the mouse moves away the
  // tooltip disappears". The flyout shows at once while a mouse pointer
  // is on the 24 px target and goes when it leaves; it takes no pointer,
  // as the app's own tooltip takes none (lib/tip.ts), so moving onto it is
  // leaving. A mouse press on the 'i' does nothing. The keyboard shows it
  // when Tab brings the focus there (:focus-visible only, so the focus a
  // press gives keeps nothing up) and Enter or Space shows it again after
  // Esc; blur hides it. A touch or a pen, which has no hover, shows it with
  // a tap and hides it with a second tap or a tap anywhere else.
  //
  // What it shows is a flyout of one paragraph, at most 320 px wide, with
  // no title, button or link, drawn in the popover layer (position: fixed),
  // so the dialog around it never changes height. It fades on the linear
  // curve of the Vault page's card commands (app.css .slot-acts), 160 ms in
  // and 220 ms out, none under reduced motion. While it fades out it is
  // drawn but no longer open: it owns no Esc and the accent leaves the
  // glyph; once the fade ends it is gone from the layer, and a pointer back
  // on the 'i' meanwhile fades it in from where it stands. One shows at a
  // time, and never with the app's own tooltip (lib/tip.ts claimScreen).
  // Esc on the 'i' hides it and is spent there (a second Esc reaches the
  // dialog); Esc with the focus elsewhere hides it and goes on, as the
  // app's tooltip lets it go on, to the dialog or the newest error notice.
  // A scroll of a box around it, a resize, the
  // window losing focus and its dialog closing take it down too.
  //
  // For Narrator it is a real tooltip: the paragraph stands in an element
  // with role tooltip that is always in the document and never drawn, the
  // button is described by it and named "About" and a subject, so the
  // paragraph is read once with the button on focus; the drawn flyout is
  // hidden from Narrator, so it is never read twice. No native title: the
  // system's tooltip would stand over this one. It remembers nothing.
  //
  // What it may hold is the ruling's: never a consequence that must stand
  // open, its way out, the next step, the reason a primary is greyed, text
  // that changes with the answers, a figure or a link. It never stands on a
  // secret's field, on the lock screen, or on a step that waits for a PIN or
  // a touch.
  import { claimScreen, releaseScreen } from "../lib/tip";

  // A box in CSS px, as getBoundingClientRect gives it.
  export interface Box {
    left: number;
    top: number;
    right: number;
    bottom: number;
  }

  // The pointer's target, 24 by 24 around the glyph (the affordance),
  // which the flyout keeps clear of; the gap from it to the tail's tip; the
  // tail's depth; the least room kept to the window's edges; the widest
  // flyout.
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

  // One on the screen at a time, shared with the app's own tooltip: a
  // claim takes down at once whatever held the screen before.
  export const claim = claimScreen;
  export const release = releaseScreen;

  // outOfView: the anchor lies outside the box its scroller shows.
  export function outOfView(anchor: Box, port: Box): boolean {
    return anchor.bottom <= port.top || anchor.top >= port.bottom || anchor.right <= port.left || anchor.left >= port.right;
  }
</script>

<script lang="ts">
  import { tick } from "svelte";
  import { GAP as MOTION_GAP, MOVE } from "../lib/motion";

  interface Props {
    // name: the button's accessible name, "About" and a subject of at most
    // 4 words (strings.ts, the tip's own Name key).
    name: string;
    // text: the paragraph, at most 50 words (strings.ts).
    text: string;
    // line: the line height of the text it stands beside, in px, so that
    // the glyph sits centred on that line: 20 beside the body, the strong
    // label and the legend, 22 beside a section head (app.css tokens).
    line?: number;
  }
  let { name, text, line = 20 }: Props = $props();

  // The tooltip's id, unique to this 'i', which its button is described by.
  const uid = $props.id();
  const tipId = `${uid}-tip`;

  // gone: not in the layer; in: shown, or fading in; out: fading out,
  // drawn but no longer open.
  let phase = $state<"gone" | "in" | "out">("gone");
  let btn: HTMLButtonElement | undefined = $state();
  let fly: HTMLSpanElement | undefined = $state();
  let pos = $state<{ left: number; top: number; below: boolean; tail: number } | null>(null);
  const shown = $derived(phase === "in");

  // A pointer resting where an 'i' lands when its dialog opens has not
  // pointed at it: the browser's hover update on layout sends an enter with
  // no move. Until the pointer has moved since this 'i' was drawn, an enter
  // waits for a move on the target itself.
  let moved = false;
  let waiting = false;
  // The kind of pointer that pressed the 'i' last, read by the click that
  // ends its press: a touch or a pen taps, a mouse does nothing.
  let pressedBy = "";
  // Whether the 'i' holds the focus: while it does, Esc on it is spent on
  // the flyout (keydown), so only then does the flyout own Esc.
  let focused = $state(false);

  function show() {
    if (phase === "in") return;
    stopFade();
    claim(drop);
    const fresh = phase === "gone";
    phase = "in";
    if (fresh) void place();
  }

  // The flyout is drawn unseen at opacity 0, measured, then placed and
  // faded in, in one update, so its first painted frame is in its place.
  async function place() {
    await tick();
    if (phase !== "in" || !btn || !fly) return;
    const g = btn.getBoundingClientRect();
    if (gone(btn, g)) {
      drop();
      return;
    }
    pos = placeFlyout(g, { width: fly.offsetWidth, height: fly.offsetHeight }, { width: window.innerWidth, height: window.innerHeight });
  }

  // hide fades it out; with nothing to fade (not yet placed, or reduced
  // motion, where both durations are zero) it is gone at once.
  function hide() {
    if (phase !== "in") return;
    if (!pos) {
      drop();
      return;
    }
    phase = "out";
    armFade();
    void settle();
  }

  // The fade out ends on its transitionend (faded), which can come late
  // or never: a tab that paints no frames, a transition cancelled. So the
  // fade also arms one timer, for the fade's own duration and the house's
  // gap (lib/motion.ts MOVE and GAP), which drops the flyout if it is
  // still fading out then; a show, a drop and the component's end clear it
  // (ruled 2026-12-06: the tour found the flyout still in the layer after
  // the pointer had left, in 6 runs of 15). Under reduced motion settle()
  // has dropped it already.
  let fadeTimer: ReturnType<typeof setTimeout> | undefined;
  function armFade() {
    stopFade();
    fadeTimer = setTimeout(() => {
      fadeTimer = undefined;
      if (phase === "out") drop();
    }, MOVE + MOTION_GAP);
  }
  function stopFade() {
    if (fadeTimer === undefined) return;
    clearTimeout(fadeTimer);
    fadeTimer = undefined;
  }

  async function settle() {
    await tick();
    if (phase !== "out" || !fly) return;
    if (!fly.getAnimations().some((a) => a.playState === "running")) drop();
  }

  // The fade out has ended: the flyout leaves the layer. The end of a fade
  // in, arriving after the pointer has left, is told apart by its opacity.
  function faded(e: TransitionEvent) {
    if (e.target !== fly || e.propertyName !== "opacity" || phase !== "out") return;
    if (getComputedStyle(fly).opacity === "0") drop();
  }

  // drop: gone at once, with no fade, where its place no longer holds or
  // another tip has taken the screen.
  function drop() {
    stopFade();
    if (phase === "gone") return;
    phase = "gone";
    pos = null;
    release(drop);
  }

  // The nearest box that scrolls, and whether the anchor shows in it.
  function gone(el: HTMLElement, g: DOMRect): boolean {
    for (let p = el.parentElement; p; p = p.parentElement) {
      const o = getComputedStyle(p).overflowY;
      if (o === "auto" || o === "scroll") return outOfView(g, p.getBoundingClientRect());
    }
    return outOfView(g, { left: 0, top: 0, right: window.innerWidth, bottom: window.innerHeight });
  }

  function enter(e: PointerEvent) {
    if (e.pointerType !== "mouse") return;
    if (moved) show();
    else waiting = true;
  }

  function over(e: PointerEvent) {
    if (e.pointerType !== "mouse" || !waiting) return;
    waiting = false;
    show();
  }

  function leave(e: PointerEvent) {
    if (e.pointerType !== "mouse") return;
    waiting = false;
    hide();
  }

  // A mouse that has moved, and only a mouse: a pen's hover or the
  // browser's own hover update after a layout is not a mouse pointing at
  // the 'i' (the review, 2026-12-06: a pen tap, in headless Edge, arrived
  // after such an enter and toggled the flyout off).
  function moving(e: PointerEvent) {
    if (e.pointerType === "mouse") moved = true;
  }

  // Focus shows it only when the keyboard put it there.
  function focus() {
    focused = true;
    if (btn?.matches(":focus-visible")) show();
  }

  function blurred() {
    focused = false;
    hide();
  }

  function pressed(e: PointerEvent) {
    pressedBy = e.pointerType;
  }

  // A tap toggles; Enter or Space (a click with no press count) shows it
  // again after Esc; a mouse's click does nothing.
  function clicked(e: MouseEvent) {
    const by = pressedBy;
    pressedBy = "";
    if (by === "touch" || by === "pen") {
      if (phase === "in") hide();
      else show();
    } else if (e.detail === 0) show();
  }

  // Esc on the 'i' hides the flyout and is spent there, so the dialog
  // under it stays (Dialog.svelte reads defaultPrevented). While it is
  // shown and the 'i' holds the focus the flyout carries data-popover,
  // which is in lib/dialogs.ts ESC_OWNERS, so App's own Esc, taken first,
  // leaves the notices alone and one Esc never does both. Shown by the
  // pointer with the focus elsewhere it carries none, so App's Esc closes
  // the newest error notice past it, as it does past the app's own
  // tooltip (the review, 2026-12-06).
  function keydown(e: KeyboardEvent) {
    if (e.key === "Escape" && phase === "in") {
      e.preventDefault();
      hide();
    }
  }

  // Esc with the focus elsewhere, the flyout up by the pointer: it goes,
  // and the key goes on, as the app's own tooltip lets it (lib/tip.ts).
  function windowKey(e: KeyboardEvent) {
    if (e.key === "Escape" && phase === "in" && e.target !== btn) hide();
  }

  // A press anywhere but on the 'i' hides it: a tap elsewhere, or a press
  // while the keyboard showed it.
  function windowDown(e: PointerEvent) {
    if (phase !== "in" || !btn || (e.target instanceof Node && btn.contains(e.target))) return;
    hide();
  }

  // A scroll of a box around the 'i' moves its anchor from under the
  // flyout: it goes at once.
  function scrolled(e: Event) {
    if (phase === "gone" || !btn) return;
    const t = e.target;
    if (t === document || t === window || (t instanceof Node && t.contains(btn))) drop();
  }

  // Its dialog closing: Svelte marks the leaving dialog inert as its fade
  // begins (Dialog.svelte), so while the flyout is in the layer an inert
  // box around the 'i' takes it down at once. A leaving block draws no
  // update until its fade ends, so the flyout is put out of sight by hand
  // as well (measured in headless Edge, 2026-12-06: without it the flyout
  // stood through the dialog's whole fade).
  $effect(() => {
    if (phase === "gone" || !btn) return;
    const b = btn;
    const watch = new MutationObserver(() => {
      if (!b.closest("[inert]")) return;
      fly?.style.setProperty("visibility", "hidden");
      drop();
    });
    watch.observe(document.body, { attributes: true, attributeFilter: ["inert"], subtree: true });
    return () => watch.disconnect();
  });

  $effect(() => () => {
    stopFade();
    release(drop);
  });
</script>

<svelte:window
  onpointermovecapture={moving}
  onpointerdowncapture={windowDown}
  onkeydowncapture={windowKey}
  onscrollcapture={scrolled}
  onresize={drop}
  onblur={hide}
/>

<span class="itip" style:--itip-line="{line}px">
  <button bind:this={btn} type="button" class="itip-b" class:shown aria-label={name} aria-describedby={tipId} onpointerenter={enter} onpointermove={over} onpointerleave={leave} onpointerdown={pressed} onclick={clicked} onfocus={focus} onblur={blurred} onkeydown={keydown}>
    <svg class="itip-g" aria-hidden="true" focusable="false"><use href="#i-info-14" /></svg>
  </button>
  <span id={tipId} class="itip-tip" role="tooltip" hidden>{text}</span>
  {#if phase !== "gone"}
    <span bind:this={fly} class="itip-fly" class:above={pos ? !pos.below : false} class:placed={!!pos} class:on={shown && !!pos} aria-hidden="true" data-popover={shown && focused ? "" : undefined} style:left="{pos?.left ?? 0}px" style:top="{pos?.top ?? 0}px" style:--itip-tail="{pos?.tail ?? 0}px" ontransitionend={faded}>{text}</span>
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
  /* The button is the glyph's own box; its 24 by 24 target is drawn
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
  /* The accent's ink while the flyout is shown: the one thing on the
     surface that says which paragraph is showing. */
  .itip-b.shown { color: var(--accent-ink); }
  /* The house focus ring, on the target and not on the glyph's 14 px:
     drawn inside the target's edge (its outer 2 px, then the inner 2 px)
     so that it fills the gap and never cuts into the last word. */
  .itip-b:focus-visible { outline: none; box-shadow: none; }
  .itip-b:focus-visible::before { outline: 2px solid var(--focus-outer); outline-offset: -2px; box-shadow: inset 0 0 0 4px var(--focus-inner); }
  .itip-g { display: block; width: 14px; height: 14px; }

  /* The flyout: one paragraph in the body type and the second ink, on the
     surface with its stroke and the pop shadow (APP.md §6, a popover), at
     most 320 px wide, fixed so that no box around it grows. It is placed
     after it is measured, and unseen until then. It takes no pointer, as
     the app's own tooltip takes none, so moving onto it is leaving the 'i'.
     It fades, opacity only, on the linear curve of the card commands
     (app.css .slot-acts; ruled 2026-11-29, Motion): in over --dur-out,
     out over --dur-move, both zero under reduced motion (app.css :root).
     Its rules are held under .itip, so a row's own rule for its spans
     (app.css .setrow .lab span) cannot reach them. */
  .itip .itip-fly {
    position: fixed; z-index: 40; display: block; box-sizing: border-box;
    width: max-content; max-width: min(320px, calc(100vw - 2 * var(--s2)));
    padding: var(--s2) var(--s3);
    font: var(--t-body); color: var(--ink-2); text-align: left; white-space: normal; overflow-wrap: break-word;
    background: var(--surface); border: 1px solid var(--stroke); border-radius: var(--r-card);
    box-shadow: var(--shadow-pop); visibility: hidden; pointer-events: none;
    opacity: 0; transition: opacity var(--dur-move) linear;
  }
  .itip .itip-fly.placed { visibility: visible; }
  .itip .itip-fly.on { opacity: 1; transition-duration: var(--dur-out); }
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

  /* A contrast theme: the system's inks, the shown 'i' in Highlight, the
     flyout on the Canvas with its edge in the text's ink. */
  @media (forced-colors: active) {
    .itip-b { color: ButtonText; }
    .itip-b.shown { color: Highlight; }
    .itip-b:hover::before, .itip-b:active::before { background: transparent; }
    .itip .itip-fly, .itip .itip-fly::before { background: Canvas; color: CanvasText; border-color: CanvasText; box-shadow: none; }
  }
</style>
