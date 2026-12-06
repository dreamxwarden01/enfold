// The 'i' (InfoTip.svelte; the plain-words ruling, 2026-11-29, and the
// owner's glyph, 2026-11-30; its mechanism ruled 2026-12-06, in the real
// window): its placement and its one-at-a-time rule as functions, and the
// rest read as source, as rekey.components.test.ts reads the dialogs (no
// component is mounted in a test here): a real button with no title, a
// tooltip shown at once while a mouse points at it and on keyboard focus
// alone, toggled by a tap, never by a mouse's click, fading on the card
// commands' linear curve, described by a role tooltip and never a live
// region, Esc spent on the flyout first, one at a time with the app's own
// tooltip, and each 'i' standing after what it explains and outside the
// legend and the label. The fade itself, the press that pins nothing and
// the dialog opened under a resting pointer were driven in headless Edge
// with real pointer moves (the builder's notes, 2026-12-06).
import { describe, expect, it } from "vitest";
import * as infoTip from "./InfoTip.svelte";
import { GAP as GAP_MS, MOVE, OUT } from "../lib/motion";
import { claimScreen, releaseScreen } from "../lib/tip";

// The module script's exports, which the ambient "*.svelte" type does not
// declare (only the component's default).
type Box = { left: number; top: number; right: number; bottom: number };
const { EDGE, FLY_MAX, GAP, TAIL, TARGET, claim, outOfView, placeFlyout, release } = infoTip as unknown as {
  EDGE: number;
  FLY_MAX: number;
  GAP: number;
  TAIL: number;
  TARGET: number;
  claim: (close: () => void) => void;
  release: (close: () => void) => void;
  outOfView: (anchor: Box, port: Box) => boolean;
  placeFlyout: (glyph: Box, size: { width: number; height: number }, view: { width: number; height: number }) => { left: number; top: number; below: boolean; tail: number };
};

const sources = import.meta.glob(["./InfoTip.svelte", "./RekeyQuestion.svelte", "./BackupChoice.svelte", "./KeysPage.svelte", "./Lock.svelte", "./Icons.svelte"], {
  query: "?raw",
  import: "default",
  eager: true,
}) as Record<string, string>;

// lib/tip.ts read as source, for the app's tooltip's claim on the screen.
const tipSource = Object.values(import.meta.glob("../lib/tip.ts", { query: "?raw", import: "default", eager: true }) as Record<string, string>)[0];

// app.css, read from the disk: the test runner hands a stylesheet imported
// with ?raw over empty, so the card commands' fade and the reduced-motion
// rule are read here as the file holds them. The project has no Node types,
// so the file module is named at run time.
const { readFileSync } = (await import(/* @vite-ignore */ ["node", "fs"].join(":"))) as { readFileSync: (u: URL, enc: "utf8") => string };
const appCss = readFileSync(new URL("../app.css", import.meta.url), "utf8").replace(/\r\n/g, "\n");

function src(name: string): string {
  const hit = Object.entries(sources).find(([f]) => f.endsWith(`/${name}.svelte`));
  if (!hit) throw new Error(`not read: ${name}`);
  return hit[1].replace(/\r\n/g, "\n");
}

function markup(name: string): string {
  return src(name)
    .replace(/<script[\s\S]*?<\/script>/g, "")
    .replace(/<style[\s\S]*?<\/style>/g, "")
    .replace(/<!--[\s\S]*?-->/g, "");
}

const view = { width: 1086, height: 694 };
// A 14 px glyph, as the body's 'i' stands.
const glyph = (left: number, top: number) => ({ left, top, right: left + 14, bottom: top + 14 });

describe("where the flyout stands (placeFlyout)", () => {
  it("stands below the 'i', clear of its 24 px target, its tail on the glyph's centre", () => {
    const p = placeFlyout(glyph(400, 200), { width: 320, height: 80 }, view);
    expect(p.below).toBe(true);
    expect(p.top).toBe(207 + TARGET / 2 + GAP + TAIL);
    expect(p.left + p.tail).toBe(407);
  });
  it("flips above when there is no room below and more above", () => {
    const p = placeFlyout(glyph(400, 640), { width: 320, height: 80 }, view);
    expect(p.below).toBe(false);
    expect(p.top + 80).toBe(647 - TARGET / 2 - GAP - TAIL);
  });
  it("keeps inside the window, the tail still on the glyph and never in a corner", () => {
    const right = placeFlyout(glyph(1070, 200), { width: 320, height: 80 }, view);
    expect(right.left + 320).toBe(view.width - EDGE);
    expect(right.tail).toBeLessThanOrEqual(320 - 12);
    const left = placeFlyout(glyph(2, 200), { width: 320, height: 80 }, view);
    expect(left.left).toBe(EDGE);
    expect(left.tail).toBeGreaterThanOrEqual(12);
  });
  it("is at most 320 px wide", () => {
    expect(FLY_MAX).toBe(320);
    expect(src("InfoTip")).toMatch(/max-width: min\(320px,/);
  });
});

describe("one open at a time (claim, release) and the anchor's view (outOfView)", () => {
  it("closes the one open before when another opens", () => {
    let a = 0;
    let b = 0;
    const closeA = () => a++;
    const closeB = () => b++;
    claim(closeA);
    claim(closeB);
    expect([a, b]).toEqual([1, 0]);
    release(closeB);
    claim(closeA);
    expect([a, b]).toEqual([1, 0]);
    release(closeA);
  });
  it("knows an anchor scrolled out of its scroller's view", () => {
    const port = { left: 0, top: 100, right: 500, bottom: 400 };
    expect(outOfView(glyph(10, 90), port)).toBe(false);
    expect(outOfView(glyph(10, 80), port)).toBe(true);
    expect(outOfView(glyph(10, 400), port)).toBe(true);
  });
});

describe("the 'i' as a tooltip on hover (ruled 2026-12-06, in the real window), read as source", () => {
  const m = markup("InfoTip");
  const s = src("InfoTip");
  const fn = (name: string): string => {
    const at = s.indexOf(`function ${name}(`);
    if (at < 0) throw new Error(`no function ${name}`);
    return s.slice(at, s.indexOf("\n  }\n", at));
  };
  it("is a real button named by its subject and described by its paragraph, with no title and no aria-expanded", () => {
    expect(m).toContain(
      '<button bind:this={btn} type="button" class="itip-b" class:shown aria-label={name} aria-describedby={tipId} onpointerenter={enter} onpointermove={over} onpointerleave={leave} onpointerdown={pressed} onclick={clicked} onfocus={focus} onblur={blurred} onkeydown={keydown}>',
    );
    // The system's tooltip would stand over this one.
    expect(m).not.toMatch(/\btitle=/);
    expect(m).not.toContain("aria-expanded");
    expect(m).not.toContain("data-owns-esc");
  });
  it("keeps the paragraph in a role tooltip that is always in the document, never drawn, and no live region", () => {
    expect(s).toContain("const uid = $props.id();\n  const tipId = `${uid}-tip`;");
    expect(m).toContain('<span id={tipId} class="itip-tip" role="tooltip" hidden>{text}</span>');
    expect(m.indexOf('role="tooltip"')).toBeLessThan(m.indexOf("{#if"));
    expect(m).not.toMatch(/role="status"|aria-live/);
    // The drawn flyout is hidden from Narrator, so the paragraph is read once.
    expect(m).toMatch(/class="itip-fly"[^>]*aria-hidden="true"/);
  });
  it("shows on a mouse's pointerenter, at once, and hides on its pointerleave", () => {
    expect(fn("enter")).toContain('if (e.pointerType !== "mouse") return;\n    if (moved) show();\n    else waiting = true;');
    expect(fn("leave")).toContain('if (e.pointerType !== "mouse") return;\n    waiting = false;\n    hide();');
    expect(s).not.toMatch(/TIP_DELAY|setInterval|requestIdleCallback/);
    // The one timer is the fade out's (armFade, ruled 2026-12-06): nothing
    // waits before a show.
    expect(s.match(/setTimeout\(/g)).toHaveLength(1);
    expect(fn("armFade")).toContain("setTimeout(");
    for (const f of ["enter", "over", "show", "place", "focus", "clicked"]) expect(fn(f), f).not.toMatch(/setTimeout|armFade/);
  });
  it("waits for a move when the pointer rested where the 'i' was drawn", () => {
    expect(fn("over")).toContain('if (e.pointerType !== "mouse" || !waiting) return;\n    waiting = false;\n    show();');
    expect(m).toContain("onpointermovecapture={moving}");
    // Only a mouse's move counts: a pen's hover is not a mouse pointing.
    expect(fn("moving")).toContain('if (e.pointerType === "mouse") moved = true;');
  });
  it("does nothing on a mouse's click: a tap toggles, and Enter or Space shows", () => {
    const c = fn("clicked");
    expect(c).toContain('if (by === "touch" || by === "pen") {\n      if (phase === "in") hide();\n      else show();\n    } else if (e.detail === 0) show();');
    expect(c).not.toMatch(/mouse/);
    expect(fn("pressed")).toContain("pressedBy = e.pointerType;");
    expect(s).not.toMatch(/function toggle|passOn|elementsFromPoint/);
  });
  it("shows on focus only when the keyboard put it there, and hides on blur", () => {
    expect(fn("focus")).toContain('focused = true;\n    if (btn?.matches(":focus-visible")) show();');
    expect(fn("blurred")).toContain("focused = false;\n    hide();");
  });
  it("spends Esc on the 'i' while shown, and lets Esc from elsewhere go on as the app's tooltip does", () => {
    expect(fn("keydown")).toContain('if (e.key === "Escape" && phase === "in") {\n      e.preventDefault();\n      hide();');
    const w = fn("windowKey");
    expect(w).toContain('if (e.key === "Escape" && phase === "in" && e.target !== btn) hide();');
    expect(w).not.toContain("preventDefault");
    // An Esc owner (lib/dialogs.ts ESC_OWNERS reads data-popover) only while
    // shown with the focus on the 'i', where keydown spends the Esc: shown
    // by the pointer alone, App's Esc closes the newest error notice past
    // it, as past the app's own tooltip (the review, 2026-12-06).
    expect(m).toContain('data-popover={shown && focused ? "" : undefined}');
    expect(m.match(/data-popover=/g)).toHaveLength(1);
    expect(s).toContain("let focused = $state(false);");
    expect(s).toContain('const shown = $derived(phase === "in");');
  });
  it("hides on a press elsewhere, a scroll around it, a resize, the window's blur and its dialog closing", () => {
    expect(fn("windowDown")).toContain('if (phase !== "in" || !btn || (e.target instanceof Node && btn.contains(e.target))) return;\n    hide();');
    expect(m).toContain("onpointerdowncapture={windowDown}");
    expect(m).toContain("onkeydowncapture={windowKey}");
    expect(m).toContain("onscrollcapture={scrolled}");
    expect(m).toContain("onresize={drop}");
    expect(m).toContain("onblur={hide}\n/>");
    expect(fn("scrolled")).toContain("if (t === document || t === window || (t instanceof Node && t.contains(btn))) drop();");
    expect(s).toContain('watch.observe(document.body, { attributes: true, attributeFilter: ["inert"], subtree: true });');
    expect(s).toContain('if (!b.closest("[inert]")) return;\n      fly?.style.setProperty("visibility", "hidden");\n      drop();');
    expect(s).toContain("if (gone(btn, g)) {\n      drop();");
  });
  it("shares one-at-a-time with the app's own tooltip", () => {
    expect(claim).toBe(claimScreen);
    expect(release).toBe(releaseScreen);
    expect(fn("show")).toContain("claim(drop);");
    expect(fn("drop")).toContain("release(drop);");
    const t = tipSource.replace(/\r\n/g, "\n");
    expect(t).toContain("claimScreen(dropApp);\n      },\n      hide(owner) {\n        releaseScreen(dropApp);");
    expect(t).toContain("const dropApp = () => tips?.dismiss();");
  });
  it("takes no pointer, so moving onto the flyout is leaving the 'i'", () => {
    const css = s.slice(s.indexOf("<style>"));
    expect(css).toMatch(/\.itip \.itip-fly \{[^}]*pointer-events: none;/);
    expect(css).not.toMatch(/pointer-events: auto/);
  });
  it("fades opacity only on the linear curve, 160 ms in and 220 ms out, from the card commands' tokens", () => {
    const css = s.slice(s.indexOf("<style>"));
    expect(css).toMatch(/\.itip \.itip-fly \{[^}]*opacity: 0; transition: opacity var\(--dur-move\) linear;\s*\}/);
    expect(css).toContain(".itip .itip-fly.on { opacity: 1; transition-duration: var(--dur-out); }");
    expect(css.match(/transition:[^;]*/g)?.filter((x) => x.includes("opacity"))).toEqual(["transition: opacity var(--dur-move) linear"]);
    expect(m).toContain("class:on={shown && !!pos}");
    // The same tokens and curve as the Vault page's card commands, kept
    // equal with lib/motion.ts by hand (APP.md §6, Motion).
    expect(appCss).toContain(".slot-acts { display: flex; gap: var(--s2); align-self: center; flex: none; opacity: 0; transition: opacity var(--dur-move) linear; }");
    expect(appCss).toMatch(/\.slot:hover \.slot-acts[^{]*\{ opacity: 1; transition-duration: var\(--dur-out\); \}/);
    expect(appCss).toContain("--dur-out: 160ms;");
    expect(appCss).toContain("--dur-move: 220ms;");
    expect([OUT, MOVE]).toEqual([160, 220]);
  });
  it("is shown and gone at once under reduced motion", () => {
    const rm = appCss.slice(appCss.indexOf("@media (prefers-reduced-motion: reduce)"));
    expect(rm.slice(0, rm.indexOf("}"))).toMatch(/--dur-out: 0ms;[^}]*--dur-move: 0ms;/);
    // With no fade running the flyout leaves the layer at once.
    expect(fn("settle")).toContain('if (!fly.getAnimations().some((a) => a.playState === "running")) drop();');
    expect(fn("faded")).toContain('if (getComputedStyle(fly).opacity === "0") drop();');
    expect(m).toContain("ontransitionend={faded}");
  });
  it("is placed before its first painted frame, unseen until then", () => {
    const css = s.slice(s.indexOf("<style>"));
    expect(css).toMatch(/\.itip \.itip-fly \{[^}]*visibility: hidden;/);
    expect(css).toContain(".itip .itip-fly.placed { visibility: visible; }");
    expect(m).toContain("class:placed={!!pos}");
    expect(fn("place")).toContain("await tick();");
  });
  it("wears the accent's ink while shown, and Highlight under a contrast theme", () => {
    expect(s).toContain(".itip-b.shown { color: var(--accent-ink); }");
    expect(s).toContain(".itip-b.shown { color: Highlight; }");
    expect(s).not.toContain('[aria-expanded="true"]');
  });
  it("draws the glyph at 14 px from its own symbol, the target 24 px without widening the line", () => {
    expect(m).toContain('<use href="#i-info-14" />');
    expect(src("Icons")).toMatch(/<symbol id="i-info-14" viewBox="0 0 14 14">/);
    expect(s).toMatch(/width: 14px; height: 14px; line-height: 0;/);
    expect(s).toMatch(/margin: calc\(\(var\(--itip-line\) - 14px\) \/ 2\) 0 0 var\(--s1\);/);
    expect(s).toMatch(/\.itip-b::before \{\s*content: ""; position: absolute; inset: -5px -6px -5px calc\(-1 \* var\(--s1\)\);/);
    // The ring on whole pixels at 100 %: 1 wide on a radius of 6.5 about 7.
    expect(src("Icons")).toContain('<circle cx="7" cy="7" r="6.5" fill="none" stroke="currentColor" stroke-width="1"/>');
    expect(src("Icons")).not.toMatch(/"[A-Za-z-]+="/);
    // The focus ring stays inside the target, clear of the last word.
    expect(s).toContain("outline-offset: -2px; box-shadow: inset 0 0 0 4px var(--focus-inner);");
  });
  it("paints in tokens and system colours, never a literal colour or duration", () => {
    const css = s.slice(s.indexOf("<style>"));
    expect(css).not.toMatch(/#[0-9a-f]{3,8}\b|rgba?\(|\b\d+ms\b/i);
    expect(css).toMatch(/@media \(forced-colors: active\)/);
  });
});

// The owner's own words ask for a fade out (ruled 2026-12-06), and the
// tests above read the fade's tokens but not that a leaving pointer, a blur
// or Esc go through it: a hide() that dropped the flyout at once passed
// them all (the review broke it by hand, 2026-12-06). This pins the path:
// every way of going that the ruling lets fade calls hide(), and hide()
// fades unless there is nothing to fade. Folded in from the review's own
// file.
describe("the 'i' fades out on every way of going the ruling lets fade", () => {
  const s = src("InfoTip");
  const fn = (name: string): string => {
    const at = s.indexOf(`function ${name}(`);
    if (at < 0) throw new Error(`no function ${name}`);
    return s.slice(at, s.indexOf("\n  }\n", at));
  };
  it("hide() fades: it sets the fading-out phase and drops at once only when nothing was placed", () => {
    const h = fn("hide");
    expect(h).toContain('phase = "out";');
    expect(h).toContain("void settle();");
    // The only drop in hide() is the one under !pos.
    expect(h.match(/drop\(\)/g)).toHaveLength(1);
    expect(h).toMatch(/if \(!pos\) \{\s*drop\(\);\s*return;\s*\}/);
  });
  it("settle() and faded() leave the layer only once no fade runs or the opacity has reached 0", () => {
    expect(fn("settle")).toMatch(/if \(!fly\.getAnimations\(\)\.some\(\(a\) => a\.playState === "running"\)\) drop\(\);/);
    expect(fn("faded")).toMatch(/if \(getComputedStyle\(fly\)\.opacity === "0"\) drop\(\);/);
  });
  it("the pointer leaving, Esc, a press elsewhere, the blur and the window's blur go through hide(), never drop()", () => {
    for (const name of ["leave", "keydown", "windowKey", "windowDown", "blurred"]) {
      const b = fn(name);
      expect(b, name).toMatch(/hide\(\)/);
      expect(b, name).not.toMatch(/drop\(\)/);
    }
    expect(s).toMatch(/<button[^>]*\bonblur=\{blurred\}/);
    const win = s.slice(s.indexOf("<svelte:window"), s.indexOf("/>", s.indexOf("<svelte:window")));
    expect(win).toMatch(/\bonblur=\{hide\}/);
  });
  it("a mouse's click shows nothing and hides nothing: only a tap toggles, only a click with no press count shows", () => {
    const c = fn("clicked");
    expect(c.match(/hide\(\)/g)).toHaveLength(1);
    expect(c).toMatch(/if \(by === "touch" \|\| by === "pen"\) \{\s*if \(phase === "in"\) hide\(\);\s*else show\(\);\s*\} else if \(e\.detail === 0\) show\(\);/);
  });
  // The fade's end is an event that can come late or never (a tab that
  // paints no frames, a transition cancelled): one timer, armed as the fade
  // starts, for the fade's duration and the house's gap from lib/motion.ts,
  // drops the flyout if it is still fading out, and a show, a drop and the
  // component's end clear it (ruled 2026-12-06).
  it("leaves the layer on time without the fade's event: one timer, MOVE and GAP, cleared by a show, a drop and the end", () => {
    expect(s).toContain('import { GAP as MOTION_GAP, MOVE } from "../lib/motion";');
    expect(fn("hide")).toMatch(/phase = "out";\s*armFade\(\);\s*void settle\(\);/);
    const arm = fn("armFade");
    expect(arm).toMatch(/^function armFade\(\) \{\s*stopFade\(\);\s*fadeTimer = setTimeout\(\(\) => \{\s*fadeTimer = undefined;\s*if \(phase === "out"\) drop\(\);\s*\}, MOVE \+ MOTION_GAP\);$/);
    expect(s.match(/setTimeout\(/g)).toHaveLength(1);
    expect(fn("stopFade")).toMatch(/if \(fadeTimer === undefined\) return;\s*clearTimeout\(fadeTimer\);\s*fadeTimer = undefined;/);
    expect(fn("show")).toMatch(/if \(phase === "in"\) return;\s*stopFade\(\);/);
    expect(fn("drop")).toMatch(/^function drop\(\) \{\s*stopFade\(\);/);
    expect(s).toMatch(/\$effect\(\(\) => \(\) => \{\s*stopFade\(\);\s*release\(drop\);\s*\}\);/);
    // No literal: the fade's own token and the gap, as lib/motion.ts holds them.
    expect([MOVE, GAP_MS]).toEqual([220, 60]);
  });
  it("nothing pins it: leave() hides whatever holds the focus", () => {
    const l = fn("leave");
    expect(l).not.toMatch(/activeElement|:focus|matches\(|focused/);
    expect(l.trim().split("\n").filter((x) => x.trim() && !x.trim().startsWith("//"))).toHaveLength(4);
  });
});

describe("each 'i' after what it explains, outside the legend and the label", () => {
  it("stands after the question's legend, the group named by the legend's words alone", () => {
    const q = markup("RekeyQuestion");
    expect(q).toMatch(/<fieldset[^>]*aria-labelledby="\{name\}-legend">\s*<legend class="lbl"><span id="\{name\}-legend">\{legend\}<\/span><\/legend>\s*\{#if info\}<InfoTip /);
    expect(q.slice(q.indexOf("<legend"), q.indexOf("</legend>"))).not.toContain("InfoTip");
  });
  it("stands after the tick's label, never inside it", () => {
    const b = markup("BackupChoice");
    expect(b).toMatch(/<\/label>\s*\{#if act !== "replace"\}<InfoTip /);
    expect(b.slice(b.indexOf("<label"), b.indexOf("</label>"))).not.toContain("InfoTip");
  });
  it("stands on the Vault page beside the setting's label and the backups' head, and in the re-key's body", () => {
    const k = markup("KeysPage");
    expect(k).toContain('<div class="lab-line"><b>{vaultCopy.password}</b><InfoTip name={vaultCopy.passwordInfoName} text={vaultCopy.passwordInfo} /></div>');
    expect(k).toContain('<h2 id="vs-backups" class="t-section">{vaultCopy.backups}</h2><InfoTip name={vaultCopy.backupsInfoName} text={vaultCopy.backupsInfo} line={22} />');
    expect(k).toContain("<p>{dialogCopy.rekeyVault.body}<InfoTip name={dialogCopy.rekeyVault.whenInfoName} text={dialogCopy.rekeyVault.whenInfo} /></p>");
  });
  it("never stands on the lock screen", () => {
    expect(src("Lock")).not.toContain("InfoTip");
  });
  it("keeps How this works and the info lines off the Vault page's forms", () => {
    const k = markup("KeysPage");
    expect(k).not.toContain("dialogCopy.howThisWorks");
    expect(k).not.toContain('class="infoline"');
  });
});
