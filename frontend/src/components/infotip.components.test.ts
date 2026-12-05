// The 'i' (InfoTip.svelte; the plain-words ruling, 2026-11-29, and the
// owner's glyph, 2026-11-30): its placement and its one-at-a-time rule as
// functions, and the rest read as source, as rekey.components.test.ts reads
// the dialogs (no component is mounted in a test here): a real button, a
// toggletip with a polite live region, opened by a press and never by
// hover, Esc spent on the flyout first, and each 'i' standing after what it
// explains and outside the legend and the label.
import { describe, expect, it } from "vitest";
import * as infoTip from "./InfoTip.svelte";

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

describe("the 'i' as a toggletip, read as source", () => {
  const m = markup("InfoTip");
  const s = src("InfoTip");
  it("is a real button named by its subject, with aria-expanded, its tooltip its name", () => {
    expect(m).toMatch(/<button bind:this=\{btn\} type="button" class="itip-b" aria-label=\{name\} title=\{name\} aria-expanded=\{open\} data-owns-esc=""/);
  });
  it("opens on a press (click, Enter, Space) and never on hover or focus", () => {
    expect(m).toContain("onclick={toggle}");
    expect(m).not.toMatch(/onmouse(enter|over)|onpointer(enter|over)|onfocus=/);
  });
  it("gives the paragraph to a polite live region only while open, and hides the drawn flyout from Narrator", () => {
    expect(m).toContain('<span class="itip-live" role="status">{open ? text : ""}</span>');
    expect(m).toMatch(/class="itip-fly"[^>]*aria-hidden="true"[^>]*data-popover=""/);
  });
  it("spends Esc on the flyout, so the dialog stays, and closes on blur, a press outside, a scroll away and a resize", () => {
    expect(s).toContain('if (e.key === "Escape" && open) {\n      e.preventDefault();\n      close();');
    expect(m).toContain("onblur={close}");
    expect(m).toContain("onpointerdowncapture={outside}");
    expect(m).toContain("onresize={close}");
    expect(s).toContain("if (gone(btn, g)) {");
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
